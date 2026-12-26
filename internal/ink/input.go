package ink

import (
	"math"
	"strings"
	"time"
)

// HoldKey identifies the keyboard key used for Hold-to-Draw pen-down mode
// (Spec Section 4.1: Space or Z, configurable).
type HoldKey string

const (
	HoldKeySpace HoldKey = "Space"
	HoldKeyZ     HoldKey = "Z"
)

// NormalizeHoldKey canonicalizes user/platform key names (" ", "space", "KeySpace" -> HoldKeySpace;
// "z", "Z", "KeyZ" -> HoldKeyZ). Unknown keys are trimmed and returned as-is.
func NormalizeHoldKey(key string) HoldKey {
	k := strings.TrimSpace(key)
	switch strings.ToLower(k) {
	case "", " ", "space", "spacebar", "keyspace":
		if key == " " || strings.EqualFold(k, "space") || strings.EqualFold(k, "spacebar") || strings.EqualFold(k, "keyspace") {
			return HoldKeySpace
		}
		return ""
	case "z", "keyz":
		return HoldKeyZ
	default:
		return HoldKey(k)
	}
}

const (
	// DefaultPrecisionScale is the default Hold-to-Draw "Sniper Button" software
	// low-DPI delta multiplier (0.50x = half speed for ultra-steady handwriting).
	DefaultPrecisionScale = 0.50
	// MinPrecisionScale and MaxPrecisionScale clamp the configurable PrecisionScale.
	MinPrecisionScale = 0.35
	MaxPrecisionScale = 1.00

	// sniperWarpThreshold is the minimum divergence (logical DIPs) between the
	// sniper pen-up nib position and rawCursor that requests an OS cursor warp.
	sniperWarpThreshold = 0.5
	// hoverOffsetDecayDistance is the exponential decay length constant (logical
	// DIPs of pointer travel) used to smoothly bleed off hoverOffset on platforms
	// without OS cursor warp.
	hoverOffsetDecayDistance = 90.0
	// hoverOffsetMaxDecayRatio caps how fast hoverOffset shrinks per pixel of raw
	// pointer travel so the visible nib never moves backwards against the user's hand.
	hoverOffsetMaxDecayRatio = 0.35
	// hoverOffsetEpsilon snaps sub-quarter-pixel residual hoverOffset cleanly to zero.
	hoverOffsetEpsilon = 0.25
	// implicitWarpSnapTolerance is the tolerance (logical DIPs) for detecting an
	// OS cursor warp that arrived as OnPointerMove without an explicit OnCursorWarped.
	implicitWarpSnapTolerance = 2.0
)

// ClampPrecisionScale clamps a Hold-to-Draw precision delta scale to [0.35, 1.0].
func ClampPrecisionScale(v float64) float64 {
	return clamp(v, MinPrecisionScale, MaxPrecisionScale)
}

// InputConfig configures the Hold-to-Draw input decoupling state machine.
type InputConfig struct {
	// HoldToDrawEnabled enables keyboard hold (Space / Z) as primary pen-down.
	HoldToDrawEnabled bool
	// TriggerKey is the keyboard key that engages pen-down while held (default HoldKeySpace).
	TriggerKey HoldKey
	// MouseFallbackEnabled keeps traditional left mouse button press as fallback pen-down.
	MouseFallbackEnabled bool
	// Smoothing controls optional stabilization of the rendered centerline only.
	Smoothing float64
	// DwellRadius is the movement threshold (px) used for DwellDuration tracking.
	DwellRadius float64
	// SniperSlowdownEnabled enables software low-DPI delta scaling during keyboard Hold-to-Draw.
	SniperSlowdownEnabled bool
	// PrecisionScale scales pointer movement deltas while SniperSlowdownEnabled is active
	// (default 0.50, clamped to [0.35, 1.0]).
	PrecisionScale float64
}

// DefaultInputConfig returns the recommended Hold-to-Draw configuration:
// Space key primary pen-down + mouse left-button fallback + balanced 0.5 smoothing
// + 0.50x Sniper Slowdown during keyboard Hold-to-Draw.
func DefaultInputConfig() InputConfig {
	return InputConfig{
		HoldToDrawEnabled:     true,
		TriggerKey:            HoldKeySpace,
		MouseFallbackEnabled:  true,
		Smoothing:             0.5,
		DwellRadius:           DefaultSnapConfig().DwellRadius,
		SniperSlowdownEnabled: true,
		PrecisionScale:        DefaultPrecisionScale,
	}
}

