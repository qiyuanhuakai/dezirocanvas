package ink

import (
	"math"
)

// LigatureState classifies each point of a continuous stroke in Chinese Cursive
// Ligature Mode ("中文一笔连写 + 自动游丝").
type LigatureState int

const (
	// LigatureWriting denotes normal grounded brush writing (full width & alpha).
	LigatureWriting LigatureState = iota
	// LigatureJumping denotes a high-speed inter-stroke ballistic jump rendered
	// as a translucent hair-thin silk-thread ligature ("游丝").
	LigatureJumping
)

// String returns a human-readable identifier for the ligature state.
func (s LigatureState) String() string {
	switch s {
	case LigatureWriting:
		return "Writing"
	case LigatureJumping:
		return "Jumping"
	default:
		return "Unknown"
	}
}

// Default kinematic thresholds for Continuous Chinese Cursive Ligature Mode.
const (
	DefaultLigatureMinJumpLength         = 25.0   // px (protects short 钩 & 提)
	DefaultLigatureReversalAngleDeg      = 120.0  // deg sharp turnaround
	DefaultLigatureReverseSectorMinDeg   = -165.0 // deg (screen coords: right=0, down=+90, up=-90)
	DefaultLigatureReverseSectorMaxDeg   = -30.0  // deg
	DefaultLigatureReverseSpeedThreshold = 600.0  // px/s high-speed reverse return
	DefaultLigatureStopSpeedThreshold    = 200.0  // px/s near-stop pause before ballistic jump
	DefaultLigatureAccelPulseThreshold   = 3000.0 // px/s² positive ballistic acceleration surge
	DefaultLigatureExitSpeedThreshold    = 320.0  // px/s low hysteresis exit barrier
	DefaultLigatureExitTurnAngleDeg      = 65.0   // deg clear landing turn back to writing
	DefaultLigatureTransitionFrames      = 4      // frames for smooth width/alpha Lerp
	DefaultLigatureJumpWidthScale        = 0.20   // 0.20x brush radius in JUMPING
	DefaultLigatureJumpAlphaScale        = 0.25   // 0.25x opacity in JUMPING

	ligatureSpeedEMAAlpha     = 0.45
	ligatureAccelEMAAlpha     = 0.50
	ligatureJumpDirEMAAlpha   = 0.25
	ligatureDefaultFrameDtSec = 1.0 / 60.0
	ligatureDirHistoryCap     = 8
	ligatureTurnWindowArc     = 24.0
	ligatureMinDirStep        = 0.5
	ligatureExitTurnMinStep   = 1.0
	ligaturePreJumpMaxFrames  = 6
	ligaturePreJumpMaxArc     = 16.0
	ligaturePostExitSettle    = 2
)

// LigatureConfig configures the 4-layer kinematic state machine for Continuous
// Chinese Cursive Ligature Mode ("中文一笔连写 + 自动游丝").
type LigatureConfig struct {
	// Enabled opts in to continuous Chinese cursive ligature detection.
	// Default is false so normal drawing, shapes, and English text are unaffected.
	Enabled bool

	// MinJumpLength is the minimum cumulative arc length (px) a candidate jump
	// must traverse before retroactively promoting to LigatureJumping.
	// Dynamically uses max(MinJumpLength, 0.25 * estimatedCharHeight) as stroke
	// span grows, protecting short hooks (钩) and flicks (提).
	MinJumpLength float64

	// ReversalAngleDeg is the minimum turnaround angle (degrees, default 120°)
	// that arms ballistic jump detection before a forward/diagonal acceleration surge.
	ReversalAngleDeg float64

	// ReverseSectorMinDeg and ReverseSectorMaxDeg define the upward reverse return
	// sector in screen coordinates (right=0°, down=+90°, left=±180°, up=-90°).
	// Default is [-165°, -30°].
	ReverseSectorMinDeg float64
	ReverseSectorMaxDeg float64

	// ReverseSpeedThreshold is the speed threshold (px/s) for high-speed reverse
	// sector jumps.
	ReverseSpeedThreshold float64

	// StopSpeedThreshold is the low-speed pause threshold (px/s) that arms
	// ballistic jump detection prior to an acceleration surge.
	StopSpeedThreshold float64

	// AccelPulseThreshold is the positive acceleration surge threshold (px/s²)
	// confirming ballistic inter-stroke movement in any direction (upward,
	// rightward cross-radical, or bottom-left cross-radical).
	AccelPulseThreshold float64

	// ExitSpeedThreshold is the low hysteresis exit speed barrier (px/s).
	// Staying well below ReverseSpeedThreshold prevents threshold flickering.
	ExitSpeedThreshold float64

	// ExitTurnAngleDeg is the landing direction change (degrees, default 65°)
	// that snaps a jump immediately back to LigatureWriting.
	ExitTurnAngleDeg float64

	// TransitionFrames is the number of frames (default 4) over which WidthScale
	// and AlphaScale smoothly interpolate between WRITING and JUMPING.
	TransitionFrames int

	// JumpWidthScale is the brush radius multiplier during LigatureJumping (default 0.20).
	JumpWidthScale float64

	// JumpAlphaScale is the stroke opacity multiplier during LigatureJumping (default 0.25).
	JumpAlphaScale float64
}

