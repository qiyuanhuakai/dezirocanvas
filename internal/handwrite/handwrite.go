package handwrite

import (
	_ "embed"
	"errors"
	"math"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

//go:embed fonts/LXGWWenKaiLite-Regular.ttf
var embeddedFontTTF []byte

//go:embed fonts/OFL.txt
var embeddedFontLicense string

const (
	// DefaultFontSize is the default logical font size in canvas pixels.
	DefaultFontSize = 32.0
	// DefaultBaselineJitterPx is the default per-character vertical baseline
	// jitter amplitude (±1.5 px).
	DefaultBaselineJitterPx = 1.5
	// DefaultTiltJitterDeg is the default per-character tilt rotation jitter
	// amplitude (±2.0 degrees).
	DefaultTiltJitterDeg = 2.0
	// DefaultSpacingJitterPx is the default per-character horizontal spacing
	// micro-jitter amplitude (±0.6 px).
	DefaultSpacingJitterPx = 0.6
	// DefaultLineHeightRatio is the default line-advance multiplier relative
	// to FontSize.
	DefaultLineHeightRatio = 1.38

	defaultTabSpaces = 4
)

// Options controls sizing, line spacing, and organic handwriting micro-jitter.
//
// Zero values use the package defaults (32px font, ±1.5px baseline jitter,
// ±2.0° tilt jitter, ±0.6px spacing jitter, 1.38 line height ratio). To
// explicitly disable a jitter axis, pass a negative value (which clamps to 0).
type Options struct {
	FontSize         float64
	BaselineJitterPx float64
	TiltJitterDeg    float64
	SpacingJitterPx  float64
	LineHeightRatio  float64
	Seed             uint64
}

// DefaultOptions returns an Options value populated with package defaults.
func DefaultOptions() Options {
	return Options{
		FontSize:         DefaultFontSize,
		BaselineJitterPx: DefaultBaselineJitterPx,
		TiltJitterDeg:    DefaultTiltJitterDeg,
		SpacingJitterPx:  DefaultSpacingJitterPx,
		LineHeightRatio:  DefaultLineHeightRatio,
		Seed:             0,
	}
}

func (o Options) normalized() Options {
	out := o
	if !isFinite(out.FontSize) || out.FontSize <= 0 {
		out.FontSize = DefaultFontSize
	}
	if !isFinite(out.BaselineJitterPx) || out.BaselineJitterPx == 0 {
		out.BaselineJitterPx = DefaultBaselineJitterPx
	} else if out.BaselineJitterPx < 0 {
		out.BaselineJitterPx = 0
	}
	if !isFinite(out.TiltJitterDeg) || out.TiltJitterDeg == 0 {
		out.TiltJitterDeg = DefaultTiltJitterDeg
	} else if out.TiltJitterDeg < 0 {
		out.TiltJitterDeg = 0
	}
	if !isFinite(out.SpacingJitterPx) || out.SpacingJitterPx == 0 {
		out.SpacingJitterPx = DefaultSpacingJitterPx
	} else if out.SpacingJitterPx < 0 {
		out.SpacingJitterPx = 0
	}
	if !isFinite(out.LineHeightRatio) || out.LineHeightRatio <= 0 {
		out.LineHeightRatio = DefaultLineHeightRatio
	}
	return out
}

// GlyphOutline holds the transformed vector contours and organic jitter
// metadata for a single visible character in canvas coordinates.
type GlyphOutline struct {
	Rune           rune
	Contours       [][][2]float64
	BaselineOffset float64
	TiltDeg        float64
	Bounds         [4]float64 // [minX, minY, maxX, maxY] in canvas coordinates
}

// RenderedText is the deterministic vector-outline result of Engine.RenderText.
type RenderedText struct {
	Text       string
	AnchorX    float64
	AnchorY    float64
	FontSize   float64
	Seed       uint64
	Glyphs     []GlyphOutline
	BoundsMinX float64
	BoundsMinY float64
	BoundsMaxX float64
	BoundsMaxY float64
	NextLineY  float64

	fontName string
}

// AllContours returns a flattened slice of all closed glyph polygon contours
// ready to pass directly into canvas rasterizers or ink.Stroke.Contours.
func (r *RenderedText) AllContours() [][][2]float64 {
	if r == nil || len(r.Glyphs) == 0 {
		return nil
	}
	total := 0
	for i := range r.Glyphs {
		total += len(r.Glyphs[i].Contours)
	}
	if total == 0 {
		return nil
	}
	out := make([][][2]float64, 0, total)
	for i := range r.Glyphs {
		out = append(out, r.Glyphs[i].Contours...)
	}
	return out
}

// FontName returns the full font name used to generate this RenderedText.
func (r *RenderedText) FontName() string {
	if r == nil {
		return ""
	}
	return r.fontName
}

// Engine renders Unicode text into organically jittered handwritten vector
// contours using an SFNT TrueType/OpenType font. Engine is safe for concurrent
// use across goroutines.
type Engine struct {
	font     *sfnt.Font
	fontName string
	license  string
	bufPool  sync.Pool
}

var (
	defaultOnce   sync.Once
	defaultEngine *Engine
	defaultErr    error
)

// DefaultEngine returns the lazy-initialized singleton Engine backed by the
// embedded SIL OFL 1.1 LXGW WenKai Lite TrueType font.
func DefaultEngine() (*Engine, error) {
	defaultOnce.Do(func() {
		defaultEngine, defaultErr = NewEngineFromTTF(embeddedFontTTF)
		if defaultEngine != nil {
			defaultEngine.license = embeddedFontLicense
		}
	})
	return defaultEngine, defaultErr
}

// NewEngineFromTTF parses a TrueType/OpenType font byte slice into an Engine.
func NewEngineFromTTF(ttfData []byte) (*Engine, error) {
	if len(ttfData) == 0 {
		return nil, errors.New("handwrite: empty font data")
	}
	f, err := sfnt.Parse(ttfData)
	if err != nil {
		return nil, err
	}
	var buf sfnt.Buffer
	name, err := f.Name(&buf, sfnt.NameIDFull)
	if err != nil || strings.TrimSpace(name) == "" {
		name, _ = f.Name(&buf, sfnt.NameIDFamily)
	}
	if strings.TrimSpace(name) == "" {
		name = "Unknown Handwriting Font"
	}

	e := &Engine{
		font:     f,
		fontName: strings.TrimSpace(name),
	}
	e.bufPool.New = func() any {
		return &sfnt.Buffer{}
	}
	return e, nil
}

// FontName returns the font's full display name from its SFNT name table.
func (e *Engine) FontName() string {
	if e == nil {
		return ""
	}
	return e.fontName
}

// License returns the embedded font license text (SIL OFL 1.1 for DefaultEngine).
func (e *Engine) License() string {
	if e == nil {
		return ""
	}
	return e.license
}

// HasRune reports whether the underlying font defines a non-missing glyph for r.
func (e *Engine) HasRune(r rune) bool {
	if e == nil || e.font == nil {
		return false
	}
	buf := e.getBuffer()
	defer e.putBuffer(buf)

	idx, err := e.font.GlyphIndex(buf, r)
	return err == nil && idx != 0
}

func (e *Engine) getBuffer() *sfnt.Buffer {
	return e.bufPool.Get().(*sfnt.Buffer)
}

func (e *Engine) putBuffer(b *sfnt.Buffer) {
	if b != nil {
		e.bufPool.Put(b)
	}
}

// RenderText lays out text starting at top-left canvas anchor (anchorX, anchorY)
// and returns flattened, organically jittered closed polygon contours.
//
// The first line's nominal baseline sits at anchorY + font ascent; subsequent
// lines advance by FontSize * LineHeightRatio, and NextLineY gives the top-left
// Y coordinate suitable for chaining a following RenderText call.
//
// Per-character baseline offset, tilt angle, and spacing jitter are generated
// deterministically from (opts.Seed, runeIndex), so identical inputs always
// yield bit-for-bit identical contours.
func (e *Engine) RenderText(text string, anchorX, anchorY float64, opts Options) (*RenderedText, error) {
	if e == nil || e.font == nil {
		return nil, errors.New("handwrite: nil engine")
	}
	if !isFinite(anchorX) {
		anchorX = 0
	}
	if !isFinite(anchorY) {
		anchorY = 0
	}

	cfg := opts.normalized()
	ppem := fixed.Int26_6(math.Round(cfg.FontSize * 64.0))
	if ppem <= 0 {
		ppem = fixed.I(int(DefaultFontSize))
	}

	buf := e.getBuffer()
	defer e.putBuffer(buf)

	metrics, err := e.font.Metrics(buf, ppem, font.HintingNone)
	if err != nil {
		return nil, err
	}
	ascent := fixedToFloat(metrics.Ascent)
	if !isFinite(ascent) || ascent <= 0 {
		ascent = cfg.FontSize * 0.85
	}
	lineHeight := cfg.FontSize * cfg.LineHeightRatio
	tol := flattenTolerance(cfg.FontSize)

	spaceAdv := cfg.FontSize * 0.35
	if spaceIdx, err := e.font.GlyphIndex(buf, ' '); err == nil && spaceIdx != 0 {
		if adv, err := e.font.GlyphAdvance(buf, spaceIdx, ppem, font.HintingNone); err == nil && adv > 0 {
			spaceAdv = fixedToFloat(adv)
		}
	}

	normalizedText := normalizeNewlines(text)
	lines := strings.Split(normalizedText, "\n")

	res := &RenderedText{
		Text:     text,
		AnchorX:  anchorX,
		AnchorY:  anchorY,
		FontSize: cfg.FontSize,
		Seed:     cfg.Seed,
		NextLineY: anchorY + float64(len(lines))*lineHeight,
		fontName: e.fontName,
	}

	overallMinX := math.Inf(1)
	overallMinY := math.Inf(1)
	overallMaxX := math.Inf(-1)
	overallMaxY := math.Inf(-1)
	hasBounds := false

	charIndex := 0
	for lineIdx, line := range lines {
		penX := anchorX
		lineBaselineY := anchorY + ascent + float64(lineIdx)*lineHeight
		var prevGlyph sfnt.GlyphIndex
		hasPrevGlyph := false

		for _, r := range line {
			idx := charIndex
			charIndex++

			if r == '\t' {
				penX += spaceAdv * defaultTabSpaces
				hasPrevGlyph = false
				continue
			}
			if unicode.IsSpace(r) {
				adv := e.runeAdvance(buf, r, ppem, spaceAdv, cfg.FontSize)
				penX += adv
				hasPrevGlyph = false
				continue
			}
			if unicode.IsControl(r) {
				hasPrevGlyph = false
				continue
			}

			glyphIdx, err := e.font.GlyphIndex(buf, r)
			if err != nil {
				hasPrevGlyph = false
				continue
			}
			if hasPrevGlyph {
				if kern, err := e.font.Kern(buf, prevGlyph, glyphIdx, ppem, font.HintingNone); err == nil {
					penX += fixedToFloat(kern)
				}
			}

			adv := e.glyphAdvance(buf, glyphIdx, ppem, cfg.FontSize)

			baselineOffset := clampRange(
				jitterSignedUnit(cfg.Seed, idx, 0)*cfg.BaselineJitterPx,
				-cfg.BaselineJitterPx,
				cfg.BaselineJitterPx,
			)
			tiltDeg := clampRange(
				jitterSignedUnit(cfg.Seed, idx, 1)*cfg.TiltJitterDeg,
				-cfg.TiltJitterDeg,
				cfg.TiltJitterDeg,
			)
			spacingJitter := clampRange(
				jitterSignedUnit(cfg.Seed, idx, 2)*cfg.SpacingJitterPx,
				-cfg.SpacingJitterPx,
				cfg.SpacingJitterPx,
			)

			segs, err := e.font.LoadGlyph(buf, glyphIdx, ppem, nil)
			if err == nil && len(segs) > 0 {
				contours := flattenSegments(segs, tol)
				if len(contours) > 0 {
					lMinX, lMinY, lMaxX, lMaxY, ok := contoursBounds(contours)
					if ok {
						cx := 0.5 * (lMinX + lMaxX)
						cy := 0.5 * (lMinY + lMaxY)
						tiltRad := tiltDeg * math.Pi / 180.0
						bounds := transformContours(contours, cx, cy, tiltRad, penX, lineBaselineY+baselineOffset)

						res.Glyphs = append(res.Glyphs, GlyphOutline{
							Rune:           r,
							Contours:       contours,
							BaselineOffset: baselineOffset,
							TiltDeg:        tiltDeg,
							Bounds:         bounds,
						})

						if bounds[0] < overallMinX {
							overallMinX = bounds[0]
						}
						if bounds[1] < overallMinY {
							overallMinY = bounds[1]
						}
						if bounds[2] > overallMaxX {
							overallMaxX = bounds[2]
						}
						if bounds[3] > overallMaxY {
							overallMaxY = bounds[3]
						}
						hasBounds = true
					}
				}
			}

			step := adv + spacingJitter
			if adv > 0 && step < adv*0.25 {
				step = adv * 0.25
			}
			penX += step
			prevGlyph = glyphIdx
			hasPrevGlyph = true
		}

		// Account for newline separator in rune index so adjacent lines never
		// collide on character index if text is concatenated/split.
		charIndex++
	}

	if hasBounds {
		res.BoundsMinX = overallMinX
		res.BoundsMinY = overallMinY
		res.BoundsMaxX = overallMaxX
		res.BoundsMaxY = overallMaxY
	} else {
		res.BoundsMinX = anchorX
		res.BoundsMinY = anchorY
		res.BoundsMaxX = anchorX
		res.BoundsMaxY = anchorY
	}

	return res, nil
}

func (e *Engine) runeAdvance(buf *sfnt.Buffer, r rune, ppem fixed.Int26_6, spaceAdv, fontSize float64) float64 {
	if idx, err := e.font.GlyphIndex(buf, r); err == nil && idx != 0 {
		if adv, err := e.font.GlyphAdvance(buf, idx, ppem, font.HintingNone); err == nil && adv > 0 {
			return fixedToFloat(adv)
		}
	}
	if r == '\u3000' {
		return fontSize
	}
	return spaceAdv
}

func (e *Engine) glyphAdvance(buf *sfnt.Buffer, idx sfnt.GlyphIndex, ppem fixed.Int26_6, fontSize float64) float64 {
	if adv, err := e.font.GlyphAdvance(buf, idx, ppem, font.HintingNone); err == nil && adv > 0 {
		return fixedToFloat(adv)
	}
	return fontSize * 0.5
}

func normalizeNewlines(s string) string {
	if !strings.ContainsRune(s, '\r') {
		return s
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

func clampRange(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
