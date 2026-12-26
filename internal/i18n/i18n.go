package i18n

import (
	"fmt"
	"strings"
)

// Locale identifies a supported UI language for DeziroCanvas.
type Locale string

const (
	LocaleZhCN Locale = "zh-CN"
	LocaleEn   Locale = "en"
	LocaleEo   Locale = "eo"

	// DefaultLocale is Simplified Chinese as requested for the default UI.
	DefaultLocale Locale = LocaleZhCN
)

// String returns the canonical BCP-47 locale tag.
func (l Locale) String() string {
	return string(l)
}

// DisplayName returns the native display name for the locale.
func (l Locale) DisplayName() string {
	return LocaleDisplayName(l)
}

// SupportedLocales returns all supported locales in UI display order.
func SupportedLocales() []Locale {
	return []Locale{LocaleZhCN, LocaleEn, LocaleEo}
}

// ParseLocale normalizes user or system locale strings into a supported Locale,
// falling back to DefaultLocale (LocaleZhCN) when unrecognized.
func ParseLocale(raw string) Locale {
	norm := strings.ToLower(strings.TrimSpace(raw))
	norm = strings.ReplaceAll(norm, "_", "-")
	switch {
	case norm == "", norm == "zh", norm == "zh-cn", norm == "zh-hans", norm == "zh-sg",
		norm == "cn", norm == "chinese", norm == "简体中文", norm == "中文",
		strings.HasPrefix(norm, "zh-"):
		return LocaleZhCN
	case norm == "en", norm == "en-us", norm == "en-gb", norm == "english",
		strings.HasPrefix(norm, "en-"):
		return LocaleEn
	case norm == "eo", norm == "esperanto", norm == "世界语",
		strings.HasPrefix(norm, "eo-"):
		return LocaleEo
	default:
		return DefaultLocale
	}
}

// LocaleDisplayName returns the native self-name of a locale for language switchers.
func LocaleDisplayName(loc Locale) string {
	switch loc {
	case LocaleEn:
		return "English"
	case LocaleEo:
		return "Esperanto"
	default:
		return "简体中文"
	}
}

// Strings holds all compile-time-checked localized UI copy for a single Locale.
type Strings struct {
	Locale Locale

	// Window & top-level
	AppTitle string

	// Toolbar structure & drag grip
	ToolbarLabel       string
	DragToolbarLabel   string
	DragToolbarTooltip string
	DrawingModesGroup  string
	QuickColorGroup    string
	CanvasActionsGroup string

	// Tool modes (labels & tooltips)
	ModePassThroughLabel     string
	ModePassThroughTooltip   string
	ModePenLabel             string
	ModePenTooltip           string
	ModeHighlighterLabel     string
	ModeHighlighterTooltip   string
	ModeLaserLabel           string
	ModeLaserTooltip         string
	ModeEraserLabel          string
	ModeEraserTooltip        string
	ModeHandwriteTextLabel   string
	ModeHandwriteTextTooltip string

	// Status badge fragments
	StatusInking        string
	StatusHoldFmt       string // fmt: modeLabel, keyLabel
	StatusDrawFmt       string // fmt: modeLabel
	StatusHandwriteText string

	// Inline handwritten text quick-type overlay
	HandwriteInputLabel       string
	HandwriteInputPlaceholder string
	HandwriteInputHint        string

	// Toolbar actions
	ZoomBoxLabel            string
	ZoomBoxTooltipFmt       string // fmt: scale float64
	WhiteboardModeLabel     string
	WhiteboardToggleTooltip string
	SettingsLabel           string
	SettingsTooltip         string
	ThemeLabel              string
	ThemeTooltipFmt         string // fmt: themeModeLabel
	UndoLabel               string
	UndoTooltip             string
	RedoLabel               string
	RedoTooltip             string
	ClearLabel              string
	ClearTooltip            string
	MinimizeLabel           string
	MinimizeTooltip         string
	QuitLabel               string
	QuitTooltip             string

	// Color palette & RGB custom color picker
	MoreColorsLabel       string
	MoreColorsTooltip     string
	ExpandedPaletteLabel  string
	PaletteTitle          string
	ExpandedColorsGroup   string
	CustomRGBTitle        string
	RGBPreviewLabel       string
	ChannelRedLabel       string
	ChannelGreenLabel     string
	ChannelBlueLabel      string
	ChannelRedSlider      string
	ChannelGreenSlider    string
	ChannelBlueSlider     string
	ColorPresetNames      map[string]string
	ColorPresetUnknownLbl string

	// Settings popover
	SettingsTitle                string
	SettingsPanelLabel           string
	StrokeWidthLabel             string
	StrokeWidthSliderLabel       string
	ThinningLabel                string
	ThinningSliderLabel          string
	SmoothingLabel               string
	SmoothingSliderLabel         string
	SmoothingSpringFmt           string // fmt: percent int, stiffness float64, damping float64
	SniperSlowdownLabel          string
	PrecisionScaleLabel          string
	PrecisionScaleSliderLbl      string
	BeautifyEnabledLabel         string
	PredictionEnabledLabel       string
	RawMouseLabel                string
	RawMouseHint                 string
	MouseGainLabel               string
	MouseGainSliderLabel         string
	SpringLabel                  string
	ContinuousLabel              string
	ContinuousTooltip            string
	WritingAutomatic             string
	WritingManual                string
	WritingRestore               string
	WritingDemo                  string
	WritingHint                  string
	WritingAutoHint              string
	WritingManualHint            string
	WritingRestoreHint           string
	WritingDemoTitle             string
	WritingDemoMove              string
	WritingDemoLift              string
	WritingDemoFix               string
	WritingDemoDrag              string
	LigatureModeLabel            string
	LigatureModeTooltip          string
	ZoomScaleLabel               string
	ZoomScaleSliderLabel         string
	ZoomDwellLabel               string
	ZoomDwellSliderLabel         string
	HoldToDrawLabel              string
	TriggerKeyLabel              string
	KeySpaceLabel                string
	KeyZLabel                    string
	ShapeSnappingLabel           string
	AutoDimLabel                 string
	HandwriteFontSizeLabel       string
	HandwriteFontSizeSliderLabel string
	TextFontStyleLabel           string
	TextStyleHandwritingLabel    string
	TextStylePrintLabel          string
	TouchpadEnabledLabel         string
	TouchpadUnavailableBadge     string
	TouchpadActiveBadge          string
	TouchpadTargetLabel          string
	TouchpadTargetZoomBoxLabel   string
	TouchpadTargetCanvasLabel    string
	TouchpadSuppressLabel        string
	SurfaceThemeLabel            string
	SurfaceFlatWhiteLabel        string
	SurfaceLiquidGlassLabel      string
	ThemeSectionLabel            string
	ThemeSystemLabel             string
	ThemeLightLabel              string
	ThemeDarkLabel               string
	LanguageLabel                string

	// ZoomBox overlay
	ZoomBoxHeaderFmt         string // fmt: scale float64
	ZoomBoxScaleDecTooltip   string
	ZoomBoxScaleIncTooltip   string
	ZoomBoxDwellBadgeFmt     string // fmt: dwellSec float64
	ZoomBoxDwellHintFmt      string // fmt: dwellSec float64
	ZoomCommitMode           string
	ZoomTimed                string
	ZoomStrip                string
	ZoomManual               string
	ZoomStripHint            string
	ZoomStripReady           string
	ZoomBoxCommitLabel       string
	ZoomBoxClearLabel        string
	ZoomBoxCloseLabel        string
	ZoomBoxStatusIdleFmt     string // fmt: x, y, dwellSec
	ZoomBoxStatusPendingOne  string // fmt: x, y, dwellSec
	ZoomBoxStatusPendingMany string // fmt: count, x, y, dwellSec
}

