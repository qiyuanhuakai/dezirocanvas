package ink

import (
	"math"
	"testing"
	"time"
)

func assertValidPolygon(t *testing.T, poly [][2]float64) {
	t.Helper()
	if len(poly) < 3 {
		t.Fatalf("expected polygon with >= 3 vertices, got %d", len(poly))
	}
	for i, p := range poly {
		if math.IsNaN(p[0]) || math.IsNaN(p[1]) || math.IsInf(p[0], 0) || math.IsInf(p[1], 0) {
			t.Fatalf("polygon vertex %d is non-finite: %v", i, p)
		}
	}
}

// measureCrossSectionHeight estimates the vertical thickness of a horizontal
// stroke outline at x = targetX by collecting vertices near targetX.
func measureCrossSectionHeight(poly [][2]float64, targetX, window float64) float64 {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, p := range poly {
		if math.Abs(p[0]-targetX) <= window {
			if p[1] < minY {
				minY = p[1]
			}
			if p[1] > maxY {
				maxY = p[1]
			}
		}
	}
	if math.IsInf(minY, 1) {
		return 0
	}
	return maxY - minY
}

func TestFreehandDegenerateAndDot(t *testing.T) {
	style := DefaultPenStyle()
	if out := GenerateStrokeOutline(nil, style); out != nil {
		t.Fatalf("nil points should return nil outline")
	}

	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	dot := GenerateStrokeOutline([]RawPoint{{X: 100, Y: 100, T: t0}}, style)
	assertValidPolygon(t, dot)
	b := RectFromPoints(dot)
	if b.Width() < style.BaseWidth*0.8 || b.Height() < style.BaseWidth*0.8 {
		t.Fatalf("dot polygon too small: bounds=%+v", b)
	}
}

func TestFreehandVelocityToRadiusResponse(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	style := DefaultPenStyle()
	style.BaseWidth = 10.0
	style.Thinning = 0.8
	style.StartTaper = 0
	style.EndTaper = 0

	// Slow stroke: 100 px/s
	slowPts := make([]RawPoint, 40)
	for i := range slowPts {
		slowPts[i] = RawPoint{
			X: float64(i) * 5.0,
			Y: 100,
			T: t0.Add(time.Duration(i*50) * time.Millisecond),
		}
	}
	// Fast stroke: 2000 px/s
	fastPts := make([]RawPoint, 40)
	for i := range fastPts {
		fastPts[i] = RawPoint{
			X: float64(i) * 10.0,
			Y: 100,
			T: t0.Add(time.Duration(i*5) * time.Millisecond),
		}
	}

	slowPoly := GenerateStrokeOutline(slowPts, style)
	fastPoly := GenerateStrokeOutline(fastPts, style)
	assertValidPolygon(t, slowPoly)
	assertValidPolygon(t, fastPoly)

	slowThick := measureCrossSectionHeight(slowPoly, 120, 10)
	fastThick := measureCrossSectionHeight(fastPoly, 200, 15)
	if slowThick <= fastThick*1.25 {
		t.Fatalf("slow stroke should be noticeably thicker than fast stroke: slow=%f fast=%f", slowThick, fastThick)
	}
}

func TestFreehandStartAndEndTaper(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	style := DefaultPenStyle()
	style.BaseWidth = 12.0
	style.Thinning = 0.0 // isolate taper behavior
	style.StartTaper = 40.0
	style.EndTaper = 50.0

	pts := make([]RawPoint, 51)
	for i := range pts {
		pts[i] = RawPoint{
			X: float64(i) * 5.0, // 0..250
			Y: 100,
			T: t0.Add(time.Duration(i*10) * time.Millisecond),
		}
	}
	poly := GenerateStrokeOutline(pts, style)
	assertValidPolygon(t, poly)

	startThick := measureCrossSectionHeight(poly, 5, 6)
	midThick := measureCrossSectionHeight(poly, 125, 10)
	endThick := measureCrossSectionHeight(poly, 245, 6)

	if startThick >= midThick*0.75 {
		t.Fatalf("expected start taper narrower than mid: start=%f mid=%f", startThick, midThick)
	}
	if endThick >= midThick*0.45 {
		t.Fatalf("expected end taper sharply narrower than mid: end=%f mid=%f", endThick, midThick)
	}

	// Trailing tip should extend slightly past last sample X=250 in +X direction.
	b := RectFromPoints(poly)
	if b.MaxX <= 250.5 {
		t.Fatalf("expected trailing velocity tip past X=250, got MaxX=%f", b.MaxX)
	}
}

