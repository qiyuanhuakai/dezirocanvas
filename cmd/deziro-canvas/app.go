package main

import (
	"fmt"
	"log"
	"math"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/dezirocanvas/internal/canvas"
	"github.com/qiyuanhuakai/dezirocanvas/internal/handwrite"
	"github.com/qiyuanhuakai/dezirocanvas/internal/i18n"
	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
	"github.com/qiyuanhuakai/dezirocanvas/internal/touchpad"
	uipkg "github.com/qiyuanhuakai/dezirocanvas/internal/ui"
)

// Version is the application version (overridden via -ldflags in release builds).
var Version = "0.1.2"

// Default global shortcut accelerators for toggling Pass-through <-> Draw Mode.
var DefaultGlobalShortcuts = []string{
	"Alt+D",
	"Ctrl+Shift+D",
}

// overlayHost abstracts MyGo's OS window/screen/theme/shortcut integration so
// AppController can be tested headlessly in CI without a live GUI session.
type overlayHost interface {
	CursorScreenPoint() mygo.Point
	DisplayNearestPoint(p mygo.Point) mygo.Display
	PrimaryDisplay() mygo.Display
	SystemIsDark() bool
	SetThemeSource(src mygo.ThemeSource)
	RegisterGlobalShortcut(acc string, fn func()) error
	UnregisterAllShortcuts()
	SetBounds(r mygo.Rectangle)
	SetIgnoreMouseEvents(ignore bool)
	SetInputRegion(rects []mygo.Rectangle)
	ShowInactive()
	Hide()
	WarpCursor(canvasX, canvasY, scale float64) bool
	Update(fn func())
	Quit()
}

// touchpadDevice abstracts internal/touchpad.Reader so AppController can be
// tested headlessly without hardware HID devices.
type touchpadDevice interface {
	Start() error
	Stop()
	Close() error
	SetEnabled(bool)
	IsEnabled() bool
	SetSuppressMouseWhileContact(bool)
	SetTarget(touchpad.MappingTarget)
	SetPreserveAspect(bool)
	SetOnSample(func(touchpad.Sample))
	Available() bool
	DeviceInfo() touchpad.DeviceInfo
}

// AppController coordinates the transparent system overlay window, multi-screen
// DPI follow, global pass-through toggle, keyboard shortcuts, dual-layer GPU
// canvas, 2.5x ZoomBox, floating deziro-ui toolbar, settings popover, theme,
// Precision Touchpad tablet mode, and Handwritten Text Quick-Type.
type AppController struct {
	updates updatePane
	mu      sync.Mutex

	host     overlayHost
	doc      *ink.Document
	touchpad touchpadDevice
	mouse    ink.RelativeMouse

	themeMgr     *uipkg.ThemeManager
	toolbarState *uipkg.ToolbarState
	canvasCtrl   *canvas.Controller
	toolbar      *uipkg.Toolbar

	uiCtx  *ui.Context
	rootEl ui.Element

	activeDisplay mygo.Display
	hidden        bool
	syncingMode   bool

	regionMu           sync.Mutex
	hasAppliedRegion   bool
	appliedIgnoreMouse bool
	appliedInputRegion []mygo.Rectangle
}

// NormalizeDisplay guarantees a valid non-zero Display rectangle and positive
// DPI scale factor even if the platform reports an empty display in headless mode.
func NormalizeDisplay(d, fallback mygo.Display) mygo.Display {
	if d.Bounds.Width <= 0 || d.Bounds.Height <= 0 {
		d = fallback
	}
	if d.Bounds.Width <= 0 || d.Bounds.Height <= 0 {
		d.Bounds = mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1080}
	}
	if d.ScaleFactor <= 0 {
		d.ScaleFactor = 1.0
	}
	return d
}

// BuildWindowOptions constructs the MyGo Native WindowOptions for the overlay:
// full-screen, frameless, transparent, always-on-top, skip-taskbar, non-activating
// Panel, and defaulting to Draw Mode (IgnoreMouseEvents: false) so first-time users
// can immediately click the toolbar and draw.
func BuildWindowOptions(disp mygo.Display, content mygo.Content) mygo.WindowOptions {
	disp = NormalizeDisplay(disp, mygo.Display{})
	pos := mygo.Point{X: disp.Bounds.X, Y: disp.Bounds.Y}
	return mygo.WindowOptions{
		Title:             "DeziroCanvas",
		Width:             disp.Bounds.Width,
		Height:            disp.Bounds.Height,
		Position:          &pos,
		Frameless:         true,
		Transparent:       true,
		AlwaysOnTop:       true,
		SkipTaskbar:       true,
		Panel:             true,
		IgnoreMouseEvents: false,
		DisableShadow:     true,
		DisableResize:     true,
		DisableMove:       true,
		BackgroundColor:   "transparent",
		Content:           content,
	}
}

// A minimal Linux desktop may have no CJK fonts. Let Pango fall back to
// the same font we already ship for the print tool. No system install.
var registerTextFallback = sync.OnceFunc(func() {
	if runtime.GOOS == "linux" {
		if err := ui.RegisterFont(handwrite.PrintFontData(), ""); err != nil {
			log.Print("deziro-canvas: CJK font registration unavailable, using system fonts")
		}
	}
})

