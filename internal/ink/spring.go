package ink

import (
	"math"
	"time"
)

const (
	// DefaultSpringSubstep is the fixed physics integration timestep (4ms) for the
	// Spring-Mass-Damper nib model.
	DefaultSpringSubstep = 4 * time.Millisecond
	// DefaultSpringCornerAngleDeg is the default turn angle threshold (65°, in 60°–75°)
	// that zeroes spring velocity and locks the corner vertex for crisp Chinese strokes.
	DefaultSpringCornerAngleDeg = 65.0
)

// SpringConfig configures the 2D Spring-Mass-Damper physical pen-nib model.
// The raw pointer acts as an anchor pulling a virtual pen nib of mass Mass via
// a spring of stiffness Stiffness and viscous paper damping Damping.
type SpringConfig struct {
	// Mass (m) of the virtual nib (> 0, default 1.0).
	Mass float64
	// Stiffness (k) of the spring pulling the nib toward the pointer (> 0).
	Stiffness float64
	// Damping (d) providing paper-like viscous resistance (> 0).
	// Critically/slightly overdamped (d >= 2*sqrt(k*m)) prevents bouncy overshoot.
	Damping float64
	// Substep is the fixed integration step duration (default 4ms).
	Substep time.Duration

	// CornerPreservation immediately zeroes spring velocity and locks the corner
	// vertex on sharp direction turns (口, 日, 横折, 竖钩) or sudden pauses (顿笔).
	CornerPreservation bool
	// CornerTurnAngle is the turn angle threshold in radians (default 65°).
	CornerTurnAngle float64
	// CornerMinSegment is the minimum travel distance (px) before evaluating
	// turning angle, filtering out 1px mouse quantization staircases.
	CornerMinSegment float64
	// CornerMinSpeed (px/s): sudden deceleration below this threshold after
	// motion zeroes inertia for Chinese 顿笔 pauses.
	CornerMinSpeed float64
}

// DefaultSpringConfig returns balanced Spring-Mass-Damper parameters equivalent
// to Smoothing = 0.5.
func DefaultSpringConfig() SpringConfig {
	return SpringConfigFromSmoothing(0.5)
}

// SpringConfigFromSmoothing maps a UI smoothing slider in [0, 1] to calibrated,
// slightly-overdamped Spring-Mass-Damper physics parameters (zero ringing):
//
//	smoothing = 0.0 -> ultra-crisp, minimal inertia (Stiffness=12100, Damping≈224)
//	smoothing = 0.5 -> organic paper-damping default (Stiffness≈2860, Damping≈111)
//	smoothing = 1.0 -> heavy silk anti-shake (Stiffness=676, Damping≈55)
func SpringConfigFromSmoothing(smoothing float64) SpringConfig {
	s := clamp(smoothing, 0, 1)
	omega0 := 110.0 * math.Pow(26.0/110.0, s)
	zeta := 1.02 + 0.04*s // slightly overdamped so the nib never bounces/rings
	mass := 1.0
	stiffness := mass * omega0 * omega0
	damping := 2.0 * zeta * math.Sqrt(stiffness*mass)

	return SpringConfig{
		Mass:               mass,
		Stiffness:          stiffness,
		Damping:            damping,
		Substep:            DefaultSpringSubstep,
		CornerPreservation: true,
		CornerTurnAngle:    DefaultSpringCornerAngleDeg * math.Pi / 180.0,
		CornerMinSegment:   8.0,
		CornerMinSpeed:     35.0,
	}
}

func sanitizeSpringConfig(cfg SpringConfig) SpringConfig {
	def := DefaultSpringConfig()
	if !isFinite(cfg.Mass) || cfg.Mass <= 0 {
		cfg.Mass = def.Mass
	}
	if !isFinite(cfg.Stiffness) || cfg.Stiffness <= 0 {
		cfg.Stiffness = def.Stiffness
	}
	if !isFinite(cfg.Damping) || cfg.Damping <= 0 {
		cfg.Damping = 2.0 * 1.04 * math.Sqrt(cfg.Stiffness*cfg.Mass)
	}
	if cfg.Substep <= 0 {
		cfg.Substep = DefaultSpringSubstep
	}
	if cfg.Substep > 16*time.Millisecond {
		cfg.Substep = 16 * time.Millisecond
	}
	if !isFinite(cfg.CornerTurnAngle) || cfg.CornerTurnAngle <= 0 {
		cfg.CornerTurnAngle = DefaultSpringCornerAngleDeg * math.Pi / 180.0
	}
	if !isFinite(cfg.CornerMinSegment) || cfg.CornerMinSegment <= 0 {
		cfg.CornerMinSegment = 8.0
	}
	if !isFinite(cfg.CornerMinSpeed) || cfg.CornerMinSpeed < 0 {
		cfg.CornerMinSpeed = 35.0
	}
	return cfg
}

