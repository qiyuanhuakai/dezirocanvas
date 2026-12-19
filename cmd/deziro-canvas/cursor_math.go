package main

import "math"

const standardDPI = 96

// dpiFromScale converts a display scale factor (e.g. 1.0, 1.25, 1.5, 2.0) to
// Windows DPI (e.g. 96, 120, 144, 192), defaulting to 96 for invalid inputs.
func dpiFromScale(scale float64) int {
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
		return standardDPI
	}
	dpi := int(math.Round(scale * standardDPI))
	if dpi <= 0 {
		return standardDPI
	}
	return dpi
}

// canvasDIPToClientPixels converts logical canvas DIPs (canvasX, canvasY) to
// physical client pixels at dpi, forming the exact inverse of MyGo's Windows
// surface.toDIP (float64(px) * 96 / float64(dpi)).
func canvasDIPToClientPixels(canvasX, canvasY float64, dpi int) (int32, int32) {
	if dpi <= 0 {
		dpi = standardDPI
	}
	scale := float64(dpi) / float64(standardDPI)
	return int32(math.Round(canvasX * scale)), int32(math.Round(canvasY * scale))
}

// clampClientPixels clamps physical client pixel coordinates to [minX..maxX] x [minY..maxY].
func clampClientPixels(px, py, minX, minY, maxX, maxY int32) (int32, int32) {
	if px < minX {
		px = minX
	} else if px > maxX {
		px = maxX
	}
	if py < minY {
		py = minY
	} else if py > maxY {
		py = maxY
	}
	return px, py
}