// InputAction classifies the state transition produced by an input event.
type InputAction int

const (
	ActionNone InputAction = iota
	ActionCursorMove
	ActionStrokeStart
	ActionStrokeUpdate
	ActionStrokeEnd
	ActionErase
)

// String returns a human-readable name for the InputAction.
func (a InputAction) String() string {
	switch a {
	case ActionNone:
		return "None"
	case ActionCursorMove:
		return "CursorMove"
	case ActionStrokeStart:
		return "StrokeStart"
	case ActionStrokeUpdate:
		return "StrokeUpdate"
	case ActionStrokeEnd:
		return "StrokeEnd"
	case ActionErase:
		return "Erase"
	default:
		return "Unknown"
	}
}

// InputResult carries the outcome of an InputController event method.
type InputResult struct {
	Action         InputAction
	Point          RawPoint     // latest document target (or cursor/erase position)
	Points         []RawPoint   // unfiltered document targets on ActionStrokeEnd
	Input          *StrokeInput // complete capture including button times, never predicted
	NeedCursorWarp bool         // true when a sniper-slowed stroke ended with nib != rawCursor and the OS cursor should warp to WarpPos
	WarpPos        Vec2         // target logical coordinates for OS cursor warp when NeedCursorWarp is true
}

// InputController implements the Hold-to-Draw input decoupling state machine
// (Spec Section 4.1). It cleanly decouples keyboard pen-down (`Space` / `Z`)
// and mouse left-button fallback so pressing/releasing both concurrently never
// triggers a premature pen-up, applies optional Sniper Slowdown delta scaling
// during keyboard Hold-to-Draw, manages tool mode transitions safely, and tracks
// the raw cursor independently of the virtual pen target.
type InputController struct {
	cfg  InputConfig
	mode ToolMode

	heldKey      HoldKey // the key that actually went down owns the matching release
	mouseDown    bool
	drawing      bool
	erasing      bool
	sniperActive bool

	hasCursor   bool
	rawCursor   Vec2
	virtualPos  Vec2
	hoverOffset Vec2 // virtual nib minus rawCursor until warp or gradual hover decay
	pendingWarp bool

	mouseSource, activeMouse RelativeMouse
	mouseGain                float64
	clutched                 bool
	firstLegacyMove          time.Time

	viewScale    float64 // local DIPs per document DIP, latched on pen down
	capture      StrokeInput
	pressure     pressureTracker
	dwellAnchor  Vec2
	lastMoveTime time.Time
}

// NewInputController creates an InputController initialized in ToolPassThrough mode.
func NewInputController(cfg InputConfig) *InputController {
	cfg = sanitizeInputConfig(cfg)
	return &InputController{
		cfg:       cfg,
		mode:      ToolPassThrough,
		viewScale: 1,
	}
}

func sanitizeInputConfig(cfg InputConfig) InputConfig {
	if cfg.TriggerKey == "" {
		cfg.TriggerKey = HoldKeySpace
	} else {
		cfg.TriggerKey = NormalizeHoldKey(string(cfg.TriggerKey))
	}
	cfg.Smoothing = clamp(cfg.Smoothing, 0, 1)
	if cfg.DwellRadius <= 0 {
		cfg.DwellRadius = DefaultSnapConfig().DwellRadius
	}
	if !isFinite(cfg.PrecisionScale) || cfg.PrecisionScale <= 0 {
		cfg.PrecisionScale = DefaultPrecisionScale
	} else {
		cfg.PrecisionScale = ClampPrecisionScale(cfg.PrecisionScale)
	}
	return cfg
}

// Config returns the active InputConfig.
func (c *InputController) Config() InputConfig {
	return c.cfg
}

// SetConfig updates Hold-to-Draw and smoothing settings.
func (c *InputController) SetConfig(cfg InputConfig) {
	cfg = sanitizeInputConfig(cfg)
	c.cfg = cfg
}

