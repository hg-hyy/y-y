package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestSecurityTestsDoNotReadSourceText keeps security tests behavioral: a
// test must not open a production .go file by name and match its text, but
// call the real entry point and assert the refusal, approval, allow or
// audit fields (docs/2026-12-19-product-discipline.md §4). Structural rules live here
// in internal/archtest and read the parsed syntax (astscan_test.go).
func TestSecurityTestsDoNotReadSourceText(t *testing.T) {
	root := repoRoot(t)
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
			if !strings.HasSuffix(path, "_test.go") {
				return nil
			}
			rel, relErr := filepath.Rel(root, path)
			if relErr != nil {
				return nil
			}
			rel = filepath.ToSlash(rel)
			fset := token.NewFileSet()
			file, perr := parser.ParseFile(fset, path, nil, 0)
			if perr != nil {
				t.Errorf("%s: parse: %v", rel, perr)
				return nil
			}
			ast.Inspect(file, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || len(call.Args) == 0 {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || identName(sel.X) != "os" || (sel.Sel.Name != "ReadFile" && sel.Sel.Name != "Open") {
					return true
				}
				lit, ok := call.Args[0].(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					return true
				}
				name, uerr := strconv.Unquote(lit.Value)
				if uerr != nil || !strings.HasSuffix(name, ".go") {
					return true
				}
				t.Errorf("%s reads %q from disk: security tests must call the real entry point and assert behavior, not match source text (docs/2026-12-19-product-discipline.md §4)", rel, name)
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", dir, err)
		}
	}
}
