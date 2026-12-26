package canvas

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
)

// Three real horizontal strokes and two return movements with one down/up.
func threeBars(send func(ui.PointerEventKind, float64, float64, int, time.Time), scale float64, release bool) time.Time {
	now := time.Unix(1234, 0)
	send(ui.PointerPress, 20*scale, 10*scale, 0, now)
	for line := 0; line < 3; line++ {
		y := float64(10 + line*16)
		for i := 1; i <= 20; i++ {
			now = now.Add(16 * time.Millisecond)
			send(ui.PointerMove, (20+float64(i)*3)*scale, y*scale, 0, now)
		}
		if line != 2 {
			for i := 1; i <= 6; i++ {
				now = now.Add(12 * time.Millisecond)
				send(ui.PointerMove, (80-float64(i)*10)*scale, (y+16*float64(i)/6)*scale, 0, now)
			}
		}
	}
	if release {
		send(ui.PointerRelease, 80*scale, 42*scale, 0, now.Add(time.Millisecond))
	}
	return now
}

func TestContinuousBakingCorrectionAndUndo(t *testing.T) {
	c := NewController(Config{Mode: ink.ToolPen, ContinuousMode: true, ShapeSnapping: true, Smoothing: 0.5})
	tester := ui.NewTester(func() { c.Mount(ui.Current()) }, 500, 300)
	defer tester.Close()
	now := threeBars(c.HandlePointerAt, 1, false)
	if c.EvaluateSnapDwell(now.Add(time.Second)) {
		t.Fatal("continuous writing must not snap during a pause")
	}
	tester.Frame()
	if len(c.activeSubStrokes) != 5 || c.activeSubStrokes[1].AlphaScale >= 0.25 {
		t.Fatalf("expected two faint guides during input, got %d parts", len(c.activeSubStrokes))
	}
	c.HandlePointerAt(ui.PointerRelease, 80, 42, 0, now.Add(time.Millisecond))
	tester.Frame()
	doc := c.Document()
	st := doc.Strokes()[0]
	if len(st.Transfers) != 2 || len(st.SubStrokes) != 3 || len(st.Outline) != 0 || st.Input == nil {
		t.Fatalf("lost segmentation: transfers %+v, %d parts", st.Transfers, len(st.SubStrokes))
	}
	assertGap := func(x, y int, gap bool) {
		t.Helper()
		tester.Frame()
		a := c.staticImg.RGBAAt(x, y).A
		hit := doc.HitTest(float64(x), float64(y), 0.5) != nil
		if (a == 0) != gap || hit == gap {
			t.Fatalf("at %d,%d want gap=%v, alpha=%d hit=%v", x, y, gap, a, hit)
		}
	}
	assertGap(50, 10, false)
	assertGap(50, 18, true)
	assertGap(50, 26, false)
	assertGap(50, 34, true)
	assertGap(50, 42, false)
	if !c.ToggleTransferAt(50, 18) || c.ToggleTransferAt(200, 200) {
		t.Fatal("correction must affect only a nearby transition")
	}
	assertGap(50, 18, false)
	assertGap(50, 34, true)
	if st.Transfers[0].Restored || doc.Count() != 1 || !c.Undo() {
		t.Fatal("original history changed or correction was not undoable")
	}
	assertGap(50, 18, true)
	if !c.Redo() {
		t.Fatal("redo lost correction")
	}
	assertGap(50, 18, false)
	if !c.Undo() || !c.Undo() || doc.Count() != 0 {
		t.Fatal("one gesture must undo as a unit")
	}
}

func TestContinuousPadCoordinatesAndManualCommitDuringPress(t *testing.T) {
	c := NewController(Config{Mode: ink.ToolPen, ContinuousMode: true, ZoomScale: 2.5})
	c.SetZoomBoxOpen(true)
	z := c.ZoomBox()
	z.SetAnchor(100, 100)
	t0 := threeBars(z.HandlePointerAt, 2.5, false)
	z.SetScale(4)
	if got := z.LocalToCanvas(200, 105); got != (ink.Vec2{X: 180, Y: 142}) {
		t.Fatalf("active gain or mapping changed: %v", got)
	}
	st := z.Commit(t0.Add(time.Second))[0]
	if len(st.Transfers) != 2 || len(st.SubStrokes) != 3 || st.Input == nil || st.Input.Scale != 2.5 {
		t.Fatalf("manual commit lost gesture: %+v", st.Transfers)
	}
	n := len(st.Input.Targets) - 1
	if st.Input.RawPoints[n].X != 200 || st.Input.Targets[n].X != 180 || st.Points[len(st.Points)-1].X != 180 {
		t.Fatal("view samples, unfiltered targets and rendered geometry must use their own coordinates")
	}
	if !c.ToggleTransferAt(150, 118) || !c.Document().Strokes()[0].Transfers[0].Restored {
		t.Fatal("translated gap could not be corrected")
	}
	threeBars(z.HandlePointerAt, 4, true)
	if !z.ToggleTransferAt(200, 72) {
		t.Fatal("pending zoom gap could not be corrected")
	}
	pad := z.PreviewCanvasStrokes()[0]
	if !pad.Transfers[0].Restored || math.Abs(pad.Style.BaseWidth-ink.DefaultPenWidth) > 1e-8 {
		t.Fatal("pending pad correction or width lost")
	}
}
