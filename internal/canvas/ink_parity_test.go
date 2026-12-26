package canvas

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
)

func TestZoomPendingScaleChangePreservesInk(t *testing.T) {
	for _, scales := range [][2]float64{{4, 1.5}, {1.5, 4}} {
		z := NewZoomBox(ZoomBoxConfig{Scale: scales[0]})
		z.SetOpen(true)
		z.SetAnchor(100, 100)
		end := writeZoomStroke(z, 20, 30, 150, 45, time.Unix(1010, 0))
		before := z.PreviewCanvasStrokes()[0]
		z.SetScale(scales[1])
		after := z.Commit(end)[0]
		if math.Abs(after.Style.BaseWidth-ink.DefaultPenWidth) > 1e-9 || before.Bounds != after.Bounds {
			t.Errorf("%.1f× → %.1f× changed width %.2f → %.2f DIP or moved ink %v → %v", scales[0], scales[1], before.Style.BaseWidth, after.Style.BaseWidth, before.Bounds, after.Bounds)
		}
	}
}

func TestPadAndMainDrawSameDocumentStroke(t *testing.T) {
	for _, scale := range []float64{1.5, 2.5, 4} {
		for _, ligature := range []bool{false, true} {
			t.Run(fmt.Sprintf("scale%g/ligature%t", scale, ligature), func(t *testing.T) {
				cfg := Config{Mode: ink.ToolPen, ZoomScale: scale, Thinning: 0.8, Smoothing: 0.5, LigatureMode: ligature, PredictionEnabled: boolPtr(false)}
				c := NewController(cfg)
				z := NewController(cfg).ZoomBox()
				z.SetOpen(true)
				z.SetAnchor(0, 0)
				at := time.Unix(1010, 0)
				send := func(k ui.PointerEventKind, x, y float64) {
					c.HandlePointerAt(k, x, y, 0, at)
					z.HandlePointerAt(k, x*scale, y*scale, 0, at)
					at = at.Add(8 * time.Millisecond)
				}
				send(ui.PointerPress, 5, 12)
				for i := 1; i <= 25; i++ {
					send(ui.PointerMove, 5+3.2*float64(i), 12)
				}
				send(ui.PointerMove, 85, 16)
				send(ui.PointerRelease, 85, 16)
				main := c.Document().Strokes()[0]
				pad := z.PreviewCanvasStrokes()[0]
				commit := z.Commit(at)[0]
				for _, st := range []*ink.Stroke{main, pad, commit} {
					if tip := st.Points[len(st.Points)-1].Vec2(); tip.Dist(ink.Vec2{X: 85, Y: 16}) > 1e-8 {
						t.Errorf("lost short hook: tip %v", tip)
					}
					if len(st.Outline) != len(main.Outline) {
						t.Fatalf("outline vertex count %d, want %d", len(st.Outline), len(main.Outline))
					}
					for j, p := range st.Outline {
						q := main.Outline[j]
						if math.Hypot(p[0]-q[0], p[1]-q[1]) > 1e-7 {
							t.Fatalf("vertex %d differs: %v vs %v", j, p, q)
						}
					}
				}
			})
		}
	}
}

// Exercise the original API used by standalone width and pressure
// comparisons. The live pad does not call these compatibility helpers.
func TestProjectedStyleKeepsTheOriginalScale(t *testing.T) {
	for _, scale := range []float64{1.5, 2.5, 4} {
		z := NewZoomBox(ZoomBoxConfig{Scale: scale})
		z.SetAnchor(0, 0)
		var document, screen []ink.RawPoint
		threeBars(func(_ ui.PointerEventKind, x, y float64, _ int, at time.Time) {
			document = append(document, ink.RawPoint{X: x, Y: y, T: at})
			screen = append(screen, ink.RawPoint{X: x * scale, Y: y * scale, T: at})
		}, 1, true)
		for _, kind := range []string{"pen", "cursive", "continuous"} {
			z.SetScale(scale)
			style := ink.DefaultPenStyle()
			style.Thinning = 0.8
			style.LigatureEnabled = kind == "cursive"
			style.Continuous = kind == "continuous"
			base := ink.BuildStroke(document, style, nil)
			localStyle := z.ZoomStyle(style)
			local := ink.BuildStroke(screen, localStyle, nil)
			z.SetScale(5.5 - scale)
			mapped := z.ScaleStrokeToCanvas(local)
			if math.Abs(mapped.Style.BaseWidth-3.5) > 1e-8 || mapped.Style.ViewScale != 0 ||
				len(mapped.SubStrokes) != len(base.SubStrokes) || len(mapped.Transfers) != len(base.Transfers) {
				t.Fatalf("%s, %gx: style or classification changed", kind, scale)
			}
			same := func(a, b [][2]float64, projection float64) {
				t.Helper()
				if len(a) != len(b) {
					t.Fatalf("%s, %gx: %d vs %d vertices", kind, scale, len(a), len(b))
				}
				for i, p := range a {
					if math.Hypot(p[0]-b[i][0]/projection, p[1]-b[i][1]/projection) > 1e-7 {
						t.Fatalf("%s, %gx: vertex %d changed: %v vs %v", kind, scale, i, p, b[i])
					}
				}
			}
			same(base.Outline, mapped.Outline, 1)
			for i, seg := range base.SubStrokes {
				same(seg.Outline, mapped.SubStrokes[i].Outline, 1)
				if seg.AlphaScale != mapped.SubStrokes[i].AlphaScale {
					t.Fatal("alpha changed")
				}
			}
			if kind == "pen" {
				same(base.Outline, ink.GenerateStrokeOutline(screen, localStyle), scale)
			}
			if kind == "cursive" {
				cfg := ink.DefaultLigatureConfig()
				cfg.Enabled = true
				outline, segs := ink.GenerateLigatureSubStrokes(screen, localStyle, cfg, true)
				same(base.Outline, outline, scale)
				if len(segs) != len(base.SubStrokes) {
					t.Fatal("drawing projected ligatures changed classification")
				}
				for i, seg := range base.SubStrokes {
					same(seg.Outline, segs[i].Outline, scale)
				}
			}
		}
	}
}
