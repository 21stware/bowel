package main

// 设置 › Tailscale, on Android: the core's own node of a tailnet
// (app_tailnet.go), as the Flutter app's Tailscale page had it — the
// switch, the node's name, control server, MagicDNS domain and auth key,
// logging in through the browser, logging out, logging in by itself with
// the VPN, and what the core said of the node.
//
// The file's name sorts after ui_settings.go and ui_phone_settings.go on
// purpose: its init adds to settingsSections, which ui_settings.go's init
// assigns, and edits settingsGroups after ui_phone_settings.go's.

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
)

func init() {
	phonePage("/settings/tailnet", func(u *UI, p *pal, r *ui.Route) {
		u.phoneSettingsPage(p, r, "tailnet")
	})
	if canTailnet {
		tailnetRegister()
		return
	}
	// settingsGroups lists the page for Android: elsewhere there is none.
	for i := range settingsGroups {
		settingsGroups[i].ids = slices.DeleteFunc(slices.Clone(settingsGroups[i].ids), func(id string) bool { return id == "tailnet" })
	}
}

// tailnetRegister adds the page to the settings, after 开发者网络.
func tailnetRegister() {
	if slices.ContainsFunc(settingsSections, func(s settingsSection) bool { return s.id == "tailnet" }) {
		return
	}
	sec := settingsSection{"tailnet", "Tailscale", "Tailscale", tailnetIcon, (*UI).tailnetSection}
	at := len(settingsSections)
	if i := slices.IndexFunc(settingsSections, func(s settingsSection) bool { return s.id == "devnet" }); i >= 0 {
		at = i + 1
	}
	settingsSections = slices.Insert(settingsSections, at, sec)
}

var tailnetIcon = icon(`<circle cx="5" cy="5" r="1.6"/><circle cx="12" cy="5" r="1.6"/><circle cx="19" cy="5" r="1.6"/><circle cx="5" cy="12" r="1.6"/><circle cx="12" cy="12" r="1.6"/><circle cx="19" cy="12" r="1.6"/><circle cx="12" cy="19" r="1.6"/>`)

// tnUI is the page's own state; the main thread's alone.
var tnUI struct {
	busy    bool   // a login under way
	copy    string // a link to copy, the browser not having opened it
	confirm bool   // 退出登录's sheet
	logOpen bool   // the log shown
}

// tailnetNow is the node as the page shows it: under the settings shown,
// with the core as the snapshot has it.
func (u *UI) tailnetNow(t settings.Tailnet) tailnetStatus {
	return tailnetStatusOf(t, u.snap.Core.State == "running", tnet.status())
}

// tailnetStateWord says st in a few words.
func tailnetStateWord(st tailnetStatus, coreUp bool) string {
	switch st.State {
	case "off":
		return i18n.T("未开启", "Off")
	case "idle":
		if coreUp {
			return i18n.T("访问 tailnet 时启动", "Starts when the tailnet is used")
		}
		return i18n.T("VPN 开启后可用", "Available once VPN is on")
	case "starting":
		return i18n.T("连接中", "Connecting")
	case "login":
		return i18n.T("需要登录", "Needs login")
	case "on":
		return i18n.T("已登录", "Logged in")
	case "error":
		return i18n.T("出错了", "Failed")
	}
	return ""
}

