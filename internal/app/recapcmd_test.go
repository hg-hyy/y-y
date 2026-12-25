package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestRecapCommandSummarizesChat checks /recap answers locally with the
// question and reply counts and the questions asked, without calling the
// model.
func TestRecapCommandSummarizesChat(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t, modelTurn{text: "one"}, modelTurn{text: "two"})
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), nil)
	sendPrompt(t, tt, "first question")
	waitTurnDone(t, tt, a, 2)
	sendPrompt(t, tt, "second question")
	waitTurnDone(t, tt, a, 4)
	before := fm.requests()

	a.recapCommand("/recap")
	if got := fm.requests(); got != before {
		t.Fatalf("recap called the model: %d requests, want %d", got, before)
	}
	recap := lastReplyText(a)
	wantCount := fmt.Sprintf(tr("%d questions, %d replies", "%d 个提问，%d 条回复"), 2, 2)
	if !strings.Contains(recap, wantCount) {
		t.Fatalf("recap = %q, want %q", recap, wantCount)
	}
	if !strings.Contains(recap, "first question") || !strings.Contains(recap, "second question") {
		t.Fatalf("recap = %q, want the first and last questions", recap)
	}
}

// TestRecapCommandEmptyChat checks /recap on a chat with no messages says so.
func TestRecapCommandEmptyChat(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	a.recapCommand("/recap")
	if got, want := lastReplyText(a), tr("Nothing to recap yet: this chat has no messages.", "还没有可回顾的内容：当前聊天没有消息。"); got != want {
		t.Fatalf("empty recap = %q, want %q", got, want)
	}
}

// TestClipRecapText checks a long question is flattened to one line and cut.
func TestClipRecapText(t *testing.T) {
	long := strings.Repeat("word ", 40)
	got := clipRecapText("line one\nline two   " + long)
	if strings.Contains(got, "\n") || !strings.HasSuffix(got, "…") {
		t.Fatalf("clipRecapText = %q, want one line ending in an ellipsis", got)
	}
	if r := []rune(got); len(r) != recapMaxText+1 {
		t.Fatalf("clipRecapText = %d runes, want %d", len(r), recapMaxText+1)
	}
}
