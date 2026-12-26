package ink

import "time"

const (
	MinMouseGain     = 0.05
	MaxMouseGain     = 2.0
	DefaultMouseGain = 0.5
)

func ClampMouseGain(gain float64) float64 {
	if !isFinite(gain) || gain <= 0 {
		return DefaultMouseGain
	}
	return clamp(gain, MinMouseGain, MaxMouseGain)
}

// MouseDelta is an unaccelerated relative motion report, in device counts.
// Clutched motion repositions the hand without moving the virtual pen.
type MouseDelta struct {
	DX, DY   int32
	T        time.Time
	Clutched bool
}

// RelativeMouse is owned by at most one drawing surface at a time. The
// platform implementation only subscribes between Begin and End. Drain
// transfers all queued reports at once without invoking any UI callbacks.
type RelativeMouse interface {
	Begin() bool
	Drain() []MouseDelta
	End()
}

// SetRelativeMouse configures subsequent pen strokes. A nil source disables
// raw input. Source and gain are both frozen for an active gesture.
func (c *InputController) SetRelativeMouse(source RelativeMouse, gain float64) {
	c.mouseSource = source
	c.mouseGain = ClampMouseGain(gain)
}

func (c *InputController) UsingRelativeMouse() bool {
	return c.activeMouse != nil
}

func (c *InputController) SetClutch(down bool, at time.Time) (handled, moved bool) {
	if c.activeMouse == nil {
		return false, false
	}
	// Drain the previous interval with the old clutch state.
	moved = c.FlushMouse(at)
	if c.activeMouse != nil {
		c.clutched = down
	}
	return true, moved
}

func (c *InputController) stopMouse() {
	if c.activeMouse != nil {
		c.activeMouse.End()
		c.activeMouse = nil
	}
	c.clutched = false
	c.firstLegacyMove = time.Time{}
}

// FlushMouse integrates each hardware report in float64. An absolute device
// or remote session can deliver only legacy events despite registration.
// Keep those positions as a fallback until the first actual raw delta.
func (c *InputController) FlushMouse(now time.Time) bool {
	if c.activeMouse == nil {
		return false
	}
	before := len(c.capture.Targets)
	for _, delta := range c.activeMouse.Drain() {
		if delta.DX == 0 && delta.DY == 0 {
			continue
		}
		delta.Clutched = c.clutched
		c.capture.MouseDeltas = append(c.capture.MouseDeltas, delta)
		if c.clutched {
			continue
		}
		step := Vec2{X: float64(delta.DX), Y: float64(delta.DY)}
		c.virtualPos = c.virtualPos.Add(step.Scale(c.capture.MouseGain * c.capture.Gain))
		c.recordTarget(delta.T)
	}
	if len(c.capture.MouseDeltas) == 0 && !c.firstLegacyMove.IsZero() && now.Sub(c.firstLegacyMove) >= 16*time.Millisecond {
		c.fallbackMouse()
	}
	return len(c.capture.Targets) > before
}

// Replay the buffered OS cursor positions once, never mixing motion from
// two sources. Stay on this path for the rest of the gesture.
func (c *InputController) fallbackMouse() {
	c.stopMouse()
	c.capture.MouseGain = 0
	for i := 1; i < len(c.capture.RawPoints); i++ {
		curr := c.capture.RawPoints[i]
		prev := c.capture.RawPoints[i-1]
		c.virtualPos = c.virtualPos.Add(curr.Vec2().Sub(prev.Vec2()).Scale(c.capture.Gain))
		c.recordTarget(curr.T)
	}
}
