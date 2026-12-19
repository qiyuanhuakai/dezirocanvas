package ink

import (
	"math"
	"time"
)

const (
	// halfPressureVelocity is the writing velocity (px/s) at which simulated
	// pressure equals 0.5 in the inverse velocity-to-radius mapping.
	halfPressureVelocity = 480.0
	// pressureLowPassAlpha controls how smoothly stroke width responds to
	// instantaneous speed changes (lower = smoother width transitions).
	pressureLowPassAlpha = 0.25
	// capSegments is the number of polyline segments used for rounded caps and
	// outer corner arcs.
	capSegments = 10
)

// GenerateStrokeOutline converts a sequence of filtered points into a closed
// 2D polygon ([][2]float64) suitable for GPU FillPath rasterization.
//
// Behavior by style.Mode:
//   - ToolPen: Pure Go port of perfect-freehand (velocity-to-radius inverse
//     mapping with low-pass pressure smoothing, start/end taper with trailing
//     velocity direction tip, sharp-corner outer arcs, and left/right tangent
//     normal offset polygon).
//   - ToolHighlighter: Uniform-width rounded-cap stroke with zero thinning/taper.
//   - ToolLaser: Clean, responsive stroke with gentle velocity taper.
func GenerateStrokeOutline(points []RawPoint, style StrokeStyle) [][2]float64 {
	return GenerateStrokeOutlineWithOptions(points, style, true)
}

// GenerateStrokeOutlineWithOptions is like GenerateStrokeOutline but lets the
// caller indicate whether the stroke is complete (pen-up) or still active.
// While incomplete, trailing velocity tip extension is toned down slightly to
// avoid cursor jitter at the live nib.
func GenerateStrokeOutlineWithOptions(points []RawPoint, style StrokeStyle, isComplete bool) [][2]float64 {
	if len(points) == 0 {
		return nil
	}
	baseWidth := style.BaseWidth
	if baseWidth <= 0 {
		baseWidth = 4.0
	}
	halfW := baseWidth * 0.5

	// Deduplicate coincident consecutive samples while keeping endpoints.
	pts := cleanPoints(points)
	if len(pts) == 0 {
		return nil
	}

	// Single point or micro-dot (e.g. tap / Chinese 点): render a clean circular dot.
	totalLen := polylineLength(pts)
	if len(pts) == 1 || totalLen < 0.5 {
		r := halfW
		if style.Mode == ToolPen && style.Thinning > 0 {
			// A brief press/dwell produces a slightly fuller ink dot.
			r = halfW * (1.0 + 0.25*clamp(style.Thinning, 0, 1))
		}
		return generateCirclePolygon(pts[0].Vec2(), math.Max(r, 0.5), 16)
	}

	// Highlighter mode: uniform width, zero thinning, zero taper, rounded caps.
	effectiveStyle := style
	effectiveStyle.BaseWidth = baseWidth
	if style.Mode == ToolHighlighter {
		effectiveStyle.Thinning = 0
		effectiveStyle.StartTaper = 0
		effectiveStyle.EndTaper = 0
	}

	return generateFreehandOutline(pts, effectiveStyle, isComplete)
}

type strokeSample struct {
	pos      Vec2
	dir      Vec2    // unit direction from previous sample
	dist     float64 // distance from previous sample
	cumDist  float64 // cumulative arc length
	radius   float64
	pressure float64
}

