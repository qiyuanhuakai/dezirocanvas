//go:build windows

package main

import (
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
)

// The MyGo overlay is non-activating. Register only for the duration of a
// user-initiated gesture and leave legacy events enabled for the UI, releases
// and fallback. All window operations run on the owning MyGo UI thread.
const (
	wmRawInput         = 0x00ff
	wmNonClientDestroy = 0x0082
	ridInput           = 0x10000003
	ridevInputSink     = 0x100
	ridevRemove        = 1
	mouseMoveAbsolute  = 1
)

var (
	commonControls    = syscall.NewLazyDLL("comctl32.dll")
	setSubclass       = commonControls.NewProc("SetWindowSubclass")
	removeSubclass    = commonControls.NewProc("RemoveWindowSubclass")
	forwardSubclass   = commonControls.NewProc("DefSubclassProc")
	registerMouse     = user32DLL.NewProc("RegisterRawInputDevices")
	getMouseInput     = user32DLL.NewProc("GetRawInputData")
	mouseWindows      sync.Map // HWND -> *windowMouse, only while capturing
	mouseCallback     uintptr
	mouseCallbackOnce sync.Once
)

type rawMouseDevice struct {
	page, usage uint16
	flags       uint32
	window      uintptr
}

type mouseHeader struct {
	kind, size    uint32
	device, param uintptr
}

// RAWINPUTHEADER followed by RAWMOUSE. The button union is DWORD aligned.
type mousePacket struct {
	header              mouseHeader
	flags               uint16
	_                   uint16
	buttons, rawButtons uint32
	x, y                int32
	extra               uint32
}

func (p mousePacket) relative() bool {
	return p.header.kind == 0 && p.header.size >= uint32(unsafe.Sizeof(p)) &&
		p.flags&mouseMoveAbsolute == 0 && (p.x != 0 || p.y != 0)
}

type windowMouse struct {
	hwnd   uintptr
	active bool
	queue  []ink.MouseDelta
}

func newWindowMouse(hwnd uintptr) ink.RelativeMouse {
	if hwnd == 0 || setSubclass.Find() != nil || removeSubclass.Find() != nil || forwardSubclass.Find() != nil ||
		registerMouse.Find() != nil || getMouseInput.Find() != nil {
		return nil
	}
	mouseCallbackOnce.Do(func() { mouseCallback = syscall.NewCallback(mouseWindowProc) })
	return &windowMouse{hwnd: hwnd}
}

func (m *windowMouse) Begin() bool {
	if m.active || m.hwnd == 0 {
		return false
	}
	if _, occupied := mouseWindows.LoadOrStore(m.hwnd, m); occupied {
		return false
	}
	if ok, _, _ := setSubclass.Call(m.hwnd, mouseCallback, 1, 0); ok == 0 {
		mouseWindows.Delete(m.hwnd)
		return false
	}
	device := rawMouseDevice{page: 1, usage: 2, flags: ridevInputSink, window: m.hwnd}
	if ok, _, _ := registerMouse.Call(uintptr(unsafe.Pointer(&device)), 1, unsafe.Sizeof(device)); ok == 0 {
		removeSubclass.Call(m.hwnd, mouseCallback, 1)
		mouseWindows.Delete(m.hwnd)
		return false
	}
	m.active = true
	return true
}

func (m *windowMouse) Drain() []ink.MouseDelta {
	q := m.queue
	m.queue = nil
	return q
}

func (m *windowMouse) End() {
	if !m.active {
		return
	}
	m.active = false
	device := rawMouseDevice{page: 1, usage: 2, flags: ridevRemove}
	registerMouse.Call(uintptr(unsafe.Pointer(&device)), 1, unsafe.Sizeof(device))
	removeSubclass.Call(m.hwnd, mouseCallback, 1)
	mouseWindows.Delete(m.hwnd)
	m.queue = nil
}

func mouseWindowProc(hwnd, msg, wp, lp, id, ref uintptr) uintptr {
	if msg == wmRawInput || msg == wmNonClientDestroy {
		if value, ok := mouseWindows.Load(hwnd); ok {
			m := value.(*windowMouse)
			if msg == wmNonClientDestroy {
				m.End()
				m.hwnd = 0
			} else if m.active {
				var packet mousePacket
				size := uint32(unsafe.Sizeof(packet))
				n, _, _ := getMouseInput.Call(lp, ridInput, uintptr(unsafe.Pointer(&packet)), uintptr(unsafe.Pointer(&size)), unsafe.Sizeof(packet.header))
				if n == unsafe.Sizeof(packet) && packet.relative() {
					m.queue = append(m.queue, ink.MouseDelta{DX: packet.x, DY: packet.y, T: time.Now()})
				}
			}
		}
	}
	// Let MyGo and DefWindowProc finish processing, including the required
	// foreground WM_INPUT cleanup.
	result, _, _ := forwardSubclass.Call(hwnd, msg, wp, lp)
	return result
}