// SpringFilter2D implements a 2D Spring-Mass-Damper physical pen-nib filter
// integrated with unconditionally-stable fixed-timestep sub-stepping and sharp
// corner velocity zeroing (60°–75°, default 65°).
type SpringFilter2D struct {
	cfg SpringConfig

	initialized bool
	lastTime    time.Time
	lastRaw     Vec2
	pos         Vec2
	vel         Vec2

	// Corner detection state
	anchorPos  Vec2
	apexRaw    Vec2
	apexTime   time.Time
	hasPrevDir bool
	prevDir    Vec2
	prevSpeed  float64
	lastCorner bool
}

// NewSpringFilter2D constructs a 2D Spring-Mass-Damper filter from cfg.
func NewSpringFilter2D(cfg SpringConfig) *SpringFilter2D {
	return &SpringFilter2D{cfg: sanitizeSpringConfig(cfg)}
}

// NewSpringFilterFromSmoothing constructs a 2D Spring-Mass-Damper filter from a
// [0, 1] smoothing strength.
func NewSpringFilterFromSmoothing(smoothing float64) *SpringFilter2D {
	return NewSpringFilter2D(SpringConfigFromSmoothing(smoothing))
}

// Config returns the active spring configuration.
func (f *SpringFilter2D) Config() SpringConfig {
	return f.cfg
}

// SetConfig updates the spring configuration without discarding current state.
func (f *SpringFilter2D) SetConfig(cfg SpringConfig) {
	f.cfg = sanitizeSpringConfig(cfg)
}

// SetSmoothing updates Mass/Stiffness/Damping from a [0, 1] smoothing value
// while preserving corner-preservation flags and live filter state.
func (f *SpringFilter2D) SetSmoothing(smoothing float64) {
	mapped := SpringConfigFromSmoothing(smoothing)
	f.cfg.Mass = mapped.Mass
	f.cfg.Stiffness = mapped.Stiffness
	f.cfg.Damping = mapped.Damping
}

// Reset clears all filter state (call at the start of each new stroke).
func (f *SpringFilter2D) Reset() {
	f.initialized = false
	f.lastTime = time.Time{}
	f.lastRaw = Vec2{}
	f.pos = Vec2{}
	f.vel = Vec2{}
	f.anchorPos = Vec2{}
	f.apexRaw = Vec2{}
	f.apexTime = time.Time{}
	f.hasPrevDir = false
	f.prevDir = Vec2{}
	f.prevSpeed = 0
	f.lastCorner = false
}

// Position returns the current simulated nib position.
func (f *SpringFilter2D) Position() Vec2 {
	return f.pos
}

// Velocity returns the current simulated nib velocity (px/s).
func (f *SpringFilter2D) Velocity() Vec2 {
	return f.vel
}

// LastCornerDetected reports whether the most recent Filter call detected a
// sharp corner or pause and zeroed spring velocity.
func (f *SpringFilter2D) LastCornerDetected() bool {
	return f.lastCorner
}

// Filter filters a single RawPoint and returns the filtered RawPoint.
func (f *SpringFilter2D) Filter(p RawPoint) RawPoint {
	pos, _ := f.FilterPoint(p.X, p.Y, p.T)
	return RawPoint{X: pos.X, Y: pos.Y, T: p.T}
}

