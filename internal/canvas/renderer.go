package canvas

import (
	"image"
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/dezirocanvas/internal/handwrite"
	"github.com/qiyuanhuakai/dezirocanvas/internal/i18n"
	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
	"github.com/qiyuanhuakai/dezirocanvas/internal/touchpad"
)

const (
	// DefaultEraserRadius is the default whole-stroke eraser hit-test radius in logical DIPs.
	DefaultEraserRadius = 14.0
	// DefaultBaseWidth is the default pen stroke width in logical DIPs (matches ink.DefaultPenWidth).
	DefaultBaseWidth = ink.DefaultPenWidth
	// DefaultThinning is the default velocity-to-width sensitivity (matches ink.DefaultPenThinning).
	DefaultThinning = ink.DefaultPenThinning
	// DefaultSmoothing is the default centerline smoothing factor in [0, 1].
	DefaultSmoothing = 0.5
	// TouchpadMouseSuppressWindow is the duration after a Precision Touchpad HID sample
	// during which relative OS mouse pointer events are ignored on the drawing surface
	// so Windows' mouse-emulation layer never fights or double-draws strokes.
	TouchpadMouseSuppressWindow = 150 * time.Millisecond
)

// BakeReason records why the offscreen Static Layer was marked dirty for rebaking.
type BakeReason int

const (
	BakeNone BakeReason = iota
	BakeInitial
	BakePenUp
	BakeUndo
	BakeRedo
	BakeClear
	BakeErase
	BakeResize
	BakeZoomCommit
	BakeTextCommit
	BakeCorrection
)

// String returns a readable label for the bake reason.
func (r BakeReason) String() string {
	switch r {
	case BakeNone:
		return "None"
	case BakeInitial:
		return "Initial"
	case BakePenUp:
		return "PenUp"
	case BakeUndo:
		return "Undo"
	case BakeRedo:
		return "Redo"
	case BakeClear:
		return "Clear"
	case BakeErase:
		return "Erase"
	case BakeResize:
		return "Resize"
	case BakeZoomCommit:
		return "ZoomCommit"
	case BakeTextCommit:
		return "TextCommit"
	case BakeCorrection:
		return "Correction"
	default:
		return "Unknown"
	}
}

// Config configures a dual-layer canvas Controller and its integrated 2.5x ZoomBox.
type Config struct {
	// Document stores persistent vector strokes and transient laser strokes.
	// If nil, NewController creates a fresh ink.Document.
	Document *ink.Document

	// Initial tool & pen configuration.
	Mode              ink.ToolMode
	Color             uint32 // packed 0xRRGGBBAA
	BaseWidth         float64
	Thinning          float64 // <= 0 defaults to DefaultThinning (0.25); call SetThinning(0) for uniform width
	Smoothing         float64
	HoldToDraw        bool
	HoldKey           ink.HoldKey
	MouseFallback     *bool                 // nil defaults to true
	SniperSlowdown    *bool                 // nil defaults to true (software low-DPI slowdown during keyboard Hold-to-Draw)
	PrecisionScale    float64               // <= 0 defaults to ink.DefaultPrecisionScale (0.50), clamped [0.35, 1.0]
	BeautifyEnabled   *bool                 // nil defaults to true (<=1.5px post-stroke beautification on pen-up)
	PredictionEnabled *bool                 // nil defaults to true (transient 1-frame 12ms Active Layer stroke prediction)
	UniformPen        bool                  // fixed-width control for matched handwriting trials
	References        *ink.StrokeReferences // optional local evidence at pen-up
	ContinuousMode    bool                  // infer pen lifts within one press (pen only)
	LigatureMode      bool                  // opt-in Continuous Chinese Cursive Ligature Mode ("连写模式 · 自动游丝")
	ShapeSnapping     bool
	SnapDwellDuration time.Duration // <= 0 defaults to ink.DefaultDwellDuration (450ms)
	EraserRadius      float64       // <= 0 defaults to DefaultEraserRadius

	// ZoomBox configuration.
	ZoomScale         float64       // <= 0 defaults to DefaultZoomScale (2.5), clamped [1.5, 4.0]
	ZoomDwellDuration time.Duration // <= 0 defaults to DefaultZoomDwellDuration (1500ms); call SetZoomDwellDuration(0) for manual Enter only
	ZoomPadWidth      float64       // <= 0 defaults to DefaultZoomBoxWidth
	ZoomPadHeight     float64       // <= 0 defaults to DefaultZoomBoxHeight

	// WhiteboardMode enables an opaque theme-aware whiteboard (Light: #FAFAF8) /
	// blackboard (Dark: #181A1F) backdrop behind ink while in Draw Mode.
	// Defaults to false (100% transparent overlay).
	WhiteboardMode bool

	// HandwriteFontSize sets the initial handwritten quick-type font size in logical DIPs
	// (<= 0 defaults to DefaultHandwriteFontSize = 32.0, clamped [16, 72]).
	HandwriteFontSize float64

	// TextStyle selects the quick-type typography style (StyleHandwriting or StylePrint).
	// Empty defaults to handwrite.StyleHandwriting.
	TextStyle handwrite.TextStyle

	// Locale optionally shares the reactive UI locale signal with Toolbar/Settings
	// so ZoomBox UI strings update live across zh-CN / en / eo.
	Locale *ui.Signal[i18n.Locale]

	// SurfaceTheme optionally shares the reactive deziro-ui v0.8.1 surface
	// theme ID ("macos" for FlatWhite / 平白, "liquid-glass" for Liquid Glass / 液态玻璃)
	// so ZoomBox and inline text input repaint live on surface switches.
	SurfaceTheme *ui.Signal[string]

	// IsDark optionally reports whether dark theme is active for deziro-ui ZoomBox styling.
	IsDark func() bool

	// Callbacks for synchronizing UI toolbar and host window state.
	OnDrawingChanged   func(drawing bool)
	OnHistoryChanged   func(canUndo, canRedo bool)
	OnZoomBoxChanged   func(open bool)
	OnZoomScaleChanged func(scale float64)
	OnZoomDwellChanged func(d time.Duration)
	OnModeChanged      func(mode ink.ToolMode)

	// OnCursorWarp optionally warps the OS pointer to the given window-space logical
	// DIP coordinates (canvasX, canvasY) on sniper Hold-to-Draw pen-up so the cursor
	// stays aligned with the ink tip with zero jump. Return true if the warp succeeded.
	OnCursorWarp func(canvasX, canvasY float64) bool

	// OnTextInputEnded optionally notifies the host window when the inline handwritten
	// quick-type input commits or cancels (e.g. to restore focus or refresh toolbar state).
	OnTextInputEnded func()

	// OnTextStyleChanged optionally notifies the host/toolbar whenever the active
	// quick-type typography style changes (e.g. toggled live from the inline text bar).
	OnTextStyleChanged func(handwrite.TextStyle)
}

// Controller manages the dual-layer GPU rendering pipeline (Static Layer offscreen
// ui.Canvas + Active Layer live ui.Box().Draw), input decoupling, 450ms dwell shape
// snapping, 1.5s laser auto-fade, whole-stroke erasing, visual nib crosshair, and
// the integrated 2.5x Local Zoom Box.
type Controller struct {
	mu sync.Mutex

	doc   *ink.Document
	input *ink.InputController
	zoom  *ZoomBox

	// Tool & style settings.
	mode              ink.ToolMode
	color             uint32
	uniformPen        bool
	baseWidth         float64
	thinning          float64
	smoothing         float64
	beautifyEnabled   bool
	springEnabled     bool
	predictionEnabled bool
	predictionHorizon time.Duration
	references        *ink.StrokeReferences
	continuousMode    bool
	manualTransfers   bool
	correction        correctionPointer
	ligatureMode      bool
	shapeSnapping     bool
	snapCfg           ink.SnapConfig
	eraserRadius      float64
	handwriteFontSize float64
	textStyle         handwrite.TextStyle
	whiteboardMode    bool

	// Live handwritten quick-type state (ToolText).
	textTyping        bool
	textAnchor        ink.Vec2
	textSeed          uint64
	textSeedSeq       uint64
	textPreviewImg    *image.RGBA
	textPreviewBitmap *ui.Bitmap
	textPreviewRaster polygonRasterizer
	textPreviewRect   ui.Rect
	textPreviewKey    textPreviewCacheKey

	// Precision Touchpad absolute-coordinate tablet input state.
	touchpadFilter            *touchpad.FilterSingleFinger
	touchpadActive            bool
	touchpadStrokeTarget      touchpad.MappingTarget
	touchpadDrawingMain       bool
	touchpadPrevMouseFallback bool
	touchpadPrevSniper        bool
	lastTouchpadTime          time.Time

	// Live in-progress stroke state (Active Layer only; never touches Static Layer until pen-up).
	previewPending   bool
	predictedTip     bool
	activeOutline    [][2]float64
	activeSubStrokes []ink.StrokeSegment
	activeContours   [][][2]float64
	activeSnapped    *ink.SnappedShape
	activeStyle      ink.StrokeStyle
	pointerInPad     bool

	// Static Layer offscreen premultiplied RGBA backing buffer & persistent GPU texture.
	// staticImg / staticBitmap / staticRaster / baked* are mutated exclusively on the UI
	// paint thread inside drawStaticLayer, completely bypassing MyGo's shared MaskAtlas.
	staticImg      *image.RGBA
	staticBitmap   *ui.Bitmap
	staticRaster   polygonRasterizer
	bakedStrokeIDs []uint64
	bakedScale     float64
	bakedPhysW     int
	bakedPhysH     int
	staticDirty    bool
	staticGen      uint64
	staticPhysW    int
	staticPhysH    int
	logicalW       float64
	logicalH       float64
	dpiScale       float64
	rebakeCount    uint64
	lastBakeReason BakeReason

	// Mounted MyGo UI references & timers.
	sigMu           sync.Mutex
	uiCtx           *ui.Context
	staticBox       ui.Element
	activeBox       ui.Element
	zoomBoxOpenSig  *ui.Signal[bool]
	drawModeSig     *ui.Signal[bool]
	modeSig         *ui.Signal[ink.ToolMode]
	textTypingSig   *ui.Signal[bool]
	textContentSig  *ui.Signal[string]
	textAnchorSig   *ui.Signal[ink.Vec2]
	textStyleSig    *ui.Signal[handwrite.TextStyle]
	localeSig       *ui.Signal[i18n.Locale]
	surfaceSig      *ui.Signal[string]
	snapTimerCancel func()
	snapTimerGen    uint64
	afterFunc       func(d time.Duration, fn func()) func()
	nowFunc         func() time.Time

	// Theme & callbacks.
	isDark             func() bool
	onDrawingChanged   func(bool)
	onHistoryChanged   func(bool, bool)
	onZoomBoxChanged   func(bool)
	onZoomScaleChanged func(float64)
	onZoomDwellChanged func(time.Duration)
	onModeChanged      func(ink.ToolMode)
	onCursorWarp       func(canvasX, canvasY float64) bool
	onTextInputEnded   func()
	onTextStyleChanged func(handwrite.TextStyle)
}

