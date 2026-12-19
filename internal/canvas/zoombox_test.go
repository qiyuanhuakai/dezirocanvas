package canvas

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
)

func writeZoomStroke(z *ZoomBox, x0, y0, x1, y1 float64, t0 time.Time) time.Time {
	t := t0
	z.HandlePointerAt(ui.PointerPress, x0, y0, 0, t)
	const steps = 8
	for i := 1; i <= steps; i++ {
		t = t.Add(15 * time.Millisecond)
		frac := float64(i) / float64(steps)
		z.HandlePointerAt(ui.PointerMove, x0+(x1-x0)*frac, y0+(y1-y0)*frac, 0, t)
	}
	t = t.Add(15 * time.Millisecond)
	z.HandlePointerAt(ui.PointerRelease, x1, y1, 0, t)
	return t
}

func TestZoomBoxCoordinateTransformsAndScaling(t *testing.T) {
	z := NewZoomBox(ZoomBoxConfig{
		Scale:     2.5,
		PadWidth:  500,
		PadHeight: 200,
	})
	z.SetViewportSize(1920, 1080)
	z.SetAnchor(200, 300)

	ar := z.AnchorRect()
	if math.Abs(ar.MinX-200) > 1e-6 || math.Abs(ar.MinY-300) > 1e-6 {
		t.Fatalf("unexpected AnchorRect origin: %+v", ar)
	}
	if math.Abs(ar.Width()-200) > 1e-6 || math.Abs(ar.Height()-80) > 1e-6 {
		t.Fatalf("expected AnchorRect size 200x80 (500/2.5 x 200/2.5), got %.2fx%.2f", ar.Width(), ar.Height())
	}

	// Local (250, 100) at 2.5x must map to canvas (200 + 100, 300 + 40) = (300, 340).
	canvasPt := z.LocalToCanvas(250, 100)
	if math.Abs(canvasPt.X-300) > 1e-6 || math.Abs(canvasPt.Y-340) > 1e-6 {
		t.Fatalf("LocalToCanvas(250, 100) = (%.2f, %.2f), want (300, 340)", canvasPt.X, canvasPt.Y)
	}

	// Round-trip back to local coordinates.
	localPt := z.CanvasToLocal(canvasPt.X, canvasPt.Y)
	if math.Abs(localPt.X-250) > 1e-6 || math.Abs(localPt.Y-100) > 1e-6 {
		t.Fatalf("CanvasToLocal round-trip = (%.2f, %.2f), want (250, 100)", localPt.X, localPt.Y)
	}

	// ZoomStyle magnifies BaseWidth by 2.5x, and ScaleStrokeToCanvas restores original width.
	base := ink.DefaultPenStyle()
	base.BaseWidth = 5.0
	zoomed := z.ZoomStyle(base)
	if math.Abs(zoomed.BaseWidth-12.5) > 1e-6 {
		t.Fatalf("expected ZoomStyle BaseWidth 12.5, got %v", zoomed.BaseWidth)
	}

	t0 := time.Date(2026, 12, 19, 11, 0, 0, 0, time.UTC)
	localStroke := ink.BuildStroke([]ink.RawPoint{
		{X: 25, Y: 50, T: t0},
		{X: 125, Y: 100, T: t0.Add(50 * time.Millisecond)},
	}, zoomed, nil)
	mapped := z.ScaleStrokeToCanvas(localStroke)
	if mapped == nil {
		t.Fatalf("expected non-nil mapped stroke")
	}
	if math.Abs(mapped.Style.BaseWidth-5.0) > 1e-6 {
		t.Fatalf("expected restored BaseWidth 5.0, got %v", mapped.Style.BaseWidth)
	}
	// First point (25, 50) -> (200 + 10, 300 + 20) = (210, 320).
	if math.Abs(mapped.Points[0].X-210) > 1e-6 || math.Abs(mapped.Points[0].Y-320) > 1e-6 {
		t.Fatalf("mapped start point = (%.2f, %.2f), want (210, 320)", mapped.Points[0].X, mapped.Points[0].Y)
	}
	// Last point (125, 100) -> (200 + 50, 300 + 40) = (250, 340).
	last := mapped.Points[len(mapped.Points)-1]
	if math.Abs(last.X-250) > 1e-6 || math.Abs(last.Y-340) > 1e-6 {
		t.Fatalf("mapped end point = (%.2f, %.2f), want (250, 340)", last.X, last.Y)
	}
}

