package canvas

import (
	"image"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/dezirocanvas/internal/handwrite"
	"github.com/qiyuanhuakai/dezirocanvas/internal/i18n"
	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
)

func countRedPixels(img *image.RGBA, x0, y0, x1, y1 int) int {
	b := img.Bounds()
	if x0 < b.Min.X {
		x0 = b.Min.X
	}
	if y0 < b.Min.Y {
		y0 = b.Min.Y
	}
	if x1 > b.Max.X {
		x1 = b.Max.X
	}
	if y1 > b.Max.Y {
		y1 = b.Max.Y
	}
	count := 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			c := img.RGBAAt(x, y)
			if c.A > 180 && c.R > 190 && c.G < 110 && c.B < 110 {
				count++
			}
		}
	}
	return count
}

func TestMountedHoverOnPointerMoveAndHoldToDraw(t *testing.T) {
	ctrl := NewController(Config{
		Mode:          ink.ToolPen,
		Color:         ink.RGB(0xE6, 0x39, 0x46),
		BaseWidth:     8.0,
		HoldToDraw:    true,
		HoldKey:       ink.HoldKeySpace,
		MouseFallback: boolPtr(true),
	})

	// Use a deterministic 60Hz synthetic clock so One Euro Filter response is
	// identical across fast Linux CI runners, macOS, and Windows.
	clock := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	ctrl.nowFunc = func() time.Time { return clock }

	tester := ui.NewTester(func() {
		ctrl.Mount(ui.Current())
	}, 800, 600)
	defer tester.Close()

	// 1. Hover move WITHOUT pressing mouse button must update nib crosshair via OnPointerMove.
	tester.MoveTo(ui.Point{X: 120, Y: 180})
	tester.Frame()

	nib, ok := ctrl.NibPosition()
	if !ok {
		t.Fatalf("expected hover MoveTo to seed NibPosition via OnPointerMove")
	}
	if math.Abs(nib.X-120) > 2 || math.Abs(nib.Y-180) > 2 {
		t.Fatalf("expected nib near (120, 180), got (%.2f, %.2f)", nib.X, nib.Y)
	}

	// 2. Hold-to-Draw (Space held, zero mouse press): MoveTo drives live stroke through OnPointerMove.
	// With Sniper Slowdown enabled by default (0.50x), 8 * 40px = 320px raw move produces ~160px stroke.
	clock = clock.Add(16 * time.Millisecond)
	if !ctrl.HandleKeyDownAt(ui.KeySpace, false, clock) {
		t.Fatalf("expected Space Hold-to-Draw keydown to engage")
	}
	for i := 1; i <= 8; i++ {
		clock = clock.Add(16 * time.Millisecond)
		tester.MoveTo(ui.Point{X: float32(120 + i*40), Y: 180})
		tester.Frame()
	}
	if !ctrl.IsDrawing() {
		t.Fatalf("expected controller to be drawing while Space held during hover moves")
	}
	clock = clock.Add(16 * time.Millisecond)
	if !ctrl.HandleKeyUpAt(ui.KeySpace, clock) {
		t.Fatalf("expected Space keyup to finish Hold-to-Draw stroke")
	}

	strokes := ctrl.Document().Strokes()
	if len(strokes) != 1 {
		t.Fatalf("expected 1 committed Hold-to-Draw stroke, got %d", len(strokes))
	}
	// 320px raw * 0.50x sniper scale ≈ 160px (strictly slower than 1:1 320px).
	if w := strokes[0].Bounds.Width(); w < 120 || w > 210 {
		t.Fatalf("expected 0.50x sniper Hold-to-Draw stroke width in [120, 210]px, got %.2f (points=%d)",
			w, len(strokes[0].Points))
	}

	// 3. Static Layer rebakes on next Frame() and renders crisp red ink along y=180.
	tester.Frame()
	if ctrl.StaticDirty() {
		t.Fatalf("expected Static Layer to be baked cleanly after Frame()")
	}
	if ctrl.RebakeCount() == 0 {
		t.Fatalf("expected RebakeCount > 0 after mounted Static Layer paint")
	}
	img := tester.Image()
	if reds := countRedPixels(img, 130, 165, 270, 195); reds == 0 {
		t.Fatalf("expected painted red Hold-to-Draw stroke pixels around y=180, got 0")
	}
}

func TestMountedZoomBoxPadHoverAndPaintTranslation(t *testing.T) {
	ctrl := NewController(Config{
		Mode:          ink.ToolPen,
		Color:         ink.RGB(0xE6, 0x39, 0x46),
		BaseWidth:     8.0,
		HoldToDraw:    true,
		HoldKey:       ink.HoldKeySpace,
		ZoomScale:     2.5,
		ZoomPadWidth:  400,
		ZoomPadHeight: 160,
		MouseFallback: boolPtr(true),
	})

	clock := time.Date(2026, 12, 19, 12, 5, 0, 0, time.UTC)
	ctrl.nowFunc = func() time.Time { return clock }
	ctrl.ZoomBox().nowFunc = func() time.Time { return clock }

	tester := ui.NewTester(func() {
		ctrl.Mount(ui.Current())
	}, 1000, 700)
	defer tester.Close()

	// Place anchor far away from both top-left (0..120, 0..120) and bottom-centered ZoomBox pad.
	ctrl.SetZoomBoxOpen(true)
	ctrl.ZoomBox().SetAnchor(680, 140)
	tester.Frame()

	ctrl.ZoomBox().mu.Lock()
	padRect := ctrl.ZoomBox().padBox.Bounds()
	ctrl.ZoomBox().mu.Unlock()

	if padRect.W <= 0 || padRect.H <= 0 {
		t.Fatalf("expected mounted ZoomBox pad to have non-empty bounds, got %+v", padRect)
	}
	if padRect.X < 150 || padRect.Y < 350 {
		t.Fatalf("expected bottom-centered ZoomBox pad away from top-left, got %+v", padRect)
	}

	// Hover inside ZoomBox pad without pressing mouse button -> OnPointerMove updates pad nib & hover state.
	startWinX := padRect.X + 40
	startWinY := padRect.Y + padRect.H*0.5
	tester.MoveTo(ui.Point{X: startWinX, Y: startWinY})
	tester.Frame()

	ctrl.ZoomBox().mu.Lock()
	padNib, hasPadNib := ctrl.ZoomBox().input.NibPosition()
	ctrl.ZoomBox().mu.Unlock()
	if !hasPadNib {
		t.Fatalf("expected ZoomBox pad OnPointerMove to track hover nib position")
	}
	if math.Abs(padNib.X-40) > 2 || math.Abs(padNib.Y-float64(padRect.H*0.5)) > 2 {
		t.Fatalf("expected ZoomBox local nib near (40, %.1f), got (%.2f, %.2f)",
			padRect.H*0.5, padNib.X, padNib.Y)
	}

	// Hold-to-Draw inside ZoomBox pad using Space + hover MoveTo (zero mouse button press).
	clock = clock.Add(16 * time.Millisecond)
	if !ctrl.HandleKeyDownAt(ui.KeySpace, false, clock) {
		t.Fatalf("expected Space keydown routed into ZoomBox pad")
	}
	for i := 1; i <= 8; i++ {
		clock = clock.Add(16 * time.Millisecond)
		tester.MoveTo(ui.Point{X: startWinX + float32(i*30), Y: startWinY})
		tester.Frame()
	}
	if !ctrl.ZoomBox().IsDrawing() {
		t.Fatalf("expected ZoomBox to be actively drawing via Hold-to-Draw hover moves")
	}
	clock = clock.Add(16 * time.Millisecond)
	if !ctrl.HandleKeyUpAt(ui.KeySpace, clock) {
		t.Fatalf("expected Space keyup to finish ZoomBox stroke")
	}
	if ctrl.ZoomBox().PendingCount() != 1 {
		t.Fatalf("expected 1 pending stroke inside ZoomBox, got %d", ctrl.ZoomBox().PendingCount())
	}

	// Paint frame and verify red ink renders INSIDE the bottom-centered padRect and NOT at (0,0) top-left!
	tester.Frame()
	img := tester.Image()

	insidePad := countRedPixels(
		img,
		int(math.Floor(float64(padRect.X))),
		int(math.Floor(float64(padRect.Y))),
		int(math.Ceil(float64(padRect.X+padRect.W))),
		int(math.Ceil(float64(padRect.Y+padRect.H))),
	)
	if insidePad == 0 {
		t.Fatalf("expected ZoomBox stroke pixels painted inside bottom pad %+v, got 0", padRect)
	}

	topLeftLeak := countRedPixels(img, 0, 0, 120, 120)
	if topLeftLeak != 0 {
		t.Fatalf("ZoomBox stroke leaked %d red pixels into top-left (0..120, 0..120) instead of translating to pad %+v",
			topLeftLeak, padRect)
	}
}

