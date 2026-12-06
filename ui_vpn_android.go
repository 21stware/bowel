package main

import (
	"slices"
	"strconv"
	"strings"
	"time"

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
	phonePage("/settings/vpn-apps", func(u *UI, c *ui.Context, p *pal, r *ui.Route) {
		r.Title(i18n.T("不走 Bowel 的 App", "Apps that skip Bowel"))
		u.vpnAppsPage(c, p, u.phoneShown(r))
	})
}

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
func (u *UI) androidSettings(c *ui.Context, p *pal, s settings.Settings) {
	k := droidKeep()
	open := func(key, screen string) {
		u.provBtn(c.Key(key), p, i18n.T("去设置", "Open"), false).OnClick(func() {
			if androidOpen != nil {
				androidOpen(screen)
			}
			droidState.keptAt = time.Time{}
		})
	}

	sectionNote(c, p, i18n.T("有的手机会在后台停掉 App，VPN 也就断了。下面几项让 Bowel 留在后台。",
		"Some phones stop apps in the background, and the VPN with them. These keep Bowel running."))
	batt := i18n.T("还在省电限制里：后台可能被停掉", "Battery optimization applies: it may be stopped in the background")
	if k.BatteryExempt {
		batt = i18n.T("已不受省电限制", "Not optimized")
	}
	optRow(c, p, i18n.T("不受省电限制", "Unrestricted battery use"), batt, func() {
		if !k.BatteryExempt {
			open("battery", "battery")
		}
	})
	if k.Autostart {
		optRow(c, p, i18n.T("允许后台启动", "Allow starting in the background"),
			i18n.T("在手机管家里允许 Bowel 自启动和后台运行", "Let Bowel start and run in the background in the phone's manager"), func() { open("autostart", "autostart") })
	}
	always := i18n.T("在系统的 VPN 设置里打开 Bowel 的「始终开启的 VPN」，断了系统会把它拉起", "Turn on Bowel's Always-on VPN in the system's VPN settings: the system brings it back")
	if k.AlwaysOn {
		always = i18n.T("已是始终开启的 VPN", "Bowel is the always-on VPN")
	}
	optRow(c, p, i18n.T("始终开启的 VPN", "Always-on VPN"), always, func() { open("vpn", "vpn") })
	u.optSwitch(c, p, "bootvpn", i18n.T("开机后恢复 VPN", "Restore the VPN after a restart"),
		i18n.T("关机前开着，开机后自动连上", "On before the phone turned off: on again after it starts"), !s.NoBootStart,
		func(s *settings.Settings, on bool) { s.NoBootStart = !on })
	u.optSwitch(c, p, "recents", i18n.T("在最近任务中隐藏", "Hide from recent apps"),
		i18n.T("切换 App 时看不到 Bowel", "Bowel doesn't show when switching apps"), s.HideFromRecents,
		func(s *settings.Settings, on bool) { s.HideFromRecents = on })

	n := len(s.VPNExcluded)
	desc := i18n.T("这些 App 的流量不经过 Bowel 的 VPN，直接上网", "These apps go online directly, outside Bowel's VPN")
	val := i18n.T("没有", "None")
	if n > 0 {
		val = strconv.Itoa(n)
	}
	optRow(c, p, i18n.T("不走 Bowel 的 App", "Apps that skip Bowel"), desc, func() {
		ui.Text(c, val).FontSize(14).TextColor(p.mute)
		u.provBtn(c.Key("vpn-apps"), p, i18n.T("选择", "Choose"), false).OnClick(func() {
			droidState.appsAt = time.Time{}
			if onPhone(c) {
				u.phonePush("/settings/vpn-apps")
			} else {
				droidState.pickOpen = !droidState.pickOpen
			}
		})
	})
	if droidState.pickOpen && !onPhone(c) {
		ui.Column(c).Height(360).Children(func() { u.vpnAppsPage(c, p, true) })
	}
}

// vpnAppsPage is the list of the phone's apps to leave out of the VPN: the
// ones left out first, then by name, with a search over names and packages.
func (u *UI) vpnAppsPage(c *ui.Context, p *pal, shown bool) {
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
	set := func(pkg string, on bool) {
		u.setOpt(func(s *settings.Settings) {
			s.VPNExcluded = slices.DeleteFunc(slices.Clone(s.VPNExcluded), func(p string) bool { return p == pkg })
			if on {
				s.VPNExcluded = append(s.VPNExcluded, pkg)
			}
		})
	}
	ui.Column(c).Fill().Background(p.paper).Children(func() {
		ui.Row(c).Shrink(0).Padding(space1, phoneX).Children(func() {
			ui.SearchField(c.Key("vpn-find"), &droidState.query).Bind(&droidState.findH).Height(phoneTap).FontSize(15).
				Placeholder(i18n.T("搜索 App", "Search apps")).Label(i18n.T("搜索 App", "Search apps")).Grow(1).Basis(0).MinWidth(0)
		})
		ui.Text(c, i18n.T("改动在下次连上 VPN 时生效；开着时会马上重连。", "Changes apply when the VPN connects; while it is on, it reconnects now.")).
			FontSize(13).TextColor(p.mute).Padding(0, phoneX, space2, phoneX)
		ui.Scroll(c.Key("vpn-apps")).Grow(1).Basis(0).MinHeight(0).Children(func() {
			if shown && len(apps) == 0 {
				ui.Text(c, i18n.T("没有读到这台手机上的 App", "No apps could be read on this phone")).FontSize(14).TextColor(p.mute).Padding(space4, phoneX)
			}
			for i, a := range list {
				if i > 0 {
					phoneRule(c, p)
				}
				on := out[a.Package]
				pkg := a.Package
				phoneRow(c.Key("app:"+pkg), p).FillWidth().Role(ui.RoleCheckBox).Checked(on).Label(a.Name).OnClick(func() { set(pkg, !on) }).Children(func() {
					ui.Column(c).Grow(1).Basis(0).MinWidth(0).Children(func() {
						ui.Text(c, a.Name).FontSize(16).TextColor(p.ink).MaxLines(1)
						if a.Name != a.Package {
							ui.Text(c, a.Package).FontSize(12).TextColor(p.mute).MaxLines(1)
						}
					})
					ui.Box(c).Size(22, 22).Shrink(0).Radius(p.r(6)).BorderWidth(1.5).BorderColor(p.hair).Children(func() {
						if on {
							ui.Box(c).Fill().Radius(p.r(6)).Background(p.accent)
						}
					})
				})
			}
		})
	})
}
