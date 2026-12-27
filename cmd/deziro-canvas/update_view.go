package main

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/patterns"
	"github.com/qiyuanhuakai/dezirocanvas/internal/i18n"
	uipkg "github.com/qiyuanhuakai/dezirocanvas/internal/ui"
	"github.com/qiyuanhuakai/dezirosdk/sdk/portable"
	"github.com/qiyuanhuakai/dezirosdk/sdk/verify"
)

type updateText struct {
	title, check, cancel, page, download, show                                   string
	public, signed, checking, current, newer, offer, transfer, inspecting, ready string
	cancelled, limited, offline, failed, openFailed                              string
}

var updateLanguages = map[i18n.Locale]updateText{
	i18n.LocaleZhCN: {
		title: "软件更新", check: "检查更新", cancel: "取消", page: "发布页", download: "下载并校验", show: "显示文件",
		public: "仅手动查询 GitHub 公开版本。", signed: "手动检查已签名的稳定版。", checking: "正在检查…",
		current: "已是最新稳定版或更新版本。", newer: "GitHub 已发布 %s，可查看发布页。", offer: "发现已签名的 %s。", transfer: "正在下载 %d%%", inspecting: "正在校验压缩包…",
		ready:     "%s 已通过校验。请先复制或解压，重新检查或退出时将清除临时文件。",
		cancelled: "已取消。", limited: "请求受限，请稍后重试。", offline: "暂时无法连接更新服务。", failed: "更新检查未通过（%s）。", openFailed: "无法打开发布页。",
	},
	i18n.LocaleEn: {
		title: "Software updates", check: "Check for updates", cancel: "Cancel", page: "Release page", download: "Download and verify", show: "Show file",
		public: "Check GitHub manually for public releases.", signed: "Check manually for signed stable releases.", checking: "Checking…",
		current: "You have the latest stable release or newer.", newer: "GitHub lists %s. See the release page.", offer: "Signed release %s available.", transfer: "Downloading %d%%", inspecting: "Verifying the archive…",
		ready:     "%s verified. Copy or extract the file before checking again or quitting. The temporary file will be deleted.",
		cancelled: "Cancelled.", limited: "Request limit reached. Try again later.", offline: "Update service unavailable.", failed: "Update check failed (%s).", openFailed: "Could not open the release page.",
	},
	i18n.LocaleEo: {
		title: "Programaj ĝisdatigoj", check: "Serĉi ĝisdatigojn", cancel: "Nuligi", page: "Eldona paĝo", download: "Elŝuti kaj kontroli", show: "Montri dosieron",
		public: "Mane serĉu publikajn eldonojn ĉe GitHub.", signed: "Mane serĉu subskribitajn stabilajn eldonojn.", checking: "Serĉante…",
		current: "Via versio estas la plej nova stabila aŭ pli nova.", newer: "GitHub publikigis %s. Vidu la eldonan paĝon.", offer: "Subskribita eldono %s disponeblas.", transfer: "Elŝutante %d%%", inspecting: "Kontrolante la arkivon…",
		ready:     "%s kontrolita. Kopiu aŭ malpaku la dosieron antaŭ nova serĉo aŭ eliro, kiu forigos la provizoran dosieron.",
		cancelled: "Nuligita.", limited: "Tro multaj petoj. Reprovu poste.", offline: "La ĝisdatiga servo ne disponeblas.", failed: "Kontrolo malsukcesis (%s).", openFailed: "Ne eblis malfermi la eldonan paĝon.",
	},
}

func (t updateText) status(s portable.ManualState) string {
	switch s.Step {
	case portable.Checking:
		return t.checking
	case portable.UpToDate:
		return t.current
	case portable.Notice:
		return fmt.Sprintf(t.newer, s.Tag)
	case portable.Offered:
		return fmt.Sprintf(t.offer, s.Tag)
	case portable.Downloading:
		if s.Progress.Total > 0 {
			if s.Progress.Written == s.Progress.Total {
				return t.inspecting
			}
			return fmt.Sprintf(t.transfer, 100*s.Progress.Written/s.Progress.Total)
		}
		return fmt.Sprintf(t.transfer, 0)
	case portable.Verified:
		return fmt.Sprintf(t.ready, s.Tag)
	case portable.Failed:
		switch s.Code {
		case verify.Cancelled:
			return t.cancelled
		case verify.RateLimited:
			return t.limited
		case verify.SourceUnavailable:
			return t.offline
		}
		return fmt.Sprintf(t.failed, s.Code)
	}
	if s.PublicOnly {
		return t.public
	}
	return t.signed
}

func (u *canvasUpdates) Render(c *ui.Context, tm *uipkg.ThemeManager, loc i18n.Locale) {
	t, ok := updateLanguages[loc]
	if !ok {
		t = updateLanguages[i18n.DefaultLocale]
	}
	f := tm.FormPattern()
	f.Row(c, patterns.FormRowOptions{Stacked: true, Last: true}).Style(style.PaddingBottom(6)).Children(func() {
		f.Label(c, t.title+" · "+verify.Version(u.installed))
		ui.Dynamic(func() {
			s := u.view.Get()
			ui.Text(func() string {
				if u.linkFailed.Get() {
					return t.openFailed
				}
				return t.status(s)
			}).Role(ui.RoleStatus).
				Style(style.Width(style.Fill), style.PaddingRight(8), style.Wrap(true), style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			if u.client == nil || u.closed.Load() {
				return
			}
			f.Actions(c, func() {
				if s.Step == portable.Checking || s.Step == portable.Downloading {
					f.Action(c, t.cancel, nil, false).OnClick(u.client.Cancel)
					return
				}
				f.Action(c, t.check, nil, false).OnClick(func() { u.linkFailed.Set(false); u.client.Check(); u.refresh() })
				if s.Step == portable.Offered {
					f.Action(c, t.download, nil, false).OnClick(func() { u.linkFailed.Set(false); u.client.Download(); u.refresh() })
				}
				if s.Step == portable.Verified {
					f.Action(c, t.show, nil, false).OnClick(func() {
						if path, err := u.client.DisplayPath(); err == nil {
							u.show(path)
						} else {
							u.refresh()
						}
					})
				}
				if s.ReleasePage != "" {
					f.Action(c, t.page, nil, false).OnClick(func() {
						u.linkFailed.Set(u.open(s.ReleasePage) != nil)
					})
				}
			})
		})
	})
}
