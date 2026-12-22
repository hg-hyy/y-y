package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"yy/internal/snapshot"
	"yy/internal/tools"
)

// newGitDiffRepo is a git repository with line-ending conversion and path
// quoting turned off, so diffs read the same on every machine.
func newGitDiffRepo(t *testing.T) string {
	t.Helper()
	dir := newGitProject(t)
	runTestGit(t, dir, "config", "core.autocrlf", "false")
	runTestGit(t, dir, "config", "core.safecrlf", "false")
	runTestGit(t, dir, "config", "core.quotepath", "false")
	return dir
}

// TestParseUnifiedDiff reads a real git diff covering a modified file, a
// deleted one, a pure rename, a binary file, CRLF endings, a Chinese name
// with a space and a new file with a space: each becomes one diffChange
// with its action, old and new text and added/deleted counts. An empty diff
// gives no changes, and a file without a final newline keeps it that way.
func TestParseUnifiedDiff(t *testing.T) {
	dir := newGitDiffRepo(t)
	writeTestFile(t, filepath.Join(dir, "mod.txt"), "one\ntwo\nthree\n")
	writeTestFile(t, filepath.Join(dir, "del.txt"), "bye\n")
	writeTestFile(t, filepath.Join(dir, "old.txt"), "rename me\nline\n")
	writeTestFile(t, filepath.Join(dir, "bin.dat"), "a\x00b")
	writeTestFile(t, filepath.Join(dir, "crlf.txt"), "a\r\nb\r\n")
	writeTestFile(t, filepath.Join(dir, "文 件.txt"), "你好\n")
	runTestGit(t, dir, "add", "-A")
	runTestGit(t, dir, "commit", "-q", "-m", "base")

	writeTestFile(t, filepath.Join(dir, "mod.txt"), "one\n2\nthree\n")
	runTestGit(t, dir, "rm", "-q", "del.txt")
	runTestGit(t, dir, "mv", "old.txt", "new.txt")
	writeTestFile(t, filepath.Join(dir, "bin.dat"), "a\x00c")
	writeTestFile(t, filepath.Join(dir, "crlf.txt"), "a\r\nc\r\n")
	writeTestFile(t, filepath.Join(dir, "文 件.txt"), "你好呀\n")
	writeTestFile(t, filepath.Join(dir, "new file.txt"), "fresh\n")
	runTestGit(t, dir, "add", "-N", "new file.txt")

	args, err := gitDiffArgs(gitDiffSelection{src: srcHead}, "")
	if err != nil {
		t.Fatal(err)
	}
	out, err := runGitReadOnly(dir, gitDiffOutputLimit, args...)
	if err != nil {
		t.Fatalf("git diff: %v", err)
	}
	list := parseUnifiedDiff(out)
	byName := map[string]diffChange{}
	for _, c := range list {
		byName[c.Name] = c
	}
	if len(list) != 7 {
		t.Fatalf("parsed %d changes, want 7: %+v", len(list), list)
	}
	if _, ok := byName["old.txt"]; ok {
		t.Fatal("a renamed file is still listed under its old name")
	}

	mod := byName["mod.txt"]
	if mod.Action != "Updated" || mod.Old != "one\ntwo\nthree\n" || mod.New != "one\n2\nthree\n" ||
		mod.Add != 1 || mod.Del != 1 {
		t.Fatalf("mod.txt = %+v, want Updated +1 -1", mod)
	}
	del := byName["del.txt"]
	if del.Action != "Deleted" || del.Old != "bye\n" || del.New != "" || del.Add != 0 || del.Del != 1 {
		t.Fatalf("del.txt = %+v, want Deleted -1", del)
	}
	ren := byName["new.txt"]
	if ren.Action != "Renamed" || ren.Old != "" || ren.New != "" || ren.Add != 0 || ren.Del != 0 {
		t.Fatalf("new.txt = %+v, want a pure rename", ren)
	}
	bin := byName["bin.dat"]
	if bin.Action != "Updated" || bin.Err != diffErrText(errDiffBinary) {
		t.Fatalf("bin.dat = %+v, want the binary notice", bin)
	}
	crlf := byName["crlf.txt"]
	if crlf.Action != "Updated" || crlf.Old != "a\nb\n" || crlf.New != "a\nc\n" || crlf.Add != 1 || crlf.Del != 1 {
		t.Fatalf("crlf.txt = %+v, want CRLF compared as LF", crlf)
	}
	cn := byName["文 件.txt"]
	if cn.Action != "Updated" || cn.Old != "你好\n" || cn.New != "你好呀\n" || cn.Add != 1 || cn.Del != 1 {
		t.Fatalf("文 件.txt = %+v, want the quoted path unquoted", cn)
	}
	fresh := byName["new file.txt"]
	if fresh.Action != "Created" || fresh.Old != "" || fresh.New != "fresh\n" || fresh.Add != 1 || fresh.Del != 0 {
		t.Fatalf("new file.txt = %+v, want Created +1", fresh)
	}

	if got := parseUnifiedDiff(""); len(got) != 0 {
		t.Fatalf("parseUnifiedDiff(\"\") = %+v, want none", got)
	}
	if got := parseUnifiedDiff(" \n\t\n"); len(got) != 0 {
		t.Fatalf("parseUnifiedDiff(blank) = %+v, want none", got)
	}

	noNL := "diff --git a/nonl.txt b/nonl.txt\n" +
		"index 1234567..89abcde 100644\n" +
		"--- a/nonl.txt\n" +
		"+++ b/nonl.txt\n" +
		"@@ -1,2 +1,2 @@\n" +
		" keep\n" +
		"-old\n" +
		"\\ No newline at end of file\n" +
		"+new\n" +
		"\\ No newline at end of file\n"
	got := parseUnifiedDiff(noNL)
	if len(got) != 1 || got[0].Old != "keep\nold" || got[0].New != "keep\nnew" || got[0].Add != 1 || got[0].Del != 1 {
		t.Fatalf("no-newline diff = %+v, want keep\\nold to keep\\nnew", got)
	}
}

