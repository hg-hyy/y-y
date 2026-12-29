// What a finished reply offers under it: copy, rate, read aloud, fork,
// share, regenerate, and a menu with two more.
package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/audit"
	"yy/internal/transcript"
	"yy/internal/ui/kit"
	"yy/internal/yyhome"
)

// replyHeader is the mark at the top of every agent reply: the yy logo and
// its name, so a reply reads as coming from yy rather than the reader. The
// strip spans the column and a right click on it opens the reply's actions
// menu.
func (a *app) replyHeader(t *turn) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).ContextMenu(a.replyMenu(t)).Children(func() {
		if a.logo != nil {
			ui.Image(a.logo).Style(s.Width(20), s.Height(20))
			ui.Text("yy").Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(fgText))
			return
		}
		ui.Text("yy").Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(fgAccent))
	})
}

// replyActions is the row under a finished reply: the small buttons the
// reader can use on it, each named for assistive technology and a tooltip,
// and at the far right what the turn spent.
func (a *app) replyActions(t *turn) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(2), s.PaddingLeft(2)).ContextMenu(a.replyMenu(t)).Children(func() {
			a.replyActionIcon(func() string { return tr("Copy reply", "复制回复") },
				func() *ui.SVG {
					if a.copiedTurn(t) {
						return kit.DoneIcon
					}
					return kit.CopyIcon
				}, func() bool { return a.copiedTurn(t) },
				func() { a.copyReply(t) })
			a.replyAction(func() string { return tr("Like", "点赞") }, kit.LikeIcon,
				func() bool { return replyFeedback(t) == "up" },
				func() { a.rateReply(t, "up") })
			a.replyAction(func() string { return tr("Dislike", "点踩") }, kit.DislikeIcon,
				func() bool { return replyFeedback(t) == "down" },
				func() { a.rateReply(t, "down") })
			a.replyAction(func() string {
				if a.speakingTurn() == t.id {
					return tr("Stop reading", "停止朗读")
				}
				return tr("Read aloud", "朗读")
			}, kit.SpeakIcon, func() bool { return a.speakingTurn() == t.id },
				func() { a.toggleSpeak(t) })
			a.replyAction(func() string { return tr("Fork chat", "分叉聊天") }, kit.ForkIcon, nil,
				func() { a.forkChat() })
			a.replyAction(func() string { return tr("Share", "分享") }, kit.ShareIcon, nil,
				func() { a.shareChat(t) })
			a.replyAction(func() string { return tr("Regenerate", "重新生成") }, kit.RefreshIcon, nil,
				func() { a.regenerate(t) })
			a.replyMore(t)
			ui.Show(func() bool { return t.outcome != nil && t.outcome.Get() != "" }, func() {
				a.replyContinue(t)
			}, nil)
			ui.Spacer()
			a.replyUsage(t)
		})
		a.followUps(t)
	})
}

// replyUsage is what a finished reply's turn spent, at the right end of its
// action row: the tokens used, with the input, cache, output and cost
// breakdown in its tooltip. A turn that called no model shows nothing.
func (a *app) replyUsage(t *turn) {
	ui.Show(func() bool { return t.usage.Tokens() > 0 }, func() {
		ui.Text(func() string { return tr("Used: ", "已消耗：") + fmtTokens(t.usage.Tokens()) }).
			Tooltip(turnUsageDetail(t.usage)).
			Style(s.FontSize(11.5), s.TextColor(fgFaint), s.PaddingRight(4))
	}, nil)
}

// turnUsageDetail is the tooltip breakdown of one turn's use.
func turnUsageDetail(u transcript.TurnUsage) string {
	parts := []string{
		tr("input ", "输入 ") + fmtTokens(u.Input),
		tr("cached ", "缓存 ") + fmtTokens(u.Cached),
		tr("output ", "输出 ") + fmtTokens(u.Output),
	}
	if u.Reasoning > 0 {
		parts = append(parts, tr("reasoning ", "推理 ")+fmtTokens(u.Reasoning))
	}
	if u.CostKnown {
		if u.CostMicros < 10000 && u.CostMicros > 0 {
			parts = append(parts, fmt.Sprintf("$%.4f", float64(u.CostMicros)/1e6))
		} else {
			parts = append(parts, fmt.Sprintf("$%.2f", float64(u.CostMicros)/1e6))
		}
	}
	if u.ModelMS > 0 {
		parts = append(parts, tr("model ", "模型 ")+fmtCallMS(u.ModelMS))
	}
	if u.ToolMS > 0 {
		parts = append(parts, tr("tools ", "工具 ")+fmtCallMS(u.ToolMS))
	}
	return strings.Join(parts, " · ")
}

// fmtCallMS writes a call duration: milliseconds under a second, then the
// stopwatch form.
func fmtCallMS(ms int64) string {
	if ms < 1000 {
		return fmt.Sprintf("%dms", ms)
	}
	return formatSpan(time.Duration(ms) * time.Millisecond)
}

// replyAction is one button of the row with a fixed icon. active, when set,
// lights its icon in the accent color while the state it stands for holds
// (a thumb given, a reading in progress).
func (a *app) replyAction(label func() string, ic *ui.SVG, active func() bool, fn func()) {
	a.replyActionIcon(label, func() *ui.SVG { return ic }, active, fn)
}

