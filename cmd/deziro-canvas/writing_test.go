package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/dezirocanvas/internal/i18n"
	"github.com/qiyuanhuakai/dezirocanvas/internal/ink"
	"github.com/qiyuanhuakai/dezirocanvas/internal/touchpad"
)

type appMouse struct {
	active bool
	queue  []ink.MouseDelta
}

func (m *appMouse) Begin() bool             { m.active = true; return true }
func (m *appMouse) End()                    { m.active = false }
func (m *appMouse) Drain() []ink.MouseDelta { q := m.queue; m.queue = nil; return q }

func TestContinuousWritingToolbarAndShortcut(t *testing.T) {
	a := NewAppController(newFakeHost())
	c := a.canvasCtrl
	tester := ui.NewTester(func() { a.Mount(ui.Current()) }, 1280, 720)
	defer tester.Close()
	tester.Frame()
	if c.ShapeSnapping() || c.ContinuousMode() || c.LigatureMode() || a.toolbarState.SpringEnabled.Peek() || a.toolbarState.RawMouseEnabled.Peek() {
		t.Fatal("assistive modes should be opt-in")
	}
	tester.Key(0, ui.KeyC)
	if !c.ContinuousMode() || !a.toolbarState.ContinuousMode.Peek() || c.Mode() != ink.ToolPen {
		t.Fatal("C did not enable continuous pen input")
	}
	for _, e := range []ui.KeyEvent{{Key: ui.KeyC, Repeat: true}, {Key: ui.KeyC, Mods: ui.Ctrl}, {Key: ui.KeyC, Mods: ui.Alt}} {
		if a.HandleKeyDown(e) || !c.ContinuousMode() {
			t.Fatal("modified or repeating C changed pen mode")
		}
	}
	str := i18n.For(a.toolbarState.Locale.Peek())
	click := func(label string) {
		t.Helper()
		if err := tester.Click(label); err != nil {
			t.Fatal(err)
		}
		tester.Frame()
	}
	click(str.ContinuousLabel)
	if c.ContinuousMode() {
		t.Fatal("toolbar failed to disable continuous writing")
	}
	a.SetMode(ink.ToolHighlighter)
	tester.Frame()
	click(str.ContinuousLabel)
	if !c.ContinuousMode() || c.Mode() != ink.ToolPen {
		t.Fatal("continuous writing button must select the pen")
	}
	click(str.SettingsLabel)
	if a.HandleKeyDown(ui.KeyEvent{Key: ui.KeyC}) || !c.ContinuousMode() {
		t.Fatal("settings shortcut leak")
	}
	tester.Key(0, ui.KeyEscape)
	a.SetMode(ink.ToolText)
	c.BeginTextInput(20, 100)
	if a.HandleKeyDown(ui.KeyEvent{Key: ui.KeyC}) || a.HandleKeyDown(ui.KeyEvent{Key: ui.KeyX}) {
		t.Fatal("keyboard shortcut intercepted IME input")
	}
	c.CancelTextInput()
	a.SetMode(ink.ToolPassThrough)
	if a.HandleKeyDown(ui.KeyEvent{Key: ui.KeyC}) || c.Mode() != ink.ToolPassThrough {
		t.Fatal("C escaped pass-through")
	}
}

