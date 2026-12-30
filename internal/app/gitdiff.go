// Git diff as a read-only source for the Diff tab: the changes in the
// working folder (unstaged, staged, against HEAD, against a branch, or a
// worktree against the base it started from), read with git diff and parsed
// into the same diffChange entries the chat's own changes use.
//
// Every git call here goes through runGitReadOnly: only read-only commands
// (diff, rev-parse), an argument list never a shell string, --no-ext-diff
// and --no-textconv so a repository's own configuration cannot run a
// program, --no-optional-locks so a diff never takes the index lock, refs
// checked before use, a 60 s timeout and an 8 MiB output cap.
package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui/editor"
)

// gitDiffOutputLimit is the most git diff output read for the panel; a
// larger diff is refused rather than kept in memory.
const gitDiffOutputLimit = 8 << 20

// gitReadOnlyCommands are the git subcommands the read-only diff source may
// run. Anything else is refused before git starts.
var gitReadOnlyCommands = map[string]bool{"diff": true, "rev-parse": true}

// gitDiffSource names where the Diff tab's list comes from.
type gitDiffSource int

const (
	srcChat         gitDiffSource = iota // the chat's own changes (the zero value)
	srcUnstaged                          // git diff: the working folder against the index
	srcStaged                            // git diff --cached
	srcHead                              // git diff HEAD
	srcRef                               // git diff <ref>...HEAD
	srcWorktreeBase                      // git diff <base>...HEAD inside the chat's worktree
)

// gitDiffSelection is the Diff tab's chosen source: the chat's own changes
// when src is srcChat, otherwise a read-only git diff (ref names the branch
// of srcRef). It lives in memory only.
type gitDiffSelection struct {
	src gitDiffSource
	ref string
}

// The reasons a git source has nothing to show; the sentences the person
// reads are in gitDiffErrText.
var (
	errGitNotRepo      = errors.New("not a git repository")
	errGitUnborn       = errors.New("the repository has no commits yet")
	errGitDiffTooLarge = errors.New("the diff is larger than the panel reads")
	errGitRefNotFound  = errors.New("branch not found")
	errGitBadRef       = errors.New("invalid branch name")
	errGitNoBase       = errors.New("no base branch for this worktree")
	errGitBadSource    = errors.New("unknown diff source")
)

// gitReadOnlyVerb finds the git subcommand in args, skipping global options
// and the value of -c, and reports whether it is on the read-only list.
func gitReadOnlyVerb(args []string) (string, bool) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "-c" {
			i++
			continue
		}
		if strings.HasPrefix(a, "-") {
			continue
		}
		return a, gitReadOnlyCommands[a]
	}
	return "", false
}

// runGitReadOnly runs one read-only git command and returns its standard
// output; a command not on the read-only list is refused before git runs.
func runGitReadOnly(dir string, limit int, args ...string) (string, error) {
	verb, ok := gitReadOnlyVerb(args)
	if !ok {
		if verb == "" {
			verb = "(none)"
		}
		return "", fmt.Errorf("git %s: not a read-only git command", verb)
	}
	return runGitLimited(dir, limit, args...)
}

// limitedBuffer keeps at most limit bytes of output and reports an
// overflow instead of growing.
type limitedBuffer struct {
	buf      bytes.Buffer
	limit    int
	overflow bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.buf.Len()+len(p) > b.limit {
		b.overflow = true
		return 0, errGitDiffTooLarge
	}
	return b.buf.Write(p)
}

func (b *limitedBuffer) String() string { return b.buf.String() }

// runGitLimited runs one git command in dir like runGit, but keeps at most
// limit bytes of its standard output: a command printing more is stopped and
// reported as errGitDiffTooLarge. The timeout stays 60 s.
func runGitLimited(dir string, limit int, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	full := append([]string{"-c", "core.fsmonitor=false"}, args...)
	cmd := exec.CommandContext(ctx, "git", full...)
	cmd.Dir = dir
	out := &limitedBuffer{limit: limit}
	errOut := &limitedBuffer{limit: 64 << 10}
	cmd.Stdout = out
	cmd.Stderr = errOut
	err := cmd.Run()
	if out.overflow {
		return "", errGitDiffTooLarge
	}
	if err != nil {
		msg := strings.TrimSpace(errOut.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), msg)
	}
	return out.String(), nil
}