// DefaultLigatureConfig returns the tuned default configuration for Continuous
// Chinese Cursive Ligature Mode with Enabled defaulting to false (explicit opt-in).
func DefaultLigatureConfig() LigatureConfig {
	return LigatureConfig{
		Enabled:               false,
		MinJumpLength:         DefaultLigatureMinJumpLength,
		ReversalAngleDeg:      DefaultLigatureReversalAngleDeg,
		ReverseSectorMinDeg:   DefaultLigatureReverseSectorMinDeg,
		ReverseSectorMaxDeg:   DefaultLigatureReverseSectorMaxDeg,
		ReverseSpeedThreshold: DefaultLigatureReverseSpeedThreshold,
		StopSpeedThreshold:    DefaultLigatureStopSpeedThreshold,
		AccelPulseThreshold:   DefaultLigatureAccelPulseThreshold,
		ExitSpeedThreshold:    DefaultLigatureExitSpeedThreshold,
		ExitTurnAngleDeg:      DefaultLigatureExitTurnAngleDeg,
		TransitionFrames:      DefaultLigatureTransitionFrames,
		JumpWidthScale:        DefaultLigatureJumpWidthScale,
		JumpAlphaScale:        DefaultLigatureJumpAlphaScale,
	}
}

func sanitizeLigatureConfig(cfg LigatureConfig) LigatureConfig {
	def := DefaultLigatureConfig()
	if !isFinite(cfg.MinJumpLength) || cfg.MinJumpLength <= 0 {
		cfg.MinJumpLength = def.MinJumpLength
	}
	if !isFinite(cfg.ReversalAngleDeg) || cfg.ReversalAngleDeg <= 0 {
		cfg.ReversalAngleDeg = def.ReversalAngleDeg
	} else {
		cfg.ReversalAngleDeg = clamp(cfg.ReversalAngleDeg, 30.0, 180.0)
	}
	if !isFinite(cfg.ReverseSectorMinDeg) || !isFinite(cfg.ReverseSectorMaxDeg) ||
		(cfg.ReverseSectorMinDeg == 0 && cfg.ReverseSectorMaxDeg == 0) {
		cfg.ReverseSectorMinDeg = def.ReverseSectorMinDeg
		cfg.ReverseSectorMaxDeg = def.ReverseSectorMaxDeg
	}
	if !isFinite(cfg.ReverseSpeedThreshold) || cfg.ReverseSpeedThreshold <= 0 {
		cfg.ReverseSpeedThreshold = def.ReverseSpeedThreshold
	}
	if !isFinite(cfg.StopSpeedThreshold) || cfg.StopSpeedThreshold <= 0 {
		cfg.StopSpeedThreshold = def.StopSpeedThreshold
	}
	if !isFinite(cfg.AccelPulseThreshold) || cfg.AccelPulseThreshold <= 0 {
		cfg.AccelPulseThreshold = def.AccelPulseThreshold
	}
	if !isFinite(cfg.ExitSpeedThreshold) || cfg.ExitSpeedThreshold <= 0 {
		cfg.ExitSpeedThreshold = def.ExitSpeedThreshold
	}
	if !isFinite(cfg.ExitTurnAngleDeg) || cfg.ExitTurnAngleDeg <= 0 {
		cfg.ExitTurnAngleDeg = def.ExitTurnAngleDeg
	} else {
		cfg.ExitTurnAngleDeg = clamp(cfg.ExitTurnAngleDeg, 15.0, 180.0)
	}
	if cfg.TransitionFrames <= 0 {
		cfg.TransitionFrames = def.TransitionFrames
	}
	if !isFinite(cfg.JumpWidthScale) || cfg.JumpWidthScale <= 0 {
		cfg.JumpWidthScale = def.JumpWidthScale
	} else {
		cfg.JumpWidthScale = clamp(cfg.JumpWidthScale, 0.05, 1.0)
	}
	if !isFinite(cfg.JumpAlphaScale) || cfg.JumpAlphaScale <= 0 {
		cfg.JumpAlphaScale = def.JumpAlphaScale
	} else {
		cfg.JumpAlphaScale = clamp(cfg.JumpAlphaScale, 0.05, 1.0)
	}
	return cfg
}

