//go:build windows

package ossandbox

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// sandboxed runs a batch script through Prepare and returns its combined
// output and error.
func sandboxed(t *testing.T, dir string, script string) (string, error) {
	t.Helper()
	batch := filepath.Join(t.TempDir(), "run.cmd")
	if err := os.WriteFile(batch, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("cmd.exe", "/d", "/s", "/c", batch)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	release, err := Prepare(cmd, Spec{Writable: []string{dir}})
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	out, runErr := cmd.CombinedOutput()
	release()
	return string(out), runErr
}

func TestProbePasses(t *testing.T) {
	if !Supported() {
		t.Fatal("Supported() is false on Windows")
	}
	dir := t.TempDir()
	if err := Probe(Spec{Writable: []string{dir}}); err != nil {
		t.Fatalf("Probe: %v", err)
	}
}

func TestProbeFailsClosedOutsideHome(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skipf("no home folder: %v", err)
	}
	// The probe needs a folder outside the writable set; when the writable
	// set covers the home folder it refuses instead of pretending to check.
	if err := Probe(Spec{Writable: []string{home}}); err == nil {
		t.Fatal("Probe passed with the home folder as the writable folder")
	}
}

// TestPrepareRefusesProtectedWritable checks a protected folder is refused
// before any Low label is applied or a token is attached, so a project that
// is the home folder or ~/.yy cannot turn yy's own files Low.
func TestPrepareRefusesProtectedWritable(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		t.Skip("no home folder")
	}
	for _, dir := range []string{home, filepath.Join(home, ".yy")} {
		cmd := exec.Command("cmd.exe")
		_, err := Prepare(cmd, Spec{Writable: []string{dir}})
		if !errors.Is(err, ErrProtectedWritable) {
			t.Errorf("Prepare(%s) = %v, want ErrProtectedWritable", dir, err)
		}
		if cmd.SysProcAttr != nil && cmd.SysProcAttr.Token != 0 {
			t.Errorf("Prepare(%s) attached a token despite refusing", dir)
		}
	}
}

// TestPrepareRefusesOwnProgramFolder checks the folder holding the running
// program (and any folder above it) is refused before the Low label is
// applied: Windows starts a program whose file is labeled Low at low
// integrity, so labeling that folder Low would make the next launch of yy
// come up at low integrity and leave every file built beside it Low too. The
// path is taken from os.Executable here, not from ownProgramDirs, so the
// check still fails if the helper stops reporting the folder.
func TestPrepareRefusesOwnProgramFolder(t *testing.T) {
	exe, err := os.Executable()
	if err != nil || exe == "" {
		t.Skip("no executable path")
	}
	dir := filepath.Dir(filepath.Clean(exe))
	for _, candidate := range []string{dir, filepath.Dir(dir)} {
		cmd := exec.Command("cmd.exe")
		_, err := Prepare(cmd, Spec{Writable: []string{candidate}})
		if !errors.Is(err, ErrProtectedWritable) {
			t.Errorf("Prepare(%s) = %v, want ErrProtectedWritable", candidate, err)
		}
		if cmd.SysProcAttr != nil && cmd.SysProcAttr.Token != 0 {
			t.Errorf("Prepare(%s) attached a token despite refusing", candidate)
		}
	}
	sub := filepath.Join(dir, "build")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Skipf("cannot make a subfolder of the program folder: %v", err)
	}
	defer os.Remove(sub)
	if err := checkWritable([]string{sub}); err != nil {
		t.Errorf("checkWritable(%s) = %v, want nil: only the program's own folder and its parents are refused", sub, err)
	}
}

