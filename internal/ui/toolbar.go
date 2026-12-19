package ui

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	mygoui "github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/controls"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/patterns"
	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
)

// DockEdge indicates which screen edge the floating toolbar is currently
// docked against.
type DockEdge string

const (
	DockTop    DockEdge = "top"
	DockBottom DockEdge = "bottom"
	DockLeft   DockEdge = "left"
	DockRight  DockEdge = "right"
)

const (
	// DefaultDockMargin is the logical-pixel inset kept between the docked
	// floating toolbar and the screen edge.
	DefaultDockMargin float32 = 16

	// ToolbarOpacityActive is full opacity when hovered or a popover is open.
	ToolbarOpacityActive float32 = 1.0
	// ToolbarOpacityIdle is the crisp translucent floating resting opacity.
	ToolbarOpacityIdle float32 = 0.94
	// ToolbarOpacityDimmed is the faded opacity while actively drawing ink so
	// the toolbar never distracts from PPT content.
	ToolbarOpacityDimmed float32 = 0.28
)

// ToolModeItem describes one entry in the toolbar mode switcher group.
type ToolModeItem struct {
	Mode     ink.ToolMode
	ID       string
	Label    string
	Tooltip  string
	IconName string
}

// ToolModes returns the ordered list of modes presented in the floating
// toolbar's segmented mode switcher group.
func ToolModes() []ToolModeItem {
	return []ToolModeItem{
		{Mode: ink.ToolPassThrough, ID: "pass-through", Label: "Pass-through", Tooltip: "Pass-through Mode (Alt+D)", IconName: "pointer"},
		{Mode: ink.ToolPen, ID: "pen", Label: "Pen", Tooltip: "Brush Pen (Tapered Ink)", IconName: "pen"},
		{Mode: ink.ToolHighlighter, ID: "highlighter", Label: "Highlighter", Tooltip: "Highlighter (Translucent)", IconName: "highlighter"},
		{Mode: ink.ToolLaser, ID: "laser", Label: "Laser", Tooltip: "Presentation Laser (1.5s Auto-Fade)", IconName: "laser"},
		{Mode: ink.ToolEraser, ID: "eraser", Label: "Eraser", Tooltip: "Whole-Stroke Eraser", IconName: "eraser"},
	}
}

// ToolbarState holds all reactive MyGo signals shared between the floating
// toolbar, settings popover, canvas controller, and main window.
type ToolbarState struct {
	Mode                *mygoui.Signal[ink.ToolMode]
	LastDrawMode        *mygoui.Signal[ink.ToolMode]
	Color               *mygoui.Signal[uint32]
	StrokeWidth         *mygoui.Signal[float64]
	Smoothing           *mygoui.Signal[float64]
	HoldToDraw          *mygoui.Signal[bool]
	HoldKey             *mygoui.Signal[ink.HoldKey]
	ShapeSnapping       *mygoui.Signal[bool]
	AutoDimWhileDrawing *mygoui.Signal[bool]

	IsDrawing    *mygoui.Signal[bool]
	Hovered      *mygoui.Signal[bool]
	ZoomBoxOpen  *mygoui.Signal[bool]
	SettingsOpen *mygoui.Signal[bool]
	PaletteOpen  *mygoui.Signal[bool]
	CanUndo      *mygoui.Signal[bool]
	CanRedo      *mygoui.Signal[bool]

	ToolbarOffset *mygoui.Signal[mygoui.Point]
	DockedEdge    *mygoui.Signal[DockEdge]
}

