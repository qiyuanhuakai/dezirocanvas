package ui

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo/style"
	mygoui "github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/controls"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/patterns"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/theme"
	presets "github.com/qiyuanhuakai/deziro-ui/packages/ui-presets"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-presets/recipes"
	recipesnative "github.com/qiyuanhuakai/deziro-ui/packages/ui-presets/recipes/native"
	"github.com/qiyuanhuakai/dezirocanvas/internal/i18n"
)

// DefaultPresetID is the built-in deziro-ui preset used for the floating
// presentation overlay toolbar and popovers.
const DefaultPresetID = "mica"

// ThemeMode selects how DeziroCanvas resolves its deziro-ui appearance.
type ThemeMode string

const (
	ThemeSystem ThemeMode = "system"
	ThemeLight  ThemeMode = "light"
	ThemeDark   ThemeMode = "dark"
)

// Label returns a human-readable English display label for the theme mode.
func (m ThemeMode) Label() string {
	return m.LabelFor(i18n.LocaleEn)
}

// LabelFor returns the localized display label for the theme mode.
func (m ThemeMode) LabelFor(loc i18n.Locale) string {
	str := i18n.For(loc)
	switch m {
	case ThemeLight:
		return str.ThemeLightLabel
	case ThemeDark:
		return str.ThemeDarkLabel
	default:
		return str.ThemeSystemLabel
	}
}

// ColorPreset describes a high-contrast presentation ink swatch.
type ColorPreset struct {
	ID    string
	Name  string
	Hex   string
	RGBA  uint32 // Packed 0xRRGGBBAA matching internal/ink color encoding.
	Color style.Color
}

// LocalizedName returns the localized preset name for loc.
func (p ColorPreset) LocalizedName(loc i18n.Locale) string {
	return i18n.For(loc).ColorPresetName(p.ID, p.Name)
}

// PackRGBA packs 8-bit channels into 0xRRGGBBAA format.
func PackRGBA(r, g, b, a uint8) uint32 {
	return uint32(r)<<24 | uint32(g)<<16 | uint32(b)<<8 | uint32(a)
}

// UnpackRGBA unpacks 0xRRGGBBAA into 8-bit channels.
func UnpackRGBA(rgba uint32) (r, g, b, a uint8) {
	return uint8(rgba >> 24), uint8(rgba >> 16), uint8(rgba >> 8), uint8(rgba)
}

// FormatHexRGB formats a packed 0xRRGGBBAA color as uppercase #RRGGBB.
func FormatHexRGB(rgba uint32) string {
	r, g, b, _ := UnpackRGBA(rgba)
	return fmt.Sprintf("#%02X%02X%02X", r, g, b)
}

// ColorFromRGBA converts a packed 0xRRGGBBAA color to a MyGo style.Color.
func ColorFromRGBA(rgba uint32) style.Color {
	r, g, b, a := UnpackRGBA(rgba)
	return style.RGBA(r, g, b, float32(a)/255.0)
}

func makePreset(id, name, hex string) ColorPreset {
	c := style.Hex(hex)
	if c.A == 0 {
		c.A = 255
	}
	return ColorPreset{
		ID:    id,
		Name:  name,
		Hex:   strings.ToUpper(hex),
		RGBA:  PackRGBA(c.R, c.G, c.B, c.A),
		Color: c,
	}
}

var quickColorPresets = []ColorPreset{
	makePreset("vermilion", "Vermilion Red", "#E53935"),
	makePreset("yellow", "Bright Yellow", "#FFD600"),
	makePreset("deep-blue", "Deep Blue", "#1D4ED8"),
	makePreset("white", "Pure White", "#FFFFFF"),
	makePreset("black", "Pure Black", "#000000"),
}

var expandedColorPresets = []ColorPreset{
	makePreset("emerald", "Emerald Green", "#10B981"),
	makePreset("orange", "Signal Orange", "#F97316"),
	makePreset("purple", "Electric Purple", "#9333EA"),
	makePreset("cyan", "Laser Cyan", "#06B6D4"),
	makePreset("magenta", "Vivid Pink", "#EC4899"),
	makePreset("lime", "Highlighter Lime", "#84CC16"),
	makePreset("crimson", "Deep Crimson", "#BE123C"),
	makePreset("indigo", "Royal Indigo", "#4F46E5"),
	makePreset("amber", "Warm Amber", "#D97706"),
	makePreset("slate", "Graphite Slate", "#475569"),
}

