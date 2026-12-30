// Thinking, step details and file links: the parts of a reply that open on
// demand — the model's reasoning, what each tool call was given and
// answered, and the file an edit changed, which opens in the panel beside
// the chat.
package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// stepDetail is what a step shows when opened: the call's arguments and
// answer, and for a file call the file it changed with its line counts.
type stepDetail struct {
	Args, Result   string
	File           string
	Added, Removed int
	HasFile        bool
	// OldText and NewText are the text before and after a file call, kept
	// for the inline diff under the step (capped at inlineDiffMaxBytes).
	OldText, NewText string
	// rawArgs is the call's arguments as they came; Args is only indented
	// from it when the details are opened, so a step restored from a
	// transcript does not pretty-print every call's arguments up front.
	rawArgs string
	// pending is the file change of a call rebuilt from a transcript,
	// worked out the first time a row or card reads it: the hidden turns of
	// a long chat keep their file calls' texts unread until they show.
	pending *pendingFileChange
}

// pendingFileChange is a file call's change not worked out yet. Its result
// is shared by every copy of the stepDetail, so the arguments are read once.
type pendingFileChange struct {
	once             sync.Once
	root, name, args string
	file             string
	added, removed   int
	oldText, newText string
	ok               bool
}

func (p *pendingFileChange) load() {
	p.file, p.added, p.removed, p.oldText, p.newText, p.ok = fileStepChange(p.root, p.name, p.args)
	if p.ok {
		p.oldText, p.newText = capDiffText(p.oldText), capDiffText(p.newText)
	}
}

// resolve fills a rebuilt step's file fields the first time they are read;
// a detail built from a live call already carries them.
func (d stepDetail) resolve() stepDetail {
	if d.pending == nil {
		return d
	}
	p := d.pending
	p.once.Do(p.load)
	d.File, d.Added, d.Removed, d.HasFile = p.file, p.added, p.removed, p.ok
	d.OldText, d.NewText = p.oldText, p.newText
	return d
}

// args returns the step's arguments indented for reading, working it out
// from rawArgs the first time they are asked for.
func (d stepDetail) args() string {
	if d.Args != "" {
		return d.Args
	}
	if d.rawArgs != "" {
		return prettyArgs(d.rawArgs)
	}
	return ""
}

const (
	// detailMaxRunes caps one argument or result block in the chat.
	detailMaxRunes = 6000
	// thinkMaxHeight is how tall an opened reasoning block grows before it
	// scrolls inside itself.
	thinkMaxHeight = 280
)

// fgStepAdd is the colour of the added-lines count on an edit step.
var fgStepAdd = s.LightDark(s.Hex("#1A7F37"), s.Hex("#3FB950"))

// stepRoot is the folder a file call's relative path resolves in: the chat's
// worktree or project, or the default workspace.
func (a *app) stepRoot(t *turn) string {
	if t == nil {
		return ""
	}
	if c := a.conversationOf(t); c != nil {
		return a.chatRoot(c)
	}
	return ""
}

// callDetail builds a step's detail from a call's name and arguments, with
// the answer when it is already known. The file change is read now, for a
// call that is on screen as it streams.
func callDetail(root, name, args, result string) stepDetail {
	d := stepDetail{rawArgs: args, Result: result}
	if file, added, removed, oldText, newText, ok := fileStepChange(root, name, args); ok {
		d.File, d.Added, d.Removed, d.HasFile = file, added, removed, true
		d.OldText, d.NewText = capDiffText(oldText), capDiffText(newText)
	}
	return d
}

// callDetailLazy is callDetail for a call rebuilt from a transcript: its
// file change waits until a row or card reads it.
func callDetailLazy(root, name, args, result string) stepDetail {
	d := stepDetail{rawArgs: args, Result: result}
	if name == "write_file" || name == "edit_file" {
		d.pending = &pendingFileChange{root: root, name: name, args: args}
	}
	return d
}

// prettyArgs indents a call's JSON arguments for reading; arguments that are
// not JSON show as they are, cut to the detail limit.
func prettyArgs(args string) string {
	args = strings.TrimSpace(args)
	if args == "" {
		return ""
	}
	var out bytes.Buffer
	if err := json.Indent(&out, []byte(args), "", "  "); err == nil {
		return clipDetail(out.String(), detailMaxRunes)
	}
	return clipDetail(args, detailMaxRunes)
}