// NewController creates a new dual-layer canvas Controller with its integrated ZoomBox.
func NewController(cfg Config) *Controller {
	doc := cfg.Document
	if doc == nil {
		doc = ink.NewDocument()
	}

	color := cfg.Color
	if color == 0 {
		color = ink.DefaultPenStyle().Color
	}
	baseWidth := cfg.BaseWidth
	if baseWidth <= 0 {
		baseWidth = DefaultBaseWidth
	}
	thinning := cfg.Thinning
	if thinning <= 0 {
		thinning = DefaultThinning
	} else {
		thinning = ink.ClampThinning(thinning)
	}
	smoothing := cfg.Smoothing
	if smoothing < 0 || smoothing > 1 {
		smoothing = DefaultSmoothing
	}
	holdKey := cfg.HoldKey
	if holdKey == "" {
		holdKey = ink.HoldKeySpace
	}
	mouseFallback := true
	if cfg.MouseFallback != nil {
		mouseFallback = *cfg.MouseFallback
	}
	sniperSlowdown := true
	if cfg.SniperSlowdown != nil {
		sniperSlowdown = *cfg.SniperSlowdown
	}
	precisionScale := cfg.PrecisionScale
	if precisionScale <= 0 {
		precisionScale = ink.DefaultPrecisionScale
	} else {
		precisionScale = ink.ClampPrecisionScale(precisionScale)
	}
	beautifyEnabled := true
	if cfg.BeautifyEnabled != nil {
		beautifyEnabled = *cfg.BeautifyEnabled
	}
	predictionEnabled := true
	if cfg.PredictionEnabled != nil {
		predictionEnabled = *cfg.PredictionEnabled
	}
	eraserRadius := cfg.EraserRadius
	if eraserRadius <= 0 {
		eraserRadius = DefaultEraserRadius
	}
	handwriteFontSize := ClampHandwriteFontSize(cfg.HandwriteFontSize)
	textStyle := handwrite.NormalizeStyle(string(cfg.TextStyle))

	snapCfg := ink.DefaultSnapConfig()
	if cfg.SnapDwellDuration > 0 {
		snapCfg.DwellDuration = cfg.SnapDwellDuration
	}

	inputCfg := ink.InputConfig{
		HoldToDrawEnabled:     cfg.HoldToDraw,
		TriggerKey:            holdKey,
		MouseFallbackEnabled:  mouseFallback,
		Smoothing:             smoothing,
		DwellRadius:           snapCfg.DwellRadius,
		SniperSlowdownEnabled: sniperSlowdown,
		PrecisionScale:        precisionScale,
	}
	inputCtrl := ink.NewInputController(inputCfg)
	if cfg.Mode != ink.ToolPassThrough {
		inputCtrl.SetMode(cfg.Mode, time.Now())
	}

	localeSig := cfg.Locale
	if localeSig == nil {
		localeSig = ui.NewSignal(i18n.DefaultLocale)
	}
	surfaceSig := cfg.SurfaceTheme
	if surfaceSig == nil {
		surfaceSig = ui.NewSignal(SurfaceFlatWhiteID)
	}

	c := &Controller{
		doc:                doc,
		input:              inputCtrl,
		mode:               cfg.Mode,
		color:              color,
		baseWidth:          baseWidth,
		uniformPen:         cfg.UniformPen,
		thinning:           thinning,
		smoothing:          smoothing,
		beautifyEnabled:    beautifyEnabled,
		predictionEnabled:  predictionEnabled,
		predictionHorizon:  ink.DefaultPredictionHorizon,
		references:         cfg.References,
		continuousMode:     cfg.ContinuousMode,
		ligatureMode:       cfg.LigatureMode,
		shapeSnapping:      cfg.ShapeSnapping,
		snapCfg:            snapCfg,
		eraserRadius:       eraserRadius,
		handwriteFontSize:  handwriteFontSize,
		textStyle:          textStyle,
		whiteboardMode:     cfg.WhiteboardMode,
		touchpadFilter:     touchpad.NewFilterSingleFinger(),
		staticDirty:        true,
		staticGen:          1,
		dpiScale:           1.0,
		lastBakeReason:     BakeInitial,
		zoomBoxOpenSig:     ui.NewSignal(false),
		drawModeSig:        ui.NewSignal(cfg.Mode != ink.ToolPassThrough),
		modeSig:            ui.NewSignal(cfg.Mode),
		textTypingSig:      ui.NewSignal(false),
		textContentSig:     ui.NewSignal(""),
		textAnchorSig:      ui.NewSignal(ink.Vec2{}),
		textStyleSig:       ui.NewSignal(textStyle),
		localeSig:          localeSig,
		surfaceSig:         surfaceSig,
		isDark:             cfg.IsDark,
		onDrawingChanged:   cfg.OnDrawingChanged,
		onHistoryChanged:   cfg.OnHistoryChanged,
		onZoomBoxChanged:   cfg.OnZoomBoxChanged,
		onZoomScaleChanged: cfg.OnZoomScaleChanged,
		onZoomDwellChanged: cfg.OnZoomDwellChanged,
		onModeChanged:      cfg.OnModeChanged,
		onCursorWarp:       cfg.OnCursorWarp,
		onTextInputEnded:   cfg.OnTextInputEnded,
		onTextStyleChanged: cfg.OnTextStyleChanged,
	}

	c.zoom = NewZoomBox(ZoomBoxConfig{
		Scale:             cfg.ZoomScale,
		DwellDuration:     cfg.ZoomDwellDuration,
		PadWidth:          cfg.ZoomPadWidth,
		PadHeight:         cfg.ZoomPadHeight,
		Locale:            localeSig,
		SurfaceTheme:      surfaceSig,
		BeautifyEnabled:   &beautifyEnabled,
		PredictionEnabled: &predictionEnabled,
		References:        cfg.References,
		ContinuousMode:    cfg.ContinuousMode,
		LigatureMode:      cfg.LigatureMode,
		InputConfig:       inputCfg,
		StyleProvider:     c.zoomBaseStyle,
		IsDark:            c.isDark,
		OnCommit:          c.commitZoomStrokes,
		OnStateChange:     c.handleZoomStateChange,
		OnHistoryChange:   c.notifyHistoryChanged,
		OnScaleChange:     c.handleZoomScaleChange,
		OnDwellChange:     c.handleZoomDwellChange,
		OnHoverPad:        c.setPointerInPad,
		OnClose:           c.handleZoomClosed,
		OnCursorWarp:      cfg.OnCursorWarp,
		SuppressMouse:     c.shouldSuppressRelativeMouse,
	})

	return c
}

// Document returns the backing ink.Document.
func (c *Controller) Document() *ink.Document {
	return c.doc
}

// ZoomBox returns the integrated 2.5x Local Zoom Box controller.
func (c *Controller) ZoomBox() *ZoomBox {
	return c.zoom
}

// WhiteboardColor returns the opaque theme-aware board backdrop color painted
// behind committed strokes when WhiteboardMode is active in Draw Mode:
//   - Light theme: crisp paper-white whiteboard (#FAFAF8, A=255)
//   - Dark theme: matte classroom blackboard (#181A1F, A=255)
func WhiteboardColor(dark bool) style.Color {
	if dark {
		return style.RGB(24, 26, 31)
	}
	return style.RGB(250, 250, 248)
}

// WhiteboardMode reports whether the opaque Whiteboard / Blackboard backdrop is enabled.
func (c *Controller) WhiteboardMode() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.whiteboardMode
}

// SetWhiteboardMode enables or disables the opaque Whiteboard / Blackboard backdrop,
// triggering an immediate Static Layer repaint without rebaking staticRGBA.
func (c *Controller) SetWhiteboardMode(enabled bool) {
	c.mu.Lock()
	if c.whiteboardMode == enabled {
		c.mu.Unlock()
		return
	}
	c.whiteboardMode = enabled
	c.mu.Unlock()
	c.requestRepaint(true, false)
}

// Repaint schedules a live repaint of both canvas layers without marking the
// offscreen static stroke bitmap dirty (e.g. when switching Light/Dark theme
// while WhiteboardMode is active).
func (c *Controller) Repaint() {
	c.requestRepaint(true, true)
}

// Mode returns the current active tool mode.
func (c *Controller) Mode() ink.ToolMode {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.mode
}

// SetMode switches the active tool mode. Any active in-progress stroke is cleanly
// finalized and baked before switching.
func (c *Controller) SetMode(mode ink.ToolMode) {
	c.setModeAt(mode, time.Now())
}

func (c *Controller) setModeAt(mode ink.ToolMode, now time.Time) {
	c.mu.Lock()
	if c.mode == mode {
		c.mu.Unlock()
		return
	}
	wasDrawing := c.input.IsDrawing()
	prevMode := c.mode
	res := c.input.SetMode(mode, now)
	c.mode = mode
	c.correction = correctionPointer{}
	whiteboardVisibilityChanged := c.whiteboardMode && (prevMode == ink.ToolPassThrough) != (mode == ink.ToolPassThrough)

	var bakedStatic bool
	var histChanged bool
	if res.Action == ink.ActionStrokeEnd {
		bakedStatic, histChanged = c.finalizeStrokeLocked(res, now)
	} else {
		c.clearActivePreviewLocked()
	}
	c.cancelSnapTimerLocked()

	onDraw := c.onDrawingChanged
	onHist := c.onHistoryChanged
	onMode := c.onModeChanged
	onWarp := c.onCursorWarp
	c.mu.Unlock()

	c.maybeWarpCursor(res, onWarp)
	if mode != ink.ToolText && c.IsTypingText() {
		c.CancelTextInput()
	}
	if mode == ink.ToolPassThrough && c.zoom.Open() {
		// Commit before hiding the pad. SetOpen(false) cancels capture,
		// which would otherwise discard a partly written final character.
		c.zoom.Commit(now)
		c.SetZoomBoxOpen(false)
	}
	if mode == ink.ToolPassThrough || mode == ink.ToolText {
		c.CancelTouchpad()
	}
	c.setModeSignal(mode)
	c.setDrawModeSignal(mode != ink.ToolPassThrough)
	c.zoom.SyncToolMode(mode)

	if wasDrawing && onDraw != nil {
		onDraw(false)
	}
	if histChanged && onHist != nil {
		onHist(c.CanUndo(), c.CanRedo())
	}
	if onMode != nil {
		onMode(mode)
	}
	c.requestRepaint(bakedStatic || whiteboardVisibilityChanged, true)
}

// Color returns the current stroke color packed as 0xRRGGBBAA.
func (c *Controller) Color() uint32 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.color
}

// SetColor updates the current stroke color (0xRRGGBBAA).
func (c *Controller) SetColor(rgba uint32) {
	c.mu.Lock()
	c.color = rgba
	c.mu.Unlock()
	c.requestRepaint(false, true)
	c.zoom.Repaint()
}

// BaseWidth returns the nominal pen stroke width in logical DIPs.
func (c *Controller) BaseWidth() float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.baseWidth
}

// SetBaseWidth updates the nominal pen stroke width in logical DIPs.
func (c *Controller) SetBaseWidth(width float64) {
	if width <= 0.5 {
		width = 0.5
	}
	c.mu.Lock()
	c.baseWidth = width
	c.mu.Unlock()
	c.requestRepaint(false, true)
	c.zoom.Repaint()
}

// Thinning returns the pen velocity-to-width thinning factor in [ink.MinThinning, ink.MaxThinning].
func (c *Controller) Thinning() float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.thinning
}

// SetThinning updates the pen velocity-to-width thinning factor clamped to [ink.MinThinning, ink.MaxThinning].
func (c *Controller) SetThinning(thinning float64) {
	thinning = ink.ClampThinning(thinning)
	c.mu.Lock()
	c.thinning = thinning
	c.mu.Unlock()
	c.requestRepaint(false, true)
	c.zoom.Repaint()
}

// ZoomScale returns the active ZoomBox magnification factor (1.5x–4.0x, default 2.5x).
func (c *Controller) ZoomScale() float64 {
	return c.zoom.Scale()
}

// SetZoomScale updates the ZoomBox magnification factor (clamped to [MinZoomScale, MaxZoomScale]).
func (c *Controller) SetZoomScale(scale float64) {
	c.zoom.SetScale(scale)
	c.requestRepaint(false, true)
}

// ZoomDwellDuration returns the ZoomBox pen-up dwell auto-commit duration (0 means manual Enter only).
func (c *Controller) ZoomDwellDuration() time.Duration {
	return c.zoom.DwellDuration()
}

