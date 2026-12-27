package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// twoModelProjectApp builds an app in a project chat with two configured
// models that share one fake endpoint: model-a on m1 (active) and model-b
// on m2.
func twoModelProjectApp(t *testing.T, dir, baseURL string) (*app, *ui.Tester) {
	t.Helper()
	// projectAppWithEdit does not isolate the profile itself: without this
	// the chats these tests save land in the shared test home and show up in
	// the sidebar tests that run after them.
	isolateHome(t)
	trusted := true
	return projectAppWithEdit(t, dir, baseURL, &trusted, func(c *config) {
		c.Provider, c.API, c.BaseURL, c.Model, c.APIKey = "", "", "", "", ""
		c.ActiveModel = "m1"
		c.Models = []modelEntry{
			{ID: "m1", Provider: "openai", API: "chat", BaseURL: baseURL, Model: "model-a", APIKey: "sk-a"},
			{ID: "m2", Provider: "openai", API: "chat", BaseURL: baseURL, Model: "model-b", APIKey: "sk-b"},
		}
	})
}

// waitModel frames the window until the active model is want.
func waitModel(t *testing.T, tt *ui.Tester, a *app, want string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if a.cfg.Model == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("model = %q (active %q), want %q", a.cfg.Model, a.cfg.ActiveModel, want)
}

// turnsContain reports whether any turn of the chat holds want in its text.
func turnsContain(a *app, want string) bool {
	for _, t := range a.turns.Peek() {
		if strings.Contains(t.text.Peek(), want) {
			return true
		}
	}
	return false
}

// TestModelSwitchWhileRunningAppliesAfterTurn asks for another model with
// /model while a run streams: the run keeps the old model to the end, the
// switch is queued, and the next turn talks to the new model.
func TestModelSwitchWhileRunningAppliesAfterTurn(t *testing.T) {
	dir := t.TempDir()
	gate := make(chan struct{})
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer", gate: gate},
		modelTurn{text: "second answer"},
	)
	a, tt := twoModelProjectApp(t, dir, baseURL)
	if a.cfg.Model != "model-a" || a.cfg.ActiveModel != "m1" || a.modelName.Peek() != "model-a" {
		t.Fatalf("starting model = %+v", a.cfg)
	}
	sendPrompt(t, tt, "hello")
	waitRequests(t, tt, fm, 1)
	if !a.busy.Peek() || a.cur == nil {
		t.Fatal("the first run is not in flight")
	}

	typeEnter(t, tt, "/model model-b")
	tt.Frame()
	if a.cfg.Model != "model-a" || a.cfg.ActiveModel != "m1" || a.modelName.Peek() != "model-a" {
		t.Fatalf("the model changed while a run was in flight: %+v", a.cfg)
	}
	if a.cur.pendingModel != "model-b" {
		t.Fatalf("queued switch = %q, want model-b", a.cur.pendingModel)
	}
	if !turnsContain(a, "the switch applies when the run in flight finishes") {
		t.Fatalf("no queued-switch notice: %q", tt.Texts())
	}

	close(gate)
	waitTurnDone(t, tt, a, 2)
	waitModel(t, tt, a, "model-b")
	if a.cfg.ActiveModel != "m2" || a.modelName.Peek() != "model-b" {
		t.Fatalf("after the run: model = %+v, shown %q", a.cfg, a.modelName.Peek())
	}
	if a.cur.pendingModel != "" {
		t.Fatalf("the queued switch was not cleared: %q", a.cur.pendingModel)
	}
	if turns := a.turns.Peek(); len(turns) < 2 || !strings.Contains(turns[1].text.Peek(), "first answer") {
		t.Fatalf("the first reply = %q", lastReplyText(a))
	}

	before := len(a.turns.Peek())
	sendPrompt(t, tt, "again")
	waitTurnDone(t, tt, a, before+2)
	waitRequests(t, tt, fm, 2)
	if got := fm.bodyAt(0)["model"]; got != "model-a" {
		t.Fatalf("first request model = %v, want model-a", got)
	}
	if got := fm.bodyAt(1)["model"]; got != "model-b" {
		t.Fatalf("second request model = %v, want model-b", got)
	}
	if got := lastReplyText(a); !strings.Contains(got, "second answer") {
		t.Fatalf("second reply = %q", got)
	}
}

// TestModelSwitchWhileRunningQueuesMenuPickAndNewName checks a menu pick and
// a new model name both queue while running, a refused switch queues nothing,
// and the last asked switch is the one applied after the turn.
func TestModelSwitchWhileRunningQueuesMenuPickAndNewName(t *testing.T) {
	dir := t.TempDir()
	gate := make(chan struct{})
	fm, baseURL := newFakeModel(t, modelTurn{text: "slow answer", gate: gate})
	a, tt := twoModelProjectApp(t, dir, baseURL)
	sendPrompt(t, tt, "hello")
	waitRequests(t, tt, fm, 1)

	if a.useModelID("m1") || a.useModel("model-a") || a.useModelID("nope") {
		t.Fatal("switching to the active or an unknown model was accepted")
	}
	if a.cur.pendingModel != "" {
		t.Fatalf("a refused switch was queued: %q", a.cur.pendingModel)
	}
	if !a.useModelID("m2") {
		t.Fatal("the switch to m2 was refused while running")
	}
	tt.Frame()
	if !tt.HasText("switches when the current run finishes") {
		t.Fatalf("no queued-switch toast: %q", tt.Texts())
	}
	if a.cur.pendingModel != "m2" || a.cfg.Model != "model-a" {
		t.Fatalf("pending %q, model %q", a.cur.pendingModel, a.cfg.Model)
	}
	if !a.useModel("model-c") || a.cur.pendingModel != "model-c" {
		t.Fatalf("new model name not queued: %q", a.cur.pendingModel)
	}
	close(gate)
	waitTurnDone(t, tt, a, 2)
	waitModel(t, tt, a, "model-c")
	if a.cfg.Model != "model-c" || a.modelName.Peek() != "model-c" || a.chatModelID(a.cur) != a.cfg.ActiveModel {
		t.Fatalf("after the run: model %q, shown %q, chat model %q", a.cfg.Model, a.modelName.Peek(), a.chatModelID(a.cur))
	}
	// The new name cloned the chat's entry instead of editing it: the
	// original entry keeps model-a for other chats.
	if e, ok := a.cfgCopy().modelByID("m1"); !ok || e.Model != "model-a" {
		t.Fatalf("the chat's old entry was edited: %+v", e)
	}
}