// SetTriggerKey changes the Hold-to-Draw trigger key (e.g. HoldKeySpace or HoldKeyZ).
func (c *InputController) SetTriggerKey(key HoldKey) {
	norm := NormalizeHoldKey(string(key))
	if norm == "" {
		return
	}
	c.cfg.TriggerKey = norm
}

// SetHoldToDraw toggles keyboard Hold-to-Draw mode.
func (c *InputController) SetHoldToDraw(enabled bool) {
	c.cfg.HoldToDrawEnabled = enabled
}

// SetMouseFallback toggles mouse left-button fallback pen-down.
func (c *InputController) SetMouseFallback(enabled bool) {
	c.cfg.MouseFallbackEnabled = enabled
}

// SetViewScale describes the pointer coordinate system for the next stroke.
// The nib and host cursor stay in view coordinates. Targets, velocity and
// geometry use document DIPs from the first sample, even in a magnified pad.
func (c *InputController) SetViewScale(scale float64) {
	if !isFinite(scale) || scale <= 0 {
		scale = 1
	}
	c.viewScale = scale
}

// SetSmoothing updates the rendering preference without changing capture.
func (c *InputController) SetSmoothing(smoothing float64) {
	c.cfg.Smoothing = clamp(smoothing, 0, 1)
}

// SetSniperSlowdown enables or disables Hold-to-Draw software low-DPI delta scaling.
func (c *InputController) SetSniperSlowdown(enabled bool) {
	c.cfg.SniperSlowdownEnabled = enabled
	if !enabled && !c.drawing {
		c.sniperActive = false
	}
}

// SetPrecisionScale updates the Hold-to-Draw sniper delta scale in [0.35, 1.0].
func (c *InputController) SetPrecisionScale(scale float64) {
	if !isFinite(scale) || scale <= 0 {
		c.cfg.PrecisionScale = DefaultPrecisionScale
		return
	}
	c.cfg.PrecisionScale = ClampPrecisionScale(scale)
}

// IsSniperActive reports whether software low-DPI delta scaling is currently
// engaged on the active stroke.
func (c *InputController) IsSniperActive() bool {
	return c.drawing && c.sniperActive
}

// Mode returns the current ToolMode.
func (c *InputController) Mode() ToolMode {
	return c.mode
}

// SetMode transitions the controller to a new ToolMode. If a stroke is
// currently active, it is cleanly finalized and returned as ActionStrokeEnd.
// Held key/mouse latches are cleared on every mode transition so switching tools
// (e.g. clicking a toolbar button or pressing a hotkey mid-hold) never leaves a
// stuck latch that swallows the next stroke.
func (c *InputController) SetMode(mode ToolMode, now time.Time) InputResult {
	if mode == c.mode {
		return InputResult{Action: ActionNone}
	}
	prevMode := c.mode
	var res InputResult
	if c.drawing {
		res = c.finishStroke(ensureTime(now))
	}
	c.erasing = false
	c.heldKey = ""
	c.mouseDown = false
	c.sniperActive = false
	c.mode = mode
	if mode == ToolPassThrough {
		c.hoverOffset = Vec2{}
		c.pendingWarp = false
		c.virtualPos = c.rawCursor
	} else if prevMode == ToolPassThrough && c.hasCursor {
		c.hoverOffset = Vec2{}
		c.pendingWarp = false
		c.virtualPos = c.rawCursor
	}
	return res
}

// IsDrawing reports whether a stroke is actively being drawn.
func (c *InputController) IsDrawing() bool { return c.drawing }

// IsErasing reports whether the eraser is actively engaged.
func (c *InputController) IsErasing() bool { return c.erasing }

// IsPenDown reports whether either Hold-to-Draw key or mouse fallback is engaged.
func (c *InputController) IsPenDown() bool { return c.isEngaged() }

// NibPosition returns the exact virtual target in the host view, without filtering or prediction.
func (c *InputController) NibPosition() (Vec2, bool) {
	return c.virtualPos, c.hasCursor
}

// RawCursorPosition returns the latest unfiltered pointer position.
func (c *InputController) RawCursorPosition() (Vec2, bool) {
	return c.rawCursor, c.hasCursor
}

