package ink

import (
	"math"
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

func TestInputControllerNibPersistenceAndModeSwitchLatchClearing(t *testing.T) {
	ic := NewInputController(DefaultInputConfig())
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	// 1. Pointer moves while in PassThrough, then entering ToolPen must immediately
	// expose NibPosition at the exact cursor location (never stale 0,0).
	ic.OnPointerMove(320, 240, t0)
	ic.SetMode(ToolPen, t0.Add(10*time.Millisecond))
	nib, ok := ic.NibPosition()
	if !ok || nib.X != 320 || nib.Y != 240 {
		t.Fatalf("NibPosition after PassThrough->Pen = (%+v, %v), want (320,240, true)", nib, ok)
	}

	// 2. Nib must persist across draw -> pen-up -> OnFocusLost -> Cancel.
	ic.OnMouseDown(t0.Add(20 * time.Millisecond))
	ic.OnPointerMove(360, 260, t0.Add(30*time.Millisecond))
	ic.OnMouseUp(t0.Add(40 * time.Millisecond))
	if _, ok := ic.NibPosition(); !ok {
		t.Fatalf("NibPosition disappeared after pen-up")
	}

	ic.OnFocusLost(t0.Add(50 * time.Millisecond))
	if _, ok := ic.NibPosition(); !ok {
		t.Fatalf("NibPosition disappeared after OnFocusLost")
	}

	ic.Cancel()
	if _, ok := ic.NibPosition(); !ok {
		t.Fatalf("NibPosition disappeared after Cancel")
	}

	// 3. Switching modes while mouse/key is held (e.g. clicking toolbar mid-drag or
	// hitting a tool hotkey while holding Space) must finish the active stroke AND
	// clear input latches so the very next stroke is never swallowed.
	ic.OnPointerMove(400, 300, t0.Add(60*time.Millisecond))
	if res := ic.OnMouseDown(t0.Add(70 * time.Millisecond)); res.Action != ActionStrokeStart {
		t.Fatalf("expected ActionStrokeStart, got %+v", res)
	}
	ic.OnPointerMove(440, 310, t0.Add(80*time.Millisecond))

	switchRes := ic.SetMode(ToolHighlighter, t0.Add(90*time.Millisecond))
	if switchRes.Action != ActionStrokeEnd {
		t.Fatalf("expected SetMode mid-stroke to emit ActionStrokeEnd, got %+v", switchRes)
	}
	if ic.IsPenDown() || ic.IsDrawing() {
		t.Fatalf("SetMode must clear pen latches: penDown=%v drawing=%v", ic.IsPenDown(), ic.IsDrawing())
	}

	// Immediately start a new stroke in ToolHighlighter via mouse OR Space.
	nextRes := ic.OnMouseDown(t0.Add(100 * time.Millisecond))
	if nextRes.Action != ActionStrokeStart || !ic.IsDrawing() {
		t.Fatalf("next stroke after SetMode was swallowed: res=%+v drawing=%v", nextRes, ic.IsDrawing())
	}
	endRes := ic.OnMouseUp(t0.Add(120 * time.Millisecond))
	if endRes.Action != ActionStrokeEnd {
		t.Fatalf("expected ActionStrokeEnd on mouse up, got %+v", endRes)
	}

	// 4. NaN/Inf pointer moves must be ignored without corrupting nib position.
	beforeNib, _ := ic.NibPosition()
	if res := ic.OnPointerMove(math.NaN(), math.Inf(1), t0.Add(130*time.Millisecond)); res.Action != ActionNone {
		t.Fatalf("NaN pointer move should return ActionNone, got %+v", res)
	}
	afterNib, ok := ic.NibPosition()
	if !ok || afterNib != beforeNib {
		t.Fatalf("NaN pointer move corrupted nib: before=%+v after=%+v ok=%v", beforeNib, afterNib, ok)
	}
}

func TestInputControllerEngageBeforeFirstMoveSeedsDwellAnchor(t *testing.T) {
	ic := NewInputController(DefaultInputConfig())
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	ic.SetMode(ToolPen, t0)
	// Press Space before any OnPointerMove has occurred.
	startRes, handled := ic.OnKeyDown("Space", t0)
	if !handled || startRes.Action != ActionStrokeStart {
		t.Fatalf("expected ActionStrokeStart even before first cursor move, got handled=%v res=%+v", handled, startRes)
	}
	// First pointer move arrives 200ms later near origin (1, 1).
	moveRes := ic.OnPointerMove(1, 1, t0.Add(200*time.Millisecond))
	if moveRes.Action != ActionStrokeUpdate {
		t.Fatalf("expected ActionStrokeUpdate on first move, got %+v", moveRes)
	}
	// Dwell duration right after first point should be 0ms (not stale 200ms from engage!).
	if d := ic.DwellDuration(t0.Add(200 * time.Millisecond)); d != 0 {
		t.Fatalf("expected dwell seeded to 0 on first move, got %v", d)
	}
}

func TestInputControllerSniperSlowdownHoldToDraw(t *testing.T) {
	if got := ClampPrecisionScale(0.1); got != MinPrecisionScale {
		t.Fatalf("ClampPrecisionScale(0.1) = %v, want %v", got, MinPrecisionScale)
	}
	if got := ClampPrecisionScale(2.0); got != MaxPrecisionScale {
		t.Fatalf("ClampPrecisionScale(2.0) = %v, want %v", got, MaxPrecisionScale)
	}

	cfg := DefaultInputConfig()
	cfg.Smoothing = 0.0 // minimal spring lag so virtual delta scaling is exact
	cfg.PrecisionScale = 0.50
	ic := NewInputController(cfg)
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	ic.SetMode(ToolPen, t0)
	ic.OnPointerMove(100, 100, t0)

	// 1. Hold Space (keyboard Hold-to-Draw) -> Sniper Slowdown active (0.5x).
	if res, handled := ic.OnKeyDown("Space", t0.Add(10*time.Millisecond)); !handled || res.Action != ActionStrokeStart {
		t.Fatalf("expected Space down to start stroke")
	}
	if !ic.IsSniperActive() {
		t.Fatalf("expected IsSniperActive() == true during keyboard Hold-to-Draw")
	}

	// Move raw pointer 100px right (100 -> 200) over 20 frames -> stroke should travel ~50px (100 -> ~150).
	for i := 1; i <= 20; i++ {
		ic.OnPointerMove(100+float64(i)*5.0, 100, t0.Add(time.Duration(10+i*12)*time.Millisecond))
	}
	// Settle spring at final position.
	for i := 1; i <= 10; i++ {
		ic.OnPointerMove(200, 100, t0.Add(time.Duration(260+i*12)*time.Millisecond))
	}

	endRes, _ := ic.OnKeyUp("Space", t0.Add(400*time.Millisecond))
	if endRes.Action != ActionStrokeEnd || ic.IsSniperActive() {
		t.Fatalf("expected ActionStrokeEnd and sniper disengaged on Space up")
	}
	lastPt := endRes.Points[len(endRes.Points)-1]
	if math.Abs(lastPt.X-150.0) > 2.5 || math.Abs(lastPt.Y-100.0) > 1.0 {
		t.Fatalf("0.5x sniper stroke should end near (150, 100) after 100px raw move, got (%.2f, %.2f)", lastPt.X, lastPt.Y)
	}

	// 2. After pen-up, NibPosition MUST stay pinned at the exact pen-up virtual nib
	// position (~150, 100) with ZERO jump back to rawCursor (200, 100), and emit
	// NeedCursorWarp + WarpPos so the host OS can warp seamlessly.
	nib, ok := ic.NibPosition()
	if !ok || math.Abs(nib.X-lastPt.X) > 1e-6 || math.Abs(nib.Y-lastPt.Y) > 1e-6 {
		t.Fatalf("after sniper pen-up, NibPosition must stay pinned at lastPt (%.2f, %.2f) with zero jump, got (%+v, %v)", lastPt.X, lastPt.Y, nib, ok)
	}
	if !endRes.NeedCursorWarp {
		t.Fatalf("expected NeedCursorWarp=true when sniper pen-up diverges from rawCursor")
	}
	if endRes.WarpPos.Dist(nib) > 1e-6 {
		t.Fatalf("WarpPos=%+v should match pinned nib=%+v", endRes.WarpPos, nib)
	}

	// Notify InputController that host OS warped cursor to WarpPos -> 1:1 resumes cleanly.
	ic.OnCursorWarped(endRes.WarpPos.X, endRes.WarpPos.Y)
	if off := ic.HoverOffset(); off.Len() != 0 {
		t.Fatalf("expected HoverOffset cleared after OnCursorWarped, got %+v", off)
	}
	rawAfterWarp, _ := ic.RawCursorPosition()
	if rawAfterWarp.Dist(endRes.WarpPos) > 1e-6 {
		t.Fatalf("expected rawCursor=%+v after OnCursorWarped, got %+v", endRes.WarpPos, rawAfterWarp)
	}

	// 3. Mouse-only fallback remains 1:1 (sniper only applies to keyboard Hold-to-Draw).
	startX := endRes.WarpPos.X
	ic.OnMouseDown(t0.Add(420 * time.Millisecond))
	if ic.IsSniperActive() {
		t.Fatalf("mouse-only fallback should not engage keyboard sniper slowdown")
	}
	for i := 1; i <= 20; i++ {
		ic.OnPointerMove(startX+float64(i)*5.0, 100, t0.Add(time.Duration(420+i*12)*time.Millisecond))
	}
	for i := 1; i <= 10; i++ {
		ic.OnPointerMove(startX+100.0, 100, t0.Add(time.Duration(670+i*12)*time.Millisecond))
	}
	mouseEnd := ic.OnMouseUp(t0.Add(820 * time.Millisecond))
	if mouseEnd.NeedCursorWarp {
		t.Fatalf("mouse-only 1:1 stroke should not request NeedCursorWarp")
	}
	mouseLast := mouseEnd.Points[len(mouseEnd.Points)-1]
	if math.Abs(mouseLast.X-(startX+100.0)) > 2.5 {
		t.Fatalf("mouse-only fallback should remain 1:1 (end near %.2f), got %.2f", startX+100.0, mouseLast.X)
	}
}

func TestInputControllerSniperZeroJumpWithExplicitAndImplicitWarp(t *testing.T) {
	cfg := DefaultInputConfig()
	cfg.Smoothing = 0.5
	cfg.PrecisionScale = 0.50
	ic := NewInputController(cfg)
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	ic.SetMode(ToolPen, t0)
	ic.OnPointerMove(200, 150, t0)

	// 1. Explicit warp path: Hold Space, drag 160px raw -> release Space.
	ic.OnKeyDown("Space", t0.Add(10*time.Millisecond))
	for i := 1; i <= 16; i++ {
		ic.OnPointerMove(200+float64(i)*10.0, 150+float64(i)*2.0, t0.Add(time.Duration(10+i*12)*time.Millisecond))
	}
	nibBeforeUp, _ := ic.NibPosition()

	endRes, handled := ic.OnKeyUp("Space", t0.Add(220*time.Millisecond))
	if !handled || endRes.Action != ActionStrokeEnd {
		t.Fatalf("expected ActionStrokeEnd, got handled=%v res=%+v", handled, endRes)
	}
	nibAfterUp, _ := ic.NibPosition()
	if jump := nibBeforeUp.Dist(nibAfterUp); jump > 1e-6 {
		t.Fatalf("ZERO jump required on Space key-up: before=%+v after=%+v jump=%.4f", nibBeforeUp, nibAfterUp, jump)
	}
	if !endRes.NeedCursorWarp || endRes.WarpPos.Dist(nibAfterUp) > 1e-6 {
		t.Fatalf("expected NeedCursorWarp=true at %+v, got need=%v pos=%+v", nibAfterUp, endRes.NeedCursorWarp, endRes.WarpPos)
	}

	// Host warps OS cursor and notifies OnCursorWarped.
	ic.OnCursorWarped(endRes.WarpPos.X, endRes.WarpPos.Y)
	nibPostWarp, _ := ic.NibPosition()
	if nibPostWarp.Dist(nibAfterUp) > 1e-6 {
		t.Fatalf("OnCursorWarped shifted nib: want %+v got %+v", nibAfterUp, nibPostWarp)
	}
	// Synthetic WM_MOUSEMOVE arriving with sub-pixel DPI rounding (0.4 DIP) must NOT jump or re-trigger warp.
	synRes := ic.OnPointerMove(endRes.WarpPos.X+0.4, endRes.WarpPos.Y, t0.Add(225*time.Millisecond))
	if synRes.NeedCursorWarp {
		t.Fatalf("synthetic warped OnPointerMove must never re-trigger NeedCursorWarp")
	}
	nibAfterSyn, _ := ic.NibPosition()
	if nibAfterSyn.Dist(nibAfterUp) > 0.5 {
		t.Fatalf("synthetic warped move caused unexpected jump: before=%+v after=%+v", nibAfterUp, nibAfterSyn)
	}

	// 2. Implicit warp path: host warps OS cursor without calling OnCursorWarped first.
	ic.OnKeyDown("Space", t0.Add(250*time.Millisecond))
	startRaw, _ := ic.RawCursorPosition()
	for i := 1; i <= 12; i++ {
		ic.OnPointerMove(startRaw.X+float64(i)*10.0, startRaw.Y, t0.Add(time.Duration(250+i*12)*time.Millisecond))
	}
	endRes2, _ := ic.OnKeyUp("Space", t0.Add(420*time.Millisecond))
	if !endRes2.NeedCursorWarp {
		t.Fatalf("expected NeedCursorWarp=true on second sniper stroke")
	}
	// Warped OS pointer event arrives directly at WarpPos without OnCursorWarped.
	warpMove := ic.OnPointerMove(endRes2.WarpPos.X, endRes2.WarpPos.Y, t0.Add(424*time.Millisecond))
	if warpMove.Action != ActionCursorMove {
		t.Fatalf("expected ActionCursorMove, got %v", warpMove.Action)
	}
	if off := ic.HoverOffset(); off.Len() != 0 {
		t.Fatalf("expected implicit OS warp move to zero HoverOffset, got %+v", off)
	}
	nibImplicit, _ := ic.NibPosition()
	if nibImplicit.Dist(endRes2.WarpPos) > 1e-6 {
		t.Fatalf("implicit warp should keep nib seamlessly at %+v, got %+v", endRes2.WarpPos, nibImplicit)
	}
}

func TestInputControllerSniperZeroJumpWithoutWarpSmoothBleedOff(t *testing.T) {
	cfg := DefaultInputConfig()
	cfg.Smoothing = 0.0
	cfg.PrecisionScale = 0.50
	ic := NewInputController(cfg)
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	ic.SetMode(ToolPen, t0)
	ic.OnPointerMove(100, 100, t0)

	// Draw 100px raw (100 -> 200) -> nib settles at ~150.
	ic.OnKeyDown("Space", t0.Add(10*time.Millisecond))
	for i := 1; i <= 20; i++ {
		ic.OnPointerMove(100+float64(i)*5.0, 100, t0.Add(time.Duration(10+i*12)*time.Millisecond))
	}
	for i := 1; i <= 10; i++ {
		ic.OnPointerMove(200, 100, t0.Add(time.Duration(260+i*12)*time.Millisecond))
	}
	nibBeforeUp, _ := ic.NibPosition()
	endRes, _ := ic.OnKeyUp("Space", t0.Add(400*time.Millisecond))
	if !endRes.NeedCursorWarp {
		t.Fatalf("expected NeedCursorWarp=true")
	}

	// Host does NOT call OnCursorWarped -> nib MUST stay pinned at nibBeforeUp!
	nibAfterUp, _ := ic.NibPosition()
	if nibAfterUp.Dist(nibBeforeUp) > 1e-6 {
		t.Fatalf("non-warp key-up jumped nib: before=%+v after=%+v", nibBeforeUp, nibAfterUp)
	}
	if off := ic.HoverOffset(); math.Abs(off.X-(-50.0)) > 2.5 {
		t.Fatalf("expected hoverOffset.X near -50, got %+v", off)
	}

	// Immediately starting a 2nd stroke before moving MUST start at the visual nib (~150), NOT rawCursor (200)!
	start2, _ := ic.OnKeyDown("Space", t0.Add(420*time.Millisecond))
	if start2.Action != ActionStrokeStart {
		t.Fatalf("expected ActionStrokeStart for 2nd stroke, got %+v", start2)
	}
	if start2.Point.Vec2().Dist(nibAfterUp) > 1e-6 {
		t.Fatalf("2nd stroke without warp jumped from nib %+v to %+v", nibAfterUp, start2.Point.Vec2())
	}
	ic.OnKeyUp("Space", t0.Add(440*time.Millisecond))

	// Move raw pointer LEFT (away from rawCursor, opposite to hoverOffset decay direction) in 5px steps:
	// nib must NEVER move backwards (must always move left, dx < 0) and must never jump!
	prevNib, _ := ic.NibPosition()
	curRawX := 200.0
	for i := 1; i <= 10; i++ {
		curRawX -= 5.0
		ic.OnPointerMove(curRawX, 100, t0.Add(time.Duration(450+i*16)*time.Millisecond))
		curNib, _ := ic.NibPosition()
		if curNib.X >= prevNib.X {
			t.Fatalf("step %d: moving left caused nib to reverse/stall (prev=%.2f cur=%.2f)", i, prevNib.X, curNib.X)
		}
		if math.Abs(curNib.X-prevNib.X) > 7.5 {
			t.Fatalf("step %d: unexpected jump while moving left (prev=%.2f cur=%.2f)", i, prevNib.X, curNib.X)
		}
		prevNib = curNib
	}

	// Continue moving right smoothly for ~450px total travel -> hoverOffset must bleed off cleanly to 0!
	for i := 1; i <= 90; i++ {
		curRawX += 5.0
		ic.OnPointerMove(curRawX, 100, t0.Add(time.Duration(650+i*16)*time.Millisecond))
		curNib, _ := ic.NibPosition()
		// Max effective delta per 5px raw step is <= 5*(1+0.35)=6.75px plus ~1-2px spring catch-up on turn.
		if curNib.Dist(prevNib) > 9.0 {
			t.Fatalf("bleed-off move %d jumped: prev=%+v cur=%+v", i, prevNib, curNib)
		}
		prevNib = curNib
	}
	if off := ic.HoverOffset(); off.Len() > 0.5 {
		t.Fatalf("expected hoverOffset to converge cleanly near 0 after ~450px travel, got %+v", off)
	}
}

func TestInputControllerSniperModeSwitchFocusLostAndSmallMoveThreshold(t *testing.T) {
	cfg := DefaultInputConfig()
	cfg.Smoothing = 0.0
	cfg.PrecisionScale = 0.50
	ic := NewInputController(cfg)
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	ic.SetMode(ToolPen, t0)
	ic.OnPointerMove(100, 100, t0)

	// 1. Tiny stroke with 0 movement -> divergence <= 0.5 -> NeedCursorWarp must be false.
	ic.OnKeyDown("Space", t0.Add(10*time.Millisecond))
	tinyEnd, _ := ic.OnKeyUp("Space", t0.Add(30*time.Millisecond))
	if tinyEnd.NeedCursorWarp {
		t.Fatalf("zero-movement sniper stroke should not request cursor warp")
	}

	// 2. Switching drawing tool mid-sniper-stroke emits NeedCursorWarp and keeps nib pinned.
	ic.OnKeyDown("Space", t0.Add(40*time.Millisecond))
	ic.OnPointerMove(180, 100, t0.Add(60*time.Millisecond))
	nibMid, _ := ic.NibPosition()
	modeRes := ic.SetMode(ToolHighlighter, t0.Add(80*time.Millisecond))
	if modeRes.Action != ActionStrokeEnd || !modeRes.NeedCursorWarp {
		t.Fatalf("SetMode mid-sniper-stroke should finish stroke and request warp, got %+v", modeRes)
	}
	nibPostMode, _ := ic.NibPosition()
	if nibPostMode.Dist(nibMid) > 1e-6 {
		t.Fatalf("SetMode(Highlighter) jumped nib from %+v to %+v", nibMid, nibPostMode)
	}
	ic.OnCursorWarped(modeRes.WarpPos.X, modeRes.WarpPos.Y)

	// 3. OnFocusLost mid-sniper-stroke emits NeedCursorWarp and keeps nib pinned.
	ic.OnKeyDown("Space", t0.Add(100*time.Millisecond))
	ic.OnPointerMove(260, 100, t0.Add(120*time.Millisecond))
	nibBeforeBlur, _ := ic.NibPosition()
	blurRes := ic.OnFocusLost(t0.Add(140 * time.Millisecond))
	if blurRes.Action != ActionStrokeEnd || !blurRes.NeedCursorWarp {
		t.Fatalf("OnFocusLost mid-sniper-stroke should finish stroke and request warp, got %+v", blurRes)
	}
	nibAfterBlur, _ := ic.NibPosition()
	if nibAfterBlur.Dist(nibBeforeBlur) > 1e-6 {
		t.Fatalf("OnFocusLost jumped nib from %+v to %+v", nibBeforeBlur, nibAfterBlur)
	}
}