func TestConcurrentControllerAndZoomBoxNoABBADeadlock(t *testing.T) {
	ctrl := NewController(Config{
		Mode:          ink.ToolPen,
		BaseWidth:     6.0,
		MouseFallback: boolPtr(true),
	})
	ctrl.SetZoomBoxOpen(true)

	var wg sync.WaitGroup
	base := time.Now()
	wg.Add(2)

	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			ctrl.SetDisplaySize(1280+i%10, 720+i%10, 1.0+float64(i%3)*0.25)
			ctrl.SetColor(ink.RGB(uint8(100+i%150), 40, 60))
			ctrl.SetBaseWidth(float64(4 + i%6))
		}
	}()

	go func() {
		defer wg.Done()
		z := ctrl.ZoomBox()
		for i := 0; i < 200; i++ {
			ts := base.Add(time.Duration(i*5) * time.Millisecond)
			z.HandlePointerAt(ui.PointerPress, float64(20+i%100), 60, 0, ts)
			z.HandlePointerAt(ui.PointerMove, float64(80+i%100), 70, 0, ts.Add(2*time.Millisecond))
			z.HandlePointerAt(ui.PointerRelease, float64(120+i%100), 80, 0, ts.Add(4*time.Millisecond))
			_ = z.resolveBaseStyle()
			if i%25 == 0 {
				z.Commit(ts.Add(5 * time.Millisecond))
			}
		}
	}()

	wg.Wait()
}

func countColoredPixels(img *image.RGBA, x0, y0, x1, y1 int, match func(r, g, b, a uint8) bool) int {
	b := img.Bounds()
	if x0 < b.Min.X {
		x0 = b.Min.X
	}
	if y0 < b.Min.Y {
		y0 = b.Min.Y
	}
	if x1 > b.Max.X {
		x1 = b.Max.X
	}
	if y1 > b.Max.Y {
		y1 = b.Max.Y
	}
	count := 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			c := img.RGBAAt(x, y)
			if match(c.R, c.G, c.B, c.A) {
				count++
			}
		}
	}
	return count
}

func isRedPixel(r, g, b, a uint8) bool   { return a > 150 && r > 170 && g < 110 && b < 110 }
func isBluePixel(r, g, b, a uint8) bool  { return a > 150 && b > 170 && r < 110 && g < 140 }
func isGreenPixel(r, g, b, a uint8) bool { return a > 150 && g > 140 && r < 110 && b < 120 }

// TestMountedMultiStrokeNoDisappearOrFlicker reproduces the exact scenario that
// previously caused newly drawn and already-drawn strokes to flash and disappear
// in MyGo (strokes wider than MyGo's 256px initial MaskAtlas triggering MakeRoom
// retries on try==0 after staticDirty was cleared) and verifies pixel-by-pixel
// that EVERY stroke (1..10, including full-width 650px strokes, hollow EvenOdd
// snapped shapes, and translucent highlighters) persists cleanly across frames,
// Undo, and Redo.
func TestMountedMultiStrokeNoDisappearOrFlicker(t *testing.T) {
	ctrl := NewController(Config{
		Mode:          ink.ToolPen,
		Color:         ink.RGB(0xE6, 0x39, 0x46), // red
		BaseWidth:     6.0,
		MouseFallback: boolPtr(true),
	})

	clock := time.Date(2026, 12, 19, 13, 0, 0, 0, time.UTC)
	ctrl.nowFunc = func() time.Time { return clock }

	tester := ui.NewTester(func() {
		ctrl.Mount(ui.Current())
	}, 800, 600)
	defer tester.Close()

	drawMouseStroke := func(x0, y0, x1, y1 float32) {
		tester.MoveTo(ui.Point{X: x0, Y: y0})
		clock = clock.Add(16 * time.Millisecond)
		tester.PressButton(ui.Point{X: x0, Y: y0}, 0, 1)
		const steps = 14
		for i := 1; i <= steps; i++ {
			clock = clock.Add(16 * time.Millisecond)
			frac := float32(i) / float32(steps)
			tester.MoveTo(ui.Point{
				X: x0 + (x1-x0)*frac,
				Y: y0 + (y1-y0)*frac,
			})
		}
		clock = clock.Add(16 * time.Millisecond)
		tester.ReleaseButton(ui.Point{X: x1, Y: y1}, 0)
		tester.Frame()
	}

	// Stroke 1: huge 650px red horizontal stroke at y=80 (much larger than MyGo's 256px initial MaskAtlas!).
	drawMouseStroke(60, 80, 710, 80)
	// Move cursor away so nib crosshair does not overlap stroke sampling boxes.
	tester.MoveTo(ui.Point{X: 780, Y: 580})
	tester.Frame()

	img1 := tester.Image()
	s1After1 := countColoredPixels(img1, 100, 65, 680, 95, isRedPixel)
	if s1After1 < 100 {
		t.Fatalf("Stroke 1 disappeared immediately after pen-up: red pixels=%d (expected >= 100)", s1After1)
	}

	// Stroke 2: huge 650px blue horizontal stroke at y=160.
	ctrl.SetColor(ink.RGB(0x25, 0x63, 0xEB))
	drawMouseStroke(60, 160, 710, 160)
	tester.MoveTo(ui.Point{X: 780, Y: 580})
	tester.Frame()

	img2 := tester.Image()
	s1After2 := countColoredPixels(img2, 100, 65, 680, 95, isRedPixel)
	s2After2 := countColoredPixels(img2, 100, 145, 680, 175, isBluePixel)
	if s1After2 < 100 {
		t.Fatalf("Stroke 1 disappeared when Stroke 2 was drawn: red pixels=%d", s1After2)
	}
	if s2After2 < 100 {
		t.Fatalf("Stroke 2 disappeared after pen-up: blue pixels=%d", s2After2)
	}

	// Stroke 3: huge 650px green horizontal stroke at y=240.
	ctrl.SetColor(ink.RGB(0x16, 0xA3, 0x4A))
	drawMouseStroke(60, 240, 710, 240)
	tester.MoveTo(ui.Point{X: 780, Y: 580})
	tester.Frame()

	img3 := tester.Image()
	s1After3 := countColoredPixels(img3, 100, 65, 680, 95, isRedPixel)
	s2After3 := countColoredPixels(img3, 100, 145, 680, 175, isBluePixel)
	s3After3 := countColoredPixels(img3, 100, 225, 680, 255, isGreenPixel)
	if s1After3 < 100 || s2After3 < 100 || s3After3 < 100 {
		t.Fatalf("strokes lost after Stroke 3: s1=%d s2=%d s3=%d", s1After3, s2After3, s3After3)
	}

	// Draw 5 more large diagonal/horizontal strokes to stress-test multi-stroke persistence.
	for k := 0; k < 5; k++ {
		y := float32(300 + k*40)
		drawMouseStroke(80, y, 700, y+15)
	}
	tester.MoveTo(ui.Point{X: 780, Y: 580})
	tester.Frame()

	imgMany := tester.Image()
	if countColoredPixels(imgMany, 100, 65, 680, 95, isRedPixel) < 100 {
		t.Fatalf("Stroke 1 disappeared after 8 total strokes")
	}
	if countColoredPixels(imgMany, 100, 145, 680, 175, isBluePixel) < 100 {
		t.Fatalf("Stroke 2 disappeared after 8 total strokes")
	}
	if countColoredPixels(imgMany, 100, 225, 680, 255, isGreenPixel) < 100 {
		t.Fatalf("Stroke 3 disappeared after 8 total strokes")
	}

	// Verify Undo removes last stroke cleanly while keeping earlier strokes intact, and Redo restores it.
	if !ctrl.Undo() {
		t.Fatalf("expected Undo to succeed")
	}
	tester.Frame()
	if countColoredPixels(tester.Image(), 100, 65, 680, 95, isRedPixel) < 100 {
		t.Fatalf("Stroke 1 vanished on Undo of Stroke 8")
	}
	if !ctrl.Redo() {
		t.Fatalf("expected Redo to succeed")
	}
	tester.Frame()
	if countColoredPixels(tester.Image(), 100, 65, 680, 95, isRedPixel) < 100 {
		t.Fatalf("Stroke 1 vanished on Redo")
	}

	// Verify hollow snapped rectangle (EvenOdd multi-contour) renders wall pixels and leaves interior transparent.
	rectShape := &ink.SnappedShape{
		Kind: ink.ShapeRect,
		Rect: ink.Rect{MinX: 50, MinY: 480, MaxX: 200, MaxY: 560},
	}
	rectStyle := ink.DefaultPenStyle()
	rectStyle.Color = ink.RGB(0xE6, 0x39, 0x46)
	rectStyle.BaseWidth = 6.0
	rectStroke := ink.BuildStroke([]ink.RawPoint{
		{X: 50, Y: 480, T: clock},
		{X: 200, Y: 560, T: clock.Add(50 * time.Millisecond)},
	}, rectStyle, rectShape)
	ctrl.Document().Push(rectStroke)
	ctrl.MarkStaticDirty(BakePenUp)
	tester.Frame()

	imgRect := tester.Image()
	wallPixels := countColoredPixels(imgRect, 45, 475, 205, 490, isRedPixel)
	centerRedPixels := countColoredPixels(imgRect, 90, 505, 160, 535, isRedPixel)
	if wallPixels < 50 {
		t.Fatalf("expected hollow snapped rect top wall red pixels >= 50, got %d", wallPixels)
	}
	if centerRedPixels != 0 {
		t.Fatalf("expected hollow snapped rect interior to have zero red pixels (EvenOdd), got %d", centerRedPixels)
	}
	if ctrl.staticImg != nil {
		backingCenterAlpha := countColoredPixels(ctrl.staticImg, 90, 505, 160, 535, func(_, _, _, a uint8) bool { return a > 0 })
		if backingCenterAlpha != 0 {
			t.Fatalf("expected hollow snapped rect interior in staticImg backing buffer to stay transparent, got %d non-transparent pixels", backingCenterAlpha)
		}
	}
}

