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
	run := func(name string, flags uint32, hide bool, disableAdmin, low, useToken bool) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, comspec, "/d", "/s", "/c", "echo child-ok")
		sys := &syscall.SysProcAttr{HideWindow: hide, CreationFlags: flags}
		if useToken {
			tok := diagToken(t, disableAdmin, low)
			defer windows.CloseHandle(windows.Handle(tok))
			sys.Token = syscall.Token(tok)
		}
		cmd.SysProcAttr = sys
		out, err := cmd.CombinedOutput()
		logf("%s: err=%v out=%q", name, err, string(out))
	}
	run("A low+noAdmin+CREATE_NO_WINDOW", 0x08000000, true, true, true, true)
	run("B low+admin+CREATE_NO_WINDOW", 0x08000000, true, false, true, true)
	run("C medium+noAdmin+CREATE_NO_WINDOW", 0x08000000, true, true, false, true)
	run("D low+noAdmin+noFlags", 0, false, true, true, true)
	run("E low+noAdmin+NEW_CONSOLE", 0x00000010, false, true, true, true)
	run("F no token", 0x08000000, true, false, false, false)
}