// NewAppController constructs and wires together internal/ink, internal/canvas,
// internal/ui, and the platform overlayHost.
func NewAppController(host overlayHost) *AppController {
	registerTextFallback()
	doc := ink.NewDocument()
	sysDark := false
	if host != nil {
		sysDark = host.SystemIsDark()
	}
	themeMgr := uipkg.NewThemeManager(uipkg.ThemeSystem, sysDark)
	toolbarState := uipkg.NewToolbarState()
	toolbarState.SetSurface(themeMgr.Surface())
	surfaceSig := ui.NewSignal(themeMgr.Surface().RecipeID())

	a := &AppController{
		host:         host,
		doc:          doc,
		themeMgr:     themeMgr,
		toolbarState: toolbarState,
	}

	mouseFallback := true
	sniperSlowdown := toolbarState.SniperSlowdown.Peek()
	beautifyEnabled := toolbarState.BeautifyEnabled.Peek()
	predictionEnabled := toolbarState.PredictionEnabled.Peek()
	a.canvasCtrl = canvas.NewController(canvas.Config{
		Document:          doc,
		References:        packagedReferences(),
		Mode:              toolbarState.Mode.Peek(),
		Color:             toolbarState.Color.Peek(),
		BaseWidth:         toolbarState.StrokeWidth.Peek(),
		Thinning:          toolbarState.Thinning.Peek(),
		Smoothing:         toolbarState.Smoothing.Peek(),
		HoldToDraw:        toolbarState.HoldToDraw.Peek(),
		HoldKey:           toolbarState.HoldKey.Peek(),
		MouseFallback:     &mouseFallback,
		SniperSlowdown:    &sniperSlowdown,
		PrecisionScale:    toolbarState.PrecisionScale.Peek(),
		BeautifyEnabled:   &beautifyEnabled,
		PredictionEnabled: &predictionEnabled,
		ContinuousMode:    toolbarState.ContinuousMode.Peek(),
		LigatureMode:      toolbarState.LigatureMode.Peek(),
		ShapeSnapping:     toolbarState.ShapeSnapping.Peek(),
		ZoomScale:         toolbarState.ZoomScale.Peek(),
		ZoomDwellDuration: toolbarState.ZoomDwellDuration(),
		HandwriteFontSize: toolbarState.HandwriteFontSize.Peek(),
		TextStyle:         handwrite.NormalizeStyle(toolbarState.TextStyle.Peek()),
		WhiteboardMode:    toolbarState.WhiteboardMode.Peek(),
		Locale:            toolbarState.Locale,
		SurfaceTheme:      surfaceSig,
		IsDark:            themeMgr.IsDark,
		OnDrawingChanged: func(drawing bool) {
			toolbarState.SetDrawing(drawing)
		},
		OnHistoryChanged: func(canUndo, canRedo bool) {
			toolbarState.SetHistoryState(canUndo, canRedo)
			if a.canvasCtrl != nil {
				toolbarState.CanRestore.Set(a.canvasCtrl.CanRestoreLastTransfers())
			}
		},
		OnZoomBoxChanged: func(open bool) {
			toolbarState.ZoomBoxOpen.Set(open)
		},
		OnZoomScaleChanged: func(scale float64) {
			toolbarState.SetZoomScale(scale)
		},
		OnZoomDwellChanged: func(d time.Duration) {
			if d > 0 {
				toolbarState.SetZoomDwellMs(float64(d / time.Millisecond))
			}
		},
		OnModeChanged: func(mode ink.ToolMode) {
			a.applyModeFromCanvas(mode)
		},
		OnTextInputEnded: func() {
			a.focusRoot()
		},
		OnTextStyleChanged: func(st handwrite.TextStyle) {
			toolbarState.SetTextStyle(string(st))
		},
		OnCursorWarp: func(canvasX, canvasY float64) bool {
			return a.warpCursor(canvasX, canvasY)
		},
	})

	a.updates = newUpdatePane(host)
	callbacks := uipkg.ToolbarCallbacks{
		OnLocaleChange: func(locale i18n.Locale) {
			a.canvasCtrl.SetLocale(locale)
		},
		OnModeChange: func(mode ink.ToolMode) {
			a.SetMode(mode)
		},
		OnColorChange: func(rgba uint32) {
			a.canvasCtrl.SetColor(rgba)
			if !toolbarState.SettingsOpen.Peek() && !toolbarState.PaletteOpen.Peek() {
				a.focusRoot()
			}
		},
		OnStrokeWidthChange: func(width float64) {
			a.canvasCtrl.SetBaseWidth(width)
		},
		OnThinningChange: func(thinning float64) {
			a.canvasCtrl.SetThinning(thinning)
		},
		OnSmoothingChange: func(smoothing float64, _ ink.OneEuroConfig) {
			a.canvasCtrl.SetSmoothing(smoothing)
		},
		OnSniperSlowdownChange: func(enabled bool) {
			a.canvasCtrl.SetSniperSlowdown(enabled)
		},
		OnPrecisionScaleChange: func(scale float64) {
			a.canvasCtrl.SetPrecisionScale(scale)
		},
		OnBeautifyChange: func(enabled bool) {
			a.canvasCtrl.SetBeautifyEnabled(enabled)
		},
		OnPredictionChange: func(enabled bool) {
			a.canvasCtrl.SetPredictionEnabled(enabled)
		},
		OnRawMouseChange:   a.applyRawMouse,
		OnContinuousChange: a.SetContinuousMode,
		OnManualTransfersChange: func(manual bool) {
			a.canvasCtrl.SetManualTransfers(manual)
			a.focusRoot()
		},
		OnRestoreTransfers: func() {
			a.canvasCtrl.RestoreLastTransfers()
			a.focusRoot()
		},
		OnSpringChange: a.canvasCtrl.SetSpringEnabled,
		OnLigatureModeChange: func(enabled bool) {
			a.canvasCtrl.SetLigatureMode(enabled)
		},
		OnZoomScaleChange: func(scale float64) {
			a.canvasCtrl.SetZoomScale(scale)
		},
		OnZoomDwellChange: func(dwell time.Duration) {
			a.canvasCtrl.SetZoomDwellDuration(dwell)
		},
		OnHoldToDrawChange: func(enabled bool) {
			a.canvasCtrl.SetHoldToDraw(enabled)
		},
		OnHoldKeyChange: func(key ink.HoldKey) {
			a.canvasCtrl.SetHoldKey(key)
		},
		OnShapeSnappingChange: func(enabled bool) {
			a.canvasCtrl.SetShapeSnapping(enabled)
		},
		OnHandwriteFontSizeChange: func(size float64) {
			a.canvasCtrl.SetHandwriteFontSize(size)
		},
		OnTextStyleChange: func(st string) {
			a.canvasCtrl.SetTextStyle(handwrite.NormalizeStyle(st))
		},
		OnTouchpadEnabledChange: func(enabled bool) {
			a.applyTouchpadEnabled(enabled)
		},
		OnTouchpadTargetChange: func(target string) {
			a.applyTouchpadTarget(target)
		},
		OnTouchpadSuppressMouseChange: func(suppress bool) {
			a.applyTouchpadSuppressMouse(suppress)
		},
		OnThemeChange: func(mode uipkg.ThemeMode, _ bool) {
			a.applyThemeMode(mode)
		},
		OnSurfaceChange: func(surface uipkg.SurfaceTheme) {
			a.SetSurfaceTheme(surface)
		},
		OnWhiteboardModeChange: func(enabled bool) {
			a.SetWhiteboardMode(enabled)
		},
		OnToggleZoomBox: func() {
			a.ToggleZoomBox()
		},
		OnUndo: func() {
			a.canvasCtrl.Undo()
			a.focusRoot()
		},
		OnRedo: func() {
			a.canvasCtrl.Redo()
			a.focusRoot()
		},
		OnClear: func() {
			a.canvasCtrl.Clear()
			a.focusRoot()
		},
		OnMinimize: func() {
			a.Minimize()
		},
		OnQuit: func() {
			a.Quit()
		},
		OnDockChange: func(_ uipkg.DockEdge, _ ui.Point) {
			a.OnToolbarBoundsChanged()
		},
		OnBoundsChange: func() {
			a.OnToolbarBoundsChanged()
		},
	}
	if a.updates != nil {
		callbacks.RenderUpdates = a.updates.Render
	}
	a.toolbar = uipkg.NewToolbar(themeMgr, toolbarState, callbacks)

	// Keep canvas backdrop and floating overlays synced whenever theme mode or
	// MIT surface theme (平白 / 液态玻璃) changes.
	themeMgr.OnChange(func(_ uipkg.ThemeMode, _ bool) {
		a.canvasCtrl.Repaint()
	})
	themeMgr.OnSurfaceChange(func(surface uipkg.SurfaceTheme) {
		toolbarState.SetSurface(surface)
		a.canvasCtrl.SetSurfaceTheme(surface.RecipeID())
	})

	// Seed initial display geometry if a host is attached.
	if host != nil {
		disp := a.resolveCursorDisplay()
		a.activeDisplay = disp
		a.canvasCtrl.SetDisplaySize(disp.Bounds.Width, disp.Bounds.Height, disp.ScaleFactor)
	}

	return a
}

