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
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/desktop"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/patterns"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/theme"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/themes"
	"github.com/qiyuanhuakai/dezirocanvas/internal/i18n"
)

// SurfaceTheme selects one of the two official surface themes bundled in
// deziro-ui v0.8.1 (packages/ui-native/themes):
//   - SurfaceFlatWhite ("macos"): FlatWhite / 平白
//   - SurfaceLiquidGlass ("liquid-glass"): Liquid Glass / 液态玻璃
type SurfaceTheme string

const (
	// SurfaceFlatWhite maps to deziro-ui v0.8.1's FlatWhite ("macos") recipe.
	SurfaceFlatWhite SurfaceTheme = "macos"
	// SurfaceLiquidGlass maps to deziro-ui v0.8.1's Liquid Glass ("liquid-glass") recipe.
	SurfaceLiquidGlass SurfaceTheme = "liquid-glass"

	// DefaultSurfaceTheme is 平白 (FlatWhite).
	DefaultSurfaceTheme SurfaceTheme = SurfaceFlatWhite
	// DefaultPresetID is the canonical deziro-ui v0.8.1 recipe ID for the default surface.
	DefaultPresetID = string(DefaultSurfaceTheme)
)

// SupportedSurfaceThemes returns the ordered list of MIT surface themes.
func SupportedSurfaceThemes() []SurfaceTheme {
	return []SurfaceTheme{SurfaceFlatWhite, SurfaceLiquidGlass}
}

// NormalizeSurfaceTheme normalizes user, config, or recipe strings into one of
// the two MIT surface themes, defaulting to SurfaceFlatWhite ("macos").
func NormalizeSurfaceTheme(raw string) SurfaceTheme {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "liquid-glass", "liquidglass", "glass", "液态玻璃", "likva vitro":
		return SurfaceLiquidGlass
	case "macos", "flat", "flatwhite", "flat-white", "平白", "plata blanko":
		return SurfaceFlatWhite
	default:
		return DefaultSurfaceTheme
	}
}

// RecipeID returns the exact deziro-ui v0.8.1 ui-native/themes recipe identifier.
func (s SurfaceTheme) RecipeID() string {
	return string(NormalizeSurfaceTheme(string(s)))
}

// Label returns the official English display name for the surface theme.
func (s SurfaceTheme) Label() string {
	return s.LabelFor(i18n.LocaleEn)
}

// LabelFor returns the localized display name for the surface theme.
func (s SurfaceTheme) LabelFor(loc i18n.Locale) string {
	str := i18n.For(loc)
	switch NormalizeSurfaceTheme(string(s)) {
	case SurfaceLiquidGlass:
		return str.SurfaceLiquidGlassLabel
	default:
		return str.SurfaceFlatWhiteLabel
	}
}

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

type surfaceVariantKey struct {
	surface SurfaceTheme
	dark    bool
}

type surfaceVariant struct {
	kit              controls.Kit
	tokens           theme.Tokens
	uiTheme          *mygoui.Theme
	floatingPanel    theme.FloatingPanelAppearance
	cardFill         style.Color
	cardBorder       style.Color
	cardRadius       float32
	cardHighlights   []style.BoxShadow
	dialogStyle      theme.WidgetStyle
	dialogFill       style.Color
	dialogBorder     style.Color
	dialogRadius     float32
	dialogShadows    []style.BoxShadow
	opaqueFill       style.Color
	backdrop         desktop.Backdrop
	hasGlassBackdrop bool
}

var (
	surfaceCatalogOnce sync.Once
	surfaceCatalog     map[surfaceVariantKey]surfaceVariant
)

func boxShadowsFromTheme(shadows []theme.Shadow) []style.BoxShadow {
	if len(shadows) == 0 {
		return nil
	}
	out := make([]style.BoxShadow, 0, len(shadows))
	for _, s := range shadows {
		out = append(out, style.BoxShadow{
			X:      s.Values[0],
			Y:      s.Values[1],
			Blur:   s.Values[2],
			Spread: s.Values[3],
			Color:  style.RGBA(s.Color[0], s.Color[1], s.Color[2], float32(s.Color[3])/255.0),
			Inset:  s.Inset,
		})
	}
	return out
}

