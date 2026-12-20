package canvas

import (
	"bytes"
	"fmt"
	"strings"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/controls"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/desktop"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/patterns"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/theme"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/themes"
)

const (
	// SurfaceFlatWhiteID is deziro-ui v0.8.1's FlatWhite (平白) recipe ID.
	SurfaceFlatWhiteID = "macos"
	// SurfaceLiquidGlassID is deziro-ui v0.8.1's Liquid Glass (液态玻璃) recipe ID.
	SurfaceLiquidGlassID = "liquid-glass"
)

// NormalizeSurfaceID normalizes a surface theme identifier to either
// SurfaceFlatWhiteID ("macos") or SurfaceLiquidGlassID ("liquid-glass").
func NormalizeSurfaceID(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "liquid-glass", "liquidglass", "glass", "液态玻璃", "likva vitro":
		return SurfaceLiquidGlassID
	default:
		return SurfaceFlatWhiteID
	}
}

type canvasSurfaceKey struct {
	id   string
	dark bool
}

type canvasSurfaceSpec struct {
	kit              controls.Kit
	mode             string
	dialogStyle      theme.WidgetStyle
	dialogFill       style.Color
	dialogBorder     style.Color
	dialogRadius     float32
	dialogShadows    []style.BoxShadow
	buttonRadius     float32
	opaqueFill       style.Color
	textColor        style.Color
	backdrop         desktop.Backdrop
	hasGlassBackdrop bool
}

var (
	canvasSurfaceOnce sync.Once
	canvasSurfaces    map[canvasSurfaceKey]canvasSurfaceSpec
)

