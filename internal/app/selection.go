// Selecting text in the conversation: the floating bar with Copy text and
// Add to chat beside the selection.
package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"yy/internal/ui/kit"
)

// selectionState is the chat thread's shared text selection: the chat's
// markdown options share their selection with the container (md), and doc
// is the Selectable container around the thread, whose SelectedTexts the
// bar reads.
type selectionState struct {
	md  *markdown.Options
	doc ui.Element
	set bool
	// rev bumps whenever the thread's selection changes or the thread is
	// rebuilt, so the floating bar (built before the thread has any
	// selection) follows it.
	rev *ui.Signal[int]
}

// selectionRev is the selection's revision signal.
func (a *app) selectionRev() *ui.Signal[int] {
	if a.sel.rev == nil {
		a.sel.rev = ui.NewSignal(0)
	}
	return a.sel.rev
}

// watchSelection makes the revision follow the thread container's
// selection, so the bar shows and hides with it.
func (a *app) watchSelection() {
	rev, doc := a.selectionRev(), a.sel.doc
	rev.Update(func(n int) int { return n + 1 })
	ui.Effect(func() {
		_ = doc.SelectedTexts()
		_ = doc.Selecting()
		rev.Update(func(n int) int { return n + 1 })
	})
}

// ensureMarkdown builds the markdown options once: a.md for the doc editor
// (each view its own selection) and sel.md for chat replies, whose
// selection the thread container shares.
func (a *app) ensureMarkdown() {
	if a.md != nil && a.sel.md != nil && a.sideMD != nil {
		return
	}
	a.md = markdownOptions()
	a.md.OnLink = a.openReplyLink
	a.md.CodeLink = a.codeFileLink
	a.md.Preview = a.linkPreview
	a.md.LinkMenu = a.linkMenu
	a.sel.md = markdownOptions()
	a.sel.md.OnLink = a.openReplyLink
	a.sel.md.CodeLink = a.codeFileLink
	a.sel.md.Preview = a.linkPreview
	a.sel.md.LinkMenu = a.linkMenu
	a.sel.md.ShareSelection = true
	a.sel.md.AnchorBlock = a.searchHitAnchorBlock
	a.sideMD = markdownOptions()
	a.sideMD.OnLink = a.openReplyLink
	a.sideMD.CodeLink = a.codeFileLink
	a.sideMD.Preview = a.linkPreview
	a.sideMD.LinkMenu = a.linkMenu
}

// parts is the thread's current selection.
func (a *app) selectionParts() []ui.SelectedText {
	if !a.sel.set {
		return nil
	}
	return a.sel.doc.SelectedTexts()
}

// selectionText is the selected text, the paragraphs joined with newlines.
func (a *app) selectionText() string {
	var lines []string
	for _, p := range a.selectionParts() {
		r := []rune(p.Text)
		start, end := p.Start, p.End
		if start < 0 {
			start = 0
		}
		if end > len(r) {
			end = len(r)
		}
		if start >= end {
			continue
		}
		lines = append(lines, string(r[start:end]))
	}
	return strings.Join(lines, "\n")
}

// chatSelectionBar shows the floating bar while text in the conversation is
// selected and the pointer has left the selection.
func (a *app) chatSelectionBar() {
	ui.Show(func() bool {
		_ = a.selectionRev().Get()
		return len(a.selectionParts()) > 0 && !a.sel.doc.Selecting()
	}, func() {
		a.selectionBar()
	})
}

// selectionBar draws the floating bar just above the selected text (below it
// when there is no room above), inside the window's edges. The bar is one
// row: Add to chat, Copy text and Remember this.
func (a *app) selectionBar() {
	parts := a.selectionParts()
	if len(parts) == 0 || a.c == nil {
		return
	}
	// The bar sizes to its three buttons; barW is only the estimate used to
	// centre and clamp it.
	const barW, barH float32 = 304, 34
	sx, sy, sw, lh := selectionAnchor(parts[0])
	win := a.c.Size().Get()
	x := sx + sw/2 - barW/2
	if x < 8 {
		x = 8
	}
	if win.Width > 0 && x+barW > win.Width-8 {
		x = win.Width - barW - 8
		if x < 8 {
			x = 8
		}
	}
	y := sy - barH - 8
	if y < 8 {
		y = sy + lh + 8
	}
	if win.Height > 0 && y+barH > win.Height-8 {
		y = win.Height - barH - 8
	}
	ui.Overlay(func() {
		ui.Row().Style(s.Position(s.Absolute), s.Left(x), s.Top(y), s.Height(barH),
			s.Gap(1), s.Padding(3), s.Radius(10), s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder),
			s.Align(s.Center), s.NoShrink(true)).Children(func() {
			a.selectionButton(tr("Add to chat", "添加到对话"), kit.ChatIcon, a.addSelectionToChat)
			a.selectionButton(tr("Copy text", "复制文本"), kit.CopyIcon, a.copySelection)
			a.selectionButton(tr("Remember this", "记住这条"), kit.SaveIcon, a.rememberSelection)
		})
	})
}

