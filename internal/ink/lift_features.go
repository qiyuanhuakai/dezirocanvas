package ink

import "math"

// The model sees local geometry and relative speeds, never the prompt,
// absolute screen position or character identity. k is the starting knot
// of the candidate return. At least one writing run must flank each side.
type liftVector [64]float32

// A positive logit suggests a move. It is only one input to the sequence
// decision. The two small hidden layers operate on the caller's stack.
func liftLogit(x liftVector) float32 {
	var h [32]float32
	for i := range h {
		h[i] = max(0, affineFeature(x[:], liftInput[i][:]))
	}
	var z [16]float32
	for i := range z {
		z[i] = max(0, affineFeature(h[:], liftHidden[i][:]))
	}
	return affineFeature(z[:], liftOutput[0][:])
}

func affineFeature(x, w []float32) float32 {
	s := w[len(x)]
	for i, v := range x {
		s += v * w[i]
	}
	return s
}

// A transfer can bow, but an S-bend can hide an intervening ink
// segment. Disallow a suggestion when it would swallow that bend.
func clearTransit(path []motionPoint, start, end int) bool {
	a := path[start].pos
	v := path[end].pos.Sub(a)
	n := v.Norm()
	limit := math.Max(1.25, v.Len()*.04)
	lo, hi := 0., 0.
	for _, p := range path[start+1 : end] {
		d := p.pos.Sub(a).Cross(n)
		lo, hi = math.Min(lo, d), math.Max(hi, d)
	}
	return lo >= -limit || hi <= limit
}

func liftFeatures(path []motionPoint, knots []int, k int) (x liftVector) {
	at := func(i int) motionPoint { return path[knots[i]] }
	a, b := at(k), at(k+1)
	length := b.pos.Dist(a.pos)
	heading := b.pos.Sub(a.pos).Norm()
	speed := a.progressTo(b)
	ratio := func(u, v float64) float32 { return float32((u - v) / math.Max(.001, u+v)) }
	for i := -2; i <= 2; i++ {
		j := k + i
		if j < 0 || j+1 >= len(knots) {
			continue
		}
		start, end := at(j), at(j+1)
		delta := end.pos.Sub(start.pos)
		span := delta.Len()
		dir := delta.Norm()
		offset := 7 * (i + 2)
		x[offset], x[offset+1] = float32(dir.X), float32(dir.Y)
		x[offset+2] = ratio(span, length)
		x[offset+3] = float32(span / math.Max(1e-6, end.arc-start.arc))
		x[offset+4] = ratio(start.progressTo(end), speed)
		x[offset+5] = float32(heading.Dot(dir))
		x[offset+6] = float32(heading.Cross(dir))
	}
	start, end := at(k-1).pos, at(k+2).pos
	approach := a.pos.Sub(start).Norm()
	departure := end.Sub(b.pos).Norm()
	x[35], x[36] = float32(approach.Dot(departure)), float32(approach.Cross(departure))
	x[37] = ratio(start.Dist(b.pos), length)
	x[38] = ratio(end.Dist(a.pos), length)
	x[39] = ratio(end.Dist(start), length)
	x[40] = ratio(length, 22)
	x[41] = ratio(float64(len(knots)), 7)
	x[42] = ratio(float64(k), float64(len(knots)-2-k))
	if crossingRuns(start, a.pos, b.pos, end) {
		x[43] = 1
	}
	for j, point := range []Vec2{b.pos.Sub(start), end.Sub(a.pos)} {
		dir := point.Norm()
		x[44+j*2], x[45+j*2] = float32(dir.X), float32(dir.Y)
	}
	// Inspect bends at both ends. A short hook followed by a move can
	// otherwise look like one long transfer which swallows the hook.
	for t := 0; t < 2; t++ {
		j := knots[k+t]
		dir := 1 - 2*t
		inside, outside := j, j
		for inside != knots[k+1-t] && math.Abs(path[j].arc-path[inside].arc) < min(6, length*.28) {
			inside += dir
		}
		for outside != knots[k-1+3*t] && math.Abs(path[j].arc-path[outside].arc) < 6 {
			outside -= dir
		}
		u, v := path[j].pos.Sub(path[outside].pos).Norm(), path[inside].pos.Sub(path[j].pos).Norm()
		idx := 48 + t*6
		x[idx] = float32(u.Dot(v))
		x[idx+1] = float32(u.Cross(v))
		x[idx+2] = float32(heading.Dot(v)) * float32(dir)
		x[idx+3] = float32(heading.Cross(v)) * float32(dir)
		x[idx+4] = ratio(path[j].speedTo(path[inside]), speed)
		x[idx+5] = ratio(path[j].speedTo(path[outside]), speed)
	}
	hi, lo := 0., 0.
	for _, p := range path[knots[k]+1 : knots[k+1]] {
		off := p.pos.Sub(a.pos).Cross(heading)
		hi, lo = max(off, hi), min(off, lo)
	}
	x[60], x[61] = ratio(hi, 2), ratio(-lo, 2)
	x[62], x[63] = ratio(hi, length*.1), ratio(-lo, length*.1)
	return x
}

