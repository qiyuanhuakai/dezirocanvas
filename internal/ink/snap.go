package ink

import (
	"math"
	"time"
)

// DefaultDwellDuration is the pointer hold duration before stroke end that
// activates geometry snapping (450ms avoids accidental snaps during natural
// handwriting pauses while still snapping intentionally held strokes).
const DefaultDwellDuration = 450 * time.Millisecond

// SnapConfig tunes dwell detection and geometric shape recognition thresholds.
type SnapConfig struct {
	// DwellDuration is the minimum stationary time before pen-up (default 450ms).
	DwellDuration time.Duration
	// DwellRadius is the maximum pointer drift (px) considered stationary during dwell.
	DwellRadius float64
	// MinLineLength rejects short open strokes (such as short Chinese strokes 一/丨/丿).
	MinLineLength float64
	// MinArrowShaftLength is the minimum straight shaft length (px) for arrow recognition.
	MinArrowShaftLength float64
	// MinClosedPerimeter rejects small loops and normal-size Chinese box characters (口).
	MinClosedPerimeter float64
	// MinClosedExtent is the minimum bounding-box width AND height (px) for closed shapes.
	MinClosedExtent float64
	// AxisAlignDegrees snaps near-horizontal/vertical lines within this angle to exact axes.
	AxisAlignDegrees float64
	// CircleAspectTolerance snaps near-circular ellipses to perfect circles when
	// |rx - ry| / max(rx, ry) <= CircleAspectTolerance.
	CircleAspectTolerance float64
}

// DefaultSnapConfig returns conservative defaults tuned for PPT presentation
// diagrams while preventing false triggers during Chinese/English handwriting.
func DefaultSnapConfig() SnapConfig {
	return SnapConfig{
		DwellDuration:         DefaultDwellDuration,
		DwellRadius:           6.0,
		MinLineLength:         60.0,
		MinArrowShaftLength:   65.0,
		MinClosedPerimeter:    140.0,
		MinClosedExtent:       35.0,
		AxisAlignDegrees:      5.0,
		CircleAspectTolerance: 0.14,
	}
}

func resolveSnapConfig(cfgs []SnapConfig) SnapConfig {
	cfg := DefaultSnapConfig()
	if len(cfgs) > 0 {
		c := cfgs[0]
		if c.DwellDuration > 0 {
			cfg.DwellDuration = c.DwellDuration
		}
		if c.DwellRadius > 0 {
			cfg.DwellRadius = c.DwellRadius
		}
		if c.MinLineLength > 0 {
			cfg.MinLineLength = c.MinLineLength
		}
		if c.MinArrowShaftLength > 0 {
			cfg.MinArrowShaftLength = c.MinArrowShaftLength
		}
		if c.MinClosedPerimeter > 0 {
			cfg.MinClosedPerimeter = c.MinClosedPerimeter
		}
		if c.MinClosedExtent > 0 {
			cfg.MinClosedExtent = c.MinClosedExtent
		}
		if c.AxisAlignDegrees >= 0 {
			cfg.AxisAlignDegrees = c.AxisAlignDegrees
		}
		if c.CircleAspectTolerance >= 0 {
			cfg.CircleAspectTolerance = c.CircleAspectTolerance
		}
	}
	return cfg
}

// HasDwell reports whether the trailing samples of points dwelled within
// cfg.DwellRadius for at least cfg.DwellDuration.
func HasDwell(points []RawPoint, cfgs ...SnapConfig) bool {
	if len(points) < 2 {
		return false
	}
	cfg := resolveSnapConfig(cfgs)
	last := points[len(points)-1]
	if last.T.IsZero() {
		return false
	}
	rSq := cfg.DwellRadius * cfg.DwellRadius
	earliest := last.T
	for i := len(points) - 2; i >= 0; i-- {
		p := points[i]
		if p.Vec2().DistSq(last.Vec2()) > rSq {
			break
		}
		if !p.T.IsZero() && p.T.Before(earliest) {
			earliest = p.T
		}
	}
	return last.T.Sub(earliest) >= cfg.DwellDuration
}

