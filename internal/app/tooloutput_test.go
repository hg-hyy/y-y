package app

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"yy/internal/tools"
)

// TestSSHLongOutputSaved runs the ssh tool against an in-process SSH server
// whose answer is longer than the model's cap: the model sees the capped
// output with the omission marker and the complete output is saved under the
// chat's outputs folder.
func TestSSHLongOutputSaved(t *testing.T) {
	dir := t.TempDir()
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := projectApp(t, dir, baseURL)
	tt.Frame()
	srv := newSFTPTestServer(t, "alice")
	host, portText, err := net.SplitHostPort(srv.addr)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}
	command := strings.Repeat("x", tools.DefaultOutputMaxChars+500)
	ctx := context.WithValue(context.Background(), runKey{}, &runContext{
		sessionID: a.cur.sid, root: dir, turn: 1,
	})
	out, err := a.runSSH(ctx, tools.SSHInput{Host: "alice@" + host, Port: port, Command: command})
	if err != nil {
		t.Fatalf("runSSH: %v", err)
	}
	if !strings.Contains(out, "characters omitted") {
		t.Fatalf("the ssh result is not capped: %d chars", len(out))
	}
	path := savedOutputPath(t, out)
	if !strings.Contains(path, string(filepath.Separator)+"outputs"+string(filepath.Separator)) {
		t.Fatalf("saved output path = %q, want it under the chat's outputs folder", path)
	}
	if !strings.HasPrefix(filepath.Base(path), "ssh-turn-0001-") {
		t.Fatalf("saved output name = %q, want an ssh output", filepath.Base(path))
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("saved ssh output cannot be read: %v", err)
	}
	if !strings.Contains(string(raw), command) {
		t.Fatalf("saved ssh output lost the remote text (%d bytes)", len(raw))
	}
}
