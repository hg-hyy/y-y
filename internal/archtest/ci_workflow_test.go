package archtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// unquotedCoverProfileLines returns workflow lines passing -coverprofile=<file>
// without surrounding quotes. PowerShell strips the extension on unquoted
// -name=value.ext tokens, which silently wrote "coverage" instead of
// "coverage.txt" in CI.
func unquotedCoverProfileLines(text string) []string {
	var bad []string
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") {
			continue
		}
		for _, tok := range strings.Fields(line) {
			if !strings.Contains(tok, "-coverprofile=") {
				continue
			}
			if strings.HasPrefix(tok, `"-coverprofile=`) || strings.HasPrefix(tok, `'-coverprofile=`) {
				continue
			}
			bad = append(bad, line)
			break
		}
	}
	return bad
}

func TestWorkflowCoverProfileArgsQuoted(t *testing.T) {
	sample := `
      - run: go test ./... -coverprofile=coverage.txt
      - run: go test ./... "-coverprofile=coverage.txt"
      - run: go test ./... '-coverprofile=coverage.txt'
      # - run: go test ./... -coverprofile=commented.txt
`
	if got := unquotedCoverProfileLines(sample); len(got) != 1 {
		t.Fatalf("detector found %d unquoted lines, want 1: %v", len(got), got)
	}

	dir := filepath.Join(repoRoot(t), ".github", "workflows")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".yml") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if bad := unquotedCoverProfileLines(string(raw)); len(bad) > 0 {
			t.Errorf("%s passes unquoted -coverprofile (PowerShell strips .txt): %v", e.Name(), bad)
		}
	}
}
