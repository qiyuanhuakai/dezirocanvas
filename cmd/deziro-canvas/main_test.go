package main

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/dezirocanvas/internal/canvas"
	"github.com/qiyuanhuakai/dezirocanvas/internal/i18n"
	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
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

	bounds          mygo.Rectangle
	boundsCalls     int
	ignoreMouse     bool
	ignoreCalls     []bool
	showInactiveCnt int
	hideCnt         int
	quitCnt         int
	unregisterCnt   int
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
	altD()
	if got := app.toolbarState.Mode.Peek(); got != ink.ToolPassThrough {
		t.Fatalf("expected ToolPassThrough after first Alt+D, got %v", got)
	}
	if !host.ignoreMouse {
		t.Fatal("expected IgnoreMouseEvents=true in Pass-through Mode")
	}

	// Press Alt+D again -> re-enters Draw Mode (Pen), snaps window to projector, disables pass-through.
	altD()

	if got := app.toolbarState.Mode.Peek(); got != ink.ToolPen {
		t.Fatalf("expected ToolPen after Alt+D, got %v", got)
	}
	if got := app.canvasCtrl.Mode(); got != ink.ToolPen {
		t.Fatalf("expected canvas ToolPen, got %v", got)
	}
	if host.ignoreMouse {
		t.Fatal("expected IgnoreMouseEvents=false in Draw Mode")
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
	if !host.ignoreMouse {
		t.Fatal("expected IgnoreMouseEvents=true in Pass-through Mode")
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

	// Scroll to Language selector and click English & Esperanto -> verifies OnLocaleChange -> canvasCtrl + ZoomBox.
	scrollSettings(400)
	if err := tester.Click("English"); err != nil {
		t.Fatalf("Click(English) in Settings: %v", err)
	}
	if got := app.canvasCtrl.Locale(); got != i18n.LocaleEn {
		t.Fatalf("expected clicking English to propagate to canvasCtrl, got %v", got)
	}
	if got := app.canvasCtrl.ZoomBox().Locale(); got != i18n.LocaleEn {
		t.Fatalf("expected clicking English to propagate to ZoomBox, got %v", got)
	}

	if err := tester.Click("Esperanto"); err != nil {
		t.Fatalf("Click(Esperanto) in Settings: %v", err)
	}
	if got := app.canvasCtrl.Locale(); got != i18n.LocaleEo {
		t.Fatalf("expected clicking Esperanto to propagate to canvasCtrl, got %v", got)
	}
	if got := app.canvasCtrl.ZoomBox().Locale(); got != i18n.LocaleEo {
		t.Fatalf("expected clicking Esperanto to propagate to ZoomBox, got %v", got)
	}

	// Switch back to English and test sliders + handwriting-feel switches end-to-end into canvasCtrl.
	scrollSettings(200)
	if err := tester.Click("English"); err != nil {
		t.Fatalf("Click(English) second time: %v", err)
	}
	scrollSettings(-600)

	// Pressure Thinning slider -> OnThinningChange -> canvasCtrl.Thinning()
	if err := tester.Focus("Pressure Thinning Slider"); err != nil {
		t.Fatalf("Focus(Pressure Thinning Slider): %v", err)
	}
	tester.Key(0, ui.KeyRight)
	if got := app.canvasCtrl.Thinning(); got <= ink.DefaultPenThinning {
		t.Fatalf("expected Thinning slider step to update canvasCtrl.Thinning() > %v, got %v", ink.DefaultPenThinning, got)
	}

	// Slowdown Ratio slider -> OnPrecisionScaleChange -> canvasCtrl.PrecisionScale()
	if err := tester.Focus("Slowdown Ratio Slider"); err != nil {
		t.Fatalf("Focus(Slowdown Ratio Slider): %v", err)
	}
	tester.Key(0, ui.KeyRight)
	if got := app.canvasCtrl.PrecisionScale(); got <= ink.DefaultPrecisionScale {
		t.Fatalf("expected Slowdown Ratio slider step to update canvasCtrl.PrecisionScale() > %v, got %v", ink.DefaultPrecisionScale, got)
	}

	// Precision Slowdown / Post-Stroke Beautify / 1-Frame Prediction switches -> canvasCtrl
	if err := tester.Click("Precision Slowdown"); err != nil {
		t.Fatalf("Click(Precision Slowdown): %v", err)
	}
	if app.canvasCtrl.SniperSlowdown() {
		t.Fatal("expected clicking Precision Slowdown switch to disable canvasCtrl.SniperSlowdown")
	}

	if err := tester.Click("Post-Stroke Beautify"); err != nil {
		t.Fatalf("Click(Post-Stroke Beautify): %v", err)
	}
	if app.canvasCtrl.BeautifyEnabled() {
		t.Fatal("expected clicking Post-Stroke Beautify switch to disable canvasCtrl.BeautifyEnabled")
	}

	if err := tester.Click("1-Frame Prediction"); err != nil {
		t.Fatalf("Click(1-Frame Prediction): %v", err)
	}
	if app.canvasCtrl.PredictionEnabled() {
		t.Fatal("expected clicking 1-Frame Prediction switch to disable canvasCtrl.PredictionEnabled")
	}

	// Zoom Box Scale & Dwell sliders -> OnZoomScaleChange / OnZoomDwellChange -> canvasCtrl
	if err := tester.Focus("Zoom Box Scale Slider"); err != nil {
		t.Fatalf("Focus(Zoom Box Scale Slider): %v", err)
	}
	tester.Key(0, ui.KeyRight)
	if got := app.canvasCtrl.ZoomScale(); got <= canvas.DefaultZoomScale {
		t.Fatalf("expected Zoom Scale slider step to update canvasCtrl.ZoomScale() > %v, got %v", canvas.DefaultZoomScale, got)
	}

	if err := tester.Focus("Zoom Box Dwell Delay Slider"); err != nil {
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
