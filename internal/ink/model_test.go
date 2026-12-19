package ink

import (
	"math"
	"sync"
	"testing"
	"time"
)

func TestColorPacking(t *testing.T) {
	c := PackRGBA(0xE6, 0x39, 0x46, 0xCC)
	if c != RGBA(0xE6, 0x39, 0x46, 0xCC) {
		t.Fatalf("PackRGBA mismatch: %#x", c)
	}
	r, g, b, a := UnpackRGBA(c)
	if r != 0xE6 || g != 0x39 || b != 0x46 || a != 0xCC {
		t.Fatalf("UnpackRGBA got (%x,%x,%x,%x)", r, g, b, a)
	}

	argb := ToARGB(c)
	if argb != 0xCCE63946 {
		t.Fatalf("ToARGB got %#x, want 0xCCE63946", argb)
	}
	if FromARGB(argb) != c {
		t.Fatalf("FromARGB roundtrip failed")
	}

	half := WithOpacity(RGB(255, 100, 50), 0.5)
	_, _, _, ha := UnpackRGBA(half)
	if ha < 127 || ha > 128 {
		t.Fatalf("WithOpacity(0.5) alpha=%d, want 127 or 128", ha)
	}
}

func TestRectHelpers(t *testing.T) {
	e := EmptyRect()
	if !e.IsEmpty() || e.Width() != 0 || e.Height() != 0 {
		t.Fatalf("EmptyRect should be empty: %+v", e)
	}
	if e.Contains(0, 0) || e.Intersects(Rect{0, 0, 10, 10}) || e.IntersectsCircle(0, 0, 5) {
		t.Fatalf("EmptyRect should not contain or intersect anything")
	}

	r := e.IncludePoint(10, 20).IncludePoint(50, 80)
	if r.Width() != 40 || r.Height() != 60 {
		t.Fatalf("unexpected rect dims: %+v", r)
	}
	c := r.Center()
	if c.X != 30 || c.Y != 50 {
		t.Fatalf("unexpected center: %+v", c)
	}
	if !r.Contains(30, 50) || r.Contains(9, 50) {
		t.Fatalf("Contains check failed")
	}
	if !r.IntersectsCircle(55, 50, 6) {
		t.Fatalf("circle should touch rect right edge")
	}
	if r.IntersectsCircle(60, 50, 5) {
		t.Fatalf("circle should miss rect")
	}
}

func makeLineStroke(x0, y0, x1, y1 float64, style StrokeStyle, t0 time.Time) *Stroke {
	pts := make([]RawPoint, 16)
	for i := range pts {
		u := float64(i) / float64(len(pts)-1)
		pts[i] = RawPoint{
			X: x0 + (x1-x0)*u,
			Y: y0 + (y1-y0)*u,
			T: t0.Add(time.Duration(i) * 10 * time.Millisecond),
		}
	}
	return BuildStroke(pts, style, nil)
}

func TestDocumentUndoRedoClear(t *testing.T) {
	doc := NewDocument()
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	if doc.CanUndo() || doc.CanRedo() || doc.Undo() || doc.Redo() {
		t.Fatalf("empty doc should not undo/redo")
	}

	s1 := makeLineStroke(0, 0, 100, 0, DefaultPenStyle(), t0)
	s2 := makeLineStroke(0, 50, 100, 50, DefaultHighlighterStyle(), t0)
	id1 := doc.Push(s1)
	id2 := doc.Push(s2)
	if id1 == 0 || id2 <= id1 {
		t.Fatalf("expected increasing IDs, got %d, %d", id1, id2)
	}
	if doc.Count() != 2 || !doc.CanUndo() || doc.CanRedo() {
		t.Fatalf("unexpected state after push: count=%d undo=%v redo=%v", doc.Count(), doc.CanUndo(), doc.CanRedo())
	}

	if !doc.Undo() || doc.Count() != 1 || !doc.CanRedo() {
		t.Fatalf("undo failed: count=%d", doc.Count())
	}
	if !doc.Redo() || doc.Count() != 2 || doc.CanRedo() {
		t.Fatalf("redo failed: count=%d", doc.Count())
	}

	// Undo then Push must clear redo stack.
	doc.Undo()
	s3 := makeLineStroke(0, 100, 100, 100, DefaultPenStyle(), t0)
	doc.Push(s3)
	if doc.CanRedo() || doc.Count() != 2 {
		t.Fatalf("push after undo should clear redo stack")
	}

	// Clear should be undoable.
	if !doc.Clear() || doc.Count() != 0 {
		t.Fatalf("Clear failed")
	}
	if !doc.Undo() || doc.Count() != 2 {
		t.Fatalf("Undo after Clear should restore all strokes, got %d", doc.Count())
	}
}

