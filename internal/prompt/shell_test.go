package prompt

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// TestShellNotePowerShell locks the merged PowerShell rules: one note for
// Windows PowerShell 5.1 and pwsh 7, within 900 characters, naming the
// differences that were measured on Windows 10 (docs/_archive/implemented/2026-12-23-powershell-agent-pitfalls.md).
// Both shells get the same block on purpose: the clauses that only apply to
// 5.1 are labelled, and splitting the note per shell would save at most 135
// of the ~2,400 characters the instructions already send (see the pitfalls
// doc §7) while doubling the embedded text and its tests.
func TestShellNotePowerShell(t *testing.T) {
	note := ShellNote("pwsh")
	if note == "" {
		t.Fatal("ShellNote(pwsh) is empty")
	}
	if n := utf8.RuneCountInString(note); n > 900 {
		t.Errorf("PowerShell note is %d characters, over 900", n)
	}
	for _, name := range []string{"pwsh", "powershell.exe", "PowerShell", " powershell "} {
		if got := ShellNote(name); got != note {
			t.Errorf("ShellNote(%q) differs from the pwsh note", name)
		}
	}
	for _, want := range []string{
		"PowerShell rules",
		"Windows PowerShell 5.1", "pwsh 7",
		"use cmdlets directly", "never wrap in powershell.exe", "5.1 reads UTF-8 as ANSI",
		"no `&&`/`||` in 5.1",
		"curl.exe", "where.exe", "Invoke-WebRequest/Set-Content", "-UseBasicParsing", "cmdlet aliases in both",
		"write_file/edit_file", "not `>` or Out-File", "UTF-16LE",
		"-LiteralPath", "-eq", "ConvertTo-Json needs -Depth 10",
		"$LASTEXITCODE", "Start-Process returns early", "Read-Host",
		"ErrorActionPreference='Stop'", "throws on native stderr; pwsh 7 does not",
	} {
		if !strings.Contains(note, want) {
			t.Errorf("PowerShell note is missing %q:\n%s", want, note)
		}
	}
}

// TestShellNoteOtherShells checks shells without a note get none, so the
// instructions stay exactly the default ones.
func TestShellNoteOtherShells(t *testing.T) {
	for _, name := range []string{"", "bash", "sh", "zsh", "cmd", "git-bash", "fish"} {
		if note := ShellNote(name); note != "" {
			t.Errorf("ShellNote(%q) = %q, want empty", name, note)
		}
	}
}
