package archtest

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

const (
	fileWarnLines = 500 // production files above this must be allowlisted
	allowlistPath = "testdata/allowlist.txt"
	budgetPath    = "testdata/budget.txt"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	return root
}

// collectGoFiles returns the production and test .go files under internal/
// and cmd/, relative to root.
func collectGoFiles(t *testing.T, root string) (prod, test []goFile) {
	t.Helper()
	prod, test, err := walkGoFiles(root)
	if err != nil {
		t.Fatalf("walk repository: %v", err)
	}
	return prod, test
}

func readAllowlist(t *testing.T) map[string]int {
	t.Helper()
	f, err := os.Open(allowlistPath)
	if err != nil {
		t.Fatalf("open %s: %v", allowlistPath, err)
	}
	defer f.Close()
	out := map[string]int{}
	sc := bufio.NewScanner(f)
	line := 0
	for sc.Scan() {
		line++
		text := strings.TrimSpace(sc.Text())
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		fields := strings.Fields(text)
		if len(fields) != 2 {
			t.Fatalf("%s:%d: want \"<path> <max lines>\", got %q", allowlistPath, line, text)
		}
		n, err := strconv.Atoi(fields[1])
		if err != nil || n <= fileWarnLines {
			t.Fatalf("%s:%d: invalid line cap %q (must be > %d)", allowlistPath, line, fields[1], fileWarnLines)
		}
		if _, dup := out[fields[0]]; dup {
			t.Fatalf("%s:%d: duplicate entry for %s", allowlistPath, line, fields[0])
		}
		out[fields[0]] = n
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("read %s: %v", allowlistPath, err)
	}
	return out
}

// TestWalkGoFilesCountsOnlyTrackedGoFiles pins the counting rule of the size
// gate: inside a git checkout only tracked files under internal/ and cmd/
// count, so an untracked probe never moves a budget or a fact; outside one the
// tree walk is the fallback.
func TestWalkGoFilesCountsOnlyTrackedGoFiles(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("internal/a/a.go", "package a\n")
	write("internal/a/a_test.go", "package a\n")
	write("internal/a/untracked.go", "package a\n")
	write("cmd/tool/main.go", "package main\n")

	prod, test, err := walkGoFiles(dir)
	if err != nil {
		t.Fatalf("walk without git: %v", err)
	}
	if len(prod) != 3 || len(test) != 1 {
		t.Fatalf("fallback walk: got %d prod, %d test; want 3 and 1", len(prod), len(test))
	}

	if err := exec.Command("git", "-C", dir, "init", "-q").Run(); err != nil {
		t.Skipf("git init: %v", err)
	}
	if out, err := exec.Command("git", "-C", dir, "add", "internal/a/a.go", "internal/a/a_test.go", "cmd/tool/main.go").CombinedOutput(); err != nil {
		t.Skipf("git add: %v\n%s", err, out)
	}
	prod, test, err = walkGoFiles(dir)
	if err != nil {
		t.Fatalf("walk with git: %v", err)
	}
	for _, g := range append(append([]goFile{}, prod...), test...) {
		if strings.HasSuffix(g.rel, "untracked.go") {
			t.Errorf("untracked file %s counted by the size gate", g.rel)
		}
	}
	if len(prod) != 2 || len(test) != 1 {
		t.Fatalf("tracked walk: got %d prod, %d test; want 2 and 1", len(prod), len(test))
	}
}

// TestUntrackedGoFilesNeedIntentToAdd covers the P1 pitfall: budgets and
// facts count only git-indexed .go files, so a new file left untracked would
// silently escape both gates. `git add -N` puts it in the index.
func TestUntrackedGoFilesNeedIntentToAdd(t *testing.T) {
	files, ok := untrackedGoFiles(repoRoot(t))
	if !ok {
		t.Skip("not a git checkout")
	}
	if len(files) > 0 {
		t.Errorf("untracked Go files under internal/ or cmd/ are not counted by budgets/facts; run: git add -N %s", strings.Join(files, " "))
	}
}

