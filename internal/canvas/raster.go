package canvas

import (
	"image"
	"math"

	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
)

// polygonRasterizer rasterizes filled multi-contour polygons (both NonZero and
// EvenOdd fill rules) directly into a premultiplied *image.RGBA buffer using
// exact signed-area scanline coverage accumulation (the same analytical
// anti-aliasing algorithm used by MyGo's internal/vec).
//
// Rasterizing persistent Static Layer strokes directly into a physical-pixel
// *image.RGBA and uploading it through a persistent *ui.Bitmap completely
// bypasses MyGo's shared MaskAtlas, eliminating atlas-full retry drops,
// Scene.Own 4096px ceiling failures, and HiDPI 1x transform blurriness.
type polygonRasterizer struct {
	w, h int
	acc  []float32
}

func (z *polygonRasterizer) reset(w, h int) {
	z.w, z.h = w, h
	n := w * h
	if cap(z.acc) < n {
		z.acc = make([]float32, n)
	} else {
		z.acc = z.acc[:n]
		clear(z.acc)
	}
}

// rasterizeStroke composites a single ink.Stroke directly onto dst (a
// premultiplied RGBA backing buffer of physical pixels) scaled by dpiScale.
// Only pixels within the stroke's tight physical bounding box are touched.
// Winding rule is selected by st.UsesEvenOdd() so hollow snapped rings use
// EvenOdd while solid strokes and ToolText handwritten glyphs use NonZero
// (preventing white holes at overlapping CJK stroke crossings).
func (z *polygonRasterizer) rasterizeStroke(dst *image.RGBA, st *ink.Stroke, dpiScale float64, alphaMul float64) {
	if dst == nil || st == nil || alphaMul <= 0 {
		return
	}
	if len(st.SubStrokes) > 0 {
		rgba := st.Style.EffectiveColor()
		for _, seg := range st.SubStrokes {
			if len(seg.Outline) < 3 || seg.AlphaScale <= 0 {
				continue
			}
			z.rasterizeContours(dst, [][][2]float64{seg.Outline}, rgba, dpiScale, alphaMul*clampFloat(seg.AlphaScale, 0, 1), false, 0, 0)
		}
		return
	}
	subpaths := st.Subpaths()
	if len(subpaths) == 0 {
		return
	}
	z.rasterizeContours(dst, subpaths, st.Style.EffectiveColor(), dpiScale, alphaMul, st.UsesEvenOdd(), 0, 0)
}

// rasterizeContours composites closed polygon contours directly onto dst (a
// premultiplied RGBA buffer of physical pixels) scaled by dpiScale, with
// logical origin (originX, originY) mapped to dst pixel (0, 0).
func (z *polygonRasterizer) rasterizeContours(
	dst *image.RGBA,
	subpaths [][][2]float64,
	rgba uint32,
	dpiScale float64,
	alphaMul float64,
	evenOdd bool,
	originX, originY float64,
) {
	if dst == nil || len(subpaths) == 0 || alphaMul <= 0 {
		return
	}
	if dpiScale <= 0 {
		dpiScale = 1.0
	}

	bounds := dst.Bounds()
	dstW := bounds.Dx()
	dstH := bounds.Dy()
	if dstW <= 0 || dstH <= 0 {
		return
	}

	// Compute tight physical-pixel bounding box across all valid contours.
	minX := math.Inf(1)
	minY := math.Inf(1)
	maxX := math.Inf(-1)
	maxY := math.Inf(-1)
	validContours := 0
	for _, pts := range subpaths {
		if len(pts) < 3 {
			continue
		}
		validContours++
		for _, pt := range pts {
			if math.IsNaN(pt[0]) || math.IsInf(pt[0], 0) || math.IsNaN(pt[1]) || math.IsInf(pt[1], 0) {
				continue
			}
			px := (pt[0] - originX) * dpiScale
			py := (pt[1] - originY) * dpiScale
			if px < minX {
				minX = px
			}
			if px > maxX {
				maxX = px
			}
			if py < minY {
				minY = py
			}
			if py > maxY {
				maxY = py
			}
		}
	}
	if validContours == 0 || math.IsInf(minX, 1) || math.IsInf(maxX, -1) {
		return
	}

	x0 := int(math.Floor(minX)) - 1
	y0 := int(math.Floor(minY)) - 1
	x1 := int(math.Ceil(maxX)) + 1
	y1 := int(math.Ceil(maxY)) + 1

	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > dstW {
		x1 = dstW
	}
	if y1 > dstH {
		y1 = dstH
	}
	bw := x1 - x0
	bh := y1 - y0
	if bw <= 0 || bh <= 0 {
		return
	}

	// Allocate/reset signed-area accumulator for the clipped bounding box.
	// Note: edges to the left of x0 still contribute winding at column 0 via
	// addCoverage clamping x < 0 to index 0, so horizontal clipping is exact!
	z.reset(bw, bh)
	ox := float32(x0)
	oy := float32(y0)
	s := float32(dpiScale)

	for _, pts := range subpaths {
		if len(pts) < 3 {
			continue
		}
		firstX := float32(pts[0][0]-originX)*s - ox
		firstY := float32(pts[0][1]-originY)*s - oy
		prevX, prevY := firstX, firstY
		for i := 1; i < len(pts); i++ {
			nx := float32(pts[i][0]-originX)*s - ox
			ny := float32(pts[i][1]-originY)*s - oy
			if !isFinite32(nx) || !isFinite32(ny) {
				continue
			}
			z.addEdge(prevX, prevY, nx, ny)
			prevX, prevY = nx, ny
		}
		if isFinite32(firstX) && isFinite32(firstY) {
			z.addEdge(prevX, prevY, firstX, firstY)
		}
	}

	// Composite premultiplied SrcOver directly into dst.
	r8, g8, b8, a8 := ink.UnpackRGBA(rgba)
	baseAlpha := (float32(a8) / 255.0) * float32(clampFloat(alphaMul, 0, 1))
	if baseAlpha <= 0 {
		return
	}
	srcR := float32(r8) / 255.0
	srcG := float32(g8) / 255.0
	srcB := float32(b8) / 255.0

	for rowIdx := 0; rowIdx < bh; rowIdx++ {
		var acc float32
		accRow := z.acc[rowIdx*bw : (rowIdx+1)*bw]
		dstOff := (y0+rowIdx)*dst.Stride + x0*4
		for colIdx, delta := range accRow {
			acc += delta
			cov := acc
			if cov < 0 {
				cov = -cov
			}
			if evenOdd {
				cov -= 2 * float32(int(cov*0.5))
				if cov > 1 {
					cov = 2 - cov
				}
			} else if cov > 1 {
				cov = 1
			}
			if cov <= 1e-4 {
				continue
			}

			sa := baseAlpha * cov
			if sa <= 1e-4 {
				continue
			}
			p := dstOff + colIdx*4
			if sa >= 1.0-1e-4 {
				// Fast opaque overwrite.
				dst.Pix[p+0] = r8
				dst.Pix[p+1] = g8
				dst.Pix[p+2] = b8
				dst.Pix[p+3] = 255
				continue
			}

			sr := srcR * sa
			sg := srcG * sa
			sb := srcB * sa
			invSA := 1.0 - sa

			dr := float32(dst.Pix[p+0]) * (1.0 / 255.0)
			dg := float32(dst.Pix[p+1]) * (1.0 / 255.0)
			db := float32(dst.Pix[p+2]) * (1.0 / 255.0)
			da := float32(dst.Pix[p+3]) * (1.0 / 255.0)

			outA := sa + da*invSA
			outR := sr + dr*invSA
			outG := sg + dg*invSA
			outB := sb + db*invSA

			// Maintain strict premultiplied RGBA invariant (R,G,B <= A <= 1).
			if outA > 1 {
				outA = 1
			}
			if outR > outA {
				outR = outA
			}
			if outG > outA {
				outG = outA
			}
			if outB > outA {
				outB = outA
			}

			dst.Pix[p+0] = uint8(outR*255.0 + 0.5)
			dst.Pix[p+1] = uint8(outG*255.0 + 0.5)
			dst.Pix[p+2] = uint8(outB*255.0 + 0.5)
			dst.Pix[p+3] = uint8(outA*255.0 + 0.5)
		}
	}
}

