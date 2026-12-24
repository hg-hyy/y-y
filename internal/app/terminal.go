package app

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"yy/internal/tools"
	"yy/internal/ui/kit"

	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// terminalTab is one terminal of the panel: the shell it runs, the folder
// it started in, its name, and whether the program has ended.
type terminalTab struct {
	id       int
	term     *terminal.Terminal
	dir      string
	title    *ui.Signal[string]
	dead     *ui.Signal[bool]
	exitCode int
}

// termPanel is the panel's terminal: a tab for each terminal open, and the
// one on show. Terminals belong to the chat on show: switching or deleting
// the chat closes them, so no shell outlives the chat it was opened in.
func (a *app) termPanel() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(36), s.Align(s.Center), s.Gap(1),
			s.Padding(0, 5)).Children(func() {
			ui.For(a.terms, func(t *terminalTab) int { return t.id }, func(t *terminalTab) {
				a.termTabRow(t)
			})
			ui.Spacer()
			a.iconButton(tr("New SSH terminal", "新建 SSH 终端"), kit.WebIcon, a.openSSHTerminalDialog)
			a.iconButton(tr("New terminal", "新建终端"), kit.AddIcon, a.newTerminal)
		})
		ui.Box().Style(s.Height(1), s.Background(fgLine))
		ui.Show(func() bool { return a.termNote.Get() != "" }, func() {
			ui.Text(func() string { return a.termNote.Get() }).
				Style(s.FontSize(11.5), s.TextColor(fgDanger), s.MaxLines(4), s.Padding(8, 10))
		}, nil)
		ui.Show(func() bool { return len(a.terms.Get()) == 0 }, func() {
			a.termEmpty()
		}, func() {
			ui.For(a.terms, func(t *terminalTab) int { return t.id }, func(t *terminalTab) {
				ui.Show(func() bool { return a.termSel.Get() == t.id }, func() {
					a.termBody(t)
				}, nil)
			})
		})
	})
}

// termEmpty is what the terminal panel shows before one is open.
func (a *app) termEmpty() {
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(20)).Children(func() {
		ui.Icon(kit.TerminalIcon).Style(s.FontSize(22), s.TextColor(fgFaint))
		ui.Text(tr("No terminal open", "未打开终端")).Style(s.FontSize(12), s.TextColor(fgMuted))
		ui.Text(tr("It starts in the chat's folder, and runs what you type as you, outside the agent's approval.", "终端会在当前聊天的目录中启动，以你的身份运行输入的命令，不经过 Agent 的审批。")).
			Style(s.FontSize(11), s.TextColor(fgFaint), s.MaxLines(3))
		ui.Button(tr("Open a terminal", "打开终端")).OnClick(a.newTerminal)
	})
}

// termTabRow is one terminal's tab: its name, and the button that closes it.
func (a *app) termTabRow(t *terminalTab) {
	active := func() bool { return a.termSel.Get() == t.id }
	ui.Row().Style(s.Align(s.Center), s.Radius(7),
		s.Background(func() s.Color {
			if active() {
				return bgFieldHover
			}
			return s.Transparent
		})).Children(func() {
		ui.ButtonBase().Label(func() string { return t.title.Get() }).
			Tooltip(func() string { return a.termTooltip(t) }).
			OnClick(func() { a.selectTerminal(t) }).
			Style(s.Height(26), s.Padding(0, 8), s.Radius(7), s.Cursor(s.CursorPointer),
				s.Hover(s.Background(bgField))).
			Children(func() {
				ui.Text(func() string { return oneLineText(t.title.Get(), 16) }).
					Style(s.FontSize(11.5), s.MaxLines(1), s.TextColor(func() s.Color {
						if active() {
							return fgText
						}
						return fgMuted
					}))
			})
		ui.ButtonBase().Label(tr("Close terminal", "关闭终端")).Tooltip(tr("Close terminal", "关闭终端")).
			OnClick(func() { a.closeTerminal(t) }).
			Style(s.Width(22), s.Height(22), s.Radius(6), s.Cursor(s.CursorPointer),
				s.Hover(s.Background(bgField))).
			Children(func() { ui.Icon(kit.CloseIcon).Style(s.FontSize(11), s.TextColor(fgMuted)) })
	})
}