// CheckDwellAt reports whether a live stroke whose pointer last moved at
// lastMoveTime has dwelled for at least cfg.DwellDuration by timestamp now.
func CheckDwellAt(lastMoveTime, now time.Time, cfgs ...SnapConfig) bool {
	if lastMoveTime.IsZero() || now.IsZero() {
		return false
	}
	cfg := resolveSnapConfig(cfgs)
	return now.Sub(lastMoveTime) >= cfg.DwellDuration
}

// DetectShapeWithDwell checks HasDwell(points) first and only runs DetectShape
// if the user paused at the end of the stroke.
func DetectShapeWithDwell(points []RawPoint, cfgs ...SnapConfig) (*SnappedShape, bool) {
	if !HasDwell(points, cfgs...) {
		return nil, false
	}
	return DetectShape(points, cfgs...)
}

// DetectShape analyzes points and attempts to snap them to a standard vector
// primitive: Straight Line, Arrow, Rectangle, or Ellipse/Circle.
//
// Short strokes, zigzags, multi-stroke curves, and Chinese characters are
// explicitly rejected (returns nil, false) to avoid false snapping while writing.
func DetectShape(points []RawPoint, cfgs ...SnapConfig) (*SnappedShape, bool) {
	if len(points) < 2 {
		return nil, false
	}
	cfg := resolveSnapConfig(cfgs)

	pts := extractSpatialVecs(points)
	if len(pts) < 2 {
		return nil, false
	}

	totalLen := vecPolylineLength(pts)
	if totalLen < cfg.MinLineLength {
		return nil, false
	}

	bbox := rectFromVecs(pts)
	diag := math.Hypot(bbox.Width(), bbox.Height())
	if diag < cfg.MinLineLength*0.75 {
		return nil, false
	}

	start := pts[0]
	end := pts[len(pts)-1]
	endDist := start.Dist(end)

	// 1. Check closed shapes (Rectangle / Ellipse) when endpoints close near each other.
	isClosed := totalLen >= cfg.MinClosedPerimeter &&
		bbox.Width() >= cfg.MinClosedExtent &&
		bbox.Height() >= cfg.MinClosedExtent &&
		endDist <= math.Max(0.32*diag, 32.0) &&
		totalLen >= 2.1*math.Max(bbox.Width(), bbox.Height())

	if isClosed {
		if shape, ok := detectClosedShape(pts, bbox, totalLen, cfg); ok {
			return shape, true
		}
		// A closed loop that failed rect/ellipse fit (e.g. complex character or figure-8)
		// must not fall through to open-shape detection.
		return nil, false
	}

	// 2. Check Straight Line (highest precision for underlines and dividers).
	if shape, ok := detectLine(pts, totalLen, cfg); ok {
		return shape, true
	}

	// 3. Check Single-Stroke Arrow (straight shaft + backward barb(s) near tip).
	if shape, ok := detectArrow(pts, totalLen, cfg); ok {
		return shape, true
	}

	return nil, false
}

func detectLine(pts []Vec2, totalLen float64, cfg SnapConfig) (*SnappedShape, bool) {
	start := pts[0]
	end := pts[len(pts)-1]
	chord := start.Dist(end)
	if chord < cfg.MinLineLength {
		return nil, false
	}
	// Arc length must stay close to chord length (rejects curved arcs, loops, hooks).
	linearity := totalLen / chord
	if linearity > 1.10 {
		return nil, false
	}

	// Measure maximum and RMS perpendicular deviation from segment (start, end).
	maxDev := 0.0
	sumSq := 0.0
	for _, p := range pts {
		dSq := distSqPointToSegment(p, start, end)
		d := math.Sqrt(dSq)
		if d > maxDev {
			maxDev = d
		}
		sumSq += dSq
	}
	rmsDev := math.Sqrt(sumSq / float64(len(pts)))

	maxAllowed := math.Max(0.055*chord, 10.0)
	rmsAllowed := math.Max(0.028*chord, 5.0)
	if maxDev > maxAllowed || rmsDev > rmsAllowed {
		return nil, false
	}

	// Reject gentle arcs or multi-segment bends via coarse 5-point turn check
	// (coarse sampling ignores small high-frequency hand wobble).
	coarse := resampleVecs(pts, 5)
	_, totalAbsTurn := polylineTurns(coarse)
	if totalAbsTurn > 35.0*math.Pi/180.0 {
		return nil, false
	}

	sStart, sEnd := axisAlignSegment(start, end, cfg.AxisAlignDegrees)
	conf := clamp(1.0-(rmsDev/rmsAllowed)*0.5-(linearity-1.0)*2.0, 0.5, 1.0)
	r := EmptyRect().IncludePoint(sStart.X, sStart.Y).IncludePoint(sEnd.X, sEnd.Y)
	return &SnappedShape{
		Kind:       ShapeLine,
		Start:      sStart,
		End:        sEnd,
		Center:     sStart.Lerp(sEnd, 0.5),
		Rect:       r,
		Vertices:   []Vec2{sStart, sEnd},
		Confidence: conf,
	}, true
}

