package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// sideModelApp is a project chat with two configured models sharing one fake
// endpoint: model-a on m1 (active) and model-b on m2. edit may set the side
// model before the app starts.
func sideModelApp(t *testing.T, dir, baseURL string, edit func(*config)) (*app, *ui.Tester) {
	t.Helper()
	isolateProfile(t)
	trusted := true
	return projectAppWithEdit(t, dir, baseURL, &trusted, func(c *config) {
		c.Provider, c.API, c.BaseURL, c.Model, c.APIKey = "", "", "", "", ""
		c.ActiveModel = "m1"
		c.Models = []modelEntry{
			{ID: "m1", Provider: "openai", API: "chat", BaseURL: baseURL, Model: "model-a", APIKey: "sk-a"},
			{ID: "m2", Provider: "openai", API: "chat", BaseURL: baseURL, Model: "model-b", APIKey: "sk-b"},
		}
		if edit != nil {
			edit(c)
		}
	})
}

// waitSideModel frames the window until the configured side model is want.
func waitSideModel(t *testing.T, tt *ui.Tester, a *app, want string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if a.cfgCopy().SideModel == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("side model = %q, want %q", a.cfgCopy().SideModel, want)
}

// TestSideChatUsesConfiguredSideModel checks a new side chat uses the
// configured side model instead of the main chat's model, while the main
// chat and the default for new main chats keep model-a.
func TestSideChatUsesConfiguredSideModel(t *testing.T) {
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "main answer"},
		modelTurn{text: "side answer"},
	)
	a, tt := sideModelApp(t, dir, baseURL, func(c *config) { c.SideModel = "m2" })
	main := a.cur
	if main == nil || a.chatModelID(main) != "m1" {
		t.Fatalf("main chat model = %q, want m1", a.chatModelID(main))
	}
	if cfg := a.cfgCopy(); cfg.ActiveModel != "m1" || cfg.SideModel != "m2" {
		t.Fatalf("config active=%q side=%q, want m1 / m2", cfg.ActiveModel, cfg.SideModel)
	}
	sendPrompt(t, tt, "fix the login bug")
	waitTurnDone(t, tt, a, 2)
	if got := fm.bodyAt(0)["model"]; got != "model-a" {
		t.Fatalf("main request model = %v, want model-a", got)
	}

	a.sideCommand("/side", "why does the test fail?")
	if a.cur != main {
		t.Fatalf("the side chat took the main chat's place: %+v", a.cur)
	}
	side := a.sideFor(main)
	if side == nil || !side.side {
		t.Fatalf("side chat did not open: %+v", side)
	}
	if side.sideParent != main.id {
		t.Fatalf("side parent = %d, want %d", side.sideParent, main.id)
	}
	if side.modelID != "m2" || a.chatModelID(side) != "m2" || a.ensureSidePane().model.Peek() != "model-b" {
		t.Fatalf("side model = %q (%q, shown %q), want m2 / model-b", side.modelID, a.chatModelID(side), a.ensureSidePane().model.Peek())
	}
	if got := a.modelName.Peek(); got != "model-a" {
		t.Fatalf("the main chat's model label changed to %q, want model-a", got)
	}
	if cfg := a.cfgCopy(); cfg.ActiveModel != "m1" || cfg.Model != "model-a" || cfg.SideModel != "m2" {
		t.Fatalf("opening the side chat changed the config: %+v", cfg)
	}
	if main.modelID != "m1" || a.chatModelID(main) != "m1" {
		t.Fatalf("opening the side chat changed the main chat's model: %q", main.modelID)
	}
	waitSideDone(t, tt, a, 2)
	if got := sideLastReply(a); got != "side answer" {
		t.Fatalf("side reply = %q, want side answer", got)
	}
	if got := fm.bodyAt(1)["model"]; got != "model-b" {
		t.Fatalf("side request model = %v, want model-b", got)
	}
	// A new main chat still starts on the active default, not the side model.
	next := a.newConversation()
	a.openConversationNow(next)
	tt.Frame()
	if got := a.chatModelID(next); got != "m1" {
		t.Fatalf("new main chat model = %q, want m1", got)
	}
}

