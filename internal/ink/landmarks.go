package ink

// Gentle changes of direction and local slowdowns also carry information.
// They can separate a short terminal hook from a longer return. Keep
// these weaker suggestions out of the ordinary speed and layout rules.
func gestureLandmarks(path []motionPoint, knots []int) []int {
	if len(path) < 4 {
		return knots
	}
	out := make([]int, 0, len(knots)*2)
	out = append(out, 0)
	for i := 1; i < len(knots); i++ {
		start, end := knots[i-1], knots[i]
		if path[end].arc-path[start].arc > 12 {
			left, nearL, nearR, right := start, start, start, start
			var best float64
			bestAt := start
			for j := start + 1; j < end; j++ {
				p := path[j]
				if min(path[end].arc-p.arc, p.arc-path[start].arc) < 5 {
					continue
				}
				for left+1 < j && p.arc-path[left+1].arc >= 10 {
					left++
				}
				for nearL+1 < j && p.arc-path[nearL+1].arc >= 2.7 {
					nearL++
				}
				for nearR < end && path[nearR].arc-p.arc < 2.7 {
					nearR++
				}
				for right < end && path[right].arc-p.arc < 10 {
					right++
				}
				a, b := path[left], path[right]
				outer := a.speedTo(b)
				middle := path[nearL].speedTo(path[nearR])
				dip := min(2, outer/max(1, middle))
				c := p.pos.Sub(a.pos).Norm().Dot(b.pos.Sub(p.pos).Norm())
				if c > .87 && dip < 1.38 {
					continue
				}
				turn := p.pos.Sub(path[nearL].pos).Norm().Dot(path[nearR].pos.Sub(p.pos).Norm())
				score := 1 - c + .25*(1-turn) + .5*(dip-1)
				if score > best {
					bestAt, best = j, score
				}
			}
			if best > 0 {
				out = append(out, bestAt)
			}
		}
		out = append(out, end)
	}
	return out
}
