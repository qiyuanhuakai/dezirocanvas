package main

import (
	"errors"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/dezirocanvas/internal/canvas"
	"github.com/qiyuanhuakai/dezirocanvas/internal/handwrite"
	"github.com/qiyuanhuakai/dezirocanvas/internal/i18n"
	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
	"github.com/qiyuanhuakai/dezirocanvas/internal/touchpad"
	uipkg "github.com/qiyuanhuakai/dezirocanvas/internal/ui"
)

type fakeOverlayHost struct {
	mu sync.Mutex

	cursorPoint   mygo.Point
	primary       mygo.Display
	nearest       mygo.Display
	systemDark    bool
	themeSource   mygo.ThemeSource
	shortcuts     map[string]func()
	failShortcuts map[string]error

	bounds           mygo.Rectangle
	boundsCalls      int
	ignoreMouse      bool
	ignoreCalls      []bool
	inputRegion      []mygo.Rectangle
	inputRegionCalls [][]mygo.Rectangle
	showInactiveCnt  int
	hideCnt          int
	quitCnt          int
	unregisterCnt    int

	warpCursorOK bool
	warpCalls    []warpCall
}

type warpCall struct {
	x, y  float64
	scale float64
}

func newFakeHost() *fakeOverlayHost {
	primary := mygo.Display{
		ID:          1,
		Label:       "Primary",
		Bounds:      mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1080},
		WorkArea:    mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1040},
		ScaleFactor: 1.25,
		Primary:     true,
	}
	return &fakeOverlayHost{
		primary:       primary,
		nearest:       primary,
		ignoreMouse:   false,
		shortcuts:     make(map[string]func()),
		failShortcuts: make(map[string]error),
	}
}

func (f *fakeOverlayHost) CursorScreenPoint() mygo.Point {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cursorPoint
}

func (f *fakeOverlayHost) DisplayNearestPoint(_ mygo.Point) mygo.Display {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.nearest
}

func (f *fakeOverlayHost) PrimaryDisplay() mygo.Display {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.primary
}

func (f *fakeOverlayHost) SystemIsDark() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.systemDark
}

func (f *fakeOverlayHost) SetThemeSource(src mygo.ThemeSource) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.themeSource = src
}

func (f *fakeOverlayHost) RegisterGlobalShortcut(acc string, fn func()) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.failShortcuts[acc]; err != nil {
		return err
	}
	f.shortcuts[acc] = fn
	return nil
}

func (f *fakeOverlayHost) UnregisterAllShortcuts() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.unregisterCnt++
	clear(f.shortcuts)
}

func (f *fakeOverlayHost) SetBounds(r mygo.Rectangle) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.bounds = r
	f.boundsCalls++
}

func (f *fakeOverlayHost) SetIgnoreMouseEvents(ignore bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ignoreMouse = ignore
	f.ignoreCalls = append(f.ignoreCalls, ignore)
}

func (f *fakeOverlayHost) SetInputRegion(rects []mygo.Rectangle) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if rects == nil {
		f.inputRegion = nil
		f.inputRegionCalls = append(f.inputRegionCalls, nil)
		return
	}
	cp := make([]mygo.Rectangle, len(rects))
	copy(cp, rects)
	f.inputRegion = cp
	f.inputRegionCalls = append(f.inputRegionCalls, cp)
}

func (f *fakeOverlayHost) snapshotInputRegion() (ignore bool, region []mygo.Rectangle) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.inputRegion == nil {
		return f.ignoreMouse, nil
	}
	cp := make([]mygo.Rectangle, len(f.inputRegion))
	copy(cp, f.inputRegion)
	return f.ignoreMouse, cp
}

func (f *fakeOverlayHost) ShowInactive() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.showInactiveCnt++
}

func (f *fakeOverlayHost) Hide() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.hideCnt++
}

func (f *fakeOverlayHost) WarpCursor(canvasX, canvasY, scale float64) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.warpCalls = append(f.warpCalls, warpCall{x: canvasX, y: canvasY, scale: scale})
	return f.warpCursorOK
}

func (f *fakeOverlayHost) Update(fn func()) {
	if fn != nil {
		fn()
	}
}

func (f *fakeOverlayHost) Quit() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.quitCnt++
}

func TestBuildWindowOptionsSpecCompliance(t *testing.T) {
	disp := mygo.Display{
		ID:          2,
		Bounds:      mygo.Rectangle{X: 1920, Y: 0, Width: 2560, Height: 1440},
		ScaleFactor: 1.5,
	}
	opts := BuildWindowOptions(disp, nil)

	if !opts.Frameless {
		t.Fatal("expected Frameless=true")
	}
	if !opts.Transparent {
		t.Fatal("expected Transparent=true")
	}
	if !opts.AlwaysOnTop {
		t.Fatal("expected AlwaysOnTop=true")
	}
	if !opts.SkipTaskbar {
		t.Fatal("expected SkipTaskbar=true")
	}
	if !opts.Panel {
		t.Fatal("expected Panel=true (non-activating tool panel)")
	}
	if opts.IgnoreMouseEvents {
		t.Fatal("expected IgnoreMouseEvents=false by default (Draw Mode startup)")
	}
	if opts.BackgroundColor != "transparent" {
		t.Fatalf("expected transparent background, got %q", opts.BackgroundColor)
	}
	if opts.Position == nil || opts.Position.X != 1920 || opts.Position.Y != 0 {
		t.Fatalf("unexpected Position: %+v", opts.Position)
	}
	if opts.Width != 2560 || opts.Height != 1440 {
		t.Fatalf("unexpected size: %dx%d", opts.Width, opts.Height)
	}
}

func TestGlobalShortcutMultiScreenToggle(t *testing.T) {
	host := newFakeHost()
	app := NewAppController(host)

	registered, err := app.RegisterGlobalShortcuts()
	if err != nil {
		t.Fatalf("RegisterGlobalShortcuts failed: %v", err)
	}
	if len(registered) != 2 || registered[0] != "Alt+D" || registered[1] != "Ctrl+Shift+D" {
		t.Fatalf("unexpected registered shortcuts: %v", registered)
	}

	// Default startup is Draw Mode (ToolPen).
	if got := app.toolbarState.Mode.Peek(); got != ink.ToolPen {
		t.Fatalf("expected default startup ToolPen, got %v", got)
	}
	if got := app.canvasCtrl.Mode(); got != ink.ToolPen {
		t.Fatalf("expected default canvas ToolPen, got %v", got)
	}

	// Move presenter cursor onto secondary projector screen (different origin & 2.0x DPI).
	projector := mygo.Display{
		ID:          2,
		Label:       "Projector",
		Bounds:      mygo.Rectangle{X: 1920, Y: 0, Width: 1280, Height: 720},
		ScaleFactor: 2.0,
	}
	host.mu.Lock()
	host.cursorPoint = mygo.Point{X: 2200, Y: 360}
	host.nearest = projector
	altD := host.shortcuts["Alt+D"]
	host.mu.Unlock()

	// Press Alt+D from default Draw Mode -> enters Pass-through Mode.
	// Canvas passes mouse through via non-nil SetInputRegion while keeping
	// IgnoreMouseEvents=false so the floating toolbar remains clickable.
	altD()
	if got := app.toolbarState.Mode.Peek(); got != ink.ToolPassThrough {
		t.Fatalf("expected ToolPassThrough after first Alt+D, got %v", got)
	}
	if ignore, region := host.snapshotInputRegion(); ignore || region == nil {
		t.Fatalf("expected IgnoreMouseEvents=false + non-nil InputRegion in Pass-through Mode, got ignore=%v region=%#v", ignore, region)
	}

	// Press Alt+D again -> re-enters Draw Mode (Pen), snaps window to projector, disables pass-through.
	altD()

	if got := app.toolbarState.Mode.Peek(); got != ink.ToolPen {
		t.Fatalf("expected ToolPen after Alt+D, got %v", got)
	}
	if got := app.canvasCtrl.Mode(); got != ink.ToolPen {
		t.Fatalf("expected canvas ToolPen, got %v", got)
	}
	if ignore, region := host.snapshotInputRegion(); ignore || region != nil {
		t.Fatalf("expected IgnoreMouseEvents=false + nil InputRegion in Draw Mode, got ignore=%v region=%#v", ignore, region)
	}
	if host.bounds != projector.Bounds {
		t.Fatalf("expected window bounds %+v, got %+v", projector.Bounds, host.bounds)
	}
	if host.showInactiveCnt == 0 {
		t.Fatal("expected ShowInactive to be called on entering Draw Mode")
	}

	// Switch to Highlighter, then toggle back to Pass-through via Ctrl+Shift+D.
	app.SetMode(ink.ToolHighlighter)
	host.shortcuts["Ctrl+Shift+D"]()
	if got := app.toolbarState.Mode.Peek(); got != ink.ToolPassThrough {
		t.Fatalf("expected ToolPassThrough after toggle, got %v", got)
	}
	if ignore, region := host.snapshotInputRegion(); ignore || region == nil {
		t.Fatalf("expected IgnoreMouseEvents=false + non-nil InputRegion in Pass-through Mode, got ignore=%v region=%#v", ignore, region)
	}

	// Toggle back to Draw Mode -> should remember ToolHighlighter!
	altD()
	if got := app.toolbarState.Mode.Peek(); got != ink.ToolHighlighter {
		t.Fatalf("expected ToolHighlighter restored, got %v", got)
	}
}

func TestGlobalShortcutPartialFallback(t *testing.T) {
	host := newFakeHost()
	host.failShortcuts["Alt+D"] = errors.New("already registered")
	app := NewAppController(host)

	registered, err := app.RegisterGlobalShortcuts()
	if err != nil {
		t.Fatalf("expected fallback shortcut to succeed, got err: %v", err)
	}
	if len(registered) != 1 || registered[0] != "Ctrl+Shift+D" {
		t.Fatalf("expected Ctrl+Shift+D fallback, got %v", registered)
	}
}

