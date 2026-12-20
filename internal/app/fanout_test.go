package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"yy/internal/sandbox"
	"yy/internal/tools"
)

// fanoutSSE writes one streamed text answer the way the fake model does.
func fanoutSSE(w http.ResponseWriter, text string, usage *modelUsage) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.WriteHeader(http.StatusOK)
	fl, _ := w.(http.Flusher)
	write := func(format string, args ...any) {
		fmt.Fprintf(w, format, args...)
		if fl != nil {
			fl.Flush()
		}
	}
	write(`data: {"id":"1","object":"chat.completion.chunk","created":0,"model":"m","choices":[{"index":0,"delta":{"content":%q},"finish_reason":null}]}`+"\n\n", text)
	write(`data: {"id":"1","object":"chat.completion.chunk","created":0,"model":"m","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}` + "\n\n")
	if usage != nil {
		write(`data: {"id":"1","object":"chat.completion.chunk","created":0,"model":"m","choices":[],"usage":{"prompt_tokens":%d,"completion_tokens":%d,"total_tokens":%d}}`+"\n\n",
			usage.prompt, usage.completion, usage.prompt+usage.completion)
	}
	write("data: [DONE]\n\n")
}

// questionOf pulls the Q-tag ("Q1", "Q2", ...) out of a request's user text.
func questionOf(req map[string]any) string {
	for _, u := range userTextsOf(req) {
		for i := 1; i <= 3; i++ {
			if tag := fmt.Sprintf("Q%d:", i); strings.Contains(u, tag) {
				return tag
			}
		}
	}
	return ""
}

// TestFanoutRunsBranchesInParallelAndInOrder checks three questions run in
// parallel (all three model calls are in flight at once), the reports come
// back in the order asked with per-item headers, and the branches' usage is
// folded into the main turn's meter.
func TestFanoutRunsBranchesInParallelAndInOrder(t *testing.T) {
	isolateProfile(t)
	var mu sync.Mutex
	active, maxActive := 0, 0
	var three sync.WaitGroup
	three.Add(3)
	ready := make(chan struct{})
	go func() { three.Wait(); close(ready) }()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		_ = json.Unmarshal(body, &req)
		tag := questionOf(req)
		mu.Lock()
		active++
		if active > maxActive {
			maxActive = active
		}
		mu.Unlock()
		three.Done()
		select {
		case <-ready:
		case <-time.After(3 * time.Second):
		}
		mu.Lock()
		active--
		mu.Unlock()
		fanoutSSE(w, "Report for "+strings.TrimSuffix(tag, ":"), &modelUsage{prompt: 100, completion: 20})
	}))
	defer srv.Close()
	a := newTestApp(t, config{BaseURL: srv.URL + "/v1", APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	lim := newTurnLimits(30)
	ctx := withTurnLimits(context.Background(), lim)
	ctx = sandbox.WithWorkspace(ctx, t.TempDir(), sandbox.WorkspaceWrite)
	start := time.Now()
	out := a.fanout(ctx, tools.FanoutInput{Questions: []string{"Q1: alpha?", "Q2: beta?", "Q3: gamma?"}})
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("fanout took %s with three blocked branches; want them concurrent", elapsed)
	}
	if maxActive != 3 {
		t.Fatalf("max concurrent subagent calls = %d, want 3 (branches are serial)", maxActive)
	}
	if strings.HasPrefix(out, "Error:") {
		t.Fatalf("fanout = %q, want three reports", out)
	}
	i1, i2, i3 := strings.Index(out, "1) Q1: alpha?"), strings.Index(out, "2) Q2: beta?"), strings.Index(out, "3) Q3: gamma?")
	if i1 < 0 || i2 < 0 || i3 < 0 || !(i1 < i2 && i2 < i3) {
		t.Fatalf("items are not in the order asked:/n%s", out)
	}
	for _, want := range []string{"Report for Q1", "Report for Q2", "Report for Q3", "1) Q1: alpha? — "} {
		if !strings.Contains(out, want) {
			t.Fatalf("fanout result missing %q:/n%s", want, out)
		}
	}
	if lim.inputTokens != 300 || lim.usageCalls != 3 {
		t.Fatalf("turn meter = %d input tokens over %d calls, want 300 over 3 (branches absorbed)", lim.inputTokens, lim.usageCalls)
	}
}

