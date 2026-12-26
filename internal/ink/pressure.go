package ink

import "math"

// Preserve sub-millisecond report intervals on high-rate mice. The
// timestamp is the delivery time, so guard against zero or repeated values.
const minMotionSeconds = 1.0 / 8000

// pressureTracker runs on actual motion samples, in document DIPs. Time-based
// smoothing gives a similar response at different mouse polling rates.
type pressureTracker struct {
	velocity, pressure float64
}

func (p *pressureTracker) next(prev, curr RawPoint) float64 {
	d := curr.Vec2().Dist(prev.Vec2())
	if d < 1e-9 {
		// A stationary release must not retroactively thicken a moving tip.
		return prev.Pressure
	}
	dt := clamp(curr.T.Sub(prev.T).Seconds(), minMotionSeconds, maxFrameDtSec)
	speed := d / dt
	first := p.pressure == 0
	if first {
		p.velocity = speed
	} else {
		alpha := 1 - math.Pow(1-velocityEMAAlpha, dt/0.008)
		p.velocity += (speed - p.velocity) * alpha
	}
	target := 1 / (1 + math.Pow(p.velocity/halfPressureVelocity, 1.15))
	if first {
		p.pressure = target
	} else {
		alpha := 1 - math.Pow(1-pressureLowPassAlpha, dt/0.008)
		p.pressure += (target - p.pressure) * alpha
	}
	return p.pressure
}

// pts is a private, cleaned copy owned by the outline builder.
func fillMissingPressure(pts []RawPoint, width float64) {
	if len(pts) < 2 {
		return
	}
	timed := hasMonotonicTimestamps(pts)
	var tracker pressureTracker
	for i := 1; i < len(pts); i++ {
		if pts[i].Pressure > 0 && pts[i].Pressure <= 1 {
			continue
		}
		if timed {
			pts[i].Pressure = tracker.next(pts[i-1], pts[i])
		} else {
			d := pts[i].Vec2().Dist(pts[i-1].Vec2())
			pts[i].Pressure = clamp(1-d/math.Max(width*2.5, 1), 0.05, 1)
		}
	}
	if !(pts[0].Pressure > 0 && pts[0].Pressure <= 1) {
		pts[0].Pressure = pts[1].Pressure
	}
}
