package ink

import (
	"math"
	"testing"
	"time"
)

func TestOneEuroSmoothingMapping(t *testing.T) {
	c0 := OneEuroConfigFromSmoothing(0.0)
	c5 := OneEuroConfigFromSmoothing(0.5)
	c1 := OneEuroConfigFromSmoothing(1.0)

	if !(c0.MinCutoff > c5.MinCutoff && c5.MinCutoff > c1.MinCutoff) {
		t.Fatalf("MinCutoff should decrease with smoothing: %v, %v, %v", c0.MinCutoff, c5.MinCutoff, c1.MinCutoff)
	}
	if !(c0.Beta > c5.Beta && c5.Beta > c1.Beta) {
		t.Fatalf("Beta should decrease with smoothing: %v, %v, %v", c0.Beta, c5.Beta, c1.Beta)
	}
	if !c5.CornerPreservation {
		t.Fatalf("CornerPreservation should be enabled by default")
	}
}

func TestOneEuroJitterReductionAndDynamicCutoff(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	dt := 8 * time.Millisecond // ~125 Hz mouse

	// 1. Slow movement with high-frequency alternating hand tremor (±2px).
	fSlow := NewOneEuroFilterFromSmoothing(0.7)
	rawErrSq := 0.0
	filtErrSq := 0.0
	const steps = 80
	for i := 0; i < steps; i++ {
		trueX := float64(i) * 0.5 // ~62.5 px/s slow motion
		trueY := 100.0
		jitter := 2.0
		if i%2 == 1 {
			jitter = -2.0
		}
		rawY := trueY + jitter
		out := fSlow.Filter(RawPoint{X: trueX, Y: rawY, T: t0.Add(time.Duration(i) * dt)})
		if i >= 10 {
			rawErrSq += (rawY - trueY) * (rawY - trueY)
			filtErrSq += (out.Y - trueY) * (out.Y - trueY)
		}
	}
	slowCutoff := fSlow.LastCutoff()
	if filtErrSq >= rawErrSq*0.35 {
		t.Fatalf("expected strong jitter reduction at slow speed: filtErrSq=%f rawErrSq=%f", filtErrSq, rawErrSq)
	}

	// 2. Fast sweep (~1500 px/s) -> dynamic cutoff should rise significantly above slowCutoff.
	fFast := NewOneEuroFilterFromSmoothing(0.7)
	var lastOut RawPoint
	var lastRawX float64
	for i := 0; i < 40; i++ {
		lastRawX = float64(i) * 12.0 // 1500 px/s
		lastOut = fFast.Filter(RawPoint{X: lastRawX, Y: 100, T: t0.Add(time.Duration(i) * dt)})
	}
	fastCutoff := fFast.LastCutoff()
	if fastCutoff <= slowCutoff*2.0 {
		t.Fatalf("dynamic cutoff should rise on fast motion: fast=%f slow=%f", fastCutoff, slowCutoff)
	}
	if math.Abs(lastOut.X-lastRawX) > 25.0 {
		t.Fatalf("lag during fast sweep too large: lag=%f", math.Abs(lastOut.X-lastRawX))
	}
}

