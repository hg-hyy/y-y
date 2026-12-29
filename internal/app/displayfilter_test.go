package app

import (
	"strings"
	"testing"

	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/shown"
	"yy/internal/tools"
	"yy/internal/transcript"
)

// TestDisplayExitsHideCompactionSummary checks every desktop exit that turns
// transcript messages into text for a person leaves out the compaction
// summary, its archive pointer and a reply's follow-up block: the rebuilt
// chat, /export, chat search and search_chats' turn read. They share
// internal/shown with the phone path.
func TestDisplayExitsHideCompactionSummary(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(a, false)
	dir := t.TempDir()
	st, err := transcript.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	summary := message.NewText("[Summary]\n## Goal\nsecret plan\n\n<compaction_archives>\nOlder messages removed from this chat are archived at:\n- /tmp/archive.md\n</compaction_archives>")
	summary.Role = message.RoleAssistant
	answer := message.NewText("继续完成\n\n" + shown.FollowUpMarker + "\n- 再跑一遍测试\n- 提交改动")
	answer.Role = message.RoleAssistant
	if err := st.ReplaceItems([]*message.Message{message.NewText("第一轮"), summary, answer}); err != nil {
		t.Fatal(err)
	}
	bad := []string{"[Summary]", "secret plan", "compaction_archives", "archive.md", shown.FollowUpMarker, "再跑一遍测试", "提交改动", "下一步"}
	assertClean := func(where, text string) {
		t.Helper()
		for _, b := range bad {
			if strings.Contains(text, b) {
				t.Errorf("%s leaked %q: %q", where, b, text)
			}
		}
	}

	// The rebuilt chat shows the person's turn and the reply, not the summary
	// that sits between them in the transcript.
	var rebuilt strings.Builder
	for _, tr := range a.turnsFromStore(a.cur, st) {
		rebuilt.WriteString(tr.text.Peek())
		rebuilt.WriteString("\n")
	}
	assertClean("rebuilt chat", rebuilt.String())
	if !strings.Contains(rebuilt.String(), "继续完成") || !strings.Contains(rebuilt.String(), "第一轮") {
		t.Fatalf("rebuilt chat lost visible text: %q", rebuilt.String())
	}

	items := st.ItemsCopy()
	exported := exportMarkdown(a.cur, transcript.Meta{Title: "sum"}, items)
	assertClean("export", exported)
	if !strings.Contains(exported, "继续完成") || !strings.Contains(exported, "第一轮") {
		t.Fatalf("export lost visible text: %q", exported)
	}

	if lines := chatTurnMessage(summary, tools.ChatSearchInput{}); len(lines) != 0 {
		t.Errorf("search_chats turn read showed summary: %q", lines)
	}
	reply := message.NewText("完成\n\n" + shown.FollowUpMarker + "\n- 下一步\n\n<compaction_archives>\n- /tmp/archive.md\n</compaction_archives>")
	reply.Role = message.RoleAssistant
	read := strings.Join(chatTurnMessage(reply, tools.ChatSearchInput{}), "\n")
	assertClean("search_chats turn read", read)
	if !strings.Contains(read, "assistant: 完成") {
		t.Errorf("search_chats turn read lost reply: %q", read)
	}

	if texts := messageTexts(summary); len(texts) != 0 {
		t.Errorf("chat search indexed summary: %q", texts)
	}
	searched := strings.Join(messageTexts(reply), "\n")
	assertClean("chat search", searched)
	if !strings.Contains(searched, "完成") {
		t.Errorf("chat search lost reply: %q", searched)
	}
}
