package archtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"yy/internal/ui/kit"
)

// TestGlassOnlyThroughKitAndBounded keeps the glass layer rules from
// docs/2026-12-21-dsh-go-ui-borrow.md §5.4: glass is only drawn through
// kit.GlassLayer (which carries the blurEnabled=false degrade), views never
// import the mygo glass plugin or blur arbitrary elements themselves, and one
// screen shows at most kit.MaxGlassLayers real blurs.
func TestGlassOnlyThroughKitAndBounded(t *testing.T) {
	root := repoRoot(t)
	const allowed = "internal/ui/kit/glass.go"
	layers := 0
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
			text := string(data)
			if strings.Contains(text, "github.com/egoist/mygo/plugins/glass") {
				t.Errorf("%s imports the mygo glass plugin directly; use kit.GlassLayer", rel)
			}
			if strings.Contains(text, "glass.Glass{") || strings.Contains(text, "glass.Blur{") {
				t.Errorf("%s builds a glass material directly; use kit.GlassLayer", rel)
			}
			if strings.Contains(text, ".Blur(") {
				t.Errorf("%s blurs an element directly; glass and blur go through kit.GlassLayer", rel)
			}
			if strings.HasPrefix(rel, "internal/app/") {
				layers += strings.Count(text, "kit.GlassLayer")
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", dir, err)
		}
	}
	if layers == 0 {
		t.Error("no kit.GlassLayer use found; the rule would pass even if the layer disappeared")
	}
	if layers > kit.MaxGlassLayers {
		t.Errorf("internal/app uses %d glass layers, want at most %d on one screen", layers, kit.MaxGlassLayers)
	}
}
