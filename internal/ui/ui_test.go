package ui

import (
	"math"
	"strings"
	"testing"

	mygoui "github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
)

func TestThemeManagerModesAndSystemFollow(t *testing.T) {
	tm := NewThemeManager(ThemeSystem, false)
	if tm.Mode() != ThemeSystem || tm.IsDark() || tm.ResolvedMode() != "light" {
		t.Fatalf("initial state = (%v, dark=%v, resolved=%q), want (system, false, light)", tm.Mode(), tm.IsDark(), tm.ResolvedMode())
	}

	var events []string
	tm.OnChange(func(mode ThemeMode, dark bool) {
		if dark {
			events = append(events, string(mode)+":dark")
		} else {
			events = append(events, string(mode)+":light")
		}
	})

	// System dark flip updates resolved theme when in ThemeSystem.
	tm.SetSystemDark(true)
	if !tm.IsDark() || tm.ResolvedMode() != "dark" || !tm.DarkSignal().Peek() {
		t.Fatalf("expected dark after SetSystemDark(true), got dark=%v", tm.IsDark())
	}
	if tm.Theme() != tm.DarkTheme() || tm.ThemeSignal().Peek() != tm.DarkTheme() {
		t.Fatal("Theme() / ThemeSignal() did not switch to DarkTheme")
	}

	// Explicit Light overrides system dark.
	tm.SetMode(ThemeLight)
	if tm.IsDark() || tm.ResolvedMode() != "light" {
		t.Fatalf("expected light mode, got dark=%v", tm.IsDark())
	}
	tm.SetSystemDark(false)
	tm.SetSystemDark(true)
	if tm.IsDark() {
		t.Fatal("explicit ThemeLight must ignore SetSystemDark changes")
	}

	// Explicit Dark overrides system light.
	tm.SetMode(ThemeDark)
	tm.SetSystemDark(false)
	if !tm.IsDark() || tm.Theme() != tm.DarkTheme() {
		t.Fatal("explicit ThemeDark must ignore SetSystemDark(false)")
	}

	// CycleMode: Dark -> System (resolved light) -> Dark -> ...
	if got := tm.CycleMode(); got != ThemeSystem || tm.IsDark() {
		t.Fatalf("CycleMode from Dark = (%v, dark=%v), want (system, false)", got, tm.IsDark())
	}
	if got := tm.CycleMode(); got != ThemeDark || !tm.IsDark() {
		t.Fatalf("CycleMode from System(light) = (%v, dark=%v), want (dark, true)", got, tm.IsDark())
	}

	if len(events) < 4 {
		t.Fatalf("expected >=4 OnChange notifications, got %v", events)
	}

	// Verify deziro-ui tokens & pattern factories produce distinct light/dark styles.
	tm.SetMode(ThemeLight)
	lightTokens := tm.Tokens()
	_ = tm.Kit()
	_ = tm.DynamicKit()
	_ = tm.FloatingPanelAppearance()
	if tm.ToolbarPattern() == nil || tm.FormPattern() == nil || tm.InputsPattern() == nil {
		t.Fatal("expected non-nil deziro-ui patterns in light mode")
	}

	tm.SetMode(ThemeDark)
	darkTokens := tm.Tokens()
	if lightTokens.Background == darkTokens.Background || lightTokens.Text == darkTokens.Text {
		t.Fatalf("light and dark tokens should differ: light=%+v dark=%+v", lightTokens, darkTokens)
	}
	if tm.ToolbarPattern() == nil || tm.FormPattern() == nil || tm.InputsPattern() == nil {
		t.Fatal("expected non-nil deziro-ui patterns in dark mode")
	}
}

