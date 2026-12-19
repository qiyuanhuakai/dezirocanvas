package canvas

import (
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/controls"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/theme"
	recipesnative "github.com/qiyuanhuakai/deziro-ui/packages/ui-presets/recipes/native"
	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
)

const (
	// DefaultZoomScale is the default magnification factor of the Local Zoom Box (Spec Section 6.1).
	DefaultZoomScale = 2.5
	// DefaultZoomDwellDuration is the default pen-up dwell before auto-commit (Spec Section 6.1: 600ms).
	DefaultZoomDwellDuration = 600 * time.Millisecond
	// DefaultZoomBoxWidth is the logical DIP width of the enlarged writing pad.
	DefaultZoomBoxWidth = 560.0
	// DefaultZoomBoxHeight is the logical DIP height of the enlarged writing pad.
	DefaultZoomBoxHeight = 180.0
	// DefaultZoomMargin is the safe margin from screen edges when clamping or wrapping the anchor.
	DefaultZoomMargin = 32.0
	// DefaultZoomAdvanceGap is the horizontal spacing added after committed strokes when advancing.
	DefaultZoomAdvanceGap = 8.0
	// DefaultZoomLineSpacing is the vertical gap added when wrapping to the next line.
	DefaultZoomLineSpacing = 12.0
)

// ZoomBoxConfig configures the 2.5x Local Zoom Box.
type ZoomBoxConfig struct {
	Scale         float64
	DwellDuration time.Duration
	PadWidth      float64
	PadHeight     float64
	Margin        float64
	AdvanceGap    float64
	LineSpacing   float64
	InputConfig   ink.InputConfig
	StyleProvider func() ink.StrokeStyle
	IsDark        func() bool
	OnCommit      func(strokes []*ink.Stroke)
	OnStateChange func()
	OnHoverPad    func(in bool)
	OnClose       func()
}

// ZoomBox implements the 2.5x Local Zoom Box (Spec Section 6.1):
// an enlarged bottom-docked writing card built with deziro-ui controls that reuses
// the exact internal/ink engine, scales completed strokes by 1/2.5 onto the main
// canvas target anchor on 600ms pen-up dwell or Enter, and automatically advances
// the anchor rightward (wrapping to the next line near the right edge).
type ZoomBox struct {
	mu sync.Mutex

	open          bool
	scale         float64
	dwellDuration time.Duration
	padWidth      float64
	padHeight     float64
	margin        float64
	advanceGap    float64
	lineSpacing   float64

	viewportW  float64
	viewportH  float64
	anchor     ink.Vec2
	anchorInit bool
	lineStartX float64

	input          *ink.InputController
	pendingStrokes []*ink.Stroke
	activeOutline  [][2]float64
	activeStyle    ink.StrokeStyle

	dwellPending  bool
	lastPenUpTime time.Time
	commitCount   uint64

	// Mounted MyGo UI state & dwell timer.
	sigMu            sync.Mutex
	uiCtx            *ui.Context
	padBox           ui.Element
	statusTextSig    *ui.Signal[string]
	dwellTimerCancel func()
	dwellTimerGen    uint64
	afterFunc        func(d time.Duration, fn func()) func()
	nowFunc          func() time.Time

	styleProvider func() ink.StrokeStyle
	isDark        func() bool
	onCommit      func(strokes []*ink.Stroke)
	onStateChange func()
	onHoverPad    func(in bool)
	onClose       func()
}

// NewZoomBox creates a 2.5x Local Zoom Box controller.
func NewZoomBox(cfg ZoomBoxConfig) *ZoomBox {
	scale := cfg.Scale
	if scale <= 0 {
		scale = DefaultZoomScale
	}
	dwell := cfg.DwellDuration
	if dwell <= 0 {
		dwell = DefaultZoomDwellDuration
	}
	padW := cfg.PadWidth
	if padW <= 0 {
		padW = DefaultZoomBoxWidth
	}
	padH := cfg.PadHeight
	if padH <= 0 {
		padH = DefaultZoomBoxHeight
	}
	margin := cfg.Margin
	if margin <= 0 {
		margin = DefaultZoomMargin
	}
	advanceGap := cfg.AdvanceGap
	if advanceGap <= 0 {
		advanceGap = DefaultZoomAdvanceGap
	}
	lineSpacing := cfg.LineSpacing
	if lineSpacing <= 0 {
		lineSpacing = DefaultZoomLineSpacing
	}

	inputCfg := cfg.InputConfig
	if inputCfg.TriggerKey == "" {
		inputCfg = ink.DefaultInputConfig()
	}
	inputCtrl := ink.NewInputController(inputCfg)
	inputCtrl.SetMode(ink.ToolPen, time.Now())

	z := &ZoomBox{
		scale:         scale,
		dwellDuration: dwell,
		padWidth:      padW,
		padHeight:     padH,
		margin:        margin,
		advanceGap:    advanceGap,
		lineSpacing:   lineSpacing,
		anchor:        ink.Vec2{X: margin, Y: margin * 2},
		lineStartX:    margin,
		input:         inputCtrl,
		statusTextSig: ui.NewSignal(""),
		styleProvider: cfg.StyleProvider,
		isDark:        cfg.IsDark,
		onCommit:      cfg.OnCommit,
		onStateChange: cfg.OnStateChange,
		onHoverPad:    cfg.OnHoverPad,
		onClose:       cfg.OnClose,
	}
	z.setStatusText(z.formatStatusTextLocked())
	return z
}