// TestUntrackedGoFilesListsNewFilesUntilIntentToAdd pins the helper: a new
// .go file is listed until it is intent-to-add, and testdata is ignored.
func TestUntrackedGoFilesListsNewFilesUntilIntentToAdd(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("internal/a/a.go", "package a\n")
	write("internal/a/new.go", "package a\n")
	write("internal/a/testdata/fixture.go", "package fixture\n")
	write("cmd/tool/main.go", "package main\n")

	if err := exec.Command("git", "-C", dir, "init", "-q").Run(); err != nil {
		t.Skipf("git init: %v", err)
	}
	if out, err := exec.Command("git", "-C", dir, "add", "internal/a/a.go", "cmd/tool/main.go").CombinedOutput(); err != nil {
		t.Skipf("git add: %v\n%s", err, out)
	}
	got, ok := untrackedGoFiles(dir)
	if !ok {
		t.Skip("git ls-files unavailable")
	}
	if len(got) != 1 || got[0] != "internal/a/new.go" {
		t.Fatalf("untracked = %v, want [internal/a/new.go]", got)
	}
	if out, err := exec.Command("git", "-C", dir, "add", "-N", "internal/a/new.go").CombinedOutput(); err != nil {
		t.Fatalf("git add -N: %v\n%s", err, out)
	}
	got, ok = untrackedGoFiles(dir)
	if !ok {
		t.Skip("git ls-files unavailable")
	}
	if len(got) != 0 {
		t.Fatalf("after git add -N untracked = %v, want none", got)
	}
}

func TestProductionFileSize(t *testing.T) {
	prod, _ := collectGoFiles(t, repoRoot(t))
	allow := readAllowlist(t)
	seen := map[string]bool{}
	for _, f := range prod {
		cap, listed := allow[f.rel]
		if listed {
			seen[f.rel] = true
			switch {
			case f.lines > cap:
				t.Errorf("%s grew to %d lines (allowlist cap %d); split it instead of raising the cap", f.rel, f.lines, cap)
			case f.lines <= fileWarnLines:
				t.Errorf("%s is down to %d lines (<= %d); remove it from %s", f.rel, f.lines, fileWarnLines, allowlistPath)
			}
			continue
		}
		if f.lines > fileWarnLines {
			t.Errorf("%s has %d lines (> %d); split it below %d lines (new files cannot be allowlisted)", f.rel, f.lines, fileWarnLines, fileWarnLines)
		}
	}
	for path := range allow {
		if !seen[path] {
			t.Errorf("%s: allowlist entry %s is not a production Go file under internal/ or cmd/", allowlistPath, path)
		}
	}
}

// budgetEntry is one line of budget.txt with the comment block directly above
// it, which is where a raise records its note.
type budgetEntry struct {
	pkg   string
	prod  int
	test  int
	line  int
	notes []string
}

// budgetArrowRe matches a budget transition note such as
// "internal/app prod 33224 -> 33244, test 33517 -> 33563: ...". The package
// prefix is optional inside a package's own comment block.
var budgetArrowRe = regexp.MustCompile(`(?i)(?:(internal/[\w./-]+|cmd/[\w./-]+)\s+)?(prod|test)\s+(\d+)\s*->\s*(\d+)`)

func readBudgetEntries(t *testing.T) []budgetEntry {
	t.Helper()
	f, err := os.Open(budgetPath)
	if err != nil {
		t.Fatalf("open %s: %v", budgetPath, err)
	}
	defer f.Close()
	var out []budgetEntry
	var pending []string
	seen := map[string]bool{}
	sc := bufio.NewScanner(f)
	line := 0
	for sc.Scan() {
		line++
		text := strings.TrimSpace(sc.Text())
		if text == "" {
			continue
		}
		if strings.HasPrefix(text, "#") {
			pending = append(pending, strings.TrimSpace(strings.TrimPrefix(text, "#")))
			continue
		}
		fields := strings.Fields(text)
		if len(fields) != 3 {
			t.Fatalf("%s:%d: want \"<package> <prod lines> <test lines>\", got %q", budgetPath, line, text)
		}
		prod, err1 := strconv.Atoi(fields[1])
		test, err2 := strconv.Atoi(fields[2])
		if err1 != nil || err2 != nil || prod < 0 || test < 0 {
			t.Fatalf("%s:%d: invalid line counts in %q", budgetPath, line, text)
		}
		if seen[fields[0]] {
			t.Fatalf("%s:%d: duplicate entry for %s", budgetPath, line, fields[0])
		}
		seen[fields[0]] = true
		out = append(out, budgetEntry{pkg: fields[0], prod: prod, test: test, line: line, notes: pending})
		pending = nil
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("read %s: %v", budgetPath, err)
	}
	return out
}