// resolveCursorDisplay queries the monitor currently under the OS cursor
// (Spec §3.2: DisplayNearestPoint(CursorScreenPoint())) with a safe fallback.
func (a *AppController) resolveCursorDisplay() mygo.Display {
	if a.host == nil {
		return NormalizeDisplay(mygo.Display{}, mygo.Display{})
	}
	pt := a.host.CursorScreenPoint()
	disp := a.host.DisplayNearestPoint(pt)
	return NormalizeDisplay(disp, a.host.PrimaryDisplay())
}

// SyncToCursorDisplay aligns the overlay window and offscreen GPU canvas to
// whichever display currently holds the mouse cursor, adapting to its DPI scale.
func (a *AppController) SyncToCursorDisplay() mygo.Display {
	disp := a.resolveCursorDisplay()
	a.mu.Lock()
	a.activeDisplay = disp
	a.mu.Unlock()

	if a.host != nil {
		a.host.SetBounds(disp.Bounds)
	}
	a.canvasCtrl.SetDisplaySize(disp.Bounds.Width, disp.Bounds.Height, disp.ScaleFactor)
	return disp
}

// RegisterGlobalShortcuts binds the default global hotkeys (`Alt+D`, `Ctrl+Shift+D`)
// to toggle between Pass-through Mode and Draw Mode. Returns the list of registered
// accelerators and an error only if none could be registered.
func (a *AppController) RegisterGlobalShortcuts() ([]string, error) {
	if a.host == nil {
		return nil, nil
	}
	var registered []string
	var lastErr error
	for _, acc := range DefaultGlobalShortcuts {
		shortcut := acc
		err := a.host.RegisterGlobalShortcut(shortcut, func() {
			a.TogglePassThrough()
		})
		if err != nil {
			lastErr = err
			log.Printf("deziro-canvas: global shortcut %q unavailable: %v", shortcut, err)
			continue
		}
		registered = append(registered, shortcut)
	}
	if len(registered) == 0 && lastErr != nil {
		return nil, fmt.Errorf("register global shortcuts: %w", lastErr)
	}
	return registered, nil
}

