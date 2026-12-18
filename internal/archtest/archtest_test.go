package archtest

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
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

// goFiles walks production (non-test) and test .go files under internal/ and cmd/.
// It returns paths relative to root, using forward slashes, and their line counts.
type goFile struct {
	rel   string
	lines int
}

func collectGoFiles(t *testing.T, root string) (prod, test []goFile) {
	t.Helper()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if path != root && (name == "testdata" || name == "vendor" || name == "node_modules" || strings.HasPrefix(name, ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if !strings.HasPrefix(rel, "internal/") && !strings.HasPrefix(rel, "cmd/") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		f := goFile{rel: rel, lines: bytes.Count(data, []byte("\n"))}
		if strings.HasSuffix(d.Name(), "_test.go") {
			test = append(test, f)
		} else {
			prod = append(prod, f)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk repository: %v", err)
	}
	sort.Slice(prod, func(i, j int) bool { return prod[i].rel < prod[j].rel })
	sort.Slice(test, func(i, j int) bool { return test[i].rel < test[j].rel })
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

func readBudget(t *testing.T) map[string][2]int {
	t.Helper()
	f, err := os.Open(budgetPath)
	if err != nil {
		t.Fatalf("open %s: %v", budgetPath, err)
	}
	defer f.Close()
	out := map[string][2]int{}
	sc := bufio.NewScanner(f)
	line := 0
	for sc.Scan() {
		line++
		text := strings.TrimSpace(sc.Text())
		if text == "" || strings.HasPrefix(text, "#") {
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
		if _, dup := out[fields[0]]; dup {
			t.Fatalf("%s:%d: duplicate entry for %s", budgetPath, line, fields[0])
		}
		out[fields[0]] = [2]int{prod, test}
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("read %s: %v", budgetPath, err)
	}
	return out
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

	// 2d. runtime is the agent-independent kernel: no app, no ui kit or views,
	// no platform layer and no tools package.
	if p, ok := pkgs["yy/internal/runtime"]; ok {
		for _, imp := range allImports(p) {
			if imp == "yy/internal/app" || strings.HasPrefix(imp, "yy/internal/ui") ||
				imp == "yy/internal/platform" || imp == "yy/internal/tools" {
				t.Errorf("yy/internal/runtime must not import %s", imp)
			}
		}
	} else {
		t.Error("package yy/internal/runtime not found")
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
