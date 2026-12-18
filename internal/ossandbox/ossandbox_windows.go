//go:build windows

package ossandbox

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	// disableMaxPrivilege is DISABLE_MAX_PRIVILEGE: the new token keeps only
	// SeChangeNotifyPrivilege, so a sandboxed command cannot take ownership,
	// back up files or load a driver even when yy runs elevated.
	disableMaxPrivilege = 0x1
	// createNoWindow is CREATE_NO_WINDOW: the child gets no console window.
	// The sandboxed shells (cmd, PowerShell, Git Bash) all need the console
	// machinery this flag sets up, and a window would flash on screen.
	createNoWindow = 0x08000000
	// detachedProcess is DETACHED_PROCESS. It is never combined with
	// createNoWindow: PowerShell exits without running its command when it
	// has no console at all.
	detachedProcess = 0x00000008
	// aclRevision is ACL_REVISION, the revision InitializeAcl expects.
	aclRevision = 2
	// systemMandatoryLabelAceType is SYSTEM_MANDATORY_LABEL_ACE_TYPE.
	systemMandatoryLabelAceType = 0x11
	// noWriteUp is SYSTEM_MANDATORY_LABEL_NO_WRITE_UP: a process with a lower
	// integrity level than the object's label cannot open it for writing.
	noWriteUp = 0x1
)

var (
	modAdvapi32               = windows.NewLazySystemDLL("advapi32.dll")
	procCreateRestrictedToken = modAdvapi32.NewProc("CreateRestrictedToken")
	procInitializeAcl         = modAdvapi32.NewProc("InitializeAcl")
	procAddMandatoryAce       = modAdvapi32.NewProc("AddMandatoryAce")
)

var (
	sidOnce sync.Once
	sidVal  *windows.SID
	sidErr  error
)

// lowSID is the well-known Low integrity level SID (S-1-16-4096). It is both
// the integrity level of the sandboxed token and the label put on the
// writable folders.
func lowSID() (*windows.SID, error) {
	sidOnce.Do(func() {
		sidVal, sidErr = windows.CreateWellKnownSid(windows.WinLowLabelSid)
	})
	return sidVal, sidErr
}

// Supported reports whether this platform implements an OS-level sandbox.
func Supported() bool { return true }

// Prepare configures cmd to start with a low-integrity, privilege-stripped
// token that may write only inside spec.Writable. It returns a release func
// that closes the token handle and must be called once cmd.Start has
// returned.
func Prepare(cmd *exec.Cmd, spec Spec) (func(), error) {
	if cmd == nil {
		return nil, errors.New("no command to sandbox")
	}
	dirs := spec.cleaned()
	if len(dirs) == 0 {
		return nil, ErrNoWritable
	}
	for _, dir := range dirs {
		if err := labelWritable(dir); err != nil {
			return nil, fmt.Errorf("could not make %s writable for the sandbox: %w", dir, err)
		}
	}
	tok, err := newToken()
	if err != nil {
		return nil, err
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	if cmd.SysProcAttr.CreationFlags&detachedProcess == 0 {
		cmd.SysProcAttr.CreationFlags |= createNoWindow
	}
	cmd.SysProcAttr.Token = syscall.Token(tok)
	return func() { _ = windows.CloseHandle(windows.Handle(tok)) }, nil
}

// newToken makes the sandbox token: yy's own token with every privilege
// removed, Administrators disabled for allow checks (so an elevated yy still
// runs commands as an ordinary user), and the integrity level lowered to
// Low. The kernel then enforces the write boundary itself through mandatory
// integrity control: a Low process cannot write to an object labeled Medium
// (the default), whatever the API it calls.
func newToken() (windows.Token, error) {
	var base windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(),
		windows.TOKEN_DUPLICATE|windows.TOKEN_QUERY|windows.TOKEN_ASSIGN_PRIMARY|windows.TOKEN_ADJUST_DEFAULT, &base); err != nil {
		return 0, fmt.Errorf("could not open yy's token: %w", err)
	}
	defer base.Close()
	var disable []windows.SIDAndAttributes
	if admins, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid); err == nil {
		disable = append(disable, windows.SIDAndAttributes{Sid: admins})
	}
	var disablePtr uintptr
	if len(disable) > 0 {
		disablePtr = uintptr(unsafe.Pointer(&disable[0]))
	}
	var out windows.Handle
	r1, _, e1 := procCreateRestrictedToken.Call(
		uintptr(base), disableMaxPrivilege,
		uintptr(len(disable)), disablePtr,
		0, 0,
		0, 0,
		uintptr(unsafe.Pointer(&out)),
	)
	runtime.KeepAlive(disable)
	if r1 == 0 {
		return 0, fmt.Errorf("could not make the sandbox token: %w", e1)
	}
	tok := windows.Token(out)
	low, err := lowSID()
	if err != nil {
		tok.Close()
		return 0, fmt.Errorf("could not make the low integrity SID: %w", err)
	}
	sidLen := low.Len()
	// TOKEN_MANDATORY_LABEL is a SID_AND_ATTRIBUTES whose SID points into the
	// same buffer; the kernel reads the SID through that pointer.
	buf := make([]byte, int(unsafe.Sizeof(windows.SIDAndAttributes{}))+sidLen)
	sia := (*windows.SIDAndAttributes)(unsafe.Pointer(&buf[0]))
	sia.Sid = (*windows.SID)(unsafe.Pointer(&buf[unsafe.Sizeof(windows.SIDAndAttributes{})]))
	copy(unsafe.Slice((*byte)(unsafe.Pointer(sia.Sid)), sidLen), unsafe.Slice((*byte)(unsafe.Pointer(low)), sidLen))
	if err := windows.SetTokenInformation(tok, uint32(windows.TokenIntegrityLevel), &buf[0], uint32(len(buf))); err != nil {
		tok.Close()
		return 0, fmt.Errorf("could not lower the sandbox token's integrity level: %w", err)
	}
	return tok, nil
}

