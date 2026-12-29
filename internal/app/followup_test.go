package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestSplitFollowUps checks the trailing block after the marker splits
// off as up to three suggestions, and a reply without the marker comes
// back unchanged.
func TestSplitFollowUps(t *testing.T) {
	text := "Here is the fix.\n\n" + followUpMarker + "\n- Run the tests\n- Commit the change\n- Push the branch\n- A fourth one\n"
	clean, items := splitFollowUps(text)
	if clean != "Here is the fix." {
		t.Fatalf("clean text = %q", clean)
	}
	if len(items) != followUpMax || items[0] != "Run the tests" || items[2] != "Push the branch" {
		t.Fatalf("items = %q", items)
	}
	plain := "No suggestions here."
	if got, items := splitFollowUps(plain); got != plain || items != nil {
		t.Fatalf("a reply without the marker changed: %q %q", got, items)
	}
}

// TestFollowUpsPromptOnlyWhenOn checks the follow-up note joins the
// instructions only when the setting is on; off leaves them untouched.
func TestFollowUpsPromptOnlyWhenOn(t *testing.T) {
	isolateHome(t)
	const path = `C:\tmp\sessions\s1\transcript.json`
	off := newTestApp(t, config{BaseURL: "http://127.0.0.1:1/v1", APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	on := newTestApp(t, config{BaseURL: "http://127.0.0.1:1/v1", APIKey: "test", Model: "m", Theme: "dark", Approval: "auto", FollowUps: boolPtr(true)})
	if strings.Contains(off.instructions(path), followUpMarker) {
		t.Fatal("the default instructions carry the follow-up note")
	}
	if got, want := on.instructions(path), off.instructions(path)+"\n\n"+followUpNote; got != want {
		t.Fatalf("follow-up instructions:\n%s\nwant:\n%s", got, want)
	}
}

// TestFollowUpsStripAndButtons checks a reply with the feature on never
// shows the marker block, whether it is streaming or finished, shows each
// suggestion as a button once finished, and a click puts the suggestion in
// the composer.
func TestFollowUpsStripAndButtons(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark", FollowUps: boolPtr(true)})
	seedConversation(a, true)
	reply := shortReply(a)
	full := "Here is the fix.\n\n" + followUpMarker + "\n- Run the tests\n- Commit the change"
	reply.text.Set(full)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	if got := a.replyPlain(reply); got != "Here is the fix." {
		t.Fatalf("a streaming reply kept the follow-up block: %q", got)
	}
	if tt.HasText(followUpMarker) || tt.HasText("Run the tests") {
		t.Fatalf("the streaming reply showed the follow-up block: %q", tt.Texts())
	}
	reply.done.Set(true)
	tt.Frame()
	if got := a.replyPlain(reply); got != "Here is the fix." {
		t.Fatalf("finished reply text = %q", got)
	}
	if tt.HasText(followUpMarker) {
		t.Fatalf("the marker still shows: %q", tt.Texts())
	}
	if !tt.HasText("Run the tests") || !tt.HasText("Commit the change") {
		t.Fatalf("the suggestions did not show: %q", tt.Texts())
	}
	if err := tt.Click("Run the tests"); err != nil {
		t.Fatalf("click a suggestion: %v", err)
	}
	tt.Frame()
	if got := a.draft.Peek(); got != "Run the tests" {
		t.Fatalf("the composer holds %q, want the suggestion", got)
	}
}

// TestFollowUpsOffHidesBlockWithoutButtons checks the default window never
// shows the follow-up block either: the setting only decides whether the
// suggestions also appear as buttons.
func TestFollowUpsOffHidesBlockWithoutButtons(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(a, false)
	reply := shortReply(a)
	full := "Here is the fix.\n\n" + followUpMarker + "\n- Run the tests"
	reply.text.Set(full)
	reply.done.Set(true)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	if got := a.replyPlain(reply); got != "Here is the fix." {
		t.Fatalf("off reply text = %q, want the follow-up block stripped", got)
	}
	if tt.HasText(followUpMarker) {
		t.Fatalf("the marker shows with the feature off: %q", tt.Texts())
	}
	if items := a.followUpItems(reply); len(items) != 0 {
		t.Fatalf("follow-up buttons with the feature off: %q", items)
	}
}
