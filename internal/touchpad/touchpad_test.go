package touchpad

import (
	"math"
	"sync"
	"testing"
	"time"
)

func almostEqual(a, b, eps float64) bool {
	return math.Abs(a-b) <= eps
}

func TestNormalizeAndClamp(t *testing.T) {
	tests := []struct {
		name string
		in   float64
		want float64
	}{
		{"zero", 0.0, 0.0},
		{"one", 1.0, 1.0},
		{"mid", 0.375, 0.375},
		{"negative", -0.25, 0.0},
		{"above_one", 1.75, 1.0},
		{"nan", math.NaN(), 0.0},
		{"neg_inf", math.Inf(-1), 0.0},
		{"pos_inf", math.Inf(1), 1.0},
	}
	for _, tc := range tests {
		if got := ClampNorm(tc.in); !almostEqual(got, tc.want, 1e-12) {
			t.Errorf("ClampNorm(%s: %v) = %v, want %v", tc.name, tc.in, got, tc.want)
		}
	}

	if got := NormalizeCoord(500, 0, 1000); !almostEqual(got, 0.5, 1e-12) {
		t.Fatalf("NormalizeCoord(500,0,1000) = %v, want 0.5", got)
	}
	if got := NormalizeCoord(-50, 0, 1000); got != 0.0 {
		t.Fatalf("NormalizeCoord(-50,0,1000) = %v, want 0.0", got)
	}
	if got := NormalizeCoord(1500, 0, 1000); got != 1.0 {
		t.Fatalf("NormalizeCoord(1500,0,1000) = %v, want 1.0", got)
	}
	if got := NormalizeCoord(250, 100, 400); !almostEqual(got, 0.5, 1e-12) {
		t.Fatalf("NormalizeCoord(250,100,400) = %v, want 0.5", got)
	}
	if got := NormalizeCoord(10, 100, 100); got != 0.0 {
		t.Fatalf("NormalizeCoord with zero span = %v, want 0.0", got)
	}
	if got := NormalizeCoord(10, 200, 100); got != 0.0 {
		t.Fatalf("NormalizeCoord with inverted span = %v, want 0.0", got)
	}

	s := (Sample{NormX: -0.5, NormY: 2.3, Contact: true}).Normalized()
	if s.NormX != 0.0 || s.NormY != 1.0 {
		t.Fatalf("Sample.Normalized() = (%v,%v), want (0,1)", s.NormX, s.NormY)
	}
}

func TestMappingTargetParseAndString(t *testing.T) {
	if MapToZoomBox.String() != "zoombox" {
		t.Fatalf("MapToZoomBox.String() = %q", MapToZoomBox.String())
	}
	if MapToCanvas.String() != "canvas" {
		t.Fatalf("MapToCanvas.String() = %q", MapToCanvas.String())
	}
	if ParseMappingTarget("canvas") != MapToCanvas {
		t.Fatalf("ParseMappingTarget(canvas) != MapToCanvas")
	}
	if ParseMappingTarget("  CANVAS ") != MapToCanvas {
		t.Fatalf("ParseMappingTarget(CANVAS) != MapToCanvas")
	}
	if ParseMappingTarget("zoombox") != MapToZoomBox {
		t.Fatalf("ParseMappingTarget(zoombox) != MapToZoomBox")
	}
	if ParseMappingTarget("unknown") != MapToZoomBox {
		t.Fatalf("ParseMappingTarget(unknown) should default to MapToZoomBox")
	}
}

