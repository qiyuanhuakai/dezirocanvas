package ink

import (
	"math"
	"testing"
	"time"
)

// appendLinearSegment appends count points moving from the last point in pts along
// unit direction (dx, dy) at speedPxPerSec with frame step dt.
func appendLinearSegment(pts []RawPoint, dx, dy, speedPxPerSec float64, dt time.Duration, count int) []RawPoint {
	if len(pts) == 0 || count <= 0 {
		return pts
	}
	dir := Vec2{X: dx, Y: dy}.Norm()
	stepDist := speedPxPerSec * dt.Seconds()
	last := pts[len(pts)-1]
	for i := 1; i <= count; i++ {
		next := RawPoint{
			X: last.X + dir.X*stepDist,
			Y: last.Y + dir.Y*stepDist,
			T: last.T.Add(dt),
		}
		pts = append(pts, next)
		last = next
	}
	return pts
}

func TestLigatureDisabledByDefault(t *testing.T) {
	cfg := DefaultLigatureConfig()
	if cfg.Enabled {
		t.Fatal("DefaultLigatureConfig().Enabled must default to false (explicit opt-in)")
	}
	pen := DefaultPenStyle()
	if pen.LigatureEnabled {
		t.Fatal("DefaultPenStyle().LigatureEnabled must default to false")
	}

	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	pts := []RawPoint{{X: 100, Y: 100, T: t0}}
	pts = appendLinearSegment(pts, 0, 1, 220, 16*time.Millisecond, 15)
	pts = appendLinearSegment(pts, -1, -1, 1000, 16*time.Millisecond, 8)

	samples := AnalyzeLigature(pts, cfg)
	if len(samples) != len(pts) {
		t.Fatalf("expected %d samples, got %d", len(pts), len(samples))
	}
	for i, s := range samples {
		if s.State != LigatureWriting || s.WidthScale != 1.0 || s.AlphaScale != 1.0 {
			t.Fatalf("disabled analyzer sample[%d] = %+v, want Writing (1.0, 1.0)", i, s)
		}
	}

	// BuildStroke with default LigatureEnabled == false leaves SubStrokes nil.
	st := BuildStroke(pts, pen, nil)
	if len(st.SubStrokes) != 0 {
		t.Fatalf("expected nil/empty SubStrokes when LigatureEnabled=false, got %d", len(st.SubStrokes))
	}
}

