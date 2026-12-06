package main

// The LAN cards as the phone's 主控 shows them (ui_phone_cells.go): the
// desktop moved these into 接管's 开发者配置 (ui_takeover_table.go).

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// lanCards are 允许局域网连接 and 网关模式, side by side, with what both
// need under them.
func (u *UI) lanCards(c *ui.Context, p *pal) {
	t := u.snap.Takeover
	card := func(key, title, sub string, sw func(), body func()) {
		ui.Column(c.Key(key)).Gap(8).Padding(14, 16).Grow(1).Shrink(1).Basis(0).MinWidth(0).Radius(p.r(10)).Border(1, p.hair).Background(p.card).Children(func() {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				disp(ui.Text(c, title), p).FontSize(15).FontWeight(700).TextColor(p.ink).Grow(1)
				sw()
			})
			ui.Text(c, sub).FontSize(11.5).TextColor(p.mute)
			ui.Box(c).Height(1).Margin(1, 0).BorderStyle(ui.BorderDashed).BorderWidth(1, 0, 0, 0).BorderColor(p.hair)
			body()
		})
	}
	ui.Row(c.Key("lan-cards")).Gap(12).AlignItems(ui.Start).Margin(0, 0, 14, 0).Children(func() {
		card("lan-card", i18n.T("允许局域网连接", "Allow LAN connections"), phoneSays(i18n.T("设备手动把代理设成这台 Mac", "Devices set this Mac as their proxy by hand")), func() {
			on := t.Lan
			if toggle(c.Key("lan"), p, &on).Label(i18n.T("允许局域网连接", "Allow LAN connections")).Changed() && u.app != nil {
				u.do(func() error { return u.app.setLan(on) })
			}
		}, func() { u.lanBody(c, p) })
		if !gatewaySupported() {
			return
		}
		card("gw-card", i18n.T("网关模式", "Gateway mode"), phoneSays(i18n.T("设备不用设代理，网关和 DNS 指向这台 Mac", "Devices set no proxy: their gateway and DNS point at this Mac")), func() {
			ask := u.gw.ask
			u.gatewaySwitch(c, p, "gateway", u.toast)
			if u.gw.ask != "" && ask == "" { // off while devices have their addresses here: ask in the dialog
				u.gw.dialog, u.gw.askHere = true, true
			}
		}, func() { u.gwBody(c, p) })
	})
	// The firewall stands in the way of both: its note under them.
	if gatewaySupported() && u.gatewayShownOn() && t.Gateway.Firewall {
		ui.Column(c.Key("lan-fw")).Margin(-4, 0, 14, 0).Children(func() { gatewayTip(c, p, p.warn, firewallTip()) })
	}
	if gatewaySupported() {
		u.gwAutoDialog(c, p)
	}
}

// lanBody is 允许局域网连接's card: on, the address to fill in; off, the
// port this Mac alone uses.
func (u *UI) lanBody(c *ui.Context, p *pal) {
	t := u.snap.Takeover
	if !t.Lan {
		ui.Text(c, fmt.Sprintf("%s %d", i18n.T("本地端口", "Local port"), t.Port)).FontSize(12).TextColor(p.mute)
		return
	}
	ui.Column(c).Gap(3).Children(func() {
		if t.LanAddr == "" {
			ui.Text(c, phoneSays(i18n.T("这台 Mac 还没有局域网地址：先连上 Wi‑Fi 或网线。", "This Mac has no LAN address yet: connect it to Wi‑Fi or a cable first."))).FontSize(12).TextColor(p.mute)
			return
		}
		copyLine(c, p, "lan-copy", "", t.LanAddr, u.toast)
		ui.Text(c, fmt.Sprintf(i18n.T("端口 %d · HTTP 和 SOCKS5 用同一个端口", "Port %d · HTTP and SOCKS5 share one port"), t.Port)).FontSize(11).TextColor(p.mute)
		if !onAndroid {
			return
		}
		// A phone shares only with a login (droidlock.go): the devices fill it in.
		user, pass, ok := lanLoginOf(u.shownSettings())
		if !ok {
			ui.Text(c, i18n.T("没有认证，还没共享：在设置 › 入站 › 认证里加一个用户名:密码", "No login, so not shared yet: add a user:password under Settings › Inbound › Authentication")).FontSize(12).TextColor(p.warn)
			return
		}
		copyLine(c, p, "lan-user", i18n.T("用户名", "User"), user, u.toast)
		copyLine(c, p, "lan-pass", i18n.T("密码", "Password"), pass, u.toast)
	})
}

// gwBody is 网关模式's card on a phone's 局域网 page: where it stands, and
// on, gwGuide's address, warnings and automatic step.
func (u *UI) gwBody(c *ui.Context, p *pal) {
	dot, status := u.gatewayStatus(p)
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(6, 6).Radius(p.r(3)).Background(dot).Shrink(0)
		ui.Text(c, status).FontSize(12).TextColor(p.ink2).Shrink(1).MinWidth(0)
	})
	if u.gatewayShownOn() {
		u.gwGuide(c, p)
	}
}
