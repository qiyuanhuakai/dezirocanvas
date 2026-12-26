package canvas

import (
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/controls"
	"github.com/qiyuanhuakai/dezirocanvas/internal/i18n"
	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
	"github.com/qiyuanhuakai/dezirocanvas/internal/touchpad"
)

const (
	// DefaultZoomScale is the default magnification factor of the Local Zoom Box.
	DefaultZoomScale = 2.5
	// MinZoomScale is the minimum supported magnification factor.
	MinZoomScale = 1.5
	// MaxZoomScale is the maximum supported magnification factor.
	MaxZoomScale = 4.0
	// ZoomScaleStep is the +/- button increment for ZoomBox magnification.
	ZoomScaleStep = 0.5
	// DefaultZoomDwellDuration is the default pen-up dwell before auto-commit (1.5s,
	// giving comfortable time for multi-stroke Chinese/English handwriting).
	DefaultZoomDwellDuration = 1500 * time.Millisecond
	// MinZoomDwellDuration is the minimum non-zero dwell duration before auto-commit.
	MinZoomDwellDuration = 600 * time.Millisecond
	// MaxZoomDwellDuration is the maximum dwell duration before auto-commit.
	MaxZoomDwellDuration = 4000 * time.Millisecond
	// DefaultZoomBoxWidth is the logical DIP width of the enlarged writing pad.
	DefaultZoomBoxWidth = 560.0
	// DefaultZoomBoxHeight is the logical DIP height of the enlarged writing pad.
	DefaultZoomBoxHeight = 180.0
	// DefaultZoomMargin is the safe margin from screen edges when clamping or wrapping the anchor.
	DefaultZoomMargin = 32.0
	// DefaultZoomAdvanceGap is the compact horizontal spacing added after committed strokes when advancing.
	DefaultZoomAdvanceGap = 6.0
	// DefaultZoomMinAdvanceStep is the minimum horizontal advance for very narrow marks (e.g. dots, punctuation).
	DefaultZoomMinAdvanceStep = 8.0
	// DefaultZoomLineSpacing is the clean vertical gap added when wrapping to the next line.
	DefaultZoomLineSpacing = 8.0
)

// ClampZoomScale clamps a ZoomBox magnification factor to [MinZoomScale, MaxZoomScale],
// returning DefaultZoomScale for non-positive or non-finite inputs.
func ClampZoomScale(scale float64) float64 {
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
		return DefaultZoomScale
	}
	return clampFloat(scale, MinZoomScale, MaxZoomScale)
}

// ClampZoomDwellDuration clamps a ZoomBox dwell auto-commit duration.
// 0 disables auto-commit (manual Enter / Commit button only); negative values
// default to DefaultZoomDwellDuration; positive values clamp to
// [MinZoomDwellDuration, MaxZoomDwellDuration].
func ClampZoomDwellDuration(d time.Duration) time.Duration {
	if d == 0 {
		return 0
	}
	if d < 0 {
		return DefaultZoomDwellDuration
	}
	if d < MinZoomDwellDuration {
		return MinZoomDwellDuration
	}
	if d > MaxZoomDwellDuration {
		return MaxZoomDwellDuration
	}
	return d
}

// ZoomBoxConfig configures the adjustable Local Zoom Box.
type ZoomBoxConfig struct {
	Scale             float64
	DwellDuration     time.Duration
	PadWidth          float64
	PadHeight         float64
	Margin            float64
	AdvanceGap        float64
	LineSpacing       float64
	Locale            *ui.Signal[i18n.Locale]
	SurfaceTheme      *ui.Signal[string]
	BeautifyEnabled   *bool                 // nil defaults to true
	PredictionEnabled *bool                 // nil defaults to true
	References        *ink.StrokeReferences // optional local evidence at pen-up
	ContinuousMode    bool
	LigatureMode      bool // opt-in Continuous Chinese Cursive Ligature Mode
	InputConfig       ink.InputConfig
	StyleProvider     func() ink.StrokeStyle
	IsDark            func() bool
	OnCommit          func(strokes []*ink.Stroke)
	OnStateChange     func()
	OnHistoryChange   func()
	OnScaleChange     func(scale float64)
	OnDwellChange     func(d time.Duration)
	OnHoverPad        func(in bool)
	OnClose           func()
	OnCursorWarp      func(canvasX, canvasY float64) bool
	SuppressMouse     func(now time.Time) bool
}

// ZoomBox stores resolved ink in document DIPs relative to its anchor. Only
// the view magnifies geometry. A commit translates exactly what was previewed.
type ZoomBox struct {
	mu sync.Mutex

	open          bool
	scale         float64
	dwellDuration time.Duration
	commitMode    string
	stripReady    bool
	padWidth      float64
	padHeight     float64
	margin        float64
	advanceGap    float64
	lineSpacing   float64

	viewportW  float64
	viewportH  float64
	anchor     ink.Vec2
	anchorInit bool
	lineStartX float64
	lineMaxH   float64
	padRect    ui.Rect

	input             *ink.InputController
	beautifyEnabled   bool
	predictionEnabled bool
	predictionHorizon time.Duration
	references        *ink.StrokeReferences
	continuousMode    bool
	correction        correctionPointer
	ligatureMode      bool
	pendingStrokes    []*ink.Stroke
	edits             []padEdit
	applied           int
	previewPending    bool
	retractPrediction bool
	activeStroke      *ink.Stroke
	activeScale       float64
	activeStyle       ink.StrokeStyle

	dwellPending  bool
	lastPenUpTime time.Time
	commitCount   uint64

	touchpadDrawing           bool
	touchpadPrevMouseFallback bool
	touchpadPrevSniper        bool

	// Mounted MyGo UI state & dwell timer.
	sigMu            sync.Mutex
	uiCtx            *ui.Context
	padBox           ui.Element
	statusTextSig    *ui.Signal[string]
	commitModeSig    *ui.Signal[string]
	scaleSig         *ui.Signal[float64]
	dwellSig         *ui.Signal[time.Duration]
	localeSig        *ui.Signal[i18n.Locale]
	surfaceSig       *ui.Signal[string]
	dwellTimerCancel func()
	dwellTimerGen    uint64
	afterFunc        func(d time.Duration, fn func()) func()
	nowFunc          func() time.Time

	styleProvider   func() ink.StrokeStyle
	isDark          func() bool
	onCommit        func(strokes []*ink.Stroke)
	onStateChange   func()
	onHistoryChange func()
	onScaleChange   func(scale float64)
	onDwellChange   func(d time.Duration)
	onHoverPad      func(in bool)
	onClose         func()
	onCursorWarp    func(canvasX, canvasY float64) bool
	suppressMouse   func(now time.Time) bool
}

