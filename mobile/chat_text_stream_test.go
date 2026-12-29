package main

import (
	"strings"
	"testing"

	"yy/internal/remoteclient"
)

// lineKinds renders the chat lines as "kind:text" for compact comparison.
func lineKinds(ls []chatLine) []string {
	out := make([]string, 0, len(ls))
	for _, ln := range ls {
		out = append(out, ln.kind+":"+ln.text)
	}
	return out
}

func assertLines(t *testing.T, a *app, want ...string) {
	t.Helper()
	got := lineKinds(a.lines.Peek())
	if len(got) != len(want) {
		t.Fatalf("lines = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("line %d = %q, want %q (all: %q)", i, got[i], want[i], got)
		}
	}
}

// The runtime sends the turn's whole text so far on every text_delta: the
// text accumulates across the tool steps of one turn. The phone must show
// each step's new text once, in order, instead of repeating everything
// written before the tool call after every tool call.
func TestTextAcrossToolCallsIsNotDuplicated(t *testing.T) {
	a := newApp()
	a.sessionID.Set("s1")

	a.handleEvent(remoteclient.Event{Type: remoteclient.EventUser, Text: "fix the build"})
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventText, Text: "Let me look."})
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventText, Text: "Let me look at the file."})
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventToolCall, CallID: "c1", Lead: "read", Strong: "a.go"})
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventToolResult, CallID: "c1", Text: "ok"})
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventToolEnd, CallID: "c1"})
	// The second model reply starts after the tool call, and its text_delta
	// carries the first reply's text again followed by the new part.
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventText, Text: "Let me look at the file.The bug is in a.go."})
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventText, Text: "Let me look at the file.The bug is in a.go.Fixed."})
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventToolCall, CallID: "c2", Lead: "edit", Strong: "a.go"})
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventToolEnd, CallID: "c2"})
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventText, Text: "Let me look at the file.The bug is in a.go.Fixed.Done."})
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventTurnDone})

	assertLines(t, a,
		"user:fix the build",
		"yy:Let me look at the file.",
		"tool:✓ read a.go",
		"yy:The bug is in a.go.Fixed.",
		"tool:✓ edit a.go",
		"yy:Done.",
	)
}

// Replaying a turn from its first event on top of the transcript the phone
// loaded (opening a chat while the turn runs) must give the same lines as
// following it live: no repeated user message and no repeated reply text.
func TestReplayOnLoadedTranscriptDoesNotDuplicate(t *testing.T) {
	a := newApp()
	a.sessionID.Set("s1")
	a.lines.Set(linesFromMessages([]remoteclient.Message{
		{Role: "user", Text: "earlier question"},
		{Role: "assistant", Text: "earlier answer"},
	}))

	a.handleEvent(remoteclient.Event{Type: remoteclient.EventUser, Text: "new question"})
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventText, Text: "Checking."})
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventToolCall, CallID: "c1", Lead: "run", Strong: "go test"})
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventToolEnd, CallID: "c1"})
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventText, Text: "Checking.All green."})
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventTurnDone})

	assertLines(t, a,
		"user:earlier question",
		"yy:earlier answer",
		"user:new question",
		"yy:Checking.",
		"tool:✓ run go test",
		"yy:All green.",
	)
}

// After a transcript reload the fresh transcript may already hold the reply
// whose text_delta events are still replayed; the reply must not be shown a
// second time.
func TestReplayedTextAlreadyInTranscriptIsNotDuplicated(t *testing.T) {
	a := newApp()
	a.sessionID.Set("s1")
	a.lines.Set([]chatLine{
		{kind: "user", text: "q"},
		{kind: "yy", text: "final answer"},
	})
	a.streaming = false

	a.handleEvent(remoteclient.Event{Type: remoteclient.EventText, Text: "final answer"})
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventTurnDone})

	assertLines(t, a, "user:q", "yy:final answer")
}

// A retried attempt resets the turn's text and starts it over in the same
// reply line instead of leaving the failed attempt above the new one.
func TestTextResetReusesStreamingLine(t *testing.T) {
	a := newApp()
	a.sessionID.Set("s1")

	a.handleEvent(remoteclient.Event{Type: remoteclient.EventUser, Text: "q"})
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventText, Text: "draft answer"})
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventTextReset})
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventText, Text: "final answer"})
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventTurnDone})

	assertLines(t, a, "user:q", "yy:final answer")
}

// A second turn starts with its own text cursor: text that does not continue
// the previous turn's reply is shown as a new reply line.
func TestSecondTurnTextStartsFresh(t *testing.T) {
	a := newApp()
	a.sessionID.Set("s1")

	a.handleEvent(remoteclient.Event{Type: remoteclient.EventUser, Text: "q1"})
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventText, Text: "answer one"})
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventTurnDone})
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventUser, Text: "q2"})
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventText, Text: "answer two"})
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventTurnDone})

	assertLines(t, a, "user:q1", "yy:answer one", "user:q2", "yy:answer two")
}

// A long turn that streams many text chunks keeps each chunk once: the
// number of reply lines is the number of steps, not the number of deltas.
func TestStreamingDeltasKeepOneLinePerStep(t *testing.T) {
	a := newApp()
	a.sessionID.Set("s1")
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventUser, Text: "q"})
	full := ""
	for i := 0; i < 50; i++ {
		full += "x"
		a.handleEvent(remoteclient.Event{Type: remoteclient.EventText, Text: full})
	}
	if got := len(a.lines.Peek()); got != 2 {
		t.Fatalf("lines after 50 deltas = %d: %q", got, lineKinds(a.lines.Peek()))
	}
	if ls := a.lines.Peek(); ls[1].text != strings.Repeat("x", 50) {
		t.Fatalf("reply text = %q", ls[1].text)
	}
}