func TestDocumentWholeStrokeEraser(t *testing.T) {
	doc := NewDocument()
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	sTop := makeLineStroke(10, 20, 200, 20, DefaultPenStyle(), t0)
	sBot := makeLineStroke(10, 200, 200, 200, DefaultPenStyle(), t0)

	// Also add a hollow snapped rectangle to ensure center miss & edge hit work.
	rectShape := &SnappedShape{
		Kind: ShapeRect,
		Rect: Rect{MinX: 300, MinY: 100, MaxX: 450, MaxY: 250},
	}
	sRect := BuildStroke([]RawPoint{{X: 300, Y: 100, T: t0}, {X: 450, Y: 250, T: t0}}, DefaultPenStyle(), rectShape)

	doc.Push(sTop)
	doc.Push(sBot)
	doc.Push(sRect)

	// Miss everything (including center of hollow rectangle).
	if removed := doc.EraseAt(375, 175, 10); len(removed) != 0 {
		t.Fatalf("eraser at center of hollow rect should miss, removed %d", len(removed))
	}
	if removed := doc.EraseAt(100, 100, 10); len(removed) != 0 {
		t.Fatalf("eraser in empty space should miss")
	}

	// Hit top line.
	removed := doc.EraseAt(100, 22, 8)
	if len(removed) != 1 || removed[0].ID != sTop.ID {
		t.Fatalf("expected to erase sTop, removed=%v", removed)
	}
	if doc.Count() != 2 {
		t.Fatalf("expected 2 strokes left, got %d", doc.Count())
	}

	// Hit edge of hollow rectangle.
	removedRect := doc.EraseAt(300, 175, 6)
	if len(removedRect) != 1 || removedRect[0].ID != sRect.ID {
		t.Fatalf("expected to erase hollow rect on edge hit")
	}
	if doc.Count() != 1 {
		t.Fatalf("expected 1 stroke left, got %d", doc.Count())
	}

	// Undo restores the erased rectangle.
	if !doc.Undo() || doc.Count() != 2 {
		t.Fatalf("Undo should restore erased stroke")
	}
}

func TestDocumentLaserFadeOut(t *testing.T) {
	doc := NewDocument()
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	laser := makeLineStroke(0, 0, 120, 0, DefaultLaserStyle(), t0)
	laser.FinishedAt = t0.Add(200 * time.Millisecond)
	doc.Push(laser)

	// Laser must NOT pollute persistent stroke count or Undo stack.
	if doc.Count() != 0 || doc.CanUndo() {
		t.Fatalf("laser stroke must not enter persistent undo stack")
	}

	// Right at finish -> alpha == 1.0
	active := doc.ActiveLasers(laser.FinishedAt)
	if len(active) != 1 || math.Abs(active[0].Alpha-1.0) > 1e-6 {
		t.Fatalf("at t=0 expected alpha=1.0, got %+v", active)
	}

	// Midpoint (750ms after FinishedAt) -> smoothly ~0.5
	mid := doc.ActiveLasers(laser.FinishedAt.Add(750 * time.Millisecond))
	if len(mid) != 1 || mid[0].Alpha <= 0.45 || mid[0].Alpha >= 0.55 {
		t.Fatalf("at 750ms expected alpha near 0.5, got %+v", mid)
	}

	// Just before 1.5s -> strictly decreasing and > 0
	late := doc.ActiveLasers(laser.FinishedAt.Add(1400 * time.Millisecond))
	if len(late) != 1 || late[0].Alpha <= 0 || late[0].Alpha >= mid[0].Alpha {
		t.Fatalf("at 1400ms expected small positive alpha < mid, got %+v", late)
	}

	// At 1.5s -> pruned completely
	expired := doc.ActiveLasers(laser.FinishedAt.Add(1500 * time.Millisecond))
	if len(expired) != 0 {
		t.Fatalf("at 1500ms laser should be expired & pruned, got %d", len(expired))
	}
	if doc.HasActiveLasers(laser.FinishedAt.Add(1500 * time.Millisecond)) {
		t.Fatalf("HasActiveLasers should be false after prune")
	}
}

