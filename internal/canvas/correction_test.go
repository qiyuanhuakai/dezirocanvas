package canvas

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
)

func TestRightClickPreviewsBeforeEditing(t *testing.T) {
	c := NewController(Config{Mode: ink.ToolPen, ContinuousMode: true})
	tester := ui.NewTester(func() { c.Mount(ui.Current()) }, 500, 300)
	defer tester.Close()
	now := threeBars(c.HandlePointerAt, 1, true).Add(time.Second)
	doc := c.Document()
	send := func(kind ui.PointerEventKind, x, y float64) {
		c.HandlePointerAt(kind, x, y, 1, now)
		now = now.Add(8 * time.Millisecond)
		tester.Frame()
	}
	send(ui.PointerMove, 50, 18)
	send(ui.PointerPress, 50, 18)
	send(ui.PointerMove, 51, 18)
	if doc.HitTest(50, 18, .5) != nil || !c.correction.down || c.IsDrawing() {
		t.Fatal("right press changed the canvas")
	}
	send(ui.PointerRelease, 51, 19)
	if doc.HitTest(50, 18, .5) == nil || doc.Count() != 1 || c.correction.hover {
		t.Fatal("missed a right click with slight movement")
	}
	if !c.RestoreLastTransfers() || doc.HitTest(50, 34, .5) == nil || c.RestoreLastTransfers() || !c.Undo() || doc.HitTest(50, 34, .5) != nil {
		t.Fatal("restore/undo disrupted the previous edit")
	}
	send(ui.PointerPress, 50, 34)
	send(ui.PointerCancel, 50, 34)
	send(ui.PointerRelease, 50, 34)
	if doc.HitTest(50, 34, .5) != nil || c.correction.down {
		t.Fatal("canceled edit applied")
	}
	c.SetContinuousMode(false)
	send(ui.PointerPress, 50, 34)
	send(ui.PointerRelease, 50, 34)
	if doc.HitTest(50, 34, .5) != nil || c.correction.hover {
		t.Fatal("secondary pointer should be inert outside continuous mode")
	}
}

func TestManualReturnOnBothSurfaces(t *testing.T) {
	for _, scale := range []float64{1, 2.5, 4} {
		c := NewController(Config{Mode: ink.ToolPen, ContinuousMode: true, ZoomScale: scale, ZoomDwellDuration: time.Second})
		c.SetManualTransfers(true)
		z := c.ZoomBox()
		input := c.HandlePointerAt
		strokes := c.Document().Strokes
		if scale != 1 {
			c.SetZoomBoxOpen(true)
			z.SetCommitMode(ZoomTimed)
			input = z.HandlePointerAt
			strokes = func() []*ink.Stroke { return z.pendingStrokes }
		}
		now := threeBars(input, scale, true).Add(10 * time.Millisecond)
		send := func(kind ui.PointerEventKind, x, y float64) { input(kind, scale*x, scale*y, 1, now) }
		filled := func() bool {
			t.Helper()
			ss := strokes()
			if len(ss) != 1 || !ss[0].Style.ManualTransfers {
				t.Fatalf("%vx: manual press not retained", scale)
			}
			return ss[0].HitTest(50, 18, .5)
		}
		if !filled() {
			t.Fatal("manual mode cut a return")
		}
		send(ui.PointerPress, 80, 10)
		send(ui.PointerMove, 20, 26)
		now = now.Add(5 * time.Second)
		if len(z.CheckDwellCommit(now)) != 0 || !filled() {
			t.Fatal("dwell ran or edit applied mid-drag")
		}
		send(ui.PointerRelease, 20, 26)
		if filled() || !c.RestoreLastTransfers() || !filled() || !c.Undo() || filled() || !c.Redo() || !filled() {
			t.Fatalf("%vx: cut, restore, undo or redo failed", scale)
		}
		send(ui.PointerPress, 50, 18)
		send(ui.PointerRelease, 50, 18)
		if filled() {
			t.Fatal("click to cut failed")
		}
		if scale != 1 {
			if len(z.CheckDwellCommit(now.Add(999*time.Millisecond))) > 0 || len(z.CheckDwellCommit(now.Add(2*time.Second))) != 1 || c.Document().Count() != 1 {
				t.Fatal("timer should resume for a full delay after editing")
			}
			if !c.RestoreLastTransfers() {
				t.Fatal("cannot restore after placing zoom batch")
			}
		}
	}
}

func TestPadCorrectionCancellationRestartsTimer(t *testing.T) {
	for _, cancel := range []string{"cancel", "mode", "focus"} {
		c := NewController(Config{Mode: ink.ToolPen, ContinuousMode: true, ZoomScale: 2.5, ZoomDwellDuration: time.Second})
		c.SetZoomBoxOpen(true)
		z := c.ZoomBox()
		z.SetCommitMode(ZoomTimed)
		now := threeBars(z.HandlePointerAt, 2.5, true).Add(30 * time.Millisecond)
		z.HandlePointerAt(ui.PointerPress, 125, 45, 1, now)
		if z.dwellPending || !z.correction.down {
			t.Fatal("dwell should pause")
		}
		switch cancel {
		case "cancel":
			z.HandlePointerAt(ui.PointerCancel, 125, 45, 1, now)
		case "mode":
			c.SetContinuousMode(false)
		case "focus":
			z.HandleFocusLost(now)
		}
		if z.correction.down || !z.dwellPending || z.pendingStrokes[0].Transfers[0].Restored {
			t.Fatalf("%s lost timer or modified ink", cancel)
		}
		z.CloseAndClear()
	}
}
