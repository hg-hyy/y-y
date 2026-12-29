package main

import (
	"context"
	"errors"
	"image/color"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"yy/internal/remote"
)

// questionHost is a remote.Host for tests whose one turn asks the phone an
// ask_user question and publishes the answer it gets back.
type questionHost struct {
	question string
	options  []string
	multi    bool
}

func (h questionHost) Ask(ctx context.Context, req remote.AskRequest, io remote.TurnIO) (remote.AskResult, error) {
	go func() {
		io.Publish(remote.Event{Type: remote.EventUser, Text: req.Prompt})
		answer, ok := io.AskQuestion(ctx, remote.QuestionRequest{Question: h.question, Options: h.options, Multi: h.multi})
		if ok {
			io.Publish(remote.Event{Type: remote.EventText, Text: "answer:" + answer})
		}
		io.Publish(remote.Event{Type: remote.EventTurnDone})
	}()
	return remote.AskResult{SessionID: "s1"}, nil
}

func (questionHost) Sessions(context.Context) ([]remote.SessionInfo, error) { return nil, nil }
func (questionHost) Transcript(context.Context, string) ([]remote.Message, error) {
	return nil, nil
}
func (questionHost) Screen(context.Context) (remote.ScreenResult, error) {
	return remote.ScreenResult{}, errors.New("no screen in tests")
}
func (questionHost) Models(context.Context, string) (remote.ModelsResult, error) {
	return remote.ModelsResult{}, nil
}
func (questionHost) PickModel(context.Context, string, string) (string, error) { return "", nil }
func (questionHost) Cancel(context.Context, string) (bool, error)              { return false, nil }
func (questionHost) SearchSessions(context.Context, string, int) (remote.SearchResult, error) {
	return remote.SearchResult{}, nil
}
func (questionHost) Usage(context.Context, string) (remote.UsageResult, error) {
	return remote.UsageResult{}, nil
}
func (questionHost) WSTree(context.Context, string, int) (remote.WSTreeResult, error) {
	return remote.WSTreeResult{}, nil
}
func (questionHost) WSGit(context.Context) (remote.WSGitResult, error) {
	return remote.WSGitResult{}, nil
}

// hasInkIn reports whether a pixel inside r (inset from its border and
// rounded corners) differs from the colour at the left padding of r, as
// drawn text or a marker does on a flat button.
func hasInkIn(tt *ui.Tester, r ui.Rect) bool {
	img := tt.Image()
	scale := float32(img.Rect.Dx()) / 420
	at := func(x, y float32) color.RGBA {
		return img.RGBAAt(int(x*scale), int(y*scale))
	}
	bg := at(r.X+6, r.Y+r.H/2)
	for y := r.Y + 6; y < r.Y+r.H-6; y += 1 {
		for x := r.X + 6; x < r.X+r.W-6; x += 1 {
			if c := at(x, y); c != bg {
				return true
			}
		}
	}
	return false
}

