package ink

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"
	"time"
)

// Vary timing, turn sharpness, and pixel rounding without giving the
// classifier button-up events or labels. Windows may send no stationary
// events at all while a writer pauses between two movements.
func sampledGesture(strokes [][]Vec2, dt time.Duration, rest, eased bool, seed uint64) (gesture, []Transfer) {
	rng := rand.New(rand.NewPCG(seed, 47))
	g := newGesture(strokes[0][0].X, strokes[0][0].Y)
	at := g[0].T
	var truth []Transfer
	move := func(end Vec2, travel bool) {
		start := g[len(g)-1].Vec2()
		speed := 175.0
		if travel {
			speed = 610
		}
		if eased {
			speed *= 0.83 + 0.34*rng.Float64()
		}
		d := start.Dist(end)
		normal := end.Sub(start).Norm().PerpLeft()
		n := max(1, int(math.Round(d/speed/dt.Seconds())))
		bend := 0.0
		if eased {
			bend = math.Min(2.5, d*0.08) * (rng.Float64()*2 - 1)
		}
		for j := 1; j <= n; j++ {
			u := float64(j) / float64(n)
			if eased {
				u = u*0.4 + 0.6*u*u*(3-2*u)
			}
			p := start.Lerp(end, u).Add(normal.Scale(bend * math.Sin(math.Pi*u)))
			if eased && j < n {
				p.X += 0.5 * (rng.Float64() - 0.5)
				p.Y += 0.5 * (rng.Float64() - 0.5)
			}
			p.X, p.Y = math.Round(p.X), math.Round(p.Y)
			at = at.Add(dt)
			if p != g[len(g)-1].Vec2() {
				g = append(g, RawPoint{X: p.X, Y: p.Y, T: at})
			}
		}
	}
	for i, stroke := range strokes {
		if i > 0 {
			a := len(g) - 1
			if rest {
				at = at.Add(75 * time.Millisecond)
			}
			move(stroke[0], true)
			if rest {
				at = at.Add(75 * time.Millisecond)
			}
			truth = append(truth, Transfer{From: a, To: len(g) - 1, Confirmed: true})
		}
		for _, p := range stroke[1:] {
			move(p, false)
		}
	}
	return g, truth
}

func TestSampledGestureVariants(t *testing.T) {
	for _, rest := range []bool{true, false} {
		for _, eased := range []bool{false, true} {
			for _, ms := range []int{4, 8, 16} {
				t.Run(fmt.Sprintf("rest=%t/curve=%t/%dms", rest, eased, ms), func(t *testing.T) {
					num, matched, extra, weak := 0, 0, 0, 0
					seeds := 1
					if eased {
						seeds = 12
					}
					for seed := 0; seed < seeds; seed++ {
						for _, strokes := range writingExamples {
							g, truth := sampledGesture(strokes, time.Duration(ms)*time.Millisecond, rest, eased, uint64(seed))
							got := AnalyzeTransfers(g, 3.5, true)
							num += len(truth)
							used := make(map[int]bool)
							for _, link := range got {
								if !link.Confirmed {
									weak++
									continue
								}
								hit := false
								for i, target := range truth {
									if !used[i] && g[target.From].Vec2().Dist(g[link.From].Vec2()) <= 3 && g[target.To].Vec2().Dist(g[link.To].Vec2()) <= 3 {
										used[i] = true
										matched++
										hit = true
										break
									}
								}
								if !hit {
									extra++
								}
							}
						}
					}
					if rest && (matched != num || extra != 0 || weak != 0) {
						t.Errorf("pause-bounded moves should not be confused with writing")
					}
					// Track imprecise boundaries separately from missed moves.
					// Deliberately allow ambiguous unpaused short strokes.
					if !rest && (matched*100 < num*85 || extra*100 > num*5) {
						t.Errorf("accuracy regression in unpaused motion")
					}
					t.Logf("within 3 DIP = %d/%d, other gaps = %d, uncertain = %d", matched, num, extra, weak)
				})
			}
		}
	}
}

func BenchmarkContinuousPreview(b *testing.B) {
	for _, ms := range []int{8, 1} {
		g, _ := exampleGesture(writingExamples["桃花"], time.Duration(ms)*time.Millisecond, false)
		b.Run(fmt.Sprintf("%d_samples", len(g)), func(b *testing.B) {
			c := NewInputController(DefaultInputConfig())
			c.drawing = true
			c.capture.Targets = g
			style := DefaultPenStyle()
			style.Continuous = true
			b.ReportAllocs()
			for b.Loop() {
				c.PreviewStroke(style, false, 0)
			}
		})
	}
}

// These solitary paths contain corners, retraces, and changes of direction
// without an intended pen lift. None should become an inferred gap.
func TestSampledSymbolsStayConnected(t *testing.T) {
	for name, line := range map[string][]Vec2{
		"arrow":       {{4, 32}, {59, 32}, {47, 22}, {59, 32}, {47, 42}},
		"box":         {{8, 8}, {55, 8}, {55, 48}, {8, 48}, {8, 8}},
		"radical":     {{4, 31}, {10, 28}, {18, 49}, {29, 9}, {62, 9}},
		"sigma":       {{52, 12}, {8, 12}, {29, 32}, {8, 51}, {52, 51}},
		"infinity":    {{31, 30}, {20, 19}, {12, 19}, {6, 25}, {6, 36}, {12, 43}, {20, 43}, {41, 19}, {52, 19}, {58, 25}, {58, 36}, {52, 43}, {43, 43}, {31, 30}},
		"bracket":     {{48, 8}, {24, 8}, {24, 55}, {48, 55}},
		"middle hook": {{8, 15}, {42, 15}, {42, 55}, {38, 51}, {32, 46}},
		"Z":           {{6, 15}, {45, 15}, {5, 49}, {44, 49}},
	} {
		t.Run(name, func(t *testing.T) {
			for seed := range 12 {
				for _, ms := range []int{4, 8, 16} {
					g, _ := sampledGesture([][]Vec2{line}, time.Duration(ms)*time.Millisecond, false, true, uint64(seed))
					if gaps := AnalyzeTransfers(g, 3.5, true); len(gaps) > 0 {
						t.Errorf("%d ms seed %d: removed part of a single symbol: %+v", ms, seed, gaps)
					}
				}
			}
		})
	}
}