// LigatureSample holds the per-point state and smooth width/alpha multipliers
// produced by LigatureAnalyzer.
type LigatureSample struct {
	State      LigatureState
	WidthScale float64
	AlphaScale float64
}

type dirHistoryEntry struct {
	dir     Vec2
	cumDist float64
}

// LigatureAnalyzer implements the 4-layer O(1)-amortized kinematic state machine
// for Continuous Chinese Cursive Ligature Mode:
//   - Layer 1: Delayed backtracking + dynamic length gate (protects 钩 / 提).
//   - Layer 2: dt-clamped EMA velocity & acceleration + turnaround/stop ballistic detection.
//   - Layer 3: Dual-barrier hysteresis + 3–4 frame smooth WidthScale/AlphaScale Lerp.
//   - Layer 4: Pure silk-thread ligature (never disconnects or deletes points).
type LigatureAnalyzer struct {
	cfg LigatureConfig

	samples []LigatureSample

	hasPrev    bool
	prevPt     RawPoint
	cumDist    float64
	emaSpeed   float64
	emaAccel   float64
	hasSpeed   bool
	hasAccel   bool
	hasLastDir bool
	lastDir    Vec2

	// Running character height estimate from confirmed writing segments.
	hasWritingY   bool
	writingMinY   float64
	writingMaxY   float64
	estCharHeight float64

	// Fixed-size O(1) ring buffer of recent writing directions for turnaround detection.
	dirHist      [ligatureDirHistoryCap]dirHistoryEntry
	dirHistHead  int
	dirHistCount int

	// State machine & smooth blend state.
	state       LigatureState
	blend       float64 // 0.0 = pure LigatureWriting, 1.0 = pure LigatureJumping
	jumpDir     Vec2
	hasJumpDir  bool
	settleCount int // frames since last jump exit (prevents landing turn from re-triggering)

	// Pre-jump arming (turnaround >= ReversalAngleDeg or near-stop <= StopSpeedThreshold).
	preJumpArmed   bool
	preJumpIdx     int
	preJumpFrames  int
	preJumpArc     float64
	preJumpWasTurn bool

	// Layer 1 delayed-backtracking candidate state.
	candActive     bool
	candStartIdx   int
	candStartBlend float64
	candMinLen     float64
	candArcLen     float64
	candFrames     int
	candDir        Vec2
	candHasDir     bool
	candPeakSpeed  float64
	candPeakAccel  float64
	candReverse    bool
	candBallistic  bool

	// Last-push backtracking diagnostic metadata.
	lastBacktracked    bool
	lastBacktrackStart int
}

