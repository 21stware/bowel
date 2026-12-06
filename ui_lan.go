package main

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// Sharing with the LAN, in the hero: on the board two switches under
// TUN, one letting the LAN's devices connect to the port, one gateway
// mode, where devices need no proxy at all; open, a card for each.

// sideSwitch is a row of the hero's under its dashed line, as TUN's: the
// word, lit while in use, where it stands, and its switch.
func (u *UI) sideSwitch(c *ui.Context, p *pal, id, word string, lit, busy bool, dot ui.Color, text string, sw func()) {
	ui.Row(c.Key(id)).Gap(12).Padding(4, 0).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Wrap().Justify(ui.Start).GapX(12).GapY(2).AlignItems(ui.Baseline).Grow(1).Shrink(1).Basis(0).MinWidth(0).Children(func() {
			col := p.faint
			if lit {
				col = p.ink
			}
			// The word flies to the title of its card when the cell opens.
			u.share(c, entryMatch{id}, "entry:"+id, func(c *ui.Context) ui.Element {
				return shimmer(dispIn(ui.Text(c, word), p, col).FontSize(16).FontWeight(600).TextColor(col).NoWrap(), busy, p)
			}).Shrink(0).Grow(1)
			tcol := p.mute
			if dot == p.signal || dot == p.warn {
				tcol = dot
			}
			ui.Row(c).Gap(6).Shrink(1).MinWidth(0).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(6, 6).Radius(p.r(3)).Background(dot).Shrink(0)
				shimmer(ui.Text(c, text).FontSize(11.5).TextColor(tcol).Shrink(1).MinWidth(0).MaxLines(1).Ellipsis("…"), busy, p)
			})
		})
		ui.Row(c).Shrink(0).Children(sw)
	})
}

func lanWord() string     { return i18n.T("局域网", "LAN") }
func gatewayWord() string { return i18n.T("网关", "Gateway") }

// lanSwitches are 局域网 and 网关 on the board.
func (u *UI) lanSwitches(c *ui.Context, p *pal) {
	t := u.snap.Takeover
	dot, text := p.faint, i18n.T("未使用", "Not in use")
	switch {
	case t.Lan && t.LanAddr == "":
		dot, text = p.warn, i18n.T("还没有局域网地址", "No LAN address yet")
	case t.Lan:
		dot, text = p.good, fmt.Sprintf("%s:%d", t.LanAddr, t.Port)
	}
	u.sideSwitch(c, p, "lan", lanWord(), t.Lan, false, dot, text, func() {
		on := t.Lan
		if toggle(c.Key("switch"), p, &on).Label(i18n.T("允许局域网连接", "Allow LAN connections")).Changed() && u.app != nil {
			u.do(func() error { return u.app.setLan(on) })
		}
	})
	if !gatewaySupported() {
		return
	}
	dot, text = u.gatewayStatus(p)
	busy := u.gw.flipping || u.pending("gateway")
	u.sideSwitch(c, p, "gateway", gatewayWord(), u.gatewayShownOn(), busy, dot, text, func() {
		ask := u.gw.ask
		u.gatewaySwitch(c, p, "switch", u.toast)
		if u.gw.ask != "" && ask == "" { // off while devices have their addresses here: ask in the dialog
			u.gw.dialog, u.gw.askHere = true, true
		}
	})
}

