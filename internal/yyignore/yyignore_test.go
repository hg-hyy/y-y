package yyignore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParsePatterns(t *testing.T) {
	r := Parse("\ufeff# comment\n\n  build/  \n/dist\n*.log\n!important.log\n**/gen\nlogs/\n!logs/keep.txt\n")
	if r.Empty() {
		t.Fatal("rules are empty")
	}
	cases := []struct {
		rel   string
		isDir bool
		want  bool
	}{
		{"build", true, true},
		{"build", false, false},
		{"build/a.o", false, true},
		{"sub/build", true, true},
		{"dist", true, true},
		{"sub/dist", true, false},
		{"a.log", false, true},
		{"sub/deep/b.log", false, true},
		{"a.log.txt", false, false},
		{"important.log", false, false},
		{"gen", true, true},
		{"a/b/gen", true, true},
		{"gen/x.go", false, true},
		{"logs", true, true},
		{"logs/keep.txt", false, false},
		{"logs/other.txt", false, true},
		{"src/main.go", false, false},
		{".", true, false},
		{"", false, false},
	}
	for _, c := range cases {
		if got := r.Ignored(c.rel, c.isDir); got != c.want {
			t.Errorf("Ignored(%q, dir=%v) = %v, want %v", c.rel, c.isDir, got, c.want)
		}
	}
}

func TestParseEdgePatterns(t *testing.T) {
	if r := Parse("# only a comment\n\n   \n"); r != nil {
		t.Fatalf("comment-only file gave %+v, want nil", r)
	}
	if r := Parse("!/\n!\n/\n"); r != nil {
		t.Fatalf("empty patterns gave %+v, want nil", r)
	}
	var nilRules *Rules
	if nilRules.Ignored("build", true) {
		t.Fatal("nil rules ignored a path")
	}
	if !nilRules.Empty() {
		t.Fatal("nil rules are not empty")
	}
	// A malformed pattern matches nothing and does not panic.
	r := Parse("[\n")
	if r.Ignored("anything", false) {
		t.Fatal("a malformed pattern ignored a path")
	}
	// A nested ** matches at the workspace root and below it.
	r = Parse("docs/**/tmp\n")
	for _, rel := range []string{"docs/tmp", "docs/a/tmp", "docs/a/b/tmp"} {
		if !r.Ignored(rel, false) {
			t.Errorf("Ignored(%q) = false, want true", rel)
		}
	}
	if r.Ignored("docs/a/b/other", false) {
		t.Error("docs/**/tmp matched an unrelated path")
	}
}

func TestLoadReadsWorkspaceFile(t *testing.T) {
	dir := t.TempDir()
	if Load(dir) != nil {
		t.Fatal("missing .yyignore loaded rules")
	}
	if err := os.WriteFile(filepath.Join(dir, Name), []byte("secret-notes/\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := Load(dir)
	if r == nil || !r.Ignored("secret-notes/a.md", false) {
		t.Fatalf("Load = %+v, want secret-notes ignored", r)
	}
	// A folder named .yyignore is not a rules file.
	dir2 := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir2, Name), 0o700); err != nil {
		t.Fatal(err)
	}
	if Load(dir2) != nil {
		t.Fatal("a folder named .yyignore loaded rules")
	}
	// A file over MaxBytes is ignored whole.
	dir3 := t.TempDir()
	big := "build/\n" + strings.Repeat("# padding\n", MaxBytes/10+10)
	if err := os.WriteFile(filepath.Join(dir3, Name), []byte(big), 0o600); err != nil {
		t.Fatal(err)
	}
	if Load(dir3) != nil {
		t.Fatal("an oversized .yyignore loaded rules")
	}
	if Load("") != nil {
		t.Fatal("an empty root loaded rules")
	}
}
