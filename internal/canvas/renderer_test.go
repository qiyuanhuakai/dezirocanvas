package canvas

import (
	"math"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
)

func boolPtr(v bool) *bool { return &v }

func drawHorizontalStroke(c *Controller, y float64, x0, x1 float64, steps int, t0 time.Time, dt time.Duration) time.Time {
	t := t0
	c.HandlePointerAt(ui.PointerPress, x0, y, 0, t)
	for i := 1; i <= steps; i++ {
		t = t.Add(dt)
		frac := float64(i) / float64(steps)
		x := x0 + (x1-x0)*frac
		c.HandlePointerAt(ui.PointerMove, x, y, 0, t)
	}
	t = t.Add(dt)
	c.HandlePointerAt(ui.PointerRelease, x1, y, 0, t)
	return t
}

func clearStaticDirtyForTest(c *Controller) {
	c.mu.Lock()
	c.staticDirty = false
	c.mu.Unlock()
}

func TestPhysicalSizeDPIScaling(t *testing.T) {
	cases := []struct {
		name         string
		w, h, scale  float64
		wantW, wantH int
	}{
		{"100% 1080p", 1920, 1080, 1.0, 1920, 1080},
		{"125% fractional", 1536, 864, 1.25, 1920, 1080},
		{"150% HiDPI", 1280, 720, 1.5, 1920, 1080},
		{"200% Retina", 1440, 900, 2.0, 2880, 1800},
		{"invalid zero scale defaults to 1", 800, 600, 0, 800, 600},
		{"clamps minimum 1x1", 0, 0, 1.5, 1, 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotW, gotH := PhysicalSize(tc.w, tc.h, tc.scale)
			if gotW != tc.wantW || gotH != tc.wantH {
				t.Fatalf("PhysicalSize(%v, %v, %v) = (%d, %d), want (%d, %d)",
					tc.w, tc.h, tc.scale, gotW, gotH, tc.wantW, tc.wantH)
			}
		})
	}
}

func TestStaticLayerBakeAndRebakeTriggers(t *testing.T) {
	var drawStates []bool
	var histEvents [][2]bool

	ctrl := NewController(Config{
		Mode:          ink.ToolPen,
		Color:         ink.RGB(0xE6, 0x39, 0x46),
		BaseWidth:     6.0,
		HoldToDraw:    true,
		HoldKey:       ink.HoldKeySpace,
		MouseFallback: boolPtr(true),
		OnDrawingChanged: func(drawing bool) {
			drawStates = append(drawStates, drawing)
		},
		OnHistoryChanged: func(canUndo, canRedo bool) {
			histEvents = append(histEvents, [2]bool{canUndo, canRedo})
		},
	})

	if !ctrl.StaticDirty() || ctrl.LastBakeReason() != BakeInitial {
		t.Fatalf("expected initial staticDirty=true (BakeInitial), got dirty=%v reason=%v",
			ctrl.StaticDirty(), ctrl.LastBakeReason())
	}

	// Simulate initial bake completed.
	ctrl.SetDisplaySize(1920, 1080, 1.5)
	if !ctrl.StaticDirty() || ctrl.LastBakeReason() != BakeResize {
		t.Fatalf("expected SetDisplaySize to mark BakeResize, got dirty=%v reason=%v",
			ctrl.StaticDirty(), ctrl.LastBakeReason())
	}
	clearStaticDirtyForTest(ctrl)

	// Calling SetDisplaySize with identical values must NOT trigger redundant rebake.
	ctrl.SetDisplaySize(1920, 1080, 1.5)
	if ctrl.StaticDirty() {
		t.Fatalf("identical SetDisplaySize should not dirty Static Layer")
	}

	t0 := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)

	// Hovering & moving while drawing MUST NOT dirty Static Layer (Active Layer only).
	ctrl.HandlePointerAt(ui.PointerMove, 100, 100, 0, t0)
	if ctrl.StaticDirty() {
		t.Fatalf("cursor hover should not dirty Static Layer")
	}
	nib, hasNib := ctrl.NibPosition()
	if !hasNib || math.Abs(nib.X-100) > 1 || math.Abs(nib.Y-100) > 1 {
		t.Fatalf("expected filtered nib near (100,100), got (%v, %v) hasNib=%v", nib.X, nib.Y, hasNib)
	}

	ctrl.HandlePointerAt(ui.PointerPress, 100, 100, 0, t0.Add(10*time.Millisecond))
	ctrl.HandlePointerAt(ui.PointerMove, 140, 105, 0, t0.Add(25*time.Millisecond))
	ctrl.HandlePointerAt(ui.PointerMove, 180, 110, 0, t0.Add(40*time.Millisecond))
	if !ctrl.IsDrawing() {
		t.Fatalf("expected controller to be actively drawing")
	}
	if ctrl.StaticDirty() {
		t.Fatalf("live stroke updates must render on Active Layer without dirtying Static Layer")
	}

	// Pen-up MUST bake completed stroke to Static Layer and update history.
	ctrl.HandlePointerAt(ui.PointerRelease, 220, 110, 0, t0.Add(55*time.Millisecond))
	if ctrl.IsDrawing() {
		t.Fatalf("expected drawing=false after pen-up")
	}
	if !ctrl.StaticDirty() || ctrl.LastBakeReason() != BakePenUp {
		t.Fatalf("expected BakePenUp on pen-up, got dirty=%v reason=%v", ctrl.StaticDirty(), ctrl.LastBakeReason())
	}
	if ctrl.Document().Count() != 1 {
		t.Fatalf("expected 1 stroke in Document, got %d", ctrl.Document().Count())
	}
	if len(drawStates) != 2 || !drawStates[0] || drawStates[1] {
		t.Fatalf("expected OnDrawingChanged [true, false], got %v", drawStates)
	}

	// Undo triggers BakeUndo.
	clearStaticDirtyForTest(ctrl)
	if !ctrl.Undo() {
		t.Fatalf("expected Undo to succeed")
	}
	if !ctrl.StaticDirty() || ctrl.LastBakeReason() != BakeUndo {
		t.Fatalf("expected BakeUndo, got dirty=%v reason=%v", ctrl.StaticDirty(), ctrl.LastBakeReason())
	}
	if ctrl.Document().Count() != 0 {
		t.Fatalf("expected 0 strokes after Undo, got %d", ctrl.Document().Count())
	}

	// No-op Undo on empty stack must not dirty Static Layer.
	clearStaticDirtyForTest(ctrl)
	if ctrl.Undo() {
		t.Fatalf("expected second Undo to return false")
	}
	if ctrl.StaticDirty() {
		t.Fatalf("no-op Undo must not dirty Static Layer")
	}

	// Redo triggers BakeRedo.
	if !ctrl.Redo() {
		t.Fatalf("expected Redo to succeed")
	}
	if !ctrl.StaticDirty() || ctrl.LastBakeReason() != BakeRedo {
		t.Fatalf("expected BakeRedo, got dirty=%v reason=%v", ctrl.StaticDirty(), ctrl.LastBakeReason())
	}

	// Clear triggers BakeClear.
	clearStaticDirtyForTest(ctrl)
	if !ctrl.Clear() {
		t.Fatalf("expected Clear to return true")
	}
	if !ctrl.StaticDirty() || ctrl.LastBakeReason() != BakeClear {
		t.Fatalf("expected BakeClear, got dirty=%v reason=%v", ctrl.StaticDirty(), ctrl.LastBakeReason())
	}
	if len(histEvents) < 4 {
		t.Fatalf("expected history callbacks for push/undo/redo/clear, got %d", len(histEvents))
	}
}