// HoverOffset returns the residual offset (visual nib minus rawCursor) retained
// after an unwarped sniper-slowed stroke; zero once OS-warped or smoothly bled off.
func (c *InputController) HoverOffset() Vec2 {
	return c.hoverOffset
}

// OnCursorWarped notifies InputController that the host OS successfully warped
// the system cursor to logical coordinates (x, y) (typically res.WarpPos after
// a sniper-slowed stroke ended). It aligns rawCursor with (x, y) and clears
// any residual hover offset so hover resumes 1:1 with zero visual discontinuity.
func (c *InputController) OnCursorWarped(x, y float64) {
	if !isFinite(x) || !isFinite(y) {
		return
	}
	pos := Vec2{X: x, Y: y}
	c.rawCursor = pos
	c.hasCursor = true
	c.hoverOffset = Vec2{}
	c.pendingWarp = false
	if !c.drawing {
		c.virtualPos = pos
	}
}

// SampleCount reports the number of real targets, excluding any preview tip.
func (c *InputController) SampleCount() int { return len(c.capture.Targets) }

// ActivePoints returns a copy of the unfiltered document targets in the
// currently active stroke (nil if not drawing).
func (c *InputController) ActivePoints() []RawPoint {
	if !c.drawing || len(c.capture.Targets) == 0 {
		return nil
	}
	out := make([]RawPoint, len(c.capture.Targets))
	copy(out, c.capture.Targets)
	return out
}

// PredictedNib returns a transient 1-frame predicted nib coordinate while
// actively drawing (and false when hovering, stopped, or right after a corner
// reset). It never mutates recorded stroke points.
func (c *InputController) PredictedNib(horizon time.Duration) (Vec2, bool) {
	if !c.drawing || len(c.capture.Targets) < 2 {
		return c.virtualPos, false
	}
	pred, ok := PredictStrokeTip(c.capture.Targets, horizon)
	if !ok {
		return c.virtualPos, false
	}
	return pred.Vec2().Scale(c.capture.Scale), true
}

// PredictedPoints returns a fresh copy of ActivePoints with a single transient
// 1-frame predicted tip appended when moving smoothly. It NEVER mutates the
// controller's recorded targets.
func (c *InputController) PredictedPoints(horizon time.Duration) []RawPoint {
	if !c.drawing || len(c.capture.Targets) == 0 {
		return nil
	}
	if len(c.capture.Targets) < 2 {
		return c.ActivePoints()
	}
	pred, ok := PredictStrokeTip(c.capture.Targets, horizon)
	if !ok {
		return c.ActivePoints()
	}
	out := make([]RawPoint, len(c.capture.Targets)+1)
	copy(out, c.capture.Targets)
	out[len(c.capture.Targets)] = pred
	return out
}

// DwellDuration returns how long the pointer has remained within DwellRadius
// during the current active stroke. Returns 0 when not drawing.
func (c *InputController) DwellDuration(now time.Time) time.Duration {
	if !c.drawing || c.lastMoveTime.IsZero() || now.IsZero() {
		return 0
	}
	d := now.Sub(c.lastMoveTime)
	if d < 0 {
		return 0
	}
	return d
}

