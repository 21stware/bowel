package main

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/qr"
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

// lanQR is the setup page's QR code, made once for its address, and
// whether it is up enlarged.
type lanQR struct {
	url  string
	bmp  *ui.Bitmap
	open bool
}

// lanQRBitmap is the code of url, made again only when url changes.
func (u *UI) lanQRBitmap(url string) *ui.Bitmap {
	q := &u.lanq
	if url == "" {
		q.url, q.bmp, q.open = "", nil, false
		return nil
	}
	if q.url != url {
		q.url, q.bmp = url, nil
		if code, err := qr.Encode(url); err == nil {
			q.bmp = ui.NewBitmap(code).Pixelated()
		}
	}
	return q.bmp
}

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
		card("lan-card", i18n.T("允许局域网连接", "Allow LAN connections"), i18n.T("设备手动把代理设成这台 Mac", "Devices set this Mac as their proxy by hand"), func() {
			on := t.Lan
			if toggle(c.Key("lan"), p, &on).Label(i18n.T("允许局域网连接", "Allow LAN connections")).Changed() && u.app != nil {
				u.do(func() error { return u.app.setLan(on) })
			}
		}, func() { u.lanBody(c, p) })
		if !gatewaySupported() {
			return
		}
		card("gw-card", i18n.T("网关模式", "Gateway mode"), i18n.T("设备不用设代理，网关和 DNS 指向这台 Mac", "Devices set no proxy: their gateway and DNS point at this Mac"), func() {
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
	u.lanQRDialog(c, p)
	if gatewaySupported() {
		u.gwAutoDialog(c, p)
	}
}

// lanBody is 允许局域网连接's card: on, the address to fill in and the code
// a phone scans for the setup page; off, the port this Mac alone uses.
func (u *UI) lanBody(c *ui.Context, p *pal) {
	t := u.snap.Takeover
	if !t.Lan {
		u.lanQRBitmap("") // forget the page's code, and close it
		ui.Text(c, fmt.Sprintf(i18n.T("本地端口 %d · 现在只有这台 Mac 能用", "Local port %d · Only this Mac can use it now"), t.Port)).FontSize(12).TextColor(p.mute)
		return
	}
	bmp := u.lanQRBitmap(t.LanSetup)
	ui.Row(c).Gap(12).AlignItems(ui.Start).Children(func() {
		ui.Column(c).Gap(3).Grow(1).Basis(0).MinWidth(0).Children(func() {
			if t.LanAddr == "" {
				ui.Text(c, i18n.T("这台 Mac 还没有局域网地址：先连上 Wi‑Fi 或网线。", "This Mac has no LAN address yet: connect it to Wi‑Fi or a cable first.")).FontSize(12).TextColor(p.mute)
				return
			}
			copyLine(c, p, "lan-copy", "", t.LanAddr, u.toast)
			ui.Text(c, fmt.Sprintf(i18n.T("端口 %d · HTTP 和 SOCKS5 用同一个端口", "Port %d · HTTP and SOCKS5 share one port"), t.Port)).FontSize(11).TextColor(p.mute)
			if bmp != nil {
				ui.Text(c, i18n.T("手机扫码打开设置页：照着填代理，地址点一下就能复制，也有 PAC 自动配置的网址。",
					"Scan with a phone for the setup page: what to fill in, addresses copied with a tap, and a PAC address for automatic setup.")).FontSize(11).LineHeight(1.45).TextColor(p.mute).Margin(3, 0, 0, 0)
			}
		})
		if bmp != nil {
			// Black on white in either theme, as scanners expect.
			ui.ButtonBase(c.Key("lan-qr")).Size(74, 74).Padding(5).Radius(p.r(6)).Background(ui.Hex("#ffffff")).Border(1, p.hair).Shrink(0).
				Label(i18n.T("设置页的二维码，点一下放大", "The setup page's QR code: click to enlarge")).OnClick(func() { u.lanq.open = true }).Children(func() {
				ui.Image(c, bmp).Fill()
			})
		}
	})
}

// lanQRDialog is the setup page's code enlarged, with its address.
func (u *UI) lanQRDialog(c *ui.Context, p *pal) {
	q := &u.lanq
	ui.Modal(c.Key("lan-qr-dialog"), &q.open, func() {
		ui.Column(c).Gap(12).Width(340).AlignItems(ui.Center).Children(func() {
			ui.Text(c, i18n.T("用手机扫码", "Scan with a phone")).FontSize(18).FontWeight(700).TextColor(p.ink)
			if q.bmp != nil {
				ui.Box(c).Size(264, 264).Padding(12).Radius(p.r(10)).Background(ui.Hex("#ffffff")).Children(func() {
					ui.Image(c, q.bmp).Fill().Label(i18n.T("二维码", "QR code"))
				})
			}
			ui.Text(c, i18n.T("打开的设置页会告诉设备代理的地址和端口。只在允许局域网连接时能打开。",
				"The page it opens tells the device the proxy's address and port. It opens only while LAN connections are allowed.")).FontSize(12).LineHeight(1.45).TextColor(p.mute).AlignSelf(ui.Stretch)
			ui.Text(c, q.url).Font(actMono).FontSize(11.5).TextColor(p.ink2).Selectable().AlignSelf(ui.Stretch)
			ui.Row(c).Gap(8).AlignSelf(ui.Stretch).Children(func() {
				btn(c.Key("lan-qr-copy"), p, i18n.T("复制网址", "Copy URL")).OnClick(func() {
					c.WriteClipboard(q.url)
					u.toast(fmt.Sprintf(i18n.T("已复制 %s", "Copied %s"), q.url))
				})
				ui.Box(c).Grow(1)
				btn(c.Key("lan-qr-done"), p, i18n.T("完成", "Done")).OnClick(func() { q.open = false })
			})
		})
	})
}

// gwBody is 网关模式's card: where it stands, and on, the one address to
// fill in, what about this Mac stands in the way, one line each, and the
// way to the automatic step.
func (u *UI) gwBody(c *ui.Context, p *pal) {
	g := u.snap.Takeover.Gateway
	dot, status := u.gatewayStatus(p)
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(6, 6).Radius(p.r(3)).Background(dot).Shrink(0)
		ui.Text(c, status).FontSize(12).TextColor(p.ink2).Shrink(1).MinWidth(0)
	})
	if !u.gatewayShownOn() {
		ui.Text(c, gatewayDesc()).FontSize(11.5).TextColor(p.mute)
		return
	}
	if g.IP == "" {
		ui.Text(c, i18n.T("这台 Mac 还没有局域网地址：先连上 Wi‑Fi 或网线。", "This Mac has no LAN address yet: connect it to Wi‑Fi or a cable first.")).FontSize(12).TextColor(p.mute)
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
		warn(i18n.T("这台 Mac 用 Wi‑Fi 上网，设备速度受 Wi‑Fi 影响", "This Mac is on Wi‑Fi: devices go as fast as it does"), gatewayWiFiTip())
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
		ui.Column(c).Gap(12).Width(480).Children(func() {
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
