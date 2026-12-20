// Path rules: what a file operation may do to a path, per read, write and
// delete. The sandbox Mode still decides the workspace boundary; the rules
// add the per-path layer above it: yy's own data, SSH keys, cloud credentials,
// browser cookies, the startup folder, system folders, git hooks and .env
// files, plus the development caches that are always safe to touch.
//
// The layers are checked in a fixed order and the first match wins:
//
//  1. Floor  - built in, checked first, never overridden by a user rule.
//  2. User   - ~/.yy/sandbox_rules.json, an ordered list the person controls.
//  3. Preset - development caches and the workspace folder.
//  4. Default - reads are allowed, writes and deletes ask.
//
// A path is judged both as written and as the filesystem really resolves it,
// and the stricter rule hit wins, so a link or junction into ~/.ssh is caught.
// The rules cover the file tools and the undo/restore paths; bash, ssh and
// MCP still run outside them until an OS sandbox is available.
package sandbox

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

// Op is what an operation does to a path.
type Op uint8

const (
	OpRead Op = iota
	OpWrite
	OpDelete
)

// String is the rule file's name of the operation.
func (o Op) String() string {
	switch o {
	case OpWrite:
		return "write"
	case OpDelete:
		return "delete"
	}
	return "read"
}

func parseOp(s string) (Op, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "read":
		return OpRead, true
	case "write":
		return OpWrite, true
	case "delete":
		return OpDelete, true
	}
	return OpRead, false
}

// Verdict is what the rules say about one path operation.
type Verdict uint8

const (
	// Allow runs the operation without asking.
	Allow Verdict = iota
	// Ask needs the person's yes; the approval layer shows the dialog.
	Ask
	// Deny refuses the operation without asking.
	Deny
)

// String is the rule file's name of the verdict.
func (v Verdict) String() string {
	switch v {
	case Ask:
		return "ask"
	case Deny:
		return "deny"
	}
	return "allow"
}

func parseVerdict(s string) (Verdict, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "allow":
		return Allow, true
	case "ask":
		return Ask, true
	case "deny":
		return Deny, true
	}
	return Allow, false
}

// Rule is one row of the rules table: a path pattern, one operation and its
// verdict. Patterns accept %VARS%, ~, * and **; matching ignores case on
// Windows.
type Rule struct {
	ID      string
	Path    string
	Op      Op
	Verdict Verdict
	Source  string
	Note    string
}

// Decision is the verdict on one path operation, with the rule that decided.
type Decision struct {
	Verdict Verdict
	RuleID  string
	Source  string
	Path    string
	Reason  string
}

// RuleDenied is returned when a rule refuses an operation.
type RuleDenied struct {
	Decision Decision
}

func (e *RuleDenied) Error() string {
	reason := e.Decision.Reason
	if reason == "" {
		reason = "blocked by the sandbox rules"
	}
	return fmt.Sprintf("blocked by sandbox rule %s: %s (%s)", e.Decision.RuleID, reason, e.Decision.Path)
}

type compiledRule struct {
	Rule
	segs []string
}

// Ruleset is the path rules for one workspace folder.
type Ruleset struct {
	root   string
	floor  []compiledRule
	user   []compiledRule
	preset []compiledRule
}

// NewRuleset builds the rules for a workspace folder. Root may be empty, in
// which case relative paths are judged as written.
func NewRuleset(root string) *Ruleset {
	root = canonicalRoot(root)
	return &Ruleset{
		root:   root,
		floor:  compileRules(floorRules(root), root),
		user:   compileRules(loadUserRules(), root),
		preset: compileRules(presetRules(root), root),
	}
}

// canonicalRoot resolves the workspace folder to the long spelling the
// filesystem reports, so a root given as an 8.3 short path still matches the
// resolved paths the rule check compares against.
func canonicalRoot(root string) string {
	root = strings.TrimSpace(root)
	if root == "" {
		return ""
	}
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	root = filepath.Clean(root)
	if real, err := resolveReal(root); err == nil {
		root = real
	}
	return root
}

// Decide answers what the rules say about one operation on path. It judges
// the path as written and the path the filesystem really touches; when both
// hit a rule the stricter verdict wins, and when only one hits a rule that
// rule decides because falling through to the default is not a rule hit.
func (r *Ruleset) Decide(op Op, p string) Decision {
	if r == nil || strings.TrimSpace(p) == "" {
		return Decision{Verdict: Allow, RuleID: "empty", Source: "default"}
	}
	abs := p
	if !filepath.IsAbs(abs) && r.root != "" {
		abs = filepath.Join(r.root, abs)
	}
	abs = filepath.Clean(abs)
	d := r.match(op, abs)
	if real, err := resolveReal(abs); err == nil && normalizePath(real) != normalizePath(abs) {
		d2 := r.match(op, real)
		switch {
		case d.Source == "default" && d2.Source != "default":
			d = d2
		case d.Source != "default" && d2.Source == "default":
			// The written path hit a rule while the path the filesystem
			// really touches fell through to the default. A write or delete
			// through a link that leaves what the rule allowed must not
			// inherit that allow: the default (ask) decides instead.
			if d.Verdict == Allow && op != OpRead {
				d = d2
			}
		case stricter(d2.Verdict, d.Verdict):
			d = d2
		}
	}
	d.Path = abs
	return d
}

