package ink

import (
	"math"
	"time"
)

const (
	// DefaultBeautifyEpsilon is the default Douglas-Peucker tolerance (px).
	DefaultBeautifyEpsilon = 1.2
	// DefaultBeautifyCornerAngleDeg is the default sharp-corner preservation threshold.
	DefaultBeautifyCornerAngleDeg = 65.0
	// DefaultBeautifyMaxDeviation is the hard maximum deviation (px) allowed from
	// the user's raw stroke so post-stroke beautification never feels jumpy.
	DefaultBeautifyMaxDeviation = 1.5
)

// BeautifyConfig configures subtle post-stroke beautification ("悄悄美化").
type BeautifyConfig struct {
	// Enabled toggles post-stroke beautification (default true).
	Enabled bool
	// Epsilon is the Douglas-Peucker simplification tolerance in logical pixels (default 1.2).
	Epsilon float64
	// CornerAngleDeg is the turn-angle threshold in degrees for pinning sharp corners (default 65).
	CornerAngleDeg float64
	// MaxDeviation is the maximum allowed displacement from the original stroke in px (default 1.5).
	MaxDeviation float64
}

// DefaultBeautifyConfig returns subtle, Chinese-friendly post-stroke beautification defaults.
func DefaultBeautifyConfig() BeautifyConfig {
	return BeautifyConfig{
		Enabled:        true,
		Epsilon:        DefaultBeautifyEpsilon,
		CornerAngleDeg: DefaultBeautifyCornerAngleDeg,
		MaxDeviation:   DefaultBeautifyMaxDeviation,
	}
}

func sanitizeBeautifyConfig(cfg BeautifyConfig) BeautifyConfig {
	if !isFinite(cfg.Epsilon) || cfg.Epsilon <= 0 {
		cfg.Epsilon = DefaultBeautifyEpsilon
	}
	if !isFinite(cfg.CornerAngleDeg) || cfg.CornerAngleDeg <= 0 {
		cfg.CornerAngleDeg = DefaultBeautifyCornerAngleDeg
	}
	if !isFinite(cfg.MaxDeviation) || cfg.MaxDeviation <= 0 {
		cfg.MaxDeviation = DefaultBeautifyMaxDeviation
	}
	if cfg.Epsilon > cfg.MaxDeviation {
		cfg.Epsilon = cfg.MaxDeviation
	}
	return cfg
}

// BeautifyStroke performs subtle post-stroke beautification on a finished stroke:
//  1. Detects and pins sharp corners (>= CornerAngleDeg, e.g. 65°) so Chinese
//     turns (口, 日, 横折, 竖钩) stay exact.
//  2. Runs Douglas-Peucker simplification per smooth segment between pinned corners.
//  3. Resamples smooth segments using centripetal Catmull-Rom splines (α = 0.5)
//     while preserving monotonic timestamps.
//  4. Guarantees every output point stays within MaxDeviation (default 1.5px) of
//     the original stroke and every original point stays within MaxDeviation of
//     the beautified polyline, eliminating jarring jumps on pen-up.
func BeautifyStroke(points []RawPoint, cfg BeautifyConfig) []RawPoint {
	if len(points) == 0 {
		return nil
	}
	if !cfg.Enabled || len(points) < 3 {
		out := make([]RawPoint, len(points))
		copy(out, points)
		return out
	}

	cfg = sanitizeBeautifyConfig(cfg)

	// Extract finite points while preserving exact endpoints and timestamps.
	src := make([]RawPoint, 0, len(points))
	for _, p := range points {
		if isFinite(p.X) && isFinite(p.Y) {
			src = append(src, p)
		}
	}
	if len(src) < 3 {
		return src
	}

	// 1. Detect and pin sharp corners so DP and Catmull-Rom never round them.
	corners := detectPinnedCorners(src, cfg.CornerAngleDeg*math.Pi/180.0)

	out := make([]RawPoint, 0, len(src))
	for c := 0; c < len(corners)-1; c++ {
		segOrig := src[corners[c] : corners[c+1]+1]
		segSmooth := beautifySmoothSegment(segOrig, cfg.Epsilon, cfg.MaxDeviation)
		if c == 0 {
			out = append(out, segSmooth...)
		} else if len(segSmooth) > 1 {
			out = append(out, segSmooth[1:]...)
		}
	}
	if len(out) == 0 {
		return src
	}
	return out
}