func (u *UI) tailnetSection(p *pal, s settings.Settings) {
	c := ui.Current()
	if tnUI.copy != "" {
		c.WriteClipboard(tnUI.copy)
		tnUI.copy = ""
		c.Toast(i18n.T("没有可用的浏览器，链接已复制", "No browser to open it: the link is copied"))
	}
	t := s.Tailnet
	coreUp := u.snap.Core.State == "running"
	st := u.tailnetNow(t)
	sectionNote(p, i18n.T("不装官方 App 也能访问 tailnet：100.x 地址和 *.ts.net 名字在所有模式下都走 Bowel 内置的 Tailscale 节点，其余流量照旧。Android 同时只能有一个 VPN，开启前请关掉官方 Tailscale App。",
		"Reach your tailnet without the Tailscale app: 100.x addresses and *.ts.net names go by Bowel's built-in Tailscale node in every mode, and the rest as before. Android allows one VPN at a time, so turn the Tailscale app off first."))
	u.optSwitch(p, "tn-on", i18n.T("内置 Tailscale", "Built-in Tailscale"), tailnetStateWord(st, coreUp), t.On, func(s *settings.Settings, on bool) { s.Tailnet.On = on })
	if !t.On {
		return
	}
	optRow(p, i18n.T("设备名", "Device name"), i18n.T("留空用 bowel-android。已登录时改名会同步到 tailnet。", "Empty is bowel-android. Renaming while logged in renames it on the tailnet."), func() {
		u.optText(p, "tn-host", i18n.T("设备名", "Device name"), t.Hostname, 170, func(v string) {
			v = strings.TrimSpace(v)
			u.setOpt(func(s *settings.Settings) { s.Tailnet.Hostname = v })
		}).Placeholder(tailnetHostname)
	})
	optWide(p, i18n.T("控制服务器", "Control server"), i18n.T("留空用 Tailscale 官方的服务器。改了会退出登录，之后要在新的服务器上重新登录。", "Empty is Tailscale's own server. Changing it logs out: you then log in anew on the new server."), func() {
		u.optText(p, "tn-control", i18n.T("控制服务器", "Control server"), t.ControlURL, 0, u.tailnetSetControl).Placeholder("https://headscale.example.com")
	})
	if t.ControlURL != "" {
		optWide(p, i18n.T("MagicDNS 域名", "MagicDNS domain"), i18n.T("Headscale 配置里的 base_domain。这个域名下的名字在所有模式下都走内置节点；不填的话只能用 100.x 地址访问。", "Headscale's base_domain. Names under it go by the built-in node in every mode; without it, only 100.x addresses reach the tailnet."), func() {
			u.optText(p, "tn-domain", i18n.T("MagicDNS 域名", "MagicDNS domain"), t.Domain, 0, func(v string) {
				v = strings.TrimSpace(v)
				u.setOpt(func(s *settings.Settings) { s.Tailnet.Domain = v })
			}).Placeholder("tail.example.com")
		})
	}
	keyHint := "tskey-auth-…"
	if t.ControlURL != "" {
		keyHint = "hskey-auth-…"
	}
	optWide(p, "Auth key", i18n.T("可选：不用浏览器登录。只在第一次登录时用；之后登录状态保存在 Bowel 里。建议用一次性的 key。", "Optional: log in without a browser. Used only for the first login; after that Bowel keeps the login. A one-off key is best."), func() {
		u.optText(p, "tn-key", "Auth key", t.AuthKey, 0, func(v string) {
			v = strings.TrimSpace(v)
			u.setOpt(func(s *settings.Settings) { s.Tailnet.AuthKey = v })
		}).Password(true).Placeholder(keyHint)
	})
	if !searching() {
		u.tailnetLoginBlock(p, t, st)
	}
	u.optSwitch(p, "tn-auto", i18n.T("自动登录", "Log in automatically"), i18n.T("开 VPN 时自动连上 tailnet，不用每次点登录", "Brings the tailnet up with the VPN, so Log in is not needed each time"), t.AutoLogins(), func(s *settings.Settings, on bool) {
		s.Tailnet.AutoLogin = &on
	})
	if !searching() {
		u.tailnetLogBlock(p)
	}
}

// tailnetHead is a heading inside the page.
func tailnetHead(p *pal, s string) {
	// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	p.word(s).Style(style.FontSize(13), style.FontWeight(500), style.TextColor(p.mute), style.Padding(20, 0, 6, 0))
}

