package archtest

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"yy/internal/toolsurface"
)

// factsPath is the generated facts file: every number in the docs that is not
// hand-written lives here, and D11 checks it against a fresh computation.
const factsPath = "docs/generated/facts.md"

// factsUpdateEnv regenerates facts.md instead of only checking it:
// YY_FACTS_UPDATE=1 go test ./internal/archtest -run TestDocsFacts -count=1
const factsUpdateEnv = "YY_FACTS_UPDATE"

// goFile is one Go source file under internal/ or cmd/ with its line count.
type goFile struct {
	rel   string
	lines int
}

// trackedGoFiles lists the .go files git tracks under internal/ and cmd/,
// relative to root with forward slashes. The gate counts only files that are
// part of the repository, so untracked probes never move budgets or facts.
// ok is false when git cannot list the repository; the caller falls back to
// walking the tree.
func trackedGoFiles(root string) (files []string, ok bool) {
	out, err := exec.Command("git", "-C", root, "ls-files", "-z", "--", "internal", "cmd").Output()
	if err != nil {
		return nil, false
	}
	for _, raw := range strings.Split(string(out), "\x00") {
		if raw == "" || !strings.HasSuffix(raw, ".go") {
			continue
		}
		rel := filepath.ToSlash(raw)
		if !strings.HasPrefix(rel, "internal/") && !strings.HasPrefix(rel, "cmd/") {
			continue
		}
		parts := strings.Split(rel, "/")
		skip := false
		for _, part := range parts[1 : len(parts)-1] {
			if part == "testdata" || part == "vendor" || part == "node_modules" || strings.HasPrefix(part, ".") {
				skip = true
				break
			}
		}
		if skip {
			continue
		}
		files = append(files, rel)
	}
	return files, true
}

// untrackedGoFiles lists .go files under internal/ and cmd/ that are in
// neither the index nor an intent-to-add entry. Budgets and facts count only
// indexed files, so a new file left untracked silently escapes both; the gate
// names it and asks for `git add -N`.
func untrackedGoFiles(root string) (files []string, ok bool) {
	out, err := exec.Command("git", "-C", root, "ls-files", "-z", "--others", "--exclude-standard", "--", "internal", "cmd").Output()
	if err != nil {
		return nil, false
	}
	for _, raw := range strings.Split(string(out), "\x00") {
		rel := filepath.ToSlash(raw)
		if rel == "" || !strings.HasSuffix(rel, ".go") {
			continue
		}
		parts := strings.Split(rel, "/")
		if len(parts) < 2 || (parts[0] != "internal" && parts[0] != "cmd") {
			continue
		}
		skip := false
		for _, part := range parts[1 : len(parts)-1] {
			if part == "testdata" || part == "vendor" || part == "node_modules" || strings.HasPrefix(part, ".") {
				skip = true
				break
			}
		}
		if !skip {
			files = append(files, rel)
		}
	}
	sort.Strings(files)
	return files, true
}

// walkGoFiles walks production (non-test) and test .go files under internal/
// and cmd/, returning paths relative to root with forward slashes. It uses
// the git-tracked list when available and falls back to walking the tree
// outside a git checkout.
func walkGoFiles(root string) (prod, test []goFile, err error) {
	var rels []string
	if tracked, ok := trackedGoFiles(root); ok {
		rels = tracked
	} else {
		err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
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
			rels = append(rels, rel)
			return nil
		})
		if err != nil {
			return nil, nil, err
		}
	}
	for _, rel := range rels {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			if os.IsNotExist(err) {
				// A tracked file deleted in the working tree is no longer part
				// of the code base; a staged deletion leaves the index already.
				continue
			}
			return nil, nil, err
		}
		f := goFile{rel: rel, lines: bytes.Count(data, []byte("\n"))}
		if strings.HasSuffix(rel, "_test.go") {
			test = append(test, f)
		} else {
			prod = append(prod, f)
		}
	}
	sort.Slice(prod, func(i, j int) bool { return prod[i].rel < prod[j].rel })
	sort.Slice(test, func(i, j int) bool { return test[i].rel < test[j].rel })
	return prod, test, nil
}