// TestFanoutIsolatesBranchFailure checks one failing branch is reported as an
// "Error: ..." item while the other branches still answer and the overall
// result is not an error the main agent would discard.
func TestFanoutIsolatesBranchFailure(t *testing.T) {
	isolateProfile(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		_ = json.Unmarshal(body, &req)
		switch questionOf(req) {
		case "Q1:":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"message":"boom","type":"invalid_request_error"}}`)
		case "Q2:":
			fanoutSSE(w, "Report for Q2", nil)
		default:
			fanoutSSE(w, "Report for Q3", nil)
		}
	}))
	defer srv.Close()
	a := newTestApp(t, config{BaseURL: srv.URL + "/v1", APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	ctx := sandbox.WithWorkspace(context.Background(), t.TempDir(), sandbox.WorkspaceWrite)
	out := a.fanout(ctx, tools.FanoutInput{Questions: []string{"Q1: broken?", "Q2: ok one?", "Q3: ok two?"}})
	if strings.HasPrefix(out, "Error:") {
		t.Fatalf("fanout with one failed branch = %q, want one failing item and two reports", out)
	}
	for _, want := range []string{"1) Q1: broken?", "Error: research subagent failed", "2) Q2: ok one?", "Report for Q2", "3) Q3: ok two?", "Report for Q3"} {
		if !strings.Contains(out, want) {
			t.Fatalf("fanout result missing %q:/n%s", want, out)
		}
	}
}

// TestFanoutInputRulesAndCaps checks bad input is refused without a model
// call, and the per-question cap and the 12000-rune total cap both hold:
// the first report fills 8000, the second gets the remaining 4000 with the
// cut marker, and the third is omitted.
func TestFanoutInputRulesAndCaps(t *testing.T) {
	isolateProfile(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		_ = json.Unmarshal(body, &req)
		tag := strings.TrimSuffix(questionOf(req), ":")
		fanoutSSE(w, tag+strings.Repeat("z", 9000), nil)
	}))
	defer srv.Close()
	a := newTestApp(t, config{BaseURL: srv.URL + "/v1", APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	ctx := sandbox.WithWorkspace(context.Background(), t.TempDir(), sandbox.WorkspaceWrite)
	if got := a.fanout(ctx, tools.FanoutInput{}); !strings.Contains(got, "Error: pass 1 to 3") {
		t.Fatalf("empty questions = %q, want the input error", got)
	}
	if got := a.fanout(ctx, tools.FanoutInput{Questions: []string{" ", ""}}); !strings.Contains(got, "Error: pass 1 to 3") {
		t.Fatalf("blank questions = %q, want the input error", got)
	}
	if got := a.fanout(ctx, tools.FanoutInput{Questions: []string{"Q1: a", "Q2: b", "Q3: c", "Q4: d"}}); !strings.Contains(got, "Error: fanout takes at most 3 questions") {
		t.Fatalf("four questions = %q, want the input error", got)
	}
	out := a.fanout(ctx, tools.FanoutInput{Questions: []string{"Q1: a?", "Q2: b?", "Q3: c?"}, MaxCharsPer: 8000})
	if n := utf8.RuneCountInString(out); n > fanoutTotalChars+600 {
		t.Fatalf("combined result is %d runes, over the %d total cap (plus headers)", n, fanoutTotalChars)
	}
	for _, want := range []string{"1) Q1: a?", "2) Q2: b?", "3) Q3: c?", "(report truncated)", "(omitted: the fanout total result limit was reached)"} {
		if !strings.Contains(out, want) {
			t.Fatalf("fanout result missing %q", want)
		}
	}
}

// TestFanoutSuppressedByResearchGroupOff checks fanout mounts with the
// research group only: a default session (research off) offers neither tool.
func TestFanoutSuppressedByResearchGroupOff(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "http://127.0.0.1:1/v1", APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	names := strings.Join(a.toolNames(), ",")
	if strings.Contains(names, "fanout") || strings.Contains(names, "research") {
		t.Fatalf("the default surface mounts research tools: %s", names)
	}
	on := true
	a.cfgMu.Lock()
	a.cfg.Tools.Research = &on
	a.cfgMu.Unlock()
	names = strings.Join(a.toolNames(), ",")
	if !strings.Contains(names, "research") || !strings.Contains(names, "fanout") {
		t.Fatalf("research group on mounts %s, want research and fanout", names)
	}
}

// TestFanoutToolEndToEnd runs the real agent over the fake model: the main
// agent calls fanout with two questions, each branch runs its own read-only
// subagent (research prompt, read-only tools, no research/fanout), the main
// request carries both numbered reports, and each branch leaves a record
// named by question ordinal.
func TestFanoutToolEndToEnd(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "fanout", args: `{"questions":["where is alpha?","where is beta?"],"max_chars_per":300}`}},
		modelTurn{text: "Report alpha"},
		modelTurn{text: "Report beta"},
		modelTurn{text: "Combined answer"},
	)
	trusted := true
	a, tt := projectAppWithEdit(t, dir, baseURL, &trusted, withGroups("research"))
	sendAndWait(t, tt, a, "fan out")
	if got := fm.requests(); got != 4 {
		t.Fatalf("model requests = %d, want 4 (main call, two subagents, main answer)", got)
	}
	if names := toolNamesOf(fm.bodyAt(0)); !hasString(names, "fanout") || !hasString(names, "research") {
		t.Errorf("the main request offers %v, want research and fanout", names)
	}
	for _, i := range []int{1, 2} {
		sub := fm.bodyAt(i)
		if sys := systemTextOf(sub); !strings.Contains(sys, "read-only research subagent") {
			t.Errorf("branch %d system prompt = %q", i, sys)
		}
		subTools := toolNamesOf(sub)
		if hasString(subTools, "fanout") || hasString(subTools, "research") {
			t.Errorf("branch %d offers delegation tools: %v", i, subTools)
		}
		for _, name := range subTools {
			if !researchTools[name] {
				t.Errorf("branch %d offers %q, outside the read-only set: %v", i, name, subTools)
			}
		}
	}
	main := strings.Join(toolResultsOf(fm.bodyAt(3)), "\n")
	for _, want := range []string{"1) where is alpha?", "2) where is beta?", "Report alpha", "Report beta"} {
		if !strings.Contains(main, want) {
			t.Fatalf("main tool results missing %q:/n%s", want, main)
		}
	}
	if got := lastReplyText(a); got != "Combined answer" {
		t.Fatalf("reply = %q, want the main answer", got)
	}
	rcdir := filepath.Join(a.cur.store.Dir(), "research")
	ents, err := os.ReadDir(rcdir)
	if err != nil {
		t.Fatalf("research records folder: %v", err)
	}
	items := map[int]bool{}
	for _, e := range ents {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(rcdir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		var rec researchRecord
		if err := json.Unmarshal(data, &rec); err != nil {
			t.Fatal(err)
		}
		if rec.Status == "ok" && rec.Item > 0 {
			items[rec.Item] = true
		}
		if rec.Item > 0 && !strings.Contains(e.Name(), fmt.Sprintf("-q%d-", rec.Item)) {
			t.Errorf("record %s does not carry its question ordinal %d", e.Name(), rec.Item)
		}
	}
	if len(ents) != 2 || !items[1] || !items[2] {
		t.Fatalf("research records = %v (items %v), want two ok records for q1 and q2", ents, items)
	}
}