// Scale returns the ZoomBox magnification factor (default 2.5).
func (z *ZoomBox) Scale() float64 {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.scale
}

// DwellDuration returns the pen-up dwell delay before auto-committing strokes (default 600ms).
func (z *ZoomBox) DwellDuration() time.Duration {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.dwellDuration
}

// PadSize returns the local logical dimensions of the enlarged ZoomBox writing pad.
func (z *ZoomBox) PadSize() (width, height float64) {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.padWidth, z.padHeight
}

// Open reports whether the ZoomBox is currently open.
func (z *ZoomBox) Open() bool {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.open
}

// SetOpen opens or closes the ZoomBox, returning true if the open state changed.
func (z *ZoomBox) SetOpen(open bool) bool {
	z.mu.Lock()
	if z.open == open {
		z.mu.Unlock()
		return false
	}
	z.open = open
	if open && !z.anchorInit {
		z.initDefaultAnchorLocked()
	}
	if !open {
		z.cancelDwellTimerLocked()
		z.input.Cancel()
		z.activeOutline = nil
		z.dwellPending = false
	}
	statusMsg := z.formatStatusTextLocked()
	z.mu.Unlock()
	z.setStatusText(statusMsg)
	z.Repaint()
	return true
}

// CloseAndClear cancels any uncommitted strokes inside the ZoomBox and closes it (`Esc`).
func (z *ZoomBox) CloseAndClear() {
	z.mu.Lock()
	wasOpen := z.open
	z.cancelDwellTimerLocked()
	z.input.Cancel()
	z.pendingStrokes = nil
	z.activeOutline = nil
	z.dwellPending = false
	z.open = false
	statusMsg := z.formatStatusTextLocked()
	onHover := z.onHoverPad
	onState := z.onStateChange
	onClose := z.onClose
	z.mu.Unlock()

	z.setStatusText(statusMsg)
	if onHover != nil {
		onHover(false)
	}
	if wasOpen && onClose != nil {
		onClose()
	}
	if onState != nil {
		onState()
	}
	z.Repaint()
}

// ClearPending clears all uncommitted strokes inside the ZoomBox without closing it.
func (z *ZoomBox) ClearPending() {
	z.mu.Lock()
	z.cancelDwellTimerLocked()
	z.input.Cancel()
	z.pendingStrokes = nil
	z.activeOutline = nil
	z.dwellPending = false
	statusMsg := z.formatStatusTextLocked()
	onState := z.onStateChange
	z.mu.Unlock()

	z.setStatusText(statusMsg)
	if onState != nil {
		onState()
	}
	z.Repaint()
}

// SetViewportSize updates the main canvas logical dimensions for anchor clamping and line wrap.
func (z *ZoomBox) SetViewportSize(w, h float64) {
	if w <= 0 || h <= 0 {
		return
	}
	z.mu.Lock()
	z.viewportW = w
	z.viewportH = h
	if !z.anchorInit {
		z.initDefaultAnchorLocked()
	} else {
		z.anchor = z.clampAnchorLocked(z.anchor)
	}
	statusMsg := z.formatStatusTextLocked()
	z.mu.Unlock()
	z.setStatusText(statusMsg)
}

// Anchor returns the current top-left anchor coordinate on the main canvas.
func (z *ZoomBox) Anchor() ink.Vec2 {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.anchor
}

// AnchorRect returns the main-canvas rectangle covered by the ZoomBox at 1/Scale size.
func (z *ZoomBox) AnchorRect() ink.Rect {
	z.mu.Lock()
	defer z.mu.Unlock()
	w := z.padWidth / z.scale
	h := z.padHeight / z.scale
	return ink.Rect{
		MinX: z.anchor.X,
		MinY: z.anchor.Y,
		MaxX: z.anchor.X + w,
		MaxY: z.anchor.Y + h,
	}
}

