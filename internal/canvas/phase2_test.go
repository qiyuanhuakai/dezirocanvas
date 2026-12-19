package canvas

import (
	"image"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
	"github.com/qiyuanhuakai/dezirocanvas/internal/touchpad"
)

func TestRasterizerNonZeroVsEvenOddForToolText(t *testing.T) {
	// Two overlapping same-winding squares:
	// Square A: [10..70, 10..70], Square B: [30..90, 30..90]; overlap interior: [30..70, 30..70].
	sqA := [][2]float64{{10, 10}, {70, 10}, {70, 70}, {10, 70}}
	sqB := [][2]float64{{30, 30}, {90, 30}, {90, 90}, {30, 90}}
	contours := [][][2]float64{sqA, sqB}

	textStyle := ink.DefaultPenStyle()
	textStyle.Color = ink.RGB(0xE6, 0x39, 0x46)
	textStyle.Mode = ink.ToolText
	textStroke := ink.BuildTextStroke(contours, ink.EmptyRect(), textStyle, &ink.TextAnnotation{Content: "十"})
	if textStroke.UsesEvenOdd() {
		t.Fatalf("expected ToolText stroke UsesEvenOdd() == false (NonZero winding)")
	}

	var rast polygonRasterizer
	imgText := image.NewRGBA(image.Rect(0, 0, 120, 120))
	rast.rasterizeStroke(imgText, textStroke, 1.0, 1.0)
	// Center of overlap (50, 50) MUST be solid red under NonZero winding (no white hole!).
	px := imgText.RGBAAt(50, 50)
	if !isRedPixel(px.R, px.G, px.B, px.A) {
		t.Fatalf("expected solid NonZero fill at overlapping CJK crossing (50,50), got RGBA=%+v", px)
	}

	// Contrast: hollow snapped ShapeRect uses EvenOdd and MUST leave interior transparent.
	outer := [][2]float64{{10, 10}, {110, 10}, {110, 110}, {10, 110}}
	inner := [][2]float64{{30, 30}, {90, 30}, {90, 90}, {30, 90}}
	rectStroke := &ink.Stroke{
		Style:        ink.DefaultPenStyle(),
		Contours:     [][][2]float64{outer, inner},
		SnappedShape: &ink.SnappedShape{Kind: ink.ShapeRect},
	}
	if !rectStroke.UsesEvenOdd() {
		t.Fatalf("expected hollow ShapeRect UsesEvenOdd() == true")
	}
	imgRect := image.NewRGBA(image.Rect(0, 0, 120, 120))
	rast.rasterizeStroke(imgRect, rectStroke, 1.0, 1.0)
	centerPx := imgRect.RGBAAt(60, 60)
	if centerPx.A != 0 {
		t.Fatalf("expected transparent interior for hollow EvenOdd ShapeRect at (60,60), got RGBA=%+v", centerPx)
	}
	wallPx := imgRect.RGBAAt(20, 60)
	if !isRedPixel(wallPx.R, wallPx.G, wallPx.B, wallPx.A) {
		t.Fatalf("expected solid red wall for hollow ShapeRect at (20,60), got RGBA=%+v", wallPx)
	}
}

