package main

// 接管范围 in the expanded hero: the system proxy's row, and TUN's card
// with its options, as prototype/home-v11.html draws them (.tunc).

import (
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
)

// takeoverSections are the ways of taking over, in the expanded hero:
// the system proxy, and TUN's card with what blocks STUN under it.
func (u *UI) takeoverSections(p *pal) {
	sys := func() Entry { return u.snap.Get().Takeover.System }
	ui.Column().Key("takeover").Children(func() {
		section(p, i18n.T("系统代理", "System proxy"), i18n.T("浏览器和大多数应用", "Browsers and most apps"), func() {
			// The switch says whether it is on, and its address and
			// bypass list are settings; only what needs a look is said.
			status := func() string {
				switch e := sys(); {
				case u.pending("entry:sys"):
					return i18n.T("正在应用…", "Applying…")
				case e.Status == "hijacked":
					return i18n.T("被其他程序改掉了 · ", "Changed by another app · ") + e.Detail
				case e.Status == "error":
					return i18n.T("接管失败 · ", "Takeover failed · ") + e.Detail
				}
				return ""
			}
			ui.Show(func() bool { return status() != "" }, func() {
				ui.Text(status).Style(style.FontSize(textMeta), style.Margin(4, 0, 0, 0), style.TextColor(func() style.Color {
					if sys().Status != "" && !u.pending("entry:sys") {
						return p.signal
					}
					return p.mute
				}))
			})
		}, func() {
			appSwitch(p, func() bool { t := u.snap.Get().Takeover; return t.On && t.System.Wanted }, func(on bool) {
				u.do(func() error { return u.app.setSystemProxy(on) })
			}).Disabled(func() bool { return u.pending("entry:sys") })
		})
		ui.Box().Style(style.Height(14))
		u.tunCard(p)
	})
}

// tunStatus is what TUN's card says of TUN, and whether it is at work.
func (u *UI) tunStatus() (string, bool) {
	t := u.snap.Get().Takeover
	switch {
	case t.Tun.Asking:
		return tunAskWait(), false
	case u.pending("entry:tun") && t.Tun.Status == "install":
		if onMobile { // nothing is installed: the system asks to allow the VPN
			return i18n.T("正在建立 VPN，请在系统弹窗中允许…", "Setting up the VPN; allow it in the system dialog…"), false
		}
		return i18n.T("正在安装，请在系统弹窗中确认…", "Installing; confirm in the system dialog…"), false
	case u.pending("entry:tun"):
		return i18n.T("正在应用…", "Applying…"), false
	case t.Tun.Status == "on":
		s := i18n.T("生效中", "Active")
		if t.Tun.Detail != "" {
			s += " · " + t.Tun.Detail
		}
		return s, true
	case t.Tun.Status == "install":
		if t.Tun.Detail != "" { // the last attempt stopped half way
			return t.Tun.Detail, false
		}
		return tunInstallHint(), false
	case t.Tun.Status == "error":
		return t.Tun.Detail, false
	}
	return i18n.T("未使用", "Not in use"), false
}