// ColorPresets returns the 5 quick high-contrast presentation ink colors:
// vermilion red, bright yellow, deep blue, pure white, and pure black.
func ColorPresets() []ColorPreset {
	out := make([]ColorPreset, len(quickColorPresets))
	copy(out, quickColorPresets)
	return out
}

// ExpandedColorPresets returns additional high-contrast colors shown in the
// expanded palette popover.
func ExpandedColorPresets() []ColorPreset {
	out := make([]ColorPreset, len(expandedColorPresets))
	copy(out, expandedColorPresets)
	return out
}

// AllColorPresets returns both quick and expanded color presets.
func AllColorPresets() []ColorPreset {
	out := make([]ColorPreset, 0, len(quickColorPresets)+len(expandedColorPresets))
	out = append(out, quickColorPresets...)
	out = append(out, expandedColorPresets...)
	return out
}

// PresetByRGBA looks up a named color preset by its packed 0xRRGGBBAA value.
func PresetByRGBA(rgba uint32) (ColorPreset, bool) {
	for _, p := range quickColorPresets {
		if p.RGBA == rgba {
			return p, true
		}
	}
	for _, p := range expandedColorPresets {
		if p.RGBA == rgba {
			return p, true
		}
	}
	return ColorPreset{}, false
}

// DefaultInkColor returns the default presentation pen color (Vermilion Red).
func DefaultInkColor() uint32 {
	return quickColorPresets[0].RGBA
}

var (
	compiledOnce  sync.Once
	compiledTheme controls.CompiledTheme
	compiledOK    bool
)

func loadCompiledMica() (controls.CompiledTheme, bool) {
	compiledOnce.Do(func() {
		raw, err := recipes.Read(DefaultPresetID)
		if err != nil {
			return
		}
		parsed, err := controls.ReadCompiledTheme(bytes.NewReader(raw))
		if err != nil {
			return
		}
		compiledTheme = parsed
		compiledOK = true
	})
	return compiledTheme, compiledOK
}

// ThemeManager binds the global deziro-ui theme context and manages Light,
// Dark, and System theme switching for the floating overlay UI.
type ThemeManager struct {
	mu          sync.RWMutex
	presetID    string
	mode        ThemeMode
	systemDark  bool
	lightTheme  *mygoui.Theme
	darkTheme   *mygoui.Theme
	lightKit    controls.Kit
	darkKit     controls.Kit
	modeSig     *mygoui.Signal[ThemeMode]
	darkSig     *mygoui.Signal[bool]
	themeSig    *mygoui.Signal[*mygoui.Theme]
	onChange    []func(mode ThemeMode, dark bool)
	boundCtx    *mygoui.Context
}

// NewThemeManager initializes a deziro-ui ThemeManager with the requested
// initial mode and system dark-mode preference.
func NewThemeManager(initial ThemeMode, systemDark bool) *ThemeManager {
	if initial != ThemeLight && initial != ThemeDark && initial != ThemeSystem {
		initial = ThemeSystem
	}

	lightTokens := presets.Select(DefaultPresetID, "light").Tokens()
	darkTokens := presets.Select(DefaultPresetID, "dark").Tokens()

	lightTheme := theme.Window(lightTokens, false)
	darkTheme := theme.Window(darkTokens, true)

	lightKit := controls.NewKit(lightTokens, false).WithCompactControls()
	darkKit := controls.NewKit(darkTokens, true).WithCompactControls()

	if compiled, ok := loadCompiledMica(); ok {
		if k, err := compiled.Kit("light"); err == nil {
			lightKit = k.WithCompactControls()
		}
		if k, err := compiled.Kit("dark"); err == nil {
			darkKit = k.WithCompactControls()
		}
	}

	tm := &ThemeManager{
		presetID:   DefaultPresetID,
		mode:       initial,
		systemDark: systemDark,
		lightTheme: lightTheme,
		darkTheme:  darkTheme,
		lightKit:   lightKit,
		darkKit:    darkKit,
	}
	dark := tm.resolveDarkLocked()
	tm.modeSig = mygoui.NewSignal(initial)
	tm.darkSig = mygoui.NewSignal(dark)
	tm.themeSig = mygoui.NewSignal(tm.activeThemeLocked(dark))
	return tm
}

