// The inline diff under a file call in the chat: the lines a write_file or
// edit_file changed, with line numbers and syntax colour, folded to at most
// 20 lines and 360 px; a press on a line quotes it into the composer.
package app

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/syntax"

	"yy/internal/ui/kit"
)

const (
	// inlineDiffMaxLines is how many lines the inline diff shows before it
	// points at the panel for the rest.
	inlineDiffMaxLines = 20
	// inlineDiffMaxBytes caps the old and new text kept on a step.
	inlineDiffMaxBytes = 64 << 10
	// inlineDiffMaxHeight is how tall the inline diff grows before it
	// scrolls inside itself.
	inlineDiffMaxHeight = 360
	// inlineDiffContext is how many unchanged lines around a change the
	// inline diff keeps.
	inlineDiffContext = 2
)

var (
	bgDiffAdd = s.LightDark(s.Hex("#E6FFEC"), s.Hex("#12261E"))
	bgDiffDel = s.LightDark(s.Hex("#FFEBE9"), s.Hex("#3A1518"))

	inlineTokenColors = map[syntax.TokenKind]s.Color{
		syntax.TokenKeyword:  s.LightDark(s.Hex("#CF222E"), s.Hex("#FF7B72")),
		syntax.TokenType:     s.LightDark(s.Hex("#8250DF"), s.Hex("#D2A8FF")),
		syntax.TokenFunction: s.LightDark(s.Hex("#8250DF"), s.Hex("#D2A8FF")),
		syntax.TokenString:   s.LightDark(s.Hex("#0A3069"), s.Hex("#A5D6FF")),
		syntax.TokenRegexp:   s.LightDark(s.Hex("#0A3069"), s.Hex("#A5D6FF")),
		syntax.TokenEscape:   s.LightDark(s.Hex("#0550AE"), s.Hex("#79C0FF")),
		syntax.TokenNumber:   s.LightDark(s.Hex("#0550AE"), s.Hex("#79C0FF")),
		syntax.TokenConstant: s.LightDark(s.Hex("#0550AE"), s.Hex("#79C0FF")),
		syntax.TokenComment:  fgFaint,
		syntax.TokenMeta:     s.LightDark(s.Hex("#8250DF"), s.Hex("#D2A8FF")),
		syntax.TokenTag:      s.LightDark(s.Hex("#116329"), s.Hex("#7EE787")),
		syntax.TokenInserted: fgStepAdd,
		syntax.TokenDeleted:  fgDanger,
	}
)

// diffLineKind is what one line of an inline diff is.
type diffLineKind uint8

const (
	diffSame diffLineKind = iota
	diffAdded
	diffRemoved
)

// inlineDiffLine is one line of the inline diff: its kind, the line number
// in the old file (removed lines), the new file (added and unchanged lines)
// and its text.
type inlineDiffLine struct {
	Kind         diffLineKind
	OldNo, NewNo int
	Text         string
}

// inlineDiffLines diffs oldText and newText by lines, keeps the changed
// lines with inlineDiffContext lines around them, and returns at most max
// lines with how many kept lines were left out.
func inlineDiffLines(oldText, newText string, max int) ([]inlineDiffLine, int) {
	all := diffAllLines(splitLines(oldText), splitLines(newText))
	keep := make([]bool, len(all))
	changed := false
	for i, ln := range all {
		if ln.Kind == diffSame {
			continue
		}
		changed = true
		for j := i - inlineDiffContext; j <= i+inlineDiffContext; j++ {
			if j >= 0 && j < len(all) {
				keep[j] = true
			}
		}
	}
	if !changed {
		return nil, 0
	}
	var out []inlineDiffLine
	for i, ln := range all {
		if keep[i] {
			out = append(out, ln)
		}
	}
	if max > 0 && len(out) > max {
		return out[:max], len(out) - max
	}
	return out, 0
}

