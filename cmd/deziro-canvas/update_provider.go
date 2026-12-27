package main

import (
	_ "embed"
	"encoding/base64"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/dezirosdk/sdk/portable"
	"github.com/qiyuanhuakai/dezirosdk/sdk/verify"
	"github.com/qiyuanhuakai/dezirosdk/sdk/verify/trust"
)

// Keep the client trust anchor independent of the site and release feed.
//
//go:embed trust/root.json
var canvasRoot []byte

const canvasUpdateKey = "aL1rQwT4GWZZqoPmtooLbMU3hCCrQ7lsfFojA7UEb+Y="

const canvasUpdateID = "dezirocanvas"

func updateConfig(key, root string) (portable.ManualConfig, error) {
	cfg := portable.ManualConfig{ID: canvasUpdateID, Current: Version}
	pub, err := verify.PublicKey(key)
	b, decodeErr := base64.StdEncoding.Strict().DecodeString(root)
	if err != nil || decodeErr != nil || root == "" || base64.StdEncoding.EncodeToString(b) != root {
		return cfg, verify.Failure{Code: verify.ConfigError}
	}
	data, e1 := os.UserConfigDir()
	cache, e2 := os.UserCacheDir()
	if e1 != nil || e2 != nil {
		return cfg, verify.Failure{Code: verify.StorageError}
	}
	p := verify.V1(canvasUpdateID, pub)
	p.Profile = "portable-v1"
	p.Targets = []string{
		"darwin-amd64-portable", "darwin-arm64-portable",
		"linux-amd64-portable", "linux-arm64-portable",
		"windows-amd64-portable", "windows-arm64-portable",
	}
	cfg.Target = runtime.GOOS + "-" + runtime.GOARCH + "-portable"
	cfg.Trust = trust.Config{InitialRoot: b, Policy: p, StateDir: filepath.Join(data, canvasUpdateID, "updates", "trust")}
	cfg.CacheDir = filepath.Join(cache, canvasUpdateID, "updates", "packages")
	return cfg, nil
}

type canvasUpdates struct {
	installed  string
	linkFailed *ui.Signal[bool]
	client     *portable.Manual
	view       *ui.Signal[portable.ManualState]
	closed     atomic.Bool
	open       func(string) error
	show       func(string)
}

func productionConfig() (portable.ManualConfig, error) {
	return updateConfig(canvasUpdateKey, base64.StdEncoding.EncodeToString(canvasRoot))
}

func newUpdatePane(host overlayHost) updatePane {
	cfg, err := productionConfig()
	return canvasUpdatePane(host, cfg, err)
}

func canvasUpdatePane(host overlayHost, cfg portable.ManualConfig, err error) *canvasUpdates {
	u := &canvasUpdates{installed: cfg.Current, open: mygo.Shell.OpenExternal, show: mygo.Shell.ShowItemInFolder, linkFailed: ui.NewSignal(false)}
	cfg.Notify = func() {
		if host != nil && !u.closed.Load() {
			host.Update(u.refresh)
		}
	}
	if err == nil {
		u.client, err = portable.NewManual(cfg)
	}
	if err != nil {
		u.view = ui.NewSignal(portable.ManualState{Step: portable.Failed, Code: verify.CodeOf(err)})
	} else {
		u.view = ui.NewSignal(u.client.State())
	}
	return u
}

func (u *canvasUpdates) refresh() {
	if !u.closed.Load() && u.client != nil {
		u.view.Set(u.client.State())
	}
}

func (u *canvasUpdates) Close() {
	if !u.closed.Swap(true) && u.client != nil {
		_ = u.client.Close()
	}
}

func (u *canvasUpdates) Wait() {
	if u.client != nil {
		u.client.Wait()
	}
}