func TestZoomBoxDwellCommitMultiStrokeAndAnchorAdvance(t *testing.T) {
	ctrl := NewController(Config{
		Mode:              ink.ToolPen,
		BaseWidth:         4.0,
		ZoomScale:         2.5,
		ZoomDwellDuration: 600 * time.Millisecond,
		ZoomPadWidth:      500,
		ZoomPadHeight:     150,
		MouseFallback:     boolPtr(true),
	})
	ctrl.SetDisplaySize(1280, 720, 1.0)
	ctrl.SetZoomBoxOpen(true)
	clearStaticDirtyForTest(ctrl)

	z := ctrl.ZoomBox()
	z.SetAnchor(100, 120)

	t0 := time.Date(2026, 12, 19, 11, 5, 0, 0, time.UTC)

	// Stroke 1 of a multi-stroke character (horizontal stroke inside box).
	t1 := writeZoomStroke(z, 25, 40, 175, 40, t0)
	if z.PendingCount() != 1 || !z.DwellPending() {
		t.Fatalf("expected 1 pending stroke with dwell armed, count=%d dwell=%v", z.PendingCount(), z.DwellPending())
	}

	// Before 600ms dwell elapses -> must NOT auto-commit yet (lets user write next stroke).
	if committed := z.CheckDwellCommit(t1.Add(350 * time.Millisecond)); len(committed) != 0 {
		t.Fatalf("should not commit before 600ms dwell, got %d strokes", len(committed))
	}

	// Stroke 2 starts at +400ms (cancels dwell timer and adds second stroke to same character).
	t2 := writeZoomStroke(z, 100, 20, 100, 120, t1.Add(400*time.Millisecond))
	if z.PendingCount() != 2 {
		t.Fatalf("expected 2 pending strokes in ZoomBox, got %d", z.PendingCount())
	}

	// Live ghost preview should reflect both uncommitted strokes at 1/2.5 scale.
	if previews := z.PreviewCanvasStrokes(); len(previews) != 2 {
		t.Fatalf("expected 2 live ghost preview strokes, got %d", len(previews))
	}

	// Still not committed 500ms after stroke 2.
	if committed := z.CheckDwellCommit(t2.Add(500 * time.Millisecond)); len(committed) != 0 {
		t.Fatalf("should not commit 500ms after second stroke")
	}

	// At +600ms after stroke 2: auto-commits BOTH strokes atomically!
	committed := z.CheckDwellCommit(t2.Add(600 * time.Millisecond))
	if len(committed) != 2 {
		t.Fatalf("expected 2 committed strokes after 600ms dwell, got %d", len(committed))
	}
	if z.PendingCount() != 0 || z.DwellPending() {
		t.Fatalf("expected ZoomBox cleared after commit, pending=%d dwell=%v", z.PendingCount(), z.DwellPending())
	}
	if ctrl.Document().Count() != 2 {
		t.Fatalf("expected 2 strokes pushed into main Document, got %d", ctrl.Document().Count())
	}
	if !ctrl.StaticDirty() || ctrl.LastBakeReason() != BakeZoomCommit {
		t.Fatalf("expected Static Layer dirty with BakeZoomCommit, got dirty=%v reason=%v",
			ctrl.StaticDirty(), ctrl.LastBakeReason())
	}

	// Anchor must have advanced rightward on the same line.
	newAnchor := z.Anchor()
	if newAnchor.X <= 100 {
		t.Fatalf("expected anchor X to advance rightward from 100, got %.2f", newAnchor.X)
	}
	if math.Abs(newAnchor.Y-120) > 1e-6 {
		t.Fatalf("expected anchor Y to remain at 120 on same line, got %.2f", newAnchor.Y)
	}

	// Single Undo should revert the entire committed multi-stroke batch atomically!
	if !ctrl.Undo() {
		t.Fatalf("expected Undo after ZoomBox batch commit to succeed")
	}
	if ctrl.Document().Count() != 0 {
		t.Fatalf("expected single Undo to revert full ZoomBox batch, remaining=%d", ctrl.Document().Count())
	}
}

