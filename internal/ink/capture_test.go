package ink

import (
	"math"
	"testing"
	"time"
)

func TestImmediateLiftPreservesTarget(t *testing.T) {
	for _, tt := range []struct {
		name      string
		smoothing float64
		key       bool
		want      float64
	}{
		{"mouse", 0.5, false, 80},
		{"keyboard", 0.5, true, 40},
		{"unfiltered", 0, false, 80},
		{"maximum", 1, false, 80},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := DefaultInputConfig()
			cfg.Smoothing = tt.smoothing
			c := NewInputController(cfg)
			at := time.Unix(1000, 0)
			c.SetMode(ToolPen, at)
			c.OnPointerMove(0, 0, at)
			if tt.key {
				c.OnKeyDown("Space", at)
			} else {
				c.OnMouseDown(at)
			}
			for i := 1; i <= 25; i++ {
				at = at.Add(8 * time.Millisecond)
				c.OnPointerMove(float64(i)*3.2, 0, at)
			}
			nib, _ := c.NibPosition()
			var end InputResult
			if tt.key {
				end, _ = c.OnKeyUp("Space", at)
			} else {
				end = c.OnMouseUp(at)
			}
			if math.Abs(end.Point.X-tt.want) > 1e-9 || math.Abs(nib.X-tt.want) > 1e-9 {
				t.Fatalf("target %.2f DIP, nib %.2f, saved %.2f, lost %.2f", tt.want, nib.X, end.Point.X, tt.want-end.Point.X)
			}
			if tt.key && (!end.NeedCursorWarp || end.WarpPos != nib) {
				t.Fatalf("warp %v should match true target %v", end.WarpPos, nib)
			}
		})
	}
}

func TestShortHookSurvivesImmediateLift(t *testing.T) {
	c := NewInputController(DefaultInputConfig())
	at := time.Unix(1000, 0)
	c.SetMode(ToolPen, at)
	c.OnPointerMove(0, 0, at)
	c.OnMouseDown(at)
	for i := 1; i <= 10; i++ {
		at = at.Add(8 * time.Millisecond)
		c.OnPointerMove(float64(i*2), 0, at)
	}
	at = at.Add(8 * time.Millisecond)
	c.OnPointerMove(20, 4, at)
	end := c.OnMouseUp(at)
	if end.Point.Vec2() != (Vec2{20, 4}) || end.Points[len(end.Points)-2].Vec2() != (Vec2{20, 0}) {
		t.Fatalf("hook should go from (20,0) to (20,4), got %v -> %v", end.Points[len(end.Points)-2].Vec2(), end.Point.Vec2())
	}
}
