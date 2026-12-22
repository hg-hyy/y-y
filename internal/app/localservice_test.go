package app

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestLocalServiceOf reads the local address a background command starts a
// server on, and finds none when the command names no local port.
func TestLocalServiceOf(t *testing.T) {
	cases := []struct {
		command string
		port    string
		url     string
	}{
		{"npx vite --port 5173 --strictPort", "5173", ""},
		{"npm run dev -- --port=3000", "3000", ""},
		{"python -m http.server -p 8000", "8000", ""},
		{"PORT=4321 npm start", "4321", ""},
		{"npm run dev -- --host localhost:5173", "5173", "http://localhost:5173/"},
		{"open http://127.0.0.1:5173/app?x=1", "5173", "http://127.0.0.1:5173/app?x=1"},
		{"echo http://localhost:8080", "8080", "http://localhost:8080/"},
		{"curl https://example.com:443/", "", ""},
		{"echo hello", "", ""},
		{"npx vite --port 99999", "", ""},
	}
	for _, c := range cases {
		svc := localServiceOf(c.command)
		if c.port == "" {
			if svc != nil {
				t.Errorf("localServiceOf(%q) = %+v, want nil", c.command, svc)
			}
			continue
		}
		if svc == nil {
			t.Errorf("localServiceOf(%q) = nil, want port %s", c.command, c.port)
			continue
		}
		if svc.port != c.port || svc.url != c.url {
			t.Errorf("localServiceOf(%q) = %+v, want port %s url %q", c.command, svc, c.port, c.url)
		}
	}
}

// listenLocal starts a TCP listener on a free loopback port and returns the
// port and a stop function.
func listenLocal(t *testing.T) (string, func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("no loopback listener: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			_ = conn.Close()
		}
	}()
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	return port, func() { _ = ln.Close() }
}

// TestWatchLocalServiceOpensPage waits for the local server a background
// command names and opens its page in the panel's web tab once it answers.
func TestWatchLocalServiceOpensPage(t *testing.T) {
	isolateProfile(t)
	port, _ := listenLocal(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	a.panel.Set(false)
	a.panelTab.Set(tabFiles)
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go a.watchLocalService(ctx, 1, "npx vite --port "+port+" --strictPort")
	want := "http://127.0.0.1:" + port + "/"
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if a.webAddr.Peek() == want && a.panelTab.Peek() == tabWeb {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	tt.Frame()
	if a.webAddr.Peek() != want {
		t.Fatalf("web address = %q, want %q", a.webAddr.Peek(), want)
	}
	if a.panelTab.Peek() != tabWeb || !a.panel.Peek() {
		t.Fatalf("panel tab = %v open = %v, want the web tab open", a.panelTab.Peek(), a.panel.Peek())
	}
}

// TestWatchLocalServiceStaysClosedAfterStop checks a stopped task opens
// nothing, even when its server is already listening.
func TestWatchLocalServiceStaysClosedAfterStop(t *testing.T) {
	isolateProfile(t)
	port, _ := listenLocal(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	a.panel.Set(true)
	a.panelTab.Set(tabFiles)
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	a.watchLocalService(ctx, 1, "npx vite --port "+port)
	time.Sleep(2 * localServicePoll)
	tt.Frame()
	if got := a.webAddr.Peek(); got != "" {
		t.Fatalf("a stopped task opened %q", got)
	}
	if a.panelTab.Peek() != tabFiles {
		t.Fatalf("panel tab = %v, want it left on files", a.panelTab.Peek())
	}
}

// TestProbeLocalServiceFindsNothingOnAClosedPort checks a port nothing
// listens on does not answer.
func TestProbeLocalServiceFindsNothingOnAClosedPort(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("no loopback listener: %v", err)
	}
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	_ = ln.Close()
	if page := probeLocalService(&localService{port: port}); page != "" {
		t.Fatalf("probe on a closed port answered %q", page)
	}
}