func TestWholeStrokeEraserRebake(t *testing.T) {
	ctrl := NewController(Config{
		Mode:          ink.ToolPen,
		BaseWidth:     6.0,
		EraserRadius:  16.0,
		MouseFallback: boolPtr(true),
	})

	t0 := time.Date(2026, 12, 19, 10, 5, 0, 0, time.UTC)
	t1 := drawHorizontalStroke(ctrl, 200, 100, 300, 10, t0, 15*time.Millisecond)
	if ctrl.Document().Count() != 1 {
		t.Fatalf("expected 1 stroke before erase, got %d", ctrl.Document().Count())
	}

	ctrl.SetMode(ink.ToolEraser)
	clearStaticDirtyForTest(ctrl)

	// Erase far away from the stroke -> no hit, no rebake.
	ctrl.HandlePointerAt(ui.PointerPress, 500, 500, 0, t1.Add(20*time.Millisecond))
	ctrl.HandlePointerAt(ui.PointerRelease, 500, 500, 0, t1.Add(35*time.Millisecond))
	if ctrl.StaticDirty() || ctrl.Document().Count() != 1 {
		t.Fatalf("eraser miss should not erase or dirty Static Layer")
	}

	// Drag across the stroke at (200, 200) -> erases whole stroke and triggers BakeErase.
	ctrl.HandlePointerAt(ui.PointerPress, 200, 170, 0, t1.Add(50*time.Millisecond))
	ctrl.HandlePointerAt(ui.PointerMove, 200, 200, 0, t1.Add(65*time.Millisecond))
	ctrl.HandlePointerAt(ui.PointerRelease, 200, 230, 0, t1.Add(80*time.Millisecond))

	if ctrl.Document().Count() != 0 {
		t.Fatalf("expected whole stroke erased, remaining=%d", ctrl.Document().Count())
	}
	if !ctrl.StaticDirty() || ctrl.LastBakeReason() != BakeErase {
		t.Fatalf("expected BakeErase after erasing stroke, got dirty=%v reason=%v",
			ctrl.StaticDirty(), ctrl.LastBakeReason())
	}
}

