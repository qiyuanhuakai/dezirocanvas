package ink

import (
	"math"
	"sync"
	"time"
)

// DefaultLaserFadeDuration is the fade-out duration for laser pointer strokes
// after pen-up (Spec Section 6.3: 1.5s smooth auto-fade).
const DefaultLaserFadeDuration = 1500 * time.Millisecond

const (
	// DefaultPenWidth is the default logical stroke width (px) for crisp PPT writing.
	DefaultPenWidth = 3.5
	// DefaultPenThinning is the default gentle velocity-to-width thinning factor.
	DefaultPenThinning = 0.25
	// MinThinning and MaxThinning bound the configurable velocity-to-width thinning slider.
	MinThinning = 0.0
	MaxThinning = 0.8
)

// ClampThinning clamps a velocity-to-width thinning factor to [MinThinning, MaxThinning].
func ClampThinning(v float64) float64 {
	return clamp(v, MinThinning, MaxThinning)
}

// RawPoint represents a timestamped 2D input sample in logical canvas pixels.
type RawPoint struct {
	X, Y float64
	T    time.Time
	// Pressure is the normalized virtual pressure measured at capture.
	// Zero denotes an unmeasured sample (e.g. imported geometry).
	Pressure float64
}

// StrokeInput retains the device samples separately from the exact virtual
// targets and the final rendered centerline. Down/up times are independent of
// move delivery: a keyboard press can precede the first pointer coordinate.
type StrokeInput struct {
	RawPoints    []RawPoint   // original view-local coordinates, never transformed
	MouseDeltas  []MouseDelta // device reports when raw mouse input is in use
	MouseGain    float64      // view DIPs per raw count, zero for pointer input
	Targets      []RawPoint   // unfiltered positions in document DIPs, with pressure
	DownAt, UpAt time.Time
	Scale        float64 // view DIPs per document DIP at pen down
	Gain         float64 // virtual movement per pointer DIP, latched at pen down
}

func (in *StrokeInput) Clone() *StrokeInput {
	if in == nil {
		return nil
	}
	out := *in
	out.RawPoints = append([]RawPoint(nil), in.RawPoints...)
	out.MouseDeltas = append([]MouseDelta(nil), in.MouseDeltas...)
	out.Targets = append([]RawPoint(nil), in.Targets...)
	return &out
}

// Vec2 returns the spatial coordinates as a Vec2.
func (p RawPoint) Vec2() Vec2 {
	return Vec2{X: p.X, Y: p.Y}
}

// Vec2 is a 2D Euclidean vector in logical canvas coordinates.
type Vec2 struct {
	X, Y float64
}

func (v Vec2) Add(o Vec2) Vec2      { return Vec2{X: v.X + o.X, Y: v.Y + o.Y} }
func (v Vec2) Sub(o Vec2) Vec2      { return Vec2{X: v.X - o.X, Y: v.Y - o.Y} }
func (v Vec2) Scale(s float64) Vec2 { return Vec2{X: v.X * s, Y: v.Y * s} }
func (v Vec2) Dot(o Vec2) float64   { return v.X*o.X + v.Y*o.Y }
func (v Vec2) Cross(o Vec2) float64 { return v.X*o.Y - v.Y*o.X }
func (v Vec2) LenSq() float64       { return v.X*v.X + v.Y*v.Y }
func (v Vec2) Len() float64         { return math.Hypot(v.X, v.Y) }
func (v Vec2) DistSq(o Vec2) float64 {
	dx, dy := v.X-o.X, v.Y-o.Y
	return dx*dx + dy*dy
}
func (v Vec2) Dist(o Vec2) float64 { return math.Hypot(v.X-o.X, v.Y-o.Y) }

// Norm returns the unit vector in the same direction, or zero vector if length is ~0.
func (v Vec2) Norm() Vec2 {
	l := v.Len()
	if l <= 1e-12 {
		return Vec2{}
	}
	return Vec2{X: v.X / l, Y: v.Y / l}
}

// PerpLeft returns the vector rotated +90 degrees (-Y, X).
func (v Vec2) PerpLeft() Vec2 { return Vec2{X: -v.Y, Y: v.X} }

// PerpRight returns the vector rotated -90 degrees (Y, -X).
func (v Vec2) PerpRight() Vec2 { return Vec2{X: v.Y, Y: -v.X} }

// Lerp linearly interpolates between v (t=0) and o (t=1).
func (v Vec2) Lerp(o Vec2, t float64) Vec2 {
	return Vec2{
		X: v.X + (o.X-v.X)*t,
		Y: v.Y + (o.Y-v.Y)*t,
	}
}

// Angle returns the polar angle in radians in [-pi, pi].
func (v Vec2) Angle() float64 { return math.Atan2(v.Y, v.X) }

// ToArray converts the vector to a [2]float64 outline vertex.
func (v Vec2) ToArray() [2]float64 { return [2]float64{v.X, v.Y} }

// Rect is an axis-aligned 2D bounding rectangle.
// A Rect is considered empty when MinX > MaxX or MinY > MaxY.
type Rect struct {
	MinX, MinY, MaxX, MaxY float64
}

// EmptyRect returns a sentinel empty rectangle suitable for iterative IncludePoint calls.
func EmptyRect() Rect {
	return Rect{
		MinX: math.Inf(1),
		MinY: math.Inf(1),
		MaxX: math.Inf(-1),
		MaxY: math.Inf(-1),
	}
}