func TestDeviceInfoAspectRatioAndHIDPhysicalUnits(t *testing.T) {
	// Default 16:10 when neither physical nor logical dims are set.
	empty := DeviceInfo{}
	if got := empty.AspectRatio(); !almostEqual(got, DefaultTouchpadAspect, 1e-9) {
		t.Fatalf("empty DeviceInfo.AspectRatio() = %v, want %v", got, DefaultTouchpadAspect)
	}

	// Logical fallback when physical is missing.
	logicalOnly := DeviceInfo{LogicalMinX: 0, LogicalMaxX: 3000, LogicalMinY: 0, LogicalMaxY: 2000}
	if got := logicalOnly.AspectRatio(); !almostEqual(got, 1.5, 1e-9) {
		t.Fatalf("logical DeviceInfo.AspectRatio() = %v, want 1.5", got)
	}

	// Physical takes precedence over logical.
	phys := DeviceInfo{
		LogicalMinX:    0,
		LogicalMaxX:    4000,
		LogicalMinY:    0,
		LogicalMaxY:    1000,
		PhysicalWidth:  120.0,
		PhysicalHeight: 75.0,
	}
	if got := phys.AspectRatio(); !almostEqual(got, 1.6, 1e-9) {
		t.Fatalf("physical DeviceInfo.AspectRatio() = %v, want 1.6", got)
	}

	// HID SI Linear (cm, 0x11) with UnitsExp = 0xE (-2 -> 0.1 mm): 1050 -> 105.0 mm.
	if mm := decodeHIDPhysicalSpanMM(0, 1050, 0x11, 0xE); !almostEqual(mm, 105.0, 1e-6) {
		t.Fatalf("decodeHIDPhysicalSpanMM(SI cm, -2) = %v, want 105.0", mm)
	}
	// HID English Linear (inch, 0x13) with UnitsExp = 0xD (-3 -> 0.001 in): 4000 -> 101.6 mm.
	if mm := decodeHIDPhysicalSpanMM(0, 4000, 0x13, 0xD); !almostEqual(mm, 101.6, 1e-6) {
		t.Fatalf("decodeHIDPhysicalSpanMM(English in, -3) = %v, want 101.6", mm)
	}
	// Invalid unit system returns 0.
	if mm := decodeHIDPhysicalSpanMM(0, 1000, 0x00, 0); mm != 0 {
		t.Fatalf("decodeHIDPhysicalSpanMM(invalid) = %v, want 0", mm)
	}
}

