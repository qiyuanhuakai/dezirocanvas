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
	// Smoothing configures the internal Spring-Mass-Damper filter in [0, 1].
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
	Point          RawPoint   // latest filtered nib point (or erase position)
	Points         []RawPoint // completed stroke points on ActionStrokeEnd
	CornerReset    bool       // true when SpringFilter2D reset inertia on a corner
	NeedCursorWarp bool       // true when a sniper-slowed stroke ended with nib != rawCursor and the OS cursor should warp to WarpPos
	WarpPos        Vec2       // target logical coordinates for OS cursor warp when NeedCursorWarp is true
}

// InputController implements the Hold-to-Draw input decoupling state machine
// (Spec Section 4.1). It cleanly decouples keyboard pen-down (`Space` / `Z`)
// and mouse left-button fallback so pressing/releasing both concurrently never
// triggers a premature pen-up, applies optional Sniper Slowdown delta scaling
// during keyboard Hold-to-Draw, manages tool mode transitions safely, and tracks
// both raw cursor and Spring-Mass-Damper filtered nib positions.
type InputController struct {
	cfg  InputConfig
	mode ToolMode

	keyDown      bool
	mouseDown    bool
	drawing      bool
	erasing      bool
	sniperActive bool

	hasCursor     bool
	rawCursor     Vec2
	virtualPos    Vec2
	filteredNib   Vec2
	hoverOffset   Vec2      // virtual nib minus rawCursor after sniper pen-up (zeroed on warp or smoothly bled off on hover)
	pendingWarp   bool      // true immediately after sniper pen-up until OnCursorWarped or next pointer move
	lastEventTime time.Time // timestamp of most recent event (for seeding cursorFilter cleanly)
	cursorFilter  *SpringFilter2D
	strokeFilter  *SpringFilter2D

	activePoints []RawPoint
	dwellAnchor  Vec2
	lastMoveTime time.Time
}

// NewInputController creates an InputController initialized in ToolPassThrough mode.
func NewInputController(cfg InputConfig) *InputController {
	cfg = sanitizeInputConfig(cfg)
	return &InputController{
		cfg:          cfg,
		mode:         ToolPassThrough,
		cursorFilter: NewSpringFilterFromSmoothing(cfg.Smoothing),
		strokeFilter: NewSpringFilterFromSmoothing(cfg.Smoothing),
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
	c.cursorFilter.SetSmoothing(cfg.Smoothing)
	c.strokeFilter.SetSmoothing(cfg.Smoothing)
}

// SetTriggerKey changes the Hold-to-Draw trigger key (e.g. HoldKeySpace or HoldKeyZ).
func (c *InputController) SetTriggerKey(key HoldKey) {
	norm := NormalizeHoldKey(string(key))
	if norm == "" {
		return
	}
	if norm != c.cfg.TriggerKey {
		c.keyDown = false
	}
	c.cfg.TriggerKey = norm
}

// SetHoldToDraw toggles keyboard Hold-to-Draw mode.
func (c *InputController) SetHoldToDraw(enabled bool) {
	c.cfg.HoldToDrawEnabled = enabled
	if !enabled {
		c.keyDown = false
	}
}

// SetMouseFallback toggles mouse left-button fallback pen-down.
func (c *InputController) SetMouseFallback(enabled bool) {
	c.cfg.MouseFallbackEnabled = enabled
	if !enabled {
		c.mouseDown = false
	}
}

// SetSmoothing updates the Spring-Mass-Damper smoothing factor in [0, 1].
func (c *InputController) SetSmoothing(smoothing float64) {
	c.cfg.Smoothing = clamp(smoothing, 0, 1)
	c.cursorFilter.SetSmoothing(c.cfg.Smoothing)
	c.strokeFilter.SetSmoothing(c.cfg.Smoothing)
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
	c.keyDown = false
	c.mouseDown = false
	c.sniperActive = false
	c.mode = mode
	if mode == ToolPassThrough {
		c.hoverOffset = Vec2{}
		c.pendingWarp = false
		c.cursorFilter.Reset()
		c.strokeFilter.Reset()
	} else if prevMode == ToolPassThrough && c.hasCursor {
		c.hoverOffset = Vec2{}
		c.pendingWarp = false
		c.cursorFilter.Reset()
		c.filteredNib = c.rawCursor
	}
	return res
}

// IsDrawing reports whether a stroke is actively being drawn.
func (c *InputController) IsDrawing() bool { return c.drawing }

// IsErasing reports whether the eraser is actively engaged.
func (c *InputController) IsErasing() bool { return c.erasing }

// IsPenDown reports whether either Hold-to-Draw key or mouse fallback is engaged.
func (c *InputController) IsPenDown() bool { return c.isEngaged() }

// NibPosition returns the One-Euro-filtered cursor/nib position for drawing the
// minimalist crosshair in Draw Mode.
func (c *InputController) NibPosition() (Vec2, bool) {
	return c.filteredNib, c.hasCursor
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
		c.filteredNib = pos
		c.cursorFilter.Reset()
		if !c.lastEventTime.IsZero() {
			c.cursorFilter.Filter(RawPoint{X: x, Y: y, T: c.lastEventTime})
		}
	}
}

