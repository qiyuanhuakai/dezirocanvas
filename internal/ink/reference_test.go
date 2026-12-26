package ink

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// Two hand-plotted paths suffice to exercise both retrieval and alignment.
// The test does not depend on system fonts or a platform ink recognizer.
const referenceFixture = `# hand-plotted samples
三 10,10 50,10 | 15,30 45,30 | 5,50 55,50
川 10,10 10,50 | 30,15 30,45 | 50,5 50,55
`

func TestStrokeReferenceInput(t *testing.T) {
	for _, bad := range []string{"", "# only a comment", "A 0,0 5,5", "字 | 0,0 5,5", "字 0,0 1,0 | | 1,3", "字 1,2 3,4 |", "字 1,1 1,1", "字 0,0 n,5", "字 0,0 3000,1", "字 0,0 1,1" + strings.Repeat(" ", 8192)} {
		if r, err := ReadStrokeReferences(strings.NewReader(bad)); r != nil || err == nil {
			t.Errorf("invalid reference accepted, length %d", len(bad))
		}
	}
}

func TestReferenceAddsOnlySupportedGaps(t *testing.T) {
	refs, err := ReadStrokeReferences(strings.NewReader(referenceFixture))
	if err != nil {
		t.Fatal(err)
	}
	g := newGesture(10, 10)
	var all []Transfer
	goTo := func(x, y float64, lift bool) {
		a := len(g) - 1
		b := g.move(x, y, 175, 8*time.Millisecond)
		if lift {
			all = append(all, Transfer{From: a, To: b, Confirmed: true})
		}
	}
	bars := func(x float64) {
		goTo(x+50, 10, false)
		goTo(x+15, 30, true)
		goTo(x+45, 30, false)
		goTo(x+5, 50, true)
		goTo(x+55, 50, false)
	}
	bars(0)
	check := func(base []Transfer) {
		t.Helper()
		st := BuildStroke(g, StrokeStyle{Mode: ToolPen, Continuous: true, BaseWidth: 3.5}, nil)
		st.Transfers = slices.Clone(base)
		st.renderContinuous(true)
		pts := slices.Clone(st.Points)
		refs.RefineTransfers(st)
		if !reflect.DeepEqual(st.Transfers, all) || !reflect.DeepEqual(pts, st.Points) || len(st.SubStrokes) != len(all)+1 {
			t.Fatalf("expected original samples and gaps %v, got %v", all, st.Transfers)
		}
		for _, mode := range []string{"manual", "regular", "restored", "unsupported", "missing"} {
			st.Transfers = slices.Clone(base)
			r := refs
			st.Style.ManualTransfers, st.Style.Continuous = mode == "manual", mode != "regular"
			switch mode {
			case "restored":
				st.Transfers[0].Restored = true
			case "unsupported":
				st.Transfers = nil
			case "missing":
				r = nil
			}
			before := slices.Clone(st.Transfers)
			r.RefineTransfers(st)
			if !reflect.DeepEqual(st.Transfers, before) {
				t.Fatalf("%s: overwrote existing ink", mode)
			}
		}
	}
	check(all[:1])
	goTo(80, 10, true)
	bars(70)
	check([]Transfer{all[0], all[2], all[3]})
}

func loadCorpus(t testing.TB) *StrokeReferences {
	t.Helper()
	f, err := os.Open("../../hanzi/medians.txt")
	if os.IsNotExist(err) {
		t.Skip("optional local reference table is not installed")
	}
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	refs, err := ReadStrokeReferences(f)
	if err != nil || len(refs.entries) != 9574 {
		t.Fatalf("incomplete reference table: %v", err)
	}
	return refs
}

func TestPackagedReferences(t *testing.T) {
	d := loadCorpus(t)
	var base, adjusted recognitionStats
	for _, set := range []map[string][][]Vec2{writingExamples, phaseExamples} {
		for _, example := range set {
			for i := range 4 {
				g, truth := pacedGesture(example, 8*time.Millisecond, false, uint64(100+i), 175)
				got := AnalyzeTransfers(g, 3.5, true)
				next := d.supplement(g, got, 3.5)
				base.count(g, truth, got)
				adjusted.count(g, truth, next)
				last := 0
				for _, gap := range next {
					if gap.From <= last || gap.From >= gap.To || gap.To >= len(g)-1 {
						t.Fatalf("invalid transfers: %v", next)
					}
					last = gap.To
				}
			}
		}
	}
	if adjusted.broken != 0 || adjusted.other > base.other || adjusted.near <= base.near {
		t.Fatalf("standalone %s, assisted %s", base, adjusted)
	}
}

func BenchmarkContinuousReleaseReference(b *testing.B) {
	d := loadCorpus(b)
	for _, word := range []string{"我", "桃花"} {
		g, _ := pacedGesture(writingExamples[word], 8*time.Millisecond, false, 100, 175)
		b.Run(word, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				st := BuildStroke(g, StrokeStyle{Mode: ToolPen, Continuous: true, BaseWidth: 3.5}, nil)
				d.RefineTransfers(st)
			}
		})
	}
}
