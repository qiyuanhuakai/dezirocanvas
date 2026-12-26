package canvas

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
)

func TestFramePreviewRetractsWithoutAffectingCapture(t *testing.T) {
	for _, surface := range []string{"canvas", "pad"} {
		t.Run(surface, func(t *testing.T) {
			c := NewController(Config{Mode: ink.ToolPen, Smoothing: 0.5})
			if surface == "pad" {
				c.SetZoomBoxOpen(true)
				c.SetZoomDwellDuration(0)
			}
			tester := ui.NewTester(func() { c.Mount(ui.Current()) }, 960, 640)
			defer tester.Close()
			tester.Frame()
			pointer := c.HandlePointerAt
			input := c.input
			pending, predicted := &c.previewPending, &c.predictedTip
			scale := 1.0
			if surface == "pad" {
				pointer = c.zoom.HandlePointerAt
				pending, predicted = &c.zoom.previewPending, &c.zoom.retractPrediction
				input = c.zoom.input
				scale = c.zoom.Scale()
			}
			at := time.Unix(100, 0)
			pointer(ui.PointerPress, 10, 20, 0, at)
			for i := 1; i <= 125; i++ {
				at = at.Add(time.Millisecond)
				pointer(ui.PointerMove, 10+float64(i), 20, 0, at)
			}
			if !*pending || *predicted || input.SampleCount() != 126 {
				t.Fatalf("before first paint pending=%t predicted=%t samples=%d", *pending, *predicted, input.SampleCount())
			}
			tester.Frame()
			if *pending || !*predicted || input.SampleCount() != 126 {
				t.Fatalf("first paint pending=%t predicted=%t samples=%d", *pending, *predicted, input.SampleCount())
			}
			tester.Frame()
			if *pending || *predicted || input.SampleCount() != 126 {
				t.Fatalf("idle paint pending=%t predicted=%t samples=%d", *pending, *predicted, input.SampleCount())
			}
			at = at.Add(5 * time.Millisecond)
			pointer(ui.PointerMove, 140, 20, 0, at)
			tester.Frame()
			if !*predicted {
				t.Fatal("expected prediction on resumed motion")
			}
			pointer(ui.PointerRelease, 140, 24, 0, at.Add(4*time.Millisecond))
			strokes := c.Document().Strokes()
			if surface == "pad" {
				strokes = c.zoom.pendingStrokes
			}
			if *predicted || *pending || len(strokes) != 1 {
				t.Fatalf("after lift pending=%t predicted=%t strokes=%d", *pending, *predicted, len(strokes))
			}
			st := strokes[0]
			if st.Input == nil || len(st.Input.Targets) != 128 || len(st.Points) != 128 {
				t.Fatalf("a sample was lost or a prediction was committed, got %d points", len(st.Points))
			}
			end := st.Points[len(st.Points)-1]
			if math.Abs(end.X*scale-140) > 1e-7 || math.Abs(end.Y*scale-24) > 1e-7 {
				t.Fatalf("unexpected final point %+v, scale %g", end, scale)
			}
		})
	}
}

func TestMotionOnReleaseInvalidatesLiveShape(t *testing.T) {
	c := NewController(Config{Mode: ink.ToolPen, ShapeSnapping: true})
	at := time.Unix(100, 0)
	c.HandlePointerAt(ui.PointerPress, 10, 20, 0, at)
	for i := 1; i <= 12; i++ {
		at = at.Add(12 * time.Millisecond)
		c.HandlePointerAt(ui.PointerMove, 10+float64(i)*10, 20, 0, at)
	}
	at = at.Add(time.Second)
	if !c.EvaluateSnapDwell(at) {
		t.Fatal("expected a snapped preview after the pause")
	}
	// The release itself can carry a last movement with no intervening move.
	c.HandlePointerAt(ui.PointerRelease, 130, 32, 0, at.Add(time.Millisecond))
	s := c.Document().Strokes()[0]
	if s.SnappedShape != nil || s.Points[len(s.Points)-1].Y != 32 {
		t.Fatal("stale line snap overwrote the final movement")
	}
}

func BenchmarkContinuousPointerBatch(b *testing.B) {
	c := NewController(Config{Mode: ink.ToolPen, ContinuousMode: true, Smoothing: 0.5})
	tester := ui.NewTester(func() { c.Mount(ui.Current()) }, 640, 480)
	defer tester.Close()
	tester.Frame()
	at := time.Unix(100, 0)
	b.ReportAllocs()
	for b.Loop() {
		c.HandlePointerAt(ui.PointerPress, 10, 20, 0, at)
		for i := 1; i <= 125; i++ {
			at = at.Add(time.Millisecond)
			c.HandlePointerAt(ui.PointerMove, 10+float64(i), 20+float64(i%5)*0.1, 0, at)
		}
		tester.Frame()
		c.HandlePointerAt(ui.PointerRelease, 135, 20, 0, at)
		c.Clear()
	}
}