func loadSurfaceCatalog() map[surfaceVariantKey]surfaceVariant {
	surfaceCatalogOnce.Do(func() {
		surfaceCatalog = make(map[surfaceVariantKey]surfaceVariant, 4)
		for _, surf := range SupportedSurfaceThemes() {
			raw, err := themes.Read(surf.RecipeID())
			if err != nil {
				panic(fmt.Errorf("load deziro-ui theme %q: %w", surf.RecipeID(), err))
			}
			compiled, err := controls.ReadCompiledTheme(bytes.NewReader(raw))
			if err != nil {
				panic(fmt.Errorf("parse deziro-ui theme %q: %w", surf.RecipeID(), err))
			}
			materialName := "blur"
			if surf == SurfaceLiquidGlass {
				materialName = "liquid-glass"
			}
			skin, err := desktop.CompileSkin(compiled, []byte(`{"material":"`+materialName+`"}`), nil)
			if err != nil {
				panic(fmt.Errorf("compile deziro-ui skin %q: %w", surf.RecipeID(), err))
			}
			for _, dark := range []bool{false, true} {
				mode := "light"
				if dark {
					mode = "dark"
				}
				kit, err := compiled.Kit(mode)
				if err != nil {
					panic(fmt.Errorf("resolve deziro-ui theme %q/%s: %w", surf.RecipeID(), mode, err))
				}
				compactKit := kit.WithCompactControls()
				tokens := compactKit.DesktopTokens(theme.Select(mode))
				uiTheme := buildUITheme(compactKit, tokens, dark)

				appearance, err := skin.Appearance(mode)
				if err != nil {
					panic(fmt.Errorf("resolve deziro-ui appearance %q/%s: %w", surf.RecipeID(), mode, err))
				}
				backdrop, err := skin.Backdrop(mode, false)
				if err != nil {
					panic(fmt.Errorf("resolve deziro-ui backdrop %q/%s: %w", surf.RecipeID(), mode, err))
				}
				backdrop.OverImage = true

				cardStyle := compactKit.DesktopPaint("card", theme.WidgetStyle{Opacity: 1}, controls.DesktopState{})
				cardFill := colorFromBytes(cardStyle.Fill, uiTheme.Surface)
				cardBorder := colorFromBytes(cardStyle.Border, uiTheme.Border)
				cardRadius := cardStyle.Radius
				if cardRadius <= 0 {
					cardRadius = uiTheme.Radius + 6
				}

				// Extract inset specular highlights authored by deziro-ui v0.8.1's
				// Native desktop toolbar/card design (e.g. Liquid Glass rim light).
				var cardHighlights []style.BoxShadow
				for _, sh := range boxShadowsFromTheme(appearance.Toolbar().Frame.Shadows) {
					if sh.Inset {
						cardHighlights = append(cardHighlights, sh)
					}
				}

				dialogAppearance := appearance.Dialog().Confirmation
				dialogStyle := compactKit.DesktopPaint("dialog", dialogAppearance, controls.DesktopState{})
				dialogFill := colorFromBytes(dialogAppearance.Fill, colorFromBytes(dialogStyle.Fill, uiTheme.Surface))
				dialogBorder := colorFromBytes(dialogAppearance.Border, colorFromBytes(dialogStyle.Border, uiTheme.Border))
				dialogRadius := dialogStyle.Radius
				if dialogRadius <= 0 {
					dialogRadius = appearance.ScrollDialog().Panel.Radius
				}
				if dialogRadius <= 0 {
					dialogRadius = 14
				}
				dialogShadows := boxShadowsFromTheme(dialogAppearance.Shadows)
				if len(dialogShadows) == 0 {
					dialogShadows = []style.BoxShadow{{Y: 8, Blur: 24, Spread: -4, Color: style.RGBA(0, 0, 0, 0.22)}}
				}

				opaqueFill := paletteRoleColor(compactKit, uiTheme.Background, "popupFallback", "background")
				opaqueFill.A = 255

				winStyle := compactKit.DesktopWindow(true)
				strength, _ := compactKit.DesktopBlur()
				hasGlassBackdrop := winStyle.BackdropBlur > 0 && strength > 0

				surfaceCatalog[surfaceVariantKey{surface: surf, dark: dark}] = surfaceVariant{
					kit:              compactKit,
					tokens:           tokens,
					uiTheme:          uiTheme,
					floatingPanel:    appearance.FloatingPanel(),
					cardFill:         cardFill,
					cardBorder:       cardBorder,
					cardRadius:       cardRadius,
					cardHighlights:   cardHighlights,
					dialogStyle:      dialogAppearance,
					dialogFill:       dialogFill,
					dialogBorder:     dialogBorder,
					dialogRadius:     dialogRadius,
					dialogShadows:    dialogShadows,
					opaqueFill:       opaqueFill,
					backdrop:         backdrop,
					hasGlassBackdrop: hasGlassBackdrop,
				}
			}
		}
	})
	return surfaceCatalog
}