// selectionAnchor estimates where a selection sits in its paragraph, in
// window coordinates: the x of its first rune, the top of its line, its
// width on that line and the line height. A SelectedText carries only the
// paragraph element and rune offsets, so the text is measured with the
// chat's font metrics (CJK runes a full em, others about half).
func selectionAnchor(p ui.SelectedText) (x, y, w, lh float32) {
	el := p.Element
	r := el.Bounds()
	ax, ay := el.LocalToWindow(0, 0)
	const fontSize float32 = 14.5
	lh = fontSize * 1.6
	if r.H > 0 && r.H < lh {
		lh = r.H
	}
	runes := []rune(p.Text)
	maxW := r.W
	if maxW <= 0 {
		maxW = 10000
	}
	runeW := func(c rune) float32 {
		switch {
		case c == '\t':
			return fontSize * 2
		case c == ' ':
			return fontSize * 0.3
		case c >= 0x2E80:
			return fontSize
		default:
			return fontSize * 0.55
		}
	}
	lx, line := float32(0), 0
	for i := 0; i < p.Start && i < len(runes); i++ {
		c := runes[i]
		if c == '\n' {
			lx, line = 0, line+1
			continue
		}
		cw := runeW(c)
		if lx+cw > maxW && lx > 0 {
			lx, line = 0, line+1
		}
		lx += cw
	}
	for i := p.Start; i < p.End && i < len(runes); i++ {
		c := runes[i]
		if c == '\n' {
			break
		}
		cw := runeW(c)
		if lx+w+cw > maxW && w > 0 {
			break
		}
		w += cw
	}
	if w <= 0 {
		w = fontSize
	}
	return ax + lx, ay + float32(line)*lh, w, lh
}

// selectionButton is one button of the floating bar: an icon and a label on
// the bar's own background, with the same hover tint for both.
func (a *app) selectionButton(label string, ic *ui.SVG, fn func()) {
	ui.ButtonBase().Label(label).OnClick(fn).
		Style(s.Padding(4, 8), s.Gap(5), s.Radius(7), s.Cursor(s.CursorPointer),
			s.Background(s.Transparent), s.Align(s.Center), s.NoShrink(true),
			s.Hover(s.Background(bgFieldHover))).Children(func() {
		ui.Icon(ic).Style(s.FontSize(13), s.TextColor(fgMuted))
		ui.Text(label).Style(s.FontSize(12.5), s.TextColor(fgText))
	})
}

// copySelection puts the selected text on the clipboard.
func (a *app) copySelection() {
	text := a.selectionText()
	if strings.TrimSpace(text) == "" {
		return
	}
	a.c.WriteClipboard(text)
	a.c.Toast(tr("Copied", "已复制"))
}

// rememberSelection saves the selected text to long-term memory in the
// chat's default scope, the way the reply menu's Remember this reply does,
// and confirms it with a toast (or says why it was not saved).
func (a *app) rememberSelection() {
	text := strings.TrimSpace(a.selectionText())
	if text == "" {
		return
	}
	reply, toast, ok := a.saveRemembered(text, "", a.cur)
	if !ok {
		if toast == "" {
			toast = reply
		}
		if strings.TrimSpace(toast) == "" {
			toast = tr("Could not remember this text", "无法记住这段文字")
		}
	}
	a.toastMemory(toast)
}

// addSelectionToChat puts the selected text into the composer after what is
// already typed, and focuses the composer with the caret at the end so the
// person can write a question about it. The text is added as it is, without
// any markdown quote marker. Focusing the composer ends the selection.
func (a *app) addSelectionToChat() {
	text := strings.TrimSpace(a.selectionText())
	if text == "" {
		return
	}
	draft := appendSelection(a.draft.Peek(), text)
	a.replaceDraft(draft)
}

// replaceDraft puts draft in the composer with the caret at its end. Going
// through the field keeps the caret from being reset to the start when the
// draft signal update runs on the next frame.
func (a *app) replaceDraft(draft string) {
	if a.field != nil {
		a.field.Focus()
		a.field.ReplaceText(0, len([]rune(a.draft.Peek())), draft)
		n := len([]rune(draft))
		a.field.SetTextSelection(n, n)
		return
	}
	a.draft.Set(draft)
}

// appendSelection adds text to the draft: an empty draft holds the text and a
// blank line after it; a draft with text keeps it, then a blank line, the
// selected text and another blank line.
func appendSelection(draft, text string) string {
	t := strings.TrimSpace(text)
	if strings.TrimSpace(draft) == "" {
		return t + "\n\n"
	}
	return strings.TrimRight(draft, "\n") + "\n\n" + t + "\n\n"
}
