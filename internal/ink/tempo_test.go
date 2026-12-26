package ink

import (
	"fmt"
	"math"
	"testing"
	"time"
)

type recognitionStats struct {
	total, near, shifted, other, faint, broken int
}

func (r *recognitionStats) count(g gesture, want []liftLocation, got []Transfer) {
	r.total += len(want)
	used := make([]bool, len(want))
	for _, tr := range got {
		if !tr.Confirmed {
			r.faint++
			continue
		}
		if len(want) == 0 {
			r.broken++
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
				r.near++
			} else {
				r.shifted++
			}
		} else {
			r.other++
		}
	}
}

func (r recognitionStats) String() string {
	return fmt.Sprintf("within 3 DIP: %d/%d, 3–8 DIP: %d, other: %d, tentative: %d, single-path cuts: %d", r.near, r.total, r.shifted, r.other, r.faint, r.broken)
}

// Uncued returns range from slower than writing to twice as fast.
// No stops are inserted and the sampling clock misses corners.
func TestNaturalWritingTempo(t *testing.T) {
	for _, v := range []float64{140, 175, 250, 365} {
		for _, ms := range []int{4, 8, 16} {
			t.Run(fmt.Sprintf("return=%.0f/%dms", v, ms), func(t *testing.T) {
				var stats recognitionStats
				for _, examples := range []map[string][][]Vec2{writingExamples, phaseExamples} {
					for _, lines := range examples {
						for seed := range 24 {
							g, want := pacedGesture(lines, time.Duration(ms)*time.Millisecond, false, uint64(100+seed), v)
							stats.count(g, want, AnalyzeTransfers(g, 3.5, true))
						}
					}
				}
				t.Log(stats)
				if stats.near*100 < stats.total*70 || stats.other*100 > stats.total {
					t.Error("regression in natural-pace transfer alignment")
				}
				if stats.broken != 0 {
					t.Error("damaged a single-path symbol")
				}
			})
		}
	}
}

// A fast return after a short hook can pull the average speed of
// the whole upward run above the transfer threshold. Compare it with
// a return of exactly the same shape that starts fast immediately.
func TestPreserveHookBeforeFastReturn(t *testing.T) {
	for _, speed := range []float64{155, 410} {
		g := newGesture(40, 5)
		dt := 8 * time.Millisecond
		a := g.move(40, 55, 165, dt)
		tip := g.move(34, 47, speed, dt)
		b := g.move(16, 23, 410, dt)
		end := g.move(55, 23, 160, dt)
		path := motionPath(g)
		if got, want := slowHook(path, []int{0, a, b, end}, 1), speed == 155; got != want {
			t.Errorf("initial speed %.0f: protected %t, want %t", speed, got, want)
		}
		start := a
		if speed == 155 {
			start = tip
		}
		requireGaps(t, g, []Transfer{{From: start, To: b, Confirmed: true}})
	}
}

// When only one fast move is known, do not infer a habitual return
// speed. Even with two examples an unrelated movement must stay ink.
func TestReturnsNeedConsistentSpeed(t *testing.T) {
	for _, v := range []float64{290, 400} {
		g := newGesture(0, 0)
		knots := []int{0}
		var options []liftCandidate
		for i := range 4 {
			y := float64(i * 13)
			if i > 0 {
				speed := 400.
				if i == 3 {
					speed = v
				}
				before := len(g) - 1
				end := g.move(0, y, speed, 8*time.Millisecond)
				knots = append(knots, end)
				if i != 3 {
					options = append(options, liftCandidate{Transfer{From: before, To: end, Confirmed: true}, 2})
				}
			}
			knots = append(knots, g.move(54, y, 155, 8*time.Millisecond))
		}
		path := motionPath(g)
		if n := len(rhythmLifts(path, knots, 3.5, options[:1])); n != 1 {
			t.Fatalf("single example yielded %d cuts", n)
		}
		got := rhythmLifts(path, knots, 3.5, options)
		if (len(got) == 3) != (v == 400) || len(got) < 2 {
			t.Errorf("last return at %.0f: %+v", v, got)
		}
	}
}