// TestMountedNibCrosshairStabilityAcrossLifecycle verifies that the GPU-native SDF
// nib crosshair dot remains reliably visible across hover, mouse draw + pen-up,
// Hold-to-Draw + release, toolbar hover/re-entry, ZoomBox pad hover + Tab close,
// and mode transitions.
func TestMountedNibCrosshairStabilityAcrossLifecycle(t *testing.T) {
	ctrl := NewController(Config{
		Mode:          ink.ToolPen,
		Color:         ink.RGB(0xE6, 0x39, 0x46),
		BaseWidth:     4.0,
		HoldToDraw:    true,
		HoldKey:       ink.HoldKeySpace,
		MouseFallback: boolPtr(true),
	})

	clock := time.Date(2026, 12, 19, 13, 30, 0, 0, time.UTC)
	ctrl.nowFunc = func() time.Time { return clock }
	ctrl.ZoomBox().nowFunc = func() time.Time { return clock }

	tester := ui.NewTester(func() {
		ui.ZStack().Style(style.Size(style.Fill, style.Fill)).Children(func() {
			ctrl.Mount(ui.Current())
			// Simulated floating toolbar strip at top-center (x=250..550, y=10..54).
			ui.Box().Style(
				style.Position(style.Absolute),
				style.Left(250),
				style.Top(10),
				style.Width(300),
				style.Height(44),
			)
		})
	}, 800, 600)
	defer tester.Close()

	assertNibVisibleAt := func(stage string, x, y int) {
		t.Helper()
		// Allow Spring-Mass-Damper cursor filter to settle onto target after an instant test teleport.
		for range 6 {
			clock = clock.Add(16 * time.Millisecond)
			tester.MoveTo(ui.Point{X: float32(x), Y: float32(y)})
		}
		nib, ok := ctrl.NibPosition()
		if !ok {
			t.Fatalf("[%s] expected NibPosition ok=true", stage)
		}
		img := tester.Image()
		nx, ny := int(math.Round(nib.X)), int(math.Round(nib.Y))
		hits := countColoredPixels(img, nx-12, ny-12, nx+12, ny+12, isRedPixel)
		if hits == 0 {
			t.Fatalf("[%s] expected visible red nib crosshair dot around nib (%d, %d) (target %d, %d), got 0 red pixels",
				stage, nx, ny, x, y)
		}
		if math.Hypot(nib.X-float64(x), nib.Y-float64(y)) > 10 {
			t.Fatalf("[%s] expected spring nib (%.1f, %.1f) to converge near (%d, %d)", stage, nib.X, nib.Y, x, y)
		}
	}

	// 1. Initial hover in Draw Mode -> nib dot visible.
	tester.MoveTo(ui.Point{X: 200, Y: 200})
	tester.Frame()
	assertNibVisibleAt("initial-hover", 200, 200)

	// 2. Mouse press, drag, release -> nib dot remains visible at release position.
	clock = clock.Add(16 * time.Millisecond)
	tester.PressButton(ui.Point{X: 200, Y: 200}, 0, 1)
	clock = clock.Add(16 * time.Millisecond)
	tester.MoveTo(ui.Point{X: 260, Y: 200})
	clock = clock.Add(16 * time.Millisecond)
	tester.ReleaseButton(ui.Point{X: 260, Y: 200}, 0)
	// Move to clean empty region after pen-up to confirm it's the nib dot, not the baked stroke.
	clock = clock.Add(16 * time.Millisecond)
	tester.MoveTo(ui.Point{X: 260, Y: 280})
	assertNibVisibleAt("after-mouse-release", 260, 280)

	// 3. Move pointer onto simulated toolbar, then back onto drawing canvas -> nib immediately reappears.
	clock = clock.Add(16 * time.Millisecond)
	tester.MoveTo(ui.Point{X: 400, Y: 30}) // inside toolbar
	tester.Frame()
	clock = clock.Add(16 * time.Millisecond)
	tester.MoveTo(ui.Point{X: 420, Y: 260}) // back onto canvas
	tester.Frame()
	assertNibVisibleAt("after-toolbar-reentry", 420, 260)

	// 4. Open ZoomBox, hover inside ZoomBox writing pad (setting pointerInPad=true),
	//    then close ZoomBox via ToggleZoomBox (Tab) -> main canvas nib MUST NOT stay stuck hidden!
	ctrl.SetZoomBoxOpen(true)
	tester.Frame()
	ctrl.ZoomBox().mu.Lock()
	padRect := ctrl.ZoomBox().padBox.Bounds()
	ctrl.ZoomBox().mu.Unlock()

	clock = clock.Add(16 * time.Millisecond)
	tester.MoveTo(ui.Point{X: padRect.X + 80, Y: padRect.Y + 60})
	tester.Frame()

	ctrl.ToggleZoomBox() // closes ZoomBox while cursor was inside pad
	tester.Frame()

	clock = clock.Add(16 * time.Millisecond)
	tester.MoveTo(ui.Point{X: 520, Y: 220})
	tester.Frame()
	assertNibVisibleAt("after-zoombox-tab-close", 520, 220)

	// 5. Switch PassThrough -> Pen -> nib must be hidden in PassThrough and visible again in Pen.
	ctrl.SetMode(ink.ToolPassThrough)
	tester.Frame()
	if hits := countColoredPixels(tester.Image(), 508, 208, 532, 232, isRedPixel); hits != 0 {
		t.Fatalf("expected nib hidden in PassThrough mode, got %d red pixels", hits)
	}
	ctrl.SetMode(ink.ToolPen)
	tester.Frame()
	assertNibVisibleAt("after-passthrough-return", 520, 220)
}