// IsEmpty reports whether the rectangle contains no area or points.
func (r Rect) IsEmpty() bool {
	return r.MinX > r.MaxX || r.MinY > r.MaxY || math.IsInf(r.MinX, 1) || math.IsInf(r.MaxX, -1)
}

// Width returns the horizontal extent (0 if empty).
func (r Rect) Width() float64 {
	if r.IsEmpty() {
		return 0
	}
	return r.MaxX - r.MinX
}

// Height returns the vertical extent (0 if empty).
func (r Rect) Height() float64 {
	if r.IsEmpty() {
		return 0
	}
	return r.MaxY - r.MinY
}

// Center returns the midpoint of the rectangle (zero Vec2 if empty).
func (r Rect) Center() Vec2 {
	if r.IsEmpty() {
		return Vec2{}
	}
	return Vec2{X: (r.MinX + r.MaxX) * 0.5, Y: (r.MinY + r.MaxY) * 0.5}
}

// Expand returns a rectangle grown outward by margin on all four sides.
func (r Rect) Expand(margin float64) Rect {
	if r.IsEmpty() {
		return r
	}
	return Rect{
		MinX: r.MinX - margin,
		MinY: r.MinY - margin,
		MaxX: r.MaxX + margin,
		MaxY: r.MaxY + margin,
	}
}

// IncludePoint returns the smallest rectangle containing both r and (x, y).
func (r Rect) IncludePoint(x, y float64) Rect {
	if r.IsEmpty() {
		return Rect{MinX: x, MinY: y, MaxX: x, MaxY: y}
	}
	if x < r.MinX {
		r.MinX = x
	}
	if x > r.MaxX {
		r.MaxX = x
	}
	if y < r.MinY {
		r.MinY = y
	}
	if y > r.MaxY {
		r.MaxY = y
	}
	return r
}

// Union returns the smallest rectangle containing both r and o.
func (r Rect) Union(o Rect) Rect {
	if r.IsEmpty() {
		return o
	}
	if o.IsEmpty() {
		return r
	}
	return Rect{
		MinX: math.Min(r.MinX, o.MinX),
		MinY: math.Min(r.MinY, o.MinY),
		MaxX: math.Max(r.MaxX, o.MaxX),
		MaxY: math.Max(r.MaxY, o.MaxY),
	}
}

// Contains reports whether (x, y) lies inside or on the boundary of r.
func (r Rect) Contains(x, y float64) bool {
	if r.IsEmpty() {
		return false
	}
	return x >= r.MinX && x <= r.MaxX && y >= r.MinY && y <= r.MaxY
}

// Intersects reports whether r and o overlap (including touching edges).
func (r Rect) Intersects(o Rect) bool {
	if r.IsEmpty() || o.IsEmpty() {
		return false
	}
	return r.MinX <= o.MaxX && r.MaxX >= o.MinX && r.MinY <= o.MaxY && r.MaxY >= o.MinY
}

// IntersectsCircle reports whether the closed disk centered at (cx, cy) with
// given radius overlaps r.
func (r Rect) IntersectsCircle(cx, cy, radius float64) bool {
	if r.IsEmpty() || radius < 0 {
		return false
	}
	nearestX := clamp(cx, r.MinX, r.MaxX)
	nearestY := clamp(cy, r.MinY, r.MaxY)
	dx := cx - nearestX
	dy := cy - nearestY
	return dx*dx+dy*dy <= radius*radius
}

// RectFromPoints computes the tight bounding box of a [][2]float64 polygon.
func RectFromPoints(pts [][2]float64) Rect {
	r := EmptyRect()
	for _, p := range pts {
		r = r.IncludePoint(p[0], p[1])
	}
	return r
}

// RectFromRawPoints computes the tight bounding box of a []RawPoint slice.
func RectFromRawPoints(pts []RawPoint) Rect {
	r := EmptyRect()
	for _, p := range pts {
		r = r.IncludePoint(p.X, p.Y)
	}
	return r
}

// ToolMode identifies the active whiteboard interaction mode.
type ToolMode int

const (
	ToolPassThrough ToolMode = iota
	ToolPen
	ToolHighlighter
	ToolLaser
	ToolEraser
	ToolText
)

// String returns a human-readable identifier for the tool mode.
func (m ToolMode) String() string {
	switch m {
	case ToolPassThrough:
		return "PassThrough"
	case ToolPen:
		return "Pen"
	case ToolHighlighter:
		return "Highlighter"
	case ToolLaser:
		return "Laser"
	case ToolEraser:
		return "Eraser"
	case ToolText:
		return "text"
	default:
		return "Unknown"
	}
}

// IsDrawingTool reports whether the tool produces freehand/vector ink strokes.
func (m ToolMode) IsDrawingTool() bool {
	return m == ToolPen || m == ToolHighlighter || m == ToolLaser
}

// IsTextTool reports whether the tool is the handwritten text quick-type mode.
func (m ToolMode) IsTextTool() bool {
	return m == ToolText
}

// Color packing helpers.
// StrokeStyle.Color is packed as 0xRRGGBBAA (big-endian RGBA):
//
//	bits 24..31 = Red   (0..255)
//	bits 16..23 = Green (0..255)
//	bits  8..15 = Blue  (0..255)
//	bits  0..7  = Alpha (0..255)
//
// Use RGBA/RGB to construct colors and UnpackRGBA/ToARGB to convert for renderers.