// NewToolbarState constructs a ToolbarState initialized with DeziroCanvas
// presentation defaults (starts in Pass-through mode so PPT interaction works
// immediately, Hold-to-Draw enabled on Space, balanced 0.5 smoothing).
func NewToolbarState() *ToolbarState {
	return &ToolbarState{
		Mode:                mygoui.NewSignal(ink.ToolPassThrough),
		LastDrawMode:        mygoui.NewSignal(ink.ToolPen),
		Color:               mygoui.NewSignal(DefaultInkColor()),
		StrokeWidth:         mygoui.NewSignal(DefaultStrokeWidth),
		Smoothing:           mygoui.NewSignal(DefaultSmoothing),
		HoldToDraw:          mygoui.NewSignal(true),
		HoldKey:             mygoui.NewSignal(ink.HoldKeySpace),
		ShapeSnapping:       mygoui.NewSignal(true),
		AutoDimWhileDrawing: mygoui.NewSignal(true),
		IsDrawing:           mygoui.NewSignal(false),
		Hovered:             mygoui.NewSignal(false),
		ZoomBoxOpen:         mygoui.NewSignal(false),
		SettingsOpen:        mygoui.NewSignal(false),
		PaletteOpen:         mygoui.NewSignal(false),
		CanUndo:             mygoui.NewSignal(false),
		CanRedo:             mygoui.NewSignal(false),
		ToolbarOffset:       mygoui.NewSignal(mygoui.Point{}),
		DockedEdge:          mygoui.NewSignal(DockTop),
	}
}

// SetMode updates the active tool mode and remembers the last non-passthrough
// mode so global shortcut toggling restores the presenter's active tool.
func (s *ToolbarState) SetMode(mode ink.ToolMode) {
	if mode != ink.ToolPassThrough {
		s.LastDrawMode.Set(mode)
	}
	s.Mode.Set(mode)
}

// TogglePassThrough toggles between ToolPassThrough and the last active
// drawing/eraser mode, returning the new active ToolMode.
func (s *ToolbarState) TogglePassThrough() ink.ToolMode {
	if s.Mode.Peek() == ink.ToolPassThrough {
		next := s.LastDrawMode.Peek()
		if next == ink.ToolPassThrough {
			next = ink.ToolPen
		}
		s.Mode.Set(next)
		return next
	}
	s.Mode.Set(ink.ToolPassThrough)
	return ink.ToolPassThrough
}

// SetColor updates the active ink color (packed 0xRRGGBBAA).
func (s *ToolbarState) SetColor(rgba uint32) {
	s.Color.Set(rgba)
}

// SetStrokeWidth updates the stroke width clamped to [MinStrokeWidth, MaxStrokeWidth].
func (s *ToolbarState) SetStrokeWidth(width float64) {
	s.StrokeWidth.Set(ClampStrokeWidth(width))
}

// SetSmoothing updates the smoothing strength clamped to [MinSmoothing, MaxSmoothing].
func (s *ToolbarState) SetSmoothing(smoothing float64) {
	s.Smoothing.Set(ClampSmoothing(smoothing))
}

// OneEuroConfig returns the ink.OneEuroConfig derived from the current
// Smoothing signal value.
func (s *ToolbarState) OneEuroConfig() ink.OneEuroConfig {
	return SmoothingToOneEuro(s.Smoothing.Peek())
}

// SetHoldToDraw toggles keyboard Hold-to-Draw pen-down mode.
func (s *ToolbarState) SetHoldToDraw(enabled bool) {
	s.HoldToDraw.Set(enabled)
}

// SetHoldKey sets the Hold-to-Draw trigger key (Space or Z).
func (s *ToolbarState) SetHoldKey(key ink.HoldKey) {
	normalized := normalizeTriggerKey(key)
	s.HoldKey.Set(normalized)
}

// SetShapeSnapping toggles 300ms dwell geometry snapping.
func (s *ToolbarState) SetShapeSnapping(enabled bool) {
	s.ShapeSnapping.Set(enabled)
}

// SetAutoDimWhileDrawing toggles automatic toolbar dimming during active ink
// writing.
func (s *ToolbarState) SetAutoDimWhileDrawing(enabled bool) {
	s.AutoDimWhileDrawing.Set(enabled)
}

// SetDrawing notifies the toolbar whether a stroke is actively being drawn.
func (s *ToolbarState) SetDrawing(active bool) {
	s.IsDrawing.Set(active)
}

// SetHistoryState updates Undo/Redo button enabled states.
func (s *ToolbarState) SetHistoryState(canUndo, canRedo bool) {
	s.CanUndo.Set(canUndo)
	s.CanRedo.Set(canRedo)
}