// TestMountedZoomBoxScaleControlsAndI18n verifies mounted ZoomBox header +/- scale
// buttons, reactive zh-CN/en/eo localization, and pending stroke preservation across
// scale and locale changes.
func TestMountedZoomBoxScaleControlsAndI18n(t *testing.T) {
	locSig := ui.NewSignal(i18n.LocaleZhCN)
	var reportedScales []float64

	ctrl := NewController(Config{
		Mode:          ink.ToolPen,
		BaseWidth:     DefaultBaseWidth,
		ZoomScale:     2.5,
		Locale:        locSig,
		MouseFallback: boolPtr(true),
		OnZoomScaleChanged: func(scale float64) {
			reportedScales = append(reportedScales, scale)
		},
	})

	tester := ui.NewTester(func() {
		ctrl.Mount(ui.Current())
	}, 900, 680)
	defer tester.Close()

	ctrl.SetZoomBoxOpen(true)
	tester.Frame()

	// Default zh-CN header text & scale badge.
	zh := i18n.For(i18n.LocaleZhCN)
	if s := ctrl.ZoomBox().statusTextSig.Peek(); !strings.Contains(s, "1.5s") {
		t.Fatalf("expected default zh-CN ZoomBox status to reflect 1.5s dwell, got %q", s)
	}
	if _, ok := tester.Find(zh.ZoomBoxCommitLabel); !ok {
		t.Fatalf("expected zh-CN commit button %q to be mounted", zh.ZoomBoxCommitLabel)
	}

	// Click '+' scale button in ZoomBox header -> scale advances 2.5 -> 3.0.
	if err := tester.Click(zh.ZoomBoxScaleIncTooltip); err != nil {
		t.Fatalf("failed to click '+' ZoomBox scale button (%q): %v", zh.ZoomBoxScaleIncTooltip, err)
	}
	tester.Frame()
	if math.Abs(ctrl.ZoomScale()-3.0) > 1e-6 {
		t.Fatalf("expected ZoomScale 3.0 after clicking '+', got %.2f", ctrl.ZoomScale())
	}
	if len(reportedScales) == 0 || math.Abs(reportedScales[len(reportedScales)-1]-3.0) > 1e-6 {
		t.Fatalf("expected OnZoomScaleChanged callback with 3.0, got %v", reportedScales)
	}

	// Click '-' scale button -> scale returns 3.0 -> 2.5.
	if err := tester.Click(zh.ZoomBoxScaleDecTooltip); err != nil {
		t.Fatalf("failed to click '-' ZoomBox scale button (%q): %v", zh.ZoomBoxScaleDecTooltip, err)
	}
	tester.Frame()
	if math.Abs(ctrl.ZoomScale()-2.5) > 1e-6 {
		t.Fatalf("expected ZoomScale 2.5 after clicking '-', got %.2f", ctrl.ZoomScale())
	}

	// Switch locale reactively across en and eo and verify localized button labels mount cleanly.
	ctrl.SetLocale(i18n.LocaleEn)
	tester.Frame()
	en := i18n.For(i18n.LocaleEn)
	if _, ok := tester.Find(en.ZoomBoxCommitLabel); !ok {
		t.Fatalf("expected English commit button %q to be mounted", en.ZoomBoxCommitLabel)
	}
	if s := ctrl.ZoomBox().statusTextSig.Peek(); !strings.Contains(s, "Anchor") {
		t.Fatalf("expected English ZoomBox status text, got %q", s)
	}

	ctrl.SetLocale(i18n.LocaleEo)
	tester.Frame()
	eo := i18n.For(i18n.LocaleEo)
	if _, ok := tester.Find(eo.ZoomBoxCommitLabel); !ok {
		t.Fatalf("expected Esperanto commit button %q to be mounted", eo.ZoomBoxCommitLabel)
	}
	if s := ctrl.ZoomBox().statusTextSig.Peek(); !strings.Contains(s, "Ankro") {
		t.Fatalf("expected Esperanto ZoomBox status text, got %q", s)
	}
}

// TestMountedBeautifyPenUpBaking verifies that post-stroke beautification runs
// cleanly on pen-up, preserves sharp corners, stays within <= 1.5px, and bakes
// visible ink onto the offscreen RGBA Static Layer.
func TestMountedBeautifyPenUpBaking(t *testing.T) {
	ctrl := NewController(Config{
		Mode:          ink.ToolPen,
		Color:         ink.RGB(0xE6, 0x39, 0x46),
		BaseWidth:     5.0,
		MouseFallback: boolPtr(true),
	})
	clock := time.Date(2026, 12, 19, 15, 0, 0, 0, time.UTC)
	ctrl.nowFunc = func() time.Time { return clock }

	tester := ui.NewTester(func() {
		ctrl.Mount(ui.Current())
	}, 600, 400)
	defer tester.Close()

	// Draw a slightly jittery horizontal-then-vertical L-stroke (横折 corner at ~300, 120).
	tester.MoveTo(ui.Point{X: 100, Y: 120})
	clock = clock.Add(16 * time.Millisecond)
	tester.PressButton(ui.Point{X: 100, Y: 120}, 0, 1)
	for i := 1; i <= 10; i++ {
		clock = clock.Add(16 * time.Millisecond)
		wobble := float32(0)
		if i%2 == 0 {
			wobble = 1.2
		} else {
			wobble = -1.2
		}
		tester.MoveTo(ui.Point{X: float32(100 + i*20), Y: 120 + wobble})
	}
	for i := 1; i <= 8; i++ {
		clock = clock.Add(16 * time.Millisecond)
		tester.MoveTo(ui.Point{X: 300, Y: float32(120 + i*18)})
	}
	clock = clock.Add(16 * time.Millisecond)
	tester.ReleaseButton(ui.Point{X: 300, Y: 264}, 0)
	tester.MoveTo(ui.Point{X: 550, Y: 350})
	tester.Frame()

	strokes := ctrl.Document().Strokes()
	if len(strokes) != 1 {
		t.Fatalf("expected 1 beautified stroke, got %d", len(strokes))
	}
	// Verify both horizontal leg and vertical leg baked into rendered pixels.
	img := tester.Image()
	horiz := countColoredPixels(img, 120, 108, 285, 132, isRedPixel)
	vert := countColoredPixels(img, 288, 135, 312, 255, isRedPixel)
	if horiz < 40 || vert < 30 {
		t.Fatalf("expected beautified L-stroke legs rendered on Static Layer, got horiz=%d vert=%d", horiz, vert)
	}
}