// For returns the full localized Strings catalog for loc (defaulting to zh-CN).
func For(loc Locale) Strings {
	switch loc {
	case LocaleEn:
		return catalogEn
	case LocaleEo:
		return catalogEo
	default:
		return catalogZhCN
	}
}

// Catalog is an alias for For for readability at call sites.
func Catalog(loc Locale) Strings {
	return For(loc)
}

// ZoomBoxTitle formats the ZoomBox header title with the active magnification scale.
func (s Strings) ZoomBoxTitle(scale float64) string {
	return fmt.Sprintf(s.ZoomBoxHeaderFmt, scale)
}

// ZoomBoxScaleBadge formats the concise magnification readout (e.g. "2.5×").
func (s Strings) ZoomBoxScaleBadge(scale float64) string {
	return fmt.Sprintf("%.1f×", scale)
}

// ZoomBoxDwellBadge formats the concise dwell delay badge (e.g. "停顿 1.5s").
func (s Strings) ZoomBoxDwellBadge(dwellSec float64) string {
	return fmt.Sprintf(s.ZoomBoxDwellBadgeFmt, dwellSec)
}

// ZoomBoxDwellHint formats the ZoomBox auto-commit dwell hint.
func (s Strings) ZoomBoxDwellHint(dwellSec float64) string {
	return fmt.Sprintf(s.ZoomBoxDwellHintFmt, dwellSec)
}

// ZoomBoxStatusIdle formats the ZoomBox status line when no strokes are pending.
func (s Strings) ZoomBoxStatusIdle(x, y int, dwellSec float64) string {
	return fmt.Sprintf(s.ZoomBoxStatusIdleFmt, x, y, dwellSec)
}

// ZoomBoxStatusPending formats the ZoomBox status line when strokes are waiting to commit.
func (s Strings) ZoomBoxStatusPending(count, x, y int, dwellSec float64) string {
	if count == 1 && s.ZoomBoxStatusPendingOne != "" {
		return fmt.Sprintf(s.ZoomBoxStatusPendingOne, x, y, dwellSec)
	}
	return fmt.Sprintf(s.ZoomBoxStatusPendingMany, count, x, y, dwellSec)
}

// ZoomBoxTooltip formats the toolbar Zoom Box button tooltip for the active scale.
func (s Strings) ZoomBoxTooltip(scale float64) string {
	return fmt.Sprintf(s.ZoomBoxTooltipFmt, scale)
}

// ThemeTooltip formats the toolbar Theme button tooltip for the active theme mode.
func (s Strings) ThemeTooltip(themeLabel string) string {
	return fmt.Sprintf(s.ThemeTooltipFmt, themeLabel)
}

// FormatStatusInking formats the active status badge while drawing ink.
func (s Strings) FormatStatusInking(modeLabel string) string {
	return modeLabel + " · " + s.StatusInking
}