func generateFreehandOutline(pts []RawPoint, style StrokeStyle, isComplete bool) [][2]float64 {
	n := len(pts)
	halfW := style.BaseWidth * 0.5
	thinning := clamp(style.Thinning, 0, 1)
	minRadius := math.Max(halfW*0.18, 0.35)

	samples := make([]strokeSample, n)
	samples[0] = strokeSample{
		pos:      pts[0].Vec2(),
		pressure: 0.55,
	}

	// Pass 1: compute per-sample distance, direction, velocity, and low-pass
	// smoothed inverse-velocity pressure.
	hasValidTime := hasMonotonicTimestamps(pts)
	smoothedPressure := 0.6
	cumDist := 0.0

	for i := 1; i < n; i++ {
		prev := pts[i-1]
		curr := pts[i]
		delta := curr.Vec2().Sub(prev.Vec2())
		d := delta.Len()
		cumDist += d

		dir := Vec2{X: 1, Y: 0}
		if d > 1e-9 {
			dir = delta.Scale(1.0 / d)
		} else if i > 1 {
			dir = samples[i-1].dir
		}

		// Inverse velocity-to-pressure mapping:
		// Slow / dwell -> pressure ~ 1.0 (thicker)
		// Fast drag    -> pressure ~ 0.0 (thinner)
		var rawPressure float64
		if hasValidTime {
			dt := curr.T.Sub(prev.T).Seconds()
			if dt <= 1e-5 {
				dt = 1.0 / 120.0
			}
			vel := d / dt
			// Smooth monotonic inverse curve: 1 / (1 + (v / v_half)^1.15)
			rawPressure = 1.0 / (1.0 + math.Pow(vel/halfPressureVelocity, 1.15))
		} else {
			// Fallback spatial velocity simulation (matching perfect-freehand).
			sp := math.Min(1.0, d/math.Max(style.BaseWidth*2.5, 1.0))
			rawPressure = clamp(1.0-sp, 0.05, 1.0)
		}

		// Low-pass filter simulated pressure so width varies organically.
		smoothedPressure = smoothedPressure + (rawPressure-smoothedPressure)*pressureLowPassAlpha

		samples[i] = strokeSample{
			pos:      curr.Vec2(),
			dir:      dir,
			dist:     d,
			cumDist:  cumDist,
			pressure: smoothedPressure,
		}
	}
	if n > 1 {
		samples[0].dir = samples[1].dir
		samples[0].pressure = samples[1].pressure
	}

	totalLen := cumDist
	if totalLen <= 1e-6 {
		return generateCirclePolygon(pts[0].Vec2(), halfW, 16)
	}

	// Scale start/end tapers down proportionally on very short strokes so they
	// never overlap awkwardly.
	startTaper := math.Max(style.StartTaper, 0)
	endTaper := math.Max(style.EndTaper, 0)
	if startTaper+endTaper > totalLen*0.85 {
		scale := (totalLen * 0.85) / (startTaper + endTaper)
		startTaper *= scale
		endTaper *= scale
	}

	// Pass 2: map smoothed pressure + taper envelope to radius per sample.
	for i := 0; i < n; i++ {
		// Center pressure around 0.5 so medium speed ≈ BaseWidth, slow/dwell is
		// thicker, and fast strokes thin out cleanly.
		r := halfW * (1.0 + thinning*(samples[i].pressure-0.5)*1.15)
		if r < minRadius {
			r = minRadius
		}

		// Start taper: smooth ramp-up from subtle tip.
		if startTaper > 0 && samples[i].cumDist < startTaper {
			t := clamp(samples[i].cumDist/startTaper, 0, 1)
			ease := t * (2.0 - t) // quadratic ease-out
			r *= 0.18 + 0.82*ease
		}

		// End taper: smooth calligraphic attenuation toward trailing tip.
		rem := totalLen - samples[i].cumDist
		if endTaper > 0 && rem < endTaper {
			u := clamp(rem/endTaper, 0, 1)
			ease := u * u // quadratic ease-in toward sharp tip
			minEndFactor := 0.05
			if !isComplete {
				minEndFactor = 0.20
			}
			r *= minEndFactor + (1.0-minEndFactor)*ease
		}

		samples[i].radius = math.Max(r, 0.12)
	}

	// Pass 3: compute left and right normal-offset contours with outer arc caps
	// at sharp corners (prevents self-intersection on Chinese 竖钩 / 横折 turns).
	leftPts := make([][2]float64, 0, n+16)
	rightPts := make([][2]float64, 0, n+16)

	for i := 0; i < n; i++ {
		s := samples[i]
		var tangent Vec2
		isSharpCorner := false

		switch {
		case i == 0:
			tangent = samples[1].dir
		case i == n-1:
			tangent = samples[n-1].dir
		default:
			prevDir := samples[i].dir
			nextDir := samples[i+1].dir
			dot := clamp(prevDir.Dot(nextDir), -1, 1)
			// Sharp turn (> ~75 degrees): emit rounded outer cap around vertex.
			if dot < 0.25 {
				isSharpCorner = true
			}
			sum := prevDir.Add(nextDir)
			if sum.LenSq() <= 1e-8 {
				tangent = prevDir
			} else {
				tangent = sum.Norm()
			}
		}

		if isSharpCorner {
			prevDir := samples[i].dir
			nextDir := samples[i+1].dir
			prevLeft := prevDir.PerpLeft()
			nextLeft := nextDir.PerpLeft()
			prevRight := prevDir.PerpRight()
			nextRight := nextDir.PerpRight()
			cross := prevDir.Cross(nextDir)

			if cross > 0 {
				// Leftward turn: right side is outer -> arc on right, miter/join on left.
				leftPts = append(leftPts, s.pos.Add(tangent.PerpLeft().Scale(s.radius)).ToArray())
				appendArc(&rightPts, s.pos, prevRight, nextRight, s.radius, 5, true)
			} else {
				// Rightward turn: left side is outer -> arc on left, join on right.
				appendArc(&leftPts, s.pos, prevLeft, nextLeft, s.radius, 5, false)
				rightPts = append(rightPts, s.pos.Add(tangent.PerpRight().Scale(s.radius)).ToArray())
			}
			continue
		}

		nLeft := tangent.PerpLeft()
		leftPts = append(leftPts, s.pos.Add(nLeft.Scale(s.radius)).ToArray())
		rightPts = append(rightPts, s.pos.Sub(nLeft.Scale(s.radius)).ToArray())
	}

	// Pass 4: End cap (tapered trailing-velocity tip vs rounded semicircular cap).
	last := samples[n-1]
	endCap := make([][2]float64, 0, capSegments+2)
	if endTaper > 0 {
		trailDir := computeTrailingDirection(pts)
		if trailDir.LenSq() <= 1e-9 {
			trailDir = last.dir
		}
		// Extend a natural calligraphic tip slightly along trailing velocity direction.
		tipExt := math.Min(last.radius*2.2+halfW*0.45, math.Max(endTaper*0.25, 1.5))
		if !isComplete {
			tipExt *= 0.4
		}
		tip := last.pos.Add(trailDir.Scale(tipExt))
		endCap = append(endCap, tip.ToArray())
	} else {
		nLeft := last.dir.PerpLeft()
		nRight := last.dir.PerpRight()
		appendArc(&endCap, last.pos, nLeft, nRight, last.radius, capSegments, false)
	}

	// Pass 5: Start cap (tapered start tip vs rounded semicircular cap).
	first := samples[0]
	startCap := make([][2]float64, 0, capSegments+2)
	if startTaper > 0 {
		tip := first.pos.Sub(first.dir.Scale(math.Min(first.radius*1.4, halfW*0.5)))
		startCap = append(startCap, tip.ToArray())
	} else {
		nRight := first.dir.PerpRight()
		nLeft := first.dir.PerpLeft()
		appendArc(&startCap, first.pos, nRight, nLeft, first.radius, capSegments, false)
	}

	// Assemble closed polygon: left forward -> endCap -> right reversed -> startCap.
	outline := make([][2]float64, 0, len(leftPts)+len(endCap)+len(rightPts)+len(startCap))
	outline = append(outline, leftPts...)
	outline = append(outline, endCap...)
	for i := len(rightPts) - 1; i >= 0; i-- {
		outline = append(outline, rightPts[i])
	}
	outline = append(outline, startCap...)
	return outline
}