func TestLigatureFalsePositiveProtectionHooksAndFlicks(t *testing.T) {
	cfg := DefaultLigatureConfig()
	cfg.Enabled = true
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	t.Run("ShortHook_Gou_12px", func(t *testing.T) {
		// Vertical down 50px (~250 px/s), then sharp 135° upward-left hook of ~12px at 900 px/s.
		pts := []RawPoint{{X: 100, Y: 100, T: t0}}
		pts = appendLinearSegment(pts, 0, 1, 250, 16*time.Millisecond, 13)    // ~52px down
		pts = appendLinearSegment(pts, -1, -1, 900, 6667*time.Microsecond, 2) // ~12px up-left hook

		samples := AnalyzeLigature(pts, cfg)
		for i, s := range samples {
			if s.State != LigatureWriting || s.WidthScale != 1.0 || s.AlphaScale != 1.0 {
				t.Fatalf("short 钩 hook must remain solid Writing; sample[%d] = %+v", i, s)
			}
		}
	})

	t.Run("ShortFlick_Ti_15px", func(t *testing.T) {
		// Short fast upward-right flick (提, -35°, ~15px at 950 px/s).
		pts := []RawPoint{{X: 100, Y: 150, T: t0}}
		ang := -35.0 * math.Pi / 180.0
		pts = appendLinearSegment(pts, math.Cos(ang), math.Sin(ang), 950, 8*time.Millisecond, 2) // 15.2px

		samples := AnalyzeLigature(pts, cfg)
		for i, s := range samples {
			if s.State != LigatureWriting || s.WidthScale != 1.0 || s.AlphaScale != 1.0 {
				t.Fatalf("short 提 flick must remain solid Writing; sample[%d] = %+v", i, s)
			}
		}
	})

	t.Run("DynamicCharHeightGateProtectsLargeCharHook", func(t *testing.T) {
		// Giant 160px tall vertical stroke -> dynamic gate = max(25, 0.25*160) = 40px.
		// A 30px upward-left hook MUST stay solid Writing.
		pts := []RawPoint{{X: 100, Y: 50, T: t0}}
		pts = appendLinearSegment(pts, 0, 1, 250, 16*time.Millisecond, 40) // 160px down
		pts = appendLinearSegment(pts, -1, -1, 900, 11*time.Millisecond, 3) // ~29.7px < 40px

		samples := AnalyzeLigature(pts, cfg)
		for i, s := range samples {
			if s.State != LigatureWriting || s.WidthScale != 1.0 || s.AlphaScale != 1.0 {
				t.Fatalf("30px hook on 160px char (gate=40px) must stay Writing; sample[%d] = %+v", i, s)
			}
		}

		// Extending the same upward-left return to ~60px (> 40px gate) MUST promote!
		ptsLong := appendLinearSegment(pts, -1, -1, 900, 11*time.Millisecond, 4) // +39.6px -> ~69px total
		samplesLong := AnalyzeLigature(ptsLong, cfg)
		foundJump := false
		for _, s := range samplesLong {
			if s.State == LigatureJumping {
				foundJump = true
				break
			}
		}
		if !foundJump {
			t.Fatal("69px upward-left return on 160px char (> 40px gate) must promote to LigatureJumping")
		}
	})

	t.Run("NormalHengPieCornerStaysWriting", func(t *testing.T) {
		// Chinese 横撇: horizontal right at 250 px/s, brief slow corner, 135° turn bottom-left at normal 300 px/s.
		pts := []RawPoint{{X: 100, Y: 100, T: t0}}
		pts = appendLinearSegment(pts, 1, 0, 250, 16*time.Millisecond, 12)  // 48px right
		pts = appendLinearSegment(pts, 1, 0, 100, 16*time.Millisecond, 2)   // slow corner
		pts = appendLinearSegment(pts, -1, 1, 300, 16*time.Millisecond, 12) // 57px normal 撇

		samples := AnalyzeLigature(pts, cfg)
		for i, s := range samples {
			if s.State != LigatureWriting || s.WidthScale != 1.0 || s.AlphaScale != 1.0 {
				t.Fatalf("normal writing 横撇 must stay Writing; sample[%d] = %+v", i, s)
			}
		}
	})
}

func TestLigatureDelayedBacktracking(t *testing.T) {
	cfg := DefaultLigatureConfig()
	cfg.Enabled = true
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	// Downward writing stroke (50px at 220 px/s), then long upward-left return (~64px at 800 px/s, 8px per 10ms frame).
	pts := []RawPoint{{X: 100, Y: 100, T: t0}}
	pts = appendLinearSegment(pts, 0, 1, 220, 16*time.Millisecond, 14) // indices 1..14 (~49px)
	jumpStartIdx := len(pts)                                           // index 15
	pts = appendLinearSegment(pts, -1, -1, 800, 10*time.Millisecond, 8) // 8 frames * 8px = 64px

	analyzer := NewLigatureAnalyzer(cfg)
	backtrackFrame := -1
	backtrackStart := -1

	for i, pt := range pts {
		s := analyzer.Push(pt)
		if i < jumpStartIdx {
			if s.State != LigatureWriting || s.WidthScale != 1.0 || s.AlphaScale != 1.0 {
				t.Fatalf("writing phase idx=%d got %+v, want Writing (1.0, 1.0)", i, s)
			}
			continue
		}

		jumpArc := float64(i-jumpStartIdx+1) * 8.0
		if jumpArc < cfg.MinJumpLength {
			// Must remain solid Writing while below MinJumpLength!
			if s.State != LigatureWriting || s.WidthScale != 1.0 || s.AlphaScale != 1.0 {
				t.Fatalf("before length gate (arc=%.1fpx < %.1fpx) idx=%d must stay Writing, got %+v",
					jumpArc, cfg.MinJumpLength, i, s)
			}
			if analyzer.Backtracked() {
				t.Fatalf("should not backtrack before MinJumpLength at idx=%d", i)
			}
		} else if backtrackFrame == -1 {
			// Crossing MinJumpLength must trigger retroactive backtracking!
			if !analyzer.Backtracked() {
				t.Fatalf("expected retroactive backtracking upon crossing MinJumpLength at idx=%d (arc=%.1fpx)", i, jumpArc)
			}
			backtrackFrame = i
			backtrackStart = analyzer.BacktrackStart()
			if backtrackStart != jumpStartIdx {
				t.Fatalf("BacktrackStart() = %d, want jumpStartIdx=%d", backtrackStart, jumpStartIdx)
			}
		}
	}

	if backtrackFrame == -1 {
		t.Fatal("delayed backtracking never triggered on 64px upward-left return")
	}

	// Verify retroactive rewrite flipped the entire jump span [jumpStartIdx .. end] to LigatureJumping
	// and reached full silk-thread 0.20 width & 0.25 alpha.
	final := analyzer.Samples()
	for i := jumpStartIdx; i < len(final); i++ {
		if final[i].State != LigatureJumping {
			t.Fatalf("retroactively rewritten sample[%d].State = %v, want LigatureJumping", i, final[i].State)
		}
	}
	last := final[len(final)-1]
	if math.Abs(last.WidthScale-cfg.JumpWidthScale) > 1e-6 || math.Abs(last.AlphaScale-cfg.JumpAlphaScale) > 1e-6 {
		t.Fatalf("settled jump sample = %+v, want WidthScale=%.2f AlphaScale=%.2f",
			last, cfg.JumpWidthScale, cfg.JumpAlphaScale)
	}
}

