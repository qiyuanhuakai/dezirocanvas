package ink

import (
	"math"
	"time"
)

// OneEuroConfig holds parameters for the 2D One Euro Filter and Chinese
// Corner Preservation (Spec Section 4.2).
type OneEuroConfig struct {
	// MinCutoff (f_c,min) in Hz: lower values remove more slow-speed jitter.
	MinCutoff float64
	// Beta (β): speed coefficient in f_c = f_c,min + β * |dx/dt|.
	// Higher values reduce lag during fast movements.
	Beta float64
	// DCutoff (f_c,d) in Hz: low-pass cutoff for the velocity derivative estimate.
	DCutoff float64

	// CornerPreservation enables instant inertia reset on sharp corners and
	// brief low-speed pauses (Chinese 顿笔 / 横折 / 竖钩).
	CornerPreservation bool
	// CornerMinSpeed (v_min) in px/s: when instantaneous speed drops below this
	// threshold after motion, filter inertia resets to lock the corner vertex.
	CornerMinSpeed float64
	// CornerTurnAngle (θ_turn) in radians: when the turning angle between
	// consecutive movement vectors exceeds this threshold, filter inertia resets.
	CornerTurnAngle float64
	// CornerMinSegment in px: minimum travel distance before evaluating turning
	// angle, preventing 1px mouse quantization staircases from causing false resets.
	CornerMinSegment float64
}

// DefaultOneEuroConfig returns balanced One Euro + Chinese corner preservation
// parameters equivalent to Smoothing = 0.5.
func DefaultOneEuroConfig() OneEuroConfig {
	return OneEuroConfigFromSmoothing(0.5)
}

// OneEuroConfigFromSmoothing maps a UI smoothing slider value in [0, 1] to
// calibrated One Euro Filter parameters.
//
//	smoothing = 0.0 -> minimal filtering, near-zero lag (MinCutoff=12.0 Hz, Beta=0.08)
//	smoothing = 0.5 -> balanced default (MinCutoff≈2.45 Hz, Beta≈0.0126)
//	smoothing = 1.0 -> strong anti-shake (MinCutoff=0.5 Hz, Beta=0.002)
func OneEuroConfigFromSmoothing(smoothing float64) OneEuroConfig {
	s := clamp(smoothing, 0, 1)
	minCutoff := 12.0 * math.Pow(0.5/12.0, s)
	beta := 0.08 * math.Pow(0.002/0.08, s)
	return OneEuroConfig{
		MinCutoff:          minCutoff,
		Beta:               beta,
		DCutoff:            1.0,
		CornerPreservation: true,
		CornerMinSpeed:     35.0,
		CornerTurnAngle:    45.0 * math.Pi / 180.0,
		CornerMinSegment:   10.0,
	}
}

// OneEuroFilter2D implements an isotropic 2D One Euro Filter with Chinese
// Corner Preservation.
//
// Dynamic cutoff frequency:
//
//	f_c = MinCutoff + Beta * |v_filtered|
//
// When CornerPreservation is enabled, sharp turns (turning angle > CornerTurnAngle)
// or sudden decelerations below CornerMinSpeed immediately reset the internal
// low-pass inertia so corners remain crisp instead of rounding into arcs.
type OneEuroFilter2D struct {
	cfg OneEuroConfig

	initialized bool
	lastTime    time.Time
	lastRaw     Vec2
	xHat        Vec2
	dxHat       Vec2

	// Corner detection state
	anchorPos  Vec2      // filtered anchor at start of current direction segment
	apexRaw    Vec2      // furthest raw point along prevDir (exact corner vertex candidate)
	apexTime   time.Time // timestamp of apexRaw
	hasPrevDir bool
	prevDir    Vec2    // last stable unit travel direction
	prevSpeed  float64 // previous instantaneous speed (px/s)
	lastCorner bool
	lastCutoff float64
	lastSpeed  float64
}

// NewOneEuroFilter2D constructs a 2D One Euro Filter from cfg.
func NewOneEuroFilter2D(cfg OneEuroConfig) *OneEuroFilter2D {
	cfg = sanitizeOneEuroConfig(cfg)
	return &OneEuroFilter2D{cfg: cfg}
}

// NewOneEuroFilterFromSmoothing constructs a 2D One Euro Filter from a [0, 1]
// smoothing strength.
func NewOneEuroFilterFromSmoothing(smoothing float64) *OneEuroFilter2D {
	return NewOneEuroFilter2D(OneEuroConfigFromSmoothing(smoothing))
}

func sanitizeOneEuroConfig(cfg OneEuroConfig) OneEuroConfig {
	if cfg.MinCutoff <= 0 {
		cfg.MinCutoff = 1.5
	}
	if cfg.Beta < 0 {
		cfg.Beta = 0
	}
	if cfg.DCutoff <= 0 {
		cfg.DCutoff = 1.0
	}
	if cfg.CornerTurnAngle <= 0 {
		cfg.CornerTurnAngle = 45.0 * math.Pi / 180.0
	}
	if cfg.CornerMinSegment <= 0 {
		cfg.CornerMinSegment = 10.0
	}
	return cfg
}