// RGBA packs 8-bit channels into 0xRRGGBBAA.
func RGBA(r, g, b, a uint8) uint32 {
	return uint32(r)<<24 | uint32(g)<<16 | uint32(b)<<8 | uint32(a)
}

// PackRGBA is an alias for RGBA packing 8-bit channels into 0xRRGGBBAA.
func PackRGBA(r, g, b, a uint8) uint32 {
	return RGBA(r, g, b, a)
}

// RGB packs an opaque color (alpha = 255) into 0xRRGGBBFF.
func RGB(r, g, b uint8) uint32 {
	return RGBA(r, g, b, 0xFF)
}

// UnpackRGBA extracts 8-bit R, G, B, A channels from a 0xRRGGBBAA value.
func UnpackRGBA(c uint32) (r, g, b, a uint8) {
	return uint8(c >> 24), uint8(c >> 16), uint8(c >> 8), uint8(c)
}

// WithAlpha returns c with its alpha byte replaced by a.
func WithAlpha(c uint32, a uint8) uint32 {
	return (c & 0xFFFFFF00) | uint32(a)
}

// WithOpacity scales the alpha channel of c by opacity in [0, 1].
func WithOpacity(c uint32, opacity float64) uint32 {
	r, g, b, a := UnpackRGBA(c)
	scaled := math.Round(float64(a) * clamp(opacity, 0, 1))
	return RGBA(r, g, b, uint8(clamp(scaled, 0, 255)))
}

// ToARGB converts 0xRRGGBBAA to 0xAARRGGBB.
func ToARGB(rgba uint32) uint32 {
	r, g, b, a := UnpackRGBA(rgba)
	return uint32(a)<<24 | uint32(r)<<16 | uint32(g)<<8 | uint32(b)
}

// FromARGB converts 0xAARRGGBB to 0xRRGGBBAA.
func FromARGB(argb uint32) uint32 {
	a := uint8(argb >> 24)
	r := uint8(argb >> 16)
	g := uint8(argb >> 8)
	b := uint8(argb)
	return RGBA(r, g, b, a)
}

// StrokeStyle configures stroke visual appearance and kinematic brush response.
type StrokeStyle struct {
	// Color is packed as 0xRRGGBBAA (see RGBA / UnpackRGBA).
	Color uint32
	// ViewScale is set only by the compatibility API for constructing
	// strokes from already-magnified coordinates. Normal input stays in
	// document units and leaves this field zero.
	ViewScale float64
	// BaseWidth is the nominal stroke diameter in logical pixels.
	BaseWidth float64
	// Thinning controls velocity-to-width sensitivity in [MinThinning, MaxThinning] ([0.0, 0.8]).
	// 0 produces uniform width; higher values make fast strokes thinner and
	// slow/dwell strokes thicker.
	Thinning float64
	// Smoothing controls bounded centerline correction. Zero is exact.
	Smoothing float64
	// SpringEnabled opts into bounded spring motion instead of local smoothing.
	SpringEnabled bool
	// BeautifyEnabled preserves the release-time choice across gap edits.
	BeautifyEnabled bool
	// StartTaper is the distance in logical pixels over which the stroke ramps up at start.
	StartTaper float64
	// EndTaper is the distance in logical pixels over which the stroke tapers to a tip at end.
	EndTaper float64
	// Mode selects the tool rendering behavior (Pen, Highlighter, Laser).
	Mode ToolMode
	// Opacity multiplies the color alpha in [0, 1]. If <= 0, EffectiveOpacity
	// falls back to a sensible default (0.35 for Highlighter, 1.0 otherwise).
	Opacity float64
	// LigatureEnabled opts in to Continuous Chinese Cursive Ligature Mode
	// ("中文一笔连写 + 自动游丝"), dynamically thinning and fading high-speed
	// inter-stroke jumps into translucent silk-thread ligatures without breaking
	// the stroke. Default is false.
	LigatureEnabled bool
	// Continuous separates transfers during a single press. It takes
	// precedence over the older purely kinematic ligature effect.
	Continuous bool
	// ManualTransfers keeps all ink until the writer designates a move.
	ManualTransfers bool
}

// DefaultPenStyle returns a balanced, crisp calligraphic pen preset for presentation writing.
func DefaultPenStyle() StrokeStyle {
	return StrokeStyle{
		Color:      RGB(0xE6, 0x39, 0x46), // high-contrast vermilion red
		BaseWidth:  DefaultPenWidth,
		Thinning:   DefaultPenThinning,
		Smoothing:  0.5,
		StartTaper: 8.0,
		EndTaper:   16.0,
		Mode:       ToolPen,
		Opacity:    1.0,
	}
}

// DefaultHighlighterStyle returns a translucent, uniform-width highlighter preset.
func DefaultHighlighterStyle() StrokeStyle {
	return StrokeStyle{
		Color:      RGB(0xFF, 0xD6, 0x0A), // bright presentation yellow
		BaseWidth:  20.0,
		Thinning:   0.0,
		Smoothing:  0.45,
		StartTaper: 0.0,
		EndTaper:   0.0,
		Mode:       ToolHighlighter,
		Opacity:    0.35,
	}
}

