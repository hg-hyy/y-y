//go:build windows && (amd64 || arm64)

package desktop

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unicode/utf16"
	"unsafe"
)

const (
	inputMouse    = 0
	inputKeyboard = 1

	mouseMove        = 0x0001
	mouseLeftDown    = 0x0002
	mouseLeftUp      = 0x0004
	mouseRightDown   = 0x0008
	mouseRightUp     = 0x0010
	mouseMiddleDown  = 0x0020
	mouseMiddleUp    = 0x0040
	mouseWheel       = 0x0800
	mouseVirtualDesk = 0x4000
	mouseAbsolute    = 0x8000

	keyExtended = 0x0001
	keyKeyUp    = 0x0002
	keyUnicode  = 0x0004
)

// winMouseInput and winKeyboardInput are the union members of Win32 INPUT.
// Both start at offset 8 in winInput on 64-bit Windows (INPUT.type is a DWORD
// followed by four bytes of padding before the union).
type winMouseInput struct {
	dx          int32
	dy          int32
	mouseData   uint32
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

type winKeyboardInput struct {
	wVk         uint16
	wScan       uint16
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

type winInput struct {
	typ uint32
	_   uint32
	mi  winMouseInput
}

// Mouse performs one desktop_mouse action.
func Mouse(ctx context.Context, a MouseAction) error {
	a, err := NormalizeMouseAction(a)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return withDPI(func() error {
		switch a.Action {
		case "move":
			if err := ctx.Err(); err != nil {
				return err
			}
			return moveTo(a.X, a.Y)
		case "click":
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := moveTo(a.X, a.Y); err != nil {
				return err
			}
			var down, up uint32
			switch a.Button {
			case "right":
				down, up = mouseRightDown, mouseRightUp
			case "middle":
				down, up = mouseMiddleDown, mouseMiddleUp
			default:
				down, up = mouseLeftDown, mouseLeftUp
			}
			for i := 0; i < a.Count; i++ {
				if err := ctx.Err(); err != nil {
					return err
				}
				if err := sendInputs([]winInput{
					mouseInput(down, 0, 0, 0),
					mouseInput(up, 0, 0, 0),
				}); err != nil {
					return err
				}
				if i+1 < a.Count {
					if err := sleepCtx(ctx, 60*time.Millisecond); err != nil {
						return err
					}
				}
			}
			return nil
		case "scroll":
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := moveTo(a.X, a.Y); err != nil {
				return err
			}
			// Send one notch at a time so a long scroll can be stopped.
			step := 1
			if a.Amount < 0 {
				step = -1
			}
			for i := 0; i < abs(a.Amount); i++ {
				if err := ctx.Err(); err != nil {
					return err
				}
				if err := sendInputs([]winInput{mouseInput(mouseWheel, 0, 0, uint32(int32(step*120)))}); err != nil {
					return err
				}
				if err := sleepCtx(ctx, 15*time.Millisecond); err != nil {
					return err
				}
			}
			return nil
		}
		return fmt.Errorf("unknown mouse action %q", a.Action)
	})
}

// moveTo moves the pointer to (x, y) in virtual-screen pixels.
func moveTo(x, y int) error {
	vx, vy := systemMetric(smXVirtualScreen), systemMetric(smYVirtualScreen)
	vw, vh := systemMetric(smCVirtualScreen), systemMetric(smCVirtualScreenH)
	if vw <= 1 || vh <= 1 {
		return errors.New("no screen is available")
	}
	if x < vx {
		x = vx
	}
	if x > vx+vw-1 {
		x = vx + vw - 1
	}
	if y < vy {
		y = vy
	}
	if y > vy+vh-1 {
		y = vy + vh - 1
	}
	ax := int32(int64(x-vx) * 65535 / int64(vw-1))
	ay := int32(int64(y-vy) * 65535 / int64(vh-1))
	return sendInputs([]winInput{mouseInput(mouseMove|mouseAbsolute|mouseVirtualDesk, ax, ay, 0)})
}

func mouseInput(flags uint32, dx, dy int32, data uint32) winInput {
	in := winInput{typ: inputMouse}
	in.mi = winMouseInput{dx: dx, dy: dy, mouseData: data, dwFlags: flags}
	return in
}

func keyInput(vk, scan uint16, flags uint32) winInput {
	in := winInput{typ: inputKeyboard}
	k := (*winKeyboardInput)(unsafe.Pointer(&in.mi))
	*k = winKeyboardInput{wVk: vk, wScan: scan, dwFlags: flags}
	return in
}

func sendInputs(in []winInput) error {
	if len(in) == 0 {
		return nil
	}
	n, _, callErr := procSendInput.Call(uintptr(len(in)), uintptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(in[0]))
	if int(n) != len(in) {
		return fmt.Errorf("the system did not accept the input (%d of %d): %w", int(n), len(in), lastErr(callErr))
	}
	return nil
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// vkForChar maps a punctuation character to its virtual key using the active
// keyboard layout.
func vkForChar(r rune) (uint16, bool) {
	res, _, _ := procVkKeyScanW.Call(uintptr(r))
	vk := int16(res)
	if vk == -1 {
		return 0, false
	}
	return uint16(vk) & 0xFF, true
}

// Keyboard performs one desktop_keyboard action.
func Keyboard(ctx context.Context, a KeyAction) error {
	a, err := NormalizeKeyAction(a)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if ownWindowInFront() {
		// Approval is clicked inside yy, and a failed focus restore leaves yy
		// in front: typing would land in yy's own chat box.
		return errors.New("yy's own window has the keyboard focus; call desktop_focus on the target window first")
	}
	return withDPI(func() error {
		if a.Action == "key" {
			return pressChord(ctx, a.Keys)
		}
		return typeText(ctx, a.Text)
	})
}

func pressChord(ctx context.Context, keys string) error {
	c, err := parseChord(keys)
	if err != nil {
		return err
	}
	var in []winInput
	for _, m := range c.Mods {
		in = append(in, keyInput(m, 0, chordFlags(m, 0)))
	}
	in = append(in,
		keyInput(c.Key, 0, chordFlags(c.Key, 0)),
		keyInput(c.Key, 0, chordFlags(c.Key, keyKeyUp)),
	)
	for i := len(c.Mods) - 1; i >= 0; i-- {
		m := c.Mods[i]
		in = append(in, keyInput(m, 0, chordFlags(m, keyKeyUp)))
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return sendInputs(in)
}

// chordFlags adds the extended-key flag for the keys that need it (arrows,
// navigation keys).
func chordFlags(vk uint16, flags uint32) uint32 {
	switch vk {
	case 0x21, 0x22, 0x23, 0x24, 0x25, 0x26, 0x27, 0x28, 0x2D, 0x2E:
		flags |= keyExtended
	}
	return flags
}

// typeText types text as Unicode keystrokes, a chunk at a time, checking ctx
// between chunks so the person can stop a long paste.
func typeText(ctx context.Context, text string) error {
	const chunk = 16
	runes := []rune(text)
	for start := 0; start < len(runes); {
		if err := ctx.Err(); err != nil {
			return err
		}
		end := start + chunk
		if end > len(runes) {
			end = len(runes)
		}
		var in []winInput
		for i := start; i < end; i++ {
			r := runes[i]
			switch r {
			case '\r':
				continue
			case '\n':
				in = append(in, keyInput(0x0D, 0, 0), keyInput(0x0D, 0, keyKeyUp))
				continue
			case '\t':
				in = append(in, keyInput(0x09, 0, 0), keyInput(0x09, 0, keyKeyUp))
				continue
			}
			for _, unit := range utf16.Encode([]rune{r}) {
				in = append(in,
					keyInput(0, unit, keyUnicode),
					keyInput(0, unit, keyUnicode|keyKeyUp),
				)
			}
		}
		if err := sendInputs(in); err != nil {
			return err
		}
		start = end
		if start < len(runes) {
			if err := sleepCtx(ctx, 8*time.Millisecond); err != nil {
				return err
			}
		}
	}
	return nil
}
