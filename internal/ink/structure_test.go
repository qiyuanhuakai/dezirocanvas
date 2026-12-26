package ink

import (
	"reflect"
	"testing"
	"time"
)

func capturedStroke(g gesture, continuous bool) *Stroke {
	input := NewInputController(DefaultInputConfig())
	input.SetMode(ToolPen, g[0].T)
	input.OnPointerMove(g[0].X, g[0].Y, g[0].T)
	input.OnMouseDown(g[0].T)
	for _, p := range g[1:] {
		input.OnPointerMove(p.X, p.Y, p.T)
	}
	res := input.OnMouseUp(g[len(g)-1].T)
	style := DefaultPenStyle()
	style.Continuous = continuous
	return FinishStroke(res, style, nil, true)
}

func TestStraightenKeepsSlopeAndInputAndIsReversible(t *testing.T) {
	for _, vertical := range []bool{false, true} {
		g := newGesture(0, 0)
		g.move(20, 2, 180, 8*time.Millisecond)
		g.move(40, 1, 180, 8*time.Millisecond)
		if vertical {
			for i := range g {
				g[i].X, g[i].Y = g[i].Y, g[i].X
			}
		}
		st := capturedStroke(g, false)
		prior := st.Clone()
		_, neat := ToggleStraightening([]*Stroke{st})
		if neat == nil || !neat.Straightened || !reflect.DeepEqual(st, prior) || !reflect.DeepEqual(st.Input, neat.Input) {
			t.Fatal("edit mutated capture or ignored a near-axis stroke")
		}
		n := len(g) - 1
		if st.Points[0] != neat.Points[0] || st.Points[n] != neat.Points[n] {
			t.Fatal("changed anchor or slope")
		}
		middle := n / 2
		if st.Points[middle].Vec2().Dist(neat.Points[middle].Vec2()) < 0.2 {
			t.Fatal("correction too small")
		}
		for i, p := range neat.Points {
			if p.T != st.Points[i].T || p.Pressure != st.Points[i].Pressure || p.Vec2().Dist(g[i].Vec2()) > DefaultBeautifyMaxDeviation+1e-8 {
				t.Fatal("changed sample attributes or moved too far")
			}
		}
		_, back := ToggleStraightening([]*Stroke{neat})
		if !reflect.DeepEqual(back, st) {
			t.Fatal("restoring did not recover original geometry")
		}
	}
}

func TestStraighteningRejectsHooksCornersAndSymbols(t *testing.T) {
	for name, points := range map[string][]Vec2{
		"dot":       {{2, 2}},
		"short":     {{5, 0.5}, {10, 0}},
		"diagonal":  {{18, 19}, {35, 36}},
		"backtrack": {{30, 1}, {25, 1}, {50, 0}},
		"hook":      {{40, 0}, {40, 1}},
		"corner":    {{30, 0}, {30, 15}},
		"bow":       {{25, 4}, {50, 0}},
		"flat":      {{40, 0}},
	} {
		t.Run(name, func(t *testing.T) {
			g := newGesture(0, 0)
			for _, p := range points {
				g.move(p.X, p.Y, 170, 8*time.Millisecond)
			}
			if _, st := ToggleStraightening([]*Stroke{capturedStroke(g, false)}); st != nil {
				t.Fatalf("unexpected change to %s", name)
			}
		})
	}
}

func TestStraightenContinuousDoesNotReclassify(t *testing.T) {
	g := newGesture(0, 0)
	g.move(20, 1.5, 180, 8*time.Millisecond)
	g.move(45, 0, 180, 8*time.Millisecond)
	g.move(0, 15, 640, 8*time.Millisecond)
	g.move(45, 15, 180, 8*time.Millisecond)
	st := capturedStroke(g, true)
	_, neat := ToggleStraightening([]*Stroke{st})
	if neat == nil || len(neat.Transfers) != 1 || !reflect.DeepEqual(neat.Transfers, st.Transfers) ||
		!reflect.DeepEqual(st.Input, neat.Input) || !reflect.DeepEqual(neat.SubStrokes[1], st.SubStrokes[1]) ||
		reflect.DeepEqual(neat.SubStrokes[0], st.SubStrokes[0]) {
		t.Fatal("expected only the bowed run to be corrected")
	}
	_, back := ToggleStraightening([]*Stroke{neat})
	if !reflect.DeepEqual(st, back) {
		t.Fatal("round trip changed the gesture")
	}
}
