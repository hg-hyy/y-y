package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/microsoft/agent-framework-go/tool"

	"yy/internal/approval"
	"yy/internal/guard"
	"yy/internal/runtime"
)

// TestFetchURLAskRuleAfterDialogApproval checks end to end through the UI
// dialog and Guard middleware that approving a fetch_url call whose host
// matches an "ask" network rule actually fetches the page.
func TestFetchURLAskRuleAfterDialogApproval(t *testing.T) {
	isolateProfile(t)
	if err := guard.AddNetworkRule("127.0.0.1", "ask", "test ask host"); err != nil {
		t.Fatal(err)
	}
	var hits atomic.Int32
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		hits.Add(1)
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, "hello ask page")
	}))
	defer page.Close()

	args, _ := json.Marshal(map[string]string{"url": page.URL})
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "fetch_url", args: string(args)}},
		modelTurn{text: "fetched ok"},
	)
	// Auto mode would normally allow fetch_url without a dialog; the "ask"
	// network rule is what surfaces the dialog here.
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	tt.Type("read the page")
	if err := tt.Click("Send"); err != nil {
		t.Fatal(err)
	}
	waitDialog(t, tt, a)
	if err := tt.Click("Allow and remember"); err != nil {
		t.Fatalf("click Allow: %v", err)
	}
	waitTurnDone(t, tt, a, 2)

	if got := hits.Load(); got != 1 {
		t.Fatalf("page fetched %d times after approving ask network rule, want 1 (FetchText wrongly refused ask?)", got)
	}
	joined := strings.Join(fm.lastToolResults(), "\n")
	if !strings.Contains(joined, "hello ask page") {
		t.Fatalf("model tool result %q does not contain the fetched page body", joined)
	}
}

// TestFetchURLUnsafeAndRunScriptAskSemantics checks that unsafe mode fetches
// ask-rule hosts without a dialog, while a script's internal fetch still
// refuses ask-rule URLs even when the run_script call itself was approved.
func TestFetchURLUnsafeAndRunScriptAskSemantics(t *testing.T) {
	isolateProfile(t)
	if err := guard.AddNetworkRule("127.0.0.1", "ask", "test ask host"); err != nil {
		t.Fatal(err)
	}
	var hits atomic.Int32
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		hits.Add(1)
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, "UNSAFE_OK_BODY")
	}))
	defer page.Close()

	t.Run("fetchText in unsafe resolution", func(t *testing.T) {
		// In Unsafe sessions the model tool list is intentionally minimal
		// (toolsMinimal() returns true and fetch_url is not mounted); callers
		// of fetchText that already resolved "ask" in unsafe pass the flag.
		before := hits.Load()
		out, err := fetchText(runtime.WithFetchAskAllowed(context.Background()), page.URL)
		if err != nil || !strings.Contains(out, "UNSAFE_OK_BODY") {
			t.Fatalf("unsafe-resolved fetchText failed: out=%q err=%v", out, err)
		}
		if got := hits.Load(); got != before+1 {
			t.Fatalf("unsafe-resolved fetchText hit server %d times, want 1", got-before)
		}
	})

	t.Run("run_script fetch refuses ask despite approved script", func(t *testing.T) {
		on := true
		a := newTestApp(t, config{Theme: "dark", Approval: "ask", Tools: toolConfig{Web: &on}})
		tl, ok := runScriptTool(a).(tool.FuncTool)
		if !ok {
			t.Fatal("run_script tool is not a FuncTool")
		}
		before := hits.Load()
		// Simulate the ctx Guard passes after the person approved run_script.
		ctx := approval.WithPersonApproval(context.Background(), true)
		args, _ := json.Marshal(map[string]string{"script": `fetch("` + page.URL + `")`})
		out, err := tl.Call(ctx, string(args))
		if err != nil {
			t.Fatalf("run_script call error: %v", err)
		}
		if got := hits.Load(); got != before {
			t.Fatalf("run_script internal fetch reached an ask-rule URL without its own dialog: hitsDelta=%d out=%v", got-before, out)
		}
		if !strings.Contains(outString(out), "ask") {
			t.Fatalf("run_script result %v does not mention the (ask) network refusal", out)
		}
	})
}

func outString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	b, _ := json.Marshal(v)
	return string(b)
}
