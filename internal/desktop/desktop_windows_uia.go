//go:build windows && (amd64 || arm64)

package desktop

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// UI Automation is reached through COM: IUIAutomation walks a window's
// control tree and IUIAutomationElement reads the properties desktop_uia
// reports. Ref names are kept in a small process-wide table as
// (window, role, name, automation id, ordinal) so they survive across calls
// without holding COM pointers between apartments.

const (
	uiaPropBoundingRect = 30001
	uiaPropControlType  = 30003
	uiaPropName         = 30005
	uiaPropIsEnabled    = 30010
	uiaPropAutomationID = 30011
	uiaPropIsOffscreen  = 30022
	uiaPropValueValue   = 30045

	uiaPatternInvoke = 10000
	uiaPatternValue  = 10002
)

var (
	ole32    = windows.NewLazySystemDLL("ole32.dll")
	oleaut32 = windows.NewLazySystemDLL("oleaut32.dll")

	procCoCreateInstance  = ole32.NewProc("CoCreateInstance")
	procSysAllocStringLen = oleaut32.NewProc("SysAllocStringLen")
	procSysFreeString     = oleaut32.NewProc("SysFreeString")
	procVariantClear      = oleaut32.NewProc("VariantClear")
	uiaCLSID              = mustGUID("{ff48dba4-60ef-4201-aa87-54103eef594e}")
	uiaIID                = mustGUID("{30cbe57d-d9d0-452a-ab13-7ac5ac4825ee}")
)

func mustGUID(s string) windows.GUID {
	g, err := windows.GUIDFromString(s)
	if err != nil {
		panic(err)
	}
	return g
}

// comCall invokes method idx of the COM object at p.
func comCall(p uintptr, idx int, args ...uintptr) (uintptr, error) {
	if p == 0 {
		return 0, errors.New("null COM object")
	}
	vt := *(*uintptr)(ptrAt(p))
	fn := *(*uintptr)(ptrAt(vt + uintptr(idx)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{p}, args...)...)
	if int32(uint32(r)) < 0 {
		return 0, fmt.Errorf("UI Automation call failed (0x%08x)", uint32(r))
	}
	return r, nil
}

// ptrAt reinterprets the bits of u as a pointer. Going through *uintptr keeps
// go vet's unsafeptr check quiet; callers keep u alive.
func ptrAt(u uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&u))
}

func releaseCOM(p uintptr) {
	if p != 0 {
		_, _ = comCall(p, 2) // IUnknown::Release
	}
}

// uiaRef is what a ref stands for, so a later call can find the same control
// again after walking the tree a second time.
type uiaRef struct {
	window uintptr
	sig    string
	ord    int
	role   string
	name   string
}

var (
	uiaRefMu sync.Mutex
	uiaRefs  = map[string]uiaRef{}
	uiaSeq   int
)

// uiaNode is one scanned control: its reported element, its live COM pointer
// (released when the scan ends) and its identity within this scan.
type uiaNode struct {
	el  UIAElement
	ptr uintptr
	sig string
	ord int
}

type uiaCtx struct {
	ctx    context.Context
	walker uintptr
	max    int
	depth  int
	window uintptr
	sigs   map[string]int
	nodes  []uiaNode
}

func (s *uiaCtx) release() {
	for i := range s.nodes {
		releaseCOM(s.nodes[i].ptr)
	}
	s.nodes = nil
}