// detectPinnedCorners returns strictly increasing indices including 0 and len(pts)-1,
// plus local-maximum apex indices where the polyline turns by >= cornerRad.
func detectPinnedCorners(pts []RawPoint, cornerRad float64) []int {
	n := len(pts)
	if n <= 2 {
		return []int{0, n - 1}
	}

	const minArmLen = 8.0
	angles := make([]float64, n)

	for i := 1; i < n-1; i++ {
		pi := pts[i].Vec2()

		// Find backward anchor at least minArmLen away along the polyline.
		prevIdx := i - 1
		for prevIdx > 0 && pts[prevIdx].Vec2().Dist(pi) < minArmLen {
			prevIdx--
		}
		// Find forward anchor at least minArmLen away along the polyline.
		nextIdx := i + 1
		for nextIdx < n-1 && pts[nextIdx].Vec2().Dist(pi) < minArmLen {
			nextIdx++
		}

		vIn := pi.Sub(pts[prevIdx].Vec2())
		vOut := pts[nextIdx].Vec2().Sub(pi)
		if vIn.Len() < 2.0 || vOut.Len() < 2.0 {
			continue
		}
		dot := clamp(vIn.Norm().Dot(vOut.Norm()), -1.0, 1.0)
		ang := math.Acos(dot)
		if ang >= cornerRad {
			angles[i] = ang
		}
	}

	// Non-maximum suppression: pick the single sharpest apex within each contiguous
	// corner cluster so each corner is pinned once at its exact vertex.
	pinned := []int{0}
	i := 1
	for i < n-1 {
		if angles[i] < cornerRad {
			i++
			continue
		}
		bestIdx := i
		bestAng := angles[i]
		j := i + 1
		for j < n-1 && (angles[j] >= cornerRad || pts[j].Vec2().Dist(pts[bestIdx].Vec2()) < minArmLen*0.75) {
			if angles[j] > bestAng {
				bestAng = angles[j]
				bestIdx = j
			}
			j++
		}
		if bestIdx > pinned[len(pinned)-1] && bestIdx < n-1 {
			pinned = append(pinned, bestIdx)
		}
		i = j
	}
	pinned = append(pinned, n-1)
	return pinned
}

func beautifySmoothSegment(orig []RawPoint, epsilon, maxDev float64) []RawPoint {
	if len(orig) <= 2 {
		cp := make([]RawPoint, len(orig))
		copy(cp, orig)
		return cp
	}

	// Pre-smooth micro-wobble onto the stroke centerline (preserving exact pinned
	// endpoints and clamping displacement) so Douglas-Peucker selects true centerline
	// knots rather than locking onto alternating jitter peaks.
	centerline := preSmoothRawSegment(orig, 2, maxDev*0.65)

	eps := epsilon
	for attempt := 0; attempt < 3; attempt++ {
		simplified := douglasPeucker(centerline, eps)
		resampled := resampleCentripetalCatmullRom(simplified)
		clamped := clampPointsToPolyline(resampled, orig, maxDev)

		// Verify reverse Hausdorff deviation: no original point exceeds maxDev
		// from the beautified segment.
		if maxPolylineDeviation(orig, clamped) <= maxDev+1e-6 {
			return clamped
		}
		eps *= 0.5
	}

	// Guaranteed safe fallback if an extreme micro-zig segment could not fit within maxDev.
	cp := make([]RawPoint, len(orig))
	copy(cp, orig)
	return cp
}

