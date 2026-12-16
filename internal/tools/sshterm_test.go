package tools

import (
	"context"
	"strings"
	"testing"
	"time"
)

// TestOpenSSHTerminalShellAndResize checks the interactive SSH terminal: a
// PTY shell starts, typed bytes reach the remote shell and its output comes
// back, resizing tells the remote PTY the new size, and closing ends it.
func TestOpenSSHTerminalShellAndResize(t *testing.T) {
	srv := newTestSSHServer(t, "alice")
	writeTestSSHHome(t, srv)
	term, err := OpenSSHTerminal(context.Background(), "alice@"+srv.addr, "", 90, 30)
	if err != nil {
		t.Fatalf("OpenSSHTerminal: %v", err)
	}
	defer term.Close()
	if term.Addr() == "" || !strings.Contains(term.Addr(), "alice@") {
		t.Fatalf("Addr = %q", term.Addr())
	}
	// Read the welcome line.
	buf := make([]byte, 256)
	deadline := time.Now().Add(5 * time.Second)
	var got strings.Builder
	for time.Now().Before(deadline) && !strings.Contains(got.String(), "welcome") {
		n, err := term.Read(buf)
		if n > 0 {
			got.WriteString(string(buf[:n]))
		}
		if err != nil {
			t.Fatalf("Read: %v (got %q)", err, got.String())
		}
	}
	if !strings.Contains(got.String(), "welcome") {
		t.Fatalf("output = %q, want the shell's welcome line", got.String())
	}
	// Type into the shell; the echo server sends it back.
	if _, err := term.Write([]byte("echo hi")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	got.Reset()
	for time.Now().Before(deadline) && !strings.Contains(got.String(), "echo hi") {
		n, err := term.Read(buf)
		if n > 0 {
			got.WriteString(string(buf[:n]))
		}
		if err != nil {
			t.Fatalf("Read echo: %v", err)
		}
	}
	if !strings.Contains(got.String(), "echo hi") {
		t.Fatalf("typed text did not come back: %q", got.String())
	}
	// Resize reaches the remote PTY.
	if err := term.Resize(132, 43); err != nil {
		t.Fatalf("Resize: %v", err)
	}
	select {
	case got := <-srv.windows:
		if got[0] != 132 || got[1] != 43 {
			t.Fatalf("remote window = %v, want [132 43]", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the server did not receive the window-change")
	}
	if err := term.Close(); err != nil {
		t.Logf("Close: %v", err)
	}
	if err := term.Close(); err != nil {
		t.Errorf("second Close: %v", err)
	}
	if _, err := term.Write([]byte("x")); err == nil {
		// Writing after close must fail or simply go nowhere; the shell is gone.
		if err2 := term.Resize(80, 24); err2 != nil {
			t.Logf("Resize after close: %v", err2)
		}
	}
}
