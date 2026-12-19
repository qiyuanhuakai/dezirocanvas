package ink

import (
	"math"
	"testing"
	"time"
)

func TestPredictStrokeTipSmoothMotionAndNonMutation(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	// Constant 500 px/s motion along +X (5px per 10ms).
	pts := []RawPoint{
		{X: 100, Y: 200, T: t0},
		{X: 105, Y: 200, T: t0.Add(10 * time.Millisecond)},
		{X: 110, Y: 200, T: t0.Add(20 * time.Millisecond)},
		{X: 115, Y: 200, T: t0.Add(30 * time.Millisecond)},
	}
	snapshot := append([]RawPoint(nil), pts...)

	pred, ok := PredictStrokeTip(pts, 12*time.Millisecond)
	if !ok {
		t.Fatalf("expected valid 1-frame prediction during smooth motion")
	}
	// At 500 px/s * 12ms = +6.0px -> X ≈ 121.0, Y == 200.0
	if math.Abs(pred.X-121.0) > 0.5 || math.Abs(pred.Y-200.0) > 0.1 {
		t.Fatalf("unexpected predicted tip: got (%.2f, %.2f), want ~(121.0, 200.0)", pred.X, pred.Y)
	}
	if pred.T != pts[len(pts)-1].T.Add(12*time.Millisecond) {
		t.Fatalf("unexpected predicted timestamp: got %v", pred.T)
	}

	// Verify input slice was NOT mutated.
	for i := range pts {
		if pts[i] != snapshot[i] {
			t.Fatalf("PredictStrokeTip mutated input points at %d", i)
		}
	}
}

func TestPredictStrokeTipCornerAndStopSafety(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	// 1. Sharp 90° corner -> must suppress prediction (zero overshoot).
	cornerPts := []RawPoint{
		{X: 100, Y: 100, T: t0},
		{X: 120, Y: 100, T: t0.Add(10 * time.Millisecond)},
		{X: 120, Y: 120, T: t0.Add(20 * time.Millisecond)},
	}
	if pred, ok := PredictStrokeTip(cornerPts, DefaultPredictionHorizon); ok {
		t.Fatalf("prediction must suppress across sharp 90° corner, got %+v", pred)
	}

	// 2. Stationary dwell at end -> must suppress prediction.
	dwellPts := []RawPoint{
		{X: 100, Y: 100, T: t0},
		{X: 120, Y: 100, T: t0.Add(10 * time.Millisecond)},
		{X: 120, Y: 100, T: t0.Add(40 * time.Millisecond)},
	}
	if pred, ok := PredictStrokeTip(dwellPts, DefaultPredictionHorizon); ok {
		t.Fatalf("prediction must suppress when stationary, got %+v", pred)
	}

	// 3. Long pause gap (> 60ms) -> must suppress prediction.
	stalePts := []RawPoint{
		{X: 100, Y: 100, T: t0},
		{X: 120, Y: 100, T: t0.Add(100 * time.Millisecond)},
	}
	if pred, ok := PredictStrokeTip(stalePts, DefaultPredictionHorizon); ok {
		t.Fatalf("prediction must suppress after stale gap, got %+v", pred)
	}

	// 4. Extreme fast burst -> lookahead clamped to <= predictMaxDistPx (24px).
	burstPts := []RawPoint{
		{X: 100, Y: 100, T: t0},
		{X: 400, Y: 100, T: t0.Add(5 * time.Millisecond)},
	}
	pred, ok := PredictStrokeTip(burstPts, 16*time.Millisecond)
	if !ok {
		t.Fatalf("expected clamped prediction on fast burst")
	}
	if d := pred.Vec2().Dist(Vec2{400, 100}); d > predictMaxDistPx+1e-6 {
		t.Fatalf("predicted lookahead %.2fpx exceeded safety cap %.2fpx", d, predictMaxDistPx)
	}
}

func TestInputControllerPredictedPointsTransientOnly(t *testing.T) {
	cfg := DefaultInputConfig()
	cfg.SniperSlowdownEnabled = false
	ic := NewInputController(cfg)
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	ic.SetMode(ToolPen, t0)
	ic.OnPointerMove(100, 100, t0)
	ic.OnMouseDown(t0.Add(10 * time.Millisecond))
	for i := 1; i <= 5; i++ {
		ic.OnPointerMove(100+float64(i)*10, 100, t0.Add(time.Duration(10+i*10)*time.Millisecond))
	}

	realBefore := ic.ActivePoints()
	predPts := ic.PredictedPoints(DefaultPredictionHorizon)
	realAfter := ic.ActivePoints()

	if len(predPts) != len(realBefore)+1 {
		t.Fatalf("expected PredictedPoints to append 1 transient point: real=%d pred=%d", len(realBefore), len(predPts))
	}
	if len(realAfter) != len(realBefore) {
		t.Fatalf("PredictedPoints must never mutate recorded ActivePoints")
	}
	predNib, ok := ic.PredictedNib(DefaultPredictionHorizon)
	if !ok || predNib.X <= realBefore[len(realBefore)-1].X {
		t.Fatalf("expected PredictedNib ahead of last real point: pred=%+v ok=%v last=%+v", predNib, ok, realBefore[len(realBefore)-1])
	}
}
