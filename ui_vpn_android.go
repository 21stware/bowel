package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oboo/moho/internal/droidvpn"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
)

// 设置 › 后台与 VPN, on Android: what the Flutter app's settings had for the
// phone itself (后台保活, 不走 Bowel 的 App, 开机后恢复 VPN, 在最近任务中
// 隐藏). The file's name sorts after ui_settings.go and ui_phone_settings.go,
// whose inits make the lists this one adds to.

// The phone's side, set on Android (app_android_system.go); nil elsewhere.
var (
	androidKeepAlive func() droidvpn.KeepAlive
	androidApps      func() []droidvpn.App
	androidOpen      func(screen string) bool
)

const androidSection = "android"

func init() {
	if !onAndroid {
		return
	}
	settingsSections = append(settingsSections, settingsSection{androidSection, "后台与 VPN", "Background & VPN",
		icon(`<rect x="7" y="2" width="10" height="20" rx="2"/><path d="M11 18h2"/><path d="M10 7.5 12 6l2 1.5v2.2c0 1.4-.9 2.6-2 3-1.1-.4-2-1.6-2-3z"/>`), (*UI).androidSettings})
	for i := range settingsGroups {
		if settingsGroups[i].zh == "常用" {
			settingsGroups[i].ids = append(slices.Clone(settingsGroups[i].ids), androidSection)
		}
	}
	phonePage("/settings/vpn-apps", func(u *UI, p *pal, r *ui.Route) {
		r.Title(i18n.T("不走 Bowel 的 App", "Apps that skip Bowel"))
		u.vpnAppsPage(p, u.phoneShown(r))
	})
}

// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// droidState is what the section reads from the phone, read again now and
// then: the system's answers change while the app is away in its screens.
var droidState struct {
	keep     droidvpn.KeepAlive
	keptAt   time.Time
	apps     []droidvpn.App
	appsAt   time.Time
	query    string
	findH    ui.Handle
	pickOpen bool
	// pasted is the packages the last import read, while it asks add or
	// replace.
	pasted []string
}

func droidKeep() droidvpn.KeepAlive {
	if androidKeepAlive != nil && time.Since(droidState.keptAt) > 2*time.Second {
		droidState.keep, droidState.keptAt = androidKeepAlive(), time.Now()
	}
	return droidState.keep
}

func droidAppList() []droidvpn.App {
	if androidApps != nil && time.Since(droidState.appsAt) > 30*time.Second {
		droidState.apps, droidState.appsAt = androidApps(), time.Now()
	}
	return droidState.apps
}