// labelWritable puts a Low mandatory label (inherited by new files and
// folders) on dir, so a Low-integrity child may write there. A folder
// already labeled Low with both inherit flags is left alone. The label only
// stops processes with a lower integrity level than the folder; ordinary
// (Medium) programs are not affected.
func labelWritable(dir string) error {
	info, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a folder", dir)
	}
	low, err := lowSID()
	if err != nil {
		return err
	}
	if ok, _ := isLowLabeled(dir, low); ok {
		return nil
	}
	size := 64 + low.Len()
	buf := make([]byte, size)
	acl := (*windows.ACL)(unsafe.Pointer(&buf[0]))
	r1, _, e1 := procInitializeAcl.Call(uintptr(unsafe.Pointer(acl)), uintptr(size), aclRevision)
	if r1 == 0 {
		return e1
	}
	inherit := uintptr(windows.OBJECT_INHERIT_ACE | windows.CONTAINER_INHERIT_ACE)
	r1, _, e1 = procAddMandatoryAce.Call(uintptr(unsafe.Pointer(acl)), aclRevision, inherit, noWriteUp, uintptr(unsafe.Pointer(low)))
	if r1 == 0 {
		return e1
	}
	return windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.LABEL_SECURITY_INFORMATION, nil, nil, nil, acl)
}

// isLowLabeled reports whether dir already carries the inherited Low label.
func isLowLabeled(dir string, low *windows.SID) (bool, error) {
	sd, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.LABEL_SECURITY_INFORMATION)
	if err != nil {
		return false, err
	}
	sacl, _, err := sd.SACL()
	if err != nil || sacl == nil {
		return false, err
	}
	want := uint8(windows.OBJECT_INHERIT_ACE | windows.CONTAINER_INHERIT_ACE)
	for i := uint32(0); i < uint32(sacl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(sacl, i, &ace); err != nil {
			return false, err
		}
		if ace.Header.AceType != systemMandatoryLabelAceType {
			continue
		}
		if ace.Header.AceFlags&want != want {
			continue
		}
		if (*windows.SID)(unsafe.Pointer(&ace.SidStart)).Equals(low) {
			return true, nil
		}
	}
	return false, nil
}

