package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/droidscan"
	"github.com/oboo/moho/internal/routes"
)

// phoneW, phoneH are a phone's window, in DIPs.
const phoneW, phoneH = 390, 844

// onScreen fails t when the element showing s is missing or reaches past the
// window's right edge: on a phone nothing may be cut off at the side.
func onScreen(t *testing.T, tt *ui.Tester, s string) {
	t.Helper()
	r, ok := tt.Find(s)
	if !ok {
		t.Errorf("no %q: %q", s, tt.Texts())
		return
	}
	if r.X < 0 || r.X+r.W > phoneW+0.5 {
		t.Errorf("%q runs off the screen: x %v..%v of %v", s, r.X, r.X+r.W, phoneW)
	}
}

// The first run on a phone: the steps take the screen, everything in reach,
// and it ends as on the desktop.
func TestPhoneSetupFlow(t *testing.T) {
	needsPorted(t, append(phoneWindow, "ui_setup.go", "ui_setup_test.go")...)
	u := setupFixture()
	tt := ui.NewTester(u.view, phoneW, phoneH)
	tt.Advance(2 * time.Second)
	shot(t, tt, "phone-setup-add")
	for _, s := range []string{"欢迎使用 Bowel", "扫码", "选择文件…", "添加", "稍后再添加", "设置"} {
		onScreen(t, tt, s)
	}
	full := fixture()
	u.editSnap(func(s *Snapshot) { s.Providers, s.Nodes = full.Providers[:1], full.Nodes })
	tt.Frame()
	tt.Advance(2 * time.Second)
	shot(t, tt, "phone-setup-ready")
	for _, s := range []string{"个节点已就绪", "暂不接管，先进入主界面"} {
		if !tt.HasText(s) {
			t.Errorf("second step lacks %q: %q", s, tt.Texts())
		}
	}
	onScreen(t, tt, "暂不接管，先进入主界面")
	u.editSnap(func(s *Snapshot) { s.Takeover.On = true })
	tt.Frame()
	tt.Advance(2 * time.Second)
	if u.setup.on { // the stub's plain field: a signal once ui_setup.go is ported
		t.Errorf("taking over did not end the first run")
	}
	shot(t, tt, "phone-setup-done")
	noUntracked(t, tt)
}

