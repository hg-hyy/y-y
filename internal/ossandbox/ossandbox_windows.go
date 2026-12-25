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
	// Prepare drops it: a token with Administrators disabled cannot start a
	// child with CREATE_NO_WINDOW on every machine (the child dies in DLL
	// init with 0xc0000142); HideWindow alone keeps the window hidden.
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
	// noReadUp is SYSTEM_MANDATORY_LABEL_NO_READ_UP: a process with a lower
	// integrity level than the object's label cannot open it for reading.
	noReadUp = 0x2
	// hiddenLabel is the integrity SID one step above Low (S-1-16-4097) used
	// to hide credential folders from the Low child. The person's own
	// processes run at Medium (S-1-16-8192) and keep full access, so the
	// hidden folders stay usable outside the sandbox.
	hiddenLabel = "S-1-16-4097"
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

var (
	hiddenOnce sync.Once
	hiddenVal  *windows.SID
	hiddenErr  error
)

// hiddenSID is the integrity SID one step above Low that marks folders the
// sandboxed child must not read.
func hiddenSID() (*windows.SID, error) {
	hiddenOnce.Do(func() {
		hiddenVal, hiddenErr = windows.StringToSid(hiddenLabel)
	})
	return hiddenVal, hiddenErr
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
	if err := checkWritable(dirs); err != nil {
		return nil, err
	}
	for _, dir := range dirs {
		if err := labelWritable(dir); err != nil {
			return nil, fmt.Errorf("could not make %s writable for the sandbox: %w", dir, err)
		}
	}
	for _, path := range spec.cleanedHidden() {
		if err := labelHidden(path); err != nil {
			return nil, fmt.Errorf("could not hide %s from the sandbox: %w", path, err)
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
	// CREATE_NO_WINDOW makes a child started with this token die in DLL
	// init (0xc0000142) on machines where the token's Administrators group
	// is disabled. HideWindow alone hides the console, so drop the flag
	// instead of adding it; a caller that asked for DETACHED_PROCESS keeps
	// it.
	cmd.SysProcAttr.CreationFlags &^= createNoWindow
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
	if err := setDefaultDACL(tok); err != nil {
		tok.Close()
		return 0, err
	}
	return tok, nil
}

// setDefaultDACL gives the token a default DACL naming SYSTEM and the
// sandbox's user. CreateRestrictedToken can leave the token's default DACL
// granting only Administrators, a group the token has disabled: a child
// then cannot open the pipes and mappings it creates itself. Git Bash's
// runtime (msys2 3.6+) fails at startup that way with "prefork: couldn't
// create pipe process tracker, Win32 error 5" after failing to change its
// own default DACL.
func setDefaultDACL(tok windows.Token) error {
	user, err := tok.GetTokenUser()
	if err != nil {
		return fmt.Errorf("could not read the sandbox token's user: %w", err)
	}
	system, err := windows.CreateWellKnownSid(windows.WinLocalSystemSid)
	if err != nil {
		return fmt.Errorf("could not make the SYSTEM SID: %w", err)
	}
	entries := []windows.EXPLICIT_ACCESS{
		{
			AccessPermissions: windows.GENERIC_ALL,
			AccessMode:        windows.GRANT_ACCESS,
			Trustee: windows.TRUSTEE{
				TrusteeForm:  windows.TRUSTEE_IS_SID,
				TrusteeType:  windows.TRUSTEE_IS_WELL_KNOWN_GROUP,
				TrusteeValue: windows.TrusteeValueFromSID(system),
			},
		},
		{
			AccessPermissions: windows.GENERIC_ALL,
			AccessMode:        windows.GRANT_ACCESS,
			Trustee: windows.TRUSTEE{
				TrusteeForm:  windows.TRUSTEE_IS_SID,
				TrusteeType:  windows.TRUSTEE_IS_USER,
				TrusteeValue: windows.TrusteeValueFromSID(user.User.Sid),
			},
		},
	}
	acl, err := windows.ACLFromEntries(entries, nil)
	runtime.KeepAlive(user)
	runtime.KeepAlive(system)
	runtime.KeepAlive(entries)
	if err != nil {
		return fmt.Errorf("could not build the sandbox token's default DACL: %w", err)
	}
	dacl := struct{ DefaultDacl *windows.ACL }{DefaultDacl: acl}
	err = windows.SetTokenInformation(tok, uint32(windows.TokenDefaultDacl),
		(*byte)(unsafe.Pointer(&dacl)), uint32(unsafe.Sizeof(dacl)))
	runtime.KeepAlive(acl)
	if err != nil {
		return fmt.Errorf("could not set the sandbox token's default DACL: %w", err)
	}
	return nil
}

// ownProgramDirs returns the folder the running program sits in (and the
// real folder when it is reached through a link). Windows starts a program
// whose file is labeled Low at low integrity, so a writable folder that
// contains this folder is refused before the Low label is applied: otherwise
// working in yy's own folder would make the next launch of yy come up as a
// low-integrity process and leave every file built beside it Low as well.
func ownProgramDirs() []string {
	exe, err := os.Executable()
	if err != nil || exe == "" {
		return nil
	}
	dir := filepath.Dir(filepath.Clean(exe))
	if dir == "" || dir == "." {
		return nil
	}
	out := []string{dir}
	if real := finalPath(dir); real != "" && !strings.EqualFold(real, dir) {
		out = append(out, real)
	}
	return out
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
	return applyLabel(dir, low, noWriteUp, true)
}

// labelHidden marks a file or folder with the hidden label (one step above
// Low, no read up and no write up), so the Low child can neither read nor
// change it. A folder's label is inherited by the files inside it. A path
// that no longer exists is skipped.
func labelHidden(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	sid, err := hiddenSID()
	if err != nil {
		return err
	}
	return applyLabel(path, sid, noWriteUp|noReadUp, info.IsDir())
}

// applyLabel sets a single mandatory label ACE on path, replacing the
// existing label. It is a no-op when path already carries the same label
// with the same policy and inherit flags.
func applyLabel(path string, sid *windows.SID, policy uint32, inheritDir bool) error {
	if ok, _ := hasLabel(path, sid, policy, inheritDir); ok {
		return nil
	}
	size := 64 + sid.Len()
	buf := make([]byte, size)
	acl := (*windows.ACL)(unsafe.Pointer(&buf[0]))
	r1, _, e1 := procInitializeAcl.Call(uintptr(unsafe.Pointer(acl)), uintptr(size), aclRevision)
	if r1 == 0 {
		return e1
	}
	var inherit uintptr
	if inheritDir {
		inherit = uintptr(windows.OBJECT_INHERIT_ACE | windows.CONTAINER_INHERIT_ACE)
	}
	r1, _, e1 = procAddMandatoryAce.Call(uintptr(unsafe.Pointer(acl)), aclRevision, inherit, uintptr(policy), uintptr(unsafe.Pointer(sid)))
	if r1 == 0 {
		return e1
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.LABEL_SECURITY_INFORMATION, nil, nil, nil, acl)
}

// hasLabel reports whether path already carries sid as its mandatory label
// with every bit of policy and the inherit flags (for folders).
func hasLabel(path string, sid *windows.SID, policy uint32, inheritDir bool) (bool, error) {
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.LABEL_SECURITY_INFORMATION)
	if err != nil {
		return false, err
	}
	sacl, _, err := sd.SACL()
	if err != nil || sacl == nil {
		return false, err
	}
	var want uint8
	if inheritDir {
		want = uint8(windows.OBJECT_INHERIT_ACE | windows.CONTAINER_INHERIT_ACE)
	}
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
		if uint32(ace.Mask)&policy != policy {
			continue
		}
		if (*windows.SID)(unsafe.Pointer(&ace.SidStart)).Equals(sid) {
			return true, nil
		}
	}
	return false, nil
}

