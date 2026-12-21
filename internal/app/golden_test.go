package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/golden"

	"yy/internal/transcript"
)

// TestGolden keeps four visual baselines of the Chinese interface: the chat
// window and the settings dialog, each in the light and dark themes. The
// frames come from ui.Tester with a fixed clock and fixed fake data, so the
// only thing that may move them is a change to the interface itself.
//
// It is gated because pixel comparison depends on the platform's fonts: run it
// with YY_GOLDEN=1, or rewrite the baselines with MYGO_UPDATE_GOLDEN=1.
func TestGolden(t *testing.T) {
	if testing.Short() {
		t.Skip("golden tests are skipped in -short mode")
	}
	if os.Getenv("YY_GOLDEN") == "" && os.Getenv("MYGO_UPDATE_GOLDEN") == "" {
		t.Skip("set YY_GOLDEN=1 to run golden tests (MYGO_UPDATE_GOLDEN=1 rewrites them)")
	}
	isolateProfile(t)
	tol := golden.Tolerance{Channel: 2, PerMille: 5}

	for _, theme := range []string{"light", "dark"} {
		t.Run("chat_"+theme, func(t *testing.T) {
			a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: theme, Language: "zh"})
			seedGoldenConversation(a)
			tt := ui.NewTester(a.view, 1120, 760)
			defer tt.Close()
			tt.Frame()
			golden.Match(t, tt, filepath.Join("testdata", "golden", "chat_"+theme+".png"), tol)
		})
		t.Run("settings_"+theme, func(t *testing.T) {
			a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: theme, Language: "zh"})
			a.openSettingsOn(settingsModelTab)
			tt := ui.NewTester(a.view, 1120, 760)
			defer tt.Close()
			tt.Frame()
			golden.Match(t, tt, filepath.Join("testdata", "golden", "settings_"+theme+".png"), tol)
		})
	}
}

// seedGoldenConversation fills the window with a fixed Chinese exchange so the
// chat baseline does not depend on the wall clock or real session data.
func seedGoldenConversation(a *app) {
	now := time.Date(2026, 12, 17, 9, 30, 0, 0, time.UTC)
	began := now.Add(-16 * time.Second)
	a.ids = 2
	user := &turn{
		id:    1,
		conv:  a.cur.id,
		mine:  true,
		text:  ui.NewSignal("上周注册量为什么下降？看看漏斗和发布记录。"),
		done:  ui.NewSignal(true),
		err:   ui.NewSignal(""),
		steps: ui.NewSignalFunc[[]*step](nil, nil),
		began: began,
	}
	reply := &turn{
		id:    2,
		conv:  a.cur.id,
		mine:  false,
		text:  ui.NewSignal(""),
		done:  ui.NewSignal(true),
		err:   ui.NewSignal(""),
		steps: ui.NewSignalFunc[[]*step](nil, nil),
		began: began.Add(time.Second),
		// The run ended 15 seconds after it began, and spent a fixed
		// number of tokens, so the fold line and the usage text are fixed.
		finishedAt: now,
		usage:      transcript.TurnUsage{Input: 4200, Output: 860, Cached: 3000, CostMicros: 1200, CostKnown: true, ElapsedMS: 15000},
	}
	mk := func(id int, lead, strong, tail string, start time.Time, took time.Duration) *step {
		st := &step{
			id:      id,
			lead:    lead,
			strong:  strong,
			tail:    tail,
			started: start,
			done:    ui.NewSignal(true),
		}
		st.doneAt = start.Add(took)
		return st
	}
	reply.steps.Set([]*step{
		mk(10, "读取 ", "3 个看板", " 与 12 条发布记录", began.Add(time.Second), 4*time.Second),
		mk(11, "对比 ", "8,412 个会话", " 的两周数据", began.Add(5*time.Second), 7*time.Second),
		mk(12, "正在整理 ", "简短结论", "", began.Add(12*time.Second), 3*time.Second),
	})
	reply.text.Set("## 上周变化\n\n" +
		"注册量下降主要集中在周四发布之后：新用户引导页的第二步转化率从 **62%** 降到 **48%**。\n\n" +
		"### 可能原因\n\n" +
		"1. 发布记录里 `signup-form` 的表单校验改成了异步。\n" +
		"2. 同一时段邮件验证的送达时间变长了约 40 秒。\n\n" +
		"建议先回滚表单校验，再观察一天漏斗。")
	a.turns.Set([]*turn{user, reply})
	a.busy.Set(false)
	a.now.Set(now)
}