func TestColorPresetsAndEncoding(t *testing.T) {
	quick := ColorPresets()
	if len(quick) != 5 {
		t.Fatalf("len(ColorPresets()) = %d, want 5", len(quick))
	}
	seenID := map[string]bool{}
	seenRGBA := map[uint32]bool{}

	for _, p := range AllColorPresets() {
		if p.ID == "" || p.Name == "" || !strings.HasPrefix(p.Hex, "#") {
			t.Fatalf("malformed preset: %+v", p)
		}
		if seenID[p.ID] {
			t.Fatalf("duplicate preset ID %q", p.ID)
		}
		seenID[p.ID] = true
		if seenRGBA[p.RGBA] {
			t.Fatalf("duplicate preset RGBA 0x%08X", p.RGBA)
		}
		seenRGBA[p.RGBA] = true

		r, g, b, a := UnpackRGBA(p.RGBA)
		if a != 255 {
			t.Fatalf("preset %s alpha = %d, want 255", p.ID, a)
		}
		if PackRGBA(r, g, b, a) != p.RGBA {
			t.Fatalf("PackRGBA roundtrip failed for %s", p.ID)
		}
		c := ColorFromRGBA(p.RGBA)
		if c.R != r || c.G != g || c.B != b || c.A != a {
			t.Fatalf("ColorFromRGBA mismatch for %s: got %+v", p.ID, c)
		}
		found, ok := PresetByRGBA(p.RGBA)
		if !ok || found.ID != p.ID {
			t.Fatalf("PresetByRGBA(0x%08X) = (%+v, %v), want %s", p.RGBA, found, ok, p.ID)
		}
	}

	if len(ExpandedColorPresets()) < 6 {
		t.Fatalf("expected >=6 expanded presets, got %d", len(ExpandedColorPresets()))
	}
	if _, ok := PresetByRGBA(0x12345678); ok {
		t.Fatal("expected PresetByRGBA to return false for unknown color")
	}
}

func TestSmoothingToOneEuroMapping(t *testing.T) {
	low := SmoothingToOneEuro(0.0)
	mid := SmoothingToOneEuro(0.5)
	high := SmoothingToOneEuro(1.0)

	// Must match ink.OneEuroConfigFromSmoothing verbatim.
	wantMid := ink.OneEuroConfigFromSmoothing(0.5)
	if mid != wantMid {
		t.Fatalf("SmoothingToOneEuro(0.5) = %+v, want %+v", mid, wantMid)
	}

	// Strictly monotonic decrease in MinCutoff and Beta as smoothing increases.
	prev := SmoothingToOneEuro(0.0)
	for i := 1; i <= 20; i++ {
		s := float64(i) / 20.0
		cur := SmoothingToOneEuro(s)
		if cur.MinCutoff >= prev.MinCutoff {
			t.Fatalf("MinCutoff not strictly decreasing at s=%.2f: %v >= %v", s, cur.MinCutoff, prev.MinCutoff)
		}
		if cur.Beta >= prev.Beta {
			t.Fatalf("Beta not strictly decreasing at s=%.2f: %v >= %v", s, cur.Beta, prev.Beta)
		}
		if !cur.CornerPreservation || cur.DCutoff <= 0 {
			t.Fatalf("invalid OneEuroConfig at s=%.2f: %+v", s, cur)
		}
		prev = cur
	}

	if !(low.MinCutoff > mid.MinCutoff && mid.MinCutoff > high.MinCutoff) {
		t.Fatalf("unexpected MinCutoff order: low=%v mid=%v high=%v", low.MinCutoff, mid.MinCutoff, high.MinCutoff)
	}

	// Clamping & NaN safety.
	if SmoothingToOneEuro(-5) != low {
		t.Fatal("negative smoothing did not clamp to 0.0")
	}
	if SmoothingToOneEuro(99) != high {
		t.Fatal("smoothing > 1 did not clamp to 1.0")
	}
	if ClampSmoothing(math.NaN()) != DefaultSmoothing {
		t.Fatal("NaN smoothing did not fallback to DefaultSmoothing")
	}
	if ClampStrokeWidth(0) != MinStrokeWidth || ClampStrokeWidth(100) != MaxStrokeWidth || ClampStrokeWidth(math.NaN()) != DefaultStrokeWidth {
		t.Fatal("ClampStrokeWidth failed edge cases")
	}

	if got := FormatStrokeWidth(6); got != "6.0 px" {
		t.Fatalf("FormatStrokeWidth(6) = %q, want %q", got, "6.0 px")
	}
	summary := FormatSmoothingSummary(0.5)
	if !strings.Contains(summary, "50%") || !strings.Contains(summary, "Hz") {
		t.Fatalf("unexpected FormatSmoothingSummary(0.5): %q", summary)
	}
}

