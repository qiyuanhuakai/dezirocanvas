package ink

import (
	"fmt"
	"testing"
	"time"
)

// These movements do not depend on two artificial pauses or on the
// return being faster than writing. A fast horizontal between two slow
// returns is a particularly dangerous case for a greedy velocity test.
func TestWritingKeepsItsRoleThroughSpeedChanges(t *testing.T) {
	for _, shape := range []struct {
		name   string
		points []Vec2
	}{
		{"rows", []Vec2{{14, 12}, {58, 10}, {18, 32}, {54, 30}, {6, 56}, {65, 54}}},
		{"columns", []Vec2{{10, 12}, {8, 60}, {29, 14}, {30, 55}, {52, 8}, {54, 62}}},
		{"cross", []Vec2{{5, 26}, {57, 24}, {31, 5}, {32, 57}}},
		{"cross then base", []Vec2{{8, 23}, {53, 21}, {31, 4}, {32, 58}, {4, 47}, {61, 46}}},
	} {
		for _, ms := range []int{4, 8, 16} {
			for _, speeds := range [][3]float64{{175, 175, 175}, {220, 155, 640}, {190, 260, 310}, {450, 190, 520}} {
				t.Run(fmt.Sprintf("%s/%dms/%v", shape.name, ms, speeds), func(t *testing.T) {
					dt := time.Duration(ms) * time.Millisecond
					g := newGesture(shape.points[0].X, shape.points[0].Y)
					var want []Transfer
					for i, p := range shape.points[1:] {
						speed := speeds[0]
						if i == 2 {
							speed = speeds[2]
						}
						if i%2 == 1 {
							speed = speeds[1]
						}
						start := len(g) - 1
						end := g.move(p.X, p.Y, speed, dt)
						if i%2 == 1 {
							want = append(want, Transfer{From: start, To: end, Confirmed: true})
						}
					}
					requireGaps(t, g, want)
				})
			}
		}
	}
}

func requireGaps(t *testing.T, g gesture, want []Transfer) {
	t.Helper()
	got := AnalyzeTransfers(g, 3.5, true)
	if len(got) != len(want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	for i, x := range got {
		if !x.Confirmed || g[x.From].Vec2().Dist(g[want[i].From].Vec2()) > 2 || g[x.To].Vec2().Dist(g[want[i].To].Vec2()) > 2 {
			t.Errorf("hidden %v → %v, want %v → %v", g[x.From].Vec2(), g[x.To].Vec2(), g[want[i].From].Vec2(), g[want[i].To].Vec2())
		}
	}
}

func TestPausingOnWritingMustNotInvertGaps(t *testing.T) {
	g := newGesture(8, 22)
	a := g.move(54, 22, 180, 8*time.Millisecond)
	b := g.move(30, 5, 140, 8*time.Millisecond)
	g.pause()
	c := g.move(30, 56, 530, 8*time.Millisecond)
	g.pause()
	d := g.move(5, 44, 140, 8*time.Millisecond)
	g.move(58, 44, 180, 8*time.Millisecond)
	requireGaps(t, g, []Transfer{{From: a, To: b, Confirmed: true}, {From: c, To: d, Confirmed: true}})
}

func TestUnbrokenSymbolsWithUnevenSpeed(t *testing.T) {
	for _, line := range [][]Vec2{
		{{7, 14}, {52, 12}, {53, 52}, {7, 53}, {7, 14}},
		{{4, 40}, {20, 14}, {40, 52}, {4, 40}},
		{{4, 24}, {62, 24}, {47, 12}, {62, 24}, {48, 39}},
		{{4, 26}, {16, 24}, {22, 52}, {38, 11}, {68, 11}},
		{{9, 9}, {55, 9}, {56, 52}, {49, 48}},
	} {
		for _, rest := range []bool{false, true} {
			g := newGesture(line[0].X, line[0].Y)
			for j, p := range line[1:] {
				if j != 0 && rest {
					g.pause()
				}
				v := 180.0
				if j == 1 {
					v = 575
				}
				g.move(p.X, p.Y, v, 8*time.Millisecond)
			}
			for _, tr := range AnalyzeTransfers(g, 3.5, true) {
				if tr.Confirmed {
					t.Errorf("cut %v → %v inside %v (rest %v)", g[tr.From].Vec2(), g[tr.To].Vec2(), line, rest)
				}
			}
		}
	}
}