func TestHoldToDrawKeyAndModifierIsolation(t *testing.T) {
	ctrl := NewController(Config{
		Mode:          ink.ToolPen,
		HoldToDraw:    true,
		HoldKey:       ink.HoldKeyZ,
		MouseFallback: boolPtr(true),
	})

	t0 := time.Date(2026, 12, 19, 10, 10, 0, 0, time.UTC)
	ctrl.HandlePointerAt(ui.PointerMove, 50, 50, 0, t0)

	// Ctrl+Z must NOT be consumed as Hold-to-Draw (reserved for Undo shortcut).
	if ctrl.HandleKeyDown(ui.KeyEvent{Key: ui.KeyZ, Mods: ui.Ctrl}) {
		t.Fatalf("Ctrl+Z should not be consumed as Hold-to-Draw trigger")
	}
	if ctrl.IsDrawing() {
		t.Fatalf("Ctrl+Z must not start drawing")
	}

	// Plain Z starts Hold-to-Draw stroke.
	if !ctrl.HandleKeyDownAt(ui.KeyZ, false, t0.Add(10*time.Millisecond)) {
		t.Fatalf("expected plain Z key to engage Hold-to-Draw")
	}
	if !ctrl.IsDrawing() {
		t.Fatalf("expected drawing=true while Z is held")
	}

	ctrl.HandlePointerAt(ui.PointerMove, 120, 60, 0, t0.Add(30*time.Millisecond))
	// Pressing & releasing mouse while Z is still held must not prematurely finish the stroke.
	ctrl.HandlePointerAt(ui.PointerPress, 120, 60, 0, t0.Add(40*time.Millisecond))
	ctrl.HandlePointerAt(ui.PointerRelease, 140, 65, 0, t0.Add(55*time.Millisecond))
	if !ctrl.IsDrawing() {
		t.Fatalf("mouse release while trigger key is held must not prematurely end stroke")
	}

	// Releasing Z finishes and bakes the stroke.
	if !ctrl.HandleKeyUpAt(ui.KeyZ, t0.Add(70*time.Millisecond)) {
		t.Fatalf("expected Z release to be handled")
	}
	if ctrl.IsDrawing() || ctrl.Document().Count() != 1 {
		t.Fatalf("expected 1 baked stroke after Z release, drawing=%v count=%d",
			ctrl.IsDrawing(), ctrl.Document().Count())
	}
}

func TestLaserFadeLifecycleAndStaticLayerIsolation(t *testing.T) {
	ctrl := NewController(Config{
		Mode:          ink.ToolLaser,
		Color:         ink.RGB(0xFF, 0x2A, 0x55),
		BaseWidth:     6.0,
		MouseFallback: boolPtr(true),
	})
	clearStaticDirtyForTest(ctrl)

	t0 := time.Date(2026, 12, 19, 10, 15, 0, 0, time.UTC)
	endT := drawHorizontalStroke(ctrl, 300, 100, 400, 12, t0, 15*time.Millisecond)

	// Laser stroke must NOT dirty Static Layer or push persistent Undo strokes.
	if ctrl.StaticDirty() {
		t.Fatalf("laser stroke must render on Active Layer and never dirty Static Layer")
	}
	if ctrl.Document().Count() != 0 {
		t.Fatalf("laser stroke must not be stored as persistent stroke, count=%d", ctrl.Document().Count())
	}

	// Immediately after pen-up: active & bright.
	active, repaint := ctrl.TickLasers(endT.Add(100 * time.Millisecond))
	if active != 1 || !repaint {
		t.Fatalf("expected 1 active laser needing repaint at +100ms, got active=%d repaint=%v", active, repaint)
	}
	earlyLasers := ctrl.Document().ActiveLasers(endT.Add(100 * time.Millisecond))
	if len(earlyLasers) != 1 || earlyLasers[0].Alpha < 0.75 {
		t.Fatalf("expected high alpha at +100ms, got %+v", earlyLasers)
	}

	// Halfway through 1.5s fade: smoothly attenuated.
	midLasers := ctrl.Document().ActiveLasers(endT.Add(750 * time.Millisecond))
	if len(midLasers) != 1 || midLasers[0].Alpha <= 0.05 || midLasers[0].Alpha >= earlyLasers[0].Alpha {
		t.Fatalf("expected smooth mid-fade alpha at +750ms, got %+v", midLasers)
	}

	// After 1.5s fade duration: automatically removed and animation stops.
	activeAfter, repaintAfter := ctrl.TickLasers(endT.Add(1600 * time.Millisecond))
	if activeAfter != 0 || repaintAfter {
		t.Fatalf("expected laser expired and animation stopped at +1600ms, got active=%d repaint=%v",
			activeAfter, repaintAfter)
	}
}

