package ui

import (
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/style"
	mygoui "github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/controls"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/patterns"
	"github.com/qiyuanhuakai/dezirocanvas/internal/handwrite"
	"github.com/qiyuanhuakai/dezirocanvas/internal/i18n"
	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
)

// DockEdge indicates which screen edge the floating toolbar is currently
// docked against.
type DockEdge string

const (
	DockTop    DockEdge = "top"
	DockBottom DockEdge = "bottom"
	DockLeft   DockEdge = "left"
	DockRight  DockEdge = "right"
)

const (
	// DefaultDockMargin is the logical-pixel inset kept between the docked
	// floating toolbar and the screen edge.
	DefaultDockMargin float32 = 16

	// ToolbarButtonSize is the unified logical size for every toolbar icon
	// button (matching the deziro-ui Settings action button).
	ToolbarButtonSize float32 = 30

	// ToolbarOpacityActive is full opacity when hovered or a popover is open.
	ToolbarOpacityActive float32 = 1.0
	// ToolbarOpacityIdle is the crisp translucent floating resting opacity.
	ToolbarOpacityIdle float32 = 0.94
	// ToolbarOpacityDimmed is the faded opacity while actively drawing ink so
	// the toolbar never distracts from PPT content.
	ToolbarOpacityDimmed float32 = 0.28
)

// ToolModeItem describes one entry in the toolbar mode switcher group.
type ToolModeItem struct {
	Mode     ink.ToolMode
	ID       string
	Label    string
	Tooltip  string
	IconName string
}

// ToolModes returns the ordered list of modes with English labels.
func ToolModes() []ToolModeItem {
	return ToolModesFor(i18n.LocaleEn)
}

// ToolModesFor returns the ordered list of modes localized for loc.
func ToolModesFor(loc i18n.Locale) []ToolModeItem {
	str := i18n.For(loc)
	return []ToolModeItem{
		{Mode: ink.ToolPassThrough, ID: "pass-through", Label: str.ModePassThroughLabel, Tooltip: str.ModePassThroughTooltip, IconName: "pointer"},
		{Mode: ink.ToolPen, ID: "pen", Label: str.ModePenLabel, Tooltip: str.ModePenTooltip, IconName: "pen"},
		{Mode: ink.ToolHighlighter, ID: "highlighter", Label: str.ModeHighlighterLabel, Tooltip: str.ModeHighlighterTooltip, IconName: "highlighter"},
		{Mode: ink.ToolLaser, ID: "laser", Label: str.ModeLaserLabel, Tooltip: str.ModeLaserTooltip, IconName: "laser"},
		{Mode: ink.ToolEraser, ID: "eraser", Label: str.ModeEraserLabel, Tooltip: str.ModeEraserTooltip, IconName: "eraser"},
		{Mode: ink.ToolText, ID: "text", Label: str.ModeHandwriteTextLabel, Tooltip: str.ModeHandwriteTextTooltip, IconName: "text"},
	}
}

func localizedModeLabel(loc i18n.Locale, mode ink.ToolMode) string {
	str := i18n.For(loc)
	switch mode {
	case ink.ToolPassThrough:
		return str.ModePassThroughLabel
	case ink.ToolPen:
		return str.ModePenLabel
	case ink.ToolHighlighter:
		return str.ModeHighlighterLabel
	case ink.ToolLaser:
		return str.ModeLaserLabel
	case ink.ToolEraser:
		return str.ModeEraserLabel
	case ink.ToolText:
		return str.ModeHandwriteTextLabel
	default:
		return mode.String()
	}
}

// ToolbarState holds all reactive MyGo signals shared between the floating
// toolbar, settings popover, color/RGB picker, canvas controller, and main window.
type ToolbarState struct {
	Locale                *mygoui.Signal[i18n.Locale]
	Surface               *mygoui.Signal[SurfaceTheme]
	Mode                  *mygoui.Signal[ink.ToolMode]
	LastDrawMode          *mygoui.Signal[ink.ToolMode]
	Color                 *mygoui.Signal[uint32]
	ColorR                *mygoui.Signal[float64]
	ColorG                *mygoui.Signal[float64]
	ColorB                *mygoui.Signal[float64]
	StrokeWidth           *mygoui.Signal[float64]
	Thinning              *mygoui.Signal[float64]
	Smoothing             *mygoui.Signal[float64]
	SniperSlowdown        *mygoui.Signal[bool]
	PrecisionScale        *mygoui.Signal[float64]
	BeautifyEnabled       *mygoui.Signal[bool]
	PredictionEnabled     *mygoui.Signal[bool]
	RawMouseAvailable     *mygoui.Signal[bool]
	RawMouseEnabled       *mygoui.Signal[bool]
	MouseGain             *mygoui.Signal[float64]
	SpringEnabled         *mygoui.Signal[bool]
	ContinuousMode        *mygoui.Signal[bool]
	ManualTransfers       *mygoui.Signal[bool]
	CanRestore            *mygoui.Signal[bool]
	WritingDemo           *mygoui.Signal[bool]
	LigatureMode          *mygoui.Signal[bool]
	ZoomScale             *mygoui.Signal[float64]
	ZoomDwellMs           *mygoui.Signal[float64]
	HoldToDraw            *mygoui.Signal[bool]
	HoldKey               *mygoui.Signal[ink.HoldKey]
	ShapeSnapping         *mygoui.Signal[bool]
	AutoDimWhileDrawing   *mygoui.Signal[bool]
	HandwriteFontSize     *mygoui.Signal[float64]
	TextStyle             *mygoui.Signal[string]
	TouchpadEnabled       *mygoui.Signal[bool]
	TouchpadAvailable     *mygoui.Signal[bool]
	TouchpadTarget        *mygoui.Signal[string]
	TouchpadSuppressMouse *mygoui.Signal[bool]

	IsDrawing      *mygoui.Signal[bool]
	Hovered        *mygoui.Signal[bool]
	WhiteboardMode *mygoui.Signal[bool]
	ZoomBoxOpen    *mygoui.Signal[bool]
	SettingsOpen   *mygoui.Signal[bool]
	PaletteOpen    *mygoui.Signal[bool]
	CanUndo        *mygoui.Signal[bool]
	CanRedo        *mygoui.Signal[bool]

	ToolbarOffset *mygoui.Signal[mygoui.Point]
	DockedEdge    *mygoui.Signal[DockEdge]
}

