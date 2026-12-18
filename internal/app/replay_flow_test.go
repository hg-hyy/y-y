package app

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	evalpkg "yy/internal/eval"
)

// fillOutcomeFromBodies fills the fields a run's model requests carry: the
// step count, the first request's tool list, the joined request text and the
// tool calls and results of the last request.
func fillOutcomeFromBodies(o *evalpkg.Outcome, bodies []map[string]any) {
	if len(bodies) == 0 {
		return
	}
	o.Steps = len(bodies)
	o.RequestTools = toolNamesOf(bodies[0])
	var b strings.Builder
	for _, body := range bodies {
		b.WriteString(bodyText(body))
		b.WriteByte('\n')
	}
	o.RequestText = b.String()
	last := bodies[len(bodies)-1]
	o.Tools = toolCallNamesOf(last)
	o.ToolResults = toolResultsOf(last)
	o.ToolCalls = len(o.Tools)
}

// recordCase runs one case through a recorder that proxies the scripted fake
// model, and returns the fixture it recorded and the run's outcome.
func recordCase(t *testing.T, c evalpkg.Case) (evalpkg.ReplayFixture, evalpkg.Outcome) {
	t.Helper()
	fm, fakeURL := newFakeModel(t, goldenTurns(c.Script)...)
	rec := &evalpkg.Recorder{Upstream: fakeURL}
	srv := httptest.NewServer(rec.Handler())
	t.Cleanup(srv.Close)
	o, err := runGoldenCaseOn(t, c, srv.URL)
	if err != nil {
		t.Fatalf("record case %s: %v", c.ID, err)
	}
	bodies := make([]map[string]any, 0, fm.requests())
	for i := 0; i < fm.requests(); i++ {
		bodies = append(bodies, fm.bodyAt(i))
	}
	fillOutcomeFromBodies(&o, bodies)
	return rec.Fixture(c.ID, "m", goldenPromptVersion(), o), o
}

// bodyCapture keeps the model requests a replay server received.
type bodyCapture struct {
	mu     sync.Mutex
	bodies []map[string]any
}

func (b *bodyCapture) add(req map[string]any) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.bodies = append(b.bodies, req)
}

func (b *bodyCapture) list() []map[string]any {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]map[string]any(nil), b.bodies...)
}

// replayCase runs one case through the real agent core against a replay
// server serving the fixture, and fills the outcome from the requests the
// server saw.
func replayCase(t *testing.T, c evalpkg.Case, f evalpkg.ReplayFixture, log *evalpkg.ReplayLog) (evalpkg.Outcome, error) {
	t.Helper()
	cap := &bodyCapture{}
	h := evalpkg.ReplayServer(f, log)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var req map[string]any
		_ = json.Unmarshal(raw, &req)
		cap.add(req)
		r.Body = io.NopCloser(bytes.NewReader(raw))
		h.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	o, err := runGoldenCaseOn(t, c, srv.URL)
	if err != nil {
		return o, err
	}
	fillOutcomeFromBodies(&o, cap.list())
	return o, nil
}

// replayReadCase is a small tool case used to record and replay: one
// read_file call and a final answer that repeats the file's text.
func replayReadCase() evalpkg.Case {
	return evalpkg.Case{
		ID:     "replay-read",
		Prompt: "Read note.txt and tell me what it says.",
		Files:  map[string]string{"note.txt": "alpha from the note\n"},
		Script: []evalpkg.Turn{
			{Tool: "read_file", Args: `{"path": "note.txt"}`},
			{Text: "The note says alpha from the note."},
		},
		Expect: evalpkg.Expect{
			Tools:         []string{"read_file"},
			FinalContains: []string{"alpha from the note"},
			MaxSteps:      2,
			MaxToolCalls:  1,
		},
	}
}