// SetAnchor manually relocates the ZoomBox target anchor on the main canvas and
// resets the line-start X coordinate for subsequent line wraps.
func (z *ZoomBox) SetAnchor(x, y float64) {
	z.mu.Lock()
	z.anchor = z.clampAnchorLocked(ink.Vec2{X: x, Y: y})
	z.lineStartX = z.anchor.X
	z.anchorInit = true
	statusMsg := z.formatStatusTextLocked()
	onState := z.onStateChange
	z.mu.Unlock()

	z.setStatusText(statusMsg)
	if onState != nil {
		onState()
	}
}

// SetAnchorCenteredY relocates the ZoomBox anchor horizontally at x and vertically
// centered on y (convenient when clicking directly on a line of a PPT slide).
func (z *ZoomBox) SetAnchorCenteredY(x, y float64) {
	z.mu.Lock()
	boxH := z.padHeight / z.scale
	z.anchor = z.clampAnchorLocked(ink.Vec2{X: x, Y: y - boxH*0.5})
	z.lineStartX = z.anchor.X
	z.anchorInit = true
	statusMsg := z.formatStatusTextLocked()
	onState := z.onStateChange
	z.mu.Unlock()

	z.setStatusText(statusMsg)
	if onState != nil {
		onState()
	}
}

// LocalToCanvas maps a point in ZoomBox pad coordinates to main-canvas coordinates.
func (z *ZoomBox) LocalToCanvas(lx, ly float64) ink.Vec2 {
	z.mu.Lock()
	defer z.mu.Unlock()
	return ink.Vec2{
		X: z.anchor.X + lx/z.scale,
		Y: z.anchor.Y + ly/z.scale,
	}
}

// CanvasToLocal maps a point in main-canvas coordinates to ZoomBox pad coordinates.
func (z *ZoomBox) CanvasToLocal(cx, cy float64) ink.Vec2 {
	z.mu.Lock()
	defer z.mu.Unlock()
	return ink.Vec2{
		X: (cx - z.anchor.X) * z.scale,
		Y: (cy - z.anchor.Y) * z.scale,
	}
}

// ZoomStyle magnifies a main-canvas StrokeStyle by Scale for WYSIWYG writing inside the pad.
func (z *ZoomBox) ZoomStyle(base ink.StrokeStyle) ink.StrokeStyle {
	z.mu.Lock()
	s := z.scale
	z.mu.Unlock()
	return zoomStyleWithScale(base, s)
}

func zoomStyleWithScale(base ink.StrokeStyle, scale float64) ink.StrokeStyle {
	out := base
	if !out.Mode.IsDrawingTool() {
		out.Mode = ink.ToolPen
	}
	out.BaseWidth *= scale
	out.StartTaper *= scale
	out.EndTaper *= scale
	return out
}

// ScaleStrokeToCanvas transforms a local ZoomBox stroke by 1/Scale and translates it
// onto the current main-canvas anchor position.
func (z *ZoomBox) ScaleStrokeToCanvas(st *ink.Stroke) *ink.Stroke {
	if st == nil {
		return nil
	}
	z.mu.Lock()
	inv := 1.0 / z.scale
	ax, ay := z.anchor.X, z.anchor.Y
	z.mu.Unlock()
	return st.Transform(inv, inv, ax, ay)
}

// SyncToolMode updates the ZoomBox writing tool to mirror the main canvas drawing tool.
func (z *ZoomBox) SyncToolMode(mode ink.ToolMode) {
	z.mu.Lock()
	target := mode
	if !target.IsDrawingTool() {
		target = ink.ToolPen
	}
	z.input.SetMode(target, time.Now())
	z.mu.Unlock()
}

// SetSmoothing updates the ZoomBox internal One Euro Filter smoothing factor.
func (z *ZoomBox) SetSmoothing(smoothing float64) {
	z.mu.Lock()
	z.input.SetSmoothing(smoothing)
	z.mu.Unlock()
}

// SetHoldToDraw toggles keyboard Hold-to-Draw inside the ZoomBox.
func (z *ZoomBox) SetHoldToDraw(enabled bool) {
	z.mu.Lock()
	z.input.SetHoldToDraw(enabled)
	z.mu.Unlock()
}

// SetHoldKey updates the Hold-to-Draw trigger key inside the ZoomBox.
func (z *ZoomBox) SetHoldKey(key ink.HoldKey) {
	z.mu.Lock()
	z.input.SetTriggerKey(key)
	z.mu.Unlock()
}

// PendingCount returns the number of uncommitted completed strokes waiting in the ZoomBox.
func (z *ZoomBox) PendingCount() int {
	z.mu.Lock()
	defer z.mu.Unlock()
	return len(z.pendingStrokes)
}