func TestZoomBoxAnchorLineWrapAndManualRelocation(t *testing.T) {
	z := NewZoomBox(ZoomBoxConfig{
		Scale:       2.5,
		PadWidth:    500, // 200px wide on main canvas
		PadHeight:   150, // 60px tall on main canvas
		Margin:      30,
		AdvanceGap:  10,
		LineSpacing: 15,
	})
	z.SetViewportSize(600, 500)
	z.SetOpen(true)
	z.SetAnchor(100, 100) // lineStartX = 100; right edge wrap threshold: nextX + 200 > 570 -> nextX > 370

	t0 := time.Date(2026, 12, 19, 11, 10, 0, 0, time.UTC)

	// Commit 1: wide stroke across box (0..450 local -> 180px on main canvas) -> anchor moves ~100 + 180 + 10 = 290.
	t1 := writeZoomStroke(z, 10, 75, 450, 75, t0)
	z.Commit(t1.Add(10 * time.Millisecond))
	a1 := z.Anchor()
	if a1.X <= 250 || math.Abs(a1.Y-100) > 1e-6 {
		t.Fatalf("expected commit 1 to advance rightward on line 1, got (%.2f, %.2f)", a1.X, a1.Y)
	}

	// Commit 2: another wide stroke -> nextX + 200 > 570 -> MUST wrap to next line at X=lineStartX (100),
	// advancing vertically by clamp(lineMaxH, boxH*0.65, boxH) + lineSpacing = 60*0.65 + 15 = 54 -> Y=154.
	t2 := writeZoomStroke(z, 10, 75, 450, 75, t1.Add(50*time.Millisecond))
	z.Commit(t2.Add(10 * time.Millisecond))
	a2 := z.Anchor()
	if math.Abs(a2.X-100) > 1e-6 {
		t.Fatalf("expected line wrap to restore lineStartX=100, got %.2f", a2.X)
	}
	wantY := 100 + 60*0.65 + 15
	if math.Abs(a2.Y-wantY) > 1e-6 {
		t.Fatalf("expected line wrap Y=%.2f (100 + 60*0.65 + 15), got %.2f", wantY, a2.Y)
	}
}

