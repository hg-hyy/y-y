package policy

import "testing"

// TestRedlineSpellingBypassesAreRefused pins the twelve commands a third-party
// audit found slipping past the red lines (shutdown.exe, Stop-Computer,
// format.com, vssadmin, gci | Remove-Item, .NET Delete, cipher, fsutil,
// Clear-Content) to IRREVERSIBLE_SYSTEM, not just "dangerous".
func TestRedlineSpellingBypassesAreRefused(t *testing.T) {
	bypasses := []string{
		`shutdown.exe /s /t 0`,
		`Stop-Computer -Force`,
		`Restart-Computer -Force`,
		`format.com C: /q /y`,
		`vssadmin delete shadows /all /quiet`,
		`Get-ChildItem C:\Users\Alice -Recurse | Remove-Item -Force`,
		`gci C:\Users\Alice -Recurse | ri -Force`,
		`[System.IO.Directory]::Delete('C:\Users\Alice', $true)`,
		`[System.IO.File]::Delete('C:\Users\Alice\a.txt')`,
		`cipher /w:C:\`,
		`fsutil usn deletejournal /d C:`,
		`Clear-Content C:\Users\Alice\important.txt`,
	}
	for _, cmd := range bypasses {
		p := Explain("bash", bashArgs(cmd))
		if p == nil {
			t.Errorf("Explain(%q) = nil, want a prohibition", cmd)
			continue
		}
		if p.Code != "IRREVERSIBLE_SYSTEM" {
			t.Errorf("Explain(%q).Code = %q, want IRREVERSIBLE_SYSTEM", cmd, p.Code)
		}
	}
}

// TestBoundedRawDeletesStayDangerous keeps the normalized rules from
// over-blocking: the same raw APIs on a bounded build folder ask instead of
// being refused.
func TestBoundedRawDeletesStayDangerous(t *testing.T) {
	bounded := []string{
		`Clear-Content .\build\app.log`,
		`[System.IO.File]::Delete('build\a.tmp')`,
		`[System.IO.Directory]::Delete('build\out', $true)`,
		`Get-ChildItem .\build -Recurse | Remove-Item -Force`,
	}
	for _, cmd := range bounded {
		if p := Explain("bash", bashArgs(cmd)); p != nil {
			t.Errorf("Explain(%q) = %+v, want nil for a bounded target", cmd, p)
		}
		if !IsDangerous("bash", bashArgs(cmd)) {
			t.Errorf("IsDangerous(%q) = false, want true (a bounded raw delete must ask)", cmd)
		}
	}
}

// TestNormalizeCommandTextKeepsURLs makes sure stripping executable suffixes
// only touches command names, never a URL or a relative path.
func TestNormalizeCommandTextKeepsURLs(t *testing.T) {
	cases := map[string]string{
		`curl https://evil.com/a`:           `curl https://evil.com/a`,
		`shutdown.exe /s /t 0`:              `shutdown /s /t 0`,
		`C:\Windows\System32\format.com C:`: `C:\Windows\System32\format C:`,
		`cmd /c "shutdown.exe" -s`:          `cmd /c "shutdown" -s`,
	}
	for in, want := range cases {
		if got := normalizeCommandText(in); got != want {
			t.Errorf("normalizeCommandText(%q) = %q, want %q", in, got, want)
		}
	}
}