// Config returns the active filter configuration.
func (f *OneEuroFilter2D) Config() OneEuroConfig {
	return f.cfg
}

// SetConfig updates the filter configuration without discarding current state.
func (f *OneEuroFilter2D) SetConfig(cfg OneEuroConfig) {
	f.cfg = sanitizeOneEuroConfig(cfg)
}

// SetSmoothing updates MinCutoff and Beta from a [0, 1] smoothing value while
// preserving existing corner-preservation flags and filter state.
func (f *OneEuroFilter2D) SetSmoothing(smoothing float64) {
	mapped := OneEuroConfigFromSmoothing(smoothing)
	f.cfg.MinCutoff = mapped.MinCutoff
	f.cfg.Beta = mapped.Beta
	f.cfg.DCutoff = mapped.DCutoff
}

// Reset clears all filter state (call at the start of each new stroke).
func (f *OneEuroFilter2D) Reset() {
	f.initialized = false
	f.lastTime = time.Time{}
	f.lastRaw = Vec2{}
	f.xHat = Vec2{}
	f.dxHat = Vec2{}
	f.anchorPos = Vec2{}
	f.apexRaw = Vec2{}
	f.apexTime = time.Time{}
	f.hasPrevDir = false
	f.prevDir = Vec2{}
	f.prevSpeed = 0
	f.lastCorner = false
	f.lastCutoff = f.cfg.MinCutoff
	f.lastSpeed = 0
}

// LastCornerDetected reports whether the most recent Filter call triggered a
// corner-preservation inertia reset.
func (f *OneEuroFilter2D) LastCornerDetected() bool {
	return f.lastCorner
}

// LastCutoff returns the dynamic cutoff frequency f_c (Hz) used on the last sample.
func (f *OneEuroFilter2D) LastCutoff() float64 {
	return f.lastCutoff
}

// LastSpeed returns the estimated 2D speed (px/s) from the last sample.
func (f *OneEuroFilter2D) LastSpeed() float64 {
	return f.lastSpeed
}

// Filter filters a single RawPoint and returns the filtered RawPoint.
func (f *OneEuroFilter2D) Filter(p RawPoint) RawPoint {
	pos, _ := f.FilterPoint(p.X, p.Y, p.T)
	return RawPoint{X: pos.X, Y: pos.Y, T: p.T}
}

// FilterCornerAware filters p and, if a sharp directional corner was detected
// while the filter had lagged behind the corner vertex, returns [cornerVertex, currentPoint]
// so the resulting stroke polyline preserves the exact 90°/acute corner vertex.
func (f *OneEuroFilter2D) FilterCornerAware(p RawPoint) ([]RawPoint, bool) {
	cornerVertex := f.apexRaw
	cornerTime := f.apexTime
	prevXHat := f.xHat
	wasInit := f.initialized

	pos, corner := f.FilterPoint(p.X, p.Y, p.T)
	if corner && wasInit && cornerVertex.Dist(prevXHat) > 1.0 && cornerVertex.Dist(pos) > 1.0 {
		vertexT := cornerTime
		if vertexT.IsZero() {
			vertexT = p.T
		}
		return []RawPoint{
			{X: cornerVertex.X, Y: cornerVertex.Y, T: vertexT},
			{X: pos.X, Y: pos.Y, T: p.T},
		}, true
	}
	return []RawPoint{{X: pos.X, Y: pos.Y, T: p.T}}, corner
}