// CommitCount returns how many commit batches have been transferred to the main canvas.
func (z *ZoomBox) CommitCount() uint64 {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.commitCount
}

// IsDrawing reports whether a stroke is currently being drawn inside the ZoomBox.
func (z *ZoomBox) IsDrawing() bool {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.input.IsDrawing()
}

// IsPenDown reports whether key or mouse pen-down is currently active inside the ZoomBox.
func (z *ZoomBox) IsPenDown() bool {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.input.IsPenDown()
}

// DwellPending reports whether a pen-up dwell auto-commit is currently armed.
func (z *ZoomBox) DwellPending() bool {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.dwellPending
}

// HandlePointerAt processes a pointer event in local ZoomBox pad coordinates.
func (z *ZoomBox) HandlePointerAt(kind ui.PointerEventKind, lx, ly float64, button int, now time.Time) {
	if now.IsZero() {
		now = time.Now()
	}

	// Resolve base style before acquiring z.mu so we never hold z.mu across styleProvider.
	baseStyle := z.resolveBaseStyle()

	z.mu.Lock()
	if !z.open {
		z.mu.Unlock()
		return
	}

	var startDwellTimer bool
	switch kind {
	case ui.PointerMove:
		res := z.input.OnPointerMove(lx, ly, now)
		startDwellTimer = z.applyInputResultLocked(res, baseStyle, now)

	case ui.PointerPress:
		if button == 0 {
			_ = z.input.OnPointerMove(lx, ly, now)
			res := z.input.OnMouseDown(now)
			startDwellTimer = z.applyInputResultLocked(res, baseStyle, now)
		}

	case ui.PointerRelease:
		if button == 0 {
			if z.input.IsDrawing() {
				moveRes := z.input.OnPointerMove(lx, ly, now)
				if moveRes.Action == ink.ActionStrokeUpdate {
					z.updateActiveOutlineLocked()
				}
			}
			res := z.input.OnMouseUp(now)
			startDwellTimer = z.applyInputResultLocked(res, baseStyle, now)
		}

	case ui.PointerCancel:
		res := z.input.OnFocusLost(now)
		startDwellTimer = z.applyInputResultLocked(res, baseStyle, now)
	}

	statusMsg := z.formatStatusTextLocked()
	onState := z.onStateChange
	z.mu.Unlock()

	z.setStatusText(statusMsg)
	if startDwellTimer {
		z.scheduleDwellTimer()
	}
	if onState != nil {
		onState()
	}
	z.Repaint()
}

// HandleKeyDownAt handles a Hold-to-Draw key press inside the ZoomBox.
func (z *ZoomBox) HandleKeyDownAt(key string, now time.Time) bool {
	if now.IsZero() {
		now = time.Now()
	}

	baseStyle := z.resolveBaseStyle()

	z.mu.Lock()
	if !z.open {
		z.mu.Unlock()
		return false
	}
	res, handled := z.input.OnKeyDown(key, now)
	if !handled {
		z.mu.Unlock()
		return false
	}
	startDwellTimer := z.applyInputResultLocked(res, baseStyle, now)
	statusMsg := z.formatStatusTextLocked()
	onState := z.onStateChange
	z.mu.Unlock()

	z.setStatusText(statusMsg)
	if startDwellTimer {
		z.scheduleDwellTimer()
	}
	if onState != nil {
		onState()
	}
	z.Repaint()
	return true
}

// HandleKeyUpAt handles a Hold-to-Draw key release inside the ZoomBox.
func (z *ZoomBox) HandleKeyUpAt(key string, now time.Time) bool {
	if now.IsZero() {
		now = time.Now()
	}

	baseStyle := z.resolveBaseStyle()

	z.mu.Lock()
	res, handled := z.input.OnKeyUp(key, now)
	if !handled {
		z.mu.Unlock()
		return false
	}
	startDwellTimer := z.applyInputResultLocked(res, baseStyle, now)
	statusMsg := z.formatStatusTextLocked()
	onState := z.onStateChange
	z.mu.Unlock()

	z.setStatusText(statusMsg)
	if startDwellTimer {
		z.scheduleDwellTimer()
	}
	if onState != nil {
		onState()
	}
	z.Repaint()
	return true
}

// HandleFocusLost safely releases latched inputs in the ZoomBox when focus leaves.
func (z *ZoomBox) HandleFocusLost(now time.Time) {
	if now.IsZero() {
		now = time.Now()
	}

	baseStyle := z.resolveBaseStyle()

	z.mu.Lock()
	res := z.input.OnFocusLost(now)
	startDwellTimer := z.applyInputResultLocked(res, baseStyle, now)
	statusMsg := z.formatStatusTextLocked()
	z.mu.Unlock()

	z.setStatusText(statusMsg)
	if startDwellTimer {
		z.scheduleDwellTimer()
	}
	z.Repaint()
}