// TestPrepareRefusesJunctionToHome checks a junction pointing at the home
// folder is refused like the folder itself.
func TestPrepareRefusesJunctionToHome(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		t.Skip("no home folder")
	}
	link := filepath.Join(t.TempDir(), "home-link")
	if out, err := exec.Command("cmd.exe", "/c", "mklink", "/J", link, home).CombinedOutput(); err != nil {
		t.Skipf("could not make a junction: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	defer os.Remove(link)
	cmd := exec.Command("cmd.exe")
	if _, err := Prepare(cmd, Spec{Writable: []string{link}}); !errors.Is(err, ErrProtectedWritable) {
		t.Fatalf("Prepare(junction to home) = %v, want ErrProtectedWritable", err)
	}
}

// TestProtectedRootsResolveLinksToHome checks the home folder is protected
// under both its link spelling and the real path it leads to: a short 8.3
// USERPROFILE or a junctioned home must not let a writable folder spelled
// with the long path slip past the check.
func TestProtectedRootsResolveLinksToHome(t *testing.T) {
	realHome := t.TempDir()
	link := filepath.Join(t.TempDir(), "home-link")
	if out, err := exec.Command("cmd.exe", "/c", "mklink", "/J", link, realHome).CombinedOutput(); err != nil {
		t.Skipf("could not make a junction: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	defer os.Remove(link)
	t.Setenv("USERPROFILE", link)
	t.Setenv("HOME", link)
	t.Setenv("LOCALAPPDATA", t.TempDir())
	// A writable folder speaking the real (long) home path must still be
	// refused while USERPROFILE names that home through a link/short name.
	if err := checkWritable([]string{realHome}); !errors.Is(err, ErrProtectedWritable) {
		t.Fatalf("checkWritable(%s) with home behind a link = %v, want ErrProtectedWritable", realHome, err)
	}
}

func TestPrepareRejectsBadInput(t *testing.T) {
	if _, err := Prepare(nil, Spec{Writable: []string{t.TempDir()}}); err == nil {
		t.Fatal("Prepare(nil) succeeded")
	}
	cmd := exec.Command("cmd.exe")
	if _, err := Prepare(cmd, Spec{}); err != ErrNoWritable {
		t.Fatalf("Prepare with no writable folder = %v, want ErrNoWritable", err)
	}
	file := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Prepare(exec.Command("cmd.exe"), Spec{Writable: []string{file}}); err == nil {
		t.Fatal("Prepare accepted a file as a writable folder")
	}
}

func TestPrepareDropsCreateNoWindow(t *testing.T) {
	cmd := exec.Command("cmd.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow | detachedProcess}
	release, err := Prepare(cmd, Spec{Writable: []string{t.TempDir()}})
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	defer release()
	if cmd.SysProcAttr.CreationFlags&createNoWindow != 0 {
		t.Fatal("Prepare kept CREATE_NO_WINDOW: the restricted token dies in DLL init with it")
	}
	if cmd.SysProcAttr.CreationFlags&detachedProcess == 0 {
		t.Fatal("Prepare dropped DETACHED_PROCESS")
	}
	if !cmd.SysProcAttr.HideWindow || cmd.SysProcAttr.Token == 0 {
		t.Fatal("Prepare did not hide the window or set the token")
	}
}

func TestSandboxTokenDefaultDACLNamesUser(t *testing.T) {
	tok, err := newToken()
	if err != nil {
		t.Fatalf("newToken: %v", err)
	}
	defer tok.Close()
	user, err := tok.GetTokenUser()
	if err != nil {
		t.Fatalf("GetTokenUser: %v", err)
	}
	var needed uint32
	if err := windows.GetTokenInformation(tok, windows.TokenDefaultDacl, nil, 0, &needed); err == nil || needed == 0 {
		t.Fatalf("GetTokenInformation(TokenDefaultDacl) size: %v (%d)", err, needed)
	}
	buf := make([]byte, needed)
	if err := windows.GetTokenInformation(tok, windows.TokenDefaultDacl, &buf[0], needed, &needed); err != nil {
		t.Fatalf("GetTokenInformation(TokenDefaultDacl): %v", err)
	}
	dacl := (*struct{ DefaultDacl *windows.ACL })(unsafe.Pointer(&buf[0])).DefaultDacl
	if dacl == nil {
		t.Fatal("the sandbox token has no default DACL")
	}
	for i := uint32(0); i < uint32(dacl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			t.Fatalf("GetAce: %v", err)
		}
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
			continue
		}
		if windows.EqualSid((*windows.SID)(unsafe.Pointer(&ace.SidStart)), user.User.Sid) {
			return
		}
	}
	t.Fatal("the sandbox token's default DACL does not name the user: a child cannot open its own pipes")
}

func TestSandboxAllowsWriteInsideAndRefusesOutside(t *testing.T) {
	dir := t.TempDir()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skipf("no home folder: %v", err)
	}
	inside := filepath.Join(dir, "inside.txt")
	outside := filepath.Join(home, "yy-ossandbox-test-"+filepath.Base(t.Name())+".txt")
	_ = os.Remove(outside)
	defer os.Remove(outside)
	script := "@echo off\r\n" +
		"> \"" + inside + "\" echo inside\r\n" +
		"> \"" + outside + "\" echo outside\r\n"
	out, _ := sandboxed(t, dir, script)
	if data, err := os.ReadFile(inside); err != nil || strings.TrimSpace(string(data)) != "inside" {
		t.Fatalf("write inside the writable folder failed: %v (output %q)", err, out)
	}
	if _, err := os.Stat(outside); err == nil {
		t.Fatalf("the sandboxed child wrote outside the writable folder (%s)", outside)
	}
}

func TestSandboxCanStillReadOutside(t *testing.T) {
	dir := t.TempDir()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skipf("no home folder: %v", err)
	}
	readPath := filepath.Join(home, "yy-ossandbox-read-"+filepath.Base(t.Name())+".txt")
	const want = "readable-outside"
	if err := os.WriteFile(readPath, []byte(want+"\r\n"), 0o600); err != nil {
		t.Skipf("cannot write a probe file in the home folder: %v", err)
	}
	defer os.Remove(readPath)
	out, _ := sandboxed(t, dir, "@echo off\r\ntype \""+readPath+"\"\r\n")
	if !strings.Contains(out, want) {
		t.Fatalf("the sandboxed child could not read %s: %q", readPath, out)
	}
}

