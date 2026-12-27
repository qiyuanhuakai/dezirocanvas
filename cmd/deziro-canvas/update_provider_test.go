package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/dezirocanvas/internal/i18n"
	"github.com/qiyuanhuakai/dezirosdk/sdk/portable"
	"github.com/qiyuanhuakai/dezirosdk/sdk/verify"
)

type updateTransport func(*http.Request) (*http.Response, error)

func (f updateTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type updateHost struct {
	*fakeOverlayHost
	queue chan func()
}

func (h *updateHost) Update(f func()) { h.queue <- f }
func (h *updateHost) pump() {
	for {
		select {
		case f := <-h.queue:
			f()
		default:
			return
		}
	}
}

// The read-only notice source is exercised only by tests. Production builds
// never fall back to an unsigned GitHub notice if v2 verification fails.
func publicNoticeTest() (portable.ManualConfig, error) {
	return portable.ManualConfig{ID: canvasUpdateID, Current: Version, PublicOnly: true}, nil
}
func TestProductionUpdateAnchor(t *testing.T) {
	cfg, err := productionConfig()
	if err != nil || cfg.PublicOnly || cfg.Trust.Policy.Digest() != "e832e83c81ba209532d4c6aba08b95800ae2b6fba6633c2afa930c7439ac9a46" || verify.Digest(cfg.Trust.InitialRoot) != "249ff00a582f027657c4fd7d8bdf9e1000eff16363cb627372819db80914c5fc" {
		t.Fatal("wrong client anchor", err)
	}
	cfg.CacheDir = t.TempDir()
	cfg.Trust.StateDir = t.TempDir()
	var calls atomic.Int32
	cfg.Transport = updateTransport(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		if r.URL.Host != "deziro.qiyuaner.moe" || !strings.HasPrefix(r.URL.Path, "/updates/v2/dezirocanvas/") {
			t.Errorf("unexpected fallback %s", r.URL.Host)
		}
		return nil, errors.New("unavailable")
	})
	u := canvasUpdatePane(nil, cfg, nil)
	defer u.Close()
	if u.client == nil || calls.Load() != 0 || !u.client.Check() {
		t.Fatal("startup check or invalid client")
	}
	u.Wait()
	if s := u.client.State(); s.Step != portable.Failed || s.PublicOnly || s.Code != verify.SourceUnavailable || calls.Load() != 1 || u.client.Download() {
		t.Fatal(s, calls.Load())
	}
}
func TestSDKCanvasSettings(t *testing.T) {
	h := &updateHost{newFakeHost(), make(chan func(), 32)}
	app := NewAppController(h)
	u, ok := app.updates.(*canvasUpdates)
	if !ok || u.client == nil {
		t.Fatal("signed update pane not mounted")
	}
	defer func() { u.Close(); u.Wait() }()
	const page = "https://github.com/qiyuanhuakai/dezirocanvas/releases/tag/v0.2.0"
	const release = `{"draft":false,"html_url":"` + page + `","prerelease":false,"published_at":"2026-04-01T00:00:00Z","tag_name":"v0.2.0"}`
	var calls atomic.Int32
	request := make(chan struct{}, 2)
	cfg, err := publicNoticeTest()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Transport = updateTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != "https://api.github.com/repos/qiyuanhuakai/dezirocanvas/releases/latest" {
			t.Error(req.URL)
		}
		if calls.Add(1) != 2 {
			request <- struct{}{}
			<-req.Context().Done()
			return nil, req.Context().Err()
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(release))}, nil
	})
	cfg.Notify = func() { h.Update(u.refresh) }
	_ = u.client.Close()
	u.client, err = portable.NewManual(cfg)
	if err != nil {
		t.Fatal(err)
	}
	u.refresh()
	var opened string
	u.open = func(url string) error { opened = url; return nil }
	uiTest := ui.NewTester(func() { app.Mount(ui.Current()) }, 1280, 720)
	defer uiTest.Close()
	uiTest.Frame()
	zh := i18n.For(i18n.LocaleZhCN)
	if err := uiTest.Click(zh.SettingsLabel); err != nil {
		t.Fatal(err)
	}
	scroll := func() {
		uiTest.Frame()
		header, ok := uiTest.Find(i18n.For(app.toolbarState.Locale.Peek()).SettingsTitle)
		if !ok {
			t.Fatal("missing settings")
		}
		uiTest.Scroll(ui.Point{X: header.X + header.W/2, Y: header.Y + header.H + 120}, 0, 4000)
		uiTest.Frame()
	}
	click := func(name string) {
		t.Helper()
		scroll()
		if err := uiTest.Click(name); err != nil {
			t.Fatal(err)
		}
	}
	waitRequest := func() {
		t.Helper()
		select {
		case <-request:
		case <-time.After(4 * time.Second):
			t.Fatal("request not started")
		}
	}
	if calls.Load() != 0 {
		t.Fatal("startup network request")
	}
	if path := os.Getenv("DEZIRO_CANVAS_TEST_VIEW"); path != "" {
		scroll()
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, uiTest.Image())
		closeErr := f.Close()
		if err != nil || closeErr != nil {
			t.Fatal(err, closeErr)
		}
	}
	click("检查更新")
	waitRequest()
	if u.client.Check() || u.client.Download() {
		t.Fatal("duplicate request")
	}
	click("取消")
	u.Wait()
	h.pump()
	if u.view.Peek().Code != verify.Cancelled {
		t.Fatal(u.view.Peek())
	}
	app.toolbarState.SetLocale(i18n.LocaleEn)
	click("Check for updates")
	u.Wait()
	h.pump()
	if u.view.Peek().Step != portable.Notice || u.client.Download() {
		t.Fatal(u.view.Peek())
	}
	click("Release page")
	if opened != page {
		t.Fatal(opened)
	}
	if _, ok := uiTest.Find("Download and verify"); ok {
		t.Fatal("unverified download action")
	}
	app.toolbarState.SetLocale(i18n.LocaleEo)
	click("Serĉi ĝisdatigojn")
	waitRequest()
	app.Quit()
	u.Wait()
	h.pump()
	if u.client.State().Step != portable.Closed || calls.Load() != 3 {
		t.Fatal(u.client.State(), calls.Load())
	}
}