// SetZoomDwellDuration updates the ZoomBox pen-up dwell auto-commit delay.
// Pass 0 to disable auto-commit (manual Enter / Commit button only); positive
// values are clamped to [MinZoomDwellDuration, MaxZoomDwellDuration].
func (c *Controller) SetZoomDwellDuration(d time.Duration) {
	c.zoom.SetDwellDuration(d)
}

// Locale returns the active UI locale used by the ZoomBox overlay.
func (c *Controller) Locale() i18n.Locale {
	return c.zoom.Locale()
}

// SetLocale updates the reactive UI locale for the ZoomBox overlay.
func (c *Controller) SetLocale(loc i18n.Locale) {
	c.zoom.SetLocale(loc)
}

// LocaleSignal returns the reactive UI locale signal backing the ZoomBox overlay.
func (c *Controller) LocaleSignal() *ui.Signal[i18n.Locale] {
	return c.zoom.LocaleSignal()
}

// SurfaceTheme returns the active deziro-ui v0.8.1 surface theme ID
// ("macos" for FlatWhite / 平白, "liquid-glass" for Liquid Glass / 液态玻璃).
func (c *Controller) SurfaceTheme() string {
	return c.zoom.SurfaceTheme()
}

// SetSurfaceTheme updates the reactive MIT surface theme for ZoomBox and inline text input.
func (c *Controller) SetSurfaceTheme(id string) {
	norm := NormalizeSurfaceID(id)
	c.sigMu.Lock()
	sig := c.surfaceSig
	c.sigMu.Unlock()
	if sig != nil {
		sig.Set(norm)
	}
	c.zoom.SetSurfaceTheme(norm)
	c.requestRepaint(false, true)
}

// Smoothing returns the centerline smoothing factor in [0, 1].
func (c *Controller) Smoothing() float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.smoothing
}

// SetSmoothing updates the centerline smoothing strength in [0, 1].
func (c *Controller) SetSmoothing(smoothing float64) {
	smoothing = clampFloat(smoothing, 0, 1)
	c.mu.Lock()
	c.smoothing = smoothing
	c.input.SetSmoothing(smoothing)
	c.mu.Unlock()
	c.zoom.SetSmoothing(smoothing)
}

// SetRelativeMouse routes physical mouse reports to the active writing
// surface. A nil source preserves ordinary pointer handling on all platforms.
func (c *Controller) SetRelativeMouse(source ink.RelativeMouse, gain float64) {
	c.mu.Lock()
	c.input.SetRelativeMouse(source, gain)
	c.mu.Unlock()
	c.zoom.mu.Lock()
	c.zoom.input.SetRelativeMouse(source, gain)
	c.zoom.mu.Unlock()
}

func (c *Controller) setMouseClutch(down bool, at time.Time) bool {
	c.mu.Lock()
	main, moved := c.input.SetClutch(down, at)
	if moved {
		c.activeSnapped = nil
		c.updateActivePreviewLocked()
	}
	snap := moved && c.canSnapLocked()
	c.mu.Unlock()
	if main {
		if snap {
			c.scheduleSnapTimer()
		}
		if moved {
			c.requestRepaint(false, true)
		}
		return true
	}
	z := c.zoom
	z.mu.Lock()
	handled, moved := z.input.SetClutch(down, at)
	if moved {
		z.updateActiveStrokeLocked()
	}
	z.mu.Unlock()
	if moved {
		z.Repaint()
	}
	return handled
}

// SetSpringEnabled opts into the bounded spring effect on subsequent strokes.
func (c *Controller) SetSpringEnabled(enabled bool) {
	c.mu.Lock()
	c.springEnabled = enabled
	c.mu.Unlock()
}

// HoldToDraw reports whether keyboard Hold-to-Draw mode is enabled.
func (c *Controller) HoldToDraw() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.input.Config().HoldToDrawEnabled
}

// SetHoldToDraw enables or disables keyboard Hold-to-Draw mode.
func (c *Controller) SetHoldToDraw(enabled bool) {
	c.mu.Lock()
	c.input.SetHoldToDraw(enabled)
	c.mu.Unlock()
	c.zoom.SetHoldToDraw(enabled)
}

// HoldKey returns the configured Hold-to-Draw keyboard trigger key.
func (c *Controller) HoldKey() ink.HoldKey {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.input.Config().TriggerKey
}

// SetHoldKey updates the Hold-to-Draw trigger key (e.g. ink.HoldKeySpace or ink.HoldKeyZ).
func (c *Controller) SetHoldKey(key ink.HoldKey) {
	c.mu.Lock()
	c.input.SetTriggerKey(key)
	c.mu.Unlock()
	c.zoom.SetHoldKey(key)
}

// SniperSlowdown reports whether Hold-to-Draw software low-DPI delta slowdown is enabled.
func (c *Controller) SniperSlowdown() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.input.Config().SniperSlowdownEnabled
}

// SetSniperSlowdown enables or disables Hold-to-Draw software low-DPI delta slowdown.
func (c *Controller) SetSniperSlowdown(enabled bool) {
	c.mu.Lock()
	c.input.SetSniperSlowdown(enabled)
	c.mu.Unlock()
	c.zoom.SetSniperSlowdown(enabled)
}

// PrecisionScale returns the Hold-to-Draw sniper delta scale in [0.35, 1.0] (default 0.50).
func (c *Controller) PrecisionScale() float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.input.Config().PrecisionScale
}

// SetPrecisionScale updates the Hold-to-Draw sniper delta scale clamped to [0.35, 1.0].
func (c *Controller) SetPrecisionScale(scale float64) {
	c.mu.Lock()
	c.input.SetPrecisionScale(scale)
	c.mu.Unlock()
	c.zoom.SetPrecisionScale(scale)
}

// BeautifyEnabled reports whether subtle post-stroke beautification (<= 1.5px) is enabled on pen-up.
func (c *Controller) BeautifyEnabled() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.beautifyEnabled
}

// SetBeautifyEnabled toggles post-stroke beautification on pen-up for both the main canvas and ZoomBox.
func (c *Controller) SetBeautifyEnabled(enabled bool) {
	c.mu.Lock()
	c.beautifyEnabled = enabled
	c.mu.Unlock()
	c.zoom.SetBeautifyEnabled(enabled)
}

// PredictionEnabled reports whether transient 1-frame Active Layer stroke prediction is enabled.
func (c *Controller) PredictionEnabled() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.predictionEnabled
}

// SetPredictionEnabled toggles transient 1-frame Active Layer stroke prediction (never mutating real points).
func (c *Controller) SetPredictionEnabled(enabled bool) {
	c.mu.Lock()
	c.predictionEnabled = enabled
	if c.input.IsDrawing() && c.activeSnapped == nil {
		c.updateActivePreviewLocked()
	}
	c.mu.Unlock()
	c.zoom.SetPredictionEnabled(enabled)
	c.requestRepaint(false, true)
}

// ContinuousMode applies only to pen strokes and is latched at pen down.
func (c *Controller) ContinuousMode() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.continuousMode
}

func (c *Controller) SetContinuousMode(enabled bool) {
	c.mu.Lock()
	c.continuousMode = enabled
	c.correction = correctionPointer{}
	c.mu.Unlock()
	c.zoom.SetContinuousMode(enabled)
}

func (c *Controller) canSnapLocked() bool {
	return c.shapeSnapping && !c.activeStyle.LigatureEnabled && !c.activeStyle.Continuous && c.activeStyle.Mode.IsDrawingTool()
}

// LigatureMode reports whether Continuous Chinese Cursive Ligature Mode ("连写模式") is enabled.
func (c *Controller) LigatureMode() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ligatureMode
}

// SetLigatureMode toggles Continuous Chinese Cursive Ligature Mode for both the
// main canvas and ZoomBox. While enabled, Pen strokes automatically render
// high-speed inter-stroke ballistic jumps as translucent silk-thread ligatures
// and dwell Shape Snapping is suppressed so continuous characters never snap.
func (c *Controller) SetLigatureMode(enabled bool) {
	c.mu.Lock()
	c.ligatureMode = enabled
	if enabled {
		c.activeSnapped = nil
		c.cancelSnapTimerLocked()
	}
	if c.input.IsDrawing() && c.activeStyle.Mode == ink.ToolPen {
		c.activeStyle.LigatureEnabled = enabled && !c.activeStyle.Continuous
		if c.activeSnapped == nil {
			c.updateActivePreviewLocked()
		}
	}
	c.mu.Unlock()
	c.zoom.SetLigatureMode(enabled)
	c.requestRepaint(false, true)
}

// ShapeSnapping reports whether 450ms dwell shape snapping is enabled.
func (c *Controller) ShapeSnapping() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.shapeSnapping
}

// SetShapeSnapping enables or disables 450ms dwell geometry snapping.
func (c *Controller) SetShapeSnapping(enabled bool) {
	c.mu.Lock()
	c.shapeSnapping = enabled
	if !enabled {
		c.activeSnapped = nil
		c.cancelSnapTimerLocked()
	}
	c.mu.Unlock()
	c.requestRepaint(false, true)
}

// EraserRadius returns the whole-stroke eraser hit-test radius in logical DIPs.
func (c *Controller) EraserRadius() float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.eraserRadius
}

// SetEraserRadius updates the whole-stroke eraser hit-test radius in logical DIPs.
func (c *Controller) SetEraserRadius(radius float64) {
	if radius < 4 {
		radius = 4
	}
	c.mu.Lock()
	c.eraserRadius = radius
	c.mu.Unlock()
	c.requestRepaint(false, true)
}

// IsDrawing reports whether a stroke is currently being drawn on either the main canvas
// or inside the ZoomBox.
func (c *Controller) IsDrawing() bool {
	c.mu.Lock()
	mainDrawing := c.input.IsDrawing()
	c.mu.Unlock()
	return mainDrawing || c.zoom.IsDrawing()
}

// CanUndo reports whether the document has strokes that can be undone.
func (c *Controller) CanUndo() bool {
	if local, undo, _ := c.zoom.history(); local {
		return undo
	}
	return c.doc.CanUndo()
}

// CanRedo reports whether undone document edits can be redone.
func (c *Controller) CanRedo() bool {
	if local, _, redo := c.zoom.history(); local {
		return redo
	}
	return c.doc.CanRedo()
}

// NibPosition returns the exact virtual nib position on the main canvas.
func (c *Controller) NibPosition() (ink.Vec2, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.input.NibPosition()
}

// ActiveSnappedShape returns the currently previewed snapped shape during live dwell, if any.
func (c *Controller) ActiveSnappedShape() *ink.SnappedShape {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.activeSnapped.Clone()
}

// StaticDirty reports whether the offscreen Static Layer requires a rebake on the next paint.
func (c *Controller) StaticDirty() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.staticDirty
}

// RebakeCount returns how many times the Static Layer offscreen canvas has been baked.
func (c *Controller) RebakeCount() uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.rebakeCount
}

// LastBakeReason returns the most recent reason the Static Layer was marked dirty.
func (c *Controller) LastBakeReason() BakeReason {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastBakeReason
}

// MarkStaticDirty flags the offscreen Static Layer to rebake from ink.Document on next paint.
func (c *Controller) MarkStaticDirty(reason BakeReason) {
	c.mu.Lock()
	c.markStaticDirtyLocked(reason)
	c.mu.Unlock()
	c.requestRepaint(true, true)
}

func (c *Controller) markStaticDirtyLocked(reason BakeReason) {
	c.staticDirty = true
	c.staticGen++
	c.lastBakeReason = reason
}

// PhysicalSize computes the DPI-scaled physical pixel dimensions for an offscreen ui.Canvas.
func PhysicalSize(logicalW, logicalH, dpiScale float64) (int, int) {
	if dpiScale <= 0 {
		dpiScale = 1.0
	}
	pw := int(math.Round(logicalW * dpiScale))
	ph := int(math.Round(logicalH * dpiScale))
	if pw < 1 {
		pw = 1
	}
	if ph < 1 {
		ph = 1
	}
	return pw, ph
}

