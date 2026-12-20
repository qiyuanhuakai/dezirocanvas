package canvas

import (
	"image"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/controls"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/patterns"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/theme"
	recipesnative "github.com/qiyuanhuakai/deziro-ui/packages/ui-presets/recipes/native"
	"github.com/qiyuanhuakai/dezirocanvas/internal/handwrite"
	"github.com/qiyuanhuakai/dezirocanvas/internal/i18n"
	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
)

const (
	// DefaultHandwriteFontSize is the default handwritten quick-type font size in logical DIPs.
	DefaultHandwriteFontSize = handwrite.DefaultFontSize // 32.0
	// MinHandwriteFontSize is the minimum supported handwritten quick-type font size.
	MinHandwriteFontSize = 16.0
	// MaxHandwriteFontSize is the maximum supported handwritten quick-type font size.
	MaxHandwriteFontSize = 72.0

	handwriteCardWidth  = 396.0
	handwriteCardEstH   = 112.0
	handwriteEdgeMargin = 12.0
)

// ClampHandwriteFontSize clamps a handwritten quick-type font size into
// [MinHandwriteFontSize, MaxHandwriteFontSize], returning DefaultHandwriteFontSize
// for non-positive or non-finite inputs.
func ClampHandwriteFontSize(size float64) float64 {
	if math.IsNaN(size) || math.IsInf(size, 0) || size <= 0 {
		return DefaultHandwriteFontSize
	}
	return clampFloat(size, MinHandwriteFontSize, MaxHandwriteFontSize)
}

type textPreviewCacheKey struct {
	text     string
	style    handwrite.TextStyle
	anchorX  float64
	anchorY  float64
	fontSize float64
	color    uint32
	seed     uint64
	scale    float64
}

// HandwriteFontSize returns the active handwritten quick-type font size in logical DIPs.
func (c *Controller) HandwriteFontSize() float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.handwriteFontSize
}

// SetHandwriteFontSize updates the handwritten quick-type font size clamped to [16, 72]
// and refreshes any live handwritten preview on the Active Layer.
func (c *Controller) SetHandwriteFontSize(size float64) {
	clamped := ClampHandwriteFontSize(size)
	c.mu.Lock()
	changed := math.Abs(c.handwriteFontSize-clamped) > 1e-6
	c.handwriteFontSize = clamped
	typing := c.textTyping
	c.mu.Unlock()
	if changed && typing {
		c.requestRepaint(false, true)
	}
}

// TextStyle returns the active quick-type typography style (StyleHandwriting or StylePrint).
func (c *Controller) TextStyle() handwrite.TextStyle {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.textStyle
}

// SetTextStyle updates the quick-type typography style (StyleHandwriting or StylePrint),
// refreshes any active live preview immediately, and notifies OnTextStyleChanged so
// ToolbarState / Settings stay bidirectionally synced.
func (c *Controller) SetTextStyle(st handwrite.TextStyle) {
	norm := handwrite.NormalizeStyle(string(st))
	c.mu.Lock()
	changed := c.textStyle != norm
	c.textStyle = norm
	typing := c.textTyping
	cb := c.onTextStyleChanged
	c.mu.Unlock()

	c.sigMu.Lock()
	sig := c.textStyleSig
	c.sigMu.Unlock()
	if sig != nil {
		sig.Set(norm)
	}
	if changed && cb != nil {
		cb(norm)
	}
	if changed && typing {
		c.requestRepaint(false, true)
	}
}

// IsTypingText reports whether the inline handwritten text quick-type overlay is currently open.
func (c *Controller) IsTypingText() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.textTyping
}

// TextInputContent returns the current text inside the inline handwritten quick-type box.
func (c *Controller) TextInputContent() string {
	c.sigMu.Lock()
	sig := c.textContentSig
	c.sigMu.Unlock()
	if sig == nil {
		return ""
	}
	return sig.Peek()
}

// SetTextInputContent updates the inline handwritten quick-type text content and
// triggers an Active Layer repaint to refresh the live handwritten preview.
func (c *Controller) SetTextInputContent(text string) {
	c.sigMu.Lock()
	sig := c.textContentSig
	c.sigMu.Unlock()
	if sig != nil {
		sig.Set(text)
	}
	c.requestRepaint(false, true)
}