func TestMountedHandwriteTextClickPreviewEnterCommitBakeUndoErase(t *testing.T) {
	endedCount := 0
	histCount := 0

	ctrl := NewController(Config{
		Mode:              ink.ToolText,
		Color:             ink.RGB(0xE6, 0x39, 0x46),
		HandwriteFontSize: 40.0,
		HoldToDraw:        true,
		HoldKey:           ink.HoldKeySpace,
		MouseFallback:     boolPtr(true),
		OnHistoryChanged: func(canUndo, canRedo bool) {
			histCount++
		},
		OnTextInputEnded: func() {
			endedCount++
		},
	})

	// Verify HandwriteFontSize getter & clamping [16..72].
	if math.Abs(ctrl.HandwriteFontSize()-40.0) > 1e-6 {
		t.Fatalf("expected initial HandwriteFontSize=40, got %.2f", ctrl.HandwriteFontSize())
	}
	ctrl.SetHandwriteFontSize(4.0)
	if math.Abs(ctrl.HandwriteFontSize()-MinHandwriteFontSize) > 1e-6 {
		t.Fatalf("expected clamped MinHandwriteFontSize=%.1f, got %.2f", MinHandwriteFontSize, ctrl.HandwriteFontSize())
	}
	ctrl.SetHandwriteFontSize(200.0)
	if math.Abs(ctrl.HandwriteFontSize()-MaxHandwriteFontSize) > 1e-6 {
		t.Fatalf("expected clamped MaxHandwriteFontSize=%.1f, got %.2f", MaxHandwriteFontSize, ctrl.HandwriteFontSize())
	}
	ctrl.SetHandwriteFontSize(42.0)

	clock := time.Date(2026, 12, 20, 0, 30, 0, 0, time.UTC)
	ctrl.nowFunc = func() time.Time { return clock }

	tester := ui.NewTester(func() {
		ctrl.Mount(ui.Current())
	}, 900, 600)
	defer tester.Close()

	// 1. Click on canvas in ToolText mode -> opens inline IME TextArea at (80, 100).
	tester.PressButton(ui.Point{X: 80, Y: 100}, 0, 1)
	tester.ReleaseButton(ui.Point{X: 80, Y: 100}, 0)
	tester.Frame()

	if !ctrl.IsTypingText() {
		t.Fatalf("expected clicking canvas in ToolText mode to open inline text input")
	}
	// While typing, canvas controller must NOT hijack Space/Z/Enter/Esc.
	if ctrl.HandleKeyDownAt(ui.KeySpace, false, clock.Add(10*time.Millisecond)) {
		t.Fatalf("HandleKeyDownAt must not hijack Space while IsTypingText() is true")
	}

	// 2. Type CJK + Esperanto text and verify live NonZero handwritten preview renders on Active Layer
	//    BEFORE commit (Document still empty).
	sampleText := "演示手写 Ĉiuj ŝajne!"
	ctrl.SetTextInputContent(sampleText)
	tester.Frame()

	if ctrl.Document().Count() != 0 {
		t.Fatalf("expected 0 committed strokes before Enter, got %d", ctrl.Document().Count())
	}
	previewImg := tester.Image()
	previewReds := countColoredPixels(previewImg, 70, 90, 650, 180, isRedPixel)
	if previewReds < 80 {
		t.Fatalf("expected visible live handwritten preview red pixels >= 80, got %d", previewReds)
	}

	// 3. Press Enter inside the focused TextArea -> commits handwritten ToolText stroke to Static Layer.
	tester.Key(0, ui.KeyEnter)
	tester.Frame()

	if ctrl.IsTypingText() {
		t.Fatalf("expected Enter to commit and close inline text input")
	}
	if endedCount != 1 {
		t.Fatalf("expected OnTextInputEnded called once after Enter commit, got %d", endedCount)
	}
	if histCount == 0 {
		t.Fatalf("expected OnHistoryChanged called on text commit")
	}
	if ctrl.Document().Count() != 1 {
		t.Fatalf("expected 1 committed ToolText stroke, got %d", ctrl.Document().Count())
	}
	if ctrl.LastBakeReason() != BakeTextCommit {
		t.Fatalf("expected BakeTextCommit, got %v", ctrl.LastBakeReason())
	}

	st := ctrl.Document().Strokes()[0]
	if st.Style.Mode != ink.ToolText || st.UsesEvenOdd() {
		t.Fatalf("expected ToolText NonZero stroke, mode=%v evenOdd=%v", st.Style.Mode, st.UsesEvenOdd())
	}
	if st.Text == nil || st.Text.Content != sampleText {
		t.Fatalf("expected TextAnnotation content %q, got %+v", sampleText, st.Text)
	}
	if len(st.Contours) == 0 || st.Bounds.IsEmpty() {
		t.Fatalf("expected non-empty glyph contours and bounds, contours=%d bounds=%+v", len(st.Contours), st.Bounds)
	}

	// Verify NonZero RGBA Static Layer baked visible red pixels for CJK + Esperanto glyphs.
	bakedImg := tester.Image()
	bakedReds := countColoredPixels(
		bakedImg,
		int(math.Floor(st.Bounds.MinX))-2,
		int(math.Floor(st.Bounds.MinY))-2,
		int(math.Ceil(st.Bounds.MaxX))+2,
		int(math.Ceil(st.Bounds.MaxY))+2,
		isRedPixel,
	)
	if bakedReds < 80 {
		t.Fatalf("expected baked Static Layer handwritten text red pixels >= 80, got %d", bakedReds)
	}

	// 4. Undo removes baked handwritten text; Redo restores it.
	if !ctrl.Undo() {
		t.Fatalf("expected Undo of handwritten text to succeed")
	}
	tester.Frame()
	afterUndoReds := countColoredPixels(
		tester.Image(),
		int(math.Floor(st.Bounds.MinX))-2,
		int(math.Floor(st.Bounds.MinY))-2,
		int(math.Ceil(st.Bounds.MaxX))+2,
		int(math.Ceil(st.Bounds.MaxY))+2,
		isRedPixel,
	)
	if afterUndoReds != 0 {
		t.Fatalf("expected 0 red pixels after Undo, got %d", afterUndoReds)
	}

	if !ctrl.Redo() {
		t.Fatalf("expected Redo of handwritten text to succeed")
	}
	tester.Frame()
	afterRedoReds := countColoredPixels(
		tester.Image(),
		int(math.Floor(st.Bounds.MinX))-2,
		int(math.Floor(st.Bounds.MinY))-2,
		int(math.Ceil(st.Bounds.MaxX))+2,
		int(math.Ceil(st.Bounds.MaxY))+2,
		isRedPixel,
	)
	if afterRedoReds < 80 {
		t.Fatalf("expected handwritten text restored on Redo (>= 80 red pixels), got %d", afterRedoReds)
	}

	// 5. Whole-Stroke Eraser removes the entire handwritten text annotation in ONE click!
	ctrl.SetMode(ink.ToolEraser)
	hitPt := st.Contours[0][0]
	clock = clock.Add(50 * time.Millisecond)
	ctrl.HandlePointerAt(ui.PointerPress, hitPt[0], hitPt[1], 0, clock)
	clock = clock.Add(16 * time.Millisecond)
	ctrl.HandlePointerAt(ui.PointerRelease, hitPt[0], hitPt[1], 0, clock)
	tester.Frame()

	if ctrl.Document().Count() != 0 {
		t.Fatalf("expected Whole-Stroke Eraser to erase handwritten text in one click, remaining=%d", ctrl.Document().Count())
	}

	// 6. Esc cancels inline text input cleanly without committing; switching mode also cancels cleanly.
	ctrl.SetMode(ink.ToolText)
	tester.PressButton(ui.Point{X: 120, Y: 220}, 0, 1)
	tester.ReleaseButton(ui.Point{X: 120, Y: 220}, 0)
	tester.Frame()
	ctrl.SetTextInputContent("将被取消")
	tester.Frame()
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if ctrl.IsTypingText() || ctrl.Document().Count() != 0 {
		t.Fatalf("expected Esc to cancel draft cleanly, typing=%v count=%d", ctrl.IsTypingText(), ctrl.Document().Count())
	}

	ctrl.BeginTextInput(140, 240)
	ctrl.SetTextInputContent("切换模式取消")
	ctrl.SetMode(ink.ToolPassThrough)
	if ctrl.IsTypingText() || ctrl.Document().Count() != 0 {
		t.Fatalf("expected switching to PassThrough to cancel active text input, typing=%v count=%d", ctrl.IsTypingText(), ctrl.Document().Count())
	}
}

