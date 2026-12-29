package main

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// taskState is the current state of the chat's task as the status line
// above the composer shows it: running, waiting for the person, idle, or a
// notice left by the last event.
type taskState struct {
	text   string
	active bool // a turn is running: the dot breathes
	wait   bool // waiting for the person: approval or question
}

// currentTaskState derives the status line from the app's live state. A
// pending approval or question wins over the running state, and a running
// turn always shows a status even when the desktop sent no status text.
func (a *app) currentTaskState() taskState {
	ap := a.ap.Get()
	ask := a.ask.Get()
	busy := a.turnBusy.Get()
	txt := strings.TrimSpace(a.status.Get())
	switch {
	case ap != nil:
		label := "等待你批准"
		if tool := strings.TrimSpace(ap.Tool); tool != "" {
			label += " · " + tool
		}
		return taskState{text: label, wait: true}
	case ask != nil:
		return taskState{text: "等待你回答问题", wait: true}
	case busy:
		if txt == "" {
			txt = "yy 正在处理…"
		}
		if !strings.HasPrefix(txt, "运行中") && !strings.HasPrefix(txt, "排队中") &&
			!strings.HasPrefix(txt, "连接中断") && !strings.HasPrefix(txt, "正在重新连接") {
			txt = "运行中 · " + txt
		}
		return taskState{text: txt, active: true}
	case txt != "":
		return taskState{text: txt}
	default:
		return taskState{text: "空闲"}
	}
}

// statusBar is the current task state shown directly above the composer,
// so the person can always tell whether yy is working, waiting for them,
// or idle without scrolling back to the top of the chat.
func (a *app) statusBar() {
	ui.Dynamic(func() {
		st := a.currentTaskState()
		lit := st.active || st.wait
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(6, 10), s.Radius(9),
			s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
			dot := ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(func() s.Color {
				if lit {
					return s.Palette.Accent
				}
				return s.Palette.TextMuted
			}))
			if lit {
				opacity := ui.Keyframes([]ui.Keyframe{
					{At: 0, Value: 1},
					{At: 700 * time.Millisecond, Value: 0.25, Ease: ui.EaseInOut},
				}, ui.KeyframeOptions{Repeat: ui.RepeatForever, Alternate: true, NonMotion: true})
				dot.Style(ui.LiveOpacity(opacity))
			}
			ui.Text(st.text).Style(s.FontSize(12.5), s.Grow(1), s.MaxLines(1), s.TextColor(func() s.Color {
				if lit {
					return s.Palette.Text
				}
				return s.Palette.TextMuted
			}))
		})
	})
}