// TogglePassThrough toggles between Pass-through Mode and the last active Draw Mode
// (defaulting to Pen), following the presenter's cursor across monitors and DPIs.
func (a *AppController) TogglePassThrough() ink.ToolMode {
	if a.toolbarState.Mode.Peek() == ink.ToolPassThrough {
		next := a.toolbarState.LastDrawMode.Peek()
		if next == ink.ToolPassThrough {
			next = ink.ToolPen
		}
		a.SetMode(next)
		return next
	}
	a.SetMode(ink.ToolPassThrough)
	return ink.ToolPassThrough
}

// SetMode switches the active ToolMode across ToolbarState, Canvas Controller,
// and the OS window pass-through state (`SetIgnoreMouseEvents`).
func (a *AppController) SetMode(mode ink.ToolMode) {
	a.mu.Lock()
	if a.syncingMode {
		a.mu.Unlock()
		return
	}
	a.syncingMode = true
	a.mu.Unlock()

	defer func() {
		a.mu.Lock()
		a.syncingMode = false
		a.mu.Unlock()
	}()

	wasPassThrough := a.toolbarState.Mode.Peek() == ink.ToolPassThrough
	a.toolbarState.SetMode(mode)
	a.canvasCtrl.SetMode(mode)

	if mode == ink.ToolPassThrough {
		a.toolbarState.SettingsOpen.Set(false)
		a.toolbarState.PaletteOpen.Set(false)
		a.canvasCtrl.CancelTouchpad()
		a.canvasCtrl.HandleFocusLost()
		a.syncTouchpadCaptureState()
		a.syncWindowInputRegion(true)
		return
	}

	// Entering or switching within Draw Mode: follow cursor display & enable input.
	if wasPassThrough || a.isHidden() {
		a.SyncToCursorDisplay()
	}
	if mode == ink.ToolText {
		a.canvasCtrl.CancelTouchpad()
	}
	a.syncTouchpadCaptureState()
	if a.host != nil {
		a.mu.Lock()
		a.hidden = false
		a.mu.Unlock()
		a.syncWindowInputRegion(true)
		a.host.ShowInactive()
		a.focusRoot()
	}
}

// passThroughHitPadDIP adds a small forgiving margin around the floating
// toolbar and popovers in Pass-through Mode so rounded borders and shadows
// reliably capture pointer hover and clicks without intercepting the canvas.
const passThroughHitPadDIP = 4.0

// passThroughInputRegion builds the non-nil list of window-local DIP rectangles
// that should continue receiving mouse events in Pass-through Mode (floating
// toolbar capsule + any open Settings/Palette popover). Everything outside
// these rectangles passes clicks, drags, and scroll events straight through to
// the underlying desktop/PPT/browser via MyGo's native Window.SetInputRegion.
func (a *AppController) passThroughInputRegion() []mygo.Rectangle {
	raw := a.toolbar.InteractiveRects()
	rects := make([]mygo.Rectangle, 0, len(raw))

	a.mu.Lock()
	dispW := a.activeDisplay.Bounds.Width
	dispH := a.activeDisplay.Bounds.Height
	a.mu.Unlock()

	for _, r := range raw {
		if r.W <= 0 || r.H <= 0 {
			continue
		}
		x0 := int(math.Floor(float64(r.X) - passThroughHitPadDIP))
		y0 := int(math.Floor(float64(r.Y) - passThroughHitPadDIP))
		x1 := int(math.Ceil(float64(r.X+r.W) + passThroughHitPadDIP))
		y1 := int(math.Ceil(float64(r.Y+r.H) + passThroughHitPadDIP))
		if x0 < 0 {
			x0 = 0
		}
		if y0 < 0 {
			y0 = 0
		}
		if dispW > 0 && x1 > dispW {
			x1 = dispW
		}
		if dispH > 0 && y1 > dispH {
			y1 = dispH
		}
		if x1 > x0 && y1 > y0 {
			rects = append(rects, mygo.Rectangle{
				X:      x0,
				Y:      y0,
				Width:  x1 - x0,
				Height: y1 - y0,
			})
		}
	}
	return rects
}