func TestToolbarStateOpacityStatusAndEdgeDocking(t *testing.T) {
	st := NewToolbarState()

	// Default pass-through status.
	if st.Mode.Peek() != ink.ToolPassThrough || st.StatusActive() || st.StatusText() != "Pass-through" {
		t.Fatalf("unexpected initial toolbar state: mode=%v active=%v text=%q", st.Mode.Peek(), st.StatusActive(), st.StatusText())
	}

	// TogglePassThrough restores LastDrawMode (Pen by default), then remembers Highlighter.
	if next := st.TogglePassThrough(); next != ink.ToolPen {
		t.Fatalf("first TogglePassThrough() = %v, want Pen", next)
	}
	if !st.StatusActive() || !strings.Contains(st.StatusText(), "Hold Space") {
		t.Fatalf("unexpected Pen status: active=%v text=%q", st.StatusActive(), st.StatusText())
	}

	st.SetHoldKey(ink.HoldKeyZ)
	if !strings.Contains(st.StatusText(), "Hold Z") {
		t.Fatalf("expected Hold Z in status text, got %q", st.StatusText())
	}
	st.SetHoldToDraw(false)
	if !strings.Contains(st.StatusText(), "Draw") {
		t.Fatalf("expected Draw in status text when HoldToDraw=false, got %q", st.StatusText())
	}

	st.SetMode(ink.ToolHighlighter)
	if next := st.TogglePassThrough(); next != ink.ToolPassThrough {
		t.Fatalf("expected ToolPassThrough, got %v", next)
	}
	if next := st.TogglePassThrough(); next != ink.ToolHighlighter {
		t.Fatalf("expected remembered ToolHighlighter, got %v", next)
	}

	st.SetDrawing(true)
	if !strings.Contains(st.StatusText(), "Inking") {
		t.Fatalf("expected Inking status while drawing, got %q", st.StatusText())
	}

	// Opacity rules: dimmed while drawing, full on hover or popover open.
	if op := ComputeToolbarOpacity(true, false, false, true); op != ToolbarOpacityDimmed {
		t.Fatalf("drawing opacity = %v, want %v", op, ToolbarOpacityDimmed)
	}
	if op := ComputeToolbarOpacity(true, true, false, true); op != ToolbarOpacityActive {
		t.Fatalf("hovered while drawing opacity = %v, want %v", op, ToolbarOpacityActive)
	}
	if op := ComputeToolbarOpacity(true, false, true, true); op != ToolbarOpacityActive {
		t.Fatalf("popover open while drawing opacity = %v, want %v", op, ToolbarOpacityActive)
	}
	if op := ComputeToolbarOpacity(true, false, false, false); op != ToolbarOpacityIdle {
		t.Fatalf("auto-dim disabled opacity = %v, want %v", op, ToolbarOpacityIdle)
	}
	if op := ComputeToolbarOpacity(false, false, false, true); op != ToolbarOpacityIdle {
		t.Fatalf("idle opacity = %v, want %v", op, ToolbarOpacityIdle)
	}

	// Edge docking calculations on a 1920x1080 screen.
	const screenW, screenH, tbW, tbH, margin float32 = 1920, 1080, 760, 48, 16
	if _, edge := SnapToEdge(mygoui.Point{X: 0, Y: 10}, tbW, tbH, screenW, screenH, margin); edge != DockTop {
		t.Fatalf("near top snapped to %v, want top", edge)
	}
	if snapped, edge := SnapToEdge(mygoui.Point{X: 0, Y: 980}, tbW, tbH, screenW, screenH, margin); edge != DockBottom {
		t.Fatalf("near bottom snapped to %v, want bottom (offset=%+v)", edge, snapped)
	}
	if _, edge := SnapToEdge(mygoui.Point{X: -800, Y: 400}, tbW, tbH, screenW, screenH, margin); edge != DockLeft {
		t.Fatalf("near left snapped to %v, want left", edge)
	}
	if _, edge := SnapToEdge(mygoui.Point{X: 800, Y: 400}, tbW, tbH, screenW, screenH, margin); edge != DockRight {
		t.Fatalf("near right snapped to %v, want right", edge)
	}
}