func detectArrow(pts []Vec2, totalLen float64, cfg SnapConfig) (*SnappedShape, bool) {
	if len(pts) < 5 {
		return nil, false
	}
	start := pts[0]

	// Locate the arrow tip: the point along the stroke farthest from Start.
	peakIdx := 0
	peakDistSq := -1.0
	for i := 1; i < len(pts); i++ {
		dSq := start.DistSq(pts[i])
		if dSq > peakDistSq {
			peakDistSq = dSq
			peakIdx = i
		}
	}
	if peakIdx < 2 || peakIdx >= len(pts)-1 {
		return nil, false
	}

	tip := pts[peakIdx]
	shaftLen := math.Sqrt(peakDistSq)
	if shaftLen < cfg.MinArrowShaftLength {
		return nil, false
	}

	shaftPts := pts[:peakIdx+1]
	headPts := pts[peakIdx:]
	shaftArc := vecPolylineLength(shaftPts)
	headArc := vecPolylineLength(headPts)

	// Shaft must account for the majority of the stroke and be straight.
	if shaftArc/totalLen < 0.45 {
		return nil, false
	}
	if shaftArc/shaftLen > 1.12 {
		return nil, false
	}
	maxShaftDev := 0.0
	for _, p := range shaftPts {
		d := math.Sqrt(distSqPointToSegment(p, start, tip))
		if d > maxShaftDev {
			maxShaftDev = d
		}
	}
	if maxShaftDev > math.Max(0.065*shaftLen, 10.0) {
		return nil, false
	}

	// Arrowhead validation:
	// 1. Deliberate barb size (not tiny jitter and not another full stroke).
	minHeadArc := math.Max(12.0, 0.12*shaftLen)
	maxHeadArc := 0.95 * shaftLen
	if headArc < minHeadArc || headArc > maxHeadArc {
		return nil, false
	}

	shaftDir := tip.Sub(start).Norm()

	// 2. First barb must reverse backward at an acute angle relative to the shaft
	//    (rejects 90° L-shapes / Chinese 横折 where dot ≈ 0).
	barbSample := headPts[len(headPts)-1]
	// Find the first point in headPts at least 8px from tip to measure initial barb vector.
	for i := 1; i < len(headPts); i++ {
		if headPts[i].Dist(tip) >= 8.0 {
			barbSample = headPts[i]
			break
		}
	}
	barbVec := barbSample.Sub(tip)
	if barbVec.Len() < 6.0 {
		return nil, false
	}
	barbDir := barbVec.Norm()
	dot := shaftDir.Dot(barbDir)
	// Must turn backward (angle between forward shaftDir and barbDir > 110°, i.e. dot < -0.34).
	if dot > -0.34 {
		return nil, false
	}

	// 3. Every point of the arrowhead must stay localized near the tip, with real
	//    lateral flare (rejecting a pure 180° retrace back along the line).
	maxDistFromTip := 0.0
	maxPerp := 0.0
	nLeft := shaftDir.PerpLeft()
	for _, p := range headPts[1:] {
		rel := p.Sub(tip)
		dist := rel.Len()
		if dist > maxDistFromTip {
			maxDistFromTip = dist
		}
		// Must not overshoot far past the tip.
		if rel.Dot(shaftDir) > math.Max(0.08*shaftLen, 8.0) {
			return nil, false
		}
		perp := math.Abs(rel.Dot(nLeft))
		if perp > maxPerp {
			maxPerp = perp
		}
	}
	if maxDistFromTip > 0.50*shaftLen {
		return nil, false
	}
	if maxPerp < math.Max(5.5, 0.045*shaftLen) || maxPerp > 0.42*shaftLen {
		return nil, false
	}

	sStart, sTip := axisAlignSegment(start, tip, cfg.AxisAlignDegrees)
	dir := sTip.Sub(sStart).Norm()
	left := dir.PerpLeft()
	headLen := clamp(shaftLen*0.18, 16.0, 34.0)
	headHalfW := headLen * 0.50
	neck := sTip.Sub(dir.Scale(headLen))
	leftBarb := neck.Add(left.Scale(headHalfW))
	rightBarb := neck.Sub(left.Scale(headHalfW))

	r := EmptyRect().
		IncludePoint(sStart.X, sStart.Y).
		IncludePoint(sTip.X, sTip.Y).
		IncludePoint(leftBarb.X, leftBarb.Y).
		IncludePoint(rightBarb.X, rightBarb.Y)

	return &SnappedShape{
		Kind:       ShapeArrow,
		Start:      sStart,
		End:        sTip,
		Center:     sStart.Lerp(sTip, 0.5),
		Rect:       r,
		Vertices:   []Vec2{sStart, sTip},
		ArrowHead:  [3]Vec2{leftBarb, sTip, rightBarb},
		Confidence: 0.9,
	}, true
}

