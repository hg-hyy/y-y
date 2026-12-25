package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/tools"
)

// waitDraft frames the window until the composer's draft is want.
func waitDraft(t *testing.T, tt *ui.Tester, a *app, want string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if a.draft.Peek() == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("composer draft = %q, want %q", a.draft.Peek(), want)
}

// TestAskUserSingleSelectByDefault checks a question without multi_select
// keeps one answer: clicking another option moves the pick, and the summary
// card marks only the answer given.
func TestAskUserSingleSelectByDefault(t *testing.T) {
	isolateProfile(t)
	args, _ := json.Marshal(tools.AskUserInput{
		Question: "Which color?",
		Options:  []tools.AskOption{{Label: "red"}, {Label: "blue"}},
	})
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "ask_user", args: string(args)}},
		modelTurn{text: "noted"},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "pick a color")
	waitUserAsk(t, tt, a)
	if err := tt.Click("red"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("blue"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if picked := a.userAskPicked.Peek(); len(picked) != 1 || picked[0] != 1 {
		t.Fatalf("single-select pick = %v, want [1]", picked)
	}
	if err := tt.Click("Send answer"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)
	results := fm.lastToolResults()
	if len(results) == 0 || !strings.Contains(results[len(results)-1], "The user answered: blue") {
		t.Fatalf("tool results = %v, want blue only", results)
	}
	if !tt.Checked("blue") || tt.Checked("red") {
		t.Fatalf("the summary card marks the wrong option: %q", tt.Texts())
	}
}

// TestAskUserOptionDetails checks the object form of an option: the
// description shows under the label, the Recommended badge marks the
// suggested choice, and the longer preview shows on hover.
func TestAskUserOptionDetails(t *testing.T) {
	isolateProfile(t)
	args, _ := json.Marshal(tools.AskUserInput{
		Question: "Which color?",
		Options: []tools.AskOption{
			{Label: "red", Description: "warm color", Preview: "A warm, bright red used for alerts", Recommended: true},
			{Label: "blue", Description: "cool color"},
		},
	})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "ask_user", args: string(args)}},
		modelTurn{text: "noted"},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "pick a color")
	waitUserAsk(t, tt, a)
	for _, want := range []string{"1. red", "2. blue", "warm color", "cool color", "Recommended"} {
		if !tt.HasText(want) {
			t.Fatalf("the dialog does not show %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("A warm, bright red used for alerts") {
		t.Fatalf("the preview shows before hovering: %q", tt.Texts())
	}
	if err := tt.Hover("red"); err != nil {
		t.Fatalf("hover the option: %v", err)
	}
	tt.Advance(300 * time.Millisecond)
	if tt.HasText("A warm, bright red used for alerts") {
		t.Fatal("the preview shows before the tooltip delay")
	}
	tt.Advance(300 * time.Millisecond)
	if !tt.HasText("A warm, bright red used for alerts") {
		t.Fatalf("hovering the option does not show its preview: %q", tt.Texts())
	}
	if err := tt.Click("red"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Send answer"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)
	if !tt.Checked("red") {
		t.Fatalf("the summary card does not mark red: %q", tt.Texts())
	}
	if !tt.HasText("Recommended") || !tt.HasText("You chose: red") {
		t.Fatalf("the summary card lacks the suggested mark or the choice: %q", tt.Texts())
	}
}

// TestAskUserLaterKeepsDraft checks the Later button folds the dialog away
// without answering: the dialog stays open, what was filled in is kept, and
// expanding brings the body back as it was.
func TestAskUserLaterKeepsDraft(t *testing.T) {
	isolateProfile(t)
	args, _ := json.Marshal(tools.AskUserInput{
		Question: "Which color?",
		Options:  []tools.AskOption{{Label: "red"}, {Label: "blue"}},
	})
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "ask_user", args: string(args)}},
		modelTurn{text: "noted"},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "pick a color")
	waitUserAsk(t, tt, a)
	if err := tt.Click("red"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Later"); err != nil {
		t.Fatalf("fold the question with Later: %v", err)
	}
	tt.Frame()
	if !a.userAskOpen.Peek() {
		t.Fatalf("Later closed the dialog: %q", tt.Texts())
	}
	for _, hidden := range []string{"Send answer", "1. red", "Or type your own answer"} {
		if tt.HasText(hidden) {
			t.Fatalf("the folded dialog still shows %q: %q", hidden, tt.Texts())
		}
	}
	if !tt.HasText("Which color?") {
		t.Fatalf("the folded bar does not show the question: %q", tt.Texts())
	}
	if err := tt.Click("Expand question"); err != nil {
		t.Fatalf("expand the question: %v", err)
	}
	tt.Frame()
	if !tt.HasText("1. red") || !tt.HasText("Send answer") {
		t.Fatalf("expanding did not bring the body back: %q", tt.Texts())
	}
	if picked := a.userAskPicked.Peek(); len(picked) != 1 || picked[0] != 0 {
		t.Fatalf("the pick made before Later = %v, want [0]", picked)
	}
	if err := tt.Click("Send answer"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)
	results := fm.lastToolResults()
	if len(results) == 0 || !strings.Contains(results[len(results)-1], "The user answered: red") {
		t.Fatalf("tool results = %v, want red", results)
	}
}