func TestKeyboardShortcutsAndCanvasSync(t *testing.T) {
	host := newFakeHost()
	app := NewAppController(host)
	app.SetMode(ink.ToolPen)

	// Draw one stroke so Undo/Redo/Clear can be exercised.
	t0 := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	app.canvasCtrl.HandlePointerAt(ui.PointerPress, 100, 100, 0, t0)
	app.canvasCtrl.HandlePointerAt(ui.PointerMove, 200, 120, 0, t0.Add(16*time.Millisecond))
	app.canvasCtrl.HandlePointerAt(ui.PointerRelease, 250, 140, 0, t0.Add(32*time.Millisecond))

	if app.doc.Count() != 1 {
		t.Fatalf("expected 1 stroke, got %d", app.doc.Count())
	}
	if !app.toolbarState.CanUndo.Peek() {
		t.Fatal("expected toolbar CanUndo=true after stroke")
	}

	// Ctrl+Z -> Undo
	if !app.HandleKeyDown(ui.KeyEvent{Key: ui.KeyZ, Mods: ui.Ctrl}) {
		t.Fatal("expected Ctrl+Z handled")
	}
	if app.doc.Count() != 0 || !app.toolbarState.CanRedo.Peek() {
		t.Fatalf("expected undo to clear stroke and enable Redo (count=%d, canRedo=%v)", app.doc.Count(), app.toolbarState.CanRedo.Peek())
	}

	// Ctrl+Y -> Redo
	if !app.HandleKeyDown(ui.KeyEvent{Key: ui.KeyY, Mods: ui.Ctrl}) {
		t.Fatal("expected Ctrl+Y handled")
	}
	if app.doc.Count() != 1 {
		t.Fatalf("expected redo to restore stroke, count=%d", app.doc.Count())
	}

	// Ctrl+Del -> Clear
	if !app.HandleKeyDown(ui.KeyEvent{Key: ui.KeyDelete, Mods: ui.Ctrl}) {
		t.Fatal("expected Ctrl+Del handled")
	}
	if app.doc.Count() != 0 {
		t.Fatalf("expected clear to empty document, count=%d", app.doc.Count())
	}

	// Tab -> Toggle ZoomBox open and closed.
	if !app.HandleKeyDown(ui.KeyEvent{Key: ui.KeyTab}) {
		t.Fatal("expected Tab handled")
	}
	if !app.canvasCtrl.ZoomBoxOpen() || !app.toolbarState.ZoomBoxOpen.Peek() {
		t.Fatal("expected ZoomBox open after Tab")
	}
	if !app.HandleKeyDown(ui.KeyEvent{Key: ui.KeyTab}) {
		t.Fatal("expected second Tab handled")
	}
	if app.canvasCtrl.ZoomBoxOpen() || app.toolbarState.ZoomBoxOpen.Peek() {
		t.Fatal("expected ZoomBox closed after second Tab")
	}
}

func TestThemeMinimizeAndQuitWiring(t *testing.T) {
	host := newFakeHost()
	app := NewAppController(host)

	app.applyThemeMode(uipkg.ThemeDark)
	if host.themeSource != mygo.ThemeDark {
		t.Fatalf("expected ThemeDark forwarded to host, got %v", host.themeSource)
	}

	app.OnSystemThemeUpdated(true)
	if !app.themeMgr.IsDark() {
		t.Fatal("expected dark theme active")
	}

	app.SetMode(ink.ToolPen)
	app.Minimize()
	if app.toolbarState.Mode.Peek() != ink.ToolPassThrough {
		t.Fatal("expected Minimize to enter Pass-through")
	}
	if host.hideCnt != 1 || !host.ignoreMouse {
		t.Fatalf("expected Hide() + IgnoreMouseEvents(true), got hideCnt=%d ignore=%v", host.hideCnt, host.ignoreMouse)
	}

	app.Quit()
	if host.unregisterCnt == 0 || host.quitCnt != 1 {
		t.Fatalf("expected UnregisterAllShortcuts + Quit, got unreg=%d quit=%d", host.unregisterCnt, host.quitCnt)
	}
}

func TestFullIntegratedViewMountHeadless(t *testing.T) {
	host := newFakeHost()
	app := NewAppController(host)

	tester := ui.NewTester(func() {
		app.Mount(ui.Current())
	}, 1280, 720)
	defer tester.Close()

	// Verify integrated view mounts, switches mode, draws a stroke, opens ZoomBox, and switches theme cleanly.
	app.SetMode(ink.ToolPen)
	tester.Frame()
	tester.Drag(ui.Point{X: 200, Y: 250}, ui.Point{X: 380, Y: 310})
	tester.Frame()
	if app.doc.Count() == 0 {
		t.Fatal("expected integrated drag in Draw Mode to commit a stroke to ink.Document")
	}
	app.ToggleZoomBox()
	tester.Frame()
	app.OnSystemThemeUpdated(true)
	tester.Frame()
	if img := tester.Image(); img == nil || img.Bounds().Dx() != 1280 || img.Bounds().Dy() != 720 {
		t.Fatalf("unexpected rendered tester frame bounds: %v", img)
	}
}

func TestDrawModeDefaultStartupFocusAndEscapeRetention(t *testing.T) {
	host := newFakeHost()
	app := NewAppController(host)

	// Default startup is already Draw Mode (ToolPen) — DO NOT call SetMode before Mount!
	if got := app.toolbarState.Mode.Peek(); got != ink.ToolPen {
		t.Fatalf("expected default ToolPen before Mount, got %v", got)
	}
	if got := app.canvasCtrl.Mode(); got != ink.ToolPen {
		t.Fatalf("expected canvas ToolPen before Mount, got %v", got)
	}

	tester := ui.NewTester(func() {
		app.Mount(ui.Current())
	}, 1280, 720)
	defer tester.Close()
	tester.Frame()

	// 0. Hold-to-Draw via Space works IMMEDIATELY from frame 1 without extra clicks!
	tester.MoveTo(ui.Point{X: 220, Y: 240})
	tester.Frame()
	tester.KeyPress(0, ui.KeySpace)
	tester.Advance(16 * time.Millisecond)
	tester.MoveTo(ui.Point{X: 300, Y: 260})
	tester.Advance(16 * time.Millisecond)
	tester.MoveTo(ui.Point{X: 390, Y: 290})
	tester.Advance(16 * time.Millisecond)
	tester.KeyRelease(0, ui.KeySpace)
	tester.Frame()
	if app.doc.Count() != 1 {
		t.Fatalf("expected frame-1 Space Hold-to-Draw stroke on default startup, got %d", app.doc.Count())
	}

	// 1. Open Settings popover and verify Escape closes it while preserving root focus.
	app.toolbarState.SettingsOpen.Set(true)
	tester.Frame()
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if app.toolbarState.SettingsOpen.Peek() {
		t.Fatal("expected Escape to close Settings popover")
	}

	// 2. Press Escape again when popovers & ZoomBox are closed: root must keep focus
	// so Hold-to-Draw (Space) and Tab continue working.
	tester.Key(0, ui.KeyEscape)
	tester.Frame()

	// 3. Hold-to-Draw via Space + hover MoveTo (zero mouse press!) must commit a second stroke.
	tester.MoveTo(ui.Point{X: 260, Y: 330})
	tester.Frame()
	tester.KeyPress(0, ui.KeySpace)
	tester.Advance(16 * time.Millisecond)
	tester.MoveTo(ui.Point{X: 340, Y: 360})
	tester.Advance(16 * time.Millisecond)
	tester.MoveTo(ui.Point{X: 430, Y: 390})
	tester.Advance(16 * time.Millisecond)
	tester.KeyRelease(0, ui.KeySpace)
	tester.Frame()

	if app.doc.Count() != 2 {
		t.Fatalf("expected Space Hold-to-Draw stroke after Escape to commit 2nd stroke, got %d", app.doc.Count())
	}

	// 4. Tab must still open ZoomBox, and Escape closes ZoomBox without breaking focus.
	tester.Key(0, ui.KeyTab)
	tester.Frame()
	if !app.canvasCtrl.ZoomBoxOpen() {
		t.Fatal("expected Tab to open ZoomBox after Escape")
	}
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if app.canvasCtrl.ZoomBoxOpen() {
		t.Fatal("expected Escape to close ZoomBox")
	}
}

