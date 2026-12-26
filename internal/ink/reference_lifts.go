package ink

import "slices"

// RefineTransfers runs only on an unpublished, just-finished stroke.
// Reference ink is never copied. A reference can propose another cut, but
// it cannot override an edit, move an endpoint, or replace existing gaps.
func (d *StrokeReferences) RefineTransfers(s *Stroke) {
	if d == nil || s == nil || s.Style.Mode != ToolPen || !s.Style.Continuous || s.Style.ManualTransfers || s.SnappedShape != nil {
		return
	}
	links := d.supplement(s.Points, s.Transfers, s.Style.BaseWidth)
	if len(links) > len(s.Transfers) {
		s.Transfers = links
		s.renderContinuous(true)
	}
}

func (d *StrokeReferences) supplement(pts []RawPoint, base []Transfer, width float64) []Transfer {
	return d.refineGroup(pts, base, width, true)
}

func (d *StrokeReferences) refineGroup(pts []RawPoint, base []Transfer, width float64, split bool) []Transfer {
	if d == nil || len(pts) < 8 || len(base) == 0 || len(pts) > 65536 {
		return base
	}
	confirmed := 0
	last := 0
	for _, t := range base {
		if t.Restored || t.From <= last || t.To <= t.From || t.To >= len(pts)-1 {
			return base
		}
		last = t.To
		if t.Confirmed {
			confirmed++
		}
	}
	// Never turn a single-path symbol into handwriting on a guess.
	if confirmed == 0 || confirmed > 48 {
		return base
	}
	path := motionPath(pts)
	if len(path) < 6 {
		return base
	}
	knots := gestureLandmarks(path, motionBreaks(path))
	if len(knots) < 6 || len(knots) > 192 {
		return base
	}
	coords := make([]Vec2, len(path))
	lo, hi := path[0].pos, path[0].pos
	for i, p := range path {
		lo.X = min(lo.X, p.pos.X)
		lo.Y = min(lo.Y, p.pos.Y)
		hi.X = max(hi.X, p.pos.X)
		hi.Y = max(hi.Y, p.pos.Y)
		coords[i] = p.pos
	}
	extent := hi.Sub(lo)
	if !isFinite(extent.X) || !isFinite(extent.Y) || min(extent.X, extent.Y) < 13 || extent.Y > 3*extent.X {
		return base
	}
	if extent.X > 1.68*extent.Y {
		if split && extent.X < 3.25*extent.Y {
			return d.refinePair(pts, base, width, extent.Y)
		}
		return base
	}

	entry, score, runner, proposals := d.match(coords)
	if entry == nil || len(proposals) <= confirmed || score > .018 || (score > .008 && score > .8*runner) {
		return base
	}
	var extra []Transfer
	agree := 0
	// Only snap a suggestion to two successive real landmarks close to
	// both projected ends. In particular, do not cut through a short hook.
	for _, q := range proposals {
		start, end := coords[q[0]], coords[q[1]]
		best := min(7., max(4., start.Dist(end)*.16))
		var picked Transfer
		knot := 0
		for k := 1; k+2 < len(knots); k++ {
			a, b := path[knots[k]], path[knots[k+1]]
			offset := max(start.Dist(a.pos), end.Dist(b.pos))
			if offset > best {
				continue
			}
			span := a.pos.Dist(b.pos)
			if span < max(6, 1.5*width) || span < .75*(b.arc-a.arc) {
				continue
			}
			knot = k
			best = offset
			picked = Transfer{From: a.index, To: b.index, Confirmed: true}
		}
		if !picked.Confirmed {
			continue
		}
		overlaps := func(t Transfer) bool { return t.From <= picked.To && t.To >= picked.From }
		if i := slices.IndexFunc(base, overlaps); i >= 0 {
			if t := base[i]; t.Confirmed && t.From == picked.From && t.To == picked.To {
				agree++
			}
			continue
		}
		// A different stroke order can produce a similar word shape,
		// especially across a dot or hook. Let a strong local writing
		// prediction veto a new gap from the whole-character match.
		if liftLogit(liftFeatures(path, knots, knot)) < -3 || !clearTransit(path, knots[knot], knots[knot+1]) || slowHook(path, knots, knot) {
			continue
		}
		if !slices.ContainsFunc(extra, overlaps) {
			extra = append(extra, picked)
		}
	}
	if len(extra) == 0 || agree < 1 || (score > .009 && (agree < 2 || agree*2 < confirmed)) {
		return base
	}
	result := append(slices.Clone(base), extra...)
	slices.SortFunc(result, func(a, b Transfer) int { return a.From - b.From })
	return result
}

// In a wide press, two side-by-side characters may each have a good
// match. Only split at an existing confident move across a clear vertical
// strip. The join between characters is never inferred from the dictionary.
func (d *StrokeReferences) refinePair(pts []RawPoint, base []Transfer, width, height float64) []Transfer {
	at, best := -1, max(4., height*.1)
	left, right := pts[0].X, pts[len(pts)-1].X
	// Scan each point at most twice, including unclassified portions
	// of the trajectory. Only the proposed connecting run is excluded.
	suffix := make([]float64, len(base))
	end := len(pts) - 1
	for j := len(base) - 1; j >= 0; j-- {
		for ; end >= base[j].To; end-- {
			right = min(right, pts[end].X)
		}
		suffix[j] = right
	}
	start := 0
	for j, t := range base {
		for ; start <= t.From; start++ {
			left = max(left, pts[start].X)
		}
		if j > 0 && j+1 < len(base) && t.Confirmed && suffix[j]-left > best {
			at, best = j, suffix[j]-left
		}
	}
	if at < 0 {
		return base
	}
	boundary := base[at]
	rbase := slices.Clone(base[at+1:])
	for i := range rbase {
		rbase[i].From -= boundary.To
		rbase[i].To -= boundary.To
	}
	l := d.refineGroup(pts[:boundary.From+1], base[:at], width, false)
	r := d.refineGroup(pts[boundary.To:], rbase, width, false)
	if len(l)+len(r)+1 == len(base) {
		return base
	}
	for i := range r {
		r[i].From += boundary.To
		r[i].To += boundary.To
	}
	return append(append(slices.Clone(l), boundary), r...)
}
