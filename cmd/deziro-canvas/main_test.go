package main

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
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
		ignoreMouse:   true,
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
	if !opts.IgnoreMouseEvents {
		t.Fatal("expected IgnoreMouseEvents=true by default")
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

	// Press Alt+D -> enters Draw Mode (Pen), snaps window to projector, disables pass-through.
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

func TestDrawModeInitialFocusAndEscapeRetention(t *testing.T) {
	host := newFakeHost()
	app := NewAppController(host)

	// Simulate `--draw`: enter Pen Draw Mode BEFORE Mount(c) runs.
	app.SetMode(ink.ToolPen)

	tester := ui.NewTester(func() {
		app.Mount(ui.Current())
	}, 1280, 720)
	defer tester.Close()
	tester.Frame()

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

	// 3. Hold-to-Draw via Space + hover MoveTo (zero mouse press!) must commit a stroke.
	tester.MoveTo(ui.Point{X: 260, Y: 280})
	tester.Frame()
	tester.KeyPress(0, ui.KeySpace)
	tester.Advance(16 * time.Millisecond)
	tester.MoveTo(ui.Point{X: 340, Y: 310})
	tester.Advance(16 * time.Millisecond)
	tester.MoveTo(ui.Point{X: 430, Y: 340})
	tester.Advance(16 * time.Millisecond)
	tester.KeyRelease(0, ui.KeySpace)
	tester.Frame()

	if app.doc.Count() != 1 {
		t.Fatalf("expected Space Hold-to-Draw stroke after Escape to commit 1 stroke, got %d", app.doc.Count())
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

func TestParseFlags(t *testing.T) {
	opts, err := parseFlags([]string{"--version", "--draw"})
	if err != nil {
		t.Fatalf("parseFlags failed: %v", err)
	}
	if !opts.showVersion || !opts.startDraw {
		t.Fatalf("unexpected flags: %+v", opts)
	}
}