func TestDefaultsI18nThinningZoomRGBAndHandwritingFeelWiring(t *testing.T) {
	host := newFakeHost()
	app := NewAppController(host)

	// 1. Verify tuned defaults match across ToolbarState and Canvas Controller.
	if got := app.canvasCtrl.BaseWidth(); got != ink.DefaultPenWidth {
		t.Fatalf("expected default BaseWidth=%v, got %v", ink.DefaultPenWidth, got)
	}
	if got := app.canvasCtrl.Thinning(); got != ink.DefaultPenThinning {
		t.Fatalf("expected default Thinning=%v, got %v", ink.DefaultPenThinning, got)
	}
	if got := app.canvasCtrl.ZoomScale(); got != canvas.DefaultZoomScale {
		t.Fatalf("expected default ZoomScale=%v, got %v", canvas.DefaultZoomScale, got)
	}
	if got := app.canvasCtrl.ZoomDwellDuration(); got != canvas.DefaultZoomDwellDuration {
		t.Fatalf("expected default ZoomDwellDuration=%v, got %v", canvas.DefaultZoomDwellDuration, got)
	}
	if !app.canvasCtrl.SniperSlowdown() {
		t.Fatal("expected SniperSlowdown=true by default")
	}
	if got := app.canvasCtrl.PrecisionScale(); got != ink.DefaultPrecisionScale {
		t.Fatalf("expected default PrecisionScale=%v, got %v", ink.DefaultPrecisionScale, got)
	}
	if !app.canvasCtrl.BeautifyEnabled() {
		t.Fatal("expected BeautifyEnabled=true by default")
	}
	if !app.canvasCtrl.PredictionEnabled() {
		t.Fatal("expected PredictionEnabled=true by default")
	}
	if app.canvasCtrl.LigatureMode() || app.toolbarState.LigatureMode.Peek() {
		t.Fatal("expected LigatureMode=false by default (explicit opt-in)")
	}

	// 2. Verify shared reactive i18n locale signal between Toolbar/Settings and ZoomBox.
	if app.toolbarState.Locale != app.canvasCtrl.LocaleSignal() {
		t.Fatal("expected ToolbarState.Locale and canvasCtrl.LocaleSignal to share the same reactive signal")
	}
	if got := app.canvasCtrl.Locale(); got != i18n.LocaleZhCN {
		t.Fatalf("expected default locale zh-CN, got %v", got)
	}
	app.SetLocale(i18n.LocaleEn)
	if got := app.toolbarState.Locale.Peek(); got != i18n.LocaleEn {
		t.Fatalf("expected toolbar locale en, got %v", got)
	}
	if got := app.canvasCtrl.Locale(); got != i18n.LocaleEn {
		t.Fatalf("expected canvas locale en, got %v", got)
	}
	if got := app.canvasCtrl.ZoomBox().Locale(); got != i18n.LocaleEn {
		t.Fatalf("expected ZoomBox locale en, got %v", got)
	}
	app.SetLocale(i18n.LocaleEo)
	if got := app.canvasCtrl.ZoomBox().Locale(); got != i18n.LocaleEo {
		t.Fatalf("expected ZoomBox locale eo, got %v", got)
	}

	// 3. Verify RGB custom color picker state & OnColorChange sync.
	tester := ui.NewTester(func() {
		app.Mount(ui.Current())
	}, 1280, 720)
	defer tester.Close()
	tester.Frame()

	// Open Settings and exercise callbacks wired to canvasCtrl.
	app.toolbarState.SettingsOpen.Set(true)
	tester.Frame()

	// Exercise ZoomBox bidirectional scale sync (ZoomBox -> ToolbarState and Toolbar -> ZoomBox).
	app.canvasCtrl.SetZoomScale(3.5)
	if got := app.toolbarState.ZoomScale.Peek(); got != 3.5 {
		t.Fatalf("expected ZoomBox scale change to sync to ToolbarState (3.5), got %v", got)
	}
	app.canvasCtrl.SetZoomDwellDuration(2200 * time.Millisecond)
	if got := app.toolbarState.ZoomDwellMs.Peek(); got != 2200 {
		t.Fatalf("expected ZoomBox dwell change to sync to ToolbarState (2200ms), got %v", got)
	}

	// Exercise ToolbarSettings callbacks directly through UI controls in mounted view:
	// open Palette popover and verify RGB custom color sliders update active ink color.
	app.toolbarState.SettingsOpen.Set(false)
	app.toolbarState.PaletteOpen.Set(true)
	tester.Frame()

	customRGBA := app.toolbarState.SetRGB(0x12, 0xAB, 0xEF)
	app.canvasCtrl.SetColor(customRGBA)
	if got := app.canvasCtrl.Color(); got != 0x12ABEFff {
		t.Fatalf("expected canvas RGB color 0x12ABEFFF, got 0x%08X", got)
	}
	if app.toolbarState.ColorR.Peek() != 0x12 || app.toolbarState.ColorG.Peek() != 0xAB || app.toolbarState.ColorB.Peek() != 0xEF {
		t.Fatalf("expected RGB signals (18,171,239), got (%v,%v,%v)",
			app.toolbarState.ColorR.Peek(), app.toolbarState.ColorG.Peek(), app.toolbarState.ColorB.Peek())
	}

	// Verify live handwriting-feel & thinning setters propagate through Controller and ZoomBox.
	app.canvasCtrl.SetThinning(0.45)
	if got := app.canvasCtrl.Thinning(); got != 0.45 {
		t.Fatalf("expected Thinning=0.45, got %v", got)
	}
	app.canvasCtrl.SetSniperSlowdown(false)
	if app.canvasCtrl.SniperSlowdown() {
		t.Fatal("expected SniperSlowdown=false")
	}
	app.canvasCtrl.SetPrecisionScale(0.65)
	if got := app.canvasCtrl.PrecisionScale(); got != 0.65 {
		t.Fatalf("expected PrecisionScale=0.65, got %v", got)
	}
	app.canvasCtrl.SetBeautifyEnabled(false)
	if app.canvasCtrl.BeautifyEnabled() {
		t.Fatal("expected BeautifyEnabled=false")
	}
	app.canvasCtrl.SetPredictionEnabled(false)
	if app.canvasCtrl.PredictionEnabled() {
		t.Fatal("expected PredictionEnabled=false")
	}

	// Verify ZoomBox renders cleanly across all 3 locales in mounted view.
	app.toolbarState.PaletteOpen.Set(false)
	app.ToggleZoomBox()
	for _, loc := range i18n.SupportedLocales() {
		app.SetLocale(loc)
		tester.Frame()
	}
	if img := tester.Image(); img == nil || img.Bounds().Dx() != 1280 || img.Bounds().Dy() != 720 {
		t.Fatalf("unexpected rendered frame bounds across locales: %v", img)
	}
}

func TestSettingsAndPaletteUICallbacksEndToEnd(t *testing.T) {
	host := newFakeHost()
	app := NewAppController(host)

	tester := ui.NewTester(func() {
		app.Mount(ui.Current())
	}, 1280, 720)
	defer tester.Close()
	tester.Frame()

	// Open Settings via toolbar click (verifying toolbar is immediately clickable on default Draw Mode startup).
	if err := tester.Click(i18n.For(i18n.LocaleZhCN).SettingsLabel); err != nil {
		t.Fatalf("Click(Settings) on default Draw Mode startup: %v", err)
	}
	if !app.toolbarState.SettingsOpen.Peek() {
		t.Fatal("expected Settings popover open after toolbar click")
	}

	scrollSettings := func(dy float32) {
		rect, ok := tester.Find(i18n.For(app.toolbarState.Locale.Peek()).SettingsTitle)
		if !ok {
			t.Fatal("SettingsPopover header not found for scrolling")
		}
		center := ui.Point{
			X: rect.X + rect.W/2,
			Y: rect.Y + rect.H + 120,
		}
		tester.Scroll(center, 0, dy)
	}
	clickSettings := func(label string) error {
		if err := tester.Click(label); err == nil {
			return nil
		}
		scrollSettings(-4000)
		if err := tester.Click(label); err == nil {
			return nil
		}
		var lastErr error
		for i := 0; i < 30; i++ {
			scrollSettings(100)
			if err := tester.Click(label); err == nil {
				return nil
			} else {
				lastErr = err
			}
		}
		return lastErr
	}
	focusSettings := func(label string) error {
		if err := tester.Focus(label); err == nil {
			return nil
		}
		scrollSettings(-4000)
		if err := tester.Focus(label); err == nil {
			return nil
		}
		var lastErr error
		for i := 0; i < 30; i++ {
			scrollSettings(100)
			if err := tester.Focus(label); err == nil {
				return nil
			} else {
				lastErr = err
			}
		}
		return lastErr
	}

	// Scroll to Language selector at bottom of Settings popover and click English & Esperanto.
	if err := clickSettings("English"); err != nil {
		t.Fatalf("Click(English) in Settings: %v", err)
	}
	if got := app.canvasCtrl.Locale(); got != i18n.LocaleEn {
		t.Fatalf("expected clicking English to propagate to canvasCtrl, got %v", got)
	}
	if got := app.canvasCtrl.ZoomBox().Locale(); got != i18n.LocaleEn {
		t.Fatalf("expected clicking English to propagate to ZoomBox, got %v", got)
	}

	if err := clickSettings("Esperanto"); err != nil {
		t.Fatalf("Click(Esperanto) in Settings: %v", err)
	}
	if got := app.canvasCtrl.Locale(); got != i18n.LocaleEo {
		t.Fatalf("expected clicking Esperanto to propagate to canvasCtrl, got %v", got)
	}
	if got := app.canvasCtrl.ZoomBox().Locale(); got != i18n.LocaleEo {
		t.Fatalf("expected clicking Esperanto to propagate to ZoomBox, got %v", got)
	}

	// Switch back to English and scroll back to top to test sliders + handwriting-feel switches.
	if err := clickSettings("English"); err != nil {
		t.Fatalf("Click(English) second time: %v", err)
	}

	// Pressure Thinning slider -> OnThinningChange -> canvasCtrl.Thinning()
	if err := focusSettings("Pressure Thinning Slider"); err != nil {
		t.Fatalf("Focus(Pressure Thinning Slider): %v", err)
	}
	tester.Key(0, ui.KeyRight)
	if got := app.canvasCtrl.Thinning(); got <= ink.DefaultPenThinning {
		t.Fatalf("expected Thinning slider step to update canvasCtrl.Thinning() > %v, got %v", ink.DefaultPenThinning, got)
	}

	// Slowdown Ratio slider -> OnPrecisionScaleChange -> canvasCtrl.PrecisionScale()
	if err := focusSettings("Slowdown Ratio Slider"); err != nil {
		t.Fatalf("Focus(Slowdown Ratio Slider): %v", err)
	}
	tester.Key(0, ui.KeyRight)
	if got := app.canvasCtrl.PrecisionScale(); got <= ink.DefaultPrecisionScale {
		t.Fatalf("expected Slowdown Ratio slider step to update canvasCtrl.PrecisionScale() > %v, got %v", ink.DefaultPrecisionScale, got)
	}

	// Precision Slowdown / Post-Stroke Beautify / 1-Frame Prediction switches -> canvasCtrl
	if err := clickSettings("Precision Slowdown"); err != nil {
		t.Fatalf("Click(Precision Slowdown): %v", err)
	}
	if app.canvasCtrl.SniperSlowdown() {
		t.Fatal("expected clicking Precision Slowdown switch to disable canvasCtrl.SniperSlowdown")
	}

	if err := clickSettings("Post-Stroke Beautify"); err != nil {
		t.Fatalf("Click(Post-Stroke Beautify): %v", err)
	}
	if app.canvasCtrl.BeautifyEnabled() {
		t.Fatal("expected clicking Post-Stroke Beautify switch to disable canvasCtrl.BeautifyEnabled")
	}

	if err := clickSettings("1-Frame Prediction"); err != nil {
		t.Fatalf("Click(1-Frame Prediction): %v", err)
	}
	if app.canvasCtrl.PredictionEnabled() {
		t.Fatal("expected clicking 1-Frame Prediction switch to disable canvasCtrl.PredictionEnabled")
	}

	if err := clickSettings("Cursive Ligature"); err != nil {
		t.Fatalf("Click(Cursive Ligature): %v", err)
	}
	if !app.canvasCtrl.LigatureMode() || !app.canvasCtrl.ZoomBox().LigatureMode() {
		t.Fatal("expected clicking Cursive Ligature switch to enable canvasCtrl & ZoomBox LigatureMode")
	}

	// Zoom Box Scale & Dwell sliders -> OnZoomScaleChange / OnZoomDwellChange -> canvasCtrl
	if err := focusSettings("Zoom Box Scale Slider"); err != nil {
		t.Fatalf("Focus(Zoom Box Scale Slider): %v", err)
	}
	tester.Key(0, ui.KeyRight)
	if got := app.canvasCtrl.ZoomScale(); got <= canvas.DefaultZoomScale {
		t.Fatalf("expected Zoom Scale slider step to update canvasCtrl.ZoomScale() > %v, got %v", canvas.DefaultZoomScale, got)
	}

	if err := focusSettings("Zoom Box Dwell Delay Slider"); err != nil {
		t.Fatalf("Focus(Zoom Box Dwell Delay Slider): %v", err)
	}
	tester.Key(0, ui.KeyRight)
	if got := app.canvasCtrl.ZoomDwellDuration(); got <= canvas.DefaultZoomDwellDuration {
		t.Fatalf("expected Zoom Dwell slider step to update canvasCtrl.ZoomDwellDuration() > %v, got %v", canvas.DefaultZoomDwellDuration, got)
	}

	// Close Settings, open Color Palette, and adjust Red RGB slider -> OnColorChange -> canvasCtrl.Color()
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if err := tester.Click(i18n.For(i18n.LocaleEn).MoreColorsLabel); err != nil {
		t.Fatalf("Click(More Colors): %v", err)
	}
	beforeColor := app.canvasCtrl.Color()
	if err := tester.Focus(i18n.For(i18n.LocaleEn).ChannelRedSlider); err != nil {
		t.Fatalf("Focus(ChannelRedSlider): %v", err)
	}
	tester.Key(0, ui.KeyLeft)
	if got := app.canvasCtrl.Color(); got == beforeColor {
		t.Fatalf("expected RGB Red slider change to update canvasCtrl.Color() from 0x%08X", beforeColor)
	}
}