func TestSDKCanvasInvalidProvisioning(t *testing.T) {
	for _, pair := range [][2]string{{"", ""}, {"invalid", ""}, {"", "e30="}, {strings.Repeat("A", 43) + "=", "e30="}} {
		cfg, err := updateConfig(pair[0], pair[1])
		u := canvasUpdatePane(nil, cfg, err)
		if u.client != nil || u.view.Peek().Step != portable.Failed || u.view.Peek().PublicOnly {
			t.Fatal(u.view.Peek())
		}
		u.Close()
		u.Wait()
	}
	for _, loc := range i18n.SupportedLocales() {
		l := updateLanguages[loc]
		if l.title == "" || l.check == "" || l.page == "" || l.show == "" || l.download == "" {
			t.Fatal(loc)
		}
		for _, step := range []portable.Step{portable.Idle, portable.Checking, portable.UpToDate, portable.Notice, portable.Offered, portable.Downloading, portable.Verified, portable.Failed} {
			if s := l.status(portable.ManualState{Step: step, Code: verify.DigestMismatch, Tag: "v0.2.0"}); s == "" || strings.Contains(s, "%!") {
				t.Fatal(loc, step, s)
			}
		}
	}
}

func TestSDKCanvasLivePublic(t *testing.T) {
	if os.Getenv("DEZIRO_PILOT_LIVE") != "1" {
		t.Skip("manual public check")
	}
	cfg, err := publicNoticeTest()
	if err != nil {
		t.Fatal(err)
	}
	u := canvasUpdatePane(nil, cfg, nil)
	defer u.Close()
	if u.client == nil || !u.client.Check() {
		t.Fatal("missing public client")
	}
	u.Wait()
	s := u.client.State()
	if !s.PublicOnly || (s.Step != portable.UpToDate && s.Step != portable.Notice) || !verify.ValidTag(s.Tag) || u.client.Download() {
		t.Fatal(s)
	}
	t.Logf("public %s · %s", s.Tag, s.ReleasePage)
}

func TestSDKCanvasOffline(t *testing.T) {
	cfg, _ := publicNoticeTest()
	cfg.Transport = updateTransport(func(*http.Request) (*http.Response, error) { return nil, errors.New("sensitive detail") })
	u := canvasUpdatePane(nil, cfg, nil)
	defer u.Close()
	if !u.client.Check() {
		t.Fatal("no check")
	}
	u.Wait()
	if s := u.client.State(); s.Code != verify.SourceUnavailable || s.ReleasePage != "" {
		t.Fatal(s)
	}
}