// syncWindowInputRegion reconciles OS-level mouse pass-through with the active
// mode:
//   - Hidden (Minimized): full window ignores mouse events (`SetIgnoreMouseEvents(true)`).
//   - Draw Mode: full transparent overlay accepts input (`SetInputRegion(nil)`, `SetIgnoreMouseEvents(false)`).
//   - Pass-through Mode: transparent canvas passes clicks through to underlying
//     apps while keeping the floating toolbar & open popovers clickable via
//     `SetInputRegion(toolbarRects)` + `SetIgnoreMouseEvents(false)`.
func (a *AppController) syncWindowInputRegion(force bool) {
	if a.host == nil {
		return
	}

	var wantIgnore bool
	var wantRegion []mygo.Rectangle
	switch {
	case a.isHidden():
		wantIgnore = true
		wantRegion = nil
	case a.toolbarState.Mode.Peek() == ink.ToolPassThrough:
		wantIgnore = false
		wantRegion = a.passThroughInputRegion()
	default:
		wantIgnore = false
		wantRegion = nil
	}

	a.regionMu.Lock()
	wasApplied := a.hasAppliedRegion
	wasIgnore := a.appliedIgnoreMouse
	same := wasApplied &&
		wasIgnore == wantIgnore &&
		(a.appliedInputRegion == nil) == (wantRegion == nil) &&
		slices.Equal(a.appliedInputRegion, wantRegion)
	if !force && same {
		a.regionMu.Unlock()
		return
	}
	a.hasAppliedRegion = true
	a.appliedIgnoreMouse = wantIgnore
	if wantRegion == nil {
		a.appliedInputRegion = nil
	} else {
		a.appliedInputRegion = slices.Clone(wantRegion)
	}
	a.regionMu.Unlock()

	if wantIgnore {
		a.host.SetInputRegion(nil)
		a.host.SetIgnoreMouseEvents(true)
		return
	}
	// Apply InputRegion before clearing IgnoreMouseEvents so there is never a
	// frame where the whole window blocks clicks when transitioning from full
	// ignore (e.g. --passthrough startup or Minimize) into selective Pass-through Mode.
	// Skip redundant SetIgnoreMouseEvents(false) calls so Windows never double-toggles
	// WS_EX_TRANSPARENT when only toolbar/popover bounds move.
	a.host.SetInputRegion(wantRegion)
	if !wasApplied || wasIgnore != wantIgnore {
		a.host.SetIgnoreMouseEvents(false)
	}
}

// OnToolbarBoundsChanged refreshes the OS input region whenever the floating
// toolbar moves, resizes, or opens/closes a popover while in Pass-through Mode.
func (a *AppController) OnToolbarBoundsChanged() {
	if a.toolbarState.Mode.Peek() == ink.ToolPassThrough && !a.isHidden() {
		a.syncWindowInputRegion(false)
	}
}

func (a *AppController) applyModeFromCanvas(mode ink.ToolMode) {
	a.mu.Lock()
	syncing := a.syncingMode
	a.mu.Unlock()
	if syncing {
		return
	}
	a.SetMode(mode)
}

// SetWhiteboardMode toggles the opaque Whiteboard / Blackboard backdrop.
// Enabling Whiteboard while in Pass-through Mode automatically returns to the
// last active Draw Mode (clearing SetInputRegion) so the presenter can draw
// immediately on the whiteboard.
func (a *AppController) SetWhiteboardMode(enabled bool) {
	a.toolbarState.SetWhiteboardMode(enabled)
	a.canvasCtrl.SetWhiteboardMode(enabled)
	if enabled && a.toolbarState.Mode.Peek() == ink.ToolPassThrough {
		next := a.toolbarState.LastDrawMode.Peek()
		if next == ink.ToolPassThrough {
			next = ink.ToolPen
		}
		a.SetMode(next)
		return
	}
	if !a.toolbarState.SettingsOpen.Peek() &&
		!a.toolbarState.PaletteOpen.Peek() &&
		a.toolbarState.Mode.Peek() != ink.ToolPassThrough {
		a.focusRoot()
	}
}

// ToggleWhiteboardMode toggles between Transparent overlay and opaque
// Whiteboard / Blackboard backdrop, returning the new active state.
func (a *AppController) ToggleWhiteboardMode() bool {
	next := !a.toolbarState.WhiteboardMode.Peek()
	a.SetWhiteboardMode(next)
	return next
}

// ToggleZoomBox opens or closes the 2.5x Local Zoom Box. Opening it from
// Pass-through Mode automatically enters Pen Draw Mode so the user can write immediately.
func (a *AppController) ToggleZoomBox() {
	if !a.canvasCtrl.ZoomBoxOpen() && a.toolbarState.Mode.Peek() == ink.ToolPassThrough {
		a.SetMode(ink.ToolPen)
	}
	a.canvasCtrl.ToggleZoomBox()
	if a.canvasCtrl.ZoomBoxOpen() {
		a.focusRoot()
	}
}

// SetContinuousMode activates the pen and keeps the toolbar and both
// writing surfaces in sync. Disabling it leaves ordinary pen input intact.
func (a *AppController) SetContinuousMode(enabled bool) {
	if enabled && a.toolbarState.Mode.Peek() != ink.ToolPen {
		a.SetMode(ink.ToolPen)
	}
	a.toolbarState.WritingDemo.Set(false)
	a.toolbarState.ContinuousMode.Set(enabled)
	a.canvasCtrl.SetContinuousMode(enabled)
	if !a.toolbarState.SettingsOpen.Peek() {
		a.focusRoot()
	}
}

// SetLocale switches the shared UI language across Toolbar, Settings, and ZoomBox.
func (a *AppController) SetLocale(locale i18n.Locale) {
	norm := i18n.ParseLocale(string(locale))
	a.toolbarState.SetLocale(norm)
	a.canvasCtrl.SetLocale(norm)
}

// SetSurfaceTheme switches the live deziro-ui v0.8.1 surface theme
// (FlatWhite / 平白 or Liquid Glass / 液态玻璃) across Toolbar, Settings,
// Palette, ZoomBox, and inline text input while keeping the overlay root transparent.
func (a *AppController) SetSurfaceTheme(surface uipkg.SurfaceTheme) {
	norm := uipkg.NormalizeSurfaceTheme(string(surface))
	a.toolbarState.SetSurface(norm)
	a.themeMgr.SetSurface(norm)
	a.canvasCtrl.SetSurfaceTheme(norm.RecipeID())
	a.applyContextTheme()
}