// OnPointerMove updates pointer coordinates and advances any active stroke or
// erase drag.
func (c *InputController) OnPointerMove(x, y float64, t time.Time) InputResult {
	if !isFinite(x) || !isFinite(y) {
		return InputResult{Action: ActionNone}
	}
	t = ensureTime(t)
	prevRaw := c.rawCursor
	hadCursor := c.hasCursor
	c.rawCursor = Vec2{X: x, Y: y}
	c.hasCursor = true

	if c.mode == ToolPassThrough {
		// Keep the nib aligned with rawCursor so re-entering Draw Mode
		// immediately displays the nib crosshair at the current cursor location.
		c.hoverOffset = Vec2{}
		c.pendingWarp = false
		c.virtualPos = c.rawCursor
		return InputResult{Action: ActionNone}
	}

	if c.erasing && c.mode == ToolEraser {
		c.pendingWarp = false
		if hadCursor && c.hoverOffset.Len() > 0 {
			c.decayHoverOffset(c.rawCursor.Sub(prevRaw).Len())
		}
		eff := c.effectiveCursor()
		c.virtualPos = eff
		return InputResult{
			Action: ActionErase,
			Point:  RawPoint{X: eff.X, Y: eff.Y, T: t},
		}
	}

	if c.drawing && c.mode.IsDrawingTool() {
		c.pendingWarp = false
		if c.activeMouse != nil {
			c.recordPointer(t)
			if c.firstLegacyMove.IsZero() && c.rawCursor != prevRaw {
				c.firstLegacyMove = t
			}
			// Keep host cursor tracking for fallback and pen-up warp. Only
			// raw reports move the virtual pen while this source owns it.
			return InputResult{Action: ActionNone}
		}
		if !hadCursor || len(c.capture.Targets) == 0 {
			c.virtualPos = c.effectiveCursor()
		} else if c.sniperActive {
			delta := c.rawCursor.Sub(prevRaw)
			c.virtualPos = c.virtualPos.Add(delta.Scale(c.capture.Gain))
		} else {
			c.virtualPos = c.effectiveCursor()
		}
		return InputResult{Action: ActionStrokeUpdate, Point: c.recordSample(t)}
	}

	// Hovering (not drawing, not erasing).
	if c.pendingWarp {
		c.pendingWarp = false
		if hadCursor {
			offsetLen := c.hoverOffset.Len()
			expectedWarp := prevRaw.Add(c.hoverOffset)
			if offsetLen > sniperWarpThreshold &&
				c.rawCursor.Dist(expectedWarp) <= implicitWarpSnapTolerance &&
				c.rawCursor.Dist(prevRaw) >= 0.5*offsetLen {
				// Host OS warped the cursor directly to the sniper pen-up nib position
				// (without an explicit OnCursorWarped call): zero hoverOffset seamlessly.
				c.hoverOffset = Vec2{}
				c.virtualPos = c.rawCursor
				return InputResult{
					Action: ActionCursorMove,
					Point:  RawPoint{X: c.virtualPos.X, Y: c.virtualPos.Y, T: t},
				}
			}
		}
	}

	if hadCursor && c.hoverOffset.Len() > 0 {
		c.decayHoverOffset(c.rawCursor.Sub(prevRaw).Len())
	}
	c.virtualPos = c.effectiveCursor()

	return InputResult{
		Action: ActionCursorMove,
		Point:  RawPoint{X: c.virtualPos.X, Y: c.virtualPos.Y, T: t},
	}
}

// OnKeyDown handles a key-press event. If the key matches TriggerKey and
// HoldToDrawEnabled is true, engages pen-down (ignoring OS key auto-repeat).
// Returns (result, handled) where handled is true if the key was consumed as
// the Hold-to-Draw trigger key.
func (c *InputController) OnKeyDown(key string, t time.Time) (InputResult, bool) {
	if c.mode == ToolPassThrough || !c.cfg.HoldToDrawEnabled {
		return InputResult{Action: ActionNone}, false
	}
	if !c.matchesTriggerKey(key) {
		return InputResult{Action: ActionNone}, false
	}
	// Ignore OS key auto-repeat while already held.
	if c.heldKey != "" {
		return InputResult{Action: ActionNone}, true
	}
	wasEngaged := c.isEngaged()
	c.heldKey = c.cfg.TriggerKey
	if wasEngaged {
		// The first trigger owns the gain until both triggers are released.
		return InputResult{Action: ActionNone}, true
	}
	return c.engage(ensureTime(t), true), true
}

// OnKeyUp handles a key-release event. Only lifts the pen when no other input
// (e.g. mouse left button fallback) remains engaged.
func (c *InputController) OnKeyUp(key string, t time.Time) (InputResult, bool) {
	if !c.matchesTriggerKey(key) {
		return InputResult{Action: ActionNone}, false
	}
	if c.heldKey == "" {
		return InputResult{Action: ActionNone}, c.cfg.HoldToDrawEnabled && c.mode != ToolPassThrough
	}
	c.heldKey = ""
	if c.isEngaged() {
		// Mouse fallback is still held down -> do NOT lift pen prematurely.
		return InputResult{Action: ActionNone}, true
	}
	return c.disengage(ensureTime(t)), true
}

