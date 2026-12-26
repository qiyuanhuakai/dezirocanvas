package canvas

import (
	"reflect"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
)

func TestPendingHistoryIsolatedAndReversible(t *testing.T) {
	var undo, redo bool
	c := NewController(Config{Mode: ink.ToolPen, ContinuousMode: true, ZoomScale: 2.5, OnHistoryChanged: func(u, r bool) { undo, redo = u, r }})
	at := threeBars(c.HandlePointerAt, 1, true)
	c.SetZoomBoxOpen(true)
	z := c.ZoomBox()
	z.SetCommitMode(ZoomManual)
	threeBars(z.HandlePointerAt, 2.5, true)
	if !undo || redo || !z.ToggleTransferAt(125, 45) {
		t.Fatal("pending batch or correction missing")
	}
	restored := func() bool { return z.PreviewCanvasStrokes()[0].Transfers[0].Restored }
	if !restored() || !c.Undo() || restored() || !undo || !redo {
		t.Fatal("could not undo only the edit")
	}
	if !c.Undo() || z.PendingCount() != 0 || undo || !redo || c.Undo() || c.Document().Count() != 1 {
		t.Fatal("local undo affected earlier committed ink")
	}
	if !c.Redo() || restored() || !c.Redo() || !restored() || !undo || redo {
		t.Fatal("redo lost the gesture or gap edit")
	}
	if !c.Undo() {
		t.Fatal("undo edit")
	}
	z.HandlePointerAt(ui.PointerPress, 80, 80, 0, at)
	z.HandlePointerAt(ui.PointerRelease, 200, 90, 0, at.Add(time.Second))
	if c.Redo() || redo || z.PendingCount() != 2 {
		t.Fatal("new stroke must discard stale pad redo")
	}
	z.Commit(at.Add(2 * time.Second))
	if z.PendingCount() != 0 || c.Document().Count() != 3 || !c.Undo() || c.Document().Count() != 1 ||
		!c.Redo() || c.Document().Count() != 3 {
		t.Fatal("committed batch did not become one document edit")
	}
}

func TestPendingUndoCancelsDwellAndRearmsOnRedo(t *testing.T) {
	c := NewController(Config{Mode: ink.ToolPen, ZoomDwellDuration: time.Second})
	c.SetZoomBoxOpen(true)
	z := c.ZoomBox()
	now := time.Unix(12, 0)
	z.nowFunc = func() time.Time { return now }
	z.HandlePointerAt(ui.PointerPress, 40, 80, 0, now)
	now = now.Add(200 * time.Millisecond)
	z.HandlePointerAt(ui.PointerRelease, 90, 110, 0, now)
	if !z.DwellPending() || !c.Undo() || z.DwellPending() || len(z.CheckDwellCommit(now.Add(time.Hour))) > 0 {
		t.Fatal("undone stroke committed by stale timer")
	}
	now = now.Add(time.Minute)
	if !c.Redo() || !z.DwellPending() || len(z.CheckDwellCommit(now.Add(500*time.Millisecond))) > 0 ||
		len(z.CheckDwellCommit(now.Add(time.Second))) != 1 {
		t.Fatal("redo should restart the full dwell period")
	}
}

func TestScaleChangeAtRightEdgeDoesNotRelocatePendingInk(t *testing.T) {
	c := NewController(Config{Mode: ink.ToolPen, ZoomScale: 4})
	c.SetZoomBoxOpen(true)
	z := c.ZoomBox()
	z.SetViewportSize(1000, 600)
	z.SetAnchor(990, 570)
	at := threeBars(z.HandlePointerAt, 4, true)
	before := z.PreviewCanvasStrokes()[0]
	orig := z.Anchor()
	z.SetScale(1.5)
	z.SetViewportSize(1000, 600)
	if z.Anchor() != orig || !reflect.DeepEqual(before, z.PreviewCanvasStrokes()[0]) {
		t.Fatal("changing scale moved pending ink at viewport edge")
	}
	committed := z.Commit(at.Add(time.Second))[0]
	before.ID = committed.ID // Assigned only when it first enters the document.
	if !reflect.DeepEqual(before, committed) {
		t.Fatal("commit moved pending ink at viewport edge")
	}
}