func TestLigatureBallisticForwardAndDiagonalJumps(t *testing.T) {
	cfg := DefaultLigatureConfig()
	cfg.Enabled = true
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	t.Run("LeftToRightRadical_TurnaroundRightwardJump", func(t *testing.T) {
		// Write leftward stroke (180° at 220 px/s), sharp 180° turnaround + ballistic surge
		// rightward (0° at 850 px/s, 54px), then land downward (+90° at 240 px/s) for next radical.
		pts := []RawPoint{{X: 160, Y: 100, T: t0}}
		pts = appendLinearSegment(pts, -1, 0, 220, 16*time.Millisecond, 10) // leftward writing
		jumpStart := len(pts)
		pts = appendLinearSegment(pts, 1, 0, 850, 10*time.Millisecond, 7) // 59.5px rightward ballistic jump (NOT in reverse sector!)
		landStart := len(pts)
		pts = appendLinearSegment(pts, 0, 1, 240, 16*time.Millisecond, 12) // downward writing on right radical

		samples := AnalyzeLigature(pts, cfg)

		jumpCount := 0
		for i := jumpStart; i < landStart; i++ {
			if samples[i].State == LigatureJumping {
				jumpCount++
			}
		}
		if jumpCount < 5 {
			t.Fatalf("expected rightward ballistic jump to promote, got only %d/%d Jumping samples",
				jumpCount, landStart-jumpStart)
		}
		// Must cleanly exit back to LigatureWriting upon landing turn/slowdown.
		if samples[landStart].State != LigatureWriting {
			t.Fatalf("landing turn (90°) must snap back to LigatureWriting at idx=%d, got %v",
				landStart, samples[landStart].State)
		}
		last := samples[len(samples)-1]
		if last.State != LigatureWriting || math.Abs(last.WidthScale-1.0) > 1e-6 || math.Abs(last.AlphaScale-1.0) > 1e-6 {
			t.Fatalf("post-landing writing must settle back to (1.0, 1.0), got %+v", last)
		}
	})

	t.Run("StopThenRightwardBallisticJump", func(t *testing.T) {
		// Vertical down (+90°), brief stop pause (<= StopSpeedThreshold), then ballistic rightward jump (0°).
		pts := []RawPoint{{X: 100, Y: 100, T: t0}}
		pts = appendLinearSegment(pts, 0, 1, 240, 16*time.Millisecond, 10)
		pts = appendLinearSegment(pts, 0, 1, 60, 16*time.Millisecond, 2) // brief near-stop pause
		jumpStart := len(pts)
		pts = appendLinearSegment(pts, 1, 0, 900, 10*time.Millisecond, 7) // 63px rightward ballistic jump
		landStart := len(pts)
		pts = appendLinearSegment(pts, 0, 1, 220, 16*time.Millisecond, 10) // land onto next stroke

		samples := AnalyzeLigature(pts, cfg)
		foundJump := false
		for i := jumpStart; i < landStart; i++ {
			if samples[i].State == LigatureJumping {
				foundJump = true
				break
			}
		}
		if !foundJump {
			t.Fatal("near-stop + rightward ballistic acceleration pulse must trigger LigatureJumping")
		}
		if samples[len(samples)-1].State != LigatureWriting {
			t.Fatal("must return to LigatureWriting after landing")
		}
	})

	t.Run("TopToBottomRadical_BottomLeftDiagonalJump", func(t *testing.T) {
		// Top horizontal right (0° at 230 px/s), sharp 135° turnaround + ballistic surge
		// bottom-left (+135° at 880 px/s, 61px — NOT in reverse sector!), then land rightward (0° at 240 px/s).
		pts := []RawPoint{{X: 100, Y: 100, T: t0}}
		pts = appendLinearSegment(pts, 1, 0, 230, 16*time.Millisecond, 12) // top horizontal stroke
		jumpStart := len(pts)
		pts = appendLinearSegment(pts, -1, 1, 880, 10*time.Millisecond, 7) // 61.6px bottom-left ballistic jump
		landStart := len(pts)
		pts = appendLinearSegment(pts, 1, 0, 240, 16*time.Millisecond, 12) // bottom radical horizontal stroke

		samples := AnalyzeLigature(pts, cfg)
		jumpCount := 0
		for i := jumpStart; i < landStart; i++ {
			if samples[i].State == LigatureJumping {
				jumpCount++
			}
		}
		if jumpCount < 5 {
			t.Fatalf("expected bottom-left ballistic jump to promote, got only %d/%d Jumping samples",
				jumpCount, landStart-jumpStart)
		}
		// Landing turn is 135° (>= ExitTurnAngleDeg) and MUST NOT re-trigger a new jump!
		for i := landStart; i < len(samples); i++ {
			if samples[i].State != LigatureWriting {
				t.Fatalf("post-landing horizontal stroke idx=%d unexpectedly re-triggered %v", i, samples[i].State)
			}
		}
		last := samples[len(samples)-1]
		if math.Abs(last.WidthScale-1.0) > 1e-6 || math.Abs(last.AlphaScale-1.0) > 1e-6 {
			t.Fatalf("post-landing writing must settle to (1.0, 1.0), got %+v", last)
		}
	})
}

