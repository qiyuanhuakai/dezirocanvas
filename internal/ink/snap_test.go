package ink

import (
	"math"
	"testing"
	"time"
)

func TestHasDwellAndDetectShapeWithDwell(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	// Build a straight horizontal line without dwell.
	pts := make([]RawPoint, 25)
	for i := range pts {
		pts[i] = RawPoint{
			X: float64(i) * 10.0,
			Y: 100,
			T: t0.Add(time.Duration(i*15) * time.Millisecond),
		}
	}
	if HasDwell(pts) {
		t.Fatalf("moving stroke without pause should not report dwell")
	}
	if _, ok := DetectShapeWithDwell(pts); ok {
		t.Fatalf("DetectShapeWithDwell must reject stroke without %v dwell", DefaultDwellDuration)
	}

	// Short natural pause (320ms < 450ms DefaultDwellDuration) must NOT misfire snapping.
	lastT := pts[len(pts)-1].T
	shortPause := append(append([]RawPoint(nil), pts...),
		RawPoint{X: 241, Y: 101, T: lastT.Add(160 * time.Millisecond)},
		RawPoint{X: 240, Y: 99.5, T: lastT.Add(320 * time.Millisecond)},
	)
	if HasDwell(shortPause) {
		t.Fatalf("320ms short pause should not trigger %v default dwell", DefaultDwellDuration)
	}

	// Intentional hold (480ms >= 450ms) with 2px micro-tremor snaps cleanly.
	pts = append(pts,
		RawPoint{X: 241, Y: 101, T: lastT.Add(240 * time.Millisecond)},
		RawPoint{X: 240, Y: 99.5, T: lastT.Add(480 * time.Millisecond)},
	)
	if !HasDwell(pts) {
		t.Fatalf("expected HasDwell=true after 480ms stationary hold")
	}
	shape, ok := DetectShapeWithDwell(pts)
	if !ok || shape.Kind != ShapeLine {
		t.Fatalf("expected ShapeLine after dwell, got ok=%v shape=%+v", ok, shape)
	}
	outline, _ := GenerateShapeOutline(shape, DefaultPenStyle())
	if len(outline) < 3 {
		t.Fatalf("snapped shape must produce non-empty outline, got %d verts", len(outline))
	}
}

func TestDetectShapeLine(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	// Slightly wobbly near-horizontal underline (2° tilt -> should axis-align!).
	pts := make([]RawPoint, 30)
	for i := range pts {
		u := float64(i) / 29.0
		wobble := math.Sin(u*math.Pi*4) * 2.5
		pts[i] = RawPoint{
			X: 50 + u*220,
			Y: 100 + u*6 + wobble,
			T: t0.Add(time.Duration(i*10) * time.Millisecond),
		}
	}
	shape, ok := DetectShape(pts)
	if !ok || shape.Kind != ShapeLine {
		t.Fatalf("expected ShapeLine, got ok=%v shape=%+v", ok, shape)
	}
	if math.Abs(shape.Start.Y-shape.End.Y) > 1e-6 {
		t.Fatalf("expected near-horizontal line to axis-align, got Start=%+v End=%+v", shape.Start, shape.End)
	}

	// Intentional 30° diagonal line should NOT snap to horizontal.
	diag := make([]RawPoint, 25)
	for i := range diag {
		u := float64(i) / 24.0
		diag[i] = RawPoint{X: 50 + u*180, Y: 50 + u*105, T: t0.Add(time.Duration(i*10) * time.Millisecond)}
	}
	dShape, ok := DetectShape(diag)
	if !ok || dShape.Kind != ShapeLine {
		t.Fatalf("expected diagonal ShapeLine, got ok=%v shape=%+v", ok, dShape)
	}
	if math.Abs(dShape.End.Y-dShape.Start.Y) < 80 {
		t.Fatalf("diagonal line should keep its slope: %+v", dShape)
	}
}

func TestDetectShapeArrow(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	// Single-stroke arrow: shaft (50,100)->(250,100), then V-arrowhead barbs.
	var pts []RawPoint
	idx := 0
	addSeg := func(a, b Vec2, steps int) {
		for i := 0; i < steps; i++ {
			u := float64(i) / float64(steps)
			p := a.Lerp(b, u)
			pts = append(pts, RawPoint{X: p.X, Y: p.Y, T: t0.Add(time.Duration(idx*10) * time.Millisecond)})
			idx++
		}
	}
	tip := Vec2{250, 100}
	barb1 := Vec2{220, 82}
	barb2 := Vec2{220, 118}
	addSeg(Vec2{50, 100}, tip, 20)
	addSeg(tip, barb1, 6)
	addSeg(barb1, tip, 5)
	addSeg(tip, barb2, 6)
	pts = append(pts, RawPoint{X: barb2.X, Y: barb2.Y, T: t0.Add(time.Duration(idx*10) * time.Millisecond)})

	shape, ok := DetectShape(pts)
	if !ok || shape.Kind != ShapeArrow {
		t.Fatalf("expected ShapeArrow (two-barb), got ok=%v shape=%+v", ok, shape)
	}
	if shape.Start.Dist(Vec2{50, 100}) > 5 || shape.End.Dist(tip) > 5 {
		t.Fatalf("arrow endpoints off: start=%+v end=%+v", shape.Start, shape.End)
	}

	// Quick single-barb arrow: shaft -> tip -> one backward barb.
	pts2 := pts[:27]
	shape2, ok2 := DetectShape(pts2)
	if !ok2 || shape2.Kind != ShapeArrow {
		t.Fatalf("expected ShapeArrow (single-barb), got ok=%v shape=%+v", ok2, shape2)
	}
}

