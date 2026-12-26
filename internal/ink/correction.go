package ink

import (
	"math"
	"slices"
)

// TransferEdit is an immutable preview over captured samples. The same
// selection is used for feedback, hit testing and the subsequent edit.
type TransferEdit struct {
	Index  int
	Stroke *Stroke
	Link   Transfer
	Join   bool
}

func (e *TransferEdit) replaces(t Transfer) bool {
	return e.Link.From <= t.To && e.Link.To >= t.From
}

// Marks enumerates the exact changes, including a previous gap that will
// be filled when the user picks the neighbouring, still-visible return.
func (e *TransferEdit) Marks(draw func([]RawPoint, bool)) {
	if e == nil {
		return
	}
	s := e.Stroke
	if !e.Join {
		for _, t := range s.Transfers {
			if e.replaces(t) && t.Confirmed && !t.Restored {
				draw(s.Points[t.From:t.To+1], true)
			}
		}
	}
	draw(s.Points[e.Link.From:e.Link.To+1], e.Join)
}

// FindTransfer selects a connection by proximity, not by whether it was
// previously classified as a gap. A drag specifies both endpoints even
// if neither endpoint was detected as a corner.
func FindTransfer(strokes []*Stroke, from, to Vec2, radius float64) *TransferEdit {
	if !isFinite(from.X) || !isFinite(from.Y) || !isFinite(to.X) || !isFinite(to.Y) || !isFinite(radius) || radius <= 0 {
		return nil
	}
	drag := from != to
	best := radius * radius
	var picked *TransferEdit
	for i := len(strokes) - 1; i >= 0; i-- {
		s := strokes[i]
		if s == nil || s.Style.Mode != ToolPen || !s.Style.Continuous || s.SnappedShape != nil || len(s.Points) < 4 {
			continue
		}
		points := s.Points
		selectLink := func(t Transfer, dist float64, join bool) {
			if dist >= best {
				return
			}
			best = dist
			picked = &TransferEdit{Index: i, Stroke: s, Link: t, Join: join}
		}
		if drag {
			t, d := dragInterval(points, from, to, radius)
			if t.To > t.From {
				// An explicit drag always defines a cut, including a
				// replacement for a partially overlapping inferred gap.
				selectLink(t, d, false)
			}
			continue
		}
		distance := func(t Transfer) float64 {
			d := math.Inf(1)
			for k := t.From; k < t.To; k++ {
				d = math.Min(d, distSqPointToSegment(from, points[k].Vec2(), points[k+1].Vec2()))
			}
			return d
		}
		for _, t := range s.Transfers {
			selectLink(t, distance(t), t.Confirmed && !t.Restored)
		}
		if best == 0 || !s.Bounds.IntersectsCircle(from.X, from.Y, radius) {
			continue
		}
		path := motionPath(points)
		if len(path) < 4 {
			continue
		}
		knots := correctionLandmarks(path, s.Transfers)
		for k := 1; k+2 < len(knots); k++ {
			a, b := path[knots[k]], path[knots[k+1]]
			if b.arc-a.arc < 2 {
				continue
			}
			t := Transfer{From: a.index, To: b.index, Confirmed: true}
			d := distance(t)
			if d >= best {
				continue
			}
			// A visible adjacent return may replace a wrong cut, but a
			// click inside an existing link always acts on that entire link.
			if slices.ContainsFunc(s.Transfers, func(old Transfer) bool {
				return t.From < old.To && t.To > old.From
			}) {
				continue
			}
			selectLink(t, d, false)
		}
	}
	return picked
}