func TestDwellShapeSnappingLiveAndPenUp(t *testing.T) {
	ctrl := NewController(Config{
		Mode:              ink.ToolPen,
		BaseWidth:         5.0,
		ShapeSnapping:     true,
		SnapDwellDuration: 300 * time.Millisecond,
		MouseFallback:     boolPtr(true),
	})

	t0 := time.Date(2026, 12, 19, 10, 20, 0, 0, time.UTC)

	// Draw a straight horizontal line long enough for line snapping (>60px).
	ctrl.HandlePointerAt(ui.PointerPress, 100, 200, 0, t0)
	tCur := t0
	for i := 1; i <= 16; i++ {
		tCur = tCur.Add(15 * time.Millisecond)
		x := 100 + float64(i)*15 // 100 -> 340
		ctrl.HandlePointerAt(ui.PointerMove, x, 200, 0, tCur)
	}

	// Before 300ms dwell: must not snap yet.
	if ctrl.EvaluateSnapDwell(tCur.Add(150 * time.Millisecond)) {
		t.Fatalf("should not snap before 300ms dwell duration")
	}

	// At 320ms dwell: snaps live preview to a crisp ShapeLine.
	if !ctrl.EvaluateSnapDwell(tCur.Add(320 * time.Millisecond)) {
		t.Fatalf("expected dwell snap to recognize straight line at 320ms")
	}
	snapped := ctrl.ActiveSnappedShape()
	if snapped == nil || snapped.Kind != ink.ShapeLine {
		t.Fatalf("expected live snapped ShapeLine, got %+v", snapped)
	}

	// Releasing pen commits the snapped stroke to Document.
	ctrl.HandlePointerAt(ui.PointerRelease, 340, 200, 0, tCur.Add(340*time.Millisecond))
	strokes := ctrl.Document().Strokes()
	if len(strokes) != 1 || strokes[0].SnappedShape == nil || strokes[0].SnappedShape.Kind != ink.ShapeLine {
		t.Fatalf("expected committed stroke to retain ShapeLine metadata, got %+v", strokes)
	}

	// Short stroke (like a Chinese stroke 一 of 25px) must NOT snap even after 400ms dwell.
	tShort := tCur.Add(500 * time.Millisecond)
	ctrl.HandlePointerAt(ui.PointerPress, 100, 260, 0, tShort)
	ctrl.HandlePointerAt(ui.PointerMove, 112, 260, 0, tShort.Add(20*time.Millisecond))
	ctrl.HandlePointerAt(ui.PointerMove, 125, 260, 0, tShort.Add(40*time.Millisecond))
	if ctrl.EvaluateSnapDwell(tShort.Add(450 * time.Millisecond)) {
		t.Fatalf("short 25px stroke must not false-trigger shape snapping")
	}
	ctrl.HandlePointerAt(ui.PointerRelease, 125, 260, 0, tShort.Add(460*time.Millisecond))
	strokes = ctrl.Document().Strokes()
	if len(strokes) != 2 || strokes[1].SnappedShape != nil {
		t.Fatalf("expected short stroke to stay freehand, got %+v", strokes[1].SnappedShape)
	}
}

func TestBuildUIPathSolidAndHollow(t *testing.T) {
	if p := BuildUIPath(nil); p != nil {
		t.Fatalf("expected nil path for empty subpaths")
	}
	if p := BuildUIPath([][][2]float64{{{0, 0}, {10, 10}}}); p != nil {
		t.Fatalf("expected nil path for <3 vertex contour")
	}

	solid := [][][2]float64{{{0, 0}, {100, 0}, {100, 20}, {0, 20}}}
	pSolid := BuildUIPath(solid)
	if pSolid == nil {
		t.Fatalf("expected non-nil path for solid contour")
	}
	if !pSolid.Contains(50, 10) {
		t.Fatalf("expected solid path to contain interior point (50, 10)")
	}

	// Hollow snapped rectangle: outer + inner contour using EvenOdd rule.
	hollow := [][][2]float64{
		{{0, 0}, {100, 0}, {100, 100}, {0, 100}},
		{{20, 20}, {20, 80}, {80, 80}, {80, 20}},
	}
	pHollow := BuildUIPath(hollow)
	if pHollow == nil {
		t.Fatalf("expected non-nil path for hollow contours")
	}
	if !pHollow.Contains(10, 50) {
		t.Fatalf("expected hollow ring wall point (10, 50) to be inside path")
	}
	if pHollow.Contains(50, 50) {
		t.Fatalf("expected hollow center point (50, 50) to be excluded by EvenOdd fill rule")
	}
}

func TestControllerConcurrentAccessRaceSafe(t *testing.T) {
	ctrl := NewController(Config{
		Mode:          ink.ToolPen,
		ShapeSnapping: true,
		HoldToDraw:    true,
		MouseFallback: boolPtr(true),
	})
	ctrl.SetDisplaySize(1920, 1080, 1.5)

	var wg sync.WaitGroup
	base := time.Now()

	wg.Add(3)
	go func() {
		defer wg.Done()
		for i := 0; i < 40; i++ {
			ts := base.Add(time.Duration(i*10) * time.Millisecond)
			ctrl.HandlePointerAt(ui.PointerPress, float64(100+i), 100, 0, ts)
			ctrl.HandlePointerAt(ui.PointerMove, float64(150+i), 120, 0, ts.Add(3*time.Millisecond))
			ctrl.HandlePointerAt(ui.PointerRelease, float64(180+i), 130, 0, ts.Add(6*time.Millisecond))
		}
	}()

	go func() {
		defer wg.Done()
		for i := 0; i < 40; i++ {
			ctrl.TickLasers(base.Add(time.Duration(i*50) * time.Millisecond))
			ctrl.EvaluateSnapDwell(base.Add(time.Duration(i*50) * time.Millisecond))
			_ = ctrl.StaticDirty()
			_, _ = ctrl.NibPosition()
		}
	}()

	go func() {
		defer wg.Done()
		for i := 0; i < 20; i++ {
			ctrl.SetBaseWidth(float64(4 + i%6))
			ctrl.SetSmoothing(float64(i%10) / 10.0)
			if i%5 == 0 {
				ctrl.Undo()
				ctrl.Redo()
			}
		}
	}()

	wg.Wait()
}