// SetDisplaySize updates the logical viewport dimensions and DPI scale factor,
// triggering a Static Layer resize & rebake when physical dimensions or scale change.
func (c *Controller) SetDisplaySize(w, h int, scale float64) {
	if scale <= 0 {
		scale = 1.0
	}
	fw := float64(w)
	fh := float64(h)
	pw, ph := PhysicalSize(fw, fh, scale)

	c.mu.Lock()
	changed := pw != c.staticPhysW || ph != c.staticPhysH || math.Abs(scale-c.dpiScale) > 1e-4
	c.logicalW = fw
	c.logicalH = fh
	c.dpiScale = scale
	if changed {
		c.staticPhysW = pw
		c.staticPhysH = ph
		c.markStaticDirtyLocked(BakeResize)
	}
	c.mu.Unlock()

	c.zoom.SetViewportSize(fw, fh)
	if changed {
		c.requestRepaint(true, true)
	}
}

// Undo edits the open pad batch first, then the committed document.
func (c *Controller) Undo() bool {
	if local, changed := c.zoom.stepHistory(false); local {
		return changed
	}
	if !c.doc.Undo() {
		return false
	}
	c.MarkStaticDirty(BakeUndo)
	c.notifyHistoryChanged()
	return true
}

// Redo reapplies the last undone edit in the current surface.
func (c *Controller) Redo() bool {
	if local, changed := c.zoom.stepHistory(true); local {
		return changed
	}
	if !c.doc.Redo() {
		return false
	}
	c.MarkStaticDirty(BakeRedo)
	c.notifyHistoryChanged()
	return true
}

// Clear clears all persistent and transient laser strokes and triggers a Static Layer rebake.
func (c *Controller) Clear() bool {
	if c.IsTypingText() {
		c.CancelTextInput()
	}
	c.CancelTouchpad()
	c.mu.Lock()
	c.input.Cancel()
	c.clearActivePreviewLocked()
	c.cancelSnapTimerLocked()
	c.mu.Unlock()

	c.zoom.ClearPending()
	c.doc.ClearLasers()
	cleared := c.doc.Clear()
	if cleared {
		c.MarkStaticDirty(BakeClear)
		c.notifyHistoryChanged()
	} else {
		c.requestRepaint(false, true)
	}
	return cleared
}

// ToggleZoomBox toggles the 2.5x Local Zoom Box open or closed.
// When closing via ToggleZoomBox, any pending ZoomBox strokes are committed first
// so the presenter never loses their last word.
func (c *Controller) ToggleZoomBox() {
	if c.zoom.Open() {
		c.zoom.Commit(time.Now())
		c.SetZoomBoxOpen(false)
		return
	}
	c.SetZoomBoxOpen(true)
}

// SetZoomBoxOpen opens or closes the Local Zoom Box.
func (c *Controller) SetZoomBoxOpen(open bool) {
	if open && c.Mode() == ink.ToolPassThrough {
		c.SetMode(ink.ToolPen)
	}
	changed := c.zoom.SetOpen(open)
	if !changed {
		return
	}
	if !open {
		// Never leave pointerInPad stuck true when ZoomBox closes (e.g. via Tab)
		// while the cursor was hovering inside the pad, or the main nib crosshair would hide.
		c.mu.Lock()
		c.pointerInPad = false
		c.mu.Unlock()
	}
	c.setZoomBoxOpenSignal(open)
	c.mu.Lock()
	onZoom := c.onZoomBoxChanged
	c.mu.Unlock()
	if onZoom != nil {
		onZoom(open)
	}
	c.requestRepaint(false, true)
}

// ZoomBoxOpen reports whether the 2.5x Local Zoom Box is currently open.
func (c *Controller) ZoomBoxOpen() bool {
	return c.zoom.Open()
}

// HandleFocusLost safely releases latched key/mouse state when the window loses focus.
func (c *Controller) HandleFocusLost() {
	now := time.Now()
	c.mu.Lock()
	wasDrawing := c.input.IsDrawing()
	c.correction = correctionPointer{}
	res := c.input.OnFocusLost(now)
	c.restoreMainTouchpadConfigLocked()
	c.touchpadActive = false
	c.touchpadFilter.Reset()
	var bakedStatic, histChanged bool
	if res.Action == ink.ActionStrokeEnd {
		bakedStatic, histChanged = c.finalizeStrokeLocked(res, now)
	} else {
		c.clearActivePreviewLocked()
	}
	c.cancelSnapTimerLocked()
	onDraw := c.onDrawingChanged
	onHist := c.onHistoryChanged
	c.mu.Unlock()

	c.zoom.HandleFocusLost(now)
	if wasDrawing && onDraw != nil {
		onDraw(false)
	}
	if histChanged && onHist != nil {
		onHist(c.CanUndo(), c.CanRedo())
	}
	c.requestRepaint(bakedStatic, true)
}

// HandleKeyDown handles key presses for Hold-to-Draw and ZoomBox shortcuts (`Enter`, `Esc`).
func (c *Controller) HandleKeyDown(e ui.KeyEvent) bool {
	if hasShortcutModifiers(e.Mods) {
		return false
	}
	key := resolveKey(e)
	return c.HandleKeyDownAt(key, e.Repeat, time.Now())
}

// HandleKeyUp handles key releases for Hold-to-Draw pen-up.
func (c *Controller) HandleKeyUp(e ui.KeyEvent) bool {
	key := resolveKey(e)
	return c.HandleKeyUpAt(key, time.Now())
}

// HandleKeyDownAt is the deterministic timestamped key-down entry point used by both
// live MyGo UI events and headless unit tests.
func (c *Controller) HandleKeyDownAt(key ui.Key, repeat bool, now time.Time) bool {
	if now.IsZero() {
		now = time.Now()
	}

	// Never hijack keyboard events while the inline handwritten quick-type box is open
	// so Windows Chinese IME composition and text editing work cleanly.
	if c.IsTypingText() {
		return false
	}

	if key == ui.KeyX {
		return c.setMouseClutch(true, now)
	}

	if mapHoldKeyName(key) != "" && c.TouchpadActive() {
		return false
	}

	// ZoomBox keyboard controls take priority when ZoomBox is open.
	if c.zoom.Open() {
		switch key {
		case ui.KeyEnter:
			if !repeat {
				c.zoom.Commit(now)
			}
			return true
		case ui.KeyEscape:
			if !repeat {
				c.zoom.CloseAndClear()
			}
			return true
		}

		if keyName := mapHoldKeyName(key); keyName != "" {
			c.mu.Lock()
			inPad := c.pointerInPad
			c.mu.Unlock()
			if inPad || c.zoom.IsDrawing() {
				if handled := c.zoom.HandleKeyDownAt(keyName, now); handled {
					return true
				}
			}
		}
	}

	keyName := mapHoldKeyName(key)
	if keyName == "" {
		return false
	}

	c.mu.Lock()
	wasDrawing := c.input.IsDrawing()
	res, handled := c.input.OnKeyDown(keyName, now)
	if !handled {
		c.mu.Unlock()
		return false
	}
	bakedStatic, histChanged, drawChanged, isNowDrawing, needSnapTimer := c.applyInputResultLocked(res, wasDrawing, now)
	onDraw := c.onDrawingChanged
	onHist := c.onHistoryChanged
	c.mu.Unlock()

	if needSnapTimer {
		c.scheduleSnapTimer()
	}
	if drawChanged && onDraw != nil {
		onDraw(isNowDrawing)
	}
	if histChanged && onHist != nil {
		onHist(c.CanUndo(), c.CanRedo())
	}
	c.requestRepaint(bakedStatic, true)
	return true
}

// HandleKeyUpAt is the deterministic timestamped key-up entry point used by both
// live MyGo UI events and headless unit tests.
func (c *Controller) HandleKeyUpAt(key ui.Key, now time.Time) bool {
	if now.IsZero() {
		now = time.Now()
	}
	if c.IsTypingText() {
		return false
	}
	if key == ui.KeyX {
		return c.setMouseClutch(false, now)
	}
	keyName := mapHoldKeyName(key)
	if keyName == "" {
		return false
	}

	// If ZoomBox owns an active Hold-to-Draw stroke, always release it there first.
	if c.zoom.Open() && (c.zoom.IsPenDown() || c.zoom.IsDrawing()) {
		if handled := c.zoom.HandleKeyUpAt(keyName, now); handled {
			return true
		}
	}

	c.mu.Lock()
	wasDrawing := c.input.IsDrawing()
	res, handled := c.input.OnKeyUp(keyName, now)
	if !handled {
		c.mu.Unlock()
		return false
	}
	bakedStatic, histChanged, drawChanged, isNowDrawing, needSnapTimer := c.applyInputResultLocked(res, wasDrawing, now)
	onDraw := c.onDrawingChanged
	onHist := c.onHistoryChanged
	onWarp := c.onCursorWarp
	c.mu.Unlock()

	c.maybeWarpCursor(res, onWarp)
	if needSnapTimer {
		c.scheduleSnapTimer()
	}
	if drawChanged && onDraw != nil {
		onDraw(isNowDrawing)
	}
	if histChanged && onHist != nil {
		onHist(c.CanUndo(), c.CanRedo())
	}
	c.requestRepaint(bakedStatic, true)
	return true
}

// ToggleStraightening applies or restores a slight near-axis correction
// to the last pen gesture. An open batch owns edits until commit.
func (c *Controller) ToggleStraightening() bool {
	if c.IsDrawing() || c.zoom.IsDrawing() || c.Mode() != ink.ToolPen {
		return false
	}
	if local, _, _ := c.zoom.history(); local {
		return c.zoom.editPending(ink.ToggleStraightening)
	}
	if !c.doc.ToggleStraightening() {
		return false
	}
	c.MarkStaticDirty(BakeCorrection)
	c.notifyHistoryChanged()
	return true
}

// ToggleTransferAt corrects a connection with Shift+click.
func (c *Controller) ToggleTransferAt(x, y float64) bool {
	if !c.doc.ToggleTransferAt(ink.Vec2{X: x, Y: y}, 6) {
		return false
	}
	c.MarkStaticDirty(BakeCorrection)
	c.notifyHistoryChanged()
	return true
}

// HandlePointerAt processes a main-canvas pointer event at an explicit timestamp.
// This pure entry point powers both live MyGo pointer events and headless tests.
func (c *Controller) HandlePointerAt(kind ui.PointerEventKind, x, y float64, button int, now time.Time) {
	c.handlePointer(kind, x, y, button, now, true)
}

