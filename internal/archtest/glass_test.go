package archtest

import (
	"go/ast"
	"strings"
	"testing"

	"yy/internal/ui/kit"
)

// TestGlassOnlyThroughKitAndBounded keeps the glass layer rules from
// docs/2026-12-21-dsh-go-ui-borrow.md §5.4: glass is only drawn through
// kit.GlassLayer (which carries the blurEnabled=false degrade), views never
// import the mygo glass plugin or blur arbitrary elements themselves, and one
// screen shows at most kit.MaxGlassLayers real blurs. The rule reads the
// parsed syntax (imports, composite literals, calls and selectors) rather
// than matching source text.
func TestGlassOnlyThroughKitAndBounded(t *testing.T) {
	const allowed = "internal/ui/kit/glass.go"
	layers := 0
	walkProdGoFiles(t, func(f prodGoFile) {
		if f.rel == allowed {
			return
		}
		for _, imp := range f.file.Imports {
			if strings.Trim(imp.Path.Value, `"`) == "github.com/egoist/mygo/plugins/glass" {
				t.Errorf("%s imports the mygo glass plugin directly; use kit.GlassLayer", f.rel)
			}
		}
		ast.Inspect(f.file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CompositeLit:
				if sel, ok := n.Type.(*ast.SelectorExpr); ok && identName(sel.X) == "glass" &&
					(sel.Sel.Name == "Glass" || sel.Sel.Name == "Blur") {
					t.Errorf("%s builds a glass material directly; use kit.GlassLayer", f.rel)
				}
			case *ast.CallExpr:
				if sel, ok := n.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Blur" {
					t.Errorf("%s blurs an element directly; glass and blur go through kit.GlassLayer", f.rel)
				}
			case *ast.SelectorExpr:
				if identName(n.X) == "kit" && n.Sel.Name == "GlassLayer" && strings.HasPrefix(f.rel, "internal/app/") {
					layers++
				}
			}
			return true
		})
	})
	if layers == 0 {
		t.Error("no kit.GlassLayer use found; the rule would pass even if the layer disappeared")
	}
	if layers > kit.MaxGlassLayers {
		t.Errorf("internal/app uses %d glass layers, want at most %d on one screen", layers, kit.MaxGlassLayers)
	}
}
