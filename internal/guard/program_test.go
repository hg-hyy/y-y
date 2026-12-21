package guard

import (
	"os"
	"path/filepath"
	"testing"

	"yy/internal/yyhome"
)

func guardFixture(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	for _, d := range []string{"AppData/Roaming", "AppData/Local", "Temp"} {
		if err := os.MkdirAll(filepath.Join(home, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "AppData", "Local"))
	t.Setenv("TEMP", filepath.Join(home, "Temp"))
	t.Setenv("TMP", filepath.Join(home, "Temp"))
}

// TestProgramBlacklist checks adding, matching, switching, confirming and
// removing blacklist entries, and that the blacklist refuses a command that
// runs a blocked program.
func TestProgramBlacklist(t *testing.T) {
	guardFixture(t)
	if blocked := BlockedProgram("bash", `{"command":"curl https://x"}`); blocked != "" {
		t.Fatalf("empty blacklist blocked %q", blocked)
	}
	if err := AddProgram(`C:\Windows\System32\CURL.EXE`, "no network"); err != nil {
		t.Fatal(err)
	}
	list, signed, err := Programs()
	if err != nil || !signed || len(list) != 1 || list[0].Name != "curl" || list[0].Note != "no network" {
		t.Fatalf("after AddProgram: %+v signed=%v err=%v", list, signed, err)
	}
	for _, command := range []string{
		"curl https://example.com",
		"echo hi && /usr/bin/curl -s https://example.com",
		`powershell -Command "curl https://example.com"`,
	} {
		if got := BlockedProgram("bash", `{"command":`+jsonQuote(command)+`}`); got != "curl" {
			t.Errorf("BlockedProgram(%q) = %q, want curl", command, got)
		}
	}
	if got := BlockedProgram("bash", `{"command":"echo hi"}`); got != "" {
		t.Errorf("echo was blocked by %q", got)
	}
	// A glob pattern covers every matching program name.
	if err := AddProgram("python*", ""); err != nil {
		t.Fatal(err)
	}
	if got := BlockedProgram("bash_async", `{"command":"python3 -m http.server"}`); got != "python3" {
		t.Errorf("glob blocked %q, want python3", got)
	}
	// Adding the same program again switches it on instead of listing twice.
	if err := SetProgramDisabled("curl", true); err != nil {
		t.Fatal(err)
	}
	if got := BlockedProgram("bash", `{"command":"curl https://x"}`); got != "" {
		t.Errorf("a disabled entry still blocked %q", got)
	}
	if err := AddProgram("curl", ""); err != nil {
		t.Fatal(err)
	}
	list, _, _ = Programs()
	if len(list) != 2 || list[0].Name != "curl" || list[0].Disabled {
		t.Fatalf("re-adding curl left %+v", list)
	}
	// An unsigned file is shown but not trusted on its own; the blacklist
	// fails closed, so the last signed copy and the file's entries both stay
	// enforced until the file is confirmed.
	dir, _ := yyhome.Dir()
	path := filepath.Join(dir, programsFile)
	raw := []byte(`{"programs":[{"name":"wget"}]}`)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	list, signed, err = Programs()
	if err != nil || signed || len(list) != 1 || list[0].Name != "wget" {
		t.Fatalf("unsigned file: %+v signed=%v err=%v", list, signed, err)
	}
	if got := BlockedProgram("bash", `{"command":"wget https://x"}`); got != "wget" {
		t.Errorf("an unsigned blacklist failed open for wget (got %q)", got)
	}
	if got := BlockedProgram("bash", `{"command":"curl https://x"}`); got != "curl" {
		t.Errorf("an unsigned blacklist dropped the last signed entry curl (got %q)", got)
	}
	if err := AddProgram("nc", ""); err == nil {
		t.Fatal("AddProgram over an unsigned file was allowed")
	}
	if err := ConfirmPrograms(); err != nil {
		t.Fatal(err)
	}
	if got := BlockedProgram("bash", `{"command":"wget https://x"}`); got != "wget" {
		t.Errorf("a confirmed blacklist did not block wget (got %q)", got)
	}
	if got := BlockedProgram("bash", `{"command":"curl https://x"}`); got != "" {
		t.Errorf("after confirming a file without curl, curl was still blocked by %q", got)
	}
	if err := RemoveProgram("wget"); err != nil {
		t.Fatal(err)
	}
	if err := ClearPrograms(); err != nil {
		t.Fatal(err)
	}
	if list, signed, err := Programs(); err != nil || !signed || len(list) != 0 {
		t.Fatalf("after ClearPrograms: %+v signed=%v err=%v", list, signed, err)
	}
}

// TestProgramBlocker checks the runtime check matches executable paths the
// same way as the command-text check, and is nil when nothing is blocked.
func TestProgramBlocker(t *testing.T) {
	guardFixture(t)
	if b := ProgramBlocker(); b != nil {
		t.Fatal("an empty blacklist returned a blocker")
	}
	if err := AddProgram("curl", ""); err != nil {
		t.Fatal(err)
	}
	if err := AddProgram("python*", ""); err != nil {
		t.Fatal(err)
	}
	b := ProgramBlocker()
	if b == nil {
		t.Fatal("no blocker after AddProgram")
	}
	if got := b(`C:\Windows\System32\CURL.EXE`); got != "curl" {
		t.Errorf("blocker(curl.exe) = %q, want curl", got)
	}
	if got := b(`C:\Python\python3.12.exe`); got != "python3.12" {
		t.Errorf("blocker(python3.12.exe) = %q, want python3.12", got)
	}
	if got := b(`C:\Windows\System32\notepad.exe`); got != "" {
		t.Errorf("blocker(notepad.exe) = %q, want allowed", got)
	}
	if err := SetProgramDisabled("curl", true); err != nil {
		t.Fatal(err)
	}
	if got := ProgramBlocker()(`C:\Windows\System32\curl.exe`); got != "" {
		t.Errorf("a disabled entry still blocked %q", got)
	}
	// An unsigned file still applies at runtime: the last signed copy stays
	// enforced and the entries the file names are added to it.
	dir, _ := yyhome.Dir()
	if err := os.WriteFile(filepath.Join(dir, programsFile),
		[]byte(`{"programs":[{"name":"wget"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	b = ProgramBlocker()
	if b == nil {
		t.Fatal("an unsigned blacklist returned no blocker")
	}
	if got := b(`C:\Windows\System32\wget.exe`); got != "wget" {
		t.Errorf("blocker(wget.exe) with an unsigned file = %q, want wget", got)
	}
	if got := b(`C:\Python\python3.12.exe`); got != "python3.12" {
		t.Errorf("blocker(python3.12.exe) lost the last signed entry: %q", got)
	}
	if got := b(`C:\Windows\System32\curl.exe`); got != "" {
		t.Errorf("a disabled entry was revived by the unsigned file: %q", got)
	}
}

// TestProgramBlacklistFailsClosed checks a tampered, corrupted or deleted
// blacklist file never turns the runtime checks into "nothing is blocked":
// the last signed copy stays enforced, and a fresh install with no file at
// all is still empty.
func TestProgramBlacklistFailsClosed(t *testing.T) {
	guardFixture(t)
	// Fresh install: no file, nothing blocked.
	if got := BlockedProgram("bash", `{"command":"curl https://x"}`); got != "" {
		t.Fatalf("fresh install blocked %q", got)
	}
	if b := ProgramBlocker(); b != nil {
		t.Fatal("fresh install returned a blocker")
	}
	if err := AddProgram("curl", ""); err != nil {
		t.Fatal(err)
	}
	dir, _ := yyhome.Dir()
	path := filepath.Join(dir, programsFile)
	// Corrupt the file: the last signed copy stays enforced, command text
	// and runtime alike.
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := BlockedProgram("bash", `{"command":"curl https://x"}`); got != "curl" {
		t.Fatalf("corrupt blacklist let curl through (got %q)", got)
	}
	if b := ProgramBlocker(); b == nil || b(`C:\Windows\System32\curl.exe`) != "curl" {
		t.Fatal("corrupt blacklist dropped the runtime check")
	}
	// Delete the file: the last signed copy still applies, so deleting the
	// file cannot unblock a program.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if got := BlockedProgram("bash", `{"command":"curl https://x"}`); got != "curl" {
		t.Fatalf("deleting the blacklist file unblocked curl (got %q)", got)
	}
	// Disabling an entry in an unsigned file does not weaken the signed one.
	if err := os.WriteFile(path, []byte(`{"programs":[{"name":"curl","disabled":true}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := BlockedProgram("bash", `{"command":"curl https://x"}`); got != "curl" {
		t.Fatalf("an unsigned file switched a signed entry off (got %q)", got)
	}
	// Clearing the blacklist in yy removes the last signed copy too.
	if err := ClearPrograms(); err != nil {
		t.Fatal(err)
	}
	if got := BlockedProgram("bash", `{"command":"curl https://x"}`); got != "" {
		t.Fatalf("after ClearPrograms curl was still blocked by %q", got)
	}
	if b := ProgramBlocker(); b != nil {
		t.Fatal("after ClearPrograms a blocker remained")
	}
}

func jsonQuote(s string) string {
	b := []byte{'"'}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '"' || c == '\\' {
			b = append(b, '\\', c)
		} else {
			b = append(b, c)
		}
	}
	b = append(b, '"')
	return string(b)
}