// NewToolbarState constructs a ToolbarState initialized with DeziroCanvas
// presentation defaults: starts in Draw Mode (ToolPen) so first-time users can
// immediately click the toolbar and draw, Simplified Chinese default locale,
// tuned brush defaults (3.5px width, 0.25 thinning, 0.5 smoothing), ZoomBox
// 2.5x / 1500ms dwell, and Hold-to-Draw enabled on Space.
func NewToolbarState() *ToolbarState {
	defColor := DefaultInkColor()
	r, g, b, _ := UnpackRGBA(defColor)
	return &ToolbarState{
		Locale:                mygoui.NewSignal(i18n.DefaultLocale),
		Surface:               mygoui.NewSignal(DefaultSurfaceTheme),
		Mode:                  mygoui.NewSignal(ink.ToolPen),
		LastDrawMode:          mygoui.NewSignal(ink.ToolPen),
		Color:                 mygoui.NewSignal(defColor),
		ColorR:                mygoui.NewSignal(float64(r)),
		ColorG:                mygoui.NewSignal(float64(g)),
		ColorB:                mygoui.NewSignal(float64(b)),
		StrokeWidth:           mygoui.NewSignal(DefaultStrokeWidth),
		Thinning:              mygoui.NewSignal(DefaultThinning),
		Smoothing:             mygoui.NewSignal(DefaultSmoothing),
		SniperSlowdown:        mygoui.NewSignal(true),
		PrecisionScale:        mygoui.NewSignal(DefaultPrecisionScale),
		BeautifyEnabled:       mygoui.NewSignal(true),
		PredictionEnabled:     mygoui.NewSignal(true),
		RawMouseAvailable:     mygoui.NewSignal(false),
		RawMouseEnabled:       mygoui.NewSignal(false),
		MouseGain:             mygoui.NewSignal(ink.DefaultMouseGain),
		SpringEnabled:         mygoui.NewSignal(false),
		ContinuousMode:        mygoui.NewSignal(false),
		ManualTransfers:       mygoui.NewSignal(false),
		CanRestore:            mygoui.NewSignal(false),
		WritingDemo:           mygoui.NewSignal(false),
		LigatureMode:          mygoui.NewSignal(false),
		ZoomScale:             mygoui.NewSignal(DefaultZoomScale),
		ZoomDwellMs:           mygoui.NewSignal(DefaultZoomDwellMs),
		HoldToDraw:            mygoui.NewSignal(true),
		HoldKey:               mygoui.NewSignal(ink.HoldKeySpace),
		ShapeSnapping:         mygoui.NewSignal(false),
		AutoDimWhileDrawing:   mygoui.NewSignal(true),
		HandwriteFontSize:     mygoui.NewSignal(DefaultHandwriteFontSize),
		TextStyle:             mygoui.NewSignal(string(handwrite.StyleHandwriting)),
		TouchpadEnabled:       mygoui.NewSignal(false),
		TouchpadAvailable:     mygoui.NewSignal(false),
		TouchpadTarget:        mygoui.NewSignal(TouchpadTargetZoomBox),
		TouchpadSuppressMouse: mygoui.NewSignal(true),
		IsDrawing:             mygoui.NewSignal(false),
		Hovered:               mygoui.NewSignal(false),
		WhiteboardMode:        mygoui.NewSignal(false),
		ZoomBoxOpen:           mygoui.NewSignal(false),
		SettingsOpen:          mygoui.NewSignal(false),
		PaletteOpen:           mygoui.NewSignal(false),
		CanUndo:               mygoui.NewSignal(false),
		CanRedo:               mygoui.NewSignal(false),
		ToolbarOffset:         mygoui.NewSignal(mygoui.Point{}),
		DockedEdge:            mygoui.NewSignal(DockTop),
	}
}

// SetLocale updates the active UI language across Toolbar, Settings, and ZoomBox.
func (s *ToolbarState) SetLocale(loc i18n.Locale) {
	s.Locale.Set(i18n.ParseLocale(string(loc)))
}

// SetSurface updates the active deziro-ui v0.8.1 surface theme
// (SurfaceFlatWhite / 平白 or SurfaceLiquidGlass / 液态玻璃).
func (s *ToolbarState) SetSurface(surface SurfaceTheme) {
	s.Surface.Set(NormalizeSurfaceTheme(string(surface)))
}

// SetMode updates the active tool mode and remembers the last non-passthrough
// mode so global shortcut toggling restores the presenter's active tool.
func (s *ToolbarState) SetMode(mode ink.ToolMode) {
	if mode != ink.ToolPen {
		s.WritingDemo.Set(false)
	}
	if mode != ink.ToolPassThrough {
		s.LastDrawMode.Set(mode)
	}
	s.Mode.Set(mode)
}

// TogglePassThrough toggles between ToolPassThrough and the last active
// drawing/eraser mode, returning the new active ToolMode.
func (s *ToolbarState) TogglePassThrough() ink.ToolMode {
	if s.Mode.Peek() == ink.ToolPassThrough {
		next := s.LastDrawMode.Peek()
		if next == ink.ToolPassThrough {
			next = ink.ToolPen
		}
		s.Mode.Set(next)
		return next
	}
	s.Mode.Set(ink.ToolPassThrough)
	return ink.ToolPassThrough
}

// SetColor updates the active ink color (packed 0xRRGGBBAA) and synchronizes
// the RGB custom color slider signals.
func (s *ToolbarState) SetColor(rgba uint32) {
	r, g, b, _ := UnpackRGBA(rgba)
	s.Color.Set(rgba)
	s.ColorR.Set(float64(r))
	s.ColorG.Set(float64(g))
	s.ColorB.Set(float64(b))
}

// SetRGB updates the active opaque ink color from 8-bit R, G, B channels and
// returns the packed 0xRRGGBBAA value.
func (s *ToolbarState) SetRGB(r, g, b uint8) uint32 {
	rgba := PackRGBA(r, g, b, 255)
	s.SetColor(rgba)
	return rgba
}

func clampChannelByte(v float64) uint8 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}

// SetStrokeWidth updates the stroke width clamped to [MinStrokeWidth, MaxStrokeWidth].
func (s *ToolbarState) SetStrokeWidth(width float64) {
	s.StrokeWidth.Set(ClampStrokeWidth(width))
}

// SetThinning updates pressure thinning clamped to [MinThinning, MaxThinning].
func (s *ToolbarState) SetThinning(thinning float64) {
	s.Thinning.Set(ClampThinning(thinning))
}

// SetSmoothing updates the smoothing strength clamped to [MinSmoothing, MaxSmoothing].
func (s *ToolbarState) SetSmoothing(smoothing float64) {
	s.Smoothing.Set(ClampSmoothing(smoothing))
}

// SpringConfig returns the ink.SpringConfig derived from the current
// Smoothing signal value.
func (s *ToolbarState) SpringConfig() ink.SpringConfig {
	return SmoothingToSpring(s.Smoothing.Peek())
}

// OneEuroConfig returns the legacy ink.OneEuroConfig derived from the current
// Smoothing signal value (kept for backwards compatibility).
func (s *ToolbarState) OneEuroConfig() ink.OneEuroConfig {
	return SmoothingToOneEuro(s.Smoothing.Peek())
}

// SetSniperSlowdown toggles Hold-to-Draw precision delta slowdown ("sniper button").
func (s *ToolbarState) SetSniperSlowdown(enabled bool) {
	s.SniperSlowdown.Set(enabled)
}

// SetPrecisionScale updates the Hold-to-Draw slowdown ratio clamped to
// [MinPrecisionScale, MaxPrecisionScale].
func (s *ToolbarState) SetPrecisionScale(scale float64) {
	s.PrecisionScale.Set(ClampPrecisionScale(scale))
}

// SetBeautifyEnabled toggles post-stroke Douglas-Peucker + Catmull-Rom beautification.
func (s *ToolbarState) SetBeautifyEnabled(enabled bool) {
	s.BeautifyEnabled.Set(enabled)
}