// DecideForMode applies the mode's relaxation to a rules decision. In
// DangerFullAccess and Off an Ask from the default or preset layer becomes
// Allow; a floor rule always holds, and a user rule's Ask stays an Ask (the
// person wrote it to tighten the path). In WorkspaceWrite an unmatched write
// or delete is refused rather than asked, because the workspace boundary
// would refuse it anyway.
func (r *Ruleset) DecideForMode(mode Mode, op Op, p string) Decision {
	d := r.Decide(op, p)
	if d.Verdict == Ask && d.Source != "floor" && d.Source != "user" && mode != WorkspaceWrite {
		d.Verdict = Allow
		d.Reason = ""
	}
	if d.Verdict == Ask && d.Source == "default" && mode == WorkspaceWrite {
		d.Verdict = Deny
		d.Reason = "the path is outside the workspace and no rule allows this " + op.String()
	}
	return d
}

// FloorReadDenied reports whether the built-in floor rules refuse reading p:
// private keys, credential folders, browser data, yy's own data folder and
// other denied locations, or a read the floor would only allow after asking.
// It is used by instruction file @path imports, which have no approval dialog.
func FloorReadDenied(p string) bool {
	abs := p
	if a, err := filepath.Abs(p); err == nil {
		abs = a
	}
	abs = filepath.Clean(abs)
	floor := compileRules(floorRules(""), "")
	match := func(path string) Decision {
		segs := splitSegments(normalizePath(path))
		for _, cr := range floor {
			if cr.Op == OpRead && matchSegments(cr.segs, segs) {
				return Decision{Verdict: cr.Verdict, RuleID: cr.ID, Source: cr.Source, Reason: cr.Note}
			}
		}
		return Decision{Verdict: Allow, RuleID: "default-read", Source: "default"}
	}
	d := match(abs)
	if real, err := resolveReal(abs); err == nil && normalizePath(real) != normalizePath(abs) {
		d2 := match(real)
		if d.Source == "default" && d2.Source != "default" {
			d = d2
		} else if d.Source != "default" && d2.Source != "default" && stricter(d2.Verdict, d.Verdict) {
			d = d2
		}
	}
	return d.Verdict != Allow
}

// match checks the three layers in order and then the default.
func (r *Ruleset) match(op Op, abs string) Decision {
	segs := splitSegments(normalizePath(abs))
	for _, layer := range [][]compiledRule{r.floor, r.user, r.preset} {
		for _, cr := range layer {
			if cr.Op == op && matchSegments(cr.segs, segs) {
				return Decision{Verdict: cr.Verdict, RuleID: cr.ID, Source: cr.Source, Reason: cr.Note}
			}
		}
	}
	if op == OpRead {
		return Decision{Verdict: Allow, RuleID: "default-read", Source: "default"}
	}
	return Decision{
		Verdict: Ask,
		RuleID:  "default-" + op.String(),
		Source:  "default",
		Reason:  "no rule allows this " + op.String(),
	}
}

func stricter(a, b Verdict) bool {
	return rank(a) > rank(b)
}

func rank(v Verdict) int {
	switch v {
	case Deny:
		return 2
	case Ask:
		return 1
	}
	return 0
}

// compileRules expands and compiles patterns; a rule whose variable cannot be
// resolved is dropped rather than treated as matching nothing or everything.
func compileRules(in []Rule, root string) []compiledRule {
	out := make([]compiledRule, 0, len(in))
	for _, r := range in {
		expanded, ok := expandPattern(r.Path)
		if !ok {
			continue
		}
		expanded = canonicalPattern(expanded, root)
		norm := normalizePath(expanded)
		if norm == "" || norm == "." {
			continue
		}
		out = append(out, compiledRule{Rule: r, segs: splitSegments(norm)})
	}
	return out
}