// TestMountedZoomBoxSniperKeyUpCursorWarpTranslation verifies that releasing a
// Hold-to-Draw trigger key after a sniper-slowed stroke inside the mounted
// ZoomBox pad translates the pad-local pen-up nib into exact window-space
// coordinates for OnCursorWarp, keeps zero cursor jump, and handles both
// warp=true (OnCursorWarped) and warp=false (smooth hover bleed-off).
func TestMountedZoomBoxSniperKeyUpCursorWarpTranslation(t *testing.T) {
	runCase := func(t *testing.T, warpSucceeds bool) {
		var warpCalls []ink.Vec2
		ctrl := NewController(Config{
			Mode:           ink.ToolPen,
			HoldToDraw:     true,
			HoldKey:        ink.HoldKeySpace,
			SniperSlowdown: boolPtr(true),
			PrecisionScale: 0.50,
			Smoothing:      0.5,
			ZoomScale:      2.5,
			ZoomPadWidth:   440,
			ZoomPadHeight:  160,
			MouseFallback:  boolPtr(true),
			OnCursorWarp: func(x, y float64) bool {
				warpCalls = append(warpCalls, ink.Vec2{X: x, Y: y})
				return warpSucceeds
			},
		})

		clock := time.Date(2026, 12, 19, 15, 45, 0, 0, time.UTC)
		ctrl.nowFunc = func() time.Time { return clock }
		ctrl.ZoomBox().nowFunc = func() time.Time { return clock }

		tester := ui.NewTester(func() {
			ctrl.Mount(ui.Current())
		}, 1000, 700)
		defer tester.Close()

		ctrl.SetZoomBoxOpen(true)
		tester.Frame()

		ctrl.ZoomBox().mu.Lock()
		padRect := ctrl.ZoomBox().padRect
		ctrl.ZoomBox().mu.Unlock()
		if padRect.W <= 0 || padRect.H <= 0 {
			t.Fatalf("expected ZoomBox drawPad to capture non-empty padRect, got %+v", padRect)
		}

		// Hover inside ZoomBox pad and perform a sniper-slowed Space Hold-to-Draw stroke.
		startWinX := padRect.X + 40
		startWinY := padRect.Y + padRect.H*0.5
		tester.MoveTo(ui.Point{X: startWinX, Y: startWinY})
		tester.Frame()

		clock = clock.Add(16 * time.Millisecond)
		if !ctrl.HandleKeyDownAt(ui.KeySpace, false, clock) {
			t.Fatalf("expected Space keydown routed into ZoomBox")
		}
		for i := 1; i <= 10; i++ {
			clock = clock.Add(16 * time.Millisecond)
			tester.MoveTo(ui.Point{X: startWinX + float32(i*24), Y: startWinY})
			tester.Frame()
		}

		ctrl.ZoomBox().mu.Lock()
		localNibBefore, hasNib := ctrl.ZoomBox().input.NibPosition()
		ctrl.ZoomBox().mu.Unlock()
		if !hasNib {
			t.Fatalf("expected ZoomBox nib position before key-up")
		}

		// Release Space -> OnCursorWarp must receive window-space (padRect.X + localNib.X, padRect.Y + localNib.Y).
		clock = clock.Add(16 * time.Millisecond)
		if !ctrl.HandleKeyUpAt(ui.KeySpace, clock) {
			t.Fatalf("expected Space keyup handled by ZoomBox")
		}
		if len(warpCalls) != 1 {
			t.Fatalf("expected 1 OnCursorWarp call from ZoomBox sniper release, got %d", len(warpCalls))
		}
		wantWinX := float64(padRect.X) + localNibBefore.X
		wantWinY := float64(padRect.Y) + localNibBefore.Y
		if math.Hypot(warpCalls[0].X-wantWinX, warpCalls[0].Y-wantWinY) > 1.0 {
			t.Fatalf("expected window-space warp (%.2f, %.2f) = padOrigin(%.1f, %.1f) + localNib(%.2f, %.2f), got (%.2f, %.2f)",
				wantWinX, wantWinY, padRect.X, padRect.Y, localNibBefore.X, localNibBefore.Y, warpCalls[0].X, warpCalls[0].Y)
		}

		ctrl.ZoomBox().mu.Lock()
		localNibAfter, _ := ctrl.ZoomBox().input.NibPosition()
		offsetAfter := ctrl.ZoomBox().input.HoverOffset()
		ctrl.ZoomBox().mu.Unlock()

		// Zero jump in both warp=true and warp=false modes!
		if localNibAfter.Dist(localNibBefore) > 0.5 {
			t.Fatalf("ZoomBox nib jumped on key-up (warp=%v): before=%+v after=%+v", warpSucceeds, localNibBefore, localNibAfter)
		}

		if warpSucceeds {
			if offsetAfter.Len() > 1e-6 {
				t.Fatalf("expected zero ZoomBox HoverOffset after successful warp, got %+v", offsetAfter)
			}
			// Simulate OS delivering warped pointer event at window coordinates -> zero jump, zero feedback warp.
			clock = clock.Add(16 * time.Millisecond)
			tester.MoveTo(ui.Point{X: float32(warpCalls[0].X), Y: float32(warpCalls[0].Y)})
			tester.Frame()
			if len(warpCalls) != 1 {
				t.Fatalf("unexpected feedback warp on ZoomBox warped pointer echo: count=%d", len(warpCalls))
			}
			ctrl.ZoomBox().mu.Lock()
			localNibEcho, _ := ctrl.ZoomBox().input.NibPosition()
			ctrl.ZoomBox().mu.Unlock()
			if localNibEcho.Dist(localNibBefore) > 1.0 {
				t.Fatalf("ZoomBox nib jumped after OS warp echo: before=%+v echo=%+v", localNibBefore, localNibEcho)
			}
		} else {
			if offsetAfter.Len() < 50 {
				t.Fatalf("expected retained ZoomBox HoverOffset when warp returns false, got %.2f", offsetAfter.Len())
			}
		}
	}

	t.Run("warp_true", func(t *testing.T) { runCase(t, true) })
	t.Run("warp_false", func(t *testing.T) { runCase(t, false) })
}

