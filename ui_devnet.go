package main

// 设置 > 开发者网络: what stays off the proxy, and what was found of this
// machine's networks.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/devnet"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
)

func (u *UI) devnetSection(p *pal, s settings.Settings) {
	sectionNote(p, i18n.T("让本地开发、局域网、容器、Tailscale 和公司 VPN 不受代理影响", "Keeps local development, the LAN, containers, Tailscale and company VPNs clear of the proxy"))
	u.optSwitch(p, "devnet", i18n.T("自动放行开发者网络", "Keep developer networks direct"), i18n.T("全局模式下也生效；你自己写的规则优先", "Works in global mode too; your own rules come first"), !s.DevOff,
		func(s *settings.Settings, on bool) { s.DevOff = !on })

	d := u.snap.Dev
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, w := range d.Warnings {
		// TODO(mygo 1.0): .TextColor(p.accentLine) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(w).Style(style.FontSize(12), style.TextColor(p.accentLine), style.Padding(9, 0, 0, 0))
	}

	optHeading(p, phoneSays(i18n.T("这台 Mac 上的网络", "Networks on this Mac")))
	devFact(p, "Tailscale", i18n.T("每 20 秒看一次，变了自动更新", "Checked every 20 seconds and updated as it changes"), tailscaleWord(d.Env.Tailscale))
	if len(d.Env.VPNs) > 0 {
		var names []string
		for _, t := range d.Env.VPNs {
			names = append(names, fmt.Sprintf(i18n.T("%s（%d 个网段）", "%s (%d networks)"), t.Iface, len(t.Prefixes)))
		}
		devFact(p, i18n.T("其他 VPN", "Other VPNs"), i18n.T("这些网段从 VPN 自己的网卡出去", "These networks leave by the VPN's own interface"), strings.Join(names, ", "))
	}
	if len(d.Env.Resolvers) > 0 {
		var names []string
		for _, r := range d.Env.Resolvers {
			names = append(names, r.Domain)
		}
		devFact(p, i18n.T("分流 DNS", "Split DNS"), i18n.T("这些域名继续问系统指定的 DNS", "These domains keep asking the DNS the system names for them"), strings.Join(names, ", "))
	}

	optHeading(p, i18n.T("场景", "Scenarios"))
	for _, sc := range devnet.Scenarios() {
		id := sc.ID
		u.optSwitch(p, "dev-"+id, sc.Name(), sc.Desc(), !slices.Contains(s.DevOffScenarios, id), func(s *settings.Settings, on bool) {
			s.DevOffScenarios = slices.DeleteFunc(s.DevOffScenarios, func(x string) bool { return x == id })
			if !on {
				s.DevOffScenarios = append(s.DevOffScenarios, id)
			}
		}, s.DevOff)
	}

	optHeading(p, i18n.T("更多", "More"))
	optWide(p, i18n.T("我的内网", "My internal networks"), i18n.T("公司的域名后缀或网段，如 corp.example、10.8.0.0/16，同时用于系统代理、DNS、规则和 TUN", "Your company's domain suffixes or networks, as corp.example or 10.8.0.0/16; used by the system proxy, DNS, rules and TUN alike"), func() {
		u.optList(p, "devextra", i18n.T("我的内网", "My internal networks"), s.DevExtra, func(v []string) {
			u.setOpt(func(s *settings.Settings) { s.DevExtra = v })
		})
	})
	if d.Exports != "" {
		on, off := i18n.T("命令行工具不看系统代理。贴到终端里，内网地址会自动跳过代理", "Command-line tools ignore the system proxy. Paste this into a terminal; internal addresses skip the proxy"),
			i18n.T("贴到同一个终端窗口里，恢复不走代理；关掉窗口也一样", "Paste it into the same terminal window to stop using the proxy. Closing the window does the same")
		if onAndroid { // a phone's terminal is an app such as Termux
			on = i18n.T("在 Termux 等终端 App 里用：贴进去，命令行工具就走代理，内网地址自动跳过", "For a terminal app such as Termux: paste this in and command-line tools use the proxy; internal addresses skip it")
			off = i18n.T("贴到同一个终端 App 里，恢复不走代理；退出那个会话也一样", "Paste it into the same terminal app to stop using the proxy. Ending that session does the same")
		}
		u.cmdSnippet(p, "devexports", i18n.T("终端代理", "Terminal proxy"), on, d.Exports)
		u.cmdSnippet(p, "devunsets", i18n.T("关闭终端代理", "Turn off the terminal proxy"), off, d.Unsets)
	}
}

