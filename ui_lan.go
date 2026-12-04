package main

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// Sharing with the LAN, on 谁在用: on the board a switch that lets the
// LAN's devices connect to the port, and expanded two cards side by side,
// that one and gateway mode, where devices need no proxy at all.

// lanShare is the board's switch, with the gateway's state beside it when
// it is wanted.
func (u *UI) lanShare(c *ui.Context, p *pal) {
	t := u.snap.Takeover
	if gatewaySupported() && t.Gateway.Wanted {
		// When all is well, where it stands in a word; when not, what is wrong.
		dot, text := u.gatewayStatus(p)
		if dot == p.good {
			text = gatewayStep(t.Gateway)
		}
		ui.Row(c.Key("gw-word")).Gap(5).AlignItems(ui.Center).Shrink(1).MinWidth(0).Children(func() {
			ui.Box(c).Size(6, 6).Radius(p.r(3)).Background(dot).Shrink(0)
			ui.Text(c, i18n.T("网关", "Gateway")).FontSize(11).TextColor(p.ink2).NoWrap().Shrink(0)
			ui.Text(c, text).FontSize(11).TextColor(p.mute).MaxLines(1).Ellipsis("…").Shrink(1).MinWidth(0)
		})
	}
	ui.Text(c, i18n.T("共享给局域网", "Share with LAN")).FontSize(11).TextColor(p.ink2).NoWrap().Shrink(0)
	on := t.Lan
	if toggle(c.Key("lan"), p, &on).Label(i18n.T("允许局域网连接", "Allow LAN connections")).Shrink(0).Changed() && u.app != nil {
		u.do(func() error { return u.app.setLan(on) })
	}
}

// lanCards are 允许局域网连接 and 网关模式, side by side.
func (u *UI) lanCards(c *ui.Context, p *pal) {
	t := u.snap.Takeover
	card := func(key, title, sub string, sw func(), body func()) {
		ui.Column(c.Key(key)).Gap(8).Padding(14, 16).Grow(1).Shrink(1).Basis(0).MinWidth(0).Radius(p.r(10)).Border(1, p.hair).Background(p.card).Children(func() {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				disp(ui.Text(c, title), p).FontSize(15).FontWeight(700).TextColor(p.ink).Grow(1)
				sw()
			})
			ui.Text(c, sub).FontSize(11.5).TextColor(p.mute)
			body()
		})
	}
	ui.Row(c.Key("lan-cards")).Gap(12).AlignItems(ui.Start).Margin(0, 0, 14, 0).Children(func() {
		card("lan-card", i18n.T("允许局域网连接", "Allow LAN connections"), i18n.T("设备手动把代理设成这台 Mac", "Devices set this Mac as their proxy by hand"), func() {
			on := t.Lan
			if toggle(c.Key("lan"), p, &on).Label(i18n.T("允许局域网连接", "Allow LAN connections")).Changed() && u.app != nil {
				u.do(func() error { return u.app.setLan(on) })
			}
		}, func() {
			kv(c, p, [][2]string{{i18n.T("混合端口", "Mixed port"), fmt.Sprintf(i18n.T("%d · HTTP 和 SOCKS5", "%d · HTTP and SOCKS5"), t.Port)}})
			if t.Lan && t.LanAddr != "" {
				u.gatewayAddr(c, p, "lan-copy", i18n.T("地址", "Address"), t.LanAddr, u.toast)
			} else if !t.Lan {
				ui.Text(c, i18n.T("不允许 · 只有这台 Mac 能连", "Not allowed · Only this Mac can connect")).FontSize(12).TextColor(p.mute)
			}
		})
		if !gatewaySupported() {
			return
		}
		card("gw-card", i18n.T("网关模式", "Gateway mode"), i18n.T("设备不用设代理，网关和 DNS 指向这台 Mac", "Devices set no proxy: their gateway and DNS point at this Mac"), func() {
			u.gatewaySwitch(c, p, "gateway", u.toast)
		}, func() {
			dot, status := u.gatewayStatus(p)
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(6, 6).Radius(p.r(3)).Background(dot).Shrink(0)
				ui.Text(c, status).FontSize(12).TextColor(p.ink2).Shrink(1).MinWidth(0)
			})
			if !u.gatewayShownOn() {
				ui.Text(c, gatewayDesc()).FontSize(11.5).TextColor(p.mute)
			}
		})
	})
	// On, the addresses to fill in, the step to automatic and the tips
	// take the whole width under the two cards.
	if gatewaySupported() && u.gatewayShownOn() {
		ui.Column(c.Key("gw-guide-box")).Padding(14, 16).Margin(0, 0, 14, 0).Radius(p.r(10)).Border(1, p.hair).Children(func() {
			u.gatewayGuide(c, p, u.toast)
		})
	}
}