// DefaultLaserStyle returns a bright red auto-fading laser pointer preset.
func DefaultLaserStyle() StrokeStyle {
	return StrokeStyle{
		Color:      RGB(0xFF, 0x2A, 0x55),
		BaseWidth:  4.0,
		Thinning:   0.20,
		Smoothing:  0.4,
		StartTaper: 5.0,
		EndTaper:   14.0,
		Mode:       ToolLaser,
		Opacity:    0.95,
	}
}

// EffectiveOpacity returns the clamped opacity in [0, 1], supplying mode defaults
// if Opacity was left unset (<= 0).
func (s StrokeStyle) EffectiveOpacity() float64 {
	if s.Opacity <= 0 {
		if s.Mode == ToolHighlighter {
			return 0.35
		}
		return 1.0
	}
	return clamp(s.Opacity, 0, 1)
}

// EffectiveColor returns Color with EffectiveOpacity applied to its alpha channel.
func (s StrokeStyle) EffectiveColor() uint32 {
	return WithOpacity(s.Color, s.EffectiveOpacity())
}

// ShapeKind identifies a recognized vector primitive from dwell shape snapping.
type ShapeKind int

const (
	ShapeNone ShapeKind = iota
	ShapeLine
	ShapeArrow
	ShapeRect
	ShapeEllipse
)

// String returns the canonical name of the shape kind.
func (k ShapeKind) String() string {
	switch k {
	case ShapeLine:
		return "Line"
	case ShapeArrow:
		return "Arrow"
	case ShapeRect:
		return "Rect"
	case ShapeEllipse:
		return "Ellipse"
	default:
		return "None"
	}
}

// SnappedShape holds canonical geometry for a stroke snapped via dwell recognition.
type SnappedShape struct {
	Kind       ShapeKind
	Start, End Vec2    // endpoints for ShapeLine / ShapeArrow
	Center     Vec2    // center for ShapeEllipse / ShapeRect
	RadiusX    float64 // horizontal semi-axis for ShapeEllipse
	RadiusY    float64 // vertical semi-axis for ShapeEllipse
	Rect       Rect    // axis-aligned frame for ShapeRect / bounding box
	Vertices   []Vec2  // canonical polyline/polygon control vertices
	ArrowHead  [3]Vec2 // [leftBarb, tip, rightBarb] for ShapeArrow
	Confidence float64 // recognition quality score in [0, 1]
}

// Clone returns a deep copy of the SnappedShape.
func (s *SnappedShape) Clone() *SnappedShape {
	if s == nil {
		return nil
	}
	cp := *s
	if len(s.Vertices) > 0 {
		cp.Vertices = make([]Vec2, len(s.Vertices))
		copy(cp.Vertices, s.Vertices)
	}
	return &cp
}

// TextAnnotation holds metadata for a handwritten vector text annotation
// created via BuildTextStroke (Style.Mode == ToolText).
type TextAnnotation struct {
	Content  string
	AnchorX  float64
	AnchorY  float64
	FontSize float64
	Seed     uint64
}

// Clone returns a deep copy of the TextAnnotation.
func (a *TextAnnotation) Clone() *TextAnnotation {
	if a == nil {
		return nil
	}
	cp := *a
	return &cp
}

// StrokeSegment represents a contiguous polygon slice of a continuous stroke
// with its own opacity multiplier (e.g. silk-thread cursive ligatures smoothly
// interpolating between solid writing ink at 1.0 and hair-thin ligature ink at 0.25).
type StrokeSegment struct {
	Outline    [][2]float64
	AlphaScale float64
}

// Stroke represents a single pen, highlighter, laser, or handwritten text
// annotation with cached vector outline/contours and bounding box for fast
// GPU baking and whole-stroke eraser hit-testing.
type Stroke struct {
	ID           uint64
	Input        *StrokeInput // nil for constructed geometry and typed text
	Points       []RawPoint   // centerline, unfiltered when indexing continuous writing runs
	Style        StrokeStyle
	Outline      [][2]float64
	Contours     [][][2]float64  // optional multi-subpath contours (e.g. hollow snapped shapes, handwritten text glyphs)
	Straightened bool            // user-requested, reversible near-axis correction
	Transfers    []Transfer      // reversible candidate pen lifts within a continuous gesture
	SubStrokes   []StrokeSegment // optional variable-alpha polygon slices (e.g. cursive silk-thread ligatures)
	Bounds       Rect
	CreatedAt    time.Time
	FinishedAt   time.Time
	SnappedShape *SnappedShape
	Text         *TextAnnotation
}

// BuildTextStroke constructs a persistent handwritten text annotation stroke
// (Style.Mode == ToolText) from flattened closed glyph contours.
// Contours are deep-copied, Bounds are derived from contours when empty, and
// CreatedAt/FinishedAt are populated. Text strokes always fill with NonZero
// winding (UsesEvenOdd() == false) so overlapping Chinese glyph strokes never
// punch holes at stroke crossings.
func BuildTextStroke(contours [][][2]float64, bounds Rect, style StrokeStyle, meta *TextAnnotation) *Stroke {
	now := time.Now()
	style.Mode = ToolText
	if style.Color == 0 {
		style.Color = DefaultPenStyle().Color
	}
	if style.Opacity <= 0 {
		style.Opacity = 1.0
	}

	copied := make([][][2]float64, 0, len(contours))
	computed := EmptyRect()
	for _, c := range contours {
		if len(c) == 0 {
			continue
		}
		cc := make([][2]float64, len(c))
		for i, pt := range c {
			cc[i] = pt
			if isFinite(pt[0]) && isFinite(pt[1]) {
				computed = computed.IncludePoint(pt[0], pt[1])
			}
		}
		copied = append(copied, cc)
	}

	if bounds.IsEmpty() || (bounds == (Rect{}) && !computed.IsEmpty()) {
		bounds = computed
	}

	return &Stroke{
		Style:      style,
		Contours:   copied,
		Bounds:     bounds,
		CreatedAt:  now,
		FinishedAt: now,
		Text:       meta.Clone(),
	}
}

