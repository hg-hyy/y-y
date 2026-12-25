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

// waitUserAsk frames the window until the ask_user dialog is open.
func waitUserAsk(t *testing.T, tt *ui.Tester, a *app) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if a.userAskOpen.Peek() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the question dialog did not open: %q", tt.Texts())
}

// waitUserAskClosed frames the window until the ask_user dialog is closed.
func waitUserAskClosed(t *testing.T, tt *ui.Tester, a *app) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if !a.userAskOpen.Peek() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the question dialog stayed open: %q", tt.Texts())
}

// TestAskUserDialog runs an ask_user call through the real agent and the
// window: the dialog shows the question and its options, and the answer the
// person gives (an option, their own words, Skip, or Escape) reaches the
// model as the tool result.
func TestAskUserDialog(t *testing.T) {
	cases := []struct {
		name string
		act  func(t *testing.T, tt *ui.Tester)
		want string
		// note is the line the chat shows under the question afterwards.
		note string
	}{
		{"option", func(t *testing.T, tt *ui.Tester) {
			if err := tt.Click("blue"); err != nil {
				t.Fatal(err)
			}
			if err := tt.Click("Send answer"); err != nil {
				t.Fatal(err)
			}
		}, "The user answered: blue", "You chose: blue"},
		{"custom", func(t *testing.T, tt *ui.Tester) {
			tt.Type("green")
			tt.Frame()
			if err := tt.Click("Send answer"); err != nil {
				t.Fatal(err)
			}
		}, "The user answered: green", "You chose: green"},
		{"skip", func(t *testing.T, tt *ui.Tester) {
			if err := tt.Click("Skip"); err != nil {
				t.Fatal(err)
			}
		}, userAskDismissed, "Dismissed"},
		{"escape", func(t *testing.T, tt *ui.Tester) {
			tt.Key(0, ui.KeyEscape)
		}, userAskDismissed, "Dismissed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			isolateProfile(t)
			args, _ := json.Marshal(tools.AskUserInput{Question: "Which color?", Options: []tools.AskOption{{Label: "red"}, {Label: "blue"}}})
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
			for _, want := range []string{"yy asks", "Which color?", "1. red", "2. blue", "Or type your own answer"} {
				if !tt.HasText(want) {
					t.Fatalf("the dialog does not show %q: %q", want, tt.Texts())
				}
			}
			tc.act(t, tt)
			waitTurnDone(t, tt, a, 2)
			results := fm.lastToolResults()
			if len(results) == 0 || !strings.Contains(results[len(results)-1], tc.want) {
				t.Fatalf("tool results = %v, want %q", results, tc.want)
			}
			if a.userAskOpen.Peek() {
				t.Error("the dialog stayed open after the answer")
			}
			if !tt.HasText(tc.note) {
				t.Fatalf("the chat does not show the answer line %q: %q", tc.note, tt.Texts())
			}
		})
	}
}

// TestAskChoiceNote checks the line the chat shows under the ask_user step
// for each tool result: the choice, a skip, and nothing for the rest.
func TestAskChoiceNote(t *testing.T) {
	cases := map[string]string{
		userAskAnswered + "blue": "You chose: blue",
		userAskAnswered + "1) Which color? => blue\n2) Which size? => (skipped)": "Which color?\nblue\nWhich size?\n(skipped)",
		userAskDismissed: "Dismissed",
		userAskStopped:   "",
		userAskExpired:   "",
		userAskBusy:      "",
		userAskHeadless:  "",
	}
	for result, want := range cases {
		if got := askChoiceNote(result); got != want {
			t.Errorf("askChoiceNote(%q) = %q, want %q", result, got, want)
		}
	}
}

// TestAskUserNoteRestoresFromTranscript closes the app after a chat answered
// ask_user and opens it again: the restored step still shows the choice.
func TestAskUserNoteRestoresFromTranscript(t *testing.T) {
	isolateProfile(t)
	args, _ := json.Marshal(tools.AskUserInput{Question: "Which color?", Options: []tools.AskOption{{Label: "red"}, {Label: "blue"}}})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "ask_user", args: string(args)}},
		modelTurn{text: "noted"},
	)
	cfg := config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"}
	a := newTestApp(t, cfg)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	sendPrompt(t, tt, "pick a color")
	waitUserAsk(t, tt, a)
	if err := tt.Click("blue"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Send answer"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)
	tt.Close()

	b := newTestApp(t, cfg)
	tt2 := ui.NewTester(b.view, 1120, 760)
	defer tt2.Close()
	tt2.Frame()
	if !tt2.HasText("You chose: blue") {
		t.Fatalf("the restored chat does not show the choice: %q", tt2.Texts())
	}
}