// NewZoomBox creates an adjustable Local Zoom Box controller.
func NewZoomBox(cfg ZoomBoxConfig) *ZoomBox {
	scale := ClampZoomScale(cfg.Scale)
	dwell := cfg.DwellDuration
	if dwell <= 0 {
		dwell = DefaultZoomDwellDuration
	} else {
		dwell = ClampZoomDwellDuration(dwell)
	}
	padW := cfg.PadWidth
	if padW <= 0 {
		padW = DefaultZoomBoxWidth
	}
	padH := cfg.PadHeight
	if padH <= 0 {
		padH = DefaultZoomBoxHeight
	}
	margin := cfg.Margin
	if margin <= 0 {
		margin = DefaultZoomMargin
	}
	advanceGap := cfg.AdvanceGap
	if advanceGap <= 0 {
		advanceGap = DefaultZoomAdvanceGap
	}
	lineSpacing := cfg.LineSpacing
	if lineSpacing <= 0 {
		lineSpacing = DefaultZoomLineSpacing
	}

	inputCfg := cfg.InputConfig
	if inputCfg.TriggerKey == "" {
		inputCfg = ink.DefaultInputConfig()
	}
	inputCtrl := ink.NewInputController(inputCfg)
	inputCtrl.SetMode(ink.ToolPen, time.Now())
	inputCtrl.SetViewScale(scale)

	localeSig := cfg.Locale
	if localeSig == nil {
		localeSig = ui.NewSignal(i18n.DefaultLocale)
	}
	surfaceSig := cfg.SurfaceTheme
	if surfaceSig == nil {
		surfaceSig = ui.NewSignal(SurfaceFlatWhiteID)
	}
	beautifyEnabled := true
	if cfg.BeautifyEnabled != nil {
		beautifyEnabled = *cfg.BeautifyEnabled
	}
	predictionEnabled := true
	if cfg.PredictionEnabled != nil {
		predictionEnabled = *cfg.PredictionEnabled
	}

	z := &ZoomBox{
		scale:             scale,
		dwellDuration:     dwell,
		padWidth:          padW,
		padHeight:         padH,
		margin:            margin,
		advanceGap:        advanceGap,
		lineSpacing:       lineSpacing,
		anchor:            ink.Vec2{X: margin, Y: margin * 2},
		lineStartX:        margin,
		input:             inputCtrl,
		beautifyEnabled:   beautifyEnabled,
		predictionEnabled: predictionEnabled,
		predictionHorizon: ink.DefaultPredictionHorizon,
		references:        cfg.References,
		continuousMode:    cfg.ContinuousMode,
		ligatureMode:      cfg.LigatureMode,
		commitMode:        ZoomTimed,
		commitModeSig:     ui.NewSignal(ZoomTimed),
		scaleSig:          ui.NewSignal(scale),
		dwellSig:          ui.NewSignal(dwell),
		localeSig:         localeSig,
		surfaceSig:        surfaceSig,
		styleProvider:     cfg.StyleProvider,
		isDark:            cfg.IsDark,
		onCommit:          cfg.OnCommit,
		onStateChange:     cfg.OnStateChange,
		onHistoryChange:   cfg.OnHistoryChange,
		onScaleChange:     cfg.OnScaleChange,
		onDwellChange:     cfg.OnDwellChange,
		onHoverPad:        cfg.OnHoverPad,
		onClose:           cfg.OnClose,
		onCursorWarp:      cfg.OnCursorWarp,
		suppressMouse:     cfg.SuppressMouse,
	}
	// The practice view constructs controllers inside a reactive component.
	// Initialize signals directly, without writing them during rendering.
	z.statusTextSig = ui.NewSignal(z.formatStatusTextLocked(z.Locale()))
	return z
}

// Scale returns the ZoomBox magnification factor (default 2.5, range 1.5–4.0).
func (z *ZoomBox) Scale() float64 {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.scale
}

// SetScale updates the ZoomBox magnification factor clamped to [MinZoomScale, MaxZoomScale],
// keeping the anchor of a pending batch fixed even at the viewport edge.
func (z *ZoomBox) SetScale(scale float64) {
	clamped := ClampZoomScale(scale)
	z.mu.Lock()
	if math.Abs(z.scale-clamped) <= 1e-6 {
		z.mu.Unlock()
		return
	}
	z.scale = clamped
	z.stripReady = false
	z.input.SetViewScale(clamped)
	if z.anchorInit && len(z.edits) == 0 && !z.input.IsDrawing() {
		z.anchor = z.clampAnchorLocked(z.anchor)
	}
	statusMsg := z.formatStatusTextLocked(z.peekLocale())
	onScale := z.onScaleChange
	onState := z.onStateChange
	z.mu.Unlock()

	z.sigMu.Lock()
	if z.scaleSig != nil {
		z.scaleSig.Set(clamped)
	}
	z.sigMu.Unlock()
	z.setStatusText(statusMsg)

	if onScale != nil {
		onScale(clamped)
	}
	if onState != nil {
		onState()
	}
	z.Repaint()
}

// AdjustScale adjusts the ZoomBox magnification by delta (e.g. +0.5 or -0.5),
// snapping cleanly to 0.1 increments within [MinZoomScale, MaxZoomScale].
func (z *ZoomBox) AdjustScale(delta float64) {
	next := math.Round((z.Scale()+delta)*10.0) / 10.0
	z.SetScale(next)
}

// DwellDuration returns the pen-up dwell delay before auto-committing strokes
// (default 1500ms; 0 means auto-commit disabled / manual Enter only).
func (z *ZoomBox) DwellDuration() time.Duration {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.dwellDuration
}

// SetDwellDuration updates the pen-up dwell auto-commit duration.
// Pass 0 to disable auto-commit (manual Enter / Commit button only); positive
// values are clamped to [MinZoomDwellDuration, MaxZoomDwellDuration].
func (z *ZoomBox) SetDwellDuration(d time.Duration) {
	clamped := ClampZoomDwellDuration(d)
	z.mu.Lock()
	if z.dwellDuration == clamped {
		z.mu.Unlock()
		return
	}
	wasDisabled := z.dwellDuration == 0
	z.dwellDuration = clamped
	if clamped == 0 {
		z.commitMode = ZoomManual
	} else if wasDisabled && z.commitMode == ZoomManual {
		z.commitMode = ZoomTimed
	}
	mode := z.commitMode
	var reschedule bool
	if mode != ZoomTimed {
		z.cancelDwellTimerLocked()
		z.dwellPending = false
	} else if len(z.pendingStrokes) > 0 && !z.input.IsDrawing() {
		z.dwellPending = true
		if z.lastPenUpTime.IsZero() {
			z.lastPenUpTime = z.nowLocked()
		}
		reschedule = true
	}
	statusMsg := z.formatStatusTextLocked(z.peekLocale())
	onDwell := z.onDwellChange
	onState := z.onStateChange
	z.mu.Unlock()

	z.sigMu.Lock()
	if z.dwellSig != nil {
		z.dwellSig.Set(clamped)
		z.commitModeSig.Set(mode)
	}
	z.sigMu.Unlock()
	z.setStatusText(statusMsg)

	if reschedule {
		z.scheduleDwellTimer()
	}
	if onDwell != nil {
		onDwell(clamped)
	}
	if onState != nil {
		onState()
	}
}

// Locale returns the active UI locale for ZoomBox labels and status hints.
func (z *ZoomBox) Locale() i18n.Locale {
	return z.peekLocale()
}

// SetLocale updates the reactive UI locale signal and refreshes status text.
func (z *ZoomBox) SetLocale(loc i18n.Locale) {
	z.sigMu.Lock()
	if z.localeSig != nil {
		z.localeSig.Set(loc)
	}
	z.sigMu.Unlock()

	z.mu.Lock()
	statusMsg := z.formatStatusTextLocked(loc)
	z.mu.Unlock()
	z.setStatusText(statusMsg)
}

// LocaleSignal returns the reactive UI locale signal powering ZoomBox copy.
func (z *ZoomBox) LocaleSignal() *ui.Signal[i18n.Locale] {
	z.sigMu.Lock()
	defer z.sigMu.Unlock()
	return z.localeSig
}

// SurfaceTheme returns the active deziro-ui v0.8.1 surface theme ID.
func (z *ZoomBox) SurfaceTheme() string {
	z.sigMu.Lock()
	sig := z.surfaceSig
	z.sigMu.Unlock()
	if sig == nil {
		return SurfaceFlatWhiteID
	}
	return NormalizeSurfaceID(sig.Peek())
}

// SetSurfaceTheme updates the reactive MIT surface theme ID ("macos" or "liquid-glass").
func (z *ZoomBox) SetSurfaceTheme(id string) {
	norm := NormalizeSurfaceID(id)
	z.sigMu.Lock()
	sig := z.surfaceSig
	z.sigMu.Unlock()
	if sig != nil {
		sig.Set(norm)
	}
	z.Repaint()
}

func (z *ZoomBox) peekLocale() i18n.Locale {
	z.sigMu.Lock()
	sig := z.localeSig
	z.sigMu.Unlock()
	if sig != nil {
		return sig.Peek()
	}
	return i18n.DefaultLocale
}

