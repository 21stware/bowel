package main

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// Sharing with the LAN, in the hero: on the board two switches under
// TUN, one letting the LAN's devices connect to the port, one gateway
// mode, where devices need no proxy at all; open, a card for each.

// sideSwitch is a row of the hero's under its dashed line, as TUN's: the
// word, lit while in use, where it stands, and its switch.
func (u *UI) sideSwitch(p *pal, id, word string, lit, busy bool, dot s.Color, text string, sw func()) {
	ui.Row().Key(id).Style(s.Gap(12), s.Padding(4, 0), s.Align(s.Center)).Children(func() {
		ui.Row().Style(s.Wrap(true), s.Justify(s.Start), s.GapX(12), s.GapY(2), s.Align(s.Baseline), s.Grow(1), s.Shrink(1), s.Basis(0), s.MinWidth(0)).Children(func() {
			col := p.faint
			if lit {
				col = p.ink
			}
			// The word flies to the title of its card when the cell opens.
			u.share(entryMatch{id}, "entry:"+id, func() ui.Element {
				// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				return shimmer(dispIn(ui.Text(word), p, col).Style(s.FontSize(16), s.FontWeight(600), s.TextColor(col), s.NoWrap(true)), busy, p)
			}).Style(s.NoShrink(true), s.Grow(1))
			tcol := p.mute
			if dot == p.signal || dot == p.warn {
				tcol = dot
			}
			ui.Row().Style(s.Gap(6), s.Shrink(1), s.MinWidth(0), s.Align(s.Center)).Children(func() {
				// TODO(mygo 1.0): .Radius(p.r(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Size(6, 6).Style(s.Radius(p.r(3)), s.Background(dot), s.NoShrink(true))
				// TODO(mygo 1.0): .TextColor(tcol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				shimmer(ui.Text(text).Style(s.FontSize(11.5), s.TextColor(tcol), s.Shrink(1), s.MinWidth(0), s.MaxLines(1), s.Ellipsis("…")), busy, p)
			})
		})
		ui.Row().Style(s.NoShrink(true)).Children(sw)
	})
}

func lanWord() string     { return i18n.T("局域网", "LAN") }
func gatewayWord() string { return i18n.T("网关", "Gateway") }

// lanSwitches are 局域网 and 网关 on the board.
func (u *UI) lanSwitches(p *pal) {
	t := u.snap.Takeover
	dot, text := p.faint, i18n.T("未使用", "Not in use")
	switch {
	case t.Lan && t.LanAddr == "":
		dot, text = p.warn, i18n.T("还没有局域网地址", "No LAN address yet")
	case t.Lan:
		dot, text = p.good, fmt.Sprintf("%s:%d", t.LanAddr, t.Port)
	}
	u.sideSwitch(p, "lan", lanWord(), t.Lan, false, dot, text, func() {
		on := t.Lan
		// TODO(mygo 1.0): toggle no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if toggle(p, &on).Label(i18n.T("允许局域网连接", "Allow LAN connections")).Changed() && u.app != nil {
			u.do(func() error { return u.app.setLan(on) })
		}
	})
	if !gatewaySupported() {
		return
	}
	dot, text = u.gatewayStatus(p)
	busy := u.gw.flipping || u.pending("gateway")
	u.sideSwitch(p, "gateway", gatewayWord(), u.gatewayShownOn(), busy, dot, text, func() {
		ask := u.gw.ask
		u.gatewaySwitch(p, "switch", u.toast)
		if u.gw.ask != "" && ask == "" { // off while devices have their addresses here: ask in the dialog
			u.gw.dialog, u.gw.askHere = true, true
		}
	})
}

