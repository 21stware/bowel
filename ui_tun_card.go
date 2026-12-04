package main

// 接管范围 in the expanded hero: the system proxy's row, and TUN's card
// with its options, as prototype/home-v11.html draws them (.tunc).

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
)

// takeoverSections are the ways of taking over, in the expanded hero:
// the system proxy, and TUN's card with what blocks STUN under it.
func (u *UI) takeoverSections(c *ui.Context, p *pal) {
	t := u.snap.Takeover
	ui.Column(c.Key("takeover")).Children(func() {
		section(c, p, i18n.T("系统代理", "System proxy"), i18n.T("浏览器和大多数应用", "Browsers and most apps"), func() {
			status := i18n.T("未使用", "Not in use")
			switch {
			case u.pending("entry:sys"):
				status = i18n.T("正在应用…", "Applying…")
			case t.System.Status == "on":
				status = i18n.T("生效中", "Active")
				if t.System.Detail != "" {
					status += " · " + t.System.Detail
				}
			case t.System.Status == "hijacked":
				status = i18n.T("被其他程序改掉了 · ", "Changed by another app · ") + t.System.Detail
			case t.System.Status == "error":
				status = i18n.T("接管失败 · ", "Takeover failed · ") + t.System.Detail
			}
			kv(c, p, [][2]string{{i18n.T("状态", "Status"), status}, {i18n.T("地址", "Address"), fmt.Sprintf("HTTP / HTTPS / SOCKS → 127.0.0.1:%d", t.Port)},
				{i18n.T("自检", "Self-check"), i18n.T("每 2 秒确认系统代理仍指向 Bowel", "Checks every 2 seconds that the system proxy still points at Bowel")}, {i18n.T("不走代理", "Bypass"), strings.Join(t.Bypass, ", ")}})
		}, func() {
			on := t.On && t.System.Wanted
			if toggle(c.Key("sys"), p, &on).Disabled(u.pending("entry:sys")).Changed() {
				u.do(func() error { return u.app.setSystemProxy(on) })
			}
		})
		ui.Box(c).Height(14)
		u.tunCard(c, p)
	})
}

// tunStatus is what TUN's card says of TUN, and whether it is at work.
func (u *UI) tunStatus() (string, bool) {
	t := u.snap.Takeover
	switch {
	case t.Tun.Asking:
		return tunAskWait(), false
	case u.pending("entry:tun") && t.Tun.Status == "install":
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
func (u *UI) tunCard(c *ui.Context, p *pal) {
	t := u.snap.Takeover
	s := u.shownSettings()
	tunWanted := t.On && t.Tun.Wanted
	ui.Column(c.Key("tun-card")).Padding(12, 14).Radius(p.r(11)).Background(p.card).Border(1, p.hair).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			disp(ui.Text(c, "TUN"), p).FontSize(16).FontWeight(800).TextColor(p.ink).Shrink(0)
			status, active := u.tunStatus()
			st := ui.Text(c, status).FontSize(12).TextColor(p.mute).Grow(1).Shrink(1).MinWidth(0)
			if active {
				st.TextColor(p.good)
			} else if t.Tun.Status == "error" && !u.pending("entry:tun") {
				st.TextColor(p.signal)
			}
			on := tunWanted
			if toggle(c.Key("tun"), p, &on).Label(i18n.T("使用 TUN", "Use TUN")).Disabled(u.pending("entry:tun")).Shrink(0).Changed() {
				u.do(func() error { return u.app.setTun(on) })
			}
		})
		caps := []string{i18n.T("所有应用，包括不认系统代理的，比如 EA App", "All apps, including those that ignore the system proxy, such as EA App")}
		if t.Tun.Status != "on" {
			caps = append(caps, i18n.T("命令行、Docker 和游戏不认系统代理，打开 TUN 才经过 Bowel；下面的设置可以先改好。",
				"The command line, Docker and games ignore the system proxy: only with TUN on do they go through Bowel. The settings below can be set before."))
		}
		if tunAsks {
			caps = append(caps, tunAskNote())
		}
		for _, line := range caps {
			ui.Text(c, line).FontSize(11.5).TextColor(p.mute).Margin(6, 0, 0, 0)
		}
		ui.Column(c).Gap(10).Margin(12, 0, 0, 0).Padding(12, 0, 0, 0).BorderWidth(1, 0, 0, 0).BorderColor(p.hair2).Children(func() {
			u.tunStackOpt(c, p, s)
			u.tunDNSOpt(c, p, s)
			u.stunOpt(c, p, s, tunWanted)
			u.strictRouteOpt(c, p, s)
		})
	})
}