// PadSize returns the local logical dimensions of the enlarged ZoomBox writing pad.
func (z *ZoomBox) PadSize() (width, height float64) {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.padWidth, z.padHeight
}

// Open reports whether the ZoomBox is currently open.
func (z *ZoomBox) Open() bool {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.open
}

// SetOpen opens or closes the ZoomBox, returning true if the open state changed.
func (z *ZoomBox) SetOpen(open bool) bool {
	z.mu.Lock()
	if z.open == open {
		z.mu.Unlock()
		return false
	}
	z.open = open
	if open && !z.anchorInit {
		z.initDefaultAnchorLocked()
	}
	if !open {
		z.cancelDwellTimerLocked()
		z.input.Cancel()
		z.restoreTouchpadInputConfigLocked()
		z.activeStroke = nil
		z.previewPending, z.retractPrediction = false, false
		z.dwellPending = false
		z.padRect = ui.Rect{}
	}
	schedule := open && z.restartDwellLocked()
	statusMsg := z.formatStatusTextLocked(z.peekLocale())
	z.mu.Unlock()
	z.setStatusText(statusMsg)
	if schedule {
		z.scheduleDwellTimer()
	}
	z.notifyHistory()
	z.Repaint()
	return true
}

// CloseAndClear cancels any uncommitted strokes inside the ZoomBox and closes it (`Esc`).
func (z *ZoomBox) CloseAndClear() {
	z.mu.Lock()
	wasOpen := z.open
	z.cancelDwellTimerLocked()
	z.input.Cancel()
	z.restoreTouchpadInputConfigLocked()
	z.resetBatchLocked()
	z.activeStroke = nil
	z.previewPending, z.retractPrediction = false, false
	z.dwellPending = false
	z.open = false
	z.padRect = ui.Rect{}
	statusMsg := z.formatStatusTextLocked(z.peekLocale())
	onHover := z.onHoverPad
	onState := z.onStateChange
	onClose := z.onClose
	z.mu.Unlock()

	z.setStatusText(statusMsg)
	z.notifyHistory()
	if onHover != nil {
		onHover(false)
	}
	if wasOpen && onClose != nil {
		onClose()
	}
	if onState != nil {
		onState()
	}
	z.Repaint()
}

// ClearPending clears all uncommitted strokes inside the ZoomBox without closing it.
func (z *ZoomBox) ClearPending() {
	z.mu.Lock()
	z.cancelDwellTimerLocked()
	z.input.Cancel()
	z.restoreTouchpadInputConfigLocked()
	z.resetBatchLocked()
	z.activeStroke = nil
	z.previewPending, z.retractPrediction = false, false
	z.dwellPending = false
	statusMsg := z.formatStatusTextLocked(z.peekLocale())
	onState := z.onStateChange
	z.mu.Unlock()

	z.setStatusText(statusMsg)
	z.notifyHistory()
	if onState != nil {
		onState()
	}
	z.Repaint()
}

// SetViewportSize updates the main canvas logical dimensions for anchor clamping and line wrap.
func (z *ZoomBox) SetViewportSize(w, h float64) {
	if w <= 0 || h <= 0 {
		return
	}
	z.mu.Lock()
	if z.viewportW == w && z.viewportH == h && z.anchorInit {
		z.mu.Unlock()
		return
	}
	z.viewportW = w
	z.viewportH = h
	if !z.anchorInit {
		z.initDefaultAnchorLocked()
	} else {
		z.anchor = z.clampAnchorLocked(z.anchor)
	}
	statusMsg := z.formatStatusTextLocked(z.peekLocale())
	z.mu.Unlock()
	z.setStatusText(statusMsg)
}

// Anchor returns the current top-left anchor coordinate on the main canvas.
func (z *ZoomBox) Anchor() ink.Vec2 {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.anchor
}

// AnchorRect returns the main-canvas rectangle covered by the ZoomBox at 1/Scale size.
func (z *ZoomBox) AnchorRect() ink.Rect {
	z.mu.Lock()
	defer z.mu.Unlock()
	w := z.padWidth / z.viewScaleLocked()
	h := z.padHeight / z.viewScaleLocked()
	return ink.Rect{
		MinX: z.anchor.X,
		MinY: z.anchor.Y,
		MaxX: z.anchor.X + w,
		MaxY: z.anchor.Y + h,
	}
}

// SetAnchor manually relocates the ZoomBox target anchor on the main canvas and
// resets the line-start X coordinate for subsequent line wraps.
func (z *ZoomBox) SetAnchor(x, y float64) {
	z.mu.Lock()
	z.anchor = z.clampAnchorLocked(ink.Vec2{X: x, Y: y})
	z.lineStartX = z.anchor.X
	z.lineMaxH = 0
	z.anchorInit = true
	statusMsg := z.formatStatusTextLocked(z.peekLocale())
	onState := z.onStateChange
	z.mu.Unlock()

	z.setStatusText(statusMsg)
	if onState != nil {
		onState()
	}
}

// SetAnchorCenteredY relocates the ZoomBox anchor horizontally at x and vertically
// centered on y (convenient when clicking directly on a line of a PPT slide).
func (z *ZoomBox) SetAnchorCenteredY(x, y float64) {
	z.mu.Lock()
	boxH := z.padHeight / z.scale
	z.anchor = z.clampAnchorLocked(ink.Vec2{X: x, Y: y - boxH*0.5})
	z.lineStartX = z.anchor.X
	z.lineMaxH = 0
	z.anchorInit = true
	statusMsg := z.formatStatusTextLocked(z.peekLocale())
	onState := z.onStateChange
	z.mu.Unlock()

	z.setStatusText(statusMsg)
	if onState != nil {
		onState()
	}
}

// LocalToCanvas maps a point in ZoomBox pad coordinates to main-canvas coordinates.
func (z *ZoomBox) LocalToCanvas(lx, ly float64) ink.Vec2 {
	z.mu.Lock()
	defer z.mu.Unlock()
	return ink.Vec2{
		X: z.anchor.X + lx/z.viewScaleLocked(),
		Y: z.anchor.Y + ly/z.viewScaleLocked(),
	}
}

// CanvasToLocal maps a point in main-canvas coordinates to ZoomBox pad coordinates.
func (z *ZoomBox) CanvasToLocal(cx, cy float64) ink.Vec2 {
	z.mu.Lock()
	defer z.mu.Unlock()
	return ink.Vec2{
		X: (cx - z.anchor.X) * z.viewScaleLocked(),
		Y: (cy - z.anchor.Y) * z.viewScaleLocked(),
	}
}

// ZoomStyle labels a projected style for legacy callers passing view-space
// points directly to ink.BuildStroke. The live pad uses document units.
func (z *ZoomBox) ZoomStyle(base ink.StrokeStyle) ink.StrokeStyle {
	z.mu.Lock()
	s := z.viewScaleLocked()
	z.mu.Unlock()
	return zoomStyleWithScale(base, s)
}

func zoomStyleWithScale(base ink.StrokeStyle, scale float64) ink.StrokeStyle {
	out := base
	if !out.Mode.IsDrawingTool() {
		out.Mode = ink.ToolPen
	}
	out.ViewScale = scale
	out.BaseWidth *= scale
	out.StartTaper *= scale
	out.EndTaper *= scale
	return out
}

// ScaleStrokeToCanvas transforms a local ZoomBox stroke by 1/Scale and translates it
// onto the current main-canvas anchor position.
func (z *ZoomBox) ScaleStrokeToCanvas(st *ink.Stroke) *ink.Stroke {
	if st == nil {
		return nil
	}
	z.mu.Lock()
	scale := st.Style.ViewScale
	if !(scale >= MinZoomScale && scale <= MaxZoomScale) {
		scale = z.viewScaleLocked()
	}
	inv := 1 / scale
	ax, ay := z.anchor.X, z.anchor.Y
	z.mu.Unlock()
	return st.Transform(inv, inv, ax, ay)
}