// SetPredictionEnabled toggles transient 1-frame active-layer stroke prediction.
func (s *ToolbarState) SetPredictionEnabled(enabled bool) {
	s.PredictionEnabled.Set(enabled)
}

// SetLigatureMode toggles Continuous Chinese Cursive Ligature Mode ("连写模式").
func (s *ToolbarState) SetLigatureMode(enabled bool) {
	s.LigatureMode.Set(enabled)
}

// SetZoomScale updates the Zoom Box magnification clamped to [MinZoomScale, MaxZoomScale].
func (s *ToolbarState) SetZoomScale(scale float64) {
	s.ZoomScale.Set(ClampZoomScale(scale))
}

// SetZoomDwellMs updates the Zoom Box auto-commit dwell delay clamped to [MinZoomDwellMs, MaxZoomDwellMs].
func (s *ToolbarState) SetZoomDwellMs(ms float64) {
	s.ZoomDwellMs.Set(ClampZoomDwellMs(ms))
}

// ZoomDwellDuration returns the current Zoom Box dwell delay as time.Duration.
func (s *ToolbarState) ZoomDwellDuration() time.Duration {
	return time.Duration(math.Round(ClampZoomDwellMs(s.ZoomDwellMs.Peek()))) * time.Millisecond
}

// SetHoldToDraw toggles keyboard Hold-to-Draw pen-down mode.
func (s *ToolbarState) SetHoldToDraw(enabled bool) {
	s.HoldToDraw.Set(enabled)
}

// SetHoldKey sets the Hold-to-Draw trigger key (Space or Z).
func (s *ToolbarState) SetHoldKey(key ink.HoldKey) {
	normalized := normalizeTriggerKey(key)
	s.HoldKey.Set(normalized)
}

// SetShapeSnapping toggles dwell geometry snapping.
func (s *ToolbarState) SetShapeSnapping(enabled bool) {
	s.ShapeSnapping.Set(enabled)
}

// SetAutoDimWhileDrawing toggles automatic toolbar dimming during active ink
// writing.
func (s *ToolbarState) SetAutoDimWhileDrawing(enabled bool) {
	s.AutoDimWhileDrawing.Set(enabled)
}

// SetHandwriteFontSize updates the Handwrite Quick-Type font size clamped to
// [MinHandwriteFontSize, MaxHandwriteFontSize].
func (s *ToolbarState) SetHandwriteFontSize(size float64) {
	s.HandwriteFontSize.Set(ClampHandwriteFontSize(size))
}

// SetTextStyle updates the quick-type typography style ("handwriting" or "print"),
// normalized via handwrite.NormalizeStyle.
func (s *ToolbarState) SetTextStyle(style string) {
	s.TextStyle.Set(string(handwrite.NormalizeStyle(style)))
}

// SetTouchpadEnabled toggles Precision Touchpad Absolute Tablet Mode.
func (s *ToolbarState) SetTouchpadEnabled(enabled bool) {
	s.TouchpadEnabled.Set(enabled)
}

// SetTouchpadAvailable updates whether a Precision Touchpad HID device was detected.
func (s *ToolbarState) SetTouchpadAvailable(available bool) {
	s.TouchpadAvailable.Set(available)
}

// SetTouchpadTarget sets the Precision Touchpad mapping target ("zoombox" or "canvas").
func (s *ToolbarState) SetTouchpadTarget(target string) {
	s.TouchpadTarget.Set(NormalizeTouchpadTarget(target))
}

// SetTouchpadSuppressMouse toggles suppressing OS mouse cursor movement during touchpad contact.
func (s *ToolbarState) SetTouchpadSuppressMouse(suppress bool) {
	s.TouchpadSuppressMouse.Set(suppress)
}

// SetWhiteboardMode toggles the opaque Whiteboard / Blackboard canvas backdrop
// (false = 100% transparent screen overlay, true = opaque theme-aware board).
func (s *ToolbarState) SetWhiteboardMode(enabled bool) {
	s.WhiteboardMode.Set(enabled)
}

// ToggleWhiteboardMode flips WhiteboardMode between transparent overlay and
// opaque whiteboard backdrop, returning the new active state.
func (s *ToolbarState) ToggleWhiteboardMode() bool {
	next := !s.WhiteboardMode.Peek()
	s.WhiteboardMode.Set(next)
	return next
}

// SetDrawing notifies the toolbar whether a stroke is actively being drawn.
func (s *ToolbarState) SetDrawing(active bool) {
	s.IsDrawing.Set(active)
	if active {
		s.WritingDemo.Set(false)
	}
}

// SetHistoryState updates Undo/Redo button enabled states.
func (s *ToolbarState) SetHistoryState(canUndo, canRedo bool) {
	s.CanUndo.Set(canUndo)
	s.CanRedo.Set(canRedo)
}

// StatusText formats the concise localized status badge label reflecting the
// active locale, mode, drawing state, and Hold-to-Draw trigger indicator.
func (s *ToolbarState) StatusText() string {
	loc := s.Locale.Get()
	str := i18n.For(loc)
	mode := s.Mode.Get()
	if mode == ink.ToolPassThrough {
		return str.ModePassThroughLabel
	}
	if mode == ink.ToolEraser {
		return str.ModeEraserLabel
	}
	if mode == ink.ToolText {
		return str.StatusHandwriteText
	}
	if mode == ink.ToolPen && s.ContinuousMode.Get() {
		return str.ContinuousLabel
	}
	base := localizedModeLabel(loc, mode)
	if s.IsDrawing.Get() {
		return str.FormatStatusInking(base)
	}
	if s.HoldToDraw.Get() {
		key := normalizeTriggerKey(s.HoldKey.Get())
		keyLabel := str.KeySpaceLabel
		if key == ink.HoldKeyZ {
			keyLabel = str.KeyZLabel
		}
		return str.FormatStatusHold(base, keyLabel)
	}
	return str.FormatStatusDraw(base)
}

// StatusActive reports whether the status indicator should display in its
// positive/active state (any draw/annotate mode vs neutral pass-through).
func (s *ToolbarState) StatusActive() bool {
	return s.Mode.Get() != ink.ToolPassThrough
}

// ToolbarOpacity computes the reactive opacity for the floating toolbar
// container based on active writing, hover, open popovers, and auto-dim state.
func (s *ToolbarState) ToolbarOpacity() float32 {
	popoverOpen := s.SettingsOpen.Get() || s.PaletteOpen.Get()
	return ComputeToolbarOpacity(s.IsDrawing.Get(), s.Hovered.Get(), popoverOpen, s.AutoDimWhileDrawing.Get())
}

// ComputeToolbarOpacity determines the floating toolbar opacity:
// full opacity on hover or open popover, dimmed while actively drawing (when
// auto-dim is enabled), and crisp translucent idle opacity otherwise.
func ComputeToolbarOpacity(isDrawing, hovered, popoverOpen, autoDimEnabled bool) float32 {
	if hovered || popoverOpen {
		return ToolbarOpacityActive
	}
	if isDrawing && autoDimEnabled {
		return ToolbarOpacityDimmed
	}
	return ToolbarOpacityIdle
}

