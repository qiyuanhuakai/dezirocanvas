package ui

import (
	"math"
	"time"

	"github.com/egoist/mygo/style"
	mygoui "github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/dezirocanvas/internal/i18n"
	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
)

// The writing controls follow the floating toolbar without making it
// wider. Leave the rest of the transparent host available to the pen.
func (tb *Toolbar) renderWritingTools(c *mygoui.Context) {
	s := tb.state
	mygoui.Dynamic(func() {
		if !s.ContinuousMode.Get() || s.Mode.Get() != ink.ToolPen || s.SettingsOpen.Get() || s.PaletteOpen.Get() {
			return
		}
		loc := s.Locale.Get()
		str := i18n.For(loc)
		compact := c.Size().Get().Width < 680
		width := float32(624)
		if loc == i18n.LocaleZhCN {
			width = 556
		}
		if loc == i18n.LocaleEo {
			width = 662
		}
		if compact {
			width = 332
			if loc == i18n.LocaleEo {
				width = 380
			}
		}
		card := func(width, height, extra float32) mygoui.Element {
			el := mygoui.Row().PassThrough(false).Style(
				style.Position(style.Absolute), style.Align(style.Center), style.Justify(style.Center),
				style.Height(height), style.Gap(5), style.PaddingX(6),
				style.Opacity(s.ToolbarOpacity),
				style.Dynamic(func() style.Attr {
					sz, offset := c.Size().Get(), s.ToolbarOffset.Get()
					w := min(width, sz.Width-12)
					x := clampFloat32((sz.Width-w)/2+offset.X, 6, sz.Width-w-6)
					y := DefaultDockMargin + offset.Y
					if y+54+44+144 > sz.Height && y > sz.Height/2 {
						y -= height + 6 + extra
					} else {
						y += 54 + extra
					}
					return style.Of(style.Width(w), style.Left(x), style.Top(clampFloat32(y, 4, max(4, sz.Height-height-4))))
				}),
			)
			return tb.theme.PaintSurfaceCard(c, el, style.BoxShadow{Y: 3, Blur: 12, Color: style.RGBA(0, 0, 0, .14)})
		}
		button := func(key, label, hint string, active func() bool, click func()) mygoui.Element {
			btn := mygoui.ButtonBase().Key(key).Label(label).Tooltip(hint).FocusRing(true).OnClick(click).
				Style(style.Height(27), style.PaddingX(9), style.Align(style.Center), style.Justify(style.Center),
					style.Cursor(style.CursorPointer), tb.theme.ActionButtonPaint(c, active),
					style.Disabled(style.Opacity(.45), style.Cursor(style.CursorDefault)))
			btn.Children(func() {
				mygoui.Text(label).Style(style.FontSize(13), style.FontWeight(550)).PassThrough(true)
			})
			if active != nil {
				btn.Role(mygoui.RoleToggleButton).Checked(active)
			}
			return btn
		}
		card(width, 39, 0).Key("writing-tools").Label(str.ContinuousLabel).Children(func() {
			selectManual := func(v bool) {
				s.ManualTransfers.Set(v)
				if tb.cb.OnManualTransfersChange != nil {
					tb.cb.OnManualTransfersChange(v)
				}
			}
			button("writing-auto", str.WritingAutomatic, str.WritingAutoHint, func() bool { return !s.ManualTransfers.Get() }, func() { selectManual(false) })
			button("writing-manual", str.WritingManual, str.WritingManualHint, s.ManualTransfers.Get, func() { selectManual(true) })
			if !compact {
				mygoui.Text(str.WritingHint).Style(style.FontSize(13), style.PaddingX(3), style.TextColor(style.Palette.Text)).PassThrough(true)
			}
			button("writing-restore", str.WritingRestore, str.WritingRestoreHint, nil, func() {
				if tb.cb.OnRestoreTransfers != nil {
					tb.cb.OnRestoreTransfers()
				}
			}).Disabled(func() bool { return !s.CanRestore.Get() || s.IsDrawing.Get() })
			button("writing-demo", str.WritingDemo, str.ContinuousTooltip, s.WritingDemo.Get, func() { s.WritingDemo.Set(!s.WritingDemo.Peek()) })
		})
		mygoui.Dynamic(func() {
			if !s.WritingDemo.Get() {
				return
			}
			card(508, 138, 45).Key("writing-guide").Label(str.WritingDemoTitle).Children(func() {
				var start time.Time
				mygoui.Box().Style(style.Size(112, 112), style.Radius(9), style.Background(style.RGB(246, 249, 255))).
					PassThrough(true).Draw(func(p *mygoui.Painter, r mygoui.Rect) {
					if start.IsZero() {
						start = p.Now()
					}
					drawWritingDemo(p, r, p.Now().Sub(start))
				})
				mygoui.Column().Style(style.PaddingX(9), style.Gap(5)).Children(func() {
					mygoui.Text(str.WritingDemoTitle).Style(style.FontSize(15), style.FontWeight(650), style.TextColor(style.Palette.Text))
					for _, line := range []string{str.WritingDemoMove, str.WritingDemoLift, str.WritingDemoFix, str.WritingDemoDrag} {
						mygoui.Text(line).Style(style.FontSize(13), style.TextColor(style.Palette.Text))
					}
				})
			})
		})
	})
}

// One pointer stays down through all five runs. After release the two
// dashed returns disappear together. The static view also shows directions.
func drawWritingDemo(p *mygoui.Painter, r mygoui.Rect, elapsed time.Duration) {
	reduce := p.ReduceMotion()
	progress := float32(math.Mod(elapsed.Seconds(), 5.1) / .75)
	if reduce {
		progress = 5
	} else {
		p.RepaintAfter(time.Second / 30)
	}
	blue, orange := style.RGB(29, 85, 188), style.RGB(211, 95, 18)
	path := [6]mygoui.Point{{X: 25, Y: 25}, {X: 86, Y: 23}, {X: 32, Y: 55}, {X: 80, Y: 53}, {X: 14, Y: 89}, {X: 98, Y: 86}}
	for i, a := range path[:5] {
		u := min(1, max(0, progress-float32(i)))
		if u <= 0 {
			break
		}
		b := path[i+1]
		point := func(t float32) (float32, float32) { return r.X + a.X + t*(b.X-a.X), r.Y + a.Y + t*(b.Y-a.Y) }
		col := blue
		if i%2 == 0 {
			x, y := point(0)
			xx, yy := point(u)
			p.Line(x, y, xx, yy, 4, blue)
		} else {
			col = orange
			if progress <= 5 {
				for j := float32(0); j < u; j += .14 {
					x, y := point(j)
					xx, yy := point(min(u, j+.08))
					p.Line(x, y, xx, yy, 1.9, orange)
				}
			}
		}
		x, y := point(u)
		if u < 1 {
			p.Fill(mygoui.Rect{X: x - 9, Y: y - 9, W: 18, H: 18}, col.Alpha(.22), 9)
			p.Fill(mygoui.Rect{X: x - 4, Y: y - 4, W: 8, H: 8}, col, 4)
			return
		}
		if i%2 == 1 && progress <= 5 {
			p.Line(x, y, x+4, y-7, 1.8, col)
			p.Line(x, y, x+8, y+1, 1.8, col)
		}
	}
}