// OnSystemThemeUpdated refreshes deziro-ui theme tokens whenever the OS switches
// between Light and Dark appearance.
func (a *AppController) OnSystemThemeUpdated(dark bool) {
	a.themeMgr.SetSystemDark(dark)
	a.applyContextTheme()
}

func (a *AppController) applyThemeMode(mode uipkg.ThemeMode) {
	if a.host != nil {
		switch mode {
		case uipkg.ThemeLight:
			a.host.SetThemeSource(mygo.ThemeLight)
		case uipkg.ThemeDark:
			a.host.SetThemeSource(mygo.ThemeDark)
		default:
			a.host.SetThemeSource(mygo.ThemeSystem)
		}
	}
	a.applyContextTheme()
}

func (a *AppController) applyContextTheme() {
	a.mu.Lock()
	ctx := a.uiCtx
	a.mu.Unlock()
	if ctx == nil {
		return
	}
	if a.host != nil {
		a.host.Update(func() {
			a.themeMgr.ApplyContext(ctx)
		})
		return
	}
	a.themeMgr.ApplyContext(ctx)
}

// OnDisplaysChanged updates the overlay geometry and offscreen DPI canvas when
// monitors are plugged/unplugged or DPI scaling changes.
func (a *AppController) OnDisplaysChanged() {
	if a.host == nil {
		return
	}
	a.SyncToCursorDisplay()
}

// OnWindowBlur releases any held Hold-to-Draw keys/mouse buttons cleanly, and
// dismisses open toolbar popovers in Pass-through Mode when the user clicks
// back into an underlying application.
func (a *AppController) OnWindowBlur() {
	a.canvasCtrl.HandleFocusLost()
	if a.toolbarState.Mode.Peek() == ink.ToolPassThrough {
		if a.toolbarState.SettingsOpen.Peek() {
			a.toolbarState.SettingsOpen.Set(false)
		}
		if a.toolbarState.PaletteOpen.Peek() {
			a.toolbarState.PaletteOpen.Set(false)
		}
	}
}

// Minimize switches cleanly back to Pass-through Mode and hides the overlay until
// the presenter reactivates it with the global hotkey (Alt+D / Ctrl+Shift+D).
func (a *AppController) Minimize() {
	a.mu.Lock()
	a.hidden = true
	a.mu.Unlock()
	a.SetMode(ink.ToolPassThrough)
	a.syncWindowInputRegion(true)
	if a.host != nil {
		a.host.Hide()
	}
}

func (a *AppController) attachMouse(source ink.RelativeMouse) {
	a.mouse = source
	a.toolbarState.RawMouseAvailable.Set(source != nil)
	a.applyRawMouse(a.toolbarState.RawMouseEnabled.Peek(), a.toolbarState.MouseGain.Peek())
}

func (a *AppController) applyRawMouse(enabled bool, gain float64) {
	source := a.mouse
	if !enabled {
		source = nil
	}
	a.canvasCtrl.SetRelativeMouse(source, gain)
}

// AttachTouchpad connects and starts a Precision Touchpad HID reader, syncing
// its availability and configuration with ToolbarState and routing HID samples
// onto the UI thread into canvas.Controller.
func (a *AppController) AttachTouchpad(dev touchpadDevice) error {
	a.CloseTouchpad()
	if dev == nil {
		a.toolbarState.SetTouchpadAvailable(false)
		return nil
	}

	dev.SetTarget(touchpad.ParseMappingTarget(a.toolbarState.TouchpadTarget.Peek()))
	dev.SetSuppressMouseWhileContact(a.toolbarState.TouchpadSuppressMouse.Peek())
	dev.SetPreserveAspect(true)
	dev.SetOnSample(func(s touchpad.Sample) {
		a.handleTouchpadSampleAsync(s)
	})

	a.mu.Lock()
	a.touchpad = dev
	a.mu.Unlock()

	if err := dev.Start(); err != nil {
		a.toolbarState.SetTouchpadAvailable(false)
		a.syncTouchpadCaptureState()
		return err
	}

	a.toolbarState.SetTouchpadAvailable(dev.Available())
	a.syncTouchpadCaptureState()
	return nil
}

// CloseTouchpad cleanly stops and closes any attached Precision Touchpad reader
// (guaranteed to unhook WH_MOUSE_LL on Windows).
func (a *AppController) CloseTouchpad() {
	a.mu.Lock()
	dev := a.touchpad
	a.touchpad = nil
	a.mu.Unlock()
	if dev != nil {
		dev.SetEnabled(false)
		_ = dev.Close()
	}
}

func (a *AppController) applyTouchpadEnabled(enabled bool) {
	a.toolbarState.SetTouchpadEnabled(enabled)
	if !enabled {
		a.canvasCtrl.CancelTouchpad()
	}
	a.syncTouchpadCaptureState()
}

func (a *AppController) applyTouchpadTarget(target string) {
	norm := uipkg.NormalizeTouchpadTarget(target)
	a.toolbarState.SetTouchpadTarget(norm)
	a.mu.Lock()
	dev := a.touchpad
	a.mu.Unlock()
	if dev != nil {
		dev.SetTarget(touchpad.ParseMappingTarget(norm))
	}
}