// SnapToEdge snaps a dragged toolbar offset (relative to its centered top
// anchor at (screenW-toolbarW)/2, margin) to the nearest screen edge while
// keeping the toolbar fully inside screen bounds with the given margin.
func SnapToEdge(offset mygoui.Point, toolbarW, toolbarH, screenW, screenH, margin float32) (mygoui.Point, DockEdge) {
	if screenW <= 0 || screenH <= 0 {
		return offset, DockTop
	}
	if margin < 0 {
		margin = 0
	}
	baseX := (screenW - toolbarW) / 2
	baseY := margin

	minX := margin
	maxX := max(minX, screenW-toolbarW-margin)
	minY := margin
	maxY := max(minY, screenH-toolbarH-margin)

	curX := clampFloat32(baseX+offset.X, minX, maxX)
	curY := clampFloat32(baseY+offset.Y, minY, maxY)

	distTop := curY - minY
	distBottom := maxY - curY
	distLeft := curX - minX
	distRight := maxX - curX

	bestEdge := DockTop
	bestDist := distTop
	if distBottom < bestDist {
		bestDist = distBottom
		bestEdge = DockBottom
	}
	if distLeft < bestDist {
		bestDist = distLeft
		bestEdge = DockLeft
	}
	if distRight < bestDist {
		bestEdge = DockRight
	}

	targetX, targetY := curX, curY
	switch bestEdge {
	case DockTop:
		targetY = minY
	case DockBottom:
		targetY = maxY
	case DockLeft:
		targetX = minX
	case DockRight:
		targetX = maxX
	}

	return mygoui.Point{X: targetX - baseX, Y: targetY - baseY}, bestEdge
}

func clampFloat32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// ToolbarCallbacks connects toolbar and settings interactions back to the
// canvas controller and host application.
type ToolbarCallbacks struct {
	RenderUpdates                 func(*mygoui.Context, *ThemeManager, i18n.Locale)
	OnLocaleChange                func(locale i18n.Locale)
	OnModeChange                  func(mode ink.ToolMode)
	OnColorChange                 func(rgba uint32)
	OnStrokeWidthChange           func(width float64)
	OnThinningChange              func(thinning float64)
	OnSmoothingChange             func(smoothing float64, cfg ink.OneEuroConfig)
	OnSniperSlowdownChange        func(enabled bool)
	OnPrecisionScaleChange        func(scale float64)
	OnBeautifyChange              func(enabled bool)
	OnPredictionChange            func(enabled bool)
	OnRawMouseChange              func(enabled bool, gain float64)
	OnSpringChange                func(enabled bool)
	OnContinuousChange            func(enabled bool)
	OnManualTransfersChange       func(manual bool)
	OnRestoreTransfers            func()
	OnLigatureModeChange          func(enabled bool)
	OnZoomScaleChange             func(scale float64)
	OnZoomDwellChange             func(dwell time.Duration)
	OnHoldToDrawChange            func(enabled bool)
	OnHoldKeyChange               func(key ink.HoldKey)
	OnShapeSnappingChange         func(enabled bool)
	OnHandwriteFontSizeChange     func(size float64)
	OnTextStyleChange             func(style string)
	OnTouchpadEnabledChange       func(enabled bool)
	OnTouchpadTargetChange        func(target string)
	OnTouchpadSuppressMouseChange func(suppress bool)
	OnThemeChange                 func(mode ThemeMode, dark bool)
	OnSurfaceChange               func(surface SurfaceTheme)
	OnWhiteboardModeChange        func(enabled bool)
	OnToggleZoomBox               func()
	OnUndo                        func()
	OnRedo                        func()
	OnClear                       func()
	OnMinimize                    func()
	OnQuit                        func()
	OnDockChange                  func(edge DockEdge, offset mygoui.Point)
	// OnBoundsChange fires on the UI thread whenever the floating toolbar
	// capsule or an open Settings/Palette popover changes its window-space
	// bounds (used in Pass-through Mode to keep win.SetInputRegion in sync).
	OnBoundsChange func()
}

// Toolbar renders the floating presentation toolbar built 100% with deziro-ui
// themed containers, buttons, popovers, sliders, and status badges.
type Toolbar struct {
	theme    *ThemeManager
	state    *ToolbarState
	cb       ToolbarCallbacks
	settings *SettingsPopover

	boundsMu     sync.RWMutex
	capsuleRect  mygoui.Rect
	paletteRect  mygoui.Rect
	settingsRect mygoui.Rect
}

// NewToolbar creates a floating Toolbar controller bound to the provided
// ThemeManager, ToolbarState, and callbacks.
func NewToolbar(tm *ThemeManager, state *ToolbarState, cb ToolbarCallbacks) *Toolbar {
	if tm == nil {
		tm = NewThemeManager(ThemeSystem, false)
	}
	if state == nil {
		state = NewToolbarState()
	}
	return &Toolbar{
		theme:    tm,
		state:    state,
		cb:       cb,
		settings: NewSettingsPopover(tm, state, cb),
	}
}

// MountToolbar mounts the floating presentation toolbar into the current MyGo
// ui.Context using 100% deziro-ui themed widgets.
func MountToolbar(c *mygoui.Context, tm *ThemeManager, state *ToolbarState, cb ToolbarCallbacks) mygoui.Element {
	return NewToolbar(tm, state, cb).Mount(c)
}

// InteractiveRects returns the current window-space DIP bounding rectangles of
// the floating toolbar capsule plus any open popover (Palette or Settings).
// Safe to call from any goroutine.
func (tb *Toolbar) InteractiveRects() []mygoui.Rect {
	tb.boundsMu.RLock()
	capRect := tb.capsuleRect
	palRect := tb.paletteRect
	setRect := tb.settingsRect
	tb.boundsMu.RUnlock()

	rects := make([]mygoui.Rect, 0, 3)
	if capRect.W > 0 && capRect.H > 0 {
		rects = append(rects, capRect)
	}
	if tb.state.PaletteOpen.Peek() && palRect.W > 0 && palRect.H > 0 {
		rects = append(rects, palRect)
	}
	if tb.state.SettingsOpen.Peek() && setRect.W > 0 && setRect.H > 0 {
		rects = append(rects, setRect)
	}
	return rects
}

func rectsNearlyEqual(a, b mygoui.Rect) bool {
	return math.Abs(float64(a.X-b.X)) < 0.5 &&
		math.Abs(float64(a.Y-b.Y)) < 0.5 &&
		math.Abs(float64(a.W-b.W)) < 0.5 &&
		math.Abs(float64(a.H-b.H)) < 0.5
}

func (tb *Toolbar) notifyBoundsChange(c *mygoui.Context, async bool) {
	if tb.cb.OnBoundsChange == nil {
		return
	}
	if async && c != nil {
		c.Post(tb.cb.OnBoundsChange)
		return
	}
	tb.cb.OnBoundsChange()
}

func (tb *Toolbar) updateTrackedRect(c *mygoui.Context, slot *mygoui.Rect, next mygoui.Rect, async bool) {
	tb.boundsMu.Lock()
	changed := !rectsNearlyEqual(*slot, next)
	if changed {
		*slot = next
	}
	tb.boundsMu.Unlock()
	if changed {
		tb.notifyBoundsChange(c, async)
	}
}

