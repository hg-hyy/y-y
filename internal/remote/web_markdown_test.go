package remote

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestWebMarkdownRenderer runs web/markdown.js in node (when available)
// against the assertions in testdata/markdown_test.js and checks assistant
// replies render as structured nodes: headings, emphasis, code, lists,
// quotes, tables and safe links, while raw HTML and unsafe URLs stay text.
// The renderer must build nodes without writing HTML strings so the page
// CSP (script-src 'self'; style-src 'self') stays unchanged.
func TestWebMarkdownRenderer(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	js, err := os.ReadFile(filepath.Join("web", "markdown.js"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(js), "innerHTML") {
		t.Fatal("markdown.js must not write innerHTML")
	}
	checks, err := os.ReadFile(filepath.Join("testdata", "markdown_test.js"))
	if err != nil {
		t.Fatal(err)
	}
	script := string(js) + "\n" + string(checks)
	out, err := exec.Command(node, "-e", script).CombinedOutput()
	if err != nil {
		t.Fatalf("markdown.js checks failed: %v\n%s", err, out)
	}
}
