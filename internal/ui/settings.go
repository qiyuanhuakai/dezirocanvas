package ui

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/style"
	mygoui "github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/controls"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/patterns"
	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
)

const (
	MinStrokeWidth     float64 = 1.0
	MaxStrokeWidth     float64 = 32.0
	StrokeWidthStep    float64 = 0.5
	DefaultStrokeWidth float64 = 6.0

	MinSmoothing     float64 = 0.0
	MaxSmoothing     float64 = 1.0
	SmoothingStep    float64 = 0.05
	DefaultSmoothing float64 = 0.5
)

// ClampStrokeWidth clamps a stroke width into [MinStrokeWidth, MaxStrokeWidth].
func ClampStrokeWidth(width float64) float64 {
	if math.IsNaN(width) || math.IsInf(width, 0) {
		return DefaultStrokeWidth
	}
	if width < MinStrokeWidth {
		return MinStrokeWidth
	}
	if width > MaxStrokeWidth {
		return MaxStrokeWidth
	}
	return width
}

// ClampSmoothing clamps a smoothing slider value into [MinSmoothing, MaxSmoothing].
func ClampSmoothing(smoothing float64) float64 {
	if math.IsNaN(smoothing) || math.IsInf(smoothing, 0) {
		return DefaultSmoothing
	}
	if smoothing < MinSmoothing {
		return MinSmoothing
	}
	if smoothing > MaxSmoothing {
		return MaxSmoothing
	}
	return smoothing
}

// SmoothingToOneEuro maps the UI smoothing / anti-shake slider value in [0, 1]
// to calibrated One Euro Filter parameters via ink.OneEuroConfigFromSmoothing.
func SmoothingToOneEuro(smoothing float64) ink.OneEuroConfig {
	return ink.OneEuroConfigFromSmoothing(ClampSmoothing(smoothing))
}

// FormatStrokeWidth formats the stroke width readout shown beside the slider.
func FormatStrokeWidth(width float64) string {
	return fmt.Sprintf("%.1f px", ClampStrokeWidth(width))
}

// FormatSmoothingSummary formats the smoothing percentage alongside the live
// One Euro Filter MinCutoff (Hz) and Beta parameters.
func FormatSmoothingSummary(smoothing float64) string {
	s := ClampSmoothing(smoothing)
	cfg := SmoothingToOneEuro(s)
	return fmt.Sprintf("%d%% · %.1fHz / β=%.3f", int(math.Round(s*100)), cfg.MinCutoff, cfg.Beta)
}

// SettingsPopover renders the Pen & Feel configuration popover using 100%
// deziro-ui themed widgets (Dialog surface, Sliders, Switches, and Segmented
// Choices).
type SettingsPopover struct {
	theme *ThemeManager
	state *ToolbarState
	cb    ToolbarCallbacks
}

// NewSettingsPopover creates a SettingsPopover bound to the shared ThemeManager,
// ToolbarState, and callbacks.
func NewSettingsPopover(tm *ThemeManager, state *ToolbarState, cb ToolbarCallbacks) *SettingsPopover {
	if tm == nil {
		tm = NewThemeManager(ThemeSystem, false)
	}
	if state == nil {
		state = NewToolbarState()
	}
	return &SettingsPopover{
		theme: tm,
		state: state,
		cb:    cb,
	}
}

// MountSettingsPopover attaches a Pen & Feel settings popover to anchor.
func MountSettingsPopover(c *mygoui.Context, anchor mygoui.Element, tm *ThemeManager, state *ToolbarState, cb ToolbarCallbacks) {
	NewSettingsPopover(tm, state, cb).Attach(c, anchor)
}

// Attach binds a deziro-ui themed popover to anchor controlled by
// state.SettingsOpen.
func (sp *SettingsPopover) Attach(c *mygoui.Context, anchor mygoui.Element) {
	mygoui.PopoverBase(anchor, sp.state.SettingsOpen, func(panel mygoui.Element) {
		sp.theme.DynamicKit().PaintDialog(c, panel)
		panel.Label("Pen & Feel Settings").Style(
			style.Width(320),
			style.Padding(14),
			style.Gap(10),
		)
		sp.RenderContent(c)
	}, mygoui.Placement{Side: mygoui.SideBottom, Offset: 8, EdgeMargin: 12})
}

