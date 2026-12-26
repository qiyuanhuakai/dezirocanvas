package ui

import (
	"math"
	"strings"
	"testing"
	"time"

	mygoui "github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/dezirocanvas/internal/i18n"
	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
)

func TestThemeManagerModesAndSystemFollow(t *testing.T) {
	tm := NewThemeManager(ThemeSystem, false)
	if tm.Mode() != ThemeSystem || tm.IsDark() || tm.ResolvedMode() != "light" {
		t.Fatalf("initial state = (%v, dark=%v, resolved=%q), want (system, false, light)", tm.Mode(), tm.IsDark(), tm.ResolvedMode())
	}

	// Verify default surface theme is FlatWhite (平白, "macos") with v0.8.1 desktop recipe preset & 8px button radius.
	if tm.Surface() != SurfaceFlatWhite || tm.Surface().RecipeID() != "macos" {
		t.Fatalf("initial surface = (%v, recipe=%q), want (macos, macos)", tm.Surface(), tm.Surface().RecipeID())
	}
	if id, mode := tm.Kit().DesktopPreset(); id != "macos" || mode != "light" {
		t.Fatalf("FlatWhite DesktopPreset() = (%q, %q), want (macos, light)", id, mode)
	}
	if r := tm.ButtonRadius(nil); r != 8 {
		t.Fatalf("FlatWhite ButtonRadius(nil) = %v, want 8", r)
	}
	if v := tm.activeVariant(); v.hasGlassBackdrop || v.dialogRadius != 14 {
		t.Fatalf("FlatWhite variant = (glass=%v, dialogRadius=%v), want (false, 14)", v.hasGlassBackdrop, v.dialogRadius)
	}

	// Verify localized SurfaceTheme labels across all 3 locales and normalization.
	if SurfaceFlatWhite.LabelFor(i18n.LocaleZhCN) != "平白" ||
		SurfaceFlatWhite.LabelFor(i18n.LocaleEn) != "FlatWhite" ||
		SurfaceFlatWhite.LabelFor(i18n.LocaleEo) != "Plata blanko" ||
		SurfaceLiquidGlass.LabelFor(i18n.LocaleZhCN) != "液态玻璃" ||
		SurfaceLiquidGlass.LabelFor(i18n.LocaleEn) != "Liquid Glass" ||
		SurfaceLiquidGlass.LabelFor(i18n.LocaleEo) != "Likva vitro" {
		t.Fatalf("unexpected SurfaceTheme.LabelFor results")
	}
	if NormalizeSurfaceTheme("liquid-glass") != SurfaceLiquidGlass ||
		NormalizeSurfaceTheme("液态玻璃") != SurfaceLiquidGlass ||
		NormalizeSurfaceTheme("macos") != SurfaceFlatWhite ||
		NormalizeSurfaceTheme("平白") != SurfaceFlatWhite ||
		NormalizeSurfaceTheme("unknown") != SurfaceFlatWhite {
		t.Fatal("NormalizeSurfaceTheme failed")
	}

	var surfaceEvents []SurfaceTheme
	tm.OnSurfaceChange(func(s SurfaceTheme) {
		surfaceEvents = append(surfaceEvents, s)
	})

	// Switch live to Liquid Glass (液态玻璃, "liquid-glass") -> v0.8.1 automatic desktop recipe preset,
	// 8px window button radius (per desktoprecipe.Design.Window), 16px dialog radius, and desktop.Backdrop blur.
	tm.SetSurface(SurfaceLiquidGlass)
	if tm.Surface() != SurfaceLiquidGlass || tm.SurfaceSignal().Peek() != SurfaceLiquidGlass {
		t.Fatalf("after SetSurface(LiquidGlass): surface=%v sig=%v", tm.Surface(), tm.SurfaceSignal().Peek())
	}
	if id, mode := tm.Kit().DesktopPreset(); id != "liquid-glass" || mode != "light" {
		t.Fatalf("Liquid Glass DesktopPreset() = (%q, %q), want (liquid-glass, light)", id, mode)
	}
	if r := tm.ButtonRadius(nil); r != 8 {
		t.Fatalf("Liquid Glass ButtonRadius(nil) = %v, want 8", r)
	}
	if v := tm.activeVariant(); !v.hasGlassBackdrop || v.dialogRadius != 16 || len(v.cardHighlights) == 0 {
		t.Fatalf("Liquid Glass variant = (glass=%v, dialogRadius=%v, highlights=%d), want (true, 16, >0)",
			v.hasGlassBackdrop, v.dialogRadius, len(v.cardHighlights))
	}
	if len(surfaceEvents) != 1 || surfaceEvents[0] != SurfaceLiquidGlass {
		t.Fatalf("expected 1 OnSurfaceChange(liquid-glass), got %v", surfaceEvents)
	}
	tm.SetSurface(SurfaceFlatWhite)
	if r := tm.ButtonRadius(nil); r != 8 || len(surfaceEvents) != 2 {
		t.Fatalf("after switching back to FlatWhite: radius=%v events=%v", r, surfaceEvents)
	}

	// Verify localized ThemeMode labels across all 3 locales.
	if ThemeLight.LabelFor(i18n.LocaleZhCN) != "浅色" ||
		ThemeDark.LabelFor(i18n.LocaleEn) != "Dark" ||
		ThemeSystem.LabelFor(i18n.LocaleEo) != "Sistemo" {
		t.Fatalf("unexpected ThemeMode.LabelFor results: zh=%q en=%q eo=%q",
			ThemeLight.LabelFor(i18n.LocaleZhCN),
			ThemeDark.LabelFor(i18n.LocaleEn),
			ThemeSystem.LabelFor(i18n.LocaleEo))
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

	// Verify Liquid Glass dark & light tokens also differ from FlatWhite and produce non-nil patterns
	// backed by v0.8.1's automatic desktoprecipe.Design.Window palette (8px radius, opaque host surface/border).
	tm.SetSurface(SurfaceLiquidGlass)
	tm.SetMode(ThemeLight)
	lgLight := tm.Tokens()
	if id, mode := tm.Kit().DesktopPreset(); id != "liquid-glass" || mode != "light" {
		t.Fatalf("Liquid Glass light DesktopPreset() = (%q, %q), want (liquid-glass, light)", id, mode)
	}
	tm.SetMode(ThemeDark)
	lgDark := tm.Tokens()
	if id, mode := tm.Kit().DesktopPreset(); id != "liquid-glass" || mode != "dark" {
		t.Fatalf("Liquid Glass dark DesktopPreset() = (%q, %q), want (liquid-glass, dark)", id, mode)
	}
	if lgLight.Background == lgDark.Background || lgLight.Radius != 8 || lgDark.Radius != 8 {
		t.Fatalf("unexpected Liquid Glass tokens: light=%+v dark=%+v", lgLight, lgDark)
	}
	if lgDark.Background == darkTokens.Background || lgDark.Border == darkTokens.Border {
		t.Fatalf("expected Liquid Glass dark palette (%q, %q) to differ from FlatWhite (%q, %q)",
			lgDark.Background, lgDark.Border, darkTokens.Background, darkTokens.Border)
	}
	if tm.FloatingPanelAppearance().Square || tm.FloatingPanelAppearance().BackdropTintPower != 1 {
		t.Fatalf("unexpected FloatingPanelAppearance: %+v", tm.FloatingPanelAppearance())
	}
	if tm.ToolbarPattern() == nil || tm.FormPattern() == nil || tm.InputsPattern() == nil {
		t.Fatal("expected non-nil deziro-ui patterns in Liquid Glass dark mode")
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
		if gotHex := FormatHexRGB(p.RGBA); gotHex != p.Hex {
			t.Fatalf("FormatHexRGB(0x%08X) = %q, want %q", p.RGBA, gotHex, p.Hex)
		}
		c := ColorFromRGBA(p.RGBA)
		if c.R != r || c.G != g || c.B != b || c.A != a {
			t.Fatalf("ColorFromRGBA mismatch for %s: got %+v", p.ID, c)
		}
		found, ok := PresetByRGBA(p.RGBA)
		if !ok || found.ID != p.ID {
			t.Fatalf("PresetByRGBA(0x%08X) = (%+v, %v), want %s", p.RGBA, found, ok, p.ID)
		}
		for _, loc := range i18n.SupportedLocales() {
			if strings.TrimSpace(p.LocalizedName(loc)) == "" {
				t.Fatalf("preset %s has empty localized name for %q", p.ID, loc)
			}
		}
	}

	if len(ExpandedColorPresets()) < 6 {
		t.Fatalf("expected >=6 expanded presets, got %d", len(ExpandedColorPresets()))
	}
	if _, ok := PresetByRGBA(0x12345678); ok {
		t.Fatal("expected PresetByRGBA to return false for unknown color")
	}
}

func TestSettingsClampingFormattingAndSmoothing(t *testing.T) {
	// Verify tuned defaults match ink-tuner & ZoomBox specs.
	if DefaultStrokeWidth != 3.5 {
		t.Fatalf("DefaultStrokeWidth = %v, want 3.5", DefaultStrokeWidth)
	}
	if DefaultThinning != 0.25 {
		t.Fatalf("DefaultThinning = %v, want 0.25", DefaultThinning)
	}
	if DefaultPrecisionScale != 0.50 {
		t.Fatalf("DefaultPrecisionScale = %v, want 0.50", DefaultPrecisionScale)
	}
	if DefaultZoomScale != 2.5 {
		t.Fatalf("DefaultZoomScale = %v, want 2.5", DefaultZoomScale)
	}
	if DefaultZoomDwellMs != 1500 {
		t.Fatalf("DefaultZoomDwellMs = %v, want 1500", DefaultZoomDwellMs)
	}
	if DefaultHandwriteFontSize != 32.0 {
		t.Fatalf("DefaultHandwriteFontSize = %v, want 32.0", DefaultHandwriteFontSize)
	}

	// Verify Spring-Mass-Damper smoothing mapping matches ink.SpringConfigFromSmoothing.
	springLow := SmoothingToSpring(0.0)
	springMid := SmoothingToSpring(0.5)
	springHigh := SmoothingToSpring(1.0)
	if springMid != ink.SpringConfigFromSmoothing(0.5) {
		t.Fatalf("SmoothingToSpring(0.5) = %+v, want %+v", springMid, ink.SpringConfigFromSmoothing(0.5))
	}
	if !(springLow.Stiffness > springMid.Stiffness && springMid.Stiffness > springHigh.Stiffness) {
		t.Fatalf("unexpected Spring stiffness order: low=%v mid=%v high=%v", springLow.Stiffness, springMid.Stiffness, springHigh.Stiffness)
	}
	if !springMid.CornerPreservation || springMid.Damping <= 0 {
		t.Fatalf("invalid SpringConfig: %+v", springMid)
	}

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
	if SmoothingToOneEuro(-5) != low || SmoothingToOneEuro(99) != high {
		t.Fatal("SmoothingToOneEuro clamping failed")
	}
	if ClampSmoothing(math.NaN()) != DefaultSmoothing {
		t.Fatal("NaN smoothing did not fallback to DefaultSmoothing")
	}
	if ClampStrokeWidth(0) != MinStrokeWidth || ClampStrokeWidth(100) != MaxStrokeWidth || ClampStrokeWidth(math.NaN()) != DefaultStrokeWidth {
		t.Fatal("ClampStrokeWidth failed edge cases")
	}
	if ClampThinning(-1) != MinThinning || ClampThinning(5) != MaxThinning || ClampThinning(math.NaN()) != DefaultThinning {
		t.Fatal("ClampThinning failed edge cases")
	}
	if ClampPrecisionScale(0.1) != MinPrecisionScale || ClampPrecisionScale(2.0) != MaxPrecisionScale || ClampPrecisionScale(math.NaN()) != DefaultPrecisionScale {
		t.Fatal("ClampPrecisionScale failed edge cases")
	}
	if ClampZoomScale(0.5) != MinZoomScale || ClampZoomScale(9.0) != MaxZoomScale || ClampZoomScale(math.NaN()) != DefaultZoomScale {
		t.Fatal("ClampZoomScale failed edge cases")
	}
	if ClampZoomDwellMs(100) != MinZoomDwellMs || ClampZoomDwellMs(9000) != MaxZoomDwellMs || ClampZoomDwellMs(math.NaN()) != DefaultZoomDwellMs {
		t.Fatal("ClampZoomDwellMs failed edge cases")
	}
	if ClampHandwriteFontSize(4) != MinHandwriteFontSize || ClampHandwriteFontSize(200) != MaxHandwriteFontSize || ClampHandwriteFontSize(math.NaN()) != DefaultHandwriteFontSize {
		t.Fatal("ClampHandwriteFontSize failed edge cases")
	}
	if NormalizeTouchpadTarget("CANVAS") != TouchpadTargetCanvas || NormalizeTouchpadTarget("zoombox") != TouchpadTargetZoomBox || NormalizeTouchpadTarget("unknown") != TouchpadTargetZoomBox {
		t.Fatal("NormalizeTouchpadTarget failed")
	}

	if got := FormatStrokeWidth(3.5); got != "3.5 px" {
		t.Fatalf("FormatStrokeWidth(3.5) = %q, want %q", got, "3.5 px")
	}
	if got := FormatThinning(0.25); got != "25%" {
		t.Fatalf("FormatThinning(0.25) = %q, want %q", got, "25%")
	}
	if got := FormatPrecisionScale(0.50); got != "0.50×" {
		t.Fatalf("FormatPrecisionScale(0.50) = %q, want %q", got, "0.50×")
	}
	if got := FormatZoomScale(2.5); got != "2.5×" {
		t.Fatalf("FormatZoomScale(2.5) = %q, want %q", got, "2.5×")
	}
	if got := FormatZoomDwellMs(1500); got != "1.5 s" {
		t.Fatalf("FormatZoomDwellMs(1500) = %q, want %q", got, "1.5 s")
	}
	if got := FormatHandwriteFontSize(32.0); got != "32 px" {
		t.Fatalf("FormatHandwriteFontSize(32.0) = %q, want %q", got, "32 px")
	}
	summary := FormatSmoothingSummary(0.5)
	if !strings.Contains(summary, "50%") || !strings.Contains(summary, "k=") || !strings.Contains(summary, "d=") {
		t.Fatalf("unexpected Spring FormatSmoothingSummary(0.5): %q", summary)
	}
}

func TestToolbarStateDefaultsI18nOpacityStatusAndEdgeDocking(t *testing.T) {
	st := NewToolbarState()

	// Default mode MUST be ToolPen (Draw Mode) and default locale zh-CN!
	if st.Mode.Peek() != ink.ToolPen || !st.StatusActive() {
		t.Fatalf("unexpected initial toolbar state: mode=%v active=%v", st.Mode.Peek(), st.StatusActive())
	}
	if st.Locale.Peek() != i18n.LocaleZhCN {
		t.Fatalf("initial locale = %q, want %q", st.Locale.Peek(), i18n.LocaleZhCN)
	}
	if st.StrokeWidth.Peek() != 3.5 || st.Thinning.Peek() != 0.25 || st.ZoomScale.Peek() != 2.5 || st.ZoomDwellDuration() != 1500*time.Millisecond {
		t.Fatalf("unexpected tuned defaults: width=%v thinning=%v zoomScale=%v dwell=%v",
			st.StrokeWidth.Peek(), st.Thinning.Peek(), st.ZoomScale.Peek(), st.ZoomDwellDuration())
	}
	if !st.SniperSlowdown.Peek() || st.PrecisionScale.Peek() != 0.50 || !st.BeautifyEnabled.Peek() || !st.PredictionEnabled.Peek() || st.LigatureMode.Peek() {
		t.Fatalf("unexpected handwriting-feel defaults: sniper=%v scale=%v beautify=%v predict=%v ligature=%v",
			st.SniperSlowdown.Peek(), st.PrecisionScale.Peek(), st.BeautifyEnabled.Peek(), st.PredictionEnabled.Peek(), st.LigatureMode.Peek())
	}
	st.SetLigatureMode(true)
	if !st.LigatureMode.Peek() {
		t.Fatal("SetLigatureMode(true) did not update signal")
	}
	st.SetLigatureMode(false)
	if st.HandwriteFontSize.Peek() != 32.0 || st.TouchpadEnabled.Peek() || st.TouchpadAvailable.Peek() ||
		st.TouchpadTarget.Peek() != TouchpadTargetZoomBox || !st.TouchpadSuppressMouse.Peek() {
		t.Fatalf("unexpected handwrite/touchpad defaults: fontSize=%v tpEnabled=%v tpAvail=%v tpTarget=%q tpSuppress=%v",
			st.HandwriteFontSize.Peek(), st.TouchpadEnabled.Peek(), st.TouchpadAvailable.Peek(), st.TouchpadTarget.Peek(), st.TouchpadSuppressMouse.Peek())
	}
	st.SetHandwriteFontSize(99)
	if st.HandwriteFontSize.Peek() != MaxHandwriteFontSize {
		t.Fatalf("SetHandwriteFontSize(99) = %v, want %v", st.HandwriteFontSize.Peek(), MaxHandwriteFontSize)
	}
	st.SetHandwriteFontSize(DefaultHandwriteFontSize)
	if st.TextStyle.Peek() != "handwriting" {
		t.Fatalf("default TextStyle = %q, want handwriting", st.TextStyle.Peek())
	}
	st.SetTextStyle("PRINT")
	if st.TextStyle.Peek() != "print" {
		t.Fatalf("SetTextStyle(PRINT) = %q, want print", st.TextStyle.Peek())
	}
	st.SetTextStyle("invalid-style")
	if st.TextStyle.Peek() != "handwriting" {
		t.Fatalf("SetTextStyle(invalid) = %q, want handwriting", st.TextStyle.Peek())
	}
	st.SetTouchpadTarget("canvas")
	if st.TouchpadTarget.Peek() != TouchpadTargetCanvas {
		t.Fatalf("SetTouchpadTarget(canvas) = %q, want %q", st.TouchpadTarget.Peek(), TouchpadTargetCanvas)
	}
	st.SetTouchpadTarget("zoombox")
	st.SetTouchpadSuppressMouse(false)
	if st.TouchpadSuppressMouse.Peek() {
		t.Fatal("SetTouchpadSuppressMouse(false) did not update signal")
	}
	st.SetTouchpadSuppressMouse(true)
	if st.WhiteboardMode.Peek() {
		t.Fatal("expected WhiteboardMode=false by default")
	}
	if !st.ToggleWhiteboardMode() || !st.WhiteboardMode.Peek() {
		t.Fatal("expected ToggleWhiteboardMode() to enable WhiteboardMode")
	}
	if st.ToggleWhiteboardMode() || st.WhiteboardMode.Peek() {
		t.Fatal("expected second ToggleWhiteboardMode() to disable WhiteboardMode")
	}
	st.SetWhiteboardMode(true)
	if !st.WhiteboardMode.Peek() {
		t.Fatal("SetWhiteboardMode(true) did not update signal")
	}
	st.SetWhiteboardMode(false)
	if toolIcon("whiteboard") == nil {
		t.Fatal("expected non-nil whiteboard SVG icon")
	}
	if st.SpringConfig() != SmoothingToSpring(DefaultSmoothing) {
		t.Fatalf("SpringConfig() mismatch: got %+v", st.SpringConfig())
	}
	if !strings.Contains(st.StatusText(), "画笔") || !strings.Contains(st.StatusText(), "空格") {
		t.Fatalf("unexpected zh-CN initial StatusText: %q", st.StatusText())
	}

	// Switch to English and test status text transitions.
	st.SetLocale(i18n.LocaleEn)
	if !strings.Contains(st.StatusText(), "Hold Space") {
		t.Fatalf("unexpected en Pen status: %q", st.StatusText())
	}

	// TogglePassThrough switches Pen -> PassThrough -> Pen.
	if next := st.TogglePassThrough(); next != ink.ToolPassThrough || st.StatusActive() || st.StatusText() != "Pass-through" {
		t.Fatalf("first TogglePassThrough() = (%v, active=%v, text=%q)", next, st.StatusActive(), st.StatusText())
	}
	if next := st.TogglePassThrough(); next != ink.ToolPen || !st.StatusActive() {
		t.Fatalf("second TogglePassThrough() = (%v, active=%v), want Pen", next, st.StatusActive())
	}

	st.SetHoldKey(ink.HoldKeyZ)
	if !strings.Contains(st.StatusText(), "Hold Z") {
		t.Fatalf("expected Hold Z in status text, got %q", st.StatusText())
	}
	st.SetHoldToDraw(false)
	if !strings.Contains(st.StatusText(), "Draw") {
		t.Fatalf("expected Draw in status text when HoldToDraw=false, got %q", st.StatusText())
	}

	// Switch to Esperanto and verify localized status text.
	st.SetLocale(i18n.LocaleEo)
	if !strings.Contains(st.StatusText(), "Plumo") || !strings.Contains(st.StatusText(), "Desegni") {
		t.Fatalf("unexpected Esperanto status text: %q", st.StatusText())
	}

	st.SetMode(ink.ToolHighlighter)
	if next := st.TogglePassThrough(); next != ink.ToolPassThrough {
		t.Fatalf("expected ToolPassThrough, got %v", next)
	}
	if next := st.TogglePassThrough(); next != ink.ToolHighlighter {
		t.Fatalf("expected remembered ToolHighlighter, got %v", next)
	}

	st.SetDrawing(true)
	if !strings.Contains(st.StatusText(), "Skribanta") {
		t.Fatalf("expected Esperanto Inking status while drawing, got %q", st.StatusText())
	}
	st.SetDrawing(false)

	// HandwriteText mode status badge across all 3 locales & TogglePassThrough roundtrip.
	st.SetMode(ink.ToolText)
	if !st.StatusActive() {
		t.Fatal("expected StatusActive=true in ToolText mode")
	}
	if st.StatusText() != i18n.For(i18n.LocaleEo).StatusHandwriteText {
		t.Fatalf("eo ToolText StatusText = %q, want %q", st.StatusText(), i18n.For(i18n.LocaleEo).StatusHandwriteText)
	}
	st.SetLocale(i18n.LocaleZhCN)
	if st.StatusText() != i18n.For(i18n.LocaleZhCN).StatusHandwriteText {
		t.Fatalf("zh-CN ToolText StatusText = %q, want %q", st.StatusText(), i18n.For(i18n.LocaleZhCN).StatusHandwriteText)
	}
	st.SetLocale(i18n.LocaleEn)
	if st.StatusText() != i18n.For(i18n.LocaleEn).StatusHandwriteText {
		t.Fatalf("en ToolText StatusText = %q, want %q", st.StatusText(), i18n.For(i18n.LocaleEn).StatusHandwriteText)
	}
	if next := st.TogglePassThrough(); next != ink.ToolPassThrough {
		t.Fatalf("expected ToolPassThrough from ToolText, got %v", next)
	}
	if next := st.TogglePassThrough(); next != ink.ToolText {
		t.Fatalf("expected remembered ToolText on restore, got %v", next)
	}
	if modes := ToolModes(); len(modes) != 6 || modes[5].Mode != ink.ToolText || toolIcon(modes[5].IconName) == nil {
		t.Fatalf("unexpected ToolModes() for ToolText: %+v", modes)
	}

	// RGB bidirectional sync on ToolbarState.
	rgba := st.SetRGB(18, 52, 86)
	if rgba != PackRGBA(18, 52, 86, 255) || st.Color.Peek() != rgba {
		t.Fatalf("SetRGB returned 0x%08X, state=0x%08X", rgba, st.Color.Peek())
	}
	if st.ColorR.Peek() != 18 || st.ColorG.Peek() != 52 || st.ColorB.Peek() != 86 {
		t.Fatalf("RGB signals out of sync: R=%v G=%v B=%v", st.ColorR.Peek(), st.ColorG.Peek(), st.ColorB.Peek())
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
	const screenW, screenH, tbW, tbH, margin float32 = 1920, 1080, 800, 48, 16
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

func TestToolbarSettingsRGBAndI18nHeadlessInteraction(t *testing.T) {
	tm := NewThemeManager(ThemeLight, false)
	st := NewToolbarState()
	st.SetHistoryState(true, true)

	var (
		localeChanges    []i18n.Locale
		modeChanges      []ink.ToolMode
		colorChanges     []uint32
		widthChanges     []float64
		thinningChanges  []float64
		smoothChanges    []float64
		smoothConfigs    []ink.OneEuroConfig
		sniperVals       []bool
		precisionScales  []float64
		beautifyVals     []bool
		predictionVals   []bool
		ligatureVals     []bool
		zoomScaleChanges []float64
		zoomDwellChanges []time.Duration
		holdToDrawVals   []bool
		holdKeyVals      []ink.HoldKey
		snapVals         []bool
		fontSizeChanges  []float64
		textStyleVals    []string
		tpEnabledVals    []bool
		tpTargetVals     []string
		tpSuppressVals   []bool
		themeChanges     []ThemeMode
		surfaceChanges   []SurfaceTheme
		whiteboardVals   []bool
		zoomToggles      int
		undoClicks       int
		redoClicks       int
		clearClicks      int
		minimizeClicks   int
		quitClicks       int
	)

	cb := ToolbarCallbacks{
		OnLocaleChange:      func(l i18n.Locale) { localeChanges = append(localeChanges, l) },
		OnModeChange:        func(m ink.ToolMode) { modeChanges = append(modeChanges, m) },
		OnColorChange:       func(c uint32) { colorChanges = append(colorChanges, c) },
		OnStrokeWidthChange: func(w float64) { widthChanges = append(widthChanges, w) },
		OnThinningChange:    func(th float64) { thinningChanges = append(thinningChanges, th) },
		OnSmoothingChange: func(s float64, cfg ink.OneEuroConfig) {
			smoothChanges = append(smoothChanges, s)
			smoothConfigs = append(smoothConfigs, cfg)
		},
		OnSniperSlowdownChange:        func(v bool) { sniperVals = append(sniperVals, v) },
		OnPrecisionScaleChange:        func(sc float64) { precisionScales = append(precisionScales, sc) },
		OnBeautifyChange:              func(v bool) { beautifyVals = append(beautifyVals, v) },
		OnPredictionChange:            func(v bool) { predictionVals = append(predictionVals, v) },
		OnLigatureModeChange:          func(v bool) { ligatureVals = append(ligatureVals, v) },
		OnZoomScaleChange:             func(sc float64) { zoomScaleChanges = append(zoomScaleChanges, sc) },
		OnZoomDwellChange:             func(d time.Duration) { zoomDwellChanges = append(zoomDwellChanges, d) },
		OnHoldToDrawChange:            func(v bool) { holdToDrawVals = append(holdToDrawVals, v) },
		OnHoldKeyChange:               func(k ink.HoldKey) { holdKeyVals = append(holdKeyVals, k) },
		OnShapeSnappingChange:         func(v bool) { snapVals = append(snapVals, v) },
		OnHandwriteFontSizeChange:     func(sz float64) { fontSizeChanges = append(fontSizeChanges, sz) },
		OnTextStyleChange:             func(s string) { textStyleVals = append(textStyleVals, s) },
		OnTouchpadEnabledChange:       func(v bool) { tpEnabledVals = append(tpEnabledVals, v) },
		OnTouchpadTargetChange:        func(target string) { tpTargetVals = append(tpTargetVals, target) },
		OnTouchpadSuppressMouseChange: func(v bool) { tpSuppressVals = append(tpSuppressVals, v) },
		OnThemeChange:                 func(m ThemeMode, _ bool) { themeChanges = append(themeChanges, m) },
		OnSurfaceChange:               func(s SurfaceTheme) { surfaceChanges = append(surfaceChanges, s) },
		OnWhiteboardModeChange:        func(v bool) { whiteboardVals = append(whiteboardVals, v) },
		OnToggleZoomBox:               func() { zoomToggles++ },
		OnUndo:                        func() { undoClicks++ },
		OnRedo:                        func() { redoClicks++ },
		OnClear:                       func() { clearClicks++ },
		OnMinimize:                    func() { minimizeClicks++ },
		OnQuit:                        func() { quitClicks++ },
	}

	view := mygoui.NewTester(func() {
		c := mygoui.Current()
		tm.ApplyContext(c)
		MountToolbar(c, tm, st, cb)
	}, 1280, 720)

	// 1. Default locale is zh-CN: verify Chinese mode switcher labels work immediately.
	for _, tc := range []struct {
		label string
		want  ink.ToolMode
	}{
		{"荧光笔", ink.ToolHighlighter},
		{"激光笔", ink.ToolLaser},
		{"橡皮擦", ink.ToolEraser},
		{"手写速打", ink.ToolText},
		{"穿透", ink.ToolPassThrough},
		{"画笔", ink.ToolPen},
	} {
		if err := view.Click(tc.label); err != nil {
			t.Fatalf("Click(%q) in zh-CN: %v", tc.label, err)
		}
		if st.Mode.Peek() != tc.want {
			t.Fatalf("after clicking %q, mode = %v, want %v", tc.label, st.Mode.Peek(), tc.want)
		}
	}
	if len(modeChanges) != 6 {
		t.Fatalf("expected 6 mode callbacks, got %v", modeChanges)
	}

	// 2. Quick color swatch click (localized zh-CN label) syncs RGB signals.
	if err := view.Click("亮黄色"); err != nil {
		t.Fatalf("Click(亮黄色): %v", err)
	}
	wantYellow := ColorPresets()[1].RGBA
	if st.Color.Peek() != wantYellow || len(colorChanges) != 1 || colorChanges[0] != wantYellow {
		t.Fatalf("color = 0x%08X (cb=%v), want 0x%08X", st.Color.Peek(), colorChanges, wantYellow)
	}
	yr, yg, yb, _ := UnpackRGBA(wantYellow)
	if uint8(st.ColorR.Peek()) != yr || uint8(st.ColorG.Peek()) != yg || uint8(st.ColorB.Peek()) != yb {
		t.Fatalf("RGB sliders not synced to Bright Yellow: (%v,%v,%v) want (%d,%d,%d)",
			st.ColorR.Peek(), st.ColorG.Peek(), st.ColorB.Peek(), yr, yg, yb)
	}

	// 3. Expanded color palette + RGB custom color picker.
	if err := view.Click("更多颜色"); err != nil {
		t.Fatalf("Click(更多颜色): %v", err)
	}
	if !st.PaletteOpen.Peek() {
		t.Fatal("expected PaletteOpen=true after clicking 更多颜色")
	}

	// Adjust Blue slider up from 0 (Bright Yellow #FFD600) via keyboard -> live color update & popover stays open.
	if err := view.Focus("蓝色通道 (B)"); err != nil {
		t.Fatalf("Focus(蓝色通道 (B)): %v", err)
	}
	view.Key(0, mygoui.KeyRight)
	if !st.PaletteOpen.Peek() {
		t.Fatal("expected PaletteOpen to remain true while adjusting RGB sliders")
	}
	_, _, gotB, _ := UnpackRGBA(st.Color.Peek())
	if gotB == 0 {
		t.Fatalf("expected Blue channel > 0 after stepping slider right, color=0x%08X", st.Color.Peek())
	}
	if len(colorChanges) < 2 || colorChanges[len(colorChanges)-1] != st.Color.Peek() {
		t.Fatalf("expected OnColorChange from RGB slider, got %v", colorChanges)
	}

	// Pick an expanded preset ("祖母绿") -> closes popover and updates RGB sliders.
	if err := view.Click("祖母绿"); err != nil {
		t.Fatalf("Click(祖母绿): %v", err)
	}
	wantEmerald := ExpandedColorPresets()[0].RGBA
	if st.Color.Peek() != wantEmerald || st.PaletteOpen.Peek() {
		t.Fatalf("after picking 祖母绿: color=0x%08X paletteOpen=%v", st.Color.Peek(), st.PaletteOpen.Peek())
	}
	er, eg, eb, _ := UnpackRGBA(wantEmerald)
	if uint8(st.ColorR.Peek()) != er || uint8(st.ColorG.Peek()) != eg || uint8(st.ColorB.Peek()) != eb {
		t.Fatalf("RGB sliders not synced after picking 祖母绿: (%v,%v,%v)", st.ColorR.Peek(), st.ColorG.Peek(), st.ColorB.Peek())
	}

	// 4. Auxiliary actions in zh-CN: Zoom Box, Whiteboard, Theme, Undo, Redo, Clear, Minimize, Quit.
	for _, label := range []string{"放大书写盒", "白板背景", "主题", "撤销", "重做", "清屏", "最小化", "退出"} {
		if err := view.Click(label); err != nil {
			t.Fatalf("Click(%q): %v", label, err)
		}
	}
	if !st.ZoomBoxOpen.Peek() || zoomToggles != 1 {
		t.Fatalf("Zoom Box state=(%v, %d), want (true, 1)", st.ZoomBoxOpen.Peek(), zoomToggles)
	}
	if !st.WhiteboardMode.Peek() || len(whiteboardVals) != 1 || !whiteboardVals[0] {
		t.Fatalf("WhiteboardMode state=(%v, cb=%v), want (true, [true])", st.WhiteboardMode.Peek(), whiteboardVals)
	}
	if undoClicks != 1 || redoClicks != 1 || clearClicks != 1 || minimizeClicks != 1 || quitClicks != 1 {
		t.Fatalf("unexpected action counts: undo=%d redo=%d clear=%d min=%d quit=%d",
			undoClicks, redoClicks, clearClicks, minimizeClicks, quitClicks)
	}
	if len(themeChanges) != 1 || tm.Mode() != ThemeDark || !tm.IsDark() {
		t.Fatalf("expected Theme cycle Light->Dark, got mode=%v dark=%v cb=%v", tm.Mode(), tm.IsDark(), themeChanges)
	}

	// 5. Open Settings Popover in zh-CN, scroll down to Language row on 1280x720,
	// switch Language -> English, and verify popover stays open with updated labels!
	if err := view.Click("设置"); err != nil {
		t.Fatalf("Click(设置): %v", err)
	}
	if !st.SettingsOpen.Peek() {
		t.Fatal("expected SettingsOpen=true after clicking 设置")
	}

	// Helper to scroll the Settings Popover body on 1280x720 so both top and bottom rows are reachable.
	scrollSettings := func(dy float32) {
		var bounds mygoui.Rect
		var ok bool
		for _, name := range []string{"笔迹与手感设置", "Pen & Feel Settings", "Agordoj pri plumo kaj sento"} {
			if bounds, ok = view.Find(name); ok {
				break
			}
		}
		if !ok {
			t.Fatal("could not find Settings panel bounds")
		}
		center := mygoui.Point{X: bounds.X + bounds.W/2, Y: bounds.Y + bounds.H/2}
		view.Scroll(center, 0, dy)
	}
	clickSettings := func(label string) error {
		if err := view.Click(label); err == nil {
			return nil
		}
		scrollSettings(-4000)
		if err := view.Click(label); err == nil {
			return nil
		}
		var lastErr error
		for i := 0; i < 30; i++ {
			scrollSettings(100)
			if err := view.Click(label); err == nil {
				return nil
			} else {
				lastErr = err
			}
		}
		return lastErr
	}
	focusSettings := func(label string) error {
		if err := view.Focus(label); err == nil {
			return nil
		}
		scrollSettings(-4000)
		if err := view.Focus(label); err == nil {
			return nil
		}
		var lastErr error
		for i := 0; i < 30; i++ {
			scrollSettings(100)
			if err := view.Focus(label); err == nil {
				return nil
			} else {
				lastErr = err
			}
		}
		return lastErr
	}

	if err := clickSettings("English"); err != nil {
		t.Fatalf("Click(English) in Settings: %v", err)
	}
	if st.Locale.Peek() != i18n.LocaleEn || len(localeChanges) != 1 || localeChanges[0] != i18n.LocaleEn {
		t.Fatalf("locale switch to en failed: locale=%q cb=%v", st.Locale.Peek(), localeChanges)
	}
	if !st.SettingsOpen.Peek() {
		t.Fatal("expected Settings popover to stay open after switching language")
	}

	// 6. Scroll back to top and interact with ALL sliders & new handwriting-feel controls in English.
	if err := focusSettings("Stroke Width Slider"); err != nil {
		t.Fatalf("Focus(Stroke Width Slider): %v", err)
	}
	view.Key(0, mygoui.KeyRight)
	if st.StrokeWidth.Peek() <= DefaultStrokeWidth || len(widthChanges) == 0 {
		t.Fatalf("Stroke Width slider did not step up: val=%v cb=%v", st.StrokeWidth.Peek(), widthChanges)
	}

	if err := focusSettings("Pressure Thinning Slider"); err != nil {
		t.Fatalf("Focus(Pressure Thinning Slider): %v", err)
	}
	view.Key(0, mygoui.KeyRight)
	if st.Thinning.Peek() <= DefaultThinning || len(thinningChanges) == 0 {
		t.Fatalf("Thinning slider did not step up: val=%v cb=%v", st.Thinning.Peek(), thinningChanges)
	}

	if err := focusSettings("Smoothing Slider"); err != nil {
		t.Fatalf("Focus(Smoothing Slider): %v", err)
	}
	view.Key(0, mygoui.KeyRight)
	if st.Smoothing.Peek() <= DefaultSmoothing || len(smoothChanges) == 0 || len(smoothConfigs) == 0 {
		t.Fatalf("Smoothing slider did not step up: val=%v cb=%v", st.Smoothing.Peek(), smoothChanges)
	}
	if smoothConfigs[0].MinCutoff >= SmoothingToOneEuro(DefaultSmoothing).MinCutoff {
		t.Fatalf("expected stricter MinCutoff after increasing smoothing, got %+v", smoothConfigs[0])
	}

	// New handwriting-feel controls: Slowdown Ratio slider, Precision Slowdown, Post-Stroke Beautify, 1-Frame Prediction.
	if err := focusSettings("Slowdown Ratio Slider"); err != nil {
		t.Fatalf("Focus(Slowdown Ratio Slider): %v", err)
	}
	view.Key(0, mygoui.KeyRight)
	if st.PrecisionScale.Peek() <= DefaultPrecisionScale || len(precisionScales) == 0 {
		t.Fatalf("Slowdown Ratio slider did not step up: val=%v cb=%v", st.PrecisionScale.Peek(), precisionScales)
	}

	if err := clickSettings("Precision Slowdown"); err != nil {
		t.Fatalf("Click(Precision Slowdown): %v", err)
	}
	if st.SniperSlowdown.Peek() || len(sniperVals) != 1 || sniperVals[0] {
		t.Fatalf("SniperSlowdown = %v (cb=%v), want false", st.SniperSlowdown.Peek(), sniperVals)
	}

	if err := clickSettings("Post-Stroke Beautify"); err != nil {
		t.Fatalf("Click(Post-Stroke Beautify): %v", err)
	}
	if st.BeautifyEnabled.Peek() || len(beautifyVals) != 1 || beautifyVals[0] {
		t.Fatalf("BeautifyEnabled = %v (cb=%v), want false", st.BeautifyEnabled.Peek(), beautifyVals)
	}

	if err := clickSettings("1-Frame Prediction"); err != nil {
		t.Fatalf("Click(1-Frame Prediction): %v", err)
	}
	if st.PredictionEnabled.Peek() || len(predictionVals) != 1 || predictionVals[0] {
		t.Fatalf("PredictionEnabled = %v (cb=%v), want false", st.PredictionEnabled.Peek(), predictionVals)
	}

	if err := clickSettings("Cursive Ligature"); err != nil {
		t.Fatalf("Click(Cursive Ligature): %v", err)
	}
	if !st.LigatureMode.Peek() || len(ligatureVals) != 1 || !ligatureVals[0] {
		t.Fatalf("LigatureMode = %v (cb=%v), want true", st.LigatureMode.Peek(), ligatureVals)
	}

	// Dwell snapping must not compete with either pen segmentation mode.
	_ = clickSettings("Dwell Shape Snapping")
	if st.ShapeSnapping.Peek() || len(snapVals) != 0 {
		t.Fatal("snap enabled during cursive input")
	}
	if err := clickSettings("Cursive Ligature"); err != nil || st.LigatureMode.Peek() {
		t.Fatalf("turn off ligature: %v", err)
	}

	if err := focusSettings("Zoom Box Scale Slider"); err != nil {
		t.Fatalf("Focus(Zoom Box Scale Slider): %v", err)
	}
	view.Key(0, mygoui.KeyRight)
	if st.ZoomScale.Peek() <= DefaultZoomScale || len(zoomScaleChanges) == 0 {
		t.Fatalf("Zoom Scale slider did not step up: val=%v cb=%v", st.ZoomScale.Peek(), zoomScaleChanges)
	}

	if err := focusSettings("Zoom Box Dwell Delay Slider"); err != nil {
		t.Fatalf("Focus(Zoom Box Dwell Delay Slider): %v", err)
	}
	view.Key(0, mygoui.KeyRight)
	if st.ZoomDwellMs.Peek() <= DefaultZoomDwellMs || len(zoomDwellChanges) == 0 || zoomDwellChanges[0] <= 1500*time.Millisecond {
		t.Fatalf("Zoom Dwell slider did not step up: val=%v cb=%v", st.ZoomDwellMs.Peek(), zoomDwellChanges)
	}

	// 7. Scroll down for Trigger Key, Hold-to-Draw, Dwell Shape Snapping, Handwrite Size, Touchpad Tablet, Theme, and Language in English.
	if err := clickSettings("Z"); err != nil {
		t.Fatalf("Click(Z): %v", err)
	}
	if st.HoldKey.Peek() != ink.HoldKeyZ || len(holdKeyVals) != 1 || holdKeyVals[0] != ink.HoldKeyZ {
		t.Fatalf("HoldKey = %v (cb=%v), want Z", st.HoldKey.Peek(), holdKeyVals)
	}

	if err := clickSettings("Hold-to-Draw (Keyboard Pen)"); err != nil {
		t.Fatalf("Click(Hold-to-Draw): %v", err)
	}
	if st.HoldToDraw.Peek() || len(holdToDrawVals) != 1 || holdToDrawVals[0] {
		t.Fatalf("HoldToDraw = %v (cb=%v), want false", st.HoldToDraw.Peek(), holdToDrawVals)
	}

	if err := clickSettings("Dwell Shape Snapping"); err != nil {
		t.Fatalf("Click(Dwell Shape Snapping): %v", err)
	}
	if !st.ShapeSnapping.Peek() || len(snapVals) != 1 || !snapVals[0] {
		t.Fatalf("ShapeSnapping = %v (cb=%v), want true", st.ShapeSnapping.Peek(), snapVals)
	}

	// Handwrite Size slider ([16..72] px) & Precision Touchpad Tablet controls.
	if err := focusSettings("Handwrite Size Slider"); err != nil {
		t.Fatalf("Focus(Handwrite Size Slider): %v", err)
	}
	view.Key(0, mygoui.KeyRight)
	if st.HandwriteFontSize.Peek() <= DefaultHandwriteFontSize || len(fontSizeChanges) == 0 {
		t.Fatalf("Handwrite Size slider did not step up: val=%v cb=%v", st.HandwriteFontSize.Peek(), fontSizeChanges)
	}

	// Text font style segmented choices (Handwriting / Print).
	if err := clickSettings("Print"); err != nil {
		t.Fatalf("Click(Print) in Settings: %v", err)
	}
	if st.TextStyle.Peek() != "print" || len(textStyleVals) != 1 || textStyleVals[0] != "print" {
		t.Fatalf("TextStyle after Print = %q (cb=%v), want print", st.TextStyle.Peek(), textStyleVals)
	}
	if err := clickSettings("Handwriting"); err != nil {
		t.Fatalf("Click(Handwriting) in Settings: %v", err)
	}
	if st.TextStyle.Peek() != "handwriting" || len(textStyleVals) != 2 || textStyleVals[1] != "handwriting" {
		t.Fatalf("TextStyle after Handwriting = %q (cb=%v), want handwriting", st.TextStyle.Peek(), textStyleVals)
	}

	// Initially TouchpadAvailable=false: clicking Touchpad Tablet should be disabled.
	_ = clickSettings("Touchpad Tablet")
	if st.TouchpadEnabled.Peek() || len(tpEnabledVals) != 0 {
		t.Fatalf("TouchpadEnabled should remain false when TouchpadAvailable=false, got enabled=%v cb=%v", st.TouchpadEnabled.Peek(), tpEnabledVals)
	}

	// Simulate Precision Touchpad hardware detected -> toggle, map target, lock cursor become interactive!
	st.SetTouchpadAvailable(true)
	view.Frame()
	if err := clickSettings("Touchpad Tablet"); err != nil {
		t.Fatalf("Click(Touchpad Tablet) after available=true: %v", err)
	}
	if !st.TouchpadEnabled.Peek() || len(tpEnabledVals) != 1 || !tpEnabledVals[0] {
		t.Fatalf("TouchpadEnabled = %v (cb=%v), want true", st.TouchpadEnabled.Peek(), tpEnabledVals)
	}

	if err := clickSettings("Full Canvas"); err != nil {
		t.Fatalf("Click(Full Canvas): %v", err)
	}
	if st.TouchpadTarget.Peek() != TouchpadTargetCanvas || len(tpTargetVals) != 1 || tpTargetVals[0] != TouchpadTargetCanvas {
		t.Fatalf("TouchpadTarget = %q (cb=%v), want %q", st.TouchpadTarget.Peek(), tpTargetVals, TouchpadTargetCanvas)
	}

	if err := clickSettings("Lock Cursor on Touch"); err != nil {
		t.Fatalf("Click(Lock Cursor on Touch): %v", err)
	}
	if st.TouchpadSuppressMouse.Peek() || len(tpSuppressVals) != 1 || tpSuppressVals[0] {
		t.Fatalf("TouchpadSuppressMouse = %v (cb=%v), want false", st.TouchpadSuppressMouse.Peek(), tpSuppressVals)
	}

	// Switch MIT Surface Style live between FlatWhite and Liquid Glass inside Settings without closing popover.
	if err := clickSettings("Liquid Glass"); err != nil {
		t.Fatalf("Click(Liquid Glass) in Settings: %v", err)
	}
	if tm.Surface() != SurfaceLiquidGlass || st.Surface.Peek() != SurfaceLiquidGlass || !st.SettingsOpen.Peek() || len(surfaceChanges) != 1 || surfaceChanges[0] != SurfaceLiquidGlass {
		t.Fatalf("after clicking Liquid Glass: tm=%v st=%v open=%v cb=%v", tm.Surface(), st.Surface.Peek(), st.SettingsOpen.Peek(), surfaceChanges)
	}
	if err := clickSettings("FlatWhite"); err != nil {
		t.Fatalf("Click(FlatWhite) in Settings: %v", err)
	}
	if tm.Surface() != SurfaceFlatWhite || st.Surface.Peek() != SurfaceFlatWhite || !st.SettingsOpen.Peek() || len(surfaceChanges) != 2 || surfaceChanges[1] != SurfaceFlatWhite {
		t.Fatalf("after clicking FlatWhite: tm=%v st=%v open=%v cb=%v", tm.Surface(), st.Surface.Peek(), st.SettingsOpen.Peek(), surfaceChanges)
	}

	if err := clickSettings("Light"); err != nil {
		t.Fatalf("Click(Light): %v", err)
	}
	if tm.Mode() != ThemeLight || tm.IsDark() || !st.SettingsOpen.Peek() {
		t.Fatalf("after clicking Light inside Settings: mode=%v dark=%v settingsOpen=%v", tm.Mode(), tm.IsDark(), st.SettingsOpen.Peek())
	}

	// 8. Switch Language -> Esperanto right inside Settings Popover and verify Esperanto labels!
	if err := clickSettings("Esperanto"); err != nil {
		t.Fatalf("Click(Esperanto): %v", err)
	}
	if st.Locale.Peek() != i18n.LocaleEo || len(localeChanges) != 2 || localeChanges[1] != i18n.LocaleEo {
		t.Fatalf("locale switch to eo failed: locale=%q cb=%v", st.Locale.Peek(), localeChanges)
	}

	// Verify Esperanto Touchpad & handwriting-feel switch labels are live inside Settings.
	if err := clickSettings("Bloki kursoron dum tuŝo"); err != nil {
		t.Fatalf("Click(Bloki kursoron dum tuŝo) in Esperanto: %v", err)
	}
	if !st.TouchpadSuppressMouse.Peek() || len(tpSuppressVals) != 2 || !tpSuppressVals[1] {
		t.Fatalf("TouchpadSuppressMouse after Esperanto click = %v (cb=%v), want true", st.TouchpadSuppressMouse.Peek(), tpSuppressVals)
	}

	if err := clickSettings("Post-streka beligo"); err != nil {
		t.Fatalf("Click(Post-streka beligo) in Esperanto: %v", err)
	}
	if !st.BeautifyEnabled.Peek() || len(beautifyVals) != 2 || !beautifyVals[1] {
		t.Fatalf("BeautifyEnabled after Esperanto click = %v (cb=%v), want true", st.BeautifyEnabled.Peek(), beautifyVals)
	}

	// Close Settings via its Esperanto label ("Agordoj"), then click Esperanto mode & action labels.
	if err := view.Click("Agordoj"); err != nil {
		t.Fatalf("Click(Agordoj) to close settings: %v", err)
	}
	if st.SettingsOpen.Peek() {
		t.Fatal("expected SettingsOpen=false after clicking Agordoj")
	}
	if err := view.Click("Markilo"); err != nil {
		t.Fatalf("Click(Markilo) in Esperanto: %v", err)
	}
	if st.Mode.Peek() != ink.ToolHighlighter {
		t.Fatalf("after clicking Markilo, mode = %v, want Highlighter", st.Mode.Peek())
	}
	if err := view.Click("Manskribo"); err != nil {
		t.Fatalf("Click(Manskribo) in Esperanto: %v", err)
	}
	if st.Mode.Peek() != ink.ToolText {
		t.Fatalf("after clicking Manskribo, mode = %v, want ToolText", st.Mode.Peek())
	}

	// Open Palette in Esperanto and verify Red slider label exists.
	if err := view.Click("Pli da koloroj"); err != nil {
		t.Fatalf("Click(Pli da koloroj) in Esperanto: %v", err)
	}
	if err := view.Focus("Ruĝa kanalo (R)"); err != nil {
		t.Fatalf("Focus(Ruĝa kanalo (R)) in Esperanto: %v", err)
	}

	// Render a final frame after all state mutations to ensure zero paint/layout panics.
	view.Frame()
}

func TestToolbarWidthFits1280AndSettingsWhiteboardToggle(t *testing.T) {
	tm := NewThemeManager(ThemeLight, false)
	st := NewToolbarState()

	var wbEvents []bool
	cb := ToolbarCallbacks{
		OnWhiteboardModeChange: func(v bool) {
			wbEvents = append(wbEvents, v)
		},
	}

	tb := NewToolbar(tm, st, cb)
	view := mygoui.NewTester(func() {
		c := mygoui.Current()
		tm.ApplyContext(c)
		tb.Mount(c)
	}, 1280, 720)
	defer view.Close()

	// Verify floating toolbar fits comfortably inside 1280x720 across all 3 locales
	// and InteractiveRects stays accurate.
	for _, loc := range i18n.SupportedLocales() {
		st.SetLocale(loc)
		view.Frame()
		view.Frame()

		rects := tb.InteractiveRects()
		if len(rects) != 1 {
			t.Fatalf("locale %q: expected 1 interactive toolbar rect, got %#v", loc, rects)
		}
		capRect := rects[0]
		if capRect.W <= 0 || capRect.H <= 0 {
			t.Fatalf("locale %q: empty toolbar rect %+v", loc, capRect)
		}
		if capRect.X < 0 || capRect.X+capRect.W > 1280 {
			t.Fatalf("locale %q: toolbar overflows 1280px width: rect=%+v", loc, capRect)
		}
		wbRect, ok := view.Find(i18n.For(loc).WhiteboardModeLabel)
		if !ok {
			t.Fatalf("locale %q: Whiteboard toolbar button not found", loc)
		}
		if wbRect.X < capRect.X || wbRect.X+wbRect.W > capRect.X+capRect.W {
			t.Fatalf("locale %q: Whiteboard button %+v outside toolbar capsule %+v", loc, wbRect, capRect)
		}
	}

	// Verify Whiteboard toggle inside SettingsPopover directly (standalone SettingsPopover mount).
	st.SetLocale(i18n.LocaleEn)
	sp := NewSettingsPopover(tm, st, cb)
	spView := mygoui.NewTester(func() {
		c := mygoui.Current()
		tm.ApplyContext(c)
		mygoui.Box().Style().Children(func() {
			sp.RenderContent(c)
		})
	}, 420, 720)
	defer spView.Close()
	spView.Frame()

	// Scroll settings body down until Whiteboard switch is visible and click it.
	clicked := false
	for i := 0; i < 30; i++ {
		if err := spView.Click("Whiteboard"); err == nil {
			clicked = true
			break
		}
		spView.Scroll(mygoui.Point{X: 180, Y: 260}, 0, 100)
	}
	if !clicked {
		t.Fatal("could not click Whiteboard toggle inside SettingsPopover")
	}
	if !st.WhiteboardMode.Peek() || len(wbEvents) != 1 || !wbEvents[0] {
		t.Fatalf("SettingsPopover Whiteboard toggle failed: state=%v events=%v", st.WhiteboardMode.Peek(), wbEvents)
	}
	if err := spView.Click("Whiteboard"); err != nil {
		t.Fatalf("second Click(Whiteboard) inside SettingsPopover: %v", err)
	}
	if st.WhiteboardMode.Peek() || len(wbEvents) != 2 || wbEvents[1] {
		t.Fatalf("second SettingsPopover Whiteboard toggle failed: state=%v events=%v", st.WhiteboardMode.Peek(), wbEvents)
	}
}