// ActivePoints returns a copy of the filtered points accumulated in the
// currently active stroke (nil if not drawing).
func (c *InputController) ActivePoints() []RawPoint {
	if !c.drawing || len(c.activePoints) == 0 {
		return nil
	}
	out := make([]RawPoint, len(c.activePoints))
	copy(out, c.activePoints)
	return out
}

// PredictedNib returns a transient 1-frame predicted nib coordinate while
// actively drawing (and false when hovering, stopped, or right after a corner
// reset). It never mutates recorded stroke points.
func (c *InputController) PredictedNib(horizon time.Duration) (Vec2, bool) {
	if !c.drawing || c.strokeFilter.LastCornerDetected() || len(c.activePoints) < 2 {
		return c.filteredNib, false
	}
	pred, ok := PredictStrokeTip(c.activePoints, horizon)
	if !ok {
		return c.filteredNib, false
	}
	return pred.Vec2(), true
}

// PredictedPoints returns a fresh copy of ActivePoints with a single transient
// 1-frame predicted tip appended when moving smoothly. It NEVER mutates the
// controller's recorded activePoints slice.
func (c *InputController) PredictedPoints(horizon time.Duration) []RawPoint {
	if !c.drawing || len(c.activePoints) == 0 {
		return nil
	}
	if c.strokeFilter.LastCornerDetected() || len(c.activePoints) < 2 {
		return c.ActivePoints()
	}
	pred, ok := PredictStrokeTip(c.activePoints, horizon)
	if !ok {
		return c.ActivePoints()
	}
	out := make([]RawPoint, len(c.activePoints)+1)
	copy(out, c.activePoints)
	out[len(c.activePoints)] = pred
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
	c.lastEventTime = t
	prevRaw := c.rawCursor
	hadCursor := c.hasCursor
	c.rawCursor = Vec2{X: x, Y: y}
	c.hasCursor = true

	if c.mode == ToolPassThrough {
		// Keep filteredNib aligned with rawCursor so re-entering Draw Mode
		// immediately displays the nib crosshair at the current cursor location.
		c.hoverOffset = Vec2{}
		c.pendingWarp = false
		c.filteredNib = c.rawCursor
		return InputResult{Action: ActionNone}
	}

	if c.erasing && c.mode == ToolEraser {
		c.pendingWarp = false
		if hadCursor && c.hoverOffset.Len() > 0 {
			c.decayHoverOffset(c.rawCursor.Sub(prevRaw).Len())
		}
		eff := c.effectiveCursor()
		c.filteredNib = eff
		return InputResult{
			Action: ActionErase,
			Point:  RawPoint{X: eff.X, Y: eff.Y, T: t},
		}
	}

	if c.drawing && c.mode.IsDrawingTool() {
		c.pendingWarp = false
		wasEmpty := len(c.activePoints) == 0
		var targetPos Vec2
		if c.sniperActive {
			if !hadCursor || wasEmpty {
				c.virtualPos = c.effectiveCursor()
			} else {
				delta := c.rawCursor.Sub(prevRaw)
				c.virtualPos = c.virtualPos.Add(delta.Scale(c.cfg.PrecisionScale))
			}
			targetPos = c.virtualPos
		} else {
			targetPos = c.effectiveCursor()
			c.virtualPos = targetPos
		}

		pts, corner := c.strokeFilter.FilterCornerAware(RawPoint{X: targetPos.X, Y: targetPos.Y, T: t})
		for _, fp := range pts {
			c.activePoints = append(c.activePoints, fp)
		}
		lastPt := pts[len(pts)-1]
		c.filteredNib = lastPt.Vec2()
		if wasEmpty {
			c.dwellAnchor = lastPt.Vec2()
			c.lastMoveTime = t
		} else {
			c.updateDwell(lastPt.Vec2(), t)
		}
		return InputResult{
			Action:      ActionStrokeUpdate,
			Point:       lastPt,
			CornerReset: corner,
		}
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
				c.filteredNib = c.rawCursor
				c.cursorFilter.Reset()
				c.cursorFilter.Filter(RawPoint{X: c.rawCursor.X, Y: c.rawCursor.Y, T: t})
				return InputResult{
					Action: ActionCursorMove,
					Point:  RawPoint{X: c.filteredNib.X, Y: c.filteredNib.Y, T: t},
				}
			}
		}
	}

	if hadCursor && c.hoverOffset.Len() > 0 {
		c.decayHoverOffset(c.rawCursor.Sub(prevRaw).Len())
	}
	eff := c.effectiveCursor()
	nibPos, _ := c.cursorFilter.FilterPoint(eff.X, eff.Y, t)
	c.filteredNib = nibPos

	return InputResult{
		Action: ActionCursorMove,
		Point:  RawPoint{X: c.filteredNib.X, Y: c.filteredNib.Y, T: t},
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
	if c.keyDown {
		return InputResult{Action: ActionNone}, true
	}
	wasEngaged := c.isEngaged()
	c.keyDown = true
	if wasEngaged {
		// Mouse was already holding pen down; continue seamlessly and engage
		// sniper slowdown from the current stroke anchor without jumping.
		if c.drawing && c.cfg.SniperSlowdownEnabled && !c.sniperActive {
			c.sniperActive = true
			c.virtualPos = c.effectiveCursor()
		}
		return InputResult{Action: ActionNone}, true
	}
	return c.engage(ensureTime(t)), true
}

