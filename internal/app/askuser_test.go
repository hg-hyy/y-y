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
		}, userAskDismissed, "Skipped"},
		{"escape", func(t *testing.T, tt *ui.Tester) {
			tt.Key(0, ui.KeyEscape)
		}, userAskDismissed, "Skipped"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			isolateProfile(t)
			args, _ := json.Marshal(tools.AskUserInput{Question: "Which color?", Options: []string{"red", "blue"}})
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
			for _, want := range []string{"The agent asks", "Which color?", "1. red", "2. blue", "Or type your own answer"} {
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
		userAskDismissed:         "Skipped",
		userAskStopped:           "",
		userAskExpired:           "",
		userAskBusy:              "",
		userAskHeadless:          "",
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
	args, _ := json.Marshal(tools.AskUserInput{Question: "Which color?", Options: []string{"red", "blue"}})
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