// repoFacts is one computed facts set: ordered keys and their values.
type repoFacts struct {
	Keys   []string
	Values map[string]string
}

func (f *repoFacts) set(key, value string) {
	if _, ok := f.Values[key]; !ok {
		f.Keys = append(f.Keys, key)
	}
	f.Values[key] = value
}

var (
	testFuncRe     = regexp.MustCompile(`(?m)^func (Test[A-Za-z0-9_]*)\s*\(`)
	gatewayThresh  = regexp.MustCompile(`DefaultMCPGatewayThreshold\s*=\s*(\d+)`)
	goModGoLineRe  = regexp.MustCompile(`(?m)^go\s+(\S+)`)
	goModModLineRe = regexp.MustCompile(`(?m)^module\s+(\S+)`)
)

// computeFacts derives every fact from the repository: code size, the native
// tool list the model is offered, the MCP gateway threshold, test function
// count, module and dependency versions, and the current HEAD (informational).
func computeFacts(root string) (repoFacts, error) {
	f := repoFacts{Values: map[string]string{}}
	prod, test, err := walkGoFiles(root)
	if err != nil {
		return f, err
	}
	prodLines, testLines := 0, 0
	packages := map[string]bool{}
	maxFile, maxLines := "", 0
	for _, g := range prod {
		prodLines += g.lines
		packages[filepath.ToSlash(filepath.Dir(g.rel))] = true
		if g.lines > maxLines {
			maxFile, maxLines = g.rel, g.lines
		}
	}
	for _, g := range test {
		testLines += g.lines
		packages[filepath.ToSlash(filepath.Dir(g.rel))] = true
	}
	f.set("code.prod_files", strconv.Itoa(len(prod)))
	f.set("code.prod_lines", strconv.Itoa(prodLines))
	f.set("code.test_files", strconv.Itoa(len(test)))
	f.set("code.test_lines", strconv.Itoa(testLines))
	f.set("code.packages", strconv.Itoa(len(packages)))
	f.set("code.max_file", fmt.Sprintf("%s (%d lines)", maxFile, maxLines))

	// The native tools are the ones the runtime prompt names, with every
	// optional group turned on, so the list cannot drift from what the model
	// is actually offered. The default list is what a fresh config offers:
	// the trimmed core surface with every optional group off.
	tools, err := nativeTools()
	if err != nil {
		return f, err
	}
	defaults := toolsurface.DefaultNames()
	f.set("tools.default", strconv.Itoa(len(defaults)))
	f.set("tools.default_list", strings.Join(defaults, ", "))
	f.set("tools.all", strconv.Itoa(len(tools)))
	f.set("tools.all_list", strings.Join(tools, ", "))
	f.set("tools.native", strconv.Itoa(len(tools)))
	f.set("tools.list", strings.Join(tools, ", "))
	threshold, err := mcpGatewayThreshold(root)
	if err != nil {
		return f, err
	}
	f.set("tools.mcp_gateway_threshold", strconv.Itoa(threshold))

	funcs := 0
	for _, g := range test {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(g.rel)))
		if err != nil {
			return f, err
		}
		funcs += len(testFuncRe.FindAll(data, -1))
	}
	f.set("tests.funcs", strconv.Itoa(funcs))

	module, goVersion, deps, err := readGoMod(root)
	if err != nil {
		return f, err
	}
	f.set("build.module", module)
	f.set("build.go_directive", goVersion)
	for _, d := range deps {
		f.set("build.dep."+d.path, d.version)
	}

	head, date := "unknown", "unknown"
	if out, err := exec.Command("git", "-C", root, "rev-parse", "--short", "HEAD").Output(); err == nil {
		head = strings.TrimSpace(string(out))
	}
	if out, err := exec.Command("git", "-C", root, "log", "-1", "--format=%cs").Output(); err == nil {
		if s := strings.TrimSpace(string(out)); s != "" {
			date = s
		}
	}
	f.set("commit.head", head)
	f.set("commit.date", date)
	return f, nil
}

