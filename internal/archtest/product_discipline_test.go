package archtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"yy/internal/toolsurface"
)

// TestProductCoreGate locks the product discipline (docs/2026-12-19-product-discipline.md)
// into the repository: the discipline doc is active and indexed, the PR
// template and the PR evidence gate both ask the two mandatory questions (goal
// drift, security risk) plus the delete/merge/retire list and a verdict, the
// artifact preview isolation promise is anchored in 2026-12-19-security.md, and the tool
// group table keeps only core and browser on by default.
func TestProductCoreGate(t *testing.T) {
	root := repoRoot(t)

	// 1. The discipline doc exists, is registered active with a topic, and is
	// listed in docs/README.md.
	const docPath = "docs/2026-12-19-product-discipline.md"
	if info, err := os.Stat(filepath.Join(root, filepath.FromSlash(docPath))); err != nil || info.IsDir() {
		t.Fatalf("product discipline doc is missing: %s", docPath)
	}
	entries := loadDocRegistry(t, root)
	found := false
	for _, e := range entries {
		if e.Path != docPath {
			continue
		}
		found = true
		if e.Status != "active" {
			t.Errorf("%s: status = %q, want active", docPath, e.Status)
		}
		if strings.TrimSpace(e.Topic) == "" {
			t.Errorf("%s: empty topic; the product discipline doc must own a topic", docPath)
		}
	}
	if !found {
		t.Errorf("%s is not in %s", docPath, docRegistryPath)
	}
	readme, err := os.ReadFile(filepath.Join(root, docReadmePath))
	if err != nil {
		t.Fatalf("read %s: %v", docReadmePath, err)
	}
	if !strings.Contains(string(readme), "product-discipline.md") {
		t.Errorf("%s does not mention product-discipline.md", docReadmePath)
	}

	// 2. The PR template asks the mandatory questions.
	template, err := os.ReadFile(filepath.Join(root, ".github", "pull_request_template.md"))
	if err != nil {
		t.Fatalf("read PR template: %v", err)
	}
	text := string(template)
	for _, want := range []string{
		"## Product discipline audit",
		"Goal drift:",
		"Security risk:",
		"Delete/merge/retire list:",
		"Verdict:",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("PR template is missing %q (see docs/2026-12-19-product-discipline.md)", want)
		}
	}

	// 3. The PR evidence gate enforces that section.
	gate, err := os.ReadFile(filepath.Join(root, "scripts", "auto-pr", "check_pr.py"))
	if err != nil {
		t.Fatalf("read check_pr.py: %v", err)
	}
	for _, want := range []string{"Product discipline audit", "goal drift", "security risk", "verdict"} {
		if !strings.Contains(string(gate), want) {
			t.Errorf("scripts/auto-pr/check_pr.py no longer checks %q; the PR evidence gate must enforce the product discipline audit", want)
		}
	}

	// 4. The artifact preview promise is anchored in 2026-12-19-security.md and pinned by
	// TestSecurityCommitments in internal/app.
	security, err := os.ReadFile(filepath.Join(root, "docs", "2026-12-19-security.md"))
	if err != nil {
		t.Fatalf("read docs/2026-12-19-security.md: %v", err)
	}
	if !strings.Contains(string(security), "<!-- commitment:artifact-untrusted-preview -->") {
		t.Error("docs/2026-12-19-security.md is missing the anchor <!-- commitment:artifact-untrusted-preview -->")
	}

	// 5. Only the core and browser groups are on by default; the rest stay opt-in.
	var defaultOn []string
	seen := map[string]bool{}
	for _, g := range toolsurface.All() {
		if strings.TrimSpace(g.Name) == "" {
			t.Error("toolsurface group with empty name")
		}
		if seen[g.Name] {
			t.Errorf("duplicate toolsurface group %q", g.Name)
		}
		seen[g.Name] = true
		if len(g.Tools) == 0 {
			t.Errorf("toolsurface group %q has no tools", g.Name)
		}
		if g.DefaultOn {
			defaultOn = append(defaultOn, g.Name)
		}
	}
	if len(defaultOn) != 2 || defaultOn[0] != "core" || defaultOn[1] != "browser" {
		t.Errorf("default-on tool groups = %v, want [core browser]: the other groups must stay opt-in (see docs/2026-12-19-product-discipline.md)", defaultOn)
	}
	if core, ok := toolsurface.GroupOf("core"); !ok || len(core.Tools) == 0 {
		t.Error("toolsurface core group is missing or empty")
	}
}
