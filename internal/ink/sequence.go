package ink

import (
	"math"
	"slices"
)

// Each candidate spans a possible lift. Two that touch would leave no
// writing between them, so they represent competing interpretations.
type liftCandidate struct {
	Transfer
	weight float64
}

// Weighted interval scheduling lets two consistent returns win over a
// single fast stroke between them. The result never depends on which end
// of the gesture was scanned first. All indexes still refer to raw samples.
func chooseLifts(options []liftCandidate) []Transfer {
	if len(options) == 0 {
		return nil
	}
	slices.SortStableFunc(options, func(a, b liftCandidate) int { return a.To - b.To })
	score := make([]float64, len(options)+1)
	parent := make([]int, len(options))
	for i, option := range options {
		prev, _ := slices.BinarySearchFunc(options[:i], option.From, func(x liftCandidate, start int) int { return x.To - start })
		parent[i] = prev
		score[i+1] = math.Max(score[i], score[prev]+option.weight)
	}
	var selected []Transfer
	for i := len(options); i > 0; {
		if score[i] == score[i-1] {
			i--
			continue
		}
		selected = append(selected, options[i-1].Transfer)
		i = parent[i-1]
	}
	slices.Reverse(selected)
	return selected
}

// Find pen direction independently from speed. Speed peaks in a straight
// line are not corners. A structural pass can reconnect the parts of a
// stroke that straddle those peaks, even at a completely even pace.
func layoutCorners(path []motionPoint, knots []int) []motionPoint {
	corners := make([]motionPoint, 0, len(knots))
	for _, i := range knots {
		next := path[i]
		for len(corners) >= 2 {
			a, b := corners[len(corners)-2], corners[len(corners)-1]
			if b.pos.Sub(a.pos).Norm().Dot(next.pos.Sub(b.pos).Norm()) < 0.78 {
				break
			}
			corners = corners[:len(corners)-1]
		}
		corners = append(corners, next)
	}
	return corners
}

type penAxis uint8

const (
	oblique penAxis = iota
	across
	downward
)

func runAxis(a, b motionPoint, width float64) penAxis {
	v := b.pos.Sub(a.pos)
	span := v.Len()
	if span < math.Max(11, 3*width) || span < 0.84*(b.arc-a.arc) {
		return oblique
	}
	switch {
	case v.X > 0.92*span:
		return across
	case v.Y > 0.92*span:
		return downward
	}
	return oblique
}

// When a horizontal and a vertical stroke cross well inside both runs,
// their diagonal connector is a move to the other stroke's start. Requiring
// two interior intersections rejects a shared corner or ordinary L shape.
func crossingRuns(a, b, c, d Vec2) bool {
	v, w := b.Sub(a), d.Sub(c)
	det := v.Cross(w)
	if math.Abs(det) < 1e-8 {
		return false
	}
	t, u := c.Sub(a).Cross(w)/det, c.Sub(a).Cross(v)/det
	return t > 0.12 && t < 0.88 && u > 0.12 && u < 0.88
}

// A repeated family of at least three separate bars gives extra evidence
// that a pair of backwards sweeps joins writing strokes. A lone Z remains
// ambiguous. Compare offsets along the actual axis, allowing a slight tilt.
func parallelRuns(p []motionPoint) bool {
	first, second, third := p[1].pos.Sub(p[0].pos), p[3].pos.Sub(p[2].pos), p[5].pos.Sub(p[4].pos)
	u := first.Norm()
	if u.Dot(second.Norm()) < 0.91 || u.Dot(third.Norm()) < 0.91 {
		return false
	}
	a, b := p[2].pos.Sub(p[1].pos), p[4].pos.Sub(p[3].pos)
	if a.Dot(u) > -0.4*math.Min(first.Len(), second.Len()) || b.Dot(u) > -0.4*math.Min(second.Len(), third.Len()) {
		return false
	}
	// The perpendicular displacement of the midpoints must advance in
	// the same direction. Do not remove the return leg of a retrace.
	x := p[2].pos.Add(p[3].pos).Sub(p[0].pos.Add(p[1].pos)).Cross(u) / 2
	y := p[4].pos.Add(p[5].pos).Sub(p[2].pos.Add(p[3].pos)).Cross(u) / 2
	return x*y > 0 && math.Min(math.Abs(x), math.Abs(y)) >= 4 && math.Min(math.Abs(x), math.Abs(y)) > 0.28*math.Max(math.Abs(x), math.Abs(y))
}