// diffAllLines is the full line diff of old and new: an LCS walk for
// ordinary edits, or the common prefix and suffix with the middle replaced
// when the two sides are too big for the table.
func diffAllLines(oldLines, newLines []string) []inlineDiffLine {
	if len(oldLines) == 0 {
		out := make([]inlineDiffLine, len(newLines))
		for i, t := range newLines {
			out[i] = inlineDiffLine{Kind: diffAdded, NewNo: i + 1, Text: t}
		}
		return out
	}
	if len(newLines) == 0 {
		out := make([]inlineDiffLine, len(oldLines))
		for i, t := range oldLines {
			out[i] = inlineDiffLine{Kind: diffRemoved, OldNo: i + 1, Text: t}
		}
		return out
	}
	if len(oldLines)*len(newLines) <= 250000 {
		return lcsDiffLines(oldLines, newLines)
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
	var out []inlineDiffLine
	for i := 0; i < pre; i++ {
		out = append(out, inlineDiffLine{Kind: diffSame, OldNo: i + 1, NewNo: i + 1, Text: oldLines[i]})
	}
	for i := pre; i < len(oldLines)-suf; i++ {
		out = append(out, inlineDiffLine{Kind: diffRemoved, OldNo: i + 1, Text: oldLines[i]})
	}
	for i := pre; i < len(newLines)-suf; i++ {
		out = append(out, inlineDiffLine{Kind: diffAdded, NewNo: i + 1, Text: newLines[i]})
	}
	for i := len(oldLines) - suf; i < len(oldLines); i++ {
		out = append(out, inlineDiffLine{Kind: diffSame, OldNo: i + 1, NewNo: len(newLines) - suf + (i - (len(oldLines) - suf)) + 1, Text: oldLines[i]})
	}
	return out
}

// lcsDiffLines walks the LCS table from the end, emitting removed lines
// before added ones where a block changed.
func lcsDiffLines(oldLines, newLines []string) []inlineDiffLine {
	n, m := len(oldLines), len(newLines)
	tbl := make([]int32, (n+1)*(m+1))
	at := func(i, j int) int32 { return tbl[i*(m+1)+j] }
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if oldLines[i] == newLines[j] {
				tbl[i*(m+1)+j] = at(i+1, j+1) + 1
			} else if at(i+1, j) >= at(i, j+1) {
				tbl[i*(m+1)+j] = at(i+1, j)
			} else {
				tbl[i*(m+1)+j] = at(i, j+1)
			}
		}
	}
	var out []inlineDiffLine
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case oldLines[i] == newLines[j]:
			out = append(out, inlineDiffLine{Kind: diffSame, OldNo: i + 1, NewNo: j + 1, Text: oldLines[i]})
			i++
			j++
		case at(i+1, j) >= at(i, j+1):
			out = append(out, inlineDiffLine{Kind: diffRemoved, OldNo: i + 1, Text: oldLines[i]})
			i++
		default:
			out = append(out, inlineDiffLine{Kind: diffAdded, NewNo: j + 1, Text: newLines[j]})
			j++
		}
	}
	for ; i < n; i++ {
		out = append(out, inlineDiffLine{Kind: diffRemoved, OldNo: i + 1, Text: oldLines[i]})
	}
	for ; j < m; j++ {
		out = append(out, inlineDiffLine{Kind: diffAdded, NewNo: j + 1, Text: newLines[j]})
	}
	return out
}

// stepDiffFold is whether a file call's inline diff is folded away; it
// starts open.
func (a *app) stepDiffFold(st *step) *ui.Signal[bool] {
	if st.diffOpen == nil {
		st.diffOpen = ui.NewSignal(false)
	}
	return st.diffOpen
}

// stepInlineDiff shows under a file call the lines it changed: a header
// with the file's name and counts that folds the diff away, then at most
// inlineDiffMaxLines lines in a block at most inlineDiffMaxHeight tall.
func (a *app) stepInlineDiff(st *step) {
	if st == nil || st.detail == nil {
		return
	}
	ui.Show(func() bool {
		d := st.detail.Peek().resolve()
		return d.HasFile && d.File != "" && (d.OldText != "" || d.NewText != "")
	}, func() {
		fold := a.stepDiffFold(st)
		ui.DynamicOn(func() stepDetail { return st.detail.Get().resolve() }, func(d stepDetail) {
			a.inlineDiffBlock(d, fold)
		})
	}, nil)
}