// CheckDwellCommit commits all pending ZoomBox strokes if at least DwellDuration (default 600ms)
// has elapsed since the last pen-up and no stroke is currently active.
func (z *ZoomBox) CheckDwellCommit(now time.Time) []*ink.Stroke {
	if now.IsZero() {
		now = time.Now()
	}
	z.mu.Lock()
	shouldCommit := z.dwellPending &&
		len(z.pendingStrokes) > 0 &&
		!z.input.IsDrawing() &&
		!z.lastPenUpTime.IsZero() &&
		now.Sub(z.lastPenUpTime) >= z.dwellDuration
	z.mu.Unlock()

	if !shouldCommit {
		return nil
	}
	return z.Commit(now)
}

// Commit scales all pending ZoomBox strokes by 1/Scale, translates them to the main
// canvas target anchor, invokes OnCommit to bake them into ink.Document + Static Layer,
// clears the ZoomBox, and advances the anchor rightward (wrapping to the next line near
// the right edge).
func (z *ZoomBox) Commit(now time.Time) []*ink.Stroke {
	if now.IsZero() {
		now = time.Now()
	}

	z.mu.Lock()
	z.cancelDwellTimerLocked()
	z.dwellPending = false

	// If a stroke is still active when Enter is pressed, finish it cleanly first.
	if z.input.IsDrawing() {
		res := z.input.OnFocusLost(now)
		if res.Action == ink.ActionStrokeEnd && len(res.Points) > 0 {
			st := ink.BuildStroke(res.Points, z.activeStyle, nil)
			if st != nil {
				st.FinishedAt = now
				z.pendingStrokes = append(z.pendingStrokes, st)
			}
		}
		z.activeOutline = nil
	}

	if len(z.pendingStrokes) == 0 {
		z.mu.Unlock()
		return nil
	}

	inv := 1.0 / z.scale
	ax, ay := z.anchor.X, z.anchor.Y
	transformed := make([]*ink.Stroke, 0, len(z.pendingStrokes))
	committedBounds := ink.EmptyRect()

	for _, localStroke := range z.pendingStrokes {
		scaled := localStroke.Transform(inv, inv, ax, ay)
		if scaled == nil {
			continue
		}
		scaled.FinishedAt = now
		transformed = append(transformed, scaled)
		committedBounds = committedBounds.Union(scaled.Bounds)
	}

	z.pendingStrokes = nil
	z.activeOutline = nil
	z.commitCount++

	if len(transformed) > 0 {
		z.advanceAnchorLocked(committedBounds)
	}
	statusMsg := z.formatStatusTextLocked()

	onCommit := z.onCommit
	onState := z.onStateChange
	z.mu.Unlock()

	z.setStatusText(statusMsg)
	if len(transformed) > 0 && onCommit != nil {
		onCommit(transformed)
	}
	if onState != nil {
		onState()
	}
	z.Repaint()
	return transformed
}

// PreviewCanvasStrokes returns transformed main-canvas ghost previews of all pending
// and live ZoomBox strokes so the presenter can see real-time placement on the slide.
func (z *ZoomBox) PreviewCanvasStrokes() []*ink.Stroke {
	z.mu.Lock()
	inv := 1.0 / z.scale
	ax, ay := z.anchor.X, z.anchor.Y
	pending := make([]*ink.Stroke, len(z.pendingStrokes))
	copy(pending, z.pendingStrokes)
	activePts := z.input.ActivePoints()
	activeStyle := z.activeStyle
	z.mu.Unlock()

	out := make([]*ink.Stroke, 0, len(pending)+1)
	for _, st := range pending {
		if t := st.Transform(inv, inv, ax, ay); t != nil {
			out = append(out, t)
		}
	}
	if len(activePts) > 0 {
		if active := ink.BuildStroke(activePts, activeStyle, nil); active != nil {
			if t := active.Transform(inv, inv, ax, ay); t != nil {
				out = append(out, t)
			}
		}
	}
	return out
}

// AttachContext associates a MyGo UI context for scheduling the 600ms dwell timer.
func (z *ZoomBox) AttachContext(ctx *ui.Context) {
	z.mu.Lock()
	z.uiCtx = ctx
	z.mu.Unlock()
}

// CancelDwellTimer cancels any pending pen-up dwell auto-commit timer.
func (z *ZoomBox) CancelDwellTimer() {
	z.mu.Lock()
	z.cancelDwellTimerLocked()
	z.dwellPending = false
	z.mu.Unlock()
}