func paletteRoleColor(kit controls.Kit, fallback style.Color, roles ...string) style.Color {
	for _, role := range roles {
		if c, ok := kit.PaletteColor(role); ok {
			return style.RGBA(c[0], c[1], c[2], float32(c[3])/255.0)
		}
	}
	return fallback
}

func colorFromBytes(c [4]uint8, fallback style.Color) style.Color {
	if c == ([4]uint8{}) {
		return fallback
	}
	return style.RGBA(c[0], c[1], c[2], float32(c[3])/255.0)
}

func buildUITheme(kit controls.Kit, tokens theme.Tokens, dark bool) *mygoui.Theme {
	// In deziro-ui v0.8.1, DesktopTokens already projects the authored opaque
	// window palette from desktoprecipe.Design.Window (Surface, Border, Radius,
	// FontFamilies). Preserve those opaque host window roles and only fill in
	// extra semantic roles absent from theme.Tokens.
	t := theme.Window(tokens, dark)
	t.AccentText = paletteRoleColor(kit, t.AccentText, "onAccent")
	t.Focus = paletteRoleColor(kit, t.Focus, "focus")
	t.Success = paletteRoleColor(kit, t.Success, "success")
	t.Warning = paletteRoleColor(kit, t.Warning, "warning")
	t.Danger = paletteRoleColor(kit, t.Danger, "danger")
	t.Inverse, t.InverseText = t.Text, t.Background
	t.Inverse.A, t.InverseText.A = 255, 255
	return t
}

func contrastBackground(dark bool) style.Color {
	if dark {
		return style.Hex("#000000")
	}
	return style.Hex("#ffffff")
}

// ThemeManager binds the global deziro-ui v0.8.1 theme context and manages
// Light / Dark / System color modes alongside the two official surface themes
// (FlatWhite / 平白 and Liquid Glass / 液态玻璃).
type ThemeManager struct {
	mu              sync.RWMutex
	surface         SurfaceTheme
	mode            ThemeMode
	systemDark      bool
	lightVariant    surfaceVariant
	darkVariant     surfaceVariant
	surfaceSig      *mygoui.Signal[SurfaceTheme]
	modeSig         *mygoui.Signal[ThemeMode]
	darkSig         *mygoui.Signal[bool]
	themeSig        *mygoui.Signal[*mygoui.Theme]
	onChange        []func(mode ThemeMode, dark bool)
	onSurfaceChange []func(surface SurfaceTheme)
	boundCtx        *mygoui.Context
}