func (z *polygonRasterizer) addEdge(ax, ay, bx, by float32) {
	dir := float32(1)
	if ay > by {
		dir = -1
		ax, ay, bx, by = bx, by, ax, ay
	}
	if by-ay <= 0 || by <= 0 || ay >= float32(z.h) {
		return
	}
	dxdy := (bx - ax) / (by - ay)
	x := ax
	y0 := int(math.Floor(float64(ay)))
	y1 := int(math.Ceil(float64(by)))
	if y0 < 0 {
		x += dxdy * (0 - ay)
		ay = 0
		y0 = 0
	}
	if y1 > z.h {
		y1 = z.h
	}
	w := z.w
	for y := y0; y < y1; y++ {
		fy := float32(y)
		top := fy
		if ay > top {
			top = ay
		}
		bot := fy + 1
		if by < bot {
			bot = by
		}
		dy := bot - top
		if dy <= 0 {
			continue
		}
		xNext := x + dy*dxdy
		d := dy * dir
		row := z.acc[y*w : (y+1)*w]
		x0, x1 := x, xNext
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		x0i := int(math.Floor(float64(x0)))
		x0f := float32(x0i)
		x1i := int(math.Ceil(float64(x1)))
		x1c := float32(x1i)
		if x1i <= x0i+1 {
			xmf := 0.5*(x+xNext) - x0f
			addCoverage(row, x0i, d-d*xmf)
			addCoverage(row, x0i+1, d*xmf)
		} else {
			s := 1.0 / (x1 - x0)
			x0fr := x0 - x0f
			omx := 1.0 - x0fr
			a0 := 0.5 * s * omx * omx
			x1fr := x1 - x1c + 1.0
			am := 0.5 * s * x1fr * x1fr
			addCoverage(row, x0i, d*a0)
			if x1i == x0i+2 {
				addCoverage(row, x0i+1, d*(1.0-a0-am))
			} else {
				a1 := s * (1.5 - x0fr)
				addCoverage(row, x0i+1, d*(a1-a0))
				for xi := x0i + 2; xi < x1i-1; xi++ {
					addCoverage(row, xi, d*s)
				}
				a2 := a1 + s*float32(x1i-x0i-3)
				addCoverage(row, x1i-1, d*(1.0-a2-am))
			}
			addCoverage(row, x1i, d*am)
		}
		x = xNext
	}
}

func addCoverage(row []float32, x int, v float32) {
	if x < 0 {
		x = 0
	}
	if x < len(row) {
		row[x] += v
	}
}

func isFinite32(v float32) bool {
	f := float64(v)
	return !math.IsNaN(f) && !math.IsInf(f, 0)
}