func (a *AppController) applyTouchpadSuppressMouse(suppress bool) {
	a.toolbarState.SetTouchpadSuppressMouse(suppress)
	a.mu.Lock()
	dev := a.touchpad
	a.mu.Unlock()
	if dev != nil {
		dev.SetSuppressMouseWhileContact(suppress)
	}
}

// syncTouchpadCaptureState keeps the Precision Touchpad reader enabled ONLY
// when the user enabled it, a touchpad is available, and the app is in an
// active drawing/eraser mode (auto-pausing in Pass-through and ToolText modes
// so normal cursor navigation and text placement are never intercepted).
func (a *AppController) syncTouchpadCaptureState() {
	a.mu.Lock()
	dev := a.touchpad
	a.mu.Unlock()
	if dev == nil {
		return
	}
	mode := a.toolbarState.Mode.Peek()
	active := a.toolbarState.TouchpadEnabled.Peek() &&
		dev.Available() &&
		mode != ink.ToolPassThrough &&
		mode != ink.ToolText
	dev.SetEnabled(active)
}

func (a *AppController) handleTouchpadSampleAsync(sample touchpad.Sample) {
	a.mu.Lock()
	ctx := a.uiCtx
	dev := a.touchpad
	a.mu.Unlock()
	if dev == nil {
		return
	}
	info := dev.DeviceInfo()
	dispatch := func() {
		if a.toolbarState.Mode.Peek() == ink.ToolPassThrough {
			return
		}
		target := touchpad.ParseMappingTarget(a.toolbarState.TouchpadTarget.Peek())
		a.canvasCtrl.HandleTouchpadSample(sample, info, target, true)
	}
	if ctx != nil {
		ctx.Post(dispatch)
		return
	}
	if a.host != nil {
		a.host.Update(dispatch)
		return
	}
	dispatch()
}

// Quit unregisters global shortcuts, closes touchpad hooks, releases active
// strokes, and terminates the app.
func (a *AppController) Quit() {
	a.closeUpdates()
	a.CloseTouchpad()
	a.canvasCtrl.CancelTouchpad()
	a.canvasCtrl.HandleFocusLost()
	if a.host != nil {
		a.host.UnregisterAllShortcuts()
		a.host.Quit()
	}
}

func (a *AppController) isHidden() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.hidden
}

func (a *AppController) warpCursor(canvasX, canvasY float64) bool {
	if a.host == nil {
		return false
	}
	a.mu.Lock()
	scale := a.activeDisplay.ScaleFactor
	a.mu.Unlock()
	if scale <= 0 {
		scale = 1.0
	}
	return a.host.WarpCursor(canvasX, canvasY, scale)
}

func (a *AppController) focusRoot() {
	a.mu.Lock()
	root := a.rootEl
	a.mu.Unlock()
	if !root.Valid() {
		return
	}
	if a.host != nil {
		a.host.Update(func() {
			if root.Valid() {
				root.Focus()
			}
		})
		return
	}
	root.Focus()
}

// HandleKeyDown routes in-window keyboard shortcuts (`B`, `T`, `Tab`, `Ctrl+Z`, `Ctrl+Y`,
// `Ctrl+Shift+Z`, `Ctrl+Del`) and delegates Hold-to-Draw (`Space`/`Z`) and ZoomBox
// (`Enter`/`Esc`) keys to the canvas controller. While inline handwritten text
// input is active (`IsTypingText()`), all keys pass through untouched so native
// Windows IME and text editing work cleanly without interference.
func (a *AppController) HandleKeyDown(e ui.KeyEvent) bool {
	if a.canvasCtrl.IsTypingText() {
		return false
	}

	key := e.Key
	if key == ui.KeyUnknown {
		key = e.Physical
	}
	mods := e.Mods
	primaryMod := (mods&ui.Ctrl != 0) || (mods&ui.Cmd != 0)
	hasAlt := mods&ui.Alt != 0
	hasShift := mods&ui.Shift != 0

	// Undo / Redo / Clear shortcuts.
	if primaryMod && !hasAlt {
		switch key {
		case ui.KeyZ:
			if hasShift {
				a.canvasCtrl.Redo()
			} else {
				a.canvasCtrl.Undo()
			}
			return true
		case ui.KeyY:
			if !hasShift {
				a.canvasCtrl.Redo()
				return true
			}
		case ui.KeyDelete:
			if !hasShift {
				a.canvasCtrl.Clear()
				return true
			}
		}
	}

	// Escape closes open popovers or ZoomBox first, and in Draw Mode always
	// consumes Escape so MyGo's default focus-clear (setFocus(0)) cannot disable
	// Hold-to-Draw (Space/Z) or Tab shortcuts.
	if key == ui.KeyEscape && mods == 0 {
		if a.toolbarState.SettingsOpen.Peek() || a.toolbarState.PaletteOpen.Peek() {
			a.toolbarState.SettingsOpen.Set(false)
			a.toolbarState.PaletteOpen.Set(false)
			a.focusRoot()
			return true
		}
		if a.toolbarState.WritingDemo.Peek() {
			a.toolbarState.WritingDemo.Set(false)
			a.focusRoot()
			return true
		}
		if a.canvasCtrl.ZoomBoxOpen() {
			handled := a.canvasCtrl.HandleKeyDown(e)
			a.focusRoot()
			return handled || true
		}
		if a.toolbarState.Mode.Peek() != ink.ToolPassThrough {
			a.focusRoot()
			return true
		}
	}

	// Tab toggles the 2.5x Local Zoom Box (unless a toolbar popover is open for focus navigation).
	if key == ui.KeyTab && mods == 0 && !e.Repeat {
		if !a.toolbarState.SettingsOpen.Peek() && !a.toolbarState.PaletteOpen.Peek() {
			a.ToggleZoomBox()
			return true
		}
	}

	if key == ui.KeyBackspace && mods == 0 && !e.Repeat &&
		a.toolbarState.Mode.Peek() == ink.ToolPen && a.toolbarState.ContinuousMode.Peek() &&
		!a.toolbarState.SettingsOpen.Peek() && !a.toolbarState.PaletteOpen.Peek() {
		return a.canvasCtrl.RestoreLastTransfers()
	}

	if key == ui.KeyR && mods == 0 && !e.Repeat &&
		!a.toolbarState.SettingsOpen.Peek() && !a.toolbarState.PaletteOpen.Peek() {
		return a.canvasCtrl.ToggleStraightening()
	}

	if key == ui.KeyC && mods == 0 && !e.Repeat &&
		a.toolbarState.Mode.Peek() != ink.ToolPassThrough &&
		!a.toolbarState.SettingsOpen.Peek() && !a.toolbarState.PaletteOpen.Peek() {
		a.SetContinuousMode(a.toolbarState.Mode.Peek() != ink.ToolPen || !a.toolbarState.ContinuousMode.Peek())
		return true
	}

	// B toggles Whiteboard / Transparent backdrop when in Draw Mode.
	if key == ui.KeyB && mods == 0 && !e.Repeat {
		if a.toolbarState.Mode.Peek() != ink.ToolPassThrough &&
			!a.toolbarState.SettingsOpen.Peek() &&
			!a.toolbarState.PaletteOpen.Peek() {
			a.ToggleWhiteboardMode()
			return true
		}
	}

	// T switches to Realistic Handwritten Text Quick-Type mode when in Draw Mode.
	if key == ui.KeyT && mods == 0 && !e.Repeat {
		if a.toolbarState.Mode.Peek() != ink.ToolPassThrough &&
			!a.toolbarState.SettingsOpen.Peek() &&
			!a.toolbarState.PaletteOpen.Peek() {
			a.SetMode(ink.ToolText)
			return true
		}
	}

	return a.canvasCtrl.HandleKeyDown(e)
}

