package ink

import (
	"math"
	"reflect"
	"testing"
	"time"
)

func TestCaptureAndReconstructionStaySeparate(t *testing.T) {
	c := NewInputController(DefaultInputConfig())
	t0 := time.Unix(300, 0)
	c.SetMode(ToolPen, t0)
	c.OnPointerMove(10, 10, t0)
	c.OnMouseDown(t0)
	for i := 1; i <= 28; i++ {
		c.OnPointerMove(10+float64(i)*3, 10+0.36*math.Sin(float64(i)), t0.Add(time.Duration(i)*8*time.Millisecond))
	}
	raw := c.ActivePoints()
	style := DefaultPenStyle()
	preview := c.PreviewStroke(style, true, DefaultPredictionHorizon)
	if len(preview.Points) != len(raw)+1 || !reflect.DeepEqual(raw, c.ActivePoints()) {
		t.Fatal("prediction should only affect the preview")
	}
	if d := preview.Points[len(raw)].Vec2().Dist(raw[len(raw)-1].Vec2()); d > DefaultBeautifyMaxDeviation+1e-8 {
		t.Fatalf("preview overshoot %.2f", d)
	}
	end := c.OnMouseUp(raw[len(raw)-1].T)
	for _, spring := range []bool{true, false} {
		for _, amount := range []float64{0, 0.5, 1} {
			style.SpringEnabled = spring
			style.Smoothing = amount
			st := FinishStroke(end, style, nil, true)
			if !reflect.DeepEqual(st.Input.Targets, raw) || st.Input.DownAt != t0 || st.Input.UpAt != raw[len(raw)-1].T || len(st.Points) != len(raw) {
				t.Fatal("capture lost samples or contains a predicted point")
			}
			if amount == 0 && !reflect.DeepEqual(st.Points, raw) {
				t.Fatal("zero smoothing must bypass all filtering and fitting")
			}
			for i, p := range st.Points {
				if p.T != raw[i].T || p.Pressure != raw[i].Pressure || p.Vec2().Dist(raw[i].Vec2()) > DefaultBeautifyMaxDeviation+1e-9 {
					t.Fatal("excessive deviation or changed pressure/time")
				}
			}
			if st.Points[0] != raw[0] || st.Points[len(raw)-1] != raw[len(raw)-1] {
				t.Fatal("endpoints moved")
			}
			st.Points[2].X = -1
			if st.Input.Targets[2] != raw[2] {
				t.Fatal("rendered points alias targets")
			}
			copy := st.Clone()
			copy.Input.Targets[2].X = -2
			copy.Input.RawPoints[2].X = -3
			if st.Input.Targets[2] != raw[2] || st.Input.RawPoints[2].X != raw[2].X {
				t.Fatal("shared capture in clone")
			}
			st.Input.Targets[2].X = -4
			if end.Points[2] != raw[2] {
				t.Fatal("saved trace aliases completed input result")
			}
		}
	}
}

func TestPressureConsistentAcrossPollingRates(t *testing.T) {
	for _, hz := range []int{125, 250, 500, 1000, 2000, 4000, 8000} {
		c := NewInputController(DefaultInputConfig())
		start := time.Unix(300, 0)
		c.SetMode(ToolPen, start)
		c.OnPointerMove(0, 0, start)
		c.OnMouseDown(start)
		for i := 1; i <= hz/5; i++ {
			c.OnPointerMove(480*float64(i)/float64(hz), 0, start.Add(time.Duration(i)*time.Second/time.Duration(hz)))
		}
		end := c.OnMouseUp(start.Add(300 * time.Millisecond))
		for i, p := range end.Points {
			if math.Abs(p.Pressure-0.5) > 1e-7 {
				t.Errorf("%d Hz, sample %d: at the half-pressure velocity got %.4f", hz, i, p.Pressure)
				break
			}
		}
	}
}

func TestSubpixelEndOfDenseStroke(t *testing.T) {
	g := newGesture(0, 0)
	g.move(27.09, 0, 200, 125*time.Microsecond)
	plain := cleanPoints(g)
	cursive, _ := cleanPointsWithSamples(g, nil)
	for _, pts := range [][]RawPoint{plain, cursive} {
		if pts[len(pts)-1] != g[len(g)-1] {
			t.Fatal("dense outline lost the true release sample")
		}
	}
}

func TestInvalidOrAbsentTimingPreservesContinuousInk(t *testing.T) {
	g, _ := exampleGesture(writingExamples["我"], 8*time.Millisecond, true)
	for _, change := range []func(gesture){
		func(g gesture) { g[0].X = math.NaN() },
		func(g gesture) { g[12].Y = math.Inf(-1) },
		func(g gesture) { g[2].T = time.Time{} },
		func(g gesture) { g[12].T = g[0].T },
	} {
		test := append(gesture(nil), g...)
		change(test)
		if links := AnalyzeTransfers(test, 3.5, true); len(links) != 0 {
			t.Fatalf("invalid evidence led to cuts %+v", links)
		}
	}
}