func (c *Controller) handlePointer(kind ui.PointerEventKind, x, y float64, button int, now time.Time, mouse bool) {
	if now.IsZero() {
		now = time.Now()
	}

	c.mu.Lock()
	suppress := c.shouldSuppressRelativeMouseLocked(now)
	curMode := c.mode
	c.mu.Unlock()
	if suppress {
		return
	}

	// In Handwrite Quick-Type mode (ToolText), clicking the canvas opens (or
	// commits-then-opens) the floating IME inline text input at (x, y).
	if curMode == ink.ToolText {
		if kind == ui.PointerPress && button == 0 {
			if c.IsTypingText() {
				c.CommitTextInput()
			}
			c.BeginTextInput(x, y)
		}
		return
	}

	// While ZoomBox is open, clicking on the main canvas relocates the target anchor
	// box directly to the clicked position so the presenter can jump anywhere on the slide.
	if c.zoom.Open() && kind == ui.PointerPress && button == 0 {
		c.mu.Lock()
		c.pointerInPad = false
		_ = c.input.OnPointerMove(x, y, now)
		c.mu.Unlock()
		c.zoom.SetAnchorCenteredY(x, y)
		c.requestRepaint(false, true)
		return
	}

	c.mu.Lock()
	// Any pointer event reaching the main canvas confirms the pointer is NOT inside
	// the ZoomBox pad, keeping the main nib crosshair reliably visible.
	c.pointerInPad = false
	if c.mode == ink.ToolPassThrough {
		c.mu.Unlock()
		return
	}

	wasDrawing := c.input.IsDrawing()
	var bakedStatic, histChanged, drawChanged, isNowDrawing, needSnapTimer bool
	var warpRes ink.InputResult
	applyEdit := c.correction.step(kind, x, y, button, mouse && !wasDrawing && c.mode == ink.ToolPen && c.continuousMode)
	if applyEdit {
		if c.doc.EditTransfer(c.correction.rangeAt(1)) {
			c.markStaticDirtyLocked(BakeCorrection)
			bakedStatic, histChanged = true, true
		}
	}

	switch kind {
	case ui.PointerMove:
		res := c.input.OnPointerMove(x, y, now)
		bakedStatic, histChanged, drawChanged, isNowDrawing, needSnapTimer = c.applyInputResultLocked(res, wasDrawing, now)

	case ui.PointerPress:
		if button == 0 {
			// Ensure cursor position is seeded at exact press coordinate before engaging.
			_ = c.input.OnPointerMove(x, y, now)
			res := c.input.OnPointerDown(now, mouse)
			bakedStatic, histChanged, drawChanged, isNowDrawing, needSnapTimer = c.applyInputResultLocked(res, wasDrawing, now)
		} else if mouse && c.input.IsPenDown() {
			// MyGo hands capture to the new button. We may never get
			// the primary release. Preserve ink and any keyboard hold.
			warpRes = c.input.OnMouseUp(now)
			bakedStatic, histChanged, drawChanged, isNowDrawing, needSnapTimer = c.applyInputResultLocked(warpRes, wasDrawing, now)
		}

	case ui.PointerRelease:
		if button == 0 {
			moveRes := c.input.OnPointerMove(x, y, now)
			res := c.input.OnMouseUp(now)
			if res.Action == ink.ActionNone && moveRes.Action == ink.ActionStrokeUpdate {
				res = moveRes
			}
			warpRes = res
			bakedStatic, histChanged, drawChanged, isNowDrawing, needSnapTimer = c.applyInputResultLocked(res, wasDrawing, now)
		}

	case ui.PointerCancel:
		res := c.input.OnFocusLost(now)
		bakedStatic, histChanged, drawChanged, isNowDrawing, needSnapTimer = c.applyInputResultLocked(res, wasDrawing, now)
	}

	onDraw := c.onDrawingChanged
	onHist := c.onHistoryChanged
	onWarp := c.onCursorWarp
	c.mu.Unlock()

	c.maybeWarpCursor(warpRes, onWarp)
	if needSnapTimer {
		c.scheduleSnapTimer()
	}
	if drawChanged && onDraw != nil {
		onDraw(isNowDrawing)
	}
	if histChanged && onHist != nil {
		onHist(c.CanUndo(), c.CanRedo())
	}
	c.requestRepaint(bakedStatic, true)
}

// HandleTouchpadSample processes a normalized Precision Touchpad HID sample as
// absolute-coordinate drawing tablet input, filtering out multi-finger/palm
// gestures via FilterSingleFinger, mapping onto either the open ZoomBox pad or
// the main canvas with optional aspect-ratio preservation, bypassing Sniper
// Slowdown (exact 1:1 absolute coords), and suppressing relative OS mouse events
// for TouchpadMouseSuppressWindow so Windows mouse emulation never fights drawing.
func (c *Controller) HandleTouchpadSample(sample touchpad.Sample, info touchpad.DeviceInfo, target touchpad.MappingTarget, preserveAspect bool) {
	ts := sample.Timestamp
	if ts.IsZero() {
		ts = c.now()
		sample.Timestamp = ts
	}

	filtered, action := c.touchpadFilter.Process(sample)
	if action == touchpad.FilterIgnore {
		return
	}

	c.mu.Lock()
	mode := c.mode
	lw, lh := c.logicalW, c.logicalH
	wasActive := c.touchpadActive
	held := c.input.IsPenDown()
	lockedTarget := c.touchpadStrokeTarget
	c.mu.Unlock()

	// A new contact cannot replace a held mouse/keyboard gesture. Ignored
	// contacts must not suppress its eventual button-up or steal its gain.
	if !wasActive && (action != touchpad.FilterDown || held || c.zoom.IsPenDown()) {
		return
	}

	if mode == ink.ToolPassThrough || mode == ink.ToolText {
		if wasActive {
			c.CancelTouchpad()
		}
		return
	}

	zoomOpen := c.zoom.Open()
	padW, padH := c.zoom.PadSize()
	canvasRect := touchpad.Rect{X: 0, Y: 0, W: lw, H: lh}
	zoomBoxRect := touchpad.Rect{X: 0, Y: 0, W: padW, H: padH}
	mapper := touchpad.NewMapper(target, preserveAspect, info)

	switch action {
	case touchpad.FilterDown:
		x, y, resolved := mapper.MapToTarget(filtered.NormX, filtered.NormY, canvasRect, zoomBoxRect, zoomOpen)
		if resolved == touchpad.MapToCanvas && canvasRect.Empty() {
			return
		}
		if resolved == touchpad.MapToZoomBox && zoomBoxRect.Empty() {
			return
		}
		c.mu.Lock()
		c.touchpadActive = true
		c.touchpadStrokeTarget = resolved
		c.lastTouchpadTime = ts
		c.mu.Unlock()

		if resolved == touchpad.MapToZoomBox {
			c.zoom.handleTouchpadAction(action, x, y, ts)
		} else {
			c.handleMainTouchpadAction(action, x, y, ts)
		}

	case touchpad.FilterMove:
		if !wasActive {
			return
		}
		if lockedTarget == touchpad.MapToZoomBox {
			x, y := mapper.Map(filtered.NormX, filtered.NormY, zoomBoxRect)
			c.zoom.handleTouchpadAction(action, x, y, ts)
		} else {
			if canvasRect.Empty() {
				return
			}
			x, y := mapper.Map(filtered.NormX, filtered.NormY, canvasRect)
			c.handleMainTouchpadAction(action, x, y, ts)
		}

	case touchpad.FilterUp:
		c.mu.Lock()
		c.touchpadActive = false
		c.lastTouchpadTime = ts
		c.mu.Unlock()
		if !wasActive {
			return
		}
		if lockedTarget == touchpad.MapToZoomBox {
			x, y := mapper.Map(filtered.NormX, filtered.NormY, zoomBoxRect)
			c.zoom.handleTouchpadAction(action, x, y, ts)
		} else {
			if canvasRect.Empty() {
				c.handleMainTouchpadAction(touchpad.FilterCancel, 0, 0, ts)
				return
			}
			x, y := mapper.Map(filtered.NormX, filtered.NormY, canvasRect)
			c.handleMainTouchpadAction(action, x, y, ts)
		}

	case touchpad.FilterCancel:
		c.mu.Lock()
		c.touchpadActive = false
		c.lastTouchpadTime = ts
		c.mu.Unlock()
		if !wasActive {
			return
		}
		if lockedTarget == touchpad.MapToZoomBox {
			c.zoom.handleTouchpadAction(action, 0, 0, ts)
		} else {
			c.handleMainTouchpadAction(action, 0, 0, ts)
		}
	}
}

// CancelTouchpad resets Precision Touchpad single-finger tracking, aborts any
// in-progress touchpad stroke without committing stray ink, and clears relative
// mouse suppression immediately.
func (c *Controller) CancelTouchpad() {
	c.touchpadFilter.Reset()

	c.mu.Lock()
	wasDrawingMain := c.touchpadDrawingMain
	wasDrawing := c.input.IsDrawing()
	c.touchpadActive = false
	c.lastTouchpadTime = time.Time{}
	if wasDrawingMain {
		c.input.Cancel()
		c.restoreMainTouchpadConfigLocked()
		c.clearActivePreviewLocked()
		c.cancelSnapTimerLocked()
	}
	onDraw := c.onDrawingChanged
	c.mu.Unlock()

	c.zoom.cancelTouchpadStroke()

	if wasDrawingMain && wasDrawing && onDraw != nil {
		onDraw(false)
	}
	if wasDrawingMain {
		c.requestRepaint(false, true)
	}
}

// TouchpadActive reports whether a Precision Touchpad primary writing finger is
// currently active in contact.
func (c *Controller) TouchpadActive() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.touchpadActive
}

func (c *Controller) shouldSuppressRelativeMouse(now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.shouldSuppressRelativeMouseLocked(now)
}

func (c *Controller) shouldSuppressRelativeMouseLocked(now time.Time) bool {
	if c.touchpadActive {
		return true
	}
	if !c.lastTouchpadTime.IsZero() && !now.IsZero() {
		dt := now.Sub(c.lastTouchpadTime)
		if dt >= 0 && dt < TouchpadMouseSuppressWindow {
			return true
		}
	}
	return false
}

func (c *Controller) handleMainTouchpadAction(action touchpad.FilterAction, x, y float64, now time.Time) {
	c.mu.Lock()
	c.pointerInPad = false
	if c.mode == ink.ToolPassThrough || c.mode == ink.ToolText {
		c.restoreMainTouchpadConfigLocked()
		c.mu.Unlock()
		return
	}

	wasDrawing := c.input.IsDrawing()
	var bakedStatic, histChanged, drawChanged, isNowDrawing, needSnapTimer bool

	switch action {
	case touchpad.FilterDown:
		if !c.touchpadDrawingMain {
			cfg := c.input.Config()
			c.touchpadPrevMouseFallback = cfg.MouseFallbackEnabled
			c.touchpadPrevSniper = cfg.SniperSlowdownEnabled
			c.touchpadDrawingMain = true
		}
		c.input.SetMouseFallback(true)
		c.input.SetSniperSlowdown(false)
		// Align exact absolute canvas coordinates with zero residual hover offset.
		c.input.OnCursorWarped(x, y)
		res := c.input.OnPointerDown(now, false)
		bakedStatic, histChanged, drawChanged, isNowDrawing, needSnapTimer = c.applyInputResultLocked(res, wasDrawing, now)

	case touchpad.FilterMove:
		res := c.input.OnPointerMove(x, y, now)
		bakedStatic, histChanged, drawChanged, isNowDrawing, needSnapTimer = c.applyInputResultLocked(res, wasDrawing, now)

	case touchpad.FilterUp:
		moveRes := c.input.OnPointerMove(x, y, now)
		res := c.input.OnMouseUp(now)
		if res.Action == ink.ActionNone && moveRes.Action == ink.ActionStrokeUpdate {
			res = moveRes
		}
		c.restoreMainTouchpadConfigLocked()
		bakedStatic, histChanged, drawChanged, isNowDrawing, needSnapTimer = c.applyInputResultLocked(res, wasDrawing, now)

	case touchpad.FilterCancel:
		c.input.Cancel()
		c.restoreMainTouchpadConfigLocked()
		c.clearActivePreviewLocked()
		c.cancelSnapTimerLocked()
		isNowDrawing = c.input.IsDrawing()
		drawChanged = isNowDrawing != wasDrawing
	}

	onDraw := c.onDrawingChanged
	onHist := c.onHistoryChanged
	c.mu.Unlock()

	if needSnapTimer {
		c.scheduleSnapTimer()
	}
	if drawChanged && onDraw != nil {
		onDraw(isNowDrawing)
	}
	if histChanged && onHist != nil {
		onHist(c.CanUndo(), c.CanRedo())
	}
	c.requestRepaint(bakedStatic, true)
}

func (c *Controller) restoreMainTouchpadConfigLocked() {
	if !c.touchpadDrawingMain {
		return
	}
	c.input.SetMouseFallback(c.touchpadPrevMouseFallback)
	c.input.SetSniperSlowdown(c.touchpadPrevSniper)
	c.touchpadDrawingMain = false
}

