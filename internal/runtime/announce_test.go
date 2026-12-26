package runtime

import (
	"strings"
	"testing"
)

// TestLooksLikeAnnouncement checks which short replies read as announcing the
// next step: the reply that ended chat 49's turn 5, an unfinished ending, a
// first-person intent to act and a plan laid out after a colon. Answers that
// merely mention the next step, close politely or report finished work are
// left alone, and a long reply is always an answer.
func TestLooksLikeAnnouncement(t *testing.T) {
	announcements := []string{
		"页面加载正常。现在真实玩一局：先故意点错一格看失误计数，再按 1→25 的顺序点完。",
		"我来处理这个问题。",
		"让我先看看配置。",
		"我这就改代码。",
		"接下来我会：先跑测试，然后修问题",
		"现在开始：",
		"下一步我先读一下配置",
		"Let me check the file first.",
		"I'm going to write the script now.",
		"Now I'll run the tests:",
		"先说明一下：",
		"读完了，结果...",
	}
	for _, s := range announcements {
		if !LooksLikeAnnouncement(s) {
			t.Errorf("LooksLikeAnnouncement(%q) = false, want true", s)
		}
	}
	answers := []string{
		"",
		"已写入 note.txt，下一步可以检查内容。",
		"完成，用时 12.3s，失误 1 次。",
		"现在我把代码改好了，测试也通过了。",
		"现在测试全部通过。",
		"测试全部通过：先跑了 go test，再跑了 verify_fast。",
		"I will remember 7.",
		"Let me know if you need anything else.",
		"如果需要调整，让我知道。",
		"已经帮你改好了，有问题我来处理。",
		"The build uses go build ./...",
		"Run go test ./... to check.",
		strings.Repeat("很长的回答，", 60) + "我来收尾。",
	}
	for _, s := range answers {
		if LooksLikeAnnouncement(s) {
			t.Errorf("LooksLikeAnnouncement(%q) = true, want false", s)
		}
	}
}

// TestReplyTrackerFollowsTheLastReply checks the tracker keeps the latest
// finished reply, not the turn's totals: a turn that called tools earlier and
// then only announced a step is announced, a last reply that called a tool is
// not, and a reply still in progress leaves the last finished one alone.
func TestReplyTrackerFollowsTheLastReply(t *testing.T) {
	var r replyTracker
	r.textPart("我先写 a.txt。")
	r.toolCall()
	r.result() // the call's result closes that reply
	r.textPart("现在真实玩一局：先点错一格，再按顺序点完。")
	r.end("stop")
	if !r.announced() {
		t.Fatal("a turn that called tools and then only announced a step is not reported as announced")
	}

	// A tool-call finish reason arrives before the assembled call itself, so
	// it must not close the reply: the call's result does.
	r.textPart("我来写代码")
	r.end("tool_calls")
	r.toolCall()
	r.result()
	if r.announced() {
		t.Fatal("a reply that called a tool is reported as announced")
	}

	// Still in progress: no result and no stop yet.
	r.textPart("现在开始：先做 A，再做 B。")
	if r.announced() {
		t.Fatal("a reply in progress overrode the last finished reply")
	}

	r.reset()
	if r.announced() {
		t.Fatal("reset left the tracker announced")
	}
}