// Uneven pointer delivery can split a straight connector into many
// short speed intervals. A click selects the visible line between turns,
// even when it lands exactly on one of those intervals' endpoints.
// Keep the boundaries of an existing cut so a neighbour can replace it.
func correctionLandmarks(path []motionPoint, links []Transfer) []int {
	knots := gestureLandmarks(path, motionBreaks(path))
	out := knots[:1]
	link := 0
	for k := 1; k+1 < len(knots); k++ {
		a, p, b := path[out[len(out)-1]], path[knots[k]], path[knots[k+1]]
		for link < len(links) && links[link].To < p.index {
			link++
		}
		boundary := link < len(links) && (links[link].From == p.index || links[link].To == p.index)
		if !boundary && p.hold < transferPause && p.pos.Sub(a.pos).Norm().Dot(b.pos.Sub(p.pos).Norm()) > .96 &&
			distSqPointToSegment(p.pos, a.pos, b.pos) < 1.44 {
			continue
		}
		out = append(out, knots[k])
	}
	return append(out, knots[len(knots)-1])
}

func dragInterval(points []RawPoint, a, b Vec2, radius float64) (Transfer, float64) {
	closest := func(p Vec2) (int, float64) {
		index, dist := -1, radius*radius
		for i, q := range points {
			if d := q.Vec2().DistSq(p); d < dist {
				index, dist = i, d
			}
		}
		return index, dist
	}
	i, di := closest(a)
	j, dj := closest(b)
	if i > j {
		i, j = j, i
	}
	last := len(points) - 1
	if i <= 0 || i == j || j >= last || points[i].Vec2().Dist(points[j].Vec2()) < 2 ||
		points[i].Vec2() == points[0].Vec2() || points[j].Vec2() == points[last].Vec2() {
		return Transfer{}, 0
	}
	return Transfer{From: i, To: j, Confirmed: true}, math.Max(di, dj)
}

// EditTransfer replaces conflicting gaps in the same history operation.
// In particular the user need not locate an invisible segment first.
func EditTransfer(strokes []*Stroke, from, to Vec2, radius float64) (int, *Stroke) {
	edit := FindTransfer(strokes, from, to, radius)
	if edit == nil {
		return -1, nil
	}
	out := edit.Stroke.Clone()
	link := edit.Link
	link.Confirmed, link.Restored = true, edit.Join
	out.Transfers = slices.DeleteFunc(out.Transfers, edit.replaces)
	j, _ := slices.BinarySearchFunc(out.Transfers, link, func(a, b Transfer) int { return a.From - b.From })
	out.Transfers = slices.Insert(out.Transfers, j, link)
	out.renderContinuous(true)
	return edit.Index, out
}

func ToggleTransferAt(strokes []*Stroke, p Vec2, radius float64) (int, *Stroke) {
	return EditTransfer(strokes, p, p, radius)
}

func (d *Document) ToggleTransferAt(p Vec2, radius float64) bool {
	return d.EditTransfer(p, p, radius)
}

func (d *Document) EditTransfer(from, to Vec2, radius float64) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.replaceGestureLocked(EditTransfer(d.strokes, from, to, radius))
}

func (d *Document) FindTransfer(from, to Vec2, radius float64) *TransferEdit {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return FindTransfer(d.strokes, from, to, radius)
}

// Only offer to restore the most recent press, never an older hidden stroke.
func CanRestoreLastTransfers(strokes []*Stroke) bool {
	i := len(strokes) - 1
	return i >= 0 && strokes[i] != nil && strokes[i].Style.Continuous &&
		slices.ContainsFunc(strokes[i].Transfers, func(x Transfer) bool { return x.Confirmed && !x.Restored })
}

func (d *Document) CanRestoreLastTransfers() bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return CanRestoreLastTransfers(d.strokes)
}

func RestoreLastTransfers(strokes []*Stroke) (int, *Stroke) {
	if !CanRestoreLastTransfers(strokes) {
		return -1, nil
	}
	i := len(strokes) - 1
	out := strokes[i].Clone()
	for j := range out.Transfers {
		out.Transfers[j].Restored = true
	}
	out.renderContinuous(true)
	return i, out
}

func (d *Document) RestoreLastTransfers() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.replaceGestureLocked(RestoreLastTransfers(d.strokes))
}
