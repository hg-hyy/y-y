package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// longPress holds a finger on the point where s shows for longer than the
// long-press delay, then lifts it, and frames the result.
func longPress(t *testing.T, tt *ui.Tester, s string) {
	t.Helper()
	r, ok := tt.Find(s)
	if !ok {
		t.Fatalf("no element showing %q: %q", s, tt.Texts())
	}
	p := r.Center()
	tt.FingerDown(p)
	tt.Advance(600 * time.Millisecond)
	tt.FingerUp(p)
	tt.Advance(32 * time.Millisecond)
}

// TestLongPressMessageMenu checks a long press on a chat message on the
// phone opens the message menu, drawing it in the window: copying a
// message puts it on the clipboard and says so, and quoting a reply adds
// it to the composer as a Markdown quote.
func TestLongPressMessageMenu(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 420, 800)
	defer tt.Close()
	tt.Frame()
	a.screen.Set("chat")
	a.sessionTitle.Set("My chat")
	a.lines.Set([]chatLine{
		{kind: "user", text: "hello from the phone"},
		{kind: "yy", text: "reply from the desktop"},
	})
	tt.Frame()

	longPress(t, tt, "hello from the phone")
	if !tt.HasText("复制") || !tt.HasText("引用到输入框") {
		t.Fatalf("a long press on a message shows no menu: %q", tt.Texts())
	}
	if err := tt.Click("复制"); err != nil {
		t.Fatalf("press 复制: %v", err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != "hello from the phone" {
		t.Fatalf("clipboard after 复制 = %q", got)
	}

	longPress(t, tt, "reply from the desktop")
	if err := tt.Click("引用到输入框"); err != nil {
		t.Fatalf("press 引用到输入框: %v", err)
	}
	tt.Frame()
	if got := a.draft.Peek(); !strings.HasPrefix(got, "> reply from the desktop\n") {
		t.Fatalf("draft after 引用到输入框 = %q, want a quoted reply", got)
	}
}