// gwGuide is the gateway on: the one address to fill in, what about this
// Mac stands in the way, one line each, and the way to the automatic
// step.
func (u *UI) gwGuide(c *ui.Context, p *pal) {
	g := u.snap.Takeover.Gateway
	if g.IP == "" {
		ui.Text(c, phoneSays(i18n.T("这台 Mac 还没有局域网地址：先连上 Wi‑Fi 或网线。", "This Mac has no LAN address yet: connect it to Wi‑Fi or a cable first."))).FontSize(12).TextColor(p.mute)
		return
	}
	copyLine(c, p, "gw-copy", i18n.T("网关和 DNS 都填", "Gateway and DNS:"), g.IP, u.toast)
	warn := func(short, long string) {
		ui.Text(c, "⚠ "+short).FontSize(11.5).TextColor(p.warn).MaxLines(1).Ellipsis("…").Tooltip(long)
	}
	if g.DHCP {
		warn(i18n.T("地址由 DHCP 分配，可能会变：建议改成固定地址", "Its address comes from DHCP and may change: fix it"), gatewayDHCPTip())
	}
	if g.WiFi {
		warn(phoneSays(i18n.T("这台 Mac 用 Wi‑Fi 上网，设备速度受 Wi‑Fi 影响", "This Mac is on Wi‑Fi: devices go as fast as it does")), gatewayWiFiTip())
	}
	a := g.Auto
	ui.Row(c.Key("gw-auto-link")).Gap(8).AlignItems(ui.Center).Margin(2, 0, 0, 0).Children(func() {
		open := func() { u.gw.dialog = true }
		switch {
		case a.Wanted && a.Status == "on" && !u.pending("gateway:auto"):
			ui.Text(c, i18n.T("新设备自动接入 · 已开", "New devices join automatically · On")).FontSize(12).FontWeight(600).TextColor(p.good).Shrink(1).MinWidth(0)
			link(c.Key("gw-auto-more"), p, i18n.T("详情", "Details"), open)
			link(c.Key("gw-auto-stop"), p, i18n.T("关闭", "Turn off"), func() { u.gw.ask, u.gw.askHere, u.gw.dialog = "manual", true, true })
		case a.Wanted || u.pending("gateway:auto"):
			ui.Text(c, i18n.T("新设备自动接入", "New devices join automatically")).FontSize(12).FontWeight(600).TextColor(p.ink2).Shrink(0)
			col, word := p.signal, i18n.T("没有在分配地址", "Not handing out addresses")
			if u.pending("gateway:auto") || a.Status == "starting" {
				col, word = p.mute, i18n.T("正在应用…", "Applying…")
			}
			ui.Text(c, word).FontSize(12).TextColor(col).MaxLines(1).Ellipsis("…").Shrink(1).MinWidth(0)
			link(c.Key("gw-auto-more"), p, i18n.T("详情", "Details"), open)
		default:
			link(c.Key("gw-auto-open"), p, i18n.T("让新设备自动接入 ›", "Let new devices join automatically ›"), open)
		}
	})
}

// gwAutoDialog is 让新设备自动接入: the automatic step, where bowel hands
// out the LAN's addresses, with every state gatewayAuto has.
func (u *UI) gwAutoDialog(c *ui.Context, p *pal) {
	if !u.gw.dialog && u.gw.askHere { // closed with its question unanswered: no answer
		u.gw.ask, u.gw.askHere = "", false
	}
	ui.Modal(c.Key("gw-auto-dialog"), &u.gw.dialog, func() {
		g := u.snap.Takeover.Gateway
		ui.Column(c).Gap(12).Width(dialogW(c, 480)).Children(func() {
			ui.Text(c, i18n.T("让新设备自动接入", "Let new devices join automatically")).FontSize(18).FontWeight(700).TextColor(p.ink)
			ui.Text(c, i18n.T("由 Bowel 给局域网分配地址：新设备连上 Wi‑Fi 就走 Bowel，不用一台台设置网关。",
				"Bowel hands out the LAN's addresses: a new device follows Bowel as soon as it joins the Wi‑Fi, with no gateway to set on each one.")).FontSize(13).LineHeight(1.5).TextColor(p.ink2)
			ui.Column(c).Padding(12, 14).Radius(p.r(10)).Border(1, p.hair).Children(func() {
				u.gatewayAuto(c, p, u.toast)
			})
			if g.DHCP {
				gatewayTip(c, p, p.warn, gatewayDHCPTip())
			}
			ui.Row(c).Children(func() {
				ui.Box(c).Grow(1)
				btn(c.Key("gw-auto-done"), p, i18n.T("完成", "Done")).OnClick(func() { u.gw.dialog = false })
			})
		})
	})
}

// copyLine is a value to fill in, after what to do with it, and its copy
// button.
func copyLine(c *ui.Context, p *pal, key, lead, val string, toast func(string)) {
	ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
		if lead != "" {
			ui.Text(c, lead).FontSize(12).TextColor(p.ink2).NoWrap()
		}
		ui.Text(c, val).Font(actMono).FontSize(13).FontWeight(700).TextColor(p.ink).Selectable().MinWidth(0)
		btn(c.Key(key), p, i18n.T("复制", "Copy")).Shrink(0).OnClick(func() {
			c.WriteClipboard(val)
			toast(fmt.Sprintf(i18n.T("已复制 %s", "Copied %s"), val))
		})
	})
}
