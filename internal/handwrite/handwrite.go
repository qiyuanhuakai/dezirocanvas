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

//go:embed fonts/LongCang-Regular.ttf
var embeddedFontTTF []byte

//go:embed fonts/OFL.txt
var embeddedFontLicense string

//go:embed fonts/NotoSansSC-Regular.otf
var embeddedPrintFontOTF []byte

//go:embed fonts/OFL-NotoSansSC.txt
var embeddedPrintFontLicense string

// PrintFontData returns the existing Noto Sans SC font for UI registration.
// The shared bytes are read-only for the lifetime of the process.
func PrintFontData() []byte { return embeddedPrintFontOTF }

// TextStyle selects the visual typography style rendered by Engine.RenderText.
type TextStyle string

const (
	// StyleHandwriting renders organic handwritten outlines using the embedded
	// Long Cang TrueType font (default when Style is empty).
	StyleHandwriting TextStyle = "handwriting"
	// StylePrint renders clean, straight typographic print outlines using the
	// embedded Noto Sans SC static OpenType font.
	StylePrint TextStyle = "print"
)

// NormalizeStyle canonicalizes raw into a supported TextStyle, defaulting to
// StyleHandwriting for empty or unrecognized inputs.
func NormalizeStyle(raw string) TextStyle {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(StylePrint):
		return StylePrint
	default:
		return StyleHandwriting
	}
}

const (
	// DefaultFontSize is the default logical font size in canvas pixels.
	DefaultFontSize = 32.0
	// DefaultBaselineJitterPx is the default total vertical baseline jitter
	// amplitude (±4.5 px = ±2.5 px correlated writing-line undulation plus
	// ±2.0 px per-character micro-offset).
	DefaultBaselineJitterPx = 4.5
	// DefaultTiltJitterDeg is the default per-character tilt rotation jitter
	// amplitude (±4.5 degrees, layered over a subtle -3.5° natural pen slant).
	DefaultTiltJitterDeg = 4.5
	// DefaultSpacingJitterPx is the default per-character horizontal spacing
	// rhythm jitter amplitude (±2.2 px at 32px, ~±7% of font size).
	DefaultSpacingJitterPx = 2.2
	// DefaultLineHeightRatio is the default line-advance multiplier relative
	// to FontSize for StyleHandwriting.
	DefaultLineHeightRatio = 1.38
	// DefaultPrintLineHeightRatio is the balanced default line-advance
	// multiplier relative to FontSize for StylePrint.
	DefaultPrintLineHeightRatio = 1.32

	defaultPenSlantDeg = -3.5
	defaultTabSpaces   = 4
)

type diacriticKind uint8

const (
	diacriticNone diacriticKind = iota
	diacriticCircumflex
	diacriticBreve
)

type diacriticSpec struct {
	base       rune
	kind       diacriticKind
	stripDot   bool
	alignUpper bool
}

// esperantoDiacritics maps precomposed Esperanto runes to their base Latin
// letter and diacritic mark so fonts without precomposed Esperanto glyphs
// synthesize matching handwritten diacritics seamlessly.
var esperantoDiacritics = map[rune]diacriticSpec{
	'Ĉ': {base: 'C', kind: diacriticCircumflex},
	'Ĝ': {base: 'G', kind: diacriticCircumflex},
	'Ĥ': {base: 'H', kind: diacriticCircumflex},
	'Ĵ': {base: 'J', kind: diacriticCircumflex},
	'Ŝ': {base: 'S', kind: diacriticCircumflex},
	'Ŭ': {base: 'U', kind: diacriticBreve},
	'ĉ': {base: 'c', kind: diacriticCircumflex},
	'ĝ': {base: 'g', kind: diacriticCircumflex},
	'ĥ': {base: 'h', kind: diacriticCircumflex, alignUpper: true},
	'ĵ': {base: 'j', kind: diacriticCircumflex, stripDot: true, alignUpper: true},
	'ŝ': {base: 's', kind: diacriticCircumflex},
	'ŭ': {base: 'u', kind: diacriticBreve},
}