// StatusText formats the concise status badge label reflecting the active mode
// and Hold-to-Draw trigger indicator.
func (s *ToolbarState) StatusText() string {
	mode := s.Mode.Get()
	if mode == ink.ToolPassThrough {
		return "Pass-through"
	}
	if mode == ink.ToolEraser {
		return "Eraser"
	}
	base := mode.String()
	if s.IsDrawing.Get() {
		return base + " · Inking"
	}
	if s.HoldToDraw.Get() {
		key := normalizeTriggerKey(s.HoldKey.Get())
		return fmt.Sprintf("%s · Hold %s", base, string(key))
	}
	return base + " · Draw"
}

// StatusActive reports whether the status indicator should display in its
// positive/active state (any draw/annotate mode vs neutral pass-through).
func (s *ToolbarState) StatusActive() bool {
	return s.Mode.Get() != ink.ToolPassThrough
}

// ToolbarOpacity computes the reactive opacity for the floating toolbar
// container based on active writing, hover, open popovers, and auto-dim state.
func (s *ToolbarState) ToolbarOpacity() float32 {
	popoverOpen := s.SettingsOpen.Get() || s.PaletteOpen.Get()
	return ComputeToolbarOpacity(s.IsDrawing.Get(), s.Hovered.Get(), popoverOpen, s.AutoDimWhileDrawing.Get())
}

// ComputeToolbarOpacity determines the floating toolbar opacity:
// full opacity on hover or open popover, dimmed while actively drawing (when
// auto-dim is enabled), and crisp translucent idle opacity otherwise.
func ComputeToolbarOpacity(isDrawing, hovered, popoverOpen, autoDimEnabled bool) float32 {
	if hovered || popoverOpen {
		return ToolbarOpacityActive
	}
	if isDrawing && autoDimEnabled {
		return ToolbarOpacityDimmed
	}
	return ToolbarOpacityIdle
}

// SnapToEdge snaps a dragged toolbar offset (relative to its centered top
// anchor at (screenW-toolbarW)/2, margin) to the nearest screen edge while
// keeping the toolbar fully inside screen bounds with the given margin.
func SnapToEdge(offset mygoui.Point, toolbarW, toolbarH, screenW, screenH, margin float32) (mygoui.Point, DockEdge) {
	if screenW <= 0 || screenH <= 0 {
		return offset, DockTop
	}
	if margin < 0 {
		margin = 0
	}
	baseX := (screenW - toolbarW) / 2
	baseY := margin

	minX := margin
	maxX := max(minX, screenW-toolbarW-margin)
	minY := margin
	maxY := max(minY, screenH-toolbarH-margin)

	curX := clampFloat32(baseX+offset.X, minX, maxX)
	curY := clampFloat32(baseY+offset.Y, minY, maxY)

	distTop := curY - minY
	distBottom := maxY - curY
	distLeft := curX - minX
	distRight := maxX - curX

	bestEdge := DockTop
	bestDist := distTop
	if distBottom < bestDist {
		bestDist = distBottom
		bestEdge = DockBottom
	}
	if distLeft < bestDist {
		bestDist = distLeft
		bestEdge = DockLeft
	}
	if distRight < bestDist {
		bestEdge = DockRight
	}

	targetX, targetY := curX, curY
	switch bestEdge {
	case DockTop:
		targetY = minY
	case DockBottom:
		targetY = maxY
	case DockLeft:
		targetX = minX
	case DockRight:
		targetX = maxX
	}

	return mygoui.Point{X: targetX - baseX, Y: targetY - baseY}, bestEdge
}

func clampFloat32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// ToolbarCallbacks connects toolbar and settings interactions back to the
// canvas controller and host application.
type ToolbarCallbacks struct {
	OnModeChange          func(mode ink.ToolMode)
	OnColorChange         func(rgba uint32)
	OnStrokeWidthChange   func(width float64)
	OnSmoothingChange     func(smoothing float64, cfg ink.OneEuroConfig)
	OnHoldToDrawChange    func(enabled bool)
	OnHoldKeyChange       func(key ink.HoldKey)
	OnShapeSnappingChange func(enabled bool)
	OnThemeChange         func(mode ThemeMode, dark bool)
	OnToggleZoomBox       func()
	OnUndo                func()
	OnRedo                func()
	OnClear               func()
	OnMinimize            func()
	OnQuit                func()
	OnDockChange          func(edge DockEdge, offset mygoui.Point)
}

