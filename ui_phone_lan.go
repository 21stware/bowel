package main

// The LAN cards as the phone's 主控 shows them (ui_phone_cells.go): the
// desktop moved these into 接管's 开发者配置 (ui_takeover_table.go).

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// lanCards are 允许局域网连接 and 网关模式, side by side, with what both
// need under them.
func (u *UI) lanCards(p *pal) {
	t := u.snap.Takeover
	card := func(key, title, sub string, sw func(), body func()) {
		// TODO(mygo 1.0): .Radius(p.r(10)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(p.card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Key(key).Style(s.Gap(8), s.Padding(14, 16), s.Grow(1), s.Shrink(1), s.Basis(0), s.MinWidth(0), s.Radius(p.r(10)), s.BorderWidth(1), s.BorderColor(p.hair), s.Background(p.card)).Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				disp(ui.Text(title), p).Style(s.FontSize(15), s.FontWeight(700), s.TextColor(p.ink), s.Grow(1))
				sw()
			})
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(sub).Style(s.FontSize(11.5), s.TextColor(p.mute))
			// TODO(mygo 1.0): .BorderColor(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Height(1), s.Margin(1, 0), s.BorderStyle(s.Dashed), s.BorderColor(p.hair), s.BorderWidth(1, 0, 0, 0))
			body()
		})
	}
	ui.Row().Key("lan-cards").Style(s.Gap(12), s.Align(s.Start), s.Margin(0, 0, 14, 0)).Children(func() {
		card("lan-card", i18n.T("允许局域网连接", "Allow LAN connections"), phoneSays(i18n.T("设备手动把代理设成这台 Mac", "Devices set this Mac as their proxy by hand")), func() {
			on := t.Lan
			// TODO(mygo 1.0): toggle no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if toggle(p, &on).Label(i18n.T("允许局域网连接", "Allow LAN connections")).Changed() && u.app != nil {
				u.do(func() error { return u.app.setLan(on) })
			}
		}, func() { u.lanBody(p) })
		if !gatewaySupported() {
			return
		}
		card("gw-card", i18n.T("网关模式", "Gateway mode"), phoneSays(i18n.T("设备不用设代理，网关和 DNS 指向这台 Mac", "Devices set no proxy: their gateway and DNS point at this Mac")), func() {
			ask := u.gw.ask
			u.gatewaySwitch(p, "gateway", u.toast)
			if u.gw.ask != "" && ask == "" { // off while devices have their addresses here: ask in the dialog
				u.gw.dialog, u.gw.askHere = true, true
			}
		}, func() { u.gwBody(p) })
	})
	// The firewall stands in the way of both: its note under them.
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if gatewaySupported() && u.gatewayShownOn() && t.Gateway.Firewall {
		ui.Column().Key("lan-fw").Style(s.Margin(-4, 0, 14, 0)).Children(func() { gatewayTip(p, p.warn, firewallTip()) })
	}
	if gatewaySupported() {
		u.gwAutoDialog(p)
	}
}

// lanBody is 允许局域网连接's card: on, the address to fill in; off, the
// port this Mac alone uses.
func (u *UI) lanBody(p *pal) {
	t := u.snap.Takeover
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !t.Lan {
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf("%s %d", i18n.T("本地端口", "Local port"), t.Port).Style(s.FontSize(12), s.TextColor(p.mute))
		return
	}
	ui.Column().Style(s.Gap(3)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if t.LanAddr == "" {
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(phoneSays(i18n.T("这台 Mac 还没有局域网地址：先连上 Wi‑Fi 或网线。", "This Mac has no LAN address yet: connect it to Wi‑Fi or a cable first."))).Style(s.FontSize(12), s.TextColor(p.mute))
			return
		}
		copyLine(p, "lan-copy", "", t.LanAddr, u.toast)
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf(i18n.T("端口 %d · HTTP 和 SOCKS5 用同一个端口", "Port %d · HTTP and SOCKS5 share one port"), t.Port).Style(s.FontSize(11), s.TextColor(p.mute))
		if !onAndroid {
			return
		}
		// A phone shares only with a login (droidlock.go): the devices fill it in.
		user, pass, ok := lanLoginOf(u.shownSettings())
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !ok {
			// TODO(mygo 1.0): .TextColor(p.warn) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("没有认证，还没共享：在设置 › 入站 › 认证里加一个用户名:密码", "No login, so not shared yet: add a user:password under Settings › Inbound › Authentication")).Style(s.FontSize(12), s.TextColor(p.warn))
			return
		}
		copyLine(p, "lan-user", i18n.T("用户名", "User"), user, u.toast)
		copyLine(p, "lan-pass", i18n.T("密码", "Password"), pass, u.toast)
	})
}

// gwBody is 网关模式's card on a phone's 局域网 page: where it stands, and
// on, gwGuide's address, warnings and automatic step.
func (u *UI) gwBody(p *pal) {
	dot, status := u.gatewayStatus(p)
	ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
		// TODO(mygo 1.0): .Radius(p.r(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(dot) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Size(6, 6).Style(s.Radius(p.r(3)), s.Background(dot), s.NoShrink(true))
		// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(status).Style(s.FontSize(12), s.TextColor(p.ink2), s.Shrink(1), s.MinWidth(0))
	})
	if u.gatewayShownOn() {
		u.gwGuide(p)
	}
}