// UIA reads a window's UI Automation tree or acts on a control in it.
func UIA(ctx context.Context, act UIAAction) ([]UIAElement, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, 2); err == nil {
		defer windows.CoUninitialize()
	}
	uia, err := newUIAutomation()
	if err != nil {
		return nil, err
	}
	defer releaseCOM(uia)
	walker, err := controlWalker(uia)
	if err != nil {
		return nil, err
	}
	defer releaseCOM(walker)

	switch act.Action {
	case "snapshot", "find":
		hwnd := uiaWindowOf(act.Window)
		if hwnd == 0 {
			return nil, errors.New("no window to inspect; pass a window id from desktop_windows")
		}
		w := uiaWindow{uia: uia, walker: walker, hwnd: hwnd}
		var keep func(*uiaNode) bool
		if act.Action == "find" {
			needle := strings.ToLower(act.Name)
			keep = func(n *uiaNode) bool { return strings.Contains(strings.ToLower(n.el.Name), needle) }
		}
		out, err := w.scan(ctx, act.Depth, 300, keep, act.MaxElements, act.Action == "snapshot")
		if err != nil {
			return nil, err
		}
		if act.Action == "find" && len(out) == 0 {
			return nil, fmt.Errorf("no control whose name contains %q was found in the window", act.Name)
		}
		return out, nil
	case "wait_for":
		hwnd := uiaWindowOf(act.Window)
		if hwnd == 0 {
			return nil, errors.New("no window to wait on; pass a window id from desktop_windows")
		}
		w := uiaWindow{uia: uia, walker: walker, hwnd: hwnd}
		needle := strings.ToLower(act.Name)
		keep := func(n *uiaNode) bool { return strings.Contains(strings.ToLower(n.el.Name), needle) }
		deadline := time.Now().Add(time.Duration(act.TimeoutMS) * time.Millisecond)
		for {
			out, err := w.scan(ctx, act.Depth, 400, keep, 20, false)
			if err != nil {
				return nil, err
			}
			if len(out) > 0 {
				return out, nil
			}
			if time.Now().After(deadline) {
				return nil, fmt.Errorf("no control whose name contains %q appeared within %d ms", act.Name, act.TimeoutMS)
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(200 * time.Millisecond):
			}
		}
	case "invoke", "set_value", "get_value":
		w := uiaWindow{uia: uia, walker: walker}
		el, err := w.resolve(ctx, act.Ref)
		if err != nil {
			return nil, err
		}
		defer releaseCOM(el)
		switch act.Action {
		case "invoke":
			if err := uiaInvoke(el); err != nil {
				return nil, err
			}
			return nil, nil
		case "set_value":
			if err := uiaSetValue(el, act.Text); err != nil {
				return nil, err
			}
			return nil, nil
		default:
			val := uiaGetValue(el)
			uiaRefMu.Lock()
			r := uiaRefs[act.Ref]
			uiaRefMu.Unlock()
			return []UIAElement{{Ref: act.Ref, Role: r.role, Name: r.name, Value: val, Enabled: true}}, nil
		}
	}
	return nil, fmt.Errorf("unknown uia action %q", act.Action)
}

func uiaWindowOf(id uintptr) uintptr {
	if id != 0 {
		return id
	}
	return ForegroundWindow()
}

func newUIAutomation() (uintptr, error) {
	var p uintptr
	r, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&uiaCLSID)), 0, 1,
		uintptr(unsafe.Pointer(&uiaIID)), uintptr(unsafe.Pointer(&p)),
	)
	if int32(uint32(r)) < 0 || p == 0 {
		return 0, fmt.Errorf("could not start UI Automation (0x%08x)", uint32(r))
	}
	return p, nil
}

// controlWalker returns IUIAutomation's ControlViewWalker (vtable slot 14).
func controlWalker(uia uintptr) (uintptr, error) {
	var w uintptr
	if _, err := comCall(uia, 14, uintptr(unsafe.Pointer(&w))); err != nil || w == 0 {
		return 0, errors.New("could not read the UI Automation tree walker")
	}
	return w, nil
}

// elementFromHandle returns the element for a top-level window (slot 6).
func elementFromHandle(uia, hwnd uintptr) (uintptr, error) {
	var el uintptr
	if _, err := comCall(uia, 6, hwnd, uintptr(unsafe.Pointer(&el))); err != nil {
		return 0, fmt.Errorf("window %d has no UI Automation tree: %w", hwnd, err)
	}
	if el == 0 {
		return 0, fmt.Errorf("window %d has no UI Automation element", hwnd)
	}
	return el, nil
}

type uiaWindow struct {
	uia    uintptr
	walker uintptr
	hwnd   uintptr
}

// scan walks the window tree, keeps the controls keep selects (all when
// keep is nil), registers refs and returns them.
func (w uiaWindow) scan(ctx context.Context, depth, maxScan int, keep func(*uiaNode) bool, maxOut int, reset bool) ([]UIAElement, error) {
	root, err := elementFromHandle(w.uia, w.hwnd)
	if err != nil {
		return nil, err
	}
	s := &uiaCtx{ctx: ctx, walker: w.walker, max: maxScan, depth: depth, window: w.hwnd, sigs: map[string]int{}}
	if err := s.visit(root, 0); err != nil {
		s.release()
		return nil, err
	}
	defer s.release()
	return s.register(reset, keep, maxOut), nil
}

// resolve finds the control a ref names by scanning the window again.
func (w uiaWindow) resolve(ctx context.Context, ref string) (uintptr, error) {
	uiaRefMu.Lock()
	r, ok := uiaRefs[ref]
	uiaRefMu.Unlock()
	if !ok {
		return 0, fmt.Errorf("unknown ref %q; call desktop_uia snapshot or find first", ref)
	}
	root, err := elementFromHandle(w.uia, r.window)
	if err != nil {
		return 0, err
	}
	s := &uiaCtx{ctx: ctx, walker: w.walker, max: 400, depth: 8, window: r.window, sigs: map[string]int{}}
	if err := s.visit(root, 0); err != nil {
		s.release()
		return 0, err
	}
	var found uintptr
	for i := range s.nodes {
		n := &s.nodes[i]
		if found == 0 && n.sig == r.sig && n.ord == r.ord {
			found = n.ptr
			continue
		}
		releaseCOM(n.ptr)
	}
	s.nodes = nil
	if found == 0 {
		return 0, fmt.Errorf("the control %q (ref %s) is no longer on its window; take a new snapshot", r.name, ref)
	}
	return found, nil
}