// Toolbar renders the floating presentation toolbar built 100% with deziro-ui
// themed containers, buttons, popovers, and status badges.
type Toolbar struct {
	theme    *ThemeManager
	state    *ToolbarState
	cb       ToolbarCallbacks
	settings *SettingsPopover
}

// NewToolbar creates a floating Toolbar controller bound to the provided
// ThemeManager, ToolbarState, and callbacks.
func NewToolbar(tm *ThemeManager, state *ToolbarState, cb ToolbarCallbacks) *Toolbar {
	if tm == nil {
		tm = NewThemeManager(ThemeSystem, false)
	}
	if state == nil {
		state = NewToolbarState()
	}
	return &Toolbar{
		theme:    tm,
		state:    state,
		cb:       cb,
		settings: NewSettingsPopover(tm, state, cb),
	}
}

// MountToolbar mounts the floating presentation toolbar into the current MyGo
// ui.Context using 100% deziro-ui themed widgets.
func MountToolbar(c *mygoui.Context, tm *ThemeManager, state *ToolbarState, cb ToolbarCallbacks) mygoui.Element {
	return NewToolbar(tm, state, cb).Mount(c)
}

// Mount constructs and returns the floating toolbar element tree. The outer
// positioning host is pass-through so only the toolbar capsule intercepts
// pointer events over the full-screen drawing overlay.
func (tb *Toolbar) Mount(c *mygoui.Context) mygoui.Element {
	// Keep the deziro-ui theme scope reactive to Light / Dark / System changes.
	host := mygoui.Themed(tb.theme.ThemeSignal()).
		PassThrough(true).
		Style(
			style.Position(style.Absolute),
			style.Top(0),
			style.Left(0),
			style.Right(0),
			style.Bottom(0),
			style.Background(style.Transparent),
			style.Align(style.Center),
			style.PaddingTop(DefaultDockMargin),
		)

	const approxToolbarW float32 = 760
	const approxToolbarH float32 = 48

	host.Children(func() {
		capsule := mygoui.Row().
			Role(mygoui.RoleToolbar).
			Label("DeziroCanvas Toolbar").
			PassThrough(false).
			OnHover(func(h bool) {
				tb.state.Hovered.Set(h)
			}).
			Style(
				style.Align(style.Center),
				style.Gap(8),
				style.Padding(6, 12),
				style.Radius(999),
				style.Opacity(tb.state.ToolbarOpacity),
				mygoui.Animate(&mygoui.Transition{
					Opacity:   true,
					Animation: mygoui.Animation{Duration: 150 * time.Millisecond},
				}),
			)

		// Apply deziro-ui card/floating panel surface styling reactively.
		tb.theme.DynamicKit().PaintCard(c, capsule, nil, false)
		capsule.Style(style.Dynamic(func() style.Attr {
			_ = tb.theme.DarkSignal().Get()
			palette := tb.theme.DynamicKit().Theme(c)
			return style.Of(
				style.Radius(999),
				style.BorderWidth(1),
				style.BorderColor(palette.Border),
				style.Shadow(style.BoxShadow{Y: 4, Blur: 16, Color: style.RGBA(0, 0, 0, 0.18)}),
			)
		}))

		// Enable smooth spring drag-to-dock along screen edges.
		capsule.Draggable(tb.state.ToolbarOffset, mygoui.DraggableOptions{
			Snap: func(pos mygoui.Point) mygoui.Point {
				sz := c.Size().Peek()
				snapped, edge := SnapToEdge(pos, approxToolbarW, approxToolbarH, sz.Width, sz.Height, DefaultDockMargin)
				tb.state.DockedEdge.Set(edge)
				if tb.cb.OnDockChange != nil {
					tb.cb.OnDockChange(edge, snapped)
				}
				return snapped
			},
		})

		capsule.Children(func() {
			// 1. Drag grip indicator (deziro-ui bundled GripHorizontal glyph).
			mygoui.Box().
				Label("Drag Toolbar").
				Tooltip("Drag to dock along screen edge").
				Style(
					style.Align(style.Center),
					style.Justify(style.Center),
					style.PaddingX(2),
					style.Cursor(style.CursorGrab),
				).
				Children(func() {
					if grip := controls.Glyph("GripHorizontal"); grip != nil {
						mygoui.Icon(grip).
							Style(style.Width(14), style.Height(14), style.TextColor(style.Palette.TextMuted)).
							PassThrough(true)
					}
				})

			// 2. Mode switcher group (deziro-ui themed toolbar buttons).
			tb.renderModeGroup(c)
			tb.renderDivider(c)

			// 3. Quick 5-color palette + expanded color popover trigger.
			tb.renderColorGroup(c)
			tb.renderDivider(c)

			// 4. Auxiliary action buttons (Zoom Box, Settings, Theme, Undo, Redo, Clear, Minimize, Quit).
			tb.renderActionGroup(c)
			tb.renderDivider(c)

			// 5. Subtle deziro-ui status badge showing Pass-through vs Draw + Hold-to-Draw key.
			mygoui.Dynamic(func() {
				_ = tb.theme.DarkSignal().Get()
				patterns.StatusBadge(tb.state.StatusText(), tb.state.StatusActive())
			})
		})
	})

	return host
}

