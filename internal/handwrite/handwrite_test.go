package handwrite

import (
	"math"
	"strings"
	"sync"
	"testing"

	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

func TestDefaultEngineLoadsEmbeddedFont(t *testing.T) {
	eng, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error: %v", err)
	}
	if eng == nil {
		t.Fatal("DefaultEngine() returned nil engine")
	}
	name := eng.FontName()
	if name == "" || name == "Unknown Handwriting Font" {
		t.Fatalf("expected real embedded font name, got %q", name)
	}
	t.Logf("Embedded font name: %q (%d bytes)", name, len(embeddedFontTTF))

	if !strings.Contains(eng.License(), "SIL OPEN FONT LICENSE Version 1.1") {
		t.Fatalf("expected SIL OFL 1.1 license text embedded, got len=%d", len(eng.License()))
	}

	// Verify singleton returns same instance.
	eng2, err := DefaultEngine()
	if err != nil {
		t.Fatalf("second DefaultEngine() error: %v", err)
	}
	if eng2 != eng {
		t.Fatal("DefaultEngine() did not return cached singleton")
	}
}

func TestScriptCoverageCJK_English_Esperanto(t *testing.T) {
	eng, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error: %v", err)
	}

	// Verify Esperanto diacritics explicitly exist in the embedded font.
	for _, r := range "ĈĜĤĴŜŬĉĝĥĵŝŭ" {
		if !eng.HasRune(r) {
			t.Errorf("embedded font missing Esperanto rune %q (U+%04X)", r, r)
		}
	}

	samples := []struct {
		label string
		text  string
	}{
		{label: "CJK", text: "演示白板手写字"},
		{label: "English", text: "Hello PPT!"},
		{label: "Esperanto", text: "Ĉiuj homoj, ŝajne ĝuste!"},
		{label: "EsperantoAllDiacritics", text: "ĈĜĤĴŜŬ ĉĝĥĵŝŭ"},
	}

	for _, tc := range samples {
		t.Run(tc.label, func(t *testing.T) {
			rt, err := eng.RenderText(tc.text, 100, 200, Options{Seed: 42})
			if err != nil {
				t.Fatalf("RenderText(%q) error: %v", tc.text, err)
			}
			if rt.FontName() != eng.FontName() {
				t.Fatalf("RenderedText.FontName() = %q, want %q", rt.FontName(), eng.FontName())
			}
			if len(rt.Glyphs) == 0 {
				t.Fatalf("RenderText(%q) produced 0 glyphs", tc.text)
			}

			// Verify every non-space rune in the sample was mapped to a real glyph
			// and produced at least one valid closed contour with finite coords.
			expectedVisible := 0
			for _, r := range tc.text {
				if r != ' ' && r != '\t' && r != '\n' {
					expectedVisible++
					if !eng.HasRune(r) {
						t.Errorf("font missing glyph for rune %q (U+%04X)", r, r)
					}
				}
			}
			if len(rt.Glyphs) != expectedVisible {
				t.Errorf("glyph count = %d, want %d", len(rt.Glyphs), expectedVisible)
			}

			contours := rt.AllContours()
			if len(contours) == 0 {
				t.Fatalf("AllContours() returned empty for %q", tc.text)
			}

			totalContoursFromGlyphs := 0
			for gi, g := range rt.Glyphs {
				if len(g.Contours) == 0 {
					t.Errorf("glyph %d (%q) has 0 contours", gi, g.Rune)
				}
				totalContoursFromGlyphs += len(g.Contours)
				for ci, c := range g.Contours {
					if len(c) < 3 {
						t.Errorf("glyph %d (%q) contour %d has only %d vertices (<3)", gi, g.Rune, ci, len(c))
					}
					for pi, pt := range c {
						if !isFinite(pt[0]) || !isFinite(pt[1]) {
							t.Errorf("glyph %d (%q) contour %d pt %d non-finite: %v", gi, g.Rune, ci, pi, pt)
						}
					}
				}
				for bi, b := range g.Bounds {
					if !isFinite(b) {
						t.Errorf("glyph %d (%q) bound[%d] non-finite: %v", gi, g.Rune, bi, b)
					}
				}
				if g.Bounds[0] >= g.Bounds[2] || g.Bounds[1] >= g.Bounds[3] {
					t.Errorf("glyph %d (%q) degenerate bounds: %v", gi, g.Rune, g.Bounds)
				}
			}
			if len(contours) != totalContoursFromGlyphs {
				t.Errorf("AllContours() len = %d, want %d", len(contours), totalContoursFromGlyphs)
			}
			if !isFinite(rt.BoundsMinX) || !isFinite(rt.BoundsMinY) || !isFinite(rt.BoundsMaxX) || !isFinite(rt.BoundsMaxY) {
				t.Errorf("overall bounds non-finite: [%v, %v, %v, %v]", rt.BoundsMinX, rt.BoundsMinY, rt.BoundsMaxX, rt.BoundsMaxY)
			}
			if rt.BoundsMinX >= rt.BoundsMaxX || rt.BoundsMinY >= rt.BoundsMaxY {
				t.Errorf("overall bounds degenerate: [%v, %v, %v, %v]", rt.BoundsMinX, rt.BoundsMinY, rt.BoundsMaxX, rt.BoundsMaxY)
			}
		})
	}
}