// Mount constructs and returns the floating toolbar element tree. The outer
// positioning host is pass-through so only the toolbar capsule intercepts
// pointer events over the full-screen drawing overlay.
func (tb *Toolbar) Mount(c *mygoui.Context) mygoui.Element {
	// Keep the deziro-ui theme scope reactive to Light / Dark / System changes.
	host := mygoui.Themed(tb.theme.ThemeSignal()).
		PassThrough(true).
		Style(
			style.Position(style.Absolute),
			style.Top(0),
			style.Left(0),
			style.Right(0),
			style.Bottom(0),
			style.Background(style.Transparent),
			style.Align(style.Center),
			style.PaddingTop(DefaultDockMargin),
		)

	const approxToolbarW float32 = 914
	const approxToolbarH float32 = 48

	var capsule mygoui.Element
	host.Children(func() {
		capsule = mygoui.Row().
			Role(mygoui.RoleToolbar).
			Label(func() string {
				return i18n.For(tb.state.Locale.Get()).ToolbarLabel
			}).
			PassThrough(false).
			OnHover(func(h bool) {
				tb.state.Hovered.Set(h)
			}).
			Style(
				style.Align(style.Center),
				style.Gap(8),
				style.Padding(6, 10),
				style.Opacity(tb.state.ToolbarOpacity),
				mygoui.Animate(&mygoui.Transition{
					Opacity:   true,
					Animation: mygoui.Animation{Duration: 150 * time.Millisecond},
				}),
			)

		// Track live posed bounds (including Draggable translation) so Pass-through
		// Mode keeps win.SetInputRegion aligned with the floating toolbar pill.
		capsule.DrawOver(func(_ *mygoui.Painter, _ mygoui.Rect) {
			if capsule.Valid() {
				tb.updateTrackedRect(c, &tb.capsuleRect, capsule.Bounds(), true)
			}
		})

		// Apply deziro-ui v0.8.1 surface card styling (平白 / 液态玻璃) reactively
		// with concentric corner radius matching the inner rounded-square buttons.
		tb.theme.PaintSurfaceCard(c, capsule, style.BoxShadow{Y: 4, Blur: 16, Color: style.RGBA(0, 0, 0, 0.18)})

		// Enable smooth spring drag-to-dock along screen edges.
		capsule.Draggable(tb.state.ToolbarOffset, mygoui.DraggableOptions{
			Snap: func(pos mygoui.Point) mygoui.Point {
				sz := c.Size().Peek()
				tbW, tbH := approxToolbarW, approxToolbarH
				if capsule.Valid() {
					if b := capsule.Bounds(); b.W > 0 && b.H > 0 {
						tbW, tbH = b.W, b.H
					}
				}
				snapped, edge := SnapToEdge(pos, tbW, tbH, sz.Width, sz.Height, DefaultDockMargin)
				tb.state.DockedEdge.Set(edge)
				if tb.cb.OnDockChange != nil {
					tb.cb.OnDockChange(edge, snapped)
				}
				return snapped
			},
			OnSettle: func(_ mygoui.Point) {
				if capsule.Valid() {
					tb.updateTrackedRect(c, &tb.capsuleRect, capsule.Bounds(), false)
				}
			},
		})

		capsule.Children(func() {
			// 1. Drag grip indicator (deziro-ui bundled GripHorizontal glyph).
			mygoui.Box().
				Label(func() string {
					return i18n.For(tb.state.Locale.Get()).DragToolbarLabel
				}).
				Tooltip(func() string {
					return i18n.For(tb.state.Locale.Get()).DragToolbarTooltip
				}).
				Style(
					style.Align(style.Center),
					style.Justify(style.Center),
					style.PaddingX(2),
					style.Cursor(style.CursorGrab),
				).
				Children(func() {
					if grip := controls.Glyph("GripHorizontal"); grip != nil {
						mygoui.Icon(grip).
							Style(style.Width(14), style.Height(14), style.TextColor(style.Palette.TextMuted)).
							PassThrough(true)
					}
				})

			// 2. Mode switcher group (unified deziro-ui rounded-square icon buttons).
			tb.renderModeGroup(c)
			tb.renderDivider(c)

			// 3. Quick 5-color palette + expanded color/RGB popover trigger.
			tb.renderColorGroup(c)
			tb.renderDivider(c)

			// 4. Auxiliary action buttons (Zoom Box, Whiteboard, Settings, Theme, Undo, Redo, Clear, Minimize, Quit).
			tb.renderActionGroup(c)

			// Keep the pass-through and quit buttons on screen at high DPI.
			// The active tool is still indicated on the buttons themselves.
			mygoui.Dynamic(func() {
				if c.Size().Get().Width < 1000 {
					return
				}
				tb.renderDivider(c)
				_ = tb.theme.DarkSignal().Get()
				_ = tb.theme.SurfaceSignal().Get()
				_ = tb.state.Locale.Get()
				tb.theme.FormPattern().StatusActions(tb.state.StatusText(), tb.state.StatusActive(), nil)
			})
		})
		tb.renderWritingTools(c)
	})

	// Reactively synchronize interactive input bounds whenever popovers open or
	// close, or when ToolbarOffset changes programmatically/interactively.
	mygoui.Effect(func() {
		settingsOpen := tb.state.SettingsOpen.Get()
		paletteOpen := tb.state.PaletteOpen.Get()
		_ = tb.state.ToolbarOffset.Get()
		if !settingsOpen {
			tb.boundsMu.Lock()
			tb.settingsRect = mygoui.Rect{}
			tb.boundsMu.Unlock()
		}
		if !paletteOpen {
			tb.boundsMu.Lock()
			tb.paletteRect = mygoui.Rect{}
			tb.boundsMu.Unlock()
		}
		if capsule.Valid() {
			if b := capsule.Bounds(); b.W > 0 && b.H > 0 {
				tb.boundsMu.Lock()
				tb.capsuleRect = b
				tb.boundsMu.Unlock()
			}
		}
		tb.notifyBoundsChange(c, true)
	})

	return host
}

// renderToolbarIconButton builds a unified 30x30 toolbar icon button using
// deziro-ui's exact DynamicKit().ActionButtonPaint recipe so every toolbar icon
// (modes, palette/RGB trigger, ZoomBox, Settings, Theme, Undo, Redo, Clear,
// Minimize, Quit) shares identical rounded-square corner radius, borders,
// hover/pressed states, and active accent styling.
func (tb *Toolbar) renderToolbarIconButton(
	c *mygoui.Context,
	key string,
	icon *mygoui.SVG,
	label func() string,
	tooltip func() string,
	active func() bool,
	disabled bool,
	onClick func(),
) mygoui.Element {
	cursor := style.CursorPointer
	if disabled {
		cursor = style.CursorDefault
	}
	btn := mygoui.ButtonBase().
		Key(key).
		Label(label).
		Tooltip(tooltip).
		Disabled(disabled).
		FocusRing(true).
		Style(
			style.Dynamic(func() style.Attr {
				if c.Size().Get().Width < 700 {
					return style.Width(26)
				}
				return style.Width(ToolbarButtonSize)
			}),
			style.Height(ToolbarButtonSize),
			style.Align(style.Center),
			style.Justify(style.Center),
			style.Cursor(cursor),
			style.Disabled(style.Cursor(style.CursorDefault)),
			tb.theme.ActionButtonPaint(c, active),
		)
	if onClick != nil {
		btn.OnClick(onClick)
	}
	btn.Children(func() {
		if icon != nil {
			mygoui.Icon(icon).Style(style.Width(16), style.Height(16)).PassThrough(true)
		}
	})
	return btn
}