func TestZoomBoxCompactAutoAdvanceNoDoubleGap(t *testing.T) {
	t.Run("center-pad consecutive characters have tight natural gap without double-gap", func(t *testing.T) {
		z := NewZoomBox(ZoomBoxConfig{
			Scale:     2.5,
			PadWidth:  560, // 224px on main canvas
			PadHeight: 180, // 72px on main canvas
		})
		z.SetViewportSize(1920, 1080)
		z.SetOpen(true)
		z.SetAnchor(200, 300)

		t0 := time.Date(2026, 12, 19, 15, 0, 0, 0, time.UTC)

		// Write character 1 comfortably in the CENTER of the 560px pad (x=200..320 -> 48px wide on canvas).
		t1 := writeZoomStroke(z, 200, 40, 320, 40, t0)
		t1 = writeZoomStroke(z, 260, 40, 260, 140, t1.Add(30*time.Millisecond))

		// Ghost preview must match committed stroke placement 1:1.
		previews := z.PreviewCanvasStrokes()
		if len(previews) != 2 {
			t.Fatalf("expected 2 ghost preview strokes, got %d", len(previews))
		}
		previewBounds := previews[0].Bounds.Union(previews[1].Bounds)

		c1 := z.Commit(t1.Add(20 * time.Millisecond))
		if len(c1) != 2 {
			t.Fatalf("expected 2 committed strokes for char 1, got %d", len(c1))
		}
		b1 := c1[0].Bounds.Union(c1[1].Bounds)
		if math.Abs(b1.MinX-previewBounds.MinX) > 1e-6 || math.Abs(b1.MaxX-previewBounds.MaxX) > 1e-6 ||
			math.Abs(b1.MinY-previewBounds.MinY) > 1e-6 || math.Abs(b1.MaxY-previewBounds.MaxY) > 1e-6 {
			t.Fatalf("committed bounds %+v diverged from ghost preview bounds %+v", b1, previewBounds)
		}

		// Anchor must advance by compact actual ink width + DefaultZoomAdvanceGap (~51.5 + 6 ≈ 57.5px),
		// NOT by (b1.MaxX - anchor.X) which would include the 80px empty left pad margin!
		a1 := z.Anchor()
		advance := a1.X - 200
		wantAdvance := b1.Width() + DefaultZoomAdvanceGap
		if math.Abs(advance-wantAdvance) > 1e-6 {
			t.Fatalf("expected anchor advance %.2f (ink width %.2f + gap %.2f), got %.2f",
				wantAdvance, b1.Width(), DefaultZoomAdvanceGap, advance)
		}
		if advance > 75 {
			t.Fatalf("center-pad advance jumped too far: %.2fpx (expected compact <= 75px)", advance)
		}

		// Write character 2 in the SAME comfortable center spot (x=200..320).
		t2 := writeZoomStroke(z, 200, 40, 320, 40, t1.Add(100*time.Millisecond))
		t2 = writeZoomStroke(z, 260, 40, 260, 140, t2.Add(30*time.Millisecond))
		c2 := z.Commit(t2.Add(20 * time.Millisecond))
		b2 := c2[0].Bounds.Union(c2[1].Bounds)

		// Gap between char 1 right ink edge and char 2 left ink edge must equal DefaultZoomAdvanceGap (~6px),
		// proving zero double-gap!
		interCharGap := b2.MinX - b1.MaxX
		if math.Abs(interCharGap-DefaultZoomAdvanceGap) > 1.5 {
			t.Fatalf("expected tight ~%.1fpx gap between center-pad chars, got %.2fpx (b1=%+v, b2=%+v)",
				DefaultZoomAdvanceGap, interCharGap, b1, b2)
		}
	})

	t.Run("left-aligned consecutive characters have identical tight gap", func(t *testing.T) {
		z := NewZoomBox(ZoomBoxConfig{
			Scale:     2.5,
			PadWidth:  560,
			PadHeight: 180,
		})
		z.SetViewportSize(1920, 1080)
		z.SetOpen(true)
		z.SetAnchor(150, 250)

		t0 := time.Date(2026, 12, 19, 15, 2, 0, 0, time.UTC)

		// Char 1 near left edge (x=20..120 -> 40px on canvas).
		t1 := writeZoomStroke(z, 20, 50, 120, 50, t0)
		c1 := z.Commit(t1.Add(20 * time.Millisecond))
		b1 := c1[0].Bounds

		// Char 2 near left edge (x=20..120).
		t2 := writeZoomStroke(z, 20, 50, 120, 50, t1.Add(80*time.Millisecond))
		c2 := z.Commit(t2.Add(20 * time.Millisecond))
		b2 := c2[0].Bounds

		interCharGap := b2.MinX - b1.MaxX
		if math.Abs(interCharGap-DefaultZoomAdvanceGap) > 1.5 {
			t.Fatalf("expected tight ~%.1fpx gap between left-aligned chars, got %.2fpx", DefaultZoomAdvanceGap, interCharGap)
		}
	})

	t.Run("narrow stroke or punctuation does not jump by excessive minimum stride", func(t *testing.T) {
		z := NewZoomBox(ZoomBoxConfig{
			Scale:     1.5, // previously boxW*0.25 forced a huge 93px minimum jump!
			PadWidth:  560,
			PadHeight: 180,
		})
		z.SetViewportSize(1920, 1080)
		z.SetOpen(true)
		z.SetAnchor(100, 200)

		t0 := time.Date(2026, 12, 19, 15, 4, 0, 0, time.UTC)
		// Narrow vertical stroke "1" at x=200 (only ~4px wide on canvas).
		t1 := writeZoomStroke(z, 200, 40, 200, 130, t0)
		z.Commit(t1.Add(20 * time.Millisecond))

		advance := z.Anchor().X - 100
		if advance < DefaultZoomMinAdvanceStep+DefaultZoomAdvanceGap-1e-6 || advance > 25 {
			t.Fatalf("expected compact narrow-stroke advance in [%.1f, 25]px, got %.2fpx",
				DefaultZoomMinAdvanceStep+DefaultZoomAdvanceGap, advance)
		}
	})

	t.Run("vertical line wrap uses tallest ink height on line for comfortable spacing", func(t *testing.T) {
		z := NewZoomBox(ZoomBoxConfig{
			Scale:     2.5,
			PadWidth:  560, // boxW = 224
			PadHeight: 180, // boxH = 72
			Margin:    32,
		})
		z.SetViewportSize(560, 600) // right wrap threshold: nextX + 224 > 528 -> nextX > 304
		z.SetOpen(true)
		z.SetAnchor(100, 120)

		t0 := time.Date(2026, 12, 19, 15, 6, 0, 0, time.UTC)
		// Tall character (y=20..160 -> 56px tall on canvas, > 72*0.65=46.8px) spanning wide across pad.
		t1 := writeZoomStroke(z, 20, 20, 460, 160, t0)
		c1 := z.Commit(t1.Add(20 * time.Millisecond))
		h1 := c1[0].Bounds.Height()

		// Second commit triggers line wrap.
		t2 := writeZoomStroke(z, 20, 80, 420, 80, t1.Add(60*time.Millisecond))
		z.Commit(t2.Add(20 * time.Millisecond))

		a2 := z.Anchor()
		if math.Abs(a2.X-100) > 1e-6 {
			t.Fatalf("expected wrapped X=100, got %.2f", a2.X)
		}
		wantY := 120 + math.Min(h1, 72) + DefaultZoomLineSpacing
		if math.Abs(a2.Y-wantY) > 1e-6 {
			t.Fatalf("expected wrapped Y=%.2f (120 + %.2f + %.2f), got %.2f",
				wantY, math.Min(h1, 72), DefaultZoomLineSpacing, a2.Y)
		}
	})
}

