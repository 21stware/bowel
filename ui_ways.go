package main

// The ways of taking over, and the modes' marks. 接管 is the one switch
// that turns it on and off; under it the system proxy or TUN is picked,
// one or the other. Both at once is the settings window's (TUN's page).

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// modeIcons are the modes' marks: rule splits, global goes round the
// world, direct joins two points with nothing between (no arrow, which
// would read as a button).
var modeIcons = map[string]*ui.SVG{
	"rule":   icon(`<circle cx="5" cy="12" r="2"/><path d="M7 12h3c2 0 3-1 4-3l1-2h4"/><path d="M10 12c2 0 3 1 4 3l1 2h4"/><path d="m17 5 2 2-2 2"/><path d="m17 15 2 2-2 2"/>`),
	"global": icon(`<circle cx="12" cy="12" r="9"/><path d="M3 12h18"/><path d="M12 3a14 14 0 0 1 0 18a14 14 0 0 1 0-18z"/>`),
	"direct": icon(`<circle cx="5" cy="12" r="2"/><circle cx="19" cy="12" r="2"/><path d="M7 12h10"/>`),
}

type modeIconMatch struct{ mode string }

// modeIcon is a mode's mark, shared by the board's word and the card's
// title as the word is, so the two fly together.
func (u *UI) modeIcon(c *ui.Context, m string, size float32, col ui.Color) ui.Element {
	return u.share(c, modeIconMatch{m}, "modeicon:"+m, func(c *ui.Context) ui.Element {
		return ui.Icon(c, modeIcons[m]).Size(size, size).TextColor(col).Shrink(0).AccessHidden(true)
	})
}

// wayWord is what a way is called.
func wayWord(id string) string {
	if id == "tun" {
		return "TUN"
	}
	return i18n.T("系统代理", "System proxy")
}

// wayPicked is whether the settings pick way id, taken over or not.
func (u *UI) wayPicked(id string) bool {
	if id == "tun" {
		return u.snap.Takeover.Tun.Wanted
	}
	return u.snap.Takeover.System.Wanted
}

// bothWays is whether the settings window set both ways at once.
func (u *UI) bothWays() bool {
	t := u.snap.Takeover
	return t.System.Wanted && t.Tun.Wanted
}

// wayStatus is where a way stands: its dot, what to say and its color.
func (u *UI) wayStatus(p *pal, id string) (ui.Color, string, ui.Color) {
	t := u.snap.Takeover
	e := t.System
	if id == "tun" {
		e = t.Tun
	}
	switch {
	case id == "tun" && e.Asking:
		return p.warn, tunAskWait(), p.warn
	case u.pending("entry:" + id):
		if id == "tun" && e.Status == "install" {
			return p.faint, i18n.T("正在安装，请在系统弹窗中确认…", "Installing; confirm in the system dialog…"), p.mute
		}
		return p.faint, i18n.T("正在应用…", "Applying…"), p.mute
	case !e.Wanted && id == "tun" && e.Status == "error":
		return p.signal, e.Detail, p.signal
	case !e.Wanted && id == "tun" && e.Status == "install" && e.Detail != "": // the last attempt stopped half way
		return p.warn, e.Detail, p.warn
	case !e.Wanted && id == "tun" && e.Status == "install":
		return p.faint, tunInstallHint(), p.mute
	case !e.Wanted:
		return p.faint, i18n.T("未使用", "Not in use"), p.mute
	case !t.On:
		return p.faint, i18n.T("接管后生效", "Takes effect once taken over"), p.mute
	case e.Status == "hijacked":
		return p.signal, i18n.T("被其他程序改掉了", "Changed by another app"), p.signal
	case e.Status == "error":
		return p.signal, e.Detail, p.signal
	case e.Status == "on":
		s := i18n.T("生效中", "Active")
		if id == "tun" && e.Detail != "" {
			s += " · " + e.Detail
		}
		return p.good, s, p.mute
	}
	return p.faint, i18n.T("正在应用…", "Applying…"), p.mute
}

// pickWay picks a way, unless it is the one picked alone already.
func (u *UI) pickWay(id string) {
	if u.app == nil || u.pending("entry:sys") || u.pending("entry:tun") || (u.wayPicked(id) && !u.bothWays()) {
		return
	}
	u.do(func() error { return u.app.setWay(id) })
}