// tunOpt is a row of TUN's options: a name, then the control and what is
// said under it.
func tunOpt(c *ui.Context, p *pal, name string, body func()) {
	ui.Row(c).Gap(12).AlignItems(ui.Start).Children(func() {
		ui.Text(c, name).FontSize(12).TextColor(p.mute).Width(64).Shrink(0).Margin(3, 0, 0, 0)
		ui.Column(c).Gap(4).Grow(1).Shrink(1).MinWidth(0).Children(body)
	})
}

// tunOptNote is the small text under an option's control.
func tunOptNote(c *ui.Context, p *pal, s string) ui.Element {
	return ui.Text(c, s).FontSize(11.5).TextColor(p.mute)
}

// tunStackLabels are core.TunStacks as the card's segments name them.
var tunStackLabels = map[string]string{"mixed": "mixed", "gvisor": "gVisor", "system": "system", "mips": "mips"}

// tunStackOpt is the stack, one of core.TunStacks.
func (u *UI) tunStackOpt(c *ui.Context, p *pal, s settings.Settings) {
	tunOpt(c, p, i18n.T("协议栈", "Stack"), func() {
		labels := make([]string, len(core.TunStacks))
		for i, v := range core.TunStacks {
			labels[i] = tunStackLabels[v]
		}
		sel := max(0, slices.Index(core.TunStacks, s.TunStack))
		if actSeg(c.Key("tun-stack"), p, &sel, labels).AlignSelf(ui.Start).Changed() && core.TunStacks[sel] != s.TunStack {
			v := core.TunStacks[sel]
			u.setOpt(func(s *settings.Settings) { s.TunStack = v })
		}
		tunOptNote(c, p, tunStackText(s.TunStack))
	})
}

// tunDNSModes are the DNS modes the card offers, as core.DNSModes:
// fake-ip, and redir-host, which answers with the real IP.
var tunDNSModes = []string{"fake-ip", "redir-host"}

// tunDNSOpt is the DNS mode. Gateway mode answers with fake-ip whatever
// the setting says (core.Build), so while it holds the choice shows
// fake-ip and can't be changed.
func (u *UI) tunDNSOpt(c *ui.Context, p *pal, s settings.Settings) {
	tunOpt(c, p, "DNS", func() {
		mode := s.DNSMode
		if s.Gateway {
			mode = "fake-ip"
		}
		sel := max(0, slices.Index(tunDNSModes, mode))
		seg := actSeg(c.Key("tun-dns"), p, &sel, []string{"fake-ip", i18n.T("真实 IP", "Real IP")}).AlignSelf(ui.Start).Disabled(s.Gateway)
		if seg.Changed() && !s.Gateway && tunDNSModes[sel] != s.DNSMode {
			v := tunDNSModes[sel]
			u.setOpt(func(s *settings.Settings) { s.DNSMode = v })
		}
		tunOptNote(c, p, tunDNSText(s))
		if s.Gateway {
			tunOptNote(c, p, i18n.T("当网关时总是 fake-ip", "Always fake-ip while a gateway"))
		}
	})
}