func preSmoothRawSegment(orig []RawPoint, passes int, maxShift float64) []RawPoint {
	n := len(orig)
	cur := make([]RawPoint, n)
	copy(cur, orig)
	if n < 3 || passes <= 0 {
		return cur
	}
	nxt := make([]RawPoint, n)
	maxShiftSq := maxShift * maxShift
	for p := 0; p < passes; p++ {
		nxt[0] = cur[0]
		nxt[n-1] = cur[n-1]
		for i := 1; i < n-1; i++ {
			sx := 0.25*cur[i-1].X + 0.5*cur[i].X + 0.25*cur[i+1].X
			sy := 0.25*cur[i-1].Y + 0.5*cur[i].Y + 0.25*cur[i+1].Y
			cand := Vec2{X: sx, Y: sy}
			o := orig[i].Vec2()
			if dSq := cand.DistSq(o); maxShift > 0 && dSq > maxShiftSq {
				d := math.Sqrt(dSq)
				cand = o.Add(cand.Sub(o).Scale(maxShift / d))
			}
			nxt[i] = RawPoint{X: cand.X, Y: cand.Y, T: orig[i].T}
		}
		cur, nxt = nxt, cur
	}
	return cur
}

func douglasPeucker(pts []RawPoint, epsilon float64) []RawPoint {
	n := len(pts)
	if n <= 2 {
		cp := make([]RawPoint, n)
		copy(cp, pts)
		return cp
	}

	keep := make([]bool, n)
	keep[0] = true
	keep[n-1] = true

	type span struct{ lo, hi int }
	stack := []span{{0, n - 1}}
	epsSq := epsilon * epsilon

	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]

		a := pts[cur.lo].Vec2()
		b := pts[cur.hi].Vec2()
		maxDistSq := -1.0
		maxIdx := -1
		for i := cur.lo + 1; i < cur.hi; i++ {
			dSq := distSqPointToSegment(pts[i].Vec2(), a, b)
			if dSq > maxDistSq {
				maxDistSq = dSq
				maxIdx = i
			}
		}
		if maxDistSq > epsSq && maxIdx > cur.lo && maxIdx < cur.hi {
			keep[maxIdx] = true
			stack = append(stack, span{cur.lo, maxIdx}, span{maxIdx, cur.hi})
		}
	}

	out := make([]RawPoint, 0, n)
	for i, p := range pts {
		if keep[i] {
			out = append(out, p)
		}
	}
	return out
}

func resampleCentripetalCatmullRom(ctrl []RawPoint) []RawPoint {
	m := len(ctrl)
	if m <= 2 {
		cp := make([]RawPoint, m)
		copy(cp, ctrl)
		return cp
	}

	out := make([]RawPoint, 0, m*4)
	out = append(out, ctrl[0])

	for i := 0; i < m-1; i++ {
		p1 := ctrl[i]
		p2 := ctrl[i+1]

		var p0 Vec2
		if i == 0 {
			// Reflected phantom point preserves natural tangent at pinned start corner.
			p0 = p1.Vec2().Scale(2.0).Sub(p2.Vec2())
		} else {
			p0 = ctrl[i-1].Vec2()
		}

		var p3 Vec2
		if i+2 >= m {
			// Reflected phantom point preserves natural tangent at pinned end corner.
			p3 = p2.Vec2().Scale(2.0).Sub(p1.Vec2())
		} else {
			p3 = ctrl[i+2].Vec2()
		}

		chord := p1.Vec2().Dist(p2.Vec2())
		steps := int(math.Ceil(chord / 3.0))
		if steps < 2 {
			steps = 2
		}
		if steps > 16 {
			steps = 16
		}

		hasTime := !p1.T.IsZero() && !p2.T.IsZero()
		var dt time.Duration
		if hasTime {
			dt = p2.T.Sub(p1.T)
		}

		for s := 1; s < steps; s++ {
			u := float64(s) / float64(steps)
			pt := evalCentripetalCatmullRom(p0, p1.Vec2(), p2.Vec2(), p3, u)
			var ts time.Time
			if hasTime {
				ts = p1.T.Add(time.Duration(float64(dt) * u))
			}
			out = append(out, RawPoint{X: pt.X, Y: pt.Y, T: ts})
		}
		out = append(out, p2)
	}
	return out
}

