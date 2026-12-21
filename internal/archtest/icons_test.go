package archtest

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TestIconsOnlyInKit keeps every inline SVG icon in internal/ui/kit/icons.go.
// Views name a role (kit.SendIcon, kit.AddIcon, kit.SecurityIcon) instead of
// writing their own <svg> markup, so the stroke, viewBox and currentColor
// conventions of yy's line icons live in one place and a new icon cannot
// drift from them.
func TestIconsOnlyInKit(t *testing.T) {
	root := repoRoot(t)
	const allowed = "internal/ui/kit/icons.go"
	var offenders []string
	for _, dir := range []string{"internal", "cmd", "mobile"} {
		base := filepath.Join(root, dir)
		if _, err := os.Stat(base); err != nil {
			continue
		}
		err := filepath.WalkDir(base, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				switch d.Name() {
				case "testdata", "dist", ".mygo", "node_modules":
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			rel, relErr := filepath.Rel(root, path)
			if relErr != nil {
				return nil
			}
			rel = filepath.ToSlash(rel)
			if rel == allowed {
				return nil
			}
			data, readErr := os.ReadFile(path)
			if readErr != nil {
				return nil
			}
			if strings.Contains(string(data), "<svg") {
				offenders = append(offenders, rel)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", dir, err)
		}
	}
	sort.Strings(offenders)
	if len(offenders) > 0 {
		t.Fatalf("inline <svg> outside %s: %v (use kit.Icon roles instead)", allowed, offenders)
	}
}
