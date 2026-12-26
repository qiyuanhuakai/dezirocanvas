package practice

import (
	"fmt"
	"strconv"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/dezirocanvas/internal/canvas"
	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
)

var (
	navy   = style.RGB(25, 43, 68)
	muted  = style.RGB(78, 96, 121)
	accent = style.RGB(31, 86, 193)
	faint  = style.RGB(227, 237, 254)
	frame  = style.RGB(209, 219, 232)
	paper  = style.RGB(255, 255, 255)
	desk   = style.RGB(244, 247, 251)
)

// Board owns only the current drawing and anonymous aggregate rows.
// The regular presentation overlay never instantiates a Board.
type Board struct {
	References *ink.StrokeReferences
	page       *ui.Signal[int]
	current    *canvas.Controller
	rows       []result
	reverse    bool
	copyTable  func(string) error
}

func New(copyTable func(string) error) *Board {
	return &Board{page: ui.NewSignal(0), copyTable: copyTable}
}

func (b *Board) Blur() {
	if b.current != nil {
		b.current.HandleFocusLost()
	}
}

func (b *Board) Mount(ctx *ui.Context) {
	ui.Column().Style(style.Size(style.Fill, style.Fill), style.Padding(24, 32), style.Gap(18), style.Background(desk)).
		Children(func() {
			ui.DynamicOn(b.page.Get, func(index int) {
				if index == trials {
					b.current = nil
					b.summary()
					return
				}
				b.exercise(ctx, index)
			})
		})
}

func caption(text string, size float32, color style.Color) ui.Element {
	return ui.Text(text).Style(style.FontSize(size), style.TextColor(color))
}

func row(gap float32) ui.Element {
	return ui.Row().Style(style.Gap(gap), style.Align(style.Center))
}

func button(label string, primary bool, click func()) ui.Element {
	bg, fg, border := paper, navy, frame
	if primary {
		bg, fg, border = accent, paper, accent
	}
	return ui.ButtonBase().Label(label).OnClick(click).Style(
		style.Height(36), style.MinWidth(36), style.Radius(8), style.PaddingX(11),
		style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
		style.BorderWidth(1), style.BorderColor(border), style.Background(bg),
		style.Hover(style.BorderColor(accent)), style.Pressed(style.Opacity(0.76)),
		style.Disabled(style.Opacity(0.42), style.Cursor(style.CursorDefault)),
	).Children(func() { caption(label, 14, fg).Style(style.FontWeight(550)).PassThrough(true) })
}