func TestLigatureHysteresisAndSmoothLerp(t *testing.T) {
	cfg := DefaultLigatureConfig()
	cfg.Enabled = true
	cfg.TransitionFrames = 4
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	// Build stroke: writing -> upward-left jump with NOISY speed oscillating across
	// ReverseSpeedThreshold (600 px/s: alternating 500 and 740 px/s) -> slow landing.
	pts := []RawPoint{{X: 200, Y: 200, T: t0}}
	pts = appendLinearSegment(pts, 0, 1, 240, 16*time.Millisecond, 10) // solid writing
	jumpStart := len(pts)
	// First 5 frames establish jump (>25px), then 10 frames oscillate noisily around 600 px/s.
	pts = appendLinearSegment(pts, -1, -1, 820, 10*time.Millisecond, 5)
	noisySpeeds := []float64{500, 740, 480, 720, 510, 700, 490, 730, 520, 690}
	for _, sp := range noisySpeeds {
		pts = appendLinearSegment(pts, -1, -1, sp, 10*time.Millisecond, 1)
	}
	landStart := len(pts)
	// Landing slows down to 200 px/s and turns rightward.
	pts = appendLinearSegment(pts, 1, 0, 200, 16*time.Millisecond, 12)

	samples := AnalyzeLigature(pts, cfg)

	// 1. Check zero flickering during the entire noisy jump span!
	transitions := 0
	for i := 1; i < len(samples); i++ {
		if samples[i].State != samples[i-1].State {
			transitions++
		}
	}
	if transitions != 2 {
		t.Fatalf("expected exactly 2 state transitions (Writing->Jumping->Writing) with zero flicker, got %d", transitions)
	}
	for i := jumpStart; i < landStart; i++ {
		if samples[i].State != LigatureJumping {
			t.Fatalf("hysteresis failed: flickered at noisy jump idx=%d (%+v)", i, samples[i])
		}
	}

	// 2. Check 4-frame smooth monotonic Lerp on entry (1.0 -> 0.80 -> 0.60 -> 0.40 -> 0.20).
	expectedEntryW := []float64{0.80, 0.60, 0.40, 0.20}
	expectedEntryA := []float64{0.8125, 0.625, 0.4375, 0.25}
	for k := 0; k < 4; k++ {
		s := samples[jumpStart+k]
		if math.Abs(s.WidthScale-expectedEntryW[k]) > 1e-6 || math.Abs(s.AlphaScale-expectedEntryA[k]) > 1e-6 {
			t.Fatalf("entry Lerp frame %d got (W=%.4f, A=%.4f), want (W=%.4f, A=%.4f)",
				k, s.WidthScale, s.AlphaScale, expectedEntryW[k], expectedEntryA[k])
		}
	}

	// 3. Check 4-frame smooth monotonic Lerp on exit (0.20 -> 0.40 -> 0.60 -> 0.80 -> 1.00).
	expectedExitW := []float64{0.40, 0.60, 0.80, 1.00}
	expectedExitA := []float64{0.4375, 0.625, 0.8125, 1.00}
	for k := 0; k < 4; k++ {
		s := samples[landStart+k]
		if math.Abs(s.WidthScale-expectedExitW[k]) > 1e-6 || math.Abs(s.AlphaScale-expectedExitA[k]) > 1e-6 {
			t.Fatalf("exit Lerp frame %d got (W=%.4f, A=%.4f), want (W=%.4f, A=%.4f)",
				k, s.WidthScale, s.AlphaScale, expectedExitW[k], expectedExitA[k])
		}
	}
}

