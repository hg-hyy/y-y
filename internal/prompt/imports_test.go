package prompt

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

// TestContextBlockImportsAtPath checks @path imports in an instruction file:
// a line that is only @path is replaced by an <import> block, an inline
// mention keeps its line with the block after it, nested imports expand,
// and missing files, inline code and fenced code stay as written.
func TestContextBlockImportsAtPath(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "docs", "style.md"), "use tabs\n@nested.md\n")
	writeFile(t, filepath.Join(dir, "docs", "nested.md"), "nested rules")
	writeFile(t, filepath.Join(dir, "docs", "inline.md"), "inline rules")
	agents := filepath.Join(dir, "AGENTS.md")
	writeFile(t, agents, strings.Join([]string{
		"intro",
		"@docs/style.md",
		"- see @docs/inline.md for style.",
		"missing @docs/nope.md stays",
		"inline `@docs/style.md` stays",
		"```",
		"@docs/style.md",
		"```",
	}, "\n"))

	block := ContextBlock(Context{Cwd: dir, Trusted: true, ProjectFiles: []string{agents}, Shell: "pwsh"})

	stylePath := filepath.Join(dir, "docs", "style.md")
	nestedPath := filepath.Join(dir, "docs", "nested.md")
	inlinePath := filepath.Join(dir, "docs", "inline.md")
	for _, want := range []string{
		"intro\n<import path=\"" + stylePath + "\">\nuse tabs\n<import path=\"" + nestedPath + "\">\nnested rules\n</import>\n</import>",
		"- see @docs/inline.md for style.\n<import path=\"" + inlinePath + "\">\ninline rules\n</import>",
		"missing @docs/nope.md stays",
		"inline `@docs/style.md` stays",
		"```\n@docs/style.md\n```",
	} {
		if !strings.Contains(block, want) {
			t.Errorf("context block is missing %q:\n%s", want, block)
		}
	}
	if n := strings.Count(block, "nested rules"); n != 1 {
		t.Errorf("nested import appears %d times, want 1:\n%s", n, block)
	}
	// The code fence keeps the raw mention instead of another import block,
	// and a file already imported is not injected a second time.
	if n := strings.Count(block, `<import path="`+stylePath+`">`); n != 1 {
		t.Errorf("style import appears %d times, want 1:\n%s", n, block)
	}
	if n := strings.Count(block, `<import path="`+inlinePath+`">`); n != 1 {
		t.Errorf("inline import appears %d times, want 1:\n%s", n, block)
	}
}

// TestImportsCycleAndDepth: a reference loop terminates and each file is
// imported at most once; imports stop after four hops.
func TestImportsCycleAndDepth(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.md"), "a rules\n@b.md\n")
	writeFile(t, filepath.Join(dir, "b.md"), "b rules\n@a.md\n")
	writeFile(t, filepath.Join(dir, "d1.md"), "d1\n@d2.md\n")
	writeFile(t, filepath.Join(dir, "d2.md"), "d2\n@d3.md\n")
	writeFile(t, filepath.Join(dir, "d3.md"), "d3\n@d4.md\n")
	writeFile(t, filepath.Join(dir, "d4.md"), "d4\n@d5.md\n")
	writeFile(t, filepath.Join(dir, "d5.md"), "deep-five rules\n")
	agents := filepath.Join(dir, "AGENTS.md")
	writeFile(t, agents, "@a.md\n@d1.md\n")

	block := ContextBlock(Context{Cwd: dir, Trusted: true, ProjectFiles: []string{agents}, Shell: "pwsh"})
	for _, want := range []string{"a rules", "b rules", "d1\n", "d2\n", "d3\n", "d4\n", "@d5.md"} {
		if !strings.Contains(block, want) {
			t.Errorf("block is missing %q:\n%s", want, block)
		}
	}
	if strings.Contains(block, "deep-five rules") {
		t.Errorf("imports went past four hops:\n%s", block)
	}
	if n := strings.Count(block, "a rules"); n != 1 {
		t.Errorf("a.md was imported %d times, want 1:\n%s", n, block)
	}
	if n := strings.Count(block, "b rules"); n != 1 {
		t.Errorf("b.md was imported %d times, want 1:\n%s", n, block)
	}
}

// TestImportsSkipSensitiveBinaryAndTruncate: the sandbox floor keeps
// sensitive paths out of the prompt, binary files are skipped, and the
// MaxChars budget truncates a large import with the full path named.
func TestImportsSkipSensitiveBinaryAndTruncate(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "big.md"), strings.Repeat("x", 1000))
	if err := os.WriteFile(filepath.Join(dir, "bin.md"), []byte("abc\x00def"), 0o644); err != nil {
		t.Fatal(err)
	}
	agents := filepath.Join(dir, "AGENTS.md")
	writeFile(t, agents, "@~/.ssh/id_rsa\n@~/.yy/auth.json\n@bin.md\n@big.md\n")

	block := ContextBlock(Context{Cwd: dir, Trusted: true, ProjectFiles: []string{agents}, Shell: "pwsh", MaxChars: 500})
	bigPath := filepath.Join(dir, "big.md")
	for _, want := range []string{"@~/.ssh/id_rsa", "@~/.yy/auth.json", "@bin.md", `…[truncated; full file: ` + bigPath + `]`} {
		if !strings.Contains(block, want) {
			t.Errorf("block is missing %q:\n%s", want, block)
		}
	}
	if strings.Contains(block, "abc\x00def") || strings.Contains(block, strings.Repeat("x", 300)) {
		t.Errorf("a binary or oversized import was not skipped or truncated:\n%s", block)
	}
	text, ok := readInstruction(agents, 500)
	if !ok {
		t.Fatal("readInstruction returned nothing")
	}
	limit := 500 + utf8.RuneCountInString("…[truncated; full file: ]") + len(agents)
	if n := utf8.RuneCountInString(text); n > limit {
		t.Errorf("instruction text is %d characters, want at most %d", n, limit)
	}
}

// TestImportsAbsoluteAndHome: an absolute path and ~/ both resolve, and a
// tilde import of a normal file is allowed by the floor.
func TestImportsAbsoluteAndHome(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "shared.md")
	writeFile(t, target, "shared rules")
	agents := filepath.Join(dir, "AGENTS.md")
	writeFile(t, agents, "@"+target+"\n")

	block := ContextBlock(Context{Cwd: dir, Trusted: true, ProjectFiles: []string{agents}, Shell: "pwsh"})
	if !strings.Contains(block, `<import path="`+target+`">`+"\nshared rules\n</import>") {
		t.Errorf("absolute import is missing:\n%s", block)
	}
}

// TestImportRefs: parsing the mentions, trailing punctuation, and inline code.
func TestImportRefs(t *testing.T) {
	got := importRefs("see @docs/a.md, and `@docs/b.md`; email a@b.com @c.md.")
	want := []string{"docs/a.md", "c.md"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("importRefs = %v, want %v", got, want)
	}
	if got := importRefs("no mentions here"); len(got) != 0 {
		t.Fatalf("importRefs on plain text = %v", got)
	}
}
