package tools

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// testSSHServer is an in-process SSH server for the ssh tool's tests. It
// accepts one user and one key, and answers exec requests:
//
//	echo ...        prints "ran: <command>" and exits 0
//	fail            prints "partial" on stdout, "boom" on stderr, exits 3
//	exit N          exits N with no output
//	sleep           writes nothing and waits for the client to close
type testSSHServer struct {
	addr          string
	user          string
	hostSigner    ssh.Signer
	clientPrivate ed25519.PrivateKey
	commands      chan string
	windows       chan [2]int
	done          chan struct{}
	// stallSFTP accepts the sftp subsystem but never answers, to test timeouts.
	stallSFTP bool
}

func newTestSSHServer(t *testing.T, user string) *testSSHServer {
	t.Helper()
	_, hostPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	hostSigner, err := ssh.NewSignerFromKey(hostPriv)
	if err != nil {
		t.Fatal(err)
	}
	// A second host key of another type, as an OpenSSH server offers: the
	// client must still pick the ed25519 key known_hosts trusts.
	ecdsaPriv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ecdsaSigner, err := ssh.NewSignerFromKey(ecdsaPriv)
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
	s := &testSSHServer{
		user:          user,
		hostSigner:    hostSigner,
		clientPrivate: clientPriv,
		commands:      make(chan string, 16),
		windows:       make(chan [2]int, 16),
		done:          make(chan struct{}),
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
	cfg.AddHostKey(ecdsaSigner)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s.addr = ln.Addr().String()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go s.serve(conn, cfg)
		}
	}()
	t.Cleanup(func() {
		close(s.done)
		_ = ln.Close()
	})
	return s
}

func (s *testSSHServer) serve(conn net.Conn, cfg *ssh.ServerConfig) {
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
		go s.handleSession(ch, requests)
	}
}

func (s *testSSHServer) handleSession(ch ssh.Channel, requests <-chan *ssh.Request) {
	defer ch.Close()
	for req := range requests {
		switch req.Type {
		case "pty-req":
			// terminal, cols, rows, pixels, modes: accept as is.
			_ = req.Reply(true, nil)
			continue
		case "window-change":
			var w struct {
				Cols, Rows    uint32
				Width, Height uint32
			}
			if err := ssh.Unmarshal(req.Payload, &w); err == nil {
				select {
				case s.windows <- [2]int{int(w.Cols), int(w.Rows)}:
				default:
				}
			}
			if req.WantReply {
				_ = req.Reply(true, nil)
			}
			continue
		case "shell":
			_ = req.Reply(true, nil)
			// Echo whatever the client types back, like a simple shell.
			go func() {
				_, _ = io.WriteString(ch, "welcome\r\n")
				_, _ = io.Copy(ch, ch)
				_ = ch.Close()
			}()
			continue
		case "subsystem":
			var payload struct{ Name string }
			if err := ssh.Unmarshal(req.Payload, &payload); err != nil || payload.Name != "sftp" {
				_ = req.Reply(false, nil)
				continue
			}
			_ = req.Reply(true, nil)
			if !s.stallSFTP {
				go func() {
					svr, err := sftp.NewServer(ch)
					if err != nil {
						_ = ch.Close()
						return
					}
					_ = svr.Serve()
					_ = svr.Close()
				}()
			}
			// Keep the session alive until the client closes its channel.
			for range requests {
			}
			return
		case "exec":
		default:
			_ = req.Reply(false, nil)
			continue
		}
		var payload struct{ Command string }
		if err := ssh.Unmarshal(req.Payload, &payload); err != nil {
			_ = req.Reply(false, nil)
			return
		}
		_ = req.Reply(true, nil)
		s.commands <- payload.Command
		code := uint32(0)
		switch {
		case payload.Command == "sleep":
			select {
			case <-s.done:
			case <-time.After(30 * time.Second):
			}
			return
		case payload.Command == "fail":
			_, _ = io.WriteString(ch, "partial")
			_, _ = io.WriteString(ch.Stderr(), "boom")
			code = 3
		case strings.HasPrefix(payload.Command, "exit "):
			if n, err := strconv.Atoi(strings.TrimPrefix(payload.Command, "exit ")); err == nil {
				code = uint32(n)
			}
		default:
			_, _ = io.WriteString(ch, "ran: "+payload.Command)
		}
		_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{code}))
		return
	}
}