// TestAskUserStoppedRestoresDraft checks words already given to a question
// go back to the composer when the run is stopped or the dialog times out:
// the picked option and the typed answer are kept as a draft, and a draft
// already in the composer stays before them.
func TestAskUserStoppedRestoresDraft(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan string, 1)
	go func() {
		out, _ := a.askUser(ctx, tools.AskUserInput{
			Question: "Which color?",
			Options:  []tools.AskOption{{Label: "red"}, {Label: "blue"}},
		})
		done <- out
	}()
	waitUserAsk(t, tt, a)
	tt.Type("keep me")
	tt.Frame()
	if err := tt.Click("blue"); err != nil {
		t.Fatal(err)
	}
	cancel()
	if got := awaitAskAnswer(t, tt, done); got != userAskStopped {
		t.Fatalf("stopped question = %q, want %q", got, userAskStopped)
	}
	waitDraft(t, tt, a, "blue, keep me")

	// A draft already in the composer is kept, and the question's words
	// follow on a new line.
	a.draft.Set("earlier")
	old := userAskTimeout
	userAskTimeout = 60 * time.Millisecond
	defer func() { userAskTimeout = old }()
	expired := make(chan string, 1)
	go func() {
		out, _ := a.askUser(context.Background(), tools.AskUserInput{Question: "Which color?"})
		expired <- out
	}()
	waitUserAsk(t, tt, a)
	tt.Type("more")
	tt.Frame()
	if got := awaitAskAnswer(t, tt, expired); got != userAskExpired {
		t.Fatalf("expired question = %q, want %q", got, userAskExpired)
	}
	waitDraft(t, tt, a, "earlier\nmore")
}