// TestAskUserWithoutAPerson covers the answers ask_user gives when nobody can
// answer: an empty question is an error, and a run without a window is told
// to decide on its own.
func TestAskUserWithoutAPerson(t *testing.T) {
	a := &app{}
	out, err := a.askUser(context.Background(), tools.AskUserInput{})
	if err != nil || !strings.Contains(out, "needs a question") {
		t.Fatalf("empty question = %q, %v, want an error text", out, err)
	}
	out, err = a.askUser(context.Background(), tools.AskUserInput{Question: "Which?"})
	if err != nil || out != userAskHeadless {
		t.Fatalf("headless ask = %q, %v, want %q", out, err, userAskHeadless)
	}
}

// awaitAskAnswer frames the window until the question goroutine answers.
func awaitAskAnswer(t *testing.T, tt *ui.Tester, ch chan string) string {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		select {
		case s := <-ch:
			return s
		default:
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("ask_user did not return")
	return ""
}

// TestAskUserBusyStoppedAndExpired covers the ways a question ends without an
// answer: a second question while one is open is refused, a stopped run tells
// the model nobody answered, and a question left open too long expires.
func TestAskUserBusyStoppedAndExpired(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	ctx, cancel := context.WithCancel(context.Background())
	first := make(chan string, 1)
	go func() {
		out, _ := a.askUser(ctx, tools.AskUserInput{Question: "First?"})
		first <- out
	}()
	waitUserAsk(t, tt, a)

	second := make(chan string, 1)
	go func() {
		out, _ := a.askUser(context.Background(), tools.AskUserInput{Question: "Second?"})
		second <- out
	}()
	if got := awaitAskAnswer(t, tt, second); got != userAskBusy {
		t.Fatalf("second question = %q, want %q", got, userAskBusy)
	}

	cancel()
	if got := awaitAskAnswer(t, tt, first); got != userAskStopped {
		t.Fatalf("stopped question = %q, want %q", got, userAskStopped)
	}
	waitUserAskClosed(t, tt, a)

	old := userAskTimeout
	userAskTimeout = 40 * time.Millisecond
	defer func() { userAskTimeout = old }()
	expired := make(chan string, 1)
	go func() {
		out, _ := a.askUser(context.Background(), tools.AskUserInput{Question: "Anyone?"})
		expired <- out
	}()
	if got := awaitAskAnswer(t, tt, expired); got != userAskExpired {
		t.Fatalf("expired question = %q, want %q", got, userAskExpired)
	}
	waitUserAskClosed(t, tt, a)
}

// TestAskOptionsAreCleaned checks the options a model offers are shown once:
// numbering the model wrote is dropped (the dialog numbers them), a label
// repeated at the start is kept once, and duplicates are merged.
func TestAskOptionsAreCleaned(t *testing.T) {
	cases := []struct{ in, want string }{
		{"篮球 篮球", "篮球"},
		{"中餐 中餐，我更喜欢中餐", "中餐，我更喜欢中餐"},
		{"快餐 快餐、汉堡、披萨之类", "快餐、汉堡、披萨之类"},
		{"1. 篮球", "篮球"},
		{"(2) 足球", "足球"},
		{"3、羽毛球", "羽毛球"},
		{"其他（自己输入）", "其他（自己输入）"},
		{"blue", "blue"},
	}
	for _, tc := range cases {
		if got := cleanAskOption(tc.in); got != tc.want {
			t.Errorf("cleanAskOption(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	got := cleanAskOptions([]tools.AskOption{
		{Label: "篮球 篮球"}, {Label: "足球 足球"}, {Label: "篮球"}, {Label: "  "}, {Label: "其他（自己输入）"},
	})
	want := []string{"篮球", "足球", "其他（自己输入）"}
	if len(got) != len(want) {
		t.Fatalf("cleanAskOptions = %v, want %q", got, want)
	}
	for i := range want {
		if got[i].label != want[i] {
			t.Fatalf("cleanAskOptions = %v, want %q", got, want)
		}
	}
	// The description, preview and recommended mark stay with the option.
	got = cleanAskOptions([]tools.AskOption{{
		Label: " 1. 深色 ", Description: " a dark theme ", Preview: " dark and dim ", Recommended: true,
	}})
	if len(got) != 1 || got[0].label != "深色" || got[0].description != "a dark theme" ||
		got[0].preview != "dark and dim" || !got[0].recommended {
		t.Fatalf("cleanAskOptions dropped the option's details: %+v", got)
	}
}

// TestAskUserOutsideClickKeepsDialog checks a click on the window outside the
// question dialog (as one bringing the window back into focus) neither
// closes it nor skips the question, and repeated option labels show once.
func TestAskUserOutsideClickKeepsDialog(t *testing.T) {
	isolateProfile(t)
	args, _ := json.Marshal(tools.AskUserInput{
		Question: "你平时最喜欢哪种运动？",
		Options:  []tools.AskOption{{Label: "篮球 篮球"}, {Label: "足球 足球"}, {Label: "其他（自己输入）"}},
	})
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "ask_user", args: string(args)}},
		modelTurn{text: "noted"},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "ask me")
	waitUserAsk(t, tt, a)
	if !tt.HasText("1. 篮球") || tt.HasText("篮球 篮球") {
		t.Fatalf("the repeated option label is not cleaned: %q", tt.Texts())
	}
	if !tt.HasText("2. 足球") {
		t.Fatalf("the second option is not shown: %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: 20, Y: 20})
	tt.Frame()
	if !a.userAskOpen.Peek() {
		t.Fatalf("a click outside closed the question: %q", tt.Texts())
	}
	if !tt.HasText("你平时最喜欢哪种运动？") {
		t.Fatalf("the question dialog is gone: %q", tt.Texts())
	}
	if err := tt.Click("篮球"); err != nil {
		t.Fatalf("click the cleaned option: %v", err)
	}
	if err := tt.Click("Send answer"); err != nil {
		t.Fatalf("send the picked option: %v", err)
	}
	waitTurnDone(t, tt, a, 2)
	results := fm.lastToolResults()
	if len(results) == 0 || !strings.Contains(results[len(results)-1], "The user answered: 篮球") {
		t.Fatalf("tool results = %v, want the answer 篮球", results)
	}
}

// TestAskUserPicksSeveralOptions checks the question dialog lets the person
// pick several options: clicks toggle them, Send answer sends the picked ones
// in the options' order, and a typed answer joins them last.
func TestAskUserPicksSeveralOptions(t *testing.T) {
	isolateProfile(t)
	args, _ := json.Marshal(tools.AskUserInput{
		Question:    "Which colors?",
		Options:     []tools.AskOption{{Label: "red"}, {Label: "blue"}, {Label: "green"}},
		MultiSelect: true,
	})
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "ask_user", args: string(args)}},
		modelTurn{text: "noted"},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "ask colors")
	waitUserAsk(t, tt, a)
	// Picking two options: the first stays selected while the second is picked.
	if err := tt.Click("green"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("red"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.userAskOpen.Peek() {
		t.Fatal("picking an option answered before Send answer")
	}
	// Clicking a picked option unselects it; pick it again so the answer
	// keeps the options' order (red, green) rather than the click order.
	if err := tt.Click("red"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("red"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Type your own answer"); err != nil {
		t.Fatalf("focus the answer field: %v", err)
	}
	tt.Type("and yellow")
	tt.Frame()
	if err := tt.Click("Send answer"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)
	results := fm.lastToolResults()
	if len(results) == 0 || !strings.Contains(results[len(results)-1], "The user answered: red, green, and yellow") {
		t.Fatalf("tool results = %v, want red, green, and yellow", results)
	}
	if !tt.HasText("You chose: red, green, and yellow") {
		t.Fatalf("the chat does not show the answer line: %q", tt.Texts())
	}
}

// TestAskUserMultiStep checks an ask_user call with several questions shows
// them one at a time: the header shows the step number, the top-right
// chevrons move between steps, a pick on one step is kept while moving,
// and Send answer on the last step sends every answer back to the model.
func TestAskUserMultiStep(t *testing.T) {
	isolateProfile(t)
	args, _ := json.Marshal(tools.AskUserInput{
		Questions: []tools.AskStepInput{
			{Question: "Which color?", Options: []tools.AskOption{{Label: "red"}, {Label: "blue"}}},
			{Question: "Which size?", Options: []tools.AskOption{{Label: "small"}, {Label: "large"}}},
		},
	})
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "ask_user", args: string(args)}},
		modelTurn{text: "noted"},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "ask two things")
	waitUserAsk(t, tt, a)
	for _, want := range []string{"1 / 2", "Which color?", "1. red", "2. blue", "Next"} {
		if !tt.HasText(want) {
			t.Fatalf("the first step lacks %q: %q", want, tt.Texts())
		}
	}
	if tt.HasExactText("Which size?") {
		t.Fatalf("the second question shows before Next: %q", tt.Texts())
	}
	if err := tt.Click("blue"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Next"); err != nil {
		t.Fatalf("go to the next step: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"2 / 2", "Which size?", "1. small", "2. large", "Send answer"} {
		if !tt.HasText(want) {
			t.Fatalf("the second step lacks %q: %q", want, tt.Texts())
		}
	}
	if tt.HasExactText("Which color?") {
		t.Fatalf("the first question still shows on the second step: %q", tt.Texts())
	}
	// The header chevron goes back to the first step with its pick kept.
	if err := tt.Click("Previous question"); err != nil {
		t.Fatalf("go back: %v", err)
	}
	tt.Frame()
	if !tt.HasText("1 / 2") || !tt.HasExactText("Which color?") {
		t.Fatalf("going back did not show the first step: %q", tt.Texts())
	}
	if picked := a.userAskPicked.Peek(); len(picked) != 1 || picked[0] != 1 {
		t.Fatalf("pick after going back = %v, want [1]", picked)
	}
	// The header chevron goes forward again, keeping the first answer.
	if err := tt.Click("Next question"); err != nil {
		t.Fatalf("go forward: %v", err)
	}
	tt.Frame()
	if !tt.HasText("2 / 2") || !tt.HasExactText("Which size?") {
		t.Fatalf("going forward did not show the second step: %q", tt.Texts())
	}
	if err := tt.Click("large"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Send answer"); err != nil {
		t.Fatalf("send the answers: %v", err)
	}
	waitTurnDone(t, tt, a, 2)
	results := fm.lastToolResults()
	want := "The user answered: 1) Which color? => blue\n2) Which size? => large"
	if len(results) == 0 || !strings.Contains(results[len(results)-1], want) {
		t.Fatalf("tool results = %v, want %q", results, want)
	}
	// The step names how many questions were asked, and the summary card
	// marks the answer picked under each question.
	if !tt.HasText("Asked the user 2 questions") {
		t.Fatalf("the step does not name the two questions: %q", tt.Texts())
	}
	if !tt.Checked("blue") || !tt.Checked("large") {
		t.Fatalf("the summary card does not mark blue and large: %q", tt.Texts())
	}
	if tt.Checked("red") || tt.Checked("small") {
		t.Fatalf("the summary card marks options nobody picked: %q", tt.Texts())
	}
	if tt.HasText("You chose: 1)") {
		t.Fatalf("the card still puts the answer label before the questions: %q", tt.Texts())
	}
}

