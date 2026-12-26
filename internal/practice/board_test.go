package practice

import (
	"encoding/csv"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
)

func TestPracticeFlow(t *testing.T) {
	for _, size := range [][2]int{{1000, 690}, {810, 510}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			copied := ""
			b := New(func(s string) error { copied = s; return nil })
			tester := ui.NewTester(func() { b.Mount(ui.Current()) }, float32(size[0]), float32(size[1]))
			defer tester.Close()
			tester.Frame()
			click := func(s string) {
				t.Helper()
				if err := tester.Click(s); err != nil {
					t.Fatalf("click %s: %v", s, err)
				}
				tester.Frame()
			}
			draw := func() {
				t.Helper()
				tester.Drag(ui.Point{X: 140, Y: 250}, ui.Point{X: 450, Y: 275})
				tester.Frame()
			}

			for i := range trials {

				c := b.current
				if c == nil || c.Document().Count() != 0 || c.ContinuousMode() != trial(i, false).continuous {
					t.Fatalf("trial %d: missing or stale canvas", i)
				}
				draw()
				if c.Document().Count() != 1 {
					t.Fatalf("trial %d: drag outside paper", i)
				}
				st := c.Document().Strokes()[0]
				style := st.Style
				if st.Input == nil || st.Input.Gain != 1 || style.Thinning != 0 || style.StartTaper != 0 || style.EndTaper != 0 ||
					style.Smoothing != 0 || style.Continuous != trial(i, false).continuous || c.PredictionEnabled() || c.BeautifyEnabled() {
					t.Fatalf("conditions do not match %+v", style)
				}
				if i == 0 {
					click("撤销")
					draw()
					click("重写")
					draw()
				}
				click("可辨")
				click("4")

				if i < trials-1 {
					click("下一题")
				} else {
					click("查看对照")
				}
				if b.page.Peek() != i+1 {
					t.Fatalf("stalled after trial %d", i)
				}
			}

			if copied != "" || len(b.rows) != trials || b.current != nil {
				t.Fatal("unexpected persistence or missing report")
			}
			if r := b.rows[0]; r.presses != 3 || r.rewrites != 1 || r.edits != 1 || r.feel != 4 || r.legible != 1 {
				t.Fatalf("incorrect counts %+v", r)
			}
			if got := sum(b.rows, true); got.presses != 6 || got.legible != 6 || got.feel != 24 || got.count != 6 {
				t.Fatalf("bad totals %+v", got)
			}
			click("复制表格")
			r := csv.NewReader(strings.NewReader(copied))
			r.Comma = '\t'
			rows, err := r.ReadAll()
			if err != nil || len(rows) != 13 || len(rows[0]) != 9 || rows[1][1] != "永" || rows[1][4] != "3" {
				t.Fatalf("bad table %v %s", err, copied)
			}
			click("交换顺序再试")
			if b.current == nil || !b.current.ContinuousMode() || len(b.rows) != 0 {
				t.Fatal("new round should reverse the first condition")
			}

		})
	}
}

func TestAttemptTimingAndCorrection(t *testing.T) {
	start := time.Unix(100, 0)
	gesture := func(id uint64, down, up time.Duration) *ink.Stroke {
		return &ink.Stroke{ID: id, Input: &ink.StrokeInput{DownAt: start.Add(down), UpAt: start.Add(up)}}
	}
	a := attempt{}
	first := gesture(1, 0, time.Second)
	a.observe([]*ink.Stroke{first}, start.Add(2*time.Second), false)
	a.observe([]*ink.Stroke{first}, start.Add(3*time.Second), false)
	if a.presses != 1 || a.elapsed != time.Second || a.ready() {
		t.Fatal("rating or paint time was included")
	}
	a.observe(nil, start.Add(4*time.Second), true)
	last := gesture(2, 5*time.Second, 7*time.Second)
	a.observe([]*ink.Stroke{last}, start.Add(10*time.Second), false)
	if a.presses != 2 || a.elapsed != 7*time.Second {
		t.Fatal("retry excluded earlier attempt")
	}
	a.feel = 4
	a.legible = 1
	if !a.ready() {
		t.Fatal("complete assessment should enable the next prompt")
	}
	corrected := last.Clone()
	corrected.ID = 3
	a.observe([]*ink.Stroke{corrected}, start.Add(12*time.Second), false)
	if a.ready() || a.edits != 1 || a.presses != 2 || a.elapsed != 12*time.Second {
		t.Fatal("a correction should reset the assessment without counting a new press")
	}
	next := gesture(4, 13*time.Second, 14*time.Second)
	a.observe([]*ink.Stroke{corrected, next}, start.Add(15*time.Second), false)
	a.legible, a.feel = 1, 4
	revised := corrected.Clone()
	revised.ID = 5
	a.observe([]*ink.Stroke{revised, next}, start.Add(16*time.Second), false)
	if a.ready() || a.edits != 2 || a.presses != 3 || a.elapsed != 16*time.Second {
		t.Fatal("editing the first character of a pair went unnoticed")
	}
	a.observe([]*ink.Stroke{corrected, next}, start.Add(17*time.Second), false)
	a.observe([]*ink.Stroke{corrected}, start.Add(18*time.Second), false)
	if a.edits != 4 || a.presses != 3 || a.rewrites != 1 {
		t.Fatalf("undoing an edit or a pen press should count exactly once: %+v", a)
	}
}

func TestOrderBalance(t *testing.T) {
	for i := range trials {
		a, b := trial(i, false), trial(i^1, false)
		if a.prompt != b.prompt || a.continuous == b.continuous || a.continuous == trial(i, true).continuous {
			t.Fatalf("unbalanced order at %d", i)
		}
	}
}