// Options controls sizing, line spacing, typography style, and organic
// handwriting synthesis.
//
// Zero values use the package defaults (StyleHandwriting, 32px font, ±4.5px
// baseline flow/jitter, ±4.5° tilt jitter with -3.5° natural slant, ±2.2px
// horizontal rhythm jitter, 1.38 line height ratio). To explicitly disable a
// jitter axis in StyleHandwriting, pass a negative value (which clamps to 0).
//
// When Style is StylePrint, all organic jitter/slant/scale/warp axes are
// strictly disabled and LineHeightRatio defaults to DefaultPrintLineHeightRatio
// (1.32).
type Options struct {
	Style            TextStyle
	FontSize         float64
	BaselineJitterPx float64
	TiltJitterDeg    float64
	SpacingJitterPx  float64
	LineHeightRatio  float64
	Seed             uint64
}

// DefaultOptions returns an Options value populated with package defaults
// (StyleHandwriting).
func DefaultOptions() Options {
	return Options{
		Style:            StyleHandwriting,
		FontSize:         DefaultFontSize,
		BaselineJitterPx: DefaultBaselineJitterPx,
		TiltJitterDeg:    DefaultTiltJitterDeg,
		SpacingJitterPx:  DefaultSpacingJitterPx,
		LineHeightRatio:  DefaultLineHeightRatio,
		Seed:             0,
	}
}

// PrintOptions returns an Options value populated with crisp typographic
// defaults for StylePrint.
func PrintOptions() Options {
	return Options{
		Style:           StylePrint,
		FontSize:        DefaultFontSize,
		LineHeightRatio: DefaultPrintLineHeightRatio,
		Seed:            0,
	}
}