func (b *Board) exercise(ctx *ui.Context, index int) {
	r := trial(index, b.reverse)
	state := ui.NewSignal(attempt{result: r})
	off := false
	var c *canvas.Controller
	var rewriting bool
	// Keep exactly the same ordinary mouse, geometry, pen width and
	// display for both conditions. Only transfer inference changes.
	c = canvas.NewController(canvas.Config{
		References: b.References,
		Mode:       ink.ToolPen, Color: ink.RGB(24, 48, 83), BaseWidth: 3.5, UniformPen: true,
		PredictionEnabled: &off, BeautifyEnabled: &off, SniperSlowdown: &off, ContinuousMode: r.continuous,
		OnHistoryChanged: func(_, _ bool) {
			a := state.Peek()
			a.observe(c.Document().Strokes(), time.Now(), rewriting)
			state.Set(a)
		},
	})
	b.current = c
	row(10).Style(style.Width(style.Fill)).Children(func() {
		caption("鼠标试写对照", 20, navy).Style(style.FontWeight(650), style.Grow(1))
		for i := range trials {
			color := frame
			if i <= index {
				color = accent
			}
			ui.Box().Style(style.Size(17, 5), style.Radius(3), style.Background(color))
		}
		caption(fmt.Sprintf("%02d / %d", index+1, trials), 14, muted)
	})
	row(24).Style(style.Width(style.Fill), style.Height(92)).Children(func() {
		ui.Column().Style(style.Gap(8), style.Grow(1)).Children(func() {
			caption(r.mode(), 17, accent).Style(style.FontWeight(650))
			hint := "按住左键写一笔，松开后再移向下一笔。"
			if r.continuous {
				hint = "按住左键连续写。松开后，右键点多余的线或缺口。"
			}
			caption(hint, 14, muted)
		})
		row(14).Style(style.PaddingRight(16)).Children(func() {
			caption("请写", 14, muted)
			caption(r.prompt, 36, navy).Style(style.FontWeight(600))
		})
	})

	ui.ZStack().Style(style.Width(style.Fill), style.Grow(1), style.Radius(13), style.Overflow(style.Clip),
		style.Background(paper), style.BorderColor(frame), style.BorderWidth(1)).Children(func() {
		ui.Box().Style(style.Size(style.Fill, style.Fill)).PassThrough(true).Draw(guides)
		c.Mount(ctx)
	})
	row(10).Style(style.Width(style.Fill)).Children(func() {
		ui.Text(func() string {
			a := state.Get()
			if a.presses == 0 {
				return "在方格内书写，第一次按下左键开始计时。"
			}
			return fmt.Sprintf("%.2f 秒     按下 %d 次     重写 %d 次     撤销与改线 %d 次", a.elapsed.Seconds(), a.presses, a.rewrites, a.edits)
		}).Style(style.FontSize(14), style.TextColor(muted), style.Grow(1))
		empty := func() bool { return state.Get().visible == 0 }
		button("撤销", false, func() {
			a := state.Peek()
			if a.visible == 0 || c.IsDrawing() {
				return
			}
			c.Undo()
		}).Disabled(empty)
		button("重写", false, func() {
			a := state.Peek()
			if a.visible == 0 || c.IsDrawing() {
				return
			}
			rewriting = true
			c.Clear()
			rewriting = false
		}).Disabled(empty)
	})
	ui.Box().Style(style.Size(style.Fill, 1), style.Background(frame))
	row(10).Style(style.Width(style.Fill)).Children(func() {
		caption("自评", 14, muted)
		choice := func(label string, selected func(attempt) bool, apply func(*attempt)) {
			on := func() bool { return selected(state.Get()) }
			button(label, false, func() {
				a := state.Peek()
				if a.visible > 0 {
					apply(&a)
					state.Set(a)
				}
			}).Role(ui.RoleToggleButton).Checked(on).Disabled(func() bool { return state.Get().visible == 0 }).
				Style(style.Dynamic(func() style.Attr {
					if on() {
						return style.Background(faint)
					}
					return style.Background(paper)
				}), style.Dynamic(func() style.Attr {
					if on() {
						return style.BorderColor(accent)
					}
					return style.BorderColor(frame)
				}))
		}
		choice("可辨", func(a attempt) bool { return a.legible == 1 }, func(a *attempt) { a.legible = 1 })
		choice("难辨", func(a attempt) bool { return a.legible == -1 }, func(a *attempt) { a.legible = -1 })
		caption("跟手感", 14, muted).Style(style.PaddingLeft(18))
		for i := 1; i <= 5; i++ {
			choice(strconv.Itoa(i), func(a attempt) bool { return a.feel == i }, func(a *attempt) { a.feel = i })
		}
		caption("5 最好", 13, muted).Style(style.Grow(1))
		next := "下一题"
		if index == trials-1 {
			next = "查看对照"
		}
		button(next, true, func() {
			a := state.Peek()
			if !a.ready() || c.IsDrawing() || index != b.page.Peek() {
				return
			}
			b.rows = append(b.rows, a.result)
			b.page.Set(index + 1)
		}).Disabled(func() bool { return !state.Get().ready() })
	})
}

func guides(p *ui.Painter, r ui.Rect) {
	const gap float32 = 72
	color := style.RGB(232, 238, 246)
	for x := r.X + r.W/2; x < r.X+r.W; x += gap {
		p.Line(x, r.Y, x, r.Y+r.H, 1, color)
		left := 2*r.X + r.W - x
		if left < x {
			p.Line(left, r.Y, left, r.Y+r.H, 1, color)
		}
	}
	for y := r.Y + r.H/2; y < r.Y+r.H; y += gap {
		p.Line(r.X, y, r.X+r.W, y, 1, color)
		top := 2*r.Y + r.H - y
		if top < y {
			p.Line(r.X, top, r.X+r.W, top, 1, color)
		}
	}
}