// nativeTools reads the full tool surface from the group table.
func nativeTools() ([]string, error) {
	names := toolsurface.Names()
	if len(names) == 0 {
		return nil, fmt.Errorf("the tool surface names no tools")
	}
	return names, nil
}

// mcpGatewayThreshold reads DefaultMCPGatewayThreshold from the app config.
func mcpGatewayThreshold(root string) (int, error) {
	data, err := os.ReadFile(filepath.Join(root, "internal", "app", "config.go"))
	if err != nil {
		return 0, err
	}
	m := gatewayThresh.FindSubmatch(data)
	if m == nil {
		return 0, fmt.Errorf("DefaultMCPGatewayThreshold not found in internal/app/config.go")
	}
	n, err := strconv.Atoi(string(m[1]))
	if err != nil {
		return 0, err
	}
	return n, nil
}

type goModDep struct {
	path    string
	version string
}

// readGoMod reads the module path, the go directive and the direct
// requirements (indirect ones are skipped) from go.mod.
func readGoMod(root string) (module, goVersion string, deps []goModDep, err error) {
	data, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return "", "", nil, err
	}
	text := string(data)
	if m := goModModLineRe.FindStringSubmatch(text); m != nil {
		module = m[1]
	}
	if m := goModGoLineRe.FindStringSubmatch(text); m != nil {
		goVersion = m[1]
	}
	if module == "" || goVersion == "" {
		return "", "", nil, fmt.Errorf("go.mod: module or go directive missing")
	}
	inRequire := false
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		switch {
		case line == "require (":
			inRequire = true
		case inRequire && line == ")":
			inRequire = false
		case inRequire && line != "" && !strings.HasPrefix(line, "//"):
			if strings.Contains(line, "// indirect") {
				continue
			}
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				deps = append(deps, goModDep{path: fields[0], version: fields[1]})
			}
		}
	}
	return module, goVersion, deps, nil
}

// renderFacts writes the facts as markdown key/value lines in a stable order.
func renderFacts(f repoFacts) string {
	var b strings.Builder
	b.WriteString("# yy facts（自动生成，勿手改）\n\n")
	b.WriteString("> 由 `internal/archtest/facts.go` 生成，门禁 D11 校验。\n")
	b.WriteString("> 更新：`YY_FACTS_UPDATE=1 go test ./internal/archtest -run TestDocsFacts -count=1`\n")
	b.WriteString("> `commit.*` 只记录生成时的 HEAD，不参与 D11 校验；其余数字与现算一致。\n\n")
	lastSection := ""
	for _, k := range f.Keys {
		section := k
		if i := strings.IndexByte(k, '.'); i > 0 {
			section = k[:i]
		}
		if section != lastSection {
			b.WriteString("\n## " + section + "\n\n")
			lastSection = section
		}
		fmt.Fprintf(&b, "- %s: %s\n", k, f.Values[k])
	}
	return b.String()
}

// writeFacts regenerates docs/generated/facts.md.
func writeFacts(root string, f repoFacts) error {
	path := filepath.Join(root, filepath.FromSlash(factsPath))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(renderFacts(f)), 0o644)
}

// parseFacts reads the key/value lines of a facts file.
func parseFacts(text string) (map[string]string, []string, error) {
	out := map[string]string{}
	var order []string
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if !strings.HasPrefix(line, "- ") {
			continue
		}
		body := strings.TrimPrefix(line, "- ")
		sep := strings.Index(body, ": ")
		if sep <= 0 {
			continue
		}
		key, value := body[:sep], body[sep+2:]
		if _, dup := out[key]; dup {
			return nil, nil, fmt.Errorf("duplicate key %q", key)
		}
		out[key] = value
		order = append(order, key)
	}
	return out, order, nil
}