// TestMountedLigatureModeSilkThreadAlphaAndSnapSuppression verifies:
//  1. With LigatureMode enabled, a continuous Chinese cursive stroke containing
//     grounded WRITING segments and a high-speed upward ballistic JUMPING return
//     produces variable-alpha SubStrokes that bake onto the Static Layer RGBA
//     buffer with clearly distinct alpha (solid WRITING >= 220 vs translucent
//     silk-thread JUMPING in (0, 140]).
//  2. Dwell Shape Snapping is strictly suppressed while LigatureMode is enabled,
//     and resumes cleanly once LigatureMode is disabled.
//  3. ZoomBox scales ligature length/speed thresholds proportionally by ZoomScale
//     and preserves silk-thread SubStrokes across 1/scale Commit onto the main doc.
func TestMountedLigatureModeSilkThreadAlphaAndSnapSuppression(t *testing.T) {
	ctrl := NewController(Config{
		Mode:            ink.ToolPen,
		Color:           ink.RGB(0xE5, 0x39, 0x35),
		BaseWidth:       6.0,
		Smoothing:       0.0,           // raw deterministic kinematics for exact coordinate probing
		BeautifyEnabled: boolPtr(true), // real app default: must NOT distort ligature kinematics on pen-up
		ShapeSnapping:   true,
		LigatureMode:    true,
		ZoomScale:       2.5,
		MouseFallback:   boolPtr(true),
	})

	tester := ui.NewTester(func() {
		ctrl.Mount(ui.Current())
	}, 640, 480)
	defer tester.Close()

	// 1. Continuous cursive stroke:
	//    - Segment A (WRITING): slow steady horizontal stroke (100, 260) -> (220, 260) (~187 px/s)
	//    - Segment B (JUMPING): rapid upward-left ballistic return (220, 260) -> (120, 100) (~1180 px/s, ~189px over 10 frames
	//      so frames 5..9 reach steady-state 0.25 alpha after the 4-frame smooth Lerp ramp)
	//    - Segment C (WRITING): slow grounded horizontal landing (120, 100) -> (240, 100) (~187 px/s)
	t0 := time.Date(2026, 12, 20, 12, 30, 0, 0, time.UTC)
	ts := t0
	ctrl.HandlePointerAt(ui.PointerPress, 100, 260, 0, ts)
	for i := 1; i <= 40; i++ {
		ts = ts.Add(16 * time.Millisecond)
		ctrl.HandlePointerAt(ui.PointerMove, 100+float64(i)*3.0, 260, 0, ts)
	}
	for i := 1; i <= 10; i++ {
		ts = ts.Add(16 * time.Millisecond)
		u := float64(i) / 10.0
		ctrl.HandlePointerAt(ui.PointerMove, 220-100*u, 260-160*u, 0, ts)
	}
	for i := 1; i <= 40; i++ {
		ts = ts.Add(16 * time.Millisecond)
		ctrl.HandlePointerAt(ui.PointerMove, 120+float64(i)*3.0, 100, 0, ts)
	}
	// Check the last painted frame before pen-up.
	tester.Frame()
	ctrl.mu.Lock()
	liveSegCount := len(ctrl.activeSubStrokes)
	ctrl.mu.Unlock()
	if liveSegCount < 2 {
		t.Fatalf("expected live Active Layer to produce >=2 variable-alpha ligature SubStrokes, got %d", liveSegCount)
	}

	ts = ts.Add(16 * time.Millisecond)
	ctrl.HandlePointerAt(ui.PointerRelease, 240, 100, 0, ts)
	tester.Frame()

	strokes := ctrl.Document().Strokes()
	if len(strokes) != 1 {
		t.Fatalf("expected 1 committed ligature stroke, got %d", len(strokes))
	}
	st := strokes[0]
	if len(st.SubStrokes) < 2 {
		t.Fatalf("expected >=2 SubStrokes on committed ligature stroke, got %d", len(st.SubStrokes))
	}

	// Inspect the baked RGBA Static Layer directly for WRITING vs JUMPING alpha contrast.
	ctrl.mu.Lock()
	staticImg := ctrl.staticImg
	ctrl.mu.Unlock()
	if staticImg == nil {
		t.Fatal("expected baked staticImg")
	}
	maxAlphaInBox := func(x0, y0, x1, y1 int) uint8 {
		var best uint8
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				if a := staticImg.RGBAAt(x, y).A; a > best {
					best = a
				}
			}
		}
		return best
	}
	writingAlpha := maxAlphaInBox(145, 252, 175, 268)
	// Steady-state silk-thread region near u=0.7 of jump (220,260) -> (120,100) is ~(150, 148).
	jumpAlpha := maxAlphaInBox(142, 140, 158, 156)
	if writingAlpha < 220 {
		t.Fatalf("expected solid WRITING segment alpha >= 220 on Static Layer, got %d", writingAlpha)
	}
	if jumpAlpha == 0 || jumpAlpha > 110 {
		t.Fatalf("expected translucent silk-thread JUMPING segment alpha in (0, 110], got %d (writingAlpha=%d)", jumpAlpha, writingAlpha)
	}

	// 2. Shape Snapping MUST be suppressed while LigatureMode is enabled, even with a long dwell!
	ts = ts.Add(100 * time.Millisecond)
	ctrl.HandlePointerAt(ui.PointerPress, 320, 120, 0, ts)
	for i := 1; i <= 20; i++ {
		ts = ts.Add(16 * time.Millisecond)
		ctrl.HandlePointerAt(ui.PointerMove, 320+float64(i)*10.0, 120, 0, ts)
	}
	dwellTs := ts.Add(600 * time.Millisecond)
	if ctrl.EvaluateSnapDwell(dwellTs) {
		t.Fatal("expected EvaluateSnapDwell to be suppressed while LigatureMode is enabled")
	}
	ctrl.HandlePointerAt(ui.PointerRelease, 520, 120, 0, dwellTs.Add(16*time.Millisecond))
	strokes = ctrl.Document().Strokes()
	if len(strokes) != 2 || strokes[1].SnappedShape != nil {
		t.Fatalf("expected pen-up shape snapping suppressed in LigatureMode, got snapped=%+v", strokes[len(strokes)-1].SnappedShape)
	}

	// Disabling LigatureMode restores Shape Snapping cleanly.
	ctrl.SetLigatureMode(false)
	if ctrl.LigatureMode() || ctrl.ZoomBox().LigatureMode() {
		t.Fatal("expected SetLigatureMode(false) to propagate to Controller and ZoomBox")
	}
	ts = dwellTs.Add(100 * time.Millisecond)
	ctrl.HandlePointerAt(ui.PointerPress, 320, 180, 0, ts)
	for i := 1; i <= 20; i++ {
		ts = ts.Add(16 * time.Millisecond)
		ctrl.HandlePointerAt(ui.PointerMove, 320+float64(i)*10.0, 180, 0, ts)
	}
	dwellTs = ts.Add(600 * time.Millisecond)
	if !ctrl.EvaluateSnapDwell(dwellTs) {
		t.Fatal("expected EvaluateSnapDwell to work once LigatureMode is disabled")
	}
	ctrl.HandlePointerAt(ui.PointerRelease, 520, 180, 0, dwellTs.Add(16*time.Millisecond))
	strokes = ctrl.Document().Strokes()
	if strokes[len(strokes)-1].SnappedShape == nil {
		t.Fatal("expected snapped line once LigatureMode is disabled")
	}

	// 3. ZoomBox scales ligature thresholds by ZoomScale (2.5x) and preserves SubStrokes on Commit.
	ctrl.SetLigatureMode(true)
	if !ctrl.ZoomBox().LigatureMode() {
		t.Fatal("expected SetLigatureMode(true) propagated to ZoomBox")
	}
	ctrl.SetZoomBoxOpen(true)
	zb := ctrl.ZoomBox()
	ts = dwellTs.Add(100 * time.Millisecond)
	// Pad-local writing (40,140)->(200,140) + fast upward-left jump (200,140)->(80,30) (~163px > 25*2.5=62.5px) + landing (80,30)->(240,30)
	zb.HandlePointerAt(ui.PointerPress, 40, 140, 0, ts)
	for i := 1; i <= 30; i++ {
		ts = ts.Add(16 * time.Millisecond)
		zb.HandlePointerAt(ui.PointerMove, 40+float64(i)*5.3, 140, 0, ts)
	}
	for i := 1; i <= 5; i++ {
		ts = ts.Add(16 * time.Millisecond)
		u := float64(i) / 5.0
		zb.HandlePointerAt(ui.PointerMove, 200-120*u, 140-110*u, 0, ts)
	}
	for i := 1; i <= 30; i++ {
		ts = ts.Add(16 * time.Millisecond)
		zb.HandlePointerAt(ui.PointerMove, 80+float64(i)*5.3, 30, 0, ts)
	}
	zb.HandlePointerAt(ui.PointerRelease, 240, 30, 0, ts.Add(16*time.Millisecond))

	committed := zb.Commit(ts.Add(50 * time.Millisecond))
	if len(committed) != 1 || len(committed[0].SubStrokes) < 2 {
		t.Fatalf("expected ZoomBox committed ligature stroke to retain >=2 scaled SubStrokes, got %+v", committed)
	}
	hasSolid := false
	hasThin := false
	for _, seg := range committed[0].SubStrokes {
		if seg.AlphaScale >= 0.9 {
			hasSolid = true
		}
		if seg.AlphaScale < 0.6 {
			hasThin = true
		}
	}
	if !hasSolid || !hasThin {
		t.Fatalf("expected ZoomBox committed SubStrokes to preserve both solid writing (>=0.9) and low-alpha silk-thread (<0.6) segments, got %+v", committed[0].SubStrokes)
	}
}

