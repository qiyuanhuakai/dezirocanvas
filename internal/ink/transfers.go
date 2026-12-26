package ink

import "math"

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
		if link.Restored || (complete && !link.Confirmed) {
			continue
		}
		outline := write(s.Points[start:link.From+1], true)
		s.SubStrokes = append(s.SubStrokes, StrokeSegment{Outline: outline, AlphaScale: 1})
		if !complete {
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
