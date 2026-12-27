package app

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"yy/internal/resilience"
)

// TestDeadLetterPanelShowsUnfinishedActions checks the chat's unfinished
// actions panel: hidden with no dead letters, its header appears once one is
// recorded, the details (tool and reason) show after expanding, and hiding it
// removes it for the chat.
func TestDeadLetterPanelShowsUnfinishedActions(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "hello")
	waitTurnDone(t, tt, a, 2)
	if fm.requests() != 1 {
		t.Fatalf("model requests = %d, want 1", fm.requests())
	}
	header := fmt.Sprintf(tr("Unfinished actions (%d)", "未完成动作（%d）"), 1)
	if strings.Contains(strings.Join(tt.Texts(), "\n"), header) {
		t.Fatal("the panel is shown with no dead letters")
	}
	led, err := resilience.OpenLedger(filepath.Join(a.cur.store.Dir(), "sideeffects.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if err := led.DeadLetter(resilience.Entry{At: time.Now(), CallID: "c1", Tool: "bash", Reason: "an earlier run started this call and its outcome is unknown"}); err != nil {
		t.Fatal(err)
	}
	if err := led.Close(); err != nil {
		t.Fatal(err)
	}
	a.refreshDeadLetters()
	tt.Frame()
	texts := strings.Join(tt.Texts(), "\n")
	if !strings.Contains(texts, header) {
		t.Fatalf("the unfinished-actions panel is missing: %q", texts)
	}
	if strings.Contains(texts, "outcome is unknown") {
		t.Fatalf("the details are shown before the header is expanded: %q", texts)
	}
	a.dead.open.Set(true)
	tt.Frame()
	texts = strings.Join(tt.Texts(), "\n")
	for _, want := range []string{"bash", "outcome is unknown"} {
		if !strings.Contains(texts, want) {
			t.Fatalf("details missing %q: %q", want, texts)
		}
	}
	a.dead.dismiss.Set(a.cur.id)
	tt.Frame()
	if strings.Contains(strings.Join(tt.Texts(), "\n"), header) {
		t.Fatal("the panel stayed after being hidden")
	}
}

// TestUnfinishedDeadLettersSkipsSchemaRejections checks a dead letter kept
// for an argument schema rejection (a call that never ran) is left out of the
// panel, while a real uncertain outcome stays.
func TestUnfinishedDeadLettersSkipsSchemaRejections(t *testing.T) {
	entries := []resilience.Entry{
		{CallID: "c1", Tool: "bash", Reason: `side-effecting call failed transiently and was not retried: Error: validation error: validating root: unexpected additional properties ["timeout"]`},
		{CallID: "c2", Tool: "read_file", Reason: "read-only call failed transiently after retries: Error: validation error: validating root: missing required property \"path\""},
		{CallID: "c3", Tool: "bash", Reason: "an earlier run started this call and its outcome is unknown"},
	}
	got := unfinishedDeadLetters(entries)
	if len(got) != 1 || got[0].CallID != "c3" {
		t.Fatalf("unfinishedDeadLetters = %+v, want only c3", got)
	}
}