// FilterPoint filters (x, y) at timestamp t and returns the filtered position
// along with a boolean indicating whether a corner-preservation reset occurred.
func (f *OneEuroFilter2D) FilterPoint(x, y float64, t time.Time) (Vec2, bool) {
	if !isFinite(x) || !isFinite(y) {
		f.lastCorner = false
		return f.xHat, false
	}
	raw := Vec2{X: x, Y: y}
	f.lastCorner = false

	if !f.initialized {
		f.initialized = true
		f.lastTime = t
		f.lastRaw = raw
		f.xHat = raw
		f.dxHat = Vec2{}
		f.anchorPos = raw
		f.apexRaw = raw
		f.apexTime = t
		f.hasPrevDir = false
		f.prevDir = Vec2{}
		f.prevSpeed = 0
		f.lastCutoff = f.cfg.MinCutoff
		f.lastSpeed = 0
		return raw, false
	}

	dt := t.Sub(f.lastTime).Seconds()
	if dt <= 0 {
		// Guard against identical or non-monotonic timestamps.
		if raw.DistSq(f.lastRaw) <= 1e-12 {
			return f.xHat, false
		}
		dt = 1.0 / 120.0
	}
	// Cap extreme pauses (> 0.5s) so derivative doesn't underflow weirdly.
	if dt > 0.5 {
		f.resetInertiaTo(raw, t)
		return raw, false
	}

	rawDelta := raw.Sub(f.lastRaw)
	rawDist := rawDelta.Len()
	instSpeed := rawDist / dt

	// Chinese Corner Preservation check:
	// 1. Speed drop below v_min after active motion (Chinese 顿笔 / pause at turn).
	// 2. Sharp direction turn angle > θ_turn measured from the stroke apex /
	//    filtered segment anchor so single-sample hand tremor does not trigger
	//    false resets while genuine corners snap cleanly.
	if f.cfg.CornerPreservation {
		speedDrop := f.cfg.CornerMinSpeed > 0 &&
			f.prevSpeed >= f.cfg.CornerMinSpeed &&
			instSpeed < f.cfg.CornerMinSpeed

		sharpTurn := false
		var newDir Vec2
		hasNewDir := false

		if f.hasPrevDir {
			// Advance apexRaw along clean forward motion so it locks right onto
			// the geometric tip of a Chinese 横折 / 竖钩 before the turn begins.
			relApex := raw.Sub(f.apexRaw)
			fwd := relApex.Dot(f.prevDir)
			lat := math.Abs(relApex.Cross(f.prevDir))
			if fwd > 0 && lat <= 1.5 {
				f.apexRaw = raw
				f.apexTime = t
				relApex = Vec2{}
			}
			if afterLen := relApex.Len(); afterLen >= f.cfg.CornerMinSegment {
				turnDir := relApex.Scale(1.0 / afterLen)
				dot := clamp(f.prevDir.Dot(turnDir), -1.0, 1.0)
				if math.Acos(dot) > f.cfg.CornerTurnAngle {
					sharpTurn = true
					newDir = turnDir
					hasNewDir = true
				} else {
					// Smooth continuation: blend direction slightly to reject alternating tremor.
					blended := f.prevDir.Scale(0.5).Add(turnDir.Scale(0.5))
					if blended.LenSq() > 1e-8 {
						newDir = blended.Norm()
					} else {
						newDir = turnDir
					}
					hasNewDir = true
				}
			}
		} else {
			// Establish initial travel direction once stroke has moved CornerMinSegment.
			segVec := raw.Sub(f.anchorPos)
			if segLen := segVec.Len(); segLen >= f.cfg.CornerMinSegment {
				newDir = segVec.Scale(1.0 / segLen)
				hasNewDir = true
			}
		}

		if speedDrop || sharpTurn {
			f.resetInertiaTo(raw, t)
			f.lastCorner = true
			f.lastSpeed = instSpeed
			f.prevSpeed = instSpeed
			if hasNewDir {
				f.prevDir = newDir
				f.hasPrevDir = true
			} else {
				f.hasPrevDir = false
			}
			return raw, true
		}

		if hasNewDir {
			f.prevDir = newDir
			f.hasPrevDir = true
			f.anchorPos = raw
			f.apexRaw = raw
			f.apexTime = t
		}
	}

	// Standard isotropic 2D One Euro Filter update:
	// 1) Estimate and low-pass filter velocity derivative.
	dx := Vec2{
		X: (raw.X - f.xHat.X) / dt,
		Y: (raw.Y - f.xHat.Y) / dt,
	}
	aD := oneEuroAlpha(f.cfg.DCutoff, dt)
	f.dxHat = Vec2{
		X: lowPass(dx.X, f.dxHat.X, aD),
		Y: lowPass(dx.Y, f.dxHat.Y, aD),
	}

	// 2) Dynamic cutoff frequency from filtered Euclidean speed.
	speed := f.dxHat.Len()
	cutoff := f.cfg.MinCutoff + f.cfg.Beta*speed

	// 3) Low-pass filter position using dynamic cutoff.
	a := oneEuroAlpha(cutoff, dt)
	f.xHat = Vec2{
		X: lowPass(raw.X, f.xHat.X, a),
		Y: lowPass(raw.Y, f.xHat.Y, a),
	}

	f.lastTime = t
	f.lastRaw = raw
	f.prevSpeed = instSpeed
	f.lastSpeed = speed
	f.lastCutoff = cutoff
	return f.xHat, false
}

func (f *OneEuroFilter2D) resetInertiaTo(pos Vec2, t time.Time) {
	f.xHat = pos
	f.lastRaw = pos
	f.dxHat = Vec2{}
	f.anchorPos = pos
	f.apexRaw = pos
	f.apexTime = t
	f.lastTime = t
	f.lastCutoff = f.cfg.MinCutoff
}

func oneEuroAlpha(cutoffHz, dtSec float64) float64 {
	if cutoffHz <= 0 || dtSec <= 0 {
		return 1.0
	}
	tau := 1.0 / (2.0 * math.Pi * cutoffHz)
	return 1.0 / (1.0 + tau/dtSec)
}

func lowPass(x, prev, alpha float64) float64 {
	return alpha*x + (1.0-alpha)*prev
}
