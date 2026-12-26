package ink

import (
	"bufio"
	"errors"
	"io"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Each stroke reference is a single path including the between-stroke
// moves. Search first by its inexpensive fixed-length signature, then
// compare position and local direction with dynamic time warping.
const (
	signatureSize    = 40
	maxTemplateSteps = 144
)

type referenceSignature [signatureSize * 2]float32
type normalizedPath struct {
	pts    []Vec2
	arc    []float64
	length float64
}

// Normalize each axis independently but avoid amplifying tiny deviations
// in an almost horizontal or vertical stroke.
func normalizePath(pts []Vec2) normalizedPath {
	low, hi := pts[0], pts[0]
	for _, p := range pts {
		low.X = min(low.X, p.X)
		low.Y = min(low.Y, p.Y)
		hi.X = max(hi.X, p.X)
		hi.Y = max(hi.Y, p.Y)
	}
	size := hi.Sub(low)
	ctr := low.Add(hi).Scale(.5)
	floor := max(1, .3*max(size.X, size.Y))
	x, y := 1/max(floor, size.X), 1/max(floor, size.Y)
	points := make([]Vec2, len(pts))
	arc := make([]float64, len(pts))
	for k, p := range pts {
		points[k] = Vec2{(p.X - ctr.X) * x, (p.Y - ctr.Y) * y}
		if k > 0 {
			arc[k] = arc[k-1] + points[k].Dist(points[k-1])
		}
	}
	return normalizedPath{points, arc, arc[len(arc)-1]}
}

func (n normalizedPath) sample(frac float64, hint *int) Vec2 {
	target := n.length * frac
	for *hint+2 < len(n.pts) && n.arc[*hint+1] < target {
		(*hint)++
	}
	j := *hint
	return n.pts[j].Lerp(n.pts[j+1], (target-n.arc[j])/max(1e-8, n.arc[j+1]-n.arc[j]))
}

func (n normalizedPath) signature() (s referenceSignature) {
	j := 0
	for k := range signatureSize {
		p := n.sample((float64(k)+.5)/signatureSize, &j)
		s[2*k] = float32(p.X)
		s[2*k+1] = float32(p.Y)
	}
	return
}

type directionSample struct{ x, y, u, v float32 }

func (n normalizedPath) frames(size int) []directionSample {
	out := make([]directionSample, size)
	last, j := n.pts[0], 0
	for k := range out {
		p := n.sample(float64(k+1)/float64(size), &j)
		d := p.Sub(last).Norm()
		out[k] = directionSample{float32((last.X + p.X) / 2), float32((last.Y + p.Y) / 2), float32(d.X), float32(d.Y)}
		last = p
	}
	return out
}

type hanziEntry struct {
	name   rune
	length float32
	path   []directionSample
	gaps   [][2]float64
}

// StrokeReferences contains optional read-only geometric data. It
// supplies evidence for gaps and never supplies coordinates for ink.
type StrokeReferences struct {
	sig     []referenceSignature
	entries []hanziEntry
}

// ReadStrokeReferences loads a bounded UTF-8 median table. Keep using
// the standalone classifier if optional data is absent or malformed.
func ReadStrokeReferences(r io.Reader) (*StrokeReferences, error) {
	input := &io.LimitedReader{R: r, N: 12 << 20}
	reader := bufio.NewScanner(input)
	dict := new(StrokeReferences)
	for reader.Scan() {
		line := reader.Text()
		if strings.HasPrefix(line, "#") || line == "" {
			continue
		}
		name, pts, ends, err := parseMedianLine(line)
		if err != nil || len(dict.entries) >= 11000 {
			return nil, errInvalidTable
		}
		np := normalizePath(pts)
		if np.length < .001 {
			continue
		}
		entry := hanziEntry{name: name, length: float32(np.length)}
		for _, j := range ends {
			entry.gaps = append(entry.gaps, [2]float64{np.arc[j] / np.length, np.arc[j+1] / np.length})
		}
		entry.path = np.frames(min(maxTemplateSteps, max(40, int(np.length*12))))
		dict.sig = append(dict.sig, np.signature())
		dict.entries = append(dict.entries, entry)
	}
	if err := reader.Err(); err != nil {
		return nil, err
	}
	if input.N <= 0 || len(dict.entries) == 0 {
		return nil, errInvalidTable
	}
	return dict, nil
}

type rankedPath struct {
	index int
	score float32
}

// Screen by path length and squared position differences. Keep only
// the best few matches for the quadratic alignment step.
func (d *StrokeReferences) top(np normalizedPath) []rankedPath {
	sample := np.signature()
	length := float32(np.length)
	const keep = 32
	top := make([]rankedPath, 0, keep+1)
	worst := float32(1e5)
	for j := range d.sig {
		diff := (d.entries[j].length - length) / (length + .2)
		if diff < -.48 || diff > .7 {
			continue
		}
		total := diff * diff * .12 * signatureSize
		for k, x := range sample {
			delta := x - d.sig[j][k]
			total += delta * delta
		}
		if total >= worst {
			continue
		}
		i := len(top)
		top = append(top, rankedPath{})
		for i > 0 && top[i-1].score > total {
			top[i] = top[i-1]
			i--
		}
		top[i] = rankedPath{j, total}
		if len(top) >= keep {
			top = top[:keep]
			worst = top[keep-1].score
		}
	}
	return top
}

// Compute a monotone alignment. A small cost on repeated samples
// discourages collapsing whole strokes onto a single corner.
func alignPath(template, query []directionSample, mem []float32) (float32, []float32) {
	n, m := len(template), len(query)
	stride := m + 1
	cost := mem[:(n+1)*stride]
	for j := 1; j <= m; j++ {
		cost[j] = 1e6
	}
	cost[0] = 0
	for i, a := range template {
		row, prev := cost[(i+1)*stride:], cost[i*stride:]
		row[0] = 1e6
		for j, b := range query {
			x, y := a.x-b.x, a.y-b.y
			dir := max(float32(0), 1-a.u*b.u-a.v*b.v)
			delta := x*x + y*y + .035*dir
			row[j+1] = delta + min(prev[j], min(prev[j+1], row[j])+.003)
		}
	}
	return cost[len(cost)-1] * 2 / float32(m+n), cost
}

// Project pen-up landmarks from normalized reference arc length to the
// observed path. These projections must still match real turns.
func backtrace(cost []float32, n, m int) []float64 {
	ix := make([]float64, n+1)
	i, j := n, m
	for i > 0 && j > 0 {
		ix[i] = float64(j) / float64(m)
		prev := cost[(i-1)*(m+1):]
		a, b, c := prev[j-1], prev[j]+.003, prev[j+m+1]+.003
		if a <= min(b, c) {
			i--
			j--
		} else if b < c {
			i--
		} else {
			j--
		}
	}
	return ix
}

func (d *StrokeReferences) match(pts []Vec2) (*hanziEntry, float32, float32, [][2]int) {
	np := normalizePath(pts)
	top := d.top(np)
	if len(top) < 2 {
		return nil, 0, 0, nil
	}
	query := np.frames(min(160, max(48, int(np.length*14))))
	mem := make([]float32, (maxTemplateSteps+1)*(len(query)+1))
	for i, t := range top {
		e := &d.entries[t.index]
		score, _ := alignPath(e.path, query, mem)
		diff := (e.length - float32(np.length)) / (float32(np.length) + .2)
		top[i].score = score + diff*diff*.035
	}
	sort.Slice(top, func(i, j int) bool { return top[i].score < top[j].score })
	t := top[0]
	e := &d.entries[t.index]
	_, cost := alignPath(e.path, query, mem)
	ix := backtrace(cost, len(e.path), len(query))
	frac := func(f float64) float64 {
		x := f * float64(len(e.path))
		i := min(int(x), len(e.path)-1)
		return ix[i] + (ix[i+1]-ix[i])*(x-float64(i))
	}
	closest := func(f float64) int {
		a := np.length * frac(f)
		i := sort.SearchFloat64s(np.arc, a)
		if i > 0 && (i >= len(np.arc) || a-np.arc[i-1] < np.arc[i]-a) {
			i--
		}
		return i
	}
	var links [][2]int
	for _, g := range e.gaps {
		links = append(links, [2]int{closest(g[0]), closest(g[1])})
	}
	return e, t.score, top[1].score, links
}

var errInvalidTable = errors.New("invalid pen reference data")

func parseMedianLine(line string) (rune, []Vec2, []int, error) {
	if len(line) > 8192 {
		return 0, nil, nil, errInvalidTable
	}
	name, n := utf8.DecodeRuneInString(line)
	if name == utf8.RuneError || n < 3 || len(line) <= n || line[n] != ' ' {
		return 0, nil, nil, errInvalidTable
	}
	var pts []Vec2
	var ends []int
	for _, s := range strings.Fields(line[n:]) {
		if s == "|" {
			if len(pts) == 0 || (len(ends) > 0 && ends[len(ends)-1] == len(pts)-1) || len(ends) >= 64 {
				return 0, nil, nil, errInvalidTable
			}
			ends = append(ends, len(pts)-1)
			continue
		}
		x, y, ok := strings.Cut(s, ",")
		a, e1 := strconv.Atoi(x)
		b, e2 := strconv.Atoi(y)
		if !ok || e1 != nil || e2 != nil || a < -2000 || a > 2000 || b < -2000 || b > 2000 {
			return 0, nil, nil, errInvalidTable
		}
		pts = append(pts, Vec2{float64(a), float64(b)})
	}
	if len(pts) < 2 || len(pts) > 512 {
		return 0, nil, nil, errInvalidTable
	}

	if len(ends) > 0 && ends[len(ends)-1] >= len(pts)-1 {
		return 0, nil, nil, errInvalidTable
	}
	return name, pts, ends, nil
}