// NewLigatureAnalyzer creates a fresh LigatureAnalyzer configured with cfg.
func NewLigatureAnalyzer(cfg LigatureConfig) *LigatureAnalyzer {
	return &LigatureAnalyzer{
		cfg:                sanitizeLigatureConfig(cfg),
		lastBacktrackStart: -1,
	}
}

// Config returns the sanitized LigatureConfig in effect.
func (a *LigatureAnalyzer) Config() LigatureConfig {
	return a.cfg
}

// State returns the current kinematic state (LigatureWriting or LigatureJumping).
func (a *LigatureAnalyzer) State() LigatureState {
	return a.state
}

// Len returns the number of points processed so far.
func (a *LigatureAnalyzer) Len() int {
	return len(a.samples)
}

// SampleAt returns the sample at index i (which reflects any retroactive
// backtracking that occurred since point i was pushed).
func (a *LigatureAnalyzer) SampleAt(i int) LigatureSample {
	if i < 0 || i >= len(a.samples) {
		return LigatureSample{State: LigatureWriting, WidthScale: 1.0, AlphaScale: 1.0}
	}
	return a.samples[i]
}

// Samples returns a copy of all accumulated LigatureSamples, including any
// retroactive updates from delayed backtracking.
func (a *LigatureAnalyzer) Samples() []LigatureSample {
	if len(a.samples) == 0 {
		return nil
	}
	out := make([]LigatureSample, len(a.samples))
	copy(out, a.samples)
	return out
}

// Backtracked reports whether the most recent Push call promoted a delayed
// candidate and retroactively rewrote earlier samples to LigatureJumping.
func (a *LigatureAnalyzer) Backtracked() bool {
	return a.lastBacktracked
}

// BacktrackStart returns the first sample index rewritten by the most recent
// Push call's retroactive promotion, or -1 if no backtracking occurred.
func (a *LigatureAnalyzer) BacktrackStart() int {
	return a.lastBacktrackStart
}

// Reset clears all stroke state while preserving the analyzer's configuration.
func (a *LigatureAnalyzer) Reset() {
	a.samples = a.samples[:0]
	a.hasPrev = false
	a.prevPt = RawPoint{}
	a.cumDist = 0
	a.emaSpeed = 0
	a.emaAccel = 0
	a.hasSpeed = false
	a.hasAccel = false
	a.hasLastDir = false
	a.lastDir = Vec2{}
	a.hasWritingY = false
	a.writingMinY = 0
	a.writingMaxY = 0
	a.estCharHeight = 0
	a.dirHistHead = 0
	a.dirHistCount = 0
	a.state = LigatureWriting
	a.blend = 0
	a.jumpDir = Vec2{}
	a.hasJumpDir = false
	a.settleCount = 0
	a.clearPreJump()
	a.cancelCandidate()
	a.lastBacktracked = false
	a.lastBacktrackStart = -1
}

