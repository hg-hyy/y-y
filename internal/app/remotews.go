// Remote workspace view: yy_ws_tree and yy_ws_git read the remote workspace
// root read-only. The tree skips sensitive files, .git internals and symlinks
// and refuses any path that resolves outside the root; the git summary only
// runs read-only commands with a timeout and answers an empty state for a
// folder that is not a repository. Nothing here writes to the workspace.
package app

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"yy/internal/remote"
)

// remoteWSTimeout bounds one workspace read so a slow disk or git call
// answers an explicit error instead of holding the phone's request open.
const remoteWSTimeout = 5 * time.Second

// wsSensitiveName reports whether a file or folder name must never appear in
// the read-only tree: .git internals, env files, private keys, credential
// stores and the folders that usually hold them.
func wsSensitiveName(name string) bool {
	low := strings.ToLower(strings.TrimSpace(name))
	if low == "" || low == "." || low == ".." {
		return true
	}
	if low == ".git" || strings.HasPrefix(low, ".env") {
		return true
	}
	switch low {
	case ".ssh", ".aws", ".gnupg", ".kube", ".docker", ".npmrc", ".pypirc", ".netrc",
		".git-credentials", ".htpasswd", "credentials", "credentials.json", "secrets.json", ".secrets":
		return true
	}
	for _, base := range []string{"id_rsa", "id_dsa", "id_ecdsa", "id_ed25519"} {
		if low == base || strings.HasPrefix(low, base+".") {
			return true
		}
	}
	for _, suf := range []string{".pem", ".key", ".p12", ".pfx", ".jks", ".keystore", ".kdbx", ".ppk", ".gpg", ".asc"} {
		if strings.HasSuffix(low, suf) {
			return true
		}
	}
	return false
}

// wsCleanRel normalizes a client-supplied path relative to the workspace
// root. Absolute paths, volume names, empty or "." components, ".." and
// sensitive names are refused without saying which part matched.
func wsCleanRel(rel string) (string, error) {
	rel = strings.TrimSpace(strings.ReplaceAll(rel, "\\", "/"))
	if rel == "" || rel == "." {
		return "", nil
	}
	if strings.HasPrefix(rel, "/") || filepath.IsAbs(rel) || filepath.VolumeName(rel) != "" ||
		strings.ContainsRune(rel, '\x00') {
		return "", errors.New("bad path")
	}
	rel = strings.TrimSuffix(rel, "/")
	if rel == "" {
		return "", errors.New("bad path")
	}
	for _, part := range strings.Split(rel, "/") {
		if part == "" || part == "." || part == ".." {
			return "", errors.New("bad path")
		}
		if wsSensitiveName(part) {
			return "", errors.New("path not found")
		}
	}
	return rel, nil
}