func TestFreehandSharpCornerNoMiterExplosion(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	style := DefaultPenStyle()
	style.BaseWidth = 8.0

	// Acute hook (Chinese 竖钩: straight down then sharp upward-left flick).
	pts := []RawPoint{
		{X: 100, Y: 50, T: t0},
		{X: 100, Y: 100, T: t0.Add(40 * time.Millisecond)},
		{X: 100, Y: 150, T: t0.Add(80 * time.Millisecond)},
		{X: 85, Y: 135, T: t0.Add(110 * time.Millisecond)},
		{X: 70, Y: 120, T: t0.Add(140 * time.Millisecond)},
	}
	poly := GenerateStrokeOutline(pts, style)
	assertValidPolygon(t, poly)

	b := RectFromPoints(poly)
	if b.MaxY > 150+style.BaseWidth*2.0 || b.MinX < 70-style.BaseWidth*2.0 {
		t.Fatalf("sharp corner caused miter explosion: bounds=%+v", b)
	}
}

func TestHighlighterUniformWidth(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	style := DefaultHighlighterStyle()
	style.BaseWidth = 20.0
	style.Thinning = 0.9   // must be ignored by Highlighter mode
	style.EndTaper = 40.0  // must be ignored by Highlighter mode

	pts := make([]RawPoint, 30)
	for i := range pts {
		// Variable speed along the stroke
		dt := time.Duration(i*i) * time.Millisecond
		pts[i] = RawPoint{X: float64(i) * 8.0, Y: 50, T: t0.Add(dt)}
	}
	poly := GenerateStrokeOutline(pts, style)
	assertValidPolygon(t, poly)

	t1 := measureCrossSectionHeight(poly, 40, 10)
	t2 := measureCrossSectionHeight(poly, 180, 10)
	if math.Abs(t1-20.0) > 1.0 || math.Abs(t2-20.0) > 1.0 {
		t.Fatalf("highlighter should maintain uniform width 20px: t1=%f t2=%f", t1, t2)
	}
}

func TestGenerateShapeOutlines(t *testing.T) {
	style := DefaultPenStyle()
	style.BaseWidth = 6.0

	// Line
	lineOut, lineContours := GenerateShapeOutline(&SnappedShape{
		Kind:  ShapeLine,
		Start: Vec2{0, 0},
		End:   Vec2{200, 0},
	}, style)
	assertValidPolygon(t, lineOut)
	if len(lineContours) != 0 {
		t.Fatalf("line should be single contour")
	}

	// Arrow
	arrowOut, _ := GenerateShapeOutline(&SnappedShape{
		Kind:  ShapeArrow,
		Start: Vec2{0, 50},
		End:   Vec2{200, 50},
	}, style)
	assertValidPolygon(t, arrowOut)
	ab := RectFromPoints(arrowOut)
	if ab.Height() <= style.BaseWidth*2.0 {
		t.Fatalf("arrow outline should flare wider at arrowhead, bounds=%+v", ab)
	}

	// Hollow Rectangle
	rectOut, rectContours := GenerateShapeOutline(&SnappedShape{
		Kind: ShapeRect,
		Rect: Rect{MinX: 50, MinY: 50, MaxX: 250, MaxY: 170},
	}, style)
	assertValidPolygon(t, rectOut)
	if len(rectContours) != 2 {
		t.Fatalf("hollow rect should emit 2 contours [outer, inner], got %d", len(rectContours))
	}

	// Hollow Ellipse
	ellOut, ellContours := GenerateShapeOutline(&SnappedShape{
		Kind:    ShapeEllipse,
		Center:  Vec2{200, 200},
		RadiusX: 80,
		RadiusY: 50,
	}, style)
	assertValidPolygon(t, ellOut)
	if len(ellContours) != 2 {
		t.Fatalf("hollow ellipse should emit 2 contours [outer, inner], got %d", len(ellContours))
	}
}