// RenderContent renders the Pen & Feel settings controls inside the current
// container. Exposed so both the popover and headless UI tests can mount it.
func (sp *SettingsPopover) RenderContent(c *mygoui.Context) {
	mygoui.Dynamic(func() {
		_ = sp.theme.DarkSignal().Get()
		kit := sp.theme.Kit()
		form := sp.theme.FormPattern()
		inputs := sp.theme.InputsPattern()

		kit.DialogTitle(c, "Pen & Feel")

		// 1. Stroke Width slider (deziro-ui Slider).
		form.Row(c, patterns.FormRowOptions{Stacked: true}).Children(func() {
			mygoui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
				form.Label(c, "Stroke Width")
				mygoui.Text(func() string {
					return FormatStrokeWidth(sp.state.StrokeWidth.Get())
				}).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
			inputs.Slider(sp.state.StrokeWidth, MinStrokeWidth, MaxStrokeWidth, StrokeWidthStep, "Stroke Width Slider").
				Style(style.Width(style.Fill)).
				OnChange(func() {
					w := ClampStrokeWidth(sp.state.StrokeWidth.Peek())
					sp.state.StrokeWidth.Set(w)
					if sp.cb.OnStrokeWidthChange != nil {
						sp.cb.OnStrokeWidthChange(w)
					}
				})
		})

		// 2. Smoothing / Anti-shake slider (deziro-ui Slider -> One Euro Filter).
		form.Row(c, patterns.FormRowOptions{Stacked: true}).Children(func() {
			mygoui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
				form.Label(c, "Smoothing / Anti-Shake")
				mygoui.Text(func() string {
					return FormatSmoothingSummary(sp.state.Smoothing.Get())
				}).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
			})
			inputs.Slider(sp.state.Smoothing, MinSmoothing, MaxSmoothing, SmoothingStep, "Smoothing Slider").
				Style(style.Width(style.Fill)).
				OnChange(func() {
					s := ClampSmoothing(sp.state.Smoothing.Peek())
					sp.state.Smoothing.Set(s)
					if sp.cb.OnSmoothingChange != nil {
						sp.cb.OnSmoothingChange(s, SmoothingToOneEuro(s))
					}
				})
		})

		// 3. Hold-to-Draw keyboard pen-down toggle (deziro-ui Switch).
		form.Toggle(c, sp.state.HoldToDraw, "Hold-to-Draw (Keyboard Pen)").
			OnChange(func() {
				enabled := sp.state.HoldToDraw.Peek()
				if sp.cb.OnHoldToDrawChange != nil {
					sp.cb.OnHoldToDrawChange(enabled)
				}
			})

		// 4. Trigger key selector (Space / Z) using deziro-ui segmented choices.
		form.Row(c, patterns.FormRowOptions{}).Children(func() {
			form.Label(c, "Trigger Key")
			form.Choices(
				c,
				"Trigger Key",
				func() string { return string(normalizeTriggerKey(sp.state.HoldKey.Get())) },
				[]controls.RadioOption{
					{Value: string(ink.HoldKeySpace), Label: "Space"},
					{Value: string(ink.HoldKeyZ), Label: "Z"},
				},
				true,
				func() bool { return !sp.state.HoldToDraw.Get() },
				func(val string) {
					key := normalizeTriggerKey(ink.HoldKey(val))
					sp.state.HoldKey.Set(key)
					if sp.cb.OnHoldKeyChange != nil {
						sp.cb.OnHoldKeyChange(key)
					}
				},
			)
		})

		// 5. Dwell Shape Snapping toggle (deziro-ui Switch).
		form.Toggle(c, sp.state.ShapeSnapping, "Dwell Shape Snapping").
			OnChange(func() {
				enabled := sp.state.ShapeSnapping.Peek()
				if sp.cb.OnShapeSnappingChange != nil {
					sp.cb.OnShapeSnappingChange(enabled)
				}
			})

		// 6. Auto-Dim Toolbar while actively drawing toggle (deziro-ui Switch).
		form.Toggle(c, sp.state.AutoDimWhileDrawing, "Auto-Dim While Writing")

		// 7. Theme Mode selector (System / Light / Dark) using deziro-ui segmented choices.
		form.Row(c, patterns.FormRowOptions{Last: true}).Children(func() {
			form.Label(c, "Theme")
			form.Choices(
				c,
				"Theme",
				func() string { return string(sp.theme.ModeSignal().Get()) },
				[]controls.RadioOption{
					{Value: string(ThemeSystem), Label: "System"},
					{Value: string(ThemeLight), Label: "Light"},
					{Value: string(ThemeDark), Label: "Dark"},
				},
				true,
				nil,
				func(val string) {
					mode := ThemeMode(val)
					sp.theme.SetMode(mode)
					if sp.cb.OnThemeChange != nil {
						sp.cb.OnThemeChange(mode, sp.theme.IsDark())
					}
				},
			)
		})
	})
}