// tailnetLoginBlock is 登录: the link to open when the node waits for one,
// what went wrong, and the buttons.
func (u *UI) tailnetLoginBlock(p *pal, t settings.Tailnet, st tailnetStatus) {
	c := ui.Current()
	tailnetHead(p, i18n.T("登录", "Login"))
	// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("tn-login").Style(style.Gap(8), style.Padding(0, 0, 10, 0), style.BorderColor(p.hair2), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(tailnetStateWord(st, u.snap.Core.State == "running")).Style(style.FontSize(15), style.FontWeight(600), style.TextColor(p.ink))
		link := st.State == "login" && st.LoginURL != ""
		if link {
			note := i18n.T("在浏览器里打开下面的链接，批准这台设备加入 tailnet。", "Open this link in a browser and approve this device on the tailnet.")
			if t.ControlURL != "" {
				note = i18n.T("在浏览器里打开下面的链接，按页面上说的在控制服务器上注册这台设备。", "Open this link in a browser and register this device on the control server as the page says.")
			}
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(note).Style(style.FontSize(13), style.TextColor(p.mute))
			// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(st.LoginURL).Style(style.FontSize(13), style.TextColor(p.ink2), style.Font("SF Mono, Menlo"), style.MaxLines(3), style.Ellipsis("…"))
		}
		if st.State == "error" && st.Error != "" {
			// TODO(mygo 1.0): .TextColor(p.signal) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(st.Error).Style(style.FontSize(13), style.TextColor(p.signal), style.MaxLines(4), style.Ellipsis("…"))
		}
		ui.Row().Style(style.Wrap(true), style.Gap(8)).Children(func() {
			switch {
			case link:
				// TODO(mygo 1.0): phoneBtn no longer takes a context: give the key to the element it makes with .Key
				phoneBtn(p, i18n.T("打开登录链接", "Open the login link"), true).OnClick(func() { u.tailnetOpen(st.LoginURL) })
				// TODO(mygo 1.0): phoneBtn no longer takes a context: give the key to the element it makes with .Key
				phoneBtn(p, i18n.T("复制链接", "Copy the link"), false).OnClick(func() {
					c.WriteClipboard(st.LoginURL)
					c.Toast(i18n.T("已复制", "Copied"))
				})
			case st.State != "on":
				label := i18n.T("登录", "Log in")
				if tnUI.busy {
					label = i18n.T("正在登录…", "Logging in…")
				}
				// TODO(mygo 1.0): phoneBtn no longer takes a context: give the key to the element it makes with .Key
				b := phoneBtn(p, label, true)
				if tnUI.busy {
					b.Disabled(true)
				} else {
					b.OnClick(u.tailnetLogin)
				}
			}
			// TODO(mygo 1.0): phoneBtn no longer takes a context: give the key to the element it makes with .Key
			phoneBtn(p, i18n.T("退出登录", "Log out"), false).OnClick(func() { tnUI.confirm = true })
		})
	})
	body := i18n.T("这台设备会忘掉登录状态，下次要重新登录。在 Tailscale 后台还能看到它，需要的话在那里删除。", "This device forgets its login and will log in anew. It stays in the Tailscale admin console: remove it there if you want.")
	if t.ControlURL != "" {
		body = i18n.T("这台设备会忘掉登录状态，下次要重新登录。控制服务器上还留着它，需要的话在那里删除。", "This device forgets its login and will log in anew. It stays on the control server: remove it there if you want.")
	}
	phoneActions(p, &tnUI.confirm, i18n.T("退出 Tailscale 登录", "Log out of Tailscale"), body, []phoneAction{{
		label: i18n.T("退出", "Log out"), danger: true, run: u.tailnetLogout,
	}})
}