func TestRawMouseSettingsAndCanvasRouting(t *testing.T) {
	a := NewAppController(newFakeHost())
	m := &appMouse{}
	a.attachMouse(m)
	tester := ui.NewTester(func() { a.Mount(ui.Current()) }, 1280, 720)
	defer tester.Close()
	tester.Frame()
	str := i18n.For(a.toolbarState.Locale.Peek())
	if err := tester.Click(str.SettingsLabel); err != nil {
		t.Fatal(err)
	}
	scroll := func() {
		r, ok := tester.Find(str.SettingsTitle)
		if !ok {
			t.Fatal("missing settings panel")
		}
		tester.Scroll(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H + 105}, 0, 70)
	}
	for i := 0; i < 24; i++ {
		if tester.Click(str.RawMouseLabel) == nil {
			break
		}
		scroll()
	}
	if !a.toolbarState.RawMouseEnabled.Peek() {
		t.Fatal("raw mouse opt-in is not accessible")
	}
	for i := 0; i < 24; i++ {
		if tester.Focus(str.MouseGainSliderLabel) == nil {
			break
		}
		scroll()
	}
	tester.Key(0, ui.KeyRight)
	gain := a.toolbarState.MouseGain.Peek()
	if gain <= ink.DefaultMouseGain {
		t.Fatal("gain slider was unreachable")
	}
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	c := a.canvasCtrl
	if a.HandleKeyDown(ui.KeyEvent{Key: ui.KeyX}) {
		t.Fatal("X consumed while hovering")
	}
	at := time.Now()
	c.HandlePointerAt(ui.PointerPress, 200, 140, 0, at)
	if !m.active {
		t.Fatal("settings change did not enable raw input on the canvas")
	}
	move := func(x int32) { at = at.Add(time.Millisecond); m.queue = append(m.queue, ink.MouseDelta{DX: x, T: at}) }
	move(8)
	tester.Frame()
	if !c.HandleKeyDownAt(ui.KeyX, false, at) {
		t.Fatal("X did not engage clutch")
	}
	move(200)
	tester.Frame()
	if !c.HandleKeyUpAt(ui.KeyX, at) {
		t.Fatal("X did not release clutch")
	}
	move(2)
	c.HandlePointerAt(ui.PointerRelease, 500, 190, 0, at)
	st := a.doc.Strokes()[0]
	if m.active || st.Input.MouseGain != gain || st.Points[len(st.Points)-1].Vec2().Dist(ink.Vec2{X: 200 + 10*gain, Y: 140}) > 1e-6 {
		t.Fatal("raw reports or clutch failed on main canvas")
	}
	c.SetZoomBoxOpen(true)
	z := c.ZoomBox()
	z.SetScale(4)
	z.SetAnchor(30, 30)
	origin := z.Anchor()
	tester.Frame()
	z.HandlePointerAt(ui.PointerPress, 40, 40, 0, at)
	move(8)
	tester.Frame()
	c.HandleKeyDownAt(ui.KeyX, false, at)
	move(200)
	c.HandleKeyUpAt(ui.KeyX, at)
	move(2)
	z.HandlePointerAt(ui.PointerRelease, 300, 190, 0, at)
	st = z.Commit(at)[0]
	if m.active || st.Input.MouseGain != gain || st.Points[len(st.Points)-1].Vec2().Dist(origin.Add(ink.Vec2{X: (40 + 10*gain) / 4, Y: 10})) > 1e-6 {
		t.Fatalf("raw reports or clutch failed on zoom pad, anchor %v gain %v, input %+v", origin, gain, st.Input)
	}
}

func TestActiveRawMouseRejectsTouchpadTakeover(t *testing.T) {
	for _, zoom := range []bool{false, true} {
		a := NewAppController(newFakeHost())
		c := a.canvasCtrl
		c.SetDisplaySize(1280, 720, 1)
		m := &appMouse{}
		c.SetRelativeMouse(m, 0.5)
		send := c.HandlePointerAt
		if zoom {
			c.SetZoomBoxOpen(true)
			send = c.ZoomBox().HandlePointerAt
		}
		at := time.Now()
		send(ui.PointerPress, 100, 100, 0, at)
		m.queue = []ink.MouseDelta{{DX: 60, T: at.Add(time.Millisecond)}}
		device := touchpad.DeviceInfo{Available: true, LogicalMaxX: 1000, LogicalMaxY: 700}
		contact := func(start bool) {
			n := 0
			if start {
				n = 1
			}
			at = at.Add(time.Millisecond)
			c.HandleTouchpadSample(touchpad.Sample{NormX: 0.4, NormY: 0.4, Contact: start, ContactID: 1, ContactCount: n, Timestamp: at}, device, touchpad.MapToCanvas, false)
		}
		contact(true)
		contact(false)
		if c.TouchpadActive() || !m.active {
			t.Fatal("touchpad interrupted active mouse")
		}
		send(ui.PointerRelease, 140, 100, 0, at)
		if m.active || c.IsDrawing() || c.ZoomBox().IsDrawing() {
			t.Fatal("suppression swallowed mouse release")
		}
		if zoom {
			c.ZoomBox().Commit(at)
			c.SetZoomBoxOpen(false)
		}
		if a.doc.Count() != 1 || a.doc.Strokes()[0].Input.MouseGain != 0.5 {
			t.Fatal("raw mouse trace was lost")
		}
		contact(true)
		if !c.TouchpadActive() || m.active || c.HandleKeyDownAt(ui.KeySpace, false, at) {
			t.Fatal("absolute motion must bypass raw mouse and hold-to-draw")
		}
		contact(false)
		if c.IsDrawing() || a.doc.Count() != 2 || a.doc.Strokes()[1].Input.MouseGain != 0 {
			t.Fatal("subsequent touchpad stroke missing")
		}
	}
}