// clipDetail cuts text to max runes and says how much was left out.
func clipDetail(text string, max int) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if utf8.RuneCountInString(text) <= max {
		return text
	}
	r := []rune(text)
	return string(r[:max]) + fmt.Sprintf(tr("\n… (%d more characters)", "\n…（还有 %d 个字符）"), len(r)-max)
}

// fileStepChange reads the file a write_file or edit_file call names, how
// many lines it added and removed, and the text before and after. Only the
// arguments are needed, so the count is there as soon as the call streams.
func fileStepChange(root, name, args string) (file string, added, removed int, oldText, newText string, ok bool) {
	switch name {
	case "write_file":
		f := jsonStringFields(args, "path", "content")
		path, content := f[0], f[1]
		if strings.TrimSpace(path) == "" {
			return "", 0, 0, "", "", false
		}
		return stepFilePath(root, path), countLines(content), 0, "", content, true
	case "edit_file":
		f := jsonStringFields(args, "path", "old_text", "new_text")
		path, oldText, newText := f[0], f[1], f[2]
		if strings.TrimSpace(path) == "" {
			return "", 0, 0, "", "", false
		}
		added, removed = lineDelta(oldText, newText)
		return stepFilePath(root, path), added, removed, oldText, newText, true
	}
	return "", 0, 0, "", "", false
}

// capDiffText keeps a file call's text for the inline diff under the step,
// cut to inlineDiffMaxBytes with its tail dropped.
func capDiffText(text string) string {
	if len(text) <= inlineDiffMaxBytes {
		return text
	}
	cut := inlineDiffMaxBytes
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut]
}

// stepFilePath resolves a call's path under the chat's root.
func stepFilePath(root, path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	if !filepath.IsAbs(path) && root != "" {
		path = filepath.Join(root, path)
	}
	return filepath.Clean(path)
}

// splitLines splits text into lines with CRLF folded to LF and a trailing
// newline ignored.
func splitLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.TrimRight(text, "\n")
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

// countLines is how many lines a block of text has.
func countLines(text string) int { return len(splitLines(text)) }

// lineDelta counts the lines an edit added and removed. Small edits use a
// line LCS so a changed line counts once as one added and one removed; a
// huge replacement falls back to counting the lines left after the common
// prefix and suffix.
func lineDelta(oldText, newText string) (added, removed int) {
	oldLines, newLines := splitLines(oldText), splitLines(newText)
	if len(oldLines) == 0 {
		return len(newLines), 0
	}
	if len(newLines) == 0 {
		return 0, len(oldLines)
	}
	if len(oldLines)*len(newLines) <= 250000 {
		keep := lcsLines(oldLines, newLines)
		return len(newLines) - keep, len(oldLines) - keep
	}
	pre := 0
	for pre < len(oldLines) && pre < len(newLines) && oldLines[pre] == newLines[pre] {
		pre++
	}
	suf := 0
	for suf < len(oldLines)-pre && suf < len(newLines)-pre &&
		oldLines[len(oldLines)-1-suf] == newLines[len(newLines)-1-suf] {
		suf++
	}
	return len(newLines) - pre - suf, len(oldLines) - pre - suf
}