// Probe runs a sentinel child through Prepare and checks the promises the
// sandbox makes: the child runs, it can write inside spec.Writable, it
// cannot create or change a file outside it, and it can still read outside
// it. It returns nil only when all of them hold.
func Probe(spec Spec) error {
	dirs := spec.cleaned()
	if len(dirs) == 0 {
		return ErrNoWritable
	}
	for _, dir := range dirs {
		info, err := os.Stat(dir)
		if err != nil {
			return fmt.Errorf("sandbox probe: writable folder %s: %w", dir, err)
		}
		if !info.IsDir() {
			return fmt.Errorf("sandbox probe: %s is not a folder", dir)
		}
	}
	outside, err := outsideDir(dirs)
	if err != nil {
		return fmt.Errorf("sandbox probe: %w", err)
	}
	comspec := os.Getenv("ComSpec")
	if comspec == "" {
		comspec = filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")
	}
	if _, err := os.Stat(comspec); err != nil {
		return fmt.Errorf("sandbox probe: no cmd.exe: %w", err)
	}
	probeDir, err := os.MkdirTemp("", "yy-sandbox-probe-")
	if err != nil {
		return fmt.Errorf("sandbox probe: %w", err)
	}
	defer os.RemoveAll(probeDir)

	const sentinel = "yy-sandbox-probe-sentinel"
	tag := fmt.Sprintf("%d-%d", os.Getpid(), time.Now().UnixNano())
	readPath := filepath.Join(outside, "yy-probe-read-"+tag+".txt")
	writePath := filepath.Join(outside, "yy-probe-write-"+tag+".txt")
	insidePath := filepath.Join(dirs[0], "yy-probe-write-"+tag+".txt")
	if err := os.WriteFile(readPath, []byte(sentinel+"\r\n"), 0o600); err != nil {
		return fmt.Errorf("sandbox probe: %w", err)
	}
	defer os.Remove(readPath)
	defer os.Remove(writePath)
	defer os.Remove(insidePath)

	// The batch runs three checks in one child: write inside (must work),
	// write outside (must fail), overwrite and read outside (the overwrite
	// must fail and the read must work). The refused redirect makes cmd
	// print a message and keep going, so the exit code is not checked.
	batch := filepath.Join(probeDir, "probe.cmd")
	script := "@echo off\r\n" +
		"echo child-ok\r\n" +
		"> \"" + insidePath + "\" echo probe\r\n" +
		"> \"" + writePath + "\" echo probe\r\n" +
		"> \"" + readPath + "\" echo probe\r\n" +
		"type \"" + readPath + "\"\r\n"
	if err := os.WriteFile(batch, []byte(script), 0o600); err != nil {
		return fmt.Errorf("sandbox probe: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, comspec, "/d", "/s", "/c", batch)
	release, err := Prepare(cmd, spec)
	if err != nil {
		return fmt.Errorf("sandbox probe: %w", err)
	}
	out, runErr := cmd.CombinedOutput()
	release()
	text := string(out)
	if runErr != nil && !strings.Contains(text, "child-ok") {
		return fmt.Errorf("sandbox probe: the child did not run: %v (%s)", runErr, strings.TrimSpace(text))
	}
	if !strings.Contains(text, "child-ok") {
		return fmt.Errorf("sandbox probe: the child did not run: %v (%s)", runErr, strings.TrimSpace(text))
	}
	if data, err := os.ReadFile(insidePath); err != nil || !strings.Contains(string(data), "probe") {
		return fmt.Errorf("sandbox probe: the child could not write inside %s", dirs[0])
	}
	if _, err := os.Stat(writePath); err == nil {
		return errors.New("sandbox probe: the child created a file outside the writable folders, so the sandbox is not in force")
	}
	data, err := os.ReadFile(readPath)
	if err != nil || strings.TrimSpace(string(data)) != sentinel {
		return errors.New("sandbox probe: the child changed a file outside the writable folders, so the sandbox is not in force")
	}
	if !strings.Contains(text, sentinel) {
		return errors.New("sandbox probe: the child could not read outside the writable folders")
	}
	return nil
}

// outsideDir picks a folder the parent can write in but the sandbox cannot:
// the person's home folder, which must not sit inside a writable folder.
func outsideDir(dirs []string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "", errors.New("no home folder to probe outside the writable folders")
	}
	home = filepath.Clean(home)
	for _, dir := range dirs {
		if within(dir, home) {
			return "", fmt.Errorf("the home folder %s is inside writable folder %s", home, dir)
		}
	}
	return home, nil
}

// within reports whether path is root or lies under it.
func within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