// TestSideChatModelSwitchKeepsMainDefaultAndSaves checks switching the model
// inside a side chat changes only the side chat and the side model: the main
// chat, its active default and the saved active model stay on model-a, the
// pick is saved, and later side chats start on model-b.
func TestSideChatModelSwitchKeepsMainDefaultAndSaves(t *testing.T) {
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "side answer 1"},
		modelTurn{text: "main answer"},
		modelTurn{text: "side answer 2"},
	)
	a, tt := sideModelApp(t, dir, baseURL, nil)
	main := a.cur
	a.sideCommand("/side", "")
	side := a.sideFor(main)
	if side == nil || !side.side || side.modelID != "m1" {
		t.Fatalf("side chat = %+v, want an opened side chat on m1", side)
	}
	if !a.useSideModelID(side, "m2") {
		t.Fatal("switching the side chat to m2 was refused")
	}
	tt.Frame()
	if side.modelID != "m2" || a.ensureSidePane().model.Peek() != "model-b" {
		t.Fatalf("side model = %q shown %q, want m2 / model-b", side.modelID, a.ensureSidePane().model.Peek())
	}
	if got := a.modelName.Peek(); got != "model-a" {
		t.Fatalf("the main chat's model label changed to %q, want model-a", got)
	}
	if cfg := a.cfgCopy(); cfg.ActiveModel != "m1" || cfg.Model != "model-a" || cfg.APIKey != "sk-a" || cfg.SideModel != "m2" {
		t.Fatalf("side switch changed the main default: active=%q model=%q key=%q side=%q",
			cfg.ActiveModel, cfg.Model, cfg.APIKey, cfg.SideModel)
	}
	if main.modelID != "m1" {
		t.Fatalf("side switch changed the main chat's model: %q", main.modelID)
	}
	loaded := loadConfig()
	if loaded.SideModel != "m2" || loaded.ActiveModel != "m1" || loaded.Model != "model-a" {
		t.Fatalf("saved config side=%q active=%q model=%q, want m2 / m1 / model-a",
			loaded.SideModel, loaded.ActiveModel, loaded.Model)
	}

	typeSide(t, tt, "side question")
	waitSideDone(t, tt, a, 2)
	if got := fm.bodyAt(0)["model"]; got != "model-b" {
		t.Fatalf("side request model = %v, want model-b", got)
	}

	a.sideCommand("/side", "off")
	tt.Frame()
	if a.cur != main {
		t.Fatalf("after /side off the window shows %+v, want the main chat", a.cur)
	}
	mainTurns := len(a.turns.Peek())
	sendPrompt(t, tt, "main question")
	waitTurnDone(t, tt, a, mainTurns+2)
	if got := fm.bodyAt(1)["model"]; got != "model-a" {
		t.Fatalf("main request model = %v, want model-a", got)
	}

	// A side chat opened later starts on the saved side model.
	a.sideCommand("/side", "new side question")
	newSide := a.sideFor(main)
	if newSide == nil || !newSide.side || newSide == side || newSide.modelID != "m2" {
		t.Fatalf("new side chat = %+v, want a fresh side chat on m2", newSide)
	}
	waitSideDone(t, tt, a, 2)
	if got := fm.bodyAt(2)["model"]; got != "model-b" {
		t.Fatalf("new side request model = %v, want model-b", got)
	}
	if got := sideLastReply(a); got != "side answer 2" {
		t.Fatalf("new side reply = %q, want side answer 2", got)
	}
	if cfg := a.cfgCopy(); cfg.ActiveModel != "m1" || cfg.SideModel != "m2" {
		t.Fatalf("new side chat changed the config: active=%q side=%q", cfg.ActiveModel, cfg.SideModel)
	}
}

// TestMainModelSwitchLeavesSideModel checks switching the main chat's model
// leaves the side model where it was: a side chat still starts on model-a
// while the main chat runs on model-b.
func TestMainModelSwitchLeavesSideModel(t *testing.T) {
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "side answer"},
		modelTurn{text: "main answer"},
	)
	a, tt := sideModelApp(t, dir, baseURL, nil)
	main := a.cur
	if a.cfgCopy().SideModel != "m1" {
		t.Fatalf("starting side model = %q, want m1", a.cfgCopy().SideModel)
	}
	if !a.useModelID("m2") {
		t.Fatal("switching the main chat to m2 was refused")
	}
	tt.Frame()
	if cfg := a.cfgCopy(); cfg.ActiveModel != "m2" || cfg.SideModel != "m1" || main.modelID != "m2" {
		t.Fatalf("main switch: active=%q side=%q main=%q, want m2 / m1 / m2", cfg.ActiveModel, cfg.SideModel, main.modelID)
	}
	loaded := loadConfig()
	if loaded.ActiveModel != "m2" || loaded.SideModel != "m1" {
		t.Fatalf("saved config active=%q side=%q, want m2 / m1", loaded.ActiveModel, loaded.SideModel)
	}

	a.sideCommand("/side", "side question")
	side := a.sideFor(main)
	if side == nil || !side.side || side.modelID != "m1" {
		t.Fatalf("side chat = %+v, want a side chat on m1", side)
	}
	if got := a.ensureSidePane().model.Peek(); got != "model-a" {
		t.Fatalf("the Chat tab shows %q, want model-a", got)
	}
	if got := a.modelName.Peek(); got != "model-b" {
		t.Fatalf("the main chat's model label changed to %q, want model-b", got)
	}
	waitSideDone(t, tt, a, 2)
	if got := fm.bodyAt(0)["model"]; got != "model-a" {
		t.Fatalf("side request model = %v, want model-a", got)
	}
	if cfg := a.cfgCopy(); cfg.ActiveModel != "m2" || cfg.SideModel != "m1" {
		t.Fatalf("side chat changed the config: active=%q side=%q", cfg.ActiveModel, cfg.SideModel)
	}

	a.sideCommand("/side", "off")
	tt.Frame()
	mainTurns := len(a.turns.Peek())
	sendPrompt(t, tt, "main question")
	waitTurnDone(t, tt, a, mainTurns+2)
	if got := fm.bodyAt(1)["model"]; got != "model-b" {
		t.Fatalf("main request model = %v, want model-b", got)
	}
}