func TestZoomBoxEnterEscAndMainCanvasAnchorClick(t *testing.T) {
	var openEvents []bool
	ctrl := NewController(Config{
		Mode:          ink.ToolPen,
		ZoomScale:     2.5,
		ZoomPadWidth:  500,
		ZoomPadHeight: 150,
		MouseFallback: boolPtr(true),
		OnZoomBoxChanged: func(open bool) {
			openEvents = append(openEvents, open)
		},
	})
	ctrl.SetDisplaySize(1920, 1080, 1.0)
	ctrl.ToggleZoomBox()
	if !ctrl.ZoomBoxOpen() {
		t.Fatalf("expected ToggleZoomBox to open ZoomBox")
	}

	t0 := time.Date(2026, 12, 19, 11, 20, 0, 0, time.UTC)

	// Clicking on main canvas while ZoomBox is open relocates the anchor without drawing stray dots.
	ctrl.HandlePointerAt(ui.PointerPress, 640, 360, 0, t0)
	anchor := ctrl.ZoomBox().Anchor()
	// AnchorRect height is 150/2.5 = 60, centered Y -> 360 - 30 = 330.
	if math.Abs(anchor.X-640) > 1e-6 || math.Abs(anchor.Y-330) > 1e-6 {
		t.Fatalf("expected main-canvas click to relocate anchor to (640, 330), got (%.2f, %.2f)", anchor.X, anchor.Y)
	}
	if ctrl.Document().Count() != 0 {
		t.Fatalf("anchor relocation click must not draw a stroke on main canvas")
	}

	// Write a stroke inside ZoomBox and press Enter -> commits immediately, ZoomBox stays open.
	t1 := writeZoomStroke(ctrl.ZoomBox(), 20, 50, 200, 50, t0.Add(20*time.Millisecond))
	if !ctrl.HandleKeyDownAt(ui.KeyEnter, false, t1.Add(20*time.Millisecond)) {
		t.Fatalf("expected Enter to be handled by open ZoomBox")
	}
	if ctrl.Document().Count() != 1 || !ctrl.ZoomBoxOpen() {
		t.Fatalf("expected Enter to commit stroke and keep ZoomBox open, count=%d open=%v",
			ctrl.Document().Count(), ctrl.ZoomBoxOpen())
	}

	// Write another uncommitted stroke, then press Esc -> discards pending stroke and closes ZoomBox!
	t2 := writeZoomStroke(ctrl.ZoomBox(), 20, 80, 200, 80, t1.Add(60*time.Millisecond))
	if ctrl.ZoomBox().PendingCount() != 1 {
		t.Fatalf("expected 1 pending stroke before Esc")
	}
	if !ctrl.HandleKeyDownAt(ui.KeyEscape, false, t2.Add(20*time.Millisecond)) {
		t.Fatalf("expected Esc to be handled by open ZoomBox")
	}
	if ctrl.ZoomBoxOpen() {
		t.Fatalf("expected Esc to close ZoomBox")
	}
	if ctrl.ZoomBox().PendingCount() != 0 {
		t.Fatalf("expected Esc to clear pending strokes")
	}
	if ctrl.Document().Count() != 1 {
		t.Fatalf("Esc must NOT commit discarded strokes, expected count=1 got %d", ctrl.Document().Count())
	}
	if len(openEvents) != 2 || !openEvents[0] || openEvents[1] {
		t.Fatalf("expected OnZoomBoxChanged [true, false], got %v", openEvents)
	}
}

