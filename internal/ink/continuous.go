package ink

import (
	"math"
	"time"
)

// Transfer is a possible pen lift inside one sustained press. From and To
// index the last writing sample before the move and the first after it. Both
// endpoints belong to ink. All samples, including the lifted path, survive.
type Transfer struct {
	From, To  int
	Confirmed bool // enough evidence to omit the connection on release
	Restored  bool // user correction, independent of the inference
}

// Motion is measured in document space over short spatial windows. In
// particular, a pause may be reported as several stationary samples or just
// a gap before the next move on Windows.
type motionPoint struct {
	pos             Vec2
	index           int
	arc, movingTime float64
	hold            time.Duration
}

func motionPath(pts []RawPoint) []motionPoint {
	if len(pts) < 3 || pts[0].T.IsZero() || !isFinite(pts[0].X) || !isFinite(pts[0].Y) {
		return nil
	}
	period := motionPeriod(pts)
	path := make([]motionPoint, 1, len(pts))
	path[0].pos = pts[0].Vec2()
	for i := 1; i < len(pts); i++ {
		p := pts[i]
		if !isFinite(p.X) || !isFinite(p.Y) || p.T.IsZero() || p.T.Before(pts[i-1].T) {
			return nil
		}
		prev := &path[len(path)-1]
		d := prev.pos.Dist(p.Vec2())
		dt := p.T.Sub(pts[i-1].T)
		if d < 1e-8 {
			prev.hold += dt
			continue
		}
		if dt >= period+transferPause && dt >= 3*period && d <= math.Max(10, 1350*period.Seconds()) {
			prev.hold += dt - period
			dt = period
		}
		path = append(path, motionPoint{
			pos: p.Vec2(), index: i, arc: prev.arc + d,
			movingTime: prev.movingTime + math.Max(minMotionSeconds, dt.Seconds()),
		})
	}
	return path
}

// Estimate the usual delivery period from the modal interval. A single
// coalesced movement after a rest can span more than ten DIPs at 60 Hz.
func motionPeriod(pts []RawPoint) time.Duration {
	var counts [34]int
	best := 8
	for i := 1; i < len(pts); i++ {
		ms := int((pts[i].T.Sub(pts[i-1].T) + time.Millisecond/2) / time.Millisecond)
		if ms < 1 || ms >= len(counts) {
			continue
		}
		counts[ms]++
		if counts[ms] > counts[best] {
			best = ms
		}
	}
	return time.Duration(best) * time.Millisecond
}

func (m motionPoint) speedTo(next motionPoint) float64 {
	// A landing can also be checked in reverse as a launch.
	return math.Abs(next.arc-m.arc) / math.Max(minMotionSeconds, math.Abs(next.movingTime-m.movingTime))
}

// Use net progress when comparing whole runs. Integer pixel rounding
// inflates the length of slow diagonals more than fast returns.
func (m motionPoint) progressTo(next motionPoint) float64 {
	span := math.Max(m.pos.Dist(next.pos), 0.85*(next.arc-m.arc))
	return span / math.Max(minMotionSeconds, next.movingTime-m.movingTime)
}

const transferPause = 45 * time.Millisecond

// Breaks include turns, pauses, launches and landings. Searching by distance
// instead of number of frames accommodates sparse mice and coalesced moves.
func motionBreaks(path []motionPoint) []int {
	knots := []int{0}
	left, right := 0, 0
	best := 0.0
	for i := 1; i+1 < len(path); i++ {
		p := path[i]
		for left < i-1 && p.arc-path[left+1].arc >= 6 {
			left++
		}
		for right < len(path)-1 && path[right].arc-p.arc < 6 {
			right++
		}
		a, b := path[left], path[right]
		in, out := p.pos.Sub(a.pos).Norm(), b.pos.Sub(p.pos).Norm()
		cos := in.Dot(out)
		v0, v1 := a.speedTo(p), p.speedTo(b)
		ratio := math.Max(v0, v1) / math.Max(1, math.Min(v0, v1))
		score := 0.0
		if p.hold >= transferPause {
			score = math.Inf(1) // an intentional stop takes priority over a nearby turn
		} else if cos < 0.65 || (ratio >= 2 && math.Max(v0, v1) >= 270) {
			// Refine the broad turn with the local tangent. Weigh a change
			// in speed even when a hook is tangent to the following move.
			v := p.pos.Sub(path[i-1].pos).Norm().Dot(path[i+1].pos.Sub(p.pos).Norm())
			score = 1.25*(1-cos) + 0.45*(1-v) + 0.55*math.Min(ratio, 3.5)
			// When samples straddle a window boundary, favour the point
			// *before* the first rapid step and after the last rapid step.
			s0, s1 := path[i-1].speedTo(p), p.speedTo(path[i+1])
			if (v1 > v0 && s1 > s0) || (v0 > v1 && s0 > s1) {
				score += 0.24 * math.Min(3, math.Abs(s1-s0)/math.Min(s1, s0))
			}
		}
		if score == 0 {
			continue
		}
		last := len(knots) - 1
		if last > 0 && p.arc-path[knots[last]].arc < 6.5 &&
			!(p.hold >= transferPause && path[knots[last]].hold >= transferPause) {
			if score > best {
				knots[last] = i
				best = score
			}
			continue
		}
		knots = append(knots, i)
		best = score
	}
	return mergeReturnBreaks(path, append(knots, len(path)-1))
}

