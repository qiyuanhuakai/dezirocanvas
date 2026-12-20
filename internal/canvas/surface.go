package canvas

import (
	"bytes"
	"fmt"
	"strings"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/controls"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/desktop"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/patterns"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/theme"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/themes"
)

const (
	// SurfaceFlatWhiteID is deziro-ui v0.8.0's MIT FlatWhite (平白) recipe ID.
	SurfaceFlatWhiteID = "macos"
	// SurfaceLiquidGlassID is deziro-ui v0.8.0's MIT Liquid Glass (液态玻璃) recipe ID.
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
	kit          controls.Kit
	mode         string
	dialogFill   style.Color
	dialogBorder style.Color
	dialogRadius float32
	buttonRadius float32
	opaqueFill   style.Color
	textColor    style.Color
	backdropBlur float32
	blurStrength float32
	saturation   float32
}

var (
	canvasSurfaceOnce sync.Once
	canvasSurfaces    map[canvasSurfaceKey]canvasSurfaceSpec
)

func loadCanvasSurfaces() map[canvasSurfaceKey]canvasSurfaceSpec {
	canvasSurfaceOnce.Do(func() {
		canvasSurfaces = make(map[canvasSurfaceKey]canvasSurfaceSpec, 4)
		for _, id := range []string{SurfaceFlatWhiteID, SurfaceLiquidGlassID} {
			raw, err := themes.Read(id)
			if err != nil {
				panic(fmt.Errorf("canvas: load deziro-ui MIT theme %q: %w", id, err))
			}
			compiled, err := controls.ReadCompiledTheme(bytes.NewReader(raw))
			if err != nil {
				panic(fmt.Errorf("canvas: parse deziro-ui MIT theme %q: %w", id, err))
			}
			for _, dark := range []bool{false, true} {
				mode := "light"
				if dark {
					mode = "dark"
				}
				kit, err := compiled.Kit(mode)
				if err != nil {
					panic(fmt.Errorf("canvas: resolve deziro-ui MIT theme %q/%s: %w", id, mode, err))
				}
				compact := kit.WithCompactControls()
				tokens := compact.DesktopTokens(theme.Select(mode))

				dialogFill := canvasPaletteRole(compact, style.Hex(tokens.Panel), "dialogFill", "dialog", "popup", "surface")
				dialogBorder := canvasPaletteRole(compact, style.Hex(tokens.Border), "dialogBorder", "menuBorder", "border")
				opaqueFill := canvasPaletteRole(compact, style.Hex(tokens.Background), "popupFallback", "background")
				opaqueFill.A = 255
				textColor := canvasPaletteRole(compact, style.Hex(tokens.Text), "text")

				dialogRadius := float32(14)
				buttonRadius := float32(tokens.Radius)
				if buttonRadius <= 0 {
					buttonRadius = 8
				}
				if id == SurfaceLiquidGlassID {
					dialogRadius = 16
				}

				winStyle := compact.DesktopWindow(true)
				strength, sat := compact.DesktopBlur()

				canvasSurfaces[canvasSurfaceKey{id: id, dark: dark}] = canvasSurfaceSpec{
					kit:          compact,
					mode:         mode,
					dialogFill:   dialogFill,
					dialogBorder: dialogBorder,
					dialogRadius: dialogRadius,
					buttonRadius: buttonRadius,
					opaqueFill:   opaqueFill,
					textColor:    textColor,
					backdropBlur: winStyle.BackdropBlur,
					blurStrength: strength,
					saturation:   sat,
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

var canvasFrostedShader = shader.MustCompile(`package main
var Strength float
var Saturation float

func Fragment(dst vec4, pos vec2) vec4 {
	pixel := backdropSample(pos)
	gray := dot(pixel.rgb, vec3(0.213, 0.715, 0.072))
	rgb := clamp(mix(vec3(gray), pixel.rgb, Saturation), vec3(0.0), vec3(pixel.a))
	return vec4(rgb, pixel.a) * Strength
}
`)

type canvasFrostedMaterial struct {
	blur             float32
	strength         float32
	saturation       float32
	tint             style.Color
	opaqueFallback   style.Color
	contrastFallback style.Color
}

func (m canvasFrostedMaterial) PaintMaterial(p *ui.Painter, bounds ui.Rect, radii [4]float32) {
	prefs := p.Preferences()
	if prefs.HighContrast && m.contrastFallback.A == 255 {
		p.Fill(bounds, m.contrastFallback, radii[0])
		return
	}
	if prefs.ReduceTransparency && m.opaqueFallback.A == 255 {
		p.Fill(bounds, m.opaqueFallback, radii[0])
		return
	}
	canvasFrostedShader.Draw(p, bounds, shader.Options{
		Radius:       radii[0],
		BackdropBlur: m.blur,
		Uniforms: map[string]any{
			"Strength":   m.strength,
			"Saturation": m.saturation,
		},
	})
	p.Fill(bounds, m.tint, radii[0])
}

func canvasContrastBackground(dark bool) style.Color {
	if dark {
		return style.Hex("#000000")
	}
	return style.Hex("#ffffff")
}

// buildFloatingSurfaceCard returns a reactive floating panel container styled
// with the active deziro-ui v0.8.0 MIT surface theme (FlatWhite / 平白 or
// Liquid Glass / 液态玻璃) so ZoomBox and the inline text box repaint live when
// surface style or light/dark theme changes.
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
					fill = spec.opaqueFill
				}
			}
			return style.Of(
				style.Background(fill),
				style.TextColor(spec.textColor),
				style.Radius(spec.dialogRadius),
				style.BorderWidth(1),
				style.BorderColor(border),
			)
		}),
	)
	col.MaterialFunc(func() ui.Material {
		spec, dark := currentSpec()
		if spec.backdropBlur > 0 && spec.blurStrength > 0 && spec.dialogFill.A < 255 {
			return canvasFrostedMaterial{
				blur:             spec.backdropBlur,
				strength:         spec.blurStrength,
				saturation:       spec.saturation,
				tint:             spec.dialogFill,
				opaqueFallback:   spec.opaqueFill,
				contrastFallback: canvasContrastBackground(dark),
			}
		}
		return nil
	})
	return col
}