// wayLine is the board's row under the modes: the two ways, the picked
// one in ink, and where it stands. A press on the other picks it.
func (u *UI) wayLine(c *ui.Context, p *pal) {
	t := u.snap.Takeover
	ui.Row(c.Key("ways")).Gap(12).Padding(6, 0).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Gap(18).AlignItems(ui.Center).Shrink(0).Children(func() {
			for _, id := range []string{"sys", "tun"} {
				chosen := u.wayPicked(id)
				busy := u.pending("entry:" + id)
				b := ui.ButtonBase(c.Key(id)).Column().AlignItems(ui.Start).Label(wayWord(id)).OnClick(func() { u.pickWay(id) })
				if p.brackets() {
					picked(b.Padding(3, 8).Margin(-3, -8), p, chosen)
				}
				b.Children(func() {
					col := p.faint
					switch {
					case chosen && t.On:
						col = p.ink
					case chosen:
						col = p.ink2
					case b.Hovered():
						col = p.mute
					}
					// The word flies to its card's title when the cell opens.
					u.share(c, entryMatch{id}, "entry:"+id, func(c *ui.Context) ui.Element {
						return shimmer(dispIn(ui.Text(c, wayWord(id)), p, col).FontSize(20).FontWeight(600).TextColor(col).NoWrap(), busy, p)
					})
					line := ui.Box(c).Height(2).Margin(3, 0, 0, 0).AlignSelf(ui.Stretch)
					if chosen {
						line.Background(col)
					}
				})
			}
		})
		ui.Spacer(c).MinWidth(0)
		id := "sys"
		if t.Tun.Wanted {
			id = "tun"
		}
		dot, text, tcol := u.wayStatus(p, id)
		if u.bothWays() && t.On {
			text = i18n.T("两个都开着 · 在设置里改", "Both are on · Change it in Settings")
		}
		ui.Row(c).Gap(6).Shrink(1).MinWidth(0).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(6, 6).Radius(p.r(3)).Background(dot).Shrink(0)
			shimmer(ui.Text(c, text).FontSize(11.5).TextColor(tcol).Shrink(1).MinWidth(0).MaxLines(1).Ellipsis("…").Tooltip(text), u.pending("entry:"+id), p)
		})
	})
}

// ---- The 接管 cell ----

func takeoverWord() string { return i18n.T("开发者配置", "Developer setup") }

// takeoverNormal is the board's: the ways, 局域网 and 网关, the
// developer tools and where they download from, then what it leaves
// alone, the developer networks. A press on a row opens the cell at its
// section.
func (u *UI) takeoverNormal(c *ui.Context, p *pal) {
	dashed := func() {
		ui.Box(c).Height(1).Margin(3, 0).BorderStyle(ui.BorderDashed).BorderWidth(1, 0, 0, 0).BorderColor(p.hair)
	}
	openAt := func(key, sec string, body func()) {
		ui.ButtonBase(c.Key(key)).Column().AlignItems(ui.Stretch).Justify(ui.Start).Cursor(ui.CursorPointer).OnClick(func() {
			u.home.x, u.home.sub, u.home.goSec = "takeover", "", sec
			switch sec { // the list a row speaks of comes open
			case "tools":
				u.home.toolsList = true
			case "sources":
				u.home.srcList = true
			}
		}).Children(body)
	}
	pad(c, 14).Children(func() {
		cellKicker(c, p, "takeover", takeoverWord())
		ui.Column(c).Margin(6, 0, 0, 0).Children(func() {
			if onAndroid {
				// No system proxy on Android: taking over is the VPN, and
				// TUN how it carries the traffic, as the phone's own 主控.
				u.vpnTunRows(c, p)
			} else {
				u.wayLine(c, p)
			}
			dashed()
			openAt("lan-rows", "lan", func() { u.lanSwitches(c, p) })
			dashed()
			openAt("tools-row", "tools", func() { u.toolsRow(c, p) })
			if len(u.snap.Sources) > 0 {
				openAt("sources-row", "sources", func() { u.sourcesRow(c, p) })
			}
			dashed()
			openAt("dev-row", "dev", func() { u.devnetRow(c, p) })
		})
	})
}

// vpnTunRows is the way on an Android board: TUN, the VPN, which is what
// 接管's switch turns on there (setTakeover), so with no switch of its own.
func (u *UI) vpnTunRows(c *ui.Context, p *pal) {
	t := u.snap.Takeover
	busy := u.pending("entry:tun") || u.pending("takeover")
	status, active := u.tunStatus()
	dot := p.faint
	switch {
	case !t.On && !busy:
		status = i18n.T("接管时建立 VPN，所有应用经过它", "Taking over sets up a VPN every app goes through")
	case active:
		dot = p.good
	case t.Tun.Status == "error" && !busy:
		dot = p.signal
	}
	u.sideSwitch(c, p, "tun", "TUN", t.On, busy, dot, status, func() {})
}