func (tb *Toolbar) renderModeGroup(c *mygoui.Context) {
	mygoui.Row().
		Role(mygoui.RoleGroup).
		Label(func() string {
			return i18n.For(tb.state.Locale.Get()).DrawingModesGroup
		}).
		Style(style.Align(style.Center), style.Gap(4)).
		Children(func() {
			for _, baseItem := range ToolModes() {
				mode := baseItem.Mode
				id := baseItem.ID
				iconName := baseItem.IconName
				isActive := func() bool { return tb.state.Mode.Get() == mode }
				labelFn := func() string {
					for _, it := range ToolModesFor(tb.state.Locale.Get()) {
						if it.Mode == mode {
							return it.Label
						}
					}
					return baseItem.Label
				}
				tooltipFn := func() string {
					for _, it := range ToolModesFor(tb.state.Locale.Get()) {
						if it.Mode == mode {
							return it.Tooltip
						}
					}
					return baseItem.Tooltip
				}
				tb.renderToolbarIconButton(
					c,
					"mode-"+id,
					toolIcon(iconName),
					labelFn,
					tooltipFn,
					isActive,
					false,
					func() { tb.selectMode(mode) },
				).Role(mygoui.RoleToggleButton).Checked(isActive)
			}
		})
}

func (tb *Toolbar) selectMode(mode ink.ToolMode) {
	tb.state.SetMode(mode)
	if tb.cb.OnModeChange != nil {
		tb.cb.OnModeChange(mode)
	}
}

func (tb *Toolbar) renderColorGroup(c *mygoui.Context) {
	mygoui.Row().
		Role(mygoui.RoleGroup).
		Label(func() string {
			return i18n.For(tb.state.Locale.Get()).QuickColorGroup
		}).
		Style(style.Align(style.Center), style.Gap(5)).
		Children(func() {
			// The full palette remains accessible through the adjacent
			// popover even when quick swatches do not fit.
			mygoui.Show(func() bool { return c.Size().Get().Width >= 840 }, func() {
				for _, preset := range ColorPresets() {
					tb.renderColorSwatch(c, preset, 26)
				}
			})

			// Expanded palette & custom RGB trigger (stable anchor so theme or
			// locale changes never dismiss the open popover; exact same
			// deziro-ui button corner radius as Settings).
			moreBtn := tb.renderToolbarIconButton(
				c,
				"more-colors",
				toolIcon("palette"),
				func() string { return i18n.For(tb.state.Locale.Get()).MoreColorsLabel },
				func() string { return i18n.For(tb.state.Locale.Get()).MoreColorsTooltip },
				tb.state.PaletteOpen.Get,
				false,
				func() {
					tb.state.SettingsOpen.Set(false)
					tb.state.PaletteOpen.Set(!tb.state.PaletteOpen.Peek())
				},
			)

			mygoui.PopoverBase(moreBtn, tb.state.PaletteOpen, func(panel mygoui.Element) {
				tb.theme.PaintDialogSurface(c, panel)
				panel.Label(func() string {
					return i18n.For(tb.state.Locale.Get()).ExpandedPaletteLabel
				}).Style(
					style.Width(292),
					style.Padding(12),
					style.Gap(10),
				).DrawOver(func(_ *mygoui.Painter, _ mygoui.Rect) {
					if panel.Valid() {
						tb.updateTrackedRect(c, &tb.paletteRect, panel.Bounds(), true)
					}
				})
				mygoui.OnCleanup(func() {
					tb.updateTrackedRect(c, &tb.paletteRect, mygoui.Rect{}, true)
				})
				tb.renderPaletteContent(c)
			}, mygoui.Placement{Side: mygoui.SideBottom, Offset: 8, EdgeMargin: 12})
		})
}

func (tb *Toolbar) renderPaletteContent(c *mygoui.Context) {
	mygoui.Dynamic(func() {
		_ = tb.theme.DarkSignal().Get()
		_ = tb.theme.SurfaceSignal().Get()
		loc := tb.state.Locale.Get()
		str := i18n.For(loc)
		kit := tb.theme.Kit()
		inputs := tb.theme.InputsPattern()

		kit.DialogTitle(c, str.PaletteTitle)

		mygoui.Row().
			Role(mygoui.RoleGroup).
			Label(str.ExpandedColorsGroup).
			Style(style.Wrap(true), style.Gap(7), style.Align(style.Center)).
			Children(func() {
				for _, preset := range AllColorPresets() {
					tb.renderColorSwatch(c, preset, 28)
				}
			})

		// Subtle horizontal divider between presets and Custom RGB picker.
		mygoui.Box().PassThrough(true).Style(
			style.Width(style.Fill),
			style.Height(1),
			style.Dynamic(func() style.Attr {
				_ = tb.theme.DarkSignal().Get()
				_ = tb.theme.SurfaceSignal().Get()
				return style.Background(tb.theme.Kit().Theme(c).Border)
			}),
		)

		// Custom RGB section header: live preview swatch (deziro-ui button
		// corner radius) + section title + live #RRGGBB hex readout.
		mygoui.Row().
			Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(8)).
			Children(func() {
				mygoui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
					mygoui.Box().
						Key("rgb-preview-swatch").
						Label(str.RGBPreviewLabel).
						Style(
							style.Width(34),
							style.Height(26),
							style.Dynamic(func() style.Attr {
								_ = tb.theme.DarkSignal().Get()
								_ = tb.theme.SurfaceSignal().Get()
								palette := tb.theme.DynamicKit().Theme(c)
								return style.Of(
									style.Radius(tb.theme.ButtonRadius(c)),
									style.Background(ColorFromRGBA(tb.state.Color.Get())),
									style.BorderWidth(1),
									style.BorderColor(palette.Border),
								)
							}),
						)
					mygoui.Text(str.CustomRGBTitle).Style(
						style.FontSize(12),
						style.FontWeight(600),
						style.TextColor(style.Palette.Text),
					)
				})

				mygoui.Text(func() string {
					return FormatHexRGB(tb.state.Color.Get())
				}).Style(
					style.Font(kit.MonospaceFont()),
					style.FontSize(12),
					style.TextColor(style.Palette.TextMuted),
				)
			})

		// Three 100% deziro-ui Sliders for R, G, B (0..255), live synced both ways.
		tb.renderRGBChannelRow(inputs, str.ChannelRedLabel, str.ChannelRedSlider, tb.state.ColorR)
		tb.renderRGBChannelRow(inputs, str.ChannelGreenLabel, str.ChannelGreenSlider, tb.state.ColorG)
		tb.renderRGBChannelRow(inputs, str.ChannelBlueLabel, str.ChannelBlueSlider, tb.state.ColorB)
	})
}