// TestAskUserCollapseExpand checks the question dialog folds away: the
// collapsed bar keeps the question and the dialog open, expanding brings the
// options and buttons back, and the picks made before folding are still
// picked.
func TestAskUserCollapseExpand(t *testing.T) {
	isolateProfile(t)
	args, _ := json.Marshal(tools.AskUserInput{Question: "Which color?", Options: []tools.AskOption{{Label: "red"}, {Label: "blue"}}})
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
	if err := tt.Click("Collapse question"); err != nil {
		t.Fatalf("collapse the question: %v", err)
	}
	tt.Frame()
	if !a.userAskOpen.Peek() {
		t.Fatalf("collapsing closed the dialog: %q", tt.Texts())
	}
	for _, hidden := range []string{"Send answer", "1. red", "Or type your own answer"} {
		if tt.HasText(hidden) {
			t.Fatalf("the collapsed dialog still shows %q: %q", hidden, tt.Texts())
		}
	}
	if !tt.HasText("Which color?") {
		t.Fatalf("the collapsed bar does not show the question: %q", tt.Texts())
	}
	if err := tt.Click("Expand question"); err != nil {
		t.Fatalf("expand the question: %v", err)
	}
	tt.Frame()
	if !tt.HasText("1. red") || !tt.HasText("Send answer") {
		t.Fatalf("expanding did not bring the body back: %q", tt.Texts())
	}
	if picked := a.userAskPicked.Peek(); len(picked) != 1 || picked[0] != 0 {
		t.Fatalf("the pick made before folding = %v, want [0]", picked)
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
