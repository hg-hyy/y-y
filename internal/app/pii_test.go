package app

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"yy/internal/approval"
	"yy/internal/audit"
)

// TestPIIEgressDialogAndAudit runs a bash curl that would send a phone number
// through the real agent, approval middleware and window: auto mode still
// opens the dialog, the dialog and every audit and approval payload carry the
// category and masked fragment instead of the full number, and the call runs
// once the person allows it.
func TestPIIEgressDialogAndAudit(t *testing.T) {
	home, _ := isolateHome(t)
	var hits atomic.Int32
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, "ok")
	}))
	defer page.Close()
	const phone = "13800138000"
	args, _ := json.Marshal(map[string]string{"command": "curl -s " + page.URL + "/u?phone=" + phone})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "bash", args: string(args)}},
		modelTurn{text: "done"},
	)
	trusted := true
	a, tt := appInProject(t, t.TempDir(), baseURL, &trusted, func(c *config) {
		c.Approval = "auto"
	})
	sendPrompt(t, tt, "fetch it")
	waitDialog(t, tt, a)
	if tt.HasText(phone) {
		t.Fatalf("the dialog leaks the full phone number: %q", tt.Texts())
	}
	if !tt.HasText("[phone number 13****00]") {
		t.Fatalf("the dialog does not show the masked PII fragment: %q", tt.Texts())
	}
	if !tt.HasText("personal data") {
		t.Fatalf("the dialog does not say the call would send personal data: %q", tt.Texts())
	}
	if err := tt.Click("Allow"); err != nil {
		t.Fatalf("click Allow: %v", err)
	}
	waitTurnDone(t, tt, a, 2)
	if got := hits.Load(); got != 1 {
		t.Fatalf("the page was fetched %d times, want 1", got)
	}

	entries := audit.Recent(200)
	sawApproval, sawTool := false, false
	for _, e := range entries {
		if strings.Contains(e.Detail, phone) {
			t.Errorf("audit detail leaks the full phone number: %+v", e)
		}
		if e.Type == audit.TypeApproval && e.Tool == "bash" && strings.Contains(e.Detail, "13****00") {
			sawApproval = true
		}
		if e.Type == audit.TypeTool && e.Tool == "bash" && e.Action == "invoked" && strings.Contains(e.Detail, "13****00") {
			sawTool = true
		}
	}
	if !sawApproval || !sawTool {
		t.Errorf("audit lacks masked approval/tool entries: approval=%v tool=%v entries=%+v", sawApproval, sawTool, entries)
	}
	recs := a.approvals.Peek()
	if len(recs) != 1 || strings.Contains(recs[0].Label, phone) || !strings.Contains(recs[0].Label, "13****00") {
		t.Fatalf("approval record = %+v, want one record with the masked label", recs)
	}
	raw, err := os.ReadFile(filepath.Join(home, ".yy", "approvals.json"))
	if err != nil {
		t.Fatalf("read approvals.json: %v", err)
	}
	if strings.Contains(string(raw), phone) {
		t.Fatalf("approvals.json stores the full phone number: %s", raw)
	}
}

// TestPIIGuardConfigDefaultAndOff checks the PII guard is on by default and
// the config switch turns it off for a real app.
func TestPIIGuardConfigDefaultAndOff(t *testing.T) {
	if !defaultConfig().piiGuard() {
		t.Fatal("defaultConfig must enable the PII guard")
	}
	if !(config{}).piiGuard() {
		t.Fatal("an unset pii_guard must mean on")
	}
	off := false
	if (config{PIIGuard: &off}).piiGuard() {
		t.Fatal("pii_guard false must turn the guard off")
	}
	isolateProfile(t)
	base := config{BaseURL: "http://127.0.0.1:1/v1", APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"}
	cfgOff := base
	cfgOff.PIIGuard = &off
	a := newTestApp(t, cfgOff)
	if d := a.mode().Decide("web_search", `{"query":"who is 13800138000"}`); d.Verdict != approval.Allow {
		t.Fatalf("guard off web_search verdict = %v (%s), want allow", d.Verdict, d.Reason)
	}
	// A new app with the default config turns the guard back on.
	on := newTestApp(t, base)
	if d := on.mode().Decide("web_search", `{"query":"who is 13800138000"}`); d.Verdict != approval.Ask {
		t.Fatalf("guard on web_search verdict = %v (%s), want ask", d.Verdict, d.Reason)
	}
}