// inlineDiffBlock is the inline diff itself, under its header row.
func (a *app) inlineDiffBlock(d stepDetail, fold *ui.Signal[bool]) {
	lines, more := inlineDiffLines(d.OldText, d.NewText, inlineDiffMaxLines)
	if len(lines) == 0 {
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(4), s.PaddingLeft(streamMarkCol+streamRowGap)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Padding(2, 8), s.Radius(7),
			s.Background(bgField)).Children(func() {
			ui.Icon(kit.DiffIcon).Style(s.FontSize(11), s.TextColor(fgMuted))
			ui.Text(filepath.Base(d.File)).Style(s.FontSize(11.5), s.TextColor(fgText),
				s.Grow(1), s.MinWidth(0), s.MaxLines(1), s.Ellipsis("…"))
			ui.Text(fmt.Sprintf("+%d", d.Added)).Style(s.FontSize(11), s.TextColor(fgStepAdd), s.NoShrink(true))
			ui.Text(fmt.Sprintf("-%d", d.Removed)).Style(s.FontSize(11), s.TextColor(fgDanger), s.NoShrink(true))
			diffFoldButton(fold)
		})
		ui.Show(func() bool { return !fold.Get() }, func() {
			ui.Column().Style(s.Width(s.Fill), s.Radius(10), s.BorderWidth(1), s.BorderColor(fgLine),
				s.Background(bgField), s.Overflow(s.Clip)).Children(func() {
				ui.ScrollView().Style(s.MaxHeight(inlineDiffMaxHeight)).Children(func() {
					ui.Column().Style(s.Width(s.Fill)).Children(func() {
						for _, ln := range lines {
							a.inlineDiffRow(d.File, ln)
						}
					})
				})
				if more > 0 {
					ui.ButtonBase().Label(tr("More changed lines in the panel", "在面板中查看更多改动行")).
						Tooltip(tr("Open this file's change in the panel", "在面板中打开这个文件的改动")).
						OnClick(func() { a.openStepFile(d.File) }).
						Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Padding(3, 8), s.Radius(0),
							s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover))).
						Children(func() {
							ui.Text(fmt.Sprintf(tr("… %d more lines (open in panel)", "… 还有 %d 行（在面板中查看）"), more)).
								Style(s.FontSize(11), s.TextColor(fgAccent), s.Grow(1), s.MaxLines(1))
						})
				}
			})
		}, nil)
	})
}

// diffFoldButton is the header's fold control: "Hide diff" while the inline
// diff is open, "Show diff" when it is folded away.
func diffFoldButton(folded *ui.Signal[bool]) {
	ui.Show(func() bool { return folded.Get() }, func() {
		ui.ButtonBase().Label(tr("Show diff", "展开改动")).
			Tooltip(tr("Show this diff", "展开这次改动的对比")).
			OnClick(func() { folded.Set(!folded.Peek()) }).
			Style(s.Align(s.Center), s.Gap(2), s.Padding(1, 5), s.Radius(6),
				s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover))).
			Children(func() {
				ui.Icon(kit.ChevronRightIcon).Style(s.FontSize(9), s.TextColor(fgMuted))
				ui.Text(tr("Show diff", "展开改动")).Style(s.FontSize(10.5), s.TextColor(fgMuted))
			})
	}, func() {
		ui.ButtonBase().Label(tr("Hide diff", "收起改动")).
			Tooltip(tr("Hide this diff", "收起这次改动的对比")).
			OnClick(func() { folded.Set(!folded.Peek()) }).
			Style(s.Align(s.Center), s.Gap(2), s.Padding(1, 5), s.Radius(6),
				s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover))).
			Children(func() {
				ui.Text(tr("Hide diff", "收起改动")).Style(s.FontSize(10.5), s.TextColor(fgMuted))
				ui.Icon(kit.ChevronDownIcon).Style(s.FontSize(9), s.TextColor(fgMuted))
			})
	})
}

