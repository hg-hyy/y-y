//go:build windows && (amd64 || arm64)

package desktop

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procOpenClipboard          = user32.NewProc("OpenClipboard")
	procCloseClipboard         = user32.NewProc("CloseClipboard")
	procEmptyClipboard         = user32.NewProc("EmptyClipboard")
	procGetClipboardData       = user32.NewProc("GetClipboardData")
	procSetClipboardData       = user32.NewProc("SetClipboardData")
	procMoveWindow             = user32.NewProc("MoveWindow")
	procPostMessageW           = user32.NewProc("PostMessageW")
	procEnumDisplayMonitors    = user32.NewProc("EnumDisplayMonitors")
	procGetMonitorInfoW        = user32.NewProc("GetMonitorInfoW")
	procGlobalAlloc            = kernel32.NewProc("GlobalAlloc")
	procGlobalFree             = kernel32.NewProc("GlobalFree")
	procGlobalLock             = kernel32.NewProc("GlobalLock")
	procGlobalUnlock           = kernel32.NewProc("GlobalUnlock")
	procCreateToolhelpSnapshot = kernel32.NewProc("CreateToolhelp32Snapshot")
	procProcess32FirstW        = kernel32.NewProc("Process32FirstW")
	procProcess32NextW         = kernel32.NewProc("Process32NextW")
	procOpenProcess            = kernel32.NewProc("OpenProcess")
	procTerminateProcess       = kernel32.NewProc("TerminateProcess")
	procCloseHandle            = kernel32.NewProc("CloseHandle")
)

const (
	cfUnicodeText = 13
	gmemMoveable  = 0x0002

	wmClose        = 0x0010
	swMaximize     = 3
	swMinimize     = 6
	swRestoreCmd   = 9
	monitorPrimary = 1

	th32csSnapProcess = 0x00000002
	processTerminate  = 0x0001
)

// clipboardOpen opens the clipboard, retrying briefly while another program
// holds it.
func clipboardOpen(ctx context.Context) error {
	for i := 0; i < 10; i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if ok, _, _ := procOpenClipboard.Call(0); ok != 0 {
			return nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	return errors.New("the clipboard is held by another program; try again")
}

// Clipboard reads, replaces or clears the clipboard's text.
func Clipboard(ctx context.Context, act ClipboardAction) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	switch act.Action {
	case "get":
		if err := clipboardOpen(ctx); err != nil {
			return "", err
		}
		defer procCloseClipboard.Call()
		h, _, _ := procGetClipboardData.Call(cfUnicodeText)
		if h == 0 {
			return "", nil
		}
		p, _, _ := procGlobalLock.Call(h)
		if p == 0 {
			return "", errors.New("could not lock the clipboard text")
		}
		defer procGlobalUnlock.Call(h)
		text := windows.UTF16PtrToString((*uint16)(ptrAt(p)))
		if r := []rune(text); len(r) > 100000 {
			text = string(r[:100000]) + "\n…[truncated; the clipboard text is longer]"
		}
		return text, nil
	case "set", "clear":
		text := act.Text
		if act.Action == "clear" {
			text = ""
		}
		if err := clipboardPut(ctx, text); err != nil {
			return "", err
		}
		return text, nil
	}
	return "", fmt.Errorf("unknown clipboard action %q", act.Action)
}

// clipboardPut replaces the clipboard text with one UTF-16 string.
func clipboardPut(ctx context.Context, text string) error {
	if err := clipboardOpen(ctx); err != nil {
		return err
	}
	defer procCloseClipboard.Call()
	if ok, _, _ := procEmptyClipboard.Call(); ok == 0 {
		return errors.New("could not empty the clipboard")
	}
	u := utf16.Encode([]rune(text))
	size := (len(u) + 1) * 2
	h, _, _ := procGlobalAlloc.Call(gmemMoveable, uintptr(size))
	if h == 0 {
		return errors.New("could not allocate clipboard memory")
	}
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		procGlobalFree.Call(h)
		return errors.New("could not lock clipboard memory")
	}
	dst := unsafe.Slice((*uint16)(ptrAt(p)), len(u)+1)
	copy(dst, u)
	dst[len(u)] = 0
	procGlobalUnlock.Call(h)
	if ok, _, _ := procSetClipboardData.Call(cfUnicodeText, h); ok == 0 {
		procGlobalFree.Call(h)
		return errors.New("could not put the text on the clipboard")
	}
	return nil
}

// WindowControl moves, resizes, closes, minimizes, maximizes or restores a
// window, or lists the monitors when act.Action is "monitors".
func WindowControl(ctx context.Context, act WindowAction) ([]Monitor, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if act.Action == "monitors" {
		return monitors(ctx)
	}
	return nil, withDPI(func() error {
		if ok, _, _ := procIsWindow.Call(act.ID); ok == 0 {
			return fmt.Errorf("no window with id %d", act.ID)
		}
		switch act.Action {
		case "move":
			var r rect
			if ok, _, _ := procGetWindowRect.Call(act.ID, uintptr(unsafe.Pointer(&r))); ok == 0 {
				return fmt.Errorf("could not read the bounds of window %d", act.ID)
			}
			w, h := int(r.Right-r.Left), int(r.Bottom-r.Top)
			if ok, _, _ := procMoveWindow.Call(act.ID, uintptr(int64(act.X)), uintptr(int64(act.Y)), uintptr(w), uintptr(h), 1); ok == 0 {
				return fmt.Errorf("could not move window %d", act.ID)
			}
		case "resize":
			var r rect
			if ok, _, _ := procGetWindowRect.Call(act.ID, uintptr(unsafe.Pointer(&r))); ok == 0 {
				return fmt.Errorf("could not read the bounds of window %d", act.ID)
			}
			if ok, _, _ := procMoveWindow.Call(act.ID, uintptr(int64(r.Left)), uintptr(int64(r.Top)), uintptr(act.W), uintptr(act.H), 1); ok == 0 {
				return fmt.Errorf("could not resize window %d", act.ID)
			}
		case "close":
			if ok, _, _ := procPostMessageW.Call(act.ID, wmClose, 0, 0); ok == 0 {
				return fmt.Errorf("could not ask window %d to close", act.ID)
			}
		case "minimize":
			procShowWindow.Call(act.ID, swMinimize)
		case "maximize":
			procShowWindow.Call(act.ID, swMaximize)
		case "restore":
			procShowWindow.Call(act.ID, swRestoreCmd)
		default:
			return fmt.Errorf("unknown window action %q", act.Action)
		}
		return nil
	})
}