// tunCard is TUN: its switch and status; while it is off, what goes
// round Bowel without it; then its options, which can be set before it
// is on. They write the settings the settings window's TUN and DNS pages
// do, through the same setOpt.
func (u *UI) tunCard(p *pal) {
	tun := func() Entry { return u.snap.Get().Takeover.Tun }
	tunWanted := func() bool { t := u.snap.Get().Takeover; return t.On && t.Tun.Wanted }
	cardFrame(ui.Column().Key("tun-card"), p).Style(style.Padding(12, 14)).Children(func() {
		ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			u.share(entryMatch{"tun"}, "entry:tun", func() ui.Element {
				return disp(ui.Text("TUN"), p).Style(style.FontSize(textSection), style.FontWeight(600), style.TextColor(p.ink), style.NoWrap(true))
			}).Style(style.NoShrink(true))
			ui.Text(func() string { s, _ := u.tunStatus(); return s }).Style(style.FontSize(textMeta), style.Grow(1), style.Shrink(1), style.MinWidth(0), style.TextColor(func() style.Color {
				if _, active := u.tunStatus(); active {
					return p.good
				}
				if tun().Held {
					return p.warn
				}
				if tun().Status == "error" && !u.pending("entry:tun") {
					return p.signal
				}
				return p.mute
			}))
			ui.Show(func() bool { return tun().Held && !u.pending("entry:tun") }, func() {
				label := i18n.T("授权", "Authorize")
				ui.ButtonBase().Key("authorize").Label(label).Style(style.NoShrink(true), style.Padding(5, 6), style.Margin(-5, -6)).OnClick(func() { u.issueAction(authorizeTun) }).Children(func() {
					ui.Text(label).Style(style.FontSize(textMeta), style.FontWeight(600), style.Underline(true), style.TextColor(p.ink), style.NoWrap(true))
				})
			})
			if onMobile {
				return // TUN is the VPN there, which 接管's switch turns (takeoverTable)
			}
			appSwitch(p, tunWanted, func(on bool) {
				u.do(func() error { return u.app.setTun(on) })
			}).Label(i18n.T("使用 TUN", "Use TUN")).Disabled(func() bool { return u.pending("entry:tun") }).Style(style.NoShrink(true))
		})
		if tunAsks {
			ui.Text(tunAskNote()).Style(style.FontSize(textMeta), style.TextColor(p.mute), style.Margin(6, 0, 0, 0))
		}
		ui.Column().Style(style.Gap(10), style.Margin(12, 0, 0, 0), style.Padding(12, 0, 0, 0), style.BorderColor(p.hair2), style.BorderWidth(1, 0, 0, 0)).Children(func() {
			u.tunStackOpt(p)
			u.tunDNSOpt(p)
			u.stunOpt(p, tunWanted)
			u.strictRouteOpt(p)
		})
	})
}

