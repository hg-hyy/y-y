package policy

import (
	"encoding/json"
	"strings"
)

// IsDesktopTool reports whether name drives the Windows desktop: taking a
// screenshot, listing or focusing windows, moving the mouse or sending keys.
func IsDesktopTool(name string) bool {
	return strings.HasPrefix(norm(name), "desktop_")
}

// desktopKeyboardInput mirrors desktop_keyboard's arguments; policy does not
// import tools, so the few fields the red lines read are decoded here.
type desktopKeyboardInput struct {
	Action string `json:"action"`
	Text   string `json:"text"`
	Keys   string `json:"keys"`
}

// explainDesktop applies the red lines to desktop tools. Only the keyboard can
// smuggle a command past yy's own command checks: text typed into another
// program's terminal is a command line, and a few key chords open shells,
// lock the session or close a window with unsaved work.
func explainDesktop(name, argsJSON string) *Prohibition {
	if norm(name) != "desktop_keyboard" {
		return nil
	}
	var in desktopKeyboardInput
	if json.Unmarshal([]byte(argsJSON), &in) != nil {
		return nil
	}
	switch strings.ToLower(strings.TrimSpace(in.Action)) {
	case "type":
		return explainText(in.Text)
	case "key":
		return desktopChordRefusal(in.Keys)
	}
	return nil
}

// desktopChordRefusal refuses key chords that hand control to a surface yy
// cannot approve or that discard unsaved work.
func desktopChordRefusal(keys string) *Prohibition {
	mods := map[string]bool{}
	var key string
	for _, raw := range strings.Split(strings.ToLower(strings.TrimSpace(keys)), "+") {
		p := strings.TrimSpace(raw)
		switch p {
		case "":
		case "ctrl", "control":
			mods["ctrl"] = true
		case "alt":
			mods["alt"] = true
		case "shift":
			mods["shift"] = true
		case "win", "meta", "super":
			mods["win"] = true
		default:
			key = p
		}
	}
	switch {
	case mods["win"] && key == "r":
		return &Prohibition{
			Code:        "DESKTOP_RUN_DIALOG",
			Reason:      "Win+R 会打开系统「运行」对话框，之后输入的命令绕过了 yy 的审批与红线，无论谁批准都不能发送这个组合键。",
			Alternative: "需要运行程序或命令请直接用 bash / ssh 工具（会走审批与红线），或请用户自己按 Win+R。",
		}
	case mods["win"] && key == "l":
		return &Prohibition{
			Code:        "DESKTOP_LOCK_SESSION",
			Reason:      "Win+L 会锁定当前 Windows 会话，打断正在进行的操作，无论谁批准都不能发送这个组合键。",
			Alternative: "需要锁屏请用户自己操作；任务结束后可以让用户手动锁屏。",
		}
	case mods["alt"] && key == "f4":
		return &Prohibition{
			Code:        "DESKTOP_CLOSE_WINDOW",
			Reason:      "Alt+F4 会直接关闭前台窗口，可能丢失未保存的内容，无论谁批准都不能发送这个组合键。",
			Alternative: "需要关闭某个窗口时请先说明窗口与原因，由用户自己关闭；或用 desktop_windows 确认目标窗口后再操作。",
		}
	}
	return nil
}