func TestParseFlags(t *testing.T) {
	if Version != "0.0.5" {
		t.Fatalf("default Version = %q, want %q", Version, "0.0.5")
	}

	if p, err := parseFlags([]string{"--practice"}); err != nil || !p.practice || p.showVersion {
		t.Fatalf("practice option: %+v %v", p, err)
	}

	// Default: Draw Mode (startInPassThrough == false).
	def, err := parseFlags(nil)
	if err != nil {
		t.Fatalf("parseFlags(nil) failed: %v", err)
	}
	if def.showVersion || def.startDraw || def.startPassThrough || def.startInPassThrough() {
		t.Fatalf("unexpected default flags: %+v", def)
	}

	// --passthrough: start in Pass-through Mode.
	pt, err := parseFlags([]string{"--passthrough"})
	if err != nil {
		t.Fatalf("parseFlags(--passthrough) failed: %v", err)
	}
	if !pt.startPassThrough || !pt.startInPassThrough() {
		t.Fatalf("expected startInPassThrough=true, got %+v", pt)
	}

	// Backwards-compatible --draw + --version.
	opts, err := parseFlags([]string{"--version", "--draw"})
	if err != nil {
		t.Fatalf("parseFlags failed: %v", err)
	}
	if !opts.showVersion || !opts.startDraw || opts.startInPassThrough() {
		t.Fatalf("unexpected flags: %+v", opts)
	}

	// Both --passthrough and --draw: --draw takes precedence.
	both, err := parseFlags([]string{"--passthrough", "--draw"})
	if err != nil {
		t.Fatalf("parseFlags(--passthrough --draw) failed: %v", err)
	}
	if both.startInPassThrough() {
		t.Fatalf("expected --draw to override --passthrough, got %+v", both)
	}
}

func TestCursorWarpCoordinateMath(t *testing.T) {
	// 1. Scale -> DPI conversion matching Windows 96 DPI base.
	dpiCases := []struct {
		scale float64
		want  int
	}{
		{1.0, 96},
		{1.25, 120},
		{1.5, 144},
		{1.75, 168},
		{2.0, 192},
		{2.5, 240},
		{0, 96},
		{-1.5, 96},
		{math.NaN(), 96},
		{math.Inf(1), 96},
	}
	for _, tc := range dpiCases {
		if got := dpiFromScale(tc.scale); got != tc.want {
			t.Fatalf("dpiFromScale(%v) = %d, want %d", tc.scale, got, tc.want)
		}
	}

	// 2. Round-trip inverse check against MyGo's Windows surface.toDIP:
	//    toDIP(px) = float64(px) * 96 / float64(dpi)
	// Round-trip error must be <= 0.5 physical pixel (0.5 * 96 / dpi DIPs).
	for _, dpi := range []int{96, 120, 144, 168, 192, 240} {
		maxErrDIP := 0.5*96.0/float64(dpi) + 1e-9
		for _, pt := range [][2]float64{{0, 0}, {150.0, 100.0}, {321.4, 217.8}, {1919.5, 1079.5}} {
			px, py := canvasDIPToClientPixels(pt[0], pt[1], dpi)
			gotX := float64(px) * 96.0 / float64(dpi)
			gotY := float64(py) * 96.0 / float64(dpi)
			if math.Abs(gotX-pt[0]) > maxErrDIP || math.Abs(gotY-pt[1]) > maxErrDIP {
				t.Fatalf("dpi=%d pt=%v -> px=(%d,%d) -> toDIP=(%.4f,%.4f), err > %.4f",
					dpi, pt, px, py, gotX, gotY, maxErrDIP)
			}
		}
	}

	// 3. Clamping inside client rect.
	cx, cy := clampClientPixels(-10, 5000, 0, 0, 1919, 1079)
	if cx != 0 || cy != 1079 {
		t.Fatalf("clampClientPixels(-10, 5000) = (%d, %d), want (0, 1079)", cx, cy)
	}
	cx, cy = clampClientPixels(800, 400, 0, 0, 1919, 1079)
	if cx != 800 || cy != 400 {
		t.Fatalf("clampClientPixels(800, 400) = (%d, %d), want (800, 400)", cx, cy)
	}

	// 4. Invalid HWND / NaN / Inf safely return false without panicking.
	if warpWindowCursor(0, 1.5, 100, 100) {
		t.Fatal("warpWindowCursor(0, ...) must return false")
	}
	if warpWindowCursor(1, 1.5, math.NaN(), 100) {
		t.Fatal("warpWindowCursor with NaN must return false")
	}
	if warpWindowCursor(1, 1.5, 100, math.Inf(1)) {
		t.Fatal("warpWindowCursor with Inf must return false")
	}
}