// UsesEvenOdd reports whether the stroke's multi-contour fill requires the
// EvenOdd winding rule (hollow snapped Rect/Ellipse rings). Handwritten text
// annotations (ToolText) and solid strokes MUST use NonZero winding so
// overlapping glyph strokes in Chinese fonts (e.g. LXGW WenKai) never punch
// white holes at stroke crossings.
func (s *Stroke) UsesEvenOdd() bool {
	if s == nil || s.Style.Mode == ToolText || s.Text != nil {
		return false
	}
	if s.SnappedShape != nil {
		return s.SnappedShape.Kind == ShapeRect || s.SnappedShape.Kind == ShapeEllipse
	}
	return len(s.Contours) >= 2
}

// Subpaths returns the closed contours that should be added to a vector path
// for filling. For hollow snapped shapes (Rect, Ellipse), this returns two
// oppositely-wound contours [outer, inner] so GPU FillPath produces a crisp
// hollow ring without any seam artifact. For solid freehand/line/arrow strokes,
// it returns a single-element slice wrapping Outline.
func (s *Stroke) Subpaths() [][][2]float64 {
	if s == nil {
		return nil
	}
	if len(s.Contours) > 0 {
		return s.Contours
	}
	if len(s.Outline) > 0 {
		return [][][2]float64{s.Outline}
	}
	return nil
}

// Clone returns a deep copy of the stroke.
func (s *Stroke) Clone() *Stroke {
	if s == nil {
		return nil
	}
	cp := *s
	cp.Input = s.Input.Clone()
	cp.Transfers = append([]Transfer(nil), s.Transfers...)
	if len(s.Points) > 0 {
		cp.Points = make([]RawPoint, len(s.Points))
		copy(cp.Points, s.Points)
	}
	if len(s.Outline) > 0 {
		cp.Outline = make([][2]float64, len(s.Outline))
		copy(cp.Outline, s.Outline)
	}
	if len(s.Contours) > 0 {
		cp.Contours = make([][][2]float64, len(s.Contours))
		for i, c := range s.Contours {
			cc := make([][2]float64, len(c))
			copy(cc, c)
			cp.Contours[i] = cc
		}
	}
	if len(s.SubStrokes) > 0 {
		cp.SubStrokes = make([]StrokeSegment, len(s.SubStrokes))
		for i, seg := range s.SubStrokes {
			var out [][2]float64
			if len(seg.Outline) > 0 {
				out = make([][2]float64, len(seg.Outline))
				copy(out, seg.Outline)
			}
			cp.SubStrokes[i] = StrokeSegment{
				Outline:    out,
				AlphaScale: seg.AlphaScale,
			}
		}
	}
	cp.SnappedShape = s.SnappedShape.Clone()
	cp.Text = s.Text.Clone()
	return &cp
}

// Transform projects already resolved geometry. Rebuilding from transformed
// points would reinterpret velocity, taper, corner and transition thresholds.
func (s *Stroke) Transform(scaleX, scaleY, offsetX, offsetY float64) *Stroke {
	if s == nil {
		return nil
	}
	out := s.Clone()
	avg := (math.Abs(scaleX) + math.Abs(scaleY)) * 0.5
	if avg > 0 {
		out.Style.BaseWidth *= avg
		out.Style.StartTaper *= avg
		out.Style.EndTaper *= avg
		if out.Style.ViewScale > 0 {
			out.Style.ViewScale *= avg
			if math.Abs(out.Style.ViewScale-1) < 1e-9 {
				out.Style.ViewScale = 0
			}
		}
	}
	project := func(x, y float64) (float64, float64) {
		return x*scaleX + offsetX, y*scaleY + offsetY
	}
	projectPoints := func(pts []RawPoint) {
		for i, p := range pts {
			pts[i].X, pts[i].Y = project(p.X, p.Y)
		}
	}
	projectPoly := func(poly [][2]float64) {
		for i, p := range poly {
			poly[i][0], poly[i][1] = project(p[0], p[1])
		}
	}
	projectPoints(out.Points)
	if out.Input != nil {
		projectPoints(out.Input.Targets)
	}
	projectPoly(out.Outline)
	for _, c := range out.Contours {
		projectPoly(c)
	}
	for _, seg := range out.SubStrokes {
		projectPoly(seg.Outline)
	}
	if out.Text != nil {
		out.Text.AnchorX, out.Text.AnchorY = project(out.Text.AnchorX, out.Text.AnchorY)
		out.Text.FontSize *= avg
	}
	if s.SnappedShape != nil {
		out.SnappedShape = transformShape(s.SnappedShape, scaleX, scaleY, offsetX, offsetY)
	}
	out.Bounds = EmptyRect()
	ensureStrokeBounds(out)
	return out
}