func TestSnapDwellTimerAndFocusLost(t *testing.T) {
	var scheduledFn func()
	cancelled := 0

	ctrl := NewController(Config{
		Mode:              ink.ToolPen,
		ShapeSnapping:     true,
		SnapDwellDuration: 300 * time.Millisecond,
		HoldToDraw:        true,
		HoldKey:           ink.HoldKeySpace,
		MouseFallback:     boolPtr(true),
	})
	ctrl.afterFunc = func(d time.Duration, fn func()) func() {
		scheduledFn = fn
		return func() { cancelled++ }
	}

	now := time.Now()
	ctrl.HandlePointerAt(ui.PointerMove, 50, 200, 0, now)
	ctrl.HandleKeyDownAt(ui.KeySpace, false, now.Add(5*time.Millisecond))
	for i := 1; i <= 15; i++ {
		ctrl.HandlePointerAt(ui.PointerMove, 50+float64(i)*16, 200, 0, now.Add(time.Duration(10+i*10)*time.Millisecond))
	}
	if scheduledFn == nil {
		t.Fatalf("expected dwell snap timer to be scheduled while drawing")
	}
	if cancelled == 0 {
		t.Fatalf("expected previous dwell timers to be cancelled on pointer moves")
	}

	// Simulate focus lost while Space is held -> cleanly finalizes stroke and releases key.
	ctrl.HandleFocusLost()
	if ctrl.IsDrawing() {
		t.Fatalf("expected HandleFocusLost to finish active stroke")
	}
	if ctrl.Document().Count() != 1 {
		t.Fatalf("expected stroke committed on HandleFocusLost, got %d", ctrl.Document().Count())
	}

	// Highlighter mode bakes translucent uniform-width stroke to Static Layer.
	ctrl.SetMode(ink.ToolHighlighter)
	clearStaticDirtyForTest(ctrl)
	drawHorizontalStroke(ctrl, 320, 100, 260, 8, now.Add(500*time.Millisecond), 15*time.Millisecond)
	if !ctrl.StaticDirty() || ctrl.LastBakeReason() != BakePenUp {
		t.Fatalf("expected Highlighter pen-up to bake to Static Layer")
	}
	strokes := ctrl.Document().Strokes()
	if len(strokes) != 2 || strokes[1].Style.Mode != ink.ToolHighlighter {
		t.Fatalf("expected second stroke to be ToolHighlighter")
	}
	if strokes[1].Style.EffectiveOpacity() >= 0.6 {
		t.Fatalf("expected translucent highlighter opacity, got %v", strokes[1].Style.EffectiveOpacity())
	}
}

func TestDefaultPenWidthAndThinningAPI(t *testing.T) {
	ctrl := NewController(Config{
		Mode:          ink.ToolPen,
		MouseFallback: boolPtr(true),
	})

	if math.Abs(ctrl.BaseWidth()-ink.DefaultPenWidth) > 1e-6 {
		t.Fatalf("expected default BaseWidth=%v, got %v", ink.DefaultPenWidth, ctrl.BaseWidth())
	}
	if math.Abs(ctrl.Thinning()-ink.DefaultPenThinning) > 1e-6 {
		t.Fatalf("expected default Thinning=%v, got %v", ink.DefaultPenThinning, ctrl.Thinning())
	}

	// Clamping at bounds [ink.MinThinning, ink.MaxThinning].
	ctrl.SetThinning(0.0)
	if ctrl.Thinning() != 0.0 {
		t.Fatalf("expected SetThinning(0.0) to allow uniform width 0.0, got %v", ctrl.Thinning())
	}
	ctrl.SetThinning(5.0)
	if math.Abs(ctrl.Thinning()-ink.MaxThinning) > 1e-6 {
		t.Fatalf("expected SetThinning(5.0) clamped to %v, got %v", ink.MaxThinning, ctrl.Thinning())
	}
	ctrl.SetThinning(-1.0)
	if math.Abs(ctrl.Thinning()-ink.MinThinning) > 1e-6 {
		t.Fatalf("expected SetThinning(-1.0) clamped to %v, got %v", ink.MinThinning, ctrl.Thinning())
	}

	// Verify active pen stroke inherits updated Thinning.
	ctrl.SetThinning(0.45)
	t0 := time.Date(2026, 12, 19, 14, 0, 0, 0, time.UTC)
	drawHorizontalStroke(ctrl, 120, 50, 220, 8, t0, 15*time.Millisecond)
	strokes := ctrl.Document().Strokes()
	if len(strokes) != 1 || math.Abs(strokes[0].Style.Thinning-0.45) > 1e-6 {
		t.Fatalf("expected committed stroke Thinning=0.45, got %+v", strokes)
	}
}

