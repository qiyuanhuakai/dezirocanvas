package ink

import (
	"math"
	"time"
)

const (
	// halfPressureVelocity is the writing velocity (px/s) at which simulated
	// pressure equals 0.5 in the inverse velocity-to-radius mapping.
	halfPressureVelocity = 480.0
	// velocityEMAAlpha applies exponential moving average smoothing directly to
	// instantaneous velocity so high-polling jitter never causes sausage-link blobs.
	velocityEMAAlpha = 0.25
	// pressureLowPassAlpha controls how smoothly simulated pressure responds to
	// velocity changes (lower = smoother width transitions).
	pressureLowPassAlpha = 0.25
	// minFrameDtSec and maxFrameDtSec clamp per-segment dt to [4ms, 50ms] to
	// neutralize OS scheduler stalls and high-polling-rate event bursts.
	minFrameDtSec = 0.004
	maxFrameDtSec = 0.050
	// minPenWidthFactor and maxPenWidthFactor bound velocity-modulated Pen width
	// to [0.75x, 1.15x] of BaseWidth for steady, grounded Chinese handwriting.
	minPenWidthFactor = 0.75
	maxPenWidthFactor = 1.15
	// maxStepRadiusDeltaRatio caps per-step radius change to 6% of halfWidth so
	// sudden speed noise can never create "糖葫芦" sausage-link width twitching.
	maxStepRadiusDeltaRatio = 0.06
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
	if style.inView() {
		pts, doc := style.toDocument(points)
		outline := GenerateStrokeOutlineWithOptions(pts, doc, isComplete)
		scalePolygon(outline, style.ViewScale)
		return outline
	}
	if len(points) == 0 {
		return nil
	}
	baseWidth := style.BaseWidth
	if !isFinite(baseWidth) || baseWidth <= 0 {
		baseWidth = DefaultPenWidth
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
			r = halfW * (1.0 + 0.25*ClampThinning(style.Thinning))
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

// GenerateLigatureSubStrokes evaluates Continuous Chinese Cursive Ligature Mode
// ("中文一笔连写 + 自动游丝") on points, modulates per-sample brush radius by
// LigatureSample.WidthScale (1.0 -> 0.20), builds the full continuous closed
// outline without breaks, and slices contiguous quantized alpha runs into
// []StrokeSegment overlapping by 1 sample at every seam for zero hairline gaps.
func GenerateLigatureSubStrokes(points []RawPoint, style StrokeStyle, cfg LigatureConfig, isComplete bool) (fullOutline [][2]float64, segments []StrokeSegment) {
	if len(points) == 0 {
		return nil, nil
	}
	sanitized := sanitizeLigatureConfig(cfg)
	return generateLigatureSubStrokesInternal(points, style, nil, sanitized, isComplete)
}

// GenerateLigatureSubStrokesWithSamples is like GenerateLigatureSubStrokes but
// accepts precomputed LigatureSamples (e.g. from an incremental LigatureAnalyzer)
// corresponding 1-to-1 with points. If len(ligSamples) != len(points), missing
// entries default to solid LigatureWriting (WidthScale=1.0, AlphaScale=1.0).
func GenerateLigatureSubStrokesWithSamples(points []RawPoint, style StrokeStyle, ligSamples []LigatureSample, isComplete bool) (fullOutline [][2]float64, segments []StrokeSegment) {
	if len(points) == 0 {
		return nil, nil
	}
	cfg := DefaultLigatureConfig()
	cfg.Enabled = true
	// Infer JumpAlphaScale from precomputed samples if they go below default.
	minAlpha := 1.0
	for _, s := range ligSamples {
		if isFinite(s.AlphaScale) && s.AlphaScale > 0 && s.AlphaScale < minAlpha {
			minAlpha = s.AlphaScale
		}
	}
	if minAlpha < 1.0 {
		cfg.JumpAlphaScale = clamp(minAlpha, 0.05, 1.0)
	}
	aligned := alignLigatureSamples(len(points), ligSamples)
	return generateLigatureSubStrokesInternal(points, style, aligned, cfg, isComplete)
}

func alignLigatureSamples(n int, src []LigatureSample) []LigatureSample {
	out := make([]LigatureSample, n)
	for i := 0; i < n; i++ {
		if i < len(src) {
			s := src[i]
			if !isFinite(s.WidthScale) || s.WidthScale <= 0 {
				s.WidthScale = 1.0
			} else {
				s.WidthScale = clamp(s.WidthScale, 0.05, 1.0)
			}
			if !isFinite(s.AlphaScale) || s.AlphaScale <= 0 {
				s.AlphaScale = 1.0
			} else {
				s.AlphaScale = clamp(s.AlphaScale, 0.05, 1.0)
			}
			out[i] = s
		} else {
			out[i] = LigatureSample{State: LigatureWriting, WidthScale: 1.0, AlphaScale: 1.0}
		}
	}
	return out
}

func generateLigatureSubStrokesInternal(points []RawPoint, style StrokeStyle, ligSamples []LigatureSample, cfg LigatureConfig, isComplete bool) ([][2]float64, []StrokeSegment) {
	if style.inView() {
		pts, doc := style.toDocument(points)
		outline, segments := generateLigatureSubStrokesInternal(pts, doc, ligSamples, cfg, isComplete)
		scalePolygon(outline, style.ViewScale)
		for _, seg := range segments {
			scalePolygon(seg.Outline, style.ViewScale)
		}
		return outline, segments
	}
	if ligSamples == nil {
		ligSamples = AnalyzeLigature(points, cfg)
	}
	if len(points) == 0 {
		return nil, nil
	}
	baseWidth := style.BaseWidth
	if !isFinite(baseWidth) || baseWidth <= 0 {
		baseWidth = DefaultPenWidth
	}
	halfW := baseWidth * 0.5

	pts, lig := cleanPointsWithSamples(points, ligSamples)
	if len(pts) == 0 {
		return nil, nil
	}

	totalLen := polylineLength(pts)
	if len(pts) == 1 || totalLen < 0.5 {
		r := halfW
		if style.Mode == ToolPen && style.Thinning > 0 {
			r = halfW * (1.0 + 0.25*ClampThinning(style.Thinning))
		}
		if len(lig) > 0 && isFinite(lig[0].WidthScale) && lig[0].WidthScale > 0 {
			r *= clamp(lig[0].WidthScale, 0.05, 1.0)
		}
		dot := generateCirclePolygon(pts[0].Vec2(), math.Max(r, 0.5), 16)
		alpha := 1.0
		if len(lig) > 0 && isFinite(lig[0].AlphaScale) && lig[0].AlphaScale > 0 {
			alpha = clamp(lig[0].AlphaScale, 0.05, 1.0)
		}
		return dot, []StrokeSegment{{Outline: clonePolygon(dot), AlphaScale: alpha}}
	}

	effectiveStyle := style
	effectiveStyle.BaseWidth = baseWidth
	if style.Mode == ToolHighlighter {
		effectiveStyle.Thinning = 0
		effectiveStyle.StartTaper = 0
		effectiveStyle.EndTaper = 0
	}

	return generateFreehandOutlineWithLigature(pts, lig, effectiveStyle, cfg, isComplete)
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
	outline, _ := generateFreehandOutlineWithLigature(pts, nil, style, DefaultLigatureConfig(), isComplete)
	return outline
}

func generateFreehandOutlineWithLigature(pts []RawPoint, ligSamples []LigatureSample, style StrokeStyle, ligCfg LigatureConfig, isComplete bool) ([][2]float64, []StrokeSegment) {
	hasLigature := len(ligSamples) == len(pts) && len(ligSamples) > 0

	// InputController has already measured the pressure in document space.
	// Imported samples may lack pressure. Fill those before subdivision,
	// while the original distances and timestamps are still available.
	fillMissingPressure(pts, style.BaseWidth)

	// Subdivide sparse segments (e.g. a fast 2-point flick or 8px quick drag)
	// so start/end tapers never collapse the stroke body to sub-pixel thickness.
	maxSegLen := math.Min(12.0, math.Max(style.BaseWidth, 2.0))
	if hasLigature {
		pts, ligSamples = subdivideSparsePointsWithSamples(pts, ligSamples, maxSegLen)
	} else {
		pts = subdivideSparsePoints(pts, maxSegLen)
	}
	n := len(pts)
	halfW := style.BaseWidth * 0.5
	thinning := ClampThinning(style.Thinning)
	minRadius := math.Max(halfW*0.18, 0.35)

	samples := make([]strokeSample, n)
	samples[0] = strokeSample{
		pos:      pts[0].Vec2(),
		pressure: 0.55,
	}

	// Pass 1: geometry only. Extra vertices interpolate measured pressure.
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

		samples[i] = strokeSample{
			pos:      curr.Vec2(),
			dir:      dir,
			dist:     d,
			cumDist:  cumDist,
			pressure: curr.Pressure,
		}
	}
	if n > 1 {
		samples[0].dir = samples[1].dir
		samples[0].pressure = pts[0].Pressure
	}

	totalLen := cumDist
	if totalLen <= 1e-6 {
		dot := generateCirclePolygon(pts[0].Vec2(), halfW, 16)
		if !hasLigature {
			return dot, nil
		}
		alpha := clamp(ligSamples[0].AlphaScale, 0.05, 1.0)
		return dot, []StrokeSegment{{Outline: clonePolygon(dot), AlphaScale: alpha}}
	}

	// Disable taper on very short micro-strokes (dots, commas, Chinese 点) so
	// they render as crisp, visible strokes instead of sub-pixel needles, and
	// scale tapers proportionally so at least 55% of a short stroke retains its full body.
	startTaper := style.StartTaper
	if !isFinite(startTaper) || startTaper < 0 {
		startTaper = 0
	}
	endTaper := style.EndTaper
	if !isFinite(endTaper) || endTaper < 0 {
		endTaper = 0
	}
	if totalLen <= style.BaseWidth*1.5 {
		startTaper = 0
		endTaper = 0
	} else if startTaper+endTaper > totalLen*0.45 {
		scale := (totalLen * 0.45) / (startTaper + endTaper)
		startTaper *= scale
		endTaper *= scale
	}

	// A terminal hook is a stroke in its own right. A long stem must not
	// cause the hook to be drawn entirely inside the fading tail.
	for i := n - 2; i > 0 && totalLen-samples[i].cumDist < endTaper; i-- {
		if samples[i].dir.Dot(samples[i+1].dir) < 0.42 {
			endTaper = (totalLen - samples[i].cumDist) * 0.45
			break
		}
	}

	// Pass 2: map smoothed pressure to steady Chinese-tuned width range
	// [0.75x, 1.15x] of BaseWidth (modulated by Thinning), clamp per-step
	// radius delta to eliminate sausage-link twitching, then apply tapers and
	// optional silk-thread ligature WidthScale modulation.
	thinningNorm := thinning / MaxThinning
	maxDeltaR := math.Max(halfW*maxStepRadiusDeltaRatio, 0.06)
	var prevBodyR float64

	for i := 0; i < n; i++ {
		p := clamp(samples[i].pressure, 0, 1)
		var widthFactor float64
		if p >= 0.5 {
			widthFactor = 1.0 + (maxPenWidthFactor-1.0)*thinningNorm*((p-0.5)*2.0)
		} else {
			widthFactor = 1.0 - (1.0-minPenWidthFactor)*thinningNorm*((0.5-p)*2.0)
		}
		bodyR := clamp(halfW*widthFactor, math.Max(minRadius, halfW*minPenWidthFactor), halfW*maxPenWidthFactor)
		if i > 0 {
			delta := bodyR - prevBodyR
			if delta > maxDeltaR {
				bodyR = prevBodyR + maxDeltaR
			} else if delta < -maxDeltaR {
				bodyR = prevBodyR - maxDeltaR
			}
		}
		prevBodyR = bodyR
		r := bodyR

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

		// Modulate brush radius by ligature WidthScale (1.0 -> 0.20) after bodyR
		// clamping so the 3–4 frame silk-thread thinning transition stays crisp.
		minFloor := 0.25
		if hasLigature {
			ws := clamp(ligSamples[i].WidthScale, 0.05, 1.0)
			r *= ws
			if ws < 1.0 {
				minFloor = 0.20
			}
		}

		samples[i].radius = math.Max(r, minFloor)
	}

	// Pass 3: compute left and right normal-offset contours with outer arc caps
	// at sharp corners (prevents self-intersection on Chinese 竖钩 / 横折 turns).
	leftPts := make([][2]float64, 0, n+16)
	rightPts := make([][2]float64, 0, n+16)
	var leftRanges [][2]int
	var rightRanges [][2]int
	if hasLigature {
		leftRanges = make([][2]int, n)
		rightRanges = make([][2]int, n)
	}

	for i := 0; i < n; i++ {
		s := samples[i]
		lStart := len(leftPts)
		rStart := len(rightPts)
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
		} else {
			nLeft := tangent.PerpLeft()
			leftPts = append(leftPts, s.pos.Add(nLeft.Scale(s.radius)).ToArray())
			rightPts = append(rightPts, s.pos.Sub(nLeft.Scale(s.radius)).ToArray())
		}

		if hasLigature {
			leftRanges[i] = [2]int{lStart, len(leftPts)}
			rightRanges[i] = [2]int{rStart, len(rightPts)}
		}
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

	if !hasLigature {
		return outline, nil
	}

	// Pass 6: Slice contiguous quantized alpha runs into []StrokeSegment
	// overlapping by 1 sample point at each seam so there are zero hairline gaps.
	segments := sliceLigatureSegments(n, ligSamples, ligCfg, leftPts, rightPts, leftRanges, rightRanges, startCap, endCap, outline)
	return outline, segments
}

func sliceLigatureSegments(
	n int,
	ligSamples []LigatureSample,
	cfg LigatureConfig,
	leftPts, rightPts [][2]float64,
	leftRanges, rightRanges [][2]int,
	startCap, endCap [][2]float64,
	fullOutline [][2]float64,
) []StrokeSegment {
	if n < 2 {
		if len(fullOutline) == 0 {
			return nil
		}
		alpha := 1.0
		if len(ligSamples) > 0 {
			alpha = clamp(ligSamples[0].AlphaScale, 0.05, 1.0)
		}
		return []StrokeSegment{{Outline: clonePolygon(fullOutline), AlphaScale: alpha}}
	}

	minAlpha := clamp(cfg.JumpAlphaScale, 0.05, 1.0)
	for _, s := range ligSamples {
		if isFinite(s.AlphaScale) && s.AlphaScale > 0 && s.AlphaScale < minAlpha {
			minAlpha = clamp(s.AlphaScale, 0.05, 1.0)
		}
	}
	levels := cfg.TransitionFrames
	if levels < 2 {
		levels = 2
	} else if levels > 8 {
		levels = 8
	}
	span := 1.0 - minAlpha

	quantize := func(a float64) (int, float64) {
		a = clamp(a, minAlpha, 1.0)
		if span <= 1e-4 {
			return levels, 1.0
		}
		norm := clamp((a-minAlpha)/span, 0.0, 1.0)
		bucket := int(math.Round(norm * float64(levels)))
		if bucket <= 0 {
			return 0, minAlpha
		}
		if bucket >= levels {
			return levels, 1.0
		}
		return bucket, minAlpha + (float64(bucket)/float64(levels))*span
	}

	numEdges := n - 1
	edgeBucket := make([]int, numEdges)
	edgeAlpha := make([]float64, numEdges)
	for e := 0; e < numEdges; e++ {
		raw := 0.5 * (ligSamples[e].AlphaScale + ligSamples[e+1].AlphaScale)
		edgeBucket[e], edgeAlpha[e] = quantize(raw)
	}

	// Count runs to check fast path (single uniform alpha across whole stroke).
	var segments []StrokeSegment
	runStart := 0
	for runStart < numEdges {
		b := edgeBucket[runStart]
		alpha := edgeAlpha[runStart]
		runEnd := runStart
		for runEnd+1 < numEdges && edgeBucket[runEnd+1] == b {
			runEnd++
		}

		segStart := runStart
		segEnd := runEnd + 1 // overlaps with next segment at segEnd (1 shared sample)

		if segStart == 0 && segEnd == n-1 {
			return []StrokeSegment{{
				Outline:    clonePolygon(fullOutline),
				AlphaScale: alpha,
			}}
		}

		l0, l1 := leftRanges[segStart][0], leftRanges[segEnd][1]
		r0, r1 := rightRanges[segStart][0], rightRanges[segEnd][1]

		capExtra := 0
		if segStart == 0 {
			capExtra += len(startCap)
		}
		if segEnd == n-1 {
			capExtra += len(endCap)
		}

		poly := make([][2]float64, 0, (l1-l0)+(r1-r0)+capExtra)
		poly = append(poly, leftPts[l0:l1]...)
		if segEnd == n-1 {
			poly = append(poly, endCap...)
		}
		for k := r1 - 1; k >= r0; k-- {
			poly = append(poly, rightPts[k])
		}
		if segStart == 0 {
			poly = append(poly, startCap...)
		}

		if len(poly) >= 3 {
			segments = append(segments, StrokeSegment{
				Outline:    poly,
				AlphaScale: alpha,
			})
		}

		runStart = runEnd + 1
	}

	if len(segments) == 0 && len(fullOutline) >= 3 {
		return []StrokeSegment{{Outline: clonePolygon(fullOutline), AlphaScale: 1.0}}
	}
	return segments
}

func clonePolygon(src [][2]float64) [][2]float64 {
	if len(src) == 0 {
		return nil
	}
	dst := make([][2]float64, len(src))
	copy(dst, src)
	return dst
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
	if !isFinite(width) || width <= 0 {
		width = DefaultPenWidth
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
	if style.inView() {
		pts, doc := style.toDocument(points)
		scale := style.ViewScale
		if snapped != nil {
			snapped = transformShape(snapped, 1/scale, 1/scale, 0, 0)
		}
		out := buildStroke(pts, doc, snapped, true).Transform(scale, scale, 0, 0)
		out.Style = style
		return out
	}
	return buildStroke(append([]RawPoint(nil), points...), style, snapped, true)
}

// The legacy ZoomStyle helpers take points in projected units. Normalize
// once at their API boundary so the same document-space algorithms apply.
func (s StrokeStyle) inView() bool { return isFinite(s.ViewScale) && s.ViewScale > 1 }

func (s StrokeStyle) toDocument(points []RawPoint) ([]RawPoint, StrokeStyle) {
	scale := s.ViewScale
	s.ViewScale = 0
	s.BaseWidth /= scale
	s.StartTaper /= scale
	s.EndTaper /= scale
	pts := append([]RawPoint(nil), points...)
	for i := range pts {
		pts[i].X /= scale
		pts[i].Y /= scale
	}
	return pts, s
}

func scalePolygon(outline [][2]float64, scale float64) {
	for i := range outline {
		outline[i][0] *= scale
		outline[i][1] *= scale
	}
}

// buildStroke takes ownership of its centerline.
func buildStroke(ptsCopy []RawPoint, style StrokeStyle, snapped *SnappedShape, complete bool) *Stroke {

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
	}
	if len(s.Outline) == 0 && len(s.Contours) == 0 {
		s.SnappedShape = nil
		if style.Continuous && style.Mode == ToolPen {
			if !style.ManualTransfers {
				s.Transfers = AnalyzeTransfers(ptsCopy, style.BaseWidth, complete)
			}
			s.renderContinuous(complete)
		} else if style.LigatureEnabled && style.Mode == ToolPen {
			cfg := DefaultLigatureConfig()
			cfg.Enabled = true
			s.Outline, s.SubStrokes = GenerateLigatureSubStrokes(ptsCopy, style, cfg, complete)
		} else {
			s.Outline = GenerateStrokeOutlineWithOptions(ptsCopy, style, complete)
		}
	}
	ensureStrokeBounds(s)
	return s
}

func generateCapsuleOutline(start, end Vec2, r float64) [][2]float64 {
	if !isFinite(start.X) || !isFinite(start.Y) || !isFinite(end.X) || !isFinite(end.Y) || !isFinite(r) || r <= 0 {
		return nil
	}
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
	if !isFinite(start.X) || !isFinite(start.Y) || !isFinite(end.X) || !isFinite(end.Y) || !isFinite(halfW) || halfW <= 0 {
		return nil
	}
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
	if r.IsEmpty() || !isFinite(r.MinX) || !isFinite(r.MinY) || !isFinite(r.MaxX) || !isFinite(r.MaxY) || !isFinite(halfW) || halfW <= 0 {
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
	if !isFinite(center.X) || !isFinite(center.Y) || !isFinite(rx) || !isFinite(ry) || !isFinite(halfW) || halfW <= 0 {
		return nil, nil
	}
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
	var lastFinite RawPoint
	hasFinite := false
	for _, curr := range points {
		if !isFinite(curr.X) || !isFinite(curr.Y) {
			continue
		}
		lastFinite = curr
		hasFinite = true
		if len(out) == 0 {
			out = append(out, curr)
			continue
		}
		prev := out[len(out)-1]
		dx := curr.X - prev.X
		dy := curr.Y - prev.Y
		if dx*dx+dy*dy >= 0.04 { // >= 0.2px
			out = append(out, curr)
		}
	}
	if !hasFinite || len(out) == 0 {
		return nil
	}
	// Decimation may skip intermediate subpixel samples, never the lift.
	if len(out) > 1 {
		out[len(out)-1] = lastFinite
	} else if lastFinite.T.After(out[0].T) {
		out[0].T = lastFinite.T
	}
	return out
}

func cleanPointsWithSamples(points []RawPoint, ligSamples []LigatureSample) ([]RawPoint, []LigatureSample) {
	if len(points) == 0 {
		return nil, nil
	}
	aligned := alignLigatureSamples(len(points), ligSamples)
	outPts := make([]RawPoint, 0, len(points))
	outLig := make([]LigatureSample, 0, len(points))
	var lastFinite RawPoint
	var lastLig LigatureSample
	hasFinite := false
	for i, curr := range points {
		if !isFinite(curr.X) || !isFinite(curr.Y) {
			continue
		}
		lastFinite, lastLig = curr, aligned[i]
		hasFinite = true
		if len(outPts) == 0 {
			outPts = append(outPts, curr)
			outLig = append(outLig, aligned[i])
			continue
		}
		prev := outPts[len(outPts)-1]
		dx := curr.X - prev.X
		dy := curr.Y - prev.Y
		if dx*dx+dy*dy >= 0.04 { // >= 0.2px
			outPts = append(outPts, curr)
			outLig = append(outLig, aligned[i])
		}
	}
	if !hasFinite || len(outPts) == 0 {
		return nil, nil
	}
	if n := len(outPts); n > 1 {
		outPts[n-1], outLig[n-1] = lastFinite, lastLig
	} else if lastFinite.T.After(outPts[0].T) {
		outPts[0].T = lastFinite.T
	}
	return outPts, outLig
}

func subdivideSparsePointsWithSamples(pts []RawPoint, lig []LigatureSample, maxSegLen float64) ([]RawPoint, []LigatureSample) {
	if len(pts) < 2 || maxSegLen <= 0 {
		return pts, lig
	}
	needsSplit := false
	maxSq := maxSegLen * maxSegLen
	for i := 1; i < len(pts); i++ {
		dx := pts[i].X - pts[i-1].X
		dy := pts[i].Y - pts[i-1].Y
		if dx*dx+dy*dy > maxSq {
			needsSplit = true
			break
		}
	}
	if !needsSplit {
		return pts, lig
	}

	outPts := make([]RawPoint, 0, len(pts)*2)
	outLig := make([]LigatureSample, 0, len(pts)*2)
	outPts = append(outPts, pts[0])
	outLig = append(outLig, lig[0])
	for i := 1; i < len(pts); i++ {
		a := pts[i-1]
		b := pts[i]
		sa := lig[i-1]
		sb := lig[i]
		dist := math.Hypot(b.X-a.X, b.Y-a.Y)
		if dist > maxSegLen {
			steps := int(math.Ceil(dist / maxSegLen))
			if steps > 64 {
				steps = 64
			}
			var dt time.Duration
			hasTime := !a.T.IsZero() && !b.T.IsZero()
			if hasTime {
				dt = b.T.Sub(a.T)
			}
			for s := 1; s < steps; s++ {
				u := float64(s) / float64(steps)
				var ts time.Time
				if hasTime {
					ts = a.T.Add(time.Duration(float64(dt) * u))
				}
				state := sa.State
				if u >= 0.5 {
					state = sb.State
				}
				outPts = append(outPts, RawPoint{
					X:        a.X + (b.X-a.X)*u,
					Y:        a.Y + (b.Y-a.Y)*u,
					T:        ts,
					Pressure: a.Pressure + (b.Pressure-a.Pressure)*u,
				})
				outLig = append(outLig, LigatureSample{
					State:      state,
					WidthScale: sa.WidthScale + (sb.WidthScale-sa.WidthScale)*u,
					AlphaScale: sa.AlphaScale + (sb.AlphaScale-sa.AlphaScale)*u,
				})
			}
		}
		outPts = append(outPts, b)
		outLig = append(outLig, sb)
	}
	return outPts, outLig
}

func subdivideSparsePoints(pts []RawPoint, maxSegLen float64) []RawPoint {
	if len(pts) < 2 || maxSegLen <= 0 {
		return pts
	}
	needsSplit := false
	maxSq := maxSegLen * maxSegLen
	for i := 1; i < len(pts); i++ {
		dx := pts[i].X - pts[i-1].X
		dy := pts[i].Y - pts[i-1].Y
		if dx*dx+dy*dy > maxSq {
			needsSplit = true
			break
		}
	}
	if !needsSplit {
		return pts
	}

	out := make([]RawPoint, 0, len(pts)*2)
	out = append(out, pts[0])
	for i := 1; i < len(pts); i++ {
		a := pts[i-1]
		b := pts[i]
		dist := math.Hypot(b.X-a.X, b.Y-a.Y)
		if dist > maxSegLen {
			steps := int(math.Ceil(dist / maxSegLen))
			if steps > 64 {
				steps = 64
			}
			var dt time.Duration
			hasTime := !a.T.IsZero() && !b.T.IsZero()
			if hasTime {
				dt = b.T.Sub(a.T)
			}
			for s := 1; s < steps; s++ {
				u := float64(s) / float64(steps)
				var ts time.Time
				if hasTime {
					ts = a.T.Add(time.Duration(float64(dt) * u))
				}
				out = append(out, RawPoint{
					X:        a.X + (b.X-a.X)*u,
					Y:        a.Y + (b.Y-a.Y)*u,
					T:        ts,
					Pressure: a.Pressure + (b.Pressure-a.Pressure)*u,
				})
			}
		}
		out = append(out, b)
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
