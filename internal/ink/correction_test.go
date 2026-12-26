package ink

import (
	"math"
	"reflect"
	"testing"
	"time"
)

func TestCorrectionCanSwapWrongGapAndVisibleReturn(t *testing.T) {
	// The tester has lost a vertical stroke and can still see the return
	// from the end of the horizontal. Clicking that return fixes both.
	g := newGesture(10, 30)
	a := g.move(70, 30, 180, 8*time.Millisecond)
	b := g.move(40, 8, 180, 8*time.Millisecond)
	c := g.move(40, 70, 180, 8*time.Millisecond)
	g.move(65, 55, 180, 8*time.Millisecond)
	g.move(80, 70, 180, 8*time.Millisecond)
	s := BuildStroke(g, StrokeStyle{Mode: ToolPen, BaseWidth: 3.5, Continuous: true}, nil)
	s.Transfers = []Transfer{{From: b, To: c, Confirmed: true}}
	s.renderContinuous(true)
	doc := NewDocument()
	doc.Push(s)
	p := Vec2{55, 19}
	check := func(correct bool) {
		t.Helper()
		if (doc.HitTest(p.X, p.Y, .2) == nil) != correct || (doc.HitTest(40, 52, .2) != nil) != correct {
			t.Fatalf("return or vertical not rendered as expected: %+v", doc.Strokes()[0].Transfers)
		}
	}
	check(false)
	preview := doc.FindTransfer(p, p, 6)
	if preview == nil || preview.Join || preview.Link.From != a || preview.Link.To != b {
		t.Fatalf("wrong target: %+v", preview)
	}
	var joins []bool
	preview.Marks(func(path []RawPoint, join bool) {
		i, j := a, b
		if join {
			i, j = b, c
		}
		if !reflect.DeepEqual(path, []RawPoint(g[i:j+1])) {
			t.Error("highlight does not preview the actual edit")
		}
		joins = append(joins, join)
	})
	if !reflect.DeepEqual(joins, []bool{true, false}) {
		t.Fatal(joins)
	}
	check(false)
	if !doc.EditTransfer(p, p, 6) {
		t.Fatal("missed the visible return")
	}
	check(true)
	if !reflect.DeepEqual(doc.Strokes()[0].Points, s.Points) || s.Transfers[0].From != b || !doc.Undo() {
		t.Fatal("lost samples, original or undo")
	}
	check(false)
	if !doc.Redo() {
		t.Fatal("missing redo")
	}
	check(true)
	if !doc.RestoreLastTransfers() || doc.RestoreLastTransfers() || doc.HitTest(55, 19, .5) == nil || !doc.Undo() {
		t.Fatal("restore should be idempotent and undoable")
	}
	check(true)
}

func TestExplicitGapUsesSamplesInEitherDirection(t *testing.T) {
	g := newGesture(0, 12)
	g.move(80, 12, 200, 10*time.Millisecond)
	s := BuildStroke(g, StrokeStyle{Mode: ToolPen, Continuous: true, ManualTransfers: true, BaseWidth: 3.5}, nil)
	a, b := Vec2{18, 12}, Vec2{62, 12}
	strokes := []*Stroke{s}
	for _, v := range [][2]Vec2{{a, b}, {b, a}} {
		i, out := EditTransfer(strokes, v[0], v[1], 6)
		if i != 0 || out == nil || out.HitTest(40, 12, .5) || !out.HitTest(10, 12, .5) || !out.HitTest(70, 12, .5) || len(s.Transfers) != 0 {
			t.Fatal("drag did not cut an unclassified straight run")
		}
		p := Vec2{40, 12}
		if e := FindTransfer([]*Stroke{out}, p, p, 6); e == nil || !e.Join {
			t.Fatal("missing restore preview")
		}
		_, joined := ToggleTransferAt([]*Stroke{out}, p, 6)
		if joined == nil || !joined.HitTest(40, 12, .5) {
			t.Fatal("click did not restore gap")
		}
	}
	for _, v := range [][2]Vec2{{{0, 12}, b}, {a, {80, 12}}, {a, {45, 30}}, {a, a}, {a, {math.NaN(), 12}}} {
		if e := FindTransfer(strokes, v[0], v[1], 6); e != nil {
			t.Errorf("invalid selection %v: %+v", v, e)
		}
	}
	s.Style.Continuous = false
	if e := FindTransfer(strokes, a, b, 6); e != nil {
		t.Fatal("ordinary pen changed by correction")
	}
}

func TestTentativeRetainsFullInkWhenFinished(t *testing.T) {
	g := newGesture(0, 12)
	g.move(80, 12, 200, 10*time.Millisecond)
	s := BuildStroke(g, StrokeStyle{Mode: ToolPen, Continuous: true, BaseWidth: 3.5}, nil)
	s.Transfers = []Transfer{{From: 5, To: 20}}
	s.renderContinuous(false)
	if len(s.SubStrokes) != 3 || s.SubStrokes[1].AlphaScale >= 1 {
		t.Fatal("missing live cue")
	}
	s.renderContinuous(true)
	if len(s.SubStrokes) != 0 || !s.HitTest(25, 12, 0) {
		t.Fatal("an uncertain cut should leave full ink")
	}
	_, cut := ToggleTransferAt([]*Stroke{s}, Vec2{25, 12}, 6)
	if cut == nil || cut.HitTest(25, 12, .1) {
		t.Fatal("could not explicitly cut a tentative connection")
	}
}

func TestClickFollowsLineAcrossUnevenReports(t *testing.T) {
	g := newGesture(0, 10)
	a := g.move(120, 10, 180, 8*time.Millisecond)
	// The click coincides with the boundary between slow and fast
	// packets on the same straight line. Both sides should be hidden.
	g.move(60, 28, 180, 8*time.Millisecond)
	b := g.move(0, 46, 650, 8*time.Millisecond)
	g.move(120, 46, 180, 8*time.Millisecond)
	s := BuildStroke(g, StrokeStyle{Mode: ToolPen, Continuous: true, ManualTransfers: true, BaseWidth: 3.5}, nil)
	p := Vec2{60, 28}
	_, out := ToggleTransferAt([]*Stroke{s}, p, 6)
	if out == nil || len(out.Transfers) != 1 || out.Transfers[0].From != a || out.Transfers[0].To != b || out.HitTest(p.X, p.Y, 1) {
		t.Fatal("clicked only part of the connector")
	}
}