// NewThemeManager initializes a deziro-ui v0.8.1 ThemeManager with the
// requested initial color mode, system dark-mode preference, and default
// FlatWhite (平白) surface theme.
func NewThemeManager(initial ThemeMode, systemDark bool) *ThemeManager {
	if initial != ThemeLight && initial != ThemeDark && initial != ThemeSystem {
		initial = ThemeSystem
	}

	catalog := loadSurfaceCatalog()
	surface := DefaultSurfaceTheme
	lightV := catalog[surfaceVariantKey{surface: surface, dark: false}]
	darkV := catalog[surfaceVariantKey{surface: surface, dark: true}]

	tm := &ThemeManager{
		surface:      surface,
		mode:         initial,
		systemDark:   systemDark,
		lightVariant: lightV,
		darkVariant:  darkV,
	}
	dark := tm.resolveDarkLocked()
	tm.surfaceSig = mygoui.NewSignal(surface)
	tm.modeSig = mygoui.NewSignal(initial)
	tm.darkSig = mygoui.NewSignal(dark)
	tm.themeSig = mygoui.NewSignal(tm.activeVariantLocked(dark).uiTheme)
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

func (tm *ThemeManager) activeVariantLocked(dark bool) surfaceVariant {
	if dark {
		return tm.darkVariant
	}
	return tm.lightVariant
}

// Surface returns the active MIT SurfaceTheme (SurfaceFlatWhite or SurfaceLiquidGlass).
func (tm *ThemeManager) Surface() SurfaceTheme {
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	return tm.surface
}

// SetSurface switches between the two MIT surface themes (FlatWhite / 平白 and
// Liquid Glass / 液态玻璃) and updates signals, bound MyGo context (while keeping
// the transparent overlay root intact), and surface listeners.
func (tm *ThemeManager) SetSurface(surface SurfaceTheme) {
	norm := NormalizeSurfaceTheme(string(surface))
	catalog := loadSurfaceCatalog()

	tm.mu.Lock()
	changed := tm.surface != norm
	tm.surface = norm
	tm.lightVariant = catalog[surfaceVariantKey{surface: norm, dark: false}]
	tm.darkVariant = catalog[surfaceVariantKey{surface: norm, dark: true}]
	dark := tm.resolveDarkLocked()
	lightTheme := tm.lightVariant.uiTheme
	darkTheme := tm.darkVariant.uiTheme
	activeTheme := tm.activeVariantLocked(dark).uiTheme
	ctx := tm.boundCtx
	listeners := slices.Clone(tm.onSurfaceChange)
	tm.mu.Unlock()

	tm.surfaceSig.Set(norm)
	tm.themeSig.Set(activeTheme)
	if ctx != nil {
		ctx.SetThemes(lightTheme, darkTheme)
		ctx.SetTheme(activeTheme)
		ctx.Root().Style(style.Background(style.Transparent))
	}
	if changed {
		for _, fn := range listeners {
			if fn != nil {
				fn(norm)
			}
		}
	}
}

// OnSurfaceChange registers a callback invoked whenever the active MIT surface
// theme changes between FlatWhite and Liquid Glass.
func (tm *ThemeManager) OnSurfaceChange(fn func(surface SurfaceTheme)) {
	if fn == nil {
		return
	}
	tm.mu.Lock()
	tm.onSurfaceChange = append(tm.onSurfaceChange, fn)
	tm.mu.Unlock()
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
	activeTheme := tm.activeVariantLocked(dark).uiTheme
	ctx := tm.boundCtx
	listeners := slices.Clone(tm.onChange)
	tm.mu.Unlock()

	tm.modeSig.Set(mode)
	tm.darkSig.Set(dark)
	tm.themeSig.Set(activeTheme)
	if ctx != nil {
		ctx.SetTheme(activeTheme)
		ctx.Root().Style(style.Background(style.Transparent))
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
	activeTheme := tm.activeVariantLocked(nowDark).uiTheme
	ctx := tm.boundCtx
	listeners := slices.Clone(tm.onChange)
	tm.mu.Unlock()

	if prevDark != nowDark {
		tm.darkSig.Set(nowDark)
		tm.themeSig.Set(activeTheme)
		if ctx != nil {
			ctx.SetTheme(activeTheme)
			ctx.Root().Style(style.Background(style.Transparent))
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
	light := tm.lightVariant.uiTheme
	dark := tm.darkVariant.uiTheme
	active := tm.activeVariantLocked(tm.resolveDarkLocked()).uiTheme
	tm.mu.Unlock()

	c.SetThemes(light, dark)
	c.SetTheme(active)
	c.Root().Style(style.Background(style.Transparent))
}

// Theme returns the currently active MyGo *ui.Theme backed by deziro-ui v0.8.1 tokens.
func (tm *ThemeManager) Theme() *mygoui.Theme {
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	return tm.activeVariantLocked(tm.resolveDarkLocked()).uiTheme
}

// LightTheme returns the resolved deziro-ui light *ui.Theme for the active surface.
func (tm *ThemeManager) LightTheme() *mygoui.Theme {
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	return tm.lightVariant.uiTheme
}

// DarkTheme returns the resolved deziro-ui dark *ui.Theme for the active surface.
func (tm *ThemeManager) DarkTheme() *mygoui.Theme {
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	return tm.darkVariant.uiTheme
}

// Tokens returns the active deziro-ui semantic theme.Tokens.
func (tm *ThemeManager) Tokens() theme.Tokens {
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	tokens := tm.activeVariantLocked(tm.resolveDarkLocked()).tokens
	tokens.FontFamilies = slices.Clone(tokens.FontFamilies)
	return tokens
}

func (tm *ThemeManager) activeVariant() surfaceVariant {
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	return tm.activeVariantLocked(tm.resolveDarkLocked())
}

// DynamicKit returns a compact deziro-ui controls.Kit that reads the active
// *ui.Theme reactively from the enclosing ui.Themed scope so containers and
// popover anchors repaint live on theme changes without remounting.
func (tm *ThemeManager) DynamicKit() controls.Kit {
	return (controls.Kit{}).WithCompactControls()
}

// ButtonRadius returns the active deziro-ui v0.8.1 button corner radius used by
// ActionButtonPaint (8px for both FlatWhite / 平白 and Liquid Glass / 液态玻璃).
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

// Kit returns the active deziro-ui v0.8.1 controls.Kit compiled from the
// selected theme recipe (FlatWhite / 平白 or Liquid Glass / 液态玻璃).
func (tm *ThemeManager) Kit() controls.Kit {
	return tm.activeVariant().kit
}

// ActionButtonPaint returns a reactive style.Attr delegating to the active
// compiled theme's ActionButtonPaint recipe so toolbar icon buttons update
// their corner radius, glass fill, border, and active accent immediately on
// SurfaceTheme or Light/Dark switches without unmounting.
func (tm *ThemeManager) ActionButtonPaint(c *mygoui.Context, active func() bool) style.Attr {
	return style.Dynamic(func() style.Attr {
		_ = tm.darkSig.Get()
		_ = tm.surfaceSig.Get()
		return tm.Kit().ActionButtonPaint(c, active)
	})
}

// PaintSurfaceCard applies the active surface theme's floating card styling
// (fill, border, concentric radius, deziro-ui v0.8.1 desktop.Backdrop Liquid
// Glass blur material, specular inset highlights, and elevation shadow)
// reactively to el without remounting its children.
func (tm *ThemeManager) PaintSurfaceCard(c *mygoui.Context, el mygoui.Element, shadow style.BoxShadow) mygoui.Element {
	mygoui.Effect(func() {
		_ = tm.darkSig.Get()
		_ = tm.surfaceSig.Get()
		if !el.Valid() {
			return
		}
		v := tm.activeVariant()
		if v.hasGlassBackdrop {
			el.Material(v.backdrop)
			return
		}
		el.Material(nil)
	})
	return el.Style(style.Dynamic(func() style.Attr {
		dark := tm.darkSig.Get()
		_ = tm.surfaceSig.Get()
		v := tm.activeVariant()
		fill := v.cardFill
		border := v.cardBorder
		text := v.uiTheme.Text
		if c != nil {
			prefs := c.Preferences()
			if prefs.HighContrast {
				fill = contrastBackground(dark)
				border = v.uiTheme.Text
			} else if prefs.ReduceTransparency {
				fill = v.opaqueFill
			}
		}
		outerRadius := tm.ButtonRadius(c) + 6
		shadows := make([]style.BoxShadow, 0, len(v.cardHighlights)+1)
		shadows = append(shadows, v.cardHighlights...)
		shadows = append(shadows, shadow)
		return style.Of(
			style.Background(fill),
			style.TextColor(text),
			style.Radius(outerRadius),
			style.BorderWidth(1),
			style.BorderColor(border),
			style.Shadow(shadows),
		)
	}))
}

// PaintDialogSurface applies the active surface theme's dialog/popover
// recipe (fill, border, radius, authored shadows, and deziro-ui v0.8.1
// desktop.Backdrop frosted Liquid Glass material) to panel without unmounting
// open popovers when switching surface or color mode.
func (tm *ThemeManager) PaintDialogSurface(c *mygoui.Context, panel mygoui.Element) mygoui.Element {
	mygoui.Effect(func() {
		_ = tm.darkSig.Get()
		_ = tm.surfaceSig.Get()
		if !panel.Valid() {
			return
		}
		v := tm.activeVariant()
		if v.hasGlassBackdrop {
			panel.Material(v.backdrop)
			return
		}
		panel.Material(nil)
	})
	return panel.Style(style.Dynamic(func() style.Attr {
		dark := tm.darkSig.Get()
		_ = tm.surfaceSig.Get()
		v := tm.activeVariant()
		fill := v.dialogFill
		border := v.dialogBorder
		text := v.uiTheme.Text
		if c != nil {
			prefs := c.Preferences()
			if prefs.HighContrast {
				fill = contrastBackground(dark)
				border = v.uiTheme.Text
			} else if prefs.ReduceTransparency {
				overlay := v.kit.DesktopOverlay("dialog", v.dialogStyle, true)
				fill = colorFromBytes(overlay.Fill, v.opaqueFill)
			}
		}
		return style.Of(
			style.Background(fill),
			style.TextColor(text),
			style.Radius(v.dialogRadius),
			style.BorderWidth(1),
			style.BorderColor(border),
			style.Shadow(v.dialogShadows),
		)
	}))
}

// DesktopStyles returns the deziro-ui v0.8.1 desktop pattern suite derived
// directly from the active compiled recipe (FlatWhite or Liquid Glass).
// In v0.8.1, desktop.FromRecipe automatically activates the full Native
// desktop design for shipped FlatWhite ("macos") and Liquid Glass recipes.
func (tm *ThemeManager) DesktopStyles() desktop.Styles {
	mode := tm.ResolvedMode()
	return desktop.FromRecipe(tm.Kit(), theme.Select(mode), desktop.Options{}, nil)
}

// FloatingPanelAppearance returns the deziro-ui v0.8.1 floating panel appearance
// resolved from the active surface theme skin.
func (tm *ThemeManager) FloatingPanelAppearance() theme.FloatingPanelAppearance {
	return tm.activeVariant().floatingPanel
}

// ToolbarPattern returns a deziro-ui patterns.Toolbar configured for the active
// MIT theme and color mode.
func (tm *ThemeManager) ToolbarPattern() *patterns.Toolbar {
	return tm.DesktopStyles().Toolbar()
}

// FormPattern returns a deziro-ui patterns.Form configured for the active MIT
// theme and color mode.
func (tm *ThemeManager) FormPattern() *patterns.Form {
	return tm.DesktopStyles().Form()
}

// InputsPattern returns a deziro-ui patterns.Inputs configured for the active
// MIT theme and color mode.
func (tm *ThemeManager) InputsPattern() *patterns.Inputs {
	return tm.DesktopStyles().Inputs()
}

// SurfaceSignal returns a reactive signal tracking the active MIT SurfaceTheme.
func (tm *ThemeManager) SurfaceSignal() *mygoui.Signal[SurfaceTheme] {
	return tm.surfaceSig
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