func TestHandwritingFeelControlsPredictionBeautifyAndSniper(t *testing.T) {
	ctrl := NewController(Config{
		Mode:          ink.ToolPen,
		BaseWidth:     4.0,
		HoldToDraw:    true,
		HoldKey:       ink.HoldKeySpace,
		MouseFallback: boolPtr(true),
	})

	// 1. Verify defaults for all 4 new handwriting-feel controls.
	if !ctrl.SniperSlowdown() {
		t.Fatalf("expected SniperSlowdown default true")
	}
	if math.Abs(ctrl.PrecisionScale()-ink.DefaultPrecisionScale) > 1e-6 {
		t.Fatalf("expected PrecisionScale default %v, got %v", ink.DefaultPrecisionScale, ctrl.PrecisionScale())
	}
	if !ctrl.BeautifyEnabled() {
		t.Fatalf("expected BeautifyEnabled default true")
	}
	if !ctrl.PredictionEnabled() {
		t.Fatalf("expected PredictionEnabled default true")
	}

	// Verify clamping of PrecisionScale [0.35, 1.0].
	ctrl.SetPrecisionScale(0.10)
	if math.Abs(ctrl.PrecisionScale()-ink.MinPrecisionScale) > 1e-6 {
		t.Fatalf("expected PrecisionScale clamped to %v, got %v", ink.MinPrecisionScale, ctrl.PrecisionScale())
	}
	ctrl.SetPrecisionScale(2.5)
	if math.Abs(ctrl.PrecisionScale()-ink.MaxPrecisionScale) > 1e-6 {
		t.Fatalf("expected PrecisionScale clamped to %v, got %v", ink.MaxPrecisionScale, ctrl.PrecisionScale())
	}
	ctrl.SetPrecisionScale(0.50)

	// 2. Verify 1-frame prediction extends live Active Layer outline WITHOUT mutating real points.
	t0 := time.Date(2026, 12, 19, 15, 10, 0, 0, time.UTC)
	ctrl.HandlePointerAt(ui.PointerPress, 100, 200, 0, t0)
	tCur := t0
	for i := 1; i <= 8; i++ {
		tCur = tCur.Add(16 * time.Millisecond)
		ctrl.HandlePointerAt(ui.PointerMove, 100+float64(i)*24, 200, 0, tCur)
	}

	ctrl.mu.Lock()
	realPts := ctrl.input.ActivePoints()
	predPts := ctrl.input.PredictedPoints(ctrl.predictionHorizon)
	outlineWithPred := append([][2]float64(nil), ctrl.activeOutline...)
	ctrl.mu.Unlock()

	if len(predPts) != len(realPts)+1 {
		t.Fatalf("expected transient PredictedPoints to append 1 predicted tip (real=%d, pred=%d)", len(realPts), len(predPts))
	}
	lastReal := realPts[len(realPts)-1]
	predTip := predPts[len(predPts)-1]
	if predTip.X <= lastReal.X {
		t.Fatalf("expected predicted tip X (%.2f) to lead last real X (%.2f)", predTip.X, lastReal.X)
	}

	maxXWithPred := ink.RectFromPoints(outlineWithPred).MaxX
	ctrl.SetPredictionEnabled(false)
	ctrl.mu.Lock()
	outlineWithoutPred := append([][2]float64(nil), ctrl.activeOutline...)
	realPtsAfter := ctrl.input.ActivePoints()
	ctrl.mu.Unlock()
	if len(realPtsAfter) != len(realPts) {
		t.Fatalf("Prediction must never mutate ActivePoints: before=%d after=%d", len(realPts), len(realPtsAfter))
	}
	maxXWithoutPred := ink.RectFromPoints(outlineWithoutPred).MaxX
	if maxXWithPred <= maxXWithoutPred+0.5 {
		t.Fatalf("expected Active Layer preview with prediction (maxX=%.2f) to lead unpredicted preview (maxX=%.2f)",
			maxXWithPred, maxXWithoutPred)
	}

	// Finish stroke -> verify real recorded stroke does NOT contain the discarded predicted tip.
	ctrl.SetPredictionEnabled(true)
	ctrl.SetBeautifyEnabled(false)
	ctrl.HandlePointerAt(ui.PointerRelease, 100+8*24, 200, 0, tCur.Add(16*time.Millisecond))
	strokes := ctrl.Document().Strokes()
	if len(strokes) != 1 {
		t.Fatalf("expected 1 finalized stroke, got %d", len(strokes))
	}
	if strokes[0].Bounds.MaxX > 100+8*24+10 {
		t.Fatalf("finalized stroke must not retain transient predicted tip: maxX=%.2f", strokes[0].Bounds.MaxX)
	}

	// 3. Verify Hold-to-Draw Sniper Slowdown (0.50x vs 1.00x).
	tSniper := tCur.Add(200 * time.Millisecond)
	ctrl.SetSniperSlowdown(true)
	ctrl.SetPrecisionScale(0.50)
	ctrl.HandlePointerAt(ui.PointerMove, 100, 300, 0, tSniper)
	ctrl.HandleKeyDownAt(ui.KeySpace, false, tSniper.Add(10*time.Millisecond))
	for i := 1; i <= 10; i++ {
		ctrl.HandlePointerAt(ui.PointerMove, 100+float64(i)*20, 300, 0, tSniper.Add(time.Duration(10+i*16)*time.Millisecond))
	}
	ctrl.HandleKeyUpAt(ui.KeySpace, tSniper.Add(200*time.Millisecond))
	sniperStroke := ctrl.Document().Strokes()[1]

	tNormal := tSniper.Add(400 * time.Millisecond)
	ctrl.SetSniperSlowdown(false)
	ctrl.HandlePointerAt(ui.PointerMove, 100, 360, 0, tNormal)
	ctrl.HandleKeyDownAt(ui.KeySpace, false, tNormal.Add(10*time.Millisecond))
	for i := 1; i <= 10; i++ {
		ctrl.HandlePointerAt(ui.PointerMove, 100+float64(i)*20, 360, 0, tNormal.Add(time.Duration(10+i*16)*time.Millisecond))
	}
	ctrl.HandleKeyUpAt(ui.KeySpace, tNormal.Add(200*time.Millisecond))
	normalStroke := ctrl.Document().Strokes()[2]

	ratio := sniperStroke.Bounds.Width() / normalStroke.Bounds.Width()
	if ratio < 0.40 || ratio > 0.62 {
		t.Fatalf("expected 0.50x sniper stroke width (~%.1f) to be roughly half of 1:1 stroke width (~%.1f), ratio=%.2f",
			sniperStroke.Bounds.Width(), normalStroke.Bounds.Width(), ratio)
	}

	// 4. Verify BeautifyEnabled toggle runs BeautifyStroke on pen-up without mutating snapped shapes.
	ctrl.SetBeautifyEnabled(true)
	tBeaut := tNormal.Add(400 * time.Millisecond)
	ctrl.HandlePointerAt(ui.PointerPress, 50, 420, 0, tBeaut)
	for i := 1; i <= 12; i++ {
		wob := 1.0
		if i%2 == 0 {
			wob = -1.0
		}
		ctrl.HandlePointerAt(ui.PointerMove, 50+float64(i)*15, 420+wob, 0, tBeaut.Add(time.Duration(i*16)*time.Millisecond))
	}
	ctrl.HandlePointerAt(ui.PointerRelease, 230, 420, 0, tBeaut.Add(220*time.Millisecond))
	if ctrl.Document().Count() != 4 {
		t.Fatalf("expected 4 strokes after beautified stroke, got %d", ctrl.Document().Count())
	}
}