func TestOnCursorWarpWiringWithAndWithoutHostWarp(t *testing.T) {
	t0 := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)

	// Case 1: Host warp succeeds (e.g. Windows SetCursorPos) -> WarpCursor called with
	// exact pen-up nib coords + display scale, and zero nib jump on Space release.
	hostOK := newFakeHost()
	hostOK.warpCursorOK = true
	appOK := NewAppController(hostOK)
	appOK.canvasCtrl.SetSmoothing(0.0)

	appOK.canvasCtrl.HandlePointerAt(ui.PointerMove, 100, 100, 0, t0)
	appOK.canvasCtrl.HandleKeyDownAt(ui.KeySpace, false, t0.Add(10*time.Millisecond))
	for i := 1; i <= 20; i++ {
		appOK.canvasCtrl.HandlePointerAt(ui.PointerMove, 100+float64(i)*5.0, 100, 0, t0.Add(time.Duration(10+i*12)*time.Millisecond))
	}
	nibBeforeUp, ok := appOK.canvasCtrl.NibPosition()
	if !ok {
		t.Fatal("expected valid nib before Space key-up")
	}
	appOK.canvasCtrl.HandleKeyUpAt(ui.KeySpace, t0.Add(280*time.Millisecond))

	nibAfterUp, ok := appOK.canvasCtrl.NibPosition()
	if !ok || nibBeforeUp.Dist(nibAfterUp) > 1e-6 {
		t.Fatalf("expected ZERO nib jump on Space up: before=%+v after=%+v", nibBeforeUp, nibAfterUp)
	}
	hostOK.mu.Lock()
	calls := append([]warpCall(nil), hostOK.warpCalls...)
	hostOK.mu.Unlock()
	if len(calls) != 1 {
		t.Fatalf("expected exactly 1 WarpCursor call on sniper pen-up, got %d (%+v)", len(calls), calls)
	}
	if math.Abs(calls[0].x-nibAfterUp.X) > 1e-6 || math.Abs(calls[0].y-nibAfterUp.Y) > 1e-6 {
		t.Fatalf("WarpCursor target (%+v) != pinned nib (%+v)", calls[0], nibAfterUp)
	}
	if calls[0].scale != 1.25 {
		t.Fatalf("expected activeDisplay ScaleFactor 1.25 forwarded to WarpCursor, got %v", calls[0].scale)
	}

	// Case 2: Host warp unavailable (returns false, e.g. Wayland/non-Windows) -> STILL zero jump!
	hostNoWarp := newFakeHost()
	hostNoWarp.warpCursorOK = false
	appNoWarp := NewAppController(hostNoWarp)
	appNoWarp.canvasCtrl.SetSmoothing(0.0)

	appNoWarp.canvasCtrl.HandlePointerAt(ui.PointerMove, 100, 100, 0, t0)
	appNoWarp.canvasCtrl.HandleKeyDownAt(ui.KeySpace, false, t0.Add(10*time.Millisecond))
	for i := 1; i <= 20; i++ {
		appNoWarp.canvasCtrl.HandlePointerAt(ui.PointerMove, 100+float64(i)*5.0, 100, 0, t0.Add(time.Duration(10+i*12)*time.Millisecond))
	}
	nibBeforeUp2, _ := appNoWarp.canvasCtrl.NibPosition()
	appNoWarp.canvasCtrl.HandleKeyUpAt(ui.KeySpace, t0.Add(280*time.Millisecond))

	nibAfterUp2, ok := appNoWarp.canvasCtrl.NibPosition()
	if !ok || nibBeforeUp2.Dist(nibAfterUp2) > 1e-6 {
		t.Fatalf("non-warp path must STILL have ZERO nib jump on Space up: before=%+v after=%+v", nibBeforeUp2, nibAfterUp2)
	}
}

type fakeTouchpadDevice struct {
	mu             sync.Mutex
	available      bool
	enabled        bool
	suppressMouse  bool
	target         touchpad.MappingTarget
	preserveAspect bool
	info           touchpad.DeviceInfo
	onSample       func(touchpad.Sample)
	startCalls     int
	stopCalls      int
	closeCalls     int
	startErr       error
}

func newFakeTouchpad(available bool) *fakeTouchpadDevice {
	return &fakeTouchpadDevice{
		available:      available,
		suppressMouse:  true,
		target:         touchpad.MapToZoomBox,
		preserveAspect: true,
		info: touchpad.DeviceInfo{
			Name:           "Fake Precision Touchpad",
			LogicalMinX:    0,
			LogicalMaxX:    4000,
			LogicalMinY:    0,
			LogicalMaxY:    2500,
			PhysicalWidth:  120,
			PhysicalHeight: 75,
			Available:      available,
		},
	}
}

func (d *fakeTouchpadDevice) Start() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.startCalls++
	return d.startErr
}

func (d *fakeTouchpadDevice) Stop() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.stopCalls++
	d.enabled = false
}

func (d *fakeTouchpadDevice) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.closeCalls++
	d.enabled = false
	return nil
}

func (d *fakeTouchpadDevice) SetEnabled(v bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.enabled = v
}

func (d *fakeTouchpadDevice) IsEnabled() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.enabled
}

func (d *fakeTouchpadDevice) SetSuppressMouseWhileContact(v bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.suppressMouse = v
}

func (d *fakeTouchpadDevice) SetTarget(t touchpad.MappingTarget) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.target = t
}

func (d *fakeTouchpadDevice) SetPreserveAspect(v bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.preserveAspect = v
}

func (d *fakeTouchpadDevice) SetOnSample(fn func(touchpad.Sample)) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.onSample = fn
}

func (d *fakeTouchpadDevice) Available() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.available
}

func (d *fakeTouchpadDevice) DeviceInfo() touchpad.DeviceInfo {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.info
}

func (d *fakeTouchpadDevice) emit(s touchpad.Sample) {
	d.mu.Lock()
	fn := d.onSample
	d.mu.Unlock()
	if fn != nil {
		fn(s)
	}
}

func TestHandwriteTextShortcutIMEKeyIsolationAndFontSizeWiring(t *testing.T) {
	host := newFakeHost()
	app := NewAppController(host)

	// Default HandwriteFontSize synced across ToolbarState and Canvas Controller.
	if got := app.canvasCtrl.HandwriteFontSize(); got != canvas.DefaultHandwriteFontSize {
		t.Fatalf("expected default HandwriteFontSize=%v, got %v", canvas.DefaultHandwriteFontSize, got)
	}

	// Pressing 'T' in Draw Mode switches to ink.ToolText.
	if !app.HandleKeyDown(ui.KeyEvent{Key: ui.KeyT}) {
		t.Fatal("expected 'T' shortcut handled in Draw Mode")
	}
	if got := app.toolbarState.Mode.Peek(); got != ink.ToolText {
		t.Fatalf("expected toolbar mode ToolText after 'T', got %v", got)
	}
	if got := app.canvasCtrl.Mode(); got != ink.ToolText {
		t.Fatalf("expected canvas mode ToolText after 'T', got %v", got)
	}

	// Pressing 'T' in Pass-through Mode must NOT hijack or switch mode.
	app.SetMode(ink.ToolPassThrough)
	if app.HandleKeyDown(ui.KeyEvent{Key: ui.KeyT}) {
		t.Fatal("'T' must not be consumed in PassThrough mode")
	}
	if got := app.toolbarState.Mode.Peek(); got != ink.ToolPassThrough {
		t.Fatalf("expected mode to remain ToolPassThrough, got %v", got)
	}

	// Return to ToolText and open inline text input to verify IME key isolation.
	app.SetMode(ink.ToolText)
	app.canvasCtrl.BeginTextInput(240, 180)
	if !app.canvasCtrl.IsTypingText() {
		t.Fatal("expected IsTypingText() == true after BeginTextInput")
	}

	// None of Space, Z, Tab, T, Esc, Ctrl+Z, Ctrl+Y, Ctrl+Del may be hijacked while typing!
	blockedKeys := []ui.KeyEvent{
		{Key: ui.KeySpace},
		{Key: ui.KeyZ},
		{Key: ui.KeyTab},
		{Key: ui.KeyT},
		{Key: ui.KeyEscape},
		{Key: ui.KeyZ, Mods: ui.Ctrl},
		{Key: ui.KeyY, Mods: ui.Ctrl},
		{Key: ui.KeyDelete, Mods: ui.Ctrl},
	}
	for _, ev := range blockedKeys {
		if app.HandleKeyDown(ev) {
			t.Fatalf("HandleKeyDown hijacked key %+v while IsTypingText() == true", ev)
		}
		if app.HandleKeyUp(ev) {
			t.Fatalf("HandleKeyUp hijacked key %+v while IsTypingText() == true", ev)
		}
	}
	if app.canvasCtrl.ZoomBoxOpen() {
		t.Fatal("Tab while typing text must not open ZoomBox")
	}

	// Commit handwritten text and verify stroke added to ink.Document.
	app.canvasCtrl.SetTextInputContent("演示手写体")
	if !app.canvasCtrl.CommitTextInput() {
		t.Fatal("expected CommitTextInput() to succeed")
	}
	if app.canvasCtrl.IsTypingText() {
		t.Fatal("expected IsTypingText() == false after commit")
	}
	if app.doc.Count() != 1 {
		t.Fatalf("expected 1 committed ToolText stroke, got %d", app.doc.Count())
	}

	// Verify Settings slider end-to-end updates canvasCtrl.HandwriteFontSize().
	tester := ui.NewTester(func() {
		app.Mount(ui.Current())
	}, 1280, 720)
	defer tester.Close()
	tester.Frame()

	app.SetLocale(i18n.LocaleEn)
	app.toolbarState.SettingsOpen.Set(true)
	tester.Frame()
	if err := tester.Focus(i18n.For(i18n.LocaleEn).HandwriteFontSizeSliderLabel); err != nil {
		t.Fatalf("Focus(HandwriteFontSizeSlider): %v", err)
	}
	tester.Key(0, ui.KeyRight)
	if got := app.canvasCtrl.HandwriteFontSize(); got <= canvas.DefaultHandwriteFontSize {
		t.Fatalf("expected HandwriteFontSize slider step to update canvasCtrl > %v, got %v", canvas.DefaultHandwriteFontSize, got)
	}
}