func TestMapperPreserveAspectAndCircleRoundness(t *testing.T) {
	// Physical 120mm x 75mm touchpad (aspect = 1.6).
	info := DeviceInfo{PhysicalWidth: 120, PhysicalHeight: 75, Available: true}
	mapper := NewMapper(MapToZoomBox, true, info)

	// Case 1: Wide ZoomBox (560 x 180, aspect 3.11 > 1.6) -> height-fit, centered horizontally.
	zoomRect := Rect{X: 100, Y: 500, W: 560, H: 180}
	activeZoom := mapper.ActiveRect(zoomRect)
	wantW := 180.0 * 1.6 // 288.0
	if !almostEqual(activeZoom.W, wantW, 1e-6) || !almostEqual(activeZoom.H, 180.0, 1e-6) {
		t.Fatalf("wide ZoomBox ActiveRect = %+v, want W=%v H=180", activeZoom, wantW)
	}
	if !almostEqual(activeZoom.X, 100+(560-wantW)/2, 1e-6) || !almostEqual(activeZoom.Y, 500, 1e-6) {
		t.Fatalf("wide ZoomBox ActiveRect origin = (%v,%v), want (%v,500)", activeZoom.X, activeZoom.Y, 100+(560-wantW)/2)
	}

	// Verify a physical 20mm-radius circle drawn on the touchpad maps to an exact screen circle!
	rMM := 20.0
	cx, cy := mapper.Map(0.5, 0.5, zoomRect)
	rx, _ := mapper.Map(0.5+rMM/info.PhysicalWidth, 0.5, zoomRect)
	_, ry := mapper.Map(0.5, 0.5+rMM/info.PhysicalHeight, zoomRect)
	screenRadiusX := rx - cx
	screenRadiusY := ry - cy
	if !almostEqual(screenRadiusX, screenRadiusY, 1e-6) {
		t.Fatalf("circle stretched in ZoomBox: rx=%v, ry=%v (ratio=%v)", screenRadiusX, screenRadiusY, screenRadiusX/screenRadiusY)
	}

	// Case 2: Tall/square Canvas rect (800 x 800, aspect 1.0 < 1.6) -> width-fit, centered vertically.
	tallRect := Rect{X: 0, Y: 0, W: 800, H: 800}
	activeTall := mapper.ActiveRect(tallRect)
	wantH := 800.0 / 1.6 // 500.0
	if !almostEqual(activeTall.W, 800.0, 1e-6) || !almostEqual(activeTall.H, wantH, 1e-6) {
		t.Fatalf("tall Canvas ActiveRect = %+v, want W=800 H=%v", activeTall, wantH)
	}
	if !almostEqual(activeTall.X, 0, 1e-6) || !almostEqual(activeTall.Y, 150, 1e-6) {
		t.Fatalf("tall Canvas ActiveRect origin = (%v,%v), want (0,150)", activeTall.X, activeTall.Y)
	}
	cx2, cy2 := mapper.Map(0.5, 0.5, tallRect)
	rx2, _ := mapper.Map(0.5+rMM/info.PhysicalWidth, 0.5, tallRect)
	_, ry2 := mapper.Map(0.5, 0.5+rMM/info.PhysicalHeight, tallRect)
	if !almostEqual(rx2-cx2, ry2-cy2, 1e-6) {
		t.Fatalf("circle stretched in tall Canvas: rx=%v, ry=%v", rx2-cx2, ry2-cy2)
	}

	// Case 3: Fill mode (PreserveAspect = false) covers full target rect.
	fillMapper := NewMapper(MapToCanvas, false, info)
	x0, y0 := fillMapper.Map(-1, -1, zoomRect)
	x1, y1 := fillMapper.Map(2, 2, zoomRect)
	if !almostEqual(x0, 100, 1e-6) || !almostEqual(y0, 500, 1e-6) ||
		!almostEqual(x1, 660, 1e-6) || !almostEqual(y1, 680, 1e-6) {
		t.Fatalf("fill mode bounds = (%v,%v)..(%v,%v), want (100,500)..(660,680)", x0, y0, x1, y1)
	}
}

func TestMapperTargetResolutionZoomBoxFallback(t *testing.T) {
	canvasRect := Rect{X: 0, Y: 0, W: 1920, H: 1080}
	zoomRect := Rect{X: 680, Y: 820, W: 560, H: 180}

	// MapToZoomBox uses ZoomBox when open...
	mZoom := Mapper{Target: MapToZoomBox, PreserveAspect: false}
	x, y, resolved := mZoom.MapToTarget(0.5, 0.5, canvasRect, zoomRect, true)
	if resolved != MapToZoomBox {
		t.Fatalf("expected MapToZoomBox when open, got %v", resolved)
	}
	if !almostEqual(x, 680+280, 1e-6) || !almostEqual(y, 820+90, 1e-6) {
		t.Fatalf("ZoomBox center = (%v,%v), want (960,910)", x, y)
	}

	// ...and falls back to Canvas when ZoomBox is closed.
	x, y, resolved = mZoom.MapToTarget(0.5, 0.5, canvasRect, zoomRect, false)
	if resolved != MapToCanvas {
		t.Fatalf("expected fallback to MapToCanvas when closed, got %v", resolved)
	}
	if !almostEqual(x, 960, 1e-6) || !almostEqual(y, 540, 1e-6) {
		t.Fatalf("Canvas fallback center = (%v,%v), want (960,540)", x, y)
	}

	// MapToCanvas always targets Canvas even if ZoomBox is open.
	mCanvas := Mapper{Target: MapToCanvas, PreserveAspect: false}
	_, _, resolved = mCanvas.MapToTarget(0.5, 0.5, canvasRect, zoomRect, true)
	if resolved != MapToCanvas {
		t.Fatalf("MapToCanvas should always target canvas, got %v", resolved)
	}
}

