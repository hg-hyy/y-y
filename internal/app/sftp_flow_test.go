package app

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"

	"yy/internal/approval"
	"yy/internal/audit"
)

// sftpTestServer is a minimal in-process SSH server that only answers the
// sftp subsystem, and counts the TCP connections it accepted so a test can
// prove a denied call never connected.
type sftpTestServer struct {
	addr  string
	conns atomic.Int32
}

func newSFTPTestServer(t *testing.T, user string) *sftpTestServer {
	t.Helper()
	_, hostPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	hostSigner, err := ssh.NewSignerFromKey(hostPriv)
	if err != nil {
		t.Fatal(err)
	}
	_, clientPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	clientSigner, err := ssh.NewSignerFromKey(clientPriv)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ssh.ServerConfig{
		PublicKeyCallback: func(c ssh.ConnMetadata, pub ssh.PublicKey) (*ssh.Permissions, error) {
			if c.User() != user {
				return nil, fmt.Errorf("unknown user %q", c.User())
			}
			if string(pub.Marshal()) != string(clientSigner.PublicKey().Marshal()) {
				return nil, errors.New("unknown key")
			}
			return nil, nil
		},
	}
	cfg.AddHostKey(hostSigner)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &sftpTestServer{addr: ln.Addr().String()}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			s.conns.Add(1)
			go s.serve(conn, cfg)
		}
	}()
	t.Cleanup(func() { _ = ln.Close() })

	// The profile home holds the host key entry and the client key, the same
	// files the real ssh tool reads.
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatal(err)
	}
	line := knownhosts.Line([]string{knownhosts.Normalize(s.addr)}, hostSigner.PublicKey()) + "\n"
	if err := os.WriteFile(filepath.Join(sshDir, "known_hosts"), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(clientPriv, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sshDir, "id_ed25519"), pem.EncodeToMemory(block), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SSH_AUTH_SOCK", "")
	return s
}

func (s *sftpTestServer) serve(conn net.Conn, cfg *ssh.ServerConfig) {
	_, chans, reqs, err := ssh.NewServerConn(conn, cfg)
	if err != nil {
		_ = conn.Close()
		return
	}
	go ssh.DiscardRequests(reqs)
	for newChan := range chans {
		if newChan.ChannelType() != "session" {
			_ = newChan.Reject(ssh.UnknownChannelType, "unknown channel type")
			continue
		}
		ch, requests, err := newChan.Accept()
		if err != nil {
			continue
		}
		go func() {
			defer ch.Close()
			for req := range requests {
				if req.Type == "exec" {
					var payload struct{ Command string }
					if err := ssh.Unmarshal(req.Payload, &payload); err != nil {
						_ = req.Reply(false, nil)
						continue
					}
					_ = req.Reply(true, nil)
					_, _ = io.WriteString(ch, "ran: "+payload.Command)
					_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{}))
					return
				}
				if req.Type != "subsystem" {
					_ = req.Reply(false, nil)
					continue
				}
				var payload struct{ Name string }
				if err := ssh.Unmarshal(req.Payload, &payload); err != nil || payload.Name != "sftp" {
					_ = req.Reply(false, nil)
					continue
				}
				_ = req.Reply(true, nil)
				if svr, err := sftp.NewServer(ch); err == nil {
					_ = svr.Serve()
					_ = svr.Close()
				}
				return
			}
		}()
	}
}

// sshFileCall builds a scripted ssh_file tool call for the fake model.
func sshFileCall(id string, args map[string]string) *modelCall {
	raw, _ := json.Marshal(args)
	return &modelCall{id: id, name: "ssh_file", args: string(raw)}
}