// HandleKeyUp delegates key release events for Hold-to-Draw pen-up, passing
// through untouched while inline handwritten text input is active.
func (a *AppController) HandleKeyUp(e ui.KeyEvent) bool {
	if a.canvasCtrl.IsTypingText() {
		return false
	}
	return a.canvasCtrl.HandleKeyUp(e)
}

// Mount builds the full-screen MyGo Native UI tree inside ui.View:
//   - Bottom Z-layer: Dual-layer GPU Canvas (Static ui.Canvas + Active Box) + 2.5x ZoomBox card
//   - Top Z-layer: Floating deziro-ui Toolbar + Settings & Palette Popovers
func (a *AppController) Mount(c *ui.Context) ui.Element {
	a.mu.Lock()
	a.uiCtx = c
	a.mu.Unlock()

	a.themeMgr.ApplyContext(c)
	// Guarantee MyGo's implicit window root never paints an opaque theme
	// backdrop over the DirectComposition transparent overlay.
	c.Root().Style(style.Background(style.Transparent))

	// Window-level fallback shortcuts ensure Ctrl+Z / Ctrl+Y / Ctrl+Del still work
	// even if focus sits outside the root element, while staying out of the way
	// during inline handwritten text editing.
	ui.Shortcut(ui.Cmd, ui.KeyZ, func() {
		if !a.canvasCtrl.IsTypingText() {
			a.canvasCtrl.Undo()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyY, func() {
		if !a.canvasCtrl.IsTypingText() {
			a.canvasCtrl.Redo()
		}
	})
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ, func() {
		if !a.canvasCtrl.IsTypingText() {
			a.canvasCtrl.Redo()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyDelete, func() {
		if !a.canvasCtrl.IsTypingText() {
			a.canvasCtrl.Clear()
		}
	})

	root := ui.ZStack().
		Focusable().
		FocusRing(false).
		Style(
			style.Size(style.Fill, style.Fill),
			style.Background(style.Transparent),
		).
		OnKey(a.HandleKeyDown).
		OnKeyUp(a.HandleKeyUp).
		Children(func() {
			a.canvasCtrl.Mount(c)
			a.toolbar.Mount(c)
		})

	a.mu.Lock()
	a.rootEl = root
	a.mu.Unlock()

	// In Draw Mode (default startup), focus the root element immediately so
	// Hold-to-Draw (Space/Z) and Tab work from frame 1. In Pass-through Mode,
	// sync the floating toolbar's laid-out bounds into SetInputRegion once
	// the initial frame paints.
	if a.toolbarState.Mode.Peek() != ink.ToolPassThrough {
		root.Focus()
		if c != nil {
			c.Post(func() {
				if a.toolbarState.Mode.Peek() != ink.ToolPassThrough {
					a.focusRoot()
				}
			})
		}
	} else if c != nil {
		c.Post(a.OnToolbarBoundsChanged)
	}

	return root
}

// View returns the mygo.Content suitable for mygo.WindowOptions.Content.
func (a *AppController) View() *ui.Content {
	return ui.View(func() {
		a.Mount(ui.Current())
	})
}
