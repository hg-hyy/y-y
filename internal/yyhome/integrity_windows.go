//go:build windows

package yyhome

import (
	"sync"
	"syscall"
	"unsafe"
)

const (
	tokenQuery          = 0x0008
	tokenIntegrityLevel = 25
	mediumRID           = 0x2000
)

var (
	lowOnceValue sync.Once
	lowResult    bool
)

// LowIntegrity reports whether yy runs with a token below medium integrity,
// as a sandboxed launcher gives its children. Such a process cannot write to
// the normal profile folders (%USERPROFILE%\.yy and %LOCALAPPDATA%\yy):
// Windows refuses writes to objects at medium integrity (no write-up).
func LowIntegrity() bool {
	lowOnceValue.Do(func() { lowResult = lowIntegrityNow() })
	return lowResult
}

// sidAndAttributes is the head of the buffer GetTokenInformation fills for
// TokenIntegrityLevel: the SID pointer and its attributes. The SID bytes are
// written into the same buffer right after the struct, so the buffer carries
// room for them.
type sidAndAttributes struct {
	sid        *byte
	attributes uint32
}

type tokenIntegrityBuffer struct {
	label sidAndAttributes
	rest  [64]byte
}

func lowIntegrityNow() bool {
	self, err := syscall.GetCurrentProcess()
	if err != nil {
		return false
	}
	var tok syscall.Token
	if err := syscall.OpenProcessToken(self, tokenQuery, &tok); err != nil {
		return false
	}
	defer tok.Close()
	var buf tokenIntegrityBuffer
	var ret uint32
	proc := syscall.NewLazyDLL("advapi32.dll").NewProc("GetTokenInformation")
	r1, _, _ := proc.Call(uintptr(tok), tokenIntegrityLevel,
		uintptr(unsafe.Pointer(&buf)), unsafe.Sizeof(buf), uintptr(unsafe.Pointer(&ret)))
	if r1 == 0 || buf.label.sid == nil {
		return false
	}
	// SID: revision, sub-authority count, 6-byte identifier authority, then
	// the sub-authorities; the last one of the integrity SID is the level.
	p := unsafe.Pointer(buf.label.sid)
	count := *(*byte)(unsafe.Add(p, 1))
	if count == 0 {
		return false
	}
	rid := *(*uint32)(unsafe.Add(p, 8+int(count-1)*4))
	return rid < mediumRID
}