func transformShape(sh *SnappedShape, sx, sy, ox, oy float64) *SnappedShape {
	cp := sh.Clone()
	tx := func(v Vec2) Vec2 { return Vec2{X: v.X*sx + ox, Y: v.Y*sy + oy} }
	cp.Start = tx(cp.Start)
	cp.End = tx(cp.End)
	cp.Center = tx(cp.Center)
	cp.RadiusX *= math.Abs(sx)
	cp.RadiusY *= math.Abs(sy)
	if !cp.Rect.IsEmpty() {
		x1, x2 := cp.Rect.MinX*sx+ox, cp.Rect.MaxX*sx+ox
		y1, y2 := cp.Rect.MinY*sy+oy, cp.Rect.MaxY*sy+oy
		cp.Rect = Rect{
			MinX: math.Min(x1, x2),
			MaxX: math.Max(x1, x2),
			MinY: math.Min(y1, y2),
			MaxY: math.Max(y1, y2),
		}
	}
	for i := range cp.Vertices {
		cp.Vertices[i] = tx(cp.Vertices[i])
	}
	for i := range cp.ArrowHead {
		cp.ArrowHead[i] = tx(cp.ArrowHead[i])
	}
	return cp
}

// HitTest reports whether the circle centered at (x, y) with given radius
// intersects this stroke. It uses the cached Bounds for O(1) rejection, then
// checks outline contours / point-in-polygon and raw polyline segments.
func (s *Stroke) HitTest(x, y, radius float64) bool {
	if s == nil {
		return false
	}
	if radius < 0 {
		radius = 0
	}
	bounds := s.Bounds
	if bounds.IsEmpty() || (bounds == (Rect{}) && (len(s.Contours) > 0 || len(s.Outline) > 0 || len(s.SubStrokes) > 0 || len(s.Points) > 0)) {
		if len(s.Contours) > 0 {
			bounds = EmptyRect()
			for _, c := range s.Contours {
				bounds = bounds.Union(RectFromPoints(c))
			}
		} else if len(s.Outline) > 0 {
			bounds = RectFromPoints(s.Outline)
		} else if len(s.SubStrokes) > 0 {
			bounds = EmptyRect()
			for _, seg := range s.SubStrokes {
				bounds = bounds.Union(RectFromPoints(seg.Outline))
			}
		} else if len(s.Points) > 0 {
			bounds = RectFromRawPoints(s.Points).Expand(s.Style.BaseWidth * 0.5)
		}
	}
	if !bounds.IntersectsCircle(x, y, radius) {
		return false
	}

	p := Vec2{X: x, Y: y}
	rSq := radius * radius

	// For hollow snapped shapes (EvenOdd outer + inner ring), hit if within
	// radius of either contour OR inside outer && outside inner.
	if s.UsesEvenOdd() && len(s.Contours) >= 2 {
		outer := s.Contours[0]
		inner := s.Contours[1]
		if pointInPolygon(p, outer) && !pointInPolygon(p, inner) {
			return true
		}
		if distSqToClosedPolygonEdges(p, outer) <= rSq || distSqToClosedPolygonEdges(p, inner) <= rSq {
			return true
		}
		return false
	}

	// Multi-contour non-EvenOdd strokes (e.g. handwritten ToolText glyph outlines):
	// hit if the eraser circle touches or lies inside any glyph contour.
	if len(s.Contours) > 0 {
		for _, c := range s.Contours {
			if len(c) >= 3 && pointInPolygon(p, c) {
				return true
			}
			if len(c) > 0 && distSqToClosedPolygonEdges(p, c) <= rSq {
				return true
			}
		}
		return false
	}

	if s.Style.Mode == ToolText {
		return bounds.IntersectsCircle(x, y, radius)
	}

	if len(s.Outline) >= 3 {
		if pointInPolygon(p, s.Outline) {
			return true
		}
		if distSqToClosedPolygonEdges(p, s.Outline) <= rSq {
			return true
		}
		return false
	}

	if len(s.SubStrokes) > 0 {
		for _, seg := range s.SubStrokes {
			if len(seg.Outline) >= 3 && pointInPolygon(p, seg.Outline) {
				return true
			}
			if len(seg.Outline) > 0 && distSqToClosedPolygonEdges(p, seg.Outline) <= rSq {
				return true
			}
		}
		return false
	}

	// Fallback to raw polyline segments + stroke half-width.
	hitR := radius + s.Style.BaseWidth*0.5
	hitRSq := hitR * hitR
	if len(s.Points) == 1 {
		return p.DistSq(s.Points[0].Vec2()) <= hitRSq
	}
	for i := 1; i < len(s.Points); i++ {
		if distSqPointToSegment(p, s.Points[i-1].Vec2(), s.Points[i].Vec2()) <= hitRSq {
			return true
		}
	}
	return false
}

// LaserStroke pairs a live or fading laser stroke with its current opacity alpha in [0, 1].
type LaserStroke struct {
	Stroke *Stroke
	Alpha  float64
}

// Document manages persistent whiteboard strokes with full Undo/Redo history,
// whole-stroke hit-testing/erasing, and transient auto-fading laser strokes.
// Document is safe for concurrent use by multiple goroutines.
type Document struct {
	mu                sync.RWMutex
	nextID            uint64
	strokes           []*Stroke
	undoStack         [][]*Stroke
	redoStack         [][]*Stroke
	lasers            []*Stroke
	laserFadeDuration time.Duration
}

// NewDocument creates an empty Document with default settings.
func NewDocument() *Document {
	return &Document{
		laserFadeDuration: DefaultLaserFadeDuration,
	}
}

