package audit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func isolateAudit(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	t.Setenv("APPDATA", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	return home
}

// TestAuditChainAppendAndVerify checks the trail appends hash-chained lines
// and Verify walks them cleanly; each line records 0600.
func TestAuditChainAppendAndVerify(t *testing.T) {
	home := isolateAudit(t)
	if n, err := Verify(); err != nil || n != 0 {
		t.Fatalf("empty Verify = %d, %v; want 0, nil", n, err)
	}
	for _, e := range []Entry{
		{Type: TypeTool, Session: "s1", Tool: "bash", Action: "invoked", Detail: "Ran echo hi"},
		{Type: TypeApproval, Session: "s1", Tool: "bash", Action: "allowed", Detail: "Remembered\nmulti   line"},
		{Type: TypeRedline, Session: "s1", Tool: "bash", Action: "refused", Detail: "IRREVERSIBLE_SYSTEM"},
	} {
		if err := Append(e); err != nil {
			t.Fatalf("Append: %v", err)
		}
	}
	n, err := Verify()
	if err != nil || n != 3 {
		t.Fatalf("Verify = %d, %v; want 3", n, err)
	}
	recent := Recent(2)
	if len(recent) != 2 || recent[1].Type != TypeRedline || recent[1].Seq != 3 {
		t.Fatalf("Recent(2) = %+v", recent)
	}
	path := filepath.Join(home, ".yy", FileName)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("audit.jsonl: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 3 {
		t.Fatalf("audit.jsonl has %d lines, want 3", len(lines))
	}
	if !strings.Contains(lines[1], `"prev":"`) || !strings.Contains(lines[1], `"hash":"`) {
		t.Errorf("second line lacks chain fields: %s", lines[1])
	}
	// Export copies the trail.
	dst := filepath.Join(t.TempDir(), "export", "audit.jsonl")
	if err := Export(dst); err != nil {
		t.Fatalf("Export: %v", err)
	}
	if got, _ := os.ReadFile(dst); string(got) != string(raw) {
		t.Errorf("export differs from the trail")
	}
}

// TestAuditVerifyDetectsTampering checks editing or removing a line breaks
// the chain and Verify names the broken line.
func TestAuditVerifyDetectsTampering(t *testing.T) {
	home := isolateAudit(t)
	for i := 0; i < 3; i++ {
		if err := Append(Entry{Type: TypeTool, Tool: "bash", Action: "invoked", Detail: "call"}); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(home, ".yy", FileName)
	raw, _ := os.ReadFile(path)
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	// Editing a detail keeps the old hash: detected on that line.
	tampered := strings.Replace(lines[1], `"call"`, `"changed"`, 1)
	if err := os.WriteFile(path, []byte(lines[0]+"\n"+tampered+"\n"+lines[2]+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if n, err := Verify(); err == nil || n != 2 {
		t.Fatalf("Verify after edit = %d, %v; want a failure on line 2", n, err)
	}
	// Removing the middle line breaks the previous-hash link of the third.
	if err := os.WriteFile(path, []byte(lines[0]+"\n"+lines[2]+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if n, err := Verify(); err == nil || n != 2 {
		t.Fatalf("Verify after deletion = %d, %v; want a failure on line 2", n, err)
	}
}

// TestAuditSanitizeMasksSecrets checks token-like values are masked and the
// detail cut short.
func TestAuditSanitizeMasksSecrets(t *testing.T) {
	got := Sanitize("header Authorization: Bearer abcdefghijklmnop  api_key=sk-1234567890abcdef\nnext line")
	if strings.Contains(got, "sk-1234567890abcdef") || strings.Contains(got, "abcdefghijklmnop") {
		t.Errorf("secret not masked: %q", got)
	}
	if strings.Contains(got, "\n") {
		t.Errorf("detail is not one line: %q", got)
	}
	long := Sanitize(strings.Repeat("中", 500))
	if r := []rune(long); len(r) > maxDetail+1 {
		t.Errorf("long detail has %d runes, want at most %d + marker", len(r), maxDetail)
	}
}
