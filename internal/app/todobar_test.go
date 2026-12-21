package app

import (
	"testing"
)

// TestTodoBarShowsAndFolds checks the todo bar above the composer: with the
// todo extension on, the list the agent keeps is folded into one line with
// the progress and the item in progress, a click opens the full list, the
// folded state is kept across chats, and the line says when everything is
// done.
func TestTodoBarShowsAndFolds(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "todos_add", args: `{"todos":[{"title":"write tests","description":"cover the bar"},{"title":"run tests"}]}`}},
		modelTurn{call: &modelCall{id: "call-2", name: "todos_complete", args: `{"items":[{"id":1,"reason":"done"}]}`}},
		modelTurn{text: "all done"},
		modelTurn{call: &modelCall{id: "call-3", name: "todos_complete", args: `{"items":[{"id":2,"reason":"done"}]}`}},
		modelTurn{text: "finished"},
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
	first := a.cur

	sendPrompt(t, tt, "track this")
	waitTurnDone(t, tt, a, 2)
	if !tt.HasText("1/2 · In progress: run tests") {
		t.Fatalf("the todo bar does not show the progress and the item in progress: %q", tt.Texts())
	}
	if tt.HasText("cover the bar") {
		t.Fatalf("the folded todo bar shows the full list: %q", tt.Texts())
	}

	// A click opens the full list; another folds it again.
	if err := tt.Click("Todo list"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"write tests", "cover the bar", "run tests"} {
		if !tt.HasText(want) {
			t.Fatalf("the unfolded todo list lacks %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("Todo list"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("cover the bar") {
		t.Fatalf("the todo bar did not fold: %q", tt.Texts())
	}

	// Open it again and switch chats: another chat has no todos, and coming
	// back finds the list still unfolded as it was left.
	if err := tt.Click("Todo list"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	a.newChat()
	tt.Frame()
	if tt.HasText("Todo list") {
		t.Fatalf("a chat without todos shows the todo bar: %q", tt.Texts())
	}
	a.openConversation(first)
	tt.Frame()
	if !tt.HasText("cover the bar") {
		t.Fatalf("the unfolded state was not kept when coming back to the chat: %q", tt.Texts())
	}

	// Completing the last item turns the line into all done.
	sendPrompt(t, tt, "finish it")
	waitNoRuns(t, tt, a)
	waitFor(t, func() bool {
		tt.Frame()
		return tt.HasText("2/2 · All done")
	})
	if !tt.HasText("2/2 · All done") {
		t.Fatalf("the todo bar does not say everything is done: %q", tt.Texts())
	}
}

// TestTodoBarHiddenWithoutExtension checks the todo bar stays out of the
// window while the todo extension is off, even if the chat's session holds
// a todo list from an earlier run.
func TestTodoBarHiddenWithoutExtension(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	if a.todos.Peek() != nil || a.model.todos(1) != nil {
		t.Fatal("todos exist before any run")
	}
	a.todos.Set([]todoItem{{ID: 1, Title: "kept"}})
	if got := a.model.todos(1); got != nil {
		t.Fatalf("model todos with no provider = %+v, want nil", got)
	}
	a.refreshTodos()
	if a.todos.Peek() != nil {
		t.Fatalf("the bar kept %+v with the extension off", a.todos.Peek())
	}
}