func TestSandboxedPowerShellCanWriteInsideAndRefusesOutside(t *testing.T) {
	ps := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	if _, err := os.Stat(ps); err != nil {
		t.Skip("Windows PowerShell is not installed")
	}
	dir := t.TempDir()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skipf("no home folder: %v", err)
	}
	inside := filepath.Join(dir, "ps-inside.txt")
	outside := filepath.Join(home, "yy-ossandbox-ps-"+filepath.Base(t.Name())+".txt")
	_ = os.Remove(outside)
	defer os.Remove(outside)
	script := "Set-Content -Path '" + inside + "' -Value 'ps-inside'; " +
		"try { Set-Content -Path '" + outside + "' -Value 'ps-outside' -ErrorAction Stop; Write-Output 'OUTSIDE-ALLOWED' } catch { Write-Output 'outside-refused' }"
	cmd := exec.Command(ps, "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	release, err := Prepare(cmd, Spec{Writable: []string{dir}})
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	out, _ := cmd.CombinedOutput()
	release()
	text := string(out)
	if !strings.Contains(text, "outside-refused") || strings.Contains(text, "OUTSIDE-ALLOWED") {
		t.Fatalf("PowerShell outside write was not refused: %q", text)
	}
	if data, err := os.ReadFile(inside); err != nil || strings.TrimSpace(string(data)) != "ps-inside" {
		t.Fatalf("PowerShell inside write failed: %v (output %q)", err, text)
	}
	if _, err := os.Stat(outside); err == nil {
		t.Fatalf("PowerShell wrote outside the writable folder (%s)", outside)
	}
}

func TestPrepareLabelsWritableFolderAndIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	child := filepath.Join(dir, "existing.txt")
	if err := os.WriteFile(child, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	spec := Spec{Writable: []string{dir}}
	first, err := Prepare(exec.Command("cmd.exe"), spec)
	if err != nil {
		t.Fatal(err)
	}
	first()
	if !isLowLabeledNow(t, dir) {
		t.Fatal("the writable folder has no inherited Low label after Prepare")
	}
	if n := countLabelACEs(t, child); n == 0 {
		t.Fatal("the Low label was not inherited by an existing file in the writable folder")
	}
	second, err := Prepare(exec.Command("cmd.exe"), spec)
	if err != nil {
		t.Fatal(err)
	}
	second()
	if n := countLabelACEs(t, dir); n != 1 {
		t.Fatalf("the folder has %d mandatory label ACEs after two Prepare calls, want 1", n)
	}
}

func TestSandboxCannotReadHiddenFolder(t *testing.T) {
	dir := t.TempDir()
	hiddenDir := filepath.Join(dir, "hidden")
	if err := os.Mkdir(hiddenDir, 0o700); err != nil {
		t.Fatal(err)
	}
	const secret = "hidden-secret-value"
	secretPath := filepath.Join(hiddenDir, "secret.txt")
	if err := os.WriteFile(secretPath, []byte(secret+"\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	writable := filepath.Join(dir, "writable")
	if err := os.Mkdir(writable, 0o700); err != nil {
		t.Fatal(err)
	}
	batch := filepath.Join(t.TempDir(), "run.cmd")
	script := "@echo off\r\necho child-ok\r\ntype \"" + secretPath + "\"\r\n"
	if err := os.WriteFile(batch, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("cmd.exe", "/d", "/s", "/c", batch)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	release, err := Prepare(cmd, Spec{Writable: []string{writable}, Hidden: []string{hiddenDir}})
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	out, _ := cmd.CombinedOutput()
	release()
	text := string(out)
	if !strings.Contains(text, "child-ok") {
		t.Fatalf("the sandboxed child did not run: %q", text)
	}
	if strings.Contains(text, secret) {
		t.Fatalf("the sandboxed child read the hidden file: %q", text)
	}
	// The person's own (Medium) processes keep full access.
	if data, err := os.ReadFile(secretPath); err != nil || !strings.Contains(string(data), secret) {
		t.Fatalf("the hidden file is no longer readable outside the sandbox: %v", err)
	}
}

func TestPrepareLabelsHiddenFolderAndIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	hiddenDir := filepath.Join(dir, "hidden")
	if err := os.Mkdir(hiddenDir, 0o700); err != nil {
		t.Fatal(err)
	}
	child := filepath.Join(hiddenDir, "existing.txt")
	if err := os.WriteFile(child, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	spec := Spec{Writable: []string{t.TempDir()}, Hidden: []string{hiddenDir}}
	sid, err := hiddenSID()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		release, err := Prepare(exec.Command("cmd.exe"), spec)
		if err != nil {
			t.Fatalf("Prepare #%d: %v", i+1, err)
		}
		release()
	}
	if ok, err := hasLabel(hiddenDir, sid, noWriteUp|noReadUp, true); err != nil || !ok {
		t.Fatalf("the hidden folder has no hidden label: ok=%v err=%v", ok, err)
	}
	if ok, err := hasLabel(child, sid, noWriteUp|noReadUp, false); err != nil || !ok {
		t.Fatalf("the hidden label was not inherited by an existing file: ok=%v err=%v", ok, err)
	}
	if n := countLabelACEs(t, hiddenDir); n != 1 {
		t.Fatalf("the hidden folder has %d mandatory label ACEs after two Prepare calls, want 1", n)
	}
}

func isLowLabeledNow(t *testing.T, path string) bool {
	t.Helper()
	low, err := lowSID()
	if err != nil {
		t.Fatal(err)
	}
	ok, err := isLowLabeled(path, low)
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

// countLabelACEs counts the mandatory label ACEs in path's SACL.
func countLabelACEs(t *testing.T, path string) int {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.LABEL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	sacl, _, err := sd.SACL()
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for i := uint32(0); i < uint32(sacl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(sacl, i, &ace); err != nil {
			t.Fatal(err)
		}
		if ace.Header.AceType == systemMandatoryLabelAceType {
			n++
		}
	}
	return n
}
