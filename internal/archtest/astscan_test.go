package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// prodGoFile is one production .go file parsed into an AST.
type prodGoFile struct {
	rel  string
	file *ast.File
}

// walkProdGoFiles parses every non-test .go file under internal, cmd and
// mobile (skipping testdata, dist, .mygo and node_modules) and calls fn on
// each, so structural rules read the code's syntax instead of matching
// source text.
func walkProdGoFiles(t *testing.T, fn func(f prodGoFile)) {
	t.Helper()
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
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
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
			fn(prodGoFile{rel: rel, file: file})
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", dir, err)
		}
	}
}

// identName is the name of an identifier expression, or "" for anything
// else.
func identName(e ast.Expr) string {
	if id, ok := e.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}