// At a reversal a slow packet can cover both the end of writing and
// the start of the return. The following acceleration may create a
// second landmark on the same straight path. Keep the actual corner.
func mergeReturnBreaks(path []motionPoint, knots []int) []int {
	if len(knots) < 4 {
		return knots
	}
	out := make([]int, 1, len(knots))
	for j := 1; j+1 < len(knots); j++ {
		a, b, c := path[knots[j-1]], path[knots[j]], path[knots[j+1]]
		if b.hold < transferPause && b.pos.Sub(a.pos).Norm().Dot(c.pos.Sub(b.pos).Norm()) > 0.90 {
			launch := j >= 2 && acceleratesAfterTurn(path[knots[j-2]], a, b, c)
			landing := j+2 < len(knots) && acceleratesAfterTurn(path[knots[j+2]], c, b, a)
			if launch || landing {
				continue
			}
		}
		out = append(out, knots[j])
	}
	return append(out, knots[len(knots)-1])
}

// Only merge a brief acceleration after a sharp reversal. A pause, a
// genuine new direction or an intervening stretch at writing speed keeps
// the boundary. The same test runs backwards at the end of a return.
func acceleratesAfterTurn(before, turn, mid, after motionPoint) bool {
	if math.Abs(mid.movingTime-turn.movingTime) >= 0.036 ||
		math.Abs(mid.arc-turn.arc) >= 0.6*math.Abs(after.arc-mid.arc) ||
		turn.pos.Sub(before.pos).Norm().Dot(mid.pos.Sub(turn.pos).Norm()) >= -0.55 {
		return false
	}
	v := turn.speedTo(mid)
	return v > 1.1*before.speedTo(turn) && v < mid.speedTo(after)
}

