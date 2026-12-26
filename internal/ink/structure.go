package ink

import "math"

// straightenRun is an explicit geometric aid, never a character recognizer.
// Keep the writer's slope and both anchors. Reject the entire run on a hook,
// fold, reversal, diagonal or pronounced curve rather than editing part of it.
// Only the private rendering copy is adjusted.
func straightenRun(rendered, raw []RawPoint, width float64) bool {
	n := len(raw)
	if n < 5 || len(rendered) != n {
		return false
	}
	a, b := raw[0].Vec2(), raw[n-1].Vec2()
	axis := b.Sub(a)
	span := axis.Len()
	if span < math.Max(18, 5*width) || math.Min(math.Abs(axis.X), math.Abs(axis.Y)) > 0.2*span ||
		polylineLength(raw) > 1.07*span {
		return false
	}
	along := axis.Norm()
	normal := along.PerpLeft()
	maxBend := 0.0
	for i := 1; i < n; i++ {
		p := raw[i].Vec2()
		step := p.Sub(raw[i-1].Vec2())
		if step.Dot(along) < -0.15 || (step.Len() > 0.6 && step.Dot(along) < 0.25*step.Len()) {
			return false
		}
		maxBend = math.Max(maxBend, math.Abs(p.Sub(a).Dot(normal)))
	}
	// Small pixel noise is already dealt with by the stabilizer. Keep
	// natural bowing larger than a couple of document pixels intact.
	if maxBend < 0.35 || maxBend > math.Min(2.25, span*0.07) {
		return false
	}
	changed := false
	for i := 1; i < n-1; i++ {
		p := rendered[i].Vec2()
		offset := p.Sub(a).Dot(normal)
		q := p.Sub(normal.Scale(clamp(0.65*offset, -1, 1)))
		q = limitShift(raw[i].Vec2(), q, DefaultBeautifyMaxDeviation)
		changed = changed || p.DistSq(q) > 1e-6
		rendered[i].X, rendered[i].Y = q.X, q.Y
	}
	return changed
}

// ToggleStraightening returns a new version of the latest gesture. A second
// invocation always reconstructs the original rendering from its input,
// so repeated edits never accumulate displacement.
func ToggleStraightening(strokes []*Stroke) (int, *Stroke) {
	i := len(strokes) - 1
	if i < 0 {
		return -1, nil
	}
	prev := strokes[i]
	if prev == nil || prev.Style.Mode != ToolPen || prev.SnappedShape != nil ||
		prev.Input == nil || prev.Style.LigatureEnabled || len(prev.Input.Targets) == 0 {
		return -1, nil
	}
	s := prev.Clone()
	s.Straightened = !prev.Straightened
	if s.Style.Continuous {
		if !s.renderContinuous(true) && !prev.Straightened {
			return -1, nil
		}
	} else {
		s.Points = reconstruct(s.Input.Targets, s.Style, s.Style.BeautifyEnabled)
		if s.Straightened && !straightenRun(s.Points, s.Input.Targets, s.Style.BaseWidth) {
			return -1, nil
		}
		s.Outline = GenerateStrokeOutline(s.Points, s.Style)
		s.Bounds = RectFromPoints(s.Outline)
	}
	return i, s
}

func (d *Document) ToggleStraightening() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.replaceGestureLocked(ToggleStraightening(d.strokes))
}