// EvaluateSnapDwell checks whether the current active stroke has dwelled >= 450ms
// and, if shape snapping is enabled, snaps the live preview to a standard primitive.
// Returns true if a geometric shape was snapped.
func (c *Controller) EvaluateSnapDwell(now time.Time) bool {
	if now.IsZero() {
		now = time.Now()
	}

	c.mu.Lock()
	if !c.canSnapLocked() || !c.input.IsDrawing() {
		c.mu.Unlock()
		return false
	}
	if c.input.DwellDuration(now) < c.snapCfg.DwellDuration {
		c.mu.Unlock()
		return false
	}
	pts := c.input.ActivePoints()
	if len(pts) < 2 {
		c.mu.Unlock()
		return false
	}
	shape, ok := ink.DetectShape(pts, c.snapCfg)
	if !ok || shape == nil {
		c.mu.Unlock()
		return false
	}
	outline, contours := ink.GenerateShapeOutline(shape, c.activeStyle)
	c.activeSnapped = shape
	c.previewPending, c.predictedTip = false, false
	c.activeOutline = outline
	c.activeContours = contours
	c.mu.Unlock()

	c.requestRepaint(false, true)
	return true
}

// TickLasers evaluates active fading laser strokes at timestamp now, pruning expired
// strokes and reporting how many remain active and whether another animation frame is needed.
func (c *Controller) TickLasers(now time.Time) (activeCount int, needsRepaint bool) {
	if now.IsZero() {
		now = time.Now()
	}
	lasers := c.doc.ActiveLasers(now)
	return len(lasers), len(lasers) > 0
}

// Mount builds and returns the MyGo Native UI element tree containing:
//   - Static Layer: offscreen ui.Canvas blitted every frame, rebaked only when dirty.
//   - Active Layer: live ui.Box().Draw rendering the in-progress stroke, fading laser
//     strokes, ZoomBox anchor indicator + ghost preview, and minimalist nib crosshair.
//   - ZoomBox Overlay: 2.5x Local Zoom Box card built with deziro-ui widgets at bottom.
func (c *Controller) Mount(ctx *ui.Context) ui.Element {
	c.mu.Lock()
	c.uiCtx = ctx
	c.mu.Unlock()

	c.zoom.AttachContext(ctx)

	ui.OnCleanup(func() {
		c.mu.Lock()
		c.cancelSnapTimerLocked()
		c.mu.Unlock()
		c.zoom.CancelDwellTimer()
	})

	root := ui.ZStack().Style(style.Size(style.Fill, style.Fill)).Children(func() {
		// Layer 1: Static Layer (offscreen GPU ui.Canvas, blitted each frame).
		staticBox := ui.Box().
			Style(style.Size(style.Fill, style.Fill)).
			PassThrough(true).
			Draw(c.drawStaticLayer)

		// Layer 2: Active Layer (live stroke, laser fade, anchor indicator, nib crosshair).
		activeBox := ui.Box().
			Style(
				style.Size(style.Fill, style.Fill),
				style.Dynamic(func() style.Attr {
					switch c.modeSig.Get() {
					case ink.ToolPassThrough:
						return style.Cursor(style.CursorDefault)
					case ink.ToolText:
						return style.Cursor(style.CursorText)
					default:
						return style.Cursor(style.CursorNone)
					}
				}),
			).
			PassThrough(func() bool {
				return !c.drawModeSig.Get()
			}).
			Draw(c.drawActiveLayer).
			OnHover(func(in bool) {
				if in {
					c.setPointerInPad(false)
				} else {
					c.mu.Lock()
					c.correction.hover = c.correction.down
					c.mu.Unlock()
				}
				c.requestRepaint(false, true)
			}).
			OnPointerMove(func(x, y float32) {
				c.HandlePointerAt(ui.PointerMove, float64(x), float64(y), 0, c.now())
			}).
			OnPointer(func(e ui.PointerEvent) {
				if e.Kind == ui.PointerPress && e.Button == 0 && e.Mods == ui.Shift && c.Mode() == ink.ToolPen && !c.IsDrawing() {
					c.ToggleTransferAt(float64(e.X), float64(e.Y))
					return
				}
				c.handlePointer(e.Kind, float64(e.X), float64(e.Y), e.Button, c.now(), e.Pointer == ui.PointerMouse)
			})

		c.mu.Lock()
		c.staticBox = staticBox
		c.activeBox = activeBox
		c.mu.Unlock()

		// Layer 3: 2.5x Local Zoom Box overlay card positioned at bottom of screen.
		ui.Show(c.zoomBoxOpenSig, func() {
			c.zoom.MountOverlay(ctx)
		})

		// Layer 4: Floating inline IME-compatible Handwritten Quick-Type input box.
		ui.Show(c.textTypingSig, func() {
			c.mountTextInputOverlay(ctx)
		})
	})

	return root
}

// drawStaticLayer paints Layer 1: maintains the DPI-scaled offscreen premultiplied
// RGBA backing buffer & persistent GPU *ui.Bitmap, rebaking persistent vector strokes
// from ink.Document ONLY when staticDirty is true (with O(1) incremental append on
// pen-up / ZoomCommit so already-drawn strokes are never cleared or re-rasterized),
// and blitting the cached GPU texture every frame.
//
// Using a dedicated premultiplied *image.RGBA + *ui.Bitmap instead of ui.Canvas
// completely bypasses MyGo's shared MaskAtlas, making Static Layer 100% immune to
// MaskAtlas-full multi-pass retry drops, Scene.Own 4096px atlas ceilings, and
// 1x transform rasterization blurriness on HiDPI displays.
func (c *Controller) drawStaticLayer(p *ui.Painter, r ui.Rect) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	scale := float64(p.Scale())
	if scale <= 0 {
		scale = 1.0
	}
	pw, ph := PhysicalSize(float64(r.W), float64(r.H), scale)

	c.mu.Lock()
	viewportChanged := c.logicalW != float64(r.W) || c.logicalH != float64(r.H)
	if viewportChanged {
		c.logicalW = float64(r.W)
		c.logicalH = float64(r.H)
	}
	lw, lh := c.logicalW, c.logicalH
	sizeChanged := c.staticImg == nil || c.staticPhysW != pw || c.staticPhysH != ph || math.Abs(c.dpiScale-scale) > 1e-4
	c.dpiScale = scale
	if sizeChanged {
		wasNil := c.staticImg == nil
		c.staticPhysW = pw
		c.staticPhysH = ph
		if wasNil {
			c.markStaticDirtyLocked(BakeInitial)
		} else {
			c.markStaticDirtyLocked(BakeResize)
		}
	}

	needBake := c.staticDirty
	bakeGen := c.staticGen
	reason := c.lastBakeReason
	whiteboard := c.whiteboardMode
	mode := c.mode
	isDarkFn := c.isDark
	c.mu.Unlock()

	if viewportChanged {
		c.zoom.SetViewportSize(lw, lh)
	}

	// staticImg, staticBitmap, staticRaster, and baked* belong exclusively to the UI
	// paint thread (drawStaticLayer).
	recreated := false
	if c.staticImg == nil || c.staticImg.Bounds().Dx() != pw || c.staticImg.Bounds().Dy() != ph {
		c.staticImg = image.NewRGBA(image.Rect(0, 0, pw, ph))
		c.bakedStrokeIDs = c.bakedStrokeIDs[:0]
		c.bakedPhysW = 0
		c.bakedPhysH = 0
		recreated = true
		needBake = true
	}

	if needBake {
		strokes := c.doc.Strokes()
		incremental := !recreated &&
			c.bakedPhysW == pw &&
			c.bakedPhysH == ph &&
			math.Abs(c.bakedScale-scale) <= 1e-4 &&
			(reason == BakePenUp || reason == BakeZoomCommit || reason == BakeTextCommit) &&
			len(strokes) >= len(c.bakedStrokeIDs) &&
			strokeIDsMatchPrefix(c.bakedStrokeIDs, strokes)

		if incremental {
			for _, st := range strokes[len(c.bakedStrokeIDs):] {
				c.staticRaster.rasterizeStroke(c.staticImg, st, scale, 1.0)
			}
		} else {
			clear(c.staticImg.Pix)
			for _, st := range strokes {
				c.staticRaster.rasterizeStroke(c.staticImg, st, scale, 1.0)
			}
		}

		if cap(c.bakedStrokeIDs) < len(strokes) {
			c.bakedStrokeIDs = make([]uint64, len(strokes))
		} else {
			c.bakedStrokeIDs = c.bakedStrokeIDs[:len(strokes)]
		}
		for i, st := range strokes {
			c.bakedStrokeIDs[i] = st.ID
		}
		c.bakedPhysW = pw
		c.bakedPhysH = ph
		c.bakedScale = scale

		if c.staticBitmap == nil || recreated {
			c.staticBitmap = ui.NewBitmap(c.staticImg)
		} else {
			c.staticBitmap.Update(c.staticImg)
		}

		c.mu.Lock()
		if c.staticGen == bakeGen {
			c.staticDirty = false
		}
		c.rebakeCount++
		c.mu.Unlock()
	}

	// Paint opaque theme-aware whiteboard / blackboard backdrop BEFORE blitting
	// staticBitmap so all strokes, handwritten text, laser trails, ZoomBox anchor,
	// and nib crosshair draw cleanly ON TOP. In Pass-through Mode, never paint an
	// opaque wall so the underlying desktop stays 100% visible (A == 0).
	if whiteboard && mode != ink.ToolPassThrough {
		dark := false
		if isDarkFn != nil {
			dark = isDarkFn()
		}
		p.Fill(r, WhiteboardColor(dark), 0)
	}

	if c.staticBitmap != nil {
		p.Image(c.staticBitmap, r, ui.FillBox)
	}
}

func strokeIDsMatchPrefix(baked []uint64, strokes []*ink.Stroke) bool {
	if len(baked) > len(strokes) {
		return false
	}
	for i, id := range baked {
		if strokes[i] == nil || strokes[i].ID != id {
			return false
		}
	}
	return true
}