func (tb *Toolbar) renderRGBChannelRow(inputs *patterns.Inputs, shortLabel, sliderLabel string, sig *mygoui.Signal[float64]) {
	mygoui.Row().
		Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8)).
		Children(func() {
			mygoui.Text(shortLabel).Style(
				style.Width(28),
				style.FontSize(11),
				style.FontWeight(600),
				style.TextColor(style.Palette.TextMuted),
			)
			inputs.Slider(sig, 0, 255, 1, sliderLabel).
				Style(style.Grow(1)).
				OnChange(func() {
					tb.applyRGBFromSliders()
				})
			mygoui.Text(func() string {
				return fmt.Sprintf("%3d", clampChannelByte(sig.Get()))
			}).Style(
				style.Width(28),
				style.FontSize(11),
				style.TextColor(style.Palette.TextMuted),
			)
		})
}

func (tb *Toolbar) applyRGBFromSliders() {
	r := clampChannelByte(tb.state.ColorR.Peek())
	g := clampChannelByte(tb.state.ColorG.Peek())
	b := clampChannelByte(tb.state.ColorB.Peek())
	rgba := tb.state.SetRGB(r, g, b)
	if tb.cb.OnColorChange != nil {
		tb.cb.OnColorChange(rgba)
	}
}

func (tb *Toolbar) renderColorSwatch(c *mygoui.Context, preset ColorPreset, size float32) {
	selected := func() bool { return tb.state.Color.Get() == preset.RGBA }
	btn := mygoui.ButtonBase().
		Key("color-"+preset.ID).
		Label(func() string {
			return preset.LocalizedName(tb.state.Locale.Get())
		}).
		Tooltip(func() string {
			return fmt.Sprintf("%s (%s)", preset.LocalizedName(tb.state.Locale.Get()), preset.Hex)
		}).
		Role(mygoui.RoleToggleButton).
		Checked(selected).
		FocusRing(true).
		Style(
			style.Width(size),
			style.Height(size),
			style.Align(style.Center),
			style.Justify(style.Center),
			style.Cursor(style.CursorPointer),
			style.Dynamic(func() style.Attr {
				_ = tb.theme.DarkSignal().Get()
				_ = tb.theme.SurfaceSignal().Get()
				palette := tb.theme.DynamicKit().Theme(c)
				borderColor := palette.Border
				borderWidth := float32(1.5)
				if selected() {
					borderColor = palette.Accent
					borderWidth = 2.5
				}
				return style.Of(
					style.Radius(tb.theme.ButtonRadius(c)),
					style.Background(preset.Color),
					style.BorderWidth(borderWidth),
					style.BorderColor(borderColor),
					style.Hover(style.BorderColor(palette.Accent)),
				)
			}),
		)
	btn.OnClick(func() {
		tb.selectColor(preset.RGBA)
		tb.state.PaletteOpen.Set(false)
	})
}

func (tb *Toolbar) selectColor(rgba uint32) {
	tb.state.SetColor(rgba)
	if tb.cb.OnColorChange != nil {
		tb.cb.OnColorChange(rgba)
	}
}

func (tb *Toolbar) renderActionGroup(c *mygoui.Context) {
	mygoui.Row().
		Role(mygoui.RoleGroup).
		Label(func() string {
			return i18n.For(tb.state.Locale.Get()).CanvasActionsGroup
		}).
		Style(style.Align(style.Center), style.Gap(4)).
		Children(func() {
			continuous := func() bool { return tb.state.Mode.Get() == ink.ToolPen && tb.state.ContinuousMode.Get() }
			tb.renderToolbarIconButton(
				c, "action-continuous", svgContinuous,
				func() string { return i18n.For(tb.state.Locale.Get()).ContinuousLabel },
				func() string { return i18n.For(tb.state.Locale.Get()).ContinuousTooltip },
				continuous, false,
				func() {
					next := tb.state.Mode.Peek() != ink.ToolPen || !tb.state.ContinuousMode.Peek()
					tb.state.ContinuousMode.Set(next)
					if tb.cb.OnContinuousChange != nil {
						tb.cb.OnContinuousChange(next)
					}
				},
			).Role(mygoui.RoleToggleButton).Checked(continuous)

			// Zoom Box toggle button (Tab).
			tb.renderToolbarIconButton(
				c,
				"action-zoombox",
				controls.Glyph("Scan"),
				func() string { return i18n.For(tb.state.Locale.Get()).ZoomBoxLabel },
				func() string {
					return i18n.For(tb.state.Locale.Get()).ZoomBoxTooltip(ClampZoomScale(tb.state.ZoomScale.Get()))
				},
				tb.state.ZoomBoxOpen.Get,
				false,
				func() {
					tb.state.ZoomBoxOpen.Set(!tb.state.ZoomBoxOpen.Peek())
					if tb.cb.OnToggleZoomBox != nil {
						tb.cb.OnToggleZoomBox()
					}
				},
			).Role(mygoui.RoleToggleButton).Checked(tb.state.ZoomBoxOpen.Get)

			// Whiteboard / Transparent backdrop toggle button (B).
			tb.renderToolbarIconButton(
				c,
				"action-whiteboard",
				toolIcon("whiteboard"),
				func() string { return i18n.For(tb.state.Locale.Get()).WhiteboardModeLabel },
				func() string { return i18n.For(tb.state.Locale.Get()).WhiteboardToggleTooltip },
				tb.state.WhiteboardMode.Get,
				false,
				func() {
					next := tb.state.ToggleWhiteboardMode()
					if tb.cb.OnWhiteboardModeChange != nil {
						tb.cb.OnWhiteboardModeChange(next)
					}
				},
			).Role(mygoui.RoleToggleButton).Checked(tb.state.WhiteboardMode.Get)

			// Settings Popover trigger (stable anchor so theme/locale changes
			// inside settings never dismiss the open popover). Attach directly
			// here so panel bounds stay tracked for Pass-through Mode's input region.
			settingsBtn := tb.renderToolbarIconButton(
				c,
				"action-settings",
				controls.Glyph("Settings"),
				func() string { return i18n.For(tb.state.Locale.Get()).SettingsLabel },
				func() string { return i18n.For(tb.state.Locale.Get()).SettingsTooltip },
				tb.state.SettingsOpen.Get,
				false,
				func() {
					tb.state.PaletteOpen.Set(false)
					tb.state.SettingsOpen.Set(!tb.state.SettingsOpen.Peek())
				},
			)
			mygoui.PopoverBase(settingsBtn, tb.state.SettingsOpen, func(panel mygoui.Element) {
				tb.theme.PaintDialogSurface(c, panel)
				panel.Label(func() string {
					return i18n.For(tb.state.Locale.Get()).SettingsPanelLabel
				}).Style(
					style.Width(364),
					style.MaxHeight(612),
					style.Padding(12),
					style.Gap(6),
				).DrawOver(func(_ *mygoui.Painter, _ mygoui.Rect) {
					if panel.Valid() {
						tb.updateTrackedRect(c, &tb.settingsRect, panel.Bounds(), true)
					}
				})
				mygoui.OnCleanup(func() {
					tb.updateTrackedRect(c, &tb.settingsRect, mygoui.Rect{}, true)
				})
				tb.settings.RenderContent(c)
			}, mygoui.Placement{Side: mygoui.SideBottom, Offset: 8, EdgeMargin: 12})

			// Theme toggle button.
			tb.renderToolbarIconButton(
				c,
				"action-theme",
				controls.Glyph("Blend"),
				func() string { return i18n.For(tb.state.Locale.Get()).ThemeLabel },
				func() string {
					loc := tb.state.Locale.Get()
					mode := tb.theme.ModeSignal().Get()
					return i18n.For(loc).ThemeTooltip(mode.LabelFor(loc))
				},
				nil,
				false,
				func() {
					next := tb.theme.CycleMode()
					if tb.cb.OnThemeChange != nil {
						tb.cb.OnThemeChange(next, tb.theme.IsDark())
					}
				},
			)

			// Undo & Redo buttons react to CanUndo / CanRedo disabled states.
			mygoui.Dynamic(func() {
				canUndo := tb.state.CanUndo.Get()
				canRedo := tb.state.CanRedo.Get()

				tb.renderToolbarIconButton(
					c,
					"action-undo",
					controls.Glyph("RotateCcw"),
					func() string { return i18n.For(tb.state.Locale.Get()).UndoLabel },
					func() string { return i18n.For(tb.state.Locale.Get()).UndoTooltip },
					nil,
					!canUndo,
					func() {
						if tb.cb.OnUndo != nil {
							tb.cb.OnUndo()
						}
					},
				)

				tb.renderToolbarIconButton(
					c,
					"action-redo",
					toolIcon("redo"),
					func() string { return i18n.For(tb.state.Locale.Get()).RedoLabel },
					func() string { return i18n.For(tb.state.Locale.Get()).RedoTooltip },
					nil,
					!canRedo,
					func() {
						if tb.cb.OnRedo != nil {
							tb.cb.OnRedo()
						}
					},
				)
			})

			// Clear, Minimize, Quit buttons.
			tb.renderToolbarIconButton(
				c,
				"action-clear",
				controls.Glyph("Trash2"),
				func() string { return i18n.For(tb.state.Locale.Get()).ClearLabel },
				func() string { return i18n.For(tb.state.Locale.Get()).ClearTooltip },
				nil,
				false,
				func() {
					if tb.cb.OnClear != nil {
						tb.cb.OnClear()
					}
				},
			)

			tb.renderToolbarIconButton(
				c,
				"action-minimize",
				controls.Glyph("Minus"),
				func() string { return i18n.For(tb.state.Locale.Get()).MinimizeLabel },
				func() string { return i18n.For(tb.state.Locale.Get()).MinimizeTooltip },
				nil,
				false,
				func() {
					if tb.cb.OnMinimize != nil {
						tb.cb.OnMinimize()
					}
				},
			)

			tb.renderToolbarIconButton(
				c,
				"action-quit",
				controls.Glyph("X"),
				func() string { return i18n.For(tb.state.Locale.Get()).QuitLabel },
				func() string { return i18n.For(tb.state.Locale.Get()).QuitTooltip },
				nil,
				false,
				func() {
					if tb.cb.OnQuit != nil {
						tb.cb.OnQuit()
					}
				},
			)
		})
}