// androidSettings is the section's body.
func (u *UI) androidSettings(p *pal, s settings.Settings) {
	k := droidKeep()
	open := func(key, screen string) {
		// TODO(mygo 1.0): provBtn no longer takes a context: give the key to the element it makes with .Key
		u.provBtn(p, i18n.T("去设置", "Open"), false).OnClick(func() {
			if androidOpen != nil {
				androidOpen(screen)
			}
			droidState.keptAt = time.Time{}
		})
	}

	sectionNote(p, i18n.T("有的手机会在后台停掉 App，VPN 也就断了。下面几项让 Bowel 留在后台。",
		"Some phones stop apps in the background, and the VPN with them. These keep Bowel running."))
	batt := i18n.T("还在省电限制里：后台可能被停掉", "Battery optimization applies: it may be stopped in the background")
	if k.BatteryExempt {
		batt = i18n.T("已不受省电限制", "Not optimized")
	}
	optRow(p, i18n.T("不受省电限制", "Unrestricted battery use"), batt, func() {
		if !k.BatteryExempt {
			open("battery", "battery")
		}
	})
	if k.Autostart {
		optRow(p, i18n.T("允许后台启动", "Allow starting in the background"),
			i18n.T("在手机管家里允许 Bowel 自启动和后台运行", "Let Bowel start and run in the background in the phone's manager"), func() { open("autostart", "autostart") })
	}
	always := i18n.T("在系统的 VPN 设置里打开 Bowel 的「始终开启的 VPN」，断了系统会把它拉起", "Turn on Bowel's Always-on VPN in the system's VPN settings: the system brings it back")
	if k.AlwaysOn {
		always = i18n.T("已是始终开启的 VPN", "Bowel is the always-on VPN")
	}
	optRow(p, i18n.T("始终开启的 VPN", "Always-on VPN"), always, func() { open("vpn", "vpn") })
	u.optSwitch(p, "bootvpn", i18n.T("开机后恢复 VPN", "Restore the VPN after a restart"),
		i18n.T("关机前开着，开机后自动连上", "On before the phone turned off: on again after it starts"), !s.NoBootStart,
		func(s *settings.Settings, on bool) { s.NoBootStart = !on })
	u.optSwitch(p, "recents", i18n.T("在最近任务中隐藏", "Hide from recent apps"),
		i18n.T("切换 App 时看不到 Bowel", "Bowel doesn't show when switching apps"), s.HideFromRecents,
		func(s *settings.Settings, on bool) { s.HideFromRecents = on })

	n := len(s.VPNExcluded)
	desc := i18n.T("这些 App 的流量不经过 Bowel 的 VPN，直接上网", "These apps go online directly, outside Bowel's VPN")
	val := i18n.T("没有", "None")
	if n > 0 {
		val = strconv.Itoa(n)
	}
	optRow(p, i18n.T("不走 Bowel 的 App", "Apps that skip Bowel"), desc, func() {
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(val).Style(style.FontSize(14), style.TextColor(p.mute))
		// TODO(mygo 1.0): provBtn no longer takes a context: give the key to the element it makes with .Key
		u.provBtn(p, i18n.T("选择", "Choose"), false).OnClick(func() {
			droidState.appsAt = time.Time{}
			if onPhone() {
				u.phonePush("/settings/vpn-apps")
			} else {
				droidState.pickOpen = !droidState.pickOpen
			}
		})
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if droidState.pickOpen && !onPhone() {
		ui.Column().Style(style.Height(360)).Children(func() { u.vpnAppsPage(p, true) })
	}
}

// vpnAppsPage is the list of the phone's apps to leave out of the VPN: the
// ones left out first, then by name, with a search over names and packages.
func (u *UI) vpnAppsPage(p *pal, shown bool) {
	s := u.shownSettings()
	var apps []droidvpn.App
	if shown {
		apps = droidAppList()
	}
	out := map[string]bool{}
	for _, pkg := range s.VPNExcluded {
		out[pkg] = true
	}
	words := strings.Fields(strings.ToLower(droidState.query))
	var list []droidvpn.App
	for _, a := range apps {
		hay := strings.ToLower(a.Name + " " + a.Package)
		if !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(hay, w) }) {
			list = append(list, a)
		}
	}
	// Left out but not on the launcher (or not visible): still listed, to
	// be put back.
	for _, pkg := range s.VPNExcluded {
		if !slices.ContainsFunc(apps, func(a droidvpn.App) bool { return a.Package == pkg }) && len(words) == 0 {
			list = append(list, droidvpn.App{Package: pkg, Name: pkg})
		}
	}
	slices.SortStableFunc(list, func(a, b droidvpn.App) int {
		if out[a.Package] != out[b.Package] {
			if out[a.Package] {
				return -1
			}
			return 1
		}
		return 0
	})
	set := func(a droidvpn.App, on bool) {
		pkg := a.Package
		u.setOpt(func(s *settings.Settings) {
			s.VPNExcluded = slices.DeleteFunc(slices.Clone(s.VPNExcluded), func(p string) bool { return p == pkg })
			if on {
				s.VPNExcluded = append(s.VPNExcluded, pkg)
			}
		})
		// Its rule sees none of its traffic once it skips Bowel (vpn_rules.go).
		if route, ok := appRuleRoute(s.Rules, pkg); ok && on {
			u.toast(fmt.Sprintf(i18n.T("%s 有一条走「%s」的规则。重新连接 VPN 后它不经过 Bowel，这条规则不再生效。", "%s has a rule to %s. Once the VPN reconnects it skips Bowel and that rule stops matching."), a.Name, u.routeName(route)))
		}
	}
	// TODO(mygo 1.0): .Background(p.paper) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(p.paper)).Children(func() {
		ui.Row().Style(style.NoShrink(true), style.Padding(space1, phoneX)).Children(func() {
			// TODO(mygo 1.0): ui.SearchField takes a signal in 1.0, not a pointer: keep droidState.query in a *ui.Signal and pass it
			// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
			ui.SearchField(&droidState.query).
				Placeholder(i18n.T("搜索 App", "Search apps")).Key("vpn-find").Bind(&droidState.findH).Style(style.Height(phoneTap), style.FontSize(15), style.Grow(1), style.Basis(0), style.MinWidth(0)).Label(i18n.T("搜索 App", "Search apps"))
		})
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(i18n.T("改动在下次连上 VPN 时生效；开着时会马上重连。", "Changes apply when the VPN connects; while it is on, it reconnects now.")).
			Style(style.FontSize(13), style.TextColor(p.mute), style.Padding(0, phoneX, space2, phoneX))
		u.vpnAppsCopyPaste(p, s.VPNExcluded, apps)
		ui.ScrollView().Key("vpn-apps").Style(style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() {
			if shown && len(apps) == 0 {
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(i18n.T("没有读到这台手机上的 App", "No apps could be read on this phone")).Style(style.FontSize(14), style.TextColor(p.mute), style.Padding(space4, phoneX))
			}
			for i, a := range list {
				if i > 0 {
					phoneRule(p)
				}
				on := out[a.Package]
				pkg := a.Package
				// TODO(mygo 1.0): phoneRow no longer takes a context: give the key to the element it makes with .Key
				phoneRow(p).Style(style.Width(style.Fill)).Role(ui.RoleCheckBox).Checked(on).Label(a.Name).OnClick(func() { set(a, !on) }).Children(func() {
					ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
						// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(a.Name).Style(style.FontSize(16), style.TextColor(p.ink), style.MaxLines(1))
						if a.Name != a.Package {
							// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(a.Package).Style(style.FontSize(12), style.TextColor(p.mute), style.MaxLines(1))
						}
					})
					phoneFilterMark(p, on, false, p.ink) // the box the activity filter's rows have
				})
			}
		})
	})
}