// LaserFadeDuration returns the configured fade-out duration for laser strokes.
func (d *Document) LaserFadeDuration() time.Duration {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.laserFadeDuration
}

// SetLaserFadeDuration sets the laser fade-out duration (must be > 0).
func (d *Document) SetLaserFadeDuration(dur time.Duration) {
	if dur <= 0 {
		return
	}
	d.mu.Lock()
	d.laserFadeDuration = dur
	d.mu.Unlock()
}

// Push adds a stroke to the document and assigns it a unique ID if ID == 0.
// Strokes with Style.Mode == ToolLaser are automatically tracked in the laser
// layer so they fade out without polluting the persistent Undo/Redo stack.
func (d *Document) Push(s *Stroke) uint64 {
	if s == nil {
		return 0
	}
	d.mu.Lock()
	defer d.mu.Unlock()

	if s.ID == 0 {
		d.nextID++
		s.ID = d.nextID
	} else if s.ID > d.nextID {
		d.nextID = s.ID
	}
	ensureStrokeBounds(s)

	if s.Style.Mode == ToolLaser {
		if s.FinishedAt.IsZero() {
			s.FinishedAt = time.Now()
		}
		d.lasers = append(d.lasers, s)
		return s.ID
	}

	d.saveUndoSnapshotLocked()
	d.strokes = append(d.strokes, s)
	d.redoStack = nil
	return s.ID
}

// PushBatch commits multiple persistent strokes as a single undoable operation
// (e.g., committing a word written inside the 2.5x Zoom Box).
func (d *Document) PushBatch(strokes ...*Stroke) {
	if len(strokes) == 0 {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()

	var persistent []*Stroke
	for _, s := range strokes {
		if s == nil {
			continue
		}
		if s.ID == 0 {
			d.nextID++
			s.ID = d.nextID
		} else if s.ID > d.nextID {
			d.nextID = s.ID
		}
		ensureStrokeBounds(s)
		if s.Style.Mode == ToolLaser {
			if s.FinishedAt.IsZero() {
				s.FinishedAt = time.Now()
			}
			d.lasers = append(d.lasers, s)
			continue
		}
		persistent = append(persistent, s)
	}
	if len(persistent) == 0 {
		return
	}
	d.saveUndoSnapshotLocked()
	d.strokes = append(d.strokes, persistent...)
	d.redoStack = nil
}

// AddLaser explicitly adds a laser stroke to the transient laser layer.
func (d *Document) AddLaser(s *Stroke) uint64 {
	if s == nil {
		return 0
	}
	s.Style.Mode = ToolLaser
	return d.Push(s)
}

// Undo reverts the last persistent modification (Push, PushBatch, EraseAt, Clear).
// Returns true if the persistent stroke list changed.
func (d *Document) Undo() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.undoStack) == 0 {
		return false
	}
	d.redoStack = append(d.redoStack, cloneStrokeSlice(d.strokes))
	last := len(d.undoStack) - 1
	d.strokes = d.undoStack[last]
	d.undoStack = d.undoStack[:last]
	return true
}

// Redo reapplies the most recently undone modification.
// Returns true if the persistent stroke list changed.
func (d *Document) Redo() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.redoStack) == 0 {
		return false
	}
	d.undoStack = append(d.undoStack, cloneStrokeSlice(d.strokes))
	last := len(d.redoStack) - 1
	d.strokes = d.redoStack[last]
	d.redoStack = d.redoStack[:last]
	return true
}

// CanUndo reports whether Undo would change the document.
func (d *Document) CanUndo() bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return len(d.undoStack) > 0
}

// CanRedo reports whether Redo would change the document.
func (d *Document) CanRedo() bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return len(d.redoStack) > 0
}

// Clear removes all persistent strokes as a single undoable operation and clears
// any active laser trails. Returns true if persistent strokes were cleared.
func (d *Document) Clear() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.lasers = nil
	if len(d.strokes) == 0 {
		return false
	}
	d.saveUndoSnapshotLocked()
	d.strokes = nil
	d.redoStack = nil
	return true
}

// ClearLasers removes all transient laser strokes.
func (d *Document) ClearLasers() {
	d.mu.Lock()
	d.lasers = nil
	d.mu.Unlock()
}

// EraseAt performs whole-stroke erasing at (x, y) with the given hit radius.
// Every persistent stroke intersecting the circle is removed in a single
// undoable step, and the slice of removed strokes is returned.
func (d *Document) EraseAt(x, y, radius float64) []*Stroke {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.strokes) == 0 {
		return nil
	}

	var removed []*Stroke
	var kept []*Stroke
	for _, s := range d.strokes {
		if s.HitTest(x, y, radius) {
			removed = append(removed, s)
		} else {
			kept = append(kept, s)
		}
	}
	if len(removed) == 0 {
		return nil
	}
	d.saveUndoSnapshotLocked()
	d.strokes = kept
	d.redoStack = nil
	return removed
}

// HitTest returns the topmost persistent stroke intersecting (x, y, radius), or nil.
func (d *Document) HitTest(x, y, radius float64) *Stroke {
	d.mu.RLock()
	defer d.mu.RUnlock()
	for i := len(d.strokes) - 1; i >= 0; i-- {
		if d.strokes[i].HitTest(x, y, radius) {
			return d.strokes[i]
		}
	}
	return nil
}

// Strokes returns a snapshot copy of all persistent strokes in draw order.
func (d *Document) Strokes() []*Stroke {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return cloneStrokeSlice(d.strokes)
}