// SyncToolMode updates the ZoomBox writing tool to mirror the main canvas drawing tool.
func (z *ZoomBox) SyncToolMode(mode ink.ToolMode) {
	z.mu.Lock()
	target := mode
	if !target.IsDrawingTool() {
		target = ink.ToolPen
	}
	now := time.Now()
	res := z.input.SetMode(target, now)
	change := z.applyInputResultLocked(res, z.activeStyle, now)
	z.mu.Unlock()
	z.dispatch(change)
}

// SetSmoothing updates the ZoomBox internal centerline smoothing factor.
func (z *ZoomBox) SetSmoothing(smoothing float64) {
	z.mu.Lock()
	z.input.SetSmoothing(smoothing)
	z.mu.Unlock()
}

// SetHoldToDraw toggles keyboard Hold-to-Draw inside the ZoomBox.
func (z *ZoomBox) SetHoldToDraw(enabled bool) {
	z.mu.Lock()
	z.input.SetHoldToDraw(enabled)
	z.mu.Unlock()
}

// SetHoldKey updates the Hold-to-Draw trigger key inside the ZoomBox.
func (z *ZoomBox) SetHoldKey(key ink.HoldKey) {
	z.mu.Lock()
	z.input.SetTriggerKey(key)
	z.mu.Unlock()
}

// SetSniperSlowdown toggles Hold-to-Draw software low-DPI delta slowdown inside the ZoomBox.
func (z *ZoomBox) SetSniperSlowdown(enabled bool) {
	z.mu.Lock()
	z.input.SetSniperSlowdown(enabled)
	z.mu.Unlock()
}

// SetPrecisionScale updates Hold-to-Draw sniper delta scale inside the ZoomBox.
func (z *ZoomBox) SetPrecisionScale(scale float64) {
	z.mu.Lock()
	z.input.SetPrecisionScale(scale)
	z.mu.Unlock()
}

// SetBeautifyEnabled toggles post-stroke beautification for strokes finished inside the ZoomBox.
func (z *ZoomBox) SetBeautifyEnabled(enabled bool) {
	z.mu.Lock()
	z.beautifyEnabled = enabled
	z.mu.Unlock()
}

// SetPredictionEnabled toggles transient 1-frame live stroke prediction inside the ZoomBox.
func (z *ZoomBox) SetPredictionEnabled(enabled bool) {
	z.mu.Lock()
	z.predictionEnabled = enabled
	if z.input.IsDrawing() {
		z.updateActiveStrokeLocked()
	}
	z.mu.Unlock()
	z.Repaint()
}

func (z *ZoomBox) SetContinuousMode(enabled bool) {
	z.mu.Lock()
	z.continuousMode = enabled
	editing := z.correction.down
	z.correction = correctionPointer{}
	schedule := editing && z.restartDwellLocked()
	z.mu.Unlock()
	if schedule {
		z.scheduleDwellTimer()
	}
	z.Repaint()
}

// ToggleTransferAt adjusts a single pending connection in local pad space.
func (z *ZoomBox) ToggleTransferAt(lx, ly float64) bool {
	return z.editPending(func(strokes []*ink.Stroke) (int, *ink.Stroke) {
		p := ink.Vec2{X: lx / z.scale, Y: ly / z.scale}
		return ink.ToggleTransferAt(strokes, p, math.Max(2, 6/z.scale))
	})
}

func (z *ZoomBox) editPending(edit func([]*ink.Stroke) (int, *ink.Stroke)) bool {
	z.mu.Lock()
	if !z.open || z.input.IsDrawing() {
		z.mu.Unlock()
		return false
	}
	i, st := edit(z.pendingStrokes)
	if st == nil {
		z.mu.Unlock()
		return false
	}
	z.recordEditLocked(i, st)
	schedule, onState := z.restartDwellLocked(), z.onStateChange
	z.mu.Unlock()
	z.notifyHistory()
	if schedule {
		z.scheduleDwellTimer()
	}
	if onState != nil {
		onState()
	}
	z.Repaint()
	return true
}

// LigatureMode reports whether Continuous Chinese Cursive Ligature Mode is enabled inside the ZoomBox.
func (z *ZoomBox) LigatureMode() bool {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.ligatureMode
}

// SetLigatureMode toggles Continuous Chinese Cursive Ligature Mode inside the ZoomBox.
func (z *ZoomBox) SetLigatureMode(enabled bool) {
	z.mu.Lock()
	z.ligatureMode = enabled
	if z.input.IsDrawing() && z.activeStyle.Mode == ink.ToolPen {
		z.activeStyle.LigatureEnabled = enabled && !z.activeStyle.Continuous
		z.updateActiveStrokeLocked()
	}
	z.mu.Unlock()
	z.Repaint()
}

// PendingCount returns the number of uncommitted completed strokes waiting in the ZoomBox.
func (z *ZoomBox) PendingCount() int {
	z.mu.Lock()
	defer z.mu.Unlock()
	return len(z.pendingStrokes)
}

// CommitCount returns how many commit batches have been transferred to the main canvas.
func (z *ZoomBox) CommitCount() uint64 {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.commitCount
}

// IsDrawing reports whether a stroke is currently being drawn inside the ZoomBox.
func (z *ZoomBox) IsDrawing() bool {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.input.IsDrawing()
}

// IsPenDown reports whether key or mouse pen-down is currently active inside the ZoomBox.
func (z *ZoomBox) IsPenDown() bool {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.input.IsPenDown()
}

// DwellPending reports whether a pen-up dwell auto-commit is currently armed.
func (z *ZoomBox) DwellPending() bool {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.dwellPending
}

// HandlePointerAt processes a pointer event in local ZoomBox pad coordinates.
func (z *ZoomBox) HandlePointerAt(kind ui.PointerEventKind, lx, ly float64, button int, now time.Time) {
	z.handlePointer(kind, lx, ly, button, now, true)
}

func (z *ZoomBox) handlePointer(kind ui.PointerEventKind, lx, ly float64, button int, now time.Time, mouse bool) {
	if now.IsZero() {
		now = time.Now()
	}

	z.mu.Lock()
	suppress := z.suppressMouse
	z.mu.Unlock()
	if suppress != nil && suppress(now) {
		return
	}

	// Resolve base style before acquiring z.mu so we never hold z.mu across styleProvider.
	baseStyle := z.resolveBaseStyle()

	z.mu.Lock()
	if !z.open {
		z.mu.Unlock()
		return
	}

	var change zoomChange
	var warpRes ink.InputResult
	wasEditing := z.correction.down
	applyEdit := z.correction.step(kind, lx, ly, button, mouse && !z.input.IsDrawing() && z.continuousMode && baseStyle.Mode == ink.ToolPen)
	if z.correction.down && !wasEditing {
		z.cancelDwellTimerLocked()
		z.dwellPending = false
	}
	if applyEdit {
		a, b, r := z.correction.rangeAt(z.scale)
		i, st := ink.EditTransfer(z.pendingStrokes, a, b, r)
		if st != nil {
			z.recordEditLocked(i, st)
			change.edited = true
		}
	}
	switch kind {
	case ui.PointerMove:
		res := z.input.OnPointerMove(lx, ly, now)
		change = z.applyInputResultLocked(res, baseStyle, now)

	case ui.PointerPress:
		if button == 0 {
			_ = z.input.OnPointerMove(lx, ly, now)
			res := z.input.OnPointerDown(now, mouse)
			change = z.applyInputResultLocked(res, baseStyle, now)
		} else if mouse && z.input.IsPenDown() {
			// The second button can take capture from primary.
			warpRes = z.input.OnMouseUp(now)
			change = z.applyInputResultLocked(warpRes, baseStyle, now)
		}

	case ui.PointerRelease:
		if button == 0 {
			moveRes := z.input.OnPointerMove(lx, ly, now)
			res := z.input.OnMouseUp(now)
			if res.Action == ink.ActionNone && moveRes.Action == ink.ActionStrokeUpdate {
				res = moveRes
			}
			warpRes = res
			change = z.applyInputResultLocked(res, baseStyle, now)
		}

	case ui.PointerCancel:
		res := z.input.OnFocusLost(now)
		change = z.applyInputResultLocked(res, baseStyle, now)
	}
	if wasEditing && !z.correction.down {
		change.schedule = z.restartDwellLocked()
		z.lastPenUpTime = now
	}

	statusMsg := z.formatStatusTextLocked(z.peekLocale())
	onState := z.onStateChange
	onWarp := z.onCursorWarp
	padRect := z.padRect
	padBox := z.padBox
	z.mu.Unlock()

	z.maybeWarpCursor(warpRes, padRect, padBox, onWarp)
	z.setStatusText(statusMsg)
	z.dispatch(change)
	if onState != nil {
		onState()
	}
	z.Repaint()
}