func (tb *Toolbar) renderDivider(c *mygoui.Context) {
	mygoui.Box().PassThrough(true).Style(
		style.Width(1),
		style.Height(20),
		style.Dynamic(func() style.Attr {
			_ = tb.theme.DarkSignal().Get()
			_ = tb.theme.SurfaceSignal().Get()
			return style.Background(tb.theme.DynamicKit().Theme(c).Border)
		}),
	)
}

func normalizeTriggerKey(key ink.HoldKey) ink.HoldKey {
	switch ink.NormalizeHoldKey(string(key)) {
	case ink.HoldKeyZ:
		return ink.HoldKeyZ
	default:
		return ink.HoldKeySpace
	}
}

// Lucide-compatible 24x24 stroke icons for drawing tools and palette actions
// not bundled in deziro-ui's default glyph set.
var (
	svgPointer = mygoui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 4l7.07 17 2.51-7.39L21 11.07z"/></svg>`))
	svgHighlighter = mygoui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M9 11l-6 6v3h9l3-3"/><path d="M22 12l-4.6 4.6a2 2 0 0 1-2.8 0l-5.2-5.2a2 2 0 0 1 0-2.8L14 4"/></svg>`))
	svgLaser = mygoui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="3"/><path d="M12 2v3"/><path d="M12 19v3"/><path d="M2 12h3"/><path d="M19 12h3"/><path d="M4.93 4.93l2.12 2.12"/><path d="M16.95 16.95l2.12 2.12"/><path d="M19.07 4.93l-2.12 2.12"/><path d="M7.05 16.95l-2.12 2.12"/></svg>`))
	svgEraser = mygoui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M7 21h13"/><path d="M5.5 16.5L15 7a2.12 2.12 0 0 1 3 3l-8.5 8.5a2 2 0 0 1-2.83 0l-1.17-1.17a2 2 0 0 1 0-2.83z"/></svg>`))
	svgHandwriteText = mygoui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="4 7 4 4 20 4 20 7"/><line x1="9" x2="15" y1="20" y2="20"/><line x1="12" x2="12" y1="4" y2="20"/></svg>`))
	svgRedo = mygoui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 7v6h-6"/><path d="M3 17a9 9 0 0 1 9-9 9 9 0 0 1 6 2.3L21 13"/></svg>`))
	svgPalette = mygoui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="13.5" cy="6.5" r="1"/><circle cx="17.5" cy="10.5" r="1"/><circle cx="8.5" cy="7.5" r="1"/><circle cx="6.5" cy="12.5" r="1"/><path d="M12 2C6.5 2 2 6.5 2 12s4.5 10 10 10c.93 0 1.65-.75 1.65-1.69 0-.44-.18-.84-.44-1.12-.29-.29-.44-.65-.44-1.13a1.64 1.64 0 0 1 1.67-1.67h2c3.05 0 5.56-2.5 5.56-5.55C21.96 6.01 17.46 2 12 2z"/></svg>`))
	svgContinuous = mygoui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M2 16C6 11 10 3 12 5C15 8 4 15 7 18C10 21 15 10 16 13S17 21 22 13"/></svg>`))
	svgWhiteboard = mygoui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M2 3h20"/><path d="M21 3v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V3"/><path d="M7 21l5-5 5 5"/></svg>`))
)

func toolIcon(name string) *mygoui.SVG {
	switch name {
	case "pointer":
		return svgPointer
	case "pen":
		return controls.Glyph("Pencil")
	case "highlighter":
		return svgHighlighter
	case "laser":
		return svgLaser
	case "eraser":
		return svgEraser
	case "text":
		return svgHandwriteText
	case "redo":
		return svgRedo
	case "palette":
		if g := controls.Glyph("Palette"); g != nil {
			return g
		}
		return svgPalette
	case "whiteboard":
		return svgWhiteboard
	default:
		return controls.Glyph(name)
	}
}