// vpnAppsCopyPaste is the list as text, as the Flutter app had it: copied
// to the clipboard, and pasted to add to the apps left out or to take their
// place (vpn_packages.go has the text's form).
func (u *UI) vpnAppsCopyPaste(p *pal, had []string, apps []droidvpn.App) {
	c := ui.Current()
	ask := phoneSheetOpen("vpn-import")
	set := func(next []string) {
		u.setOpt(func(s *settings.Settings) { s.VPNExcluded = next })
	}
	installed := make([]string, len(apps))
	for i, a := range apps {
		installed[i] = a.Package
	}
	// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(i18n.T("导入导出的是不走 Bowel 的包名，每行一个；别的客户端\"只代理选中 App\"的列表，在这里意思正好相反。",
		"Import and export carry the package names that skip Bowel, one per line; another client's list of apps to proxy means the opposite here.")).
		Style(style.FontSize(13), style.TextColor(p.mute), style.Padding(0, phoneX, space2, phoneX))
	ui.Row().Style(style.NoShrink(true), style.Gap(space2), style.Padding(0, phoneX, space2, phoneX)).Children(func() {
		// TODO(mygo 1.0): provBtn no longer takes a context: give the key to the element it makes with .Key
		u.provBtn(p, i18n.T("从剪贴板导入", "Import"), false).OnClick(func() {
			// Read on the tap only: Android tells the person each time an
			// app reads the clipboard.
			// TODO(mygo 1.0): c.ReadClipboard is gone: c.Clipboard().Text() (Data for other formats)
			text := c.ReadClipboard()
			got := parsePackages(text)
			droidState.pasted = got
			switch {
			case len(got) == 0 && strings.TrimSpace(text) == "":
				u.toast(i18n.T("剪贴板是空的", "The clipboard is empty"))
			case len(got) == 0:
				u.toast(i18n.T("剪贴板里没有包名", "No package names on the clipboard"))
			case importAsks(had, got):
				*ask = true
			default:
				set(importExcluded(had, got, false))
				u.toast(importedText(got, installed))
			}
		})
		// TODO(mygo 1.0): provBtn no longer takes a context: give the key to the element it makes with .Key
		u.provBtn(p, i18n.T("导出到剪贴板", "Export"), false).OnClick(func() {
			if len(had) == 0 {
				u.toast(i18n.T("还没有不走 Bowel 的 App", "No apps skip Bowel yet"))
				return
			}
			c.WriteClipboard(packagesText(had))
			u.toast(fmt.Sprintf(i18n.T("已复制 %d 个包名", "Copied %d package names"), len(had)))
		})
	})
	got := droidState.pasted
	take := func(replace bool) {
		set(importExcluded(had, got, replace))
		u.toast(importedText(got, installed))
	}
	phoneActions(p, ask, fmt.Sprintf(i18n.T("导入 %d 个不走 Bowel 的 App", "Import %d apps that skip Bowel"), len(got)), "", []phoneAction{
		{label: i18n.T("加到现有的里", "Add to the current ones"), sub: fmt.Sprintf(i18n.T("现在有 %d 个", "%d now"), len(had)), run: func() { take(false) }},
		{label: i18n.T("替换现有的", "Replace the current ones"), sub: fmt.Sprintf(i18n.T("现有的 %d 个会恢复走 Bowel", "The %d now will go through Bowel again"), len(had)), run: func() { take(true) }},
	})
}