func TestFreehandShortDragFastDragCollinearAndNaNResilience(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	style := DefaultPenStyle()

	cases := []struct {
		name string
		pts  []RawPoint
	}{
		{
			name: "single point tap",
			pts:  []RawPoint{{X: 120, Y: 80, T: t0}},
		},
		{
			name: "duplicate tap points (click without move)",
			pts: []RawPoint{
				{X: 120, Y: 80, T: t0},
				{X: 120, Y: 80, T: t0.Add(40 * time.Millisecond)},
			},
		},
		{
			name: "sub-pixel 0.3px micro-drag",
			pts: []RawPoint{
				{X: 120, Y: 80, T: t0},
				{X: 120.3, Y: 80.1, T: t0.Add(10 * time.Millisecond)},
			},
		},
		{
			name: "very short 2px drag",
			pts: []RawPoint{
				{X: 120, Y: 80, T: t0},
				{X: 122, Y: 80, T: t0.Add(10 * time.Millisecond)},
			},
		},
		{
			name: "short 5px tick mark",
			pts: []RawPoint{
				{X: 120, Y: 80, T: t0},
				{X: 122.5, Y: 81.5, T: t0.Add(8 * time.Millisecond)},
				{X: 125, Y: 83, T: t0.Add(16 * time.Millisecond)},
			},
		},
		{
			name: "2-point 8px quick stroke",
			pts: []RawPoint{
				{X: 120, Y: 80, T: t0},
				{X: 128, Y: 80, T: t0.Add(8 * time.Millisecond)},
			},
		},
		{
			name: "fast 2-point flick",
			pts: []RawPoint{
				{X: 50, Y: 50, T: t0},
				{X: 350, Y: 50, T: t0.Add(5 * time.Millisecond)},
			},
		},
		{
			name: "collinear 180-degree hairpin reversal",
			pts: []RawPoint{
				{X: 100, Y: 100, T: t0},
				{X: 150, Y: 100, T: t0.Add(15 * time.Millisecond)},
				{X: 200, Y: 100, T: t0.Add(30 * time.Millisecond)},
				{X: 150, Y: 100, T: t0.Add(45 * time.Millisecond)},
				{X: 100, Y: 100, T: t0.Add(60 * time.Millisecond)},
			},
		},
		{
			name: "points mixed with NaN and Inf",
			pts: []RawPoint{
				{X: math.NaN(), Y: 10, T: t0},
				{X: 100, Y: 100, T: t0.Add(10 * time.Millisecond)},
				{X: math.Inf(1), Y: 100, T: t0.Add(20 * time.Millisecond)},
				{X: 140, Y: 110, T: t0.Add(30 * time.Millisecond)},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			poly := GenerateStrokeOutline(tc.pts, style)
			assertValidPolygon(t, poly)
			b := RectFromPoints(poly)
			if b.Width() < 1.0 || b.Height() < 1.0 {
				t.Fatalf("outline collapsed to invisible bounds %+v", b)
			}
			// Also verify live incomplete preview is valid and non-empty.
			live := GenerateStrokeOutlineWithOptions(tc.pts, style, false)
			assertValidPolygon(t, live)
		})
	}

	// NaN style parameters must never poison outline generation.
	badStyle := StrokeStyle{
		BaseWidth:  math.NaN(),
		Thinning:   math.NaN(),
		StartTaper: math.NaN(),
		EndTaper:   math.Inf(1),
		Mode:       ToolPen,
	}
	poly := GenerateStrokeOutline([]RawPoint{
		{X: 10, Y: 10, T: t0},
		{X: 90, Y: 10, T: t0.Add(30 * time.Millisecond)},
	}, badStyle)
	assertValidPolygon(t, poly)

	// BuildStroke with a degenerate empty SnappedShape must fall back to freehand outline
	// rather than producing an empty/invisible stroke.
	degenerateSnap := &SnappedShape{Kind: ShapeRect, Rect: EmptyRect()}
	st := BuildStroke([]RawPoint{
		{X: 10, Y: 10, T: t0},
		{X: 80, Y: 10, T: t0.Add(30 * time.Millisecond)},
	}, style, degenerateSnap)
	assertValidPolygon(t, st.Outline)
	if st.SnappedShape != nil {
		t.Fatalf("expected degenerate SnappedShape to fall back to freehand (SnappedShape=nil)")
	}
	if st.Bounds.IsEmpty() {
		t.Fatalf("expected non-empty Bounds on fallback stroke")
	}
}