func TestGenerateLigatureSubStrokesAndStrokeLifecycle(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	pts := []RawPoint{{X: 100, Y: 100, T: t0}}
	pts = appendLinearSegment(pts, 0, 1, 240, 16*time.Millisecond, 12)   // stroke 1 down
	pts = appendLinearSegment(pts, -1, -1, 880, 10*time.Millisecond, 10) // long silk-thread ligature up-left
	pts = appendLinearSegment(pts, 1, 0, 240, 16*time.Millisecond, 12)   // stroke 2 right

	style := DefaultPenStyle()
	style.BaseWidth = 5.0
	style.LigatureEnabled = true

	cfg := DefaultLigatureConfig()
	cfg.Enabled = true

	fullOutline, segments := GenerateLigatureSubStrokes(pts, style, cfg, true)
	if len(fullOutline) < 10 {
		t.Fatalf("expected valid fullOutline polygon, got %d vertices", len(fullOutline))
	}
	if len(segments) < 3 {
		t.Fatalf("expected multiple quantized alpha segments (writing + transition + silk-thread), got %d", len(segments))
	}
	// Clean quantization must keep segment count compact (a handful of segments, not 1 per vertex).
	if len(segments) > 20 {
		t.Fatalf("too many quantized SubStrokes (%d); expected compact quantized runs", len(segments))
	}

	hasSolid := false
	hasSilk := false
	for idx, seg := range segments {
		if len(seg.Outline) < 3 {
			t.Fatalf("segment[%d] has degenerate outline (%d vertices)", idx, len(seg.Outline))
		}
		if !isFinite(seg.AlphaScale) || seg.AlphaScale < 0.05 || seg.AlphaScale > 1.0 {
			t.Fatalf("segment[%d] invalid AlphaScale: %v", idx, seg.AlphaScale)
		}
		if math.Abs(seg.AlphaScale-1.0) < 1e-6 {
			hasSolid = true
		}
		if math.Abs(seg.AlphaScale-cfg.JumpAlphaScale) < 1e-6 {
			hasSilk = true
		}
		for vi, v := range seg.Outline {
			if !isFinite(v[0]) || !isFinite(v[1]) {
				t.Fatalf("segment[%d] vertex[%d] is non-finite: %+v", idx, vi, v)
			}
		}
	}
	for vi, v := range fullOutline {
		if !isFinite(v[0]) || !isFinite(v[1]) {
			t.Fatalf("fullOutline vertex[%d] is non-finite: %+v", vi, v)
		}
	}
	if !hasSolid || !hasSilk {
		t.Fatalf("expected both solid (1.0) and silk-thread (%.2f) segments; hasSolid=%v hasSilk=%v",
			cfg.JumpAlphaScale, hasSolid, hasSilk)
	}

	// Verify geometric thinning: measure max half-width from centerline in writing
	// vs silk-thread segments (0.20x brush radius modulation).
	polyMaxDistToLine := func(poly [][2]float64, a, b Vec2) float64 {
		best := 0.0
		for _, v := range poly {
			d := math.Sqrt(distSqPointToSegment(Vec2{X: v[0], Y: v[1]}, a, b))
			if d > best {
				best = d
			}
		}
		return best
	}
	var solidWidth, silkWidth float64
	for _, seg := range segments {
		if math.Abs(seg.AlphaScale-1.0) < 1e-6 && solidWidth == 0 {
			solidWidth = polyMaxDistToLine(seg.Outline, pts[0].Vec2(), pts[12].Vec2())
		}
		if math.Abs(seg.AlphaScale-cfg.JumpAlphaScale) < 1e-6 && silkWidth == 0 {
			silkWidth = polyMaxDistToLine(seg.Outline, pts[12].Vec2(), pts[22].Vec2())
		}
	}
	if solidWidth <= 1.0 || silkWidth <= 0 || silkWidth >= solidWidth*0.45 {
		t.Fatalf("expected silk-thread half-width (%.3f) to be markedly thinner than solid writing half-width (%.3f)",
			silkWidth, solidWidth)
	}

	// Verify seam continuity: consecutive segments must share at least one boundary vertex
	// (zero hairline gaps).
	for i := 0; i < len(segments)-1; i++ {
		a := segments[i].Outline
		b := segments[i+1].Outline
		shared := 0
		for _, pa := range a {
			for _, pb := range b {
				if math.Hypot(pa[0]-pb[0], pa[1]-pb[1]) < 1e-6 {
					shared++
					break
				}
			}
		}
		if shared < 2 {
			t.Fatalf("seam between segment[%d] and segment[%d] shares only %d vertices, want >= 2 (left+right seam vertices)",
				i, i+1, shared)
		}
	}

	// Verify precomputed samples helper matches cleanly.
	preSamples := AnalyzeLigature(pts, cfg)
	preOutline, preSegs := GenerateLigatureSubStrokesWithSamples(pts, style, preSamples, true)
	if len(preOutline) != len(fullOutline) || len(preSegs) != len(segments) {
		t.Fatalf("GenerateLigatureSubStrokesWithSamples mismatch: outline %d vs %d, segs %d vs %d",
			len(preOutline), len(fullOutline), len(preSegs), len(segments))
	}

	// Verify BuildStroke populates both Outline and SubStrokes for ToolPen with LigatureEnabled.
	st := BuildStroke(pts, style, nil)
	if len(st.Outline) == 0 || len(st.SubStrokes) != len(segments) {
		t.Fatalf("BuildStroke with LigatureEnabled must populate Outline (%d) and SubStrokes (%d)",
			len(st.Outline), len(st.SubStrokes))
	}
	if st.Bounds.IsEmpty() {
		t.Fatal("BuildStroke must populate valid Bounds")
	}

	// HitTest must work across both writing and ligature sections.
	if !st.HitTest(pts[5].X, pts[5].Y, 4) {
		t.Fatal("HitTest must hit writing section of ligature stroke")
	}
	if !st.HitTest(pts[16].X, pts[16].Y, 4) {
		t.Fatal("HitTest must hit silk-thread section of ligature stroke")
	}
	if st.HitTest(999, 999, 10) {
		t.Fatal("HitTest must miss far outside stroke")
	}

	// Clone must deep-copy SubStrokes without aliasing.
	cp := st.Clone()
	if len(cp.SubStrokes) != len(st.SubStrokes) {
		t.Fatalf("Clone SubStrokes count = %d, want %d", len(cp.SubStrokes), len(st.SubStrokes))
	}
	origX := st.SubStrokes[0].Outline[0][0]
	cp.SubStrokes[0].Outline[0][0] = 99999
	if st.SubStrokes[0].Outline[0][0] != origX {
		t.Fatal("Clone did not deep-copy SubStrokes.Outline")
	}

	// Transform (ZoomBox 1/2.5 downscale + offset) must preserve all SubStrokes & AlphaScales!
	const scale = 1.0 / 2.5
	const ox, oy = 400.0, 300.0
	tx := st.Transform(scale, scale, ox, oy)
	if len(tx.SubStrokes) != len(st.SubStrokes) {
		t.Fatalf("Transform must preserve SubStrokes count: got %d, want %d", len(tx.SubStrokes), len(st.SubStrokes))
	}
	for i := range tx.SubStrokes {
		if math.Abs(tx.SubStrokes[i].AlphaScale-st.SubStrokes[i].AlphaScale) > 1e-9 {
			t.Fatalf("Transform changed SubStrokes[%d].AlphaScale: got %v, want %v",
				i, tx.SubStrokes[i].AlphaScale, st.SubStrokes[i].AlphaScale)
		}
		gotV := tx.SubStrokes[i].Outline[0]
		wantX := st.SubStrokes[i].Outline[0][0]*scale + ox
		wantY := st.SubStrokes[i].Outline[0][1]*scale + oy
		if math.Abs(gotV[0]-wantX) > 1e-6 || math.Abs(gotV[1]-wantY) > 1e-6 {
			t.Fatalf("Transform SubStrokes[%d][0] = %v, want (%v,%v)", i, gotV, wantX, wantY)
		}
	}
	// HitTest on transformed ZoomBox stroke.
	hitX := pts[5].X*scale + ox
	hitY := pts[5].Y*scale + oy
	if !tx.HitTest(hitX, hitY, 4) {
		t.Fatal("HitTest failed on ZoomBox-transformed ligature stroke")
	}

	// Snapped shapes and Highlighter must NOT emit ligature SubStrokes even if LigatureEnabled is set.
	hlStyle := DefaultHighlighterStyle()
	hlStyle.LigatureEnabled = true
	hlStroke := BuildStroke(pts, hlStyle, nil)
	if len(hlStroke.SubStrokes) != 0 {
		t.Fatalf("ToolHighlighter must not generate ligature SubStrokes, got %d", len(hlStroke.SubStrokes))
	}
	snapStroke := BuildStroke(pts, style, &SnappedShape{
		Kind:  ShapeLine,
		Start: Vec2{X: 0, Y: 0},
		End:   Vec2{X: 100, Y: 0},
	})
	if len(snapStroke.SubStrokes) != 0 {
		t.Fatalf("snapped shape must not generate ligature SubStrokes, got %d", len(snapStroke.SubStrokes))
	}
}