func detectClosedShape(pts []Vec2, bbox Rect, totalLen float64, cfg SnapConfig) (*SnappedShape, bool) {
	w := bbox.Width()
	h := bbox.Height()
	if w < cfg.MinClosedExtent || h < cfg.MinClosedExtent {
		return nil, false
	}
	aspect := math.Min(w, h) / math.Max(w, h)
	if aspect < 0.18 {
		return nil, false
	}

	// Resample uniformly to eliminate mouse sampling density bias.
	const sampleCount = 48
	res := resampleVecs(pts, sampleCount)
	if len(res) < 12 {
		return nil, false
	}

	// Winding / monotonicity check on a coarsely smoothed loop so small hand
	// wobble along straight edges does not inflate absTurn, while complex
	// Chinese characters or figure-8s still fail monotonicity.
	coarseLoop := smoothVecs(resampleVecs(pts, 20), 2)
	netTurn, absTurn := polylineTurns(coarseLoop)
	absNet := math.Abs(netTurn)
	// Allow slightly less than 2π because open end-cap seam doesn't close the final angle.
	if absNet < 4.0 || absNet > 7.8 {
		return nil, false
	}
	if absTurn <= 1e-6 || absNet/absTurn < 0.72 {
		return nil, false
	}
	// Reject multi-loop scribbles (e.g. drawing 2+ overlapping circles).
	expectedPerimRect := 2.0 * (w + h)
	if totalLen > expectedPerimRect*1.45 {
		return nil, false
	}

	// Shoelace enclosed area vs bounding-box area:
	//   Rectangle ≈ 1.00 (hand-drawn: ~0.86 - 1.00)
	//   Ellipse   ≈ π/4 ≈ 0.785 (hand-drawn: ~0.68 - 0.85)
	polyArea := math.Abs(polygonSignedArea(res))
	bboxArea := w * h
	if bboxArea <= 1e-6 {
		return nil, false
	}
	fillRatio := polyArea / bboxArea
	if fillRatio < 0.58 || fillRatio > 1.08 {
		return nil, false
	}

	// Evaluate Rectangle fit error (normalized distance to bbox edges).
	normScale := math.Sqrt(w * h) * 0.5
	rectSumSq := 0.0
	for _, p := range res {
		d := distPointToRectPerimeter(p, bbox) / normScale
		rectSumSq += d * d
	}
	rectRMS := math.Sqrt(rectSumSq / float64(len(res)))

	// Evaluate Ellipse fit error (normalized radial deviation).
	center := bbox.Center()
	rx := w * 0.5
	ry := h * 0.5
	ellSumSq := 0.0
	for _, p := range res {
		nx := (p.X - center.X) / rx
		ny := (p.Y - center.Y) / ry
		rad := math.Hypot(nx, ny)
		diff := rad - 1.0
		ellSumSq += diff * diff
	}
	ellRMS := math.Sqrt(ellSumSq / float64(len(res)))

	// Corner occupancy check: rectangles pass close to all 4 corners of bbox,
	// whereas ellipses leave a ~0.29*r diagonal gap at every corner.
	corners := [4]Vec2{
		{X: bbox.MinX, Y: bbox.MinY},
		{X: bbox.MaxX, Y: bbox.MinY},
		{X: bbox.MaxX, Y: bbox.MaxY},
		{X: bbox.MinX, Y: bbox.MaxY},
	}
	cornerNormDist := 0.0
	for _, c := range corners {
		minD := math.Inf(1)
		for _, p := range res {
			d := p.Dist(c)
			if d < minD {
				minD = d
			}
		}
		cornerNormDist += minD / normScale
	}
	cornerNormDist /= 4.0

	const maxFitErr = 0.22
	rectScore := rectRMS + math.Abs(fillRatio-0.96)*0.35 + cornerNormDist*0.25
	ellScore := ellRMS + math.Abs(fillRatio-math.Pi/4.0)*0.35

	// Decide between Rectangle and Ellipse.
	if rectRMS <= maxFitErr && fillRatio >= 0.84 && rectScore < ellScore {
		verts := []Vec2{
			{X: bbox.MinX, Y: bbox.MinY},
			{X: bbox.MaxX, Y: bbox.MinY},
			{X: bbox.MaxX, Y: bbox.MaxY},
			{X: bbox.MinX, Y: bbox.MaxY},
		}
		return &SnappedShape{
			Kind:       ShapeRect,
			Center:     center,
			Rect:       bbox,
			Vertices:   verts,
			Confidence: clamp(1.0-rectRMS*2.0, 0.5, 1.0),
		}, true
	}

	if ellRMS <= maxFitErr && fillRatio >= 0.62 && fillRatio <= 0.89 {
		// Snap near-circles to perfect circles.
		snapRx, snapRy := rx, ry
		if math.Abs(rx-ry)/math.Max(rx, ry) <= cfg.CircleAspectTolerance {
			r := (rx + ry) * 0.5
			snapRx, snapRy = r, r
		}
		snapRect := Rect{
			MinX: center.X - snapRx,
			MinY: center.Y - snapRy,
			MaxX: center.X + snapRx,
			MaxY: center.Y + snapRy,
		}
		return &SnappedShape{
			Kind:       ShapeEllipse,
			Center:     center,
			RadiusX:    snapRx,
			RadiusY:    snapRy,
			Rect:       snapRect,
			Confidence: clamp(1.0-ellRMS*2.0, 0.5, 1.0),
		}, true
	}

	return nil, false
}

