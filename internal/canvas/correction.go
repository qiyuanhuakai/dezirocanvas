package canvas

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
)

// The secondary button edits the original path. The user's first click
// on a visible, misplaced connector can also restore its missing neighbour.
type correctionPointer struct {
	from, to    ink.Vec2
	hover, down bool
}

func (c *correctionPointer) step(kind ui.PointerEventKind, x, y float64, button int, enabled bool) (apply bool) {
	if !enabled || kind == ui.PointerCancel {
		*c = correctionPointer{}
		return false
	}
	p := ink.Vec2{X: x, Y: y}
	switch kind {
	case ui.PointerPress:
		c.down = button == 1
		c.hover = c.down
		c.from, c.to = p, p
	case ui.PointerMove:
		c.hover = true
		c.to = p
		if !c.down {
			c.from = p
		}
	case ui.PointerRelease:
		apply = c.down && button == 1
		c.to = p
		c.hover, c.down = false, false
	}
	return apply
}

func (c correctionPointer) rangeAt(scale float64) (ink.Vec2, ink.Vec2, float64) {
	from, to := c.from, c.to
	// Allow a small amount of motion in a right click.
	if from.DistSq(to) < 25 {
		to = from
	}
	return from.Scale(1 / scale), to.Scale(1 / scale), math.Max(2, 7/scale)
}

func (c *Controller) SetManualTransfers(manual bool) {
	c.mu.Lock()
	c.manualTransfers = manual
	c.mu.Unlock()
}

func (c *Controller) CanRestoreLastTransfers() bool {
	z := c.zoom
	z.mu.Lock()
	if z.open && len(z.edits) > 0 {
		can := ink.CanRestoreLastTransfers(z.pendingStrokes)
		z.mu.Unlock()
		return can
	}
	z.mu.Unlock()
	return c.doc.CanRestoreLastTransfers()
}

// RestoreLastTransfers fills all the gaps in the latest press. The edit
// remains a single undoable operation, including in the pending zoom batch.
func (c *Controller) RestoreLastTransfers() bool {
	if c.IsDrawing() || c.zoom.IsDrawing() || c.Mode() != ink.ToolPen {
		return false
	}
	if local, _, _ := c.zoom.history(); local {
		return c.zoom.editPending(ink.RestoreLastTransfers)
	}
	if !c.doc.RestoreLastTransfers() {
		return false
	}
	c.MarkStaticDirty(BakeCorrection)
	c.notifyHistoryChanged()
	return true
}

// Draw only a reversible overlay. Visible strokes underneath never change
// until button-up. The minus / plus signs work independently of colour.
func drawCorrection(p *ui.Painter, edit *ink.TransferEdit, pointer correctionPointer, scale float64) {
	if edit == nil {
		if pointer.down && pointer.from.DistSq(pointer.to) >= 25 {
			p.Line(float32(pointer.from.X), float32(pointer.from.Y), float32(pointer.to.X), float32(pointer.to.Y), 1.5, style.RGBA(120, 133, 158, .75))
		}
		return
	}
	orange := style.RGB(226, 89, 15)
	teal := style.RGB(0, 135, 122)
	white := style.RGB(255, 255, 255)
	circle := func(x, y, r float32, col style.Color) {
		p.Fill(ui.Rect{X: x - r, Y: y - r, W: 2 * r, H: 2 * r}, col, r)
	}
	edit.Marks(func(pts []ink.RawPoint, join bool) {
		color := orange
		if join {
			color = teal
		}
		for i := 1; i < len(pts); i++ {
			a, b := pts[i-1], pts[i]
			p.Line(float32(a.X*scale), float32(a.Y*scale), float32(b.X*scale), float32(b.Y*scale), 3, color.Alpha(.9))
		}
		for _, at := range []ink.RawPoint{pts[0], pts[len(pts)-1]} {
			x, y := float32(at.X*scale), float32(at.Y*scale)
			circle(x, y, 3.5, white)
			circle(x, y, 2.5, color)
		}
	})
	x, y := float32(pointer.to.X)+13, float32(pointer.to.Y)-13
	if y < 9 {
		y += 26
	}
	color := orange
	if edit.Join {
		color = teal
	}
	circle(x, y, 8, white)
	circle(x, y, 7, color)
	p.Line(x-3.5, y, x+3.5, y, 1.7, white)
	if edit.Join {
		p.Line(x, y-3.5, x, y+3.5, 1.7, white)
	}
}
