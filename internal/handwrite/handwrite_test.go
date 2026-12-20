package handwrite

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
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

func TestRepeatedCharactersHaveUniqueOrganicShapes(t *testing.T) {
	eng, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error: %v", err)
	}

	rt, err := eng.RenderText("好好哈哈测试测试", 40, 80, Options{FontSize: 44, Seed: 2026})
	if err != nil {
		t.Fatalf("RenderText error: %v", err)
	}
	if len(rt.Glyphs) != 8 {
		t.Fatalf("expected 8 glyphs, got %d", len(rt.Glyphs))
	}

	// Compare normalized contour shapes (centered at each glyph's bbox center)
	// of identical adjacent characters: '好' vs '好', '哈' vs '哈', '测' vs '测'.
	pairs := [][2]int{{0, 1}, {2, 3}, {4, 6}, {5, 7}}
	for _, p := range pairs {
		gA, gB := rt.Glyphs[p[0]], rt.Glyphs[p[1]]
		if gA.Rune != gB.Rune {
			t.Fatalf("expected identical runes at %d and %d", p[0], p[1])
		}
		if len(gA.Contours) != len(gB.Contours) {
			t.Fatalf("contour count mismatch for %q: %d vs %d", gA.Rune, len(gA.Contours), len(gB.Contours))
		}
		cxA := 0.5 * (gA.Bounds[0] + gA.Bounds[2])
		cyA := 0.5 * (gA.Bounds[1] + gA.Bounds[3])
		cxB := 0.5 * (gB.Bounds[0] + gB.Bounds[2])
		cyB := 0.5 * (gB.Bounds[1] + gB.Bounds[3])

		maxDelta := 0.0
		for ci := range gA.Contours {
			if len(gA.Contours[ci]) != len(gB.Contours[ci]) {
				continue
			}
			for pi := range gA.Contours[ci] {
				ax := gA.Contours[ci][pi][0] - cxA
				ay := gA.Contours[ci][pi][1] - cyA
				bx := gB.Contours[ci][pi][0] - cxB
				by := gB.Contours[ci][pi][1] - cyB
				d := math.Hypot(ax-bx, ay-by)
				if d > maxDelta {
					maxDelta = d
				}
			}
		}
		if maxDelta < 0.8 {
			t.Errorf("repeated character %q (%d vs %d) looks too stamp-identical: max centered vertex delta=%.3fpx",
				gA.Rune, p[0], p[1], maxDelta)
		}
		t.Logf("Repeated %q (%d vs %d): max centered vertex delta=%.2fpx, base=%.2f vs %.2f, tilt=%.2f° vs %.2f°",
			gA.Rune, p[0], p[1], maxDelta, gA.BaselineOffset, gB.BaselineOffset, gA.TiltDeg, gB.TiltDeg)
	}
}

