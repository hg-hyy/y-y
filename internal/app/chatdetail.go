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
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/audit"
	"yy/internal/tools"
	"yy/internal/ui/kit"
)

// stepDetail is what a step shows when opened: the call's arguments and
// answer, and for a file call the file it changed with its line counts.
type stepDetail struct {
	Args, Result   string
	File           string
	Added, Removed int
	HasFile        bool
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
// the answer when it is already known.
func callDetail(root, name, args, result string) stepDetail {
	d := stepDetail{Args: prettyArgs(args), Result: result}
	if file, added, removed, ok := fileStepChange(root, name, args); ok {
		d.File, d.Added, d.Removed, d.HasFile = file, added, removed, true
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

// fileStepChange reads the file a write_file or edit_file call names and how
// many lines it added and removed. Only the arguments are needed, so the
// count is there as soon as the call streams.
func fileStepChange(root, name, args string) (file string, added, removed int, ok bool) {
	switch name {
	case "write_file":
		var in tools.WriteInput
		if json.Unmarshal([]byte(args), &in) != nil || strings.TrimSpace(in.Path) == "" {
			return "", 0, 0, false
		}
		return stepFilePath(root, in.Path), countLines(in.Content), 0, true
	case "edit_file":
		var in tools.EditInput
		if json.Unmarshal([]byte(args), &in) != nil || strings.TrimSpace(in.Path) == "" {
			return "", 0, 0, false
		}
		added, removed = lineDelta(in.OldText, in.NewText)
		return stepFilePath(root, in.Path), added, removed, true
	}
	return "", 0, 0, false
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
	a.ids++
	st := &step{
		id:      a.ids,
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

// thinkingBlock is the fold above a reply's steps: closed it reads "Thinking"
// and shows only the title, open it shows the model's reasoning text.
func (a *app) thinkingBlock(t *turn) {
	if t == nil || t.think == nil || t.thinkOpen == nil {
		return
	}
	ui.Show(func() bool { return strings.TrimSpace(t.think.Get()) != "" }, func() {
		fold := ui.CollapsibleBase(t.thinkOpen)
		fold.Trigger.Label(tr("Thinking", "深度思考")).
			Style(s.Align(s.Center), s.Gap(6), s.Cursor(s.CursorPointer), s.Padding(2, 0), s.Radius(6),
				s.Hover(s.Background(bgField))).
			Children(func() {
				ui.Icon(func() *ui.SVG {
					if t.thinkOpen.Get() {
						return kit.ChevronDownIcon
					}
					return kit.ChevronRightIcon
				}).Style(s.FontSize(11), s.TextColor(fgMuted))
				ui.Text(func() string {
					if !t.done.Get() && strings.TrimSpace(t.text.Peek()) == "" {
						return tr("Thinking…", "深度思考中…")
					}
					return tr("Thinking", "深度思考")
				}).Style(s.FontSize(12), s.TextColor(fgMuted))
			})
		fold.Panel(func(panel ui.Element) {
			panel.Style(s.Width(s.Fill), s.MaxWidth(560), s.Padding(9, 11), s.Radius(10),
				s.Background(bgField), s.BorderWidth(1), s.BorderColor(fgLine))
			ui.ScrollView().Style(s.MaxHeight(thinkMaxHeight)).Children(func() {
				ui.Text(func() string { return strings.TrimSpace(t.think.Get()) }).
					Style(s.FontSize(12), s.TextColor(fgMuted))
			})
		})
	}, nil)
}

// stepRow is one line of the trace: a mark, what was done, and how long it
// took. A step with a note shows it on a second line, aligned with the text.
// Pressing the line opens the file of a write or edit call in the panel, or
// opens the call's details for any other tool; the chevron opens the details
// of a file call too.
func (a *app) stepRow(st *step) {
	label := strings.TrimSpace(st.lead + st.strong + st.tail)
	reveal := ui.NewSignal(false)
	ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(9), s.Align(s.Center)).Children(func() {
			ui.Box().Style(s.Width(15), s.Height(15), s.Radius(8), s.Align(s.Center), s.Justify(s.Center),
				s.Background(func() s.Color {
					if st.done.Get() {
						return bgFieldHover
					}
					return s.Transparent
				})).Children(func() {
				ui.Show(func() bool { return st.done.Get() },
					func() { ui.Icon(kit.CheckIcon).Style(s.FontSize(10), s.TextColor(fgMuted)) },
					func() { ui.Spinner().Style(s.FontSize(11), s.TextColor(fgMuted)) })
			})
			ui.ButtonBase().Label(label).Tooltip(func() string {
				if st.detail != nil && st.detail.Peek().HasFile {
					return tr("Open ", "在右侧查看 ") + st.detail.Peek().File
				}
				return tr("Show the call's arguments and result", "展开调用参数与结果")
			}).OnClick(func() { a.stepClicked(st) }).
				Style(s.Grow(1), s.MinWidth(0), s.Height(24), s.Align(s.Center), s.Justify(s.Start), s.Gap(7),
					s.Cursor(s.CursorPointer), s.Radius(6), s.Hover(s.Background(bgField))).
				Children(func() {
					ui.Spans(func() []ui.Span {
						return maskedParts([]textPart{
							{st.lead, s.TextColor(fgMuted)},
							{st.strong, s.Of(s.TextColor(fgText), s.FontWeight(s.Semibold))},
							{st.tail, s.TextColor(fgMuted)},
						}, reveal.Get())
					}).Style(s.FontSize(13), s.MaxLines(1), s.Shrink(1))
					ui.Show(func() bool { return audit.HasSecret(label) }, func() { a.secretEye(reveal) }, nil)
					ui.Show(func() bool { return st.detail != nil && st.detail.Peek().HasFile }, func() {
						d := st.detail.Get()
						ui.Text(fmt.Sprintf("+%d", d.Added)).Style(s.FontSize(11.5), s.TextColor(fgStepAdd), s.MaxLines(1))
						ui.Text(fmt.Sprintf("-%d", d.Removed)).Style(s.FontSize(11.5), s.TextColor(fgDanger), s.MaxLines(1))
					}, nil)
				})
			ui.Show(func() bool { return st.open != nil && st.detail != nil }, func() {
				ui.ButtonBase().Label(tr("Step details", "步骤详情")).
					Tooltip(tr("Show the call's arguments and result", "查看调用参数与结果")).
					OnClick(func() { st.open.Set(!st.open.Peek()) }).
					Style(s.Width(22), s.Height(22), s.Radius(6), s.Align(s.Center), s.Justify(s.Center),
						s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover))).
					Children(func() {
						ui.Icon(func() *ui.SVG {
							if st.open.Get() {
								return kit.ChevronDownIcon
							}
							return kit.ChevronRightIcon
						}).Style(s.FontSize(10), s.TextColor(fgFaint))
					})
			}, nil)
			ui.Text(func() string { return st.duration(a.now.Get()) }).
				Style(s.FontSize(11.5), s.TextColor(fgFaint))
		})
		ui.Show(func() bool { return st.note != nil && st.note.Get() != "" }, func() {
			ui.Text(func() string { return audit.MaskSecrets(st.note.Get(), false) }).
				Style(s.FontSize(12), s.TextColor(fgMuted), s.PaddingLeft(24), s.MaxLines(3))
		})
		a.stepDetails(st)
	})
}