// Count returns the number of persistent strokes currently in the document.
func (d *Document) Count() int {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return len(d.strokes)
}

// ActiveLasers evaluates all laser strokes at timestamp now, computing a smooth
// fade-out alpha in [0, 1] over LaserFadeDuration (default 1.5s) after each
// stroke's FinishedAt, and prunes fully expired laser strokes.
func (d *Document) ActiveLasers(now time.Time) []LaserStroke {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.lasers) == 0 {
		return nil
	}
	fade := d.laserFadeDuration
	if fade <= 0 {
		fade = DefaultLaserFadeDuration
	}

	active := make([]LaserStroke, 0, len(d.lasers))
	kept := d.lasers[:0]
	for _, s := range d.lasers {
		alpha := laserAlpha(s.FinishedAt, now, fade)
		if alpha <= 0 {
			continue
		}
		kept = append(kept, s)
		active = append(active, LaserStroke{
			Stroke: s,
			Alpha:  alpha,
		})
	}
	// Clear trailing references for GC.
	for i := len(kept); i < len(d.lasers); i++ {
		d.lasers[i] = nil
	}
	d.lasers = kept
	return active
}

// HasActiveLasers reports whether any non-expired laser strokes remain at now.
func (d *Document) HasActiveLasers(now time.Time) bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	fade := d.laserFadeDuration
	if fade <= 0 {
		fade = DefaultLaserFadeDuration
	}
	for _, s := range d.lasers {
		if laserAlpha(s.FinishedAt, now, fade) > 0 {
			return true
		}
	}
	return false
}

func laserAlpha(finishedAt, now time.Time, fade time.Duration) float64 {
	if finishedAt.IsZero() {
		return 1.0
	}
	elapsed := now.Sub(finishedAt)
	if elapsed <= 0 {
		return 1.0
	}
	if elapsed >= fade {
		return 0.0
	}
	t := float64(elapsed) / float64(fade) // 0 -> 1
	// Smooth cubic Hermite fade-out (1 -> 0) for visually pleasing laser dissipation.
	u := 1.0 - t
	return u * u * (3.0 - 2.0*u)
}

func (d *Document) saveUndoSnapshotLocked() {
	d.undoStack = append(d.undoStack, cloneStrokeSlice(d.strokes))
}

func cloneStrokeSlice(src []*Stroke) []*Stroke {
	if len(src) == 0 {
		return nil
	}
	dst := make([]*Stroke, len(src))
	copy(dst, src)
	return dst
}

func ensureStrokeBounds(s *Stroke) {
	if s == nil {
		return
	}
	needsCompute := s.Bounds.IsEmpty() ||
		(s.Bounds == (Rect{}) && (len(s.Contours) > 0 || len(s.Outline) > 0 || len(s.SubStrokes) > 0 || len(s.Points) > 0))
	if !needsCompute {
		return
	}
	if len(s.Contours) > 0 {
		b := EmptyRect()
		for _, c := range s.Contours {
			b = b.Union(RectFromPoints(c))
		}
		s.Bounds = b
		return
	}
	if len(s.Outline) > 0 {
		s.Bounds = RectFromPoints(s.Outline)
		return
	}
	if len(s.SubStrokes) > 0 {
		b := EmptyRect()
		for _, seg := range s.SubStrokes {
			b = b.Union(RectFromPoints(seg.Outline))
		}
		s.Bounds = b
		return
	}
	if len(s.Points) > 0 {
		s.Bounds = RectFromRawPoints(s.Points).Expand(s.Style.BaseWidth * 0.5)
	}
}

// Internal geometry helpers shared across ink package files.

func clamp(v, lo, hi float64) float64 {
	if math.IsNaN(v) {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func distSqPointToSegment(p, a, b Vec2) float64 {
	ab := b.Sub(a)
	abLenSq := ab.LenSq()
	if abLenSq <= 1e-12 {
		return p.DistSq(a)
	}
	t := clamp(p.Sub(a).Dot(ab)/abLenSq, 0, 1)
	proj := a.Add(ab.Scale(t))
	return p.DistSq(proj)
}

func distSqToClosedPolygonEdges(p Vec2, poly [][2]float64) float64 {
	n := len(poly)
	if n == 0 {
		return math.Inf(1)
	}
	if n == 1 {
		return p.DistSq(Vec2{X: poly[0][0], Y: poly[0][1]})
	}
	best := math.Inf(1)
	for i := 0; i < n; i++ {
		a := Vec2{X: poly[i][0], Y: poly[i][1]}
		next := (i + 1) % n
		b := Vec2{X: poly[next][0], Y: poly[next][1]}
		d := distSqPointToSegment(p, a, b)
		if d < best {
			best = d
		}
	}
	return best
}

// pointInPolygon performs ray-casting inside test for a closed polygon.
func pointInPolygon(p Vec2, poly [][2]float64) bool {
	n := len(poly)
	if n < 3 {
		return false
	}
	inside := false
	j := n - 1
	for i := 0; i < n; i++ {
		xi, yi := poly[i][0], poly[i][1]
		xj, yj := poly[j][0], poly[j][1]
		if ((yi > p.Y) != (yj > p.Y)) &&
			(p.X < (xj-xi)*(p.Y-yi)/(yj-yi)+xi) {
			inside = !inside
		}
		j = i
	}
	return inside
}
