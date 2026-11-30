package main

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// commandPalette: ⌘K (Ctrl+K), a search over the places the window can go.
// A palette is for the keyboard: the search takes the typing and each row is
// a place, so a page or the settings window is one word away.
func (u *UI) commandPalette(c *ui.Context, p *pal) {
	ui.Modal(c.Key("cmd-palette"), &u.cmdOpen, func() {
		ui.Column(c).Gap(6).Width(380).Padding(14).Radius(p.r(12)).Background(p.sheet).Border(1, p.hair).Shadow(0, 10, 30, 0, ui.RGBA(0, 0, 0, .18)).Children(func() {
			ui.SearchField(c, &u.cmdQ).Placeholder(i18n.T("搜索页面与设置", "Search pages and settings")).Label(i18n.T("命令", "Commands")).Grow(1)
			type cmd struct {
				label string
				run   func()
			}
			all := []cmd{
				{i18n.T("代理", "Proxy"), func() { u.page = "home" }},
				{i18n.T("日志", "Log"), func() { u.page = "activity" }},
				{i18n.T("提供商", "Providers"), func() { u.page = "providers" }},
				{i18n.T("路由组", "Route groups"), func() { u.page = "routes" }},
				{i18n.T("设置", "Settings"), u.openSettings},
			}
			q := strings.ToLower(strings.TrimSpace(u.cmdQ))
			for _, it := range all {
				if q != "" && !strings.Contains(strings.ToLower(it.label), q) {
					continue
				}
				it := it
				ui.Row(c.Key("cmd-"+it.label)).Padding(9, 8).Radius(p.r(8)).OnClick(func() {
					u.cmdOpen = false
					u.cmdQ = ""
					it.run()
				}).Children(func() {
					ui.Text(c, it.label).FontSize(14).TextColor(p.ink)
				})
			}
		})
	})
}