func TestFilterSingleFingerLifecycleAndMultiFingerRejection(t *testing.T) {
	f := NewFilterSingleFinger()
	t0 := time.Unix(1700000000, 0)

	// 1. Hover/up before touch is ignored.
	if _, act := f.Process(Sample{NormX: 0.2, NormY: 0.2, Contact: false, ContactID: 1, ContactCount: 1, Timestamp: t0}); act != FilterIgnore {
		t.Fatalf("expected FilterIgnore for non-contact before touch, got %v", act)
	}

	// 2. Single-finger down -> move -> up.
	out, act := f.Process(Sample{NormX: -0.1, NormY: 0.3, Contact: true, ContactID: 7, ContactCount: 1, Timestamp: t0.Add(10 * time.Millisecond)})
	if act != FilterDown || !out.Contact || out.NormX != 0.0 || !almostEqual(out.NormY, 0.3, 1e-12) {
		t.Fatalf("expected clamped FilterDown, got act=%v out=%+v", act, out)
	}
	if id, locked := f.PrimaryContactID(); !locked || id != 7 {
		t.Fatalf("PrimaryContactID = (%d,%v), want (7,true)", id, locked)
	}

	// Move on primary finger.
	out, act = f.Process(Sample{NormX: 0.4, NormY: 0.5, Contact: true, ContactID: 7, ContactCount: 1, Timestamp: t0.Add(20 * time.Millisecond)})
	if act != FilterMove || !out.Contact || !almostEqual(out.NormX, 0.4, 1e-12) {
		t.Fatalf("expected FilterMove, got act=%v out=%+v", act, out)
	}

	// Clean lift on primary finger.
	out, act = f.Process(Sample{NormX: 0.4, NormY: 0.5, Contact: false, ContactID: 7, ContactCount: 1, Timestamp: t0.Add(30 * time.Millisecond)})
	if act != FilterUp || out.Contact {
		t.Fatalf("expected FilterUp with Contact=false, got act=%v out=%+v", act, out)
	}
	if f.IsLocked() {
		t.Fatalf("expected filter unlocked after FilterUp")
	}

	// 3. Two-finger scroll with staggered lift MUST NOT draw any stray line.
	t1 := t0.Add(100 * time.Millisecond)
	if _, act := f.Process(Sample{NormX: 0.2, NormY: 0.2, Contact: true, ContactID: 1, ContactCount: 2, Timestamp: t1}); act != FilterIgnore {
		t.Fatalf("2-finger contact 1 should be ignored, got %v", act)
	}
	if _, act := f.Process(Sample{NormX: 0.3, NormY: 0.2, Contact: true, ContactID: 2, ContactCount: 2, Timestamp: t1}); act != FilterIgnore {
		t.Fatalf("2-finger contact 2 should be ignored, got %v", act)
	}
	if !f.IsMultiTouchBlocked() {
		t.Fatalf("expected IsMultiTouchBlocked() == true during 2-finger gesture")
	}
	// Finger 2 lifts while finger 1 remains down for one more frame.
	if _, act := f.Process(Sample{NormX: 0.3, NormY: 0.25, Contact: false, ContactID: 2, ContactCount: 2, Timestamp: t1.Add(10 * time.Millisecond)}); act != FilterIgnore {
		t.Fatalf("staggered lift finger 2 should be ignored, got %v", act)
	}
	if _, act := f.Process(Sample{NormX: 0.22, NormY: 0.25, Contact: true, ContactID: 1, ContactCount: 1, Timestamp: t1.Add(20 * time.Millisecond)}); act != FilterIgnore {
		t.Fatalf("remaining finger 1 after 2-finger scroll must still be ignored, got %v", act)
	}
	// Finger 1 finally lifts -> unblocks!
	if _, act := f.Process(Sample{NormX: 0.22, NormY: 0.25, Contact: false, ContactID: 1, ContactCount: 1, Timestamp: t1.Add(30 * time.Millisecond)}); act != FilterIgnore {
		t.Fatalf("final lift after 2-finger scroll should be ignored, got %v", act)
	}
	if f.IsMultiTouchBlocked() {
		t.Fatalf("expected IsMultiTouchBlocked() == false once all fingers lifted")
	}

	// 4. Next single-finger stroke works normally, then gets canceled cleanly by palm/2nd finger.
	t2 := t1.Add(60 * time.Millisecond)
	if _, act := f.Process(Sample{NormX: 0.5, NormY: 0.5, Contact: true, ContactID: 10, ContactCount: 1, Timestamp: t2}); act != FilterDown {
		t.Fatalf("expected FilterDown after multi-touch cleared, got %v", act)
	}
	// Palm/2nd finger lands mid-stroke -> immediate FilterCancel with primary ContactID & Contact=false.
	cancel, act := f.Process(Sample{NormX: 0.8, NormY: 0.9, Contact: true, ContactID: 11, ContactCount: 2, Timestamp: t2.Add(10 * time.Millisecond)})
	if act != FilterCancel || cancel.Contact || cancel.ContactID != 10 {
		t.Fatalf("expected FilterCancel for primary ID 10, got act=%v out=%+v", act, cancel)
	}
	if f.IsLocked() || !f.IsMultiTouchBlocked() {
		t.Fatalf("after cancel: locked=%v blocked=%v, want false/true", f.IsLocked(), f.IsMultiTouchBlocked())
	}

	// Simultaneous lift of both fingers in same scan frame unblocks cleanly!
	if _, act := f.Process(Sample{NormX: 0.5, NormY: 0.5, Contact: false, ContactID: 10, ContactCount: 2, Timestamp: t2.Add(20 * time.Millisecond)}); act != FilterIgnore {
		t.Fatalf("simultaneous lift 1 should be ignored, got %v", act)
	}
	if _, act := f.Process(Sample{NormX: 0.8, NormY: 0.9, Contact: false, ContactID: 11, ContactCount: 2, Timestamp: t2.Add(20 * time.Millisecond)}); act != FilterIgnore {
		t.Fatalf("simultaneous lift 2 should be ignored, got %v", act)
	}
	if f.IsMultiTouchBlocked() {
		t.Fatalf("expected simultaneous 2-finger lift to clear multi-touch block")
	}

	// 5. Stale-gap recovery if a firmware lift packet was lost.
	t3 := t2.Add(40 * time.Millisecond)
	_, _ = f.Process(Sample{NormX: 0.1, NormY: 0.1, Contact: true, ContactID: 20, ContactCount: 2, Timestamp: t3})
	if !f.IsMultiTouchBlocked() {
		t.Fatalf("expected blocked")
	}
	// 300ms later, fresh single-finger contact begins without prior lift packet.
	if _, act := f.Process(Sample{NormX: 0.6, NormY: 0.6, Contact: true, ContactID: 21, ContactCount: 1, Timestamp: t3.Add(300 * time.Millisecond)}); act != FilterDown {
		t.Fatalf("expected stale-gap recovery to allow FilterDown, got %v", act)
	}

	// Reset clears everything.
	f.Reset()
	if f.IsLocked() || f.IsMultiTouchBlocked() {
		t.Fatalf("Reset() did not clear filter state")
	}
}