func readBudget(t *testing.T) map[string][2]int {
	t.Helper()
	out := map[string][2]int{}
	for _, e := range readBudgetEntries(t) {
		out[e.pkg] = [2]int{e.prod, e.test}
	}
	return out
}

// TestBudgetRaisesCarryNote enforces the rule at the top of budget.txt: a
// budget may only go up when the comment block directly above the entry
// records the raise as "prod A -> B" / "test A -> B: <reason>". Lowering a
// budget needs no note, so an entry below its last noted value passes.
func TestBudgetRaisesCarryNote(t *testing.T) {
	for _, e := range readBudgetEntries(t) {
		lastProd, lastTest := -1, -1
		noted := false
		for i, note := range e.notes {
			for _, m := range budgetArrowRe.FindAllStringSubmatchIndex(note, -1) {
				pkg := ""
				if m[2] >= 0 {
					pkg = note[m[2]:m[3]]
				}
				if pkg != "" && pkg != e.pkg {
					continue
				}
				noted = true
				kind := strings.ToLower(note[m[4]:m[5]])
				target, _ := strconv.Atoi(note[m[8]:m[9]])
				if kind == "prod" {
					lastProd = target
				} else {
					lastTest = target
				}
				// The reason follows the arrow's colon, either on the same
				// comment line or wrapped onto the next lines of the block.
				reason := note[m[1]:]
				ok := false
				if sep := strings.Index(reason, ":"); sep >= 0 && strings.TrimSpace(reason[sep+1:]) != "" {
					ok = true
				}
				for j := i + 1; !ok && j < len(e.notes); j++ {
					ok = e.notes[j] != ""
				}
				if !ok {
					t.Errorf("%s: the raise note %q names no reason (want \"... -> %d: <reason>\")", e.pkg, strings.TrimSpace(note[m[0]:]), target)
				}
			}
		}
		if !noted {
			continue
		}
		if lastProd >= 0 && e.prod > lastProd {
			t.Errorf("%s:%d: production budget %d is above the last noted value %d; raise it only with a note above the entry", budgetPath, e.line, e.prod, lastProd)
		}
		if lastTest >= 0 && e.test > lastTest {
			t.Errorf("%s:%d: test budget %d is above the last noted value %d; raise it only with a note above the entry", budgetPath, e.line, e.test, lastTest)
		}
	}
}

func TestPackageLineBudget(t *testing.T) {
	root := repoRoot(t)
	prod, test := collectGoFiles(t, root)
	budget := readBudget(t)
	prodLines := map[string]int{}
	testLines := map[string]int{}
	packages := map[string]bool{}
	for _, f := range prod {
		pkg := filepath.ToSlash(filepath.Dir(f.rel))
		prodLines[pkg] += f.lines
		packages[pkg] = true
	}
	for _, f := range test {
		pkg := filepath.ToSlash(filepath.Dir(f.rel))
		testLines[pkg] += f.lines
		packages[pkg] = true
	}
	names := make([]string, 0, len(packages))
	for pkg := range packages {
		names = append(names, pkg)
	}
	sort.Strings(names)
	for _, pkg := range names {
		cap, ok := budget[pkg]
		if !ok {
			t.Errorf("package %s is missing from %s (prod %d, test %d lines); add a baseline entry in the same change", pkg, budgetPath, prodLines[pkg], testLines[pkg])
			continue
		}
		if prodLines[pkg] > cap[0] {
			t.Errorf("%s production lines grew to %d (budget %d); split files or lower usage (raising the budget needs a note in the same change)", pkg, prodLines[pkg], cap[0])
		}
		if testLines[pkg] > cap[1] {
			t.Errorf("%s test lines grew to %d (budget %d); raising the budget needs a note in the same change", pkg, testLines[pkg], cap[1])
		}
	}
	for pkg := range budget {
		if !packages[pkg] {
			t.Errorf("%s: stale budget entry %s (no Go files found); remove it", budgetPath, pkg)
		}
	}
}

type listedPackage struct {
	ImportPath   string
	Imports      []string
	TestImports  []string
	XTestImports []string
}