func TestPassThroughCommitsInProgressZoomGesture(t *testing.T) {
	a := NewAppController(newFakeHost())
	c := a.canvasCtrl
	m := &appMouse{}
	c.SetRelativeMouse(m, 0.5)
	a.ToggleZoomBox()
	z := c.ZoomBox()
	z.SetAnchor(100, 100)
	at := time.Now()
	z.HandlePointerAt(ui.PointerPress, 20, 20, 0, at)
	m.queue = []ink.MouseDelta{{DX: 40, T: at}}
	a.SetMode(ink.ToolPassThrough)
	if z.Open() || m.active || z.PendingCount() > 0 || a.doc.Count() != 1 {
		t.Fatal("pass-through lost the last active gesture")
	}
	st := a.doc.Strokes()[0]
	if st.Input.Targets[len(st.Input.Targets)-1].X != 116 {
		t.Fatalf("lost unpainted counts %+v", st.Input)
	}
}

func TestRShortcutEditsOneGestureOnCurrentSurface(t *testing.T) {
	a := NewAppController(newFakeHost())
	c := a.canvasCtrl
	at := time.Unix(10, 0)
	for _, pad := range []bool{false, true} {
		send := c.HandlePointerAt
		scale := 1.
		if pad {
			a.ToggleZoomBox()
			send = c.ZoomBox().HandlePointerAt
			scale = c.ZoomScale()
		}
		send(ui.PointerPress, 20*scale, 10*scale, 0, at)
		for i := 1; i <= 20; i++ {
			at = at.Add(8 * time.Millisecond)
			send(ui.PointerMove, (20+float64(2*i))*scale, (10+float64(min(i, 20-i))*0.16)*scale, 0, at)
		}
		send(ui.PointerRelease, 60*scale, 10*scale, 0, at)
		adjusted := func() bool {
			if pad {
				return c.ZoomBox().PreviewCanvasStrokes()[0].Straightened
			}
			return a.doc.Strokes()[0].Straightened
		}
		if a.HandleKeyDown(ui.KeyEvent{Key: ui.KeyR, Mods: ui.Ctrl}) || a.HandleKeyDown(ui.KeyEvent{Key: ui.KeyR, Repeat: true}) {
			t.Fatal("modified R should not trigger a correction")
		}
		if !a.HandleKeyDown(ui.KeyEvent{Key: ui.KeyR}) || !adjusted() || !c.Undo() || adjusted() || !c.Redo() || !adjusted() {
			t.Fatalf("R edit/undo failed in pad=%v", pad)
		}
		if !a.HandleKeyDown(ui.KeyEvent{Key: ui.KeyR}) || adjusted() {
			t.Fatal("second press must restore original")
		}
	}
}

func TestWritingToolbarFitsSmallDisplays(t *testing.T) {
	for _, width := range []float32{640, 800, 960, 1024} {
		a := NewAppController(newFakeHost())
		tester := ui.NewTester(func() { a.Mount(ui.Current()) }, width, 550)
		for _, locale := range []i18n.Locale{i18n.LocaleZhCN, i18n.LocaleEn, i18n.LocaleEo} {
			a.SetLocale(locale)
			a.SetContinuousMode(true)
			tester.Frame()
			tester.Frame()
			str := i18n.For(locale)
			for _, label := range []string{str.ModePassThroughLabel, str.ContinuousLabel, str.QuitLabel, str.MoreColorsLabel, str.WritingAutomatic, str.WritingManual, str.WritingDemo, str.WritingRestore} {
				r, ok := tester.Find(label)
				if !ok || r.X < 0 || r.X+r.W > width || r.W < 24 {
					t.Errorf("%s %.0f: control %q clipped at %v", locale, width, label, r)
				}
			}
		}
		tester.Close()
	}
}

