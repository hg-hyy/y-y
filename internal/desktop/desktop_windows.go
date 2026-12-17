//go:build windows && (amd64 || arm64)

package desktop

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"runtime"
	"sort"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

func supported() bool { return true }

var (
	user32 = windows.NewLazySystemDLL("user32.dll")
	gdi32  = windows.NewLazySystemDLL("gdi32.dll")

	procGetDC                        = user32.NewProc("GetDC")
	procReleaseDC                    = user32.NewProc("ReleaseDC")
	procGetSystemMetrics             = user32.NewProc("GetSystemMetrics")
	procEnumWindows                  = user32.NewProc("EnumWindows")
	procIsWindowVisible              = user32.NewProc("IsWindowVisible")
	procIsWindow                     = user32.NewProc("IsWindow")
	procGetWindowTextLengthW         = user32.NewProc("GetWindowTextLengthW")
	procGetWindowTextW               = user32.NewProc("GetWindowTextW")
	procGetClassNameW                = user32.NewProc("GetClassNameW")
	procGetWindowRect                = user32.NewProc("GetWindowRect")
	procIsIconic                     = user32.NewProc("IsIconic")
	procGetForegroundWindow          = user32.NewProc("GetForegroundWindow")
	procShowWindow                   = user32.NewProc("ShowWindow")
	procSetForegroundWindow          = user32.NewProc("SetForegroundWindow")
	procBringWindowToTop             = user32.NewProc("BringWindowToTop")
	procSendInput                    = user32.NewProc("SendInput")
	procVkKeyScanW                   = user32.NewProc("VkKeyScanW")
	procSetThreadDpiAwarenessContext = user32.NewProc("SetThreadDpiAwarenessContext")

	procCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	procCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	procSelectObject           = gdi32.NewProc("SelectObject")
	procBitBlt                 = gdi32.NewProc("BitBlt")
	procGetDIBits              = gdi32.NewProc("GetDIBits")
	procDeleteObject           = gdi32.NewProc("DeleteObject")
	procDeleteDC               = gdi32.NewProc("DeleteDC")
)

const (
	smXVirtualScreen  = 76
	smYVirtualScreen  = 77
	smCVirtualScreen  = 78
	smCVirtualScreenH = 79

	srcCopy    = 0x00CC0020
	captureBlt = 0x40000000

	swShow    = 5
	swRestore = 9
)

// withDPI runs fn on a thread that sees physical pixels: yy's window may be
// DPI-unaware, and a scaled coordinate system would make screenshots, window
// rectangles and clicks disagree.
func withDPI(fn func() error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := procSetThreadDpiAwarenessContext.Find(); err == nil {
		const perMonitorAwareV2 = ^uintptr(3) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = -4
		if old, _, _ := procSetThreadDpiAwarenessContext.Call(perMonitorAwareV2); old != 0 {
			defer procSetThreadDpiAwarenessContext.Call(old)
		}
	}
	return fn()
}

func systemMetric(i int) int {
	r, _, _ := procGetSystemMetrics.Call(uintptr(i))
	return int(int32(r))
}

func lastErr(err error) error {
	if err != nil && !errors.Is(err, windows.ERROR_SUCCESS) {
		return err
	}
	return windows.GetLastError()
}

// Screenshot captures the whole virtual screen (every monitor) as a PNG and
// returns its pixel size.
func Screenshot(ctx context.Context) ([]byte, int, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, 0, err
	}
	var data []byte
	var w, h int
	err := withDPI(func() error {
		vx, vy := systemMetric(smXVirtualScreen), systemMetric(smYVirtualScreen)
		vw, vh := systemMetric(smCVirtualScreen), systemMetric(smCVirtualScreenH)
		if vw <= 0 || vh <= 0 {
			return errors.New("no screen is available to capture")
		}
		hdcScreen, _, _ := procGetDC.Call(0)
		if hdcScreen == 0 {
			return errors.New("GetDC failed: no desktop to capture")
		}
		defer procReleaseDC.Call(0, hdcScreen)
		hdcMem, _, _ := procCreateCompatibleDC.Call(hdcScreen)
		if hdcMem == 0 {
			return errors.New("CreateCompatibleDC failed")
		}
		defer procDeleteDC.Call(hdcMem)
		hbmp, _, _ := procCreateCompatibleBitmap.Call(hdcScreen, uintptr(vw), uintptr(vh))
		if hbmp == 0 {
			return errors.New("CreateCompatibleBitmap failed")
		}
		defer procDeleteObject.Call(hbmp)
		old, _, _ := procSelectObject.Call(hdcMem, hbmp)
		ok, _, callErr := procBitBlt.Call(hdcMem, 0, 0, uintptr(vw), uintptr(vh), hdcScreen, uintptr(int64(vx)), uintptr(int64(vy)), srcCopy|captureBlt)
		procSelectObject.Call(hdcMem, old)
		if ok == 0 {
			return fmt.Errorf("BitBlt failed: %w", lastErr(callErr))
		}
		bmi := bitmapInfoHeader{
			biSize:        40,
			biWidth:       int32(vw),
			biHeight:      -int32(vh),
			biPlanes:      1,
			biBitCount:    32,
			biCompression: 0, // BI_RGB
		}
		buf := make([]byte, vw*vh*4)
		lines, _, callErr := procGetDIBits.Call(hdcMem, hbmp, 0, uintptr(vh), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&bmi)), 0)
		if lines == 0 {
			return fmt.Errorf("GetDIBits failed: %w", lastErr(callErr))
		}
		img := image.NewNRGBA(image.Rect(0, 0, vw, vh))
		for i := 0; i < vw*vh; i++ {
			b, g, r := buf[i*4], buf[i*4+1], buf[i*4+2]
			img.Pix[i*4] = r
			img.Pix[i*4+1] = g
			img.Pix[i*4+2] = b
			img.Pix[i*4+3] = 0xFF
		}
		var out bytes.Buffer
		if err := png.Encode(&out, img); err != nil {
			return err
		}
		data, w, h = out.Bytes(), vw, vh
		return nil
	})
	if err != nil {
		return nil, 0, 0, err
	}
	return data, w, h, nil
}