// stunOpt is the switch that blocks STUN (core.Options.BlockSTUN). It is
// TUN that brings the browsers' UDP to the core's rules, so without it
// the switch can do nothing and is greyed out. It holds in rule mode
// alone (core.blocksSTUN).
func (u *UI) stunOpt(c *ui.Context, p *pal, s settings.Settings, tun bool) {
	tunOpt(c, p, i18n.T("禁用 STUN", "Block STUN"), func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			on := s.BlockSTUN
			if toggle(c.Key("stun"), p, &on).Disabled(!tun).Label(i18n.T("禁用 STUN", "Block STUN")).Shrink(0).Changed() {
				u.setOpt(func(s *settings.Settings) { s.BlockSTUN = on })
			}
			status := i18n.T("未使用", "Not in use")
			switch {
			case !tun:
				status = i18n.T("需要 TUN", "Needs TUN")
			case s.BlockSTUN:
				status = i18n.T("生效中（仅规则模式）", "Active (rule mode only)")
			}
			ui.Text(c, i18n.T("拦下网页用来探测出口地址的 STUN 请求", "Blocks the STUN requests pages use to probe your exit address")+" · "+status).
				FontSize(12).TextColor(p.ink2).Grow(1).Shrink(1).MinWidth(0)
		})
		tunOptNote(c, p, i18n.T("拦常见的 STUN 域名和 UDP 端口，局域网、tailnet 除外；443 端口的 STUN 和 TCP 的 TURN 拦不到，当网关时只拦本机",
			"Blocks the common STUN names and UDP ports, except on the LAN and tailnet. STUN on 443 and TURN over TCP get through; as a gateway, only this machine"))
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
func (u *UI) strictRouteOpt(c *ui.Context, p *pal, s settings.Settings) {
	tunOpt(c, p, i18n.T("严格路由", "Strict route"), func() {
		forced := strictRouteForced(s)
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			on := s.StrictRoute || forced
			if toggle(c.Key("strict"), p, &on).Disabled(forced).Label(i18n.T("严格路由", "Strict route")).Shrink(0).Changed() && !forced {
				u.setOpt(func(s *settings.Settings) { s.StrictRoute = on })
			}
			ui.Text(c, i18n.T("不让流量绕过 TUN 走物理网卡；可能影响访问局域网", "Keeps traffic from going around TUN by the physical interface; may affect reaching the LAN")).
				FontSize(12).TextColor(p.ink2).Grow(1).Shrink(1).MinWidth(0)
		})
		if forced {
			tunOptNote(c, p, i18n.T("接管系统 DNS 开着，总是开启", "Always on while Bowel takes over the system's DNS"))
		}
	})
}

// tunStackText is the TUN stack in use (core.TunStacks), with what it is.
func tunStackText(stack string) string {
	switch stack {
	case "mixed":
		return i18n.T("mixed（TCP 用 system，UDP 用 gVisor）", "mixed (system for TCP, gVisor for UDP)")
	case "system":
		return i18n.T("system（系统协议栈）", "system (the system's own stack)")
	case "gvisor":
		return i18n.T("gVisor（用户态协议栈）", "gVisor (userspace stack)")
	case "mips":
		return i18n.T("mips（内核自己的协议栈）", "mips (the core's own stack)")
	}
	return stack
}

// tunDNSText is what TUN does with DNS: which queries it takes, and how
// the core answers them. Gateway mode answers with fake-ip whatever
// the setting says, as core.Build does.
func tunDNSText(s settings.Settings) string {
	mode := s.DNSMode
	if s.Gateway {
		mode = "fake-ip"
	}
	hijack := i18n.T("劫持 ", "Hijacks ") + strings.Join(s.DNSHijack, ", ")
	switch {
	case len(s.DNSHijack) == 0:
		hijack = i18n.T("不劫持", "No hijack")
	case !slices.ContainsFunc(s.DNSHijack, func(h string) bool {
		h = strings.TrimPrefix(strings.TrimPrefix(h, "tcp://"), "udp://")
		return h != "any:53" && h != "0.0.0.0:53"
	}):
		hijack = i18n.T("劫持 53 端口", "Hijacks port 53")
	}
	return hijack + " · " + mode
}