func TestToolbarAndSettingsHeadlessInteraction(t *testing.T) {
	tm := NewThemeManager(ThemeLight, false)
	st := NewToolbarState()
	st.SetHistoryState(true, true)

	var (
		modeChanges    []ink.ToolMode
		colorChanges   []uint32
		widthChanges   []float64
		smoothChanges  []float64
		smoothConfigs  []ink.OneEuroConfig
		holdToDrawVals []bool
		holdKeyVals    []ink.HoldKey
		snapVals       []bool
		themeChanges   []ThemeMode
		zoomToggles    int
		undoClicks     int
		redoClicks     int
		clearClicks    int
		minimizeClicks int
		quitClicks     int
	)

	cb := ToolbarCallbacks{
		OnModeChange:        func(m ink.ToolMode) { modeChanges = append(modeChanges, m) },
		OnColorChange:       func(c uint32) { colorChanges = append(colorChanges, c) },
		OnStrokeWidthChange: func(w float64) { widthChanges = append(widthChanges, w) },
		OnSmoothingChange: func(s float64, cfg ink.OneEuroConfig) {
			smoothChanges = append(smoothChanges, s)
			smoothConfigs = append(smoothConfigs, cfg)
		},
		OnHoldToDrawChange:    func(v bool) { holdToDrawVals = append(holdToDrawVals, v) },
		OnHoldKeyChange:       func(k ink.HoldKey) { holdKeyVals = append(holdKeyVals, k) },
		OnShapeSnappingChange: func(v bool) { snapVals = append(snapVals, v) },
		OnThemeChange:         func(m ThemeMode, _ bool) { themeChanges = append(themeChanges, m) },
		OnToggleZoomBox:       func() { zoomToggles++ },
		OnUndo:                func() { undoClicks++ },
		OnRedo:                func() { redoClicks++ },
		OnClear:               func() { clearClicks++ },
		OnMinimize:            func() { minimizeClicks++ },
		OnQuit:                func() { quitClicks++ },
	}

	view := mygoui.NewTester(func() {
		c := mygoui.Current()
		tm.ApplyContext(c)
		MountToolbar(c, tm, st, cb)
	}, 1280, 720)

	// 1. Mode switcher buttons.
	for _, tc := range []struct {
		label string
		want  ink.ToolMode
	}{
		{"Pen", ink.ToolPen},
		{"Highlighter", ink.ToolHighlighter},
		{"Laser", ink.ToolLaser},
		{"Eraser", ink.ToolEraser},
		{"Pass-through", ink.ToolPassThrough},
	} {
		if err := view.Click(tc.label); err != nil {
			t.Fatalf("Click(%q): %v", tc.label, err)
		}
		if st.Mode.Peek() != tc.want {
			t.Fatalf("after clicking %q, mode = %v, want %v", tc.label, st.Mode.Peek(), tc.want)
		}
	}
	if len(modeChanges) != 5 {
		t.Fatalf("expected 5 mode callbacks, got %v", modeChanges)
	}

	// 2. Quick color swatch click.
	if err := view.Click("Bright Yellow"); err != nil {
		t.Fatalf("Click(Bright Yellow): %v", err)
	}
	wantYellow := ColorPresets()[1].RGBA
	if st.Color.Peek() != wantYellow || len(colorChanges) != 1 || colorChanges[0] != wantYellow {
		t.Fatalf("color = 0x%08X (cb=%v), want 0x%08X", st.Color.Peek(), colorChanges, wantYellow)
	}

	// 3. Expanded color palette popover.
	if err := view.Click("More Colors"); err != nil {
		t.Fatalf("Click(More Colors): %v", err)
	}
	if !st.PaletteOpen.Peek() {
		t.Fatal("expected PaletteOpen=true after clicking More Colors")
	}
	if err := view.Click("Emerald Green"); err != nil {
		t.Fatalf("Click(Emerald Green): %v", err)
	}
	wantEmerald := ExpandedColorPresets()[0].RGBA
	if st.Color.Peek() != wantEmerald || st.PaletteOpen.Peek() {
		t.Fatalf("after picking Emerald Green: color=0x%08X paletteOpen=%v", st.Color.Peek(), st.PaletteOpen.Peek())
	}

	// 4. Auxiliary actions: Zoom Box, Theme, Undo, Redo, Clear, Minimize, Quit.
	for _, label := range []string{"Zoom Box", "Theme", "Undo", "Redo", "Clear", "Minimize", "Quit"} {
		if err := view.Click(label); err != nil {
			t.Fatalf("Click(%q): %v", label, err)
		}
	}
	if !st.ZoomBoxOpen.Peek() || zoomToggles != 1 {
		t.Fatalf("Zoom Box state=(%v, %d), want (true, 1)", st.ZoomBoxOpen.Peek(), zoomToggles)
	}
	if undoClicks != 1 || redoClicks != 1 || clearClicks != 1 || minimizeClicks != 1 || quitClicks != 1 {
		t.Fatalf("unexpected action counts: undo=%d redo=%d clear=%d min=%d quit=%d",
			undoClicks, redoClicks, clearClicks, minimizeClicks, quitClicks)
	}
	if len(themeChanges) != 1 || tm.Mode() != ThemeDark || !tm.IsDark() {
		t.Fatalf("expected Theme cycle Light->Dark, got mode=%v dark=%v cb=%v", tm.Mode(), tm.IsDark(), themeChanges)
	}

	// 5. Open Settings Popover and interact with Switches + Segmented Choices.
	if err := view.Click("Settings"); err != nil {
		t.Fatalf("Click(Settings): %v", err)
	}
	if !st.SettingsOpen.Peek() {
		t.Fatal("expected SettingsOpen=true after clicking Settings")
	}

	// Interact with deziro-ui Stroke Width & Smoothing sliders via keyboard.
	if err := view.Focus("Stroke Width Slider"); err != nil {
		t.Fatalf("Focus(Stroke Width Slider): %v", err)
	}
	view.Key(0, mygoui.KeyRight)
	if st.StrokeWidth.Peek() <= DefaultStrokeWidth || len(widthChanges) == 0 {
		t.Fatalf("Stroke Width slider did not step up: val=%v cb=%v", st.StrokeWidth.Peek(), widthChanges)
	}

	if err := view.Focus("Smoothing Slider"); err != nil {
		t.Fatalf("Focus(Smoothing Slider): %v", err)
	}
	view.Key(0, mygoui.KeyRight)
	if st.Smoothing.Peek() <= DefaultSmoothing || len(smoothChanges) == 0 || len(smoothConfigs) == 0 {
		t.Fatalf("Smoothing slider did not step up: val=%v cb=%v", st.Smoothing.Peek(), smoothChanges)
	}
	if smoothConfigs[0].MinCutoff >= SmoothingToOneEuro(DefaultSmoothing).MinCutoff {
		t.Fatalf("expected stricter MinCutoff after increasing smoothing, got %+v", smoothConfigs[0])
	}

	// Switch trigger key to Z while Hold-to-Draw is enabled.
	if err := view.Click("Z"); err != nil {
		t.Fatalf("Click(Z): %v", err)
	}
	if st.HoldKey.Peek() != ink.HoldKeyZ || len(holdKeyVals) != 1 || holdKeyVals[0] != ink.HoldKeyZ {
		t.Fatalf("HoldKey = %v (cb=%v), want Z", st.HoldKey.Peek(), holdKeyVals)
	}

	// Toggle Hold-to-Draw and Dwell Shape Snapping switches.
	if err := view.Click("Hold-to-Draw (Keyboard Pen)"); err != nil {
		t.Fatalf("Click(Hold-to-Draw): %v", err)
	}
	if st.HoldToDraw.Peek() || len(holdToDrawVals) != 1 || holdToDrawVals[0] {
		t.Fatalf("HoldToDraw = %v (cb=%v), want false", st.HoldToDraw.Peek(), holdToDrawVals)
	}

	if err := view.Click("Dwell Shape Snapping"); err != nil {
		t.Fatalf("Click(Dwell Shape Snapping): %v", err)
	}
	if st.ShapeSnapping.Peek() || len(snapVals) != 1 || snapVals[0] {
		t.Fatalf("ShapeSnapping = %v (cb=%v), want false", st.ShapeSnapping.Peek(), snapVals)
	}

	// Switch theme to Light right inside Settings Popover and verify popover stays open.
	if err := view.Click("Light"); err != nil {
		t.Fatalf("Click(Light): %v", err)
	}
	if tm.Mode() != ThemeLight || tm.IsDark() || !st.SettingsOpen.Peek() {
		t.Fatalf("after clicking Light inside Settings: mode=%v dark=%v settingsOpen=%v", tm.Mode(), tm.IsDark(), st.SettingsOpen.Peek())
	}

	// Render a final frame after all state mutations to ensure zero paint/layout panics.
	view.Frame()
}