// A crossbar inside a frame (日, 目) starts on the left stem
// and ends partway up the right stem. Check the actual ink on both
// sides, so a sloping line alone does not qualify as a reposition.
func insetBar(p []motionPoint, i int) bool {
	right, bottom, left, end := p[i].pos, p[i+1].pos, p[i+2].pos, p[i+3].pos
	bar := end.Sub(left)
	if bar.Norm().X < .96 || bottom.Y-end.Y < 6 || left.Y-right.Y < 5 || bottom.X-left.X < 8 {
		return false
	}
	tolerance := min(4., max(2., bar.Len()*.18))
	if distSqPointToSegment(end, right, bottom) > tolerance*tolerance {
		return false
	}
	for j := max(0, i-6); j < i-1; j++ {
		a, b := p[j].pos, p[j+1].pos
		// A stem fading into a slash can signal a hook on the
		// opposite side. Require two nearly parallel full-height stems.
		height := b.Y - a.Y
		if height > 10 && math.Abs(a.X-b.X) < .15*height && math.Abs(bottom.Y-b.Y) < .18*height &&
			a.Y < left.Y-3 && b.Y > left.Y+3 && distSqPointToSegment(left, a, b) < tolerance*tolerance {
			return true
		}
	}
	return false
}

func layoutLifts(path, corners []motionPoint, width float64) []liftCandidate {
	var options []liftCandidate
	if len(corners) < 4 {
		return options
	}
	axis := make([]penAxis, len(corners)-1)
	for i := range axis {
		axis[i] = runAxis(corners[i], corners[i+1], width)
	}
	add := func(before, a, b motionPoint) {
		v := b.pos.Sub(a.pos)
		if v.Len() < math.Max(7, 1.5*width) || v.Len() < .76*(b.arc-a.arc) {
			return
		}
		// Layout can merge a slow hook into a collinear return even
		// when the motion pass found their boundary. In this case
		// defer to motion evidence for the exact departure point.
		if a.pos.Sub(before.pos).Norm().Y > .68 && v.Norm().X < -.22 && v.Norm().Y < -.36 {
			start, _ := slices.BinarySearchFunc(path, a.index, func(p motionPoint, i int) int { return p.index - i })
			if startsWithHook(path[start:], before, b) {
				return
			}
		}
		options = append(options, liftCandidate{Transfer{From: a.index, To: b.index, Confirmed: true}, 12})
	}
	for i := 0; i+3 < len(corners); i++ {
		if axis[i] == oblique || axis[i+2] == oblique {
			continue
		}
		p := corners[i:]
		if axis[i] != axis[i+2] {
			// After a vertical stroke the rising part of a hook can
			// be nearly tangent to the following return. Do not cut
			// it just because a later diagonal crosses the vertical.
			flatLanding := axis[i] != downward || p[3].pos.Sub(p[2].pos).Norm().X > .97
			if axis[i] == downward && insetBar(corners, i) {
				add(p[0], p[1], p[2])
			}
			if flatLanding && crossingRuns(p[0].pos, p[1].pos, p[2].pos, p[3].pos) {
				add(p[0], p[1], p[2])
				// A downstroke followed by a retrace to that same
				// intersection and a new branch is a common junction.
				if len(p) >= 6 && axis[i] == across && p[4].pos.Sub(p[3].pos).Norm().Y < -.90 &&
					p[5].pos.Sub(p[4].pos).Norm().Y > .44 &&
					distSqPointToSegment(p[4].pos, p[0].pos, p[1].pos) < 16 &&
					distSqPointToSegment(p[4].pos, p[2].pos, p[3].pos) < 16 {
					add(p[2], p[3], p[4])
				}
			}
		} else if len(p) >= 6 && axis[i+4] == axis[i] && parallelRuns(p) {
			add(p[0], p[1], p[2])
			add(p[2], p[3], p[4])
		}
	}
	return options
}
