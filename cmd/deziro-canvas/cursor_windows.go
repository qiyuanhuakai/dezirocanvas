//go:build windows

package main

import (
	"math"
	"syscall"
	"unsafe"
)

var (
	user32DLL           = syscall.NewLazyDLL("user32.dll")
	procClientToScreen  = user32DLL.NewProc("ClientToScreen")
	procSetCursorPos    = user32DLL.NewProc("SetCursorPos")
	procGetDpiForWindow = user32DLL.NewProc("GetDpiForWindow")
	procGetDpiForSystem = user32DLL.NewProc("GetDpiForSystem")
	procGetClientRect   = user32DLL.NewProc("GetClientRect")
)

type winPoint struct {
	X int32
	Y int32
}

type winRect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

// resolveWindowDPI queries the exact per-window DPI matching MyGo's Windows
// surface (`dpiOf(hwnd)` in mygo/internal/windows/win32.go), falling back to
// system DPI, the caller-supplied scale factor, or 96 DPI.
func resolveWindowDPI(hwnd uintptr, fallbackScale float64) int {
	if hwnd != 0 && procGetDpiForWindow.Find() == nil {
		if d, _, _ := procGetDpiForWindow.Call(hwnd); d > 0 {
			return int(d)
		}
	}
	if procGetDpiForSystem.Find() == nil {
		if d, _, _ := procGetDpiForSystem.Call(); d > 0 {
			return int(d)
		}
	}
	return dpiFromScale(fallbackScale)
}

// warpWindowCursor warps the Windows OS cursor to the exact physical screen
// pixel corresponding to logical canvas DIP coordinates (canvasX, canvasY)
// inside hwnd's client area.
//
// In MyGo's Windows backend (`internal/windows/surface.go`), pointer events are
// converted from client physical pixels to logical DIPs via:
//
//	dip = float64(clientPx) * 96 / float64(dpiOf(hwnd))
//
// Computing the exact inverse with GetDpiForWindow(hwnd) and mapping through
// ClientToScreen(hwnd, &pt) guarantees pixel-accurate cursor alignment across
// single-monitor, multi-monitor, negative-origin, and mixed-DPI setups without
// depending on MyGo's synthetic dipSpace minDPI offsets.
func warpWindowCursor(hwnd uintptr, fallbackScale float64, canvasX, canvasY float64) bool {
	if hwnd == 0 || math.IsNaN(canvasX) || math.IsInf(canvasX, 0) || math.IsNaN(canvasY) || math.IsInf(canvasY, 0) {
		return false
	}
	if procClientToScreen.Find() != nil || procSetCursorPos.Find() != nil {
		return false
	}

	dpi := resolveWindowDPI(hwnd, fallbackScale)
	px, py := canvasDIPToClientPixels(canvasX, canvasY, dpi)

	// Clamp to the window's client area so a stroke ending near the screen edge
	// never warps the cursor outside the overlay window.
	if procGetClientRect.Find() == nil {
		var rc winRect
		if ok, _, _ := procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc))); ok != 0 {
			if rc.Right > rc.Left && rc.Bottom > rc.Top {
				px, py = clampClientPixels(px, py, rc.Left, rc.Top, rc.Right-1, rc.Bottom-1)
			}
		}
	}

	pt := winPoint{X: px, Y: py}
	if ok, _, _ := procClientToScreen.Call(hwnd, uintptr(unsafe.Pointer(&pt))); ok == 0 {
		return false
	}
	ok, _, _ := procSetCursorPos.Call(uintptr(pt.X), uintptr(pt.Y))
	return ok != 0
}
