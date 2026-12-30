package remoteclient

import (
	"context"
	"encoding/json"
	"strings"
)

// WSTreeEntry is one file or folder of the read-only workspace tree. Path is
// relative to the workspace root with forward slashes.
type WSTreeEntry struct {
	Path string
	Dir  bool
}

// WSTreeResult is what WSTree returns: the entries below the requested
// folder, the depth walked, the relative folder path and whether the depth or
// entry limit cut the tree.
type WSTreeResult struct {
	Path      string
	Entries   []WSTreeEntry
	Depth     int
	Truncated bool
}

// WSGitResult is what WSGit returns: the read-only git summary of the remote
// workspace. IsRepo is false when the workspace is not a git repository.
type WSGitResult struct {
	IsRepo   bool
	Branch   string
	Dirty    int
	Ahead    int
	Behind   int
	Commit   string
	Subject  string
	At       string
	Detached bool
	Upstream bool
}

// WSTree lists the read-only file tree of the remote workspace below path
// (relative to the root; empty for the root) down to depth levels. An older
// desktop that does not offer yy_ws_tree answers an error and the caller
// keeps its read-only note.
func (c *Client) WSTree(ctx context.Context, path string, depth int) (WSTreeResult, error) {
	args := map[string]any{}
	if path != "" {
		args["path"] = path
	}
	if depth > 0 {
		args["depth"] = depth
	}
	text, err := c.Call(ctx, "yy_ws_tree", args)
	if err != nil {
		return WSTreeResult{}, err
	}
	return ParseWSTree(text), nil
}

// WSGit reads the read-only git summary of the remote workspace.
func (c *Client) WSGit(ctx context.Context) (WSGitResult, error) {
	text, err := c.Call(ctx, "yy_ws_git", map[string]any{})
	if err != nil {
		return WSGitResult{}, err
	}
	return ParseWSGit(text), nil
}

// ParseWSTree reads yy_ws_tree's JSON answer. A malformed or empty answer
// yields the empty result; entries without a safe relative path are dropped.
func ParseWSTree(text string) WSTreeResult {
	text = strings.TrimSpace(text)
	if text == "" {
		return WSTreeResult{}
	}
	var raw struct {
		Path    string `json:"path"`
		Depth   int    `json:"depth"`
		Entries []struct {
			Path string `json:"path"`
			Dir  bool   `json:"dir"`
		} `json:"entries"`
		Truncated bool `json:"truncated"`
	}
	if err := json.Unmarshal([]byte(text), &raw); err != nil {
		return WSTreeResult{}
	}
	out := WSTreeResult{Path: raw.Path, Depth: raw.Depth, Truncated: raw.Truncated}
	if out.Depth < 0 {
		out.Depth = 0
	}
	for _, e := range raw.Entries {
		if !safeRelPath(e.Path) {
			continue
		}
		out.Entries = append(out.Entries, WSTreeEntry{Path: e.Path, Dir: e.Dir})
	}
	return out
}

// ParseWSGit reads yy_ws_git's JSON answer. A malformed or empty answer
// yields the not-a-repository empty state.
func ParseWSGit(text string) WSGitResult {
	text = strings.TrimSpace(text)
	if text == "" {
		return WSGitResult{}
	}
	var raw struct {
		IsRepo   bool   `json:"is_repo"`
		Branch   string `json:"branch"`
		Dirty    int    `json:"dirty"`
		Ahead    int    `json:"ahead"`
		Behind   int    `json:"behind"`
		Commit   string `json:"commit"`
		Subject  string `json:"subject"`
		At       string `json:"at"`
		Detached bool   `json:"detached"`
		Upstream bool   `json:"upstream"`
	}
	if err := json.Unmarshal([]byte(text), &raw); err != nil {
		return WSGitResult{}
	}
	clamp := func(n int) int {
		if n < 0 {
			return 0
		}
		return n
	}
	return WSGitResult{
		IsRepo:   raw.IsRepo,
		Branch:   raw.Branch,
		Dirty:    clamp(raw.Dirty),
		Ahead:    clamp(raw.Ahead),
		Behind:   clamp(raw.Behind),
		Commit:   raw.Commit,
		Subject:  raw.Subject,
		At:       raw.At,
		Detached: raw.Detached,
		Upstream: raw.Upstream,
	}
}

// safeRelPath reports whether p is a clean relative slash path that stays
// inside the workspace root: no leading slash, backslash, drive letter or
// ".." segment.
func safeRelPath(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") || strings.ContainsAny(p, "\\\x00") {
		return false
	}
	if len(p) >= 2 && p[1] == ':' {
		return false
	}
	for _, part := range strings.Split(p, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}