// termTooltip names a terminal, where it runs, and how its program ended
// when it has.
func (a *app) termTooltip(t *terminalTab) string {
	if t.dead.Peek() {
		return fmt.Sprintf(tr("%s · exited (%d) · %s", "%s · 已退出（%d） · %s"), t.title.Peek(), t.exitCode, t.dir)
	}
	return fmt.Sprintf("%s · %s", t.title.Peek(), t.dir)
}

// termBody shows one terminal in the panel. A terminal shows in one view at
// a time: leaving the tab takes its view down and keeps the shell running,
// and coming back makes the view again.
func (a *app) termBody(t *terminalTab) {
	el := terminal.View(t.term).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0))
	if a.focusTerm == t.id {
		a.focusTerm = 0
		el.Focus()
	}
}

// showTerminal brings the panel up on its terminal tab, starting a shell
// when none is open.
func (a *app) showTerminal() {
	a.panel.Set(true)
	if len(a.terms.Peek()) == 0 {
		a.newTerminal()
		return
	}
	if a.termSel.Peek() == 0 {
		a.termSel.Set(a.terms.Peek()[0].id)
	}
	a.focusTerm = a.termSel.Peek()
	a.panelTab.Set(tabTerm)
}

// selectTerminal shows another terminal of the panel, giving it the
// keyboard.
func (a *app) selectTerminal(t *terminalTab) {
	if t == nil || a.termSel.Peek() == t.id {
		return
	}
	a.focusTerm = t.id
	a.termSel.Set(t.id)
}

// terminalDir is where a new terminal starts: the folder of the chat on
// show, a project's folder or the default workspace, and the default
// workspace when that folder cannot be found.
func (a *app) terminalDir() string {
	dir := a.chatDir(a.cur)
	if st, err := os.Stat(dir); err == nil && st.IsDir() {
		return dir
	}
	if ws := defaultWorkspace(); ws != "" {
		return ws
	}
	// The terminal is the person's own shell, not a model tool: when the
	// default workspace cannot be made it still opens, in the home folder.
	return homeDir()
}

// newTerminal opens a terminal in the folder of the chat on show.
func (a *app) newTerminal() {
	dir := a.terminalDir()
	if _, err := a.startTerminal(dir, nil); err != nil {
		a.termNote.Set(tr("The terminal could not start: ", "终端无法启动：") + err.Error())
		if a.c != nil {
			a.c.Toast(tr("The terminal could not start", "终端无法启动"))
		}
		return
	}
	a.panel.Set(true)
	a.panelTab.Set(tabTerm)
}

// startTerminal makes a terminal in dir, running command or, when it is
// nil, the user's shell, and puts it on show. Its callbacks run on the
// terminal's goroutine, so they post their changes to the window.
func (a *app) startTerminal(dir string, command []string) (*terminalTab, error) {
	if len(command) == 0 {
		// Prefer PowerShell 7 (found on PATH or in its install folders) over
		// the terminal plugin's own lookup, which only checks PATH.
		if sh, err := tools.FindShell("pwsh"); err == nil {
			command = []string{sh.Path}
		}
	}
	a.termSeq++
	tab := &terminalTab{
		id:    a.termSeq,
		dir:   dir,
		title: ui.NewSignal(fmt.Sprintf(tr("Terminal %d", "终端 %d"), a.termSeq)),
		dead:  ui.NewSignal(false),
	}
	term, err := terminal.New(terminal.Options{
		Command: command,
		Dir:     dir,
		Font:    terminalFont(),
		OnTitle: func(title string) {
			title = strings.Join(strings.Fields(title), " ")
			if title == "" {
				return
			}
			a.post(func() { tab.title.Set(title) })
		},
		OnExit: func(code int) {
			a.post(func() {
				tab.exitCode = code
				tab.dead.Set(true)
			})
		},
	})
	if err != nil {
		a.termSeq--
		return nil, err
	}
	tab.term = term
	a.terms.Update(func(ts []*terminalTab) []*terminalTab { return append(ts, tab) })
	a.focusTerm = tab.id
	a.termSel.Set(tab.id)
	a.termNote.Set("")
	return tab, nil
}

