package canvas

import (
	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
)

// A pad edit either appends one gesture (before == nil) or replaces one
// immutable gesture after a correction. Undo never duplicates the raw trace.
type padEdit struct {
	index         int
	before, after *ink.Stroke
}

func (z *ZoomBox) recordEditLocked(index int, st *ink.Stroke) {
	edit := padEdit{index: index, after: st}
	if index < len(z.pendingStrokes) {
		edit.before = z.pendingStrokes[index]
		z.pendingStrokes[index] = st
	} else {
		z.pendingStrokes = append(z.pendingStrokes, st)
	}
	clear(z.edits[z.applied:])
	z.edits = append(z.edits[:z.applied], edit)
	z.applied++
}

func (z *ZoomBox) resetBatchLocked() {
	z.correction = correctionPointer{}
	z.edits = nil
	z.applied = 0
	z.pendingStrokes = nil
	z.stripReady = false
}

// While a batch has its own undo or redo history, keep the main canvas
// untouched. Enter (even on an emptied batch) or Esc ends that edit session.
func (z *ZoomBox) history() (local, undo, redo bool) {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.open && len(z.edits) > 0, z.applied > 0, z.applied < len(z.edits)
}

func (z *ZoomBox) notifyHistory() {
	if z.onHistoryChange != nil {
		z.onHistoryChange()
	}
}

func (z *ZoomBox) stepHistory(redo bool) (local, changed bool) {
	z.mu.Lock()
	if !z.open || len(z.edits) == 0 {
		z.mu.Unlock()
		return false, false
	}
	if z.input.IsDrawing() || (redo && z.applied == len(z.edits)) || (!redo && z.applied == 0) {
		z.mu.Unlock()
		return true, false
	}
	if redo {
		edit := z.edits[z.applied]
		if edit.before == nil {
			z.pendingStrokes = append(z.pendingStrokes, edit.after)
		} else {
			z.pendingStrokes[edit.index] = edit.after
		}
		z.applied++
	} else {
		z.applied--
		edit := z.edits[z.applied]
		if edit.before == nil {
			z.pendingStrokes = z.pendingStrokes[:edit.index]
		} else {
			z.pendingStrokes[edit.index] = edit.before
		}
	}
	z.stripReady = false
	if z.commitMode == ZoomStrip {
		for _, st := range z.pendingStrokes {
			if st.Bounds.MaxX*z.scale >= stripRight*z.padWidth {
				z.stripReady = true
				break
			}
		}
	}
	schedule := z.restartDwellLocked()
	msg := z.formatStatusTextLocked(z.peekLocale())
	z.mu.Unlock()
	z.setStatusText(msg)
	if schedule {
		z.scheduleDwellTimer()
	}
	z.notifyHistory()
	if z.onStateChange != nil {
		z.onStateChange()
	}
	z.Repaint()
	return true, true
}

func (z *ZoomBox) restartDwellLocked() bool {
	z.cancelDwellTimerLocked()
	z.dwellPending = z.open && z.commitMode == ZoomTimed && z.dwellDuration > 0 && !z.input.IsDrawing() && !z.correction.down && len(z.pendingStrokes) > 0
	if z.dwellPending {
		z.lastPenUpTime = z.nowLocked()
	}
	return z.dwellPending
}
