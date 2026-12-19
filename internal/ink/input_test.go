package ink

import (
	"testing"
	"time"
)

func TestInputControllerPassThroughAndHoldToDrawSpace(t *testing.T) {
	ic := NewInputController(DefaultInputConfig())
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	// Default mode is PassThrough -> events must be ignored.
	if ic.Mode() != ToolPassThrough {
		t.Fatalf("expected initial mode ToolPassThrough")
	}
	if res := ic.OnPointerMove(50, 50, t0); res.Action != ActionNone {
		t.Fatalf("PassThrough should ignore pointer move, got %v", res.Action)
	}
	if res, handled := ic.OnKeyDown("Space", t0); handled || res.Action != ActionNone {
		t.Fatalf("PassThrough should ignore key down")
	}

	// Switch to Pen mode.
	ic.SetMode(ToolPen, t0)
	res := ic.OnPointerMove(100, 100, t0.Add(10*time.Millisecond))
	if res.Action != ActionCursorMove {
		t.Fatalf("hover move should emit ActionCursorMove, got %v", res.Action)
	}
	if nib, ok := ic.NibPosition(); !ok || nib.X != 100 || nib.Y != 100 {
		t.Fatalf("unexpected nib position: %+v ok=%v", nib, ok)
	}

	// Hold Space -> StrokeStart.
	res, handled := ic.OnKeyDown("space", t0.Add(20*time.Millisecond))
	if !handled || res.Action != ActionStrokeStart || !ic.IsDrawing() {
		t.Fatalf("Space down should start stroke: handled=%v res=%+v", handled, res)
	}

	// OS key auto-repeat while held must be ignored cleanly.
	res, handled = ic.OnKeyDown(" ", t0.Add(30*time.Millisecond))
	if !handled || res.Action != ActionNone || !ic.IsDrawing() {
		t.Fatalf("key auto-repeat should be no-op: handled=%v res=%+v", handled, res)
	}

	// Pointer moves extend the stroke.
	res = ic.OnPointerMove(130, 105, t0.Add(40*time.Millisecond))
	if res.Action != ActionStrokeUpdate {
		t.Fatalf("expected ActionStrokeUpdate, got %v", res.Action)
	}
	res = ic.OnPointerMove(160, 110, t0.Add(50*time.Millisecond))
	if res.Action != ActionStrokeUpdate {
		t.Fatalf("expected ActionStrokeUpdate, got %v", res.Action)
	}

	// Release Space -> StrokeEnd with collected points.
	res, handled = ic.OnKeyUp("KeySpace", t0.Add(60*time.Millisecond))
	if !handled || res.Action != ActionStrokeEnd || ic.IsDrawing() {
		t.Fatalf("Space up should end stroke: handled=%v res=%+v", handled, res)
	}
	if len(res.Points) < 3 {
		t.Fatalf("expected >= 3 points in completed stroke, got %d", len(res.Points))
	}
}

func TestInputControllerConfigurableTriggerKeyZ(t *testing.T) {
	cfg := DefaultInputConfig()
	cfg.TriggerKey = HoldKeyZ
	ic := NewInputController(cfg)
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	ic.SetMode(ToolPen, t0)
	ic.OnPointerMove(10, 10, t0)

	// Space should NOT trigger when configured to Z.
	if _, handled := ic.OnKeyDown("Space", t0.Add(10*time.Millisecond)); handled {
		t.Fatalf("Space should not be handled when TriggerKey is Z")
	}

	// Z triggers pen-down.
	res, handled := ic.OnKeyDown("z", t0.Add(20*time.Millisecond))
	if !handled || res.Action != ActionStrokeStart {
		t.Fatalf("Z should start stroke: handled=%v res=%+v", handled, res)
	}
	res, handled = ic.OnKeyUp("Z", t0.Add(40*time.Millisecond))
	if !handled || res.Action != ActionStrokeEnd {
		t.Fatalf("Z release should end stroke: handled=%v res=%+v", handled, res)
	}
}