// computeTrailingDirection calculates a recency-weighted velocity direction from
// the final frames of the stroke so end-taper tips follow natural hand flicks.
func computeTrailingDirection(pts []RawPoint) Vec2 {
	n := len(pts)
	if n < 2 {
		return Vec2{}
	}
	window := 5
	if n-1 < window {
		window = n - 1
	}
	var accum Vec2
	for k := 0; k < window; k++ {
		i := n - 1 - k
		d := pts[i].Vec2().Sub(pts[i-1].Vec2())
		l := d.Len()
		if l <= 1e-9 {
			continue
		}
		// Higher weight for segments closest to pen-up.
		w := float64(window - k)
		accum = accum.Add(d.Scale(w / l))
	}
	return accum.Norm()
}

// GenerateShapeOutline creates crisp vector outlines for a snapped geometric
// primitive (Line, Arrow, Rectangle, Ellipse).
//
// Returns:
//   - outline: always a single closed polygon suitable for single-polygon FillPath
//     (for hollow Rect/Ellipse, outer and inner rings are joined with opposite
//     winding via a clean slit bridge so even naive FillPath draws a hollow frame).
//   - contours: for hollow shapes (Rect, Ellipse), returns [outerCW, innerCCW]
//     as separate subpaths so multi-subpath renderers can render zero-seam rings;
//     nil for single-contour shapes (Line, Arrow).
func GenerateShapeOutline(shape *SnappedShape, style StrokeStyle) (outline [][2]float64, contours [][][2]float64) {
	if shape == nil {
		return nil, nil
	}
	width := style.BaseWidth
	if width <= 0 {
		width = 4.0
	}
	halfW := width * 0.5

	switch shape.Kind {
	case ShapeLine:
		return generateCapsuleOutline(shape.Start, shape.End, halfW), nil
	case ShapeArrow:
		return generateArrowOutline(shape.Start, shape.End, halfW), nil
	case ShapeRect:
		return generateHollowRectOutline(shape.Rect, halfW)
	case ShapeEllipse:
		return generateHollowEllipseOutline(shape.Center, shape.RadiusX, shape.RadiusY, halfW)
	default:
		return nil, nil
	}
}