// FormatStatusHold formats the active status badge when Hold-to-Draw is enabled.
func (s Strings) FormatStatusHold(modeLabel, keyLabel string) string {
	return fmt.Sprintf(s.StatusHoldFmt, modeLabel, keyLabel)
}

// FormatStatusDraw formats the active status badge when direct mouse drawing is active.
func (s Strings) FormatStatusDraw(modeLabel string) string {
	return fmt.Sprintf(s.StatusDrawFmt, modeLabel)
}

// FormatSpringSummary formats the localized Spring-Mass-Damper smoothing readout.
func (s Strings) FormatSpringSummary(percent int, stiffness, damping float64) string {
	return fmt.Sprintf(s.SmoothingSpringFmt, percent, stiffness, damping)
}

// ColorPresetName returns the localized name for a preset ID, falling back to fallback.
func (s Strings) ColorPresetName(id, fallback string) string {
	if s.ColorPresetNames != nil {
		if name, ok := s.ColorPresetNames[id]; ok && name != "" {
			return name
		}
	}
	if fallback != "" {
		return fallback
	}
	return s.ColorPresetUnknownLbl
}

var catalogZhCN = Strings{
	Locale: LocaleZhCN,

	AppTitle: "DeziroCanvas",

	ToolbarLabel:       "DeziroCanvas 工具栏",
	DragToolbarLabel:   "拖动工具栏",
	DragToolbarTooltip: "拖动以吸附到屏幕边缘",
	DrawingModesGroup:  "绘图模式",
	QuickColorGroup:    "快捷色板",
	CanvasActionsGroup: "画布操作",

	ModePassThroughLabel:     "穿透",
	ModePassThroughTooltip:   "鼠标穿透模式 (Alt+D)",
	ModePenLabel:             "画笔",
	ModePenTooltip:           "画笔 · 写完按 R 轻整横竖，再按还原",
	ModeHighlighterLabel:     "荧光笔",
	ModeHighlighterTooltip:   "半透明荧光笔",
	ModeLaserLabel:           "激光笔",
	ModeLaserTooltip:         "演示激光笔（1.5秒自动消散）",
	ModeEraserLabel:          "橡皮擦",
	ModeEraserTooltip:        "整笔橡皮擦",
	ModeHandwriteTextLabel:   "手写速打",
	ModeHandwriteTextTooltip: "手写体速打 (T)",

	StatusInking:        "书写中",
	StatusHoldFmt:       "%s · 按住 %s",
	StatusDrawFmt:       "%s · 绘图",
	StatusHandwriteText: "手写速打 · 点击屏幕输入",

	HandwriteInputLabel:       "手写速打输入框",
	HandwriteInputPlaceholder: "输入文字，Enter 落笔 / Esc 取消",
	HandwriteInputHint:        "Enter 落笔 · Shift+Enter 换行 · Esc 取消",

	ZoomBoxLabel:            "放大书写盒",
	ZoomBoxTooltipFmt:       "切换 %.1f× 放大书写盒 (Tab)",
	WhiteboardModeLabel:     "白板背景",
	WhiteboardToggleTooltip: "切换白板 / 透明背景 (B)",
	SettingsLabel:           "设置",
	SettingsTooltip:         "笔迹与手感设置",
	ThemeLabel:              "主题",
	ThemeTooltipFmt:         "主题：%s（点击切换）",
	UndoLabel:               "撤销",
	UndoTooltip:             "撤销 (Ctrl+Z)",
	RedoLabel:               "重做",
	RedoTooltip:             "重做 (Ctrl+Y)",
	ClearLabel:              "清屏",
	ClearTooltip:            "清空屏幕 (Ctrl+Del)",
	MinimizeLabel:           "最小化",
	MinimizeTooltip:         "最小化",
	QuitLabel:               "退出",
	QuitTooltip:             "退出 DeziroCanvas",

	MoreColorsLabel:       "更多颜色",
	MoreColorsTooltip:     "更多颜色与自定义 RGB",
	ExpandedPaletteLabel:  "扩展调色板",
	PaletteTitle:          "演示色板",
	ExpandedColorsGroup:   "预设颜色",
	CustomRGBTitle:        "自定义 RGB",
	RGBPreviewLabel:       "当前颜色预览",
	ChannelRedLabel:       "红 R",
	ChannelGreenLabel:     "绿 G",
	ChannelBlueLabel:      "蓝 B",
	ChannelRedSlider:      "红色通道 (R)",
	ChannelGreenSlider:    "绿色通道 (G)",
	ChannelBlueSlider:     "蓝色通道 (B)",
	ColorPresetUnknownLbl: "自定义颜色",
	ColorPresetNames: map[string]string{
		"vermilion": "朱砂红",
		"yellow":    "亮黄色",
		"deep-blue": "深邃蓝",
		"white":     "纯白色",
		"black":     "纯黑色",
		"emerald":   "祖母绿",
		"orange":    "信号橙",
		"purple":    "电光紫",
		"cyan":      "激光青",
		"magenta":   "玫红色",
		"lime":      "荧光绿",
		"crimson":   "绯红色",
		"indigo":    "靛青蓝",
		"amber":     "暖琥珀",
		"slate":     "石墨灰",
	},

	SettingsTitle:                "笔迹与手感",
	SettingsPanelLabel:           "笔迹与手感设置",
	StrokeWidthLabel:             "笔迹粗细",
	StrokeWidthSliderLabel:       "笔迹粗细滑块",
	ThinningLabel:                "压感粗细变化",
	ThinningSliderLabel:          "压感粗细变化滑块",
	SmoothingLabel:               "笔迹稳定度",
	RawMouseLabel:                "鼠标原始输入（实验）",
	RawMouseHint:                 "只在钢笔落笔期间读取相对位移。按住 X 可移动鼠标而不移动笔尖。",
	MouseGainLabel:               "每个鼠标计数的位移",
	MouseGainSliderLabel:         "原始输入增益滑块",
	SpringLabel:                  "弹簧手感",
	ContinuousLabel:              "连续书写",
	ContinuousTooltip:            "连续书写 (C) · 按住左键直接写下一笔。松开后，右键点线断开，点缺口接回。",
	WritingAutomatic:             "自动分笔",
	WritingManual:                "手动分笔",
	WritingRestore:               "整笔接回",
	WritingDemo:                  "看示范",
	WritingHint:                  "按住左键写，右键点线断开，点缺口接回",
	WritingAutoHint:              "根据整条轨迹判断哪些线是移向下一笔的路线",
	WritingManualHint:            "先保留所有线，写完再用右键改",
	WritingRestoreHint:           "接回上一次按住左键时断开的所有线 (Backspace)",
	WritingDemoTitle:             "试写“三” · 只按一次左键",
	WritingDemoMove:              "从左往右画横，再直接移回左下方。",
	WritingDemoLift:              "画完第三横再松开，虚线表示回移。",
	WritingDemoFix:               "右键点多余的线断开，点缺口接回。",
	WritingDemoDrag:              "也可以按住右键，从这段的起点拖到终点。",
	SmoothingSliderLabel:         "笔迹稳定度滑块",
	SmoothingSpringFmt:           "%d%% · k=%.0f / d=%.1f",
	SniperSlowdownLabel:          "落笔降速",
	PrecisionScaleLabel:          "降速系数",
	PrecisionScaleSliderLbl:      "降速系数滑块",
	BeautifyEnabledLabel:         "抬笔自动美化",
	PredictionEnabledLabel:       "1帧运动预测",
	LigatureModeLabel:            "行书游丝",
	LigatureModeTooltip:          "中文一笔连写 · 自动行书游丝",
	ZoomScaleLabel:               "书写盒放大倍数",
	ZoomScaleSliderLabel:         "书写盒放大倍数滑块",
	ZoomDwellLabel:               "书写盒自动落笔延迟",
	ZoomDwellSliderLabel:         "书写盒自动落笔延迟滑块",
	HoldToDrawLabel:              "按住按键落笔（键盘画笔）",
	TriggerKeyLabel:              "触发按键",
	KeySpaceLabel:                "空格",
	KeyZLabel:                    "Z",
	ShapeSnappingLabel:           "停顿图形规整",
	AutoDimLabel:                 "书写时自动淡出工具栏",
	HandwriteFontSizeLabel:       "手写字号",
	HandwriteFontSizeSliderLabel: "手写字号滑块",
	TextFontStyleLabel:           "打字字体",
	TextStyleHandwritingLabel:    "手写体",
	TextStylePrintLabel:          "打印体",
	TouchpadEnabledLabel:         "触控板数位板",
	TouchpadUnavailableBadge:     "未检测到精密触控板",
	TouchpadActiveBadge:          "已连接",
	TouchpadTargetLabel:          "触控板映射",
	TouchpadTargetZoomBoxLabel:   "缩放书写盒",
	TouchpadTargetCanvasLabel:    "整屏画布",
	TouchpadSuppressLabel:        "落笔拦截鼠标",
	SurfaceThemeLabel:            "外观材质",
	SurfaceFlatWhiteLabel:        "平白",
	SurfaceLiquidGlassLabel:      "液态玻璃",
	ThemeSectionLabel:            "主题",
	ThemeSystemLabel:             "系统",
	ThemeLightLabel:              "浅色",
	ThemeDarkLabel:               "深色",
	LanguageLabel:                "语言",

	ZoomBoxHeaderFmt:         "%.1f× 放大书写盒",
	ZoomBoxScaleDecTooltip:   "减小放大倍数",
	ZoomBoxScaleIncTooltip:   "增大放大倍数",
	ZoomBoxDwellBadgeFmt:     "停顿 %.1fs",
	ZoomBoxDwellHintFmt:      "停顿 %.1f 秒自动落笔",
	ZoomCommitMode:           "放大盒提交方式",
	ZoomTimed:                "停顿提交",
	ZoomStrip:                "连续书写带",
	ZoomManual:               "手动提交",
	ZoomStripHint:            "写到右侧色带后，回到左侧落笔即可接着写。Enter 随时提交。",
	ZoomStripReady:           "回到左侧色带落笔，上一组会自动提交。留在原处可继续补笔。",
	ZoomBoxCommitLabel:       "落笔 (Enter)",
	ZoomBoxClearLabel:        "清空",
	ZoomBoxCloseLabel:        "关闭 (Esc)",
	ZoomBoxStatusIdleFmt:     "锚点 (%d, %d) · 停顿 %.1fs 或按 Enter 落笔 · 点击主画布重定位",
	ZoomBoxStatusPendingOne:  "已写 1 笔 · 锚点 (%d, %d) · 停顿 %.1fs 或按 Enter 落笔",
	ZoomBoxStatusPendingMany: "已写 %d 笔 · 锚点 (%d, %d) · 停顿 %.1fs 或按 Enter 落笔",
}