func TestCorrectFromWritingToolbar(t *testing.T) {
	a := NewAppController(newFakeHost())
	c := a.canvasCtrl
	tester := ui.NewTester(func() { a.Mount(ui.Current()) }, 960, 560)
	defer tester.Close()
	tester.Frame()
	tester.Key(0, ui.KeyC)
	str := i18n.For(a.toolbarState.Locale.Peek())
	click := func(label string) {
		t.Helper()
		if err := tester.Click(label); err != nil {
			t.Fatal(err)
		}
		tester.Frame()
	}
	click(str.WritingDemo)
	if _, ok := tester.Find(str.WritingDemoTitle); !ok {
		t.Fatal("demo did not open")
	}
	tester.Key(0, ui.KeyEscape)
	if a.toolbarState.WritingDemo.Peek() {
		t.Fatal("Escape did not close demo")
	}
	click(str.WritingManual)
	click(str.WritingDemo)
	p := func(x, y float32) ui.Point { return ui.Point{X: x, Y: y} }
	tester.PressButton(p(155, 330), 0, 1)
	for row := range 3 {
		y := float32(330 + row*36)
		for j := 1; j <= 12; j++ {
			tester.MoveTo(p(float32(155+10*j), y))
		}
		if row != 2 {
			for j := 1; j <= 6; j++ {
				tester.MoveTo(p(float32(275-j*20), y+float32(j*6)))
			}
		}
	}
	tester.ReleaseButton(p(275, 402), 0)
	doc := c.Document()
	if a.toolbarState.WritingDemo.Peek() || doc.Count() != 1 || !doc.Strokes()[0].Style.ManualTransfers || doc.HitTest(215, 348, 1) == nil {
		t.Fatal("manual grip, auto-close demo, or initial ink failed")
	}
	right := func(from, to ui.Point) {
		tester.PressButton(from, 1, 1)
		tester.MoveTo(to)
		tester.ReleaseButton(to, 1)
		tester.Frame()
	}
	right(p(215, 348), p(215, 348))
	if !a.toolbarState.CanRestore.Peek() || doc.HitTest(215, 348, 1) != nil || doc.Count() != 1 {
		st := doc.Strokes()[0]
		t.Fatalf("right click failed: can restore %v, still ink %v, count %d, points %d, cuts %+v", a.toolbarState.CanRestore.Peek(), doc.HitTest(215, 348, 1) != nil, doc.Count(), len(st.Points), st.Transfers)
	}
	right(p(275, 366), p(155, 402))
	if doc.HitTest(215, 384, 1) != nil || doc.Count() != 1 {
		t.Fatal("mouse drag missed return")
	}
	click(str.WritingRestore)
	if a.toolbarState.CanRestore.Peek() || doc.HitTest(215, 348, 1) == nil || doc.HitTest(215, 384, 1) == nil {
		t.Fatal("restore button lost one of two gaps")
	}
	tester.Key(ui.Ctrl, ui.KeyZ)
	if !a.toolbarState.CanRestore.Peek() {
		t.Fatal("restore should be undoable")
	}
	if a.HandleKeyDown(ui.KeyEvent{Key: ui.KeyBackspace, Repeat: true}) || a.HandleKeyDown(ui.KeyEvent{Key: ui.KeyBackspace, Mods: ui.Ctrl}) {
		t.Fatal("modified shortcut affected history")
	}
	tester.Key(0, ui.KeyBackspace)
	if a.toolbarState.CanRestore.Peek() || doc.HitTest(215, 384, 1) == nil {
		t.Fatal("Backspace did not restore ink")
	}
	click(str.WritingAutomatic)
	if a.toolbarState.ManualTransfers.Peek() {
		t.Fatal("auto mode button failed")
	}
	tester.Key(0, ui.KeyC)
	if _, ok := tester.Find(str.WritingAutomatic); ok {
		t.Fatal("extra controls stayed over ordinary canvas")
	}
}

func TestSecondaryPressWhileDrawing(t *testing.T) {
	a := NewAppController(newFakeHost())
	tester := ui.NewTester(func() { a.Mount(ui.Current()) }, 960, 560)
	defer tester.Close()
	tester.Frame()
	tester.Key(0, ui.KeyC)
	start, end := ui.Point{X: 200, Y: 200}, ui.Point{X: 240, Y: 250}
	tester.PressButton(start, 0, 1)
	tester.MoveTo(end)
	tester.PressButton(end, 1, 1)
	tester.ReleaseButton(end, 1)
	tester.ReleaseButton(end, 0)
	tester.MoveTo(ui.Point{X: 380, Y: 290})
	if a.canvasCtrl.IsDrawing() || a.doc.Count() != 1 || a.doc.HitTest(380, 290, 1) != nil {
		t.Fatal("overlapping mouse buttons left the pen down")
	}
}