// Learned evidence complements deterministic intersections and speed cues.
// Do not cut simple polylines, the first/last run, or an unsupported bend.
func learnedLifts(path []motionPoint, knots []int, width float64, options []liftCandidate) []liftCandidate {
	if len(knots) < 6 {
		return options
	}
	baseline := len(options)
	for k := 1; k+2 < len(knots); k++ {
		prev, a, b, next := path[knots[k-1]], path[knots[k]], path[knots[k+1]], path[knots[k+2]]
		v := b.pos.Sub(a.pos)
		length := v.Len()
		if length < max(8, 1.75*width) || length < .71*(b.arc-a.arc) || a.arc-prev.arc < 2 || next.arc-b.arc < 2 {
			continue
		}
		dir := v.Norm()
		in, out := a.pos.Sub(prev.pos).Norm(), next.pos.Sub(b.pos).Norm()
		// A downward sweep may be a genuine slash. Only consider it
		// when it links two aligned bars in a longer writing gesture.
		nextRow := len(knots) >= 8 && dir.X < -.45 && dir.Y < .88 && in.X > .88 && out.X > .94
		// A short initial slash is sometimes followed by a move down
		// to the left-hand end of a longer horizontal stroke.
		leading := k == 1 && len(knots) >= 8 && in.X < -.8 && dir.X < .2 && dir.Y > .65 && out.X > .94 && next.arc-b.arc > 1.45*(a.arc-prev.arc)
		if !(dir.Y < -.28 || (dir.X < -.45 && dir.Y < .45) || nextRow || leading) || in.Dot(dir) > .95 || out.Dot(dir) > .87 {
			continue
		}
		// Avoid a retrace, a disguised hook and the tip of an arrow.
		if in.Y > .75 && dir.X < -.22 && dir.Y < -.22 || a.pos.Dist(next.pos) <= max(1.5, length*.12) ||
			(dir.Y >= -.28 && b.pos.Dist(prev.pos) <= max(1.5, length*.12)) || !clearTransit(path, knots[k], knots[k+1]) || slowHook(path, knots, k) {
			continue
		}
		// Protect a terminal upturn after a horizontal or curved
		// base. A nearly straight move upwards can include a hook.
		if k >= 2 && dir.Y < -.9 && in.X > .65 && out.X < -.25 && prev.pos.Y-min(path[knots[k-2]].pos.Y, path[knots[max(0, k-3)]].pos.Y) > 5 {
			continue
		}
		threshold := float32(2)
		if len(knots) < 8 || (dir.Y > .45 && !leading) || (dir.Y < -.9 && in.X > .65) {
			threshold = 4
		}
		// A long return spanning two falling, parallel slashes is
		// distinct from a short backtrack along a single slash.
		acrossSlashes := len(knots) >= 8 && in.X < -.32 && in.Y > .4 && out.X < -.4 && out.Y > .25 &&
			dir.X > .4 && dir.Y < -.28 && in.Dot(dir) < -.72 && out.Dot(dir) < -.88 && length > 1.23*max(a.arc-prev.arc, next.arc-b.arc)
		if leading {
			threshold = -1
		}
		if logit := liftLogit(liftFeatures(path, knots, k)); logit > threshold || acrossSlashes {
			options = append(options, liftCandidate{Transfer{From: a.index, To: b.index, Confirmed: true}, 1.2 + math.Min(max(0, float64(logit)), 6)*.12})
		}
	}
	// An isolated model prediction often falls on a loop in a number
	// or a letter. Only let the model add cuts if another independent
	// candidate corroborates a sequence of separate strokes.
	earliestEnd, latestStart := path[len(path)-1].index, 0
	for _, opt := range options {
		if opt.Confirmed {
			earliestEnd = min(earliestEnd, opt.To)
			latestStart = max(latestStart, opt.From)
		}
	}
	if earliestEnd >= latestStart {
		return options[:baseline]
	}
	return options
}