func (o Options) normalized() Options {
	out := o
	out.Style = NormalizeStyle(string(out.Style))
	if !isFinite(out.FontSize) || out.FontSize <= 0 {
		out.FontSize = DefaultFontSize
	}
	if out.Style == StylePrint {
		out.BaselineJitterPx = 0
		out.TiltJitterDeg = 0
		out.SpacingJitterPx = 0
		if !isFinite(out.LineHeightRatio) || out.LineHeightRatio <= 0 || out.LineHeightRatio == DefaultLineHeightRatio {
			out.LineHeightRatio = DefaultPrintLineHeightRatio
		}
		return out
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
	Style      TextStyle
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

// Engine renders Unicode text into vector glyph contours using an SFNT
// TrueType/OpenType font, supporting both organic handwriting synthesis
// (StyleHandwriting) and clean straight print typography (StylePrint).
// Engine is safe for concurrent use across goroutines.
type Engine struct {
	font              *sfnt.Font
	fontName          string
	license           string
	latinOpticalScale float64
	defaultStyle      TextStyle
	isBuiltin         bool
	bufPool           sync.Pool
}

var (
	defaultOnce   sync.Once
	defaultEngine *Engine
	defaultErr    error

	printOnce   sync.Once
	printEngine *Engine
	printErr    error
)

// DefaultEngine returns the lazy-initialized singleton Engine backed by the
// embedded SIL OFL 1.1 Long Cang authentic Chinese handwriting TrueType font.
//
// Calling DefaultEngine().RenderText with Options{Style: StylePrint}
// automatically dispatches to the embedded Print font engine (Noto Sans SC),
// so callers do not need to manage separate Engine instances.
func DefaultEngine() (*Engine, error) {
	defaultOnce.Do(func() {
		defaultEngine, defaultErr = NewEngineFromTTF(embeddedFontTTF)
		if defaultEngine != nil {
			defaultEngine.license = embeddedFontLicense
			defaultEngine.defaultStyle = StyleHandwriting
			defaultEngine.isBuiltin = true
		}
	})
	return defaultEngine, defaultErr
}

func defaultPrintEngine() (*Engine, error) {
	printOnce.Do(func() {
		printEngine, printErr = NewEngineFromTTF(embeddedPrintFontOTF)
		if printEngine != nil {
			printEngine.license = embeddedPrintFontLicense
			printEngine.defaultStyle = StylePrint
			printEngine.isBuiltin = true
		}
	})
	return printEngine, printErr
}

// EngineForStyle returns the lazy-initialized singleton Engine for style:
// StylePrint returns the embedded Noto Sans SC static OpenType font engine,
// while StyleHandwriting (and empty/unknown values) returns DefaultEngine().
func EngineForStyle(style TextStyle) (*Engine, error) {
	if NormalizeStyle(string(style)) == StylePrint {
		return defaultPrintEngine()
	}
	return DefaultEngine()
}

// FontNameForStyle returns the SFNT display name of the embedded font backing
// the requested TextStyle (e.g. "Long Cang" for StyleHandwriting, "Noto Sans SC"
// for StylePrint).
func FontNameForStyle(style TextStyle) string {
	eng, err := EngineForStyle(style)
	if err != nil || eng == nil {
		return ""
	}
	return eng.FontName()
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

	// Calibrate Latin/digit optical scale against CJK height so handwriting
	// fonts whose Latin glyphs sit smaller than CJK stay balanced in mixed
	// Chinese/English/Esperanto whiteboard lines.
	latinScale := 1.0
	refPPEM := fixed.I(100)
	if hIdx, err := f.GlyphIndex(&buf, 'H'); err == nil && hIdx != 0 {
		if hb, _, err := f.GlyphBounds(&buf, hIdx, refPPEM, font.HintingNone); err == nil {
			hRatio := fixedToFloat(hb.Max.Y-hb.Min.Y) / 100.0
			if hRatio > 0.25 && hRatio < 0.58 {
				latinScale = clampRange(0.60/hRatio, 1.0, 1.24)
			}
		}
	}

	e := &Engine{
		font:              f,
		fontName:          strings.TrimSpace(name),
		latinOpticalScale: latinScale,
		defaultStyle:      StyleHandwriting,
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

// HasRune reports whether the engine can render a real glyph for r, either
// directly from the embedded font or via matched handwritten diacritic
// composition (e.g. Esperanto ĈĜĤĴŜŬĉĝĥĵŝŭ).
func (e *Engine) HasRune(r rune) bool {
	if e == nil || e.font == nil {
		return false
	}
	buf := e.getBuffer()
	defer e.putBuffer(buf)

	if idx, err := e.font.GlyphIndex(buf, r); err == nil && idx != 0 {
		return true
	}
	if spec, ok := esperantoDiacritics[r]; ok {
		if baseIdx, err := e.font.GlyphIndex(buf, spec.base); err == nil && baseIdx != 0 {
			return true
		}
	}
	return false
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
// and returns flattened, organically synthesized closed polygon contours.
//
// The first line's nominal baseline sits at anchorY + font ascent; subsequent
// lines advance by FontSize * LineHeightRatio, and NextLineY gives the top-left
// Y coordinate suitable for chaining a following RenderText call.
//
// All handwriting realism layers (correlated writing-line undulation, per-char
// vertical micro-offset, natural pen slant + per-char tilt, independent X/Y
// scale proportion variance, organic horizontal spacing rhythm, and smooth 2D
// sinusoidal contour hand-tremor warping) are deterministically seeded from
// (opts.Seed, lineIndex, charIndex), guaranteeing 1:1 bit-identical live
// preview and baked stroke contours.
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

	effectiveStyle := e.defaultStyle
	if effectiveStyle == "" {
		effectiveStyle = StyleHandwriting
	}
	if strings.TrimSpace(string(opts.Style)) != "" {
		effectiveStyle = NormalizeStyle(string(opts.Style))
	}
	if e.isBuiltin && effectiveStyle != e.defaultStyle {
		target, err := EngineForStyle(effectiveStyle)
		if err != nil {
			return nil, err
		}
		opts.Style = effectiveStyle
		return target.RenderText(text, anchorX, anchorY, opts)
	}

	opts.Style = effectiveStyle
	cfg := opts.normalized()
	isPrint := cfg.Style == StylePrint

	ppem := fixed.Int26_6(math.Round(cfg.FontSize * 64.0))
	if ppem <= 0 {
		ppem = fixed.I(int(DefaultFontSize))
	}
	latinPPEM := ppem
	if !isPrint && e.latinOpticalScale != 1.0 {
		latinPPEM = fixed.Int26_6(math.Round(cfg.FontSize * e.latinOpticalScale * 64.0))
		if latinPPEM <= 0 {
			latinPPEM = ppem
		}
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
	if isPrint && ascent > cfg.FontSize*0.96 {
		// CJK OpenType fonts like Noto Sans SC declare generous hhea ascent
		// (1.16em) for vertical ruby annotations; cap nominal top-anchor ascent
		// to 0.96em (still comfortably above uppercase Esperanto accents) so
		// print and handwriting blocks align cleanly at the same anchorY.
		ascent = cfg.FontSize * 0.96
	}
	lineHeight := cfg.FontSize * cfg.LineHeightRatio
	tol := flattenToleranceForStyle(cfg.FontSize, cfg.Style)

	// Determine whether organic stroke synthesis (scale variance, natural pen
	// slant, and smooth 2D contour hand-tremor warp) is active. Print style
	// strictly disables all organic distortion; in Handwriting style, passing
	// negative values for all three jitter axes disables it cleanly.
	organicIntensity := 0.0
	if !isPrint && (cfg.BaselineJitterPx > 0 || cfg.TiltJitterDeg > 0 || cfg.SpacingJitterPx > 0) {
		// Normalize intensity around default settings, clamped to [0.35, 1.25]
		// so moderate custom jitter keeps realistic organic texture without
		// turning wild.
		bNorm := cfg.BaselineJitterPx / DefaultBaselineJitterPx
		tNorm := cfg.TiltJitterDeg / DefaultTiltJitterDeg
		sNorm := cfg.SpacingJitterPx / DefaultSpacingJitterPx
		avg := (bNorm + tNorm + sNorm) / 3.0
		organicIntensity = clampRange(avg, 0.35, 1.25)
	}
	maxEdge := 0.0
	if organicIntensity > 0 {
		maxEdge = cfg.FontSize * 0.14
	}
	penSlantShear := 0.0
	if !isPrint && cfg.TiltJitterDeg > 0 {
		penSlantShear = math.Tan(defaultPenSlantDeg * math.Pi / 180.0)
	}

	spaceAdv := cfg.FontSize * 0.35
	if spaceIdx, err := e.font.GlyphIndex(buf, ' '); err == nil && spaceIdx != 0 {
		if adv, err := e.font.GlyphAdvance(buf, spaceIdx, latinPPEM, font.HintingNone); err == nil && adv > 0 {
			spaceAdv = fixedToFloat(adv)
		}
	}

	normalizedText := normalizeNewlines(text)
	lines := strings.Split(normalizedText, "\n")

	res := &RenderedText{
		Text:      text,
		Style:     cfg.Style,
		AnchorX:   anchorX,
		AnchorY:   anchorY,
		FontSize:  cfg.FontSize,
		Seed:      cfg.Seed,
		NextLineY: anchorY + float64(len(lines))*lineHeight,
		fontName:  e.fontName,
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
		prevWasLatin := false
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

			isLatin := isLatinLike(r)
			glyphPPEM := ppem
			glyphFontSize := cfg.FontSize
			if !isPrint && isLatin && e.latinOpticalScale != 1.0 {
				glyphPPEM = latinPPEM
				glyphFontSize = cfg.FontSize * e.latinOpticalScale
			}

			contours, baseGlyphIdx, adv, okGlyph := e.loadGlyphContours(buf, r, glyphPPEM, glyphFontSize, tol, maxEdge)
			if !okGlyph {
				hasPrevGlyph = false
				continue
			}

			if hasPrevGlyph && prevWasLatin == isLatin && prevGlyph != 0 && baseGlyphIdx != 0 {
				if kern, err := e.font.Kern(buf, prevGlyph, baseGlyphIdx, glyphPPEM, font.HintingNone); err == nil {
					penX += fixedToFloat(kern)
				}
			}

			if isPrint {
				// Clean typographic print layout: zero baseline wave, zero
				// tilt/slant, zero scale distortion, zero contour tremor.
				if hasPrevGlyph && prevWasLatin != isLatin {
					penX += cfg.FontSize * 0.06
				}

				if len(contours) > 0 {
					bounds := translateContours(contours, penX, lineBaselineY)
					res.Glyphs = append(res.Glyphs, GlyphOutline{
						Rune:           r,
						Contours:       contours,
						BaselineOffset: 0,
						TiltDeg:        0,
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

				penX += adv
				prevGlyph = baseGlyphIdx
				prevWasLatin = isLatin
				hasPrevGlyph = true
				continue
			}

			// Horizontal distance along the line in em units drives smooth
			// correlated human arm/wrist drift across the whiteboard.
			linePosEm := (penX - anchorX) / cfg.FontSize

			// (a) Correlated human writing-line undulation (±2.5px at default)
			//     + per-character vertical micro-offset (±2.0px at default).
			baselineOffset := 0.0
			if cfg.BaselineJitterPx > 0 {
				driftAmp := cfg.BaselineJitterPx * (2.5 / 4.5)
				microAmp := cfg.BaselineJitterPx * (2.0 / 4.5)
				drift := lineBaselineWave(cfg.Seed, lineIdx, linePosEm) * driftAmp
				micro := jitterBellUnit(cfg.Seed, idx, 0, 10) * microAmp
				baselineOffset = clampRange(drift+micro, -cfg.BaselineJitterPx, cfg.BaselineJitterPx)
			}

			// (b) Subtle wrist-angle drift + wider per-character tilt rotation.
			tiltDeg := 0.0
			if cfg.TiltJitterDeg > 0 {
				wristTilt := lineRhythmWave(cfg.Seed, lineIdx, linePosEm, 1) * cfg.TiltJitterDeg * 0.28
				charTilt := jitterBellUnit(cfg.Seed, idx, 1, 11) * cfg.TiltJitterDeg * 0.92
				tiltDeg = clampRange(wristTilt+charTilt, -cfg.TiltJitterDeg, cfg.TiltJitterDeg)
			}

			// (c) Per-character organic independent X/Y proportion variance:
			//     scaleX ∈ [0.92, 1.08], scaleY ∈ [0.91, 1.09] at default.
			scaleX := 1.0
			scaleY := 1.0
			if organicIntensity > 0 {
				scaleX = 1.0 + jitterBellUnit(cfg.Seed, idx, 4, 14)*0.08*organicIntensity
				scaleY = 1.0 + jitterBellUnit(cfg.Seed, idx, 5, 15)*0.09*organicIntensity
				scaleX = clampRange(scaleX, 0.92, 1.08)
				scaleY = clampRange(scaleY, 0.91, 1.09)
			}

			// (d) Organic horizontal spacing rhythm (±7% of fontSize at default)
			//     plus gentle contextual flow and natural punctuation tightening.
			spacingJitter := 0.0
			if cfg.SpacingJitterPx > 0 {
				scaleFactor := cfg.FontSize / DefaultFontSize
				effSpacingAmp := cfg.SpacingJitterPx * scaleFactor
				rhythmDrift := lineRhythmWave(cfg.Seed, lineIdx, linePosEm, 2) * effSpacingAmp * 0.35
				charSpace := jitterBellUnit(cfg.Seed, idx, 2, 12) * effSpacingAmp * 0.78
				spacingJitter = clampRange(rhythmDrift+charSpace, -effSpacingAmp, effSpacingAmp)
			}

			// Tighten overly spacious full-width CJK punctuation so commas,
			// colons, and exclamation marks flow naturally like marker notes.
			punctLeftShift := 0.0
			punctAdvScale := 1.0
			if isLooseCJKPunct(r) {
				punctLeftShift = -cfg.FontSize * 0.14
				punctAdvScale = 0.70
			}

			// Add subtle natural breathing room at CJK <-> Latin transitions.
			if hasPrevGlyph && prevWasLatin != isLatin {
				penX += cfg.FontSize * 0.08
			}

			if len(contours) > 0 {
				lMinX, lMinY, lMaxX, lMaxY, ok := contoursBounds(contours)
				if ok {
					cx := 0.5 * (lMinX + lMaxX)
					cy := 0.5 * (lMinY + lMaxY)
					halfW := math.Max(0.5*(lMaxX-lMinX), cfg.FontSize*0.25)
					halfH := math.Max(0.5*(lMaxY-lMinY), cfg.FontSize*0.25)

					// (e) Per-character smooth 2D sinusoidal contour hand-tremor warp.
					warpAmp, fx, fy, phx, phy, wAmp := makeContourWarp(cfg.Seed, idx, cfg.FontSize, organicIntensity)

					bounds := transformContoursOrganic(contours, organicTransformParams{
						cx:       cx,
						cy:       cy,
						invHalfW: 1.0 / halfW,
						invHalfH: 1.0 / halfH,
						scaleX:   scaleX,
						scaleY:   scaleY,
						shearX:   penSlantShear,
						tiltRad:  tiltDeg * math.Pi / 180.0,
						tx:       penX + punctLeftShift,
						ty:       lineBaselineY + baselineOffset,
						warpAmp:  warpAmp,
						fx:       fx,
						fy:       fy,
						phx:      phx,
						phy:      phy,
						wAmp:     wAmp,
					})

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

			// Couple advance gently with per-char horizontal scale so wider
			// strokes don't crowd neighbors and narrower strokes tuck in naturally.
			scaledAdv := adv * punctAdvScale * (1.0 + (scaleX-1.0)*0.55)
			step := scaledAdv + spacingJitter
			if adv > 0 && step < adv*0.25 {
				step = adv * 0.25
			}
			penX += step
			prevGlyph = baseGlyphIdx
			prevWasLatin = isLatin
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

// loadGlyphContours loads flattened contours for r, falling back to matched
// handwritten diacritic composition for Esperanto characters when the font
// lacks precomposed codepoints.
func (e *Engine) loadGlyphContours(
	buf *sfnt.Buffer,
	r rune,
	ppem fixed.Int26_6,
	fontSize float64,
	tol, maxEdge float64,
) (contours [][][2]float64, glyphIdx sfnt.GlyphIndex, adv float64, ok bool) {
	gi, err := e.font.GlyphIndex(buf, r)
	if err != nil {
		return nil, 0, 0, false
	}
	if gi != 0 {
		adv = e.glyphAdvance(buf, gi, ppem, fontSize)
		segs, err := e.font.LoadGlyph(buf, gi, ppem, nil)
		if err == nil && len(segs) > 0 {
			contours = flattenSegmentsWithMaxEdge(segs, tol, maxEdge)
		}
		return contours, gi, adv, true
	}

	spec, isComposed := esperantoDiacritics[r]
	if !isComposed {
		// Fall back to font's .notdef glyph if present.
		adv = e.glyphAdvance(buf, 0, ppem, fontSize)
		segs, err := e.font.LoadGlyph(buf, 0, ppem, nil)
		if err == nil && len(segs) > 0 {
			contours = flattenSegmentsWithMaxEdge(segs, tol, maxEdge)
		}
		return contours, 0, adv, true
	}

	baseIdx, err := e.font.GlyphIndex(buf, spec.base)
	if err != nil || baseIdx == 0 {
		return nil, 0, 0, false
	}
	adv = e.glyphAdvance(buf, baseIdx, ppem, fontSize)
	baseSegs, err := e.font.LoadGlyph(buf, baseIdx, ppem, nil)
	if err != nil || len(baseSegs) == 0 {
		return nil, baseIdx, adv, true
	}
	baseContours := flattenSegmentsWithMaxEdge(baseSegs, tol, maxEdge)
	if spec.stripDot {
		baseContours = stripTopDotContour(baseContours)
	}

	accentContours := e.loadDiacriticContours(buf, spec.kind, unicode.IsUpper(spec.base), ppem, fontSize, tol, maxEdge)
	if len(accentContours) > 0 {
		gap := fontSize * 0.055
		if !unicode.IsUpper(spec.base) && !spec.alignUpper && e.defaultStyle == StylePrint {
			// Match Noto Sans SC's native lowercase circumflex optical clearance (as on 'û'/'â').
			gap = fontSize * 0.075
		}
		baseContours = placeDiacriticAbove(baseContours, accentContours, gap, spec.alignUpper)
	}
	return baseContours, baseIdx, adv, true
}

func (e *Engine) loadDiacriticContours(
	buf *sfnt.Buffer,
	kind diacriticKind,
	upper bool,
	ppem fixed.Int26_6,
	fontSize float64,
	tol, maxEdge float64,
) [][][2]float64 {
	var standalone []rune
	var donors []rune
	var fallback []rune
	switch kind {
	case diacriticCircumflex:
		standalone = []rune{'\u02C6'}
		if upper {
			donors = []rune{'Û', 'Ê', 'û', 'î'}
		} else {
			donors = []rune{'û', 'î', 'Û', 'Ê'}
		}
		fallback = []rune{'^'}
	case diacriticBreve:
		standalone = []rune{'\u02D8'}
		if upper {
			donors = []rune{'Ŭ', 'ŭ'}
		} else {
			donors = []rune{'ŭ', 'Ŭ'}
		}
	}

	tryStandalone := func(runes []rune) [][][2]float64 {
		for _, cr := range runes {
			gi, err := e.font.GlyphIndex(buf, cr)
			if err != nil || gi == 0 {
				continue
			}
			segs, err := e.font.LoadGlyph(buf, gi, ppem, nil)
			if err != nil || len(segs) == 0 {
				continue
			}
			if c := flattenSegmentsWithMaxEdge(segs, tol, maxEdge); len(c) > 0 {
				return c
			}
		}
		return nil
	}

	if c := tryStandalone(standalone); len(c) > 0 {
		return c
	}
	for _, dr := range donors {
		gi, err := e.font.GlyphIndex(buf, dr)
		if err != nil || gi == 0 {
			continue
		}
		segs, err := e.font.LoadGlyph(buf, gi, ppem, nil)
		if err != nil || len(segs) == 0 {
			continue
		}
		if c := extractTopDiacriticContour(flattenSegmentsWithMaxEdge(segs, tol, maxEdge)); len(c) > 0 {
			return c
		}
	}
	if c := tryStandalone(fallback); len(c) > 0 {
		return c
	}
	if kind == diacriticBreve {
		return [][][2]float64{
			synthBreveContour(fontSize*0.26, fontSize*0.105, fontSize*0.044),
		}
	}
	return nil
}

func isLatinLike(r rune) bool {
	if r < 0x0250 {
		return true
	}
	_, ok := esperantoDiacritics[r]
	return ok
}

func isLooseCJKPunct(r rune) bool {
	switch r {
	case '，', '。', '！', '？', '：', '；', '、':
		return true
	default:
		return false
	}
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