func TestJitterBoundsAndVariance(t *testing.T) {
	eng, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error: %v", err)
	}

	text := "演示白板手写字 Hello PPT! Ĉiuj homoj, ŝajne ĝuste!"
	rt, err := eng.RenderText(text, 50, 80, Options{Seed: 2026})
	if err != nil {
		t.Fatalf("RenderText error: %v", err)
	}
	if len(rt.Glyphs) < 20 {
		t.Fatalf("expected at least 20 glyphs, got %d", len(rt.Glyphs))
	}

	var sumBase, sumBaseSq float64
	var sumTilt, sumTiltSq float64
	n := float64(len(rt.Glyphs))

	for i, g := range rt.Glyphs {
		if g.BaselineOffset < -DefaultBaselineJitterPx || g.BaselineOffset > DefaultBaselineJitterPx {
			t.Errorf("glyph %d (%q) BaselineOffset=%v out of [-%v, +%v]", i, g.Rune, g.BaselineOffset, DefaultBaselineJitterPx, DefaultBaselineJitterPx)
		}
		if g.TiltDeg < -DefaultTiltJitterDeg || g.TiltDeg > DefaultTiltJitterDeg {
			t.Errorf("glyph %d (%q) TiltDeg=%v out of [-%v, +%v]", i, g.Rune, g.TiltDeg, DefaultTiltJitterDeg, DefaultTiltJitterDeg)
		}
		sumBase += g.BaselineOffset
		sumBaseSq += g.BaselineOffset * g.BaselineOffset
		sumTilt += g.TiltDeg
		sumTiltSq += g.TiltDeg * g.TiltDeg
	}

	meanBase := sumBase / n
	varBase := sumBaseSq/n - meanBase*meanBase
	meanTilt := sumTilt / n
	varTilt := sumTiltSq/n - meanTilt*meanTilt

	if varBase <= 0.05 {
		t.Errorf("expected non-zero baseline jitter variance, got %v", varBase)
	}
	if varTilt <= 0.1 {
		t.Errorf("expected non-zero tilt jitter variance, got %v", varTilt)
	}
	t.Logf("Jitter stats over %d glyphs: baseline var=%.4f, tilt var=%.4f", len(rt.Glyphs), varBase, varTilt)
}