// TestReplayRoundTrip records a golden-style case through the recorder, saves
// and reloads the fixture, replays it through the real agent core and checks
// the replay reproduces the tool sequence and the final answer with no drift.
func TestReplayRoundTrip(t *testing.T) {
	c := replayReadCase()
	fixture, recorded := recordCase(t, c)
	if len(fixture.Exchanges) != 2 {
		t.Fatalf("recorded %d exchanges, want 2", len(fixture.Exchanges))
	}
	if !reflect.DeepEqual(fixture.Tools, []string{"read_file"}) {
		t.Fatalf("recorded tools = %v, want [read_file]", fixture.Tools)
	}
	if fixture.Final != recorded.Final || !strings.Contains(fixture.Final, "alpha from the note") {
		t.Fatalf("recorded final = %q, want the run's answer", fixture.Final)
	}
	if fixture.PromptVersion == "" || fixture.RecordedAt == "" || fixture.Model != "m" {
		t.Fatalf("fixture metadata = %+v", fixture)
	}

	path := filepath.Join(t.TempDir(), "replay-read.json")
	if err := evalpkg.SaveReplayFixture(path, fixture); err != nil {
		t.Fatalf("save fixture: %v", err)
	}
	loaded, err := evalpkg.LoadReplayFixture(path)
	if err != nil {
		t.Fatalf("load fixture: %v", err)
	}
	if !reflect.DeepEqual(loaded, fixture) {
		t.Fatalf("fixture round trip changed it: %+v != %+v", loaded, fixture)
	}

	log := &evalpkg.ReplayLog{}
	replayed, err := replayCase(t, c, loaded, log)
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	if ok, detail := evalpkg.Check(c, replayed); !ok {
		t.Fatalf("replayed case failed: %s", detail)
	}
	diff := evalpkg.DiffReplay(loaded, replayed, log)
	if diff.Changed || diff.Drifted || diff.ToolsChanged || diff.FinalChanged {
		t.Fatalf("replay of the same case changed: %+v", diff)
	}
	if diff.Requests != 2 {
		t.Fatalf("replay saw %d requests, want 2", diff.Requests)
	}

	// A changed tool sequence is reported as a behavior change even when the
	// requests match: the diff names the tools and the case.
	otherTools := loaded
	otherTools.Tools = []string{"read_file", "write_file"}
	log2 := &evalpkg.ReplayLog{}
	replayed2, err := replayCase(t, c, otherTools, log2)
	if err != nil {
		t.Fatalf("replay with other tools: %v", err)
	}
	d2 := evalpkg.DiffReplay(otherTools, replayed2, log2)
	if !d2.Changed || !d2.ToolsChanged || !strings.Contains(d2.Detail, "tool sequence") || d2.CaseID != c.ID {
		t.Fatalf("tool change diff = %+v, want a tool sequence change for %s", d2, c.ID)
	}
}

// TestReplayPointsAtChangedCase records two cases, changes one prompt and
// replays both: the untouched case still matches while the changed one drifts
// at its first request and the diff names that case. A recorded answer that
// differs from the replayed answer is named as a final-answer change.
func TestReplayPointsAtChangedCase(t *testing.T) {
	c1 := evalpkg.Case{
		ID:     "replay-hello",
		Prompt: "Say hello in one word.",
		Script: []evalpkg.Turn{{Text: "hello"}},
		Expect: evalpkg.Expect{Tools: []string{}, FinalContains: []string{"hello"}, MaxSteps: 1},
	}
	c2 := evalpkg.Case{
		ID:     "replay-goodbye",
		Prompt: "Say goodbye in one word.",
		Script: []evalpkg.Turn{{Text: "goodbye"}},
		Expect: evalpkg.Expect{Tools: []string{}, FinalContains: []string{"goodbye"}, MaxSteps: 1},
	}
	f1, _ := recordCase(t, c1)
	f2, _ := recordCase(t, c2)

	log1 := &evalpkg.ReplayLog{}
	o1, err := replayCase(t, c1, f1, log1)
	if err != nil {
		t.Fatalf("replay %s: %v", c1.ID, err)
	}
	d1 := evalpkg.DiffReplay(f1, o1, log1)
	if d1.Changed || d1.CaseID != c1.ID {
		t.Fatalf("unchanged case %s reported a change: %+v", c1.ID, d1)
	}

	changed := c2
	changed.Prompt = "Say farewell in one word."
	log2 := &evalpkg.ReplayLog{}
	o2, err := replayCase(t, changed, f2, log2)
	if err != nil {
		t.Fatalf("replay %s with changed prompt: %v", c2.ID, err)
	}
	d2 := evalpkg.DiffReplay(f2, o2, log2)
	if !d2.Changed || !d2.Drifted || d2.DriftAt != 1 || d2.CaseID != c2.ID {
		t.Fatalf("changed case diff = %+v, want drift at request 1 for %s", d2, c2.ID)
	}
	if !strings.Contains(d2.Detail, "request 1 differs from the recording") {
		t.Fatalf("changed case detail = %q", d2.Detail)
	}
	if d1.Changed {
		t.Fatalf("the untouched case must stay unchanged: %+v", d1)
	}

	// The recorded run answered something else: the replay names the final
	// answer change for that case.
	older := f2
	older.Final = "the older answer"
	log3 := &evalpkg.ReplayLog{}
	o3, err := replayCase(t, c2, older, log3)
	if err != nil {
		t.Fatalf("replay %s against an older final: %v", c2.ID, err)
	}
	d3 := evalpkg.DiffReplay(older, o3, log3)
	if !d3.Changed || !d3.FinalChanged || d3.ToolsChanged || d3.CaseID != c2.ID {
		t.Fatalf("older final diff = %+v, want a final answer change for %s", d3, c2.ID)
	}
	if !strings.Contains(d3.Detail, "final answer changed") {
		t.Fatalf("older final detail = %q", d3.Detail)
	}
}
