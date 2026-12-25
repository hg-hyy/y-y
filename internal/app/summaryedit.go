// Editing the chat's compaction summary: the one transcript edit the window
// allows. The summary is the first message of a compacted history and the
// model continues from it, so the person can fix what the summarizer lost.
// Only the summary body is edited; its <compaction_archives> pointer is kept
// out of the editor and put back on save, the seven headings are checked the
// way the summarizer checks them, and a run in flight refuses the save.
package app

import (
	"fmt"
	"strings"
	"sync"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/compact"
	"yy/internal/transcript"
)

// summaryEditMaxRunes bounds the edited summary body: a summary replaces the
// older history, so one larger than this is not a summary any more.
const summaryEditMaxRunes = 20000

// summaryEditState is the summary editor dialog's state; its zero value
// works and its signals are made on first use. orig is the raw summary text
// the dialog opened with, so a summary changed since then is not overwritten.
type summaryEditState struct {
	once sync.Once
	open *ui.Signal[bool]
	text *ui.Signal[string]
	err  *ui.Signal[string]
	orig string
}

// summaryEditUI returns the editor's signals, making them on first use.
func (a *app) summaryEditUI() *summaryEditState {
	st := &a.summaryEdit
	st.once.Do(func() {
		st.open = ui.NewSignal(false)
		st.text = ui.NewSignal("")
		st.err = ui.NewSignal("")
	})
	return st
}

// openSummaryEdit opens the summary editor on the chat on show, unless a run
// is in flight or the chat has no summary. The context popover closes first,
// so only the dialog is on show.
func (a *app) openSummaryEdit() {
	st := a.summaryEditUI()
	if a.busy.Peek() {
		return
	}
	c := a.cur
	if c == nil || c.store == nil {
		return
	}
	_, text, ok := summaryMessage(c.store.ItemsCopy())
	if !ok {
		return
	}
	body, _ := summaryEditParts(text)
	st.orig = text
	st.text.Set(body)
	st.err.Set("")
	a.ctxOpen.Set(false)
	st.open.Set(true)
}

// cancelSummaryEdit closes the editor without writing anything.
func (a *app) cancelSummaryEdit() {
	st := a.summaryEditUI()
	st.err.Set("")
	st.open.Set(false)
}

// saveSummaryEdit checks the edited body and writes it back in place of the
// summary message: the transcript is replaced through store.ReplaceItems, the
// summary stays where it was, the <compaction_archives> pointer is put back,
// the context meter is refreshed and the chat gets a notice. A run in flight,
// a failed check or a summary changed since the editor opened keeps the
// dialog open with the reason and leaves the transcript untouched.
func (a *app) saveSummaryEdit() {
	st := a.summaryEditUI()
	if a.busy.Peek() {
		st.err.Set(tr("A run is in flight: wait for it to finish or stop it before saving the summary.",
			"有任务正在进行：请等待完成或先停止，再保存摘要。"))
		return
	}
	c := a.cur
	if c == nil || c.store == nil {
		st.err.Set(tr("This chat's transcript is not open.", "当前聊天的聊天记录未打开。"))
		return
	}
	body := strings.TrimSpace(st.text.Peek())
	if msg := validateSummaryEdit(body); msg != "" {
		st.err.Set(msg)
		return
	}
	store := c.store
	items := store.ItemsCopy()
	idx, text, ok := summaryMessage(items)
	if !ok {
		st.err.Set(tr("This chat no longer has a compaction summary.", "此会话已没有压缩摘要。"))
		return
	}
	if text != st.orig {
		st.err.Set(tr("The summary changed since you opened it. Cancel and open it again.",
			"打开后摘要已发生变化，请取消后重新打开。"))
		return
	}
	_, archive := summaryEditParts(text)
	oldTokens := int64(textTokens(text))
	before := transcript.EstimateTokens(items)
	items[idx] = summaryEditMessage(items[idx], body, archive)
	newTokens := int64(textTokens(items[idx].String()))
	after := transcript.EstimateTokens(items)
	if err := store.ReplaceItems(items); err != nil {
		st.err.Set(tr("Could not save the summary to disk: "+err.Error(), "保存摘要到磁盘失败："+err.Error()))
		return
	}
	delta := after - before
	store.SetMeta(func(m *transcript.Meta) {
		if m.LastContextTokens > 0 {
			m.LastContextTokens += delta
			if m.LastContextTokens < 0 {
				m.LastContextTokens = 0
			}
		}
	})
	st.err.Set("")
	st.open.Set(false)
	a.bumpContext()
	a.notice(tr("Edit summary", "编辑摘要"), fmt.Sprintf(tr("Compaction summary saved (%s → %s tokens).",
		"压缩摘要已保存（%s → %s tokens）。"), fmtTokens(oldTokens), fmtTokens(newTokens)))
}