func TestLigatureEdgeCasesAndJitterResilience(t *testing.T) {
	cfg := DefaultLigatureConfig()
	cfg.Enabled = true
	style := DefaultPenStyle()
	style.LigatureEnabled = true

	// Empty input.
	if s := AnalyzeLigature(nil, cfg); len(s) != 0 {
		t.Fatalf("expected empty samples for nil input, got %d", len(s))
	}
	if o, segs := GenerateLigatureSubStrokes(nil, style, cfg, true); len(o) != 0 || len(segs) != 0 {
		t.Fatalf("expected nil outline/segments for nil input")
	}

	// Single point / micro-dot.
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	dotPts := []RawPoint{{X: 50, Y: 50, T: t0}}
	o, segs := GenerateLigatureSubStrokes(dotPts, style, cfg, true)
	if len(o) < 8 || len(segs) != 1 || len(segs[0].Outline) < 8 || segs[0].AlphaScale != 1.0 {
		t.Fatalf("unexpected single-point dot result: outline=%d segs=%+v", len(o), segs)
	}

	// Non-finite input coordinates & OS timestamp bursts (0.1ms and 500ms stalls) must never produce NaNs.
	jitterPts := []RawPoint{
		{X: 10, Y: 10, T: t0},
		{X: math.NaN(), Y: 20, T: t0.Add(100 * time.Microsecond)},
		{X: 12, Y: 15, T: t0.Add(200 * time.Microsecond)}, // 0.1ms burst -> clamped to 4ms
		{X: 14, Y: 25, T: t0.Add(500 * time.Millisecond)}, // 500ms stall -> clamped to 50ms
		{X: 16, Y: 35, T: t0.Add(516 * time.Millisecond)},
	}
	samples := AnalyzeLigature(jitterPts, cfg)
	if len(samples) != len(jitterPts) {
		t.Fatalf("layer 4 must never drop points: got %d, want %d", len(samples), len(jitterPts))
	}
	for i, s := range samples {
		if !isFinite(s.WidthScale) || !isFinite(s.AlphaScale) {
			t.Fatalf("non-finite ligature sample[%d]: %+v", i, s)
		}
	}
	jo, jsegs := GenerateLigatureSubStrokes(jitterPts, style, cfg, true)
	if len(jo) < 3 || len(jsegs) == 0 {
		t.Fatalf("expected valid geometry even with NaN/jitter points")
	}
	for _, seg := range jsegs {
		for _, v := range seg.Outline {
			if !isFinite(v[0]) || !isFinite(v[1]) {
				t.Fatalf("non-finite vertex in jitter output: %+v", v)
			}
		}
	}

	// Zero timestamps fallback.
	noTimePts := []RawPoint{{X: 0, Y: 0}, {X: 5, Y: 10}, {X: 10, Y: 20}, {X: 15, Y: 30}}
	ntSamples := AnalyzeLigature(noTimePts, cfg)
	if len(ntSamples) != len(noTimePts) {
		t.Fatalf("zero-timestamp input length mismatch: %d", len(ntSamples))
	}
}