// writeTestSSHHome gives the test a home folder with a known_hosts entry for
// the server and the client's private key in ~/.ssh/id_ed25519.
func writeTestSSHHome(t *testing.T, s *testSSHServer) string {
	t.Helper()
	home := t.TempDir()
	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatal(err)
	}
	line := knownhosts.Line([]string{knownhosts.Normalize(s.addr)}, s.hostSigner.PublicKey()) + "\n"
	if err := os.WriteFile(filepath.Join(sshDir, "known_hosts"), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(s.clientPrivate, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sshDir, "id_ed25519"), pem.EncodeToMemory(block), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("SSH_AUTH_SOCK", "")
	return home
}

func sshPort(t *testing.T, addr string) int {
	t.Helper()
	_, p, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatal(err)
	}
	n, err := strconv.Atoi(p)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// TestRunSSHPrefersEd25519HostKey checks the client picks the ed25519 host
// key OpenSSH would pick when the server also offers ECDSA, so a known_hosts
// entry for the ed25519 key alone is enough.
func TestRunSSHPrefersEd25519HostKey(t *testing.T) {
	srv := newTestSSHServer(t, "alice")
	writeTestSSHHome(t, srv)
	host, _, _ := net.SplitHostPort(srv.addr)
	out, err := RunSSH(context.Background(), SSHInput{
		Host:    "alice@" + host,
		Port:    sshPort(t, srv.addr),
		Command: "echo hi",
	})
	if err != nil {
		t.Fatalf("RunSSH: %v", err)
	}
	if want := "[exit 0]\nran: echo hi"; out != want {
		t.Fatalf("output = %q, want %q", out, want)
	}
}

func TestRunSSHExecutesRemoteCommand(t *testing.T) {
	srv := newTestSSHServer(t, "alice")
	writeTestSSHHome(t, srv)
	host, _, _ := net.SplitHostPort(srv.addr)
	out, err := RunSSH(context.Background(), SSHInput{
		Host:    "alice@" + host,
		Port:    sshPort(t, srv.addr),
		Command: "echo hi",
	})
	if err != nil {
		t.Fatalf("RunSSH: %v", err)
	}
	if want := "[exit 0]\nran: echo hi"; out != want {
		t.Fatalf("output = %q, want %q", out, want)
	}
	select {
	case got := <-srv.commands:
		if got != "echo hi" {
			t.Fatalf("server ran %q, want %q", got, "echo hi")
		}
	case <-time.After(time.Second):
		t.Fatal("the server did not receive the command")
	}
}

func TestRunSSHReportsExitCodeAndStderr(t *testing.T) {
	srv := newTestSSHServer(t, "alice")
	writeTestSSHHome(t, srv)
	host, _, _ := net.SplitHostPort(srv.addr)
	out, err := RunSSH(context.Background(), SSHInput{
		Host:    "alice@" + host,
		Port:    sshPort(t, srv.addr),
		Command: "fail",
	})
	if err != nil {
		t.Fatalf("RunSSH: %v", err)
	}
	want := "[exit 3]\npartial\n[stderr] boom"
	if out != want {
		t.Fatalf("output = %q, want %q", out, want)
	}
}