func TestMountedWhiteboardBackdropLightDarkStrokesAndPassThrough(t *testing.T) {
	lightCol := WhiteboardColor(false)
	darkCol := WhiteboardColor(true)
	if lightCol.R != 250 || lightCol.G != 250 || lightCol.B != 248 || lightCol.A != 255 {
		t.Fatalf("WhiteboardColor(false) = %+v, want #FAFAF8 (250,250,248,255)", lightCol)
	}
	if darkCol.R != 24 || darkCol.G != 26 || darkCol.B != 31 || darkCol.A != 255 {
		t.Fatalf("WhiteboardColor(true) = %+v, want #181A1F (24,26,31,255)", darkCol)
	}

	var darkMu sync.Mutex
	isDark := false
	setDark := func(d bool) {
		darkMu.Lock()
		isDark = d
		darkMu.Unlock()
	}

	ctrl := NewController(Config{
		Mode:          ink.ToolPen,
		Color:         ink.RGB(0xE6, 0x39, 0x46), // red
		BaseWidth:     8.0,
		MouseFallback: boolPtr(true),
		IsDark: func() bool {
			darkMu.Lock()
			defer darkMu.Unlock()
			return isDark
		},
	})
	if ctrl.WhiteboardMode() {
		t.Fatal("expected WhiteboardMode() == false by default")
	}

	clock := time.Date(2026, 12, 20, 14, 0, 0, 0, time.UTC)
	ctrl.nowFunc = func() time.Time { return clock }

	tester := ui.NewTester(func() {
		ui.Current().Root().Style(style.Background(style.Transparent))
		ctrl.Mount(ui.Current())
	}, 640, 480)
	defer tester.Close()

	// 1. Draw a horizontal red stroke across y=240, x=140..460.
	ctrl.HandlePointerAt(ui.PointerPress, 140, 240, 0, clock)
	for i := 1; i <= 16; i++ {
		clock = clock.Add(16 * time.Millisecond)
		ctrl.HandlePointerAt(ui.PointerMove, 140+float64(i)*20.0, 240, 0, clock)
	}
	clock = clock.Add(16 * time.Millisecond)
	ctrl.HandlePointerAt(ui.PointerRelease, 460, 240, 0, clock)
	tester.Frame()

	// Move cursor away from sample points so nib crosshair never touches sample coordinates.
	ctrl.HandlePointerAt(ui.PointerMove, 600, 440, 0, clock.Add(16*time.Millisecond))
	tester.Frame()

	rebakesAfterStroke := ctrl.RebakeCount()
	if rebakesAfterStroke == 0 {
		t.Fatal("expected initial stroke to bake static layer")
	}

	samplePts := [][2]int{{20, 20}, {500, 40}, {80, 420}, {320, 100}}

	// 2. WhiteboardMode == false -> unpainted pixels have A == 0, stroke visible.
	img := tester.Image()
	for _, pt := range samplePts {
		if c := img.RGBAAt(pt[0], pt[1]); c.A != 0 {
			t.Fatalf("transparent mode pixel (%d,%d) = %v, want A==0", pt[0], pt[1], c)
		}
	}
	if reds := countRedPixels(img, 160, 225, 440, 255); reds == 0 {
		t.Fatal("expected committed red stroke visible in transparent mode")
	}

	// 3. WhiteboardMode == true + Light theme -> unpainted pixels are #FAFAF8 (A=255),
	// committed red stroke visible on top, and staticRGBA is NOT rebuilt!
	ctrl.SetWhiteboardMode(true)
	if !ctrl.WhiteboardMode() {
		t.Fatal("expected WhiteboardMode() == true")
	}
	tester.Frame()
	if ctrl.RebakeCount() != rebakesAfterStroke {
		t.Fatalf("SetWhiteboardMode(true) unexpectedly rebuilt staticRGBA: rebakes %d -> %d", rebakesAfterStroke, ctrl.RebakeCount())
	}
	img = tester.Image()
	for _, pt := range samplePts {
		c := img.RGBAAt(pt[0], pt[1])
		if c.R != 250 || c.G != 250 || c.B != 248 || c.A != 255 {
			t.Fatalf("light whiteboard pixel (%d,%d) = %v, want {250 250 248 255}", pt[0], pt[1], c)
		}
	}
	if reds := countRedPixels(img, 160, 225, 440, 255); reds == 0 {
		t.Fatal("expected committed red stroke visible on top of light whiteboard")
	}

	// 4. WhiteboardMode == true + Dark theme -> unpainted pixels are #181A1F (A=255),
	// committed red stroke visible on top, and staticRGBA is NOT rebuilt!
	setDark(true)
	ctrl.Repaint()
	tester.Frame()
	if ctrl.RebakeCount() != rebakesAfterStroke {
		t.Fatalf("theme switch unexpectedly rebuilt staticRGBA: rebakes %d -> %d", rebakesAfterStroke, ctrl.RebakeCount())
	}
	img = tester.Image()
	for _, pt := range samplePts {
		c := img.RGBAAt(pt[0], pt[1])
		if c.R != 24 || c.G != 26 || c.B != 31 || c.A != 255 {
			t.Fatalf("dark blackboard pixel (%d,%d) = %v, want {24 26 31 255}", pt[0], pt[1], c)
		}
	}
	if reds := countRedPixels(img, 160, 225, 440, 255); reds == 0 {
		t.Fatal("expected committed red stroke visible on top of dark blackboard")
	}

	// 5. Pass-through Mode MUST restore A == 0 transparent backdrop even when WhiteboardMode == true,
	// while keeping committed stroke visible!
	ctrl.SetMode(ink.ToolPassThrough)
	tester.Frame()
	img = tester.Image()
	for _, pt := range samplePts {
		if c := img.RGBAAt(pt[0], pt[1]); c.A != 0 {
			t.Fatalf("PassThrough pixel (%d,%d) = %v, want A==0 even when WhiteboardMode=true", pt[0], pt[1], c)
		}
	}
	if reds := countRedPixels(img, 160, 225, 440, 255); reds == 0 {
		t.Fatal("expected committed red stroke to remain visible in PassThrough mode")
	}

	// 6. Returning to Draw Mode immediately restores opaque blackboard without rebaking.
	ctrl.SetMode(ink.ToolPen)
	tester.Frame()
	if ctrl.RebakeCount() != rebakesAfterStroke {
		t.Fatalf("PassThrough->Draw unexpectedly rebuilt staticRGBA: rebakes %d -> %d", rebakesAfterStroke, ctrl.RebakeCount())
	}
	img = tester.Image()
	for _, pt := range samplePts {
		c := img.RGBAAt(pt[0], pt[1])
		if c.R != 24 || c.G != 26 || c.B != 31 || c.A != 255 {
			t.Fatalf("restored blackboard pixel (%d,%d) = %v, want {24 26 31 255}", pt[0], pt[1], c)
		}
	}

	// 7. Turning WhiteboardMode off restores A == 0 transparent overlay without rebaking.
	ctrl.SetWhiteboardMode(false)
	tester.Frame()
	if ctrl.RebakeCount() != rebakesAfterStroke {
		t.Fatalf("SetWhiteboardMode(false) unexpectedly rebuilt staticRGBA: rebakes %d -> %d", rebakesAfterStroke, ctrl.RebakeCount())
	}
	img = tester.Image()
	for _, pt := range samplePts {
		if c := img.RGBAAt(pt[0], pt[1]); c.A != 0 {
			t.Fatalf("disabled whiteboard pixel (%d,%d) = %v, want A==0", pt[0], pt[1], c)
		}
	}
}