// TestSDKCanvasSigned receives public test metadata and six binaries from
// the disposable SDK rehearsal. It never installs or launches an archive.
func TestSDKCanvasSigned(t *testing.T) {
	base := os.Getenv("DEZIRO_CANVAS_TEST_SITE")
	if base == "" {
		t.Skip("run the SDK signed Canvas rehearsal")
	}
	dir := filepath.Join(base, "test-repository")
	read := func(name string) []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	var report struct {
		LocalRevision string
		Targets       []struct {
			Target string
			Asset  verify.Asset
		}
	}
	var policy struct{ Key string }
	if json.Unmarshal(read("result.json"), &report) != nil || len(report.Targets) != 6 || !verify.ValidDigest(report.LocalRevision) || json.Unmarshal(read("policy.json"), &policy) != nil {
		t.Fatal("invalid offline test setup")
	}
	cfg, err := updateConfig(policy.Key, base64.StdEncoding.EncodeToString(read("root.json")))
	if err != nil || cfg.PublicOnly {
		t.Fatal(err)
	}
	cfg.Trust.StateDir = t.TempDir()
	cfg.CacheDir = t.TempDir()
	cfg.Current = "0.0.9"
	var expected verify.Asset
	for _, item := range report.Targets {
		if item.Target == cfg.Target {
			expected = item.Asset
		}
	}
	if !expected.Valid() {
		t.Fatal(cfg.Target)
	}
	site := filepath.Join(dir, "repository", "revisions", report.LocalRevision, "site", "updates", "v2", canvasUpdateID)
	const prefix = "https://deziro.qiyuaner.moe/updates/v2/dezirocanvas/"
	assetURL := "https://github.com/qiyuanhuakai/dezirocanvas/releases/download/v0.1.0/" + expected.Name
	for _, mode := range []string{"ok", "tamper", "cancel", "close", "bad-catalog", "current"} {
		t.Run(mode, func(t *testing.T) {
			c := cfg
			if mode == "current" {
				c.Current = "0.1.0"
			}
			var calls atomic.Int32
			started := make(chan struct{}, 1)
			c.Transport = updateTransport(func(r *http.Request) (*http.Response, error) {
				url := r.URL.String()
				var name string
				switch {
				case url == prefix+"roots/2.root.json":
					return &http.Response{StatusCode: 404, Body: http.NoBody}, nil
				case strings.HasPrefix(url, prefix) && verify.ValidFile(strings.TrimPrefix(url, prefix)):
					name = filepath.Join(site, strings.TrimPrefix(url, prefix))
				case url == assetURL:
					calls.Add(1)
					if mode == "cancel" || mode == "close" {
						started <- struct{}{}
						<-r.Context().Done()
						return nil, r.Context().Err()
					}
					name = filepath.Join(base, "test-archives", "v0.1.0", expected.Name)
				default:
					t.Errorf("unexpected URL %s", url)
					return nil, errors.New("unlisted test request")
				}
				data, err := os.ReadFile(name)
				if err != nil {
					return nil, err
				}
				if mode == "tamper" && url == assetURL || mode == "bad-catalog" && strings.HasSuffix(url, ".catalog.json") {
					data[len(data)/2] ^= 1
				}
				return &http.Response{StatusCode: 200, Header: http.Header{}, ContentLength: int64(len(data)), Body: io.NopCloser(bytes.NewReader(data))}, nil
			})
			u := canvasUpdatePane(nil, c, nil)
			defer func() { u.Close(); u.Wait() }()
			if u.client == nil || !u.client.Check() {
				t.Fatal(u.view.Peek())
			}
			u.Wait()
			u.refresh()
			s := u.view.Peek()
			if mode == "current" || mode == "bad-catalog" {
				want := portable.UpToDate
				if mode == "bad-catalog" {
					want = portable.Failed
				}
				if s.Step != want || s.PublicOnly || calls.Load() != 0 || u.client.Download() {
					t.Fatal(s)
				}
				return
			}
			if s.Step != portable.Offered || s.Tag != "v0.1.0" || calls.Load() != 0 {
				t.Fatal(s)
			}
			if !u.client.Download() || u.client.Download() {
				t.Fatal("session reuse")
			}
			if mode == "cancel" || mode == "close" {
				select {
				case <-started:
				case <-time.After(10 * time.Second):
					t.Fatal("no download")
				}
				if mode == "close" {
					u.Close()
				} else {
					u.client.Cancel()
				}
			}
			u.Wait()
			end := u.client.State()
			if calls.Load() != 1 {
				t.Fatal(calls.Load())
			}
			path, err := u.client.DisplayPath()
			switch mode {
			case "ok":
				if end.Step != portable.Verified || err != nil || filepath.Base(path) != expected.Name {
					t.Fatal(end, path, err)
				}
				if inf, e := os.Stat(path); e != nil || inf.Size() != expected.Size {
					t.Fatal(e)
				}
				u.Close()
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatal("temporary file retained")
				}
			case "tamper":
				if err == nil || end.Code != verify.DigestMismatch {
					t.Fatal(end, err)
				}
			case "cancel":
				if err == nil || end.Code != verify.Cancelled {
					t.Fatal(end, err)
				}
			case "close":
				if err == nil || end.Step != portable.Closed {
					t.Fatal(end, err)
				}
			}
		})
	}
}
