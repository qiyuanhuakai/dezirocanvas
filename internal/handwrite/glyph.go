package handwrite

import (
	"math"

	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

const (
	maxBezierDepth   = 8
	dedupEpsilon     = 1e-4
	dedupEpsilonSq   = dedupEpsilon * dedupEpsilon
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

// flattenSegments converts SFNT outline segments (MoveTo, LineTo, QuadTo,
// CubeTo) into closed polygon contours with finite coordinates.
//
// Coordinates are preserved in SFNT's Y-down coordinate frame (baseline at y=0,
// ascenders negative, descenders positive) and original contour winding is kept
// intact so both NonZero and EvenOdd rasterizers fill outer strokes and inner
// counters accurately.
func flattenSegments(segs sfnt.Segments, tolerance float64) [][][2]float64 {
	if len(segs) == 0 {
		return nil
	}
	if tolerance <= 0 || math.IsNaN(tolerance) || math.IsInf(tolerance, 0) {
		tolerance = 0.2
	}
	quadTolSq := 4.0 * tolerance * tolerance
	cubeTolSq := 16.0 * tolerance * tolerance

	var contours [][][2]float64
	var current [][2]float64
	var curX, curY float64
	hasCur := false

	flushContour := func() {
		if len(current) == 0 {
			return
		}
		// Remove trailing point if it duplicates the contour start; rasterizers
		// close contours implicitly from the last vertex back to the first.
		for len(current) > 1 && distSq2(current[len(current)-1], current[0]) <= dedupEpsilonSq {
			current = current[:len(current)-1]
		}
		if len(current) >= 3 && hasNonDegenerateExtent(current) {
			contours = append(contours, current)
		}
		current = nil
	}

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
				hasCur = true
			}
			appendPoint(x, y)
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

// transformContours rotates every vertex in contours around local visual center
// (cx, cy) by tiltRad and translates it by (tx, ty), returning the resulting
// tight canvas-space bounding box [minX, minY, maxX, maxY].
func transformContours(contours [][][2]float64, cx, cy, tiltRad, tx, ty float64) [4]float64 {
	sinT, cosT := math.Sincos(tiltRad)
	minX := math.Inf(1)
	minY := math.Inf(1)
	maxX := math.Inf(-1)
	maxY := math.Inf(-1)
	hasAny := false

	for ci := range contours {
		contour := contours[ci]
		for pi := range contour {
			dx := contour[pi][0] - cx
			dy := contour[pi][1] - cy
			rx := cx + dx*cosT - dy*sinT + tx
			ry := cy + dx*sinT + dy*cosT + ty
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