func TestSniperKeyUpZeroJumpWithOnCursorWarp(t *testing.T) {
	t.Run("OnCursorWarp returning true syncs rawCursor with zero jump and zero feedback loop", func(t *testing.T) {
		var warpCalls []ink.Vec2
		ctrl := NewController(Config{
			Mode:           ink.ToolPen,
			HoldToDraw:     true,
			HoldKey:        ink.HoldKeySpace,
			SniperSlowdown: boolPtr(true),
			PrecisionScale: 0.50,
			Smoothing:      0.5,
			MouseFallback:  boolPtr(true),
			OnCursorWarp: func(x, y float64) bool {
				warpCalls = append(warpCalls, ink.Vec2{X: x, Y: y})
				return true
			},
		})

		t0 := time.Date(2026, 12, 19, 15, 30, 0, 0, time.UTC)
		ctrl.HandlePointerAt(ui.PointerMove, 100, 200, 0, t0)
		ctrl.HandleKeyDownAt(ui.KeySpace, false, t0.Add(16*time.Millisecond))

		tCur := t0.Add(16 * time.Millisecond)
		for i := 1; i <= 10; i++ {
			tCur = tCur.Add(16 * time.Millisecond)
			ctrl.HandlePointerAt(ui.PointerMove, 100+float64(i)*20, 200, 0, tCur)
		}
		nibBeforeRelease, ok := ctrl.NibPosition()
		if !ok {
			t.Fatalf("expected NibPosition before key-up")
		}
		// Raw moved 100 -> 300; at 0.50x sniper scale nib must be near ~200 (well behind 300).
		if nibBeforeRelease.X > 225 {
			t.Fatalf("expected sniper nib well behind raw cursor 300, got %.2f", nibBeforeRelease.X)
		}

		// Release Space -> must invoke OnCursorWarp at exact pen-up nib with ZERO jump.
		tUp := tCur.Add(16 * time.Millisecond)
		if !ctrl.HandleKeyUpAt(ui.KeySpace, tUp) {
			t.Fatalf("expected Space key-up handled")
		}
		if len(warpCalls) != 1 {
			t.Fatalf("expected exactly 1 OnCursorWarp call, got %d", len(warpCalls))
		}
		warpPt := warpCalls[0]
		if warpPt.Dist(nibBeforeRelease) > 1.0 {
			t.Fatalf("expected warp target %+v to match pen-up nib %+v", warpPt, nibBeforeRelease)
		}

		nibAfterRelease, _ := ctrl.NibPosition()
		if nibAfterRelease.Dist(nibBeforeRelease) > 0.5 {
			t.Fatalf("cursor jumped on key-up: before=%+v after=%+v", nibBeforeRelease, nibAfterRelease)
		}

		ctrl.mu.Lock()
		offset := ctrl.input.HoverOffset()
		rawAfter, _ := ctrl.input.RawCursorPosition()
		ctrl.mu.Unlock()
		if offset.Len() > 1e-6 {
			t.Fatalf("expected zero HoverOffset after successful OnCursorWarp, got %+v", offset)
		}
		if rawAfter.Dist(warpPt) > 1e-6 {
			t.Fatalf("expected rawCursor synced to warp target %+v, got %+v", warpPt, rawAfter)
		}

		// Synthetic OS PointerMove arriving at the warped coordinate must cause ZERO jump and ZERO feedback loop.
		ctrl.HandlePointerAt(ui.PointerMove, warpPt.X, warpPt.Y, 0, tUp.Add(16*time.Millisecond))
		if len(warpCalls) != 1 {
			t.Fatalf("unexpected feedback warp call on synthetic OS move: count=%d", len(warpCalls))
		}
		nibAfterEcho, _ := ctrl.NibPosition()
		if nibAfterEcho.Dist(warpPt) > 0.5 {
			t.Fatalf("cursor jumped on warped OS pointer echo: nib=%+v warp=%+v", nibAfterEcho, warpPt)
		}

		// Subsequent normal hover move advances smoothly 1:1 from warpPt.
		ctrl.HandlePointerAt(ui.PointerMove, warpPt.X+20, warpPt.Y, 0, tUp.Add(32*time.Millisecond))
		nibNext, _ := ctrl.NibPosition()
		if nibNext.X <= warpPt.X || nibNext.X > warpPt.X+21 {
			t.Fatalf("expected smooth 1:1 hover after warp from %.2f to %.2f, got %.2f", warpPt.X, warpPt.X+20, nibNext.X)
		}
	})

	t.Run("OnCursorWarp returning false falls back to smooth zero-jump hover bleed-off", func(t *testing.T) {
		warpCount := 0
		ctrl := NewController(Config{
			Mode:           ink.ToolPen,
			HoldToDraw:     true,
			HoldKey:        ink.HoldKeySpace,
			SniperSlowdown: boolPtr(true),
			PrecisionScale: 0.50,
			Smoothing:      0.5,
			MouseFallback:  boolPtr(true),
			OnCursorWarp: func(x, y float64) bool {
				warpCount++
				return false
			},
		})

		t0 := time.Date(2026, 12, 19, 15, 35, 0, 0, time.UTC)
		ctrl.HandlePointerAt(ui.PointerMove, 100, 200, 0, t0)
		ctrl.HandleKeyDownAt(ui.KeySpace, false, t0.Add(16*time.Millisecond))

		tCur := t0.Add(16 * time.Millisecond)
		for i := 1; i <= 10; i++ {
			tCur = tCur.Add(16 * time.Millisecond)
			ctrl.HandlePointerAt(ui.PointerMove, 100+float64(i)*20, 200, 0, tCur)
		}
		nibBeforeRelease, _ := ctrl.NibPosition()

		tUp := tCur.Add(16 * time.Millisecond)
		ctrl.HandleKeyUpAt(ui.KeySpace, tUp)
		if warpCount != 1 {
			t.Fatalf("expected 1 OnCursorWarp attempt, got %d", warpCount)
		}

		// ZERO jump on key-up even when OS cursor warp returns false!
		nibAfterRelease, _ := ctrl.NibPosition()
		if nibAfterRelease.Dist(nibBeforeRelease) > 0.5 {
			t.Fatalf("cursor jumped when OnCursorWarp returned false: before=%+v after=%+v", nibBeforeRelease, nibAfterRelease)
		}

		ctrl.mu.Lock()
		initOffsetLen := ctrl.input.HoverOffset().Len()
		ctrl.mu.Unlock()
		if initOffsetLen < 50 {
			t.Fatalf("expected non-zero retained HoverOffset when warp declined, got %.2f", initOffsetLen)
		}

		// Subsequent gentle hover moves bleed off HoverOffset smoothly without jumping.
		prevNib := nibAfterRelease
		for i := 1; i <= 12; i++ {
			tUp = tUp.Add(16 * time.Millisecond)
			ctrl.HandlePointerAt(ui.PointerMove, 300+float64(i)*10, 200, 0, tUp)
			curNib, _ := ctrl.NibPosition()
			step := curNib.Dist(prevNib)
			if step > 25 {
				t.Fatalf("unexpected jump of %.2fpx during hover bleed-off at step %d", step, i)
			}
			prevNib = curNib
		}
		ctrl.mu.Lock()
		finalOffsetLen := ctrl.input.HoverOffset().Len()
		ctrl.mu.Unlock()
		if finalOffsetLen >= initOffsetLen {
			t.Fatalf("expected HoverOffset to bleed off during hover (init=%.2f, final=%.2f)", initOffsetLen, finalOffsetLen)
		}
	})

	t.Run("HandleFocusLost does not warp OS cursor", func(t *testing.T) {
		warpCount := 0
		ctrl := NewController(Config{
			Mode:           ink.ToolPen,
			HoldToDraw:     true,
			HoldKey:        ink.HoldKeySpace,
			SniperSlowdown: boolPtr(true),
			PrecisionScale: 0.50,
			MouseFallback:  boolPtr(true),
			OnCursorWarp: func(x, y float64) bool {
				warpCount++
				return true
			},
		})

		t0 := time.Date(2026, 12, 19, 15, 40, 0, 0, time.UTC)
		ctrl.HandlePointerAt(ui.PointerMove, 100, 200, 0, t0)
		ctrl.HandleKeyDownAt(ui.KeySpace, false, t0.Add(16*time.Millisecond))
		ctrl.HandlePointerAt(ui.PointerMove, 260, 200, 0, t0.Add(32*time.Millisecond))
		ctrl.HandleFocusLost()

		if warpCount != 0 {
			t.Fatalf("HandleFocusLost must not warp OS cursor into another app, got %d warp calls", warpCount)
		}
	})
}