// canonicalPattern resolves the literal part of a pattern to its real
// spelling, so a pattern built from an 8.3 short path (a temp folder, say)
// still matches the long path the filesystem reports, and the other way
// around. The wildcard tail is left alone.
func canonicalPattern(p, root string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if !filepath.IsAbs(p) && root != "" {
		p = filepath.Join(root, p)
	}
	prefix, rest := literalPrefix(p)
	if prefix == "" || (len(prefix) == 2 && prefix[1] == ':') {
		return p
	}
	real, err := resolveReal(prefix)
	if err != nil {
		return p
	}
	return filepath.ToSlash(real) + rest
}

// literalPrefix splits a pattern before its first wildcard segment. The
// prefix has no trailing separator; the rest keeps the one it starts with.
func literalPrefix(p string) (prefix, rest string) {
	idx := strings.IndexAny(p, "*?")
	if idx < 0 {
		return p, ""
	}
	j := idx
	for j > 0 && p[j-1] != '/' && p[j-1] != '\\' {
		j--
	}
	if j == 0 {
		return "", p
	}
	prefix = strings.TrimRight(p[:j], `/\`)
	if prefix == "" {
		return "", p
	}
	return prefix, p[j-1:]
}

// expandPattern expands ~ and %VAR% in a rule pattern. It reports false when a
// variable is not set, so the rule is left out.
func expandPattern(p string) (string, bool) {
	p = strings.TrimSpace(p)
	if p == "" {
		return "", false
	}
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return "", false
		}
		p = home + p[1:]
	}
	if strings.Contains(p, "%") {
		var b strings.Builder
		for i := 0; i < len(p); {
			if p[i] != '%' {
				b.WriteByte(p[i])
				i++
				continue
			}
			j := strings.IndexByte(p[i+1:], '%')
			if j <= 0 {
				b.WriteByte(p[i])
				i++
				continue
			}
			name := p[i+1 : i+1+j]
			v, ok := os.LookupEnv(name)
			if !ok || v == "" {
				return "", false
			}
			b.WriteString(v)
			i += j + 2
		}
		p = b.String()
	}
	return p, true
}

// normalizePath makes a path or pattern comparable: forward slashes, no
// \\?\ prefix, clean segments, and lower case on Windows where paths ignore
// case.
func normalizePath(p string) string {
	p = strings.TrimSpace(p)
	for _, pre := range []string{`\\?\`, `\\.\`, `//?/`, `//./`} {
		if strings.HasPrefix(p, pre) {
			p = p[len(pre):]
			break
		}
	}
	p = strings.ReplaceAll(p, `\`, "/")
	p = path.Clean(p)
	if runtime.GOOS == "windows" {
		p = strings.ToLower(p)
	}
	return p
}

func splitSegments(norm string) []string {
	norm = strings.TrimPrefix(norm, "/")
	if norm == "" {
		return nil
	}
	return strings.Split(norm, "/")
}

// matchSegments matches path segments against pattern segments. "**" matches
// zero or more segments; within one segment path.Match handles "*" and "?".
func matchSegments(pat, name []string) bool {
	for len(pat) > 0 {
		if pat[0] == "**" {
			for i := 0; i <= len(name); i++ {
				if matchSegments(pat[1:], name[i:]) {
					return true
				}
			}
			return false
		}
		if len(name) == 0 {
			return false
		}
		ok, err := path.Match(pat[0], name[0])
		if err != nil || !ok {
			return false
		}
		pat = pat[1:]
		name = name[1:]
	}
	return len(name) == 0
}

// WorkspaceInfo is the workspace a run belongs to, carried in the context so
// the approval layer can apply the path rules.
type WorkspaceInfo struct {
	Root string
	Mode Mode
	// Project is the project folder of the chat, "" when the chat has no
	// project. A chat working in a git worktree has Root in the worktree and
	// Project at the project folder; approval uses it to tell a project
	// memory write from a global one.
	Project string
}

type workspaceKey struct{}

// WithWorkspace returns ctx carrying the workspace folder and sandbox mode of
// the run.
func WithWorkspace(ctx context.Context, root string, mode Mode) context.Context {
	return context.WithValue(ctx, workspaceKey{}, WorkspaceInfo{Root: root, Mode: mode})
}

// WithProject returns ctx carrying the workspace of the run with its project
// folder set. It does nothing when the context carries no workspace.
func WithProject(ctx context.Context, project string) context.Context {
	ws, ok := WorkspaceFrom(ctx)
	if !ok {
		return ctx
	}
	ws.Project = project
	return context.WithValue(ctx, workspaceKey{}, ws)
}

// WorkspaceFrom returns the workspace the run belongs to, when it was put in
// the context.
func WorkspaceFrom(ctx context.Context) (WorkspaceInfo, bool) {
	if ctx == nil {
		return WorkspaceInfo{}, false
	}
	ws, ok := ctx.Value(workspaceKey{}).(WorkspaceInfo)
	return ws, ok
}