func TestDefaultPenGentleThinningVsHighThinning(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	slowPts := make([]RawPoint, 40)
	fastPts := make([]RawPoint, 40)
	for i := range slowPts {
		slowPts[i] = RawPoint{X: float64(i) * 5.0, Y: 100, T: t0.Add(time.Duration(i*50) * time.Millisecond)}
		fastPts[i] = RawPoint{X: float64(i) * 10.0, Y: 100, T: t0.Add(time.Duration(i*5) * time.Millisecond)}
	}

	gentle := DefaultPenStyle()
	gentle.StartTaper = 0
	gentle.EndTaper = 0
	gentleRatio := measureCrossSectionHeight(GenerateStrokeOutline(slowPts, gentle), 120, 10) /
		measureCrossSectionHeight(GenerateStrokeOutline(fastPts, gentle), 200, 15)

	strong := gentle
	strong.Thinning = MaxThinning
	strongRatio := measureCrossSectionHeight(GenerateStrokeOutline(slowPts, strong), 120, 10) /
		measureCrossSectionHeight(GenerateStrokeOutline(fastPts, strong), 200, 15)

	if gentleRatio < 1.05 || gentleRatio > 1.45 {
		t.Fatalf("expected gentle default thinning ratio in [1.05, 1.45], got %.3f", gentleRatio)
	}
	if strongRatio <= gentleRatio {
		t.Fatalf("expected MaxThinning ratio (%.3f) > default gentle ratio (%.3f)", strongRatio, gentleRatio)
	}

	// Zero thinning must yield uniform stroke width.
	uniform := gentle
	uniform.Thinning = 0
	uSlow := measureCrossSectionHeight(GenerateStrokeOutline(slowPts, uniform), 120, 10)
	uFast := measureCrossSectionHeight(GenerateStrokeOutline(fastPts, uniform), 200, 15)
	if math.Abs(uSlow-uFast) > 0.2 {
		t.Fatalf("Thinning=0 should give uniform width: slow=%.3f fast=%.3f", uSlow, uFast)
	}
}

func TestFreehandChineseWidthRangeAndDtJitterImmunity(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	style := DefaultPenStyle()
	style.BaseWidth = 10.0
	style.Thinning = MaxThinning // 0.8 (maximum variation)
	style.StartTaper = 0
	style.EndTaper = 0

	// 1. Extreme slow (10 px/s) vs extreme fast (10,000 px/s) must stay strictly
	// within [0.75x, 1.15x] of BaseWidth (7.5px .. 11.5px).
	slowPts := make([]RawPoint, 40)
	fastPts := make([]RawPoint, 40)
	for i := range slowPts {
		slowPts[i] = RawPoint{X: float64(i) * 2.0, Y: 100, T: t0.Add(time.Duration(i*200) * time.Millisecond)}
		fastPts[i] = RawPoint{X: float64(i) * 40.0, Y: 100, T: t0.Add(time.Duration(i*4) * time.Millisecond)}
	}
	slowThick := measureCrossSectionHeight(GenerateStrokeOutline(slowPts, style), 40, 8)
	fastThick := measureCrossSectionHeight(GenerateStrokeOutline(fastPts, style), 800, 40)
	if slowThick > style.BaseWidth*1.16 || slowThick < style.BaseWidth*0.95 {
		t.Fatalf("slow stroke width %.3f outside steady Chinese upper bound [9.5, 11.5]", slowThick)
	}
	if fastThick < style.BaseWidth*0.74 || fastThick > style.BaseWidth*1.0 {
		t.Fatalf("fast stroke width %.3f outside steady Chinese lower bound [7.5, 10.0]", fastThick)
	}

	// 2. Simulate severe dt jitter (alternating 0.5ms polling bursts and 250ms OS stalls)
	// on a uniformly spaced stroke: dt clamping + EMA velocity + maxDeltaRadius clamp
	// must prevent "糖葫芦" sausage-link width spikes!
	jitterPts := make([]RawPoint, 40)
	curT := t0
	for i := range jitterPts {
		if i > 0 {
			if i%2 == 0 {
				curT = curT.Add(500 * time.Microsecond) // high-polling burst
			} else {
				curT = curT.Add(250 * time.Millisecond) // OS stall
			}
		}
		jitterPts[i] = RawPoint{X: float64(i) * 6.0, Y: 100, T: curT}
	}
	poly := GenerateStrokeOutline(jitterPts, style)
	assertValidPolygon(t, poly)

	minW := math.Inf(1)
	maxW := 0.0
	for x := 30.0; x <= 200.0; x += 12.0 {
		h := measureCrossSectionHeight(poly, x, 6.0)
		if h <= 0 {
			continue
		}
		if h < minW {
			minW = h
		}
		if h > maxW {
			maxW = h
		}
	}
	if maxW-minW > style.BaseWidth*0.20 {
		t.Fatalf("dt jitter caused sausage-link width twitching: minW=%.2f maxW=%.2f (diff=%.2f)", minW, maxW, maxW-minW)
	}
}