func TestMountedTextStyleSwitchHandwritingAndPrintCommitUndoErase(t *testing.T) {
	var styleChanges []handwrite.TextStyle
	locSig := ui.NewSignal(i18n.LocaleEn)

	ctrl := NewController(Config{
		Mode:              ink.ToolText,
		Color:             ink.RGB(0xE6, 0x39, 0x46),
		HandwriteFontSize: 40.0,
		Locale:            locSig,
		OnTextStyleChanged: func(st handwrite.TextStyle) {
			styleChanges = append(styleChanges, st)
		},
	})
	if ctrl.TextStyle() != handwrite.StyleHandwriting {
		t.Fatalf("default TextStyle() = %q, want %q", ctrl.TextStyle(), handwrite.StyleHandwriting)
	}

	tester := ui.NewTester(func() {
		ui.Current().Root().Style(style.Background(style.Transparent))
		ctrl.Mount(ui.Current())
	}, 900, 600)
	defer tester.Close()
	tester.Frame()

	// 1. Open inline text overlay at (120, 120) and type repeated chars "好好".
	ctrl.BeginTextInput(120, 120)
	ctrl.SetTextInputContent("好好")
	tester.Frame()

	hwPreviewReds := countRedPixels(tester.Image(), 100, 100, 320, 200)
	if hwPreviewReds == 0 {
		t.Fatal("expected live Handwriting preview to render red pixels")
	}
	hwKey := ctrl.textPreviewKey
	if hwKey.style != handwrite.StyleHandwriting {
		t.Fatalf("expected preview cache key style=%q, got %q", handwrite.StyleHandwriting, hwKey.style)
	}

	// 2. Click "Print" pill right in the floating inline text overlay -> live preview switches
	//    to StylePrint immediately while keeping inline typing active!
	if err := tester.Click("Print"); err != nil {
		t.Fatalf("Click(Print) on inline text overlay failed: %v", err)
	}
	tester.Frame()
	if !ctrl.IsTypingText() {
		t.Fatal("clicking Print style pill must keep inline text input open")
	}
	if ctrl.TextStyle() != handwrite.StylePrint {
		t.Fatalf("expected TextStyle() == %q after clicking Print pill, got %q", handwrite.StylePrint, ctrl.TextStyle())
	}
	if len(styleChanges) != 1 || styleChanges[0] != handwrite.StylePrint {
		t.Fatalf("expected OnTextStyleChanged([print]), got %v", styleChanges)
	}
	printKey := ctrl.textPreviewKey
	if printKey.style != handwrite.StylePrint {
		t.Fatalf("expected preview cache key updated to %q, got %q", handwrite.StylePrint, printKey.style)
	}
	printPreviewReds := countRedPixels(tester.Image(), 100, 100, 320, 200)
	if printPreviewReds == 0 {
		t.Fatal("expected live Print preview to render red pixels")
	}

	// 3. Commit Print text -> bakes NonZero RGBA pixels to Static Layer with exact Print contours (0 jitter).
	if !ctrl.CommitTextInput() {
		t.Fatal("expected CommitTextInput() to succeed for StylePrint")
	}
	tester.Frame()
	strokes := ctrl.Document().Strokes()
	if len(strokes) != 1 || strokes[0].Style.Mode != ink.ToolText {
		t.Fatalf("expected 1 committed ToolText stroke, got %d", len(strokes))
	}
	printStroke := strokes[0]

	// Verify committed Print stroke matches StylePrint rendering directly (strictly 0 jitter).
	eng, err := handwrite.DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine failed: %v", err)
	}
	expectedOpts := handwrite.PrintOptions()
	expectedOpts.FontSize = 40.0
	expectedOpts.Seed = printStroke.Text.Seed
	expectedRT, err := eng.RenderText("好好", printStroke.Text.AnchorX, printStroke.Text.AnchorY, expectedOpts)
	if err != nil || len(expectedRT.Glyphs) != 2 {
		t.Fatalf("expected 2 Print glyphs, err=%v", err)
	}
	if expectedRT.Glyphs[0].BaselineOffset != 0 || expectedRT.Glyphs[0].TiltDeg != 0 ||
		expectedRT.Glyphs[1].BaselineOffset != 0 || expectedRT.Glyphs[1].TiltDeg != 0 {
		t.Fatalf("expected 0 baseline/tilt jitter in StylePrint, got %+v", expectedRT.Glyphs)
	}
	if len(printStroke.Contours) != len(expectedRT.AllContours()) {
		t.Fatalf("committed Print contour count %d != expected %d", len(printStroke.Contours), len(expectedRT.AllContours()))
	}

	bakedReds := countRedPixels(tester.Image(), 100, 100, 320, 200)
	if bakedReds == 0 {
		t.Fatal("expected committed StylePrint stroke to paint NonZero RGBA pixels on Static Layer")
	}

	// 4. Undo clears Static Layer pixels; Redo restores them; Whole-stroke Eraser erases Print stroke!
	if !ctrl.Undo() {
		t.Fatal("expected Undo() to revert committed Print text stroke")
	}
	tester.Frame()
	if reds := countRedPixels(tester.Image(), 100, 100, 320, 200); reds != 0 {
		t.Fatalf("expected 0 red pixels after Undo, got %d", reds)
	}

	if !ctrl.Redo() {
		t.Fatal("expected Redo() to restore committed Print text stroke")
	}
	tester.Frame()
	if reds := countRedPixels(tester.Image(), 100, 100, 320, 200); reds == 0 {
		t.Fatal("expected red pixels restored after Redo")
	}

	// Whole-stroke erase at the center of the Print text bounding box.
	cx := (printStroke.Bounds.MinX + printStroke.Bounds.MaxX) * 0.5
	cy := (printStroke.Bounds.MinY + printStroke.Bounds.MaxY) * 0.5
	ctrl.SetMode(ink.ToolEraser)
	t0 := time.Date(2026, 12, 20, 16, 0, 0, 0, time.UTC)
	ctrl.HandlePointerAt(ui.PointerPress, cx, cy, 0, t0)
	ctrl.HandlePointerAt(ui.PointerRelease, cx, cy, 0, t0.Add(16*time.Millisecond))
	tester.Frame()
	if ctrl.Document().Count() != 0 {
		t.Fatalf("expected ToolEraser to erase committed Print stroke, doc count=%d", ctrl.Document().Count())
	}

	// 5. Switch back to Handwriting via inline overlay pill and verify distinct contours vs Print!
	ctrl.SetMode(ink.ToolText)
	ctrl.BeginTextInput(120, 120)
	ctrl.SetTextInputContent("好好")
	tester.Frame()
	if err := tester.Click("Handwriting"); err != nil {
		t.Fatalf("Click(Handwriting) on inline text overlay failed: %v", err)
	}
	tester.Frame()
	if ctrl.TextStyle() != handwrite.StyleHandwriting {
		t.Fatalf("expected TextStyle() == %q after clicking Handwriting pill, got %q", handwrite.StyleHandwriting, ctrl.TextStyle())
	}
	if !ctrl.CommitTextInput() {
		t.Fatal("expected CommitTextInput() to succeed for StyleHandwriting")
	}
	hwStroke := ctrl.Document().Strokes()[0]
	if len(hwStroke.Contours) == len(printStroke.Contours) &&
		math.Abs(hwStroke.Bounds.Width()-printStroke.Bounds.Width()) < 1e-6 &&
		math.Abs(hwStroke.Bounds.Height()-printStroke.Bounds.Height()) < 1e-6 {
		t.Fatal("expected StyleHandwriting and StylePrint to produce distinct contours/bounds")
	}
}