func TestTouchpadWiringPassThroughAutoPauseAndSampleDispatch(t *testing.T) {
	host := newFakeHost()
	app := NewAppController(host)
	tp := newFakeTouchpad(true)

	if err := app.AttachTouchpad(tp); err != nil {
		t.Fatalf("AttachTouchpad failed: %v", err)
	}
	if !app.toolbarState.TouchpadAvailable.Peek() {
		t.Fatal("expected TouchpadAvailable=true after attaching available touchpad")
	}
	if tp.IsEnabled() {
		t.Fatal("expected touchpad disabled by default until user enables it")
	}

	// Enable Touchpad Tablet Mode, switch target to "canvas", toggle suppressMouse.
	app.applyTouchpadEnabled(true)
	if !tp.IsEnabled() {
		t.Fatal("expected touchpad enabled in Draw Mode (ToolPen)")
	}
	app.applyTouchpadTarget("canvas")
	tp.mu.Lock()
	gotTarget := tp.target
	tp.mu.Unlock()
	if gotTarget != touchpad.MapToCanvas {
		t.Fatalf("expected MapToCanvas forwarded to touchpad, got %v", gotTarget)
	}
	app.applyTouchpadSuppressMouse(false)
	tp.mu.Lock()
	gotSuppress := tp.suppressMouse
	tp.mu.Unlock()
	if gotSuppress {
		t.Fatal("expected SuppressMouseWhileContact=false forwarded to touchpad")
	}

	// Switching to Pass-through Mode must auto-pause touchpad capture while keeping user preference true.
	app.SetMode(ink.ToolPassThrough)
	if tp.IsEnabled() {
		t.Fatal("expected touchpad auto-paused in PassThrough mode")
	}
	if !app.toolbarState.TouchpadEnabled.Peek() {
		t.Fatal("user preference TouchpadEnabled should remain true across PassThrough pause")
	}

	// Returning to Draw Mode (ToolPen) must automatically re-enable touchpad capture!
	app.SetMode(ink.ToolPen)
	if !tp.IsEnabled() {
		t.Fatal("expected touchpad re-enabled upon returning to Draw Mode")
	}

	// Switching to ToolText pauses touchpad so laptop user can click canvas to place text; returning to Pen re-enables.
	app.SetMode(ink.ToolText)
	if tp.IsEnabled() {
		t.Fatal("expected touchpad paused in ToolText mode")
	}
	app.SetMode(ink.ToolPen)
	if !tp.IsEnabled() {
		t.Fatal("expected touchpad re-enabled on ToolText -> ToolPen")
	}

	// Mount UI and emit Touchpad HID samples (contact down -> move -> up) -> marshaled via ctx.Post -> commits stroke!
	tester := ui.NewTester(func() {
		app.Mount(ui.Current())
	}, 1280, 720)
	defer tester.Close()
	tester.Frame()

	t0 := time.Now()
	tp.emit(touchpad.Sample{NormX: 0.2, NormY: 0.3, Contact: true, ContactID: 1, ContactCount: 1, Timestamp: t0})
	tp.emit(touchpad.Sample{NormX: 0.4, NormY: 0.35, Contact: true, ContactID: 1, ContactCount: 1, Timestamp: t0.Add(12 * time.Millisecond)})
	tp.emit(touchpad.Sample{NormX: 0.6, NormY: 0.4, Contact: true, ContactID: 1, ContactCount: 1, Timestamp: t0.Add(24 * time.Millisecond)})
	tp.emit(touchpad.Sample{NormX: 0.6, NormY: 0.4, Contact: false, ContactID: 1, ContactCount: 0, Timestamp: t0.Add(36 * time.Millisecond)})
	tester.Frame()

	if app.doc.Count() != 1 {
		t.Fatalf("expected Touchpad HID samples dispatched via UI thread to commit 1 stroke, got %d", app.doc.Count())
	}

	// Quit cleanly closes the touchpad reader.
	app.Quit()
	tp.mu.Lock()
	closed := tp.closeCalls
	enabledAfterQuit := tp.enabled
	tp.mu.Unlock()
	if closed == 0 || enabledAfterQuit {
		t.Fatalf("expected Quit to close and disable touchpad (closeCalls=%d enabled=%v)", closed, enabledAfterQuit)
	}

	// Smoke-test real touchpad.NewReader Start/Close (must never crash with or without hardware).
	realApp := NewAppController(newFakeHost())
	_ = realApp.AttachTouchpad(touchpad.NewReader(touchpad.DefaultConfig()))
	realApp.CloseTouchpad()
}

func pointInAnyRect(rects []mygo.Rectangle, x, y float32) bool {
	for _, r := range rects {
		if x >= float32(r.X) && y >= float32(r.Y) && x < float32(r.X+r.Width) && y < float32(r.Y+r.Height) {
			return true
		}
	}
	return false
}

func TestTransparentOverlayBackdropLightAndDark(t *testing.T) {
	host := newFakeHost()
	app := NewAppController(host)

	tester := ui.NewTester(func() {
		app.Mount(ui.Current())
	}, 1280, 720)
	defer tester.Close()

	// Unpainted sample coordinates well away from the top-center floating toolbar.
	samplePts := [][2]int{
		{8, 8},
		{1270, 8},
		{8, 710},
		{1270, 710},
		{640, 360},
		{200, 500},
		{1080, 500},
	}

	checkTransparent := func(label string) {
		t.Helper()
		tester.Frame()
		img := tester.Image()
		if img == nil {
			t.Fatalf("%s: expected rendered image", label)
		}
		for _, pt := range samplePts {
			c := img.RGBAAt(pt[0], pt[1])
			if c.A != 0 {
				t.Fatalf("%s: unpainted canvas pixel (%d,%d) has RGBA=%v, want A==0 (fully transparent)", label, pt[0], pt[1], c)
			}
		}
	}

	// 1. Light theme + Draw Mode (default).
	app.themeMgr.SetMode(uipkg.ThemeLight)
	app.applyThemeMode(uipkg.ThemeLight)
	app.SetMode(ink.ToolPen)
	checkTransparent("Light+Draw")

	// Verify StatusBadge keeps a readable light FlatWhite/Liquid Glass fill (not turned black);
	// alpha reflects ToolbarOpacityIdle (0.94 * 255 ≈ 240) over the transparent root.
	if badgeRect, ok := tester.Find(app.toolbarState.StatusText()); ok {
		img := tester.Image()
		bc := img.RGBAAt(int(badgeRect.X+badgeRect.W-6), int(badgeRect.Y+badgeRect.H/2))
		if bc.A < 220 || (bc.R < 180 && bc.G < 180 && bc.B < 180) {
			t.Fatalf("Light theme StatusBadge background degraded: RGBA=%v at rect=%+v", bc, badgeRect)
		}
	}

	// 2. Dark theme + Draw Mode.
	app.themeMgr.SetMode(uipkg.ThemeDark)
	app.applyThemeMode(uipkg.ThemeDark)
	checkTransparent("Dark+Draw")

	// 3. Draw a visible stroke in Draw Mode using deterministic 16ms timestamps
	// (avoids sub-millisecond wall-clock SpringFilter lag from tester.Drag),
	// then switch to Pass-through Mode in both Dark & Light themes: stroke MUST
	// stay visible (A > 0) while unpainted canvas pixels stay A == 0!
	t0 := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	app.canvasCtrl.HandlePointerAt(ui.PointerPress, 300, 360, 0, t0)
	for step := 1; step <= 11; step++ {
		x := 300.0 + float64(step)*20.0
		app.canvasCtrl.HandlePointerAt(ui.PointerMove, x, 360, 0, t0.Add(time.Duration(step)*16*time.Millisecond))
	}
	app.canvasCtrl.HandlePointerAt(ui.PointerRelease, 520, 360, 0, t0.Add(12*16*time.Millisecond))
	tester.Frame()
	if app.doc.Count() != 1 {
		t.Fatalf("expected 1 drawn stroke, got %d", app.doc.Count())
	}

	app.SetMode(ink.ToolPassThrough)
	checkTransparent("Dark+PassThrough")
	if img := tester.Image(); img != nil {
		hit := false
		for y := 352; y <= 368 && !hit; y++ {
			for x := 340; x <= 480; x++ {
				if img.RGBAAt(x, y).A > 0 {
					hit = true
					break
				}
			}
		}
		if !hit {
			t.Fatal("expected committed ink stroke to remain visible (A > 0) in Pass-through Mode")
		}
	}

	app.themeMgr.SetMode(uipkg.ThemeLight)
	app.applyThemeMode(uipkg.ThemeLight)
	checkTransparent("Light+PassThrough")

	// 4. Switch between both deziro-ui v0.8.1 surface themes (平白 / 液态玻璃)
	// in both Light and Dark modes: overlay root MUST stay strictly transparent (A == 0),
	// and canvas / ZoomBox MUST stay in sync with the active surface recipe ID.
	app.SetMode(ink.ToolPen)
	for _, surf := range []uipkg.SurfaceTheme{uipkg.SurfaceLiquidGlass, uipkg.SurfaceFlatWhite} {
		app.SetSurfaceTheme(surf)
		if app.canvasCtrl.SurfaceTheme() != surf.RecipeID() || app.canvasCtrl.ZoomBox().SurfaceTheme() != surf.RecipeID() {
			t.Fatalf("surface sync mismatch for %v: canvas=%q zoom=%q",
				surf, app.canvasCtrl.SurfaceTheme(), app.canvasCtrl.ZoomBox().SurfaceTheme())
		}
		app.themeMgr.SetMode(uipkg.ThemeLight)
		app.applyThemeMode(uipkg.ThemeLight)
		checkTransparent(string(surf) + "+Light")

		app.themeMgr.SetMode(uipkg.ThemeDark)
		app.applyThemeMode(uipkg.ThemeDark)
		checkTransparent(string(surf) + "+Dark")
	}
}