func listPackages(t *testing.T, root string) map[string]listedPackage {
	t.Helper()
	cmd := exec.Command("go", "list", "-json", "./...")
	cmd.Dir = root
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -json ./...: %v\n%s", err, stderr.String())
	}
	dec := json.NewDecoder(bytes.NewReader(out))
	pkgs := map[string]listedPackage{}
	for {
		var p listedPackage
		if err := dec.Decode(&p); err == io.EOF {
			break
		} else if err != nil {
			t.Fatalf("decode go list output: %v", err)
		}
		pkgs[p.ImportPath] = p
	}
	return pkgs
}

func isStdlib(path string) bool {
	first := path
	if i := strings.IndexByte(path, '/'); i >= 0 {
		first = path[:i]
	}
	return !strings.Contains(first, ".")
}

func allImports(p listedPackage) []string {
	all := append([]string{}, p.Imports...)
	all = append(all, p.TestImports...)
	all = append(all, p.XTestImports...)
	return all
}

func hasPrefix(list []string, prefix string) bool {
	for _, s := range list {
		if strings.HasPrefix(s, prefix) {
			return true
		}
	}
	return false
}

func TestDependencyDirection(t *testing.T) {
	pkgs := listPackages(t, repoRoot(t))
	if len(pkgs) == 0 {
		t.Fatal("go list returned no packages")
	}

	// 1. policy and sandbox are pure kernels: no app, no mygo UI.
	for _, path := range []string{"yy/internal/policy", "yy/internal/sandbox"} {
		p, ok := pkgs[path]
		if !ok {
			t.Errorf("package %s not found", path)
			continue
		}
		for _, imp := range allImports(p) {
			if imp == "yy/internal/app" || strings.HasPrefix(imp, "github.com/egoist/mygo") {
				t.Errorf("%s must not import %s", path, imp)
			}
		}
	}

	// 2. yyhome is a stdlib-only leaf; applog may only add yyhome on top of stdlib.
	for _, rule := range []struct {
		pkg     string
		allowed func(string) bool
		desc    string
	}{
		{"yy/internal/yyhome", isStdlib, "stdlib only"},
		{"yy/internal/applog", func(imp string) bool { return isStdlib(imp) || imp == "yy/internal/yyhome" }, "stdlib and yy/internal/yyhome only"},
	} {
		p, ok := pkgs[rule.pkg]
		if !ok {
			t.Errorf("package %s not found", rule.pkg)
			continue
		}
		for _, imp := range allImports(p) {
			if !rule.allowed(imp) {
				t.Errorf("%s must import %s, found %s", rule.pkg, rule.desc, imp)
			}
		}
	}

	// 2b. the shared ui kit is a view-level leaf: stdlib and the mygo toolkit
	// only, so the runtime and platform layers can stay free of it.
	if p, ok := pkgs["yy/internal/ui/kit"]; ok {
		for _, imp := range allImports(p) {
			if !isStdlib(imp) && !strings.HasPrefix(imp, "github.com/egoist/mygo") {
				t.Errorf("yy/internal/ui/kit must import stdlib and mygo only, found %s", imp)
			}
		}
	} else {
		t.Error("package yy/internal/ui/kit not found")
	}

	// 2c. platform holds the OS-facing pieces: it may use the mygo toolkit
	// root, the profile/logger leaves and the plain approval/transcript data
	// types, but never the app, the ui kit or views, the runtime or tools.
	if p, ok := pkgs["yy/internal/platform"]; ok {
		allowed := func(imp string) bool {
			return isStdlib(imp) || imp == "github.com/egoist/mygo" ||
				imp == "yy/internal/yyhome" || imp == "yy/internal/applog" ||
				imp == "yy/internal/approval" || imp == "yy/internal/transcript"
		}
		for _, imp := range allImports(p) {
			if !allowed(imp) {
				t.Errorf("yy/internal/platform must not import %s", imp)
			}
		}
	} else {
		t.Error("package yy/internal/platform not found")
	}

	// 2d. runtime is the agent kernel: no app, no ui kit or views and no
	// platform layer. It may use the tools package, which sits below it and
	// never imports runtime or app: the agent core's MCP gateway and install
	// flows share the tools package's input types and result truncation.
	if p, ok := pkgs["yy/internal/runtime"]; ok {
		for _, imp := range allImports(p) {
			if imp == "yy/internal/app" || strings.HasPrefix(imp, "yy/internal/ui") ||
				imp == "yy/internal/platform" {
				t.Errorf("yy/internal/runtime must not import %s", imp)
			}
		}
	} else {
		t.Error("package yy/internal/runtime not found")
	}

	// 2e. ossandbox is the OS-level sandbox leaf: it may use the standard
	// library and golang.org/x/sys only, never the app, tools or any other
	// yy package.
	if p, ok := pkgs["yy/internal/ossandbox"]; ok {
		for _, imp := range allImports(p) {
			if !isStdlib(imp) && !strings.HasPrefix(imp, "golang.org/x/sys/") {
				t.Errorf("yy/internal/ossandbox must import stdlib and golang.org/x/sys only, found %s", imp)
			}
		}
	} else {
		t.Error("package yy/internal/ossandbox not found")
	}

	// 3. production code never imports the archtest guardrail package.
	for path, p := range pkgs {
		if path == "yy/internal/archtest" {
			continue
		}
		if hasPrefix(p.Imports, "yy/internal/archtest") {
			t.Errorf("%s production code must not import yy/internal/archtest", path)
		}
	}

	// 4. internal/app is the top of the internal graph: no other internal package
	// may import it (production or tests), and tools must not either.
	for path, p := range pkgs {
		if !strings.HasPrefix(path, "yy/internal/") || path == "yy/internal/app" {
			continue
		}
		for _, imp := range allImports(p) {
			if imp == "yy/internal/app" || strings.HasPrefix(imp, "yy/internal/app/") {
				t.Errorf("%s must not import %s", path, imp)
			}
		}
	}
	if p, ok := pkgs["yy/internal/tools"]; ok {
		for _, imp := range allImports(p) {
			if imp == "yy/internal/app" || strings.HasPrefix(imp, "yy/internal/app/") {
				t.Errorf("yy/internal/tools must not import %s", imp)
			}
		}
	} else {
		t.Error("package yy/internal/tools not found")
	}

	// 5. the main package must be visible to the guardrail.
	if _, ok := pkgs["yy/internal/app"]; !ok {
		t.Error("package yy/internal/app not found in go list output")
	}
}