func TestRasterizeNonZeroAndOptionalPreviewPNG(t *testing.T) {
	eng, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error: %v", err)
	}

	const W, H = 1360, 880
	dst := image.NewRGBA(image.Rect(0, 0, W, H))
	draw.Draw(dst, dst.Bounds(), &image.Uniform{color.RGBA{252, 252, 249, 255}}, image.Point{}, draw.Src)
	for y := 40; y < H; y += 40 {
		for x := 40; x < W; x += 40 {
			dst.SetRGBA(x, y, color.RGBA{228, 232, 238, 255})
		}
	}

	rasterize := func(contours [][][2]float64, col color.RGBA) int {
		ras := vector.NewRasterizer(W, H)
		ras.DrawOp = draw.Over
		for _, c := range contours {
			if len(c) < 3 {
				continue
			}
			ras.MoveTo(float32(c[0][0]), float32(c[0][1]))
			for _, pt := range c[1:] {
				ras.LineTo(float32(pt[0]), float32(pt[1]))
			}
			ras.ClosePath()
		}
		ras.Draw(dst, dst.Bounds(), &image.Uniform{col}, image.Point{})
		return len(contours)
	}

	// Block 1: Main PPT teaching whiteboard text (44px, dark marker ink)
	sample1 := "演示白板：好好学习，天天向上！\n重点：手写体速打测试 123\nHello PPT! Ĉiuj homoj, ŝajne ĝuste!"
	opts1 := DefaultOptions()
	opts1.FontSize = 44
	opts1.Seed = 202604
	rt1, err := eng.RenderText(sample1, 56, 48, opts1)
	if err != nil {
		t.Fatalf("RenderText block 1 error: %v", err)
	}
	rasterize(rt1.AllContours(), color.RGBA{24, 30, 44, 255})

	// Block 2: Repeated characters closeup (54px, red whiteboard marker ink)
	sample2 := "重复字对比：好好好 哈哈哈哈 测试测试 天天天"
	opts2 := DefaultOptions()
	opts2.FontSize = 54
	opts2.Seed = 9001
	rt2, err := eng.RenderText(sample2, 56, 290, opts2)
	if err != nil {
		t.Fatalf("RenderText block 2 error: %v", err)
	}
	rasterize(rt2.AllContours(), color.RGBA{196, 36, 44, 255})

	// Block 3: Default 32px whiteboard notes + full Esperanto diacritics (blue ink)
	sample3 := "关键结论：自然手写抖动 + 行基线起伏 + 字形微形变 (32px 默认字号)\nEsperanto: ĈĜĤĴŜŬ ĉĝĥĵŝŭ — La suno brilas hodiaŭ!\n公式标注：y = ax + b，注意边界条件 (n >= 100)"
	opts3 := DefaultOptions()
	opts3.FontSize = 32
	opts3.Seed = 4242
	rt3, err := eng.RenderText(sample3, 56, 408, opts3)
	if err != nil {
		t.Fatalf("RenderText block 3 error: %v", err)
	}
	rasterize(rt3.AllContours(), color.RGBA{26, 78, 168, 255})

	// Block 4: Zero-jitter reference vs Organic synthesis (36px)
	sample4a := "关闭抖动参照：好好学习，天天向上！Hello 123"
	rt4a, err := eng.RenderText(sample4a, 56, 608, Options{
		FontSize:         36,
		BaselineJitterPx: -1,
		TiltJitterDeg:    -1,
		SpacingJitterPx:  -1,
		Seed:             777,
	})
	if err != nil {
		t.Fatalf("RenderText block 4a error: %v", err)
	}
	rasterize(rt4a.AllContours(), color.RGBA{130, 136, 148, 255})

	sample4b := "开启拟真手写：好好学习，天天向上！Hello 123"
	opts4b := DefaultOptions()
	opts4b.FontSize = 36
	opts4b.Seed = 777
	rt4b, err := eng.RenderText(sample4b, 56, 678, opts4b)
	if err != nil {
		t.Fatalf("RenderText block 4b error: %v", err)
	}
	rasterize(rt4b.AllContours(), color.RGBA{22, 118, 72, 255})

	// Block 5: Large 64px presentation title
	sample5 := "核心重点：白板手写速打 V2！"
	opts5 := DefaultOptions()
	opts5.FontSize = 64
	opts5.Seed = 1337
	rt5, err := eng.RenderText(sample5, 56, 756, opts5)
	if err != nil {
		t.Fatalf("RenderText block 5 error: %v", err)
	}
	rasterize(rt5.AllContours(), color.RGBA{24, 30, 44, 255})

	// Sanity check that real non-background ink pixels were rasterized.
	inkPixels := 0
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			off := dst.PixOffset(x, y)
			if dst.Pix[off] < 200 || dst.Pix[off+1] < 200 || dst.Pix[off+2] < 200 {
				inkPixels++
			}
		}
	}
	if inkPixels < 15000 {
		t.Fatalf("expected rich rasterized ink coverage, got only %d ink pixels", inkPixels)
	}

	if outPath := strings.TrimSpace(os.Getenv("HANDWRITE_PREVIEW_PNG")); outPath != "" {
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			t.Fatalf("MkdirAll(%q) error: %v", outPath, err)
		}
		f, err := os.Create(outPath)
		if err != nil {
			t.Fatalf("Create(%q) error: %v", outPath, err)
		}
		defer f.Close()
		if err := png.Encode(f, dst); err != nil {
			t.Fatalf("png.Encode error: %v", err)
		}
		t.Logf("Wrote visual verification preview PNG (%d ink px) to %s", inkPixels, outPath)
	}
}