func TestRunSSHResolvesSSHConfigAlias(t *testing.T) {
	srv := newTestSSHServer(t, "alice")
	home := writeTestSSHHome(t, srv)
	cfg := fmt.Sprintf("Host web\n  HostName %s\n  User alice\n  Port %d\n  IdentityFile ~/.ssh/id_ed25519\n",
		strings.Split(srv.addr, ":")[0], sshPort(t, srv.addr))
	if err := os.WriteFile(filepath.Join(home, ".ssh", "config"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	target, err := resolveSSH("web", 0, "")
	if err != nil {
		t.Fatalf("resolveSSH: %v", err)
	}
	if target.host != strings.Split(srv.addr, ":")[0] || target.user != "alice" || target.port != sshPort(t, srv.addr) {
		t.Fatalf("target = %+v", target)
	}
	if !strings.HasSuffix(filepath.ToSlash(target.identity), "/.ssh/id_ed25519") {
		t.Fatalf("identity = %q, want the expanded ~/.ssh/id_ed25519", target.identity)
	}
	out, err := RunSSH(context.Background(), SSHInput{Host: "web", Command: "whoami"})
	if err != nil {
		t.Fatalf("RunSSH via alias: %v", err)
	}
	if want := "[exit 0]\nran: whoami"; out != want {
		t.Fatalf("output = %q, want %q", out, want)
	}
	// An explicit port wins over the config's Port.
	target, err = resolveSSH("web", 2200, "")
	if err != nil || target.port != 2200 {
		t.Fatalf("explicit port: target=%+v err=%v", target, err)
	}
}

func TestSSHConfigLookupPatterns(t *testing.T) {
	home := t.TempDir()
	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatal(err)
	}
	cfg := `Host db
  HostName 10.0.0.5
  User dba
  Port=2200
  IdentityFile "~/.ssh/db key"

Match host never
  HostName ignored

Host db
  User second-wins-not

Host *.example.com !bad.example.com
  HostName api.example.com
  Port 2222
  User webuser

Host *
  User fallback-user
`
	if err := os.WriteFile(filepath.Join(sshDir, "config"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	got := sshConfigLookup("db")
	if got.hostName != "10.0.0.5" || got.user != "dba" || got.port != 2200 || got.identity != "~/.ssh/db key" {
		t.Fatalf("db = %+v", got)
	}
	got = sshConfigLookup("bad.example.com")
	if got.hostName != "" || got.port != 0 || got.user != "fallback-user" {
		t.Fatalf("negated host = %+v, want only the Host * fallback", got)
	}
	got = sshConfigLookup("api.example.com")
	if got.hostName != "api.example.com" || got.port != 2222 || got.user != "webuser" {
		t.Fatalf("wildcard host = %+v", got)
	}
	if !sshHostMatches("*.example.com !bad.example.com", "api.example.com") {
		t.Fatal("api.example.com should match *.example.com")
	}
	if sshHostMatches("*.example.com !bad.example.com", "bad.example.com") {
		t.Fatal("bad.example.com should be excluded by !")
	}
}

func TestRunSSHRefusesUntrustedHost(t *testing.T) {
	srv := newTestSSHServer(t, "alice")
	home := writeTestSSHHome(t, srv)
	host, _, _ := net.SplitHostPort(srv.addr)
	// A known_hosts with a different key must refuse the host.
	other := newTestSSHServer(t, "alice")
	line := knownhosts.Line([]string{knownhosts.Normalize(srv.addr)}, other.hostSigner.PublicKey()) + "\n"
	if err := os.WriteFile(filepath.Join(home, ".ssh", "known_hosts"), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := RunSSH(context.Background(), SSHInput{Host: "alice@" + host, Port: sshPort(t, srv.addr), Command: "echo hi"})
	if err == nil || !strings.Contains(err.Error(), "host key check failed") {
		t.Fatalf("err = %v, want a host key failure", err)
	}
	// Without any known_hosts file the call is refused with the hint.
	if err := os.Remove(filepath.Join(home, ".ssh", "known_hosts")); err != nil {
		t.Fatal(err)
	}
	_, err = RunSSH(context.Background(), SSHInput{Host: "alice@" + host, Port: sshPort(t, srv.addr), Command: "echo hi"})
	if err == nil || !strings.Contains(err.Error(), "known_hosts") {
		t.Fatalf("err = %v, want a missing known_hosts hint", err)
	}
}

func TestRunSSHNeedsAKey(t *testing.T) {
	srv := newTestSSHServer(t, "alice")
	home := writeTestSSHHome(t, srv)
	if err := os.Remove(filepath.Join(home, ".ssh", "id_ed25519")); err != nil {
		t.Fatal(err)
	}
	host, _, _ := net.SplitHostPort(srv.addr)
	_, err := RunSSH(context.Background(), SSHInput{Host: "alice@" + host, Port: sshPort(t, srv.addr), Command: "echo hi"})
	if err == nil || !strings.Contains(err.Error(), "no SSH key found") {
		t.Fatalf("err = %v, want a no-key error", err)
	}
}

func TestRunSSHTimeout(t *testing.T) {
	srv := newTestSSHServer(t, "alice")
	writeTestSSHHome(t, srv)
	host, _, _ := net.SplitHostPort(srv.addr)
	start := time.Now()
	out, err := RunSSH(context.Background(), SSHInput{
		Host:     "alice@" + host,
		Port:     sshPort(t, srv.addr),
		Command:  "sleep",
		TimeoutS: 1,
	})
	if err != nil {
		t.Fatalf("RunSSH: %v", err)
	}
	if !strings.Contains(out, "[timeout]") {
		t.Fatalf("output = %q, want a timeout notice", out)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("the timeout took %s, want about a second", elapsed)
	}
}

func TestResolveSSHRejectsEmptyHost(t *testing.T) {
	if _, err := resolveSSH("  ", 0, ""); err == nil {
		t.Fatal("an empty host should be rejected")
	}
	if _, err := RunSSH(context.Background(), SSHInput{Host: "alice@example.com", Command: "  "}); err == nil {
		t.Fatal("an empty command should be rejected")
	}
}

// TestSSHIdentityFileMustBeInSSHDir checks an identity_file argument cannot
// point at a private key outside ~/.ssh, including through a link.
func TestSSHIdentityFileMustBeInSSHDir(t *testing.T) {
	srv := newTestSSHServer(t, "alice")
	home := writeTestSSHHome(t, srv)
	host, _, _ := net.SplitHostPort(srv.addr)
	outside := filepath.Join(t.TempDir(), "id_ed25519")
	block, err := ssh.MarshalPrivateKey(srv.clientPrivate, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outside, pem.EncodeToMemory(block), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = RunSSH(context.Background(), SSHInput{
		Host: "alice@" + host, Port: sshPort(t, srv.addr), Command: "echo hi", IdentityFile: outside,
	})
	if err == nil || !strings.Contains(err.Error(), "inside ~/.ssh") {
		t.Fatalf("err = %v, want an identity_file outside ~/.ssh to be refused", err)
	}
	if _, err := resolveSSH("alice@"+host, 0, outside); err == nil {
		t.Fatal("resolveSSH accepted a key outside ~/.ssh")
	}
	link := filepath.Join(home, ".ssh", "linked")
	if err := os.Symlink(outside, link); err == nil {
		if _, err := resolveSSH("alice@"+host, 0, link); err == nil {
			t.Fatal("resolveSSH accepted a link to a key outside ~/.ssh")
		}
	}
	inside := filepath.Join(home, ".ssh", "id_ed25519")
	if _, err := resolveSSH("alice@"+host, 0, inside); err != nil {
		t.Fatalf("resolveSSH refused a key inside ~/.ssh: %v", err)
	}
}

// TestDialSSHHandshakeHasDeadline checks a server that accepts TCP and never
// answers the SSH handshake cannot hang a call, with or without a context
// deadline.
func TestDialSSHHandshakeHasDeadline(t *testing.T) {
	srv := newTestSSHServer(t, "alice")
	writeTestSSHHome(t, srv)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	t.Cleanup(func() {
		close(done)
		_ = ln.Close()
	})
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				<-done
				_ = c.Close()
			}()
		}
	}()
	_, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatal(err)
	}
	target := sshTarget{host: "127.0.0.1", user: "alice", port: port}

	start := time.Now()
	if _, err := dialSSHTimeout(context.Background(), target, 300*time.Millisecond); err == nil {
		t.Fatal("the handshake with a silent server succeeded")
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("the internal handshake deadline took %s, want about 300ms", d)
	}

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(150 * time.Millisecond)
		cancel()
	}()
	start = time.Now()
	if _, err := dialSSH(ctx, target); err == nil {
		t.Fatal("the cancelled handshake succeeded")
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("cancelling the handshake took %s, want about 150ms", d)
	}
}

// TestRunSSHOutputKeepsFullText checks RunSSHOutput returns the whole remote
// output while RunSSH cuts the middle at the model's cap.
func TestRunSSHOutputKeepsFullText(t *testing.T) {
	srv := newTestSSHServer(t, "alice")
	writeTestSSHHome(t, srv)
	host, _, _ := net.SplitHostPort(srv.addr)
	command := strings.Repeat("x", DefaultOutputMaxChars+500)
	in := SSHInput{Host: "alice@" + host, Port: sshPort(t, srv.addr), Command: command}

	full, err := RunSSHOutput(context.Background(), in)
	if err != nil {
		t.Fatalf("RunSSHOutput: %v", err)
	}
	if strings.Contains(full, "characters omitted") {
		t.Fatalf("RunSSHOutput cut the output: %d chars", len(full))
	}
	if !strings.Contains(full, command) {
		t.Fatalf("RunSSHOutput lost the remote text (%d chars)", len(full))
	}

	capped, err := RunSSH(context.Background(), in)
	if err != nil {
		t.Fatalf("RunSSH: %v", err)
	}
	if !strings.Contains(capped, "characters omitted") {
		t.Fatalf("RunSSH did not cut the long output: %d chars", len(capped))
	}
}