// Push feeds one incoming point into the 4-layer kinematic state machine in
// O(1) amortized time and returns the LigatureSample for this point.
//
// When a delayed candidate crosses the dynamic length gate, Push retroactively
// updates samples[BacktrackStart()..Len()-1] in place so callers inspecting
// Samples() or SampleAt() immediately see the promoted silk-thread span.
func (a *LigatureAnalyzer) Push(pt RawPoint) LigatureSample {
	a.lastBacktracked = false
	a.lastBacktrackStart = -1

	if !a.cfg.Enabled {
		s := LigatureSample{State: LigatureWriting, WidthScale: 1.0, AlphaScale: 1.0}
		a.samples = append(a.samples, s)
		return s
	}

	// Sanitize non-finite coordinates so they never poison kinematics.
	if !isFinite(pt.X) || !isFinite(pt.Y) {
		if a.hasPrev {
			pt.X = a.prevPt.X
			pt.Y = a.prevPt.Y
		} else {
			pt.X = 0
			pt.Y = 0
		}
	}

	idx := len(a.samples)
	if !a.hasPrev {
		a.hasPrev = true
		a.prevPt = pt
		a.recordWritingY(pt.Y)
		s := a.sampleFromBlend(LigatureWriting, 0.0)
		a.samples = append(a.samples, s)
		return s
	}

	// Compute displacement and dt clamped to [4ms, 50ms] to eliminate OS jitter spikes.
	delta := pt.Vec2().Sub(a.prevPt.Vec2())
	dist := delta.Len()
	dt := ligatureDefaultFrameDtSec
	if !a.prevPt.T.IsZero() && !pt.T.IsZero() {
		rawDt := pt.T.Sub(a.prevPt.T).Seconds()
		if isFinite(rawDt) && rawDt > 0 {
			dt = clamp(rawDt, minFrameDtSec, maxFrameDtSec)
		} else {
			dt = minFrameDtSec
		}
	}
	a.prevPt = pt
	a.cumDist += dist

	// Layer 2 kinematics: EMA-smoothed velocity & acceleration.
	instSpeed := dist / dt
	prevEmaSpeed := a.emaSpeed
	if !a.hasSpeed {
		a.emaSpeed = instSpeed
		a.hasSpeed = true
	} else {
		a.emaSpeed = a.emaSpeed + (instSpeed-a.emaSpeed)*ligatureSpeedEMAAlpha
	}

	var instAccel float64
	if idx == 1 {
		instAccel = 0
	} else {
		instAccel = (a.emaSpeed - prevEmaSpeed) / dt
	}
	if !a.hasAccel {
		a.emaAccel = instAccel
		a.hasAccel = true
	} else {
		a.emaAccel = a.emaAccel + (instAccel-a.emaAccel)*ligatureAccelEMAAlpha
	}

	// Update movement direction & turnaround angle when displacement is meaningful.
	hasStepDir := dist >= ligatureMinDirStep
	var currDir Vec2
	var turnDeg float64
	inRevSector := false
	if hasStepDir {
		currDir = delta.Scale(1.0 / dist)
		turnDeg = a.maxTurnAngleDeg(currDir)
		angDeg := math.Atan2(currDir.Y, currDir.X) * (180.0 / math.Pi)
		inRevSector = inSectorDeg(angDeg, a.cfg.ReverseSectorMinDeg, a.cfg.ReverseSectorMaxDeg)
		a.lastDir = currDir
		a.hasLastDir = true
	} else if a.hasLastDir {
		currDir = a.lastDir
		angDeg := math.Atan2(currDir.Y, currDir.X) * (180.0 / math.Pi)
		inRevSector = inSectorDeg(angDeg, a.cfg.ReverseSectorMinDeg, a.cfg.ReverseSectorMaxDeg)
	}

	// Evaluate state machine.
	if a.state == LigatureJumping {
		shouldExit := false
		// Exit condition 1: speed drops back into writing range (low hysteresis barrier).
		if a.emaSpeed <= a.cfg.ExitSpeedThreshold {
			shouldExit = true
		}
		// Exit condition 2: clear landing direction change >= ExitTurnAngleDeg.
		if !shouldExit && dist >= ligatureExitTurnMinStep && a.hasJumpDir {
			if angleBetweenDeg(a.jumpDir, currDir) >= a.cfg.ExitTurnAngleDeg {
				shouldExit = true
			}
		}

		if shouldExit {
			a.state = LigatureWriting
			a.hasJumpDir = false
			a.settleCount = 0
			a.clearPreJump()
			a.cancelCandidate()
			// Reset direction history so the landing turn itself cannot re-trigger a jump.
			a.dirHistHead = 0
			a.dirHistCount = 0
			if hasStepDir {
				a.pushDirHistory(currDir)
			}
			a.recordWritingY(pt.Y)
			a.blend = math.Max(0.0, a.blend-a.blendStep())
			s := a.sampleFromBlend(LigatureWriting, a.blend)
			a.samples = append(a.samples, s)
			return s
		}

		// Remain in LigatureJumping: update smoothed jump heading and ramp blend to 1.0.
		if hasStepDir {
			if !a.hasJumpDir {
				a.jumpDir = currDir
				a.hasJumpDir = true
			} else {
				blended := a.jumpDir.Scale(1.0 - ligatureJumpDirEMAAlpha).Add(currDir.Scale(ligatureJumpDirEMAAlpha))
				if blended.LenSq() > 1e-8 {
					a.jumpDir = blended.Norm()
				}
			}
		}
		a.blend = math.Min(1.0, a.blend+a.blendStep())
		s := a.sampleFromBlend(LigatureJumping, a.blend)
		a.samples = append(a.samples, s)
		return s
	}

	// Currently in LigatureWriting.
	a.settleCount++

	// Advance or expire any pre-jump arming (turnaround / near-stop).
	if a.preJumpArmed {
		a.preJumpFrames++
		a.preJumpArc += dist
		if a.preJumpFrames > ligaturePreJumpMaxFrames || a.preJumpArc > ligaturePreJumpMaxArc {
			a.clearPreJump()
		}
	}

	// Arm pre-jump on near-stop pause or sharp turnaround (after landing settles).
	if !a.candActive && a.settleCount >= ligaturePostExitSettle {
		if a.emaSpeed <= a.cfg.StopSpeedThreshold || instSpeed <= a.cfg.StopSpeedThreshold {
			a.preJumpArmed = true
			a.preJumpIdx = idx
			a.preJumpFrames = 0
			a.preJumpArc = 0
			a.preJumpWasTurn = false
		}
		if hasStepDir && turnDeg >= a.cfg.ReversalAngleDeg {
			a.preJumpArmed = true
			a.preJumpIdx = idx
			a.preJumpFrames = 0
			a.preJumpArc = 0
			a.preJumpWasTurn = true
		}
	}

	accelSurge := a.emaAccel >= a.cfg.AccelPulseThreshold || instAccel >= a.cfg.AccelPulseThreshold
	revFast := inRevSector && (a.emaSpeed >= a.cfg.ReverseSpeedThreshold || instSpeed >= a.cfg.ReverseSpeedThreshold)
	ballisticLaunch := a.preJumpArmed && accelSurge && instSpeed > a.cfg.StopSpeedThreshold

	if !a.candActive {
		if revFast || ballisticLaunch {
			startIdx := idx
			initialArc := dist
			if ballisticLaunch && a.preJumpWasTurn && a.preJumpIdx < idx && a.preJumpIdx >= 0 {
				// Anchor at the turnaround vertex if motion already began there.
				startIdx = a.preJumpIdx
				initialArc = a.preJumpArc + dist
			}
			a.candActive = true
			a.candStartIdx = startIdx
			a.candStartBlend = a.blend
			a.candMinLen = math.Max(a.cfg.MinJumpLength, 0.25*a.estCharHeight)
			a.candArcLen = initialArc
			a.candFrames = 1
			a.candDir = currDir
			a.candHasDir = hasStepDir
			a.candPeakSpeed = math.Max(instSpeed, a.emaSpeed)
			a.candPeakAccel = math.Max(instAccel, a.emaAccel)
			a.candReverse = revFast
			a.candBallistic = ballisticLaunch
			a.clearPreJump()
		}
	} else {
		// Update active delayed-backtracking candidate.
		a.candArcLen += dist
		a.candFrames++
		if instSpeed > a.candPeakSpeed {
			a.candPeakSpeed = instSpeed
		}
		if a.emaSpeed > a.candPeakSpeed {
			a.candPeakSpeed = a.emaSpeed
		}
		if instAccel > a.candPeakAccel {
			a.candPeakAccel = instAccel
		}
		if a.emaAccel > a.candPeakAccel {
			a.candPeakAccel = a.emaAccel
		}
		if revFast {
			a.candReverse = true
		}
		if accelSurge {
			a.candBallistic = true
		}

		// Check candidate cancellation before promotion (protects short hooks/flicks
		// that slow down or turn sharply before reaching MinJumpLength).
		cancelled := false
		// Allow 2 initial ramp frames during a ballistic launch while EMA speed climbs.
		if a.emaSpeed < a.cfg.ExitSpeedThreshold && !(a.candBallistic && a.candFrames <= 2 && a.emaAccel > 0) {
			cancelled = true
		}
		if !cancelled && dist >= ligatureExitTurnMinStep && a.candHasDir {
			if angleBetweenDeg(a.candDir, currDir) >= a.cfg.ExitTurnAngleDeg {
				cancelled = true
			}
		}
		if !cancelled && a.candReverse && !a.candBallistic && hasStepDir && !inRevSector && a.emaSpeed < a.cfg.ReverseSpeedThreshold {
			cancelled = true
		}

		if cancelled {
			a.cancelCandidate()
		} else if hasStepDir {
			if !a.candHasDir {
				a.candDir = currDir
				a.candHasDir = true
			} else {
				blended := a.candDir.Scale(1.0 - ligatureJumpDirEMAAlpha).Add(currDir.Scale(ligatureJumpDirEMAAlpha))
				if blended.LenSq() > 1e-8 {
					a.candDir = blended.Norm()
				}
			}
		}
	}

	// Layer 1 Length Gate + Delayed Backtracking Promotion:
	// Promote ONLY when cumulative candidate arc length reaches candMinLen AND
	// ballistic/reverse speed is confirmed (protecting normal writing strokes like 横撇).
	if a.candActive && a.candArcLen >= a.candMinLen && a.candidateSpeedConfirmed() {
		startIdx := a.candStartIdx
		if startIdx < 0 {
			startIdx = 0
		}
		if startIdx > idx {
			startIdx = idx
		}

		// Append placeholder for current sample, then retroactively rewrite [startIdx..idx].
		a.samples = append(a.samples, LigatureSample{})
		b := a.candStartBlend
		step := a.blendStep()
		for k := startIdx; k <= idx; k++ {
			b = math.Min(1.0, b+step)
			a.samples[k] = a.sampleFromBlend(LigatureJumping, b)
		}

		a.state = LigatureJumping
		a.blend = b
		if a.candHasDir {
			a.jumpDir = a.candDir
			a.hasJumpDir = true
		} else if hasStepDir {
			a.jumpDir = currDir
			a.hasJumpDir = true
		}
		a.cancelCandidate()
		a.clearPreJump()
		a.lastBacktracked = true
		a.lastBacktrackStart = startIdx
		return a.samples[idx]
	}

	// Remain in LigatureWriting (even if candidate is still accumulating < candMinLen).
	if !a.candActive {
		a.recordWritingY(pt.Y)
	}
	if hasStepDir {
		a.pushDirHistory(currDir)
	}
	a.blend = math.Max(0.0, a.blend-a.blendStep())
	s := a.sampleFromBlend(LigatureWriting, a.blend)
	a.samples = append(a.samples, s)
	return s
}

