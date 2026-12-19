package ink

import (
	"math"
	"testing"
	"time"
)

func TestBeautifyStrokeSmoothCurveMaxDeviationAndTimestamps(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	cfg := DefaultBeautifyConfig()

	// Smooth arc with ±0.9px high-frequency hand wobble.
	raw := make([]RawPoint, 60)
	for i := range raw {
		u := float64(i) / 59.0
		ang := u * math.Pi * 0.75
		wobble := 0.9
		if i%2 == 1 {
			wobble = -0.9
		}
		r := 140.0 + wobble
		raw[i] = RawPoint{
			X: 200 + r*math.Cos(ang),
			Y: 200 + r*math.Sin(ang),
			T: t0.Add(time.Duration(i*10) * time.Millisecond),
		}
	}

	out := BeautifyStroke(raw, cfg)
	if len(out) < 3 {
		t.Fatalf("expected beautified curve with >= 3 points, got %d", len(out))
	}

	// Endpoints must be preserved verbatim.
	if out[0] != raw[0] || out[len(out)-1] != raw[len(raw)-1] {
		t.Fatalf("endpoints must be preserved: start=%+v/%+v end=%+v/%+v", out[0], raw[0], out[len(out)-1], raw[len(raw)-1])
	}

	// Timestamps must remain monotonic.
	for i := 1; i < len(out); i++ {
		if out[i].T.Before(out[i-1].T) {
			t.Fatalf("non-monotonic timestamp at %d: %v < %v", i, out[i].T, out[i-1].T)
		}
	}

	// Strict <= 1.5px deviation guarantee in BOTH directions (no jarring pen-up jump!).
	fwdDev := maxPolylineDeviation(out, raw)
	revDev := maxPolylineDeviation(raw, out)
	if fwdDev > cfg.MaxDeviation+1e-6 || revDev > cfg.MaxDeviation+1e-6 {
		t.Fatalf("beautified curve exceeded MaxDeviation %.2fpx: fwd=%.3fpx rev=%.3fpx", cfg.MaxDeviation, fwdDev, revDev)
	}

	// Verify micro-wobble was actually reduced (lower total turning variation).
	rawVecs := extractSpatialVecs(raw)
	outVecs := extractSpatialVecs(out)
	_, rawAbsTurn := polylineTurns(rawVecs)
	_, outAbsTurn := polylineTurns(outVecs)
	if outAbsTurn >= rawAbsTurn*0.5 {
		t.Fatalf("expected beautifier to smooth micro-wobble: rawAbsTurn=%.2f outAbsTurn=%.2f", rawAbsTurn, outAbsTurn)
	}
}

func TestBeautifyStrokePreservesChineseSharpCorners(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	cfg := DefaultBeautifyConfig()

	// Build a Chinese 口/横折 path with two crisp 90° corners at (180, 100) and (180, 180).
	c1 := Vec2{X: 180, Y: 100}
	c2 := Vec2{X: 180, Y: 180}
	verts := []Vec2{{100, 100}, c1, c2, {100, 180}}

	var raw []RawPoint
	idx := 0
	for s := 0; s < len(verts)-1; s++ {
		for i := 0; i < 20; i++ {
			u := float64(i) / 20.0
			p := verts[s].Lerp(verts[s+1], u)
			// Subtle hand tremor along straight edges, zero at exact corners.
			if i > 1 && i < 19 {
				if i%2 == 0 {
					p.X += 0.5
					p.Y -= 0.5
				} else {
					p.X -= 0.5
					p.Y += 0.5
				}
			}
			raw = append(raw, RawPoint{X: p.X, Y: p.Y, T: t0.Add(time.Duration(idx*8) * time.Millisecond)})
			idx++
		}
	}
	raw = append(raw, RawPoint{X: verts[len(verts)-1].X, Y: verts[len(verts)-1].Y, T: t0.Add(time.Duration(idx*8) * time.Millisecond)})

	out := BeautifyStroke(raw, cfg)

	// Both sharp 90° corners must be preserved within <= 0.5px.
	for _, corner := range []Vec2{c1, c2} {
		minD := math.Inf(1)
		for _, p := range out {
			if d := p.Vec2().Dist(corner); d < minD {
				minD = d
			}
		}
		if minD > 0.5 {
			t.Fatalf("sharp corner %+v was rounded: min dist = %.3fpx", corner, minD)
		}
	}

	// Overall deviation must still stay strictly <= MaxDeviation (1.5px).
	if dev := maxPolylineDeviation(out, raw); dev > cfg.MaxDeviation+1e-6 {
		t.Fatalf("cornered stroke exceeded MaxDeviation %.2fpx: got %.3fpx", cfg.MaxDeviation, dev)
	}
}

func TestBeautifyStrokeDisabledAndEdgeCases(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	pts := []RawPoint{
		{X: 10, Y: 10, T: t0},
		{X: 20, Y: 15, T: t0.Add(10 * time.Millisecond)},
		{X: 30, Y: 10, T: t0.Add(20 * time.Millisecond)},
	}

	disabled := DefaultBeautifyConfig()
	disabled.Enabled = false
	out := BeautifyStroke(pts, disabled)
	if len(out) != len(pts) || out[1] != pts[1] {
		t.Fatalf("disabled beautifier should return unmodified copy")
	}

	if BeautifyStroke(nil, DefaultBeautifyConfig()) != nil {
		t.Fatalf("nil input should return nil")
	}

	single := []RawPoint{{X: 5, Y: 5, T: t0}}
	if got := BeautifyStroke(single, DefaultBeautifyConfig()); len(got) != 1 || got[0] != single[0] {
		t.Fatalf("single point should pass through unchanged")
	}
}