// monitorInfo is Win32 MONITORINFO.
type monitorInfo struct {
	cbSize    uint32
	rcMonitor rect
	rcWork    rect
	dwFlags   uint32
}

var (
	monMu   sync.Mutex
	monSink func(hmon uintptr)
	monCB   = windows.NewCallback(func(hmon windows.Handle, _ windows.Handle, _ uintptr, _ uintptr) uintptr {
		monMu.Lock()
		fn := monSink
		monMu.Unlock()
		if fn != nil {
			fn(uintptr(hmon))
		}
		return 1
	})
)

// monitors lists every display: its bounds, its work area and whether it is
// the primary one.
func monitors(ctx context.Context) ([]Monitor, error) {
	var out []Monitor
	err := withDPI(func() error {
		monMu.Lock()
		monSink = func(hmon uintptr) {
			mi := monitorInfo{cbSize: uint32(unsafe.Sizeof(monitorInfo{}))}
			if ok, _, _ := procGetMonitorInfoW.Call(hmon, uintptr(unsafe.Pointer(&mi))); ok == 0 {
				return
			}
			out = append(out, Monitor{
				X: int(mi.rcMonitor.Left), Y: int(mi.rcMonitor.Top),
				W: int(mi.rcMonitor.Right - mi.rcMonitor.Left), H: int(mi.rcMonitor.Bottom - mi.rcMonitor.Top),
				WorkX: int(mi.rcWork.Left), WorkY: int(mi.rcWork.Top),
				WorkW: int(mi.rcWork.Right - mi.rcWork.Left), WorkH: int(mi.rcWork.Bottom - mi.rcWork.Top),
				Primary: mi.dwFlags&monitorPrimary != 0,
			})
		}
		monMu.Unlock()
		defer func() {
			monMu.Lock()
			monSink = nil
			monMu.Unlock()
		}()
		if ok, _, callErr := procEnumDisplayMonitors.Call(0, 0, monCB, 0); ok == 0 {
			return fmt.Errorf("EnumDisplayMonitors failed: %w", lastErr(callErr))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// processEntry32W is Win32 PROCESSENTRY32W.
type processEntry32W struct {
	Size            uint32
	Usage           uint32
	ProcessID       uint32
	DefaultHeapID   uintptr
	ModuleID        uint32
	Threads         uint32
	ParentProcessID uint32
	PriClassBase    int32
	Flags           uint32
	ExeFile         [260]uint16
}

// Procs lists the running processes (filtered by name when act.Name is set),
// or ends one when act.Action is "kill".
func Procs(ctx context.Context, act ProcAction) ([]Process, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	switch act.Action {
	case "list":
		return listProcs(ctx, act)
	case "kill":
		if err := killProc(act.PID); err != nil {
			return nil, err
		}
		return nil, nil
	}
	return nil, fmt.Errorf("unknown process action %q", act.Action)
}

func listProcs(ctx context.Context, act ProcAction) ([]Process, error) {
	snap, _, callErr := procCreateToolhelpSnapshot.Call(th32csSnapProcess, 0)
	if snap == 0 || snap == ^uintptr(0) {
		return nil, fmt.Errorf("CreateToolhelp32Snapshot failed: %w", lastErr(callErr))
	}
	defer procCloseHandle.Call(snap)
	var entry processEntry32W
	entry.Size = uint32(unsafe.Sizeof(entry))
	var out []Process
	needle := strings.ToLower(act.Name)
	ok, _, _ := procProcess32FirstW.Call(snap, uintptr(unsafe.Pointer(&entry)))
	for ok != 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name := windows.UTF16ToString(entry.ExeFile[:])
		if needle == "" || strings.Contains(strings.ToLower(name), needle) {
			out = append(out, Process{PID: entry.ProcessID, Name: name})
		}
		ok, _, _ = procProcess32NextW.Call(snap, uintptr(unsafe.Pointer(&entry)))
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if a != b {
			return a < b
		}
		return out[i].PID < out[j].PID
	})
	if len(out) > act.Limit {
		out = out[:act.Limit]
	}
	return out, nil
}

func killProc(pid uint32) error {
	h, _, callErr := procOpenProcess.Call(processTerminate, 0, uintptr(pid))
	if h == 0 {
		return fmt.Errorf("cannot open process %d (it may be protected or already gone): %w", pid, lastErr(callErr))
	}
	defer procCloseHandle.Call(h)
	if ok, _, callErr := procTerminateProcess.Call(h, 1); ok == 0 {
		return fmt.Errorf("could not end process %d: %w", pid, lastErr(callErr))
	}
	return nil
}