// devFact is a line of what was found, its value on the right.
func devFact(p *pal, title, desc, value string) {
	optRow(p, title, desc, func() {
		// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(value).Style(style.FontSize(12), style.TextColor(p.ink2), style.MaxWidth(320), style.Ellipsis("…"), style.NoWrap(true)).Tooltip(value)
	})
}

func tailscaleWord(ts devnet.Tailscale) string {
	switch {
	case !ts.Installed:
		return i18n.T("未发现", "Not found")
	case ts.Iface != "":
		parts := []string{i18n.T("已连接", "Connected"), ts.Iface}
		if ts.Suffix != "" {
			parts = append(parts, ts.Suffix)
		}
		if n := len(ts.Peers); n > 0 {
			parts = append(parts, fmt.Sprintf(i18n.T("%d 台设备", "%d devices"), n))
		}
		return strings.Join(parts, " · ")
	case ts.State == "NeedsLogin":
		return i18n.T("需要登录", "Needs login")
	}
	return i18n.T("未连接", "Not connected")
}

// meshWord is what 直连 says of Tailscale: whether its machines are kept
// direct, and how many there are.
func meshWord(s settings.Settings, ts devnet.Tailscale) string {
	switch {
	case s.DevOff || slices.Contains(s.DevOffScenarios, devnet.Mesh):
		return i18n.T("没有自动直连", "Not kept direct")
	case ts.Iface == "":
		return tailscaleWord(ts)
	}
	if n := len(ts.Peers); n > 0 {
		return fmt.Sprintf(i18n.T("已连接 · %d 台设备", "Connected · %d devices"), n)
	}
	return i18n.T("已连接", "Connected")
}

// openDevnet shows 设置 > 开发者网络.
func (u *UI) openDevnet() {
	u.set.section, u.set.query, u.set.lit = "devnet", "", nil
	u.openSettings()
	if onAndroid && !u.setup.on { // the settings tab, and its page pushed
		u.phonePush("/settings/sec/devnet")
	}
}

// ---- In the 接管 cell ----
//
// The developer networks are what 接管 leaves alone: a row of the cell on
// the board, its switch 设置's 自动放行开发者网络, and a section of the
// cell open, which is that page.

func devnetWord() string { return i18n.T("开发者网络", "Developer networks") }

// devnetState says whether they are kept direct.
func (u *UI) devnetState() string {
	if u.shownSettings().DevOff {
		return i18n.T("没有自动放行", "Not kept direct")
	}
	return i18n.T("自动直连", "Kept direct")
}

// devnetFacts are what was found, a line each: Tailscale, the other VPNs
// and the domains the system's own DNS answers.
func (u *UI) devnetFacts() [][2]string {
	d := u.snap.Dev
	facts := [][2]string{{"Tailscale", meshWord(u.shownSettings(), d.Env.Tailscale)}}
	if !d.Env.Tailscale.Installed {
		facts[0][1] = tailscaleWord(d.Env.Tailscale)
	}
	vpn := i18n.T("没有", "None")
	if n := len(d.Env.VPNs); n > 0 {
		var names []string
		for _, t := range d.Env.VPNs {
			names = append(names, t.Iface)
		}
		vpn = strings.Join(names, " · ")
	}
	facts = append(facts, [2]string{i18n.T("其他 VPN", "Other VPNs"), vpn})
	if len(d.Env.Resolvers) > 0 {
		var names []string
		for _, r := range d.Env.Resolvers {
			names = append(names, r.Domain)
		}
		facts = append(facts, [2]string{i18n.T("分流 DNS", "Split DNS"), strings.Join(names, " · ")})
	}
	return facts
}

// devnetSwitch is 自动放行开发者网络.
func (u *UI) devnetSwitch(p *pal) {
	on := !u.shownSettings().DevOff
	// TODO(mygo 1.0): toggle no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
	if toggle(p, &on).Label(i18n.T("自动放行开发者网络", "Keep developer networks direct")).Style(style.NoShrink(true)).Changed() {
		u.setOpt(func(s *settings.Settings) { s.DevOff = !on })
	}
}
