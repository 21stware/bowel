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
	t := u.snap.Takeover
	ui.Column().Key("takeover").Children(func() {
		section(p, i18n.T("系统代理", "System proxy"), i18n.T("浏览器和大多数应用", "Browsers and most apps"), func() {
			// The switch says whether it is on, and its address and
			// bypass list are settings; only what needs a look is said.
			status := ""
			switch {
			case u.pending("entry:sys"):
				status = i18n.T("正在应用…", "Applying…")
			case t.System.Status == "hijacked":
				status = i18n.T("被其他程序改掉了 · ", "Changed by another app · ") + t.System.Detail
			case t.System.Status == "error":
				status = i18n.T("接管失败 · ", "Takeover failed · ") + t.System.Detail
			}
			if status != "" {
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				st := ui.Text(status).Style(style.FontSize(12), style.TextColor(p.mute), style.Margin(4, 0, 0, 0))
				if t.System.Status != "" && !u.pending("entry:sys") {
					// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
					st.TextColor(p.signal)
				}
			}
		}, func() {
			on := t.On && t.System.Wanted
			// TODO(mygo 1.0): toggle no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if toggle(p, &on).Disabled(u.pending("entry:sys")).Changed() {
				u.do(func() error { return u.app.setSystemProxy(on) })
			}
		})
		ui.Box().Style(style.Height(14))
		u.tunCard(p)
	})
}

// tunStatus is what TUN's card says of TUN, and whether it is at work.
func (u *UI) tunStatus() (string, bool) {
	t := u.snap.Takeover
	switch {
	case t.Tun.Asking:
		return tunAskWait(), false
	case u.pending("entry:tun") && t.Tun.Status == "install":
		if onAndroid { // nothing is installed: Android asks to allow the VPN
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
	t := u.snap.Takeover
	s := u.shownSettings()
	tunWanted := t.On && t.Tun.Wanted
	// TODO(mygo 1.0): .Radius(p.r(11)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(p.card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("tun-card").Style(style.Padding(12, 14), style.Radius(p.r(11)), style.Background(p.card), style.BorderWidth(1), style.BorderColor(p.hair)).Children(func() {
		ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			u.share(entryMatch{"tun"}, "entry:tun", func() ui.Element {
				// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				return disp(ui.Text("TUN"), p).Style(style.FontSize(16), style.FontWeight(800), style.TextColor(p.ink), style.NoWrap(true))
			}).Style(style.NoShrink(true))
			status, active := u.tunStatus()
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			st := ui.Text(status).Style(style.FontSize(12), style.TextColor(p.mute), style.Grow(1), style.Shrink(1), style.MinWidth(0))
			if active {
				// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
				st.TextColor(p.good)
			} else if t.Tun.Status == "error" && !u.pending("entry:tun") {
				// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
				st.TextColor(p.signal)
			}
			on := tunWanted
			// TODO(mygo 1.0): toggle no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if toggle(p, &on).Label(i18n.T("使用 TUN", "Use TUN")).Disabled(u.pending("entry:tun")).Style(style.NoShrink(true)).Changed() {
				u.do(func() error { return u.app.setTun(on) })
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if tunAsks {
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(tunAskNote()).Style(style.FontSize(11.5), style.TextColor(p.mute), style.Margin(6, 0, 0, 0))
		}
		// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Gap(10), style.Margin(12, 0, 0, 0), style.Padding(12, 0, 0, 0), style.BorderColor(p.hair2), style.BorderWidth(1, 0, 0, 0)).Children(func() {
			u.tunStackOpt(p, s)
			u.tunDNSOpt(p, s)
			u.stunOpt(p, s, tunWanted)
			u.strictRouteOpt(p, s)
		})
	})
}