// TestAskCardSelectsTypesAndAnswers drives the ask_user card on the phone
// against a real remote server: the option rows draw their labels as
// visible text, tapping an option on a single-answer question moves the
// pick, tapping the custom answer field focuses it and typing reaches the
// answer, and the answer button sends what was picked and typed.
func TestAskCardSelectsTypesAndAnswers(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	srv, err := remote.New(remote.Options{
		Listen:          "127.0.0.1:0",
		Workspace:       t.TempDir(),
		DevicesPath:     filepath.Join(t.TempDir(), "devices.json"),
		ApprovalTimeout: 3 * time.Second,
		Host:            questionHost{question: "Which color?", options: []string{"red", "blue"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Stop()
	code, _, _ := srv.PairingInfo()

	a := newApp()
	a.fAddr.Set("http://" + srv.Listening())
	a.fCode.Set(code)
	a.fName.Set("test phone")
	a.doPair()
	waitFor(t, "pairing", func() bool { return a.client() != nil && a.screen.Peek() == "sessions" })

	a.sessionID.Set("s1")
	a.draft.Set("pick a color")
	a.send()
	waitFor(t, "question card", func() bool { return a.ask.Peek() != nil })
	q := a.ask.Peek()
	if q.Question != "Which color?" || len(q.Options) != 2 || q.Multi {
		t.Fatalf("question = %+v", q)
	}

	tt := ui.NewTester(a.view, 420, 800)
	defer tt.Close()
	a.screen.Set("chat")
	tt.Frame()
	for _, want := range []string{"Which color?", "red", "blue"} {
		if !tt.HasText(want) {
			t.Fatalf("ask card lacks %q: %q", want, tt.Texts())
		}
	}
	// The option rows are not blank buttons: their labels are drawn as text
	// inside them, so the pixels inside the row differ from its fill.
	r, ok := tt.Find("red")
	if !ok {
		t.Fatalf("no red option: %q", tt.Texts())
	}
	if !hasInkIn(tt, r) {
		t.Fatalf("the red option row draws no visible text at %+v", r)
	}

	if err := tt.Click("red"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.askPicked.Peek(); len(got) != 1 || got[0] != "red" {
		t.Fatalf("after tapping red picked = %v, want [red]", got)
	}
	if err := tt.Click("blue"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.askPicked.Peek(); len(got) != 1 || got[0] != "blue" {
		t.Fatalf("after tapping blue picked = %v, want [blue] only (single answer)", got)
	}

	// Tapping the answer field gives it the focus, so typing goes there
	// instead of nowhere or the composer.
	if err := tt.Click("自定义回答"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.Focused("自定义回答") {
		t.Fatalf("the answer field did not take the focus on a tap: %q", tt.Texts())
	}
	tt.Type("green")
	if got := a.askCustom.Peek(); got != "green" {
		t.Fatalf("typed answer = %q, want green", got)
	}
	if got := a.draft.Peek(); got != "" {
		t.Fatalf("typing in the answer field went to the composer: draft = %q", got)
	}

	if err := tt.Click("回答"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) && !(a.ask.Peek() == nil && !a.turnBusy.Peek()) {
		time.Sleep(20 * time.Millisecond)
		// The tester only runs callbacks posted to the window on a frame.
		tt.Frame()
	}
	if a.ask.Peek() != nil || a.turnBusy.Peek() {
		t.Fatalf("answer not finished: ask=%+v busy=%v sending=%v status=%q err=%+v lines=%+v",
			a.ask.Peek(), a.turnBusy.Peek(), a.askSending.Peek(), a.status.Peek(), a.errSig.Peek(), a.lines.Peek())
	}
	var got string
	for _, ln := range a.lines.Peek() {
		if ln.kind == "yy" {
			got = ln.text
		}
	}
	if got != "answer:blue、green" {
		t.Fatalf("reply = %q, want the picked option and typed answer", got)
	}
}

// TestToggleOptionSingleAndMulti checks a single-answer question keeps one
// pick while a multiple-answer question adds and removes picks.
func TestToggleOptionSingleAndMulti(t *testing.T) {
	a := newApp()
	a.ask.Set(&askView{ID: "q_1", Question: "One?", Options: []string{"a", "b"}, Multi: false})
	a.toggleOption("a")
	a.toggleOption("b")
	if got := a.askPicked.Peek(); len(got) != 1 || got[0] != "b" {
		t.Fatalf("single answer picked = %v, want [b]", got)
	}
	a.ask.Set(&askView{ID: "q_2", Question: "Many?", Options: []string{"a", "b"}, Multi: true})
	a.askPicked.Set(nil)
	a.toggleOption("a")
	a.toggleOption("b")
	if got := a.askPicked.Peek(); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("multiple answer picked = %v, want [a b]", got)
	}
	a.toggleOption("a")
	if got := a.askPicked.Peek(); len(got) != 1 || got[0] != "b" {
		t.Fatalf("multiple answer after untapping a = %v, want [b]", got)
	}
}
