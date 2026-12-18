//go:build windows && (amd64 || arm64)

package desktop

import (
	"errors"
	"fmt"
	"runtime"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

// variant mirrors Win32 VARIANT (24 bytes on 64-bit Windows).
type variant struct {
	vt  uint16
	r1  uint16
	r2  uint16
	r3  uint16
	val uintptr
	pad uintptr
}

// safeArray mirrors the head of Win32 SAFEARRAY.
type safeArray struct {
	cDims      uint16
	fFeatures  uint16
	cbElements uint32
	cLocks     uint32
	pvData     uintptr
	rgsabound  [1]struct {
		cElements uint32
		lLbound   int32
	}
}

func variantString(v *variant) string {
	switch v.vt {
	case 8: // VT_BSTR
		if v.val == 0 {
			return ""
		}
		n := *(*uint32)(unsafe.Add(ptrAt(v.val), -4)) / 2
		return windows.UTF16ToString(unsafe.Slice((*uint16)(ptrAt(v.val)), n))
	case 31: // VT_LPWSTR
		if v.val == 0 {
			return ""
		}
		return windows.UTF16PtrToString((*uint16)(ptrAt(v.val)))
	}
	return ""
}

func variantBool(v *variant) bool {
	switch v.vt {
	case 11: // VT_BOOL
		return *(*int16)(unsafe.Pointer(&v.val)) != 0
	case 3: // VT_I4
		return int32(uint32(v.val)) != 0
	}
	return false
}

func variantInt(v *variant) int32 {
	switch v.vt {
	case 3: // VT_I4
		return int32(uint32(v.val))
	case 21: // VT_UI4
		return int32(uint32(v.val))
	case 2: // VT_I2
		return int32(int16(uint16(v.val)))
	}
	return 0
}

func variantRect(v *variant) (int, int, int, int) {
	if v.vt != 0x2005 || v.val == 0 { // VT_ARRAY | VT_R8
		return 0, 0, 0, 0
	}
	sa := (*safeArray)(ptrAt(v.val))
	if sa.pvData == 0 || sa.rgsabound[0].cElements < 4 {
		return 0, 0, 0, 0
	}
	d := unsafe.Slice((*float64)(ptrAt(sa.pvData)), 4)
	return int(d[0]), int(d[1]), int(d[2]), int(d[3])
}
func newBSTR(s string) uintptr {
	u := utf16.Encode([]rune(s))
	var p uintptr
	if len(u) == 0 {
		p, _, _ = procSysAllocStringLen.Call(0, 0)
		return p
	}
	p, _, _ = procSysAllocStringLen.Call(uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)))
	runtime.KeepAlive(u)
	return p
}

func getPattern(el uintptr, id int32) (uintptr, error) {
	var p uintptr
	if _, err := comCall(el, 16, uintptr(id), uintptr(unsafe.Pointer(&p))); err != nil || p == 0 {
		return 0, errors.New("the control does not support this UI Automation pattern")
	}
	return p, nil
}

func uiaInvoke(el uintptr) error {
	pat, err := getPattern(el, uiaPatternInvoke)
	if err != nil {
		return errors.New("the control cannot be invoked (no Invoke pattern); try desktop_mouse on its coordinates")
	}
	defer releaseCOM(pat)
	if _, err := comCall(pat, 3); err != nil {
		return fmt.Errorf("could not invoke the control: %w", err)
	}
	return nil
}

func uiaSetValue(el uintptr, text string) error {
	pat, err := getPattern(el, uiaPatternValue)
	if err != nil {
		return errors.New("the control does not accept a value (no Value pattern)")
	}
	defer releaseCOM(pat)
	b := newBSTR(text)
	if b == 0 {
		return errors.New("could not allocate the value text")
	}
	defer procSysFreeString.Call(b)
	if _, err := comCall(pat, 3, b); err != nil {
		return fmt.Errorf("could not set the value: %w", err)
	}
	return nil
}

func uiaGetValue(el uintptr) string {
	if v := propString(el, uiaPropValueValue); v != "" {
		return v
	}
	pat, err := getPattern(el, uiaPatternValue)
	if err != nil {
		return ""
	}
	defer releaseCOM(pat)
	var b uintptr
	if _, err := comCall(pat, 4, uintptr(unsafe.Pointer(&b))); err != nil || b == 0 {
		return ""
	}
	defer procSysFreeString.Call(b)
	n := *(*uint32)(unsafe.Add(ptrAt(b), -4)) / 2
	return windows.UTF16ToString(unsafe.Slice((*uint16)(ptrAt(b)), n))
}

// controlTypeName turns a UI Automation ControlType id into a short word.
func controlTypeName(id int32) string {
	if s, ok := controlTypeNames[id]; ok {
		return s
	}
	return "control"
}

var controlTypeNames = map[int32]string{
	50000: "button", 50001: "calendar", 50002: "checkbox", 50003: "combobox",
	50004: "edit", 50005: "hyperlink", 50006: "image", 50007: "listitem",
	50008: "list", 50009: "menu", 50010: "menubar", 50011: "menuitem",
	50012: "progressbar", 50013: "radiobutton", 50014: "scrollbar", 50015: "slider",
	50016: "spinner", 50017: "statusbar", 50018: "tab", 50019: "tabitem",
	50020: "text", 50021: "toolbar", 50022: "tooltip", 50023: "tree",
	50024: "treeitem", 50025: "custom", 50026: "group", 50027: "thumb",
	50028: "datagrid", 50029: "dataitem", 50030: "document", 50031: "splitbutton",
	50032: "window", 50033: "pane", 50034: "header", 50035: "headeritem",
	50036: "table", 50037: "titlebar", 50038: "separator", 50039: "semanticzoom",
	50040: "appbar",
}
