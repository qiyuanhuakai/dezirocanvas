//go:build windows

package touchpad

import (
	"testing"
	"time"
	"unsafe"
)

func TestWindowsHIDStructABISizes(t *testing.T) {
	if got := unsafe.Sizeof(hidpCaps{}); got != 64 {
		t.Fatalf("sizeof(hidpCaps) = %d, want 64", got)
	}
	if got := unsafe.Sizeof(hidpValueCaps{}); got != 72 {
		t.Fatalf("sizeof(hidpValueCaps) = %d, want 72", got)
	}
	if got := unsafe.Sizeof(hidpButtonCaps{}); got != 72 {
		t.Fatalf("sizeof(hidpButtonCaps) = %d, want 72", got)
	}
	if got := unsafe.Sizeof(ridDeviceInfoHID{}); got != 32 {
		t.Fatalf("sizeof(ridDeviceInfoHID) = %d, want 32", got)
	}
	if got := unsafe.Sizeof(rawHIDHeader{}); got != 8 {
		t.Fatalf("sizeof(rawHIDHeader) = %d, want 8", got)
	}
	// Pointer-width-dependent Win32 structs.
	ptrSize := unsafe.Sizeof(uintptr(0))
	if ptrSize == 8 {
		if got := unsafe.Sizeof(rawInputHeader{}); got != 24 {
			t.Fatalf("sizeof(rawInputHeader) on 64-bit = %d, want 24", got)
		}
		if got := unsafe.Sizeof(rawInputDevice{}); got != 16 {
			t.Fatalf("sizeof(rawInputDevice) on 64-bit = %d, want 16", got)
		}
		if got := unsafe.Sizeof(rawInputDeviceList{}); got != 16 {
			t.Fatalf("sizeof(rawInputDeviceList) on 64-bit = %d, want 16", got)
		}
		if got := unsafe.Sizeof(wndClassExW{}); got != 80 {
			t.Fatalf("sizeof(wndClassExW) on 64-bit = %d, want 80", got)
		}
		if got := unsafe.Sizeof(winMsg{}); got != 48 {
			t.Fatalf("sizeof(winMsg) on 64-bit = %d, want 48", got)
		}
	} else {
		if got := unsafe.Sizeof(rawInputHeader{}); got != 16 {
			t.Fatalf("sizeof(rawInputHeader) on 32-bit = %d, want 16", got)
		}
		if got := unsafe.Sizeof(rawInputDevice{}); got != 12 {
			t.Fatalf("sizeof(rawInputDevice) on 32-bit = %d, want 12", got)
		}
		if got := unsafe.Sizeof(rawInputDeviceList{}); got != 8 {
			t.Fatalf("sizeof(rawInputDeviceList) on 32-bit = %d, want 8", got)
		}
		if got := unsafe.Sizeof(winMsg{}); got != 28 {
			t.Fatalf("sizeof(winMsg) on 32-bit = %d, want 28", got)
		}
	}

	// Verify HIDP_VALUE_CAPS / HIDP_BUTTON_CAPS union offset is exactly 56.
	var vc hidpValueCaps
	if off := unsafe.Offsetof(vc.usageMin); off != 56 {
		t.Fatalf("offsetof(hidpValueCaps.usageMin) = %d, want 56", off)
	}
	var bc hidpButtonCaps
	if off := unsafe.Offsetof(bc.usageMin); off != 56 {
		t.Fatalf("offsetof(hidpButtonCaps.usageMin) = %d, want 56", off)
	}
}

func TestWindowsReaderSuppressionFailSafeAndUnhook(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.SuppressMouseWhileContact = true
	r := NewReader(cfg)

	if err := r.Start(); err != nil {
		t.Fatalf("Start() failed: %v", err)
	}
	defer r.Stop()

	// Simulate an active HID contact right now -> shouldSuppressMouseNow is true.
	nowMono := monotonicNowNano()
	r.lastHIDMono.Store(nowMono)
	r.lastHIDWall.Store(time.Now().UnixNano())
	r.contactDown.Store(true)
	if !r.shouldSuppressMouseNow() {
		t.Fatalf("expected shouldSuppressMouseNow() == true during fresh contact")
	}
	if !r.IsContactDown() {
		t.Fatalf("expected IsContactDown() == true during fresh contact")
	}

	// Simulate stale HID timestamp (> 80ms ago) -> fail-safe MUST allow mouse!
	r.lastHIDMono.Store(nowMono - (90 * time.Millisecond).Nanoseconds())
	if r.shouldSuppressMouseNow() {
		t.Fatalf("fail-safe MUST return false when last HID report is > 80ms old")
	}
	if r.IsContactDown() {
		t.Fatalf("IsContactDown() MUST return false when last HID report is stale")
	}

	// Re-arm fresh contact, then SetEnabled(false) must immediately disengage suppression.
	r.lastHIDMono.Store(monotonicNowNano())
	r.contactDown.Store(true)
	r.SetEnabled(false)
	if r.shouldSuppressMouseNow() {
		t.Fatalf("SetEnabled(false) must immediately disable mouse suppression")
	}

	// Stop must cleanly clear activeHookReader and unhook WH_MOUSE_LL.
	r.Stop()
	if activeHookReader.Load() == r {
		t.Fatalf("Stop() left reader registered as activeHookReader")
	}
}
