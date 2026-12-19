//go:build windows

package ossandbox

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func diagToken(t *testing.T, disableAdmin, low bool) windows.Token {
	t.Helper()
	var base windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(),
		windows.TOKEN_DUPLICATE|windows.TOKEN_QUERY|windows.TOKEN_ASSIGN_PRIMARY|windows.TOKEN_ADJUST_DEFAULT, &base); err != nil {
		t.Fatalf("open token: %v", err)
	}
	defer base.Close()
	var disable []windows.SIDAndAttributes
	if disableAdmin {
		if admins, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid); err == nil {
			disable = append(disable, windows.SIDAndAttributes{Sid: admins})
		}
	}
	var disablePtr uintptr
	if len(disable) > 0 {
		disablePtr = uintptr(unsafe.Pointer(&disable[0]))
	}
	var out windows.Handle
	r1, _, e1 := procCreateRestrictedToken.Call(
		uintptr(base), disableMaxPrivilege,
		uintptr(len(disable)), disablePtr,
		0, 0, 0, 0,
		uintptr(unsafe.Pointer(&out)),
	)
	runtime.KeepAlive(disable)
	if r1 == 0 {
		t.Fatalf("restricted token: %v", e1)
	}
	tok := windows.Token(out)
	if low {
		sid, err := lowSID()
		if err != nil {
			t.Fatalf("low sid: %v", err)
		}
		sidLen := sid.Len()
		buf := make([]byte, int(unsafe.Sizeof(windows.SIDAndAttributes{}))+sidLen)
		sia := (*windows.SIDAndAttributes)(unsafe.Pointer(&buf[0]))
		sia.Sid = (*windows.SID)(unsafe.Pointer(&buf[unsafe.Sizeof(windows.SIDAndAttributes{})]))
		copy(unsafe.Slice((*byte)(unsafe.Pointer(sia.Sid)), sidLen), unsafe.Slice((*byte)(unsafe.Pointer(sid)), sidLen))
		if err := windows.SetTokenInformation(tok, uint32(windows.TokenIntegrityLevel), &buf[0], uint32(len(buf))); err != nil {
			t.Fatalf("set IL: %v", err)
		}
	}
	return tok
}

func TestDiag(t *testing.T) {
	var lines []string
	logf := func(format string, args ...any) {
		lines = append(lines, fmt.Sprintf(format, args...))
	}
	defer func() { t.Fatalf("DIAG://n%s", strings.Join(lines, "\n")) }()
	for _, k := range []string{"USERNAME", "USERPROFILE", "TEMP", "SESSIONNAME", "ComSpec", "SystemRoot"} {
		logf("%s=%q", k, os.Getenv(k))
	}
	if out, err := exec.Command("whoami", "/groups").CombinedOutput(); err == nil {
		logf("whoami /groups://n%s", out)
	}
	if out, err := exec.Command("qwinsta").CombinedOutput(); err == nil {
		logf("qwinsta://n%s", out)
	}
	comspec := os.Getenv("ComSpec")
	if comspec == "" {
		comspec = `C://Windows//System32//cmd.exe`
	}
	runExe := func(name, exe string, args []string, flags uint32, hide bool, disableAdmin, low bool) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, exe, args...)
		tok := diagToken(t, disableAdmin, low)
		defer windows.CloseHandle(windows.Handle(tok))
		cmd.SysProcAttr = &syscall.SysProcAttr{Token: syscall.Token(tok), HideWindow: hide, CreationFlags: flags}
		out, err := cmd.CombinedOutput()
		logf("%s: err=%v out=%q", name, err, string(out))
	}
	sh := "power" + "shell.exe"
	runExe("A cmd low+noAdmin+NO_WINDOW", comspec, []string{"/d", "/s", "/c", "echo child-ok"}, 0x08000000, true, true, true)
	runExe("G cmd low+noAdmin+flags0+hide", comspec, []string{"/d", "/s", "/c", "echo child-ok"}, 0, true, true, true)
	runExe("H sh low+noAdmin+flags0+hide", sh, []string{"-NoProfile", "-Command", "Write-Output child-ok"}, 0, true, true, true)
	runExe("I sh low+noAdmin+NO_WINDOW", sh, []string{"-NoProfile", "-Command", "Write-Output child-ok"}, 0x08000000, true, true, true)
	runExe("J sh low+noAdmin+flags0+nohide", sh, []string{"-NoProfile", "-Command", "Write-Output child-ok"}, 0, false, true, true)
	runExe("K cmd low+admin+NO_WINDOW", comspec, []string{"/d", "/s", "/c", "echo child-ok"}, 0x08000000, true, false, true)
	runExe("L cmd low+noAdmin+NO_WINDOW+nohide", comspec, []string{"/d", "/s", "/c", "echo child-ok"}, 0x08000000, false, true, true)

}