func TestPassThroughToolbarClickableAndPopoverInputRegion(t *testing.T) {
	host := newFakeHost()
	app := NewAppController(host)
	app.SetLocale(i18n.LocaleEn)

	tester := ui.NewTester(func() {
		app.Mount(ui.Current())
	}, 1280, 720)
	defer tester.Close()
	tester.Frame()
	tester.Frame() // flush posted initial toolbar bounds

	// Draw one stroke so we verify annotations survive Pass-through -> Draw transitions.
	tester.Drag(ui.Point{X: 220, Y: 420}, ui.Point{X: 420, Y: 460})
	tester.Frame()
	if app.doc.Count() != 1 {
		t.Fatalf("expected 1 stroke before Pass-through, got %d", app.doc.Count())
	}

	// Click Pass-through tool button on the floating toolbar.
	str := i18n.For(i18n.LocaleEn)
	if err := tester.Click(str.ModePassThroughLabel); err != nil {
		t.Fatalf("Click(Pass-through) failed: %v", err)
	}
	tester.Frame()
	tester.Frame()

	if got := app.toolbarState.Mode.Peek(); got != ink.ToolPassThrough {
		t.Fatalf("expected ToolPassThrough, got %v", got)
	}
	ignore, region := host.snapshotInputRegion()
	if ignore {
		t.Fatal("expected IgnoreMouseEvents=false in Pass-through Mode so toolbar stays clickable via SetInputRegion")
	}
	if len(region) != 1 {
		t.Fatalf("expected 1 InputRegion rect for floating toolbar capsule, got %#v", region)
	}

	// Canvas points outside the toolbar MUST pass through (!pointInAnyRect).
	if pointInAnyRect(region, 640, 400) || pointInAnyRect(region, 100, 600) {
		t.Fatalf("expected canvas area to be outside InputRegion %#v", region)
	}

	// Toolbar buttons MUST lie inside InputRegion so the user is never locked out.
	penRect, ok := tester.Find(str.ModePenLabel)
	if !ok {
		t.Fatalf("Pen toolbar button not found")
	}
	if !pointInAnyRect(region, penRect.X+penRect.W/2, penRect.Y+penRect.H/2) {
		t.Fatalf("expected Pen button center (%v,%v) inside InputRegion %#v", penRect.X+penRect.W/2, penRect.Y+penRect.H/2, region)
	}

	// Opening Settings while in Pass-through Mode expands InputRegion to include the popover.
	if err := tester.Click(str.SettingsLabel); err != nil {
		t.Fatalf("Click(Settings) in Pass-through Mode failed: %v", err)
	}
	tester.Frame()
	tester.Frame()
	if !app.toolbarState.SettingsOpen.Peek() {
		t.Fatal("expected Settings popover to open in Pass-through Mode")
	}
	_, regionWithPopover := host.snapshotInputRegion()
	if len(regionWithPopover) != 2 {
		t.Fatalf("expected 2 InputRegion rects (toolbar + Settings popover), got %#v", regionWithPopover)
	}
	settingsTitleRect, ok := tester.Find(str.SettingsTitle)
	if !ok {
		t.Fatal("Settings popover title not found")
	}
	if !pointInAnyRect(regionWithPopover, settingsTitleRect.X+settingsTitleRect.W/2, settingsTitleRect.Y+settingsTitleRect.H/2) {
		t.Fatalf("expected Settings popover inside InputRegion %#v", regionWithPopover)
	}

	// Clicking back into an underlying app (window blur) dismisses open popover in Pass-through Mode.
	app.OnWindowBlur()
	tester.Frame()
	tester.Frame()
	if app.toolbarState.SettingsOpen.Peek() {
		t.Fatal("expected OnWindowBlur in Pass-through Mode to dismiss open Settings popover")
	}
	_, regionAfterBlur := host.snapshotInputRegion()
	if len(regionAfterBlur) != 1 {
		t.Fatalf("expected InputRegion to shrink back to 1 toolbar rect after blur, got %#v", regionAfterBlur)
	}

	// Moving the floating toolbar updates InputRegion to the new toolbar position
	// as the Draggable spring animates and settles.
	beforeY := regionAfterBlur[0].Y
	app.toolbarState.ToolbarOffset.Set(ui.Point{X: 0, Y: 520})
	for range 45 {
		tester.Advance(16 * time.Millisecond)
	}
	tester.Frame()
	_, regionMoved := host.snapshotInputRegion()
	if len(regionMoved) != 1 || regionMoved[0].Y <= beforeY+400 {
		t.Fatalf("expected InputRegion Y to move with dragged toolbar (before=%d, after=%#v)", beforeY, regionMoved)
	}

	// Reset toolbar offset back to top edge and let spring settle, then single-click
	// Pen button on toolbar to return to Draw Mode.
	app.toolbarState.ToolbarOffset.Set(ui.Point{})
	for range 45 {
		tester.Advance(16 * time.Millisecond)
	}
	tester.Frame()
	if err := tester.Click(str.ModePenLabel); err != nil {
		t.Fatalf("Click(Pen) from Pass-through Mode failed: %v", err)
	}
	tester.Frame()
	if got := app.toolbarState.Mode.Peek(); got != ink.ToolPen {
		t.Fatalf("expected ToolPen after clicking Pen button, got %v", got)
	}
	if ignore, reg := host.snapshotInputRegion(); ignore || reg != nil {
		t.Fatalf("expected Draw Mode to clear InputRegion (nil) and IgnoreMouseEvents=false, got ignore=%v reg=%#v", ignore, reg)
	}

	// Verify Space Hold-to-Draw works immediately after returning from Pass-through via toolbar click.
	tester.MoveTo(ui.Point{X: 250, Y: 320})
	tester.Frame()
	tester.KeyPress(0, ui.KeySpace)
	tester.Advance(16 * time.Millisecond)
	tester.MoveTo(ui.Point{X: 360, Y: 340})
	tester.Advance(16 * time.Millisecond)
	tester.KeyRelease(0, ui.KeySpace)
	tester.Frame()
	if app.doc.Count() != 2 {
		t.Fatalf("expected Space Hold-to-Draw after Pass-through -> Pen toolbar click to commit 2nd stroke, got %d", app.doc.Count())
	}
}