func (tb *Toolbar) renderModeGroup(c *mygoui.Context) {
	mygoui.Row().
		Role(mygoui.RoleGroup).
		Label("Drawing Modes").
		Style(style.Align(style.Center), style.Gap(3)).
		Children(func() {
			mygoui.Dynamic(func() {
				_ = tb.theme.DarkSignal().Get()
				activeMode := tb.state.Mode.Get()
				bar := tb.theme.ToolbarPattern()
				for _, item := range ToolModes() {
					item := item
					active := activeMode == item.Mode
					btn := bar.IconButton(c, toolIcon(item.IconName), item.Label, active, false).
						Key("mode-" + item.ID).
						Role(mygoui.RoleToggleButton).
						Checked(active).
						Tooltip(item.Tooltip)
					btn.OnClick(func() {
						tb.selectMode(item.Mode)
					})
				}
			})
		})
}

func (tb *Toolbar) selectMode(mode ink.ToolMode) {
	tb.state.SetMode(mode)
	if tb.cb.OnModeChange != nil {
		tb.cb.OnModeChange(mode)
	}
}

func (tb *Toolbar) renderColorGroup(c *mygoui.Context) {
	mygoui.Row().
		Role(mygoui.RoleGroup).
		Label("Quick Color Palette").
		Style(style.Align(style.Center), style.Gap(5)).
		Children(func() {
			for _, preset := range ColorPresets() {
				tb.renderColorSwatch(c, preset, 22)
			}

			// More colors popover trigger (stable anchor so popover stays mounted).
			moreBtn := mygoui.ButtonBase().
				Key("more-colors").
				Label("More Colors").
				Tooltip("More Presentation Colors").
				FocusRing(true).
				Style(
					style.Width(28),
					style.Height(28),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Cursor(style.CursorPointer),
					tb.theme.DynamicKit().ActionButtonPaint(c, tb.state.PaletteOpen.Get),
					style.Radius(999),
				).
				OnClick(func() {
					tb.state.SettingsOpen.Set(false)
					tb.state.PaletteOpen.Set(!tb.state.PaletteOpen.Peek())
				})
			moreBtn.Children(func() {
				if icon := controls.Glyph("Plus"); icon != nil {
					mygoui.Icon(icon).Style(style.Width(14), style.Height(14)).PassThrough(true)
				}
			})

			mygoui.PopoverBase(moreBtn, tb.state.PaletteOpen, func(panel mygoui.Element) {
				tb.theme.DynamicKit().PaintDialog(c, panel)
				panel.Label("Expanded Color Palette").Style(
					style.Width(236),
					style.Padding(12),
					style.Gap(10),
				)
				mygoui.Dynamic(func() {
					_ = tb.theme.DarkSignal().Get()
					kit := tb.theme.Kit()
					kit.DialogTitle(c, "Presentation Colors")
					mygoui.Row().
						Role(mygoui.RoleGroup).
						Label("Expanded Colors").
						Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).
						Children(func() {
							for _, preset := range AllColorPresets() {
								tb.renderColorSwatch(c, preset, 26)
							}
						})
				})
			}, mygoui.Placement{Side: mygoui.SideBottom, Offset: 8, EdgeMargin: 12})
		})
}