// tailnetLogBlock is what the core said of the node, newest last.
func (u *UI) tailnetLogBlock(p *pal) {
	c := ui.Current()
	lines := tnet.Lines()
	tailnetHead(p, i18n.T("日志", "Log"))
	if len(lines) == 0 {
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(i18n.T("内核还没有说起 Tailscale 节点", "The core has said nothing of the node yet")).Style(style.FontSize(13), style.TextColor(p.mute))
		return
	}
	shown := lines
	if !tnUI.logOpen && len(shown) > 8 {
		shown = shown[len(shown)-8:]
	}
	// TODO(mygo 1.0): .Radius(p.r(10)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(p.card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("tn-log").Style(style.Gap(4), style.Padding(10, 12), style.Radius(p.r(10)), style.Background(p.card), style.BorderWidth(1), style.BorderColor(p.hair)).Children(func() {
		for i, l := range shown {
			// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(tailnetLogText(l)).Key(i).Style(style.FontSize(11.5), style.TextColor(p.ink2), style.Font("SF Mono, Menlo"), style.MaxLines(4), style.Ellipsis("…"))
		}
	})
	ui.Row().Style(style.Wrap(true), style.Gap(8), style.Padding(8, 0, 0, 0)).Children(func() {
		if len(lines) > 8 {
			label := i18n.T("显示全部", "Show all")
			if tnUI.logOpen {
				label = i18n.T("只看最近", "Latest only")
			}
			// TODO(mygo 1.0): phoneBtn no longer takes a context: give the key to the element it makes with .Key
			phoneBtn(p, label, false).OnClick(func() { tnUI.logOpen = !tnUI.logOpen })
		}
		// TODO(mygo 1.0): phoneBtn no longer takes a context: give the key to the element it makes with .Key
		phoneBtn(p, i18n.T("复制日志", "Copy the log"), false).OnClick(func() {
			c.WriteClipboard(strings.Join(lines, "\n"))
			c.Toast(i18n.T("已复制", "Copied"))
		})
	})
}

// tailnetLogText is a line of the core's as the page shows it: its level
// and what it says of the node.
func tailnetLogText(line string) string {
	level := ""
	if _, rest, ok := strings.Cut(line, "level="); ok {
		level, _, _ = strings.Cut(rest, " ")
	}
	_, msg, ok := strings.Cut(line, "[Tailscale](")
	if !ok {
		return line
	}
	if _, rest, ok := strings.Cut(msg, ") "); ok {
		msg = rest
	}
	msg = strings.TrimSuffix(msg, `"`)
	if level != "" && level != "info" {
		return level + " · " + msg
	}
	return msg
}

// tailnetSetControl changes the control server: another one logs out
// (tailnetMoved), the old node's state then removed.
func (u *UI) tailnetSetControl(v string) {
	v = strings.TrimSpace(v)
	id := newTailnetStateID()
	moved := false
	u.setOptThen(func(s *settings.Settings) {
		was := s.Tailnet
		s.Tailnet.ControlURL = v
		moved = tailnetMoved(was, &s.Tailnet, id)
	}, func() {
		if moved && u.app != nil {
			u.app.tailnetForget(id)
		}
	})
}

// tailnetLogin starts the node and opens the login link it gives.
func (u *UI) tailnetLogin() {
	if u.app == nil {
		return
	}
	if u.snap.Core.State != "running" {
		u.settingsToast(i18n.T("先开启 VPN", "Turn the VPN on first"))
		return
	}
	tnUI.busy = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		d, err := u.app.tailnetLogin(ctx)
		u.settingsUpdate(func() { tnUI.busy = false })
		switch {
		case err != nil:
			u.settingsToast(err.Error())
		case d.LoginURL != "":
			u.tailnetOpen(d.LoginURL)
		case d.State == "on":
			u.settingsToast(i18n.T("已登录", "Logged in"))
		}
	}()
}

// tailnetOpen opens the login link in the browser, or copies it when
// there is none. The login page of a self-hosted server may be http.
func (u *UI) tailnetOpen(link string) {
	go func() {
		if err := openURL(link); err != nil {
			u.settingsUpdate(func() { tnUI.copy = link })
		}
	}()
}

// tailnetLogout forgets the node, as App.tailnetLogout does, through the
// page's own way of changing settings, so that the page shows it at once.
func (u *UI) tailnetLogout() {
	id := newTailnetStateID()
	u.setOptThen(func(s *settings.Settings) { s.Tailnet.AuthKey, s.Tailnet.StateID = "", id }, func() {
		u.app.tailnetForget(id)
		u.settingsToast(i18n.T("已退出登录", "Logged out"))
	})
}
