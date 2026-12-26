package ink

import (
	"math"
	"time"
)

const (
	// DefaultPredictionHorizon is the default 1-frame lookahead duration (12ms,
	// right in the 8–16ms sweet spot for 60–120Hz displays).
	DefaultPredictionHorizon = 12 * time.Millisecond
	// MinPredictionHorizon and MaxPredictionHorizon define the recommended
	// 1-frame stroke prediction window.
	MinPredictionHorizon = 8 * time.Millisecond
	MaxPredictionHorizon = 16 * time.Millisecond

	predictMaxHorizon       = 24 * time.Millisecond
	predictMaxSampleGap     = 60 * time.Millisecond
	predictMinSpeedPxPerSec = 25.0
	predictMaxDistPx        = 24.0
	predictAccelDamping     = 0.35
	predictMaxAccelPxPerSec = 3000.0
	predictCornerCosCutoff  = 0.7071067811865476 // cos(45°): suppress prediction across sharp turns
)

// PredictStrokeTip extrapolates a transient 1-frame predicted stroke tip from
// trailing velocity and damped acceleration (ink-stroke-modeler style).
//
// PredictStrokeTip NEVER mutates points. It returns (predicted, true) during
// smooth motion and (RawPoint{}, false) when stationary, after a pause, or
// across a sharp corner so prediction never overshoots corners or stops.
func PredictStrokeTip(points []RawPoint, horizon time.Duration) (RawPoint, bool) {
	if len(points) < 2 {
		return RawPoint{}, false
	}
	if horizon <= 0 {
		horizon = DefaultPredictionHorizon
	}
	if horizon > predictMaxHorizon {
		horizon = predictMaxHorizon
	}

	// Collect up to 3 trailing spatially-distinct finite samples (newest first).
	var tail [3]RawPoint
	found := 0
	for i := len(points) - 1; i >= 0 && found < 3; i-- {
		p := points[i]
		if !isFinite(p.X) || !isFinite(p.Y) || p.T.IsZero() {
			continue
		}
		if found == 0 {
			tail[0] = p
			found = 1
			continue
		}
		// If the very last samples are stationary dwell points (within 0.25px),
		// check if the user has already paused before predicting.
		if p.Vec2().DistSq(tail[found-1].Vec2()) < 0.0625 {
			if found == 1 && tail[0].T.Sub(p.T) >= 16*time.Millisecond {
				return RawPoint{}, false
			}
			continue
		}
		tail[found] = p
		found++
	}
	if found < 2 {
		return RawPoint{}, false
	}

	pLast := tail[0]
	pPrev := tail[1]
	dt1Dur := pLast.T.Sub(pPrev.T)
	if dt1Dur <= 0 || dt1Dur > predictMaxSampleGap {
		return RawPoint{}, false
	}
	dt1 := clamp(dt1Dur.Seconds(), 0.004, 0.050)
	v1 := pLast.Vec2().Sub(pPrev.Vec2()).Scale(1.0 / dt1)
	speed1 := v1.Len()
	if !isFinite(speed1) || speed1 < predictMinSpeedPxPerSec {
		return RawPoint{}, false
	}
	dir1 := v1.Scale(1.0 / speed1)

	var accel Vec2
	decelScale := 1.0
	if found == 3 {
		pPrev2 := tail[2]
		dt0Dur := pPrev.T.Sub(pPrev2.T)
		if dt0Dur > 0 && dt0Dur <= predictMaxSampleGap {
			dt0 := clamp(dt0Dur.Seconds(), 0.004, 0.050)
			v0 := pPrev.Vec2().Sub(pPrev2.Vec2()).Scale(1.0 / dt0)
			speed0 := v0.Len()
			if isFinite(speed0) && speed0 >= predictMinSpeedPxPerSec {
				dir0 := v0.Scale(1.0 / speed0)
				// Suppress prediction across sharp corners (> 45°) to prevent overshoot.
				if dir0.Dot(dir1) < predictCornerCosCutoff {
					return RawPoint{}, false
				}
				avgDt := (dt0 + dt1) * 0.5
				rawAccel := v1.Sub(v0).Scale(1.0 / avgDt)
				aLen := rawAccel.Len()
				if aLen > predictMaxAccelPxPerSec {
					rawAccel = rawAccel.Scale(predictMaxAccelPxPerSec / aLen)
				}
				accel = rawAccel.Scale(predictAccelDamping)

				// Damp prediction further when strongly decelerating toward a stop.
				if speed1 < speed0*0.6 {
					decelScale = clamp(speed1/(speed0*0.6), 0.2, 1.0)
				}
			}
		}
	}

	h := horizon.Seconds()
	disp := v1.Scale(h).Add(accel.Scale(0.5 * h * h)).Scale(decelScale)

	// Never predict backward against trailing travel direction.
	if disp.Dot(dir1) <= 0 {
		return RawPoint{}, false
	}

	// Clamp to safe maximum lookahead distance.
	maxStep := math.Min(predictMaxDistPx, speed1*h*1.25)
	if dLen := disp.Len(); dLen > maxStep && dLen > 1e-9 {
		disp = disp.Scale(maxStep / dLen)
	}
	if disp.Len() < 0.25 {
		return RawPoint{}, false
	}

	pred := RawPoint{
		X:        pLast.X + disp.X,
		Y:        pLast.Y + disp.Y,
		T:        pLast.T.Add(horizon),
		Pressure: pLast.Pressure,
	}
	if !isFinite(pred.X) || !isFinite(pred.Y) {
		return RawPoint{}, false
	}
	return pred, true
}