// FilterCornerAware filters p and, when a sharp corner triggers velocity reset
// while the spring nib had lagged behind the geometric apex, returns
// [cornerVertex, currentPoint] so corners remain exact without rounding.
func (f *SpringFilter2D) FilterCornerAware(p RawPoint) ([]RawPoint, bool) {
	cornerVertex := f.apexRaw
	cornerTime := f.apexTime
	prevPos := f.pos
	wasInit := f.initialized

	pos, corner := f.FilterPoint(p.X, p.Y, p.T)
	if corner && wasInit && cornerVertex.Dist(prevPos) > 1.0 && cornerVertex.Dist(pos) > 1.0 {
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

// FilterPoint advances the Spring-Mass-Damper simulation toward target (x, y)
// at timestamp t, returning the updated nib position and whether a sharp-corner
// velocity reset occurred.
func (f *SpringFilter2D) FilterPoint(x, y float64, t time.Time) (Vec2, bool) {
	if !isFinite(x) || !isFinite(y) {
		f.lastCorner = false
		return f.pos, false
	}
	raw := Vec2{X: x, Y: y}
	f.lastCorner = false

	if !f.initialized {
		f.initialized = true
		f.lastTime = t
		f.lastRaw = raw
		f.pos = raw
		f.vel = Vec2{}
		f.anchorPos = raw
		f.apexRaw = raw
		f.apexTime = t
		f.hasPrevDir = false
		f.prevDir = Vec2{}
		f.prevSpeed = 0
		return raw, false
	}

	dt := t.Sub(f.lastTime).Seconds()
	if dt <= 0 {
		if raw.DistSq(f.lastRaw) <= 1e-12 {
			return f.pos, false
		}
		dt = 1.0 / 120.0
	}
	// Long pause (> 0.5s): settle cleanly onto the pointer with zero velocity.
	if dt > 0.5 {
		f.pinTo(raw, t)
		return raw, false
	}
	// Clamp frame dt to prevent large physics jumps after OS scheduler stalls.
	simDt := clamp(dt, 0.001, 0.08)

	rawDelta := raw.Sub(f.lastRaw)
	rawDist := rawDelta.Len()
	instSpeed := rawDist / dt

	if f.cfg.CornerPreservation {
		speedDrop := f.cfg.CornerMinSpeed > 0 &&
			f.prevSpeed >= f.cfg.CornerMinSpeed &&
			instSpeed < f.cfg.CornerMinSpeed

		sharpTurn := false
		var newDir Vec2
		hasNewDir := false

		if f.hasPrevDir {
			// Advance apexRaw along forward travel so it locks onto the exact
			// geometric corner vertex of Chinese 横折 / 口 / 日 / 竖钩.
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
			segVec := raw.Sub(f.anchorPos)
			if segLen := segVec.Len(); segLen >= f.cfg.CornerMinSegment {
				newDir = segVec.Scale(1.0 / segLen)
				hasNewDir = true
			}
		}

		if speedDrop || sharpTurn {
			// Immediately zero velocity and pin the current point as a sharp anchor.
			f.pinTo(raw, t)
			f.lastCorner = true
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

	// Fixed-timestep sub-stepping using unconditionally-stable implicit Euler:
	//   v_{n+1} = (v_n + (k*h/m)*(target - x_n)) / (1 + (d*h/m) + (k*h^2/m))
	//   x_{n+1} = x_n + h * v_{n+1}
	substep := f.cfg.Substep.Seconds()
	if substep <= 0 {
		substep = DefaultSpringSubstep.Seconds()
	}
	steps := int(math.Ceil(simDt / substep))
	if steps < 1 {
		steps = 1
	}
	if steps > 25 {
		steps = 25
	}
	h := simDt / float64(steps)
	invM := 1.0 / f.cfg.Mass
	khOverM := f.cfg.Stiffness * h * invM
	denom := 1.0 + f.cfg.Damping*h*invM + khOverM*h

	prevRaw := f.lastRaw
	for i := 1; i <= steps; i++ {
		u := float64(i) / float64(steps)
		target := prevRaw.Lerp(raw, u)
		f.vel.X = (f.vel.X + khOverM*(target.X-f.pos.X)) / denom
		f.vel.Y = (f.vel.Y + khOverM*(target.Y-f.pos.Y)) / denom
		f.pos.X += h * f.vel.X
		f.pos.Y += h * f.vel.Y
	}

	f.lastTime = t
	f.lastRaw = raw
	f.prevSpeed = instSpeed
	return f.pos, false
}

func (f *SpringFilter2D) pinTo(pos Vec2, t time.Time) {
	f.pos = pos
	f.vel = Vec2{}
	f.lastRaw = pos
	f.anchorPos = pos
	f.apexRaw = pos
	f.apexTime = t
	f.lastTime = t
}