// TestSSHFileApprovalFlow runs ssh_file through the real agent, the approval
// middleware and the window: network mode asks first, a denied call never
// connects, an allowed call reads and lists through the SFTP server, and each
// allowed call lands in the audit log.
func TestSSHFileApprovalFlow(t *testing.T) {
	t.Run("deny never connects", func(t *testing.T) {
		isolateProfile(t)
		srv := newSFTPTestServer(t, "alice")
		dir := t.TempDir()
		path := filepath.ToSlash(filepath.Join(dir, "remote.txt"))
		if err := os.WriteFile(filepath.Join(dir, "remote.txt"), []byte("hello remote"), 0o600); err != nil {
			t.Fatal(err)
		}
		fm, baseURL := newFakeModel(t,
			modelTurn{call: sshFileCall("call-1", map[string]string{
				"host": "alice@" + srv.addr, "op": "read", "path": path,
			})},
			modelTurn{text: "all done"},
		)
		a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "ask", Tools: toolConfig{Remote: boolPtr(true)}})
		tt := ui.NewTester(a.view, 1120, 760)
		defer tt.Close()
		tt.Frame()

		tt.Type("read the remote file")
		if err := tt.Click("Send"); err != nil {
			t.Fatal(err)
		}
		waitDialog(t, tt, a)
		if !tt.HasText("ssh_file") || !tt.HasText("alice@"+srv.addr) || !tt.HasText("Reads "+path) {
			t.Fatalf("the dialog does not name the tool, host and path: %q", tt.Texts())
		}
		if !tt.HasText("over SFTP") {
			t.Fatalf("the dialog does not describe the SFTP call: %q", tt.Texts())
		}
		if tt.HasText("Remember for this session") {
			t.Fatalf("ssh_file must not offer remembering for the session: %q", tt.Texts())
		}
		if err := tt.Click("Deny"); err != nil {
			t.Fatalf("click Deny: %v", err)
		}
		waitTurnDone(t, tt, a, 2)

		if got := srv.conns.Load(); got != 0 {
			t.Fatalf("a denied ssh_file opened %d connection(s), want none", got)
		}
		if joined := strings.Join(fm.lastToolResults(), "\n"); !strings.Contains(joined, approval.ReasonDenied) {
			t.Fatalf("tool result = %q, want the denial reason", joined)
		}
		recs := a.approvals.Peek()
		if len(recs) != 1 || recs[0].Tool != "ssh_file" || recs[0].Decision != approvalDecisionDenied {
			t.Fatalf("approval log = %+v, want one denied ssh_file record", recs)
		}
		if n := countAuditInvoked(t, "ssh_file"); n != 0 {
			t.Fatalf("audit has %d ssh_file invoked events after a denial, want 0", n)
		}
	})

	t.Run("allow reads and lists", func(t *testing.T) {
		isolateProfile(t)
		srv := newSFTPTestServer(t, "alice")
		dir := t.TempDir()
		path := filepath.ToSlash(filepath.Join(dir, "remote.txt"))
		if err := os.WriteFile(filepath.Join(dir, "remote.txt"), []byte("hello remote"), 0o600); err != nil {
			t.Fatal(err)
		}
		host := "alice@" + srv.addr
		fm, baseURL := newFakeModel(t,
			modelTurn{call: sshFileCall("call-1", map[string]string{"host": host, "op": "read", "path": path})},
			modelTurn{call: sshFileCall("call-2", map[string]string{"host": host, "op": "list", "path": filepath.ToSlash(dir)})},
			modelTurn{text: "all done"},
		)
		a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "ask", Tools: toolConfig{Remote: boolPtr(true)}})
		tt := ui.NewTester(a.view, 1120, 760)
		defer tt.Close()
		tt.Frame()

		tt.Type("read and list the remote folder")
		if err := tt.Click("Send"); err != nil {
			t.Fatal(err)
		}
		// First call: read.
		waitDialog(t, tt, a)
		if !tt.HasText("ssh_file") || !tt.HasText(host) || !tt.HasText("Reads "+path) {
			t.Fatalf("read dialog does not name the call: %q", tt.Texts())
		}
		if err := tt.Click("Allow"); err != nil {
			t.Fatalf("click Allow (read): %v", err)
		}
		// Second call: list.
		waitDialog(t, tt, a)
		if !tt.HasText("ssh_file") || !tt.HasText(host) || !tt.HasText("Lists the folder "+filepath.ToSlash(dir)) {
			t.Fatalf("list dialog does not name the call: %q", tt.Texts())
		}
		if err := tt.Click("Allow"); err != nil {
			t.Fatalf("click Allow (list): %v", err)
		}
		waitTurnDone(t, tt, a, 2)

		joined := strings.Join(fm.lastToolResults(), "\n")
		if !strings.Contains(joined, "hello remote") {
			t.Fatalf("tool results %q do not contain the remote file text", joined)
		}
		if !strings.Contains(joined, "remote.txt") {
			t.Fatalf("tool results %q do not contain the listed file name", joined)
		}
		if got := srv.conns.Load(); got < 2 {
			t.Fatalf("ssh_file opened %d connection(s), want one per call", got)
		}
		recs := a.approvals.Peek()
		if len(recs) != 2 {
			t.Fatalf("approval log = %+v, want two records", recs)
		}
		for _, r := range recs {
			if r.Tool != "ssh_file" || r.Decision != approvalDecisionAllowed || r.Auto {
				t.Fatalf("approval record = %+v, want a dialog-allowed ssh_file record", r)
			}
		}
		if n := countAuditInvoked(t, "ssh_file"); n != 2 {
			t.Fatalf("audit has %d ssh_file invoked events, want 2", n)
		}
	})
}

// countAuditInvoked counts "invoked" audit entries for a tool.
func countAuditInvoked(t *testing.T, tool string) int {
	t.Helper()
	n := 0
	for _, e := range audit.Recent(100) {
		if e.Tool == tool && e.Action == "invoked" {
			n++
		}
	}
	return n
}

// TestSSHFilePlanAndDoctor checks plan mode leaves ssh_file out of the tool
// set while /doctor lists it in the full set.
func TestSSHFilePlanAndDoctor(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, withGroups("remote"))
	tt.Frame()
	_ = fm

	if names := strings.Join(a.toolNames(), ","); !strings.Contains(names, "ssh_file") {
		t.Fatalf("full tool set lacks ssh_file: %s", names)
	}
	sendPrompt(t, tt, "/plan on")
	tt.Frame()
	if !a.planOn() {
		t.Fatalf("plan mode is not on: %q", tt.Texts())
	}
	if names := strings.Join(a.toolNames(), ","); strings.Contains(names, "ssh_file") {
		t.Fatalf("plan mode still mounts ssh_file: %s", names)
	}
	sendPrompt(t, tt, "/plan off")
	tt.Frame()
	sendPrompt(t, tt, "/doctor")
	tt.Frame()
	if reply := lastReplyText(a); !strings.Contains(reply, "ssh_file") {
		t.Fatalf("/doctor reply does not list ssh_file: %q", reply)
	}
}