// tunOpt is a row of TUN's options: a name, then the control and what is
// said under it.
func tunOpt(p *pal, name string, body func()) {
	ui.Row().Style(style.Gap(12), style.Align(style.Start)).Children(func() {
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(name).Style(style.FontSize(12), style.TextColor(p.mute), style.Width(64), style.NoShrink(true), style.Margin(3, 0, 0, 0))
		ui.Column().Style(style.Gap(4), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(body)
	})
}

// tunOptNote is the small text under an option's control.
func tunOptNote(p *pal, s string) ui.Element {
	// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	return ui.Text(s).Style(style.FontSize(11.5), style.TextColor(p.mute))
}

// tunStackLabels are core.TunStacks as the card's segments name them.
var tunStackLabels = map[string]string{"mixed": "mixed", "gvisor": "gVisor", "system": "system", "mips": "mips"}

// tunStackOpt is the stack, one of core.TunStacks.
func (u *UI) tunStackOpt(p *pal, s settings.Settings) {
	tunOpt(p, i18n.T("协议栈", "Stack"), func() {
		labels := make([]string, len(core.TunStacks))
		for i, v := range core.TunStacks {
			labels[i] = tunStackLabels[v]
		}
		sel := max(0, slices.Index(core.TunStacks, s.TunStack))
		// Four segments run past a phone's card: there it is a choice in a
		// sheet, as in 设置 → TUN.
		var changed bool
		if onPhone() {
			changed = optSeg(p, "tun-stack", i18n.T("协议栈", "Stack"), &sel, labels)
		} else {
			// TODO(mygo 1.0): actSeg no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			changed = actSeg(p, &sel, labels).Style(style.AlignSelf(style.Start)).Changed()
		}
		if changed && core.TunStacks[sel] != s.TunStack {
			v := core.TunStacks[sel]
			u.setOpt(func(s *settings.Settings) { s.TunStack = v })
		}
	})
}

// tunDNSModes are the DNS modes the card offers, as core.DNSModes:
// fake-ip, and redir-host, which answers with the real IP.
var tunDNSModes = []string{"fake-ip", "redir-host"}

// tunDNSOpt is the DNS mode. Gateway mode answers with fake-ip whatever
// the setting says (core.Build), so while it holds the choice shows
// fake-ip and can't be changed.
func (u *UI) tunDNSOpt(p *pal, s settings.Settings) {
	tunOpt(p, "DNS", func() {
		mode := s.DNSMode
		if s.Gateway {
			mode = "fake-ip"
		}
		sel := max(0, slices.Index(tunDNSModes, mode))
		// TODO(mygo 1.0): actSeg no longer takes a context: give the key to the element it makes with .Key
		seg := actSeg(p, &sel, []string{"fake-ip", i18n.T("真实 IP", "Real IP")}).Style(style.AlignSelf(style.Start)).Disabled(s.Gateway)
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if seg.Changed() && !s.Gateway && tunDNSModes[sel] != s.DNSMode {
			v := tunDNSModes[sel]
			u.setOpt(func(s *settings.Settings) { s.DNSMode = v })
		}
		if s.Gateway {
			tunOptNote(p, i18n.T("当网关时总是 fake-ip", "Always fake-ip while a gateway"))
		}
	})
}

// stunOpt is the switch that blocks STUN (core.Options.BlockSTUN). It is
// TUN that brings the browsers' UDP to the core's rules, so without it
// the switch can do nothing and is greyed out. It holds in rule mode
// alone (core.blocksSTUN).
func (u *UI) stunOpt(p *pal, s settings.Settings, tun bool) {
	tunOpt(p, i18n.T("禁用 STUN", "Block STUN"), func() {
		ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			on := s.BlockSTUN
			// TODO(mygo 1.0): toggle no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if toggle(p, &on).Disabled(!tun).Label(i18n.T("禁用 STUN", "Block STUN")).Style(style.NoShrink(true)).Changed() {
				u.setOpt(func(s *settings.Settings) { s.BlockSTUN = on })
			}
			status := i18n.T("未使用", "Not in use")
			switch {
			case !tun:
				status = i18n.T("需要 TUN", "Needs TUN")
			case s.BlockSTUN:
				status = i18n.T("生效中（仅规则模式）", "Active (rule mode only)")
			}
			// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(status).
				Style(style.FontSize(12), style.TextColor(p.ink2), style.Grow(1), style.Shrink(1), style.MinWidth(0))
		})
	})
}

// strictRouteForced says whether TUN's core takes strict-route whatever
// the setting says: where taking over the system's DNS fences the other
// servers with the firewall (dnsFenced).
func strictRouteForced(s settings.Settings) bool {
	return osDNS.firewall && !s.TunKeepDNS && len(s.DNSHijack) > 0
}

// strictRouteOpt is strict route (core.Options.StrictRoute), the switch
// the settings window's TUN page has too.
func (u *UI) strictRouteOpt(p *pal, s settings.Settings) {
	tunOpt(p, i18n.T("严格路由", "Strict route"), func() {
		forced := strictRouteForced(s)
		ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			on := s.StrictRoute || forced
			// TODO(mygo 1.0): toggle no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if toggle(p, &on).Disabled(forced).Label(i18n.T("严格路由", "Strict route")).Style(style.NoShrink(true)).Changed() && !forced {
				u.setOpt(func(s *settings.Settings) { s.StrictRoute = on })
			}
			// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("可能影响访问局域网", "May affect reaching the LAN")).
				Style(style.FontSize(12), style.TextColor(p.ink2), style.Grow(1), style.Shrink(1), style.MinWidth(0))
		})
		if forced {
			tunOptNote(p, i18n.T("接管系统 DNS 开着，总是开启", "Always on while Bowel takes over the system's DNS"))
		}
	})
}