func (tm *ThemeManager) resolveDarkLocked() bool {
	switch tm.mode {
	case ThemeDark:
		return true
	case ThemeLight:
		return false
	default:
		return tm.systemDark
	}
}

func (tm *ThemeManager) activeThemeLocked(dark bool) *mygoui.Theme {
	if dark {
		return tm.darkTheme
	}
	return tm.lightTheme
}

// Mode returns the configured ThemeMode (ThemeSystem, ThemeLight, or ThemeDark).
func (tm *ThemeManager) Mode() ThemeMode {
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	return tm.mode
}

// IsDark reports whether the currently resolved deziro-ui appearance is dark.
func (tm *ThemeManager) IsDark() bool {
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	return tm.resolveDarkLocked()
}

// ResolvedMode returns "dark" or "light" for deziro-ui recipe lookups.
func (tm *ThemeManager) ResolvedMode() string {
	if tm.IsDark() {
		return "dark"
	}
	return "light"
}

// SetMode changes the active ThemeMode and updates signals, bound context, and
// change listeners.
func (tm *ThemeManager) SetMode(mode ThemeMode) {
	if mode != ThemeLight && mode != ThemeDark && mode != ThemeSystem {
		mode = ThemeSystem
	}
	tm.mu.Lock()
	changed := tm.mode != mode
	tm.mode = mode
	dark := tm.resolveDarkLocked()
	activeTheme := tm.activeThemeLocked(dark)
	ctx := tm.boundCtx
	listeners := slices.Clone(tm.onChange)
	tm.mu.Unlock()

	tm.modeSig.Set(mode)
	tm.darkSig.Set(dark)
	tm.themeSig.Set(activeTheme)
	if ctx != nil {
		ctx.SetTheme(activeTheme)
	}
	if changed {
		for _, fn := range listeners {
			if fn != nil {
				fn(mode, dark)
			}
		}
	}
}

// CycleMode cycles Light -> Dark -> System -> Light (starting from current
// mode) so a single toolbar button can toggle readability over any PPT slide.
func (tm *ThemeManager) CycleMode() ThemeMode {
	var next ThemeMode
	switch tm.Mode() {
	case ThemeSystem:
		if tm.IsDark() {
			next = ThemeLight
		} else {
			next = ThemeDark
		}
	case ThemeLight:
		next = ThemeDark
	case ThemeDark:
		next = ThemeSystem
	default:
		next = ThemeLight
	}
	tm.SetMode(next)
	return next
}

// SetSystemDark updates the OS dark-mode flag. When Mode() == ThemeSystem, the
// active deziro-ui theme updates immediately.
func (tm *ThemeManager) SetSystemDark(dark bool) {
	tm.mu.Lock()
	prevDark := tm.resolveDarkLocked()
	tm.systemDark = dark
	nowDark := tm.resolveDarkLocked()
	mode := tm.mode
	activeTheme := tm.activeThemeLocked(nowDark)
	ctx := tm.boundCtx
	listeners := slices.Clone(tm.onChange)
	tm.mu.Unlock()

	if prevDark != nowDark {
		tm.darkSig.Set(nowDark)
		tm.themeSig.Set(activeTheme)
		if ctx != nil {
			ctx.SetTheme(activeTheme)
		}
		for _, fn := range listeners {
			if fn != nil {
				fn(mode, nowDark)
			}
		}
	}
}

// OnChange registers a callback invoked whenever the theme mode or resolved
// dark state changes.
func (tm *ThemeManager) OnChange(fn func(mode ThemeMode, dark bool)) {
	if fn == nil {
		return
	}
	tm.mu.Lock()
	tm.onChange = append(tm.onChange, fn)
	tm.mu.Unlock()
}

// ApplyContext binds the deziro-ui light/dark theme pair and active theme to a
// MyGo ui.Context, and keeps the window's implicit root element background
// transparent (A == 0) so the DirectComposition / transparent overlay never
// paints an opaque wall over the underlying desktop/PPT while preserving
// Theme.Background for deziro-ui widgets (StatusBadge, tooltips, ZoomBox).
func (tm *ThemeManager) ApplyContext(c *mygoui.Context) {
	if c == nil {
		return
	}
	tm.mu.Lock()
	tm.boundCtx = c
	light := tm.lightTheme
	dark := tm.darkTheme
	active := tm.activeThemeLocked(tm.resolveDarkLocked())
	tm.mu.Unlock()

	c.SetThemes(light, dark)
	c.SetTheme(active)
	c.Root().Style(style.Background(style.Transparent))
}