func TestDeterminismAndSeedSensitivity(t *testing.T) {
	eng, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error: %v", err)
	}

	optsA := Options{FontSize: 36, Seed: 1337}
	r1, err := eng.RenderText("演示白板 Hello Ĉĝ!", 10, 20, optsA)
	if err != nil {
		t.Fatalf("first RenderText error: %v", err)
	}
	r2, err := eng.RenderText("演示白板 Hello Ĉĝ!", 10, 20, optsA)
	if err != nil {
		t.Fatalf("second RenderText error: %v", err)
	}

	if len(r1.Glyphs) != len(r2.Glyphs) {
		t.Fatalf("glyph count mismatch: %d vs %d", len(r1.Glyphs), len(r2.Glyphs))
	}
	for i := range r1.Glyphs {
		g1, g2 := r1.Glyphs[i], r2.Glyphs[i]
		if g1.BaselineOffset != g2.BaselineOffset || g1.TiltDeg != g2.TiltDeg || g1.Bounds != g2.Bounds {
			t.Fatalf("glyph %d metadata differed across identical calls", i)
		}
		if len(g1.Contours) != len(g2.Contours) {
			t.Fatalf("glyph %d contour count differed", i)
		}
		for ci := range g1.Contours {
			if len(g1.Contours[ci]) != len(g2.Contours[ci]) {
				t.Fatalf("glyph %d contour %d vertex count differed", i, ci)
			}
			for pi := range g1.Contours[ci] {
				if g1.Contours[ci][pi] != g2.Contours[ci][pi] {
					t.Fatalf("glyph %d contour %d pt %d differed: %v vs %v", i, ci, pi, g1.Contours[ci][pi], g2.Contours[ci][pi])
				}
			}
		}
	}

	// Different seed must produce different organic jitter.
	optsB := Options{FontSize: 36, Seed: 7331}
	r3, err := eng.RenderText("演示白板 Hello Ĉĝ!", 10, 20, optsB)
	if err != nil {
		t.Fatalf("third RenderText error: %v", err)
	}
	diffCount := 0
	for i := range r1.Glyphs {
		if r1.Glyphs[i].BaselineOffset != r3.Glyphs[i].BaselineOffset || r1.Glyphs[i].TiltDeg != r3.Glyphs[i].TiltDeg {
			diffCount++
		}
	}
	if diffCount == 0 {
		t.Fatal("different seeds produced identical jitter")
	}
}

func TestMultiLineAndChaining(t *testing.T) {
	eng, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error: %v", err)
	}

	opts := Options{FontSize: 32, LineHeightRatio: 1.4, Seed: 99}
	rt, err := eng.RenderText("第一行\n第二行\r\nThird", 100, 50, opts)
	if err != nil {
		t.Fatalf("RenderText multiline error: %v", err)
	}
	// Expected glyphs: 3 + 3 + 5 = 11.
	if len(rt.Glyphs) != 11 {
		t.Fatalf("expected 11 glyphs across 3 lines, got %d", len(rt.Glyphs))
	}

	lineHeight := 32.0 * 1.4
	wantNextY := 50.0 + 3.0*lineHeight
	if math.Abs(rt.NextLineY-wantNextY) > 1e-6 {
		t.Errorf("NextLineY = %v, want %v", rt.NextLineY, wantNextY)
	}

	// Check average Y of line 1 < line 2 < line 3 by roughly lineHeight.
	line0Y := 0.5 * (rt.Glyphs[0].Bounds[1] + rt.Glyphs[0].Bounds[3])
	line1Y := 0.5 * (rt.Glyphs[3].Bounds[1] + rt.Glyphs[3].Bounds[3])
	line2Y := 0.5 * (rt.Glyphs[6].Bounds[1] + rt.Glyphs[6].Bounds[3])
	if !(line0Y < line1Y && line1Y < line2Y) {
		t.Errorf("lines did not advance downward: line0Y=%v, line1Y=%v, line2Y=%v", line0Y, line1Y, line2Y)
	}
	dy01 := line1Y - line0Y
	if math.Abs(dy01-lineHeight) > 8.0 {
		t.Errorf("line0->line1 Y delta = %v, expected near %v", dy01, lineHeight)
	}

	// Chain a new RenderText at rt.NextLineY and verify it sits cleanly below line 2.
	chained, err := eng.RenderText("第四行", 100, rt.NextLineY, opts)
	if err != nil {
		t.Fatalf("chained RenderText error: %v", err)
	}
	line3Y := 0.5 * (chained.Glyphs[0].Bounds[1] + chained.Glyphs[0].Bounds[3])
	if line3Y <= line2Y {
		t.Errorf("chained line Y=%v should be strictly below previous line Y=%v", line3Y, line2Y)
	}
}

