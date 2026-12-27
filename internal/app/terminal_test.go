package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"yy/internal/platform"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

// loadTerminalLib loads libghostty-vt, which the terminal plugin binds. In
// -short mode a missing library skips the test rather than downloading it.
func loadTerminalLib(t *testing.T) {
	t.Helper()
	// Not t.TempDir: Windows keeps a loaded DLL locked until the test
	// process exits, so its cleanup could never delete the file.
	dir, err := os.MkdirTemp("", "yy-terminal-lib-")
	if err != nil {
		t.Fatalf("terminal library: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path, err := platform.NativeLibraryPath(dir)
	if err != nil {
		t.Fatalf("terminal library: %v", err)
	}
	if path != "" {
		t.Setenv("MYGO_GHOSTTY_VT", path)
	}
	if err := terminal.Load(); err != nil {
		if testing.Short() {
			t.Skipf("terminal library not available: %v", err)
		}
		t.Fatalf("terminal: %v", err)
	}
}

// waitTerm makes frames until cond holds: a shell's output and the
// terminal's callbacks arrive on goroutines of their own.
func waitTerm(t *testing.T, tt *ui.Tester, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		tt.Frame()
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(15 * time.Millisecond)
	}
}

// tempProjectDir makes a folder for a project whose terminals start in it.
// It is not t.TempDir: Windows keeps a folder in use until the console
// host of a shell started there has gone, which can outlast the shell's
// own exit and so the test, so the folder is removed on a retry instead.
func tempProjectDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "yy-project-")
	if err != nil {
		t.Fatalf("project folder: %v", err)
	}
	t.Cleanup(func() {
		deadline := time.Now().Add(10 * time.Second)
		for {
			err := os.RemoveAll(dir)
			if err == nil || time.Now().After(deadline) {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
	})
	return dir
}

// waitClosed waits until a terminal's program has ended.
func waitClosed(t *testing.T, term *terminal.Terminal, what string) {
	t.Helper()
	select {
	case <-term.Done():
	case <-time.After(10 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
	}
}

// termEchoed reports whether text shows up twice in a terminal: in the
// echoed command line and in its output. The terminal wraps long lines, which
// breaks the echoed command across lines, so line breaks are dropped before
// counting.
func termEchoed(term *terminal.Terminal, text string) bool {
	joined := strings.NewReplacer("\r", "", "\n", "").Replace(term.Text())
	return strings.Count(joined, text) >= 2
}

// TestPanelTerminal opens the terminal from the panel's tab: the shell
// starts in the default workspace, runs what is typed, keeps running while
// another tab shows, and ends when its tab closes.
func TestPanelTerminal(t *testing.T) {
	isolateProfile(t)
	loadTerminalLib(t)
	a, tt := panelWindow(t, tabWeb)
	t.Cleanup(func() { a.closeTerminalsOnly() })
	tt.Frame()

	if err := tt.Click("Terminal"); err != nil {
		t.Fatal(err)
	}
	waitTerm(t, tt, "a terminal to open", func() bool { return len(a.terms.Peek()) == 1 })
	if got := a.panelTab.Peek(); got != tabTerm {
		t.Fatalf("the panel shows tab %d, want the terminal", got)
	}
	tab := a.terms.Peek()[0]
	wantDir := filepath.Join(homeDir(), ".yy", "workspace")
	if tab.dir != wantDir {
		t.Fatalf("terminal started in %q, want %q", tab.dir, wantDir)
	}
	term := tab.term

	// The shell runs and echoes what is typed.
	waitTerm(t, tt, "the shell's prompt", func() bool { return strings.TrimSpace(term.Text()) != "" })
	tt.Type("echo yy-terminal-ok")
	tt.Key(0, ui.KeyEnter)
	waitTerm(t, tt, "the command's output", func() bool {
		return termEchoed(term, "yy-terminal-ok")
	})

	// A file the shell writes lands in the chat's folder: the working
	// directory the terminal was given.
	marker := "yy-term-cwd-" + filepath.Base(t.TempDir()) + ".txt"
	tt.Type("echo ok > " + marker)
	tt.Key(0, ui.KeyEnter)
	waitTerm(t, tt, "the shell's working directory", func() bool {
		_, err := os.Stat(filepath.Join(wantDir, marker))
		return err == nil
	})

	// Another tab hides the terminal without ending its shell; coming back
	// shows the same terminal, still running.
	if err := tt.Click("Files"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.terms.Peek()) != 1 || tab.dead.Peek() {
		t.Fatal("hiding the terminal ended it")
	}
	if err := tt.Click("Terminal"); err != nil {
		t.Fatal(err)
	}
	waitTerm(t, tt, "the terminal to show again", func() bool {
		return a.panelTab.Peek() == tabTerm && a.termSel.Peek() == tab.id
	})
	tt.Type("echo yy-second-ok")
	tt.Key(0, ui.KeyEnter)
	waitTerm(t, tt, "a command after returning", func() bool {
		return termEchoed(term, "yy-second-ok")
	})

	// The program ending is noted on its tab.
	tt.Type("exit")
	tt.Key(0, ui.KeyEnter)
	waitTerm(t, tt, "the shell to exit", func() bool { return tab.dead.Peek() })
	waitClosed(t, term, "the shell to exit")

	// Closing the tab frees the terminal and leaves the empty panel.
	if err := tt.Click("Close terminal"); err != nil {
		t.Fatal(err)
	}
	waitTerm(t, tt, "the terminal tab to close", func() bool {
		return len(a.terms.Peek()) == 0 && a.termSel.Peek() == 0
	})
	waitTerm(t, tt, "the empty terminal panel", func() bool { return tt.HasText("No terminal open") })
}

// TestTerminalFollowsProject starts terminals in the folder of the chat on
// show, opens more as tabs, closes one without the other, and closes the
// rest when the chat is switched.
func TestTerminalFollowsProject(t *testing.T) {
	isolateProfile(t)
	loadTerminalLib(t)
	dir := tempProjectDir(t)
	a, tt := panelWindow(t, tabWeb)
	t.Cleanup(func() { a.closeTerminalsOnly() })

	p := a.newProject("proj", dir)
	a.cur.proj = p.id
	a.projID.Set(p.id)
	tt.Frame()

	if err := tt.Click("Terminal"); err != nil {
		t.Fatal(err)
	}
	waitTerm(t, tt, "a terminal in the project", func() bool { return len(a.terms.Peek()) == 1 })
	first := a.terms.Peek()[0]
	if first.dir != dir {
		t.Fatalf("terminal started in %q, want the project's folder %q", first.dir, dir)
	}

	if err := tt.Click("New terminal"); err != nil {
		t.Fatal(err)
	}
	waitTerm(t, tt, "a second terminal", func() bool { return len(a.terms.Peek()) == 2 })
	second := a.terms.Peek()[1]
	if second.dir != dir {
		t.Fatalf("second terminal started in %q, want %q", second.dir, dir)
	}
	if a.termSel.Peek() != second.id {
		t.Fatal("the new terminal is not the one on show")
	}

	// Closing the first tab ends its shell and leaves the second running.
	if err := tt.Click("Close terminal"); err != nil {
		t.Fatal(err)
	}
	waitTerm(t, tt, "the first terminal to close", func() bool { return len(a.terms.Peek()) == 1 })
	waitClosed(t, first.term, "the closed terminal's shell")
	if a.terms.Peek()[0] != second || a.termSel.Peek() != second.id {
		t.Fatal("the remaining terminal did not take over")
	}
	if second.dead.Peek() {
		t.Fatal("closing one terminal ended the other")
	}

	// Switching chats closes the terminals of the chat left behind.
	other := a.newConversation()
	a.openConversation(other)
	waitClosed(t, second.term, "the terminal of the chat left behind")
	if len(a.terms.Peek()) != 0 || a.termSel.Peek() != 0 {
		t.Fatalf("terminals left after switching chats: %d", len(a.terms.Peek()))
	}
}

// TestTerminalBadCommand reports a program that cannot start, leaving the
// panel's terminals as they were.
func TestTerminalBadCommand(t *testing.T) {
	isolateProfile(t)
	loadTerminalLib(t)
	a, tt := panelWindow(t, tabWeb)
	t.Cleanup(func() { a.closeTerminalsOnly() })
	tt.Frame()

	if _, err := a.startTerminal(t.TempDir(), []string{"yy-no-such-program-xyz"}); err == nil {
		t.Fatal("a terminal started with no program")
	}
	if len(a.terms.Peek()) != 0 {
		t.Fatalf("a failed terminal was added: %d", len(a.terms.Peek()))
	}
}

// TestTerminalFontPicksNerdFont gives a terminal a Nerd Font the system
// has, so prompts with icons show them, and the system's monospaced fonts
// when it has none.
func TestTerminalFontPicksNerdFont(t *testing.T) {
	families := []ui.FontFamily{
		{Name: "Cascadia Mono", Monospaced: true},
		{Name: "JetBrainsMono Nerd Font", Monospaced: true},
		{Name: "JetBrainsMono Nerd Font Mono", Monospaced: true},
		{Name: "JetBrainsMono Nerd Font Propo", Monospaced: true},
	}
	if got, want := pickTerminalFontFrom(families), "JetBrainsMono Nerd Font Mono, "+fallbackTerminalFonts; got != want {
		t.Fatalf("picked %q, want %q", got, want)
	}
	// Without a Mono variant the plain one is used, never the proportional.
	families = []ui.FontFamily{
		{Name: "MesloLGL Nerd Font Propo", Monospaced: true},
		{Name: "MesloLGL Nerd Font", Monospaced: true},
	}
	if got, want := pickTerminalFontFrom(families), "MesloLGL Nerd Font, "+fallbackTerminalFonts; got != want {
		t.Fatalf("picked %q, want %q", got, want)
	}
	// Without any Nerd Font the fallback families are used.
	if got := pickTerminalFontFrom([]ui.FontFamily{{Name: "Consolas", Monospaced: true}}); got != fallbackTerminalFonts {
		t.Fatalf("picked %q, want %q", got, fallbackTerminalFonts)
	}

	t.Setenv("YY_TERMINAL_FONT", "JetBrains Mono, monospace")
	if got := terminalFont().Family; got != "JetBrains Mono, monospace" {
		t.Fatalf("YY_TERMINAL_FONT gave %q", got)
	}
}