// closeTerminal ends a terminal's program, frees it, and takes its tab
// away, showing the nearest terminal left.
func (a *app) closeTerminal(t *terminalTab) {
	if t == nil {
		return
	}
	ts := a.terms.Peek()
	idx := -1
	for i, x := range ts {
		if x == t {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	if t.term != nil {
		_ = t.term.Close()
	}
	rest := make([]*terminalTab, 0, len(ts)-1)
	rest = append(rest, ts[:idx]...)
	rest = append(rest, ts[idx+1:]...)
	a.terms.Set(rest)
	if a.termSel.Peek() != t.id {
		return
	}
	if len(rest) == 0 {
		a.termSel.Set(0)
		return
	}
	if idx >= len(rest) {
		idx = len(rest) - 1
	}
	a.focusTerm = rest[idx].id
	a.termSel.Set(rest[idx].id)
}

// closeTerminalsOnly ends every terminal's program without touching the
// window's state, for the paths that leave the window: a quit, a closing
// window, or the process returning from its run.
func (a *app) closeTerminalsOnly() {
	for _, t := range a.terms.Peek() {
		if t.term != nil {
			_ = t.term.Close()
		}
	}
}

// closeAllTerminals ends every terminal and clears the panel, for a chat
// that is switched or deleted.
func (a *app) closeAllTerminals() {
	a.closeTerminalsOnly()
	if len(a.terms.Peek()) > 0 {
		a.terms.Set(nil)
	}
	if a.termSel.Peek() != 0 {
		a.termSel.Set(0)
	}
	if a.termNote.Peek() != "" {
		a.termNote.Set("")
	}
	a.focusTerm = 0
}

// fallbackTerminalFonts are the families a terminal draws with when the
// system has no Nerd Font: the system's monospaced fonts, in the order
// Windows keeps them, and the generic last.
const fallbackTerminalFonts = "Cascadia Mono, Consolas, Courier New, monospace"

// terminalFont is the font a terminal draws with: a Nerd Font the system
// has, so that prompts with icons (oh-my-posh, Starship, Powerlevel10k and
// the like) show their glyphs, and the system's monospaced font when it
// has none. YY_TERMINAL_FONT, a comma-separated list as s.Font takes it,
// picks the families instead.
func terminalFont() terminal.Font {
	if f := strings.TrimSpace(os.Getenv("YY_TERMINAL_FONT")); f != "" {
		return terminal.Font{Family: f, Size: 13}
	}
	return terminal.Font{Family: terminalFontFamily(), Size: 13}
}

var (
	terminalFontOnce     sync.Once
	terminalFontFamilies string
)

// terminalFontFamily returns the families of terminalFont, found once.
func terminalFontFamily() string {
	terminalFontOnce.Do(func() {
		terminalFontFamilies = pickTerminalFont()
	})
	return terminalFontFamilies
}

// pickTerminalFont is the first installed Nerd Font, preferring its Mono
// variant whose icons take one cell, with the fallback families after it.
func pickTerminalFont() string {
	return pickTerminalFontFrom(ui.FontFamilies())
}

// pickTerminalFontFrom is pickTerminalFont over a list of families.
func pickTerminalFontFrom(families []ui.FontFamily) string {
	var mono, plain string
	for _, f := range families {
		name := f.Name
		lower := strings.ToLower(name)
		if !strings.Contains(lower, "nerd font") || strings.Contains(lower, "propo") {
			continue
		}
		if strings.Contains(lower, "nerd font mono") {
			if mono == "" {
				mono = name
			}
			continue
		}
		if plain == "" {
			plain = name
		}
	}
	switch {
	case mono != "":
		return mono + ", " + fallbackTerminalFonts
	case plain != "":
		return plain + ", " + fallbackTerminalFonts
	}
	return fallbackTerminalFonts
}