func TestOneEuroChineseCornerPreservationSharpTurn(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	dt := 10 * time.Millisecond

	// Simulate Chinese 横折 (horizontal segment to (100, 100), then sharp 90° vertical drop).
	var rawPts []RawPoint
	idx := 0
	for x := 0.0; x <= 100.0; x += 5.0 {
		rawPts = append(rawPts, RawPoint{X: x, Y: 100, T: t0.Add(time.Duration(idx) * dt)})
		idx++
	}
	for y := 105.0; y <= 200.0; y += 5.0 {
		rawPts = append(rawPts, RawPoint{X: 100, Y: y, T: t0.Add(time.Duration(idx) * dt)})
		idx++
	}

	// Filter WITH corner preservation (high smoothing to stress-test corner rounding).
	cfgWith := OneEuroConfigFromSmoothing(0.9)
	cfgWith.CornerPreservation = true
	fWith := NewOneEuroFilter2D(cfgWith)

	// Filter WITHOUT corner preservation.
	cfgWithout := cfgWith
	cfgWithout.CornerPreservation = false
	fWithout := NewOneEuroFilter2D(cfgWithout)

	corner := Vec2{X: 100, Y: 100}
	minDistWith := math.Inf(1)
	minDistWithout := math.Inf(1)
	cornerTriggered := false

	for _, p := range rawPts {
		ptsWith, reset := fWith.FilterCornerAware(p)
		if reset {
			cornerTriggered = true
		}
		for _, fp := range ptsWith {
			if d := fp.Vec2().Dist(corner); d < minDistWith {
				minDistWith = d
			}
		}
		fpWithout := fWithout.Filter(p)
		if d := fpWithout.Vec2().Dist(corner); d < minDistWithout {
			minDistWithout = d
		}
	}

	if !cornerTriggered {
		t.Fatalf("expected CornerPreservation to trigger on 90° Chinese 横折 turn")
	}
	if minDistWith > 0.5 {
		t.Fatalf("expected exact corner preservation (dist <= 0.5px), got %f", minDistWith)
	}
	if minDistWith >= minDistWithout {
		t.Fatalf("corner preservation should be crisper than unpreserved filter: with=%f without=%f", minDistWith, minDistWithout)
	}
}

func TestOneEuroChineseCornerPreservationSpeedDrop(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	cfg := OneEuroConfigFromSmoothing(0.85)
	cfg.CornerPreservation = true
	cfg.CornerMinSpeed = 40.0
	f := NewOneEuroFilter2D(cfg)

	// Fast stroke moving at 600 px/s, then sudden 顿笔 pause (speed drops to 5 px/s).
	for i := 0; i < 15; i++ {
		f.Filter(RawPoint{X: float64(i) * 6.0, Y: 50, T: t0.Add(time.Duration(i*10) * time.Millisecond)})
	}
	// Sudden deceleration at (84.05, 50) after 10ms -> speed = 5 px/s < 40 px/s.
	pos, reset := f.FilterPoint(84.05, 50, t0.Add(150*time.Millisecond))
	if !reset {
		t.Fatalf("expected speed-drop corner reset on 顿笔 pause")
	}
	if math.Abs(pos.X-84.05) > 1e-6 || math.Abs(pos.Y-50) > 1e-6 {
		t.Fatalf("expected immediate snap to raw point on speed drop, got %+v", pos)
	}
}

func TestOneEuroSmoothCurveDoesNotFalseReset(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	f := NewOneEuroFilterFromSmoothing(0.5)

	resets := 0
	const n = 72
	for i := 0; i < n; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(n)
		x := 200 + 120*math.Cos(ang)
		y := 200 + 120*math.Sin(ang)
		_, reset := f.FilterPoint(x, y, t0.Add(time.Duration(i*15)*time.Millisecond))
		if reset {
			resets++
		}
	}
	if resets > 0 {
		t.Fatalf("smooth circle should not trigger false corner resets, got %d", resets)
	}
}

func TestOneEuroIgnoresNonFiniteInput(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	f := NewOneEuroFilterFromSmoothing(0.5)

	p0, _ := f.FilterPoint(math.NaN(), 10, t0)
	if math.IsNaN(p0.X) || math.IsNaN(p0.Y) {
		t.Fatalf("filter returned NaN before init: %+v", p0)
	}

	p1, _ := f.FilterPoint(50, 60, t0.Add(10*time.Millisecond))
	if p1.X != 50 || p1.Y != 60 {
		t.Fatalf("expected clean init after ignored NaN, got %+v", p1)
	}

	p2, _ := f.FilterPoint(math.Inf(1), math.NaN(), t0.Add(20*time.Millisecond))
	if math.IsNaN(p2.X) || math.IsNaN(p2.Y) || math.IsInf(p2.X, 0) || math.IsInf(p2.Y, 0) {
		t.Fatalf("non-finite sample corrupted filter state: %+v", p2)
	}
	p3, _ := f.FilterPoint(70, 80, t0.Add(30*time.Millisecond))
	if math.IsNaN(p3.X) || math.IsNaN(p3.Y) {
		t.Fatalf("subsequent valid sample produced NaN: %+v", p3)
	}
}
