package tools

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"yy/internal/sandbox"
)

// TestMain doubles as a deterministic mini-ripgrep when this test binary is
// copied to rg(.exe) by installStubRG. It lets Search and run_script search
// tests run and assert real process/output/truncation behavior even on
// machines (or CI runners) where ripgrep is not installed.
func TestMain(m *testing.M) {
	base := filepath.Base(os.Args[0])
	if os.Getenv("YY_FAKE_RG_HELPER") == "1" && strings.HasPrefix(strings.ToLower(base), "rg") {
		runStubRG()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func installStubRG(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	name := "rg"
	if os.PathSeparator == '\\' {
		name = "rg.exe"
	}
	src, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	in, err := os.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("YY_FAKE_RG_HELPER", "1")
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// runStubRG implements the small subset of ripgrep flags Search passes:
// --ignore-case, --glob <g>, --ignore-file <f>, -e <pattern>, -- <paths...>.
// It prints relative/path:line:text sorted, exits 1 on zero matches like rg.
func runStubRG() {
	args := os.Args[1:]
	ignoreCase := false
	glob := ""
	ignoreFile := ""
	pattern := ""
	var roots []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--ignore-case":
			ignoreCase = true
		case "--glob":
			if i+1 < len(args) {
				i++
				glob = args[i]
			}
		case "--ignore-file":
			if i+1 < len(args) {
				i++
				ignoreFile = args[i]
			}
		case "-e":
			if i+1 < len(args) {
				i++
				pattern = args[i]
			}
		case "--":
			roots = append(roots, args[i+1:]...)
			i = len(args)
		}
	}
	if len(roots) == 0 {
		roots = []string{"."}
	}
	skipNames := map[string]bool{}
	if ignoreFile != "" {
		if b, err := os.ReadFile(ignoreFile); err == nil {
			for _, ln := range strings.Split(string(b), "\n") {
				ln = strings.TrimSpace(ln)
				if ln != "" && !strings.HasPrefix(ln, "#") {
					skipNames[strings.TrimSuffix(filepath.ToSlash(ln), "/")] = true
				}
			}
		}
	}
	var out []string
	cwd, _ := os.Getwd()
	for _, r := range roots {
		_ = filepath.WalkDir(r, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				if d != nil && d.IsDir() && d.Name() == ".git" {
					return filepath.SkipDir
				}
				return nil
			}
			absP, aerr := filepath.Abs(p)
			if aerr != nil {
				return nil
			}
			rel, rerr := filepath.Rel(cwd, absP)
			if rerr != nil {
				return nil
			}
			relSlash := filepath.ToSlash(rel)
			if skipNames[filepath.Base(p)] || skipNames[relSlash] {
				return nil
			}
			if glob != "" {
				if ok, _ := filepath.Match(glob, filepath.Base(p)); !ok {
					return nil
				}
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return nil
			}
			for lnNo, line := range strings.Split(string(b), "\n") {
				line = strings.TrimSuffix(line, "\r")
				ok := strings.Contains(line, pattern)
				if ignoreCase {
					ok = strings.Contains(strings.ToLower(line), strings.ToLower(pattern))
				}
				if ok && pattern != "" {
					out = append(out, fmt.Sprintf("%s:%d:%s", relSlash, lnNo+1, line))
				}
			}
			return nil
		})
	}
	sort.Strings(out)
	if len(out) == 0 {
		os.Exit(1)
	}
	for _, l := range out {
		fmt.Println(l)
	}
}

func TestSearchWithStubRGCoversTruncationAndBranches(t *testing.T) {
	installStubRG(t)
	dir := t.TempDir()
	writeSearchFile(t, dir, "a.go", "needle one\nneedle two\nNEEDLE three\nneedle four\n")
	writeSearchFile(t, dir, filepath.Join("sub", "b.go"), "needle in sub\n")
	writeSearchFile(t, dir, "note.txt", "needle note\n")
	writeSearchFile(t, dir, "skipme.txt", "needle ignored\n")
	writeSearchFile(t, dir, ".yyignore", "skipme.txt\n")
	ws := Workspace{Root: dir, Sandbox: sandbox.WorkspaceWrite}

	out, err := ws.Search(context.Background(), RGInput{Pattern: "needle", MaxResults: 2})
	if err != nil || !strings.Contains(out, "stopped after 2 matches") {
		t.Fatalf("maxResults truncation branch not hit: %q err=%v", out, err)
	}
	// Case-insensitive with ignore-file and .txt glob: skipme excluded.
	out, err = ws.Search(context.Background(), RGInput{Pattern: "NEEDLE", IgnoreCase: true, Glob: "*.txt"})
	if err != nil || strings.Contains(out, "skipme") || !strings.Contains(out, "note.txt:1:needle note") {
		t.Fatalf("ignore-case/glob/ignore-file search wrong: %q err=%v", out, err)
	}
	// Sub-path search hits displaySearchPath non-dot behavior on no match.
	out, err = ws.Search(context.Background(), RGInput{Pattern: "no-such-token-xyz", Path: "sub"})
	if err != nil || !strings.Contains(out, "No matches") || !strings.Contains(out, "sub") {
		t.Fatalf("no-match subpath answer wrong: %q err=%v", out, err)
	}
	// Validation and sandbox branches.
	if _, err := ws.Search(context.Background(), RGInput{Pattern: "  "}); err == nil {
		t.Fatal("blank pattern accepted")
	}
	if _, err := (Workspace{Unavailable: errors.New("offline")}).Search(context.Background(), RGInput{Pattern: "x"}); err == nil {
		t.Fatal("Unavailable workspace accepted")
	}
	if _, err := (Workspace{}).Search(context.Background(), RGInput{Pattern: "x"}); err == nil {
		t.Fatal("empty Root accepted")
	}
	if _, err := ws.Search(context.Background(), RGInput{Pattern: "x", Path: "../outside"}); err == nil {
		t.Fatal("path outside workspace accepted")
	}
}

func TestRunScriptSearchStoreLoadWithStubRG(t *testing.T) {
	installStubRG(t)
	_, env := scriptFixture(t)
	out, err := RunScript(context.Background(), `
const hits = search("needle", {maxResults: 5});
store("hits", hits);
print(hits.includes("needle one"));
print(load("hits") === hits);
print(load("missing") === undefined);
`, env)
	if err != nil {
		t.Fatalf("RunScript search/store/load failed: %v", err)
	}
	if !strings.Contains(out, "true") {
		t.Fatalf("script search assertions did not print true: %q", out)
	}
	// search with disallowed path option exercises scriptReadAllowed refusal.
	_, err = RunScript(context.Background(), `search("x", {path: "../outside"})`, env)
	if err == nil {
		t.Fatal("script search outside workspace should fail with a script error")
	}
}