func TestStrokeTransformZoomBoxScale(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	s := makeLineStroke(0, 0, 250, 100, DefaultPenStyle(), t0)
	scaled := s.Transform(1.0/2.5, 1.0/2.5, 400, 300)

	if len(scaled.Points) != len(s.Points) {
		t.Fatalf("point count changed after Transform")
	}
	last := scaled.Points[len(scaled.Points)-1]
	if math.Abs(last.X-500) > 1e-6 || math.Abs(last.Y-340) > 1e-6 {
		t.Fatalf("unexpected transformed end point: %+v", last)
	}
	if math.Abs(scaled.Style.BaseWidth-s.Style.BaseWidth/2.5) > 1e-6 {
		t.Fatalf("BaseWidth not scaled properly: got %f", scaled.Style.BaseWidth)
	}
	if len(scaled.Outline) == 0 || scaled.Bounds.IsEmpty() {
		t.Fatalf("transformed stroke should have regenerated outline and bounds")
	}
}

func TestDefaultPenFeelAndThinningClamp(t *testing.T) {
	pen := DefaultPenStyle()
	if DefaultPenWidth != 3.5 || pen.BaseWidth != DefaultPenWidth {
		t.Fatalf("DefaultPenStyle().BaseWidth = %v (DefaultPenWidth=%v), want 3.5", pen.BaseWidth, DefaultPenWidth)
	}
	if DefaultPenThinning != 0.25 || pen.Thinning != DefaultPenThinning {
		t.Fatalf("DefaultPenStyle().Thinning = %v (DefaultPenThinning=%v), want 0.25", pen.Thinning, DefaultPenThinning)
	}

	laser := DefaultLaserStyle()
	if laser.BaseWidth < 3.5 || laser.BaseWidth > 4.5 {
		t.Fatalf("DefaultLaserStyle().BaseWidth = %v, want balanced ~4.0", laser.BaseWidth)
	}
	if laser.Thinning > 0.35 {
		t.Fatalf("DefaultLaserStyle().Thinning = %v, want gentle <= 0.35", laser.Thinning)
	}

	hl := DefaultHighlighterStyle()
	if hl.Thinning != 0 || hl.BaseWidth < 16 || hl.BaseWidth > 24 {
		t.Fatalf("unexpected DefaultHighlighterStyle(): %+v", hl)
	}

	if got := ClampThinning(-0.5); got != MinThinning {
		t.Fatalf("ClampThinning(-0.5) = %v, want %v", got, MinThinning)
	}
	if got := ClampThinning(0.25); got != 0.25 {
		t.Fatalf("ClampThinning(0.25) = %v, want 0.25", got)
	}
	if got := ClampThinning(1.5); got != MaxThinning {
		t.Fatalf("ClampThinning(1.5) = %v, want %v", got, MaxThinning)
	}
	if got := ClampThinning(math.NaN()); got != MinThinning {
		t.Fatalf("ClampThinning(NaN) = %v, want %v", got, MinThinning)
	}
	if got := ClampThinning(math.Inf(1)); got != MaxThinning {
		t.Fatalf("ClampThinning(+Inf) = %v, want %v", got, MaxThinning)
	}
}

func TestDocumentConcurrency(t *testing.T) {
	doc := NewDocument()
	t0 := time.Now()
	var wg sync.WaitGroup
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 25; i++ {
				doc.Push(makeLineStroke(float64(i), float64(id*10), float64(i+50), float64(id*10), DefaultPenStyle(), t0))
				l := makeLineStroke(0, 0, 40, 0, DefaultLaserStyle(), t0)
				l.FinishedAt = t0
				doc.Push(l)
				_ = doc.Strokes()
				_ = doc.ActiveLasers(t0.Add(time.Duration(i*50) * time.Millisecond))
			}
		}(g)
	}
	wg.Wait()
	if doc.Count() != 100 {
		t.Fatalf("expected 100 persistent strokes, got %d", doc.Count())
	}
}

