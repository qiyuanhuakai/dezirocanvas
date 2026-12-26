package ink

import (
	"testing"
	"time"
)

// Hand-plotted synthetic centerlines in a 64-DIP writing square. These
// fixtures are test data only. The engine sees a single unlabelled stream.
var writingExamples = map[string][][]Vec2{
	"永": {
		{{26, 5}, {34, 11}},
		{{17, 19}, {33, 17}, {33, 57}, {26, 52}},
		{{5, 32}, {24, 29}, {18, 41}, {6, 52}},
		{{54, 19}, {45, 27}, {35, 33}},
		{{34, 24}, {44, 41}, {58, 52}},
	},
	"我": {
		{{29, 4}, {8, 10}},
		{{3, 22}, {59, 18}},
		{{19, 9}, {20, 54}, {14, 50}},
		{{5, 43}, {33, 31}},
		{{35, 4}, {39, 29}, {46, 46}, {56, 54}, {60, 44}},
		{{53, 25}, {43, 41}, {27, 53}},
		{{46, 5}, {53, 11}},
	},
	"桃花": {
		{{3, 21}, {24, 20}},
		{{15, 6}, {15, 59}},
		{{14, 22}, {10, 34}, {2, 45}},
		{{16, 27}, {24, 35}},
		{{26, 15}, {32, 26}},
		{{34, 5}, {34, 36}, {30, 49}, {21, 58}},
		{{24, 42}, {34, 34}},
		{{44, 5}, {44, 53}, {49, 56}, {58, 56}, {61, 48}},
		{{58, 15}, {47, 26}},
		{{47, 32}, {59, 41}},
		{{74, 14}, {129, 12}},
		{{90, 5}, {91, 21}},
		{{113, 4}, {110, 21}},
		{{94, 23}, {82, 38}, {74, 42}},
		{{87, 32}, {87, 59}},
		{{104, 23}, {104, 54}, {109, 57}, {127, 57}, {130, 48}},
		{{125, 26}, {112, 38}, {98, 44}},
	},
}

func exampleGesture(strokes [][]Vec2, dt time.Duration, pause bool) (gesture, []Transfer) {
	g := newGesture(strokes[0][0].X, strokes[0][0].Y)
	var truth []Transfer
	for i, stroke := range strokes {
		if i > 0 {
			a := len(g) - 1
			if pause {
				g.pause()
			}
			b := g.move(stroke[0].X, stroke[0].Y, 640, dt)
			if pause {
				g.pause()
			}
			truth = append(truth, Transfer{From: a, To: b, Confirmed: true})
		}
		for _, p := range stroke[1:] {
			g.move(p.X, p.Y, 175, dt)
		}
	}
	return g, truth
}

func TestSinglePressExamples(t *testing.T) {
	for name, strokes := range writingExamples {
		t.Run(name, func(t *testing.T) {
			for _, pause := range []bool{true, false} {
				for _, dt := range []time.Duration{4 * time.Millisecond, 8 * time.Millisecond, 16 * time.Millisecond} {
					g, truth := exampleGesture(strokes, dt, pause)
					got := AnalyzeTransfers(g, 3.5, true)
					matches := 0
					for _, link := range got {
						for _, target := range truth {
							if link == target {
								matches++
								break
							}
						}
					}
					t.Logf("pauses=%v, %v: %d/%d exact returns, %d inferred", pause, dt, matches, len(truth), len(got))
					// An unpaused 6-DIP move is ambiguous. Preserve short
					// strokes rather than force a split in that case.
					required := len(truth)
					if !pause {
						for _, link := range truth {
							if g[link.From].Vec2().Dist(g[link.To].Vec2()) < 8 {
								required--
							}
						}
					}
					if matches < required || matches != len(got) {
						t.Errorf("wanted %d..%d exact returns and no false positives, got %d matches in %+v", required, len(truth), matches, got)
					}
				}
			}
		})
	}
}