// HandleKeyDownAt handles a Hold-to-Draw key press inside the ZoomBox.
func (z *ZoomBox) HandleKeyDownAt(key string, now time.Time) bool {
	if now.IsZero() {
		now = time.Now()
	}

	baseStyle := z.resolveBaseStyle()

	z.mu.Lock()
	if !z.open {
		z.mu.Unlock()
		return false
	}
	res, handled := z.input.OnKeyDown(key, now)
	if !handled {
		z.mu.Unlock()
		return false
	}
	change := z.applyInputResultLocked(res, baseStyle, now)
	statusMsg := z.formatStatusTextLocked(z.peekLocale())
	onState := z.onStateChange
	z.mu.Unlock()

	z.setStatusText(statusMsg)
	z.dispatch(change)
	if onState != nil {
		onState()
	}
	z.Repaint()
	return true
}

// HandleKeyUpAt handles a Hold-to-Draw key release inside the ZoomBox.
func (z *ZoomBox) HandleKeyUpAt(key string, now time.Time) bool {
	if now.IsZero() {
		now = time.Now()
	}

	baseStyle := z.resolveBaseStyle()

	z.mu.Lock()
	res, handled := z.input.OnKeyUp(key, now)
	if !handled {
		z.mu.Unlock()
		return false
	}
	change := z.applyInputResultLocked(res, baseStyle, now)
	statusMsg := z.formatStatusTextLocked(z.peekLocale())
	onState := z.onStateChange
	onWarp := z.onCursorWarp
	padRect := z.padRect
	padBox := z.padBox
	z.mu.Unlock()

	z.maybeWarpCursor(res, padRect, padBox, onWarp)
	z.setStatusText(statusMsg)
	z.dispatch(change)
	if onState != nil {
		onState()
	}
	z.Repaint()
	return true
}

// HandleFocusLost safely releases latched inputs in the ZoomBox when focus leaves.
func (z *ZoomBox) HandleFocusLost(now time.Time) {
	if now.IsZero() {
		now = time.Now()
	}

	baseStyle := z.resolveBaseStyle()

	z.mu.Lock()
	editing := z.correction.down
	z.correction = correctionPointer{}
	res := z.input.OnFocusLost(now)
	z.restoreTouchpadInputConfigLocked()
	change := z.applyInputResultLocked(res, baseStyle, now)
	if editing {
		change.schedule = z.restartDwellLocked()
	}
	statusMsg := z.formatStatusTextLocked(z.peekLocale())
	z.mu.Unlock()

	z.setStatusText(statusMsg)
	z.dispatch(change)
	z.Repaint()
}

// handleTouchpadAction routes an absolute-coordinate Precision Touchpad sample
// into the ZoomBox writing pad, bypassing Sniper Slowdown while preserving
// document-space pressure, 1-frame prediction, <=1.5px beautification, and
// pen-up dwell auto-commit.
func (z *ZoomBox) handleTouchpadAction(action touchpad.FilterAction, lx, ly float64, now time.Time) {
	if now.IsZero() {
		now = time.Now()
	}
	baseStyle := z.resolveBaseStyle()

	z.mu.Lock()
	if !z.open {
		z.restoreTouchpadInputConfigLocked()
		z.mu.Unlock()
		return
	}

	var change zoomChange
	switch action {
	case touchpad.FilterDown:
		if !z.touchpadDrawing {
			cfg := z.input.Config()
			z.touchpadPrevMouseFallback = cfg.MouseFallbackEnabled
			z.touchpadPrevSniper = cfg.SniperSlowdownEnabled
			z.touchpadDrawing = true
		}
		z.input.SetMouseFallback(true)
		z.input.SetSniperSlowdown(false)
		// Align exact absolute pad position with zero residual hover offset.
		z.input.OnCursorWarped(lx, ly)
		res := z.input.OnPointerDown(now, false)
		change = z.applyInputResultLocked(res, baseStyle, now)

	case touchpad.FilterMove:
		res := z.input.OnPointerMove(lx, ly, now)
		change = z.applyInputResultLocked(res, baseStyle, now)

	case touchpad.FilterUp:
		moveRes := z.input.OnPointerMove(lx, ly, now)
		res := z.input.OnMouseUp(now)
		if res.Action == ink.ActionNone && moveRes.Action == ink.ActionStrokeUpdate {
			res = moveRes
		}
		z.restoreTouchpadInputConfigLocked()
		change = z.applyInputResultLocked(res, baseStyle, now)

	case touchpad.FilterCancel:
		z.input.Cancel()
		z.restoreTouchpadInputConfigLocked()
		z.activeStroke = nil
		z.previewPending, z.retractPrediction = false, false
	}

	statusMsg := z.formatStatusTextLocked(z.peekLocale())
	onState := z.onStateChange
	z.mu.Unlock()

	z.setStatusText(statusMsg)
	z.dispatch(change)
	if onState != nil {
		onState()
	}
	z.Repaint()
}

// cancelTouchpadStroke aborts any active touchpad stroke inside the ZoomBox without committing ink.
func (z *ZoomBox) cancelTouchpadStroke() {
	z.mu.Lock()
	if !z.touchpadDrawing {
		z.mu.Unlock()
		return
	}
	z.input.Cancel()
	z.restoreTouchpadInputConfigLocked()
	z.activeStroke = nil
	z.previewPending, z.retractPrediction = false, false
	statusMsg := z.formatStatusTextLocked(z.peekLocale())
	onState := z.onStateChange
	z.mu.Unlock()

	z.setStatusText(statusMsg)
	if onState != nil {
		onState()
	}
	z.Repaint()
}

func (z *ZoomBox) restoreTouchpadInputConfigLocked() {
	if !z.touchpadDrawing {
		return
	}
	z.input.SetMouseFallback(z.touchpadPrevMouseFallback)
	z.input.SetSniperSlowdown(z.touchpadPrevSniper)
	z.touchpadDrawing = false
}

// CheckDwellCommit commits all pending ZoomBox strokes if auto-commit is enabled
// (DwellDuration > 0), at least DwellDuration has elapsed since the last pen-up,
// and no stroke is currently active.
func (z *ZoomBox) CheckDwellCommit(now time.Time) []*ink.Stroke {
	if now.IsZero() {
		now = time.Now()
	}
	return z.commit(now, true)
}

// Commit explicitly finishes an active stroke, then places the entire batch.
func (z *ZoomBox) Commit(now time.Time) []*ink.Stroke {
	if now.IsZero() {
		now = time.Now()
	}
	return z.commit(now, false)
}