func TestNormalizeStyleAndDualStyleEngines(t *testing.T) {
	cases := []struct {
		raw  string
		want TextStyle
	}{
		{"", StyleHandwriting},
		{"handwriting", StyleHandwriting},
		{"  HANDWRITING ", StyleHandwriting},
		{"print", StylePrint},
		{"  Print  ", StylePrint},
		{"PRINT", StylePrint},
		{"unknown", StyleHandwriting},
	}
	for _, tc := range cases {
		if got := NormalizeStyle(tc.raw); got != tc.want {
			t.Errorf("NormalizeStyle(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}

	hwEng, err := EngineForStyle(StyleHandwriting)
	if err != nil {
		t.Fatalf("EngineForStyle(StyleHandwriting) error: %v", err)
	}
	defEng, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error: %v", err)
	}
	if hwEng != defEng {
		t.Fatal("EngineForStyle(StyleHandwriting) did not return DefaultEngine singleton")
	}

	prEng, err := EngineForStyle(StylePrint)
	if err != nil {
		t.Fatalf("EngineForStyle(StylePrint) error: %v", err)
	}
	if prEng == nil || prEng == hwEng {
		t.Fatal("EngineForStyle(StylePrint) did not return distinct Print engine")
	}
	prEng2, err := EngineForStyle(StylePrint)
	if err != nil || prEng2 != prEng {
		t.Fatalf("EngineForStyle(StylePrint) did not return cached singleton: err=%v", err)
	}

	hwName := FontNameForStyle(StyleHandwriting)
	prName := FontNameForStyle(StylePrint)
	if hwName == "" || prName == "" || hwName == prName {
		t.Fatalf("expected distinct non-empty font names, got handwriting=%q print=%q", hwName, prName)
	}
	t.Logf("Dual-style fonts: handwriting=%q (%d bytes), print=%q (%d bytes)",
		hwName, len(embeddedFontTTF), prName, len(embeddedPrintFontOTF))

	if !strings.Contains(hwEng.License(), "SIL OPEN FONT LICENSE Version 1.1") {
		t.Fatalf("handwriting engine missing SIL OFL 1.1 license")
	}
	if !strings.Contains(prEng.License(), "SIL OPEN FONT LICENSE Version 1.1") {
		t.Fatalf("print engine missing SIL OFL 1.1 license")
	}
	if hwEng.License() == prEng.License() {
		t.Fatalf("expected distinct font license notices for handwriting vs print fonts")
	}

	// DefaultEngine().RenderText with Options{Style: StylePrint} must dispatch automatically.
	rtPrintViaDefault, err := defEng.RenderText("打印体测试 Hello 123", 20, 30, Options{Style: StylePrint, FontSize: 36})
	if err != nil {
		t.Fatalf("DefaultEngine().RenderText(StylePrint) error: %v", err)
	}
	if rtPrintViaDefault.Style != StylePrint {
		t.Errorf("RenderedText.Style = %q, want %q", rtPrintViaDefault.Style, StylePrint)
	}
	if rtPrintViaDefault.FontName() != prName {
		t.Errorf("RenderedText.FontName() = %q, want %q", rtPrintViaDefault.FontName(), prName)
	}

	// DefaultEngine().RenderText with zero Options{} remains StyleHandwriting.
	rtHW, err := defEng.RenderText("手写体测试", 20, 30, Options{})
	if err != nil {
		t.Fatalf("DefaultEngine().RenderText(default) error: %v", err)
	}
	if rtHW.Style != StyleHandwriting {
		t.Errorf("RenderedText.Style = %q, want %q", rtHW.Style, StyleHandwriting)
	}
	if rtHW.FontName() != hwName {
		t.Errorf("RenderedText.FontName() = %q, want %q", rtHW.FontName(), hwName)
	}

	// EngineForStyle(StylePrint).RenderText with empty Options{} stays StylePrint.
	rtPrintDirect, err := prEng.RenderText("打印体直接调用", 20, 30, Options{})
	if err != nil {
		t.Fatalf("printEngine.RenderText(empty opts) error: %v", err)
	}
	if rtPrintDirect.Style != StylePrint || rtPrintDirect.FontName() != prName {
		t.Errorf("printEngine empty opts got style=%q font=%q, want %q/%q",
			rtPrintDirect.Style, rtPrintDirect.FontName(), StylePrint, prName)
	}
}

func TestPrintStyleZeroJitterAndIdenticalRepeatedGlyphs(t *testing.T) {
	eng, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error: %v", err)
	}

	// Even when copied from DefaultOptions() (which has non-zero jitter values),
	// StylePrint must enforce strictly zero jitter, tilt, scale, and tremor.
	opts := DefaultOptions()
	opts.Style = StylePrint
	opts.FontSize = 44
	opts.Seed = 2026

	rt, err := eng.RenderText("好好哈哈测试测试 AA88", 40, 80, opts)
	if err != nil {
		t.Fatalf("RenderText(StylePrint) error: %v", err)
	}
	if rt.Style != StylePrint {
		t.Fatalf("rt.Style = %q, want %q", rt.Style, StylePrint)
	}
	if len(rt.Glyphs) != 12 {
		t.Fatalf("expected 12 visible glyphs, got %d", len(rt.Glyphs))
	}

	for i, g := range rt.Glyphs {
		if g.BaselineOffset != 0 {
			t.Errorf("glyph %d (%q) BaselineOffset = %v, want 0", i, g.Rune, g.BaselineOffset)
		}
		if g.TiltDeg != 0 {
			t.Errorf("glyph %d (%q) TiltDeg = %v, want 0", i, g.Rune, g.TiltDeg)
		}
	}

	// Repeated identical characters in StylePrint must have identical centered
	// contours and identical vertical bounds (pure horizontal advance only).
	pairs := [][2]int{{0, 1}, {2, 3}, {4, 6}, {5, 7}, {8, 9}, {10, 11}}
	for _, p := range pairs {
		gA, gB := rt.Glyphs[p[0]], rt.Glyphs[p[1]]
		if gA.Rune != gB.Rune {
			t.Fatalf("expected identical runes at %d and %d", p[0], p[1])
		}
		if math.Abs(gA.Bounds[1]-gB.Bounds[1]) > 1e-6 || math.Abs(gA.Bounds[3]-gB.Bounds[3]) > 1e-6 {
			t.Errorf("repeated print glyph %q vertical bounds differed: %v vs %v", gA.Rune, gA.Bounds, gB.Bounds)
		}
		if len(gA.Contours) != len(gB.Contours) {
			t.Fatalf("repeated print glyph %q contour count mismatch: %d vs %d", gA.Rune, len(gA.Contours), len(gB.Contours))
		}
		cxA := 0.5 * (gA.Bounds[0] + gA.Bounds[2])
		cyA := 0.5 * (gA.Bounds[1] + gA.Bounds[3])
		cxB := 0.5 * (gB.Bounds[0] + gB.Bounds[2])
		cyB := 0.5 * (gB.Bounds[1] + gB.Bounds[3])

		maxDelta := 0.0
		for ci := range gA.Contours {
			if len(gA.Contours[ci]) != len(gB.Contours[ci]) {
				t.Fatalf("repeated print glyph %q contour %d vertex count mismatch: %d vs %d",
					gA.Rune, ci, len(gA.Contours[ci]), len(gB.Contours[ci]))
			}
			for pi := range gA.Contours[ci] {
				ax := gA.Contours[ci][pi][0] - cxA
				ay := gA.Contours[ci][pi][1] - cyA
				bx := gB.Contours[ci][pi][0] - cxB
				by := gB.Contours[ci][pi][1] - cyB
				d := math.Hypot(ax-bx, ay-by)
				if d > maxDelta {
					maxDelta = d
				}
			}
		}
		if maxDelta > 1e-6 {
			t.Errorf("repeated print glyph %q (%d vs %d) centered contours not identical: maxDelta=%v",
				gA.Rune, p[0], p[1], maxDelta)
		}
	}

	// Different seeds in StylePrint must still yield bit-identical contours.
	opts2 := opts
	opts2.Seed = 999999
	rt2, err := eng.RenderText("好好哈哈测试测试 AA88", 40, 80, opts2)
	if err != nil {
		t.Fatalf("second RenderText(StylePrint) error: %v", err)
	}
	if len(rt2.Glyphs) != len(rt.Glyphs) {
		t.Fatalf("glyph count mismatch across seeds: %d vs %d", len(rt2.Glyphs), len(rt.Glyphs))
	}
	for i := range rt.Glyphs {
		if rt.Glyphs[i].Bounds != rt2.Glyphs[i].Bounds {
			t.Fatalf("StylePrint bounds changed with seed at glyph %d: %v vs %v", i, rt.Glyphs[i].Bounds, rt2.Glyphs[i].Bounds)
		}
	}

	// Balanced 1.32x default print line height (even when derived from DefaultOptions()).
	ml, err := eng.RenderText("第一行\n第二行", 10, 20, opts)
	if err != nil {
		t.Fatalf("multiline StylePrint error: %v", err)
	}
	wantNextY := 20.0 + 2.0*44.0*DefaultPrintLineHeightRatio
	if math.Abs(ml.NextLineY-wantNextY) > 1e-6 {
		t.Errorf("StylePrint default NextLineY = %v, want %v", ml.NextLineY, wantNextY)
	}

	// Explicit custom LineHeightRatio is respected in StylePrint.
	customOpts := PrintOptions()
	customOpts.FontSize = 40
	customOpts.LineHeightRatio = 1.5
	mlCustom, err := eng.RenderText("Line 1\nLine 2", 10, 20, customOpts)
	if err != nil {
		t.Fatalf("multiline StylePrint custom line height error: %v", err)
	}
	wantCustomNextY := 20.0 + 2.0*40.0*1.5
	if math.Abs(mlCustom.NextLineY-wantCustomNextY) > 1e-6 {
		t.Errorf("StylePrint custom NextLineY = %v, want %v", mlCustom.NextLineY, wantCustomNextY)
	}
}

func TestPrintStyleScriptCoverageCJK_English_Digits_Esperanto(t *testing.T) {
	prEng, err := EngineForStyle(StylePrint)
	if err != nil {
		t.Fatalf("EngineForStyle(StylePrint) error: %v", err)
	}

	for _, r := range "ĈĜĤĴŜŬĉĝĥĵŝŭ" {
		if !prEng.HasRune(r) {
			t.Errorf("print engine missing Esperanto rune %q (U+%04X)", r, r)
		}
	}

	samples := []struct {
		label string
		text  string
	}{
		{label: "CJK", text: "演示白板打印体测试，。！？：；"},
		{label: "EnglishAndDigits", text: "Hello PPT 123! (y = ax + b, n >= 100)"},
		{label: "EsperantoSentence", text: "Ĉiuj homoj, ŝajne ĝuste! La suno brilas hodiaŭ!"},
		{label: "EsperantoAll12", text: "ĈĜĤĴŜŬ ĉĝĥĵŝŭ"},
	}

	for _, tc := range samples {
		t.Run(tc.label, func(t *testing.T) {
			rt, err := prEng.RenderText(tc.text, 50, 60, Options{Style: StylePrint, FontSize: 36})
			if err != nil {
				t.Fatalf("RenderText(%q) error: %v", tc.text, err)
			}
			if rt.Style != StylePrint || rt.FontName() != prEng.FontName() {
				t.Fatalf("unexpected style/font: %q / %q", rt.Style, rt.FontName())
			}

			expectedVisible := 0
			for _, r := range tc.text {
				if r != ' ' && r != '\t' && r != '\n' {
					expectedVisible++
					if !prEng.HasRune(r) {
						t.Errorf("print engine missing rune %q (U+%04X)", r, r)
					}
				}
			}
			if len(rt.Glyphs) != expectedVisible {
				t.Errorf("glyph count = %d, want %d", len(rt.Glyphs), expectedVisible)
			}

			for gi, g := range rt.Glyphs {
				if g.BaselineOffset != 0 || g.TiltDeg != 0 {
					t.Errorf("glyph %d (%q) non-zero print jitter: base=%v tilt=%v", gi, g.Rune, g.BaselineOffset, g.TiltDeg)
				}
				if len(g.Contours) == 0 {
					t.Errorf("glyph %d (%q) has 0 contours", gi, g.Rune)
				}
				if _, isEo := esperantoDiacritics[g.Rune]; isEo && len(g.Contours) < 2 {
					t.Errorf("Esperanto diacritic %q expected >=2 contours (base + accent), got %d", g.Rune, len(g.Contours))
				}
				for ci, c := range g.Contours {
					if len(c) < 3 {
						t.Errorf("glyph %d (%q) contour %d has <3 vertices (%d)", gi, g.Rune, ci, len(c))
					}
					for pi, pt := range c {
						if !isFinite(pt[0]) || !isFinite(pt[1]) {
							t.Errorf("glyph %d (%q) contour %d pt %d non-finite: %v", gi, g.Rune, ci, pi, pt)
						}
					}
				}
				if g.Bounds[0] >= g.Bounds[2] || g.Bounds[1] >= g.Bounds[3] {
					t.Errorf("glyph %d (%q) degenerate bounds: %v", gi, g.Rune, g.Bounds)
				}
			}
		})
	}
}

func TestConcurrentDualStyleRenderText(t *testing.T) {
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
				style := StyleHandwriting
				if (id+i)%2 == 1 {
					style = StylePrint
				}
				rt, err := eng.RenderText("双风格并发测试 Hello 123 Ĉĝŝŭ!", float64(id*10), float64(i*20), Options{
					Style:    style,
					FontSize: 32,
					Seed:     uint64(id*100 + i),
				})
				if err != nil {
					t.Errorf("goroutine %d iter %d style=%q error: %v", id, i, style, err)
					return
				}
				if rt.Style != style {
					t.Errorf("goroutine %d iter %d rt.Style=%q want %q", id, i, rt.Style, style)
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

func TestPrintVsHandwriteComparisonPreviewPNG(t *testing.T) {
	eng, err := DefaultEngine()
	if err != nil {
		t.Fatalf("DefaultEngine() error: %v", err)
	}

	const W, H = 1480, 980
	dst := image.NewRGBA(image.Rect(0, 0, W, H))
	draw.Draw(dst, dst.Bounds(), &image.Uniform{color.RGBA{250, 250, 248, 255}}, image.Point{}, draw.Src)

	// Subtle whiteboard dot grid + horizontal divider between Handwriting and Print blocks.
	for y := 40; y < H; y += 40 {
		for x := 40; x < W; x += 40 {
			dst.SetRGBA(x, y, color.RGBA{226, 230, 236, 255})
		}
	}
	for x := 48; x < W-48; x++ {
		dst.SetRGBA(x, 488, color.RGBA{210, 215, 224, 255})
		dst.SetRGBA(x, 489, color.RGBA{210, 215, 224, 255})
	}

	rasterize := func(contours [][][2]float64, col color.RGBA) {
		ras := vector.NewRasterizer(W, H)
		ras.DrawOp = draw.Over
		for _, c := range contours {
			if len(c) < 3 {
				continue
			}
			ras.MoveTo(float32(c[0][0]), float32(c[0][1]))
			for _, pt := range c[1:] {
				ras.LineTo(float32(pt[0]), float32(pt[1]))
			}
			ras.ClosePath()
		}
		ras.Draw(dst, dst.Bounds(), &image.Uniform{col}, image.Point{})
	}

	inkDark := color.RGBA{24, 30, 44, 255}
	inkBlue := color.RGBA{26, 78, 168, 255}
	inkRed := color.RGBA{186, 36, 44, 255}
	inkGreen := color.RGBA{20, 114, 72, 255}

	// --- TOP HALF: StyleHandwriting (Long Cang) ---
	hwTitle, err := eng.RenderText("手写字体 StyleHandwriting (Long Cang)", 52, 28, Options{Style: StyleHandwriting, FontSize: 44, Seed: 101})
	if err != nil {
		t.Fatalf("hwTitle error: %v", err)
	}
	rasterize(hwTitle.AllContours(), inkRed)

	hwBody, err := eng.RenderText(
		"演示白板：好好学习，天天向上！重复字：好好哈哈 测试测试\n"+
			"Hello PPT 123! 公式：y = ax + b (n >= 100)\n"+
			"Esperanto: ĈĜĤĴŜŬ ĉĝĥĵŝŭ — Ĉiuj homoj, ŝajne ĝuste! Hodiaŭ!",
		52, 108, Options{Style: StyleHandwriting, FontSize: 36, Seed: 2026},
	)
	if err != nil {
		t.Fatalf("hwBody error: %v", err)
	}
	rasterize(hwBody.AllContours(), inkDark)

	hwSmall, err := eng.RenderText("24px 注释：演示白板手写体清晰度测试 ABCDEFG abcdefg 0123456789 ĈĜĤĴŜŬ ĉĝĥĵŝŭ", 52, 308, Options{Style: StyleHandwriting, FontSize: 24, Seed: 303})
	if err != nil {
		t.Fatalf("hwSmall error: %v", err)
	}
	rasterize(hwSmall.AllContours(), inkBlue)

	hwBig, err := eng.RenderText("大标题 58px：重点突破！PPT 演示", 52, 376, Options{Style: StyleHandwriting, FontSize: 58, Seed: 404})
	if err != nil {
		t.Fatalf("hwBig error: %v", err)
	}
	rasterize(hwBig.AllContours(), inkGreen)

	// --- BOTTOM HALF: StylePrint (Noto Sans SC) ---
	prTitle, err := eng.RenderText("打印字体 StylePrint (Noto Sans SC)", 52, 514, Options{Style: StylePrint, FontSize: 44, Seed: 101})
	if err != nil {
		t.Fatalf("prTitle error: %v", err)
	}
	rasterize(prTitle.AllContours(), inkRed)

	prBody, err := eng.RenderText(
		"演示白板：好好学习，天天向上！重复字：好好哈哈 测试测试\n"+
			"Hello PPT 123! 公式：y = ax + b (n >= 100)\n"+
			"Esperanto: ĈĜĤĴŜŬ ĉĝĥĵŝŭ — Ĉiuj homoj, ŝajne ĝuste! Hodiaŭ!",
		52, 594, Options{Style: StylePrint, FontSize: 36, Seed: 2026},
	)
	if err != nil {
		t.Fatalf("prBody error: %v", err)
	}
	rasterize(prBody.AllContours(), inkDark)

	prSmall, err := eng.RenderText("24px 注释：演示白板打印体清晰度测试 ABCDEFG abcdefg 0123456789 ĈĜĤĴŜŬ ĉĝĥĵŝŭ", 52, 790, Options{Style: StylePrint, FontSize: 24, Seed: 303})
	if err != nil {
		t.Fatalf("prSmall error: %v", err)
	}
	rasterize(prSmall.AllContours(), inkBlue)

	prBig, err := eng.RenderText("大标题 58px：重点突破！PPT 演示", 52, 856, Options{Style: StylePrint, FontSize: 58, Seed: 404})
	if err != nil {
		t.Fatalf("prBig error: %v", err)
	}
	rasterize(prBig.AllContours(), inkGreen)

	// Verify both top half (handwriting) and bottom half (print) have rich ink coverage.
	topInk, bottomInk := 0, 0
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			off := dst.PixOffset(x, y)
			if dst.Pix[off] < 180 || dst.Pix[off+1] < 180 || dst.Pix[off+2] < 180 {
				if y < 488 {
					topInk++
				} else if y > 490 {
					bottomInk++
				}
			}
		}
	}
	if topInk < 15000 || bottomInk < 15000 {
		t.Fatalf("insufficient rasterized ink coverage: top(handwriting)=%d bottom(print)=%d", topInk, bottomInk)
	}

	if outPath := strings.TrimSpace(os.Getenv("PRINT_VS_HANDWRITE_PREVIEW_PNG")); outPath != "" {
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			t.Fatalf("MkdirAll(%q) error: %v", outPath, err)
		}
		f, err := os.Create(outPath)
		if err != nil {
			t.Fatalf("Create(%q) error: %v", outPath, err)
		}
		defer f.Close()
		if err := png.Encode(f, dst); err != nil {
			t.Fatalf("png.Encode error: %v", err)
		}
		t.Logf("Wrote print vs handwrite comparison PNG (topInk=%d, bottomInk=%d) to %s", topInk, bottomInk, outPath)
	}
}