// Theme returns the currently active MyGo *ui.Theme backed by deziro-ui tokens.
func (tm *ThemeManager) Theme() *mygoui.Theme {
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	return tm.activeThemeLocked(tm.resolveDarkLocked())
}

// LightTheme returns the resolved deziro-ui light *ui.Theme.
func (tm *ThemeManager) LightTheme() *mygoui.Theme {
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	return tm.lightTheme
}

// DarkTheme returns the resolved deziro-ui dark *ui.Theme.
func (tm *ThemeManager) DarkTheme() *mygoui.Theme {
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	return tm.darkTheme
}

// Tokens returns the active deziro-ui semantic theme.Tokens.
func (tm *ThemeManager) Tokens() theme.Tokens {
	return presets.Select(tm.presetID, tm.ResolvedMode()).Tokens()
}

// DynamicKit returns a compact deziro-ui controls.Kit that reads the active
// *ui.Theme reactively from the enclosing ui.Themed scope so containers and
// popover anchors repaint live on theme changes without remounting.
func (tm *ThemeManager) DynamicKit() controls.Kit {
	return (controls.Kit{}).WithCompactControls()
}

// ButtonRadius returns the active deziro-ui button corner radius used by
// DynamicKit().ActionButtonPaint (e.g., 8px rounded-square for Mica).
func (tm *ThemeManager) ButtonRadius(c *mygoui.Context) float32 {
	if c != nil {
		if th := tm.DynamicKit().Theme(c); th != nil && th.Radius > 0 {
			return th.Radius
		}
	}
	if th := tm.Theme(); th != nil && th.Radius > 0 {
		return th.Radius
	}
	return 8
}

// Kit returns the active deziro-ui controls.Kit with compiled Mica recipes.
func (tm *ThemeManager) Kit() controls.Kit {
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	if tm.resolveDarkLocked() {
		return tm.darkKit
	}
	return tm.lightKit
}

// FloatingPanelAppearance returns the deziro-ui floating panel appearance for
// the active theme mode.
func (tm *ThemeManager) FloatingPanelAppearance() theme.FloatingPanelAppearance {
	return recipesnative.Viewer(tm.presetID, tm.ResolvedMode()).Frame
}

// ToolbarPattern returns a deziro-ui patterns.Toolbar configured for the active
// theme mode.
func (tm *ThemeManager) ToolbarPattern() *patterns.Toolbar {
	return patterns.NewToolbar(recipesnative.Toolbar(tm.presetID, tm.ResolvedMode()), "", nil)
}

// FormPattern returns a deziro-ui patterns.Form configured for the active theme
// mode and linked to the compiled recipe kit.
func (tm *ThemeManager) FormPattern() *patterns.Form {
	kit := tm.Kit()
	return patterns.NewForm(recipesnative.Form(tm.presetID, tm.ResolvedMode()), "", nil).WithRecipe(&kit)
}

// InputsPattern returns a deziro-ui patterns.Inputs configured for the active
// theme mode and linked to the compiled recipe kit.
func (tm *ThemeManager) InputsPattern() *patterns.Inputs {
	kit := tm.Kit()
	return patterns.NewInputs(recipesnative.Inputs(tm.presetID, tm.ResolvedMode()), "", nil).WithRecipe(&kit)
}

// ModeSignal returns a reactive signal tracking the configured ThemeMode.
func (tm *ThemeManager) ModeSignal() *mygoui.Signal[ThemeMode] {
	return tm.modeSig
}

// DarkSignal returns a reactive signal tracking whether dark mode is active.
func (tm *ThemeManager) DarkSignal() *mygoui.Signal[bool] {
	return tm.darkSig
}

// ThemeSignal returns a reactive signal tracking the active *ui.Theme.
func (tm *ThemeManager) ThemeSignal() *mygoui.Signal[*mygoui.Theme] {
	return tm.themeSig
}

// ColorPresets returns the quick high-contrast presentation color presets.
func (tm *ThemeManager) ColorPresets() []ColorPreset {
	return ColorPresets()
}

// ExpandedColorPresets returns the expanded presentation color presets.
func (tm *ThemeManager) ExpandedColorPresets() []ColorPreset {
	return ExpandedColorPresets()
}