// AnalyzeTransfers ranks structural and motion evidence together. A
// sequence of rows or a crossing can be separated at a constant speed.
// Otherwise require movement and direction evidence on both boundaries.
func AnalyzeTransfers(pts []RawPoint, width float64, complete bool) []Transfer {
	path := motionPath(pts)
	if len(path) < 3 {
		return nil
	}
	knots := motionBreaks(path)
	corners := layoutCorners(path, knots)
	// A simple closed figure has no free end to suggest a pen lift.
	if len(corners) >= 4 && len(corners) <= 7 && corners[0].pos.Dist(corners[len(corners)-1].pos) <= math.Max(2, width) {
		return nil
	}
	options := layoutLifts(path, corners, width)
	for k := 1; k < len(knots)-1; k++ {
		a, b := path[knots[k]], path[knots[k+1]]
		before := path[knots[k-1]]
		after := b
		tail := k+2 >= len(knots)
		if !tail {
			after = path[knots[k+2]]
		}
		if tail && complete {
			break // never trim a terminal flick, hook or long diagonal
		}
		link := b.pos.Sub(a.pos)
		length := link.Len()
		// Adapt the short-stroke guard to nearby writing, not the full
		// screen span of a multi-character gesture.
		height := math.Max(math.Abs(a.pos.Y-before.pos.Y), math.Abs(after.pos.Y-b.pos.Y))
		minLen := math.Max(8, math.Min(22, math.Max(1.75*width, 0.18*height)))
		paused, settled := a.hold >= transferPause, b.hold >= transferPause
		doublePause := paused && settled
		if doublePause {
			// Two separate rests can bracket a short reposition. Never
			// shorten the guard below a typical 4-DIP terminal hook.
			minLen = math.Max(5, math.Min(minLen, 1.5*width))
		}
		if length < minLen || length < 0.82*(b.arc-a.arc) || a.arc-before.arc < 2 {
			continue
		}
		dir := link.Norm()
		in := a.pos.Sub(before.pos).Norm()
		out := after.pos.Sub(b.pos).Norm()
		depart, land := in.Dot(dir), out.Dot(dir)
		up := dir.Y < -0.28
		back := dir.X < -0.45
		reversal := depart < -0.42 || land < -0.42
		parallel := in.Dot(out) > 0.72
		speed := a.progressTo(b)
		launch := speed / math.Max(before.progressTo(a), 1)
		if tail {
			if launch >= 1.7 && speed >= 220 && (up || back || paused) && (depart < 0.35 || paused) {
				options = append(options, liftCandidate{Transfer{From: a.index, To: b.index}, 0.1})
			}
			continue
		}
		// Preserve retraced arrowheads, a downstroke or a horizontal
		// that happens to be bounded by two pauses. A change of speed
		// alone is particularly misleading in the middle of a character.
		retrace := math.Max(1.5, length*.12)
		if a.pos.Dist(after.pos) <= retrace || (!up && b.pos.Dist(before.pos) <= retrace) ||
			(length >= 8 && (dir.Y > .96 || (dir.X > .90 && dir.Y > -.15))) {
			continue
		}
		if after.arc-b.arc < 2 {
			continue
		}
		brake := speed / math.Max(b.progressTo(after), 1)
		burst := math.Min(launch, brake)
		// A writing run between two quick returns may itself be bounded
		// by pauses. Do not invert the roles of writing and transfer.
		if doublePause && math.Max(launch, brake) < 0.62 {
			continue
		}
		surge := burst >= 1.65 && speed >= 200
		// A rising diagonal in a check mark or radical can follow a
		// hesitation at both ends. Require an actual launch for these.
		if dir.X > 0.2 && up && !surge && in.Y > 0.45 && out.X > .75 {
			continue
		}
		if surge && (slowHook(path, knots, k) || (!doublePause && !clearTransit(path, knots[k], knots[k+1]))) {
			continue
		}
		strongBurst := burst >= 2.4 && speed >= 250
		// In a hook or lift, the start of a transfer can be tangent to
		// writing. Accept a single clear turn only with a distinct speed
		// change at BOTH ends. A fast stretch along a line still fails.
		if (depart > 0.60 && !paused || land > 0.60 && !settled) &&
			!(strongBurst && math.Min(depart, land) < 0.4) {
			continue
		}
		// A steep downward diagonal is normally a fast 撇 or 捺. Only
		// infer a return when the surrounding strokes support a restart.
		nextRow := back && dir.Y < 0.70 && parallel && reversal
		newBaseline := strongBurst && in.X < -0.65 && out.X > 0.75 && land < 0 && dir.X < 0
		if dir.Y > 0.45 && !doublePause && !nextRow && !newBaseline {
			continue
		}
		restart := (up && (out.Y > 0.25 || out.X > 0.55)) ||
			(back && (parallel || reversal)) || newBaseline ||
			(dir.X < -0.85 && strongBurst && in.Y > 0.5 && out.Y > 0.5) ||
			(doublePause && (reversal || surge))
		if !restart {
			continue
		}
		if !doublePause && !surge && !((paused || settled) && burst >= 1.25) {
			continue
		}
		// Avoid converting the sides of a drawn box into empty space.
		if math.Abs(depart) < 0.22 && math.Abs(land) < 0.22 && !parallel && !doublePause {
			continue
		}
		// Two parallel sloping lines also occur in graphs and letters.
		// A small velocity change without a reversal is weak evidence.
		confirmed := doublePause || (surge && (reversal || (parallel && burst >= 2) || paused || settled || burst >= 2.4))
		weight := 0.25
		if confirmed {
			weight = 1 + math.Min(3, burst)
			if reversal || parallel {
				weight += 0.5
			}
		}
		options = append(options, liftCandidate{Transfer{From: a.index, To: b.index, Confirmed: confirmed}, weight})
	}
	if len(knots) >= 5 {
		landmarks := gestureLandmarks(path, knots)
		options = learnedLifts(path, landmarks, width, options)
		options = rhythmLifts(path, landmarks, width, options)
	}
	return chooseLifts(options)
}