// BeginTextInput opens (or relocates) the inline handwritten quick-type input
// anchored at canvas logical coordinates (anchorX, anchorY).
func (c *Controller) BeginTextInput(anchorX, anchorY float64) {
	if math.IsNaN(anchorX) || math.IsInf(anchorX, 0) {
		anchorX = handwriteEdgeMargin
	}
	if math.IsNaN(anchorY) || math.IsInf(anchorY, 0) {
		anchorY = handwriteEdgeMargin
	}

	c.mu.Lock()
	if c.logicalW > 0 {
		anchorX = clampFloat(anchorX, handwriteEdgeMargin, math.Max(handwriteEdgeMargin, c.logicalW-handwriteEdgeMargin))
	}
	if c.logicalH > 0 {
		anchorY = clampFloat(anchorY, handwriteEdgeMargin, math.Max(handwriteEdgeMargin, c.logicalH-handwriteEdgeMargin))
	}
	c.textSeedSeq++
	seed := c.textSeedSeq*0x9E3779B97F4A7C15 ^
		(uint64(math.Round(anchorX*16)) << 16) ^
		uint64(math.Round(anchorY*16))
	if seed == 0 {
		seed = 1
	}
	c.textAnchor = ink.Vec2{X: anchorX, Y: anchorY}
	c.textSeed = seed
	c.textTyping = true
	c.mu.Unlock()

	c.sigMu.Lock()
	contentSig := c.textContentSig
	anchorSig := c.textAnchorSig
	typingSig := c.textTypingSig
	c.sigMu.Unlock()

	if contentSig != nil {
		contentSig.Set("")
	}
	if anchorSig != nil {
		anchorSig.Set(ink.Vec2{X: anchorX, Y: anchorY})
	}
	if typingSig != nil {
		typingSig.Set(true)
	}

	c.requestRepaint(false, true)
}

// CommitTextInput finalizes the current inline handwritten text into a persistent
// ink.Stroke (Style.Mode == ink.ToolText, NonZero winding), pushes it onto Document,
// incrementally bakes it into the offscreen Static Layer RGBA buffer, closes the
// inline input box, and notifies OnHistoryChanged and OnTextInputEnded.
// Returns true if non-empty handwritten glyph contours were committed.
func (c *Controller) CommitTextInput() bool {
	content := c.TextInputContent()

	c.mu.Lock()
	if !c.textTyping {
		c.mu.Unlock()
		return false
	}
	anchor := c.textAnchor
	fontSize := c.handwriteFontSize
	textStyle := c.textStyle
	seed := c.textSeed
	color := c.color
	now := c.nowLocked()
	onHist := c.onHistoryChanged
	onEnded := c.onTextInputEnded
	c.textTyping = false
	c.mu.Unlock()

	c.sigMu.Lock()
	typingSig := c.textTypingSig
	contentSig := c.textContentSig
	c.sigMu.Unlock()

	if typingSig != nil {
		typingSig.Set(false)
	}
	if contentSig != nil {
		contentSig.Set("")
	}

	committed := false
	if strings.TrimSpace(content) != "" {
		if eng, err := handwrite.DefaultEngine(); err == nil && eng != nil {
			opts := handwrite.DefaultOptions()
			if textStyle == handwrite.StylePrint {
				opts = handwrite.PrintOptions()
			}
			opts.Style = textStyle
			opts.FontSize = fontSize
			opts.Seed = seed
			if rt, err := eng.RenderText(content, anchor.X, anchor.Y, opts); err == nil && rt != nil {
				contours := rt.AllContours()
				if len(contours) > 0 {
					bounds := ink.Rect{
						MinX: rt.BoundsMinX,
						MinY: rt.BoundsMinY,
						MaxX: rt.BoundsMaxX,
						MaxY: rt.BoundsMaxY,
					}
					stStyle := ink.StrokeStyle{
						Color:     color,
						BaseWidth: fontSize,
						Mode:      ink.ToolText,
						Opacity:   1.0,
					}
					meta := &ink.TextAnnotation{
						Content:  content,
						AnchorX:  anchor.X,
						AnchorY:  anchor.Y,
						FontSize: fontSize,
						Seed:     seed,
					}
					if stroke := ink.BuildTextStroke(contours, bounds, stStyle, meta); stroke != nil {
						if !now.IsZero() {
							stroke.CreatedAt = now
							stroke.FinishedAt = now
						}
						c.doc.Push(stroke)
						c.MarkStaticDirty(BakeTextCommit)
						committed = true
					}
				}
			}
		}
	}

	if !committed {
		c.requestRepaint(false, true)
	}
	if committed && onHist != nil {
		onHist(c.doc.CanUndo(), c.doc.CanRedo())
	}
	if onEnded != nil {
		onEnded()
	}
	return committed
}