// Repaint requests a repaint of the ZoomBox writing pad if currently mounted.
func (z *ZoomBox) Repaint() {
	z.mu.Lock()
	pad := z.padBox
	z.mu.Unlock()
	if pad.Valid() {
		pad.Repaint()
	}
}

// MountOverlay builds the bottom-docked 2.5x Zoom Box inside a deziro-ui themed card container.
func (z *ZoomBox) MountOverlay(ctx *ui.Context) ui.Element {
	z.AttachContext(ctx)

	dark := false
	if z.isDark != nil {
		dark = z.isDark()
	}
	mode := "light"
	if dark {
		mode = "dark"
	}
	tokens := theme.Select(mode)
	kit := controls.NewKit(tokens, dark).WithCompactControls()
	frame := recipesnative.FloatingPanel("mica", mode)

	padW, padH := z.PadSize()

	return ui.Column().
		Style(
			style.Position(style.Absolute),
			style.Insets(0),
			style.Justify(style.End),
			style.Align(style.Center),
			style.PaddingBottom(28),
		).
		PassThrough(true).
		Children(func() {
			cardW := float32(padW) + 28
			ui.Box().
				Style(
					style.Width(cardW),
					style.Shadow(style.BoxShadow{
						Y:      10,
						Blur:   28,
						Spread: -4,
						Color:  style.RGBA(0, 0, 0, 0.28),
					}),
				).
				Children(func() {
					controls.FloatingPanelShade(ctx, frame, func() style.Color {
						if th := ctx.Theme(); th != nil && th.Surface.IsSet() {
							return th.Surface.Alpha(0.94)
						}
						if dark {
							return style.RGBA(28, 30, 36, 0.94)
						}
						return style.RGBA(250, 250, 252, 0.95)
					}, 12, 10).Children(func() {
						// Card Header: Title + Status Hint + deziro-ui action buttons.
						ui.Row().
							Style(
								style.Width(style.Fill),
								style.Align(style.Center),
								style.Justify(style.SpaceBetween),
								style.Gap(8),
							).
							Children(func() {
								ui.Column().Style(style.Gap(2)).Children(func() {
									ui.Text("2.5× 放大书写盒").Style(
										style.FontSize(13),
										style.FontWeight(600),
										style.TextColor(style.Palette.Text),
									)
									ui.Text(z.statusTextSig).Style(
										style.FontSize(11),
										style.TextColor(style.Palette.TextMuted),
									)
								})

								ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
									kit.Button(ctx, controls.ButtonOptions{
										Label:   "落笔 (Enter)",
										Primary: true,
									}).OnClick(func() {
										z.Commit(time.Now())
									})

									kit.Button(ctx, controls.ButtonOptions{
										Label: "清空",
									}).OnClick(func() {
										z.ClearPending()
									})

									kit.Button(ctx, controls.ButtonOptions{
										Label: "关闭 (Esc)",
									}).OnClick(func() {
										z.CloseAndClear()
									})
								})
							})

						// Enlarged 2.5x Writing Surface inside the deziro-ui card.
						pad := ui.Box().
							Style(
								style.Width(float32(padW)),
								style.Height(float32(padH)),
								style.Radius(8),
								style.BorderWidth(1),
								style.BorderColor(style.Palette.Border),
								style.Cursor(style.CursorNone),
								style.Dynamic(func() style.Attr {
									if th := ctx.Theme(); th != nil && th.Background.IsSet() {
										return style.Background(th.Background.Alpha(0.75))
									}
									return style.Background(style.RGBA(255, 255, 255, 0.78))
								}),
							).
							Draw(z.drawPad).
							OnHover(func(in bool) {
								z.mu.Lock()
								onHover := z.onHoverPad
								z.mu.Unlock()
								if onHover != nil {
									onHover(in)
								}
							}).
							OnPointerMove(func(x, y float32) {
								z.HandlePointerAt(ui.PointerMove, float64(x), float64(y), 0, z.now())
							}).
							OnPointer(func(e ui.PointerEvent) {
								z.HandlePointerAt(e.Kind, float64(e.X), float64(e.Y), e.Button, z.now())
							})

						z.mu.Lock()
						z.padBox = pad
						z.mu.Unlock()
					})
				})
		})
}

