package archtest

import (
	"go/ast"
	"go/token"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// TestIconsOnlyInKit keeps every inline SVG icon in internal/ui/kit/icons.go.
// Views name a role (kit.SendIcon, kit.AddIcon, kit.SecurityIcon) instead of
// writing their own <svg> markup, so the stroke, viewBox and currentColor
// conventions of yy's line icons live in one place and a new icon cannot
// drift from them. The rule reads string literals in the parsed syntax, so a
// comment mentioning the tag is not an icon.
func TestIconsOnlyInKit(t *testing.T) {
	const allowed = "internal/ui/kit/icons.go"
	bad := map[string]bool{}
	walkProdGoFiles(t, func(f prodGoFile) {
		if f.rel == allowed {
			return
		}
		ast.Inspect(f.file, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			val, err := strconv.Unquote(lit.Value)
			if err != nil {
				val = lit.Value
			}
			if strings.Contains(val, "<svg") {
				bad[f.rel] = true
			}
			return true
		})
	})
	var offenders []string
	for rel := range bad {
		offenders = append(offenders, rel)
	}
	sort.Strings(offenders)
	if len(offenders) > 0 {
		t.Fatalf("inline <svg> outside %s: %v (use kit.Icon roles instead)", allowed, offenders)
	}
}
