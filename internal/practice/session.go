// Package practice runs local paired comparisons. Scores contain no raw
// trajectories, screen coordinates, wall-clock timestamps or device IDs.
package practice

import (
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
)

var prompts = [...]string{"永", "我", "桃花", "x² + y² = r²", "A → B", "速度 = 路程 ÷ 时间"}

const trials = len(prompts) * 2

type result struct {
	prompt                   string
	continuous               bool
	elapsed                  time.Duration
	presses, rewrites, edits int
	legible, feel            int
}

func (r result) mode() string {
	if r.continuous {
		return "连续书写"
	}
	return "普通鼠标"
}

// Present each task twice, alternating AB and BA. Invert the first
// condition on a second round to further reduce order effects.
func trial(index int, reverse bool) result {
	pair := index / 2
	return result{prompt: prompts[pair], continuous: ((index % 2) != (pair % 2)) != reverse}
}

type attempt struct {
	result
	start    time.Time
	visible  int
	newestID uint64
}

func (a attempt) ready() bool { return a.visible > 0 && a.legible != 0 && a.feel > 0 }

// Include pauses between strokes and retries but exclude rating time.
// The document may also notify on a toolbar refresh without an ink change.
func (a *attempt) observe(strokes []*ink.Stroke, now time.Time, rewrite bool) {
	n := len(strokes)
	// Replacing a gesture gives it a new ID without moving it to the end.
	// A correction to an earlier character must also invalidate ratings.
	var id uint64
	for _, st := range strokes {
		id = max(id, st.ID)
	}
	if n == a.visible && id == a.newestID {
		return
	}
	if n > a.visible && strokes[n-1].Input != nil {
		last := strokes[n-1]
		if a.start.IsZero() {
			a.start = last.Input.DownAt
		}
		a.presses++
		now = last.Input.UpAt
	} else if rewrite {
		a.rewrites++
	} else {
		a.edits++ // Removing a gesture, changing a link or undoing a change.
	}
	if !a.start.IsZero() {
		a.elapsed = max(a.elapsed, now.Sub(a.start))
	}
	a.visible, a.newestID = n, id
	a.legible, a.feel = 0, 0
}

type totals struct {
	elapsed                                        time.Duration
	count, presses, rewrites, edits, legible, feel int
}

func sum(rows []result, continuous bool) (s totals) {
	for _, r := range rows {
		if r.continuous != continuous {
			continue
		}
		s.count++
		s.elapsed += r.elapsed
		s.presses += r.presses
		s.rewrites += r.rewrites
		s.edits += r.edits
		if r.legible > 0 {
			s.legible++
		}
		s.feel += r.feel
	}
	return
}

func table(rows []result) string {
	var buf strings.Builder
	w := csv.NewWriter(&buf)
	w.Comma = '\t'
	w.UseCRLF = true
	w.Write([]string{"顺序", "题目", "模式", "用时（秒）", "按下次数", "整题重写", "撤销与改线", "自评可辨", "跟手感（1–5）"})
	for i, r := range rows {
		readable := "否"
		if r.legible > 0 {
			readable = "是"
		}
		w.Write([]string{strconv.Itoa(i + 1), r.prompt, r.mode(), fmt.Sprintf("%.3f", r.elapsed.Seconds()), strconv.Itoa(r.presses),
			strconv.Itoa(r.rewrites), strconv.Itoa(r.edits), readable, strconv.Itoa(r.feel)})
	}
	w.Flush()
	return buf.String()
}