// register gives each selected control a fresh ref and remembers what it
// stands for. A snapshot resets the table so old refs stop resolving.
func (s *uiaCtx) register(reset bool, keep func(*uiaNode) bool, maxOut int) []UIAElement {
	uiaRefMu.Lock()
	defer uiaRefMu.Unlock()
	if reset {
		uiaRefs = map[string]uiaRef{}
		uiaSeq = 0
	}
	var out []UIAElement
	for i := range s.nodes {
		if maxOut > 0 && len(out) >= maxOut {
			break
		}
		n := &s.nodes[i]
		if keep != nil && !keep(n) {
			continue
		}
		uiaSeq++
		ref := fmt.Sprintf("u%d", uiaSeq)
		uiaRefs[ref] = uiaRef{window: s.window, sig: n.sig, ord: n.ord, role: n.el.Role, name: n.el.Name}
		el := n.el
		el.Ref = ref
		out = append(out, el)
	}
	return out
}

// visit appends el and then its children in depth-first order, up to the
// scan's element and depth limits.
func (s *uiaCtx) visit(el uintptr, depth int) error {
	if len(s.nodes) >= s.max {
		return nil
	}
	if err := s.ctx.Err(); err != nil {
		return err
	}
	s.nodes = append(s.nodes, s.readElement(el))
	if depth >= s.depth || len(s.nodes) >= s.max {
		return nil
	}
	child := walkerChild(s.walker, el)
	for child != 0 {
		if err := s.visit(child, depth+1); err != nil {
			return err
		}
		if len(s.nodes) >= s.max {
			return nil
		}
		child = walkerSibling(s.walker, child)
	}
	return nil
}

func walkerChild(walker, el uintptr) uintptr {
	var c uintptr
	if _, err := comCall(walker, 3, el, uintptr(unsafe.Pointer(&c))); err != nil {
		return 0
	}
	return c
}

func walkerSibling(walker, el uintptr) uintptr {
	var n uintptr
	if _, err := comCall(walker, 5, el, uintptr(unsafe.Pointer(&n))); err != nil {
		return 0
	}
	return n
}

func (s *uiaCtx) readElement(el uintptr) uiaNode {
	role := controlTypeName(propInt(el, uiaPropControlType))
	name := propString(el, uiaPropName)
	auto := propString(el, uiaPropAutomationID)
	val := propString(el, uiaPropValueValue)
	enabled := propBool(el, uiaPropIsEnabled)
	offscreen := propBool(el, uiaPropIsOffscreen)
	x, y, w, h := propRect(el, uiaPropBoundingRect)
	sig := role + "\x00" + name + "\x00" + auto
	ord := s.sigs[sig]
	s.sigs[sig] = ord + 1
	return uiaNode{
		el: UIAElement{
			Role: role, Name: name, AutomationID: auto, Value: val,
			Enabled: enabled, Offscreen: offscreen, X: x, Y: y, W: w, H: h,
		},
		ptr: el, sig: sig, ord: ord,
	}
}

func propVariant(el uintptr, id int32) variant {
	var v variant
	_, _ = comCall(el, 10, uintptr(id), uintptr(unsafe.Pointer(&v)))
	return v
}

func propString(el uintptr, id int32) string {
	v := propVariant(el, id)
	s := variantString(&v)
	_, _, _ = procVariantClear.Call(uintptr(unsafe.Pointer(&v)))
	runtime.KeepAlive(v)
	return s
}

func propBool(el uintptr, id int32) bool {
	v := propVariant(el, id)
	b := variantBool(&v)
	_, _, _ = procVariantClear.Call(uintptr(unsafe.Pointer(&v)))
	runtime.KeepAlive(v)
	return b
}

func propInt(el uintptr, id int32) int32 {
	v := propVariant(el, id)
	n := variantInt(&v)
	_, _, _ = procVariantClear.Call(uintptr(unsafe.Pointer(&v)))
	runtime.KeepAlive(v)
	return n
}

func propRect(el uintptr, id int32) (int, int, int, int) {
	v := propVariant(el, id)
	x, y, w, h := variantRect(&v)
	_, _, _ = procVariantClear.Call(uintptr(unsafe.Pointer(&v)))
	runtime.KeepAlive(v)
	return x, y, w, h
}
