package runtime

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"yy/internal/approval"
	"yy/internal/guard"
)

// TestFetchTextAskRuleApprovalSemantics checks that an "ask" network rule is
// refused without a dialog (bare ctx and run_script's dialog-free fetch) but
// allowed once the person approved this call in the dialog or when the
// caller resolved ask in unsafe mode, while "deny" is refused regardless.
func TestFetchTextAskRuleApprovalSemantics(t *testing.T) {
	freshFetchPolicy(t, 0)
	home := t.TempDir()
	for _, d := range []string{"AppData/Roaming", "AppData/Local", "Temp"} {
		if err := os.MkdirAll(filepath.Join(home, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "AppData", "Local"))
	t.Setenv("TEMP", filepath.Join(home, "Temp"))
	t.Setenv("TMP", filepath.Join(home, "Temp"))

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		hits.Add(1)
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, "ASK_PAGE_BODY")
	}))
	defer srv.Close()

	if err := guard.AddNetworkRule("127.0.0.1", "ask", "ask rule test"); err != nil {
		t.Fatal(err)
	}

	// 1. Bare context (no dialog) still refuses ask and never contacts the host.
	if _, err := FetchText(context.Background(), srv.URL); err == nil || !strings.Contains(err.Error(), "(ask)") {
		t.Fatalf("bare ctx FetchText on ask host: err = %v, want (ask) refusal", err)
	}
	if got := hits.Load(); got != 0 {
		t.Fatalf("bare ctx hit the server %d times, want 0", got)
	}

	// 2. Explicit dialog approval (PersonApproved on ctx) allows the first hop.
	ctxApproved := approval.WithPersonApproval(context.Background(), true)
	out, err := FetchText(ctxApproved, srv.URL)
	if err != nil || !strings.Contains(out, "ASK_PAGE_BODY") {
		t.Fatalf("dialog-approved FetchText failed: out=%q err=%v", out, err)
	}

	// 3. Unsafe mode resolution (WithFetchAskAllowed) allows without a dialog.
	ctxUnsafe := WithFetchAskAllowed(context.Background())
	if out, err := FetchText(ctxUnsafe, srv.URL); err != nil || !strings.Contains(out, "ASK_PAGE_BODY") {
		t.Fatalf("unsafe-equivalent FetchText failed: out=%q err=%v", out, err)
	}
	if got := hits.Load(); got != 2 {
		t.Fatalf("approved fetches hit the server %d times, want 2", got)
	}

	// 4. run_script's dialog-free wrapper refuses ask even inside an approved
	// run_script call context (outer approval must not leak into script URLs).
	ctxScript := WithFetchAskPromptRequired(approval.WithPersonApproval(WithFetchAskAllowed(context.Background()), true))
	if _, err := FetchText(ctxScript, srv.URL); err == nil || !strings.Contains(err.Error(), "(ask)") {
		t.Fatalf("run_script-style FetchText on ask host: err = %v, want (ask) refusal", err)
	}
	if got := hits.Load(); got != 2 {
		t.Fatalf("script fetch leaked through ask rule, hits=%d want 2", got)
	}

	// 5. deny rules still refuse even with both approval markers present.
	if err := guard.AddNetworkRule("127.0.0.1", "deny", "deny rule test"); err != nil {
		t.Fatal(err)
	}
	ctxBoth := WithFetchAskAllowed(approval.WithPersonApproval(context.Background(), true))
	if _, err := FetchText(ctxBoth, srv.URL); err == nil || !strings.Contains(err.Error(), "(deny)") {
		t.Fatalf("deny rule with approval markers: err = %v, want (deny) refusal", err)
	}
	if got := hits.Load(); got != 2 {
		t.Fatalf("deny rule contacted server, hits=%d want 2", got)
	}
}
