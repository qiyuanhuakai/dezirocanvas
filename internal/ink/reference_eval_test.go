//go:build lifteval

package ink

import (
	"bufio"
	"os"
	"strings"
	"testing"
	"time"
)

// Replays are deliberately opt-in. This measures alignment against
// perturbed reference geometry, not recognition of unseen handwriting.
func TestReferenceEvaluation(t *testing.T) {
	const source = "../../hanzi/medians.txt"
	f, err := os.Open(source)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	refs, err := ReadStrokeReferences(f)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	var base, ref [2]recognitionStats
	scan := bufio.NewScanner(f)
	count := 0
	for scan.Scan() {
		if strings.HasPrefix(scan.Text(), "#") {
			continue
		}
		_, pts, ends, err := parseMedianLine(scan.Text())
		if err != nil {
			t.Fatal(err)
		}
		for j := range pts {
			pts[j] = pts[j].Scale(.07)
		}
		var lines [][]Vec2
		from := 0
		for _, last := range append(ends, len(pts)-1) {
			lines = append(lines, pts[from:last+1])
			from = last + 1
		}
		for i, v := range []float64{175, 365} {
			dt := time.Duration(4<<(count%3)) * time.Millisecond
			g, want := pacedGesture(lines, dt, false, uint64(889+count), v)
			got := AnalyzeTransfers(g, 3.5, true)
			base[i].count(g, want, got)
			refined := refs.supplement(g, got, 3.5)
			ref[i].count(g, want, refined)
		}
		count++
	}
	if err := scan.Err(); err != nil {
		t.Fatal(err)
	}
	for i, v := range []int{175, 365} {
		t.Logf("%d paths at %d DIP/s, standalone %s, assisted %s", count, v, base[i], ref[i])
		if ref[i].near < base[i].near || ref[i].other*100 > ref[i].total {
			t.Error("reference alignment regression")
		}
	}
}

// Independent screen-coordinate clock with pixel rounding. Each sample
// is evaluated twice to isolate the incremental effect of the sidecar.
func TestReferenceTempo(t *testing.T) {
	d := loadCorpus(t)
	for _, speed := range []float64{140, 175, 250, 365, 610} {
		var orig, result recognitionStats
		for _, ss := range []map[string][][]Vec2{phaseExamples, writingExamples} {
			for _, lines := range ss {
				for i := range 72 {
					g, want := pacedGesture(lines, time.Duration(4<<(i%3))*time.Millisecond, false, uint64(100+i/3), speed)
					base := AnalyzeTransfers(g, 3.5, true)
					updated := d.supplement(g, base, 3.5)
					orig.count(g, want, base)
					result.count(g, want, updated)
				}
			}
		}
		t.Logf("%.0f DIP/s, standalone %s, assisted %s", speed, orig, result)
		if result.near < orig.near || result.other*100 > result.total || result.broken != 0 {
			t.Error("reference alignment regression")
		}
	}
}