func TestShouldSuppressMouseFailSafeTimeout(t *testing.T) {
	base := int64(1_000_000_000) // 1s monotonic
	timeout := DefaultSuppressTimeout

	// Active contact within 10ms -> suppress.
	if !ShouldSuppressMouse(true, true, true, base, base+(10*time.Millisecond).Nanoseconds(), timeout) {
		t.Fatalf("expected suppression while enabled + suppress + contact + elapsed=10ms")
	}
	// Active contact at 79ms -> still suppress.
	if !ShouldSuppressMouse(true, true, true, base, base+(79*time.Millisecond).Nanoseconds(), timeout) {
		t.Fatalf("expected suppression at 79ms (< 80ms)")
	}
	// Fail-safe boundary: at exact 80ms -> MUST allow mouse!
	if ShouldSuppressMouse(true, true, true, base, base+(80*time.Millisecond).Nanoseconds(), timeout) {
		t.Fatalf("fail-safe MUST allow mouse at exact 80ms timeout")
	}
	// Past timeout (120ms) -> MUST allow mouse!
	if ShouldSuppressMouse(true, true, true, base, base+(120*time.Millisecond).Nanoseconds(), timeout) {
		t.Fatalf("fail-safe MUST allow mouse past 80ms timeout")
	}
	// Disabled mode -> MUST allow mouse!
	if ShouldSuppressMouse(false, true, true, base, base+(5*time.Millisecond).Nanoseconds(), timeout) {
		t.Fatalf("MUST allow mouse when Enabled == false")
	}
	// Suppress flag off -> MUST allow mouse!
	if ShouldSuppressMouse(true, false, true, base, base+(5*time.Millisecond).Nanoseconds(), timeout) {
		t.Fatalf("MUST allow mouse when SuppressMouseWhileContact == false")
	}
	// No finger contact -> MUST allow mouse!
	if ShouldSuppressMouse(true, true, false, base, base+(5*time.Millisecond).Nanoseconds(), timeout) {
		t.Fatalf("MUST allow mouse when ContactDown == false")
	}
	// Zero/missing HID timestamp -> MUST fail open!
	if ShouldSuppressMouse(true, true, true, 0, base, timeout) {
		t.Fatalf("MUST fail open when lastHIDMonoNano == 0")
	}
	// Clock skew (now < last) -> MUST fail open!
	if ShouldSuppressMouse(true, true, true, base, base-1000, timeout) {
		t.Fatalf("MUST fail open when now < last")
	}
}