// TestGitDiffRefValidation checks a branch name is checked before git diff
// runs: option-like names, ranges and revision syntax are refused, a name
// that does not exist says so, and a worktree source with no base or the
// base HEAD is refused.
func TestGitDiffRefValidation(t *testing.T) {
	dir := newGitDiffRepo(t)
	cur := runTestGit(t, dir, "rev-parse", "--abbrev-ref", "HEAD")
	if got, err := resolveGitDiffRef(dir, cur); err != nil || got != cur {
		t.Fatalf("resolveGitDiffRef(%q) = %q, %v, want the branch itself", cur, got, err)
	}
	for _, ref := range []string{"--output=evil", "-p", "a..b", "a b", "ref@{0}", "../x", "a:b", "a*b", "a?b", "a[b", ""} {
		if _, err := resolveGitDiffRef(dir, ref); !errors.Is(err, errGitBadRef) {
			t.Errorf("resolveGitDiffRef(%q) = %v, want errGitBadRef", ref, err)
		}
	}
	if _, err := resolveGitDiffRef(dir, "no-such-branch-xyz"); !errors.Is(err, errGitRefNotFound) {
		t.Fatalf("resolveGitDiffRef(missing) = %v, want errGitRefNotFound", err)
	}
	if _, err := loadGitDiffChanges(dir, gitDiffSelection{src: srcRef, ref: "--output=evil"}, ""); !errors.Is(err, errGitBadRef) {
		t.Fatalf("loadGitDiffChanges(bad ref) = %v, want errGitBadRef", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "evil")); !os.IsNotExist(err) {
		t.Fatalf("a bad ref reached git diff and wrote a file: %v", err)
	}
	if _, err := loadGitDiffChanges(dir, gitDiffSelection{src: srcWorktreeBase}, ""); !errors.Is(err, errGitNoBase) {
		t.Fatalf("worktree source with no base = %v, want errGitNoBase", err)
	}
	if _, err := loadGitDiffChanges(dir, gitDiffSelection{src: srcWorktreeBase}, "HEAD"); !errors.Is(err, errGitNoBase) {
		t.Fatalf("worktree source with base HEAD = %v, want errGitNoBase", err)
	}
	if _, err := loadGitDiffChanges(dir, gitDiffSelection{src: gitDiffSource(99)}, ""); !errors.Is(err, errGitBadSource) {
		t.Fatalf("unknown source = %v, want errGitBadSource", err)
	}
	// With no git on PATH an invalid name still gives errGitBadRef: the
	// name is checked before git is started.
	t.Setenv("PATH", t.TempDir())
	if _, err := resolveGitDiffRef(dir, "--output=evil"); !errors.Is(err, errGitBadRef) {
		t.Fatalf("invalid ref without git on PATH = %v, want errGitBadRef", err)
	}
}

