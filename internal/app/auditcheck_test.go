package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"yy/internal/audit"
	"yy/internal/yyhome"
)

// TestAuditSelfCheckReportsBreak checks the startup check passes on a clean
// trail and names a trimmed one, and that export refuses the trimmed trail.
func TestAuditSelfCheckReportsBreak(t *testing.T) {
	isolateProfile(t)
	for i := 0; i < 2; i++ {
		if err := audit.Append(audit.Entry{Type: audit.TypeTool, Tool: "bash", Detail: "call"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := auditSelfCheck(); err != nil {
		t.Fatalf("clean trail failed self check: %v", err)
	}
	path, err := yyhome.Path(audit.FileName)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if err := os.WriteFile(path, []byte(lines[0]+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := auditSelfCheck(); err == nil || !strings.Contains(err.Error(), "anchor") {
		t.Fatalf("trimmed trail self check = %v; want an anchor failure", err)
	}
	if _, err := exportAuditLog(); err == nil {
		t.Errorf("exportAuditLog exported a broken trail")
	}
}

// TestAuditUnavailableIsNotABreak checks that a trail whose lock cannot be
// opened is reported as unavailable, not as a broken chain.
func TestAuditUnavailableIsNotABreak(t *testing.T) {
	isolateProfile(t)
	if err := audit.Append(audit.Entry{Type: audit.TypeTool, Tool: "bash", Detail: "call"}); err != nil {
		t.Fatal(err)
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(cache, "yy", "audit.lock")
	if err := os.Remove(lock); err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	if err := os.Mkdir(lock, 0o700); err != nil {
		t.Fatal(err)
	}
	err = auditSelfCheck()
	if err == nil {
		t.Fatal("the self check passed with the lock file replaced by a folder")
	}
	if !errors.Is(err, audit.ErrUnavailable) {
		t.Fatalf("self check error = %v, want ErrUnavailable", err)
	}
	title, prefix := auditProblemText(err)
	if title != "Audit log unavailable" || !strings.HasPrefix(prefix, "The audit log could not be reached") {
		t.Fatalf("problem text = %q / %q", title, prefix)
	}
}

// TestRedLineRefusalIsAudited runs a prohibited command through the real
// agent: no approval dialog opens, the model sees the refusal, and the audit
// trail records the red line with its rule code.
func TestRedLineRefusalIsAudited(t *testing.T) {
	isolateProfile(t)
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "bash", args: `{"command":"bcdedit"}`}},
		modelTurn{text: "refused"},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "network"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	sendPrompt(t, tt, "run bcdedit")
	waitTurnDone(t, tt, a, 2)
	if a.askOpen.Peek() {
		t.Fatal("the red line opened an approval dialog")
	}
	joined := strings.Join(fm.lastToolResults(), "\n")
	if !strings.Contains(joined, "替代方案") {
		t.Fatalf("the model did not see the refusal: %q", joined)
	}
	for _, e := range audit.Recent(100) {
		if e.Type == audit.TypeRedline && e.Tool == "bash" && e.Action == "refused" {
			if e.Detail != "IRREVERSIBLE_SYSTEM" {
				t.Fatalf("red-line audit detail = %q, want IRREVERSIBLE_SYSTEM", e.Detail)
			}
			return
		}
	}
	t.Fatalf("no red-line audit record: %+v", audit.Recent(100))
}