// replyActionIcon is one button of the row whose icon can change with its
// state (the copy button turning into a check mark). A press scales the
// button to 0.94 in Press ms on the paint path, so it never lays the row
// out again, and the icon's color and shape settle in Quick ms.
func (a *app) replyActionIcon(label func() string, ic func() *ui.SVG, active func() bool, fn func()) {
	ui.ButtonBase().Label(label).Tooltip(label).OnClick(fn).
		Style(s.Width(24), s.Height(24), s.Radius(7), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(bgFieldHover)), ui.Animate(kit.PressTransition()),
			s.Pressed(s.Scale(0.94))).
		Children(func() {
			ui.Icon(ic).Style(s.FontSize(14), s.TextColor(func() s.Color {
				if active != nil && active() {
					return fgAccent
				}
				return fgMuted
			}), ui.Animate(kit.FadeTransition())).
				ContentTransition(ui.ContentTransition{Animation: kit.MotionQuick})
		})
}

// copiedTurn reports whether the copy button of t shows its check mark.
func (a *app) copiedTurn(t *turn) bool {
	return t != nil && a.copied != nil && a.copied.Get() == t.id
}

// menuMaxWidth is how wide a message menu's panel may grow; longer
// labels, like the preview line, are cut with an ellipsis.
const menuMaxWidth float32 = 240

// replyMenu builds the menu of a reply, shared by its "..." button, by a
// right click on its header strip or action row, and by a long press on it.
// It holds what the action row under the reply does not, so the two never
// repeat each other: a preview line, copying the reply as a quote and
// exporting it.
func (a *app) replyMenu(t *turn) func(m *ui.Menu) {
	return func(m *ui.Menu) {
		m.MaxWidth(menuMaxWidth)
		if p := oneLineText(audit.MaskSecrets(strings.TrimSpace(a.replyPlain(t)), false), 36); p != "" {
			m.Item(p).Disabled(true)
			m.Separator()
		}
		m.Item(tr("Copy as quote", "复制为引用")).OnClick(func() { a.copyReplyQuote(t) })
		m.Item(tr("Remember this reply", "记住这条")).OnClick(func() { a.rememberReply(t) })
		m.Item(tr("Export this reply", "导出这条回复")).OnClick(func() { a.exportReply(t) })
	}
}

// messageMenu builds the actions menu of one of the reader's own messages:
// a preview line, then copying it, editing it where it sits and rewinding the
// chat to before it.
func (a *app) messageMenu(t *turn) func(m *ui.Menu) {
	return func(m *ui.Menu) {
		m.MaxWidth(menuMaxWidth)
		if p := oneLineText(audit.MaskSecrets(strings.TrimSpace(t.text.Peek()), false), 36); p != "" {
			m.Item(p).Disabled(true)
			m.Separator()
		}
		m.Item(tr("Copy message", "复制消息")).OnClick(func() { a.copyMessage(t) })
		m.Item(tr("Edit message", "编辑消息")).OnClick(func() { a.beginEdit(t) })
		m.Item(tr("Rewind to here", "回退到此消息")).OnClick(func() { a.rewindTo(t) })
	}
}

// copyMessage copies one of the reader's own messages to the clipboard.
func (a *app) copyMessage(t *turn) {
	a.c.WriteClipboard(t.text.Peek())
	a.c.Toast(tr("Copied", "已复制"))
}

// replyMore is the "..." button: the same actions menu a right click on the
// reply opens.
func (a *app) replyMore(t *turn) {
	ui.ButtonBase().Label(tr("More reply actions", "更多回复操作")).
		Tooltip(tr("More reply actions", "更多回复操作")).
		PopoverMenuButton(a.replyMenu(t), ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.End}}).
		Style(s.Width(24), s.Height(24), s.Radius(7), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(bgFieldHover))).
		Children(func() { ui.Icon(kit.MoreIcon).Style(s.FontSize(13), s.TextColor(fgMuted)) })
}

// copyReply copies a reply's text to the clipboard.
func (a *app) copyReply(t *turn) {
	text := a.replyPlain(t)
	if strings.TrimSpace(text) == "" {
		return
	}
	a.c.WriteClipboard(text)
	a.c.Toast(tr("Copied", "已复制"))
	if a.copied != nil {
		id := t.id
		a.copied.Set(id)
		if a.c != nil {
			a.c.After(1200*time.Millisecond, func() {
				if a.copied.Peek() == id {
					a.copied.Set(0)
				}
			})
		}
	}
}

// copyReplyQuote copies a reply as a Markdown quote, each line prefixed.
func (a *app) copyReplyQuote(t *turn) {
	text := strings.TrimSpace(a.replyPlain(t))
	if text == "" {
		return
	}
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		lines[i] = "> " + l
	}
	a.c.WriteClipboard(strings.Join(lines, "\n"))
	a.c.Toast(tr("Copied as quote", "已复制为引用"))
}

