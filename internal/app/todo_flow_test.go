package app

import (
	"strings"
	"testing"
)

// TestTodoListInjectedEachTurn checks that with extensions.todo on, every
// model call carries the current todo list, so the items added in one turn
// are still in front of the model on the next turn. The default (off) is
// locked by TestExtensionsDefaultSnapshot, which expects no injected list.
func TestTodoListInjectedEachTurn(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "todos_add", args: `{"todos":[{"title":"write tests"}]}`}},
		modelTurn{text: "noted"},
		modelTurn{text: "second answer"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, func(cfg *config) {
		cfg.Extensions.Todo = boolPtr(true)
	})
	t.Cleanup(func() {
		a.model.mu.Lock()
		a.model.closeResources()
		a.model.mu.Unlock()
	})
	sendPrompt(t, tt, "track this")
	waitTurnDone(t, tt, a, 2)
	first := fm.bodyAt(0)
	if !strings.Contains(systemTextOf(first), "## Todo Items") {
		t.Fatalf("system prompt is missing the todo instructions:\n%s", systemTextOf(first))
	}
	if !hasString(toolNamesOf(first), "todos_add") {
		t.Fatalf("tools = %v, want the todo tools mounted", toolNamesOf(first))
	}
	if users := strings.Join(userTextsOf(first), "\n"); !strings.Contains(users, "### Current todo list") {
		t.Fatalf("first request has no todo list injection:\n%s", users)
	}
	sendPrompt(t, tt, "what is left")
	waitTurnDone(t, tt, a, 4)
	// The second turn's first request must carry the item added in turn one.
	next := fm.bodyAt(2)
	users := strings.Join(userTextsOf(next), "\n")
	if !strings.Contains(users, "### Current todo list") || !strings.Contains(users, "- 1 [open] write tests") {
		t.Fatalf("second turn request is missing the current todo list:\n%s", users)
	}
}