// TestAskUserSummaryCardShowsCustomAndDismissed checks the card under the
// step for an answer of one's own and for a dismissed question, and that a
// restored chat shows the card with the picks marked.
func TestAskUserSummaryCardShowsCustomAndDismissed(t *testing.T) {
	t.Run("custom", func(t *testing.T) {
		isolateProfile(t)
		args, _ := json.Marshal(tools.AskUserInput{
			Question: "Which color?",
			Options:  []tools.AskOption{{Label: "red"}, {Label: "blue"}},
		})
		_, baseURL := newFakeModel(t,
			modelTurn{call: &modelCall{id: "call-1", name: "ask_user", args: string(args)}},
			modelTurn{text: "noted"},
		)
		a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
		tt := ui.NewTester(a.view, 1120, 760)
		defer tt.Close()
		tt.Frame()

		sendPrompt(t, tt, "pick a color")
		waitUserAsk(t, tt, a)
		tt.Type("green")
		tt.Frame()
		if err := tt.Click("Send answer"); err != nil {
			t.Fatal(err)
		}
		waitTurnDone(t, tt, a, 2)
		if !tt.HasText("Your answer: green") || !tt.HasText("You chose: green") {
			t.Fatalf("the card does not show the typed answer: %q", tt.Texts())
		}
		if tt.Checked("red") || tt.Checked("blue") {
			t.Fatalf("the card marks an option nobody picked: %q", tt.Texts())
		}
	})

	t.Run("dismissed", func(t *testing.T) {
		isolateProfile(t)
		args, _ := json.Marshal(tools.AskUserInput{
			Question: "Which color?",
			Options:  []tools.AskOption{{Label: "red"}, {Label: "blue"}},
		})
		_, baseURL := newFakeModel(t,
			modelTurn{call: &modelCall{id: "call-1", name: "ask_user", args: string(args)}},
			modelTurn{text: "noted"},
		)
		a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
		tt := ui.NewTester(a.view, 1120, 760)
		defer tt.Close()
		tt.Frame()

		sendPrompt(t, tt, "pick a color")
		waitUserAsk(t, tt, a)
		if err := tt.Click("Skip"); err != nil {
			t.Fatal(err)
		}
		waitTurnDone(t, tt, a, 2)
		if !tt.HasText("Dismissed") {
			t.Fatalf("the card does not say the question was dismissed: %q", tt.Texts())
		}
		if tt.Checked("red") || tt.Checked("blue") {
			t.Fatalf("a dismissed question marks options picked: %q", tt.Texts())
		}
	})

	t.Run("restored", func(t *testing.T) {
		isolateProfile(t)
		args, _ := json.Marshal(tools.AskUserInput{
			Question:    "Which colors?",
			MultiSelect: true,
			Options: []tools.AskOption{
				{Label: "red", Description: "warm", Recommended: true},
				{Label: "blue"},
				{Label: "green"},
			},
		})
		_, baseURL := newFakeModel(t,
			modelTurn{call: &modelCall{id: "call-1", name: "ask_user", args: string(args)}},
			modelTurn{text: "noted"},
		)
		cfg := config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"}
		a := newTestApp(t, cfg)
		tt := ui.NewTester(a.view, 1120, 760)
		tt.Frame()
		sendPrompt(t, tt, "pick colors")
		waitUserAsk(t, tt, a)
		if err := tt.Click("green"); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click("red"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if err := tt.Click("Send answer"); err != nil {
			t.Fatal(err)
		}
		waitTurnDone(t, tt, a, 2)
		tt.Close()

		b := newTestApp(t, cfg)
		tt2 := ui.NewTester(b.view, 1120, 760)
		defer tt2.Close()
		tt2.Frame()
		if !tt2.Checked("red") || !tt2.Checked("green") || tt2.Checked("blue") {
			t.Fatalf("the restored card marks the wrong picks: %q", tt2.Texts())
		}
		if !tt2.HasText("You chose: red, green") || !tt2.HasText("Recommended") {
			t.Fatalf("the restored card lacks the choice or the suggested mark: %q", tt2.Texts())
		}
	})
}

// TestAskUserSchemaAcceptsStringAndObjectOptions checks ask_user's schema
// says an option may be a string or an object with label, description,
// preview and recommended, and that the tool accepts calls in both shapes.
func TestAskUserSchemaAcceptsStringAndObjectOptions(t *testing.T) {
	raw, err := json.Marshal((&app{}).askUserTool().Schema())
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatal(err)
	}
	props, _ := root["properties"].(map[string]any)
	if ms, _ := props["multi_select"].(map[string]any); ms == nil || ms["type"] != "boolean" {
		t.Fatalf("multi_select is not a boolean property: %v", props["multi_select"])
	}
	checkOptionItems := func(name string, options map[string]any) {
		t.Helper()
		items, _ := options["items"].(map[string]any)
		anyOf, _ := items["anyOf"].([]any)
		if len(anyOf) != 2 {
			t.Fatalf("%s options items anyOf = %v, want a string and an object", name, items["anyOf"])
		}
		var sawString, sawObject bool
		for _, branch := range anyOf {
			b, _ := branch.(map[string]any)
			switch b["type"] {
			case "string":
				sawString = true
			case "object":
				sawObject = true
				fields, _ := b["properties"].(map[string]any)
				for _, f := range []string{"label", "description", "preview", "recommended"} {
					if fields[f] == nil {
						t.Errorf("%s option object lacks %q: %v", name, f, fields)
					}
				}
				required, _ := b["required"].([]any)
				if len(required) != 1 || required[0] != "label" {
					t.Errorf("%s option object required = %v, want [label]", name, required)
				}
			}
		}
		if !sawString || !sawObject {
			t.Fatalf("%s options items anyOf = %v, want string and object", name, anyOf)
		}
	}
	checkOptionItems("options", props["options"].(map[string]any))
	questions, _ := props["questions"].(map[string]any)
	qItems, _ := questions["items"].(map[string]any)
	qProps, _ := qItems["properties"].(map[string]any)
	checkOptionItems("questions.options", qProps["options"].(map[string]any))

	tl := (&app{}).askUserTool()
	out, err := tl.Call(context.Background(), `{"question":"Which?","options":["red","blue"]}`)
	if err != nil || out != userAskHeadless {
		t.Fatalf("old-shape call = %v, %v; want %q", out, err, userAskHeadless)
	}
	out, err = tl.Call(context.Background(), `{"question":"Which?","multi_select":true,"options":[{"label":"red","description":"warm","preview":"long","recommended":true}]}`)
	if err != nil || out != userAskHeadless {
		t.Fatalf("object-shape call = %v, %v; want %q", out, err, userAskHeadless)
	}
	out, err = tl.Call(context.Background(), `{"question":`)
	if err != nil || !strings.HasPrefix(out.(string), "Error: ") {
		t.Fatalf("malformed call = %v, %v; want an error text", out, err)
	}
}
