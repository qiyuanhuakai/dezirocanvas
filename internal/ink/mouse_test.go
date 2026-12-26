package ink

import (
	"math"
	"testing"
	"time"
)

type testMouse struct {
	begin, end int
	fail       bool
	queue      []MouseDelta
}

func (s *testMouse) Begin() bool         { s.begin++; return !s.fail }
func (s *testMouse) Drain() []MouseDelta { q := s.queue; s.queue = nil; return q }
func (s *testMouse) End()                { s.end++; s.queue = nil }
func (s *testMouse) move(at time.Time, x, y int32) {
	s.queue = append(s.queue, MouseDelta{DX: x, DY: y, T: at})
}

func newMouseInput() (*InputController, *testMouse, time.Time) {
	start := time.Unix(400, 0)
	m := &testMouse{}
	c := NewInputController(DefaultInputConfig())
	c.SetRelativeMouse(m, 0.25)
	c.SetMode(ToolPen, start)
	c.OnPointerMove(25, 30, start)
	return c, m, start
}

func TestRawCountsAndLegacyEventsAreNotAddedTogether(t *testing.T) {
	c, m, start := newMouseInput()
	tick := func(ms int) time.Time { return start.Add(time.Duration(ms) * time.Millisecond) }
	c.SetViewScale(2.5)
	c.OnMouseDown(start)
	c.OnPointerMove(60, 50, tick(2))
	c.SetRelativeMouse(nil, 2)
	c.SetViewScale(1)
	m.move(tick(3), 1, -1)
	m.move(tick(4), 2, -1)
	if !c.FlushMouse(tick(5)) || c.FlushMouse(tick(6)) {
		t.Fatal("reports should be applied exactly once")
	}
	if p, _ := c.NibPosition(); p != (Vec2{25.75, 29.5}) {
		t.Fatalf("nib not using subpixel counts: %v", p)
	}
	m.move(tick(7), 1, 2)
	if handled, moved := c.SetClutch(true, tick(8)); !handled || !moved {
		t.Fatal("clutch discarded previously queued motion")
	}
	m.move(tick(9), 100, -200)
	if handled, moved := c.SetClutch(false, tick(10)); !handled || moved {
		t.Fatal("mouse moved while clutched")
	}
	m.move(tick(11), -4, 5)
	// Release before another frame. No other OS cursor event need arrive.
	r := c.OnMouseUp(tick(12))
	if r.Point.Vec2() != (Vec2{10, 12.5}) || !r.NeedCursorWarp || r.WarpPos != (Vec2{25, 31.25}) {
		t.Fatalf("last motion lost or counted twice: %+v", r)
	}
	in := r.Input
	if len(in.RawPoints) != 3 || in.RawPoints[1].X != 60 || len(in.MouseDeltas) != 5 || !in.MouseDeltas[3].Clutched ||
		in.MouseGain != 0.25 || in.Gain != 1 || in.Scale != 2.5 || len(in.Targets) != 6 {
		t.Fatalf("wrong trace %+v", in)
	}
	if c.UsingRelativeMouse() || m.begin != 1 || m.end != 1 {
		t.Fatalf("unexpected subscription %+v", m)
	}
	c.OnMouseDown(tick(14))
	if c.UsingRelativeMouse() {
		t.Fatal("new source setting ignored")
	}
	c.Cancel()
}

func TestNoReportsReplayAllCursorPositions(t *testing.T) {
	for _, delay := range []time.Duration{8 * time.Millisecond, 40 * time.Millisecond} {
		t.Run(delay.String(), func(t *testing.T) {
			c, m, start := newMouseInput()
			c.OnKeyDown("Space", start)
			c.OnPointerMove(50, 35, start.Add(time.Millisecond))
			c.OnPointerMove(55, 45, start.Add(3*time.Millisecond))
			moved := c.FlushMouse(start.Add(delay))
			if moved != (delay >= 16*time.Millisecond) {
				t.Fatalf("early or missing fallback %v", moved)
			}
			r, _ := c.OnKeyUp("Space", start.Add(delay))
			if m.end != 1 || r.Input.MouseGain != 0 || len(r.Input.MouseDeltas) != 0 || len(r.Points) != 4 ||
				r.Points[1].Vec2() != (Vec2{37.5, 32.5}) || r.Point.Vec2() != (Vec2{40, 37.5}) {
				t.Fatalf("missing pointer samples on fallback %+v", r)
			}
		})
	}
}

func TestRawCaptureLifecycle(t *testing.T) {
	for _, reason := range []string{"cancel", "switch", "blur", "release"} {
		t.Run(reason, func(t *testing.T) {
			c, m, start := newMouseInput()
			c.OnKeyDown("Space", start)
			c.OnKeyDown("Space", start)
			c.OnMouseDown(start)
			c.SetPrecisionScale(1)
			c.SetSniperSlowdown(false)
			c.SetTriggerKey(HoldKeyZ)
			c.SetHoldToDraw(false)
			c.SetMouseFallback(false)
			if !c.IsPenDown() {
				t.Fatal("active latches lost during settings change")
			}
			at := start.Add(time.Millisecond)
			m.move(at, 8, 16)
			var r InputResult
			switch reason {
			case "cancel":
				c.Cancel()
			case "switch":
				r = c.SetMode(ToolEraser, at)
			case "blur":
				r = c.OnFocusLost(at)
			case "release":
				if c.OnMouseUp(at).Action != ActionNone {
					t.Fatal("premature release")
				}
				r, _ = c.OnKeyUp("Space", at)
			}
			if reason != "cancel" && (r.Action != ActionStrokeEnd || r.Point.Vec2() != (Vec2{26, 32}) || r.Input.Gain != 0.5) {
				t.Fatalf("wrong release target %+v", r)
			}
			c.OnFocusLost(at)
			if c.IsDrawing() || c.IsPenDown() || c.UsingRelativeMouse() || m.begin != 1 || m.end != 1 {
				t.Fatalf("leaked subscription %+v", m)
			}
		})
	}
}

func TestRelativeMouseBypass(t *testing.T) {
	c, m, start := newMouseInput()
	c.OnPointerDown(start, false)
	c.OnPointerMove(34, 40, start)
	if r := c.OnMouseUp(start); m.begin != 0 || r.Point.X != 34 {
		t.Fatal("absolute device should bypass mouse counts")
	}
	c.SetMode(ToolEraser, start)
	c.OnMouseDown(start)
	c.OnMouseUp(start)
	if m.begin != 0 {
		t.Fatal("eraser subscribed to pen input")
	}
	m.fail = true
	c.SetMode(ToolPen, start)
	c.OnMouseDown(start)
	if handled, _ := c.SetClutch(true, start); handled {
		t.Fatal("X key captured despite unavailable input")
	}
	c.OnPointerMove(-45, 30, start)
	if r := c.OnMouseUp(start); r.Point.X != -45 || m.begin != 1 || m.end != 0 {
		t.Fatal("registration failure did not immediately revert to pointer")
	}
	for _, value := range []float64{math.Inf(1), math.NaN(), -1, 0} {
		if ClampMouseGain(value) != DefaultMouseGain {
			t.Fatalf("invalid multiplier %f", value)
		}
	}
	if ClampMouseGain(10) != MaxMouseGain || ClampMouseGain(0.01) != MinMouseGain {
		t.Fatal("gain bounds not enforced")
	}
}