// CancelTextInput discards the active inline handwritten text draft without
// modifying the Document, closes the inline box, and notifies OnTextInputEnded.
func (c *Controller) CancelTextInput() {
	c.mu.Lock()
	wasTyping := c.textTyping
	c.textTyping = false
	onEnded := c.onTextInputEnded
	c.mu.Unlock()

	c.sigMu.Lock()
	typingSig := c.textTypingSig
	contentSig := c.textContentSig
	c.sigMu.Unlock()

	if typingSig != nil {
		typingSig.Set(false)
	}
	if contentSig != nil {
		contentSig.Set("")
	}

	if wasTyping && onEnded != nil {
		onEnded()
	}
	c.requestRepaint(false, true)
}

// mountTextInputOverlay builds the compact floating deziro-ui inline text input
// box anchored near the clicked canvas coordinate, using MyGo's native IMM32
// IME-compatible TextArea widget so Chinese Pinyin composition, Enter commit,
// Shift+Enter newline, and Esc cancel work seamlessly without focus loss.
func (c *Controller) mountTextInputOverlay(ctx *ui.Context) ui.Element {
	resolveDark := func() bool {
		if th := ctx.Theme(); th != nil {
			return th.Dark
		}
		if c.isDark != nil {
			return c.isDark()
		}
		return false
	}

	dark := resolveDark()
	mode := "light"
	if dark {
		mode = "dark"
	}
	frame := recipesnative.FloatingPanel("mica", mode)
	kit := controls.NewKit(theme.Select(mode), dark).WithCompactControls()
	inputs := patterns.NewInputs(recipesnative.Inputs("mica", mode), "", nil).WithRecipe(&kit)

	computePos := func(anchor ink.Vec2) (left, top float32) {
		c.mu.Lock()
		vw, vh := c.logicalW, c.logicalH
		fontSize := c.handwriteFontSize
		c.mu.Unlock()

		lx := anchor.X
		// Position cleanly below the first line of handwritten preview so the user
		// sees their live calligraphy unobstructed directly at (anchor.X, anchor.Y).
		ly := anchor.Y + fontSize*1.45 + 10.0

		if vw > 0 {
			maxX := math.Max(handwriteEdgeMargin, vw-handwriteCardWidth-handwriteEdgeMargin)
			lx = clampFloat(lx, handwriteEdgeMargin, maxX)
		} else if lx < handwriteEdgeMargin {
			lx = handwriteEdgeMargin
		}

		if vh > 0 {
			maxY := math.Max(handwriteEdgeMargin, vh-handwriteCardEstH-handwriteEdgeMargin)
			if ly > maxY {
				// Near bottom of screen: flip neatly above the anchor line.
				above := anchor.Y - handwriteCardEstH - 12.0
				ly = clampFloat(above, handwriteEdgeMargin, maxY)
			}
		} else if ly < handwriteEdgeMargin {
			ly = handwriteEdgeMargin
		}

		return float32(lx), float32(ly)
	}

	return ui.Box().
		Style(
			style.Position(style.Absolute),
			style.Insets(0),
		).
		PassThrough(true).
		Children(func() {
			ui.Box().
				Style(
					style.Position(style.Absolute),
					style.Width(float32(handwriteCardWidth)),
					style.Dynamic(func() style.Attr {
						left, _ := computePos(c.textAnchorSig.Get())
						return style.Left(left)
					}),
					style.Dynamic(func() style.Attr {
						_, top := computePos(c.textAnchorSig.Get())
						return style.Top(top)
					}),
					style.Shadow(style.BoxShadow{
						Y:      8,
						Blur:   22,
						Spread: -4,
						Color:  style.RGBA(0, 0, 0, 0.24),
					}),
				).
				Children(func() {
					controls.FloatingPanelShade(ctx, frame, func() style.Color {
						if th := ctx.Theme(); th != nil && th.Surface.IsSet() {
							return th.Surface.Alpha(0.95)
						}
						if resolveDark() {
							return style.RGBA(28, 30, 36, 0.95)
						}
						return style.RGBA(250, 250, 252, 0.96)
					}, 10, 8).Children(func() {
						ui.Column().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
							// Keep the native IME TextArea OUTSIDE ui.Dynamic so keystrokes,
							// Pinyin composition, and locale updates never unmount or blur it.
							initLoc := c.peekLocale()
							area := inputs.TextArea(ctx, c.textContentSig, i18n.For(initLoc).HandwriteInputLabel)
							area.
								Lines(1, 4).
								Placeholder(func() string {
									return i18n.For(c.localeSig.Get()).HandwriteInputPlaceholder
								}).
								OnChange(func() {
									c.requestRepaint(false, true)
								}).
								OnSubmit(func() {
									if !area.Composing() {
										c.CommitTextInput()
									}
								}).
								OnTextKey(func(k ui.TextKey) bool {
									if area.Composing() {
										return false
									}
									switch k.Key {
									case ui.KeyEnter:
										if k.Mods == 0 {
											c.CommitTextInput()
											return true
										}
										return false
									case ui.KeyEscape:
										c.CancelTextInput()
										return true
									default:
										return false
									}
								})
							area.
								Key("handwrite-text-input").
								AutoFocus().
								Style(style.Width(style.Fill))

							// Reactive localized hint, live Handwriting/Print style switcher, and
							// compact action buttons (sibling to TextArea so switching style never
							// unmounts or interrupts IME composition).
							ui.Dynamic(func() {
								loc := c.localeSig.Get()
								curStyle := handwrite.NormalizeStyle(string(c.textStyleSig.Get()))
								str := i18n.For(loc)
								curDark := resolveDark()
								curMode := "light"
								if curDark {
									curMode = "dark"
								}
								btnKit := controls.NewKit(theme.Select(curMode), curDark).WithCompactControls()

								ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
									ui.Text(str.HandwriteInputHint).Style(
										style.FontSize(10),
										style.TextColor(style.Palette.TextMuted),
									)
									ui.Row().
										Style(
											style.Width(style.Fill),
											style.Align(style.Center),
											style.Justify(style.SpaceBetween),
											style.Gap(8),
										).
										Children(func() {
											// Live Handwriting / Print style switcher pills.
											ui.Row().
												Role(ui.RoleGroup).
												Label(str.TextFontStyleLabel).
												Style(style.Align(style.Center), style.Gap(4)).
												Children(func() {
													btnKit.Button(ctx, controls.ButtonOptions{
														Label:   str.TextStyleHandwritingLabel,
														Primary: curStyle == handwrite.StyleHandwriting,
													}).
														Key("handwrite-style-handwriting").
														Role(ui.RoleToggleButton).
														Checked(curStyle == handwrite.StyleHandwriting).
														OnClick(func() {
															c.SetTextStyle(handwrite.StyleHandwriting)
															area.Focus()
														})
													btnKit.Button(ctx, controls.ButtonOptions{
														Label:   str.TextStylePrintLabel,
														Primary: curStyle == handwrite.StylePrint,
													}).
														Key("handwrite-style-print").
														Role(ui.RoleToggleButton).
														Checked(curStyle == handwrite.StylePrint).
														OnClick(func() {
															c.SetTextStyle(handwrite.StylePrint)
															area.Focus()
														})
												})

											// Commit / Cancel action buttons.
											ui.Row().
												Style(style.Align(style.Center), style.Gap(6)).
												Children(func() {
													btnKit.Button(ctx, controls.ButtonOptions{
														Label:   str.ZoomBoxCommitLabel,
														Primary: true,
													}).Key("handwrite-commit").OnClick(func() {
														c.CommitTextInput()
													})
													btnKit.Button(ctx, controls.ButtonOptions{
														Label: str.ZoomBoxCloseLabel,
													}).Key("handwrite-cancel").OnClick(func() {
														c.CancelTextInput()
													})
												})
										})
								})
							})
						})
					})
				})
		})
}