func axisAlignSegment(start, end Vec2, tolDeg float64) (Vec2, Vec2) {
	if tolDeg <= 0 {
		return start, end
	}
	tolRad := tolDeg * math.Pi / 180.0
	delta := end.Sub(start)
	ang := math.Atan2(delta.Y, delta.X)

	// Near horizontal (0 or ±π)
	if math.Abs(ang) <= tolRad || math.Abs(math.Abs(ang)-math.Pi) <= tolRad {
		midY := (start.Y + end.Y) * 0.5
		return Vec2{X: start.X, Y: midY}, Vec2{X: end.X, Y: midY}
	}
	// Near vertical (±π/2)
	if math.Abs(math.Abs(ang)-math.Pi*0.5) <= tolRad {
		midX := (start.X + end.X) * 0.5
		return Vec2{X: midX, Y: start.Y}, Vec2{X: midX, Y: end.Y}
	}
	return start, end
}

func extractSpatialVecs(points []RawPoint) []Vec2 {
	out := make([]Vec2, 0, len(points))
	for _, p := range points {
		if !isFinite(p.X) || !isFinite(p.Y) {
			continue
		}
		v := p.Vec2()
		if len(out) == 0 || v.DistSq(out[len(out)-1]) >= 0.25 {
			out = append(out, v)
		}
	}
	return out
}

