package app

import (
	"os"
	"strings"
	"testing"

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
