package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/settings"
)

// asIOS has what follows run as on an iPhone or an iPad: a phone's system,
// and iOS's. What is seeded from the system once (the system proxy, the
// focus a field takes unasked, the settings' rows) is set as there.
func asIOS(t *testing.T) {
	t.Helper()
	mobile, ios, proxy, focus, rows := onMobile, onIOS, noSystemProxy, unaskedFocus, mobileRows
	onMobile, onIOS, noSystemProxy, unaskedFocus, mobileRows = true, true, true, false, true
	t.Cleanup(func() { onMobile, onIOS, noSystemProxy, unaskedFocus, mobileRows = mobile, ios, proxy, focus, rows })
}

// A phone's system is Android or iOS, and no computer's.
func TestMobileOS(t *testing.T) {
	for goos, want := range map[string]bool{"android": true, "ios": true, "darwin": false, "linux": false, "windows": false} {
		if got := mobileOS(goos); got != want {
			t.Errorf("mobileOS(%q) = %v, want %v", goos, got, want)
		}
	}
}

// Taking over with no way picked yet is TUN, the VPN, on a phone's system,
// which has no system proxy to set; the system proxy on a computer.
func TestFirstWayIsTheVPNOnAPhone(t *testing.T) {
	s := settings.Settings{}
	firstWay(&s)
	if !s.SystemProxy || s.Tun {
		t.Errorf("a computer's first way: %+v, want the system proxy", s)
	}
	asIOS(t)
	s = settings.Settings{}
	firstWay(&s)
	if s.SystemProxy || !s.Tun {
		t.Errorf("an iPhone's first way: systemProxy %v tun %v, want TUN alone", s.SystemProxy, s.Tun)
	}
	// A way picked already stays.
	s = settings.Settings{Tun: true}
	firstWay(&s)
	if s.SystemProxy || !s.Tun {
		t.Errorf("a way picked before changed: %+v", s)
	}
}

// The first run on an iPhone offers the VPN alone, as the Flutter app's
// 允许并接管 did: there is no system proxy to recommend.
func TestIOSSetupOffersTheVPNAlone(t *testing.T) {
	asIOS(t)
	u := setupFixture(t)
	tt := ui.NewTester(u.view, phoneW, phoneH)
	tt.Advance(2 * time.Second)
	setupSources(u)
	tt.Frame()
	tt.Advance(2 * time.Second)
	if !tt.HasText("个节点已就绪") {
		t.Fatalf("not at the second step: %q", tt.Texts())
	}
	if !tt.HasText("VPN") {
		t.Errorf("the second step lacks VPN: %q", tt.Texts())
	}
	for _, s := range []string{"系统代理", "浏览器和大多数应用 · 推荐"} {
		if tt.HasText(s) {
			t.Errorf("the second step offers %q on an iPhone", s)
		}
	}
	noUntracked(t, tt)
}

// 主控 on an iPhone: the way under 接管 is TUN, with no system proxy to
// pick beside it; open, 接管 says the VPN, and asks as iOS does.
func TestIOSHomeWayIsTheVPN(t *testing.T) {
	asIOS(t)
	u, tt := phoneFixture(t)
	if hasTextPart(tt, "系统代理") {
		t.Errorf("主控 offers the system proxy on an iPhone: %q", tt.Texts())
	}
	for _, s := range []string{"方式", "TUN"} {
		if !tt.HasText(s) {
			t.Errorf("the row of the way lacks %q: %q", s, tt.Texts())
		}
	}
	noUntracked(t, tt)

	part := phonePart(func(p *pal) { u.takeoverTable(p) })
	if hasTextPart(part, "系统代理") {
		t.Errorf("接管's table has the system proxy on an iPhone: %q", part.Texts())
	}
	if !part.HasText("VPN") {
		t.Errorf("接管's table lacks the VPN: %q", part.Texts())
	}
	if hasTextPart(part, "安卓") || hasTextPart(part, "Android") {
		t.Errorf("接管's table speaks of Android on an iPhone: %q", part.Texts())
	}
}

// An iPad, or an iPhone on its side: the pages beside the rail, as on an
// Android tablet, not under a computer's title bar; and 设置 is a page of
// the one window, not a window of its own.
func TestIOSTabletHasTheRail(t *testing.T) {
	asIOS(t)
	u := fixtureUI()
	var size ui.Reader[ui.Size]
	tt := ui.NewTester(func() { size = ui.Current().Size(); u.view() }, 1024, 768)
	actPhoneSettle(tt)
	if got := ui.Untrack(func() string { return u.shellIn(size) }); got != "rail" {
		t.Fatalf("an iPad's shell is %q, want rail", got)
	}
	for _, id := range []string{"home", "activity", "providers", "settings"} {
		if _, ok := railItem(tt, id); !ok {
			t.Errorf("no rail item %q", id)
		}
	}
	u.page.Set("home")
	actPhoneSettle(tt)
	u.openSettings()
	actPhoneSettle(tt)
	if u.page.Peek() != "settings" {
		t.Errorf("设置 did not open as the window's page: page %q", u.page.Peek())
	}
	if u.set.win.Load() != nil {
		t.Errorf("设置 opened a window of its own on an iPad")
	}
	noUntracked(t, tt)
}

// On iOS the rows that cannot work there are not shown, as on Android: no
// open at login, starting hidden or global shortcut, no system proxy
// beside TUN, no device name (the tunnel's utun is the system's); and no
// menu bar's or notification's speed, which iOS has neither of. MCP is
// not a section: nothing on an iPhone can reach its socket.
func TestSettingsIOSRows(t *testing.T) {
	asIOS(t)
	gone := map[string][]string{
		"general": {"开机启动", "静默启动", "全局快捷键", "在菜单栏显示网速", "在通知栏显示网速", "菜单栏"},
		"tun":     {"同时开系统代理", "网卡名"},
	}
	u := snapUI()
	u.editSnap(func(s *Snapshot) { s.OpenAtLogin = true }) // 静默启动 would show under it
	tt := ui.NewTesterWith(u.settingsView, 760, 2000, ui.TesterOptions{})
	tt.Advance(time.Second)
	for _, sec := range settingsSections {
		if gone[sec.id] == nil {
			continue
		}
		if err := sideClick(tt, sec.name()); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		for _, w := range gone[sec.id] {
			if tt.HasText(w) {
				t.Errorf("%s shows %q on iOS", sec.id, w)
			}
		}
		if sec.id == "general" && !tt.HasText("语言") {
			t.Errorf("通用 lacks 语言: %q", tt.Texts())
		}
	}
	for _, sec := range phoneSections(settingsSections) {
		if sec.id == "mcp" {
			t.Errorf("MCP is a section on a phone")
		}
	}
	if !slicesHasID(settingsSections, "mcp") {
		t.Errorf("MCP is not a section on a computer")
	}
}

func slicesHasID(secs []settingsSection, id string) bool {
	for _, s := range secs {
		if s.id == id {
			return true
		}
	}
	return false
}

// On iOS the app serves no MCP and no command line (nothing else on the
// device can reach a socket of its), and makes no tray nor global
// shortcut: none starts.
func TestIOSStartsNoDesktopServices(t *testing.T) {
	asIOS(t)
	mcpStop, cliStop = nil, nil
	a := &App{dataDir: t.TempDir()}
	a.startMCP()
	a.startCLI()
	if mcpStop != nil || cliStop != nil {
		t.Errorf("served on iOS: mcp %v, cli %v", mcpStop != nil, cliStop != nil)
	}
	if desktopServices() {
		t.Errorf("desktopServices on iOS")
	}
}
