// Recap command: /recap shows a short local summary of the chat on show —
// how many questions and replies it holds, its first and last question, and
// the files yy changed in it — without calling the model.
package app

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"yy/internal/shown"
	"yy/internal/tools"
)

// recapMaxText is how many runes of a question the recap shows.
const recapMaxText = 90

// recapFiles lists the files the chat's turns changed, relative to root when
// they are inside it, newest name order, without repeats.
func (a *app) recapFiles(c *conversation, root string) []string {
	if c == nil || c.sid == "" {
		return nil
	}
	h := tools.NewHistory(tools.DefaultHistoryDir())
	seen := map[string]bool{}
	var out []string
	for _, e := range h.List("") {
		if e.Session != c.sid || e.Undone || seen[e.Path] {
			continue
		}
		seen[e.Path] = true
		name := e.Path
		if root != "" {
			if rel, err := filepath.Rel(root, e.Path); err == nil && !strings.HasPrefix(rel, "..") {
				name = filepath.ToSlash(rel)
			}
		}
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// clipRecapText trims a question to one line and recapMaxText runes.
func clipRecapText(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if r := []rune(text); len(r) > recapMaxText {
		return strings.TrimSpace(string(r[:recapMaxText])) + "…"
	}
	return text
}

// recapCommand answers /recap: a local recap of the chat on show, with no
// model call and nothing written to the transcript.
func (a *app) recapCommand(cmd string) {
	c := a.cur
	if c == nil {
		return
	}
	questions, replies := 0, 0
	var first, last string
	for _, t := range a.turns.Peek() {
		text := strings.TrimSpace(shown.StripFollowUps(t.text.Peek()))
		if text == "" {
			continue
		}
		if t.mine {
			questions++
			if first == "" {
				first = text
			}
			last = text
			continue
		}
		replies++
	}
	if questions == 0 && replies == 0 {
		a.notice(cmd, tr("Nothing to recap yet: this chat has no messages.", "还没有可回顾的内容：当前聊天没有消息。"))
		return
	}
	files := a.recapFiles(c, a.chatRoot(c))
	var b strings.Builder
	b.WriteString(tr("Recap of this chat:", "当前聊天的回顾："))
	b.WriteString("\n- " + fmt.Sprintf(tr("%d questions, %d replies", "%d 个提问，%d 条回复"), questions, replies))
	if first != "" {
		b.WriteString("\n- " + tr("First question: ", "首个问题：") + clipRecapText(first))
	}
	if last != "" && last != first {
		b.WriteString("\n- " + tr("Last question: ", "最近问题：") + clipRecapText(last))
	}
	if len(files) == 0 {
		b.WriteString("\n- " + tr("Files changed: none", "改动的文件：无"))
	} else {
		shown := files
		more := 0
		if len(shown) > 8 {
			more = len(shown) - 8
			shown = shown[:8]
		}
		line := tr("Files changed: ", "改动的文件：") + strings.Join(shown, ", ")
		if more > 0 {
			line += " " + fmt.Sprintf(tr("(and %d more)", "（另有 %d 个）"), more)
		}
		b.WriteString("\n- " + line)
	}
	a.notice(cmd, b.String())
}