// evalCentripetalCatmullRom evaluates a centripetal Catmull-Rom spline (α = 0.5)
// between p1 (u=0) and p2 (u=1) using the Barry-Goldman pyramidal algorithm.
func evalCentripetalCatmullRom(p0, p1, p2, p3 Vec2, u float64) Vec2 {
	knotStep := func(a, b Vec2) float64 {
		d := a.Dist(b)
		if d < 1e-4 {
			d = 1e-4
		}
		return math.Sqrt(d) // α = 0.5 (centripetal)
	}

	t0 := 0.0
	t1 := t0 + knotStep(p0, p1)
	t2 := t1 + knotStep(p1, p2)
	t3 := t2 + knotStep(p2, p3)

	t := t1 + (t2-t1)*clamp(u, 0, 1)

	lerpKnot := func(a, b Vec2, ta, tb float64) Vec2 {
		denom := tb - ta
		if math.Abs(denom) < 1e-9 {
			return a
		}
		w := (t - ta) / denom
		return a.Lerp(b, w)
	}

	a1 := lerpKnot(p0, p1, t0, t1)
	a2 := lerpKnot(p1, p2, t1, t2)
	a3 := lerpKnot(p2, p3, t2, t3)

	b1 := lerpKnot(a1, a2, t0, t2)
	b2 := lerpKnot(a2, a3, t1, t3)

	return lerpKnot(b1, b2, t1, t2)
}

func clampPointsToPolyline(pts, ref []RawPoint, maxDev float64) []RawPoint {
	if len(pts) <= 2 || len(ref) < 2 {
		return pts
	}
	out := make([]RawPoint, len(pts))
	copy(out, pts)
	maxDevSq := maxDev * maxDev
	for i := 1; i < len(out)-1; i++ {
		p := out[i].Vec2()
		closest, dSq := closestPointOnRawPolyline(p, ref)
		if dSq > maxDevSq {
			d := math.Sqrt(dSq)
			// Pull back smoothly onto the maxDev envelope around the original stroke.
			ratio := (maxDev * 0.98) / d
			clamped := closest.Add(p.Sub(closest).Scale(ratio))
			out[i].X = clamped.X
			out[i].Y = clamped.Y
		}
	}
	return out
}

func maxPolylineDeviation(src, target []RawPoint) float64 {
	if len(src) == 0 || len(target) == 0 {
		return 0
	}
	maxSq := 0.0
	for _, p := range src {
		_, dSq := closestPointOnRawPolyline(p.Vec2(), target)
		if dSq > maxSq {
			maxSq = dSq
		}
	}
	return math.Sqrt(maxSq)
}

func closestPointOnRawPolyline(p Vec2, poly []RawPoint) (Vec2, float64) {
	if len(poly) == 0 {
		return p, 0
	}
	if len(poly) == 1 {
		c := poly[0].Vec2()
		return c, p.DistSq(c)
	}
	bestPt := poly[0].Vec2()
	bestSq := math.Inf(1)
	for i := 1; i < len(poly); i++ {
		a := poly[i-1].Vec2()
		b := poly[i].Vec2()
		ab := b.Sub(a)
		abLenSq := ab.LenSq()
		var proj Vec2
		if abLenSq <= 1e-12 {
			proj = a
		} else {
			t := clamp(p.Sub(a).Dot(ab)/abLenSq, 0, 1)
			proj = a.Add(ab.Scale(t))
		}
		dSq := p.DistSq(proj)
		if dSq < bestSq {
			bestSq = dSq
			bestPt = proj
		}
	}
	return bestPt, bestSq
}