func TestDetectShapeRectangle(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	corners := []Vec2{{100, 100}, {320, 100}, {320, 240}, {100, 240}, {104, 104}}
	var pts []RawPoint
	idx := 0
	for s := 0; s < 4; s++ {
		for i := 0; i < 15; i++ {
			u := float64(i) / 15.0
			p := corners[s].Lerp(corners[s+1], u)
			// Add realistic hand wobble (~2px)
			p.X += math.Sin(float64(idx)*0.7) * 2.0
			p.Y += math.Cos(float64(idx)*0.5) * 2.0
			pts = append(pts, RawPoint{X: p.X, Y: p.Y, T: t0.Add(time.Duration(idx*12) * time.Millisecond)})
			idx++
		}
	}

	shape, ok := DetectShape(pts)
	if !ok || shape.Kind != ShapeRect {
		t.Fatalf("expected ShapeRect, got ok=%v shape=%+v", ok, shape)
	}
	if math.Abs(shape.Rect.Width()-220) > 12 || math.Abs(shape.Rect.Height()-140) > 12 {
		t.Fatalf("unexpected snapped rect bounds: %+v", shape.Rect)
	}
}

func TestDetectShapeEllipseAndCircle(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	// 1. Hand-drawn ellipse (rx=100, ry=60)
	ellPts := make([]RawPoint, 65)
	for i := range ellPts {
		ang := 2.0 * math.Pi * float64(i) / 64.0
		wobble := math.Sin(ang*5) * 2.0
		ellPts[i] = RawPoint{
			X: 250 + (100+wobble)*math.Cos(ang),
			Y: 200 + (60+wobble)*math.Sin(ang),
			T: t0.Add(time.Duration(i*12) * time.Millisecond),
		}
	}
	ell, ok := DetectShape(ellPts)
	if !ok || ell.Kind != ShapeEllipse {
		t.Fatalf("expected ShapeEllipse, got ok=%v shape=%+v", ok, ell)
	}
	if math.Abs(ell.RadiusX-100) > 8 || math.Abs(ell.RadiusY-60) > 8 {
		t.Fatalf("unexpected ellipse radii: rx=%f ry=%f", ell.RadiusX, ell.RadiusY)
	}

	// 2. Near-circle (rx=78, ry=74) -> should snap to exact circle (RadiusX == RadiusY).
	circPts := make([]RawPoint, 65)
	for i := range circPts {
		ang := 2.0 * math.Pi * float64(i) / 64.0
		circPts[i] = RawPoint{
			X: 300 + 78*math.Cos(ang),
			Y: 300 + 74*math.Sin(ang),
			T: t0.Add(time.Duration(i*12) * time.Millisecond),
		}
	}
	circ, ok := DetectShape(circPts)
	if !ok || circ.Kind != ShapeEllipse {
		t.Fatalf("expected circle ShapeEllipse, got ok=%v shape=%+v", ok, circ)
	}
	if math.Abs(circ.RadiusX-circ.RadiusY) > 1e-6 {
		t.Fatalf("near-circle should snap to equal radii: rx=%f ry=%f", circ.RadiusX, circ.RadiusY)
	}
}

func TestDetectShapeRejectsChineseCharactersAndShortStrokes(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	makePoly := func(verts ...Vec2) []RawPoint {
		var pts []RawPoint
		idx := 0
		for s := 0; s < len(verts)-1; s++ {
			for i := 0; i < 8; i++ {
				p := verts[s].Lerp(verts[s+1], float64(i)/8.0)
				pts = append(pts, RawPoint{X: p.X, Y: p.Y, T: t0.Add(time.Duration(idx*10) * time.Millisecond)})
				idx++
			}
		}
		last := verts[len(verts)-1]
		pts = append(pts, RawPoint{X: last.X, Y: last.Y, T: t0.Add(time.Duration(idx*10) * time.Millisecond)})
		return pts
	}

	cases := []struct {
		name string
		pts  []RawPoint
	}{
		{
			name: "short Chinese horizontal 一 (35px)",
			pts:  makePoly(Vec2{100, 100}, Vec2{135, 100}),
		},
		{
			name: "short Chinese vertical 丨 (42px)",
			pts:  makePoly(Vec2{100, 100}, Vec2{100, 142}),
		},
		{
			name: "Chinese 横折 (L-shape 90° bend)",
			pts:  makePoly(Vec2{100, 100}, Vec2{180, 100}, Vec2{180, 180}),
		},
		{
			name: "Chinese short 竖钩 (vertical with small hook)",
			pts:  makePoly(Vec2{100, 100}, Vec2{100, 145}, Vec2{90, 138}),
		},
		{
			name: "Chinese 乙 / zigzag stroke",
			pts:  makePoly(Vec2{100, 100}, Vec2{170, 100}, Vec2{110, 170}, Vec2{190, 170}, Vec2{195, 150}),
		},
		{
			name: "small Chinese box 口 (24x24px)",
			pts:  makePoly(Vec2{100, 100}, Vec2{124, 100}, Vec2{124, 124}, Vec2{100, 124}, Vec2{100, 100}),
		},
	}

	// Add figure-8 scribble (reverses curvature -> must be rejected).
	fig8 := make([]RawPoint, 80)
	for i := range fig8 {
		ang := 2.0 * math.Pi * float64(i) / 79.0
		fig8[i] = RawPoint{
			X: 200 + 80*math.Sin(ang),
			Y: 200 + 80*math.Sin(2*ang),
			T: t0.Add(time.Duration(i*10) * time.Millisecond),
		}
	}
	cases = append(cases, struct {
		name string
		pts  []RawPoint
	}{name: "figure-8 scribble", pts: fig8})

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if shape, ok := DetectShape(tc.pts); ok {
				t.Fatalf("expected rejection for %q, but snapped to %+v", tc.name, shape)
			}
		})
	}
}
