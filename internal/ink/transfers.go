package ink

import (
	"math"
	"slices"
)

// renderContinuous constructs true round/tapered ends on both sides of a
// hidden connection. There is deliberately no full underlying polygon for
// erasing, baking or hit-testing to accidentally fill across the gap.
func (s *Stroke) renderContinuous(complete bool) bool {
	adjusted := false
	s.Outline, s.SubStrokes = nil, nil
	s.Bounds = EmptyRect()
	style := s.Style
	style.Continuous, style.LigatureEnabled = false, false
	write := func(pts []RawPoint, finished bool) [][2]float64 {
		center := reconstruct(pts, style, complete && style.BeautifyEnabled)
		if s.Straightened && straightenRun(center, pts, style.BaseWidth) {
			adjusted = true
		}
		return GenerateStrokeOutlineWithOptions(center, style, finished)
	}
	start := 0
	for _, link := range s.Transfers {
		if link.Restored {
			continue
		}
		outline := write(s.Points[start:link.From+1], true)
		s.SubStrokes = append(s.SubStrokes, StrokeSegment{Outline: outline, AlphaScale: 1})
		if !complete || !link.Confirmed {
			thread := style
			thread.Thinning, thread.StartTaper, thread.EndTaper = 0, 0, 0
			thread.BaseWidth = math.Max(0.7, style.BaseWidth*0.22)
			outline = GenerateStrokeOutline(s.Points[link.From:link.To+1], thread)
			s.SubStrokes = append(s.SubStrokes, StrokeSegment{Outline: outline, AlphaScale: 0.18})
		}
		start = link.To
	}
	if start == 0 {
		s.Outline = write(s.Points, complete)
	} else if complete || start+1 < len(s.Points) {
		s.SubStrokes = append(s.SubStrokes, StrokeSegment{Outline: write(s.Points[start:], complete), AlphaScale: 1})
	}
	ensureStrokeBounds(s)
	s.Straightened = adjusted
	return adjusted
}

// ToggleTransferAt restores an inferred lift, or splits an overlooked
// connection. Only the interior run between two landmarks is eligible for
// a new gap. Never trim either end or cut ordinary pen strokes.
func ToggleTransferAt(strokes []*Stroke, p Vec2, radius float64) (int, *Stroke) {
	if !isFinite(p.X) || !isFinite(p.Y) || !isFinite(radius) || radius <= 0 {
		return -1, nil
	}
	si, ti := -1, -1
	best := radius * radius
	var added Transfer
	consider := func(i, j int, link Transfer) {
		pts := strokes[i].Points
		for k := link.From; k < link.To; k++ {
			dist := distSqPointToSegment(p, pts[k].Vec2(), pts[k+1].Vec2())
			if dist < best {
				si, ti, best, added = i, j, dist, link
			}
		}
	}
	// Existing decisions take priority so an almost invisible gap can
	// still be targeted at an intersection.
	for i := len(strokes) - 1; i >= 0; i-- {
		s := strokes[i]
		if s == nil || !s.Style.Continuous || s.Style.Mode != ToolPen || s.SnappedShape != nil {
			continue
		}
		for j, link := range s.Transfers {
			consider(i, j, link)
		}
	}
	if si < 0 {
		for i := len(strokes) - 1; i >= 0; i-- {
			s := strokes[i]
			if s == nil || !s.Style.Continuous || s.Style.Mode != ToolPen || s.SnappedShape != nil ||
				!s.Bounds.IntersectsCircle(p.X, p.Y, radius) {
				continue
			}
			path := motionPath(s.Points)
			if len(path) < 4 {
				continue
			}
			knots := motionBreaks(path)
			for k := 1; k+2 < len(knots); k++ {
				a, b := path[knots[k]], path[knots[k+1]]
				link := Transfer{From: a.index, To: b.index, Confirmed: true}
				overlaps := slices.ContainsFunc(s.Transfers, func(existing Transfer) bool {
					return link.From <= existing.To && link.To >= existing.From
				})
				if !overlaps {
					consider(i, -1, link)
				}
			}
		}
	}
	if si < 0 {
		return -1, nil
	}
	out := strokes[si].Clone()
	if ti < 0 {
		j, _ := slices.BinarySearchFunc(out.Transfers, added, func(a, b Transfer) int { return a.From - b.From })
		out.Transfers = slices.Insert(out.Transfers, j, added)
	} else if !out.Transfers[ti].Confirmed {
		// First click on a faint, uncertain connection confirms the gap.
		out.Transfers[ti].Confirmed = true
	} else {
		out.Transfers[ti].Restored = !out.Transfers[ti].Restored
	}
	out.renderContinuous(true)
	return si, out
}

// ToggleTransferAt changes one connection in one undoable operation.
func (d *Document) ToggleTransferAt(p Vec2, radius float64) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.replaceGestureLocked(ToggleTransferAt(d.strokes, p, radius))
}

func (d *Document) replaceGestureLocked(i int, updated *Stroke) bool {
	if updated == nil {
		return false
	}
	d.saveUndoSnapshotLocked()
	d.nextID++
	updated.ID = d.nextID
	d.strokes[i] = updated
	d.redoStack = nil
	return true
}