// The 设置 tab is a list of pages; a row pushes its page, whose switches
// are rows a finger can press.
func TestPhoneSettingsTab(t *testing.T) {
	needsPorted(t, phoneWindow...)
	u := fixtureUI()
	u.page.Set("settings")
	tt := ui.NewTester(u.view, phoneW, phoneH)
	tt.Advance(time.Second)
	shot(t, tt, "phone-settings")
	for _, s := range []string{"接管", "通用", "TUN", "DNS", "内核", "关于"} {
		if !tt.HasText(s) {
			t.Errorf("the list lacks %q: %q", s, tt.Texts())
		}
	}
	// 路由组 and 提供商 are the board's and a tab's, not settings.
	for _, s := range []string{"路由组", "路由与规则"} {
		if tt.HasText(s) {
			t.Errorf("the list still has %q", s)
		}
	}
	if err := tt.Click("TUN"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	shot(t, tt, "phone-settings-tun")
	if !tt.HasText("严格路由") || !tt.HasText("协议栈") {
		t.Fatalf("TUN's page did not open: %q", tt.Texts())
	}
	was := u.shownSettings().StrictRoute
	if err := tt.Click("严格路由"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if u.shownSettings().StrictRoute == was {
		t.Errorf("pressing the row did not turn 严格路由 %v", !was)
	}
	r, _ := tt.Find("严格路由")
	if r.H <= 0 {
		t.Errorf("no row for 严格路由")
	}
	// The stack's choice is a sheet of choices.
	stack := u.shownSettings().TunStack
	if stack == "" {
		stack = "mixed"
	}
	if err := tt.Click("协议栈, " + stack); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(time.Second)
	shot(t, tt, "phone-settings-pick")
	if !tt.HasText("gvisor") {
		t.Fatalf("the choices did not come up: %q", tt.Texts())
	}
	if err := tt.Click("gvisor"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if got := u.shownSettings().TunStack; got != "gvisor" {
		t.Errorf("stack %q after picking gvisor", got)
	}
	noUntracked(t, tt)
}

// Provider: a list, a source's page pushed, its other actions in a sheet,
// and the ways to add one at the bottom.
func TestPhoneProviders(t *testing.T) {
	needsPorted(t, append(phoneWindow, "ui_phone_providers.go", "ui_providers_qr.go", "ui_providers_table.go")...)
	u := fixtureUI()
	u.page.Set("providers")
	tt := ui.NewTester(u.view, phoneW, phoneH)
	tt.Advance(time.Second)
	shot(t, tt, "phone-providers")
	onScreen(t, tt, "服务商 A")
	if err := tt.Click("更多添加方式"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	for _, s := range []string{"从剪贴板粘贴", "用摄像头扫描", "选择文件…", "创建复合节点…"} {
		if !tt.HasText(s) {
			t.Errorf("the ways to add lack %q: %q", s, tt.Texts())
		}
	}
	phoneSheetOpen("prov-add").Set(false)
	tt.Frame()
	tt.Advance(time.Second)
	if err := tt.Click("服务商 A"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	shot(t, tt, "phone-provider")
	for _, s := range []string{"更新", "测速", "更多", "启用"} {
		onScreen(t, tt, s)
	}
	if err := tt.Click("更多"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	shot(t, tt, "phone-provider-more")
	for _, s := range []string{"重命名", "上移", "下移", "分享", "删除"} {
		if !tt.HasText(s) {
			t.Errorf("更多 lacks %q: %q", s, tt.Texts())
		}
	}
	noUntracked(t, tt)
}

// 路由组 on a phone: ↑ and ↓ in place of dragging.
func TestPhoneRoutesReorder(t *testing.T) {
	needsPorted(t, append(phoneWindow, "ui_phone_routes.go", "ui_routes_order.go")...)
	u := fixtureUI()
	u.page.Set("settings")
	tt := ui.NewTester(u.view, phoneW, phoneH)
	tt.Advance(time.Second)
	u.phonePush("/settings/routes") // as the board's 全部分组 does
	tt.Frame()
	tt.Advance(time.Second)
	shot(t, tt, "phone-routes")
	if err := tt.Click("调整顺序"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	shot(t, tt, "phone-routes-sort")
	before := u.shownSettings().Routing.GroupOrder()
	if err := tt.Click("下移"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	after := u.shownSettings().Routing.GroupOrder()
	// 其他流量 (default) is listed apart, last: the first row is the next.
	if len(before) < 3 || len(after) != len(before) || after[1] != before[2] || after[2] != before[1] {
		t.Errorf("下移 on the first group: %v → %v", before, after)
	}
	noUntracked(t, tt)
}

// Provider with nothing yet: the page says how to add one, and the add bar
// is at the bottom.
func TestPhoneProvidersEmpty(t *testing.T) {
	needsPorted(t, append(phoneWindow, "ui_phone_providers.go", "ui_providers_qr.go", "ui_providers_table.go")...)
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Providers, s.Nodes = nil, nil })
	u.page.Set("providers")
	tt := ui.NewTester(u.view, phoneW, phoneH)
	tt.Advance(time.Second)
	shot(t, tt, "phone-providers-empty")
	if _, ok := tt.Find("更多添加方式"); !ok {
		t.Errorf("no way to add: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// TUN's row agrees with 接管: with the VPN off it does not say 已开启.
func TestPhoneSettingsTunWord(t *testing.T) {
	needsPorted(t, phoneWindow...)
	u := fixtureUI()
	u.page.Set("settings")
	u.editSnap(func(s *Snapshot) { s.Takeover.On, s.Settings.Tun = false, true })
	tt := ui.NewTester(u.view, phoneW, phoneH)
	tt.Advance(time.Second)
	if !tt.HasText("接管时使用") {
		t.Errorf("TUN's row with the VPN off: %q", tt.Texts())
	}
	u.editSnap(func(s *Snapshot) { s.Takeover.On = true })
	tt.Frame()
	tt.Advance(time.Second)
	if !tt.HasText("生效中") || tt.HasText("接管时使用") {
		t.Errorf("TUN's row with the VPN on: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// 活动's 测试地址 sheet: the tester fits a phone's width.
func TestPhoneAddressTester(t *testing.T) {
	needsPorted(t, append(phoneWindow, "ui_activity_test.go")...)
	u := actUI()
	tt := ui.NewTester(u.view, 360, 780)
	phoneSettle(tt)
	if err := tt.Click("测试"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(time.Second)
	shot(t, tt, "phone-address-tester")
	r, ok := tt.Find("测试地址")
	if !ok {
		t.Fatalf("no field: %q", tt.Texts())
	}
	if r.X < 0 || r.X+r.W > 360 || r.W < 100 {
		t.Errorf("the field at x %v..%v on a 360 screen", r.X, r.X+r.W)
	}
	u.routes.test = "api.openai.com" // the stub's plain field: a signal once ui_routes.go is ported
	tt.Frame()
	tt.Advance(time.Second)
	shot(t, tt, "phone-address-tester-answer")
	noUntracked(t, tt)
}

// The TUN card in the expanded hero on a phone: the stack is a choice in a
// sheet, inside the screen, not four segments run past the card.
func TestPhoneTunCardStack(t *testing.T) {
	needsPorted(t, phoneWindow...)
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Settings.Tun, s.Settings.TunStack = true, "mixed" })
	tt := ui.NewTester(u.view, phoneW, phoneH)
	tt.Advance(time.Second)
	u.phoneExpand("hero") // as pressing the cell; its label is the shell's
	tt.Frame()
	tt.Advance(2 * time.Second)
	for range 3 { // the card is below the fold
		if r, ok := tt.Find("协议栈"); ok && r.Y < phoneH-120 {
			break
		}
		tt.Scroll(ui.Point{X: phoneW / 2, Y: phoneH / 2}, 0, 300)
		tt.Advance(500 * time.Millisecond)
	}
	shot(t, tt, "phone-tun-card")
	if !tt.HasText("协议栈") {
		t.Fatalf("no TUN card: %q", tt.Texts())
	}
	onScreen(t, tt, "协议栈, mixed")
	if err := tt.Click("协议栈, mixed"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(time.Second)
	if err := tt.Click("gVisor"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if got := u.shownSettings().TunStack; got != "gvisor" {
		t.Errorf("stack %q after picking gVisor", got)
	}
	noUntracked(t, tt)
}

// A source's page opens 分享 and 删除 over itself, not on the list's page
// under it, where the pushed page would cover them.
func TestPhoneProviderDialogsOnTop(t *testing.T) {
	needsPorted(t, append(phoneWindow, "ui_phone_providers.go", "ui_providers_qr.go", "ui_providers_table.go")...)
	u := fixtureUI()
	u.page.Set("providers")
	tt := ui.NewTester(u.view, phoneW, phoneH)
	tt.Advance(time.Second)
	if err := tt.Click("服务商 A"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	u.provShareOpen("a")
	tt.Frame()
	tt.Advance(time.Second)
	shot(t, tt, "phone-provider-share")
	if err := tt.Click("完成"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if u.prov.shareOpen { // the stub's plain fields here and below: signals once ui_providers*.go are ported
		t.Errorf("完成 did not reach the share dialog: it is under the source's page")
	}
	u.prov.delID, u.prov.delOpen = "a", true
	tt.Frame()
	tt.Advance(time.Second)
	shot(t, tt, "phone-provider-delete")
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if u.prov.delOpen {
		t.Errorf("取消 did not reach the delete dialog: it is under the source's page")
	}
	noUntracked(t, tt)
}

// What Android's scanner gives: a code fills the add bar, as the desktop's
// camera does; going back changes nothing; a refused camera says how.
func TestPhoneScanned(t *testing.T) {
	u := snapUI()
	u.provScanned("", nil)
	if u.prov.input != "" || len(u.toasts.Peek()) != 0 {
		t.Errorf("going back: input %q, toasts %q", u.prov.input, u.toasts.Peek())
	}
	u.provScanned("", droidscan.ErrNoCamera)
	if got := u.toasts.Peek(); len(got) != 1 || !strings.Contains(got[0], "相机") {
		t.Errorf("a refused camera: %q", got)
	}
	// A code is read by provQRRead.
	needsPorted(t, "ui_providers_qr.go", "ui_providers.go")
	link := "trojan://secret@hk.example.com:443#HK"
	u.provScanned(link, nil)
	if u.prov.input != link { // the stub's plain field: a signal once ui_providers.go is ported
		t.Errorf("a node's code: input %q", u.prov.input)
	}
}

// A source's page, at a desktop's width and a phone's, for comparing.
func TestProviderDetailShots(t *testing.T) {
	needsPorted(t, append(phoneWindow, "ui_phone_providers.go", "ui_providers_qr.go", "ui_providers_table.go")...)
	clear(phoneSheets) // sheets other tests left open
	u := fixtureUI()
	u.page.Set("providers")
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	shot(t, tt, "cmp-provider-desktop")
	noUntracked(t, tt)
	u = fixtureUI()
	u.page.Set("providers")
	tt = ui.NewTester(u.view, phoneW, phoneH)
	tt.Advance(time.Second)
	if err := tt.Click("服务商 A"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	shot(t, tt, "cmp-provider-phone")
	tt.Scroll(ui.Point{X: phoneW / 2, Y: phoneH / 2}, 0, 500)
	tt.Advance(time.Second)
	shot(t, tt, "cmp-provider-phone-2")
	noUntracked(t, tt)
}

// A group's detail on a phone: 移入服务, 导入规则集 and 新建服务 are buttons
// of one height, and 移入服务 picks from a sheet, which moves the service.
func TestPhoneRoutesServicesHead(t *testing.T) {
	needsPorted(t, append(phoneWindow, "ui_phone_routes.go")...)
	clear(phoneSheets)
	u := fixtureUI()
	u.page.Set("settings")
	tt := ui.NewTester(u.view, phoneW, phoneH)
	tt.Advance(time.Second)
	all := routes.Build(u.shownSettings().Routing, u.shownSettings().Rules)
	var rid, sid, stitle string
	for _, g := range all {
		own := 0
		for _, s := range g.Services {
			if !s.Mine {
				own++
			}
		}
		if routes.Pointless(g.ID) || rid != "" || own == 0 { // a group of services, as most are
			continue
		}
		for _, o := range all {
			if o.ID == g.ID {
				continue
			}
			for _, s := range o.Services {
				if !s.Mine && sid == "" {
					rid, sid, stitle = g.ID, s.ID, routes.ServiceTitle(s)
				}
			}
		}
	}
	if rid == "" {
		t.Skip("no group with a service elsewhere to move")
	}
	u.routesPhoneOpen(rid)
	tt.Frame()
	tt.Advance(time.Second)
	if err := tt.Click("分组规则"); err != nil { // the services are on its second tab
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	shot(t, tt, "phone-route-services-head")
	var hs []float32
	for _, l := range []string{"移入服务…", "＋ 导入规则集", "＋ 新建服务"} {
		b, ok := tt.Find(l)
		if !ok {
			t.Fatalf("no %s: %q", l, tt.Texts())
		}
		hs = append(hs, b.H)
	}
	if max(hs[0], hs[1], hs[2])-min(hs[0], hs[1], hs[2]) > .5 || hs[0] < 39.5 {
		t.Errorf("heights %v, want one height of at least 40", hs)
	}
	if err := tt.Click("移入服务…"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	shot(t, tt, "phone-route-services-pull")
	if err := tt.Click(stitle); err != nil {
		t.Fatalf("%s in the sheet: %v; %q", stitle, err, tt.Texts())
	}
	tt.Advance(time.Second)
	for _, g := range routes.Build(u.shownSettings().Routing, u.shownSettings().Rules) {
		for _, s := range g.Services {
			if s.ID == sid && g.ID != rid {
				t.Errorf("%s still in %s, want %s", sid, g.ID, rid)
			}
		}
	}
	noUntracked(t, tt)
}

// 全部状态 on a phone is the shared filter sheet: a tick counts only on 确定.
func TestPhoneProviderStatesSheet(t *testing.T) {
	needsPorted(t, append(phoneWindow, "ui_phone_providers.go", "ui_providers_qr.go", "ui_providers_table.go")...)
	clear(phoneSheets)
	u := fixtureUI()
	u.page.Set("providers")
	tt := ui.NewTester(u.view, phoneW, phoneH)
	tt.Advance(time.Second)
	if err := tt.Click("服务商 A"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if err := tt.Click("全部状态"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	shot(t, tt, "phone-provider-states-sheet")
	if err := tt.Click("不通"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if len(u.prov.states) != 0 { // the stub's plain fields: signals once ui_providers.go is ported
		t.Errorf("a tick applied before 确定: %v", u.prov.states)
	}
	if err := tt.Click("确定"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if len(u.prov.states) != 1 || u.prov.stOpen {
		t.Errorf("after 确定: states %v, open %v", u.prov.states, u.prov.stOpen)
	}
	shot(t, tt, "phone-provider-states-applied")
	noUntracked(t, tt)
}

// A group's page on a phone doesn't say its name under the head that says
// it: 重命名 edits it in a sheet. The provider's page doesn't either.
func TestPhoneGroupRename(t *testing.T) {
	needsPorted(t, append(phoneWindow, "ui_phone_routes.go")...)
	clear(phoneSheets)
	u := fixtureUI()
	u.page.Set("settings")
	tt := ui.NewTester(u.view, phoneW, phoneH)
	tt.Advance(time.Second)
	u.routesPhoneOpen("ai")
	tt.Frame()
	tt.Advance(time.Second)
	if _, ok := tt.Find("路由组名字"); ok {
		t.Errorf("the name is said again under the page's head")
	}
	if err := tt.Click("重命名"); err != nil {
		t.Fatalf("重命名: %v; %q", err, tt.Texts())
	}
	tt.Advance(time.Second)
	shot(t, tt, "phone-group-rename")
	if _, ok := tt.Find("路由组名字"); !ok {
		t.Fatalf("no name to edit in the sheet: %q", tt.Texts())
	}
	tt.Type("X")
	tt.Advance(time.Second)
	got := ""
	for _, g := range routes.Build(u.shownSettings().Routing, u.shownSettings().Rules) {
		if g.ID == "ai" {
			got = routes.Title(g)
		}
	}
	if !strings.Contains(got, "X") {
		t.Errorf("renamed to %q, want an X in it", got)
	}
	if !strings.Contains(u.routesPhoneTitle("ai"), "X") {
		t.Errorf("the page's head says %q", u.routesPhoneTitle("ai"))
	}
	shot(t, tt, "phone-group-renamed")
	noUntracked(t, tt)
}

// The scanner is told the app's accent and words; its 从相册选择 comes back
// as a picture to read, not as an error to show.
func TestPhoneScanLook(t *testing.T) {
	l := scanLook()
	if l.Accent == 0 || l.Hint == "" || l.Picture == "" || l.Settings == "" {
		t.Errorf("look %+v", l)
	}
	u := snapUI()
	u.provScanned("", droidscan.ErrFromPicture)
	if got := u.toasts.Peek(); len(got) != 0 {
		t.Errorf("从相册选择 shown as an error: %q", got)
	}
}