func (a *LigatureAnalyzer) candidateSpeedConfirmed() bool {
	if a.candReverse && a.candPeakSpeed >= a.cfg.ReverseSpeedThreshold {
		return true
	}
	if a.candBallistic && a.candPeakAccel >= a.cfg.AccelPulseThreshold {
		floor := math.Max(a.cfg.ExitSpeedThreshold*1.35, a.cfg.StopSpeedThreshold*1.75)
		if a.cfg.ReverseSpeedThreshold < floor {
			floor = a.cfg.ReverseSpeedThreshold
		}
		if a.candPeakSpeed >= floor && a.emaSpeed >= a.cfg.ExitSpeedThreshold {
			return true
		}
	}
	return false
}

func (a *LigatureAnalyzer) blendStep() float64 {
	if a.cfg.TransitionFrames <= 1 {
		return 1.0
	}
	return 1.0 / float64(a.cfg.TransitionFrames)
}

func (a *LigatureAnalyzer) sampleFromBlend(state LigatureState, blend float64) LigatureSample {
	b := clamp(blend, 0.0, 1.0)
	return LigatureSample{
		State:      state,
		WidthScale: 1.0 + (a.cfg.JumpWidthScale-1.0)*b,
		AlphaScale: 1.0 + (a.cfg.JumpAlphaScale-1.0)*b,
	}
}