// bitmapInfoHeader is Win32 BITMAPINFOHEADER (BITMAPINFO without the colour
// table, which a 32-bit BI_RGB DIB does not use).
type bitmapInfoHeader struct {
	biSize          uint32
	biWidth         int32
	biHeight        int32
	biPlanes        uint16
	biBitCount      uint16
	biCompression   uint32
	biSizeImage     uint32
	biXPelsPerMeter int32
	biYPelsPerMeter int32
	biClrUsed       uint32
	biClrImportant  uint32
}

type rect struct {
	Left, Top, Right, Bottom int32
}

// enumMu guards enumSink, the function the single EnumWindows callback calls.
var (
	enumMu   sync.Mutex
	enumSink func(hwnd uintptr)
	enumCB   = windows.NewCallback(func(hwnd windows.Handle, _ uintptr) uintptr {
		enumMu.Lock()
		fn := enumSink
		enumMu.Unlock()
		if fn != nil {
			fn(uintptr(hwnd))
		}
		return 1
	})
)

func enumerateWindows(fn func(hwnd uintptr)) error {
	enumMu.Lock()
	enumSink = fn
	enumMu.Unlock()
	defer func() {
		enumMu.Lock()
		enumSink = nil
		enumMu.Unlock()
	}()
	r, _, callErr := procEnumWindows.Call(enumCB, 0)
	if r == 0 {
		return fmt.Errorf("EnumWindows failed: %w", lastErr(callErr))
	}
	return nil
}

// Windows lists the visible top-level windows that have a title, topmost
// first, marking the foreground one.
func Windows(ctx context.Context) ([]Window, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var out []Window
	err := withDPI(func() error {
		fg, _, _ := procGetForegroundWindow.Call()
		err := enumerateWindows(func(hwnd uintptr) {
			if len(out) >= 200 {
				return
			}
			if v, _, _ := procIsWindowVisible.Call(hwnd); v == 0 {
				return
			}
			title := windowText(hwnd)
			if title == "" {
				return
			}
			w := Window{ID: hwnd, Title: title, Class: windowClass(hwnd), Focused: hwnd == fg}
			var r rect
			if ok, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r))); ok != 0 {
				w.X, w.Y = int(r.Left), int(r.Top)
				w.W, w.H = int(r.Right-r.Left), int(r.Bottom-r.Top)
			}
			if v, _, _ := procIsIconic.Call(hwnd); v != 0 {
				w.Minimized = true
			}
			out = append(out, w)
		})
		if err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Focused != out[j].Focused {
			return out[i].Focused
		}
		return false
	})
	return out, nil
}

func windowText(hwnd uintptr) string {
	n, _, _ := procGetWindowTextLengthW.Call(hwnd)
	if n == 0 {
		return ""
	}
	buf := make([]uint16, n+1)
	copied, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if copied == 0 {
		return ""
	}
	return strings.TrimSpace(windows.UTF16ToString(buf[:copied]))
}

func windowClass(hwnd uintptr) string {
	buf := make([]uint16, 256)
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

// FocusWindow brings a window from Windows() to the foreground, restoring it
// first when it is minimized.
func FocusWindow(ctx context.Context, id uintptr) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return withDPI(func() error {
		if id == 0 {
			return errors.New("window id is required")
		}
		if ok, _, _ := procIsWindow.Call(id); ok == 0 {
			return fmt.Errorf("no window with id %d", id)
		}
		if v, _, _ := procIsIconic.Call(id); v != 0 {
			procShowWindow.Call(id, swRestore)
		}
		procShowWindow.Call(id, swShow)
		procBringWindowToTop.Call(id)
		procSetForegroundWindow.Call(id)
		if fg, _, _ := procGetForegroundWindow.Call(); fg != id {
			// Windows may refuse a background process's request while another
			// window holds the foreground lock; say so instead of pretending.
			return fmt.Errorf("Windows did not let yy bring window %d to the front", id)
		}
		return nil
	})
}