// OnKeyUp handles a key-release event. Only lifts the pen when no other input
// (e.g. mouse left button fallback) remains engaged.
func (c *InputController) OnKeyUp(key string, t time.Time) (InputResult, bool) {
	if !c.matchesTriggerKey(key) {
		return InputResult{Action: ActionNone}, false
	}
	if !c.keyDown {
		return InputResult{Action: ActionNone}, c.cfg.HoldToDrawEnabled && c.mode != ToolPassThrough
	}
	c.keyDown = false
	if c.isEngaged() {
		// Mouse fallback is still held down -> do NOT lift pen prematurely.
		return InputResult{Action: ActionNone}, true
	}
	return c.disengage(ensureTime(t)), true
}

// OnMouseDown handles a left mouse button press (fallback pen-down).
func (c *InputController) OnMouseDown(t time.Time) InputResult {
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
	return c.engage(ensureTime(t))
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
	c.keyDown = false
	c.mouseDown = false
	return c.disengage(ensureTime(t))
}

// Cancel aborts any active stroke without emitting ActionStrokeEnd and clears
// held input latches.
func (c *InputController) Cancel() {
	wasSniper := c.sniperActive
	c.keyDown = false
	c.mouseDown = false
	c.drawing = false
	c.erasing = false
	c.sniperActive = false
	c.activePoints = nil
	c.lastMoveTime = time.Time{}
	c.strokeFilter.Reset()
	if wasSniper && c.hasCursor {
		// Preserve visual nib position without jumping back to rawCursor.
		c.hoverOffset = c.filteredNib.Sub(c.rawCursor)
		if c.hoverOffset.Len() <= sniperWarpThreshold {
			c.hoverOffset = Vec2{}
		}
		c.pendingWarp = false
		c.cursorFilter.Reset()
		if !c.lastEventTime.IsZero() {
			c.cursorFilter.Filter(RawPoint{X: c.filteredNib.X, Y: c.filteredNib.Y, T: c.lastEventTime})
		}
	}
}