// TestSideChatModelQueuedWhileBusy checks a side-chat model switch made while
// the side chat is running waits for the turn to end, then applies only to
// the side chat and the side model.
func TestSideChatModelQueuedWhileBusy(t *testing.T) {
	dir := t.TempDir()
	gate := make(chan struct{})
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "slow side answer", gate: gate},
		modelTurn{text: "switched side answer"},
	)
	a, tt := sideModelApp(t, dir, baseURL, nil)
	a.sideCommand("/side", "slow question")
	waitModelRequests(t, tt, fm, 1)
	side := a.sideFor(a.cur)
	if side == nil || !side.side || !side.running.Peek() {
		t.Fatalf("side chat is not running: %+v", side)
	}
	if a.busy.Peek() {
		t.Fatal("the side chat's run made the main chat busy")
	}

	if !a.useSideModelID(side, "m2") {
		t.Fatal("queuing the side chat switch to m2 was refused")
	}
	tt.Frame()
	if side.pendingModel != "m2" {
		t.Fatalf("queued side switch = %q, want m2", side.pendingModel)
	}
	if cfg := a.cfgCopy(); cfg.ActiveModel != "m1" || cfg.Model != "model-a" || cfg.SideModel != "m1" {
		t.Fatalf("a queued side switch changed the config: active=%q model=%q side=%q",
			cfg.ActiveModel, cfg.Model, cfg.SideModel)
	}
	if !tt.HasText("Side-chat model: model-b") || !tt.HasText("switches when the current run finishes") {
		t.Fatalf("no side queued-switch toast: %q", tt.Texts())
	}

	close(gate)
	waitSideDone(t, tt, a, 2)
	waitSideModel(t, tt, a, "m2")
	if side.pendingModel != "" {
		t.Fatalf("the queued side switch was not cleared: %q", side.pendingModel)
	}
	if side.modelID != "m2" || a.ensureSidePane().model.Peek() != "model-b" {
		t.Fatalf("after the run: side model %q shown %q, want m2 / model-b", side.modelID, a.ensureSidePane().model.Peek())
	}
	if cfg := a.cfgCopy(); cfg.ActiveModel != "m1" || cfg.Model != "model-a" || cfg.SideModel != "m2" {
		t.Fatalf("after the queued side switch: active=%q model=%q side=%q",
			cfg.ActiveModel, cfg.Model, cfg.SideModel)
	}
	if got := sideLastReply(a); got != "slow side answer" {
		t.Fatalf("first side reply = %q, want slow side answer", got)
	}

	typeSide(t, tt, "after switch")
	waitSideDone(t, tt, a, 4)
	if got := fm.bodyAt(1)["model"]; got != "model-b" {
		t.Fatalf("second side request model = %v, want model-b", got)
	}
	if got := sideLastReply(a); got != "switched side answer" {
		t.Fatalf("second side reply = %q, want switched side answer", got)
	}
}

// TestSettingsSideModelPicker checks the Model page's side-chat model picker
// saves the pick on its own without changing the main chat's active model.
func TestSettingsSideModelPicker(t *testing.T) {
	dir := t.TempDir()
	_, baseURL := newFakeModel(t)
	a, tt := sideModelApp(t, dir, baseURL, nil)
	a.openSettingsOn(settingsModelTab)
	tt.Frame()
	label := tr("Side-chat model: ", "侧聊模型：") + "model-a"
	if !tt.HasText(tr("Side-chat model", "侧聊模型")) || !tt.HasText(label) {
		t.Fatalf("the model page does not show the side-chat model picker: %q", tt.Texts())
	}
	if err := tt.Click(label); err != nil {
		t.Fatalf("clicking the side-chat model picker: %v", err)
	}
	tt.Frame()
	if err := tt.Click("model-b"); err != nil {
		t.Fatalf("picking model-b: %v", err)
	}
	tt.Frame()
	if cfg := a.cfgCopy(); cfg.SideModel != "m2" || cfg.ActiveModel != "m1" || cfg.Model != "model-a" {
		t.Fatalf("after picking the side model: active=%q model=%q side=%q",
			cfg.ActiveModel, cfg.Model, cfg.SideModel)
	}
	if !tt.HasText("used by new side chats") {
		t.Fatalf("no side model saved toast: %q", tt.Texts())
	}
	loaded := loadConfig()
	if loaded.SideModel != "m2" || loaded.ActiveModel != "m1" {
		t.Fatalf("saved config side=%q active=%q, want m2 / m1", loaded.SideModel, loaded.ActiveModel)
	}
}
