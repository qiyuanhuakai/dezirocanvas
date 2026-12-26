package canvas

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/dezirocanvas/internal/i18n"
	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
)

func TestZoomStripReturnCommitsOnlyCompletedGroup(t *testing.T) {
	c := NewController(Config{Mode: ink.ToolPen, ZoomScale: 2.5})
	c.SetZoomBoxOpen(true)
	z := c.ZoomBox()
	z.SetCommitMode(ZoomStrip)
	z.SetAnchor(100, 150)
	now := writeZoomStroke(z, 80, 70, 455, 80, time.Unix(1010, 0))
	if z.DwellPending() || len(z.CheckDwellCommit(now.Add(time.Hour))) != 0 {
		t.Fatal("a pause must not split a strip")
	}
	// Still on the right: finish another radical of the same character.
	now = writeZoomStroke(z, 465, 65, 500, 155, now.Add(time.Second))
	if z.PendingCount() != 2 || c.Document().Count() != 0 {
		t.Fatal("premature commit when adding another stroke on the right")
	}
	preview := z.PreviewCanvasStrokes()
	z.HandlePointerAt(ui.PointerMove, 30, 85, 0, now.Add(30*time.Millisecond))
	if c.Document().Count() != 0 {
		t.Fatal("hover alone committed a strip")
	}
	z.HandlePointerAt(ui.PointerPress, 30, 85, 0, now.Add(50*time.Millisecond))
	if c.Document().Count() != 2 || z.PendingCount() != 0 || !z.IsDrawing() || z.CommitCount() != 1 {
		t.Fatal("return failed to commit previous batch or consumed next down")
	}
	for i, st := range c.Document().Strokes() {
		if st.Bounds != preview[i].Bounds || st.Input.UpAt != preview[i].Input.UpAt {
			t.Fatal("strip changed preview geometry or release time")
		}
	}
	want := preview[1].Bounds.MaxX + DefaultZoomAdvanceGap
	if got := z.PreviewCanvasStrokes()[0].Points[0].X; math.Abs(got-want) > 1e-8 {
		t.Fatalf("new start %v, wanted %v", got, want)
	}
	z.HandlePointerAt(ui.PointerRelease, 50, 80, 0, now.Add(120*time.Millisecond))
	c.ToggleZoomBox()
	if c.Document().Count() != 3 || !c.Undo() || c.Document().Count() != 2 || !c.Undo() || c.Document().Count() != 0 {
		t.Fatal("each strip must have its own history entry")
	}
}

func TestZoomCommitModeSwitchWithPendingInk(t *testing.T) {
	c := NewController(Config{Mode: ink.ToolPen})
	tester := ui.NewTester(func() { c.Mount(ui.Current()) }, 1100, 720)
	defer tester.Close()
	c.SetZoomBoxOpen(true)
	z := c.ZoomBox()
	loc := i18n.For(z.Locale())
	tester.Frame()
	var expired func()
	z.afterFunc = func(_ time.Duration, f func()) func() { expired = f; return func() {} }
	t0 := writeZoomStroke(z, 20, 20, 500, 70, time.Unix(1000, 0))
	if expired == nil || !z.DwellPending() {
		t.Fatal("missing timed commit")
	}
	for _, mode := range []struct{ label, id string }{
		{loc.ZoomManual, ZoomManual}, {loc.ZoomStrip, ZoomStrip}, {loc.ZoomTimed, ZoomTimed},
	} {
		tester.Frame()
		if err := tester.Click(mode.label); err != nil {
			t.Fatal(err)
		}
		tester.Frame()
		if z.CommitMode() != mode.id || z.DwellPending() != (mode.id == ZoomTimed) {
			t.Fatalf("new mode %q, timer=%v", z.CommitMode(), z.DwellPending())
		}
		if mode.id != ZoomTimed {
			expired()
			z.CheckDwellCommit(t0.Add(time.Hour))
			if z.PendingCount() != 1 || z.CommitCount() != 0 {
				t.Fatal("stale timer committed pending ink")
			}
		}
	}
	if len(z.CheckDwellCommit(time.Now().Add(time.Minute))) != 1 {
		t.Fatal("switching back to timed should rearm pending ink")
	}
}

func TestZoomStripNeverSplitsHeldInput(t *testing.T) {
	z := NewZoomBox(ZoomBoxConfig{InputConfig: ink.DefaultInputConfig()})
	z.SetOpen(true)
	z.SetCommitMode(ZoomStrip)
	t0 := time.Unix(1200, 0)
	z.HandlePointerAt(ui.PointerPress, 100, 100, 0, t0)
	z.HandlePointerAt(ui.PointerMove, 510, 120, 0, t0.Add(400*time.Millisecond))
	z.HandlePointerAt(ui.PointerMove, 20, 120, 0, t0.Add(500*time.Millisecond))
	if z.CommitCount() != 0 || !z.IsDrawing() {
		t.Fatal("crossing a guide split an active press")
	}
	z.HandlePointerAt(ui.PointerRelease, 490, 120, 0, t0.Add(time.Second))
	z.HandlePointerAt(ui.PointerMove, 20, 35, 0, t0.Add(2*time.Second))
	z.HandleKeyDownAt("Space", t0.Add(3*time.Second))
	if z.CommitCount() != 1 || !z.IsDrawing() {
		t.Fatal("keyboard return lost")
	}
	z.HandleKeyUpAt("Space", t0.Add(4*time.Second))
	if z.PendingCount() != 1 {
		t.Fatal("second stroke lost")
	}
}
