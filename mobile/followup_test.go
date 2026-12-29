package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"yy/internal/remoteclient"
	"yy/internal/shown"
)

// TestPhoneHidesFollowUpMarker checks a reply carrying the follow-up block
// shows only the reply on the phone: neither the streaming text event nor a
// transcript read leaks the marker or the suggested steps, and the copy menu
// copies the reply alone.
func TestPhoneHidesFollowUpMarker(t *testing.T) {
	reply := "Here is the fix.\n\n" + shown.FollowUpMarker + "\n- Run the tests\n- Commit the change"

	// A live text event from the desktop stores the raw stream; the view
	// shows the reply without the follow-up block.
	a := newApp()
	tt := ui.NewTester(a.view, 420, 800)
	defer tt.Close()
	a.screen.Set("chat")
	a.sessionTitle.Set("My chat")
	tt.Frame()
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventUser, Text: "fix it"})
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventStatus, Phase: "running", Text: "yy 正在处理…"})
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventText, Text: reply})
	tt.Frame()
	if !tt.HasText("Here is the fix.") {
		t.Fatalf("reply text missing: %q", tt.Texts())
	}
	if tt.HasText(shown.FollowUpMarker) || tt.HasText("Run the tests") || tt.HasText("Commit the change") {
		t.Fatalf("follow-up block showed on the phone: %q", tt.Texts())
	}
	ls := a.lines.Peek()
	if len(ls) == 0 || lineText(ls[len(ls)-1]) != "Here is the fix." {
		t.Fatalf("line text = %+v, want the reply only", ls)
	}

	// A transcript read rebuilds lines without the block too.
	lines := linesFromMessages([]remoteclient.Message{
		{Role: "user", Text: "fix it"},
		{Role: "assistant", Text: reply},
	})
	if len(lines) != 2 || lines[1].kind != "yy" || strings.Contains(lines[1].text, shown.FollowUpMarker) || strings.Contains(lines[1].text, "Run the tests") {
		t.Fatalf("transcript lines = %+v", lines)
	}
	if lines[1].text != "Here is the fix." {
		t.Fatalf("transcript reply = %q", lines[1].text)
	}
}