func (a *LigatureAnalyzer) recordWritingY(y float64) {
	if !isFinite(y) {
		return
	}
	if !a.hasWritingY {
		a.hasWritingY = true
		a.writingMinY = y
		a.writingMaxY = y
		a.estCharHeight = 0
		return
	}
	if y < a.writingMinY {
		a.writingMinY = y
	}
	if y > a.writingMaxY {
		a.writingMaxY = y
	}
	a.estCharHeight = a.writingMaxY - a.writingMinY
}

func (a *LigatureAnalyzer) pushDirHistory(dir Vec2) {
	a.dirHist[a.dirHistHead] = dirHistoryEntry{
		dir:     dir,
		cumDist: a.cumDist,
	}
	a.dirHistHead = (a.dirHistHead + 1) % ligatureDirHistoryCap
	if a.dirHistCount < ligatureDirHistoryCap {
		a.dirHistCount++
	}
}

func (a *LigatureAnalyzer) maxTurnAngleDeg(currDir Vec2) float64 {
	if a.dirHistCount == 0 {
		return 0
	}
	maxDeg := 0.0
	for k := 0; k < a.dirHistCount; k++ {
		idx := (a.dirHistHead - 1 - k + ligatureDirHistoryCap) % ligatureDirHistoryCap
		e := a.dirHist[idx]
		if a.cumDist-e.cumDist > ligatureTurnWindowArc {
			break
		}
		deg := angleBetweenDeg(e.dir, currDir)
		if deg > maxDeg {
			maxDeg = deg
		}
	}
	return maxDeg
}

