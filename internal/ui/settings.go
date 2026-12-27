package ui

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	mygoui "github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/controls"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/patterns"
	"github.com/qiyuanhuakai/dezirocanvas/internal/handwrite"
	"github.com/qiyuanhuakai/dezirocanvas/internal/i18n"
	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
)

const (
	MinStrokeWidth     float64 = 1.0
	MaxStrokeWidth     float64 = 32.0
	StrokeWidthStep    float64 = 0.5
	DefaultStrokeWidth float64 = ink.DefaultPenWidth // 3.5

	MinThinning     float64 = ink.MinThinning // 0.0
	MaxThinning     float64 = ink.MaxThinning // 0.8
	ThinningStep    float64 = 0.05
	DefaultThinning float64 = ink.DefaultPenThinning // 0.25

	MinSmoothing     float64 = 0.0
	MaxSmoothing     float64 = 1.0
	SmoothingStep    float64 = 0.05
	DefaultSmoothing float64 = 0.5

	MinPrecisionScale     float64 = 0.40
	MaxPrecisionScale     float64 = ink.MaxPrecisionScale // 1.00
	PrecisionScaleStep    float64 = 0.05
	DefaultPrecisionScale float64 = ink.DefaultPrecisionScale // 0.50

	MinZoomScale     float64 = 1.5
	MaxZoomScale     float64 = 4.0
	ZoomScaleStep    float64 = 0.1
	DefaultZoomScale float64 = 2.5

	MinZoomDwellMs     float64 = 800
	MaxZoomDwellMs     float64 = 3000
	ZoomDwellStepMs    float64 = 100
	DefaultZoomDwellMs float64 = 1500

	MinHandwriteFontSize     float64 = 16.0
	MaxHandwriteFontSize     float64 = 72.0
	HandwriteFontSizeStep    float64 = 2.0
	DefaultHandwriteFontSize float64 = 32.0

	TouchpadTargetZoomBox string = "zoombox"
	TouchpadTargetCanvas  string = "canvas"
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

// ClampThinning clamps pressure thinning into [MinThinning, MaxThinning].
func ClampThinning(thinning float64) float64 {
	if math.IsNaN(thinning) || math.IsInf(thinning, 0) {
		return DefaultThinning
	}
	return ink.ClampThinning(thinning)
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

// ClampPrecisionScale clamps the Hold-to-Draw slowdown ratio into
// [MinPrecisionScale, MaxPrecisionScale] (0.40x–1.00x).
func ClampPrecisionScale(scale float64) float64 {
	if math.IsNaN(scale) || math.IsInf(scale, 0) {
		return DefaultPrecisionScale
	}
	if scale < MinPrecisionScale {
		return MinPrecisionScale
	}
	if scale > MaxPrecisionScale {
		return MaxPrecisionScale
	}
	return math.Round(scale*100) / 100
}

// ClampZoomScale clamps the Zoom Box magnification factor into [MinZoomScale, MaxZoomScale].
func ClampZoomScale(scale float64) float64 {
	if math.IsNaN(scale) || math.IsInf(scale, 0) {
		return DefaultZoomScale
	}
	if scale < MinZoomScale {
		return MinZoomScale
	}
	if scale > MaxZoomScale {
		return MaxZoomScale
	}
	return math.Round(scale*10) / 10
}

// ClampZoomDwellMs clamps the Zoom Box auto-commit dwell delay (ms) into
// [MinZoomDwellMs, MaxZoomDwellMs].
func ClampZoomDwellMs(ms float64) float64 {
	if math.IsNaN(ms) || math.IsInf(ms, 0) {
		return DefaultZoomDwellMs
	}
	if ms < MinZoomDwellMs {
		return MinZoomDwellMs
	}
	if ms > MaxZoomDwellMs {
		return MaxZoomDwellMs
	}
	return math.Round(ms)
}

// ClampHandwriteFontSize clamps the Handwrite Quick-Type font size into
// [MinHandwriteFontSize, MaxHandwriteFontSize] ([16..72] px).
func ClampHandwriteFontSize(size float64) float64 {
	if math.IsNaN(size) || math.IsInf(size, 0) {
		return DefaultHandwriteFontSize
	}
	if size < MinHandwriteFontSize {
		return MinHandwriteFontSize
	}
	if size > MaxHandwriteFontSize {
		return MaxHandwriteFontSize
	}
	return math.Round(size)
}

// NormalizeTouchpadTarget normalizes a touchpad mapping target string to
// either TouchpadTargetZoomBox ("zoombox") or TouchpadTargetCanvas ("canvas").
func NormalizeTouchpadTarget(target string) string {
	switch strings.ToLower(strings.TrimSpace(target)) {
	case TouchpadTargetCanvas:
		return TouchpadTargetCanvas
	default:
		return TouchpadTargetZoomBox
	}
}

// SmoothingToSpring maps the UI smoothing / anti-shake slider value in [0, 1]
// to calibrated Spring-Mass-Damper parameters via ink.SpringConfigFromSmoothing.
func SmoothingToSpring(smoothing float64) ink.SpringConfig {
	return ink.SpringConfigFromSmoothing(ClampSmoothing(smoothing))
}

// SmoothingToOneEuro maps the UI smoothing / anti-shake slider value in [0, 1]
// to legacy One Euro Filter parameters (kept for backwards compatibility).
func SmoothingToOneEuro(smoothing float64) ink.OneEuroConfig {
	return ink.OneEuroConfigFromSmoothing(ClampSmoothing(smoothing))
}

// FormatStrokeWidth formats the stroke width readout shown beside the slider.
func FormatStrokeWidth(width float64) string {
	return fmt.Sprintf("%.1f px", ClampStrokeWidth(width))
}

// FormatThinning formats the pressure thinning percentage readout.
func FormatThinning(thinning float64) string {
	return fmt.Sprintf("%d%%", int(math.Round(ClampThinning(thinning)*100)))
}

// FormatSmoothingSummary formats the Spring-Mass-Damper smoothing percentage
// alongside live stiffness (k) and damping (d) parameters.
func FormatSmoothingSummary(smoothing float64) string {
	return FormatSmoothingSummaryFor(i18n.LocaleEn, smoothing)
}

// FormatSmoothingSummaryFor formats the localized Spring-Mass-Damper summary.
func FormatSmoothingSummaryFor(loc i18n.Locale, smoothing float64) string {
	s := ClampSmoothing(smoothing)
	cfg := SmoothingToSpring(s)
	return i18n.For(loc).FormatSpringSummary(int(math.Round(s*100)), cfg.Stiffness, cfg.Damping)
}

// FormatPrecisionScale formats the Hold-to-Draw slowdown ratio (e.g. "0.50×").
func FormatPrecisionScale(scale float64) string {
	return fmt.Sprintf("%.2f×", ClampPrecisionScale(scale))
}

// FormatZoomScale formats the Zoom Box magnification readout (e.g. "2.5×").
func FormatZoomScale(scale float64) string {
	return fmt.Sprintf("%.1f×", ClampZoomScale(scale))
}

// FormatZoomDwellMs formats the Zoom Box auto-commit dwell delay (e.g. "1.5 s").
func FormatZoomDwellMs(ms float64) string {
	return fmt.Sprintf("%.1f s", ClampZoomDwellMs(ms)/1000.0)
}

// FormatHandwriteFontSize formats the Handwrite Quick-Type font size readout (e.g. "32 px").
func FormatHandwriteFontSize(size float64) string {
	return fmt.Sprintf("%.0f px", ClampHandwriteFontSize(size))
}

// SettingsPopover renders the Pen & Feel configuration popover using 100%
// deziro-ui themed widgets (Dialog surface, Sliders, Switches, and Segmented
// Choices) with live reactive i18n across zh-CN, en, and eo.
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
// state.SettingsOpen. Bounded with vertical scroll so every control stays
// comfortably accessible even on compact 1280x720 screens.
func (sp *SettingsPopover) Attach(c *mygoui.Context, anchor mygoui.Element) {
	mygoui.PopoverBase(anchor, sp.state.SettingsOpen, func(panel mygoui.Element) {
		sp.theme.PaintDialogSurface(c, panel)
		panel.Label(func() string {
			return i18n.For(sp.state.Locale.Get()).SettingsPanelLabel
		}).Style(
			style.Width(364),
			style.MaxHeight(612),
			style.Padding(12),
			style.Gap(6),
		)
		sp.RenderContent(c)
	}, mygoui.Placement{Side: mygoui.SideBottom, Offset: 8, EdgeMargin: 12})
}

// RenderContent renders the Pen & Feel settings controls inside the current
// container. Exposed so both the popover and headless UI tests can mount it.
func (sp *SettingsPopover) RenderContent(c *mygoui.Context) {
	mygoui.Dynamic(func() {
		_ = sp.theme.DarkSignal().Get()
		_ = sp.theme.SurfaceSignal().Get()
		loc := sp.state.Locale.Get()
		str := i18n.For(loc)
		sp.theme.Kit().DialogTitle(c, str.SettingsTitle)
	})

	// Stable scrollable body outside Dynamic preserves scroll offset across live
	// theme and language switches and keeps every control reachable at 1280x720.
	mygoui.Column().
		Style(
			style.Width(style.Fill),
			style.MaxHeight(548),
			style.Overflow(style.Scroll),
			style.Gap(4),
			style.PaddingRight(6),
		).
		Children(func() {
			mygoui.Dynamic(func() {
				_ = sp.theme.DarkSignal().Get()
				_ = sp.theme.SurfaceSignal().Get()
				loc := sp.state.Locale.Get()
				str := i18n.For(loc)
				form := sp.theme.FormPattern()
				inputs := sp.theme.InputsPattern()
				// 1. Stroke Width slider (deziro-ui Slider).
				form.Row(c, patterns.FormRowOptions{Stacked: true}).Children(func() {
					mygoui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
						form.Label(c, str.StrokeWidthLabel)
						mygoui.Text(func() string {
							return FormatStrokeWidth(sp.state.StrokeWidth.Get())
						}).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
					})
					inputs.Slider(sp.state.StrokeWidth, MinStrokeWidth, MaxStrokeWidth, StrokeWidthStep, str.StrokeWidthSliderLabel).
						Style(style.Width(style.Fill)).
						OnChange(func() {
							w := ClampStrokeWidth(sp.state.StrokeWidth.Peek())
							sp.state.StrokeWidth.Set(w)
							if sp.cb.OnStrokeWidthChange != nil {
								sp.cb.OnStrokeWidthChange(w)
							}
						})
				})

				// 2. Pressure / Thinning slider (deziro-ui Slider, [0.0..0.8]).
				form.Row(c, patterns.FormRowOptions{Stacked: true}).Children(func() {
					mygoui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
						form.Label(c, str.ThinningLabel)
						mygoui.Text(func() string {
							return FormatThinning(sp.state.Thinning.Get())
						}).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
					})
					inputs.Slider(sp.state.Thinning, MinThinning, MaxThinning, ThinningStep, str.ThinningSliderLabel).
						Style(style.Width(style.Fill)).
						OnChange(func() {
							t := ClampThinning(sp.state.Thinning.Peek())
							sp.state.Thinning.Set(t)
							if sp.cb.OnThinningChange != nil {
								sp.cb.OnThinningChange(t)
							}
						})
				})

				// 3. Centerline stabilization and optional spring response.
				form.Row(c, patterns.FormRowOptions{Stacked: true}).Children(func() {
					mygoui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
						form.Label(c, str.SmoothingLabel)
						mygoui.Text(func() string {
							if sp.state.SpringEnabled.Get() && sp.state.Smoothing.Get() > 0 {
								return FormatSmoothingSummaryFor(loc, sp.state.Smoothing.Get())
							}
							return fmt.Sprintf("%.0f%%", sp.state.Smoothing.Get()*100)
						}).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
					})
					inputs.Slider(sp.state.Smoothing, MinSmoothing, MaxSmoothing, SmoothingStep, str.SmoothingSliderLabel).
						Style(style.Width(style.Fill)).
						OnChange(func() {
							s := ClampSmoothing(sp.state.Smoothing.Peek())
							sp.state.Smoothing.Set(s)
							if sp.cb.OnSmoothingChange != nil {
								sp.cb.OnSmoothingChange(s, SmoothingToOneEuro(s))
							}
						})
				})

				form.Toggle(c, sp.state.SpringEnabled, str.SpringLabel).
					OnChange(func() {
						if sp.cb.OnSpringChange != nil {
							sp.cb.OnSpringChange(sp.state.SpringEnabled.Peek())
						}
					})

				// 4. Sniper Precision Slowdown toggle (Hold-to-Draw software low-DPI).
				form.Toggle(c, sp.state.SniperSlowdown, str.SniperSlowdownLabel).
					OnChange(func() {
						enabled := sp.state.SniperSlowdown.Peek()
						if sp.cb.OnSniperSlowdownChange != nil {
							sp.cb.OnSniperSlowdownChange(enabled)
						}
					})

				// 5. Slowdown Ratio slider (0.40x–1.00x, default 0.50x).
				form.Row(c, patterns.FormRowOptions{Stacked: true}).Children(func() {
					mygoui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
						form.Label(c, str.PrecisionScaleLabel)
						mygoui.Text(func() string {
							return FormatPrecisionScale(sp.state.PrecisionScale.Get())
						}).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
					})
					inputs.Slider(sp.state.PrecisionScale, MinPrecisionScale, MaxPrecisionScale, PrecisionScaleStep, str.PrecisionScaleSliderLbl).
						Style(style.Width(style.Fill)).
						Disabled(func() bool { return !sp.state.SniperSlowdown.Get() }).
						OnChange(func() {
							sc := ClampPrecisionScale(sp.state.PrecisionScale.Peek())
							sp.state.PrecisionScale.Set(sc)
							if sp.cb.OnPrecisionScaleChange != nil {
								sp.cb.OnPrecisionScaleChange(sc)
							}
						})
				})

				// A mouse count is a device unit, independent of the monitor DPI.
				if sp.state.RawMouseAvailable.Get() {
					apply := func() {
						if sp.cb.OnRawMouseChange != nil {
							sp.cb.OnRawMouseChange(sp.state.RawMouseEnabled.Peek(), ink.ClampMouseGain(sp.state.MouseGain.Peek()))
						}
					}
					form.Toggle(c, sp.state.RawMouseEnabled, str.RawMouseLabel).
						Tooltip(str.RawMouseHint).OnChange(apply)
					form.Row(c, patterns.FormRowOptions{Stacked: true}).Children(func() {
						mygoui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
							form.Label(c, str.MouseGainLabel)
							mygoui.Text(func() string { return fmt.Sprintf("%.2f DIP", sp.state.MouseGain.Get()) }).
								Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
						})
						inputs.Slider(sp.state.MouseGain, ink.MinMouseGain, ink.MaxMouseGain, 0.05, str.MouseGainSliderLabel).
							Style(style.Width(style.Fill)).
							Disabled(func() bool { return !sp.state.RawMouseEnabled.Get() }).OnChange(apply)
					})
				}

				// 6. Post-Stroke Beautification toggle (Douglas-Peucker + Catmull-Rom).
				form.Toggle(c, sp.state.BeautifyEnabled, str.BeautifyEnabledLabel).
					OnChange(func() {
						enabled := sp.state.BeautifyEnabled.Peek()
						if sp.cb.OnBeautifyChange != nil {
							sp.cb.OnBeautifyChange(enabled)
						}
					})

				// 7. 1-Frame Stroke Prediction toggle (transient Active Layer tip).
				form.Toggle(c, sp.state.PredictionEnabled, str.PredictionEnabledLabel).
					OnChange(func() {
						enabled := sp.state.PredictionEnabled.Peek()
						if sp.cb.OnPredictionChange != nil {
							sp.cb.OnPredictionChange(enabled)
						}
					})

				form.Toggle(c, sp.state.ContinuousMode, str.ContinuousLabel).
					Tooltip(str.ContinuousTooltip).
					OnChange(func() {
						if sp.cb.OnContinuousChange != nil {
							sp.cb.OnContinuousChange(sp.state.ContinuousMode.Peek())
						}
					})

				// 7.5. Continuous Chinese Cursive Ligature Mode ("连写模式 · 自动行书游丝").
				form.Toggle(c, sp.state.LigatureMode, str.LigatureModeLabel).
					Tooltip(str.LigatureModeTooltip).
					Disabled(sp.state.ContinuousMode.Get).
					OnChange(func() {
						enabled := sp.state.LigatureMode.Peek()
						if sp.cb.OnLigatureModeChange != nil {
							sp.cb.OnLigatureModeChange(enabled)
						}
					})

				// 8. Zoom Box Magnification slider ([1.5..4.0]).
				form.Row(c, patterns.FormRowOptions{Stacked: true}).Children(func() {
					mygoui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
						form.Label(c, str.ZoomScaleLabel)
						mygoui.Text(func() string {
							return FormatZoomScale(sp.state.ZoomScale.Get())
						}).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
					})
					inputs.Slider(sp.state.ZoomScale, MinZoomScale, MaxZoomScale, ZoomScaleStep, str.ZoomScaleSliderLabel).
						Style(style.Width(style.Fill)).
						OnChange(func() {
							scale := ClampZoomScale(sp.state.ZoomScale.Peek())
							sp.state.ZoomScale.Set(scale)
							if sp.cb.OnZoomScaleChange != nil {
								sp.cb.OnZoomScaleChange(scale)
							}
						})
				})

				// 9. Zoom Box Dwell Delay slider ([800..3000] ms).
				form.Row(c, patterns.FormRowOptions{Stacked: true}).Children(func() {
					mygoui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
						form.Label(c, str.ZoomDwellLabel)
						mygoui.Text(func() string {
							return FormatZoomDwellMs(sp.state.ZoomDwellMs.Get())
						}).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
					})
					inputs.Slider(sp.state.ZoomDwellMs, MinZoomDwellMs, MaxZoomDwellMs, ZoomDwellStepMs, str.ZoomDwellSliderLabel).
						Style(style.Width(style.Fill)).
						OnChange(func() {
							ms := ClampZoomDwellMs(sp.state.ZoomDwellMs.Peek())
							sp.state.ZoomDwellMs.Set(ms)
							if sp.cb.OnZoomDwellChange != nil {
								sp.cb.OnZoomDwellChange(time.Duration(math.Round(ms)) * time.Millisecond)
							}
						})
				})

				// 10. Hold-to-Draw keyboard pen-down toggle (deziro-ui Switch).
				form.Toggle(c, sp.state.HoldToDraw, str.HoldToDrawLabel).
					OnChange(func() {
						enabled := sp.state.HoldToDraw.Peek()
						if sp.cb.OnHoldToDrawChange != nil {
							sp.cb.OnHoldToDrawChange(enabled)
						}
					})

				// 11. Trigger key selector (Space / Z) using deziro-ui segmented choices.
				form.Row(c, patterns.FormRowOptions{}).Children(func() {
					form.Label(c, str.TriggerKeyLabel)
					form.Choices(
						c,
						str.TriggerKeyLabel,
						func() string { return string(normalizeTriggerKey(sp.state.HoldKey.Get())) },
						[]controls.RadioOption{
							{Value: string(ink.HoldKeySpace), Label: str.KeySpaceLabel},
							{Value: string(ink.HoldKeyZ), Label: str.KeyZLabel},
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

				// 12. Dwell Shape Snapping toggle (deziro-ui Switch).
				form.Toggle(c, sp.state.ShapeSnapping, str.ShapeSnappingLabel).
					Disabled(func() bool { return sp.state.ContinuousMode.Get() || sp.state.LigatureMode.Get() }).
					OnChange(func() {
						enabled := sp.state.ShapeSnapping.Peek()
						if sp.cb.OnShapeSnappingChange != nil {
							sp.cb.OnShapeSnappingChange(enabled)
						}
					})

				// 13. Auto-Dim Toolbar while actively drawing toggle (deziro-ui Switch).
				form.Toggle(c, sp.state.AutoDimWhileDrawing, str.AutoDimLabel)

				// 14. Handwrite Text font size slider ([16..72] px, default 32 px).
				form.Row(c, patterns.FormRowOptions{Stacked: true}).Children(func() {
					mygoui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
						form.Label(c, str.HandwriteFontSizeLabel)
						mygoui.Text(func() string {
							return FormatHandwriteFontSize(sp.state.HandwriteFontSize.Get())
						}).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
					})
					inputs.Slider(sp.state.HandwriteFontSize, MinHandwriteFontSize, MaxHandwriteFontSize, HandwriteFontSizeStep, str.HandwriteFontSizeSliderLabel).
						Style(style.Width(style.Fill)).
						OnChange(func() {
							sz := ClampHandwriteFontSize(sp.state.HandwriteFontSize.Peek())
							sp.state.HandwriteFontSize.Set(sz)
							if sp.cb.OnHandwriteFontSizeChange != nil {
								sp.cb.OnHandwriteFontSizeChange(sz)
							}
						})
				})

				// 14.5. Text font style selector (Handwriting / Print) using deziro-ui segmented choices.
				form.Row(c, patterns.FormRowOptions{}).Children(func() {
					form.Label(c, str.TextFontStyleLabel)
					form.Choices(
						c,
						str.TextFontStyleLabel,
						func() string { return string(handwrite.NormalizeStyle(sp.state.TextStyle.Get())) },
						[]controls.RadioOption{
							{Value: string(handwrite.StyleHandwriting), Label: str.TextStyleHandwritingLabel},
							{Value: string(handwrite.StylePrint), Label: str.TextStylePrintLabel},
						},
						true,
						nil,
						func(val string) {
							norm := string(handwrite.NormalizeStyle(val))
							sp.state.SetTextStyle(norm)
							if sp.cb.OnTextStyleChange != nil {
								sp.cb.OnTextStyleChange(norm)
							}
						},
					)
				})

				// 15. Precision Touchpad Absolute Tablet Mode toggle + live hardware badge.
				form.Toggle(c, sp.state.TouchpadEnabled, str.TouchpadEnabledLabel).
					Disabled(func() bool { return !sp.state.TouchpadAvailable.Get() }).
					OnChange(func() {
						enabled := sp.state.TouchpadEnabled.Peek()
						if sp.cb.OnTouchpadEnabledChange != nil {
							sp.cb.OnTouchpadEnabledChange(enabled)
						}
					})
				mygoui.Row().
					Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Start), style.PaddingBottom(4)).
					Children(func() {
						mygoui.Dynamic(func() {
							_ = sp.theme.DarkSignal().Get()
							_ = sp.theme.SurfaceSignal().Get()
							if sp.state.TouchpadAvailable.Get() {
								form.StatusActions(str.TouchpadActiveBadge, true, nil)
							} else {
								form.StatusActions(str.TouchpadUnavailableBadge, false, nil)
							}
						})
					})

				// 16. Touchpad Mapping Target selector (Zoom Box / Full Canvas).
				form.Row(c, patterns.FormRowOptions{}).Children(func() {
					form.Label(c, str.TouchpadTargetLabel)
					form.Choices(
						c,
						str.TouchpadTargetLabel,
						func() string { return NormalizeTouchpadTarget(sp.state.TouchpadTarget.Get()) },
						[]controls.RadioOption{
							{Value: TouchpadTargetZoomBox, Label: str.TouchpadTargetZoomBoxLabel},
							{Value: TouchpadTargetCanvas, Label: str.TouchpadTargetCanvasLabel},
						},
						true,
						func() bool { return !sp.state.TouchpadAvailable.Get() || !sp.state.TouchpadEnabled.Get() },
						func(val string) {
							target := NormalizeTouchpadTarget(val)
							sp.state.TouchpadTarget.Set(target)
							if sp.cb.OnTouchpadTargetChange != nil {
								sp.cb.OnTouchpadTargetChange(target)
							}
						},
					)
				})

				// 17. Touchpad Lock Cursor on Touch toggle (deziro-ui Switch).
				form.Toggle(c, sp.state.TouchpadSuppressMouse, str.TouchpadSuppressLabel).
					Disabled(func() bool { return !sp.state.TouchpadAvailable.Get() || !sp.state.TouchpadEnabled.Get() }).
					OnChange(func() {
						suppress := sp.state.TouchpadSuppressMouse.Peek()
						if sp.cb.OnTouchpadSuppressMouseChange != nil {
							sp.cb.OnTouchpadSuppressMouseChange(suppress)
						}
					})

				// 17.5. Whiteboard / Transparent backdrop toggle (deziro-ui Switch).
				form.Toggle(c, sp.state.WhiteboardMode, str.WhiteboardModeLabel).
					Tooltip(str.WhiteboardToggleTooltip).
					OnChange(func() {
						enabled := sp.state.WhiteboardMode.Peek()
						if sp.cb.OnWhiteboardModeChange != nil {
							sp.cb.OnWhiteboardModeChange(enabled)
						}
					})

				// 18. MIT Surface Style selector (平白 FlatWhite / 液态玻璃 Liquid Glass).
				form.Row(c, patterns.FormRowOptions{}).Children(func() {
					form.Label(c, str.SurfaceThemeLabel)
					form.Choices(
						c,
						str.SurfaceThemeLabel,
						func() string { return string(sp.theme.SurfaceSignal().Get()) },
						[]controls.RadioOption{
							{Value: string(SurfaceFlatWhite), Label: str.SurfaceFlatWhiteLabel},
							{Value: string(SurfaceLiquidGlass), Label: str.SurfaceLiquidGlassLabel},
						},
						true,
						nil,
						func(val string) {
							surface := NormalizeSurfaceTheme(val)
							sp.state.SetSurface(surface)
							sp.theme.SetSurface(surface)
							if sp.cb.OnSurfaceChange != nil {
								sp.cb.OnSurfaceChange(surface)
							}
						},
					)
				})

				// 19. Theme Mode selector (System / Light / Dark) using deziro-ui segmented choices.
				form.Row(c, patterns.FormRowOptions{}).Children(func() {
					form.Label(c, str.ThemeSectionLabel)
					form.Choices(
						c,
						str.ThemeSectionLabel,
						func() string { return string(sp.theme.ModeSignal().Get()) },
						[]controls.RadioOption{
							{Value: string(ThemeSystem), Label: str.ThemeSystemLabel},
							{Value: string(ThemeLight), Label: str.ThemeLightLabel},
							{Value: string(ThemeDark), Label: str.ThemeDarkLabel},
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

				// 15. Language selector (简体中文 / English / Esperanto) using deziro-ui segmented choices.
				langOpts := make([]controls.RadioOption, 0, len(i18n.SupportedLocales()))
				for _, l := range i18n.SupportedLocales() {
					langOpts = append(langOpts, controls.RadioOption{
						Value: string(l),
						Label: i18n.LocaleDisplayName(l),
					})
				}
				form.Row(c, patterns.FormRowOptions{Last: sp.cb.RenderUpdates == nil}).Children(func() {
					form.Label(c, str.LanguageLabel)
					form.Choices(
						c,
						str.LanguageLabel,
						func() string { return string(sp.state.Locale.Get()) },
						langOpts,
						true,
						nil,
						func(val string) {
							next := i18n.ParseLocale(val)
							sp.state.SetLocale(next)
							if sp.cb.OnLocaleChange != nil {
								sp.cb.OnLocaleChange(next)
							}
						},
					)
				})
				if sp.cb.RenderUpdates != nil {
					sp.cb.RenderUpdates(c, sp.theme, loc)
				}
			})
		})
}