func TestZoomBoxHoldToDrawKeyRouting(t *testing.T) {
	ctrl := NewController(Config{
		Mode:          ink.ToolPen,
		HoldToDraw:    true,
		HoldKey:       ink.HoldKeySpace,
		MouseFallback: boolPtr(true),
	})
	ctrl.SetDisplaySize(1920, 1080, 1.0)
	ctrl.SetZoomBoxOpen(true)

	t0 := time.Date(2026, 12, 19, 11, 25, 0, 0, time.UTC)

	// Simulate pointer hovering inside ZoomBox writing pad.
	ctrl.setPointerInPad(true)
	ctrl.ZoomBox().HandlePointerAt(ui.PointerMove, 40, 60, 0, t0)

	// Hold Space -> starts stroke inside ZoomBox (not main canvas).
	if !ctrl.HandleKeyDownAt(ui.KeySpace, false, t0.Add(10*time.Millisecond)) {
		t.Fatalf("expected Space keydown routed to ZoomBox")
	}
	if !ctrl.ZoomBox().IsDrawing() {
		t.Fatalf("expected ZoomBox to be drawing while Space is held")
	}

	ctrl.ZoomBox().HandlePointerAt(ui.PointerMove, 220, 80, 0, t0.Add(30*time.Millisecond))

	// Release Space -> finishes stroke inside ZoomBox even if pointer leaves pad.
	ctrl.setPointerInPad(false)
	if !ctrl.HandleKeyUpAt(ui.KeySpace, t0.Add(50*time.Millisecond)) {
		t.Fatalf("expected Space keyup routed to ZoomBox")
	}
	if ctrl.ZoomBox().IsDrawing() || ctrl.ZoomBox().PendingCount() != 1 {
		t.Fatalf("expected 1 pending ZoomBox stroke after Space release, drawing=%v pending=%d",
			ctrl.ZoomBox().IsDrawing(), ctrl.ZoomBox().PendingCount())
	}

	// ToggleZoomBox closes ZoomBox AND commits the pending stroke so nothing is lost.
	ctrl.ToggleZoomBox()
	if ctrl.ZoomBoxOpen() {
		t.Fatalf("expected ZoomBox closed after ToggleZoomBox")
	}
	if ctrl.Document().Count() != 1 {
		t.Fatalf("expected ToggleZoomBox to commit pending stroke before closing, got count=%d", ctrl.Document().Count())
	}
}

func TestZoomBoxDwellTimerCancellationAndLaserCommit(t *testing.T) {
	var scheduledDur time.Duration
	cancelled := 0

	ctrl := NewController(Config{
		Mode:              ink.ToolLaser,
		ZoomScale:         2.5,
		ZoomDwellDuration: 600 * time.Millisecond,
		MouseFallback:     boolPtr(true),
	})
	ctrl.SetDisplaySize(1920, 1080, 1.0)
	ctrl.ZoomBox().afterFunc = func(d time.Duration, fn func()) func() {
		scheduledDur = d
		return func() { cancelled++ }
	}

	ctrl.SetZoomBoxOpen(true)
	clearStaticDirtyForTest(ctrl)

	t0 := time.Date(2026, 12, 19, 11, 30, 0, 0, time.UTC)
	t1 := writeZoomStroke(ctrl.ZoomBox(), 30, 50, 180, 50, t0)
	if scheduledDur != 600*time.Millisecond {
		t.Fatalf("expected 600ms dwell timer scheduled on pen-up, got %v", scheduledDur)
	}

	// Starting a second stroke cancels the previous dwell timer.
	t2 := writeZoomStroke(ctrl.ZoomBox(), 40, 100, 190, 100, t1.Add(200*time.Millisecond))
	if cancelled == 0 {
		t.Fatalf("expected previous dwell timer to be cancelled when second stroke started")
	}

	// Committing in Laser mode routes scaled strokes to active lasers without dirtying Static Layer.
	committed := ctrl.ZoomBox().Commit(t2.Add(50 * time.Millisecond))
	if len(committed) != 2 {
		t.Fatalf("expected 2 committed laser strokes, got %d", len(committed))
	}
	if ctrl.StaticDirty() {
		t.Fatalf("laser commits from ZoomBox must not dirty Static Layer")
	}
	active, repaint := ctrl.TickLasers(t2.Add(100 * time.Millisecond))
	if active != 2 || !repaint {
		t.Fatalf("expected 2 active lasers after ZoomBox laser commit, got active=%d repaint=%v", active, repaint)
	}
}

