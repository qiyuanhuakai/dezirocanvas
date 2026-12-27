package main

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/dezirocanvas/internal/i18n"
	"github.com/qiyuanhuakai/dezirosdk/sdk/portable"
	"github.com/qiyuanhuakai/dezirosdk/sdk/verify"
)

// A button can be clickable even when the font backend paints no CJK
// glyphs. In the light test theme, count dark pixels inside the outline.
func requireUpdateLabel(t *testing.T, tester *ui.Tester, label string) {
	t.Helper()
	box, found := tester.Find(label)
	if !found {
		t.Fatalf("missing update button %q", label)
	}
	frame := tester.Image()
	ink := 0
	for y := int(box.Y) + 2; y < int(box.Y+box.H)-2; y++ {
		for x := int(box.X) + 3; x < int(box.X+box.W)-3; x++ {
			p := frame.RGBAAt(x, y)
			if p.A > 200 && p.R < 150 && p.G < 150 && p.B < 150 {
				ink++
			}
		}
	}
	if ink < 12 {
		t.Fatalf("update label %q appears blank at %+v (%d dark pixels)", label, box, ink)
	}
}

// Exercise the real UI actions against the public signed release. The older
// version is a test input to the new controller. No previous build, installed
// program or user's update history is changed. Do not open the file manager.
func TestSignedReleaseUI(t *testing.T) {
	live := os.Getenv("CANVAS_LIVE_SIGNED_VERSION")
	for _, scenario := range []string{"idle", "current", "older"} {
		t.Run(scenario, func(t *testing.T) {
			if scenario != "idle" && !verify.ValidTag(live) {
				t.Skip("specify the published stable tag")
			}
			h := &updateHost{newFakeHost(), make(chan func(), 128)}
			app := NewAppController(h)
			u := app.updates.(*canvasUpdates)
			cfg, err := productionConfig()
			if err != nil {
				t.Fatal(err)
			}
			cfg.CacheDir = t.TempDir()
			cfg.Trust.StateDir = t.TempDir()
			cfg.Notify = func() { h.Update(u.refresh) }
			if scenario == "current" {
				cfg.Current = live
			}
			if scenario == "older" {
				cfg.Current = "0.1.0"
			}
			_ = u.client.Close()
			u.installed = cfg.Current
			u.client, err = portable.NewManual(cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { u.Close(); u.Wait() }()
			u.refresh()
			tester := ui.NewTester(func() { app.Mount(ui.Current()) }, 1280, 720)
			defer tester.Close()
			tester.Frame()
			lang := i18n.For(i18n.LocaleZhCN)
			if err := tester.Click(lang.SettingsLabel); err != nil {
				t.Fatal(err)
			}
			scroll := func() {
				tester.Frame()
				title, ok := tester.Find(lang.SettingsTitle)
				if !ok {
					t.Fatal("settings closed")
				}
				tester.Scroll(ui.Point{X: title.X + title.W/2, Y: title.Y + title.H + 120}, 0, 4000)
				tester.Frame()
			}
			press := func(action string) {
				t.Helper()
				scroll()
				if err := tester.Click(action); err != nil {
					t.Fatal(action, err)
				}
				h.pump()
				tester.Frame()
			}
			snap := func(name string) {
				t.Helper()
				scroll()
				requireUpdateLabel(t, tester, "检查更新")
				switch name {
				case "offer":
					requireUpdateLabel(t, tester, "下载并校验")
				case "verified":
					requireUpdateLabel(t, tester, "显示文件")
				}
				if dir := os.Getenv("CANVAS_TEST_CAPTURES"); dir != "" {
					f, err := os.OpenFile(filepath.Join(dir, name+".png"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
					if err != nil {
						t.Fatal(err)
					}
					err = png.Encode(f, tester.Image())
					if e := f.Close(); e != nil || err != nil {
						t.Fatal(e, err)
					}
				}
			}
			wait := func() {
				t.Helper()
				done := make(chan struct{})
				go func() { u.Wait(); close(done) }()
				timeout := time.NewTimer(150 * time.Second)
				defer timeout.Stop()
				for {
					select {
					case f := <-h.queue:
						f()
					case <-done:
						h.pump()
						tester.Frame()
						return
					case <-timeout.C:
						u.Close()
						t.Fatal("signed check timed out")
					}
				}
			}
			if s := u.client.State(); s.Step != portable.Idle || s.PublicOnly {
				t.Fatal(s)
			}
			if scenario == "idle" {
				snap("ready")
				return
			}
			press("检查更新")
			wait()
			s := u.client.State()
			if scenario == "current" {
				snap("current")
				if s.Step != portable.UpToDate || s.Code != verify.Current || u.client.Download() {
					t.Fatal(s)
				}
				return
			}
			if s.Step != portable.Offered || s.Tag != live {
				t.Fatal(s)
			}
			snap("offer")
			if _, err := u.client.DisplayPath(); err == nil {
				t.Fatal("path before verification")
			}
			press("下载并校验")
			wait()
			if s = u.client.State(); s.Step != portable.Verified || s.Tag != live {
				t.Fatal(s)
			}
			snap("verified")
			var shown string
			u.show = func(path string) { shown = path }
			press("显示文件")
			if shown == "" || !filepath.IsLocal(filepath.Base(shown)) || !strings.Contains(filepath.Base(shown), strings.TrimPrefix(live, "v")) {
				t.Fatal("verified filename missing")
			}
			st, err := os.Stat(shown)
			if err != nil || st.Size() == 0 {
				t.Fatal(err)
			}
			t.Logf("verified %s · %d bytes · Show file received the path", filepath.Base(shown), st.Size())
			app.Quit()
			u.Wait()
			if _, err := os.Stat(shown); !os.IsNotExist(err) {
				t.Fatal("temporary file survived quit")
			}
		})
	}
}