// stepClicked handles a press on a step's line: a file call opens its change
// in the panel, any other call opens or closes its details.
func (a *app) stepClicked(st *step) {
	if st.detail != nil {
		if d := st.detail.Peek(); d.HasFile && d.File != "" {
			a.openStepFile(d.File)
			return
		}
	}
	if st.open != nil {
		st.open.Set(!st.open.Peek())
	}
}

// stepDetails is a step's opened block: its arguments and its result.
func (a *app) stepDetails(st *step) {
	if st.open == nil || st.detail == nil {
		return
	}
	ui.Show(func() bool { return st.open.Get() }, func() {
		ui.DynamicOn(func() stepDetail { return st.detail.Get() }, func(d stepDetail) {
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(560), s.Padding(8, 10), s.Radius(10),
				s.Background(bgField), s.Gap(6), s.PaddingLeft(24)).Children(func() {
				if d.Args != "" {
					ui.Text(tr("Arguments", "参数")).Style(s.FontSize(10.5), s.TextColor(fgFaint))
					ui.Text(clipDetail(d.Args, detailMaxRunes)).
						Style(s.Font("monospace"), s.FontSize(11), s.TextColor(fgMuted))
				}
				if d.Result != "" {
					ui.Text(tr("Result", "结果")).Style(s.FontSize(10.5), s.TextColor(fgFaint))
					ui.ScrollView().Style(s.MaxHeight(240)).Children(func() {
						ui.Text(clipDetail(d.Result, detailMaxRunes)).
							Style(s.Font("monospace"), s.FontSize(11), s.TextColor(fgMuted))
					})
				}
				if d.Args == "" && d.Result == "" {
					ui.Text(tr("Waiting for the call's details…", "等待调用详情…")).
						Style(s.FontSize(11.5), s.TextColor(fgFaint))
				}
			})
		})
	}, nil)
}

// openStepFile shows the change a file step made in the panel's Changes tab,
// or opens the file itself when the chat kept no change for it.
func (a *app) openStepFile(file string) {
	if file == "" {
		return
	}
	a.refreshDiff()
	if a.selectDiffForFile(file) {
		return
	}
	if _, err := os.Stat(file); err == nil {
		a.openFile(file)
		a.panel.Set(true)
		return
	}
	if a.c != nil {
		a.c.Toast(tr("Could not find ", "找不到 ") + file)
	}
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
