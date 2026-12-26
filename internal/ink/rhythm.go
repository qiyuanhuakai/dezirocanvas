package ink

import (
	"math"
	"slices"
)

// A writer may use the same speed for many returns in a row. Learn
// that speed from at least two independently inferred moves in this
// press. A lone fast stroke can never establish a writing rhythm.
func rhythmLifts(path []motionPoint, knots []int, width float64, options []liftCandidate) []liftCandidate {
	if len(options) < 2 || len(knots) < 8 {
		return options
	}
	known := make(map[[2]int]bool, len(options))
	for _, opt := range options {
		if opt.Confirmed {
			known[[2]int{opt.From, opt.To}] = true
		}
	}
	var anchors []float64
	type timedMove struct {
		gap   Transfer
		speed float64
	}
	var possible []timedMove
	for k := 1; k+2 < len(knots); k++ {
		prev, a, b, next := path[knots[k-1]], path[knots[k]], path[knots[k+1]], path[knots[k+2]]
		v := b.pos.Sub(a.pos)
		length := v.Len()
		if length < max(7., 1.5*width) || length < .8*(b.arc-a.arc) || a.arc-prev.arc < 3 || next.arc-b.arc < 3 {
			continue
		}
		dir := v.Norm()
		if dir.Y >= -.28 && (dir.X >= -.5 || dir.Y >= .5) {
			continue
		}
		speed := a.progressTo(b)
		before, after := prev.progressTo(a), b.progressTo(next)
		if speed < 195 || speed < 1.62*max(before, after) || min(before, after) < .63*max(before, after) {
			continue
		}
		if slowHook(path, knots, k) {
			continue
		}
		if known[[2]int{a.index, b.index}] {
			anchors = append(anchors, speed)
			continue
		}
		in, out := a.pos.Sub(prev.pos).Norm(), next.pos.Sub(b.pos).Norm()
		if min(dir.Dot(in), dir.Dot(out)) > .4 || a.pos.Dist(next.pos) < length*.13 || !clearTransit(path, knots[k], knots[k+1]) {
			continue
		}
		possible = append(possible, timedMove{Transfer{From: a.index, To: b.index, Confirmed: true}, speed})
	}
	if len(anchors) < 2 || len(possible) == 0 {
		return options
	}
	slices.Sort(anchors)
	mid := len(anchors) / 2
	typical := (anchors[mid] + anchors[(len(anchors)-1)/2]) / 2
	for _, candidate := range possible {
		if math.Abs(candidate.speed-typical) < .16*typical {
			// An existing confident interpretation always wins.
			options = append(options, liftCandidate{candidate.gap, .6})
		}
	}
	return options
}

// The tip of a hook and the subsequent move can be almost collinear.
// Inspect the beginning of an upward run before relying on its average
// speed. A slow initial part may still be ink. Keep it when no separate
// departure landmark is available.
func slowHook(path []motionPoint, knots []int, k int) bool {
	return startsWithHook(path[knots[k]:], path[knots[k-1]], path[knots[k+1]])
}

func startsWithHook(run []motionPoint, before, b motionPoint) bool {
	a := run[0]
	if a.hold >= transferPause || b.arc-a.arc < 11 || a.progressTo(b) < 1.42*before.progressTo(a) {
		return false
	}
	dir := b.pos.Sub(a.pos).Norm()
	in := a.pos.Sub(before.pos).Norm()
	if dir.Y > -.36 || dir.X > .24 || !(in.Y > .68 || (in.X > .6 && dir.Y < -.82)) {
		return false
	}
	j := 1
	for run[j].index < b.index && run[j].arc-a.arc < min(10., .25*(b.arc-a.arc)) {
		j++
	}
	return run[j].movingTime-a.movingTime >= .03 && a.progressTo(run[j]) < .86*a.progressTo(b)
}