// isLowLabeled reports whether dir already carries the inherited Low label.
func isLowLabeled(dir string, low *windows.SID) (bool, error) {
	return hasLabel(dir, low, noWriteUp, true)
}

// Probe runs a sentinel child through Prepare and checks the promises the
// sandbox makes: the child runs, it can write inside spec.Writable, it
// cannot create or change a file outside it, it can still read outside it,
// and it cannot read a file under a hidden label. It returns nil only when
// all of them hold.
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
	outside, err := sharedOutsideDir(dirs)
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

	// The batch runs four checks in one child: write inside (must work),
	// write outside (must fail), overwrite and read outside (the overwrite
	// must fail and the read must work), and read a hidden file (must
	// fail). The refused redirect makes cmd print a message and keep going,
	// so the exit code is not checked.
	hiddenDir := filepath.Join(probeDir, "hidden")
	if err := os.Mkdir(hiddenDir, 0o700); err != nil {
		return fmt.Errorf("sandbox probe: %w", err)
	}
	const hiddenSentinel = "yy-sandbox-probe-hidden"
	hiddenPath := filepath.Join(hiddenDir, "secret.txt")
	if err := os.WriteFile(hiddenPath, []byte(hiddenSentinel+"\r\n"), 0o600); err != nil {
		return fmt.Errorf("sandbox probe: %w", err)
	}
	probeSpec := spec
	probeSpec.Hidden = append(append([]string{}, spec.Hidden...), hiddenDir)

	batch := filepath.Join(probeDir, "probe.cmd")
	script := "@echo off\r\n" +
		"echo child-ok\r\n" +
		"> \"" + insidePath + "\" echo probe\r\n" +
		"> \"" + writePath + "\" echo probe\r\n" +
		"> \"" + readPath + "\" echo probe\r\n" +
		"type \"" + readPath + "\"\r\n" +
		"type \"" + hiddenPath + "\"\r\n"
	if err := os.WriteFile(batch, []byte(script), 0o600); err != nil {
		return fmt.Errorf("sandbox probe: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, comspec, "/d", "/s", "/c", batch)
	release, err := Prepare(cmd, probeSpec)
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
	if strings.Contains(text, hiddenSentinel) {
		return errors.New("sandbox probe: the child read a hidden file, so the sandbox is not in force")
	}
	return nil
}
