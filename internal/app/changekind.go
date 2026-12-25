// What kind of file a turn changed, told by its path: code, test, mock,
// generated, docs or other. The change card labels each file and sums the
// kinds for its header tooltip.
package app

import (
	"path"
	"strconv"
	"strings"
)

// changeKind is what a changed file is by its path.
type changeKind uint8

const (
	changeCode changeKind = iota
	changeTest
	changeMock
	changeGenerated
	changeDocs
	changeOther
)

// changeKindOrder is the order kinds are listed in a composition.
var changeKindOrder = []changeKind{changeCode, changeTest, changeMock, changeGenerated, changeDocs, changeOther}

// changeKindOf tells a file's kind by the conventions of its path, checked
// in this order: generated, mock, test, docs, code, else other.
func changeKindOf(p string) changeKind {
	q := strings.ToLower(strings.ReplaceAll(p, "\\", "/"))
	base := path.Base(q)
	segs := strings.Split(path.Dir(q), "/")
	hasSeg := func(names ...string) bool {
		for _, s := range segs {
			for _, n := range names {
				if s == n {
					return true
				}
			}
		}
		return false
	}
	ext := strings.ToLower(path.Ext(base))
	if isGeneratedPath(q, base, segs, hasSeg) {
		return changeGenerated
	}
	if isMockPath(base, segs, hasSeg) {
		return changeMock
	}
	if isTestPath(base, ext, segs, hasSeg) {
		return changeTest
	}
	if isDocsPath(base, ext, segs, hasSeg) {
		return changeDocs
	}
	if codeExts[ext] {
		return changeCode
	}
	return changeOther
}

// isGeneratedPath matches generated code, lock files, vendored trees and
// minified bundles.
func isGeneratedPath(q, base string, segs []string, hasSeg func(...string) bool) bool {
	if hasSeg("generated", "vendor", "node_modules", "dist", "build", "__generated__") {
		return true
	}
	for _, marker := range []string{"_generated.", ".generated.", ".pb.go", "_gen.go", "zz_generated", ".min.js", ".min.css"} {
		if strings.Contains(base, marker) || strings.Contains(q, "/"+marker) {
			return true
		}
	}
	switch base {
	case "go.sum", "package-lock.json", "yarn.lock", "pnpm-lock.yaml", "cargo.lock", "poetry.lock", "composer.lock":
		return true
	}
	return strings.HasSuffix(base, ".snap")
}

// isMockPath matches mocks, fixtures, fakes and stubs by folder or name.
func isMockPath(base string, segs []string, hasSeg func(...string) bool) bool {
	if hasSeg("mock", "mocks", "__mocks__", "fixture", "fixtures", "fake", "fakes", "stub", "stubs") {
		return true
	}
	for _, prefix := range []string{"mock_", "fake_", "stub_"} {
		if strings.HasPrefix(base, prefix) {
			return true
		}
	}
	for _, infix := range []string{".mock.", ".fake.", ".stub.", "_mock."} {
		if strings.Contains(base, infix) {
			return true
		}
	}
	return false
}

// isTestPath matches test files and test folders by the usual names.
func isTestPath(base, ext string, segs []string, hasSeg func(...string) bool) bool {
	if hasSeg("test", "tests", "__tests__", "spec", "specs") {
		return true
	}
	for _, marker := range []string{"_test.", ".test.", ".spec.", "_spec."} {
		if strings.Contains(base, marker) {
			return true
		}
	}
	for _, prefix := range []string{"test_", "test-"} {
		if strings.HasPrefix(base, prefix) {
			return true
		}
	}
	return false
}

// isDocsPath matches prose: Markdown and plain text, docs folders and the
// usual project documents.
func isDocsPath(base, ext string, segs []string, hasSeg func(...string) bool) bool {
	if hasSeg("docs", "doc", "documentation") {
		return true
	}
	switch ext {
	case ".md", ".mdx", ".rst", ".txt", ".adoc", ".tex":
		return true
	}
	switch strings.ToLower(base) {
	case "license", "license.md", "license.txt", "changelog", "changelog.md", "readme", "readme.md", "authors", "notice":
		return true
	}
	return strings.HasPrefix(base, "readme.")
}

// codeExts are the extensions counted as source code.
var codeExts = map[string]bool{
	".go": true, ".js": true, ".jsx": true, ".ts": true, ".tsx": true, ".mjs": true, ".cjs": true,
	".py": true, ".rb": true, ".java": true, ".kt": true, ".kts": true, ".scala": true, ".groovy": true,
	".cs": true, ".fs": true, ".c": true, ".h": true, ".cc": true, ".cpp": true, ".hpp": true, ".rs": true,
	".swift": true, ".m": true, ".mm": true, ".php": true, ".sh": true, ".bash": true, ".zsh": true,
	".ps1": true, ".bat": true, ".cmd": true, ".sql": true, ".html": true, ".htm": true, ".css": true,
	".scss": true, ".less": true, ".vue": true, ".svelte": true, ".lua": true, ".r": true, ".dart": true,
	".ex": true, ".exs": true, ".erl": true, ".clj": true, ".proto": true, ".graphql": true, ".zig": true,
}

// label is the short name a change row shows for the kind.
func (k changeKind) label() string {
	switch k {
	case changeCode:
		return tr("code", "代码")
	case changeTest:
		return tr("test", "测试")
	case changeMock:
		return tr("mock", "mock")
	case changeGenerated:
		return tr("generated", "生成")
	case changeDocs:
		return tr("docs", "文档")
	}
	return tr("other", "其他")
}

// hint is the tooltip of a kind: what it means and that the path decided it.
func (k changeKind) hint() string {
	switch k {
	case changeCode:
		return tr("Code file (by its path)", "代码文件（按路径判断）")
	case changeTest:
		return tr("Test file (by its path)", "测试文件（按路径判断）")
	case changeMock:
		return tr("Mock or fixture (by its path)", "mock 或夹具（按路径判断）")
	case changeGenerated:
		return tr("Generated file or lock file (by its path)", "生成文件或锁文件（按路径判断）")
	case changeDocs:
		return tr("Documentation (by its path)", "文档（按路径判断）")
	}
	return tr("Other file (by its path)", "其他文件（按路径判断）")
}

// turnChangeComposition counts the changed files of each kind, in
// changeKindOrder, as "code 3 · test 1".
func turnChangeComposition(changes []fileChange) string {
	counts := map[changeKind]int{}
	for _, c := range changes {
		counts[c.Kind]++
	}
	var parts []string
	for _, k := range changeKindOrder {
		if n := counts[k]; n > 0 {
			parts = append(parts, k.label()+" "+strconv.Itoa(n))
		}
	}
	return strings.Join(parts, " · ")
}