func TestInputControllerConcurrentKeyAndMouseNoPrematurePenUp(t *testing.T) {
	ic := NewInputController(DefaultInputConfig())
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	ic.SetMode(ToolPen, t0)
	ic.OnPointerMove(50, 50, t0)

	// Scenario 1: Hold Space -> click & release Mouse -> still drawing -> release Space ends stroke.
	res, _ := ic.OnKeyDown("Space", t0.Add(10*time.Millisecond))
	if res.Action != ActionStrokeStart {
		t.Fatalf("expected start on Space down")
	}
	if res := ic.OnMouseDown(t0.Add(20 * time.Millisecond)); res.Action != ActionNone {
		t.Fatalf("mouse down while Space held should not restart stroke, got %v", res.Action)
	}
	ic.OnPointerMove(80, 50, t0.Add(30*time.Millisecond))
	if res := ic.OnMouseUp(t0.Add(40 * time.Millisecond)); res.Action != ActionNone || !ic.IsDrawing() {
		t.Fatalf("mouse up while Space still held MUST NOT cause premature pen-up: res=%+v drawing=%v", res, ic.IsDrawing())
	}
	ic.OnPointerMove(110, 50, t0.Add(50*time.Millisecond))
	res, _ = ic.OnKeyUp("Space", t0.Add(60*time.Millisecond))
	if res.Action != ActionStrokeEnd || ic.IsDrawing() {
		t.Fatalf("releasing Space when mouse already up should end stroke: res=%+v", res)
	}

	// Scenario 2: Hold Mouse -> press & release Space -> still drawing -> release Mouse ends stroke.
	if res := ic.OnMouseDown(t0.Add(100 * time.Millisecond)); res.Action != ActionStrokeStart {
		t.Fatalf("expected start on mouse down fallback")
	}
	if res, handled := ic.OnKeyDown("Space", t0.Add(110*time.Millisecond)); !handled || res.Action != ActionNone {
		t.Fatalf("Space down while mouse held should continue seamlessly")
	}
	if res, handled := ic.OnKeyUp("Space", t0.Add(120*time.Millisecond)); !handled || res.Action != ActionNone || !ic.IsDrawing() {
		t.Fatalf("Space up while mouse still held MUST NOT cause premature pen-up")
	}
	if res := ic.OnMouseUp(t0.Add(130 * time.Millisecond)); res.Action != ActionStrokeEnd || ic.IsDrawing() {
		t.Fatalf("releasing mouse when Space already up should end stroke")
	}
}

func TestInputControllerModeTransitionsEraserAndDwell(t *testing.T) {
	ic := NewInputController(DefaultInputConfig())
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	ic.SetMode(ToolPen, t0)
	ic.OnPointerMove(50, 50, t0)
	ic.OnKeyDown("Space", t0.Add(10*time.Millisecond))
	ic.OnPointerMove(120, 50, t0.Add(20*time.Millisecond))

	// Dwell tracking: after 350ms without moving beyond DwellRadius -> DwellDuration >= 300ms.
	if d := ic.DwellDuration(t0.Add(370 * time.Millisecond)); d < 300*time.Millisecond {
		t.Fatalf("expected dwell >= 300ms, got %v", d)
	}
	// Moving far resets dwell timer.
	ic.OnPointerMove(180, 50, t0.Add(380*time.Millisecond))
	if d := ic.DwellDuration(t0.Add(400 * time.Millisecond)); d != 20*time.Millisecond {
		t.Fatalf("expected dwell reset to 20ms after move, got %v", d)
	}

	// Switching to PassThrough mid-stroke must cleanly finish stroke and release latch.
	endRes := ic.SetMode(ToolPassThrough, t0.Add(410*time.Millisecond))
	if endRes.Action != ActionStrokeEnd || ic.IsDrawing() || ic.IsPenDown() {
		t.Fatalf("SetMode(PassThrough) should finalize stroke and clear latches: res=%+v", endRes)
	}

	// Switch to Eraser mode -> mouse press & drag produce ActionErase.
	ic.SetMode(ToolEraser, t0.Add(420*time.Millisecond))
	ic.OnPointerMove(100, 100, t0.Add(430*time.Millisecond))
	if res := ic.OnMouseDown(t0.Add(440 * time.Millisecond)); res.Action != ActionErase || !ic.IsErasing() {
		t.Fatalf("expected ActionErase on mouse down in Eraser mode, got %+v", res)
	}
	if res := ic.OnPointerMove(110, 105, t0.Add(450*time.Millisecond)); res.Action != ActionErase {
		t.Fatalf("expected ActionErase while dragging eraser, got %+v", res)
	}
	ic.OnMouseUp(t0.Add(460 * time.Millisecond))
	if ic.IsErasing() {
		t.Fatalf("expected IsErasing=false after mouse up")
	}

	// OnFocusLost safely finishes an active stroke without stuck keys.
	ic.SetMode(ToolLaser, t0.Add(470*time.Millisecond))
	ic.OnPointerMove(20, 20, t0.Add(480*time.Millisecond))
	ic.OnKeyDown("Space", t0.Add(490*time.Millisecond))
	lostRes := ic.OnFocusLost(t0.Add(520 * time.Millisecond))
	if lostRes.Action != ActionStrokeEnd || ic.IsPenDown() || ic.IsDrawing() {
		t.Fatalf("OnFocusLost should finish stroke and release keys: %+v", lostRes)
	}
}
