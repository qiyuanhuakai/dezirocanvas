package ink

import (
	"math"
	"testing"
	"time"
)

func TestSpringConfigFromSmoothingAndNoOvershoot(t *testing.T) {
	c0 := SpringConfigFromSmoothing(0.0)
	c5 := SpringConfigFromSmoothing(0.5)
	c1 := SpringConfigFromSmoothing(1.0)

	if !(c0.Stiffness > c5.Stiffness && c5.Stiffness > c1.Stiffness) {
		t.Fatalf("Stiffness should decrease with smoothing: %v, %v, %v", c0.Stiffness, c5.Stiffness, c1.Stiffness)
	}
	if !(c0.Damping > c5.Damping && c5.Damping > c1.Damping) {
		t.Fatalf("Damping should decrease with smoothing: %v, %v, %v", c0.Damping, c5.Damping, c1.Damping)
	}
	if !c5.CornerPreservation {
		t.Fatalf("CornerPreservation should be enabled by default")
	}
	deg := c5.CornerTurnAngle * 180.0 / math.Pi
	if deg < 60.0 || deg > 75.0 {
		t.Fatalf("default CornerTurnAngle = %.1f°, want in [60°, 75°]", deg)
	}

	// Step response must converge smoothly to target without bouncy overshoot.
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	f := NewSpringFilterFromSmoothing(0.5)
	f.FilterPoint(0, 0, t0)
	maxX := 0.0
	for i := 1; i <= 40; i++ {
		pos, _ := f.FilterPoint(100, 0, t0.Add(time.Duration(i*8)*time.Millisecond))
		if pos.X > maxX {
			maxX = pos.X
		}
	}
	if maxX > 100.5 {
		t.Fatalf("overdamped spring must not overshoot target 100: maxX=%.3f", maxX)
	}
	if f.Position().X < 98.0 {
		t.Fatalf("spring failed to converge to target 100 within 320ms: pos=%.3f", f.Position().X)
	}
}

func TestSpringJitterReductionAndSteadySweep(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	dt := 8 * time.Millisecond

	f := NewSpringFilterFromSmoothing(0.75)
	rawErrSq := 0.0
	filtErrSq := 0.0
	for i := 0; i < 80; i++ {
		trueX := float64(i) * 1.5
		trueY := 100.0
		jitter := 2.0
		if i%2 == 1 {
			jitter = -2.0
		}
		rawY := trueY + jitter
		out := f.Filter(RawPoint{X: trueX, Y: rawY, T: t0.Add(time.Duration(i) * dt)})
		if i >= 12 {
			rawErrSq += (rawY - trueY) * (rawY - trueY)
			filtErrSq += (out.Y - trueY) * (out.Y - trueY)
		}
	}
	if filtErrSq >= rawErrSq*0.35 {
		t.Fatalf("expected strong spring jitter damping: filtErrSq=%.2f rawErrSq=%.2f", filtErrSq, rawErrSq)
	}
}

func TestSpringCornerPreservationZeroesVelocityOnChineseTurn(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	dt := 10 * time.Millisecond

	// Simulate Chinese 横折 / 口 corner: horizontal to (100, 100), then sharp 90° drop.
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

	cfgWith := SpringConfigFromSmoothing(0.85)
	cfgWith.CornerPreservation = true
	fWith := NewSpringFilter2D(cfgWith)

	cfgWithout := cfgWith
	cfgWithout.CornerPreservation = false
	fWithout := NewSpringFilter2D(cfgWithout)

	corner := Vec2{X: 100, Y: 100}
	minDistWith := math.Inf(1)
	minDistWithout := math.Inf(1)
	cornerTriggered := false
	velZeroAtCorner := false

	for _, p := range rawPts {
		ptsWith, reset := fWith.FilterCornerAware(p)
		if reset {
			cornerTriggered = true
			if fWith.Velocity().Len() == 0 {
				velZeroAtCorner = true
			}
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
		t.Fatalf("expected spring corner preservation to trigger on 90° turn")
	}
	if !velZeroAtCorner {
		t.Fatalf("expected spring velocity to be zeroed immediately on sharp corner")
	}
	if minDistWith > 0.5 {
		t.Fatalf("expected exact corner vertex lock (<= 0.5px), got %.3f", minDistWith)
	}
	if minDistWith >= minDistWithout {
		t.Fatalf("corner-preserved spring should be crisper than unpreserved: with=%.3f without=%.3f", minDistWith, minDistWithout)
	}
}

func TestSpringSmoothCircleNoFalseCornerResetAndNaNSafety(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	f := NewSpringFilterFromSmoothing(0.5)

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
		t.Fatalf("smooth circle should not trigger false spring corner resets, got %d", resets)
	}

	// Non-finite input must not corrupt position or velocity.
	p, _ := f.FilterPoint(math.NaN(), math.Inf(1), t0.Add(time.Duration(n*15)*time.Millisecond))
	if !isFinite(p.X) || !isFinite(p.Y) || !isFinite(f.Velocity().X) || !isFinite(f.Velocity().Y) {
		t.Fatalf("NaN/Inf input corrupted spring filter state: pos=%+v vel=%+v", p, f.Velocity())
	}
}
