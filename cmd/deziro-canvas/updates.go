package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/dezirocanvas/internal/i18n"
	uipkg "github.com/qiyuanhuakai/dezirocanvas/internal/ui"
)

// Network checks start only in response to an explicit action in Settings.
type updatePane interface {
	Render(*ui.Context, *uipkg.ThemeManager, i18n.Locale)
	Close()
	Wait()
}

func (a *AppController) closeUpdates() {
	if a.updates != nil {
		a.updates.Close()
	}
}