// replyFeedback is a reply's rating, "" for none; a turn made by a test
// without the signal reads as unrated.
func replyFeedback(t *turn) string {
	if t == nil || t.feedback == nil {
		return ""
	}
	return t.feedback.Get()
}

// rateReply sets or clears the reader's thumb on a reply ("up" or "down")
// and keeps it beside the transcript, so a chat opened again shows it.
func (a *app) rateReply(t *turn, value string) {
	next := value
	if replyFeedback(t) == value {
		next = ""
	}
	if t.feedback != nil {
		t.feedback.Set(next)
	}
	if t.store != nil && t.storeKey > 0 {
		t.store.SaveFeedback(t.storeKey, next)
	}
}

// speakingTurn is the turn being read aloud, 0 for none.
func (a *app) speakingTurn() int {
	if a.speaking == nil {
		return 0
	}
	return a.speaking.Get()
}

// toggleSpeak reads a reply aloud with the system's speech, or stops it when
// it is the reply being read.
func (a *app) toggleSpeak(t *turn) {
	if a.speaking == nil {
		return
	}
	if a.speaking.Peek() == t.id {
		a.stopSpeak()
		return
	}
	a.stopSpeak()
	text := strings.TrimSpace(a.replyPlain(t))
	if text == "" || a.speak == nil {
		return
	}
	stop, done, err := a.speak(text)
	if err != nil {
		if a.c != nil {
			a.c.Toast(tr("Could not read this aloud: ", "无法朗读：") + err.Error())
		}
		return
	}
	a.speechStop, a.speechDone = stop, done
	a.speaking.Set(t.id)
	go func() {
		<-done
		a.post(func() {
			if a.speechDone == done {
				a.speechStop, a.speechDone = nil, nil
				a.speaking.Set(0)
			}
		})
	}()
}

// stopSpeak ends a reading in progress, if any.
func (a *app) stopSpeak() {
	if a.speechStop != nil {
		a.speechStop()
	}
	a.speechStop, a.speechDone = nil, nil
	if a.speaking != nil && a.speaking.Peek() != 0 {
		a.speaking.Set(0)
	}
}

// shareChat exports the chat on show as Markdown and copies the file's path,
// so it can be handed to someone.
func (a *app) shareChat(t *turn) {
	c := a.conversationOf(t)
	if c == nil {
		c = a.cur
	}
	path, empty, err := a.exportChatMarkdown(c)
	if empty {
		a.c.Toast(tr("Nothing to export yet.", "暂无可导出的内容。"))
		return
	}
	if err != nil {
		a.c.Toast(tr("Could not export this chat: ", "无法导出当前聊天：") + err.Error())
		return
	}
	a.c.WriteClipboard(path)
	a.c.Toast(tr("Exported and copied the path: ", "已导出并复制路径：") + path)
}

// exportReply writes one reply as a Markdown file under exports/ and copies
// its path.
func (a *app) exportReply(t *turn) {
	text := strings.TrimSpace(a.replyPlain(t))
	if text == "" {
		return
	}
	outDir, err := yyhome.ResolveDir("exports")
	if err != nil {
		a.c.Toast(tr("Could not export this reply: ", "无法导出这条回复：") + err.Error())
		return
	}
	name := "reply.md"
	if c := a.conversationOf(t); c != nil && c.sid != "" {
		name = fmt.Sprintf("%s-reply-%d.md", c.sid, t.num)
	}
	path := filepath.Join(outDir, name)
	if err := os.WriteFile(path, []byte(text+"\n"), 0o600); err != nil {
		a.c.Toast(tr("Could not export this reply: ", "无法导出这条回复：") + err.Error())
		return
	}
	a.c.WriteClipboard(path)
	a.c.Toast(tr("Exported and copied the path: ", "已导出并复制路径：") + path)
}

// regenerate answers the prompt before this reply again: this reply and every
// turn after it go, as editing that message would do.
func (a *app) regenerate(t *turn) {
	if t == nil || t.mine || a.busy.Get() {
		return
	}
	turns := a.turns.Peek()
	at := -1
	for i, x := range turns {
		if x == t {
			at = i
			break
		}
	}
	var prompt *turn
	for i := at - 1; i >= 0; i-- {
		if turns[i].mine {
			prompt = turns[i]
			break
		}
	}
	if prompt == nil {
		return
	}
	a.editText.Set(prompt.text.Peek())
	a.resend(prompt)
}

// exportChatMarkdown writes c's transcript as Markdown under the yy folder's
// exports/ and returns its path. empty reports there was nothing to write.
func (a *app) exportChatMarkdown(c *conversation) (path string, empty bool, err error) {
	if c == nil || c.sid == "" {
		return "", true, nil
	}
	store := c.store
	if store == nil {
		if !a.hasTranscript(c) {
			return "", true, nil
		}
		store = a.ensureStore(c)
	}
	if store == nil || store.Empty() {
		return "", true, nil
	}
	outDir, err := yyhome.ResolveDir("exports")
	if err != nil {
		return "", false, err
	}
	path = filepath.Join(outDir, c.sid+".md")
	body := exportMarkdown(c, store.MetaCopy(), store.ItemsCopy())
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		return "", false, err
	}
	return path, false, nil
}