func TestReaderLifecycleSmokeAndConcurrency(t *testing.T) {
	cfg := DefaultConfig()
	cfg.OnSample = func(Sample) {}

	r := NewReader(cfg)
	if r.IsEnabled() {
		t.Fatalf("DefaultConfig should start disabled")
	}
	if !r.SuppressMouseWhileContact() {
		t.Fatalf("DefaultConfig should have SuppressMouseWhileContact == true")
	}
	if r.Target() != MapToZoomBox {
		t.Fatalf("DefaultConfig target = %v, want MapToZoomBox", r.Target())
	}

	// Safe Stop/Close before Start.
	r.Stop()

	// Start/Stop cycle 1 (disabled -> no WH_MOUSE_LL installed).
	if err := r.Start(); err != nil {
		t.Fatalf("Reader.Start() failed: %v", err)
	}
	// Idempotent second Start.
	if err := r.Start(); err != nil {
		t.Fatalf("idempotent Reader.Start() failed: %v", err)
	}

	// Toggle enabled/target/suppress concurrently to verify race safety and hook sync.
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				r.SetEnabled(j%2 == 0)
				r.SetSuppressMouseWhileContact(j%3 == 0)
				r.SetTarget(MappingTarget(j % 2))
				r.SetPreserveAspect(j%2 == 1)
				_ = r.IsEnabled()
				_ = r.Available()
				_ = r.IsContactDown()
				_ = r.LastHIDTime()
				_ = r.DeviceInfo()
				_ = r.Mapper()
			}
		}(i)
	}
	wg.Wait()

	// Disable and Close cleanly (must never leave hook installed or deadlock).
	r.SetEnabled(false)
	if err := r.Close(); err != nil {
		t.Fatalf("Reader.Close() failed: %v", err)
	}
	// Idempotent second Stop.
	r.Stop()

	// Start/Stop cycle 2 (starts enabled with suppression, then stops cleanly).
	r.SetSuppressMouseWhileContact(true)
	r.SetEnabled(true)
	if err := r.Start(); err != nil {
		t.Fatalf("Reader.Start() cycle 2 failed: %v", err)
	}
	// Without a live finger touching the touchpad, IsContactDown() must be false.
	if r.IsContactDown() {
		t.Fatalf("IsContactDown() should be false when no HID finger report arrived")
	}
	r.Stop()
	if r.IsEnabled() {
		t.Fatalf("Stop() must leave Reader disabled for mouse safety")
	}
}