func (z *ZoomBox) drawPad(p *ui.Painter, r ui.Rect) {
	if r.W <= 0 || r.H <= 0 {
		return
	}

	// Draw subtle handwriting guidelines (baseline + midline + quarter guides)
	// so presenters can write neat Chinese/English characters effortlessly.
	guideCol := style.RGBA(128, 136, 152, 0.22)
	if th := p.Theme(); th != nil && th.Border.IsSet() {
		guideCol = th.Border.Alpha(0.45)
	}
	midY := r.Y + r.H*0.5
	baseY := r.Y + r.H*0.78
	p.Line(r.X+12, midY, r.X+r.W-12, midY, 1, guideCol.Alpha(0.22))
	p.Line(r.X+12, baseY, r.X+r.W-12, baseY, 1, guideCol.Alpha(0.35))
	for frac := float32(0.25); frac < 1.0; frac += 0.25 {
		gx := r.X + r.W*frac
		p.Line(gx, r.Y+10, gx, r.Y+r.H-10, 1, guideCol.Alpha(0.16))
	}

	// Resolve base style outside z.mu to guarantee zero lock inversion with Controller.mu.
	baseStyle := z.resolveBaseStyle()

	z.mu.Lock()
	pending := make([]*ink.Stroke, len(z.pendingStrokes))
	copy(pending, z.pendingStrokes)
	activeOutline := cloneOutline(z.activeOutline)
	activeStyle := z.activeStyle
	isDrawing := z.input.IsDrawing()
	isPenDown := z.input.IsPenDown()
	nib, hasCursor := z.input.NibPosition()
	scale := z.scale
	z.mu.Unlock()

	// Clip to the rounded pad box and translate local pad coordinates (0..padW, 0..padH)
	// into the pad's window-space rectangle (r.X, r.Y).
	p.Clip(r, 8, func() {
		p.Transform(ui.Translation(r.X, r.Y), func() {
			for _, st := range pending {
				if st.Style.Mode == ink.ToolLaser {
					drawLaserOnPainter(p, st, 1.0)
				} else {
					drawStrokeOnPainter(p, st, 1.0)
				}
			}

			if isDrawing && len(activeOutline) >= 3 {
				subpaths := [][][2]float64{activeOutline}
				if activeStyle.Mode == ink.ToolLaser {
					drawLaserSubpaths(p, subpaths, activeStyle, 1.0)
				} else if path := BuildUIPath(subpaths); path != nil {
					p.FillPath(path, inkColorToStyle(activeStyle.EffectiveColor(), 1.0))
				}
			}

			// Render zoomed nib crosshair matching the magnified brush tip.
			if hasCursor {
				drawNibCrosshair(p, nib, baseStyle.Mode, baseStyle.Color, baseStyle.BaseWidth*scale, DefaultEraserRadius, isPenDown)
			}
		})
	})
}

func (z *ZoomBox) applyInputResultLocked(res ink.InputResult, baseStyle ink.StrokeStyle, now time.Time) (startDwellTimer bool) {
	switch res.Action {
	case ink.ActionStrokeStart:
		z.cancelDwellTimerLocked()
		z.dwellPending = false
		z.activeStyle = zoomStyleWithScale(baseStyle, z.scale)
		z.updateActiveOutlineLocked()

	case ink.ActionStrokeUpdate:
		z.updateActiveOutlineLocked()

	case ink.ActionStrokeEnd:
		z.activeOutline = nil
		if len(res.Points) > 0 {
			st := ink.BuildStroke(res.Points, z.activeStyle, nil)
			if st != nil {
				st.FinishedAt = now
				z.pendingStrokes = append(z.pendingStrokes, st)
				z.lastPenUpTime = now
				z.dwellPending = true
				startDwellTimer = true
			}
		}
	}
	return startDwellTimer
}

func (z *ZoomBox) updateActiveOutlineLocked() {
	pts := z.input.ActivePoints()
	if len(pts) == 0 {
		z.activeOutline = nil
		return
	}
	z.activeOutline = ink.GenerateStrokeOutlineWithOptions(pts, z.activeStyle, false)
}

func (z *ZoomBox) resolveBaseStyle() ink.StrokeStyle {
	z.mu.Lock()
	provider := z.styleProvider
	z.mu.Unlock()
	if provider != nil {
		st := provider()
		if !st.Mode.IsDrawingTool() {
			st.Mode = ink.ToolPen
		}
		return st
	}
	return ink.DefaultPenStyle()
}

func (z *ZoomBox) initDefaultAnchorLocked() {
	boxW := z.padWidth / z.scale
	boxH := z.padHeight / z.scale
	if z.viewportW > 0 && z.viewportH > 0 {
		x := math.Max(z.margin, (z.viewportW-boxW)*0.25)
		y := math.Max(z.margin, (z.viewportH-boxH)*0.28)
		z.anchor = z.clampAnchorLocked(ink.Vec2{X: x, Y: y})
	} else {
		z.anchor = ink.Vec2{X: z.margin, Y: z.margin * 2}
	}
	z.lineStartX = z.anchor.X
	z.anchorInit = true
}