func TestZoomBoxAdjustableScaleAndDwellDefaults(t *testing.T) {
	ctrl := NewController(Config{
		Mode:          ink.ToolPen,
		ZoomPadWidth:  500,
		ZoomPadHeight: 200,
		MouseFallback: boolPtr(true),
	})
	ctrl.SetDisplaySize(1920, 1080, 1.0)

	// Verify upgraded defaults: 2.5x scale and 1500ms dwell.
	if math.Abs(ctrl.ZoomScale()-DefaultZoomScale) > 1e-6 {
		t.Fatalf("expected default ZoomScale=%v, got %v", DefaultZoomScale, ctrl.ZoomScale())
	}
	if ctrl.ZoomDwellDuration() != DefaultZoomDwellDuration || DefaultZoomDwellDuration != 1500*time.Millisecond {
		t.Fatalf("expected default ZoomDwellDuration=1500ms, got %v", ctrl.ZoomDwellDuration())
	}

	// Verify scale clamping [1.5, 4.0] and AnchorRect resize.
	ctrl.SetZoomScale(1.0)
	if math.Abs(ctrl.ZoomScale()-MinZoomScale) > 1e-6 {
		t.Fatalf("expected clamped MinZoomScale=%v, got %v", MinZoomScale, ctrl.ZoomScale())
	}
	ctrl.SetZoomScale(9.5)
	if math.Abs(ctrl.ZoomScale()-MaxZoomScale) > 1e-6 {
		t.Fatalf("expected clamped MaxZoomScale=%v, got %v", MaxZoomScale, ctrl.ZoomScale())
	}
	ar4 := ctrl.ZoomBox().AnchorRect()
	if math.Abs(ar4.Width()-125) > 1e-6 || math.Abs(ar4.Height()-50) > 1e-6 {
		t.Fatalf("expected 4.0x AnchorRect 125x50, got %.2fx%.2f", ar4.Width(), ar4.Height())
	}

	// Verify dwell clamping [600ms, 4000ms] and 0 (manual Enter only).
	ctrl.SetZoomDwellDuration(200 * time.Millisecond)
	if ctrl.ZoomDwellDuration() != MinZoomDwellDuration {
		t.Fatalf("expected 200ms clamped to MinZoomDwellDuration (%v), got %v", MinZoomDwellDuration, ctrl.ZoomDwellDuration())
	}
	ctrl.SetZoomDwellDuration(10 * time.Second)
	if ctrl.ZoomDwellDuration() != MaxZoomDwellDuration {
		t.Fatalf("expected 10s clamped to MaxZoomDwellDuration (%v), got %v", MaxZoomDwellDuration, ctrl.ZoomDwellDuration())
	}

	// Dwell = 0 disables auto-commit completely (must wait for manual Enter/Commit).
	ctrl.SetZoomDwellDuration(0)
	if ctrl.ZoomDwellDuration() != 0 {
		t.Fatalf("expected 0 dwell duration to disable auto-commit, got %v", ctrl.ZoomDwellDuration())
	}
	ctrl.SetZoomBoxOpen(true)
	t0 := time.Date(2026, 12, 19, 14, 15, 0, 0, time.UTC)
	t1 := writeZoomStroke(ctrl.ZoomBox(), 20, 60, 220, 60, t0)
	if ctrl.ZoomBox().DwellPending() {
		t.Fatalf("expected DwellPending=false when dwell=0 (manual only)")
	}
	if committed := ctrl.ZoomBox().CheckDwellCommit(t1.Add(30 * time.Second)); len(committed) != 0 {
		t.Fatalf("expected zero auto-commits when dwell=0, got %d", len(committed))
	}
	if committed := ctrl.ZoomBox().Commit(t1.Add(31 * time.Second)); len(committed) != 1 {
		t.Fatalf("expected manual Commit to succeed when dwell=0, got %d", len(committed))
	}
}