func (z *ZoomBox) commit(now time.Time, timed bool) []*ink.Stroke {
	z.mu.Lock()
	// Validate the timer and detach the pending batch under the same lock.
	if timed && (z.commitMode != ZoomTimed || !z.dwellPending || z.dwellDuration <= 0 ||
		z.correction.down || z.input.IsDrawing() || z.lastPenUpTime.IsZero() || now.Sub(z.lastPenUpTime) < z.dwellDuration) {
		z.mu.Unlock()
		return nil
	}
	z.cancelDwellTimerLocked()
	z.dwellPending = false

	// If a stroke is still active when Enter is pressed, finish it cleanly first.
	var warpRes ink.InputResult
	if z.input.IsDrawing() {
		res := z.input.OnFocusLost(now)
		warpRes = res
		z.finishStrokeLocked(res)
		z.restoreTouchpadInputConfigLocked()
	}

	if len(z.pendingStrokes) == 0 {
		z.resetBatchLocked()
		onWarp := z.onCursorWarp
		padRect := z.padRect
		padBox := z.padBox
		z.mu.Unlock()
		z.notifyHistory()
		z.maybeWarpCursor(warpRes, padRect, padBox, onWarp)
		return nil
	}

	transformed := z.takePendingLocked(now, -1)
	statusMsg := z.formatStatusTextLocked(z.peekLocale())

	onCommit := z.onCommit
	onState := z.onStateChange
	onWarp := z.onCursorWarp
	padRect := z.padRect
	padBox := z.padBox
	z.mu.Unlock()

	z.maybeWarpCursor(warpRes, padRect, padBox, onWarp)
	z.setStatusText(statusMsg)
	if len(transformed) > 0 && onCommit != nil {
		onCommit(transformed)
	}
	z.notifyHistory()
	if onState != nil {
		onState()
	}
	z.Repaint()
	return transformed
}

// PreviewCanvasStrokes returns transformed main-canvas ghost previews of all pending
// and live ZoomBox strokes so the presenter can see real-time placement on the slide.
func (z *ZoomBox) PreviewCanvasStrokes() []*ink.Stroke {
	z.mu.Lock()
	strokes := z.visibleStrokesLocked()
	anchor := z.anchor
	z.mu.Unlock()
	for i, st := range strokes {
		strokes[i] = st.Transform(1, 1, anchor.X, anchor.Y)
	}
	return strokes
}

// The strokes are immutable once built. Share geometry between the pad and
// canvas ghost, copying only the pointer slice while the lock is held.
func (z *ZoomBox) visibleStrokesLocked() []*ink.Stroke {
	if z.input.FlushMouse(z.nowLocked()) || z.previewPending {
		z.updateActiveStrokeLocked()
	} else if z.retractPrediction {
		z.retractPrediction = false
		z.activeStroke = z.input.PreviewStroke(z.activeStyle, false, z.predictionHorizon)
	}
	strokes := append([]*ink.Stroke(nil), z.pendingStrokes...)
	if z.activeStroke != nil {
		strokes = append(strokes, z.activeStroke)
	}
	return strokes
}

func (z *ZoomBox) viewScaleLocked() float64 {
	if z.input.IsDrawing() && z.activeScale > 0 {
		return z.activeScale
	}
	return z.scale
}

// AttachContext associates a MyGo UI context for scheduling the 600ms dwell timer.
func (z *ZoomBox) AttachContext(ctx *ui.Context) {
	z.mu.Lock()
	z.uiCtx = ctx
	z.mu.Unlock()
}

// CancelDwellTimer cancels any pending pen-up dwell auto-commit timer.
func (z *ZoomBox) CancelDwellTimer() {
	z.mu.Lock()
	z.cancelDwellTimerLocked()
	z.dwellPending = false
	z.mu.Unlock()
}

// Repaint requests a repaint of the ZoomBox writing pad if currently mounted.
func (z *ZoomBox) Repaint() {
	z.mu.Lock()
	pad := z.padBox
	z.mu.Unlock()
	if pad.Valid() {
		pad.Repaint()
	}
}

// MountOverlay builds the bottom-docked adjustable Zoom Box inside a deziro-ui themed card container.
func (z *ZoomBox) MountOverlay(ctx *ui.Context) ui.Element {
	z.AttachContext(ctx)

	resolveDark := func() bool {
		if th := ctx.Theme(); th != nil {
			return th.Dark
		}
		if z.isDark != nil {
			return z.isDark()
		}
		return false
	}

	padW, padH := z.PadSize()

	return ui.Column().
		Style(
			style.Position(style.Absolute),
			style.Insets(0),
			style.Justify(style.End),
			style.Align(style.Center),
			style.PaddingBottom(28),
		).
		PassThrough(true).
		Children(func() {
			cardW := float32(padW) + 28
			ui.Box().
				Style(
					style.Width(cardW),
				).
				Children(func() {
					buildFloatingSurfaceCard(ctx, z.surfaceSig, resolveDark, 12, 10).Children(func() {
						// Reactive Card Header: Localized Title + Status Hint + deziro-ui scale & action buttons.
						// Kept separate from the writing pad below so scale/locale/surface updates never unmount the pad.
						ui.Dynamic(func() {
							loc := z.localeSig.Get()
							scale := z.scaleSig.Get()
							surfaceID := SurfaceFlatWhiteID
							if z.surfaceSig != nil {
								surfaceID = z.surfaceSig.Get()
							}
							_ = z.dwellSig.Get()
							_ = z.statusTextSig.Get()
							strings := i18n.For(loc)

							curDark := resolveDark()
							kit := compiledSurfaceKit(surfaceID, curDark)

							z.mu.Lock()
							statusText := z.formatStatusTextLocked(loc)
							z.mu.Unlock()

							ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
								ui.Row().
									Style(
										style.Width(style.Fill),
										style.Align(style.Center),
										style.Justify(style.SpaceBetween),
										style.Gap(8),
									).
									Children(func() {
										ui.Text(strings.ZoomBoxTitle(scale)).Style(
											style.FontSize(13),
											style.FontWeight(600),
											style.TextColor(style.Palette.Text),
										)

										ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
											// Compact magnification controls (- [2.5x] +) using deziro-ui ActionButtonPaint
											// with the exact rounded-square button corner radius matching the Settings icon.
											canDec := scale > MinZoomScale+1e-6
											canInc := scale < MaxZoomScale-1e-6

											decBtn := ui.ButtonBase().
												Key("zoombox-scale-dec").
												Label(strings.ZoomBoxScaleDecTooltip).
												Tooltip(strings.ZoomBoxScaleDecTooltip).
												Disabled(!canDec).
												FocusRing(true).
												Style(
													style.Width(26),
													style.Height(26),
													style.Align(style.Center),
													style.Justify(style.Center),
													style.Cursor(style.CursorPointer),
													kit.ActionButtonPaint(ctx, nil),
												).
												OnClick(func() {
													z.AdjustScale(-ZoomScaleStep)
												})
											decBtn.Children(func() {
												if icon := controls.Glyph("Minus"); icon != nil {
													ui.Icon(icon).Style(style.Width(13), style.Height(13)).PassThrough(true)
												}
											})

											ui.Text(strings.ZoomBoxScaleBadge(scale)).Style(
												style.FontSize(12),
												style.FontWeight(600),
												style.TextColor(style.Palette.Text),
												style.MinWidth(34),
												style.Align(style.Center),
											)

											incBtn := ui.ButtonBase().
												Key("zoombox-scale-inc").
												Label(strings.ZoomBoxScaleIncTooltip).
												Tooltip(strings.ZoomBoxScaleIncTooltip).
												Disabled(!canInc).
												FocusRing(true).
												Style(
													style.Width(26),
													style.Height(26),
													style.Align(style.Center),
													style.Justify(style.Center),
													style.Cursor(style.CursorPointer),
													kit.ActionButtonPaint(ctx, nil),
												).
												OnClick(func() {
													z.AdjustScale(ZoomScaleStep)
												})
											incBtn.Children(func() {
												if icon := controls.Glyph("Plus"); icon != nil {
													ui.Icon(icon).Style(style.Width(13), style.Height(13)).PassThrough(true)
												}
											})

											kit.Button(ctx, controls.ButtonOptions{
												Label:   strings.ZoomBoxCommitLabel,
												Primary: true,
											}).Key("zoombox-commit").OnClick(func() {
												z.Commit(time.Now())
											})

											kit.Button(ctx, controls.ButtonOptions{
												Label: strings.ZoomBoxClearLabel,
											}).Key("zoombox-clear").OnClick(func() {
												z.ClearPending()
											})

											kit.Button(ctx, controls.ButtonOptions{
												Label: strings.ZoomBoxCloseLabel,
											}).Key("zoombox-close").OnClick(func() {
												z.CloseAndClear()
											})
										})
									})

								kit.RadioGroup(ctx, z.commitModeSig, controls.RadioGroupOptions{
									Label: strings.ZoomCommitMode,
									Options: []controls.RadioOption{
										{Value: ZoomTimed, Label: strings.ZoomTimed},
										{Value: ZoomStrip, Label: strings.ZoomStrip},
										{Value: ZoomManual, Label: strings.ZoomManual},
									},
									OnChange: func() { z.SetCommitMode(z.commitModeSig.Peek()) },
								})
								ui.Text(statusText).Style(
									style.FontSize(11),
									style.TextColor(style.Palette.TextMuted),
								)
							})
						})

						// Enlarged Writing Surface inside the deziro-ui card.
						pad := ui.Box().
							Style(
								style.Width(float32(padW)),
								style.Height(float32(padH)),
								style.BorderWidth(1),
								style.BorderColor(style.Palette.Border),
								style.Cursor(style.CursorNone),
								style.Dynamic(func() style.Attr {
									surfaceID := SurfaceFlatWhiteID
									if z.surfaceSig != nil {
										surfaceID = z.surfaceSig.Get()
									}
									spec := resolveCanvasSurface(surfaceID, resolveDark())
									bg := style.RGBA(255, 255, 255, 0.78)
									if th := ctx.Theme(); th != nil && th.Background.IsSet() {
										bg = th.Background.Alpha(0.75)
									}
									return style.Of(
										style.Radius(spec.buttonRadius),
										style.Background(bg),
									)
								}),
							).
							Draw(z.drawPad).
							OnHover(func(in bool) {
								z.mu.Lock()
								onHover := z.onHoverPad
								if !in {
									z.correction.hover = z.correction.down
								}
								z.mu.Unlock()
								if onHover != nil {
									onHover(in)
								}
							}).
							OnPointerMove(func(x, y float32) {
								z.HandlePointerAt(ui.PointerMove, float64(x), float64(y), 0, z.now())
							}).
							OnPointer(func(e ui.PointerEvent) {
								if e.Kind == ui.PointerPress && e.Button == 0 && e.Mods == ui.Shift && !z.IsDrawing() {
									z.ToggleTransferAt(float64(e.X), float64(e.Y))
									return
								}
								z.handlePointer(e.Kind, float64(e.X), float64(e.Y), e.Button, z.now(), e.Pointer == ui.PointerMouse)
							})

						z.mu.Lock()
						z.padBox = pad
						z.mu.Unlock()
					})
				})
		})
}

