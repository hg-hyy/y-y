//go:build !(windows && (amd64 || arm64))

package desktop

import "context"

func supported() bool { return false }

// Screenshot is not available on this system.
func Screenshot(context.Context) ([]byte, int, int, error) { return nil, 0, 0, ErrUnsupported }

// Windows is not available on this system.
func Windows(context.Context) ([]Window, error) { return nil, ErrUnsupported }

// FocusWindow is not available on this system.
func FocusWindow(context.Context, uintptr) error { return ErrUnsupported }

// ForegroundWindow is not available on this system.
func ForegroundWindow() uintptr { return 0 }

// Mouse is not available on this system.
func Mouse(context.Context, MouseAction) error { return ErrUnsupported }

// Keyboard is not available on this system.
func Keyboard(context.Context, KeyAction) error { return ErrUnsupported }

func vkForChar(rune) (uint16, bool) { return 0, false }