// TestEmbeddedChangelogInSync keeps internal/app/changelog.md, which the
// settings page embeds to show the running version's notes, identical to
// the root CHANGELOG.md that `mygo build` turns into the update manifest's
// notes.
func TestEmbeddedChangelogInSync(t *testing.T) {
	root := repoRoot(t)
	want, err := os.ReadFile(filepath.Join(root, "CHANGELOG.md"))
	if err != nil {
		t.Fatalf("read CHANGELOG.md: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(root, "internal", "app", "changelog.md"))
	if err != nil {
		t.Fatalf("read internal/app/changelog.md: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("internal/app/changelog.md differs from CHANGELOG.md; copy the root file over it")
	}
}

// packedTextSources lists the text assets the binary links gzip-compressed;
// scripts/pack_text.py writes each .gz beside its readable source.
var packedTextSources = []string{
	"internal/app/changelog.md",
	"internal/app/changelog.zh.md",
	"internal/remote/web/index.html",
	"internal/remote/web/session.js",
	"internal/remote/web/markdown.js",
	"internal/remote/web/app.js",
	"internal/remote/web/app.css",
	"internal/prompt/yy.md",
	"internal/prompt/shell_powershell.md",
}

// TestPackedTextAssetsMatchSources fails when an embedded .gz no longer
// matches its readable source (or is missing), so the binary cannot ship a
// stale changelog, prompt or phone page: run scripts/pack_text.py.
func TestPackedTextAssetsMatchSources(t *testing.T) {
	root := repoRoot(t)
	for _, rel := range packedTextSources {
		src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		packed, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel+".gz")))
		if err != nil {
			t.Fatalf("read %s.gz: %v (run python -B scripts/pack_text.py)", rel, err)
		}
		zr, err := gzip.NewReader(bytes.NewReader(packed))
		if err != nil {
			t.Fatalf("%s.gz is not gzip: %v", rel, err)
		}
		got, err := io.ReadAll(zr)
		zr.Close()
		if err != nil {
			t.Fatalf("decompress %s.gz: %v", rel, err)
		}
		if !bytes.Equal(got, src) {
			t.Fatalf("%s.gz is stale: run python -B scripts/pack_text.py", rel)
		}
	}
}
