package app

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"yy/internal/shown"
	"yy/internal/ui/kit"
	"yy/internal/yyignore"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// atRefState is the @ file menu's state: the selected row, and the file list
// of the folder it was read from, kept while the folder stays the same so a
// keystroke does not walk it again.
type atRefState struct {
	sel   *ui.Signal[int]
	root  string
	files []string
	// ignore stamps the folder's .yyignore the list was read with, so a
	// changed ignore file reads the folder again.
	ignore string
}

// atMaxFiles caps the file list of the @ menu, and atMaxRefs how many
// mentions one message may expand.
const (
	atMaxFiles = 100
	atMaxRefs  = 10
)

// atRoot is the folder @ references are read from: the chat's project or
// worktree, or the default workspace.
func (a *app) atRoot() string {
	return a.chatDir(a.cur)
}

// atFiles lists the files of the root, relative with forward slashes. Hidden
// folders, node_modules and vendor are skipped, as are names with spaces,
// which a mention cannot spell. The list is cached for the folder it came
// from.
func (a *app) atFiles() []string {
	root := a.atRoot()
	if root == "" {
		return nil
	}
	if a.atRef == nil {
		a.atRef = &atRefState{sel: ui.NewSignal(0)}
	}
	stamp := ""
	if file, ok := yyignore.File(root); ok {
		if info, err := os.Stat(file); err == nil {
			stamp = fmt.Sprintf("%d:%d", info.ModTime().UnixNano(), info.Size())
		}
	}
	if a.atRef.root == root && a.atRef.ignore == stamp && a.atRef.files != nil {
		return a.atRef.files
	}
	rules := yyignore.Load(root)
	var out []string
	visited := 0
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if path == root {
			return nil
		}
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil {
			return nil
		}
		slash := filepath.ToSlash(rel)
		name := d.Name()
		if d.IsDir() {
			if strings.HasPrefix(name, ".") || name == "node_modules" || name == "vendor" || name == "__pycache__" || rules.Ignored(slash, true) {
				return filepath.SkipDir
			}
			return nil
		}
		visited++
		if visited > 5000 || len(out) >= 2000 {
			return filepath.SkipAll
		}
		if strings.ContainsAny(name, " \t") || rules.Ignored(slash, false) {
			return nil
		}
		out = append(out, slash)
		return nil
	})
	sort.Strings(out)
	a.atRef.root = root
	a.atRef.ignore = stamp
	a.atRef.files = out
	return out
}

// atItem is one row of the @ menu: a file's path relative to the root.
type atItem struct {
	Path string
}

// atQuery is the @ word the draft ends with, or "" when it does not end in
// one. The key carries the @ so a bare @ (an empty query) still differs from
// no mention at all and opens the menu.
func (a *app) atQuery() string {
	d := a.draft.Get()
	i := strings.LastIndexByte(d, '@')
	if i < 0 {
		return ""
	}
	if i > 0 {
		prev := d[i-1]
		if prev != ' ' && prev != '\t' && prev != '\n' {
			return ""
		}
	}
	rest := d[i+1:]
	if strings.ContainsAny(rest, " \t\n") {
		return ""
	}
	return "@" + rest
}

// atMatchesFor lists the files the query matches: names starting with it
// first, then paths containing it, in path order within each group.
func (a *app) atMatchesFor(key string) []atItem {
	if key == "" {
		return nil
	}
	q := strings.ToLower(strings.TrimPrefix(key, "@"))
	type scored struct {
		path  string
		score int
	}
	var hits []scored
	for _, rel := range a.atFiles() {
		lower := strings.ToLower(rel)
		base := lower
		if i := strings.LastIndexByte(lower, '/'); i >= 0 {
			base = lower[i+1:]
		}
		score := -1
		switch {
		case q == "" || strings.HasPrefix(base, q) || strings.HasPrefix(lower, q):
			score = 0
		case strings.Contains(base, q) || strings.Contains(lower, q):
			score = 1
		}
		if score >= 0 {
			hits = append(hits, scored{rel, score})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score < hits[j].score
		}
		return hits[i].path < hits[j].path
	})
	if len(hits) > atMaxFiles {
		hits = hits[:atMaxFiles]
	}
	out := make([]atItem, len(hits))
	for i, h := range hits {
		out[i] = atItem{Path: h.path}
	}
	return out
}

// atMatches are the files the draft's @ word matches.
func (a *app) atMatches() []atItem {
	return a.atMatchesFor(a.atQuery())
}

// atIndex is the row the @ menu selects, kept within the matches.
func (a *app) atIndex(n int) int {
	if n <= 0 || a.atRef == nil {
		return 0
	}
	i := a.atRef.sel.Get()
	if i < 0 || i >= n {
		return 0
	}
	return i
}

// moveAtSel moves the @ menu's selection by delta, wrapping around it.
func (a *app) moveAtSel(delta int) bool {
	items := a.atMatches()
	if len(items) == 0 {
		return false
	}
	i := (a.atIndex(len(items)) + delta + len(items)) % len(items)
	a.atRef.sel.Set(i)
	return true
}