// summaryEditDialog is the modal editor: the summary body in a multiline
// field, the save check's reason under it, and Cancel / Save summary. Save is
// disabled while a run is in flight.
func (a *app) summaryEditDialog() {
	st := a.summaryEditUI()
	ui.Dialog(st.open, func(panel ui.Element) {
		panel.Style(s.Width(620), s.MaxWidth(620), s.Padding(18), s.Gap(10))
		ui.Text(tr("Edit compaction summary", "编辑压缩摘要")).
			Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(fgText))
		ui.Text(tr("The model continues this chat from this summary. Keep the seven sections: Goal, Constraints, Hard Facts, Progress, Files, Open Questions, Next Steps. The <compaction_archives> pointer is kept and put back on save.",
			"模型会基于这份摘要继续对话。请保留七个小节：Goal、Constraints、Hard Facts、Progress、Files、Open Questions、Next Steps。归档指针会自动保留并在保存时写回。")).
			Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(4))
		ui.TextArea(st.text).Lines(8, 14).
			Placeholder(tr("## Goal\n…", "## Goal\n…")).
			Label(tr("Compaction summary text", "压缩摘要内容")).
			Style(s.Width(s.Fill), s.FontSize(12.5), s.TextColor(fgText), s.Background(bgField),
				s.BorderWidth(1), s.BorderColor(fgBorder), s.Radius(10), s.Padding(6, 9),
				s.CaretColor(fgAccent))
		ui.Show(func() bool { return st.err.Get() != "" }, func() {
			ui.Text(func() string { return st.err.Get() }).Style(s.FontSize(12), s.TextColor(fgDanger))
		}, nil)
		ui.Show(func() bool { return a.busy.Get() }, func() {
			ui.Text(tr("A run is in flight: saving is disabled until it finishes.",
				"有任务正在进行：完成后才能保存。")).Style(s.FontSize(11.5), s.TextColor(fgFaint))
		}, nil)
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.End), s.Gap(8), s.PaddingTop(2)).Children(func() {
			ui.Button(tr("Cancel", "取消")).OnClick(a.cancelSummaryEdit)
			ui.PrimaryButton(tr("Save summary", "保存摘要")).OnClick(a.saveSummaryEdit).
				Disabled(func() bool { return a.busy.Get() })
		})
	})
}

// summaryMessage finds the compaction summary message in items: its index and
// its raw text, which starts with the [Summary] marker.
func summaryMessage(items []*message.Message) (int, string, bool) {
	for i, m := range items {
		if m == nil {
			continue
		}
		if text := m.String(); strings.HasPrefix(text, "[Summary]\n") {
			return i, text, true
		}
	}
	return -1, "", false
}

// summaryEditParts splits a summary message's raw text into the body the
// editor shows and the <compaction_archives> block it keeps out of sight. The
// body keeps anything else around the block, such as a collapse note.
func summaryEditParts(text string) (body, archive string) {
	body = strings.TrimPrefix(text, "[Summary]\n")
	open := "<" + compact.ArchiveTag + ">"
	closeTag := "</" + compact.ArchiveTag + ">"
	i := strings.Index(body, open)
	if i < 0 {
		return strings.TrimSpace(body), ""
	}
	j := strings.Index(body[i:], closeTag)
	if j < 0 {
		return strings.TrimSpace(body[:i]), strings.TrimSpace(body[i:])
	}
	end := i + j + len(closeTag)
	archive = strings.TrimSpace(body[i:end])
	rest := strings.TrimSpace(body[:i]) + "\n\n" + strings.TrimSpace(body[end:])
	return strings.TrimSpace(rest), archive
}

// summaryEditMessage clones the summary message with its text replaced by
// the edited body and the archive block put back, unless the body already
// carries one. Role and any other content of the message stay as they were.
func summaryEditMessage(old *message.Message, body, archive string) *message.Message {
	clone := old.Clone()
	text := "[Summary]\n" + body
	if archive != "" && !strings.Contains(body, "<"+compact.ArchiveTag+">") {
		text = strings.TrimRight(text, "\n") + "\n\n" + archive
	}
	for i, c := range clone.Contents {
		if tc, ok := c.(*message.TextContent); ok && tc != nil {
			n := *tc
			n.Text = text
			clone.Contents[i] = &n
			return clone
		}
	}
	return clone
}

// validateSummaryEdit returns why an edited summary body cannot be saved, ""
// when it can: it must not be empty, must fit summaryEditMaxRunes, and must
// carry the seven headings compact.MissingSections checks for.
func validateSummaryEdit(body string) string {
	if body == "" {
		return tr("The summary cannot be empty.", "摘要不能为空。")
	}
	if n := utf8.RuneCountInString(body); n > summaryEditMaxRunes {
		return fmt.Sprintf(tr("The summary is too long: %d characters (at most %d).",
			"摘要过长：%d 个字符（最多 %d）。"), n, summaryEditMaxRunes)
	}
	if missing := compact.MissingSections(body); len(missing) > 0 {
		return fmt.Sprintf(tr("The summary is missing sections: %s. Keep the seven headings: %s.",
			"摘要缺少小节：%s。需要保留七个标题：%s。"),
			strings.Join(missing, ", "), strings.Join(compact.SummarySections, ", "))
	}
	return ""
}