func vecPolylineLength(pts []Vec2) float64 {
	total := 0.0
	for i := 1; i < len(pts); i++ {
		total += pts[i].Dist(pts[i-1])
	}
	return total
}

func rectFromVecs(pts []Vec2) Rect {
	r := EmptyRect()
	for _, p := range pts {
		r = r.IncludePoint(p.X, p.Y)
	}
	return r
}

func resampleVecs(pts []Vec2, count int) []Vec2 {
	if len(pts) < 2 || count < 2 {
		return pts
	}
	totalLen := vecPolylineLength(pts)
	if totalLen <= 1e-6 {
		return pts[:1]
	}
	step := totalLen / float64(count-1)
	out := make([]Vec2, 0, count)
	out = append(out, pts[0])

	accum := 0.0
	prev := pts[0]
	for i := 1; i < len(pts); i++ {
		curr := pts[i]
		seg := prev.Dist(curr)
		if seg <= 1e-9 {
			continue
		}
		for accum+seg >= step && len(out) < count-1 {
			t := (step - accum) / seg
			np := prev.Lerp(curr, t)
			out = append(out, np)
			prev = np
			seg = prev.Dist(curr)
			accum = 0
		}
		accum += seg
		prev = curr
	}
	out = append(out, pts[len(pts)-1])
	return out
}

func smoothVecs(pts []Vec2, passes int) []Vec2 {
	if len(pts) < 3 || passes <= 0 {
		return pts
	}
	cur := make([]Vec2, len(pts))
	copy(cur, pts)
	nxt := make([]Vec2, len(pts))
	for p := 0; p < passes; p++ {
		nxt[0] = cur[0]
		nxt[len(cur)-1] = cur[len(cur)-1]
		for i := 1; i < len(cur)-1; i++ {
			nxt[i] = Vec2{
				X: 0.25*cur[i-1].X + 0.5*cur[i].X + 0.25*cur[i+1].X,
				Y: 0.25*cur[i-1].Y + 0.5*cur[i].Y + 0.25*cur[i+1].Y,
			}
		}
		cur, nxt = nxt, cur
	}
	return cur
}

func polylineTurns(pts []Vec2) (netTurn, absTurn float64) {
	if len(pts) < 3 {
		return 0, 0
	}
	var prevDir Vec2
	hasPrev := false
	for i := 1; i < len(pts); i++ {
		d := pts[i].Sub(pts[i-1])
		l := d.Len()
		if l <= 1e-6 {
			continue
		}
		dir := d.Scale(1.0 / l)
		if hasPrev {
			cross := prevDir.Cross(dir)
			dot := clamp(prevDir.Dot(dir), -1, 1)
			ang := math.Atan2(cross, dot)
			netTurn += ang
			absTurn += math.Abs(ang)
		}
		prevDir = dir
		hasPrev = true
	}
	return netTurn, absTurn
}

func polygonSignedArea(pts []Vec2) float64 {
	n := len(pts)
	if n < 3 {
		return 0
	}
	sum := 0.0
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		sum += pts[i].X*pts[j].Y - pts[j].X*pts[i].Y
	}
	return sum * 0.5
}

func distPointToRectPerimeter(p Vec2, r Rect) float64 {
	tl := Vec2{X: r.MinX, Y: r.MinY}
	tr := Vec2{X: r.MaxX, Y: r.MinY}
	br := Vec2{X: r.MaxX, Y: r.MaxY}
	bl := Vec2{X: r.MinX, Y: r.MaxY}
	d1 := distSqPointToSegment(p, tl, tr)
	d2 := distSqPointToSegment(p, tr, br)
	d3 := distSqPointToSegment(p, br, bl)
	d4 := distSqPointToSegment(p, bl, tl)
	return math.Sqrt(math.Min(math.Min(d1, d2), math.Min(d3, d4)))
}