// BuildStroke constructs a complete Stroke with generated Outline, Contours,
// Bounds, and timestamps. If snapped != nil, it generates crisp geometric
// outlines for the snapped shape; otherwise it generates the freehand outline.
func BuildStroke(points []RawPoint, style StrokeStyle, snapped *SnappedShape) *Stroke {
	ptsCopy := make([]RawPoint, len(points))
	copy(ptsCopy, points)

	s := &Stroke{
		Points:       ptsCopy,
		Style:        style,
		Bounds:       EmptyRect(),
		SnappedShape: snapped.Clone(),
	}
	if len(ptsCopy) > 0 {
		s.CreatedAt = ptsCopy[0].T
		s.FinishedAt = ptsCopy[len(ptsCopy)-1].T
	}
	if s.CreatedAt.IsZero() {
		now := time.Now()
		s.CreatedAt = now
		if s.FinishedAt.IsZero() {
			s.FinishedAt = now
		}
	}

	if snapped != nil && snapped.Kind != ShapeNone {
		s.Outline, s.Contours = GenerateShapeOutline(snapped, style)
	} else {
		s.Outline = GenerateStrokeOutline(ptsCopy, style)
	}
	ensureStrokeBounds(s)
	return s
}

func generateCapsuleOutline(start, end Vec2, r float64) [][2]float64 {
	delta := end.Sub(start)
	if delta.Len() < 1e-6 {
		return generateCirclePolygon(start, r, 16)
	}
	dir := delta.Norm()
	nLeft := dir.PerpLeft()
	nRight := dir.PerpRight()

	pts := make([][2]float64, 0, 2*capSegments+4)
	pts = append(pts, start.Add(nLeft.Scale(r)).ToArray())
	pts = append(pts, end.Add(nLeft.Scale(r)).ToArray())
	appendArc(&pts, end, nLeft, nRight, r, capSegments, false)
	pts = append(pts, end.Add(nRight.Scale(r)).ToArray())
	pts = append(pts, start.Add(nRight.Scale(r)).ToArray())
	appendArc(&pts, start, nRight, nLeft, r, capSegments, false)
	return pts
}