func TestToolTextBuildStrokeHitTestWindingAndDocumentLifecycle(t *testing.T) {
	if ToolText.String() != "text" {
		t.Fatalf("ToolText.String() = %q, want %q", ToolText.String(), "text")
	}
	if ToolText.IsDrawingTool() {
		t.Fatal("ToolText.IsDrawingTool() must be false")
	}
	if !ToolText.IsTextTool() {
		t.Fatal("ToolText.IsTextTool() must be true")
	}
	if ToolPen.IsTextTool() || ToolEraser.IsTextTool() || ToolPassThrough.IsTextTool() {
		t.Fatal("non-text modes must report IsTextTool() == false")
	}

	// Simulate 3 glyph contours across two characters (e.g. "你好" at x=100..180, y=50..90).
	contours := [][][2]float64{
		{{100, 50}, {120, 50}, {120, 90}, {100, 90}},
		{{105, 65}, {125, 65}, {125, 75}, {105, 75}}, // overlapping crossing stroke
		{{160, 50}, {180, 50}, {180, 90}, {160, 90}}, // second character (contour #3!)
	}
	meta := &TextAnnotation{
		Content:  "你好",
		AnchorX:  100,
		AnchorY:  82,
		FontSize: 32,
		Seed:     42,
	}
	style := DefaultPenStyle()
	style.Color = RGB(0x1D, 0x35, 0x57)

	s := BuildTextStroke(contours, EmptyRect(), style, meta)
	if s.Style.Mode != ToolText {
		t.Fatalf("BuildTextStroke should normalize Style.Mode to ToolText, got %v", s.Style.Mode)
	}
	if s.UsesEvenOdd() {
		t.Fatal("ToolText stroke MUST use NonZero fill (UsesEvenOdd() == false) so overlapping CJK strokes do not punch holes")
	}
	if len(s.Subpaths()) != 3 {
		t.Fatalf("expected 3 subpaths, got %d", len(s.Subpaths()))
	}
	if s.CreatedAt.IsZero() || s.FinishedAt.IsZero() {
		t.Fatal("BuildTextStroke must populate CreatedAt and FinishedAt")
	}
	if s.Bounds != (Rect{MinX: 100, MinY: 50, MaxX: 180, MaxY: 90}) {
		t.Fatalf("unexpected computed Bounds: %+v", s.Bounds)
	}

	// Deep copy check: mutating source slices/meta must not affect the built stroke.
	contours[0][0][0] = 9999
	meta.Content = "mutated"
	if s.Contours[0][0][0] != 100 || s.Text == nil || s.Text.Content != "你好" {
		t.Fatalf("BuildTextStroke must deep-copy contours and metadata")
	}

	// Clone & Transform checks.
	cp := s.Clone()
	cp.Text.Content = "clone"
	if s.Text.Content != "你好" {
		t.Fatal("Stroke.Clone() must deep-copy TextAnnotation")
	}
	tx := s.Transform(0.5, 0.5, 10, 20)
	if tx.Style.Mode != ToolText || tx.UsesEvenOdd() || tx.Text == nil || tx.Text.FontSize != 16 {
		t.Fatalf("Stroke.Transform() on ToolText unexpected: mode=%v evenOdd=%v text=%+v", tx.Style.Mode, tx.UsesEvenOdd(), tx.Text)
	}
	if math.Abs(tx.Bounds.MinX-60) > 1e-6 || math.Abs(tx.Bounds.MaxX-100) > 1e-6 {
		t.Fatalf("unexpected transformed text bounds: %+v", tx.Bounds)
	}

	// Compare UsesEvenOdd against hollow snapped rectangle (must remain true).
	hollowRect := BuildStroke(
		[]RawPoint{{X: 0, Y: 0, T: time.Now()}, {X: 100, Y: 100, T: time.Now()}},
		DefaultPenStyle(),
		&SnappedShape{Kind: ShapeRect, Rect: Rect{MinX: 0, MinY: 0, MaxX: 100, MaxY: 100}},
	)
	if !hollowRect.UsesEvenOdd() {
		t.Fatal("hollow snapped rectangle must still report UsesEvenOdd() == true")
	}

	// HitTest must hit contour #3 (second character), hit edges within radius, and miss far outside.
	if !s.HitTest(170, 70, 0) {
		t.Fatal("HitTest must hit inside 3rd glyph contour")
	}
	if !s.HitTest(185, 70, 8) {
		t.Fatal("HitTest must hit within eraser radius of 3rd glyph contour")
	}
	if s.HitTest(300, 300, 14) {
		t.Fatal("HitTest must miss far outside text annotation")
	}

	// Document Push / EraseAt / Undo / Redo / Clear lifecycle.
	doc := NewDocument()
	id := doc.Push(s)
	if id == 0 || doc.Count() != 1 || !doc.CanUndo() {
		t.Fatalf("Document.Push(textStroke) failed: id=%d count=%d canUndo=%v", id, doc.Count(), doc.CanUndo())
	}
	erased := doc.EraseAt(170, 70, 14)
	if len(erased) != 1 || erased[0].ID != id || doc.Count() != 0 {
		t.Fatalf("Whole-stroke eraser should erase ToolText annotation with one click, erased=%v count=%d", erased, doc.Count())
	}
	if !doc.Undo() || doc.Count() != 1 {
		t.Fatalf("Undo should restore erased ToolText annotation")
	}
	if !doc.Redo() || doc.Count() != 0 {
		t.Fatalf("Redo should re-erase ToolText annotation")
	}
}