var catalogEn = Strings{
	Locale: LocaleEn,

	AppTitle: "DeziroCanvas",

	ToolbarLabel:       "DeziroCanvas Toolbar",
	DragToolbarLabel:   "Drag Toolbar",
	DragToolbarTooltip: "Drag to dock along screen edge",
	DrawingModesGroup:  "Drawing Modes",
	QuickColorGroup:    "Quick Color Palette",
	CanvasActionsGroup: "Canvas Actions",

	ModePassThroughLabel:     "Pass-through",
	ModePassThroughTooltip:   "Pass-through Mode (Alt+D)",
	ModePenLabel:             "Pen",
	ModePenTooltip:           "Pen · Press R after writing to straighten near-horizontal or vertical strokes. Press again to restore.",
	ModeHighlighterLabel:     "Highlighter",
	ModeHighlighterTooltip:   "Highlighter (Translucent)",
	ModeLaserLabel:           "Laser",
	ModeLaserTooltip:         "Presentation Laser (1.5s Auto-Fade)",
	ModeEraserLabel:          "Eraser",
	ModeEraserTooltip:        "Whole-Stroke Eraser",
	ModeHandwriteTextLabel:   "Handwrite",
	ModeHandwriteTextTooltip: "Handwrite Type (T)",

	StatusInking:        "Inking",
	StatusHoldFmt:       "%s · Hold %s",
	StatusDrawFmt:       "%s · Draw",
	StatusHandwriteText: "Handwrite · Click canvas to type",

	HandwriteInputLabel:       "Handwrite Text Input",
	HandwriteInputPlaceholder: "Type text, Enter to commit / Esc to cancel",
	HandwriteInputHint:        "Enter to commit · Shift+Enter newline · Esc cancel",

	ZoomBoxLabel:            "Zoom Box",
	ZoomBoxTooltipFmt:       "Toggle %.1fx Zoom Box (Tab)",
	WhiteboardModeLabel:     "Whiteboard",
	WhiteboardToggleTooltip: "Toggle Whiteboard / Transparent (B)",
	SettingsLabel:           "Settings",
	SettingsTooltip:         "Pen & Feel Settings",
	ThemeLabel:              "Theme",
	ThemeTooltipFmt:         "Theme: %s (Click to switch)",
	UndoLabel:               "Undo",
	UndoTooltip:             "Undo (Ctrl+Z)",
	RedoLabel:               "Redo",
	RedoTooltip:             "Redo (Ctrl+Y)",
	ClearLabel:              "Clear",
	ClearTooltip:            "Clear Screen (Ctrl+Del)",
	MinimizeLabel:           "Minimize",
	MinimizeTooltip:         "Minimize",
	QuitLabel:               "Quit",
	QuitTooltip:             "Quit DeziroCanvas",

	MoreColorsLabel:       "More Colors",
	MoreColorsTooltip:     "More Colors & Custom RGB",
	ExpandedPaletteLabel:  "Expanded Color Palette",
	PaletteTitle:          "Presentation Colors",
	ExpandedColorsGroup:   "Preset Colors",
	CustomRGBTitle:        "Custom RGB",
	RGBPreviewLabel:       "Current Color Preview",
	ChannelRedLabel:       "R",
	ChannelGreenLabel:     "G",
	ChannelBlueLabel:      "B",
	ChannelRedSlider:      "Red Channel (R)",
	ChannelGreenSlider:    "Green Channel (G)",
	ChannelBlueSlider:     "Blue Channel (B)",
	ColorPresetUnknownLbl: "Custom Color",
	ColorPresetNames: map[string]string{
		"vermilion": "Vermilion Red",
		"yellow":    "Bright Yellow",
		"deep-blue": "Deep Blue",
		"white":     "Pure White",
		"black":     "Pure Black",
		"emerald":   "Emerald Green",
		"orange":    "Signal Orange",
		"purple":    "Electric Purple",
		"cyan":      "Laser Cyan",
		"magenta":   "Vivid Pink",
		"lime":      "Highlighter Lime",
		"crimson":   "Deep Crimson",
		"indigo":    "Royal Indigo",
		"amber":     "Warm Amber",
		"slate":     "Graphite Slate",
	},

	SettingsTitle:                "Pen & Feel",
	SettingsPanelLabel:           "Pen & Feel Settings",
	StrokeWidthLabel:             "Stroke Width",
	StrokeWidthSliderLabel:       "Stroke Width Slider",
	ThinningLabel:                "Pressure / Thinning",
	ThinningSliderLabel:          "Pressure Thinning Slider",
	SmoothingLabel:               "Stroke stabilization",
	RawMouseLabel:                "Raw mouse input (experimental)",
	RawMouseHint:                 "Use relative motion during pen strokes. Hold X to reposition the mouse without moving the tip.",
	MouseGainLabel:               "Distance per count",
	MouseGainSliderLabel:         "Raw input gain slider",
	SpringLabel:                  "Spring response",
	ContinuousLabel:              "Continuous writing",
	ContinuousTooltip:            "Continuous writing (C) · Hold the left button across strokes. Right-click a line to split or a gap to join.",
	WritingAutomatic:             "Auto",
	WritingManual:                "Manual",
	WritingRestore:               "Join all",
	WritingDemo:                  "Demo",
	WritingHint:                  "Hold left to write. Right-click a line or gap to edit.",
	WritingAutoHint:              "Detect moves to the next stroke automatically",
	WritingManualHint:            "Keep all ink until you cut a connection yourself",
	WritingRestoreHint:           "Restore all gaps in the last gesture (Backspace)",
	WritingDemoTitle:             "Write 三 in one press",
	WritingDemoMove:              "Draw right, then move back down and left.",
	WritingDemoLift:              "Release after line three. Dashes show travel.",
	WritingDemoFix:               "Right-click a line to cut or a gap to join.",
	WritingDemoDrag:              "Or right-drag between two points to cut.",
	SmoothingSliderLabel:         "Smoothing Slider",
	SmoothingSpringFmt:           "%d%% · k=%.0f / d=%.1f",
	SniperSlowdownLabel:          "Precision Slowdown",
	PrecisionScaleLabel:          "Slowdown Ratio",
	PrecisionScaleSliderLbl:      "Slowdown Ratio Slider",
	BeautifyEnabledLabel:         "Post-Stroke Beautify",
	PredictionEnabledLabel:       "1-Frame Prediction",
	LigatureModeLabel:            "Cursive Ligature",
	LigatureModeTooltip:          "Continuous Chinese cursive silk-thread ligatures",
	ZoomScaleLabel:               "Zoom Box Scale",
	ZoomScaleSliderLabel:         "Zoom Box Scale Slider",
	ZoomDwellLabel:               "Zoom Box Dwell Delay",
	ZoomDwellSliderLabel:         "Zoom Box Dwell Delay Slider",
	HoldToDrawLabel:              "Hold-to-Draw (Keyboard Pen)",
	TriggerKeyLabel:              "Trigger Key",
	KeySpaceLabel:                "Space",
	KeyZLabel:                    "Z",
	ShapeSnappingLabel:           "Dwell Shape Snapping",
	AutoDimLabel:                 "Auto-Dim While Writing",
	HandwriteFontSizeLabel:       "Handwrite Size",
	HandwriteFontSizeSliderLabel: "Handwrite Size Slider",
	TextFontStyleLabel:           "Text Style",
	TextStyleHandwritingLabel:    "Handwriting",
	TextStylePrintLabel:          "Print",
	TouchpadEnabledLabel:         "Touchpad Tablet",
	TouchpadUnavailableBadge:     "No precision touchpad",
	TouchpadActiveBadge:          "Active",
	TouchpadTargetLabel:          "Touchpad Map",
	TouchpadTargetZoomBoxLabel:   "Zoom Box",
	TouchpadTargetCanvasLabel:    "Full Canvas",
	TouchpadSuppressLabel:        "Lock Cursor on Touch",
	SurfaceThemeLabel:            "Surface Style",
	SurfaceFlatWhiteLabel:        "FlatWhite",
	SurfaceLiquidGlassLabel:      "Liquid Glass",
	ThemeSectionLabel:            "Theme",
	ThemeSystemLabel:             "System",
	ThemeLightLabel:              "Light",
	ThemeDarkLabel:               "Dark",
	LanguageLabel:                "Language",

	ZoomBoxHeaderFmt:         "%.1fx Zoom Box",
	ZoomBoxScaleDecTooltip:   "Decrease Magnification",
	ZoomBoxScaleIncTooltip:   "Increase Magnification",
	ZoomBoxDwellBadgeFmt:     "Dwell %.1fs",
	ZoomBoxDwellHintFmt:      "Auto-commit after %.1fs dwell",
	ZoomCommitMode:           "Zoom Box commit mode",
	ZoomTimed:                "Timed",
	ZoomStrip:                "Writing strip",
	ZoomManual:               "Manual",
	ZoomStripHint:            "Write into the right band, then restart on the left. Enter commits anytime.",
	ZoomStripReady:           "Start in the left band to advance, or keep adding strokes here.",
	ZoomBoxCommitLabel:       "Commit (Enter)",
	ZoomBoxClearLabel:        "Clear",
	ZoomBoxCloseLabel:        "Close (Esc)",
	ZoomBoxStatusIdleFmt:     "Anchor (%d, %d) · Dwell %.1fs or Enter to commit · Click canvas to relocate",
	ZoomBoxStatusPendingOne:  "1 stroke · Anchor (%d, %d) · Dwell %.1fs or Enter to commit",
	ZoomBoxStatusPendingMany: "%d strokes · Anchor (%d, %d) · Dwell %.1fs or Enter to commit",
}

