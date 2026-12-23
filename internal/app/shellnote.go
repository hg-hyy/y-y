package app

import "yy/internal/prompt"

// withShellNote appends the active shell's rules to the runtime description:
// PowerShell 5.1 and pwsh 7 get a compact note on syntax and escaping, bash
// gets none, so the default prompt stays unchanged for other shells.
func (a *app) withShellNote(text string) string {
	sh, err := a.shell()
	if err != nil {
		return text
	}
	note := prompt.ShellNote(sh.Name)
	if note == "" {
		return text
	}
	return text + "\n\n" + note
}