// generateArrowOutline builds a single unified, non-self-intersecting closed
// polygon for a presentation arrow (rounded-tail shaft + sharp triangular head).
func generateArrowOutline(start, end Vec2, halfW float64) [][2]float64 {
	delta := end.Sub(start)
	length := delta.Len()
	if length < 1e-6 {
		return generateCirclePolygon(start, halfW, 16)
	}
	dir := delta.Norm()
	nLeft := dir.PerpLeft()
	nRight := dir.PerpRight()

	headLen := clamp(halfW*6.5, 14.0, math.Min(length*0.35, 36.0))
	headHalfW := math.Max(headLen*0.52, halfW*2.4)
	neck := end.Sub(dir.Scale(headLen))

	// Single clean polygon:
	// tailLeft -> neckLeft -> leftBarb -> tip -> rightBarb -> neckRight -> tailRight -> tailCap
	pts := make([][2]float64, 0, capSegments+10)
	pts = append(pts,
		start.Add(nLeft.Scale(halfW)).ToArray(),
		neck.Add(nLeft.Scale(halfW)).ToArray(),
		neck.Add(nLeft.Scale(headHalfW)).ToArray(),
		end.ToArray(),
		neck.Add(nRight.Scale(headHalfW)).ToArray(),
		neck.Add(nRight.Scale(halfW)).ToArray(),
		start.Add(nRight.Scale(halfW)).ToArray(),
	)
	appendArc(&pts, start, nRight, nLeft, halfW, capSegments, false)
	return pts
}

func generateHollowRectOutline(r Rect, halfW float64) ([][2]float64, [][][2]float64) {
	if r.IsEmpty() {
		return nil, nil
	}
	outerRect := r.Expand(halfW)
	// Outer loop clockwise (screen Y-down: TL -> TR -> BR -> BL).
	outer := [][2]float64{
		{outerRect.MinX, outerRect.MinY},
		{outerRect.MaxX, outerRect.MinY},
		{outerRect.MaxX, outerRect.MaxY},
		{outerRect.MinX, outerRect.MaxY},
	}

	innerMinX := r.MinX + halfW
	innerMaxX := r.MaxX - halfW
	innerMinY := r.MinY + halfW
	innerMaxY := r.MaxY - halfW
	if innerMinX >= innerMaxX-0.5 || innerMinY >= innerMaxY-0.5 {
		// Stroke width fills the entire rectangle -> solid outer polygon.
		return outer, nil
	}

	// Inner loop counter-clockwise (TL -> BL -> BR -> TR) for opposite winding.
	inner := [][2]float64{
		{innerMinX, innerMinY},
		{innerMinX, innerMaxY},
		{innerMaxX, innerMaxY},
		{innerMaxX, innerMinY},
	}

	contours := [][][2]float64{outer, inner}
	slit := joinHollowRing(outer, inner)
	return slit, contours
}

func generateHollowEllipseOutline(center Vec2, rx, ry, halfW float64) ([][2]float64, [][][2]float64) {
	if rx <= 0 || ry <= 0 {
		return generateCirclePolygon(center, math.Max(halfW, 1), 16), nil
	}
	const segs = 64
	outRx := rx + halfW
	outRy := ry + halfW
	outer := make([][2]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		outer[i] = [2]float64{
			center.X + outRx*math.Cos(ang),
			center.Y + outRy*math.Sin(ang),
		}
	}

	inRx := rx - halfW
	inRy := ry - halfW
	if inRx <= 0.5 || inRy <= 0.5 {
		return outer, nil
	}
	// Opposite winding for inner cutout.
	inner := make([][2]float64, segs)
	for i := 0; i < segs; i++ {
		ang := -2.0 * math.Pi * float64(i) / float64(segs)
		inner[i] = [2]float64{
			center.X + inRx*math.Cos(ang),
			center.Y + inRy*math.Sin(ang),
		}
	}

	contours := [][][2]float64{outer, inner}
	slit := joinHollowRing(outer, inner)
	return slit, contours
}