// toolsRow is the developer tools on the board: how many aren't brought
// onto the proxy, or that all are.
func (u *UI) toolsRow(c *ui.Context, p *pal) {
	all := u.snap.Tools
	n := len(toolsMissing(all))
	dot, text := p.good, fmt.Sprintf(i18n.T("%d 个都已接入", "All %d on the proxy"), len(all))
	switch {
	case len(all) == 0:
		dot, text = p.faint, i18n.T("没找到开发工具", "No developer tools found")
	case n > 0:
		dot, text = p.warn, fmt.Sprintf(i18n.T("%d 个未接入流量", "%d not on the proxy"), n)
	}
	u.sideSwitch(c, p, "tools", i18n.T("开发工具", "Dev tools"), n < len(all), false, dot, text, func() { rowChevron(c, p) })
}

// rowChevron is the mark of a row that opens rather than switches: as
// wide as a switch, so that the rows' states end in one line, and on the
// line of the state it follows.
func rowChevron(c *ui.Context, p *pal) {
	ui.Row(c).Size(36, 20).Margin(10, 0, 0, 0).Justify(ui.End).AlignItems(ui.Center).Children(func() { chevronRight(c, p.ink2) })
}

// sourcesRow is where the tools download from, on the board: how many
// can't be reached, or that all can.
func (u *UI) sourcesRow(c *ui.Context, p *pal) {
	down := sourcesDown(u.snap.Sources)
	dot, text := p.good, fmt.Sprintf(i18n.T("%d 个都能连上", "All %d reachable"), len(u.snap.Sources))
	if len(down) > 0 {
		dot, text = p.warn, sourcesLine(down)
	}
	u.sideSwitch(c, p, "sources", i18n.T("下载源", "Sources"), true, false, dot, text, func() { rowChevron(c, p) })
}

// devnetRow is the developer networks on the board, as 局域网's row: kept
// direct or not, how Tailscale is, and the switch.
func (u *UI) devnetRow(c *ui.Context, p *pal) {
	on := !u.shownSettings().DevOff
	dot, text := p.faint, u.devnetState()
	if on {
		dot = p.good
		f := u.devnetFacts()[0]
		text += " · " + f[0] + " " + f[1]
	}
	u.sideSwitch(c, p, "devnet", devnetWord(), on, false, dot, text, func() { u.devnetSwitch(c, p) })
}

func (u *UI) takeoverCompact(c *ui.Context, p *pal, v string) {
	word := i18n.T("未接管", "Not taken over")
	if names := u.entryNames(); len(names) > 0 {
		word = strings.Join(names, " + ")
	}
	t := u.snap.Takeover
	var more []string
	if t.Lan {
		more = append(more, lanWord())
	}
	if gatewaySupported() && u.gatewayShownOn() {
		more = append(more, gatewayWord())
	}
	sub := ""
	if len(more) > 0 {
		sub = i18n.T("共享给 ", "Shared with ") + strings.Join(more, " · ")
	}
	u.compact(c, p, v, "takeover", takeoverWord(), func(size float32) {
		disp(ui.Text(c, word), p).FontSize(size).FontWeight(600).TextColor(p.ink).NoWrap()
	}, sub, nil)
}

// takeoverExpanded is the cell open, one page: the ways as cards with
// TUN's options, sharing with the LAN, the developer tools brought onto
// the proxy, the networks kept off it, and where the tools download from.
func (u *UI) takeoverExpanded(c *ui.Context, p *pal) {
	h := &u.home
	u.detailHead(c, p, "takeover", takeoverWord(), func() {
		detailTitle(c, p, i18n.T("接管、共享与开发工具", "Takeover, sharing and dev tools"))
	}, func() {
		on := u.snap.Takeover.On
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, i18n.T("接管", "Takeover")).FontSize(12.5).FontWeight(600).TextColor(p.ink)
			if toggle(c.Key("master"), p, &on).Label(i18n.T("接管", "Take over")).Disabled(u.pending("takeover")).Changed() {
				u.do(func() error { return u.app.setTakeover(on) })
			}
		})
	})
	// sec is a section, brought into view when the board asked for it.
	sec := func(id string, body func()) {
		e := ui.Column(c.Key("sec-" + id))
		if h.goSec == id && e.LayoutBounds().H > 0 {
			h.goSec = ""
			e.ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollStart, Animation: &ui.Smooth})
		} else if h.goSec == id {
			c.Invalidate() // laid out on the next frame: go there then
		}
		e.Children(body)
	}
	scrollShares(ui.Scroll(c.Key("takeover-x")).Grow(1).Padding(14, paneX, 18, paneX), func() {
		// The ways, each with its own switch; 局域网 is the local port's
		// row, so the board's row opens here too.
		sec("ways", func() {
			if h.goSec == "lan" {
				h.goSec = "ways"
			}
			u.takeoverTable(c, p)
		})
		sec("tools", func() { u.toolsSection(c, p) })
		sec("dev", func() {
			kicker(c, p, i18n.T("不走代理的网络", "Kept off the proxy")).Margin(22, 0, 0, 0)
			u.devnetSection(c, p, u.shownSettings())
		})
		sec("sources", func() { u.sourcesSection(c, p) })
	})
}