func TestWhiteboardToggleShortcutPassThroughPixelAndToolbarFit(t *testing.T) {
	host := newFakeHost()
	app := NewAppController(host)
	app.SetLocale(i18n.LocaleEn)
	app.themeMgr.SetMode(uipkg.ThemeLight)
	app.applyThemeMode(uipkg.ThemeLight)

	tester := ui.NewTester(func() {
		app.Mount(ui.Current())
	}, 1280, 720)
	defer tester.Close()
	tester.Frame()
	tester.Frame()

	str := i18n.For(i18n.LocaleEn)

	// 1. Toolbar fits cleanly within 1280x720 and InteractiveRects covers Whiteboard button.
	rects := app.toolbar.InteractiveRects()
	if len(rects) != 1 {
		t.Fatalf("expected 1 toolbar interactive rect, got %#v", rects)
	}
	if rects[0].X < 0 || rects[0].X+rects[0].W > 1280 {
		t.Fatalf("toolbar capsule overflows 1280px width: %+v", rects[0])
	}
	wbBtnRect, ok := tester.Find(str.WhiteboardModeLabel)
	if !ok {
		t.Fatal("Whiteboard toolbar button not found")
	}
	if wbBtnRect.X < rects[0].X || wbBtnRect.X+wbBtnRect.W > rects[0].X+rects[0].W {
		t.Fatalf("Whiteboard button %+v outside toolbar capsule %+v", wbBtnRect, rects[0])
	}

	// Sample coordinates away from top-center floating toolbar and away from our test stroke.
	samplePts := [][2]int{{16, 16}, {1260, 16}, {16, 700}, {1260, 700}, {900, 500}}

	// 2. Default WhiteboardMode == false -> unpainted pixels A == 0.
	if app.toolbarState.WhiteboardMode.Peek() || app.canvasCtrl.WhiteboardMode() {
		t.Fatal("expected WhiteboardMode == false by default")
	}
	img := tester.Image()
	for _, pt := range samplePts {
		if c := img.RGBAAt(pt[0], pt[1]); c.A != 0 {
			t.Fatalf("default transparent pixel (%d,%d) = %v, want A==0", pt[0], pt[1], c)
		}
	}

	// 3. Draw a committed red stroke along y=360, x=260..520.
	t0 := time.Date(2026, 12, 20, 15, 0, 0, 0, time.UTC)
	app.canvasCtrl.HandlePointerAt(ui.PointerPress, 260, 360, 0, t0)
	for step := 1; step <= 13; step++ {
		x := 260.0 + float64(step)*20.0
		app.canvasCtrl.HandlePointerAt(ui.PointerMove, x, 360, 0, t0.Add(time.Duration(step)*16*time.Millisecond))
	}
	app.canvasCtrl.HandlePointerAt(ui.PointerRelease, 520, 360, 0, t0.Add(14*16*time.Millisecond))
	tester.Frame()
	if app.doc.Count() != 1 {
		t.Fatalf("expected 1 committed stroke, got %d", app.doc.Count())
	}
	checkStrokeVisible := func(label string) {
		t.Helper()
		im := tester.Image()
		hit := false
		for y := 350; y <= 370 && !hit; y++ {
			for x := 300; x <= 480; x++ {
				c := im.RGBAAt(x, y)
				if c.A > 180 && c.R > 180 && c.G < 110 && c.B < 110 {
					hit = true
					break
				}
			}
		}
		if !hit {
			t.Fatalf("%s: expected committed red stroke visible on top", label)
		}
	}

	// 4. Press 'B' shortcut in Draw Mode -> enables Light whiteboard (#FAFAF8, A=255) with stroke on top.
	rebakesBefore := app.canvasCtrl.RebakeCount()
	if !app.HandleKeyDown(ui.KeyEvent{Key: ui.KeyB}) {
		t.Fatal("expected 'B' shortcut handled in Draw Mode")
	}
	if !app.toolbarState.WhiteboardMode.Peek() || !app.canvasCtrl.WhiteboardMode() {
		t.Fatal("expected WhiteboardMode == true after pressing 'B'")
	}
	tester.Frame()
	if app.canvasCtrl.RebakeCount() != rebakesBefore {
		t.Fatalf("toggling whiteboard unexpectedly rebaked static layer: %d -> %d", rebakesBefore, app.canvasCtrl.RebakeCount())
	}
	img = tester.Image()
	for _, pt := range samplePts {
		c := img.RGBAAt(pt[0], pt[1])
		if c.R != 250 || c.G != 250 || c.B != 248 || c.A != 255 {
			t.Fatalf("Light whiteboard pixel (%d,%d) = %v, want #FAFAF8", pt[0], pt[1], c)
		}
	}
	checkStrokeVisible("Light+Whiteboard")

	// 5. Switch to Dark theme -> unpainted pixels become matte blackboard (#181A1F, A=255), stroke visible.
	app.themeMgr.SetMode(uipkg.ThemeDark)
	app.applyThemeMode(uipkg.ThemeDark)
	tester.Frame()
	img = tester.Image()
	for _, pt := range samplePts {
		c := img.RGBAAt(pt[0], pt[1])
		if c.R != 24 || c.G != 26 || c.B != 31 || c.A != 255 {
			t.Fatalf("Dark blackboard pixel (%d,%d) = %v, want #181A1F", pt[0], pt[1], c)
		}
	}
	checkStrokeVisible("Dark+Whiteboard")

	// 6. Switch to ToolHighlighter, then to ToolPassThrough:
	//    unpainted pixels MUST restore A == 0 transparent backdrop, and 'B' must NOT hijack Pass-through.
	app.SetMode(ink.ToolHighlighter)
	app.SetMode(ink.ToolPassThrough)
	tester.Frame()
	tester.Frame()
	img = tester.Image()
	for _, pt := range samplePts {
		if c := img.RGBAAt(pt[0], pt[1]); c.A != 0 {
			t.Fatalf("PassThrough pixel (%d,%d) = %v, want A==0", pt[0], pt[1], c)
		}
	}
	checkStrokeVisible("PassThrough+WhiteboardPrefTrue")

	if app.HandleKeyDown(ui.KeyEvent{Key: ui.KeyB}) {
		t.Fatal("'B' must not be consumed in Pass-through Mode")
	}

	// Verify Whiteboard button lies inside Pass-through InputRegion.
	_, region := host.snapshotInputRegion()
	if !pointInAnyRect(region, wbBtnRect.X+wbBtnRect.W/2, wbBtnRect.Y+wbBtnRect.H/2) {
		t.Fatalf("expected Whiteboard button (%v,%v) inside Pass-through InputRegion %#v",
			wbBtnRect.X+wbBtnRect.W/2, wbBtnRect.Y+wbBtnRect.H/2, region)
	}

	// 7. Turn WhiteboardMode off while in Pass-through, then click Whiteboard toolbar button
	//    from Pass-through -> MUST automatically switch back to LastDrawMode (ToolHighlighter),
	//    clear SetInputRegion (nil), and render opaque blackboard!
	app.SetWhiteboardMode(false)
	tester.Frame()
	if err := tester.Click(str.WhiteboardModeLabel); err != nil {
		t.Fatalf("Click(Whiteboard) from Pass-through Mode failed: %v", err)
	}
	tester.Frame()
	if !app.toolbarState.WhiteboardMode.Peek() || !app.canvasCtrl.WhiteboardMode() {
		t.Fatal("expected WhiteboardMode == true after clicking Whiteboard button from Pass-through")
	}
	if got := app.toolbarState.Mode.Peek(); got != ink.ToolHighlighter {
		t.Fatalf("expected clicking Whiteboard from Pass-through to restore LastDrawMode ToolHighlighter, got %v", got)
	}
	if ignore, reg := host.snapshotInputRegion(); ignore || reg != nil {
		t.Fatalf("expected SetInputRegion cleared (nil) after Whiteboard click from Pass-through, got ignore=%v reg=%#v", ignore, reg)
	}
	img = tester.Image()
	for _, pt := range samplePts {
		c := img.RGBAAt(pt[0], pt[1])
		if c.R != 24 || c.G != 26 || c.B != 31 || c.A != 255 {
			t.Fatalf("Blackboard pixel (%d,%d) after Pass-through click = %v, want #181A1F", pt[0], pt[1], c)
		}
	}

	// 8. 'B' shortcut guardrails:
	//    - must NOT toggle on Repeat, modifier keys (Ctrl+B), open popover, or while IsTypingText().
	if app.HandleKeyDown(ui.KeyEvent{Key: ui.KeyB, Repeat: true}) {
		t.Fatal("repeat 'B' must not toggle WhiteboardMode")
	}
	if app.HandleKeyDown(ui.KeyEvent{Key: ui.KeyB, Mods: ui.Ctrl}) {
		t.Fatal("Ctrl+B must not toggle WhiteboardMode")
	}
	app.toolbarState.SettingsOpen.Set(true)
	if app.HandleKeyDown(ui.KeyEvent{Key: ui.KeyB}) {
		t.Fatal("'B' must not toggle WhiteboardMode while Settings popover is open")
	}
	app.toolbarState.SettingsOpen.Set(false)

	app.SetMode(ink.ToolText)
	app.canvasCtrl.BeginTextInput(300, 260)
	if !app.canvasCtrl.IsTypingText() {
		t.Fatal("expected IsTypingText() == true")
	}
	if app.HandleKeyDown(ui.KeyEvent{Key: ui.KeyB}) {
		t.Fatal("'B' must NOT hijack typing when IsTypingText() is true")
	}
	if !app.toolbarState.WhiteboardMode.Peek() {
		t.Fatal("WhiteboardMode must stay unchanged when 'B' is pressed during text input")
	}
	app.canvasCtrl.CancelTextInput()

	// 9. Bare 'B' in Draw Mode cleanly toggles WhiteboardMode OFF and restores A == 0 transparent overlay.
	if !app.HandleKeyDown(ui.KeyEvent{Key: ui.KeyB}) {
		t.Fatal("expected bare 'B' in Draw Mode to toggle WhiteboardMode OFF")
	}
	if app.toolbarState.WhiteboardMode.Peek() || app.canvasCtrl.WhiteboardMode() {
		t.Fatal("expected WhiteboardMode == false after second 'B'")
	}
	tester.Frame()
	img = tester.Image()
	for _, pt := range samplePts {
		if c := img.RGBAAt(pt[0], pt[1]); c.A != 0 {
			t.Fatalf("transparent pixel (%d,%d) after 'B' toggle off = %v, want A==0", pt[0], pt[1], c)
		}
	}
}

func TestTextStyleBidirectionalSyncSettingsAndInlineOverlay(t *testing.T) {
	host := newFakeHost()
	app := NewAppController(host)
	app.SetLocale(i18n.LocaleEn)

	if app.toolbarState.TextStyle.Peek() != string(handwrite.StyleHandwriting) ||
		app.canvasCtrl.TextStyle() != handwrite.StyleHandwriting {
		t.Fatalf("unexpected default TextStyle: toolbar=%q canvas=%q",
			app.toolbarState.TextStyle.Peek(), app.canvasCtrl.TextStyle())
	}

	tester := ui.NewTester(func() {
		app.Mount(ui.Current())
	}, 1280, 720)
	defer tester.Close()
	tester.Frame()

	// 1. Open Settings Popover and switch Text Style -> Print: must update canvasCtrl!
	app.toolbarState.SettingsOpen.Set(true)
	tester.Frame()

	scrollSettings := func(dy float32) {
		rect, ok := tester.Find(i18n.For(i18n.LocaleEn).SettingsTitle)
		if !ok {
			t.Fatal("SettingsPopover header not found")
		}
		tester.Scroll(ui.Point{X: rect.X + rect.W/2, Y: rect.Y + rect.H + 120}, 0, dy)
	}
	clicked := false
	for i := 0; i < 30; i++ {
		if err := tester.Click("Print"); err == nil {
			clicked = true
			break
		}
		scrollSettings(100)
	}
	if !clicked {
		t.Fatal("could not click Print choice inside SettingsPopover")
	}
	if app.toolbarState.TextStyle.Peek() != string(handwrite.StylePrint) ||
		app.canvasCtrl.TextStyle() != handwrite.StylePrint {
		t.Fatalf("Settings -> Canvas sync failed: toolbar=%q canvas=%q",
			app.toolbarState.TextStyle.Peek(), app.canvasCtrl.TextStyle())
	}

	// 2. Close Settings, enter ToolText via 'T', open inline text overlay, and click
	//    "Handwriting" pill inside the inline overlay -> MUST sync back to ToolbarState!
	app.toolbarState.SettingsOpen.Set(false)
	tester.Frame()
	if !app.HandleKeyDown(ui.KeyEvent{Key: ui.KeyT}) {
		t.Fatal("expected 'T' to enter ToolText")
	}
	app.canvasCtrl.BeginTextInput(220, 220)
	app.canvasCtrl.SetTextInputContent("演示打印体")
	tester.Frame()

	if err := tester.Click("Handwriting"); err != nil {
		t.Fatalf("Click(Handwriting) on inline text overlay failed: %v", err)
	}
	tester.Frame()
	if app.canvasCtrl.TextStyle() != handwrite.StyleHandwriting ||
		app.toolbarState.TextStyle.Peek() != string(handwrite.StyleHandwriting) {
		t.Fatalf("Inline overlay -> ToolbarState sync failed: toolbar=%q canvas=%q",
			app.toolbarState.TextStyle.Peek(), app.canvasCtrl.TextStyle())
	}

	// 3. Flip back to Print in inline overlay and commit -> commits Print stroke to Document.
	if err := tester.Click("Print"); err != nil {
		t.Fatalf("Click(Print) on inline text overlay failed: %v", err)
	}
	tester.Frame()
	if app.toolbarState.TextStyle.Peek() != string(handwrite.StylePrint) {
		t.Fatalf("expected ToolbarState synced to print, got %q", app.toolbarState.TextStyle.Peek())
	}
	if !app.canvasCtrl.CommitTextInput() {
		t.Fatal("expected CommitTextInput() to commit Print text stroke")
	}
	tester.Frame()
	if app.doc.Count() != 1 {
		t.Fatalf("expected 1 committed Print stroke, got %d", app.doc.Count())
	}
}