// drawActiveLayer paints Layer 2:
//  1. Active fading laser strokes (with 1.5s smooth auto-fade & animation frame tick).
//  2. Live in-progress stroke outline (freehand or live 450ms snapped shape).
//  3. ZoomBox target anchor box indicator + real-time 1/2.5 ghost preview when open.
//  4. Minimalist nib crosshair at the exact virtual target in Draw Mode.
func (c *Controller) drawActiveLayer(p *ui.Painter, r ui.Rect) {
	now := p.Now()
	if now.IsZero() {
		now = time.Now()
	}

	paintOverlay := func() {
		// 1. Transient auto-fading laser strokes (Spec Section 6.3).
		lasers := c.doc.ActiveLasers(now)
		for _, ls := range lasers {
			drawLaserOnPainter(p, ls.Stroke, ls.Alpha)
		}
		if len(lasers) > 0 {
			// Smooth ~60fps fade animation; automatically stops once all lasers expire.
			p.RepaintNext()
		}

		// Consume high-rate reports in a batch, including motion that never
		// produced a WM_MOUSEMOVE (subpixel deltas or a screen edge).
		c.mu.Lock()
		pollMouse := c.input.UsingRelativeMouse()
		moved := c.input.FlushMouse(now)
		if moved {
			c.activeSnapped = nil
			c.previewPending = true
		}
		// Render the most recent capture once per frame. If a prediction
		// was shown and no movement followed, retract it at the next paint.
		if c.previewPending {
			c.updateActivePreviewLocked()
		} else if c.predictedTip {
			c.buildPreviewLocked(false)
		}
		pollMouse = pollMouse || c.predictedTip
		rearmSnap := moved && c.canSnapLocked()
		mode := c.mode
		color := c.color
		baseWidth := c.baseWidth
		eraserRadius := c.eraserRadius
		isDrawing := c.input.IsDrawing()
		isPenDown := c.input.IsPenDown()
		nib, hasCursor := c.input.NibPosition()
		inPad := c.pointerInPad
		correction := c.correction
		activeStyle := c.activeStyle
		// Each preview owns immutable geometry. The next frame replaces
		// these slices as a unit without mutating the previous arrays.
		activeOutline := c.activeOutline
		activeSubStrokes := c.activeSubStrokes
		activeContours := c.activeContours
		c.mu.Unlock()

		if pollMouse {
			p.RepaintNext()
		}
		if rearmSnap {
			c.scheduleSnapTimer()
		}

		// 2. Live in-progress stroke.
		if isDrawing && (len(activeSubStrokes) > 0 || len(activeOutline) >= 3 || len(activeContours) > 0) {
			if activeStyle.Mode == ink.ToolPen && len(activeSubStrokes) > 0 && len(activeContours) == 0 {
				drawStrokeSegmentsOnPainter(p, activeSubStrokes, activeStyle.EffectiveColor(), 1.0, 1)
			} else {
				subpaths := activeContours
				if len(subpaths) == 0 {
					subpaths = [][][2]float64{activeOutline}
				}
				if activeStyle.Mode == ink.ToolLaser {
					drawLaserSubpaths(p, subpaths, activeStyle, 1.0, 1)
				} else {
					if path := BuildUIPath(subpaths); path != nil {
						p.FillPath(path, inkColorToStyle(activeStyle.EffectiveColor(), 1.0))
					}
				}
			}
		}

		// 3. ZoomBox target anchor box indicator & live 1/Scale ghost preview.
		zoomOpen := c.zoom.Open()
		if zoomOpen {
			c.drawZoomAnchorOverlay(p)
		}

		// 3.5. Live handwritten quick-type preview (NonZero RGBA scratch bitmap).
		c.drawHandwritePreview(p, float64(p.Scale()))

		// 4. Visual nib crosshair in Draw Mode (hidden in PassThrough, ToolText, or while cursor is inside open ZoomBox pad).
		if mode != ink.ToolPassThrough && mode != ink.ToolText && hasCursor && (!inPad || !zoomOpen) {
			if !isPenDown && correction.hover {
				drawCorrection(p, c.doc.FindTransfer(correction.rangeAt(1)), correction, 1)
			}
			drawNibCrosshair(p, nib, mode, color, baseWidth, eraserRadius, isPenDown)
		}
	}

	if r.X != 0 || r.Y != 0 {
		p.Clip(r, 0, func() {
			p.Transform(ui.Translation(r.X, r.Y), paintOverlay)
		})
	} else {
		paintOverlay()
	}
}

func (c *Controller) drawZoomAnchorOverlay(p *ui.Painter) {
	ar := c.zoom.AnchorRect()
	rect := ui.Rect{
		X: float32(ar.MinX),
		Y: float32(ar.MinY),
		W: float32(ar.Width()),
		H: float32(ar.Height()),
	}
	if rect.W <= 0 || rect.H <= 0 {
		return
	}

	accent := style.RGB(0x25, 0x63, 0xEB)
	if th := p.Theme(); th != nil && th.Accent.IsSet() {
		accent = th.Accent
	}

	// Subtle anchor target box on the main canvas.
	p.Fill(rect, accent.Alpha(0.07), 4)
	p.StrokeDashed(rect, accent.Alpha(0.75), 4, 1.5)

	// Corner ticks for crisp visual alignment on busy PPT slides.
	const tickLen float32 = 8
	tickColor := accent.Alpha(0.9)
	p.Line(rect.X, rect.Y, rect.X+tickLen, rect.Y, 2, tickColor)
	p.Line(rect.X, rect.Y, rect.X, rect.Y+tickLen, 2, tickColor)
	p.Line(rect.X+rect.W-tickLen, rect.Y, rect.X+rect.W, rect.Y, 2, tickColor)
	p.Line(rect.X+rect.W, rect.Y, rect.X+rect.W, rect.Y+tickLen, 2, tickColor)

	// Share immutable paths with the pad. Do not deep-copy the full raw
	// history on every repaint just to place this ghost.
	c.zoom.mu.Lock()
	strokes := c.zoom.visibleStrokesLocked()
	anchor := c.zoom.anchor
	c.zoom.mu.Unlock()
	p.Transform(ui.Translation(float32(anchor.X), float32(anchor.Y)), func() {
		for _, st := range strokes {
			drawStrokeOnPainter(p, st, 0.55, 1)
		}
	})
}

// applyInputResultLocked processes an InputResult while holding c.mu.
func (c *Controller) applyInputResultLocked(res ink.InputResult, wasDrawing bool, now time.Time) (bakedStatic, histChanged, drawChanged, isNowDrawing, needSnapTimer bool) {
	switch res.Action {
	case ink.ActionStrokeStart:
		c.activeStyle = c.currentStrokeStyleLocked()
		c.activeSnapped = nil
		c.queuePreviewLocked()
		if c.canSnapLocked() {
			needSnapTimer = true
		}

	case ink.ActionStrokeUpdate:
		// If the user moved out of dwell radius after a live snap, return to freehand.
		if c.activeSnapped != nil && c.input.DwellDuration(now) < c.snapCfg.DwellDuration {
			c.activeSnapped = nil
		}
		if c.activeSnapped == nil {
			c.queuePreviewLocked()
		}
		if c.canSnapLocked() {
			needSnapTimer = true
		}

	case ink.ActionStrokeEnd:
		c.cancelSnapTimerLocked()
		bakedStatic, histChanged = c.finalizeStrokeLocked(res, now)

	case ink.ActionErase:
		erased := c.doc.EraseAt(res.Point.X, res.Point.Y, c.eraserRadius)
		if len(erased) > 0 {
			c.markStaticDirtyLocked(BakeErase)
			bakedStatic = true
			histChanged = true
		}
	}

	isNowDrawing = c.input.IsDrawing()
	drawChanged = isNowDrawing != wasDrawing
	return bakedStatic, histChanged, drawChanged, isNowDrawing, needSnapTimer
}

// finalizeStrokeLocked builds the completed stroke, applies dwell snapping if active,
// pushes it to Document (baking persistent strokes to Static Layer, routing lasers to
// transient fade overlay), and clears active preview state. Caller must hold c.mu.
func (c *Controller) finalizeStrokeLocked(res ink.InputResult, now time.Time) (bakedStatic, histChanged bool) {
	points := res.Points
	if len(points) == 0 {
		c.clearActivePreviewLocked()
		return false, false
	}

	stStyle := c.activeStyle
	if !stStyle.Mode.IsDrawingTool() {
		stStyle = c.currentStrokeStyleLocked()
	}

	// Release coordinates and the last queued mouse reports can move the
	// nib after the live snap, without an intervening preview update.
	var snapped *ink.SnappedShape
	if c.canSnapLocked() && ink.HasDwell(points, c.snapCfg) {
		snapped = c.activeSnapped
		if snapped == nil {
			snapped, _ = ink.DetectShape(points, c.snapCfg)
		}
	}

	stroke := ink.FinishStroke(res, stStyle, snapped, c.beautifyEnabled)
	c.references.RefineTransfers(stroke)
	if stroke == nil {
		c.clearActivePreviewLocked()
		return false, false
	}
	if !now.IsZero() {
		stroke.FinishedAt = now
		if stroke.CreatedAt.IsZero() {
			stroke.CreatedAt = now
		}
	}

	c.clearActivePreviewLocked()
	c.doc.Push(stroke)

	// Laser strokes live exclusively on the Active Layer and fade over 1.5s;
	// Pen & Highlighter strokes bake onto the Static Layer and push Undo history.
	if stroke.Style.Mode == ink.ToolLaser {
		return false, false
	}

	c.markStaticDirtyLocked(BakePenUp)
	return true, true
}

func (c *Controller) queuePreviewLocked() {
	c.previewPending = true
	if c.uiCtx == nil {
		// A detached controller has no paint loop to service a pending frame.
		c.updateActivePreviewLocked()
	}
}

func (c *Controller) updateActivePreviewLocked() {
	c.buildPreviewLocked(c.predictionEnabled)
}

func (c *Controller) buildPreviewLocked(predict bool) {
	c.previewPending = false
	st := c.input.PreviewStroke(c.activeStyle, predict, c.predictionHorizon)
	if st == nil {
		c.clearActivePreviewLocked()
		return
	}
	c.predictedTip = len(st.Points) > c.input.SampleCount()
	c.activeOutline, c.activeSubStrokes, c.activeContours = st.Outline, st.SubStrokes, st.Contours
}

func (c *Controller) clearActivePreviewLocked() {
	c.previewPending, c.predictedTip = false, false
	c.activeOutline = nil
	c.activeSubStrokes = nil
	c.activeContours = nil
	c.activeSnapped = nil
}

func (c *Controller) currentStrokeStyleLocked() ink.StrokeStyle {
	switch c.mode {
	case ink.ToolHighlighter:
		st := ink.DefaultHighlighterStyle()
		st.Color = c.color
		st.BaseWidth = math.Min(math.Max(c.baseWidth*3.2, 14.0), 48.0)
		st.Smoothing = c.smoothing
		st.SpringEnabled = c.springEnabled
		return st
	case ink.ToolLaser:
		st := ink.DefaultLaserStyle()
		st.Color = c.color
		st.BaseWidth = math.Max(c.baseWidth, 4.0)
		st.Smoothing = c.smoothing
		st.SpringEnabled = c.springEnabled
		return st
	default:
		st := ink.DefaultPenStyle()
		st.Color = c.color
		st.BaseWidth = c.baseWidth
		st.Thinning = c.thinning
		st.Smoothing = c.smoothing
		st.SpringEnabled = c.springEnabled
		st.Mode = ink.ToolPen
		if c.uniformPen {
			st.Thinning, st.StartTaper, st.EndTaper = 0, 0, 0
		}
		st.Continuous = c.continuousMode
		st.ManualTransfers = c.manualTransfers
		st.LigatureEnabled = c.ligatureMode && !st.Continuous
		return st
	}
}

func (c *Controller) zoomBaseStyle() ink.StrokeStyle {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.mode.IsDrawingTool() {
		return c.currentStrokeStyleLocked()
	}
	st := ink.DefaultPenStyle()
	st.Color = c.color
	st.BaseWidth = c.baseWidth
	st.Thinning = c.thinning
	st.Smoothing = c.smoothing
	st.SpringEnabled = c.springEnabled
	st.Continuous = c.continuousMode
	st.ManualTransfers = c.manualTransfers
	st.LigatureEnabled = c.ligatureMode && !st.Continuous
	return st
}

func (c *Controller) commitZoomStrokes(strokes []*ink.Stroke) {
	if len(strokes) == 0 {
		return
	}

	var persistent []*ink.Stroke
	var lasers []*ink.Stroke
	for _, st := range strokes {
		if st == nil {
			continue
		}
		if st.Style.Mode == ink.ToolLaser {
			lasers = append(lasers, st)
		} else {
			persistent = append(persistent, st)
		}
	}

	for _, ls := range lasers {
		c.doc.AddLaser(ls)
	}
	if len(persistent) > 0 {
		c.doc.PushBatch(persistent...)
		c.MarkStaticDirty(BakeZoomCommit)
		c.notifyHistoryChanged()
	} else {
		c.requestRepaint(false, true)
	}
}

func (c *Controller) handleZoomStateChange() {
	c.requestRepaint(false, true)
}

func (c *Controller) handleZoomScaleChange(scale float64) {
	c.mu.Lock()
	cb := c.onZoomScaleChanged
	c.mu.Unlock()
	if cb != nil {
		cb(scale)
	}
	c.requestRepaint(false, true)
}

func (c *Controller) handleZoomDwellChange(d time.Duration) {
	c.mu.Lock()
	cb := c.onZoomDwellChanged
	c.mu.Unlock()
	if cb != nil {
		cb(d)
	}
}

func (c *Controller) handleZoomClosed() {
	c.mu.Lock()
	c.pointerInPad = false
	onZoom := c.onZoomBoxChanged
	c.mu.Unlock()
	c.setZoomBoxOpenSignal(false)
	if onZoom != nil {
		onZoom(false)
	}
	c.requestRepaint(false, true)
}

