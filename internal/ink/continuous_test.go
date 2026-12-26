package ink

import (
	"math"
	"testing"
	"time"
)

// Deterministic motion fixtures. A pause is encoded as a stationary pointer
// event, not a button lift. No character identity is available to inference.
type gesture []RawPoint

func newGesture(x, y float64) gesture {
	return gesture{{X: x, Y: y, T: time.Unix(1000, 0)}}
}

func (g *gesture) move(x, y, speed float64, period time.Duration) int {
	start := (*g)[len(*g)-1]
	end := Vec2{x, y}
	d := start.Vec2().Dist(end)
	dur := time.Duration(d / speed * 1e9)
	n := max(1, int(math.Round(float64(dur)/float64(period))))
	for i := 1; i <= n; i++ {
		p := start.Vec2().Lerp(end, float64(i)/float64(n))
		*g = append(*g, RawPoint{X: p.X, Y: p.Y, T: start.T.Add(dur * time.Duration(i) / time.Duration(n))})
	}
	return len(*g) - 1
}

func (g *gesture) pause() {
	p := (*g)[len(*g)-1]
	p.T = p.T.Add(75 * time.Millisecond)
	*g = append(*g, p)
}

func TestContinuousReturnNeedsLanding(t *testing.T) {
	for _, dt := range []time.Duration{125 * time.Microsecond, 500 * time.Microsecond, time.Millisecond, 4 * time.Millisecond, 8 * time.Millisecond, 16 * time.Millisecond} {
		g := newGesture(10, 20)
		a := g.move(55, 20, 170, dt)
		b := g.move(10, 36, 680, dt)
		if got := AnalyzeTransfers(g, 3.5, false); len(got) != 1 || got[0].Confirmed {
			t.Errorf("%s: live return should be provisional: %+v", dt, got)
		}
		if got := AnalyzeTransfers(g, 3.5, true); len(got) != 0 {
			t.Errorf("%s: never remove the last run without a landing: %+v", dt, got)
		}
		g.move(55, 36, 170, dt)
		got := AnalyzeTransfers(g, 3.5, true)
		if len(got) != 1 || !got[0].Confirmed || got[0].From != a || got[0].To != b {
			t.Errorf("%s: got %+v, expected confirmed lift %d → %d", dt, got, a, b)
		}
	}
}

func TestContinuousKeepsFastWritingAndShortHooks(t *testing.T) {
	const dt = 8 * time.Millisecond
	for _, tt := range []struct {
		name    string
		b, c, d Vec2
		speed   float64
	}{
		{"fast slash", Vec2{45, 4}, Vec2{18, 55}, Vec2{50, 60}, 900},
		{"hook", Vec2{4, 45}, Vec2{0, 41}, Vec2{3, 51}, 950},
		{"rectangular turns", Vec2{40, 4}, Vec2{40, 40}, Vec2{4, 40}, 800},
		{"fast middle of one line", Vec2{25, 4}, Vec2{65, 4}, Vec2{90, 4}, 950},
		{"same speed Z", Vec2{50, 4}, Vec2{4, 24}, Vec2{50, 24}, 170},
		{"vertical fold", Vec2{4, 55}, Vec2{54, 55}, Vec2{54, 15}, 700},
	} {
		t.Run(tt.name, func(t *testing.T) {
			g := newGesture(4, 4)
			g.move(tt.b.X, tt.b.Y, 170, dt)
			g.move(tt.c.X, tt.c.Y, tt.speed, dt)
			g.move(tt.d.X, tt.d.Y, 170, dt)
			if got := AnalyzeTransfers(g, 3.5, true); len(got) != 0 {
				t.Fatalf("misclassified ink as a transfer: %+v", got)
			}
		})
	}
}

func TestContinuousRecognizesDeliberateSlowMove(t *testing.T) {
	const dt = 8 * time.Millisecond
	g := newGesture(10, 20)
	a := g.move(50, 20, 180, dt)
	g.pause()
	b := g.move(10, 35, 120, dt)
	g.pause()
	g.move(50, 35, 180, dt)
	if got := AnalyzeTransfers(g, 3.5, true); len(got) != 1 || !got[0].Confirmed || got[0].From != a || got[0].To != b {
		t.Fatalf("paused transfer at lower speed than writing: %+v, want %d → %d", got, a, b)
	}
}

func TestReturnAccelerationKeepsActualCorner(t *testing.T) {
	// A sharp reversal followed by two reports of acceleration along
	// the same return must not leave a spur on either writing stroke.
	const dt = 8 * time.Millisecond
	g := newGesture(10, 10)
	a := g.move(58, 10, 170, dt)
	g.move(50, 14, 275, dt)
	g.move(18, 30, 660, dt)
	b := g.move(10, 34, 275, dt)
	g.move(58, 34, 170, dt)
	got := AnalyzeTransfers(g, 3.5, true)
	if len(got) != 1 || !got[0].Confirmed || got[0].From != a || got[0].To != b {
		t.Fatalf("kept part of the return, got %+v want %d → %d", got, a, b)
	}
}

func TestContinuousMultipleTransfers(t *testing.T) {
	const dt = 8 * time.Millisecond
	g := newGesture(10, 20)
	for i := 0; i < 6; i++ {
		y := 20 + float64(i)*16
		g.move(55, y, 165, dt)
		if i != 5 {
			g.move(10, y+16, 620, dt)
		}
	}
	got := AnalyzeTransfers(g, 3.5, true)
	if len(got) != 5 {
		t.Fatalf("got %+v, want five returns in a single press", got)
	}
	for i, link := range got {
		if !link.Confirmed || g[link.From].X != 55 || g[link.To].X != 10 || (i > 0 && got[i-1].To >= link.From) {
			t.Errorf("incorrect boundaries for return %d: %+v", i, link)
		}
	}
}

// With equal speeds a Z-shaped path is ambiguous. Preserve it by default.
// A deliberate click between the two turns can still separate the bars.
func TestMarkMissedTransferAndRestore(t *testing.T) {
	g := newGesture(8, 10)
	a := g.move(65, 10, 180, 8*time.Millisecond)
	b := g.move(8, 34, 180, 8*time.Millisecond)
	g.move(65, 34, 180, 8*time.Millisecond)
	style := DefaultPenStyle()
	normal := BuildStroke(g, style, nil)
	p := Vec2{36.5, 22}
	if _, st := ToggleTransferAt([]*Stroke{normal}, p, 5); st != nil {
		t.Fatal("ordinary pen was modified")
	}
	style.Continuous = true
	st := BuildStroke(g, style, nil)
	if len(st.Transfers) != 0 || !st.HitTest(p.X, p.Y, 1) {
		t.Fatal("ambiguous gesture should start intact")
	}
	if _, updated := ToggleTransferAt([]*Stroke{st}, Vec2{30, 10}, 3); updated != nil {
		t.Fatal("first writing run was cut")
	}
	i, split := ToggleTransferAt([]*Stroke{st}, p, 5)
	if i != 0 || split.HitTest(p.X, p.Y, 1) || len(split.Transfers) != 1 ||
		split.Transfers[0] != (Transfer{From: a, To: b, Confirmed: true}) || len(st.Transfers) != 0 {
		t.Fatalf("missed return did not split at the turns %+v", split)
	}
	_, restored := ToggleTransferAt([]*Stroke{split}, p, 5)
	if !restored.HitTest(p.X, p.Y, 1) || !restored.Transfers[0].Restored {
		t.Fatal("second click should restore the stroke")
	}
}