// OnMouseDown handles a left mouse button press (fallback pen-down).
func (c *InputController) OnMouseDown(t time.Time) InputResult {
	return c.OnPointerDown(t, true)
}

// OnPointerDown allows an absolute touchpad or stylus to explicitly opt out
// of relative mouse input even if a mouse is connected.
func (c *InputController) OnPointerDown(t time.Time, mouse bool) InputResult {
	if c.mode == ToolPassThrough || !c.cfg.MouseFallbackEnabled {
		return InputResult{Action: ActionNone}
	}
	if c.mouseDown {
		return InputResult{Action: ActionNone}
	}
	wasEngaged := c.isEngaged()
	c.mouseDown = true
	if wasEngaged {
		// Keyboard Hold-to-Draw is already active -> continue seamlessly.
		return InputResult{Action: ActionNone}
	}
	return c.engage(ensureTime(t), mouse)
}

// OnMouseUp handles a left mouse button release. Only lifts the pen when the
// Hold-to-Draw trigger key is not currently held.
func (c *InputController) OnMouseUp(t time.Time) InputResult {
	if !c.mouseDown {
		return InputResult{Action: ActionNone}
	}
	c.mouseDown = false
	if c.isEngaged() {
		// Trigger key is still held down -> do NOT lift pen prematurely.
		return InputResult{Action: ActionNone}
	}
	return c.disengage(ensureTime(t))
}

// OnFocusLost safely releases any latched key/mouse state and completes an
// in-progress stroke so keys never stay stuck after window focus changes.
func (c *InputController) OnFocusLost(t time.Time) InputResult {
	c.heldKey = ""
	c.mouseDown = false
	return c.disengage(ensureTime(t))
}

// Cancel aborts any active stroke without emitting ActionStrokeEnd and clears
// held input latches.
func (c *InputController) Cancel() {
	wasSniper := c.sniperActive || c.activeMouse != nil
	c.stopMouse()
	c.heldKey = ""
	c.mouseDown = false
	c.drawing = false
	c.erasing = false
	c.sniperActive = false
	c.capture = StrokeInput{}
	c.lastMoveTime = time.Time{}
	if wasSniper && c.hasCursor {
		c.retainNibOffset()
		c.pendingWarp = false
	}
}

func (c *InputController) isEngaged() bool {
	return c.heldKey != "" || c.mouseDown
}

func (c *InputController) matchesTriggerKey(key string) bool {
	if c.heldKey != "" {
		return NormalizeHoldKey(key) == c.heldKey
	}
	return NormalizeHoldKey(key) == c.cfg.TriggerKey
}

func (c *InputController) engage(t time.Time, mouse bool) InputResult {
	c.pendingWarp = false
	if c.mode == ToolPassThrough {
		return InputResult{Action: ActionNone}
	}
	if c.mode == ToolEraser {
		c.erasing = true
		if !c.hasCursor {
			return InputResult{Action: ActionNone}
		}
		eff := c.effectiveCursor()
		return InputResult{
			Action: ActionErase,
			Point:  RawPoint{X: eff.X, Y: eff.Y, T: t},
		}
	}
	if !c.mode.IsDrawingTool() {
		return InputResult{Action: ActionNone}
	}

	c.drawing = true
	c.sniperActive = c.cfg.SniperSlowdownEnabled && c.heldKey != ""
	c.capture = StrokeInput{DownAt: t, Scale: c.viewScale, Gain: 1}
	if c.sniperActive {
		c.capture.Gain = c.cfg.PrecisionScale
	}
	c.pressure = pressureTracker{}
	c.lastMoveTime = t
	if !c.hasCursor {
		return InputResult{Action: ActionStrokeStart}
	}
	if mouse && c.mode == ToolPen && c.mouseSource != nil && c.mouseSource.Begin() {
		c.activeMouse = c.mouseSource
		c.capture.MouseGain = c.mouseGain
	}
	c.virtualPos = c.effectiveCursor()
	return InputResult{Action: ActionStrokeStart, Point: c.recordSample(t)}
}

func (c *InputController) recordSample(t time.Time) RawPoint {
	c.recordPointer(t)
	return c.recordTarget(t)
}