// gwGuide is the gateway on: the one address to fill in, what about this
// Mac stands in the way, one line each, and the way to the automatic
// step.
func (u *UI) gwGuide(p *pal) {
	g := u.snap.Takeover.Gateway
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if g.IP == "" {
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(phoneSays(i18n.T("这台 Mac 还没有局域网地址：先连上 Wi‑Fi 或网线。", "This Mac has no LAN address yet: connect it to Wi‑Fi or a cable first."))).Style(s.FontSize(12), s.TextColor(p.mute))
		return
	}
	copyLine(p, "gw-copy", i18n.T("网关和 DNS 都填", "Gateway and DNS:"), g.IP, u.toast)
	warn := func(short, long string) {
		// TODO(mygo 1.0): .TextColor(p.warn) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("⚠ "+short).Style(s.FontSize(11.5), s.TextColor(p.warn), s.MaxLines(1), s.Ellipsis("…")).Tooltip(long)
	}
	if g.DHCP {
		warn(i18n.T("地址由 DHCP 分配，可能会变：建议改成固定地址", "Its address comes from DHCP and may change: fix it"), gatewayDHCPTip())
	}
	if g.WiFi {
		warn(phoneSays(i18n.T("这台 Mac 用 Wi‑Fi 上网，设备速度受 Wi‑Fi 影响", "This Mac is on Wi‑Fi: devices go as fast as it does")), gatewayWiFiTip())
	}
	a := g.Auto
	ui.Row().Key("gw-auto-link").Style(s.Gap(8), s.Align(s.Center), s.Margin(2, 0, 0, 0)).Children(func() {
		open := func() { u.gw.dialog = true }
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case a.Wanted && a.Status == "on" && !u.pending("gateway:auto"):
			// TODO(mygo 1.0): .TextColor(p.good) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("新设备自动接入 · 已开", "New devices join automatically · On")).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.good), s.Shrink(1), s.MinWidth(0))
			// TODO(mygo 1.0): link no longer takes a context: give the key to the element it makes with .Key
			link(p, i18n.T("详情", "Details"), open)
			// TODO(mygo 1.0): link no longer takes a context: give the key to the element it makes with .Key
			link(p, i18n.T("关闭", "Turn off"), func() { u.gw.ask, u.gw.askHere, u.gw.dialog = "manual", true, true })
		case a.Wanted || u.pending("gateway:auto"):
			// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("新设备自动接入", "New devices join automatically")).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.ink2), s.NoShrink(true))
			col, word := p.signal, i18n.T("没有在分配地址", "Not handing out addresses")
			if u.pending("gateway:auto") || a.Status == "starting" {
				col, word = p.mute, i18n.T("正在应用…", "Applying…")
			}
			// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(word).Style(s.FontSize(12), s.TextColor(col), s.MaxLines(1), s.Ellipsis("…"), s.Shrink(1), s.MinWidth(0))
			// TODO(mygo 1.0): link no longer takes a context: give the key to the element it makes with .Key
			link(p, i18n.T("详情", "Details"), open)
		default:
			// TODO(mygo 1.0): link no longer takes a context: give the key to the element it makes with .Key
			link(p, i18n.T("让新设备自动接入 ›", "Let new devices join automatically ›"), open)
		}
	})
}

// gwAutoDialog is 让新设备自动接入: the automatic step, where bowel hands
// out the LAN's addresses, with every state gatewayAuto has.
func (u *UI) gwAutoDialog(p *pal) {
	if !u.gw.dialog && u.gw.askHere { // closed with its question unanswered: no answer
		u.gw.ask, u.gw.askHere = "", false
	}
	// TODO(mygo 1.0): ui.Modal takes a signal in 1.0, not a pointer: keep u.gw.dialog in a *ui.Signal and pass it
	// TODO(mygo 1.0): ui.Modal is gone: use ui.Dialog(open, func(panel ui.Element) { … })
	ui.Modal(&u.gw.dialog, func() {
		g := u.snap.Takeover.Gateway
		ui.Column().Style(s.Gap(12), s.Width(dialogW(480))).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("让新设备自动接入", "Let new devices join automatically")).Style(s.FontSize(18), s.FontWeight(700), s.TextColor(p.ink))
			// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("由 Bowel 给局域网分配地址：新设备连上 Wi‑Fi 就走 Bowel，不用一台台设置网关。",
				"Bowel hands out the LAN's addresses: a new device follows Bowel as soon as it joins the Wi‑Fi, with no gateway to set on each one.")).Style(s.FontSize(13), s.LineHeight(1.5), s.TextColor(p.ink2))
			// TODO(mygo 1.0): .Radius(p.r(10)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Padding(12, 14), s.Radius(p.r(10)), s.BorderWidth(1), s.BorderColor(p.hair)).Children(func() {
				u.gatewayAuto(p, u.toast)
			})
			if g.DHCP {
				gatewayTip(p, p.warn, gatewayDHCPTip())
			}
			ui.Row().Children(func() {
				ui.Box().Style(s.Grow(1))
				// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
				btn(p, i18n.T("完成", "Done")).OnClick(func() { u.gw.dialog = false })
			})
		})
	}).Key("gw-auto-dialog")

}

// copyLine is a value to fill in, after what to do with it, and its copy
// button.
func copyLine(p *pal, key, lead, val string, toast func(string)) {
	c := ui.Current()
	ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
		if lead != "" {
			// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(lead).Style(s.FontSize(12), s.TextColor(p.ink2), s.NoWrap(true))
		}
		// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(val).Style(s.Font(actMono), s.FontSize(13), s.FontWeight(700), s.TextColor(p.ink), s.MinWidth(0)).Selectable()
		// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
		btn(p, i18n.T("复制", "Copy")).Style(s.NoShrink(true)).OnClick(func() {
			c.WriteClipboard(val)
			toast(fmt.Sprintf(i18n.T("已复制 %s", "Copied %s"), val))
		})
	})
}