// wsWithin reports whether target is root or below it.
func wsWithin(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil || filepath.IsAbs(rel) {
		return false
	}
	if rel == "." {
		return true
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// wsResolvePath maps a cleaned relative path to a real folder inside root.
// The resolved path (following symlinks) must stay inside the root.
func wsResolvePath(root, rel string) (string, error) {
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", errors.New("workspace not available")
	}
	if rel == "" {
		return realRoot, nil
	}
	realTarget, err := filepath.EvalSymlinks(filepath.Join(realRoot, filepath.FromSlash(rel)))
	if err != nil {
		if os.IsNotExist(err) {
			return "", errors.New("path not found")
		}
		return "", errors.New("bad path")
	}
	if !wsWithin(realRoot, realTarget) {
		return "", errors.New("bad path")
	}
	return realTarget, nil
}

// WSTree lists the read-only file tree below path (relative to the remote
// workspace root) down to depth levels. Sensitive files, .git internals and
// symlinks never appear; the depth and entry limits truncate with a flag.
func (h *appRemoteHost) WSTree(ctx context.Context, path string, depth int) (remote.WSTreeResult, error) {
	if depth <= 0 {
		depth = 1
	}
	if depth > remote.WSTreeMaxDepth {
		depth = remote.WSTreeMaxDepth
	}
	a := h.a
	var ws string
	a.onUI(func() { ws = a.remoteWorkspaceRoot(a.cfgCopy()) })
	if ws == "" {
		return remote.WSTreeResult{}, errors.New("workspace not available")
	}
	ctx, cancel := context.WithTimeout(ctx, remoteWSTimeout)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return remote.WSTreeResult{}, wsError(err)
	}
	rel, err := wsCleanRel(path)
	if err != nil {
		return remote.WSTreeResult{}, err
	}
	target, err := wsResolvePath(ws, rel)
	if err != nil {
		return remote.WSTreeResult{}, err
	}
	info, err := os.Stat(target)
	if err != nil {
		return remote.WSTreeResult{}, errors.New("path not found")
	}
	if !info.IsDir() {
		return remote.WSTreeResult{}, errors.New("path is not a folder")
	}
	out := remote.WSTreeResult{Path: rel, Depth: depth}
	var walk func(dir, rel string, level int) error
	walk = func(dir, rel string, level int) error {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
		for _, e := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			name := e.Name()
			if wsSensitiveName(name) || e.Type()&os.ModeSymlink != 0 {
				continue
			}
			if !e.IsDir() && !e.Type().IsRegular() {
				continue
			}
			if len(out.Entries) >= remote.WSTreeMaxEntries {
				out.Truncated = true
				return nil
			}
			childRel := name
			if rel != "" {
				childRel = rel + "/" + name
			}
			out.Entries = append(out.Entries, remote.WSTreeEntry{Path: childRel, Dir: e.IsDir()})
			if e.IsDir() && level < depth {
				if err := walk(filepath.Join(dir, name), childRel, level+1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := walk(target, rel, 1); err != nil {
		return remote.WSTreeResult{}, wsError(err)
	}
	return out, nil
}

// WSGit returns the read-only git summary of the remote workspace: branch,
// dirty file count, ahead/behind and the newest commit. A folder that is not
// a git repository answers IsRepo false. Git runs with optional locks off so
// status never refreshes or writes the index.
func (h *appRemoteHost) WSGit(ctx context.Context) (remote.WSGitResult, error) {
	a := h.a
	var ws string
	a.onUI(func() { ws = a.remoteWorkspaceRoot(a.cfgCopy()) })
	if ws == "" {
		return remote.WSGitResult{}, errors.New("workspace not available")
	}
	ctx, cancel := context.WithTimeout(ctx, remoteWSTimeout)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return remote.WSGitResult{}, wsError(err)
	}
	info, err := os.Stat(ws)
	if err != nil || !info.IsDir() {
		return remote.WSGitResult{}, errors.New("workspace not available")
	}
	run := func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", ws}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0")
		out, err := cmd.Output()
		return string(out), err
	}
	if top, err := run("rev-parse", "--show-toplevel"); err != nil || strings.TrimSpace(top) == "" {
		if ctx.Err() != nil {
			return remote.WSGitResult{}, wsError(ctx.Err())
		}
		return remote.WSGitResult{IsRepo: false}, nil
	}
	status, err := run("status", "--porcelain=v2", "--branch")
	if err != nil {
		if ctx.Err() != nil {
			return remote.WSGitResult{}, wsError(ctx.Err())
		}
		return remote.WSGitResult{}, errors.New("git failed")
	}
	res := remote.WSGitResult{IsRepo: true}
	for _, line := range strings.Split(status, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, "# ") {
			res.Dirty++
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		switch fields[1] {
		case "branch.head":
			if fields[2] == "(detached)" {
				res.Detached = true
			} else {
				res.Branch = fields[2]
			}
		case "branch.upstream":
			res.Upstream = true
		case "branch.ab":
			for _, f := range fields[2:] {
				if strings.HasPrefix(f, "+") {
					res.Ahead, _ = strconv.Atoi(f[1:])
				}
				if strings.HasPrefix(f, "-") {
					res.Behind, _ = strconv.Atoi(f[1:])
				}
			}
		}
	}
	if logOut, err := run("log", "-1", "--format=%h%x00%s%x00%cI"); err == nil {
		parts := strings.Split(strings.TrimRight(logOut, "\r\n"), "\x00")
		if len(parts) >= 3 {
			res.Commit, res.Subject, res.At = parts[0], parts[1], parts[2]
		}
	}
	if ctx.Err() != nil {
		return remote.WSGitResult{}, wsError(ctx.Err())
	}
	return res, nil
}

// wsError maps a canceled or timed-out workspace read to a short message
// that never carries a desktop path.
func wsError(err error) error {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return errors.New("workspace timed out")
	case errors.Is(err, context.Canceled):
		return errors.New("workspace canceled")
	default:
		return errors.New("workspace failed")
	}
}