func (c *InputController) recordPointer(t time.Time) {
	c.capture.RawPoints = append(c.capture.RawPoints, RawPoint{X: c.rawCursor.X, Y: c.rawCursor.Y, T: t})
}

// recordTarget keeps pressure and geometry on the same document scale.
func (c *InputController) recordTarget(t time.Time) RawPoint {
	trace := &c.capture
	p := RawPoint{X: c.virtualPos.X / trace.Scale, Y: c.virtualPos.Y / trace.Scale, T: t}
	if n := len(trace.Targets); n == 0 {
		p.Pressure = 0.5
		c.dwellAnchor = p.Vec2()
		c.lastMoveTime = t
	} else {
		p.Pressure = c.pressure.next(trace.Targets[n-1], p)
		if n == 1 {
			trace.Targets[0].Pressure = p.Pressure
		}
		c.updateDwell(p.Vec2(), t)
	}
	trace.Targets = append(trace.Targets, p)
	return p
}

func (c *InputController) disengage(t time.Time) InputResult {
	if c.erasing {
		c.erasing = false
		return InputResult{Action: ActionNone}
	}
	if c.drawing {
		return c.finishStroke(t)
	}
	return InputResult{Action: ActionNone}
}

func (c *InputController) finishStroke(t time.Time) InputResult {
	c.FlushMouse(t)
	if c.activeMouse != nil && len(c.capture.MouseDeltas) == 0 {
		c.fallbackMouse()
	}
	wasSniper := c.sniperActive || c.activeMouse != nil
	c.stopMouse()
	c.drawing = false
	c.sniperActive = false
	c.lastMoveTime = time.Time{}
	result := InputResult{}
	if wasSniper && c.hasCursor {
		c.retainNibOffset()
		if c.pendingWarp {
			result.NeedCursorWarp = true
			result.WarpPos = c.virtualPos
		}
	}
	n := len(c.capture.Targets)
	if n > 0 {
		// Keyboard lifts may have no accompanying move. Keep the release time
		// for dwell and laser timing without changing the preceding sample.
		if t.After(c.capture.Targets[n-1].T) {
			c.recordTarget(t)
		}
		if last := c.capture.RawPoints[len(c.capture.RawPoints)-1]; t.After(last.T) {
			c.recordPointer(t)
		}
		c.capture.UpAt = t
		trace := c.capture
		result.Action = ActionStrokeEnd
		result.Input = &trace
		result.Points = trace.Targets
		result.Point = trace.Targets[len(trace.Targets)-1]
	}
	c.capture = StrokeInput{}
	return result
}

func (c *InputController) retainNibOffset() {
	c.hoverOffset = c.virtualPos.Sub(c.rawCursor)
	c.pendingWarp = c.hoverOffset.Len() > sniperWarpThreshold
	if !c.pendingWarp {
		c.hoverOffset = Vec2{}
	}
}

func (c *InputController) effectiveCursor() Vec2 {
	return c.rawCursor.Add(c.hoverOffset)
}

func (c *InputController) decayHoverOffset(step float64) {
	if step <= 0 {
		return
	}
	offsetLen := c.hoverOffset.Len()
	if offsetLen <= hoverOffsetEpsilon {
		c.hoverOffset = Vec2{}
		return
	}
	expDecay := offsetLen * (1.0 - math.Exp(-step/hoverOffsetDecayDistance))
	maxDecay := step * hoverOffsetMaxDecayRatio
	decay := expDecay
	if decay > maxDecay {
		decay = maxDecay
	}
	newLen := offsetLen - decay
	if newLen <= hoverOffsetEpsilon {
		c.hoverOffset = Vec2{}
		return
	}
	c.hoverOffset = c.hoverOffset.Scale(newLen / offsetLen)
}

func (c *InputController) updateDwell(pos Vec2, t time.Time) {
	rSq := c.cfg.DwellRadius * c.cfg.DwellRadius
	if pos.DistSq(c.dwellAnchor) > rSq {
		c.dwellAnchor = pos
		c.lastMoveTime = t
	}
}

func ensureTime(t time.Time) time.Time {
	if t.IsZero() {
		return time.Now()
	}
	return t
}