// fillAt replaces the @ word with a mention of rel and a trailing space, with
// the caret after it so the message goes on from there.
func (a *app) fillAt(rel string) {
	d := a.draft.Peek()
	i := strings.LastIndexByte(d, '@')
	if i < 0 {
		return
	}
	text := "@" + rel + " "
	start := len([]rune(d[:i]))
	end := len([]rune(d))
	if a.atRef != nil {
		a.atRef.sel.Set(0)
	}
	if a.field != nil {
		a.field.Focus()
		a.field.ReplaceText(start, end, text)
		n := start + len([]rune(text))
		a.field.SetTextSelection(n, n)
		return
	}
	a.draft.Set(d[:i] + text)
}

// completeAt fills the composer with the file the @ menu selects. A draft
// that already names the file exactly is left for Enter to send.
func (a *app) completeAt() bool {
	items := a.atMatches()
	if len(items) == 0 {
		return false
	}
	it := items[a.atIndex(len(items))]
	if strings.TrimSpace(a.draft.Peek()) == "@"+it.Path {
		return false
	}
	a.fillAt(it.Path)
	return true
}

// atMenu lists the files the @ word matches. Clicking one puts its mention in
// the composer; the list scrolls inside its own clipped box and keeps the
// selected row in view as Up and Down move.
func (a *app) atMenu(key string) {
	if key == "" {
		return
	}
	items := a.atMatchesFor(key)
	if len(items) == 0 {
		return
	}
	refs := make([]ui.Element, len(items))
	ui.Column().Style(s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder),
		s.Radius(14), s.Padding(6)).Children(func() {
		ui.Text(tr("Files in this folder", "此文件夹中的文件")).
			Style(s.FontSize(11), s.TextColor(fgFaint), s.Padding(4, 10, 2, 10))
		ui.ScrollView().Style(s.MaxHeight(208)).Children(func() {
			ui.Column().Style(s.Gap(2)).Children(func() {
				for i, it := range items {
					item, idx := it, i
					ui.ButtonBase().Label("@"+item.Path).OnClick(func() {
						a.fillAt(item.Path)
					}).Ref(&refs[idx]).Style(s.Padding(6, 10), s.Radius(9), s.Cursor(s.CursorPointer),
						s.Background(func() s.Color {
							if idx == a.atIndex(len(items)) {
								return bgFieldHover
							}
							return s.Transparent
						}),
						s.Hover(s.Background(bgFieldHover))).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Icon(kit.FileIcon).Style(s.FontSize(12), s.TextColor(fgMuted), s.Shrink(0))
							ui.Text(item.Path).Style(s.FontSize(13), s.Font("monospace"), s.TextColor(fgText),
								s.NoWrap(true), s.MaxLines(1), s.Shrink(1), s.Grow(1))
						})
					})
				}
			})
		})
	})
	ui.Watch(func() int { return a.atIndex(len(items)) }, func(sel, _ int) {
		if sel >= 0 && sel < len(refs) {
			refs[sel].ScrollIntoView(ui.ScrollIntoViewOptions{})
		}
	})
}

// handoverAskFirst is appended to the expanded message when the person sends
// only the handover document, with no instruction of their own: yy asks what
// to do next instead of letting the model start the document's Next Move on
// its own.
const handoverAskFirst = "\n\n" + shown.NotePrefix + "The person sent only the handover document, with no instruction yet. Do not start work, edit files or run commands. Briefly say what the document covers and ask the person which next step they want."

// handoverOnlyMention reports whether text mentions handover.md and nothing
// else: the person has not said what to do with it yet.
func handoverOnlyMention(text string) bool {
	saw := false
	for _, tok := range strings.Fields(text) {
		if strings.EqualFold(tok, "@"+handoverName) {
			saw = true
			continue
		}
		return false
	}
	return saw
}

// expandAtRefs appends the contents of the files a message mentions with
// @relative/path, as fenced blocks after the message. A mention that names
// no file in the folder, or a binary or huge file, is left as typed. A
// message that is only the handover mention gets yy's note asking the model
// to ask the person for the next step before doing any work.
func (a *app) expandAtRefs(text string) string {
	root := a.atRoot()
	if root == "" {
		return text
	}
	seen := map[string]bool{}
	var blocks []string
	for _, tok := range strings.Fields(text) {
		if !strings.HasPrefix(tok, "@") || len(tok) < 2 {
			continue
		}
		rel := strings.TrimPrefix(tok, "@")
		if strings.HasPrefix(rel, "/") || strings.Contains(rel, "..") {
			continue
		}
		rel = filepath.ToSlash(filepath.Clean(rel))
		if seen[rel] {
			continue
		}
		full := filepath.Join(root, filepath.FromSlash(rel))
		if r, err := filepath.Rel(root, full); err != nil || strings.HasPrefix(r, "..") {
			continue
		}
		info, err := os.Stat(full)
		if err != nil || info.IsDir() {
			continue
		}
		data, err := os.ReadFile(full)
		if err != nil {
			continue
		}
		if len(data) > 48<<10 {
			data = data[:48<<10]
		}
		if bytes.IndexByte(data, 0) >= 0 {
			continue
		}
		seen[rel] = true
		if len(seen) > atMaxRefs {
			break
		}
		ext := strings.TrimPrefix(filepath.Ext(full), ".")
		blocks = append(blocks, fmt.Sprintf("File `%s`:\n```%s\n%s\n```",
			rel, ext, strings.TrimRight(string(data), "\n")))
	}
	if len(blocks) == 0 {
		return text
	}
	out := text + "\n\n" + strings.Join(blocks, "\n\n")
	if handoverOnlyMention(text) {
		out += handoverAskFirst
	}
	return out
}
