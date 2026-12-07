package main

// The ways of taking over, and the modes' marks. 接管 is the one switch
// that turns it on and off; under it the system proxy or TUN is picked,
// one or the other. Both at once is the settings window's (TUN's page).

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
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
func (u *UI) modeIcon(m string, size float32, col style.Color) ui.Element {
	return u.share(modeIconMatch{m}, "modeicon:"+m, func() ui.Element {
		return ui.Icon(modeIcons[m]).Size(size, size).Style(style.TextColor(col), style.NoShrink(true)).AccessHidden(true)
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
func (u *UI) wayStatus(p *pal, id string) (style.Color, string, style.Color) {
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
func (u *UI) wayLine(p *pal) {
	t := u.snap.Takeover
	ui.Row().Key("ways").Style(style.Gap(12), style.Padding(6, 0), style.Align(style.Center)).Children(func() {
		ui.Row().Style(style.Gap(18), style.Align(style.Center), style.NoShrink(true)).Children(func() {
			for _, id := range []string{"sys", "tun"} {
				chosen := u.wayPicked(id)
				busy := u.pending("entry:" + id)
				b := ui.ButtonBase().Key(id).Style(style.Direction(style.Vertical), style.Align(style.Start)).Label(wayWord(id)).OnClick(func() { u.pickWay(id) })
				if p.brackets() {
					// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
					picked(b.Padding(3, 8).Margin(-3, -8), p, chosen)
				}
				b.Children(func() {
					col := p.faint
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					switch {
					case chosen && t.On:
						col = p.ink
					case chosen:
						col = p.ink2
					case b.Hovered():
						col = p.mute
					}
					// The word flies to its card's title when the cell opens.
					u.share(entryMatch{id}, "entry:"+id, func() ui.Element {
						// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						return shimmer(dispIn(ui.Text(wayWord(id)), p, col).Style(style.FontSize(20), style.FontWeight(600), style.TextColor(col), style.NoWrap(true)), busy, p)
					})
					line := ui.Box().Style(style.Height(2), style.Margin(3, 0, 0, 0), style.AlignSelf(style.Stretch))
					if chosen {
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						line.Background(col)
					}
				})
			}
		})
		ui.Spacer().Style(style.MinWidth(0))
		id := "sys"
		if t.Tun.Wanted {
			id = "tun"
		}
		dot, text, tcol := u.wayStatus(p, id)
		if u.bothWays() && t.On {
			text = i18n.T("两个都开着 · 在设置里改", "Both are on · Change it in Settings")
		}
		ui.Row().Style(style.Gap(6), style.Shrink(1), style.MinWidth(0), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .Radius(p.r(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(dot) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Size(6, 6).Style(style.Radius(p.r(3)), style.Background(dot), style.NoShrink(true))
			// TODO(mygo 1.0): .TextColor(tcol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			shimmer(ui.Text(text).Style(style.FontSize(11.5), style.TextColor(tcol), style.Shrink(1), style.MinWidth(0), style.MaxLines(1), style.Ellipsis("…")).Tooltip(text), u.pending("entry:"+id), p)
		})
	})
}

// ---- The 接管 cell ----

func takeoverWord() string { return i18n.T("开发者配置", "Developer setup") }

// takeoverNormal is the board's: the ways, 局域网 and 网关, the
// developer tools and where they download from, then what it leaves
// alone, the developer networks. A press on a row opens the cell at its
// section.
func (u *UI) takeoverNormal(p *pal) {
	dashed := func() {
		// TODO(mygo 1.0): .BorderColor(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Height(1), style.Margin(3, 0), style.BorderStyle(style.Dashed), style.BorderColor(p.hair), style.BorderWidth(1, 0, 0, 0))
	}
	openAt := func(key, sec string, body func()) {
		ui.ButtonBase().Key(key).Style(style.Direction(style.Vertical), style.Align(style.Stretch), style.Justify(style.Start), style.Cursor(style.CursorPointer)).OnClick(func() {
			u.home.x, u.home.sub, u.home.goSec = "takeover", "", sec
			switch sec { // the list a row speaks of comes open
			case "tools":
				u.home.toolsList = true
			case "sources":
				u.home.srcList = true
			}
		}).Children(body)
	}
	pad(14).Children(func() {
		cellKicker(p, "takeover", takeoverWord())
		ui.Column().Style(style.Margin(6, 0, 0, 0)).Children(func() {
			if onAndroid {
				// No system proxy on Android: taking over is the VPN, and
				// TUN how it carries the traffic, as the phone's own 主控.
				u.vpnTunRows(p)
			} else {
				u.wayLine(p)
			}
			dashed()
			openAt("lan-rows", "lan", func() { u.lanSwitches(p) })
			dashed()
			openAt("tools-row", "tools", func() { u.toolsRow(p) })
			if len(u.snap.Sources) > 0 {
				openAt("sources-row", "sources", func() { u.sourcesRow(p) })
			}
			dashed()
			openAt("dev-row", "dev", func() { u.devnetRow(p) })
		})
	})
}

// vpnTunRows is the way on an Android board: TUN, the VPN, which is what
// 接管's switch turns on there (setTakeover), so with no switch of its own.
func (u *UI) vpnTunRows(p *pal) {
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
	u.sideSwitch(p, "tun", "TUN", t.On, busy, dot, status, func() {})
}

// toolsRow is the developer tools on the board: how many aren't brought
// onto the proxy, or that all are.
func (u *UI) toolsRow(p *pal) {
	all := u.snap.Tools
	n := len(toolsMissing(all))
	dot, text := p.good, fmt.Sprintf(i18n.T("%d 个都已接入", "All %d on the proxy"), len(all))
	switch {
	case len(all) == 0:
		dot, text = p.faint, i18n.T("没找到开发工具", "No developer tools found")
	case n > 0:
		dot, text = p.warn, fmt.Sprintf(i18n.T("%d 个未接入流量", "%d not on the proxy"), n)
	}
	u.sideSwitch(p, "tools", i18n.T("开发工具", "Dev tools"), n < len(all), false, dot, text, func() { rowChevron(p) })
}

// rowChevron is the mark of a row that opens rather than switches: as
// wide as a switch, so that the rows' states end in one line, and on the
// line of the state it follows.
func rowChevron(p *pal) {
	ui.Row().Size(36, 20).Style(style.Margin(10, 0, 0, 0), style.Justify(style.End), style.Align(style.Center)).Children(func() { chevronRight(p.ink2) })
}

// sourcesRow is where the tools download from, on the board: how many
// can't be reached, or that all can.
func (u *UI) sourcesRow(p *pal) {
	down := sourcesDown(u.snap.Sources)
	dot, text := p.good, fmt.Sprintf(i18n.T("%d 个都能连上", "All %d reachable"), len(u.snap.Sources))
	if len(down) > 0 {
		dot, text = p.warn, sourcesLine(down)
	}
	u.sideSwitch(p, "sources", i18n.T("下载源", "Sources"), true, false, dot, text, func() { rowChevron(p) })
}

// devnetRow is the developer networks on the board, as 局域网's row: kept
// direct or not, how Tailscale is, and the switch.
func (u *UI) devnetRow(p *pal) {
	on := !u.shownSettings().DevOff
	dot, text := p.faint, u.devnetState()
	if on {
		dot = p.good
		f := u.devnetFacts()[0]
		text += " · " + f[0] + " " + f[1]
	}
	u.sideSwitch(p, "devnet", devnetWord(), on, false, dot, text, func() { u.devnetSwitch(p) })
}

func (u *UI) takeoverCompact(p *pal, v string) {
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
	u.compact(p, v, "takeover", takeoverWord(), func(size float32) {
		// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		disp(ui.Text(word), p).Style(style.FontSize(size), style.FontWeight(600), style.TextColor(p.ink), style.NoWrap(true))
	}, sub, nil)
}

// takeoverExpanded is the cell open, one page: the ways as cards with
// TUN's options, sharing with the LAN, the developer tools brought onto
// the proxy, the networks kept off it, and where the tools download from.
func (u *UI) takeoverExpanded(p *pal) {
	c := ui.Current()
	h := &u.home
	u.detailHead(p, "takeover", takeoverWord(), func() {
		detailTitle(p, i18n.T("接管、共享与开发工具", "Takeover, sharing and dev tools"))
	}, func() {
		on := u.snap.Takeover.On
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("接管", "Takeover")).Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(p.ink))
			// TODO(mygo 1.0): toggle no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if toggle(p, &on).Label(i18n.T("接管", "Take over")).Disabled(u.pending("takeover")).Changed() {
				u.do(func() error { return u.app.setTakeover(on) })
			}
		})
	})
	// sec is a section, brought into view when the board asked for it.
	sec := func(id string, body func()) {
		e := ui.Column().Key("sec-" + id)
		if h.goSec == id && e.LayoutBounds().H > 0 {
			h.goSec = ""
			e.ScrollIntoView(ui.ScrollIntoViewOptions{Align: style.Start, Animation: &ui.Smooth})
		} else if h.goSec == id {
			// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
			c.Invalidate() // laid out on the next frame: go there then
		}
		e.Children(body)
	}
	scrollShares(ui.ScrollView().Key("takeover-x").Style(style.Grow(1), style.Padding(14, paneX, 18, paneX)), func() {
		// The ways, each with its own switch; 局域网 is the local port's
		// row, so the board's row opens here too.
		sec("ways", func() {
			if h.goSec == "lan" {
				h.goSec = "ways"
			}
			u.takeoverTable(p)
		})
		sec("tools", func() { u.toolsSection(p) })
		sec("dev", func() {
			kicker(p, i18n.T("不走代理的网络", "Kept off the proxy")).Style(style.Margin(22, 0, 0, 0))
			u.devnetSection(p, u.shownSettings())
		})
		sec("sources", func() { u.sourcesSection(p) })
	})
}
