package prompt

import (
	_ "embed"
	"strings"

	"yy/internal/packed"
)

// powerShellNoteMD is the PowerShell rules appended to the system
// instructions when the bash tool runs in Windows PowerShell 5.1 or
// pwsh 7. It lives as text next to this file so it can be edited without
// touching Go code, and is embedded gzip-compressed at build time (run
// scripts/pack_text.py after editing it).
//
//go:embed shell_powershell.md.gz
var powerShellNoteGZ []byte

var powerShellNoteMD = packed.Text("shell_powershell.md.gz", powerShellNoteGZ)

// ShellNote returns the shell rules appended to the instructions for the
// shell commands run in (tools.Shell.Name: "pwsh", "powershell.exe",
// "bash", ...). It is empty for bash and other shells, so the default
// prompt there stays as it was.
//
// The PowerShell note folds Windows PowerShell 5.1 and PowerShell 7 into
// one block and marks where they differ, because yy picks either shell
// (tools.FindShell) and both are installed side by side. The rules were
// measured on Windows 10 (docs/_archive/implemented/2026-12-23-powershell-agent-pitfalls.md).
// It stays within 900 characters.
func ShellNote(shell string) string {
	switch strings.ToLower(strings.TrimSpace(shell)) {
	case "pwsh", "powershell", "powershell.exe":
		return strings.TrimRight(strings.ReplaceAll(powerShellNoteMD, "\r\n", "\n"), "\n")
	}
	return ""
}