func TestTouchpadAbsoluteCanvasAndZoomBoxAndSuppression(t *testing.T) {
	devInfo := touchpad.DeviceInfo{
		Name:           "Test Precision Touchpad",
		LogicalMinX:    0,
		LogicalMaxX:    1600,
		LogicalMinY:    0,
		LogicalMaxY:    1000,
		PhysicalWidth:  120,
		PhysicalHeight: 75,
		Available:      true,
	}

	t.Run("main canvas absolute 1:1 stroke bypasses Sniper Slowdown and MouseFallback=false", func(t *testing.T) {
		ctrl := NewController(Config{
			Mode:           ink.ToolPen,
			BaseWidth:      4.0,
			HoldToDraw:     true,
			SniperSlowdown: boolPtr(true),
			PrecisionScale: 0.50,
			MouseFallback:  boolPtr(false), // touchpad must still work even with MouseFallback disabled!
		})
		ctrl.SetDisplaySize(1000, 500, 1.0)

		t0 := time.Date(2026, 12, 20, 0, 40, 0, 0, time.UTC)
		ctrl.HandleTouchpadSample(touchpad.Sample{
			NormX: 0.2, NormY: 0.5, Contact: true, ContactID: 1, ContactCount: 1, Timestamp: t0,
		}, devInfo, touchpad.MapToCanvas, false)

		if !ctrl.TouchpadActive() || !ctrl.IsDrawing() {
			t.Fatalf("expected TouchpadActive && IsDrawing after FilterDown, tp=%v draw=%v", ctrl.TouchpadActive(), ctrl.IsDrawing())
		}

		for i := 1; i <= 10; i++ {
			ts := t0.Add(time.Duration(i*16) * time.Millisecond)
			nx := 0.2 + 0.6*float64(i)/10.0 // 0.2 -> 0.8 => 200 -> 800 (600px)
			ctrl.HandleTouchpadSample(touchpad.Sample{
				NormX: nx, NormY: 0.5, Contact: true, ContactID: 1, ContactCount: 1, Timestamp: ts,
			}, devInfo, touchpad.MapToCanvas, false)
		}

		tUp := t0.Add(180 * time.Millisecond)
		ctrl.HandleTouchpadSample(touchpad.Sample{
			NormX: 0.8, NormY: 0.5, Contact: false, ContactID: 1, ContactCount: 0, Timestamp: tUp,
		}, devInfo, touchpad.MapToCanvas, false)

		if ctrl.TouchpadActive() || ctrl.IsDrawing() {
			t.Fatalf("expected TouchpadActive=false && IsDrawing=false after FilterUp")
		}
		if ctrl.Document().Count() != 1 {
			t.Fatalf("expected 1 committed touchpad stroke, got %d", ctrl.Document().Count())
		}
		// Full 1:1 width should be ~600px (NOT slowed down to ~300px by 0.50x Sniper Slowdown).
		w := ctrl.Document().Strokes()[0].Bounds.Width()
		if w < 540 || w > 640 {
			t.Fatalf("expected 1:1 absolute touchpad stroke width near 600px (bypassing Sniper Slowdown), got %.2fpx", w)
		}
		// Verify MouseFallback config was restored to false after stroke ended.
		ctrl.mu.Lock()
		mf := ctrl.input.Config().MouseFallbackEnabled
		sniper := ctrl.input.Config().SniperSlowdownEnabled
		ctrl.mu.Unlock()
		if mf || !sniper {
			t.Fatalf("expected MouseFallback=false and SniperSlowdown=true restored after touchpad stroke, got mf=%v sniper=%v", mf, sniper)
		}
	})

	t.Run("routes to open ZoomBox when MapToZoomBox and falls back to canvas when closed", func(t *testing.T) {
		ctrl := NewController(Config{
			Mode:          ink.ToolPen,
			ZoomScale:     2.5,
			ZoomPadWidth:  500,
			ZoomPadHeight: 200,
			MouseFallback: boolPtr(true),
		})
		ctrl.SetDisplaySize(1280, 720, 1.0)
		ctrl.SetZoomBoxOpen(true)

		t0 := time.Date(2026, 12, 20, 0, 42, 0, 0, time.UTC)
		ctrl.HandleTouchpadSample(touchpad.Sample{
			NormX: 0.1, NormY: 0.5, Contact: true, ContactID: 1, ContactCount: 1, Timestamp: t0,
		}, devInfo, touchpad.MapToZoomBox, true)
		for i := 1; i <= 6; i++ {
			ctrl.HandleTouchpadSample(touchpad.Sample{
				NormX: 0.1 + 0.7*float64(i)/6.0, NormY: 0.5, Contact: true, ContactID: 1, ContactCount: 1,
				Timestamp: t0.Add(time.Duration(i*16) * time.Millisecond),
			}, devInfo, touchpad.MapToZoomBox, true)
		}
		ctrl.HandleTouchpadSample(touchpad.Sample{
			NormX: 0.8, NormY: 0.5, Contact: false, ContactID: 1, ContactCount: 0,
			Timestamp: t0.Add(120 * time.Millisecond),
		}, devInfo, touchpad.MapToZoomBox, true)

		if ctrl.ZoomBox().PendingCount() != 1 {
			t.Fatalf("expected touchpad stroke routed to open ZoomBox (pending=1), got %d", ctrl.ZoomBox().PendingCount())
		}
		if ctrl.Document().Count() != 0 {
			t.Fatalf("expected main Document still 0 before ZoomBox commit, got %d", ctrl.Document().Count())
		}
		ctrl.ZoomBox().Commit(t0.Add(140 * time.Millisecond))
		if ctrl.Document().Count() != 1 {
			t.Fatalf("expected 1 stroke in Document after ZoomBox commit, got %d", ctrl.Document().Count())
		}

		// Close ZoomBox -> MapToZoomBox must fall back cleanly to main canvas.
		ctrl.SetZoomBoxOpen(false)
		t1 := t0.Add(400 * time.Millisecond)
		ctrl.HandleTouchpadSample(touchpad.Sample{
			NormX: 0.2, NormY: 0.4, Contact: true, ContactID: 2, ContactCount: 1, Timestamp: t1,
		}, devInfo, touchpad.MapToZoomBox, true)
		ctrl.HandleTouchpadSample(touchpad.Sample{
			NormX: 0.6, NormY: 0.4, Contact: true, ContactID: 2, ContactCount: 1, Timestamp: t1.Add(16 * time.Millisecond),
		}, devInfo, touchpad.MapToZoomBox, true)
		ctrl.HandleTouchpadSample(touchpad.Sample{
			NormX: 0.6, NormY: 0.4, Contact: false, ContactID: 2, ContactCount: 0, Timestamp: t1.Add(32 * time.Millisecond),
		}, devInfo, touchpad.MapToZoomBox, true)
		if ctrl.Document().Count() != 2 {
			t.Fatalf("expected fallback to main canvas when ZoomBox closed (count=2), got %d", ctrl.Document().Count())
		}
	})

	t.Run("multi-finger touch emits FilterCancel and aborts active stroke with zero stray ink", func(t *testing.T) {
		ctrl := NewController(Config{
			Mode:          ink.ToolPen,
			MouseFallback: boolPtr(true),
		})
		ctrl.SetDisplaySize(1280, 720, 1.0)

		t0 := time.Date(2026, 12, 20, 0, 44, 0, 0, time.UTC)
		ctrl.HandleTouchpadSample(touchpad.Sample{
			NormX: 0.3, NormY: 0.3, Contact: true, ContactID: 1, ContactCount: 1, Timestamp: t0,
		}, devInfo, touchpad.MapToCanvas, true)
		ctrl.HandleTouchpadSample(touchpad.Sample{
			NormX: 0.35, NormY: 0.32, Contact: true, ContactID: 1, ContactCount: 1, Timestamp: t0.Add(16 * time.Millisecond),
		}, devInfo, touchpad.MapToCanvas, true)
		if !ctrl.IsDrawing() {
			t.Fatalf("expected active drawing before 2nd finger lands")
		}

		// 2nd finger lands (2-finger scroll / palm) -> FilterCancel aborts cleanly!
		ctrl.HandleTouchpadSample(touchpad.Sample{
			NormX: 0.5, NormY: 0.5, Contact: true, ContactID: 2, ContactCount: 2, Timestamp: t0.Add(32 * time.Millisecond),
		}, devInfo, touchpad.MapToCanvas, true)

		if ctrl.TouchpadActive() || ctrl.IsDrawing() {
			t.Fatalf("expected active stroke aborted on FilterCancel, tp=%v draw=%v", ctrl.TouchpadActive(), ctrl.IsDrawing())
		}
		if ctrl.Document().Count() != 0 {
			t.Fatalf("multi-finger FilterCancel must NOT leave stray ink, got count=%d", ctrl.Document().Count())
		}
	})

	t.Run("relative mouse events are suppressed during contact and 150ms post-contact window", func(t *testing.T) {
		ctrl := NewController(Config{
			Mode:          ink.ToolPen,
			MouseFallback: boolPtr(true),
		})
		ctrl.SetDisplaySize(1280, 720, 1.0)

		t0 := time.Date(2026, 12, 20, 0, 46, 0, 0, time.UTC)
		// Start touchpad contact.
		ctrl.HandleTouchpadSample(touchpad.Sample{
			NormX: 0.2, NormY: 0.2, Contact: true, ContactID: 1, ContactCount: 1, Timestamp: t0,
		}, devInfo, touchpad.MapToCanvas, true)

		// Relative mouse event arriving during active touchpad contact MUST be ignored.
		ctrl.HandlePointerAt(ui.PointerMove, 900, 600, 0, t0.Add(10*time.Millisecond))
		nib, _ := ctrl.NibPosition()
		if nib.X > 600 {
			t.Fatalf("relative mouse move hijacked nib during active touchpad contact: nib=%+v", nib)
		}

		// End touchpad stroke cleanly.
		tUp := t0.Add(40 * time.Millisecond)
		ctrl.HandleTouchpadSample(touchpad.Sample{
			NormX: 0.4, NormY: 0.2, Contact: false, ContactID: 1, ContactCount: 0, Timestamp: tUp,
		}, devInfo, touchpad.MapToCanvas, true)
		if ctrl.Document().Count() != 1 {
			t.Fatalf("expected 1 touchpad stroke, got %d", ctrl.Document().Count())
		}

		// 50ms after lift (< 150ms window): Windows mouse-emulation press/drag MUST still be suppressed!
		tDuringWindow := tUp.Add(50 * time.Millisecond)
		drawHorizontalStroke(ctrl, 500, 100, 300, 4, tDuringWindow, 10*time.Millisecond)
		if ctrl.Document().Count() != 1 {
			t.Fatalf("relative mouse stroke within 150ms suppression window should be ignored, got count=%d", ctrl.Document().Count())
		}

		// 200ms after lift (>= 150ms window): normal relative mouse drawing resumes!
		tAfterWindow := tUp.Add(200 * time.Millisecond)
		drawHorizontalStroke(ctrl, 500, 100, 300, 4, tAfterWindow, 15*time.Millisecond)
		if ctrl.Document().Count() != 2 {
			t.Fatalf("expected relative mouse stroke to succeed after 150ms window, got count=%d", ctrl.Document().Count())
		}
	})
}