func (tb *Toolbar) renderColorSwatch(c *mygoui.Context, preset ColorPreset, size float32) {
	selected := func() bool { return tb.state.Color.Get() == preset.RGBA }
	btn := mygoui.ButtonBase().
		Key("color-" + preset.ID).
		Label(preset.Name).
		Tooltip(fmt.Sprintf("%s (%s)", preset.Name, preset.Hex)).
		Role(mygoui.RoleToggleButton).
		Checked(selected).
		FocusRing(true).
		Style(
			style.Width(size),
			style.Height(size),
			style.Radius(999),
			style.Align(style.Center),
			style.Justify(style.Center),
			style.Cursor(style.CursorPointer),
			style.Dynamic(func() style.Attr {
				_ = tb.theme.DarkSignal().Get()
				palette := tb.theme.Kit().Theme(c)
				borderColor := palette.Border
				borderWidth := float32(1.5)
				if selected() {
					borderColor = palette.Accent
					borderWidth = 2.5
				}
				return style.Of(
					style.Background(preset.Color),
					style.BorderWidth(borderWidth),
					style.BorderColor(borderColor),
					style.Hover(style.BorderColor(palette.Accent)),
				)
			}),
		)
	btn.OnClick(func() {
		tb.selectColor(preset.RGBA)
		tb.state.PaletteOpen.Set(false)
	})
}

func (tb *Toolbar) selectColor(rgba uint32) {
	tb.state.SetColor(rgba)
	if tb.cb.OnColorChange != nil {
		tb.cb.OnColorChange(rgba)
	}
}

func (tb *Toolbar) renderActionGroup(c *mygoui.Context) {
	mygoui.Row().
		Role(mygoui.RoleGroup).
		Label("Canvas Actions").
		Style(style.Align(style.Center), style.Gap(3)).
		Children(func() {
			// Zoom Box toggle button (Tab).
			mygoui.Dynamic(func() {
				_ = tb.theme.DarkSignal().Get()
				bar := tb.theme.ToolbarPattern()
				zoomActive := tb.state.ZoomBoxOpen.Get()
				bar.IconButton(c, controls.Glyph("Scan"), "Zoom Box", zoomActive, false).
					Key("action-zoombox").
					Role(mygoui.RoleToggleButton).
					Checked(zoomActive).
					Tooltip("Toggle 2.5x Zoom Box (Tab)").
					OnClick(func() {
						tb.state.ZoomBoxOpen.Set(!tb.state.ZoomBoxOpen.Peek())
						if tb.cb.OnToggleZoomBox != nil {
							tb.cb.OnToggleZoomBox()
						}
					})
			})

			// Settings Popover trigger (stable anchor so theme changes inside
			// settings never dismiss the open popover).
			settingsBtn := mygoui.ButtonBase().
				Key("action-settings").
				Label("Settings").
				Tooltip("Pen & Feel Settings").
				FocusRing(true).
				Style(
					style.Width(30),
					style.Height(30),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Cursor(style.CursorPointer),
					tb.theme.DynamicKit().ActionButtonPaint(c, tb.state.SettingsOpen.Get),
				).
				OnClick(func() {
					tb.state.PaletteOpen.Set(false)
					tb.state.SettingsOpen.Set(!tb.state.SettingsOpen.Peek())
				})
			settingsBtn.Children(func() {
				if icon := controls.Glyph("Settings"); icon != nil {
					mygoui.Icon(icon).Style(style.Width(16), style.Height(16)).PassThrough(true)
				}
			})
			tb.settings.Attach(c, settingsBtn)

			// Theme toggle, Undo, Redo, Clear, Minimize, Quit via deziro-ui Toolbar.IconButton.
			mygoui.Dynamic(func() {
				_ = tb.theme.DarkSignal().Get()
				mode := tb.theme.ModeSignal().Get()
				canUndo := tb.state.CanUndo.Get()
				canRedo := tb.state.CanRedo.Get()
				bar := tb.theme.ToolbarPattern()

				bar.IconButton(c, controls.Glyph("Blend"), "Theme", false, false).
					Key("action-theme").
					Tooltip(fmt.Sprintf("Theme: %s (Click to switch)", mode.Label())).
					OnClick(func() {
						next := tb.theme.CycleMode()
						if tb.cb.OnThemeChange != nil {
							tb.cb.OnThemeChange(next, tb.theme.IsDark())
						}
					})

				bar.IconButton(c, controls.Glyph("RotateCcw"), "Undo", false, !canUndo).
					Key("action-undo").
					Tooltip("Undo (Ctrl+Z)").
					OnClick(func() {
						if tb.cb.OnUndo != nil {
							tb.cb.OnUndo()
						}
					})

				bar.IconButton(c, toolIcon("redo"), "Redo", false, !canRedo).
					Key("action-redo").
					Tooltip("Redo (Ctrl+Y)").
					OnClick(func() {
						if tb.cb.OnRedo != nil {
							tb.cb.OnRedo()
						}
					})

				bar.IconButton(c, controls.Glyph("Trash2"), "Clear", false, false).
					Key("action-clear").
					Tooltip("Clear Screen (Ctrl+Del)").
					OnClick(func() {
						if tb.cb.OnClear != nil {
							tb.cb.OnClear()
						}
					})

				bar.IconButton(c, controls.Glyph("Minus"), "Minimize", false, false).
					Key("action-minimize").
					Tooltip("Minimize").
					OnClick(func() {
						if tb.cb.OnMinimize != nil {
							tb.cb.OnMinimize()
						}
					})

				bar.IconButton(c, controls.Glyph("X"), "Quit", false, false).
					Key("action-quit").
					Tooltip("Quit DeziroCanvas").
					OnClick(func() {
						if tb.cb.OnQuit != nil {
							tb.cb.OnQuit()
						}
					})
			})
		})
}