func (a *LigatureAnalyzer) clearPreJump() {
	a.preJumpArmed = false
	a.preJumpIdx = -1
	a.preJumpFrames = 0
	a.preJumpArc = 0
	a.preJumpWasTurn = false
}

func (a *LigatureAnalyzer) cancelCandidate() {
	a.candActive = false
	a.candStartIdx = -1
	a.candStartBlend = 0
	a.candMinLen = 0
	a.candArcLen = 0
	a.candFrames = 0
	a.candDir = Vec2{}
	a.candHasDir = false
	a.candPeakSpeed = 0
	a.candPeakAccel = 0
	a.candReverse = false
	a.candBallistic = false
}

// AnalyzeLigature is a pure batch helper that evaluates the 4-layer kinematic
// ligature state machine across points and returns a 1-to-1 slice of
// LigatureSamples. When cfg.Enabled is false, all samples are LigatureWriting
// with WidthScale=1.0 and AlphaScale=1.0.
func AnalyzeLigature(points []RawPoint, cfg LigatureConfig) []LigatureSample {
	n := len(points)
	if n == 0 {
		return nil
	}
	if !cfg.Enabled {
		out := make([]LigatureSample, n)
		for i := range out {
			out[i] = LigatureSample{
				State:      LigatureWriting,
				WidthScale: 1.0,
				AlphaScale: 1.0,
			}
		}
		return out
	}

	a := NewLigatureAnalyzer(cfg)
	a.samples = make([]LigatureSample, 0, n)
	for _, pt := range points {
		a.Push(pt)
	}
	return a.samples
}

func angleBetweenDeg(a, b Vec2) float64 {
	la := a.Len()
	lb := b.Len()
	if la <= 1e-9 || lb <= 1e-9 {
		return 0
	}
	dot := clamp(a.Dot(b)/(la*lb), -1.0, 1.0)
	return math.Acos(dot) * (180.0 / math.Pi)
}

func normalizeAngleDeg(deg float64) float64 {
	deg = math.Mod(deg, 360.0)
	if deg > 180.0 {
		deg -= 360.0
	} else if deg < -180.0 {
		deg += 360.0
	}
	return deg
}

func inSectorDeg(angDeg, minDeg, maxDeg float64) bool {
	a := normalizeAngleDeg(angDeg)
	lo := normalizeAngleDeg(minDeg)
	hi := normalizeAngleDeg(maxDeg)
	if lo <= hi {
		return a >= lo && a <= hi
	}
	return a >= lo || a <= hi
}