// isGitWorkTree reports whether dir is inside a git working tree.
// isGitWorkTree reports whether dir is inside a git work tree. It starts
// git; a test replaces it to hold the call open.
var isGitWorkTree = func(dir string) bool {
	if strings.TrimSpace(dir) == "" {
		return false
	}
	out, err := runGitReadOnly(dir, 64<<10, "--no-optional-locks", "rev-parse", "--is-inside-work-tree")
	return err == nil && strings.TrimSpace(out) == "true"
}

// gitHeadExists reports whether the repository has a commit at HEAD.
func gitHeadExists(dir string) bool {
	out, err := runGitReadOnly(dir, 64<<10, "--no-optional-locks", "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	return err == nil && strings.TrimSpace(out) != ""
}

// resolveGitDiffRef checks that ref names a commit in dir and returns it.
// The name must pass validWorktreeBase (no leading dash, no "..", no
// whitespace or revision syntax) and git must resolve it to a commit, so a
// ref like --output=file or a range never reaches git diff.
func resolveGitDiffRef(dir, ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if !validWorktreeBase(ref) {
		return "", errGitBadRef
	}
	out, err := runGitReadOnly(dir, 64<<10, "--no-optional-locks", "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	if err != nil || strings.TrimSpace(out) == "" {
		return "", fmt.Errorf("%w: %s", errGitRefNotFound, ref)
	}
	return ref, nil
}

// gitDiffArgs builds the argument list of the read-only git diff for sel;
// resolvedRef is the checked ref for srcRef and srcWorktreeBase. The options
// come before the revisions and "--" ends them, so nothing in a name can be
// read as an option or a path.
func gitDiffArgs(sel gitDiffSelection, resolvedRef string) ([]string, error) {
	args := []string{"--no-optional-locks", "--no-pager", "-c", "core.quotepath=false", "diff",
		"--no-color", "-U3", "--no-ext-diff", "--no-textconv", "--find-renames",
		"--src-prefix=a/", "--dst-prefix=b/"}
	switch sel.src {
	case srcUnstaged:
	case srcStaged:
		args = append(args, "--cached")
	case srcHead:
		args = append(args, "HEAD")
	case srcRef, srcWorktreeBase:
		args = append(args, resolvedRef+"...HEAD")
	default:
		return nil, errGitBadSource
	}
	return append(args, "--"), nil
}

// loadGitDiffChanges reads the git diff of sel in root (the chat's working
// folder: its project or its worktree) and returns it as diffChange entries.
// base is the branch a worktree chat started from, for srcWorktreeBase.
// loadGitDiffChanges is loadGitDiffChangesIn; a test replaces it to hold a
// git diff read open.
var loadGitDiffChanges = loadGitDiffChangesIn

// loadGitDiffChangesIn reads the git diff for sel in root: root is the chat's
// working folder (the worktree when it works in one, else its project's git
// root) and returns it as diffChange entries.
// base is the branch a worktree chat started from, for srcWorktreeBase.
func loadGitDiffChangesIn(root string, sel gitDiffSelection, base string) ([]diffChange, error) {
	if sel.src == srcChat {
		return nil, nil
	}
	if strings.TrimSpace(root) == "" || !isGitWorkTree(root) {
		return nil, errGitNotRepo
	}
	resolved := ""
	switch sel.src {
	case srcUnstaged, srcStaged:
	case srcHead:
		if !gitHeadExists(root) {
			return nil, errGitUnborn
		}
	case srcRef:
		if !gitHeadExists(root) {
			return nil, errGitUnborn
		}
		ref, err := resolveGitDiffRef(root, sel.ref)
		if err != nil {
			return nil, err
		}
		resolved = ref
	case srcWorktreeBase:
		if !gitHeadExists(root) {
			return nil, errGitUnborn
		}
		base = strings.TrimSpace(base)
		if base == "" || base == "HEAD" {
			return nil, errGitNoBase
		}
		ref, err := resolveGitDiffRef(root, base)
		if err != nil {
			return nil, err
		}
		resolved = ref
	default:
		return nil, errGitBadSource
	}
	args, err := gitDiffArgs(sel, resolved)
	if err != nil {
		return nil, err
	}
	out, err := runGitReadOnly(root, gitDiffOutputLimit, args...)
	if err != nil {
		if errors.Is(err, errGitDiffTooLarge) {
			return nil, errGitDiffTooLarge
		}
		return nil, err
	}
	list := parseUnifiedDiff(out)
	for i := range list {
		rel := list[i].Path
		if rel == "" || filepath.IsAbs(rel) {
			continue
		}
		abs := filepath.Join(root, filepath.FromSlash(rel))
		list[i].ID = "git:" + diffPathKey(abs)
		list[i].Path = abs
		list[i].Name = filepath.Base(abs)
	}
	return list, nil
}

// parseUnifiedDiff reads a unified diff (as git diff prints it) into
// diffChange entries, one per file in order: modified, added, deleted,
// renamed (one entry marked Renamed, D4), binary (marked as such), with
// Old and New built from the hunk lines. A pure mode change with no lines
// changed is skipped. Line endings are compared as LF, as the chat's
// changes are.
func parseUnifiedDiff(text string) []diffChange {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	files, _ := editor.ParsePatch(text)
	var out []diffChange
	for _, f := range files {
		c, ok := diffChangeFromPatch(f)
		if ok {
			out = append(out, c)
		}
	}
	return out
}

// diffChangeFromPatch turns one parsed file patch into a diffChange.
func diffChangeFromPatch(f editor.FilePatch) (diffChange, bool) {
	oldName, newName := f.OldName, f.NewName
	if oldName == "" && newName == "" {
		return diffChange{}, false
	}
	action := "Updated"
	switch {
	case oldName == "":
		action = "Created"
	case newName == "":
		action = "Deleted"
	case oldName != newName:
		action = "Renamed"
	}
	// A pure mode change (same name, no hunks, not binary) has nothing to
	// compare and is left out.
	if len(f.Hunks) == 0 && !f.Binary && oldName == newName {
		return diffChange{}, false
	}
	name := newName
	if name == "" {
		name = oldName
	}
	var oldB, newB strings.Builder
	add, del := 0, 0
	for _, h := range f.Hunks {
		for i, ln := range h.Lines {
			if ln == "" {
				continue
			}
			// "\ No newline at end of file" is about the line before it.
			noNL := i+1 < len(h.Lines) && strings.HasPrefix(h.Lines[i+1], "\\")
			switch ln[0] {
			case ' ':
				writeHunkLine(&oldB, ln[1:], noNL)
				writeHunkLine(&newB, ln[1:], noNL)
			case '-':
				writeHunkLine(&oldB, ln[1:], noNL)
				del++
			case '+':
				writeHunkLine(&newB, ln[1:], noNL)
				add++
			}
		}
	}
	c := diffChange{
		ID:     "git:" + filepath.ToSlash(name),
		Path:   filepath.ToSlash(name),
		Name:   filepath.Base(filepath.FromSlash(name)),
		Action: action,
		Old:    strings.ReplaceAll(oldB.String(), "\r\n", "\n"),
		New:    strings.ReplaceAll(newB.String(), "\r\n", "\n"),
		Add:    add,
		Del:    del,
	}
	if f.Binary {
		c.Err = diffErrText(errDiffBinary)
	}
	return c, true
}

// writeHunkLine writes one line of a hunk's side, with its line feed unless
// the diff marks it as having none.
func writeHunkLine(b *strings.Builder, line string, noNewline bool) {
	b.WriteString(line)
	if !noNewline {
		b.WriteByte('\n')
	}
}

// gitDiffErrText says in the interface's language why a git source has
// nothing to show.
func gitDiffErrText(err error) string {
	switch {
	case errors.Is(err, errGitNotRepo):
		return tr("This project is not a git repository, so only this chat's changes can be shown.", "当前项目不是 git 仓库，只能查看本次聊天的改动。")
	case errors.Is(err, errGitUnborn):
		return tr("This repository has no commits yet.", "仓库还没有提交。")
	case errors.Is(err, errGitDiffTooLarge):
		return tr("The diff is too large to show here (over 8 MiB).", "改动太大，无法在此显示（超过 8 MiB）。")
	case errors.Is(err, errGitRefNotFound):
		return tr("Branch not found in this repository: ", "仓库中找不到该分支：") + strings.TrimPrefix(err.Error(), errGitRefNotFound.Error()+": ")
	case errors.Is(err, errGitBadRef):
		return tr("That branch name is not valid.", "分支名无效。")
	case errors.Is(err, errGitNoBase):
		return tr("Could not tell which branch this worktree started from.", "无法确定该工作树从哪个分支创建。")
	case errors.Is(err, errGitBadSource):
		return tr("This diff source is not available.", "该改动来源不可用。")
	}
	return tr("Could not read the git changes: ", "无法读取 git 改动：") + err.Error()
}
