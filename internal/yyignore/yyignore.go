// Package yyignore reads a workspace's .yyignore file: extra paths left out
// of turn snapshots, the read-only file search and the @ mention list.
//
// The file sits at the workspace root and follows the part of .gitignore
// that is easy to predict: one pattern per line, blank lines and lines
// starting with # skipped, a trailing / matching folders only, a leading /
// or a slash inside the pattern anchoring it to the workspace root, and a
// pattern without a slash matching a file or folder of that name at any
// depth. * and ? stay inside one path segment; a segment of ** matches any
// number of folders. A later !pattern re-includes what an earlier pattern
// left out (re-include a folder before a file inside it).
//
// Ignoring only affects read-only traversal: snapshots and undo leave the
// paths alone, rg and @ mentions do not list them. It never widens what a
// tool may read, write or run: a path named directly can still be read,
// written or run, and the red lines and approval rules do not change.
package yyignore

import (
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Name is the file read at the workspace root.
const Name = ".yyignore"

// MaxBytes is the largest .yyignore read. A bigger file is ignored whole,
// so a truncated pattern can never hide a folder by accident.
const MaxBytes = 64 << 10

// Rules are the patterns of one .yyignore file, in file order. A nil or
// empty Rules ignores nothing.
type Rules struct {
	rules []rule
}

// rule is one pattern line.
type rule struct {
	negate   bool
	dirOnly  bool
	anchored bool
	segs     []string
}

// File reports the .yyignore path of a workspace when it is a regular file
// of at most MaxBytes, the file Load and the search tool both read.
func File(root string) (string, bool) {
	if strings.TrimSpace(root) == "" {
		return "", false
	}
	file := filepath.Join(root, Name)
	info, err := os.Stat(file)
	if err != nil || !info.Mode().IsRegular() || info.Size() > MaxBytes {
		return "", false
	}
	return file, true
}

// Load reads root/.yyignore. A missing, unreadable, oversized or empty file
// gives nil, which ignores nothing.
func Load(root string) *Rules {
	file, ok := File(root)
	if !ok {
		return nil
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	return Parse(string(data))
}

// Parse reads the patterns of a .yyignore file's text. It returns nil when
// no line holds a pattern.
func Parse(text string) *Rules {
	var r Rules
	text = strings.TrimPrefix(text, "\ufeff")
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		ru := rule{}
		if strings.HasPrefix(line, "!") {
			ru.negate = true
			line = line[1:]
		}
		if strings.HasSuffix(line, "/") {
			ru.dirOnly = true
			line = strings.TrimSuffix(line, "/")
		}
		if strings.HasPrefix(line, "/") {
			ru.anchored = true
			line = strings.TrimPrefix(line, "/")
		}
		if line == "" {
			continue
		}
		if strings.Contains(line, "/") {
			ru.anchored = true
		}
		ru.segs = strings.Split(line, "/")
		r.rules = append(r.rules, ru)
	}
	if len(r.rules) == 0 {
		return nil
	}
	return &r
}

// Empty reports whether the rules ignore nothing.
func (r *Rules) Empty() bool { return r == nil || len(r.rules) == 0 }

// Ignored reports whether rel, a workspace-relative path with forward
// slashes, is left out of read-only traversal; isDir says whether rel
// itself names a folder. The last matching pattern wins, so a later
// !pattern can bring a path back.
func (r *Rules) Ignored(rel string, isDir bool) bool {
	if r.Empty() {
		return false
	}
	rel = strings.Trim(filepath.ToSlash(rel), "/")
	if rel == "" || rel == "." {
		return false
	}
	parts := strings.Split(rel, "/")
	ignored := false
	for _, ru := range r.rules {
		if ru.matches(parts, isDir) {
			ignored = !ru.negate
		}
	}
	return ignored
}

// matches reports whether the rule matches rel or one of its parent
// folders; every parent of rel is a folder.
func (ru rule) matches(parts []string, isDir bool) bool {
	for i := 1; i <= len(parts); i++ {
		last := i == len(parts)
		if last && !isDir && ru.dirOnly {
			continue
		}
		prefix := parts[:i]
		if ru.anchored {
			if matchSegs(ru.segs, prefix) {
				return true
			}
			continue
		}
		if matchSegs(ru.segs, prefix[len(prefix)-1:]) {
			return true
		}
	}
	return false
}

// matchSegs matches pattern segments against path segments, a whole **
// segment taking zero or more of them.
func matchSegs(pat, segs []string) bool {
	if len(pat) == 0 {
		return len(segs) == 0
	}
	if pat[0] == "**" {
		if matchSegs(pat[1:], segs) {
			return true
		}
		if len(segs) == 0 {
			return false
		}
		return matchSegs(pat, segs[1:])
	}
	if len(segs) == 0 {
		return false
	}
	if ok, err := path.Match(pat[0], segs[0]); err != nil || !ok {
		return false
	}
	return matchSegs(pat[1:], segs[1:])
}