func TestEmptyWhitespaceAndTabsSafety(t *testing.T) {
	eng, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error: %v", err)
	}

	for _, input := range []string{"", "   ", "\t\t", "\n\n", " \t \r\n "} {
		rt, err := eng.RenderText(input, 40, 60, Options{})
		if err != nil {
			t.Fatalf("RenderText(%q) unexpected error: %v", input, err)
		}
		if len(rt.Glyphs) != 0 {
			t.Errorf("RenderText(%q) expected 0 glyphs, got %d", input, len(rt.Glyphs))
		}
		if len(rt.AllContours()) != 0 {
			t.Errorf("RenderText(%q) expected 0 contours, got %d", input, len(rt.AllContours()))
		}
		if !isFinite(rt.BoundsMinX) || !isFinite(rt.BoundsMinY) || !isFinite(rt.BoundsMaxX) || !isFinite(rt.BoundsMaxY) || !isFinite(rt.NextLineY) {
			t.Errorf("RenderText(%q) produced non-finite bounds/NextLineY", input)
		}
	}

	// Tab should shift following character further right than a single space.
	withSpace, err := eng.RenderText("A B", 0, 0, Options{BaselineJitterPx: -1, TiltJitterDeg: -1, SpacingJitterPx: -1})
	if err != nil {
		t.Fatalf("RenderText space error: %v", err)
	}
	withTab, err := eng.RenderText("A\tB", 0, 0, Options{BaselineJitterPx: -1, TiltJitterDeg: -1, SpacingJitterPx: -1})
	if err != nil {
		t.Fatalf("RenderText tab error: %v", err)
	}
	if len(withSpace.Glyphs) != 2 || len(withTab.Glyphs) != 2 {
		t.Fatalf("expected 2 glyphs each, got %d and %d", len(withSpace.Glyphs), len(withTab.Glyphs))
	}
	if withTab.Glyphs[1].Bounds[0] <= withSpace.Glyphs[1].Bounds[0] {
		t.Errorf("expected tab to advance further right: tabX=%v <= spaceX=%v", withTab.Glyphs[1].Bounds[0], withSpace.Glyphs[1].Bounds[0])
	}
	if withSpace.Glyphs[0].BaselineOffset != 0 || withSpace.Glyphs[0].TiltDeg != 0 {
		t.Errorf("negative jitter options should clamp jitter to 0, got base=%v tilt=%v", withSpace.Glyphs[0].BaselineOffset, withSpace.Glyphs[0].TiltDeg)
	}
}

func TestConcurrentRenderText(t *testing.T) {
	eng, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error: %v", err)
	}

	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 10; i++ {
				rt, err := eng.RenderText("并发测试 Hello Ĉĝ!", float64(id*10), float64(i*20), Options{Seed: uint64(id*100 + i)})
				if err != nil {
					t.Errorf("goroutine %d iter %d error: %v", id, i, err)
					return
				}
				if len(rt.AllContours()) == 0 {
					t.Errorf("goroutine %d iter %d empty contours", id, i)
					return
				}
			}
		}(g)
	}
	wg.Wait()
}

func TestFlattenSegmentsQuadAndCube(t *testing.T) {
	pt := func(x, y float64) fixed.Point26_6 {
		return fixed.Point26_6{
			X: fixed.Int26_6(math.Round(x * 64)),
			Y: fixed.Int26_6(math.Round(y * 64)),
		}
	}

	segs := sfnt.Segments{
		{Op: sfnt.SegmentOpMoveTo, Args: [3]fixed.Point26_6{pt(0, 0)}},
		{Op: sfnt.SegmentOpQuadTo, Args: [3]fixed.Point26_6{pt(20, -25), pt(40, 0)}},
		{Op: sfnt.SegmentOpCubeTo, Args: [3]fixed.Point26_6{pt(50, 15), pt(30, 40), pt(0, 30)}},
		{Op: sfnt.SegmentOpLineTo, Args: [3]fixed.Point26_6{pt(0, 0)}},
	}

	contours := flattenSegments(segs, 0.25)
	if len(contours) != 1 {
		t.Fatalf("expected 1 closed contour, got %d", len(contours))
	}
	if len(contours[0]) < 8 {
		t.Errorf("expected subdivided smooth contour with >=8 vertices, got %d", len(contours[0]))
	}
	// Ensure trailing duplicate start vertex was trimmed.
	first := contours[0][0]
	last := contours[0][len(contours[0])-1]
	if distSq2(first, last) <= dedupEpsilonSq {
		t.Errorf("trailing duplicate vertex was not trimmed: first=%v last=%v", first, last)
	}
}
