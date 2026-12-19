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