func (c *InputController) isEngaged() bool {
	return (c.cfg.HoldToDrawEnabled && c.keyDown) ||
		(c.cfg.MouseFallbackEnabled && c.mouseDown)
}

func (c *InputController) matchesTriggerKey(key string) bool {
	return NormalizeHoldKey(key) == c.cfg.TriggerKey
}

func (c *InputController) engage(t time.Time) InputResult {
	c.lastEventTime = t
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
	c.sniperActive = c.cfg.SniperSlowdownEnabled && c.keyDown
	c.strokeFilter.Reset()
	c.activePoints = c.activePoints[:0]

	if !c.hasCursor {
		c.lastMoveTime = t
		return InputResult{Action: ActionStrokeStart}
	}

	startPos := c.effectiveCursor()
	c.virtualPos = startPos
	startPt := c.strokeFilter.Filter(RawPoint{X: startPos.X, Y: startPos.Y, T: t})
	c.filteredNib = startPt.Vec2()
	c.activePoints = append(c.activePoints, startPt)
	c.dwellAnchor = startPt.Vec2()
	c.lastMoveTime = t

	return InputResult{
		Action: ActionStrokeStart,
		Point:  startPt,
	}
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
	wasSniper := c.sniperActive
	c.drawing = false
	c.sniperActive = false
	c.lastMoveTime = time.Time{}
	if !t.IsZero() {
		c.lastEventTime = t
	}

	var needWarp bool
	var warpPos Vec2
	if wasSniper && c.hasCursor {
		// Pin visual nib at the exact pen-up nib position instead of snapping back
		// to rawCursor (zero jump on key-up!). Emit NeedCursorWarp + WarpPos so the
		// host OS can warp the system cursor seamlessly, and retain hoverOffset as a
		// smooth non-jumping fallback if the host cannot warp.
		nibPos := c.filteredNib
		if len(c.activePoints) > 0 {
			nibPos = c.activePoints[len(c.activePoints)-1].Vec2()
		} else {
			nibPos = c.virtualPos
		}
		c.filteredNib = nibPos
		c.virtualPos = nibPos
		c.cursorFilter.Reset()
		c.cursorFilter.Filter(RawPoint{X: nibPos.X, Y: nibPos.Y, T: t})
		c.hoverOffset = nibPos.Sub(c.rawCursor)
		if c.hoverOffset.Len() > sniperWarpThreshold {
			needWarp = true
			warpPos = nibPos
			c.pendingWarp = true
		} else {
			c.hoverOffset = Vec2{}
			c.pendingWarp = false
		}
	} else if c.hasCursor {
		c.cursorFilter.Reset()
		c.cursorFilter.Filter(RawPoint{X: c.filteredNib.X, Y: c.filteredNib.Y, T: t})
	}

	if len(c.activePoints) == 0 {
		c.activePoints = nil
		return InputResult{
			Action:         ActionNone,
			NeedCursorWarp: needWarp,
			WarpPos:        warpPos,
		}
	}

	// Preserve accurate pen-up timestamp on final sample for dwell/laser timing.
	pts := make([]RawPoint, len(c.activePoints))
	copy(pts, c.activePoints)
	last := pts[len(pts)-1]
	if !t.IsZero() && t.After(last.T) {
		pts = append(pts, RawPoint{X: last.X, Y: last.Y, T: t})
	}
	c.activePoints = nil

	return InputResult{
		Action:         ActionStrokeEnd,
		Point:          pts[len(pts)-1],
		Points:         pts,
		NeedCursorWarp: needWarp,
		WarpPos:        warpPos,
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