var catalogEo = Strings{
	Locale: LocaleEo,

	AppTitle: "DeziroCanvas",

	ToolbarLabel:       "Ilobreto de DeziroCanvas",
	DragToolbarLabel:   "Treni ilobreton",
	DragToolbarTooltip: "Trenu por alkroĉi ĉe ekrana rando",
	DrawingModesGroup:  "Desegnaj reĝimoj",
	QuickColorGroup:    "Rapida kolorpaletro",
	CanvasActionsGroup: "Tolo-agoj",

	ModePassThroughLabel:     "Trapaso",
	ModePassThroughTooltip:   "Trapasa reĝimo (Alt+D)",
	ModePenLabel:             "Plumo",
	ModePenTooltip:           "Plumo · Premu R por rektigi preskaŭ horizontalajn aŭ vertikalajn strekojn. Premu denove por restarigi.",
	ModeHighlighterLabel:     "Markilo",
	ModeHighlighterTooltip:   "Travidebla markilo",
	ModeLaserLabel:           "Lasero",
	ModeLaserTooltip:         "Prezentada lasero (1.5s memmalapero)",
	ModeEraserLabel:          "Skrapgumo",
	ModeEraserTooltip:        "Plenstreka skrapgumo",
	ModeHandwriteTextLabel:   "Manskribo",
	ModeHandwriteTextTooltip: "Manskriba tajpo (T)",

	StatusInking:        "Skribanta",
	StatusHoldFmt:       "%s · Tenu %s",
	StatusDrawFmt:       "%s · Desegni",
	StatusHandwriteText: "Manskribo · Alklaku por tajpi",

	HandwriteInputLabel:       "Manskriba tekstenigo",
	HandwriteInputPlaceholder: "Tajpu tekston, Enter por skribi / Esc por nuligi",
	HandwriteInputHint:        "Enter por skribi · Shift+Enter novlinio · Esc nuligi",

	ZoomBoxLabel:            "Zoma skribujo",
	ZoomBoxTooltipFmt:       "Ŝalti %.1f× zoman skribujon (Tab)",
	WhiteboardModeLabel:     "Blanktabulo",
	WhiteboardToggleTooltip: "Ŝalti blanktabulon / travideblon (B)",
	SettingsLabel:           "Agordoj",
	SettingsTooltip:         "Agordoj pri plumo kaj aspekto",
	ThemeLabel:              "Etoso",
	ThemeTooltipFmt:         "Etoso: %s (klaku por ŝanĝi)",
	UndoLabel:               "Malfari",
	UndoTooltip:             "Malfari (Ctrl+Z)",
	RedoLabel:               "Refari",
	RedoTooltip:             "Refari (Ctrl+Y)",
	ClearLabel:              "Forviŝi",
	ClearTooltip:            "Forviŝi ekranon (Ctrl+Del)",
	MinimizeLabel:           "Minimumigi",
	MinimizeTooltip:         "Minimumigi",
	QuitLabel:               "Eliri",
	QuitTooltip:             "Eliri el DeziroCanvas",

	MoreColorsLabel:       "Pli da koloroj",
	MoreColorsTooltip:     "Pli da koloroj kaj propra RGB",
	ExpandedPaletteLabel:  "Etendita kolorpaletro",
	PaletteTitle:          "Prezentadaj koloroj",
	ExpandedColorsGroup:   "Antaŭdifinitaj koloroj",
	CustomRGBTitle:        "Propra RGB",
	RGBPreviewLabel:       "Antaŭrigardo de aktuala koloro",
	ChannelRedLabel:       "R",
	ChannelGreenLabel:     "G",
	ChannelBlueLabel:      "B",
	ChannelRedSlider:      "Ruĝa kanalo (R)",
	ChannelGreenSlider:    "Verda kanalo (G)",
	ChannelBlueSlider:     "Blua kanalo (B)",
	ColorPresetUnknownLbl: "Propra koloro",
	ColorPresetNames: map[string]string{
		"vermilion": "Cinabra ruĝo",
		"yellow":    "Brile flava",
		"deep-blue": "Profunda bluo",
		"white":     "Pura blanko",
		"black":     "Pura nigro",
		"emerald":   "Smeralda verdo",
		"orange":    "Signala oranĝo",
		"purple":    "Elektra purpuro",
		"cyan":      "Lasera cejano",
		"magenta":   "Vigla rozo",
		"lime":      "Markila limedo",
		"crimson":   "Malhela karmezino",
		"indigo":    "Reĝa indigo",
		"amber":     "Varma sukceno",
		"slate":     "Grafita ardezo",
	},

	SettingsTitle:                "Plumo kaj sento",
	SettingsPanelLabel:           "Agordoj pri plumo kaj sento",
	StrokeWidthLabel:             "Strekolarĝo",
	StrokeWidthSliderLabel:       "Ŝovilo de strekolarĝo",
	ThinningLabel:                "Premo / Maldikiĝo",
	ThinningSliderLabel:          "Ŝovilo de premmaldikiĝo",
	SmoothingLabel:               "Kontraŭtremado",
	RawMouseLabel:                "Kruda musenigo (eksperimenta)",
	RawMouseHint:                 "Uzu relativan movon dum skribado. Tenu X por transloki la muson sen movi la pinton.",
	MouseGainLabel:               "Distanco por paŝo",
	MouseGainSliderLabel:         "Ŝovilo de musa gajno",
	SpringLabel:                  "Risorta glatigo",
	ContinuousLabel:              "Kontinua skribo",
	ContinuousTooltip:            "Kontinua skribo (C) · Tenu la maldekstran butonon por skribi. Dekstre alklaku linion aŭ breĉon por redakti.",
	WritingAutomatic:             "Aŭtomate",
	WritingManual:                "Mane",
	WritingRestore:               "Rekunigi",
	WritingDemo:                  "Demonstro",
	WritingHint:                  "Skribu maldekstre, redaktu per dekstra klako.",
	WritingAutoHint:              "Aŭtomate detekti movojn al la sekva streko",
	WritingManualHint:            "Konservi la tutan inkon ĝis mana redakto",
	WritingRestoreHint:           "Rekunigi ĉiujn breĉojn de la lasta gesto (Backspace)",
	WritingDemoTitle:             "Skribu 三 per unu premo",
	WritingDemoMove:              "Streku dekstren, revenu maldekstren pli sube.",
	WritingDemoLift:              "Liberigu post la tria streko. Streketoj montras la revenon.",
	WritingDemoFix:               "Dekstre alklaku linion por tranĉi aŭ breĉon por kunigi.",
	WritingDemoDrag:              "Aŭ trenu per la dekstra butono inter du punktoj.",
	SmoothingSliderLabel:         "Ŝovilo de glatigo",
	SmoothingSpringFmt:           "%d%% · k=%.0f / d=%.1f",
	SniperSlowdownLabel:          "Preciza malrapidigo",
	PrecisionScaleLabel:          "Malrapidiga faktoro",
	PrecisionScaleSliderLbl:      "Ŝovilo de malrapidiga faktoro",
	BeautifyEnabledLabel:         "Post-streka beligo",
	PredictionEnabledLabel:       "1-kadra antaŭdiro",
	LigatureModeLabel:            "Kursiva ligaturo",
	LigatureModeTooltip:          "Kontinua ĉina manskribo · aŭtomataj ligaturoj",
	ZoomScaleLabel:               "Skalo de zoma skribujo",
	ZoomScaleSliderLabel:         "Ŝovilo de zoma skalo",
	ZoomDwellLabel:               "Atendoprokrasto de skribujo",
	ZoomDwellSliderLabel:         "Ŝovilo de atendoprokrasto",
	HoldToDrawLabel:              "Tenu-por-desegni (klavara plumo)",
	TriggerKeyLabel:              "Aktiviga klavo",
	KeySpaceLabel:                "Spaceto",
	KeyZLabel:                    "Z",
	ShapeSnappingLabel:           "Haltiga formorektigo",
	AutoDimLabel:                 "Memdiafanigi dum skribado",
	HandwriteFontSizeLabel:       "Manskriba grando",
	HandwriteFontSizeSliderLabel: "Ŝovilo de manskriba grando",
	TextFontStyleLabel:           "Tipara stilo",
	TextStyleHandwritingLabel:    "Manskribo",
	TextStylePrintLabel:          "Presita",
	TouchpadEnabledLabel:         "Tuŝplata tabuleto",
	TouchpadUnavailableBadge:     "Neniu preciza tuŝplato",
	TouchpadActiveBadge:          "Aktiva",
	TouchpadTargetLabel:          "Tuŝplata mapo",
	TouchpadTargetZoomBoxLabel:   "Zoma skatolo",
	TouchpadTargetCanvasLabel:    "Plena kanvaso",
	TouchpadSuppressLabel:        "Bloki kursoron dum tuŝo",
	SurfaceThemeLabel:            "Surfaca stilo",
	SurfaceFlatWhiteLabel:        "Plata blanko",
	SurfaceLiquidGlassLabel:      "Likva vitro",
	ThemeSectionLabel:            "Etoso",
	ThemeSystemLabel:             "Sistemo",
	ThemeLightLabel:              "Hela",
	ThemeDarkLabel:               "Malhela",
	LanguageLabel:                "Lingvo",

	ZoomBoxHeaderFmt:         "%.1f× Zoma skribujo",
	ZoomBoxScaleDecTooltip:   "Malpligrandigi skalon",
	ZoomBoxScaleIncTooltip:   "Pligrandigi skalon",
	ZoomBoxDwellBadgeFmt:     "Atendo %.1fs",
	ZoomBoxDwellHintFmt:      "Memkonfirmo post %.1fs da halto",
	ZoomCommitMode:           "Metodo de enmeto",
	ZoomTimed:                "Tempa",
	ZoomStrip:                "Skribstrio",
	ZoomManual:               "Mana",
	ZoomStripHint:            "Skribu ĝis la dekstra strio, poste rekomencu maldekstre. Enigu per Enter.",
	ZoomStripReady:           "Rekomencu en la maldekstra strio por antaŭeniri aŭ aldonu strekojn ĉi tie.",
	ZoomBoxCommitLabel:       "Konfirmi (Enter)",
	ZoomBoxClearLabel:        "Forviŝi",
	ZoomBoxCloseLabel:        "Fermi (Esc)",
	ZoomBoxStatusIdleFmt:     "Ankro (%d, %d) · Atendu %.1fs aŭ premu Enter por konfirmi · Klaku tolon por movi",
	ZoomBoxStatusPendingOne:  "1 streko · Ankro (%d, %d) · Atendu %.1fs aŭ premu Enter por konfirmi",
	ZoomBoxStatusPendingMany: "%d strekoj · Ankro (%d, %d) · Atendu %.1fs aŭ premu Enter por konfirmi",
}