func (tb *Toolbar) renderDivider(c *mygoui.Context) {
	mygoui.Box().PassThrough(true).Style(
		style.Width(1),
		style.Height(20),
		style.Dynamic(func() style.Attr {
			_ = tb.theme.DarkSignal().Get()
			return style.Background(tb.theme.Kit().Theme(c).Border)
		}),
	)
}

func normalizeTriggerKey(key ink.HoldKey) ink.HoldKey {
	switch ink.NormalizeHoldKey(string(key)) {
	case ink.HoldKeyZ:
		return ink.HoldKeyZ
	default:
		return ink.HoldKeySpace
	}
}

// Lucide-compatible 24x24 stroke icons for drawing tools not bundled in
// deziro-ui's default clipboard glyph set, rendered through deziro-ui's
// patterns.Toolbar.IconButton.
var (
	svgPointer = mygoui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 4l7.07 17 2.51-7.39L21 11.07z"/></svg>`))
	svgHighlighter = mygoui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M9 11l-6 6v3h9l3-3"/><path d="M22 12l-4.6 4.6a2 2 0 0 1-2.8 0l-5.2-5.2a2 2 0 0 1 0-2.8L14 4"/></svg>`))
	svgLaser = mygoui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="3"/><path d="M12 2v3"/><path d="M12 19v3"/><path d="M2 12h3"/><path d="M19 12h3"/><path d="M4.93 4.93l2.12 2.12"/><path d="M16.95 16.95l2.12 2.12"/><path d="M19.07 4.93l-2.12 2.12"/><path d="M7.05 16.95l-2.12 2.12"/></svg>`))
	svgEraser = mygoui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M7 21h13"/><path d="M5.5 16.5L15 7a2.12 2.12 0 0 1 3 3l-8.5 8.5a2 2 0 0 1-2.83 0l-1.17-1.17a2 2 0 0 1 0-2.83z"/></svg>`))
	svgRedo = mygoui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 7v6h-6"/><path d="M3 17a9 9 0 0 1 9-9 9 9 0 0 1 6 2.3L21 13"/></svg>`))
)

func toolIcon(name string) *mygoui.SVG {
	switch name {
	case "pointer":
		return svgPointer
	case "pen":
		return controls.Glyph("Pencil")
	case "highlighter":
		return svgHighlighter
	case "laser":
		return svgLaser
	case "eraser":
		return svgEraser
	case "redo":
		return svgRedo
	default:
		return controls.Glyph(name)
	}
}