func (z *ZoomBox) drawPad(p *ui.Painter, r ui.Rect) {
	if r.W <= 0 || r.H <= 0 {
		return
	}

	// Draw subtle handwriting guidelines (baseline + midline + quarter guides)
	// so presenters can write neat Chinese/English characters effortlessly.
	guideCol := style.RGBA(128, 136, 152, 0.22)
	if th := p.Theme(); th != nil && th.Border.IsSet() {
		guideCol = th.Border.Alpha(0.45)
	}
	midY := r.Y + r.H*0.5
	baseY := r.Y + r.H*0.78
	p.Line(r.X+12, midY, r.X+r.W-12, midY, 1, guideCol.Alpha(0.22))
	p.Line(r.X+12, baseY, r.X+r.W-12, baseY, 1, guideCol.Alpha(0.35))
	for frac := float32(0.25); frac < 1.0; frac += 0.25 {
		gx := r.X + r.W*frac
		p.Line(gx, r.Y+10, gx, r.Y+r.H-10, 1, guideCol.Alpha(0.16))
	}

	// Resolve base style outside z.mu to guarantee zero lock inversion with Controller.mu.
	baseStyle := z.resolveBaseStyle()

	z.mu.Lock()
	z.padRect = r
	pollMouse := z.input.UsingRelativeMouse()
	strokes := z.visibleStrokesLocked()
	// The ghost and pad have now both had a chance to show this frame.
	// Retract a predicted tip if there is no new input on the next one.
	if z.activeStroke != nil && len(z.activeStroke.Points) > z.input.SampleCount() {
		z.retractPrediction = true
		pollMouse = true
	}
	isPenDown := z.input.IsPenDown()
	nib, hasCursor := z.input.NibPosition()
	scale := z.viewScaleLocked()
	correction := z.correction
	var edit *ink.TransferEdit
	if correction.hover && !isPenDown {
		a, b, radius := correction.rangeAt(scale)
		edit = ink.FindTransfer(z.pendingStrokes, a, b, radius)
	}
	strip, ready := z.commitMode == ZoomStrip, z.stripReady
	z.mu.Unlock()

	if pollMouse {
		p.RepaintNext()
	}
	p.Clip(r, 8, func() {
		if strip {
			x := r.X + stripRight*r.W
			band := ui.Rect{X: x, Y: r.Y, W: r.W * (1 - stripRight), H: r.H}
			if ready {
				x = r.X + stripLeft*r.W
				band.X, band.W = r.X, stripLeft*r.W
			}
			accent := style.RGB(0x25, 0x63, 0xeb)
			if th := p.Theme(); th != nil && th.Accent.IsSet() {
				accent = th.Accent
			}
			p.Fill(band, accent.Alpha(0.08), 0)
			p.Line(x, r.Y+6, x, r.Y+r.H-6, 1.5, accent.Alpha(0.55))
		}
		p.Transform(ui.Translation(r.X, r.Y), func() {
			for _, st := range strokes {
				drawStrokeOnPainter(p, st, 1, scale)
			}

			if correction.hover && !isPenDown {
				drawCorrection(p, edit, correction, scale)
			}
			// Render zoomed nib crosshair matching the magnified brush tip.
			if hasCursor {
				drawNibCrosshair(p, nib, baseStyle.Mode, baseStyle.Color, baseStyle.BaseWidth*scale, DefaultEraserRadius, isPenDown)
			}
		})
	})
}

func (z *ZoomBox) applyInputResultLocked(res ink.InputResult, baseStyle ink.StrokeStyle, now time.Time) (change zoomChange) {
	switch res.Action {
	case ink.ActionStrokeStart:
		z.cancelDwellTimerLocked()
		z.dwellPending = false
		if z.commitMode == ZoomStrip && z.stripReady && !res.Point.T.IsZero() &&
			res.Point.X >= 0 && res.Point.X*z.scale <= stripLeft*z.padWidth {
			change.batch = z.takePendingLocked(now, res.Point.X)
		}
		z.activeStyle = baseStyle
		z.activeScale = z.scale
		z.activeStyle.Smoothing = z.input.Config().Smoothing
		if z.activeStyle.Mode == ink.ToolPen {
			z.activeStyle.Continuous = z.continuousMode
			z.activeStyle.LigatureEnabled = z.ligatureMode && !z.activeStyle.Continuous
		}
		z.previewPending = true
	case ink.ActionStrokeUpdate:
		z.previewPending = true
	case ink.ActionStrokeEnd:
		if z.finishStrokeLocked(res) {
			z.lastPenUpTime = now
			z.dwellPending = z.commitMode == ZoomTimed && z.dwellDuration > 0
			change.schedule = z.dwellPending
			change.edited = true
		}
	}
	return change
}

func (z *ZoomBox) finishStrokeLocked(res ink.InputResult) bool {
	z.activeStroke = nil
	z.previewPending, z.retractPrediction = false, false
	st := ink.FinishStroke(res, z.activeStyle, nil, z.beautifyEnabled)
	z.references.RefineTransfers(st)
	if st == nil {
		return false
	}
	z.recordEditLocked(len(z.pendingStrokes), st)
	if z.commitMode == ZoomStrip && st.Bounds.MaxX*z.activeScale >= stripRight*z.padWidth {
		z.stripReady = true
	}
	return true
}

