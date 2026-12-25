package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"yy/internal/compact"
	"yy/internal/yyhome"
)

// writeLearnedLimit puts a learned context window for model at baseURL into
// the profile's context-limits.json.
func writeLearnedLimit(t *testing.T, model, baseURL string, limit int) {
	t.Helper()
	path, err := yyhome.Path(contextLimitsFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(map[string]int{compact.LimitKey(model, baseURL): limit})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestOverflowRefusalTeachesAndPersistsLimit: a provider refusal naming its
// maximum context length clamps the compactor before the forced summary, the
// retried turn succeeds, and the learned window is written to the profile.
func TestOverflowRefusalTeachesAndPersistsLimit(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	writeModelsJSON(t, `{"tiny":{"input":1,"output":1,"context_window":200000}}`)
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer"},
		modelTurn{status: 400, errBody: `{"error":{"message":"This model's maximum context length is 8192 tokens. However, you requested 9000 tokens.","type":"invalid_request_error","code":"context_length_exceeded"}}`},
		modelTurn{text: testSummary},
		modelTurn{text: "second answer"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, func(cfg *config) {
		cfg.Model = "tiny"
	})
	big := "BIGPROMPTSTART " + strings.Repeat("a", 10000) + " BIGPROMPTEND"
	sendPrompt(t, tt, big)
	waitTurnDone(t, tt, a, 2)
	before := a.model.getCompactor().Limit()
	if before <= 8192 {
		t.Fatalf("compactor limit before the refusal = %d, want well above 8192", before)
	}

	sendPrompt(t, tt, "second question")
	waitTurnDone(t, tt, a, 4)
	if n := summaryRequests(fm); n != 1 {
		t.Fatalf("summarizer requests = %d, want 1 (the forced summary after the refusal)", n)
	}
	after := a.model.getCompactor().Limit()
	if after <= 0 || after >= before || after > 8192 {
		t.Fatalf("compactor limit after the refusal = %d, want (0, 8192] and below %d", after, before)
	}
	if !tt.HasText("second answer") {
		t.Fatal("the turn did not succeed after the forced summary")
	}
	path, err := yyhome.Path(contextLimitsFile)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("learned limit was not persisted: %v", err)
	}
	var learned map[string]int
	if err := json.Unmarshal(raw, &learned); err != nil {
		t.Fatal(err)
	}
	if got := learned[compact.LimitKey("tiny", baseURL)]; got != 8192 {
		t.Fatalf("persisted limit for the endpoint = %d, want 8192 (all: %v)", got, learned)
	}
}

// TestLearnedLimitAppliedWhenAgentBuilds: a window learned in an earlier run
// caps the compactor from the moment the agent is built.
func TestLearnedLimitAppliedWhenAgentBuilds(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	writeModelsJSON(t, `{"tiny":{"input":1,"output":1,"context_window":200000}}`)
	_, baseURL := newFakeModel(t, modelTurn{text: "hello"})
	writeLearnedLimit(t, "tiny", baseURL, 8192)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, func(cfg *config) {
		cfg.Model = "tiny"
	})
	sendPrompt(t, tt, "hi")
	waitTurnDone(t, tt, a, 2)
	if got := a.model.getCompactor().Limit(); got <= 0 || got > 8192 {
		t.Fatalf("compactor limit = %d, want (0, 8192] from the learned bound", got)
	}
}