// drawHandwritePreview paints the live handwritten quick-type preview directly
// at (anchorX, anchorY) on the Active Layer using our exact NonZero analytical
// RGBA rasterizer into a compact cached scratch bitmap (zero MaskAtlas usage,
// 100% pixel-identical to the final baked Static Layer stroke).
func (c *Controller) drawHandwritePreview(p *ui.Painter, scale float64) {
	c.mu.Lock()
	typing := c.textTyping
	anchor := c.textAnchor
	fontSize := c.handwriteFontSize
	textStyle := c.textStyle
	color := c.color
	seed := c.textSeed
	c.mu.Unlock()

	if !typing {
		return
	}

	if scale <= 0 {
		scale = 1.0
	}

	// Draw crisp anchor insertion bar so the presenter always sees where text lands.
	caretX := float32(anchor.X) - 2
	caretY := float32(anchor.Y) + 2
	caretH := float32(math.Max(fontSize, 16))
	caretCol := inkColorToStyle(color, 0.72)
	p.Line(caretX, caretY, caretX, caretY+caretH, 2.0, caretCol)

	content := c.TextInputContent()
	if strings.TrimSpace(content) == "" {
		return
	}

	key := textPreviewCacheKey{
		text:     content,
		style:    textStyle,
		anchorX:  anchor.X,
		anchorY:  anchor.Y,
		fontSize: fontSize,
		color:    color,
		seed:     seed,
		scale:    scale,
	}

	if c.textPreviewBitmap == nil || c.textPreviewKey != key {
		c.textPreviewKey = key
		eng, err := handwrite.DefaultEngine()
		if err != nil || eng == nil {
			c.textPreviewBitmap = nil
			return
		}
		opts := handwrite.DefaultOptions()
		if textStyle == handwrite.StylePrint {
			opts = handwrite.PrintOptions()
		}
		opts.Style = textStyle
		opts.FontSize = fontSize
		opts.Seed = seed
		rt, err := eng.RenderText(content, anchor.X, anchor.Y, opts)
		if err != nil || rt == nil {
			c.textPreviewBitmap = nil
			return
		}
		contours := rt.AllContours()
		if len(contours) == 0 {
			c.textPreviewBitmap = nil
			return
		}

		const pad = 2.0
		originX := math.Floor(rt.BoundsMinX - pad)
		originY := math.Floor(rt.BoundsMinY - pad)
		logicalW := math.Ceil(rt.BoundsMaxX+pad) - originX
		logicalH := math.Ceil(rt.BoundsMaxY+pad) - originY
		if logicalW <= 0 || logicalH <= 0 {
			c.textPreviewBitmap = nil
			return
		}

		pw, ph := PhysicalSize(logicalW, logicalH, scale)
		recreated := false
		if c.textPreviewImg == nil || c.textPreviewImg.Bounds().Dx() != pw || c.textPreviewImg.Bounds().Dy() != ph {
			c.textPreviewImg = image.NewRGBA(image.Rect(0, 0, pw, ph))
			recreated = true
		} else {
			clear(c.textPreviewImg.Pix)
		}

		c.textPreviewRaster.rasterizeContours(c.textPreviewImg, contours, color, scale, 0.92, false, originX, originY)
		if c.textPreviewBitmap == nil || recreated {
			c.textPreviewBitmap = ui.NewBitmap(c.textPreviewImg)
		} else {
			c.textPreviewBitmap.Update(c.textPreviewImg)
		}
		c.textPreviewRect = ui.Rect{
			X: float32(originX),
			Y: float32(originY),
			W: float32(logicalW),
			H: float32(logicalH),
		}
	}

	if c.textPreviewBitmap != nil {
		p.Image(c.textPreviewBitmap, c.textPreviewRect, ui.FillBox)
	}
}

func (c *Controller) peekLocale() i18n.Locale {
	c.sigMu.Lock()
	sig := c.localeSig
	c.sigMu.Unlock()
	if sig != nil {
		return sig.Peek()
	}
	return i18n.DefaultLocale
}

func (c *Controller) nowLocked() time.Time {
	if c.nowFunc != nil {
		return c.nowFunc()
	}
	return time.Now()
}