func (z *ZoomBox) updateActiveStrokeLocked() {
	z.previewPending, z.retractPrediction = false, false
	z.activeStroke = z.input.PreviewStroke(z.activeStyle, z.predictionEnabled, z.predictionHorizon)
}

func (z *ZoomBox) maybeWarpCursor(res ink.InputResult, padRect ui.Rect, padBox ui.Element, onWarp func(canvasX, canvasY float64) bool) {
	if !res.NeedCursorWarp || onWarp == nil {
		return
	}
	if padRect.W <= 0 || padRect.H <= 0 {
		if padBox.Valid() {
			padRect = padBox.Bounds()
		}
	}
	if padRect.W <= 0 || padRect.H <= 0 {
		return
	}
	winX := float64(padRect.X) + res.WarpPos.X
	winY := float64(padRect.Y) + res.WarpPos.Y
	if onWarp(winX, winY) {
		z.mu.Lock()
		z.input.OnCursorWarped(res.WarpPos.X, res.WarpPos.Y)
		z.mu.Unlock()
	}
}

func (z *ZoomBox) resolveBaseStyle() ink.StrokeStyle {
	z.mu.Lock()
	provider := z.styleProvider
	z.mu.Unlock()
	if provider != nil {
		st := provider()
		if !st.Mode.IsDrawingTool() {
			st.Mode = ink.ToolPen
		}
		return st
	}
	return ink.DefaultPenStyle()
}

func (z *ZoomBox) initDefaultAnchorLocked() {
	boxW := z.padWidth / z.scale
	boxH := z.padHeight / z.scale
	if z.viewportW > 0 && z.viewportH > 0 {
		x := math.Max(z.margin, (z.viewportW-boxW)*0.25)
		y := math.Max(z.margin, (z.viewportH-boxH)*0.28)
		z.anchor = z.clampAnchorLocked(ink.Vec2{X: x, Y: y})
	} else {
		z.anchor = ink.Vec2{X: z.margin, Y: z.margin * 2}
	}
	z.lineStartX = z.anchor.X
	z.lineMaxH = 0
	z.anchorInit = true
}

func (z *ZoomBox) clampAnchorLocked(pt ink.Vec2) ink.Vec2 {
	if pt.X < 0 {
		pt.X = 0
	}
	if pt.Y < 0 {
		pt.Y = 0
	}
	boxW := z.padWidth / z.scale
	boxH := z.padHeight / z.scale
	if z.viewportW > 0 {
		maxX := math.Max(z.margin, z.viewportW-boxW-z.margin)
		pt.X = clampFloat(pt.X, z.margin, maxX)
	}
	if z.viewportH > 0 {
		maxY := math.Max(z.margin, z.viewportH-boxH-z.margin)
		pt.Y = clampFloat(pt.Y, z.margin, maxY)
	}
	return pt
}

// advanceAnchorLocked moves the target anchor rightward after committing a batch of
// ZoomBox strokes, wrapping cleanly to the next line when approaching the right edge.
func (z *ZoomBox) advanceAnchorLocked(committedBounds ink.Rect, nextStartX float64) {
	boxW := z.padWidth / z.scale
	boxH := z.padHeight / z.scale

	// Advance tightly by the actual committed ink width rather than
	// (committedBounds.MaxX - anchor.X): including empty left-side pad margin
	// causes a double-gap jump whenever consecutive characters are written in
	// the same comfortable region (e.g. center) of the ZoomBox pad.
	minStep := math.Min(DefaultZoomMinAdvanceStep, boxW*0.15)
	step := minStep
	if !committedBounds.IsEmpty() {
		step = committedBounds.Width()
		if nextStartX >= 0 {
			step = committedBounds.MaxX - z.anchor.X - nextStartX
		}
		if step < minStep {
			step = minStep
		}
		if step > boxW {
			step = boxW
		}
		if h := committedBounds.Height(); h > z.lineMaxH {
			z.lineMaxH = h
		}
	}

	nextX := z.anchor.X + step + z.advanceGap
	if z.viewportW > 0 && nextX+boxW > z.viewportW-z.margin {
		// Wrap to next line aligned with lineStartX using actual line ink height
		// (floored at 65% of boxH so short/flat strokes never collide with the next line).
		maxX := math.Max(z.margin, z.viewportW-boxW-z.margin)
		z.anchor.X = clampFloat(z.lineStartX, z.margin, maxX)
		minLineStep := boxH * 0.65
		lineStep := z.lineMaxH
		if lineStep < minLineStep {
			lineStep = minLineStep
		}
		if lineStep > boxH {
			lineStep = boxH
		}
		nextY := z.anchor.Y + lineStep + z.lineSpacing
		if z.viewportH > 0 && nextY+boxH > z.viewportH-z.margin {
			nextY = z.margin
		}
		z.anchor.Y = nextY
		z.lineMaxH = 0
		return
	}

	z.anchor.X = nextX
}

func (z *ZoomBox) scheduleDwellTimer() {
	z.mu.Lock()
	z.cancelDwellTimerLocked()
	if z.commitMode != ZoomTimed || z.dwellDuration <= 0 || !z.dwellPending || len(z.pendingStrokes) == 0 {
		z.mu.Unlock()
		return
	}
	z.dwellTimerGen++
	gen := z.dwellTimerGen
	dur := z.dwellDuration
	ctx := z.uiCtx
	customAfter := z.afterFunc
	z.mu.Unlock()

	fire := func() {
		z.mu.Lock()
		if gen != z.dwellTimerGen {
			z.mu.Unlock()
			return
		}
		z.dwellTimerCancel = nil
		z.mu.Unlock()
		z.CheckDwellCommit(time.Now())
	}

	var cancel func()
	if customAfter != nil {
		cancel = customAfter(dur, fire)
	} else if ctx != nil {
		cancel = ctx.After(dur, fire)
	} else {
		return
	}

	z.mu.Lock()
	if gen == z.dwellTimerGen {
		z.dwellTimerCancel = cancel
	} else if cancel != nil {
		cancel()
	}
	z.mu.Unlock()
}

func (z *ZoomBox) cancelDwellTimerLocked() {
	z.dwellTimerGen++
	if z.dwellTimerCancel != nil {
		z.dwellTimerCancel()
		z.dwellTimerCancel = nil
	}
}

func (z *ZoomBox) nowLocked() time.Time {
	if z.nowFunc != nil {
		return z.nowFunc()
	}
	return time.Now()
}

func (z *ZoomBox) now() time.Time {
	z.mu.Lock()
	fn := z.nowFunc
	z.mu.Unlock()
	if fn != nil {
		return fn()
	}
	return time.Now()
}

func (z *ZoomBox) setStatusText(msg string) {
	z.sigMu.Lock()
	if z.statusTextSig != nil {
		z.statusTextSig.Set(msg)
	}
	z.sigMu.Unlock()
}

func (z *ZoomBox) formatStatusTextLocked(loc i18n.Locale) string {
	s := i18n.For(loc)
	ax := int(math.Round(z.anchor.X))
	ay := int(math.Round(z.anchor.Y))
	if z.commitMode == ZoomStrip {
		if z.stripReady {
			return s.ZoomStripReady
		}
		return s.ZoomStripHint
	}
	if z.commitMode == ZoomManual || z.dwellDuration <= 0 {
		if len(z.pendingStrokes) > 0 {
			return fmt.Sprintf("%d · (%d, %d) · %s", len(z.pendingStrokes), ax, ay, s.ZoomBoxCommitLabel)
		}
		return fmt.Sprintf("(%d, %d) · %s", ax, ay, s.ZoomBoxCommitLabel)
	}
	sec := z.dwellDuration.Seconds()
	if len(z.pendingStrokes) > 0 {
		return s.ZoomBoxStatusPending(len(z.pendingStrokes), ax, ay, sec)
	}
	return s.ZoomBoxStatusIdle(ax, ay, sec)
}