func (z *ZoomBox) clampAnchorLocked(pt ink.Vec2) ink.Vec2 {
	if pt.X < 0 {
		pt.X = 0
	}
	if pt.Y < 0 {
		pt.Y = 0
	}
	boxW := z.padWidth / z.scale
	boxH := z.padHeight / z.scale
	if z.viewportW > 0 {
		maxX := math.Max(z.margin, z.viewportW-boxW-z.margin)
		pt.X = clampFloat(pt.X, z.margin, maxX)
	}
	if z.viewportH > 0 {
		maxY := math.Max(z.margin, z.viewportH-boxH-z.margin)
		pt.Y = clampFloat(pt.Y, z.margin, maxY)
	}
	return pt
}

// advanceAnchorLocked moves the target anchor rightward after committing a batch of
// ZoomBox strokes, wrapping cleanly to the next line when approaching the right edge.
func (z *ZoomBox) advanceAnchorLocked(committedBounds ink.Rect) {
	boxW := z.padWidth / z.scale
	boxH := z.padHeight / z.scale

	// Advance by the horizontal extent occupied relative to anchor.X (clamped to a
	// reasonable minimum step for narrow strokes like punctuation and max boxW).
	minStep := boxW * 0.25
	step := minStep
	if !committedBounds.IsEmpty() {
		usedFromAnchor := committedBounds.MaxX - z.anchor.X
		usedWidth := committedBounds.Width()
		step = math.Max(usedFromAnchor, usedWidth)
		if step < minStep {
			step = minStep
		}
		if step > boxW {
			step = boxW
		}
	}

	nextX := z.anchor.X + step + z.advanceGap
	if z.viewportW > 0 && nextX+boxW > z.viewportW-z.margin {
		// Wrap to next line aligned with lineStartX.
		maxX := math.Max(z.margin, z.viewportW-boxW-z.margin)
		z.anchor.X = clampFloat(z.lineStartX, z.margin, maxX)
		nextY := z.anchor.Y + boxH + z.lineSpacing
		if z.viewportH > 0 && nextY+boxH > z.viewportH-z.margin {
			nextY = z.margin
		}
		z.anchor.Y = nextY
		return
	}

	z.anchor.X = nextX
}

func (z *ZoomBox) scheduleDwellTimer() {
	z.mu.Lock()
	z.cancelDwellTimerLocked()
	if !z.dwellPending || len(z.pendingStrokes) == 0 {
		z.mu.Unlock()
		return
	}
	z.dwellTimerGen++
	gen := z.dwellTimerGen
	dur := z.dwellDuration
	ctx := z.uiCtx
	customAfter := z.afterFunc
	z.mu.Unlock()

	fire := func() {
		z.mu.Lock()
		if gen != z.dwellTimerGen {
			z.mu.Unlock()
			return
		}
		z.dwellTimerCancel = nil
		z.mu.Unlock()
		z.CheckDwellCommit(time.Now())
	}

	var cancel func()
	if customAfter != nil {
		cancel = customAfter(dur, fire)
	} else if ctx != nil {
		cancel = ctx.After(dur, fire)
	} else {
		return
	}

	z.mu.Lock()
	if gen == z.dwellTimerGen {
		z.dwellTimerCancel = cancel
	} else if cancel != nil {
		cancel()
	}
	z.mu.Unlock()
}

func (z *ZoomBox) cancelDwellTimerLocked() {
	z.dwellTimerGen++
	if z.dwellTimerCancel != nil {
		z.dwellTimerCancel()
		z.dwellTimerCancel = nil
	}
}

func (z *ZoomBox) now() time.Time {
	z.mu.Lock()
	fn := z.nowFunc
	z.mu.Unlock()
	if fn != nil {
		return fn()
	}
	return time.Now()
}

func (z *ZoomBox) setStatusText(msg string) {
	z.sigMu.Lock()
	if z.statusTextSig != nil {
		z.statusTextSig.Set(msg)
	}
	z.sigMu.Unlock()
}

func (z *ZoomBox) formatStatusTextLocked() string {
	if len(z.pendingStrokes) > 0 {
		return fmt.Sprintf("已写 %d 笔 · 锚点 (%d, %d) · 停顿 %.1fs 或按 Enter 落笔",
			len(z.pendingStrokes),
			int(math.Round(z.anchor.X)),
			int(math.Round(z.anchor.Y)),
			z.dwellDuration.Seconds(),
		)
	}
	return fmt.Sprintf("锚点 (%d, %d) · 停顿 %.1fs 或按 Enter 落笔 · 点击主画布重定位",
		int(math.Round(z.anchor.X)),
		int(math.Round(z.anchor.Y)),
		z.dwellDuration.Seconds(),
	)
}
