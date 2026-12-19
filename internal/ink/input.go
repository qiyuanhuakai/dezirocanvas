package ink

import (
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

// InputConfig configures the Hold-to-Draw input decoupling state machine.
type InputConfig struct {
	// HoldToDrawEnabled enables keyboard hold (Space / Z) as primary pen-down.
	HoldToDrawEnabled bool
	// TriggerKey is the keyboard key that engages pen-down while held (default HoldKeySpace).
	TriggerKey HoldKey
	// MouseFallbackEnabled keeps traditional left mouse button press as fallback pen-down.
	MouseFallbackEnabled bool
	// Smoothing configures the internal One Euro Filter in [0, 1].
	Smoothing float64
	// DwellRadius is the movement threshold (px) used for DwellDuration tracking.
	DwellRadius float64
}

// DefaultInputConfig returns the recommended Hold-to-Draw configuration:
// Space key primary pen-down + mouse left-button fallback + balanced 0.5 smoothing.
func DefaultInputConfig() InputConfig {
	return InputConfig{
		HoldToDrawEnabled:    true,
		TriggerKey:           HoldKeySpace,
		MouseFallbackEnabled: true,
		Smoothing:            0.5,
		DwellRadius:          DefaultSnapConfig().DwellRadius,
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
	Action      InputAction
	Point       RawPoint   // latest filtered nib point (or erase position)
	Points      []RawPoint // completed stroke points on ActionStrokeEnd
	CornerReset bool       // true when One Euro Filter reset inertia on a corner
}

// InputController implements the Hold-to-Draw input decoupling state machine
// (Spec Section 4.1). It cleanly decouples keyboard pen-down (`Space` / `Z`)
// and mouse left-button fallback so pressing/releasing both concurrently never
// triggers a premature pen-up, manages tool mode transitions safely, and tracks
// both raw cursor and One-Euro-filtered nib positions.
type InputController struct {
	cfg  InputConfig
	mode ToolMode

	keyDown   bool
	mouseDown bool
	drawing   bool
	erasing   bool

	hasCursor    bool
	rawCursor    Vec2
	filteredNib  Vec2
	cursorFilter *OneEuroFilter2D
	strokeFilter *OneEuroFilter2D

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
		cursorFilter: NewOneEuroFilterFromSmoothing(cfg.Smoothing),
		strokeFilter: NewOneEuroFilterFromSmoothing(cfg.Smoothing),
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

// SetSmoothing updates the One Euro Filter smoothing factor in [0, 1].
func (c *InputController) SetSmoothing(smoothing float64) {
	c.cfg.Smoothing = clamp(smoothing, 0, 1)
	c.cursorFilter.SetSmoothing(c.cfg.Smoothing)
	c.strokeFilter.SetSmoothing(c.cfg.Smoothing)
}

// Mode returns the current ToolMode.
func (c *InputController) Mode() ToolMode {
	return c.mode
}

// SetMode transitions the controller to a new ToolMode. If a stroke is
// currently active, it is cleanly finalized and returned as ActionStrokeEnd.
// Transitioning to ToolPassThrough also clears held key/mouse latches because
// pass-through windows stop receiving key/pointer release events.
func (c *InputController) SetMode(mode ToolMode, now time.Time) InputResult {
	if mode == c.mode {
		return InputResult{Action: ActionNone}
	}
	var res InputResult
	if c.drawing {
		res = c.finishStroke(now)
	}
	c.erasing = false
	c.mode = mode
	if mode == ToolPassThrough {
		c.keyDown = false
		c.mouseDown = false
		c.cursorFilter.Reset()
		c.strokeFilter.Reset()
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
	t = ensureTime(t)
	c.rawCursor = Vec2{X: x, Y: y}
	c.hasCursor = true

	if c.mode == ToolPassThrough {
		return InputResult{Action: ActionNone}
	}

	// Keep filtered nib updated for visual crosshair even when hovering.
	nibPos, _ := c.cursorFilter.FilterPoint(x, y, t)
	c.filteredNib = nibPos

	if c.erasing && c.mode == ToolEraser {
		return InputResult{
			Action: ActionErase,
			Point:  RawPoint{X: x, Y: y, T: t},
		}
	}

	if c.drawing && c.mode.IsDrawingTool() {
		pts, corner := c.strokeFilter.FilterCornerAware(RawPoint{X: x, Y: y, T: t})
		for _, fp := range pts {
			c.activePoints = append(c.activePoints, fp)
		}
		lastPt := pts[len(pts)-1]
		c.filteredNib = lastPt.Vec2()
		c.updateDwell(lastPt.Vec2(), t)
		return InputResult{
			Action:      ActionStrokeUpdate,
			Point:       lastPt,
			CornerReset: corner,
		}
	}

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
		// Mouse was already holding pen down; continue seamlessly without restarting.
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
	c.keyDown = false
	c.mouseDown = false
	c.drawing = false
	c.erasing = false
	c.activePoints = nil
	c.lastMoveTime = time.Time{}
	c.strokeFilter.Reset()
}

func (c *InputController) isEngaged() bool {
	return (c.cfg.HoldToDrawEnabled && c.keyDown) ||
		(c.cfg.MouseFallbackEnabled && c.mouseDown)
}

func (c *InputController) matchesTriggerKey(key string) bool {
	return NormalizeHoldKey(key) == c.cfg.TriggerKey
}

func (c *InputController) engage(t time.Time) InputResult {
	if c.mode == ToolPassThrough {
		return InputResult{Action: ActionNone}
	}
	if c.mode == ToolEraser {
		c.erasing = true
		if !c.hasCursor {
			return InputResult{Action: ActionNone}
		}
		return InputResult{
			Action: ActionErase,
			Point:  RawPoint{X: c.rawCursor.X, Y: c.rawCursor.Y, T: t},
		}
	}
	if !c.mode.IsDrawingTool() {
		return InputResult{Action: ActionNone}
	}

	c.drawing = true
	c.strokeFilter.Reset()
	c.activePoints = c.activePoints[:0]

	if !c.hasCursor {
		c.lastMoveTime = t
		return InputResult{Action: ActionStrokeStart}
	}

	startPt := c.strokeFilter.Filter(RawPoint{X: c.rawCursor.X, Y: c.rawCursor.Y, T: t})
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
	c.drawing = false
	c.lastMoveTime = time.Time{}

	if len(c.activePoints) == 0 {
		c.activePoints = nil
		return InputResult{Action: ActionNone}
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
		Action: ActionStrokeEnd,
		Point:  pts[len(pts)-1],
		Points: pts,
	}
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