func canvasBoxShadows(shadows []theme.Shadow) []style.BoxShadow {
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

func canvasColorFromBytes(c [4]uint8, fallback style.Color) style.Color {
	if c == ([4]uint8{}) {
		return fallback
	}
	return style.RGBA(c[0], c[1], c[2], float32(c[3])/255.0)
}

func loadCanvasSurfaces() map[canvasSurfaceKey]canvasSurfaceSpec {
	canvasSurfaceOnce.Do(func() {
		canvasSurfaces = make(map[canvasSurfaceKey]canvasSurfaceSpec, 4)
		for _, id := range []string{SurfaceFlatWhiteID, SurfaceLiquidGlassID} {
			raw, err := themes.Read(id)
			if err != nil {
				panic(fmt.Errorf("canvas: load deziro-ui theme %q: %w", id, err))
			}
			compiled, err := controls.ReadCompiledTheme(bytes.NewReader(raw))
			if err != nil {
				panic(fmt.Errorf("canvas: parse deziro-ui theme %q: %w", id, err))
			}
			materialName := "blur"
			if id == SurfaceLiquidGlassID {
				materialName = "liquid-glass"
			}
			skin, err := desktop.CompileSkin(compiled, []byte(`{"material":"`+materialName+`"}`), nil)
			if err != nil {
				panic(fmt.Errorf("canvas: compile deziro-ui skin %q: %w", id, err))
			}
			for _, dark := range []bool{false, true} {
				mode := "light"
				if dark {
					mode = "dark"
				}
				kit, err := compiled.Kit(mode)
				if err != nil {
					panic(fmt.Errorf("canvas: resolve deziro-ui theme %q/%s: %w", id, mode, err))
				}
				compact := kit.WithCompactControls()
				tokens := compact.DesktopTokens(theme.Select(mode))

				appearance, err := skin.Appearance(mode)
				if err != nil {
					panic(fmt.Errorf("canvas: resolve deziro-ui appearance %q/%s: %w", id, mode, err))
				}
				backdrop, err := skin.Backdrop(mode, false)
				if err != nil {
					panic(fmt.Errorf("canvas: resolve deziro-ui backdrop %q/%s: %w", id, mode, err))
				}
				backdrop.OverImage = true

				dialogAppearance := appearance.Dialog().Confirmation
				dialogRecipe := compact.DesktopPaint("dialog", dialogAppearance, controls.DesktopState{})
				dialogFill := canvasColorFromBytes(dialogAppearance.Fill, canvasColorFromBytes(dialogRecipe.Fill, style.Hex(tokens.Panel)))
				dialogBorder := canvasColorFromBytes(dialogAppearance.Border, canvasColorFromBytes(dialogRecipe.Border, style.Hex(tokens.Border)))
				opaqueFill := canvasPaletteRole(compact, style.Hex(tokens.Background), "popupFallback", "background")
				opaqueFill.A = 255
				textColor := canvasPaletteRole(compact, style.Hex(tokens.Text), "text")

				dialogRadius := dialogRecipe.Radius
				if dialogRadius <= 0 {
					dialogRadius = appearance.ScrollDialog().Panel.Radius
				}
				if dialogRadius <= 0 {
					dialogRadius = 14
				}
				buttonRadius := float32(tokens.Radius)
				if buttonRadius <= 0 {
					buttonRadius = 8
				}

				winStyle := compact.DesktopWindow(true)
				strength, _ := compact.DesktopBlur()
				hasGlassBackdrop := winStyle.BackdropBlur > 0 && strength > 0

				canvasSurfaces[canvasSurfaceKey{id: id, dark: dark}] = canvasSurfaceSpec{
					kit:              compact,
					mode:             mode,
					dialogStyle:      dialogAppearance,
					dialogFill:       dialogFill,
					dialogBorder:     dialogBorder,
					dialogRadius:     dialogRadius,
					dialogShadows:    canvasBoxShadows(dialogAppearance.Shadows),
					buttonRadius:     buttonRadius,
					opaqueFill:       opaqueFill,
					textColor:        textColor,
					backdrop:         backdrop,
					hasGlassBackdrop: hasGlassBackdrop,
				}
			}
		}
	})
	return canvasSurfaces
}

func canvasPaletteRole(kit controls.Kit, fallback style.Color, roles ...string) style.Color {
	for _, role := range roles {
		if c, ok := kit.PaletteColor(role); ok {
			return style.RGBA(c[0], c[1], c[2], float32(c[3])/255.0)
		}
	}
	return fallback
}

func resolveCanvasSurface(surfaceID string, dark bool) canvasSurfaceSpec {
	return loadCanvasSurfaces()[canvasSurfaceKey{
		id:   NormalizeSurfaceID(surfaceID),
		dark: dark,
	}]
}

func compiledSurfaceKit(surfaceID string, dark bool) controls.Kit {
	return resolveCanvasSurface(surfaceID, dark).kit
}

func compiledSurfaceInputs(surfaceID string, dark bool) *patterns.Inputs {
	spec := resolveCanvasSurface(surfaceID, dark)
	return desktop.FromRecipe(spec.kit, theme.Select(spec.mode), desktop.Options{}, nil).Inputs()
}

func canvasContrastBackground(dark bool) style.Color {
	if dark {
		return style.Hex("#000000")
	}
	return style.Hex("#ffffff")
}

// buildFloatingSurfaceCard returns a reactive floating panel container styled
// with the active deziro-ui v0.8.1 surface theme (FlatWhite / 平白 or
// Liquid Glass / 液态玻璃) using deziro-ui's official desktop.Backdrop frosted
// material and authored shadows so ZoomBox and the inline text box repaint live
// when surface style or light/dark theme changes.
func buildFloatingSurfaceCard(
	ctx *ui.Context,
	surfaceSig *ui.Signal[string],
	resolveDark func() bool,
	padding, gap float32,
) ui.Element {
	currentSpec := func() (canvasSurfaceSpec, bool) {
		dark := resolveDark()
		surfaceID := SurfaceFlatWhiteID
		if surfaceSig != nil {
			surfaceID = surfaceSig.Get()
		}
		return resolveCanvasSurface(surfaceID, dark), dark
	}

	col := ui.Column().Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Padding(padding),
		style.Gap(gap),
		style.Dynamic(func() style.Attr {
			spec, dark := currentSpec()
			fill := spec.dialogFill
			border := spec.dialogBorder
			if ctx != nil {
				prefs := ctx.Preferences()
				if prefs.HighContrast {
					fill = canvasContrastBackground(dark)
					border = spec.textColor
				} else if prefs.ReduceTransparency {
					overlay := spec.kit.DesktopOverlay("dialog", spec.dialogStyle, true)
					fill = canvasColorFromBytes(overlay.Fill, spec.opaqueFill)
				}
			}
			attrs := []style.Attr{
				style.Background(fill),
				style.TextColor(spec.textColor),
				style.Radius(spec.dialogRadius),
				style.BorderWidth(1),
				style.BorderColor(border),
			}
			if len(spec.dialogShadows) > 0 {
				attrs = append(attrs, style.Shadow(spec.dialogShadows))
			}
			return style.Of(attrs...)
		}),
	)
	ui.Effect(func() {
		spec, _ := currentSpec()
		if !col.Valid() {
			return
		}
		if spec.hasGlassBackdrop {
			col.Material(spec.backdrop)
			return
		}
		col.Material(nil)
	})
	return col
}
