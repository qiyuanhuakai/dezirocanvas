package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/dezirocanvas/internal/i18n"
	"github.com/qiyuanhuakai/dezirosdk/sdk/portable"
)

// Stress the longest translations and the wrap to a second row of buttons.
// This drives only the view. Signed downloads are exercised separately.
func TestUpdateActionLayout(t *testing.T) {
	t.Run("desktop", func(t *testing.T) { checkUpdateLayout(t, 1280, 720, "") })
	t.Run("compact", func(t *testing.T) { checkUpdateLayout(t, 1024, 600, "compact-") })
}

func checkUpdateLayout(t *testing.T, width, height float32, prefix string) {
	for _, loc := range i18n.SupportedLocales() {
		t.Run(string(loc), func(t *testing.T) {
			h := &updateHost{newFakeHost(), make(chan func(), 16)}
			app := NewAppController(h)
			u := app.updates.(*canvasUpdates)
			defer u.Close()
			app.toolbarState.SetLocale(loc)
			tester := ui.NewTester(func() { app.Mount(ui.Current()) }, width, height)
			defer tester.Close()
			tester.Frame()
			labels := i18n.For(loc)
			text := updateLanguages[loc]
			if err := tester.Click(labels.SettingsLabel); err != nil {
				t.Fatal(err)
			}
			for _, state := range []struct {
				name   string
				step   portable.Step
				action string
			}{{"offer", portable.Offered, text.download}, {"verified", portable.Verified, text.show}} {
				u.view.Set(portable.ManualState{Step: state.step, Tag: "v0.1.2", ReleasePage: "https://github.com/qiyuanhuakai/dezirocanvas/releases/tag/v0.1.2"})
				tester.Frame()
				header, ok := tester.Find(labels.SettingsTitle)
				if !ok {
					t.Fatal("settings closed")
				}
				tester.Scroll(ui.Point{X: header.X + header.W/2, Y: header.Y + header.H + 120}, 0, 4000)
				tester.Frame()
				if dir := os.Getenv("CANVAS_LAYOUT_CAPTURES"); dir != "" {
					f, err := os.OpenFile(filepath.Join(dir, prefix+string(loc)+"-"+state.name+".png"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
					if err != nil {
						t.Fatal(err)
					}
					err = png.Encode(f, tester.Image())
					if closeErr := f.Close(); err != nil || closeErr != nil {
						t.Fatal(err, closeErr)
					}
				}
				var rects []ui.Rect
				panel, visible := tester.Find(labels.SettingsPanelLabel)
				if !visible || panel.Y < 0 || panel.Y+panel.H > height {
					t.Fatalf("settings outside viewport: %v", panel)
				}
				for _, label := range []string{text.check, state.action, text.page} {
					r, found := tester.Find(label)
					if !found || r.W <= 0 || r.H <= 0 || r.X < panel.X || r.Y < header.Y || r.X+r.W > panel.X+panel.W || r.Y+r.H > panel.Y+panel.H-13 {
						t.Fatalf("%q outside scroll area: %v in %v", label, r, panel)
					}
					for _, other := range rects {
						if r.X < other.X+other.W && other.X < r.X+r.W && r.Y < other.Y+other.H && other.Y < r.Y+r.H {
							t.Fatalf("overlapping %q: %v, %v", label, r, other)
						}
					}
					rects = append(rects, r)
				}
			}
		})
	}
}
