//go:build windows

package main

import (
	"runtime"
	"syscall"
	"testing"
	"unsafe"
)

func TestMousePacketLayoutAndFlags(t *testing.T) {
	p := mousePacket{x: -4, y: 9}
	p.header.size = uint32(unsafe.Sizeof(p))
	if unsafe.Sizeof(p) != unsafe.Sizeof(p.header)+24 ||
		unsafe.Offsetof(p.x) != unsafe.Sizeof(p.header)+12 ||
		unsafe.Offsetof(p.y) != unsafe.Sizeof(p.header)+16 || !p.relative() {
		t.Fatalf("invalid RAWMOUSE layout: %+v", p)
	}
	p.flags = mouseMoveAbsolute
	if p.relative() {
		t.Error("absolute report treated as relative")
	}
	p.flags = 0
	p.header.kind = 1
	if p.relative() {
		t.Error("non-mouse report accepted")
	}
	p.header.kind = 0
	p.header.size--
	if p.relative() {
		t.Error("short packet accepted")
	}
	p.header.size++
	p.x, p.y = 0, 0
	if p.relative() {
		t.Error("button-only event counted as motion")
	}
}

// Verify the window procedure lifetime without creating a visible window,
// injecting device input or changing the position of the system cursor.
func TestWindowMouseLifecycle(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	create := user32DLL.NewProc("CreateWindowExW")
	destroy := user32DLL.NewProc("DestroyWindow")
	name, err := syscall.UTF16PtrFromString("STATIC")
	if err != nil {
		t.Fatal(err)
	}
	const messageOnly = ^uintptr(2) // HWND_MESSAGE
	hwnd, _, err := create.Call(0, uintptr(unsafe.Pointer(name)), 0, 0, 0, 0, 0, 0, messageOnly, 0, 0, 0)
	if hwnd == 0 {
		t.Fatalf("CreateWindowExW: %v", err)
	}
	defer func() {
		if hwnd != 0 {
			destroy.Call(hwnd)
		}
	}()
	if newWindowMouse(0) != nil {
		t.Fatal("missing window should disable raw input")
	}
	source := newWindowMouse(hwnd)
	if source == nil || !source.Begin() {
		t.Fatal("registering relative mouse on message-only window failed")
	}
	if source.Begin() || newWindowMouse(hwnd).Begin() {
		t.Fatal("another stroke took ownership")
	}
	if len(source.Drain()) != 0 {
		t.Fatal("unexpected mouse reports before pumping events")
	}
	source.End()
	source.End()
	if _, ok := mouseWindows.Load(hwnd); ok {
		t.Fatal("window retained after End")
	}
	if !source.Begin() {
		t.Fatal("could not register subsequent press")
	}
	if ok, _, err := destroy.Call(hwnd); ok == 0 {
		t.Fatalf("DestroyWindow: %v", err)
	}
	old := hwnd
	hwnd = 0
	if _, ok := mouseWindows.Load(old); ok || source.Begin() {
		t.Fatal("device still attached after window destruction")
	}
}
