package ink

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"
	"time"
)

// Sample a continuous path using a clock that is independent of stroke
// boundaries. Corners and pen lifts can fall between two reports. The
// classifier only sees integer positions and delivery times.
type liftLocation struct{ start, end Vec2 }

func asynchronousGesture(lines [][]Vec2, interval time.Duration, pause bool, seed uint64) (gesture, []liftLocation) {
	rng := rand.New(rand.NewPCG(seed, 701))
	drawScale := .8 + .7*rng.Float64()
	tempo := .8 + .4*rng.Float64()
	last := lines[0][0].Scale(drawScale)
	g := newGesture(math.Round(last.X), math.Round(last.Y))
	origin := g[0].T
	var expected []liftLocation
	dt := interval.Seconds()
	now, next := 0.0, dt*rng.Float64()
	sample := func(p Vec2, at float64) {
		q := Vec2{math.Round(p.X), math.Round(p.Y)}
		if q != g[len(g)-1].Vec2() {
			g = append(g, RawPoint{X: q.X, Y: q.Y, T: origin.Add(time.Duration(at * 1e9))})
		}
	}
	wait := func() {
		now += 0.075
		for next < now {
			sample(last, next)
			next += dt
		}
	}
	move := func(to Vec2, speed float64) {
		delta := to.Sub(last)
		d := delta.Len()
		duration := d / (speed * tempo * (.83 + .34*rng.Float64()))
		ease := .35 + .5*rng.Float64()
		offset := delta.Norm().PerpLeft().Scale(math.Min(3, d*.11) * (rng.Float64()*2 - 1))
		for next < now+duration {
			u := (next - now) / duration
			u += ease * u * (u - 1) * (1 - 2*u)
			sample(last.Lerp(to, u).Add(offset.Scale(math.Sin(math.Pi*u))), next)
			next += dt * (.92 + .16*rng.Float64())
		}
		last = to
		now += duration
	}
	for k, line := range lines {
		if k > 0 {
			to := line[0].Scale(drawScale)
			expected = append(expected, liftLocation{last, to})
			if pause {
				wait()
			}
			move(to, 610)
			if pause {
				wait()
			}
		}
		for _, p := range line[1:] {
			move(p.Scale(drawScale), 175)
		}
	}
	sample(last, now)
	return g, expected
}

func TestAsynchronousGestures(t *testing.T) {
	// These letter shapes are different from the example set. The extra
	// single paths checks for unintended gaps, including at a fast turn.
	shapes := map[string][][]Vec2{
		"三":  {{{11, 10}, {49, 9}}, {{15, 30}, {45, 28}}, {{5, 53}, {57, 50}}},
		"十":  {{{4, 24}, {57, 22}}, {{30, 4}, {31, 57}}},
		"大":  {{{6, 22}, {56, 20}}, {{31, 4}, {29, 27}, {21, 44}, {5, 56}}, {{32, 22}, {44, 45}, {58, 56}}},
		"王":  {{{10, 9}, {51, 9}}, {{14, 28}, {48, 27}}, {{31, 10}, {32, 52}}, {{5, 54}, {57, 52}}},
		"木":  {{{5, 22}, {57, 21}}, {{30, 3}, {30, 58}}, {{28, 22}, {19, 37}, {4, 51}}, {{32, 21}, {43, 38}, {58, 50}}},
		"明":  {{{6, 12}, {7, 52}}, {{6, 13}, {23, 11}, {24, 49}}, {{7, 30}, {22, 28}}, {{7, 48}, {24, 47}}, {{35, 8}, {35, 38}, {31, 51}, {26, 58}}, {{35, 9}, {54, 6}, {55, 57}, {48, 54}}, {{35, 24}, {54, 22}}, {{35, 38}, {54, 37}}},
		"折钩": {{{5, 14}, {53, 12}, {52, 55}, {44, 50}}},
		"转折": {{{49, 6}, {14, 27}, {47, 28}, {8, 51}, {57, 53}}},
		"根号": {{{3, 29}, {11, 28}, {21, 52}, {34, 10}, {61, 10}}},
		"箭头": {{{4, 30}, {58, 30}, {43, 18}, {58, 30}, {43, 43}}},
		"椭圆": {{{30, 8}, {18, 9}, {8, 19}, {5, 30}, {9, 43}, {26, 52}, {43, 51}, {54, 41}, {57, 28}, {52, 15}, {42, 9}, {30, 8}}},
	}
	for _, pause := range []bool{false, true} {
		for _, ms := range []int{4, 8, 16} {
			t.Run(fmt.Sprintf("pause=%t/%dms", pause, ms), func(t *testing.T) {
				hits, n, off, falseCuts, weak, standalone := 0, 0, 0, 0, 0, 0
				for seed := range 48 {
					for _, lines := range shapes {
						if len(lines) == 1 && pause {
							continue
						}
						g, want := asynchronousGesture(lines, time.Duration(ms)*time.Millisecond, pause, uint64(seed))
						n += len(want)
						used := make([]bool, len(want))
						for _, tr := range AnalyzeTransfers(g, 3.5, true) {
							if !tr.Confirmed {
								weak++
								continue
							}
							if len(want) == 0 {
								standalone++
							}
							a, b := g[tr.From].Vec2(), g[tr.To].Vec2()
							closest, dist := -1, math.Inf(1)
							for j, e := range want {
								d := math.Max(a.Dist(e.start), b.Dist(e.end))
								if !used[j] && d < dist {
									closest, dist = j, d
								}
							}
							if dist < 8 {
								used[closest] = true
								if dist <= 3 {
									hits++
								} else {
									off++
								}
							} else {
								falseCuts++
							}
						}
					}
				}
				t.Logf("within 3 DIP: %d/%d, 3–8 DIP: %d, other: %d, uncertain: %d, single-path cuts: %d", hits, n, off, falseCuts, weak, standalone)
				minPercent := 86
				if pause {
					minPercent = 98
				}
				if hits*100 < minPercent*n || falseCuts*100 > n || standalone != 0 {
					t.Error("lost transfer accuracy or removed part of a continuous symbol")
				}
			})
		}
	}
}
