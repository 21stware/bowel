package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/qr"
)

// tvShowLink shows url as a code for a phone to scan: an Apple TV has no
// browser to open it in (browse, openSite).
func (u *UI) tvShowLink(url string) {
	t := u.tv()
	t.link = url
	t.linkOpen.Set(true)
}

// tvLinkDialog is that code, over any page, the first run's too.
func (u *UI) tvLinkDialog(p *pal) {
	t := u.tv()
	ui.Dialog(t.linkOpen, func(panel ui.Element) {
		panel.Key("tv-link")
		dialogBox(panel, p, 680, func() {
			dialogTitle(p, i18n.T("在手机上打开", "Open on a phone"))
			ui.Row().Style(style.Gap(18), style.Align(style.Start)).Children(func() {
				ui.Box().Style(style.Width(200), style.Height(200), style.NoShrink(true), style.Padding(8), style.Radius(p.r(radiusLarge)), style.Background(style.Hex("#ffffff"))).Children(func() {
					if code, err := qr.Encode(t.link); err == nil {
						ui.Image(ui.NewBitmap(code).Pixelated()).Style(style.Width(style.Fill), style.Height(style.Fill)).Label(i18n.T("二维码", "QR code"))
					}
				})
				ui.Column().Style(style.Gap(8), style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
					ui.Text(i18n.T("电视上没有浏览器。用手机扫描二维码，打开这个网页。", "A TV has no browser. Scan the code with a phone to open the page.")).Style(style.FontSize(tvSmall), style.LineHeight(leadText), style.TextColor(p.mute))
					ui.Text(t.link).Style(style.FontSize(tvBody), style.FontWeight(600), style.TextColor(p.ink))
				})
			})
			dialogFoot(func() {
				u.provBtn(p, i18n.T("关闭", "Close"), false).Key("tv-link-close").OnClick(func() { t.linkOpen.Set(false) })
			})
		})
	})
}