// tunOpt is a row of TUN's options: a name, then the control and what is
// said under it.
func tunOpt(p *pal, name string, body func()) {
	ui.Row().Style(style.Gap(12), style.Align(style.Start)).Children(func() {
		ui.Text(name).Style(style.FontSize(textMeta), style.TextColor(p.mute), style.Width(64), style.NoShrink(true), style.Margin(3, 0, 0, 0))
		ui.Column().Style(style.Gap(4), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(body)
	})
}

// tunOptNote is the small text under an option's control.
func tunOptNote(p *pal, s string) ui.Element {
	return ui.Text(s).Style(style.FontSize(textMeta), style.TextColor(p.mute))
}

// tunStackLabels are core.TunStacks as the card's segments name them.
var tunStackLabels = map[string]string{"mixed": "mixed", "gvisor": "gVisor", "system": "system", "mips": "mips"}

// tunStackOpt is the stack, one of core.TunStacks. The control is made
// again when the setting changes, so that it shows the one in use.
func (u *UI) tunStackOpt(p *pal) {
	tunOpt(p, i18n.T("协议栈", "Stack"), func() {
		labels := make([]string, len(core.TunStacks))
		for i, v := range core.TunStacks {
			labels[i] = tunStackLabels[v]
		}
		ui.DynamicOn(func() string { return u.shownSettings().TunStack }, func(now string) {
			at := max(0, slices.Index(core.TunStacks, now))
			pick := func(i int) {
				if v := core.TunStacks[i]; v != now {
					u.setOpt(func(s *settings.Settings) { s.TunStack = v })
				}
			}
			// Four segments run past a phone's card: there it is a choice
			// in a sheet, as in 设置 → TUN.
			if ui.Untrack(onPhone) {
				optSeg(p, "tun-stack", i18n.T("协议栈", "Stack"), func() int { return at }, labels, pick)
				return
			}
			sel := ui.NewSignal(labels[at])
			ui.Watch(sel.Get, func(l, _ string) { pick(max(0, slices.Index(labels, l))) })
			selectMenu(p, sel, labels, nil).Label(i18n.T("协议栈", "Stack")).Style(style.AlignSelf(style.Start), style.MinWidth(140))
		})
	})
}

// tunDNSModes are the DNS modes the card offers, as core.DNSModes:
// fake-ip, and redir-host, which answers with the real IP.
var tunDNSModes = []string{"fake-ip", "redir-host"}

// tunDNSOpt is the DNS mode. Gateway mode answers with fake-ip whatever
// the setting says (core.Build), so while it holds the choice shows
// fake-ip and can't be changed.
func (u *UI) tunDNSOpt(p *pal) {
	type dns struct {
		mode    string
		gateway bool
	}
	tunOpt(p, "DNS", func() {
		ui.DynamicOn(func() dns { s := u.shownSettings(); return dns{s.DNSMode, s.Gateway} }, func(d dns) {
			mode := d.mode
			if d.gateway {
				mode = "fake-ip"
			}
			sel := ui.NewSignal(max(0, slices.Index(tunDNSModes, mode)))
			ui.Watch(sel.Get, func(i, _ int) {
				if v := tunDNSModes[i]; !d.gateway && v != d.mode {
					u.setOpt(func(s *settings.Settings) { s.DNSMode = v })
				}
			})
			actSeg(p, sel, []string{"fake-ip", i18n.T("真实 IP", "Real IP")}).Style(style.AlignSelf(style.Start)).Disabled(d.gateway)
			if d.gateway {
				tunOptNote(p, i18n.T("当网关时总是 fake-ip", "Always fake-ip while a gateway"))
			}
		})
	})
}

// stunOpt is the switch that blocks STUN (core.Options.BlockSTUN). It is
// TUN that brings the browsers' UDP to the core's rules, so without it
// the switch can do nothing and is greyed out. It holds in rule mode
// alone (core.blocksSTUN).
func (u *UI) stunOpt(p *pal, tun func() bool) {
	tunOpt(p, i18n.T("禁用 STUN", "Block STUN"), func() {
		ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			blocked := func() bool { return u.shownSettings().BlockSTUN }
			appSwitch(p, blocked, func(on bool) {
				u.setOpt(func(s *settings.Settings) { s.BlockSTUN = on })
			}).Disabled(func() bool { return !tun() }).Label(i18n.T("禁用 STUN", "Block STUN")).Style(style.NoShrink(true))
			ui.Text(func() string { return stunWord(tun(), blocked()) }).
				Style(style.FontSize(textMeta), style.TextColor(p.ink2), style.Grow(1), style.Shrink(1), style.MinWidth(0))
		})
	})
}

// stunWord is where blocking STUN stands.
func stunWord(tun, blocked bool) string {
	switch {
	case !tun:
		return i18n.T("需要 TUN", "Needs TUN")
	case blocked:
		return i18n.T("生效中（仅规则模式）", "Active (rule mode only)")
	}
	return i18n.T("未使用", "Not in use")
}

// strictRouteForced says whether TUN's core takes strict-route whatever
// the setting says: where taking over the system's DNS fences the other
// servers with the firewall (dnsFenced).
func strictRouteForced(s settings.Settings) bool {
	return osDNS.firewall && !s.TunKeepDNS && len(s.DNSHijack) > 0
}

// strictRouteOpt is strict route (core.Options.StrictRoute), the switch
// the settings window's TUN page has too.
func (u *UI) strictRouteOpt(p *pal) {
	tunOpt(p, i18n.T("严格路由", "Strict route"), func() {
		forced := func() bool { return strictRouteForced(u.shownSettings()) }
		ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			appSwitch(p, func() bool { return u.shownSettings().StrictRoute || forced() }, func(on bool) {
				if !ui.Untrack(forced) {
					u.setOpt(func(s *settings.Settings) { s.StrictRoute = on })
				}
			}).Disabled(forced).Label(i18n.T("严格路由", "Strict route")).Style(style.NoShrink(true))
			ui.Text(i18n.T("可能影响访问局域网", "May affect reaching the LAN")).
				Style(style.FontSize(textMeta), style.TextColor(p.ink2), style.Grow(1), style.Shrink(1), style.MinWidth(0))
		})
		ui.Show(forced, func() {
			tunOptNote(p, i18n.T("接管系统 DNS 开着，总是开启", "Always on while Bowel takes over the system's DNS"))
		})
	})
}