// inlineDiffRow is one line of the inline diff: its number, its sign, and
// its text in syntax colour; a press quotes the line in the composer.
func (a *app) inlineDiffRow(path string, ln inlineDiffLine) {
	no := ln.NewNo
	if ln.Kind == diffRemoved {
		no = ln.OldNo
	}
	sign, signColor, bg := " ", fgFaint, s.Transparent
	switch ln.Kind {
	case diffAdded:
		sign, signColor, bg = "+", fgStepAdd, bgDiffAdd
	case diffRemoved:
		sign, signColor, bg = "-", fgDanger, bgDiffDel
	}
	num := ""
	if no > 0 {
		num = fmt.Sprintf("%4d", no)
	}
	spans := syntaxSpans(path, ln.Text)
	ui.ButtonBase().Label(tr("Quote line ", "引用该行 ")+strconv.Itoa(no)).
		Tooltip(tr("Quote this line in the composer", "在输入框引用这一行")).
		OnClick(func() { a.quoteDiffLine(path, no, ln.Text) }).
		Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Padding(1, 8), s.Background(bg),
			s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover))).Children(func() {
		ui.Text(num).Style(s.Font("monospace"), s.FontSize(10.5), s.TextColor(fgFaint), s.NoShrink(true))
		ui.Text(sign).Style(s.Font("monospace"), s.FontSize(11), s.TextColor(signColor), s.NoShrink(true))
		ui.Spans(func() []ui.Span { return spans }).Style(s.Font("monospace"), s.FontSize(11.5),
			s.Grow(1), s.MinWidth(0))
	})
}

// syntaxSpans colours one line of code for the language of its file; a file
// with no language, or an empty line, keeps the plain text colour.
func syntaxSpans(path, line string) []ui.Span {
	plain := s.Of(s.Font("monospace"), s.FontSize(11.5), s.TextColor(fgText))
	if line == "" {
		return []ui.Span{{Text: " ", Style: plain}}
	}
	lang := editor.LanguageFor(filepath.Base(path))
	if lang == nil || lang.Tokenizer == nil {
		return []ui.Span{{Text: line, Style: plain}}
	}
	toks, _ := lang.Tokenizer.Tokenize(line, 0, nil)
	out := make([]ui.Span, 0, len(toks)+1)
	prev := 0
	for _, tk := range toks {
		end := tk.End
		if end > len(line) {
			end = len(line)
		}
		if end <= prev {
			continue
		}
		for end < len(line) && !utf8.RuneStart(line[end]) {
			end++
		}
		col, ok := inlineTokenColors[tk.Kind]
		if !ok {
			col = fgText
		}
		out = append(out, ui.Span{Text: line[prev:end],
			Style: s.Of(plain, s.TextColor(col))})
		prev = end
	}
	if prev < len(line) {
		out = append(out, ui.Span{Text: line[prev:], Style: plain})
	}
	if len(out) == 0 {
		return []ui.Span{{Text: line, Style: plain}}
	}
	return out
}

// quoteDiffLine puts a Markdown quote of one diff line in the composer, on
// its own line under whatever was typed, with a new line for a comment.
func (a *app) quoteDiffLine(path string, line int, text string) {
	text = strings.TrimSpace(text)
	root := ""
	if a.cur != nil {
		root = a.chatRoot(a.cur)
	}
	ref := fmt.Sprintf("> %s:%d", quoteFilePath(root, path), line)
	if text != "" {
		if r := []rune(text); len(r) > 200 {
			text = string(r[:200]) + "…"
		}
		ref += " " + text
	}
	cur := strings.TrimRight(a.draft.Peek(), " \t\n")
	next := ref + "\n"
	if cur != "" {
		next = cur + "\n" + ref + "\n"
	}
	a.setComposerText(next)
}

// quoteFilePath is how a quoted diff line names its file: relative to the
// chat's root when the file is inside it, else shortened from home.
func quoteFilePath(root, file string) string {
	if root != "" {
		if rel, err := filepath.Rel(root, file); err == nil && !strings.HasPrefix(rel, "..") {
			return filepath.ToSlash(rel)
		}
	}
	return filepath.ToSlash(shortPath(file))
}
