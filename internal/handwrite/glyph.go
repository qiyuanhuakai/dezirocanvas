package handwrite

import (
	"math"

	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

const (
	maxBezierDepth = 8
	dedupEpsilon   = 1e-4
	dedupEpsilonSq = dedupEpsilon * dedupEpsilon
)

// fixedToFloat converts a 26.6 fixed-point coordinate to float64 pixels.
func fixedToFloat(v fixed.Int26_6) float64 {
	return float64(v) / 64.0
}

// flattenTolerance computes an adaptive Bézier flatness tolerance (in px)
// scaled to the requested font size so glyphs stay smooth at both small and
// large sizes without producing excessive polygon vertices.
func flattenTolerance(fontSize float64) float64 {
	tol := fontSize * 0.008
	if tol < 0.12 {
		return 0.12
	}
	if tol > 0.35 {
		return 0.35
	}
	return tol
}

// flattenToleranceForStyle returns an adaptive Bézier flatness tolerance tailored
// to the active TextStyle. StylePrint uses tighter curve subdivision so cubic
// CFF sans-serif outlines stay razor-sharp at any DPI.
func flattenToleranceForStyle(fontSize float64, style TextStyle) float64 {
	if style == StylePrint {
		tol := fontSize * 0.004
		if tol < 0.08 {
			return 0.08
		}
		if tol > 0.22 {
			return 0.22
		}
		return tol
	}
	return flattenTolerance(fontSize)
}

// flattenSegments converts SFNT outline segments (MoveTo, LineTo, QuadTo,
// CubeTo) into closed polygon contours with finite coordinates.
//
// Coordinates are preserved in SFNT's Y-down coordinate frame (baseline at y=0,
// ascenders negative, descenders positive) and original contour winding is kept
// intact so both NonZero and EvenOdd rasterizers fill outer strokes and inner
// counters accurately.
func flattenSegments(segs sfnt.Segments, tolerance float64) [][][2]float64 {
	return flattenSegmentsWithMaxEdge(segs, tolerance, 0)
}

// flattenSegmentsWithMaxEdge flattens SFNT segments into closed contours and,
// when maxEdge > 0, subdivides long straight edges so smooth 2D hand-tremor
// contour warping bends straight strokes organically without creating kinks.
func flattenSegmentsWithMaxEdge(segs sfnt.Segments, tolerance, maxEdge float64) [][][2]float64 {
	if len(segs) == 0 {
		return nil
	}
	if tolerance <= 0 || math.IsNaN(tolerance) || math.IsInf(tolerance, 0) {
		tolerance = 0.2
	}
	if !isFinite(maxEdge) || maxEdge < 0 {
		maxEdge = 0
	}
	quadTolSq := 4.0 * tolerance * tolerance
	cubeTolSq := 16.0 * tolerance * tolerance

	var contours [][][2]float64
	var current [][2]float64
	var curX, curY float64
	hasCur := false

	appendPoint := func(x, y float64) {
		if !isFinite(x) || !isFinite(y) {
			return
		}
		pt := [2]float64{x, y}
		if len(current) > 0 && distSq2(current[len(current)-1], pt) <= dedupEpsilonSq {
			return
		}
		current = append(current, pt)
	}

	appendLine := func(x0, y0, x1, y1 float64) {
		if maxEdge > 0 {
			dx := x1 - x0
			dy := y1 - y0
			dist := math.Hypot(dx, dy)
			if dist > maxEdge {
				steps := int(math.Ceil(dist / maxEdge))
				if steps > 16 {
					steps = 16
				}
				for s := 1; s < steps; s++ {
					t := float64(s) / float64(steps)
					appendPoint(x0+dx*t, y0+dy*t)
				}
			}
		}
		appendPoint(x1, y1)
	}

	flushContour := func() {
		if len(current) == 0 {
			return
		}
		// Remove trailing point if it duplicates the contour start; rasterizers
		// close contours implicitly from the last vertex back to the first.
		for len(current) > 1 && distSq2(current[len(current)-1], current[0]) <= dedupEpsilonSq {
			current = current[:len(current)-1]
		}
		// Subdivide implicit closing edge if long and maxEdge is active.
		if maxEdge > 0 && len(current) >= 2 {
			last := current[len(current)-1]
			first := current[0]
			dx := first[0] - last[0]
			dy := first[1] - last[1]
			dist := math.Hypot(dx, dy)
			if dist > maxEdge {
				steps := int(math.Ceil(dist / maxEdge))
				if steps > 16 {
					steps = 16
				}
				for s := 1; s < steps; s++ {
					t := float64(s) / float64(steps)
					appendPoint(last[0]+dx*t, last[1]+dy*t)
				}
			}
		}
		if len(current) >= 3 && hasNonDegenerateExtent(current) {
			contours = append(contours, current)
		}
		current = nil
	}

	for _, seg := range segs {
		switch seg.Op {
		case sfnt.SegmentOpMoveTo:
			flushContour()
			x := fixedToFloat(seg.Args[0].X)
			y := fixedToFloat(seg.Args[0].Y)
			current = make([][2]float64, 0, 16)
			appendPoint(x, y)
			curX, curY = x, y
			hasCur = true

		case sfnt.SegmentOpLineTo:
			x := fixedToFloat(seg.Args[0].X)
			y := fixedToFloat(seg.Args[0].Y)
			if !hasCur {
				current = make([][2]float64, 0, 16)
				appendPoint(x, y)
				hasCur = true
			} else {
				appendLine(curX, curY, x, y)
			}
			curX, curY = x, y

		case sfnt.SegmentOpQuadTo:
			cx := fixedToFloat(seg.Args[0].X)
			cy := fixedToFloat(seg.Args[0].Y)
			x := fixedToFloat(seg.Args[1].X)
			y := fixedToFloat(seg.Args[1].Y)
			if !hasCur {
				current = make([][2]float64, 0, 16)
				appendPoint(cx, cy)
				curX, curY = cx, cy
				hasCur = true
			}
			flattenQuad(curX, curY, cx, cy, x, y, quadTolSq, 0, appendPoint)
			curX, curY = x, y

		case sfnt.SegmentOpCubeTo:
			c1x := fixedToFloat(seg.Args[0].X)
			c1y := fixedToFloat(seg.Args[0].Y)
			c2x := fixedToFloat(seg.Args[1].X)
			c2y := fixedToFloat(seg.Args[1].Y)
			x := fixedToFloat(seg.Args[2].X)
			y := fixedToFloat(seg.Args[2].Y)
			if !hasCur {
				current = make([][2]float64, 0, 16)
				appendPoint(c1x, c1y)
				curX, curY = c1x, c1y
				hasCur = true
			}
			flattenCube(curX, curY, c1x, c1y, c2x, c2y, x, y, cubeTolSq, 0, appendPoint)
			curX, curY = x, y
		}
	}
	flushContour()
	return contours
}

// flattenQuad adaptively subdivides a quadratic Bézier curve using De Casteljau
// splitting until its exact maximum midpoint deviation is within tolerance.
func flattenQuad(x0, y0, x1, y1, x2, y2, quadTolSq float64, depth int, emit func(x, y float64)) {
	// For a quadratic Bézier, the maximum deviation from the linear chord
	// occurs at t=0.5 with magnitude 0.5 * |P1 - (P0+P2)/2|.
	mx := 0.5 * (x0 + x2)
	my := 0.5 * (y0 + y2)
	dx := x1 - mx
	dy := y1 - my
	if depth >= maxBezierDepth || dx*dx+dy*dy <= quadTolSq {
		emit(x2, y2)
		return
	}

	q0x, q0y := 0.5*(x0+x1), 0.5*(y0+y1)
	q1x, q1y := 0.5*(x1+x2), 0.5*(y1+y2)
	rx, ry := 0.5*(q0x+q1x), 0.5*(q0y+q1y)

	flattenQuad(x0, y0, q0x, q0y, rx, ry, quadTolSq, depth+1, emit)
	flattenQuad(rx, ry, q1x, q1y, x2, y2, quadTolSq, depth+1, emit)
}

// flattenCube adaptively subdivides a cubic Bézier curve using De Casteljau
// splitting until its upper-bound deviation from the chord is within tolerance.
func flattenCube(x0, y0, x1, y1, x2, y2, x3, y3, cubeTolSq float64, depth int, emit func(x, y float64)) {
	// Upper bound on |B(t) - L(t)| is 0.25 * max(|3*P1 - 2*P0 - P3|, |3*P2 - P0 - 2*P3|).
	d1x := 3*x1 - 2*x0 - x3
	d1y := 3*y1 - 2*y0 - y3
	d2x := 3*x2 - x0 - 2*x3
	d2y := 3*y2 - y0 - 2*y3
	if depth >= maxBezierDepth || (d1x*d1x+d1y*d1y <= cubeTolSq && d2x*d2x+d2y*d2y <= cubeTolSq) {
		emit(x3, y3)
		return
	}

	p01x, p01y := 0.5*(x0+x1), 0.5*(y0+y1)
	p12x, p12y := 0.5*(x1+x2), 0.5*(y1+y2)
	p23x, p23y := 0.5*(x2+x3), 0.5*(y2+y3)

	p012x, p012y := 0.5*(p01x+p12x), 0.5*(p01y+p12y)
	p123x, p123y := 0.5*(p12x+p23x), 0.5*(p12y+p23y)

	midx, midy := 0.5*(p012x+p123x), 0.5*(p012y+p123y)

	flattenCube(x0, y0, p01x, p01y, p012x, p012y, midx, midy, cubeTolSq, depth+1, emit)
	flattenCube(midx, midy, p123x, p123y, p23x, p23y, x3, y3, cubeTolSq, depth+1, emit)
}

func distSq2(a, b [2]float64) float64 {
	dx := a[0] - b[0]
	dy := a[1] - b[1]
	return dx*dx + dy*dy
}

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func hasNonDegenerateExtent(pts [][2]float64) bool {
	minX, maxX := pts[0][0], pts[0][0]
	minY, maxY := pts[0][1], pts[0][1]
	for _, pt := range pts[1:] {
		if pt[0] < minX {
			minX = pt[0]
		}
		if pt[0] > maxX {
			maxX = pt[0]
		}
		if pt[1] < minY {
			minY = pt[1]
		}
		if pt[1] > maxY {
			maxY = pt[1]
		}
	}
	return (maxX-minX) > dedupEpsilon || (maxY-minY) > dedupEpsilon
}

// contoursBounds returns the tight axis-aligned bounding box of contours.
func contoursBounds(contours [][][2]float64) (minX, minY, maxX, maxY float64, ok bool) {
	minX = math.Inf(1)
	minY = math.Inf(1)
	maxX = math.Inf(-1)
	maxY = math.Inf(-1)
	for _, contour := range contours {
		for _, pt := range contour {
			if pt[0] < minX {
				minX = pt[0]
			}
			if pt[0] > maxX {
				maxX = pt[0]
			}
			if pt[1] < minY {
				minY = pt[1]
			}
			if pt[1] > maxY {
				maxY = pt[1]
			}
			ok = true
		}
	}
	if !ok {
		return 0, 0, 0, 0, false
	}
	return minX, minY, maxX, maxY, true
}

// stripTopDotContour removes the small floating dot contour from lowercase 'j'
// when composing Esperanto 'ĵ', preserving the main stem contour untouched.
func stripTopDotContour(contours [][][2]float64) [][][2]float64 {
	if len(contours) < 2 {
		return contours
	}
	_, gMinY, _, gMaxY, ok := contoursBounds(contours)
	if !ok {
		return contours
	}
	totalH := gMaxY - gMinY
	if totalH <= dedupEpsilon {
		return contours
	}
	midY := gMinY + totalH*0.48

	dotIdx := -1
	bestMaxY := math.Inf(1)
	for i, c := range contours {
		_, cMinY, _, cMaxY, cok := contoursBounds([][][2]float64{c})
		if !cok {
			continue
		}
		if (cMaxY-cMinY) < totalH*0.36 && cMaxY < midY && cMaxY < bestMaxY {
			bestMaxY = cMaxY
			dotIdx = i
		}
	}
	if dotIdx < 0 {
		return contours
	}
	out := make([][][2]float64, 0, len(contours)-1)
	for i, c := range contours {
		if i != dotIdx {
			out = append(out, c)
		}
	}
	return out
}

// extractTopDiacriticContour extracts the floating top diacritic contour from a
// precomposed accented glyph (such as 'û' or 'Û') so fonts lacking standalone
// U+02C6/U+02D8 glyphs can still compose Esperanto letters using their native
// type-designed accent marks.
func extractTopDiacriticContour(contours [][][2]float64) [][][2]float64 {
	if len(contours) < 2 {
		return nil
	}
	_, gMinY, _, gMaxY, ok := contoursBounds(contours)
	if !ok {
		return nil
	}
	totalH := gMaxY - gMinY
	if totalH <= dedupEpsilon {
		return nil
	}
	midY := gMinY + totalH*0.48

	bestIdx := -1
	bestMaxY := math.Inf(1)
	for i, c := range contours {
		_, cMinY, _, cMaxY, cok := contoursBounds([][][2]float64{c})
		if !cok {
			continue
		}
		if (cMaxY-cMinY) < totalH*0.45 && cMaxY < midY && cMaxY < bestMaxY {
			bestMaxY = cMaxY
			bestIdx = i
		}
	}
	if bestIdx < 0 {
		return nil
	}
	src := contours[bestIdx]
	cp := make([][2]float64, len(src))
	copy(cp, src)
	return [][][2]float64{cp}
}

// translateContours translates every vertex in contours by (tx, ty) without
// any organic warp, scale, shear, or tilt, returning the tight bounding box
// [minX, minY, maxX, maxY].
func translateContours(contours [][][2]float64, tx, ty float64) [4]float64 {
	minX := math.Inf(1)
	minY := math.Inf(1)
	maxX := math.Inf(-1)
	maxY := math.Inf(-1)
	hasAny := false
	for ci := range contours {
		contour := contours[ci]
		for pi := range contour {
			x := contour[pi][0] + tx
			y := contour[pi][1] + ty
			contour[pi][0] = x
			contour[pi][1] = y
			if x < minX {
				minX = x
			}
			if x > maxX {
				maxX = x
			}
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
			hasAny = true
		}
	}
	if !hasAny {
		return [4]float64{}
	}
	return [4]float64{minX, minY, maxX, maxY}
}

// synthBreveContour builds a single closed, smooth, slightly tapered U-shaped
// handwritten breve ('˘') polygon contour in Y-down local coordinates.
func synthBreveContour(width, depth, thickness float64) [][2]float64 {
	const samples = 12
	halfW := width * 0.5
	halfD := depth * 0.5

	type spinePt struct {
		x, y   float64
		nx, ny float64
		halfT  float64
	}
	spine := make([]spinePt, samples+1)
	for i := 0; i <= samples; i++ {
		t := float64(i) / float64(samples)
		u := t*2.0 - 1.0 // [-1, +1]
		// Slight organic asymmetry so the breve matches hand-drawn strokes.
		x := u * halfW
		y := halfD * (1.0 - u*u) - halfD*0.06*u
		tx := width
		ty := -4.0*halfD*u - 0.12*halfD
		tlen := math.Hypot(tx, ty)
		if tlen <= 1e-9 {
			tlen = 1
		}
		// Outward normal pointing upward (negative Y) for the upper edge.
		nx := ty / tlen
		ny := -tx / tlen
		// Calligraphic pen taper: slightly thicker in the trough, gently tapered tips.
		taper := 0.55 + 0.45*math.Sin(t*math.Pi)
		spine[i] = spinePt{x: x, y: y, nx: nx, ny: ny, halfT: thickness * 0.5 * taper}
	}

	contour := make([][2]float64, 0, (samples+1)*2+4)
	// Upper edge left -> right.
	for i := 0; i <= samples; i++ {
		s := spine[i]
		contour = append(contour, [2]float64{s.x + s.nx*s.halfT, s.y + s.ny*s.halfT})
	}
	// Rounded right tip.
	last := spine[samples]
	contour = append(contour, [2]float64{last.x + last.halfT*0.75, last.y - last.halfT*0.2})
	// Lower edge right -> left.
	for i := samples; i >= 0; i-- {
		s := spine[i]
		contour = append(contour, [2]float64{s.x - s.nx*s.halfT, s.y - s.ny*s.halfT})
	}
	// Rounded left tip.
	first := spine[0]
	contour = append(contour, [2]float64{first.x - first.halfT*0.75, first.y - first.halfT*0.2})
	return contour
}

// placeDiacriticAbove positions accent contours cleanly centered above base
// contours with the given vertical gap and returns the merged contour slice.
func placeDiacriticAbove(base, accent [][][2]float64, gap float64, alignUpper bool) [][][2]float64 {
	bMinX, bMinY, bMaxX, bMaxY, okBase := contoursBounds(base)
	aMinX, _, aMaxX, aMaxY, okAccent := contoursBounds(accent)
	if !okBase || !okAccent {
		return base
	}

	targetX := 0.5 * (bMinX + bMaxX)
	if alignUpper {
		// Center above the top portion of the glyph (ideal for 'ĥ' and 'ĵ').
		upperCutoff := bMinY + (bMaxY-bMinY)*0.36
		uMinX, uMaxX := math.Inf(1), math.Inf(-1)
		for _, c := range base {
			for _, pt := range c {
				if pt[1] <= upperCutoff {
					if pt[0] < uMinX {
						uMinX = pt[0]
					}
					if pt[0] > uMaxX {
						uMaxX = pt[0]
					}
				}
			}
		}
		if uMinX <= uMaxX {
			targetX = 0.5 * (uMinX + uMaxX)
		}
	}

	dx := targetX - 0.5*(aMinX+aMaxX)
	dy := (bMinY - gap) - aMaxY
	for ci := range accent {
		for pi := range accent[ci] {
			accent[ci][pi][0] += dx
			accent[ci][pi][1] += dy
		}
	}
	return append(base, accent...)
}

// organicTransformParams describes the multi-layered per-character handwriting
// transform: smooth 2D contour hand-tremor warp, independent X/Y scale
// proportion variance, natural pen slant shear, per-character tilt rotation,
// and final canvas translation.
type organicTransformParams struct {
	cx, cy   float64
	invHalfW float64
	invHalfH float64
	scaleX   float64
	scaleY   float64
	shearX   float64
	tiltRad  float64
	tx, ty   float64

	warpAmp float64
	fx, fy  [3]float64
	phx     [3]float64
	phy     [3]float64
	wAmp    [3]float64
}

func makeContourWarp(seed uint64, charIndex int, fontSize, intensity float64) (amp float64, fx, fy, phx, phy, wAmp [3]float64) {
	if intensity <= 0 || fontSize <= 0 {
		return 0, fx, fy, phx, phy, wAmp
	}
	// ~1.50% of fontSize total peak displacement across 3 low-frequency smooth
	// harmonics -> diffeomorphic (Jacobian > 0.90), never jagged, visibly unique
	// hand-drawn stroke curvature on repeated identical characters.
	amp = fontSize * 0.015 * intensity
	weights := [3]float64{0.50, 0.32, 0.18}
	freqLo := [3]float64{1.15, 1.95, 3.05}
	freqHi := [3]float64{1.65, 2.70, 4.05}

	for k := 0; k < 3; k++ {
		baseCh := uint64(30 + k*6)
		uAng := jitterSignedUnit(seed, charIndex, baseCh) * math.Pi
		uFreq := 0.5 * (jitterSignedUnit(seed, charIndex, baseCh+1) + 1.0)
		f := freqLo[k] + uFreq*(freqHi[k]-freqLo[k])
		sinA, cosA := math.Sincos(uAng)
		fx[k] = f * cosA
		fy[k] = f * sinA
		phx[k] = jitterSignedUnit(seed, charIndex, baseCh+2) * math.Pi
		phy[k] = jitterSignedUnit(seed, charIndex, baseCh+3) * math.Pi
		wAmp[k] = amp * weights[k]
	}
	return amp, fx, fy, phx, phy, wAmp
}

// transformContoursOrganic applies the full organic handwriting transformation
// pipeline to every vertex in contours and returns the resulting tight
// canvas-space bounding box [minX, minY, maxX, maxY].
func transformContoursOrganic(contours [][][2]float64, p organicTransformParams) [4]float64 {
	sinT, cosT := math.Sincos(p.tiltRad)
	minX := math.Inf(1)
	minY := math.Inf(1)
	maxX := math.Inf(-1)
	maxY := math.Inf(-1)
	hasAny := false
	doWarp := p.warpAmp > 0

	for ci := range contours {
		contour := contours[ci]
		for pi := range contour {
			dx := contour[pi][0] - p.cx
			dy := contour[pi][1] - p.cy

			if doWarp {
				nx := dx * p.invHalfW
				ny := dy * p.invHalfH
				wx := p.wAmp[0]*math.Sin(p.fx[0]*nx+p.fy[0]*ny+p.phx[0]) +
					p.wAmp[1]*math.Sin(p.fx[1]*nx+p.fy[1]*ny+p.phx[1]) +
					p.wAmp[2]*math.Cos(p.fx[2]*nx+p.fy[2]*ny+p.phx[2])
				wy := p.wAmp[0]*math.Sin(p.fx[0]*ny-p.fy[0]*nx+p.phy[0]) +
					p.wAmp[1]*math.Sin(p.fx[1]*ny-p.fy[1]*nx+p.phy[1]) +
					p.wAmp[2]*math.Cos(p.fx[2]*ny-p.fy[2]*nx+p.phy[2])
				dx += wx
				dy += wy
			}

			// Per-character organic proportion variance.
			dx *= p.scaleX
			dy *= p.scaleY

			// Consistent natural handwriting slant (horizontal shear around center).
			sx := dx + dy*p.shearX
			sy := dy

			// Per-character tilt rotation + canvas translation.
			rx := p.cx + sx*cosT - sy*sinT + p.tx
			ry := p.cy + sx*sinT + sy*cosT + p.ty
			contour[pi][0] = rx
			contour[pi][1] = ry

			if rx < minX {
				minX = rx
			}
			if rx > maxX {
				maxX = rx
			}
			if ry < minY {
				minY = ry
			}
			if ry > maxY {
				maxY = ry
			}
			hasAny = true
		}
	}
	if !hasAny {
		return [4]float64{}
	}
	return [4]float64{minX, minY, maxX, maxY}
}

// splitMix64 is a fast, high-quality 64-bit bijective hash/PRNG mixer.
func splitMix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

// jitterSignedUnit deterministically maps (seed, charIndex, channel) to a
// uniform float64 strictly within [-1.0, +1.0].
func jitterSignedUnit(seed uint64, charIndex int, channel uint64) float64 {
	const (
		idxMul  uint64 = 0xd6e8feb86659fd93
		chanMul uint64 = 0xa0761d6478bd642f
		max53   uint64 = (1 << 53) - 1
	)
	h := splitMix64(seed ^ (uint64(charIndex+1) * idxMul) ^ ((channel + 1) * chanMul))
	u := float64(h>>11) / float64(max53) // [0.0, 1.0]
	v := u*2.0 - 1.0                     // [-1.0, +1.0]
	if v < -1.0 {
		return -1.0
	}
	if v > 1.0 {
		return 1.0
	}
	return v
}

// jitterBellUnit returns a soft blended deterministic value in [-1.0, +1.0]
// with natural human spread (avoiding rigid grid uniformity while keeping
// expressive character-to-character individuality).
func jitterBellUnit(seed uint64, charIndex int, channelA, channelB uint64) float64 {
	return 0.72*jitterSignedUnit(seed, charIndex, channelA) +
		0.28*jitterSignedUnit(seed, charIndex, channelB)
}

// lineBaselineWave evaluates a smooth, deterministic multi-harmonic writing-line
// undulation in [-1.0, +1.0] along horizontal distance t (in em units) for a
// given (seed, lineIdx).
func lineBaselineWave(seed uint64, lineIdx int, t float64) float64 {
	p1 := jitterSignedUnit(seed, lineIdx*17+3, 70) * math.Pi
	p2 := jitterSignedUnit(seed, lineIdx*17+7, 71) * math.Pi
	p3 := jitterSignedUnit(seed, lineIdx*17+11, 72) * math.Pi
	return 0.50*math.Sin(0.24*t+p1) +
		0.32*math.Sin(0.57*t+p2) +
		0.18*math.Sin(1.05*t+p3)
}

// lineRhythmWave evaluates a smooth low-frequency horizontal spacing/tilt drift
// in [-1.0, +1.0] along horizontal distance t (in em units).
func lineRhythmWave(seed uint64, lineIdx int, t float64, salt uint64) float64 {
	p1 := jitterSignedUnit(seed, lineIdx*23+5, 80+salt) * math.Pi
	p2 := jitterSignedUnit(seed, lineIdx*23+13, 81+salt) * math.Pi
	return 0.62*math.Sin(0.31*t+p1) + 0.38*math.Sin(0.73*t+p2)
}