// TestGitDiffIgnoresExternalDiff sets a repository's diff.external and a
// diff driver's textconv for *.txt to programs that leave a marker file:
// plain git diff runs them (the control), while the panel's read-only git
// diff passes --no-ext-diff and --no-textconv so neither runs and the
// change still reads normally.
func TestGitDiffIgnoresExternalDiff(t *testing.T) {
	dir := newGitDiffRepo(t)
	writeTestFile(t, filepath.Join(dir, "a.txt"), "hello\n")
	runTestGit(t, dir, "add", "a.txt")
	runTestGit(t, dir, "commit", "-q", "-m", "base")
	writeTestFile(t, filepath.Join(dir, "a.txt"), "hello\nworld\n")
	writeTestFile(t, filepath.Join(dir, ".gitattributes"), "*.txt diff=evil\n")
	markers := t.TempDir()
	markerExt := filepath.Join(markers, "marker-ext")
	markerTC := filepath.Join(markers, "marker-tc")
	runTestGit(t, dir, "config", "diff.external", "sh -c 'touch \""+filepath.ToSlash(markerExt)+"\"'")
	runTestGit(t, dir, "config", "diff.evil.textconv", "sh -c 'touch \""+filepath.ToSlash(markerTC)+"\"'")

	// Control: plain git diff runs the configured external program.
	runTestGit(t, dir, "diff", "--", "a.txt")
	if _, err := os.Stat(markerExt); err != nil {
		t.Fatalf("the control did not run diff.external (git or sh missing?): %v", err)
	}
	if err := os.Remove(markerExt); err != nil {
		t.Fatal(err)
	}
	// Control: without --no-ext-diff but with it off, textconv still runs.
	runTestGit(t, dir, "diff", "--no-ext-diff", "--", "a.txt")
	if _, err := os.Stat(markerTC); err != nil {
		t.Fatalf("the control did not run the textconv driver (git or sh missing?): %v", err)
	}
	if err := os.Remove(markerTC); err != nil {
		t.Fatal(err)
	}

	list, err := loadGitDiffChanges(dir, gitDiffSelection{src: srcUnstaged}, "")
	if err != nil {
		t.Fatalf("loadGitDiffChanges: %v", err)
	}
	if len(list) != 1 || list[0].Name != "a.txt" || list[0].Old != "hello\n" ||
		list[0].New != "hello\nworld\n" || list[0].Add != 1 || list[0].Del != 0 {
		t.Fatalf("git diff changes = %+v, want a.txt +1", list)
	}
	for _, m := range []string{markerExt, markerTC} {
		if _, err := os.Stat(m); !os.IsNotExist(err) {
			t.Errorf("the panel's git diff ran an external program: marker %s exists", m)
		}
	}
}

// TestGitDiffOutputLimit checks output is capped: the buffer refuses past
// its limit, runGitLimited reports a diff larger than its limit, and a
// staged diff over the panel's 8 MiB cap is refused with the message the
// person reads instead of being kept in memory.
func TestGitDiffOutputLimit(t *testing.T) {
	b := &limitedBuffer{limit: 4}
	if n, err := b.Write([]byte("1234")); err != nil || n != 4 {
		t.Fatalf("limitedBuffer.Write(4 bytes) = %d, %v", n, err)
	}
	if _, err := b.Write([]byte("5")); !errors.Is(err, errGitDiffTooLarge) || !b.overflow {
		t.Fatalf("limitedBuffer.Write past the limit = %v overflow=%v, want errGitDiffTooLarge", err, b.overflow)
	}
	dir := newGitDiffRepo(t)
	writeTestFile(t, filepath.Join(dir, "big.txt"), "line\n")
	runTestGit(t, dir, "add", "big.txt")
	runTestGit(t, dir, "commit", "-q", "-m", "base")
	writeTestFile(t, filepath.Join(dir, "big.txt"), strings.Repeat("changed line\n", 500))
	if _, err := runGitLimited(dir, 512, "--no-optional-locks", "--no-pager", "diff", "--", "big.txt"); !errors.Is(err, errGitDiffTooLarge) {
		t.Fatalf("runGitLimited past its limit = %v, want errGitDiffTooLarge", err)
	}
	writeTestFile(t, filepath.Join(dir, "huge.txt"), strings.Repeat("0123456789abcdef\n", 600000))
	runTestGit(t, dir, "add", "huge.txt")
	if _, err := loadGitDiffChanges(dir, gitDiffSelection{src: srcStaged}, ""); !errors.Is(err, errGitDiffTooLarge) {
		t.Fatalf("a diff over 8 MiB = %v, want errGitDiffTooLarge", err)
	} else if msg := gitDiffErrText(err); !strings.Contains(msg, "8 MiB") {
		t.Fatalf("too-large message = %q, want it to name the 8 MiB cap", msg)
	}
}