// joinHollowRing joins an outer CW ring and an inner CCW ring into a single
// closed polygon via a zero-width slit at vertex 0 so single-polygon FillPath
// still renders a hollow shape under both NonZero and EvenOdd fill rules.
func joinHollowRing(outer, inner [][2]float64) [][2]float64 {
	out := make([][2]float64, 0, len(outer)+len(inner)+2)
	out = append(out, outer...)
	out = append(out, outer[0])
	out = append(out, inner...)
	out = append(out, inner[0])
	return out
}

func generateCirclePolygon(center Vec2, r float64, segs int) [][2]float64 {
	if segs < 8 {
		segs = 8
	}
	pts := make([][2]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		pts[i] = [2]float64{
			center.X + r*math.Cos(ang),
			center.Y + r*math.Sin(ang),
		}
	}
	return pts
}

// appendArc appends intermediate points along the circular arc centered at
// center with radius r from unit vector fromDir to toDir.
// If ccw is false, sweeps clockwise (decreasing angle in math coords / positive
// turn in screen coords depending on orientation); chooses the shorter sweep
// consistent with outer cap direction.
func appendArc(dst *[][2]float64, center, fromDir, toDir Vec2, r float64, segments int, ccw bool) {
	if segments < 2 || r <= 0 {
		return
	}
	a0 := math.Atan2(fromDir.Y, fromDir.X)
	a1 := math.Atan2(toDir.Y, toDir.X)
	delta := a1 - a0
	if ccw {
		for delta <= 0 {
			delta += 2.0 * math.Pi
		}
		if delta > math.Pi*1.5 {
			delta -= 2.0 * math.Pi
		}
	} else {
		for delta >= 0 {
			delta -= 2.0 * math.Pi
		}
		if delta < -math.Pi*1.5 {
			delta += 2.0 * math.Pi
		}
	}
	for i := 1; i < segments; i++ {
		t := float64(i) / float64(segments)
		ang := a0 + delta*t
		*dst = append(*dst, [2]float64{
			center.X + r*math.Cos(ang),
			center.Y + r*math.Sin(ang),
		})
	}
}

func cleanPoints(points []RawPoint) []RawPoint {
	if len(points) == 0 {
		return nil
	}
	out := make([]RawPoint, 0, len(points))
	out = append(out, points[0])
	for i := 1; i < len(points); i++ {
		prev := out[len(out)-1]
		curr := points[i]
		dx := curr.X - prev.X
		dy := curr.Y - prev.Y
		if dx*dx+dy*dy >= 0.04 { // >= 0.2px
			out = append(out, curr)
		}
	}
	// Preserve final timestamp if last raw point was skipped due to dwell.
	if len(points) > 1 && len(out) > 0 {
		lastRaw := points[len(points)-1]
		if !lastRaw.T.IsZero() && lastRaw.T.After(out[len(out)-1].T) {
			out[len(out)-1].T = lastRaw.T
		}
	}
	return out
}

func polylineLength(pts []RawPoint) float64 {
	total := 0.0
	for i := 1; i < len(pts); i++ {
		total += pts[i].Vec2().Dist(pts[i-1].Vec2())
	}
	return total
}

func hasMonotonicTimestamps(pts []RawPoint) bool {
	if len(pts) < 2 {
		return false
	}
	if pts[0].T.IsZero() || pts[len(pts)-1].T.IsZero() {
		return false
	}
	return pts[len(pts)-1].T.Sub(pts[0].T) > 0
}