func (c *Controller) setDrawModeSignal(v bool) {
	c.sigMu.Lock()
	sig := c.drawModeSig
	c.sigMu.Unlock()
	if sig != nil {
		sig.Set(v)
	}
}

func (c *Controller) setModeSignal(m ink.ToolMode) {
	c.sigMu.Lock()
	sig := c.modeSig
	c.sigMu.Unlock()
	if sig != nil {
		sig.Set(m)
	}
}

func (c *Controller) setZoomBoxOpenSignal(v bool) {
	c.sigMu.Lock()
	sig := c.zoomBoxOpenSig
	c.sigMu.Unlock()
	if sig != nil {
		sig.Set(v)
	}
}

func (c *Controller) setPointerInPad(in bool) {
	c.mu.Lock()
	changed := c.pointerInPad != in
	c.pointerInPad = in
	c.mu.Unlock()
	if changed {
		c.requestRepaint(false, true)
	}
}

func (c *Controller) scheduleSnapTimer() {
	c.mu.Lock()
	c.cancelSnapTimerLocked()
	if !c.canSnapLocked() || !c.input.IsDrawing() {
		c.mu.Unlock()
		return
	}
	c.snapTimerGen++
	gen := c.snapTimerGen
	dur := c.snapCfg.DwellDuration
	ctx := c.uiCtx
	customAfter := c.afterFunc
	c.mu.Unlock()

	fire := func() {
		c.mu.Lock()
		if gen != c.snapTimerGen {
			c.mu.Unlock()
			return
		}
		c.snapTimerCancel = nil
		c.mu.Unlock()
		c.EvaluateSnapDwell(time.Now())
	}

	var cancel func()
	if customAfter != nil {
		cancel = customAfter(dur, fire)
	} else if ctx != nil {
		cancel = ctx.After(dur, fire)
	} else {
		return
	}

	c.mu.Lock()
	if gen == c.snapTimerGen {
		c.snapTimerCancel = cancel
	} else if cancel != nil {
		cancel()
	}
	c.mu.Unlock()
}

func (c *Controller) cancelSnapTimerLocked() {
	c.snapTimerGen++
	if c.snapTimerCancel != nil {
		c.snapTimerCancel()
		c.snapTimerCancel = nil
	}
}

func (c *Controller) maybeWarpCursor(res ink.InputResult, onWarp func(canvasX, canvasY float64) bool) {
	if !res.NeedCursorWarp || onWarp == nil {
		return
	}
	if onWarp(res.WarpPos.X, res.WarpPos.Y) {
		c.mu.Lock()
		c.input.OnCursorWarped(res.WarpPos.X, res.WarpPos.Y)
		c.mu.Unlock()
	}
}

func (c *Controller) notifyHistoryChanged() {
	c.mu.Lock()
	onHist := c.onHistoryChanged
	c.mu.Unlock()
	if onHist != nil {
		onHist(c.CanUndo(), c.CanRedo())
	}
}

func (c *Controller) now() time.Time {
	c.mu.Lock()
	fn := c.nowFunc
	c.mu.Unlock()
	if fn != nil {
		return fn()
	}
	return time.Now()
}

func (c *Controller) requestRepaint(staticLayer, activeLayer bool) {
	c.mu.Lock()
	sb := c.staticBox
	ab := c.activeBox
	c.mu.Unlock()

	if staticLayer && sb.Valid() {
		sb.Repaint()
	}
	if activeLayer && ab.Valid() {
		ab.Repaint()
	}
}

// BuildUIPath converts one or more closed outline contours into a MyGo GPU ui.Path.
// Hollow snapped shapes (Rect, Ellipse) have multiple contours and use ui.EvenOdd
// fill rule so interior cutouts render crisply without seam artifacts.
func BuildUIPath(subpaths [][][2]float64) *ui.Path {
	return BuildUIPathWithFillRule(subpaths, len(subpaths) > 1)
}

// BuildUIPathWithFillRule converts one or more closed outline contours into a MyGo
// GPU ui.Path with explicit EvenOdd vs NonZero winding selection.
func BuildUIPathWithFillRule(subpaths [][][2]float64, evenOdd bool) *ui.Path {
	return projectedPath(subpaths, evenOdd, 1)
}

// Project vertices before rasterization. A painter scaling transform also
// scales MyGo's cached coverage mask, making the magnified edges blurry.
func projectedPath(subpaths [][][2]float64, evenOdd bool, scale float64) *ui.Path {
	if len(subpaths) == 0 {
		return nil
	}
	path := &ui.Path{}
	if evenOdd {
		path.FillRule(ui.EvenOdd)
	}
	added := false
	for _, pts := range subpaths {
		if len(pts) < 3 {
			continue
		}
		path.MoveTo(float32(pts[0][0]*scale), float32(pts[0][1]*scale))
		for i := 1; i < len(pts); i++ {
			path.LineTo(float32(pts[i][0]*scale), float32(pts[i][1]*scale))
		}
		path.Close()
		added = true
	}
	if !added {
		return nil
	}
	return path
}

func drawStrokeOnPainter(p *ui.Painter, st *ink.Stroke, alphaMul, scale float64) {
	if st == nil || alphaMul <= 0 {
		return
	}
	if st.Style.Mode == ink.ToolLaser {
		drawLaserSubpaths(p, st.Subpaths(), st.Style, alphaMul, scale)
		return
	}
	if len(st.SubStrokes) > 0 {
		drawStrokeSegmentsOnPainter(p, st.SubStrokes, st.Style.EffectiveColor(), alphaMul, scale)
		return
	}
	subpaths := st.Subpaths()
	if len(subpaths) == 0 {
		return
	}
	path := projectedPath(subpaths, st.UsesEvenOdd(), scale)
	if path == nil {
		return
	}
	col := inkColorToStyle(st.Style.EffectiveColor(), alphaMul)
	p.FillPath(path, col)
}

func drawStrokeSegmentsOnPainter(p *ui.Painter, segs []ink.StrokeSegment, rgba uint32, alphaMul, scale float64) {
	if len(segs) == 0 || alphaMul <= 0 {
		return
	}
	for _, seg := range segs {
		if len(seg.Outline) < 3 || seg.AlphaScale <= 0 {
			continue
		}
		path := projectedPath([][][2]float64{seg.Outline}, false, scale)
		if path == nil {
			continue
		}
		col := inkColorToStyle(rgba, alphaMul*clampFloat(seg.AlphaScale, 0, 1))
		p.FillPath(path, col)
	}
}

func drawLaserOnPainter(p *ui.Painter, st *ink.Stroke, alpha float64) {
	if st == nil || alpha <= 0 {
		return
	}
	drawLaserSubpaths(p, st.Subpaths(), st.Style, alpha, 1)
}

func drawLaserSubpaths(p *ui.Painter, subpaths [][][2]float64, stStyle ink.StrokeStyle, alpha, scale float64) {
	if len(subpaths) == 0 || alpha <= 0 {
		return
	}
	path := projectedPath(subpaths, len(subpaths) > 1, scale)
	if path == nil {
		return
	}
	// Outer soft glow ring + vivid inner laser core.
	glowWidth := float32(math.Max(stStyle.BaseWidth*0.8, 4.0) * scale)
	glowCol := inkColorToStyle(stStyle.Color, alpha*0.30)
	p.StrokePath(path, glowWidth, glowCol)

	coreCol := inkColorToStyle(stStyle.EffectiveColor(), alpha)
	p.FillPath(path, coreCol)
}

// drawNibCrosshair renders the minimalist dot/ring nib indicator at the virtual
// cursor position in Draw Mode (Spec Section 4.1) using pure GPU SDF primitives
// (Painter.Fill / Painter.Border / Painter.Line) with ZERO MaskAtlas usage so the
// nib crosshair can never be dropped by atlas pressure or subpixel cache misses.
func drawNibCrosshair(p *ui.Painter, pos ink.Vec2, mode ink.ToolMode, color uint32, baseWidth, eraserRadius float64, penDown bool) {
	if math.IsNaN(pos.X) || math.IsInf(pos.X, 0) || math.IsNaN(pos.Y) || math.IsInf(pos.Y, 0) {
		return
	}
	cx := float32(pos.X)
	cy := float32(pos.Y)

	circleRect := func(r float32) ui.Rect {
		return ui.Rect{X: cx - r, Y: cy - r, W: 2 * r, H: 2 * r}
	}

	if mode == ink.ToolEraser {
		r := float32(math.Max(eraserRadius, 6.0))
		// Dual-contrast halo so eraser ring stays visible on both light & dark slides.
		outerR := r + 1.3
		p.Border(circleRect(outerR), style.RGBA(0, 0, 0, 0.45), 2.6, outerR)
		innerR := r + 0.7
		p.Border(circleRect(innerR), style.RGBA(255, 255, 255, 0.92), 1.4, innerR)
		// Minimal center cross with dark backing for high contrast on white slides.
		p.Line(cx-3.5, cy, cx+3.5, cy, 2.2, style.RGBA(0, 0, 0, 0.40))
		p.Line(cx, cy-3.5, cx, cy+3.5, 2.2, style.RGBA(0, 0, 0, 0.40))
		p.Line(cx-3.5, cy, cx+3.5, cy, 1.2, style.RGBA(255, 255, 255, 0.95))
		p.Line(cx, cy-3.5, cx, cy+3.5, 1.2, style.RGBA(255, 255, 255, 0.95))
		return
	}

	var radius float32
	switch mode {
	case ink.ToolHighlighter:
		radius = float32(math.Min(math.Max(baseWidth*1.4, 7.0), 24.0))
	case ink.ToolLaser:
		radius = float32(math.Max(baseWidth*0.75, 4.5))
	default:
		radius = float32(math.Max(baseWidth*0.65, 3.5))
	}

	strokeCol := inkColorToStyle(color, 0.95)

	if mode == ink.ToolHighlighter {
		p.Fill(circleRect(radius), inkColorToStyle(color, 0.25), radius)
		ringR := radius + 0.75
		p.Border(circleRect(ringR), strokeCol, 1.5, ringR)
	} else {
		if penDown {
			p.Fill(circleRect(radius), inkColorToStyle(color, 0.28), radius)
		}
		// Subtle contrast halo around outer ring for visibility on any slide background.
		haloR := radius + 1.2
		p.Border(circleRect(haloR), style.RGBA(255, 255, 255, 0.78), 2.4, haloR)
		ringR := radius + 0.7
		p.Border(circleRect(ringR), strokeCol, 1.4, ringR)
	}

	// Crisp center dot marking exact nib contact point (with subtle halo so it stays
	// visible on both dark and light slides).
	dotR := float32(2.0)
	if mode == ink.ToolLaser {
		dotR = 2.6
	}
	p.Fill(circleRect(dotR+0.7), style.RGBA(255, 255, 255, 0.85), dotR+0.7)
	p.Fill(circleRect(dotR), strokeCol, dotR)
}

func inkColorToStyle(rgba uint32, alphaMul float64) style.Color {
	r, g, b, a := ink.UnpackRGBA(rgba)
	alpha := (float64(a) / 255.0) * clampFloat(alphaMul, 0, 1)
	return style.RGBA(r, g, b, float32(alpha))
}

func resolveKey(e ui.KeyEvent) ui.Key {
	if e.Key != ui.KeyUnknown {
		return e.Key
	}
	return e.Physical
}

func hasShortcutModifiers(mods ui.Modifiers) bool {
	return mods&(ui.Ctrl|ui.Alt|ui.Super|ui.Cmd) != 0
}

func mapHoldKeyName(k ui.Key) string {
	switch k {
	case ui.KeySpace:
		return string(ink.HoldKeySpace)
	case ui.KeyZ:
		return string(ink.HoldKeyZ)
	default:
		return ""
	}
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
