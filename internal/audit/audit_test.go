package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func isolateAudit(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	t.Setenv("APPDATA", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("LOCALAPPDATA", home)
	t.Setenv("XDG_CACHE_HOME", home)
	return home
}

func readLines(t *testing.T, path string) []string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return strings.Split(strings.TrimSpace(string(raw)), "\n")
}

// TestAuditChainAppendAndVerify checks the trail appends HMAC-chained lines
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
	lines := readLines(t, path)
	if len(lines) != 3 {
		t.Fatalf("audit.jsonl has %d lines, want 3", len(lines))
	}
	if !strings.Contains(lines[1], `"prev":"`) || !strings.Contains(lines[1], `"hash":"`) {
		t.Errorf("second line lacks chain fields: %s", lines[1])
	}
	// The key and the anchor live outside ~/.yy, the key sealed by DPAPI.
	if _, err := os.Stat(filepath.Join(home, "yy", keyFileName)); err != nil {
		t.Errorf("audit key not written outside ~/.yy: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, "yy", anchorFileName)); err != nil {
		t.Errorf("audit anchor not written outside ~/.yy: %v", err)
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
	lines := readLines(t, path)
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

// TestAuditVerifyRejectsRecomputedChain checks an attacker who edits a line
// and recomputes the old SHA-256 chain without the HMAC key is still caught.
func TestAuditVerifyRejectsRecomputedChain(t *testing.T) {
	home := isolateAudit(t)
	for i := 0; i < 3; i++ {
		if err := Append(Entry{Type: TypeTool, Tool: "bash", Action: "invoked", Detail: "call"}); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(home, ".yy", FileName)
	lines := readLines(t, path)
	var entries []Entry
	for _, l := range lines {
		var e Entry
		if err := json.Unmarshal([]byte(l), &e); err != nil {
			t.Fatal(err)
		}
		entries = append(entries, e)
	}
	entries[0].Detail = "changed"
	prev := ""
	var out []string
	for i := range entries {
		entries[i].Prev = prev
		entries[i].Hash = ""
		raw, _ := json.Marshal(entries[i])
		sum := sha256.Sum256(append([]byte(prev+"\n"), raw...))
		entries[i].Hash = hex.EncodeToString(sum[:])
		prev = entries[i].Hash
		line, _ := json.Marshal(entries[i])
		out = append(out, string(line))
	}
	if err := os.WriteFile(path, []byte(strings.Join(out, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if n, err := Verify(); err == nil || n != 1 {
		t.Fatalf("Verify after recomputed chain = %d, %v; want a failure on line 1", n, err)
	}
}

// TestAuditVerifyDetectsTrimmedOrRemovedTrail checks the outside anchor
// catches a deleted last line, a deleted file and a deleted anchor.
func TestAuditVerifyDetectsTrimmedOrRemovedTrail(t *testing.T) {
	home := isolateAudit(t)
	for i := 0; i < 3; i++ {
		if err := Append(Entry{Type: TypeTool, Tool: "bash", Action: "invoked", Detail: "call"}); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(home, ".yy", FileName)
	lines := readLines(t, path)
	// Dropping the last line leaves a valid prefix, but the anchor knows.
	if err := os.WriteFile(path, []byte(strings.Join(lines[:2], "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if n, err := Verify(); err == nil || n != 2 || !strings.Contains(err.Error(), "anchor") {
		t.Fatalf("Verify after trimming tail = %d, %v; want an anchor failure at 2", n, err)
	}
	// Removing the whole trail while the anchor stays is caught too.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(); err == nil || !strings.Contains(err.Error(), "anchor") {
		t.Fatalf("Verify after removing the file = %v; want an anchor failure", err)
	}
	// Restore the trail and remove the anchor: the end can no longer be
	// trusted, so Verify refuses.
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(home, "yy", anchorFileName)); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(); err == nil || !strings.Contains(err.Error(), "anchor is missing") {
		t.Fatalf("Verify without anchor = %v; want a missing-anchor failure", err)
	}
}

// TestAuditVerifyNeedsKey checks a trail cannot be checked when the key is
// gone, and that a damaged key is refused rather than trusted.
func TestAuditVerifyNeedsKey(t *testing.T) {
	home := isolateAudit(t)
	if err := Append(Entry{Type: TypeTool, Detail: "call"}); err != nil {
		t.Fatal(err)
	}
	keyPath := filepath.Join(home, "yy", keyFileName)
	if err := os.Remove(keyPath); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(); err == nil || !strings.Contains(err.Error(), "key is missing") {
		t.Fatalf("Verify without key = %v; want a missing-key failure", err)
	}
	if err := os.WriteFile(keyPath, []byte("not a sealed key"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(); err == nil || !strings.Contains(err.Error(), "key cannot be unlocked") && !strings.Contains(err.Error(), "audit key has the wrong length") {
		// Outside Windows dpapi passes bytes through, so a damaged key is
		// rejected by its length instead of failing to unlock.
		t.Fatalf("Verify with damaged key = %v; want an unlock or wrong-length failure", err)
	}
}

// TestAuditConcurrentAppend checks concurrent writers leave one clean chain.
func TestAuditConcurrentAppend(t *testing.T) {
	isolateAudit(t)
	const writers, each = 12, 4
	var wg sync.WaitGroup
	for w := 0; w < writers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < each; i++ {
				if err := Append(Entry{Type: TypeTool, Tool: "bash", Detail: "concurrent"}); err != nil {
					t.Errorf("Append: %v", err)
				}
			}
		}(w)
	}
	wg.Wait()
	n, err := Verify()
	if err != nil || n != writers*each {
		t.Fatalf("Verify = %d, %v; want %d", n, err, writers*each)
	}
	entries := Recent(writers * each)
	for i, e := range entries {
		if e.Seq != i+1 {
			t.Fatalf("entry %d has seq %d", i, e.Seq)
		}
	}
}

// TestAuditBadLineDoesNotStallWrites checks an unreadable line or a partial
// last line is reported by Verify but does not stop later events.
func TestAuditBadLineDoesNotStallWrites(t *testing.T) {
	home := isolateAudit(t)
	if err := Append(Entry{Type: TypeTool, Detail: "one"}); err != nil {
		t.Fatal(err)
	}
	if err := Append(Entry{Type: TypeTool, Detail: "two"}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, ".yy", FileName)
	// A partial trailing line (no newline) must not glue the next entry on.
	lines := readLines(t, path)
	if err := os.WriteFile(path, []byte(lines[0]+"\n"+lines[1]+"\n{\"seq\":3"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Append(Entry{Type: TypeTool, Detail: "three"}); err != nil {
		t.Fatalf("Append after partial line: %v", err)
	}
	if _, err := Verify(); err == nil || !strings.Contains(err.Error(), "line 3") {
		t.Fatalf("Verify with bad line = %v; want line 3 named", err)
	}
	raw, _ := os.ReadFile(path)
	all := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(all) != 4 {
		t.Fatalf("trail has %d lines after recovery, want 4: %q", len(all), string(raw))
	}
	var last Entry
	if err := json.Unmarshal([]byte(all[3]), &last); err != nil {
		t.Fatalf("recovered last line is not JSON: %v (%q)", err, all[3])
	}
	if last.Detail != "three" || last.Seq != 3 {
		t.Fatalf("recovered entry = %+v, want seq 3 detail three", last)
	}
	if got := Recent(10); len(got) != 3 {
		t.Fatalf("Recent = %d entries, want the 3 good ones", len(got))
	}
}

// TestAuditExportRefusesBrokenTrail checks Export verifies first and leaves
// no file behind when the trail is broken.
func TestAuditExportRefusesBrokenTrail(t *testing.T) {
	home := isolateAudit(t)
	for i := 0; i < 3; i++ {
		if err := Append(Entry{Type: TypeTool, Detail: "call"}); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(home, ".yy", FileName)
	lines := readLines(t, path)
	if err := os.WriteFile(path, []byte(strings.Join(lines[:2], "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "audit.jsonl")
	if err := Export(dst); err == nil || !strings.Contains(err.Error(), "failed verification") {
		t.Fatalf("Export of trimmed trail = %v; want a verification failure", err)
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Errorf("Export left a file behind on failure")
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

// TestAuditSanitizeExternalToolShapes checks the newer secret shapes an
// external CLI or MCP command can carry: provider keys, URL credentials,
// Authorization schemes, cookies and --flag values.
func TestAuditSanitizeExternalToolShapes(t *testing.T) {
	cases := []struct{ in, secret string }{
		{"dbx query local --password hunter2 --json", "hunter2"},
		{"ghp_abcdefghijklmnop1234", "ghp_abcdefghijklmnop1234"},
		{"AKIAABCDEFGHIJKLMNOP", "AKIAABCDEFGHIJKLMNOP"},
		{"postgres://user:hunter2@db.example/app", "hunter2"},
		{"Authorization: Basic dXNlcjpwYXNz", "dXNlcjpwYXNz"},
		{"cookie=sessionid-abc123; path=/", "sessionid-abc123"},
		{"eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.signature123", "eyJhbGciOiJIUzI1NiJ9"},
	}
	for _, tc := range cases {
		got := Sanitize(tc.in)
		if strings.Contains(got, tc.secret) {
			t.Errorf("Sanitize(%q) = %q, still contains %q", tc.in, got, tc.secret)
		}
		if !strings.Contains(got, "[redacted]") {
			t.Errorf("Sanitize(%q) = %q, want a [redacted] marker", tc.in, got)
		}
	}
	// A URL without credentials stays readable.
	if got := Sanitize("fetch_url https://example.com/docs"); got != "fetch_url https://example.com/docs" {
		t.Errorf("Sanitize changed a plain URL: %q", got)
	}
}

// TestRedactSecretsKeepsLines checks the document redactor masks secrets
// without collapsing line breaks or cutting the text short.
func TestRedactSecretsKeepsLines(t *testing.T) {
	long := strings.Repeat("line of markdown\n", 60) +
		"key sk-1234567890abcdef\npostgres://user:hunter2@db.example/app\n"
	got := RedactSecrets(long)
	if strings.Contains(got, "sk-1234567890abcdef") || strings.Contains(got, "hunter2") {
		t.Errorf("RedactSecrets left a secret: %q", got)
	}
	if !strings.Contains(got, "key [redacted]") || !strings.Contains(got, "postgres://[redacted]@db.example/app") {
		t.Errorf("RedactSecrets markers missing: %q", got)
	}
	if strings.Count(got, "\n") != strings.Count(long, "\n") {
		t.Errorf("RedactSecrets changed the line count")
	}
	if !strings.HasSuffix(got, "db.example/app\n") {
		t.Errorf("RedactSecrets cut the text short: %q", got)
	}
}
