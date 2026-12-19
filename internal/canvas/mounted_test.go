package canvas

import (
	"image"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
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
	clock = clock.Add(16 * time.Millisecond)
	if !ctrl.HandleKeyDownAt(ui.KeySpace, false, clock) {
		t.Fatalf("expected Space Hold-to-Draw keydown to engage")
	}
	for i := 1; i <= 8; i++ {
		clock = clock.Add(16 * time.Millisecond)
		tester.MoveTo(ui.Point{X: float32(120 + i*20), Y: 180})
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
	if strokes[0].Bounds.Width() < 120 {
		t.Fatalf("expected Hold-to-Draw hover stroke width >= 120px, got %.2f (points=%d)",
			strokes[0].Bounds.Width(), len(strokes[0].Points))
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
