package touchpad

import "math"

// Rect defines a logical screen rectangle in DIP coordinates.
type Rect struct {
	X float64
	Y float64
	W float64
	H float64
}

// Empty reports whether the rectangle has non-positive or non-finite area.
func (r Rect) Empty() bool {
	return math.IsNaN(r.W) || math.IsNaN(r.H) || math.IsInf(r.W, 0) || math.IsInf(r.H, 0) || r.W <= 0 || r.H <= 0
}

// Mapper converts normalized touchpad coordinates [0, 1] x [0, 1] into target
// screen/canvas/ZoomBox coordinates with optional aspect-ratio preservation
// so circles drawn on the physical touchpad remain round circles on screen.
type Mapper struct {
	Target         MappingTarget
	PreserveAspect bool
	DeviceAspect   float64 // Touchpad width/height ratio; <= 0 defaults to DefaultTouchpadAspect (16:10).
}

// NewMapper builds a Mapper initialized from the target mode, aspect setting,
// and detected DeviceInfo (physical or logical aspect ratio, defaulting to 16:10).
func NewMapper(target MappingTarget, preserveAspect bool, info DeviceInfo) Mapper {
	return Mapper{
		Target:         target,
		PreserveAspect: preserveAspect,
		DeviceAspect:   info.AspectRatio(),
	}
}

// EffectiveAspect returns the sanitized touchpad aspect ratio used for mapping.
func (m Mapper) EffectiveAspect() float64 {
	if math.IsNaN(m.DeviceAspect) || math.IsInf(m.DeviceAspect, 0) || m.DeviceAspect <= 0 {
		return DefaultTouchpadAspect
	}
	return clampAspect(m.DeviceAspect)
}

// ActiveRect returns the sub-rectangle inside targetRect onto which the touchpad
// surface maps. When PreserveAspect is false, this equals targetRect.
// When PreserveAspect is true, it returns the largest centered rectangle inside
// targetRect matching EffectiveAspect() so X and Y scales are 1:1.
func (m Mapper) ActiveRect(targetRect Rect) Rect {
	if targetRect.Empty() {
		return Rect{X: targetRect.X, Y: targetRect.Y}
	}
	if !m.PreserveAspect {
		return targetRect
	}

	padAspect := m.EffectiveAspect()
	rectAspect := targetRect.W / targetRect.H

	var mappedW, mappedH float64
	if rectAspect > padAspect {
		// Target is wider than touchpad: fit height, center horizontally.
		mappedH = targetRect.H
		mappedW = mappedH * padAspect
	} else {
		// Target is taller/narrower than touchpad: fit width, center vertically.
		mappedW = targetRect.W
		mappedH = mappedW / padAspect
	}

	return Rect{
		X: targetRect.X + (targetRect.W-mappedW)*0.5,
		Y: targetRect.Y + (targetRect.H-mappedH)*0.5,
		W: mappedW,
		H: mappedH,
	}
}

// Map projects a normalized touchpad coordinate (normX, normY) into targetRect.
// normX and normY are strictly clamped to [0.0, 1.0].
func (m Mapper) Map(normX, normY float64, targetRect Rect) (x, y float64) {
	nx := ClampNorm(normX)
	ny := ClampNorm(normY)
	ar := m.ActiveRect(targetRect)
	return ar.X + nx*ar.W, ar.Y + ny*ar.H
}

// MapRect projects (normX, normY) into an explicit rect (x, y, w, h).
func (m Mapper) MapRect(normX, normY, rectX, rectY, rectW, rectH float64) (x, y float64) {
	return m.Map(normX, normY, Rect{X: rectX, Y: rectY, W: rectW, H: rectH})
}

// ResolveTargetRect selects the ZoomBox rectangle when Target == MapToZoomBox
// and the ZoomBox is open with a non-empty rect; otherwise falls back to canvasRect.
func (m Mapper) ResolveTargetRect(canvasRect Rect, zoomBoxRect Rect, zoomBoxOpen bool) (Rect, MappingTarget) {
	if m.Target == MapToZoomBox && zoomBoxOpen && !zoomBoxRect.Empty() {
		return zoomBoxRect, MapToZoomBox
	}
	return canvasRect, MapToCanvas
}

// MapToTarget resolves whether to target the ZoomBox or the main canvas and maps
// (normX, normY) into the resolved rectangle, returning both mapped coordinates
// and the effective MappingTarget used.
func (m Mapper) MapToTarget(normX, normY float64, canvasRect Rect, zoomBoxRect Rect, zoomBoxOpen bool) (x, y float64, resolved MappingTarget) {
	rect, resolved := m.ResolveTargetRect(canvasRect, zoomBoxRect, zoomBoxOpen)
	x, y = m.Map(normX, normY, rect)
	return x, y, resolved
}