func TestLigatureAmortizedLinearPerformance(t *testing.T) {
	cfg := DefaultLigatureConfig()
	cfg.Enabled = true
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	// Synthesize a 10,000-point continuous cursive stream with alternating strokes and jumps.
	const totalPts = 10000
	pts := make([]RawPoint, 0, totalPts)
	pts = append(pts, RawPoint{X: 100, Y: 100, T: t0})
	for len(pts) < totalPts {
		pts = appendLinearSegment(pts, 0, 1, 240, 16*time.Millisecond, 12)
		pts = appendLinearSegment(pts, -1, -1, 880, 10*time.Millisecond, 8)
		pts = appendLinearSegment(pts, 1, 0, 240, 16*time.Millisecond, 12)
		pts = appendLinearSegment(pts, -1, 1, 880, 10*time.Millisecond, 8)
	}
	pts = pts[:totalPts]

	start := time.Now()
	samples := AnalyzeLigature(pts, cfg)
	elapsed := time.Since(start)

	if len(samples) != totalPts {
		t.Fatalf("expected %d samples, got %d", totalPts, len(samples))
	}
	// 10k points at O(1) amortized should complete in well under 50ms even with -race.
	if elapsed > 250*time.Millisecond {
		t.Fatalf("AnalyzeLigature(%d pts) took %v; expected fast O(1) amortized performance", totalPts, elapsed)
	}
}

func BenchmarkLigatureAnalyzerPush(b *testing.B) {
	cfg := DefaultLigatureConfig()
	cfg.Enabled = true
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	pts := []RawPoint{{X: 100, Y: 100, T: t0}}
	for len(pts) < 1024 {
		pts = appendLinearSegment(pts, 0, 1, 240, 16*time.Millisecond, 12)
		pts = appendLinearSegment(pts, -1, -1, 880, 10*time.Millisecond, 8)
		pts = appendLinearSegment(pts, 1, 0, 240, 16*time.Millisecond, 12)
	}
	pts = pts[:1024]

	a := NewLigatureAnalyzer(cfg)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a.Reset()
		for _, pt := range pts {
			a.Push(pt)
		}
	}
}
