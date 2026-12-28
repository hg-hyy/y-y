package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"

	"yy/internal/remote"
	"yy/internal/transcript"
)

// TestSessionsPollFindsDesktopChat checks the chat list on the phone picks
// up a chat started on the desktop while the list stays on screen, without a
// pull or a tap on 刷新.
func TestSessionsPollFindsDesktopChat(t *testing.T) {
	home := t.TempDir()
	for _, k := range []string{"USERPROFILE", "HOME", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME", "XDG_CACHE_HOME"} {
		t.Setenv(k, home)
	}
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	ws := t.TempDir()
	srv, err := remote.New(remote.Options{
		Listen:      "127.0.0.1:0",
		Workspace:   ws,
		DevicesPath: filepath.Join(t.TempDir(), "devices.json"),
		Host:        testHost{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Stop()

	a := newApp()
	a.fAddr.Set("http://" + srv.Listening())
	code, _, _ := srv.PairingInfo()
	a.fCode.Set(code)
	a.fName.Set("test phone")
	a.doPair()
	waitFor(t, "pairing", func() bool { return a.client() != nil && a.screen.Peek() == "sessions" })
	waitFor(t, "first list load", func() bool { return !a.refreshing.Peek() })
	if len(a.sessions.Peek()) != 0 {
		t.Fatalf("sessions before the desktop chat = %+v", a.sessions.Peek())
	}

	// The desktop starts a chat in the workspace: the next quiet poll lists it.
	dir, err := transcript.SessionDir("desk-1")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := transcript.WriteMeta(dir, transcript.Meta{Title: "Started on desktop", Cwd: ws, Turn: 1}); err != nil {
		t.Fatal(err)
	}
	a.pollSessionsOnce()
	waitFor(t, "polled chat", func() bool {
		for _, s := range a.sessions.Peek() {
			if s.ID == "desk-1" && s.Title == "Started on desktop" {
				return true
			}
		}
		return false
	})
	if a.status.Peek() != "" {
		t.Fatalf("a quiet poll left a status: %q", a.status.Peek())
	}
}