// lcsLines is the number of lines two texts share in order, by the usual
// longest-common-subsequence table with two rolling rows.
func lcsLines(a, b []string) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for _, x := range a {
		for j, y := range b {
			switch {
			case x == y:
				cur[j+1] = prev[j] + 1
			case prev[j+1] >= cur[j]:
				cur[j+1] = prev[j+1]
			default:
				cur[j+1] = cur[j]
			}
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

// addStep adds a step to the turn, running. A call that already has a step
// keeps it: the same call can be reported by both the stream and the guard.
func (a *app) addStep(t *turn, callID, lead, strong, tail string) {
	if callID != "" {
		for _, st := range t.steps.Peek() {
			if st.callID == callID {
				return
			}
		}
	}
	st := &step{
		id:      a.nextID(),
		callID:  callID,
		lead:    lead,
		strong:  strong,
		tail:    tail,
		started: time.Now(),
		done:    ui.NewSignal(false),
		note:    ui.NewSignal(""),
		open:    ui.NewSignal(false),
		detail:  ui.NewSignal(stepDetail{}),
	}
	t.steps.Update(func(ss []*step) []*step { return append(ss, st) })
	if callID != "" {
		if note, ok := t.approvalNotes[callID]; ok {
			st.note.Set(note)
			delete(t.approvalNotes, callID)
		}
	}
	a.pinToEndFor(t)
}

// setStepNote puts a line under a step, as the answer ask_user was given.
func (a *app) setStepNote(t *turn, callID, note string) {
	for _, st := range t.steps.Peek() {
		if st.callID == callID {
			st.note.Set(note)
			a.pinToEndFor(t)
			return
		}
	}
}

// noteApproval puts an approval receipt under the call's step. The dialog is
// answered before the framework streams the call's step, so a receipt that
// arrives first is kept on the turn until addStep adds the step.
func (a *app) noteApproval(t *turn, callID, note string) {
	if callID == "" {
		return
	}
	for _, st := range t.steps.Peek() {
		if st.callID == callID {
			st.note.Set(note)
			a.pinToEndFor(t)
			return
		}
	}
	if t.approvalNotes == nil {
		t.approvalNotes = map[string]string{}
	}
	t.approvalNotes[callID] = note
}

// endStep finishes the step of a call.
func (a *app) endStep(t *turn, callID string) {
	for _, st := range t.steps.Peek() {
		if st.callID == callID && !st.done.Peek() {
			st.doneAt = time.Now()
			st.done.Set(true)
		}
	}
}

// setStepCall records the tool name and arguments of a streamed call, so
// the step can show them and link to the file it changes.
func (a *app) setStepCall(t *turn, callID, name, args string) {
	if t == nil || callID == "" {
		return
	}
	root := a.stepRoot(t)
	for _, st := range t.steps.Peek() {
		if st.callID != callID {
			continue
		}
		st.tool = name
		if st.detail == nil {
			st.detail = ui.NewSignal(stepDetail{})
		}
		st.detail.Set(callDetail(root, name, args, st.detail.Peek().Result))
		return
	}
}

// setStepResult records what a call answered, for the step's detail block.
func (a *app) setStepResult(t *turn, callID, result string) {
	if t == nil || callID == "" {
		return
	}
	for _, st := range t.steps.Peek() {
		if st.callID != callID {
			continue
		}
		if st.detail == nil {
			st.detail = ui.NewSignal(stepDetail{})
		}
		st.detail.Update(func(d stepDetail) stepDetail {
			d.Result = result
			return d
		})
		return
	}
}

// setStepThink puts the model's reasoning of a turn into its thinking fold.
func (a *app) setStepThink(t *turn, full string) {
	if t == nil || t.think == nil {
		return
	}
	t.think.Set(full)
	a.pinToEndFor(t)
}

// resetStepThink clears the reasoning of a turn whose answer starts over.
func (a *app) resetStepThink(t *turn) {
	if t == nil || t.think == nil {
		return
	}
	t.think.Set("")
}

// openStepFile shows the change a file step made in the panel's Changes tab,
// or opens the file itself when the chat kept no change for it. The Diff
// refresh runs in the background, and the fallback existence check runs in
// a goroutine so the click never waits on the disk.
func (a *app) openStepFile(file string) {
	if file == "" {
		return
	}
	c := a.cur
	a.refreshDiffThen(func() {
		if a.cur != c {
			return
		}
		if a.selectDiffForFile(file) {
			return
		}
		go func() {
			_, err := os.Stat(file)
			a.post(func() {
				if a.cur != c {
					return
				}
				if err == nil {
					a.openFile(file)
					a.panel.Set(true)
					return
				}
				if a.c != nil {
					a.c.Toast(tr("Could not find ", "找不到 ") + file)
				}
			})
		}()
	})
}

// selectDiffForFile points the Changes tab at the newest change of file and
// opens the panel; it reports whether a change matched.
func (a *app) selectDiffForFile(file string) bool {
	for _, c := range a.diffChanges.Peek() {
		if sameFilePath(c.Path, file) {
			a.diffSel.Set(c.ID)
			a.panel.Set(true)
			a.panelTab.Set(tabDiff)
			return true
		}
	}
	return false
}

// sameFilePath reports whether two cleaned paths name one file; Windows
// paths compare without case.
func sameFilePath(x, y string) bool {
	x, y = filepath.Clean(x), filepath.Clean(y)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(x, y)
	}
	return x == y
}