// TestDiffLimitMatchesSnapshot checks the diff panel reads files up to the
// snapshot limit (2 MiB): a 1.5 MiB kept file is listed and readable, one
// over 2 MiB is marked too large, and the stats skip texts too big for the
// viewer's quick comparison.
func TestDiffLimitMatchesSnapshot(t *testing.T) {
	if diffMaxText != snapshot.MaxFileBytes {
		t.Fatalf("diffMaxText = %d, want snapshot.MaxFileBytes = %d", diffMaxText, snapshot.MaxFileBytes)
	}
	if diffMaxText != 2<<20 {
		t.Fatalf("diffMaxText = %d, want 2 MiB", diffMaxText)
	}
	isolateHome(t)
	root := t.TempDir()
	text := strings.Repeat("0123456789abcdef\n", 98304) // 1.5 MiB
	keptPath := filepath.Join(root, "kept.txt")
	writeTestFile(t, keptPath, text)
	hugePath := filepath.Join(root, "huge.txt")
	writeTestFile(t, hugePath, strings.Repeat("y\n", snapshot.MaxFileBytes/2+1))
	h := tools.NewHistory(tools.DefaultHistoryDir())
	if _, err := h.CaptureTurn(keptPath, "sid-limit", 1, "edit_file"); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, keptPath, text+"tail\n")
	if _, err := h.CaptureTurn(hugePath, "sid-limit", 1, "edit_file"); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, hugePath, "small now\n")

	list := loadDiffChanges("sid-limit", root)
	byName := map[string]diffChange{}
	for _, c := range list {
		byName[c.Name] = c
	}
	kept, ok := byName["kept.txt"]
	if !ok {
		t.Fatalf("the 1.5 MiB change is missing: %+v", list)
	}
	if kept.Err != "" || len(kept.Old) != len(text) || kept.New != text+"tail\n" {
		t.Fatalf("the 1.5 MiB change = err %q old %d bytes new %d bytes, want it readable", kept.Err, len(kept.Old), len(kept.New))
	}
	huge, ok := byName["huge.txt"]
	if !ok {
		t.Fatalf("the over-2 MiB change is missing: %+v", list)
	}
	if huge.Err != diffErrText(errDiffTooBig) {
		t.Fatalf("the over-2 MiB change error = %q, want the too-large notice", huge.Err)
	}
}

// TestDiffStats checks the added/deleted counts: diffTextStats counts like
// the viewer, leaves texts too large for its quick comparison uncounted,
// fillDiffStats skips changes that cannot be shown, and the summary adds
// them up.
func TestDiffStats(t *testing.T) {
	if add, del := diffTextStats("a\nb\n", "a\nc\nb\n"); add != 1 || del != 0 {
		t.Fatalf("diffTextStats(add) = +%d -%d, want +1 -0", add, del)
	}
	if add, del := diffTextStats("a\nb\n", "a\n"); add != 0 || del != 1 {
		t.Fatalf("diffTextStats(del) = +%d -%d, want +0 -1", add, del)
	}
	if add, del := diffTextStats("same\n", "same\n"); add != 0 || del != 0 {
		t.Fatalf("diffTextStats(same) = +%d -%d, want +0 -0", add, del)
	}
	if add, del := diffTextStats("", strings.Repeat("x\n", 20000)); add != 0 || del != 0 {
		t.Fatalf("diffTextStats(huge) = +%d -%d, want +0 -0 (left to the viewer)", add, del)
	}
	list := []diffChange{
		{Name: "a.txt", Old: "one\n", New: "one\ntwo\n"},
		{Name: "bin.dat", Err: "binary"},
	}
	fillDiffStats(list)
	if list[0].Add != 1 || list[0].Del != 0 {
		t.Fatalf("a.txt stats = +%d -%d, want +1 -0", list[0].Add, list[0].Del)
	}
	if list[1].Add != 0 || list[1].Del != 0 {
		t.Fatalf("an unreadable change was counted: +%d -%d", list[1].Add, list[1].Del)
	}
	if got := diffSummaryText(list); got != "2 files, +1 -0" {
		t.Fatalf("diffSummaryText = %q, want 2 files, +1 -0", got)
	}
	if got := diffSummaryText(nil); got != "0 files, +0 -0" {
		t.Fatalf("diffSummaryText(nil) = %q", got)
	}
}
