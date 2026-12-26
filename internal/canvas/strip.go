package canvas

import (
	"time"

	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
)

// A strip advances only when a completed stroke reached the right quarter
// and a NEW press begins in the left quarter. Pauses inside a character and
// return movements inside a single continuous gesture do not split it.
const (
	ZoomTimed  = "timed"
	ZoomStrip  = "strip"
	ZoomManual = "manual"
	stripRight = 0.75
	stripLeft  = 0.25
)

func (z *ZoomBox) CommitMode() string {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.commitMode
}

func (z *ZoomBox) SetCommitMode(mode string) {
	if mode != ZoomTimed && mode != ZoomStrip && mode != ZoomManual {
		return
	}
	z.mu.Lock()
	z.commitMode = mode
	z.stripReady = false
	if mode == ZoomTimed && z.dwellDuration <= 0 {
		z.dwellDuration = DefaultZoomDwellDuration
	}
	schedule := z.restartDwellLocked()
	msg := z.formatStatusTextLocked(z.peekLocale())
	z.mu.Unlock()
	z.sigMu.Lock()
	z.commitModeSig.Set(mode)
	z.sigMu.Unlock()
	z.setStatusText(msg)
	if schedule {
		z.scheduleDwellTimer()
	}
	z.Repaint()
}

// A press can both commit a finished strip and start fresh ink. Run host
// callbacks only after releasing the pad lock.
type zoomChange struct {
	batch    []*ink.Stroke
	schedule bool
	edited   bool
}

func (z *ZoomBox) dispatch(change zoomChange) {
	if len(change.batch) > 0 && z.onCommit != nil {
		z.onCommit(change.batch)
	}
	if change.edited || len(change.batch) > 0 {
		z.notifyHistory()
	}
	if change.schedule {
		z.scheduleDwellTimer()
	}
}

// takePendingLocked never touches the active stroke. For a strip return,
// subtract the actual new pen-down offset so blank margins do not
// accumulate between batches. Manual commits use the usual compact advance.
func (z *ZoomBox) takePendingLocked(now time.Time, nextX float64) []*ink.Stroke {
	if len(z.pendingStrokes) == 0 {
		return nil
	}
	batch := make([]*ink.Stroke, 0, len(z.pendingStrokes))
	bounds := ink.EmptyRect()
	for _, s := range z.pendingStrokes {
		st := s.Transform(1, 1, z.anchor.X, z.anchor.Y)
		if st.Style.Mode == ink.ToolLaser {
			st.FinishedAt = now
		}
		batch = append(batch, st)
		bounds = bounds.Union(st.Bounds)
	}
	z.resetBatchLocked()
	z.commitCount++
	z.advanceAnchorLocked(bounds, nextX)
	return batch
}
