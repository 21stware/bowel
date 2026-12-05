package main

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

// chooseIn opens the dropdown showing button and chooses its item.
func chooseIn(t *testing.T, tt *ui.Tester, button, item string) {
	t.Helper()
	if err := tt.Click(button); err != nil {
		t.Fatalf("no dropdown %q: %v: %q", button, err, tt.Texts())
	}
	tt.Advance(300 * time.Millisecond)
	if err := tt.ChooseMenuItem(item); err != nil {
		t.Fatalf("%q: %v: %q", button, err, tt.Menu())
	}
	tt.Advance(time.Second)
}

// startPicking opens 自动最快's 节点 dropdown, showing value, and starts
// picking nodes in the list.
func startPicking(t *testing.T, tt *ui.Tester, value string) {
	t.Helper()
	chooseIn(t, tt, "节点 "+value, "在列表里挑选…")
}

// routesXFixture is the board with the routes cell expanded on group sub.
func routesXFixture(sub string) (*UI, *ui.Tester) {
	u := fixtureUI()
	u.snap.Settings = settings.Defaults.Clone()
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	u.home.x, u.home.sub = "routes", sub
	tt.Frame()
	tt.Advance(2 * time.Second)
	return u, tt
}

func TestRoutesXShots(t *testing.T) {
	for _, sub := range []string{"", "ai", "media", "direct", "default"} {
		_, tt := routesXFixture(sub)
		shot(t, tt, "routesx-"+sub)
	}
}

func TestRoutesXShotsMore(t *testing.T) {
	u, tt := routesXFixture("ai")
	if err := tt.Click("策略明细"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	tt.Advance(time.Second)
	shot(t, tt, "routesx-ai-rules")
	u.home.dtab = ""
	tt.Frame()
	if err := tt.Click("地区 全部"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	tt.Advance(time.Second)
	t.Logf("menu %q", tt.Menu())
	shot(t, tt, "routesx-ai-regions")
}

// TestRoutesXOpensFirst: the cell opened on no group shows the first in
// the order beside the list, so the detail is never empty; choosing one
// in the list opens it there.
func TestRoutesXOpensFirst(t *testing.T) {
	u, tt := routesXFixture("")
	first := u.shownSettings().Routing.GroupOrder()[0]
	if !hasTextPart(tt, "第 1 / ") || !tt.HasText("当前分组的代理策略") {
		t.Fatalf("no group open: %q", tt.Texts())
	}
	if u.home.sub != "" {
		t.Errorf("opening chose %q for the user", u.home.sub)
	}
	if first == "" {
		t.Fatal("no groups")
	}
	for _, want := range []string{"以上规则都没命中", "＋ 新建路由组"} {
		if !hasTextPart(tt, want) {
			t.Errorf("the list lacks %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click(u.route("media").Name); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if u.home.sub != "media" || !hasTextPart(tt, "YouTube") {
		t.Errorf("clicking 流媒体 opened %q: %q", u.home.sub, tt.Texts())
	}
}

// TestRoutesXMatchArrows: ↑ and ↓ beside 第 n / m 个匹配 move the group one
// place in the order, as dragging it does; at either end, and for
// 其他流量, there is no further to go.
func TestRoutesXMatchArrows(t *testing.T) {
	u, tt := routesXFixture("media")
	order := func() []string { return u.shownSettings().Routing.GroupOrder() }
	was := order()
	at := slices.Index(was, "media")
	if !hasTextPart(tt, "第 3 / 5 个匹配") {
		t.Errorf("place: %q (order %v)", tt.Texts(), was)
	}
	if err := tt.Click("推后匹配"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if got := order(); slices.Index(got, "media") != at+1 {
		t.Fatalf("after ↓: %v, was %v", got, was)
	}
	if !hasTextPart(tt, "第 4 / 5 个匹配") {
		t.Errorf("place after ↓: %q", tt.Texts())
	}
	if err := tt.Click("提前匹配"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if got := order(); !slices.Equal(got, was) {
		t.Fatalf("after ↑: %v, want %v", got, was)
	}
	shot(t, tt, "routesx-arrows")

	// The first group goes no earlier.
	u.openGroup(was[0])
	tt.Frame()
	tt.Advance(time.Second)
	tt.Click("提前匹配")
	tt.Advance(time.Second)
	if got := order(); !slices.Equal(got, was) {
		t.Errorf("the first moved up: %v", got)
	}
	// 其他流量 is tried last, always.
	u.openGroup(routes.Default)
	tt.Frame()
	tt.Advance(time.Second)
	if !tt.HasText("兜底 · 最后匹配") || tt.HasText("提前匹配") {
		t.Errorf("其他流量: %q", tt.Texts())
	}
}

// TestRoutesXTabs: the detail's two tabs, its strategy and its rules; the
// rules are 路由组's services, to open and edit.
func TestRoutesXTabs(t *testing.T) {
	u, tt := routesXFixture("ai")
	if !tt.HasText("自动最快") || !tt.HasText("全部测速") || tt.HasText("＋ 新建服务") {
		t.Fatalf("the strategy tab: %q", tt.Texts())
	}
	if err := tt.Click("策略明细"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if u.home.dtab != "rules" {
		t.Errorf("dtab %q", u.home.dtab)
	}
	for _, want := range []string{"OpenAI", "＋ 新建服务", "＋ 导入规则集"} {
		if !hasTextPart(tt, want) {
			t.Errorf("the rules tab lacks %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("全部测速") {
		t.Error("the rules tab still shows the nodes")
	}
	if err := tt.Click("OpenAI"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if u.routes.svc == "" || !hasTextPart(tt, "openai.com") {
		t.Errorf("OpenAI didn't open its rules: svc %q %q", u.routes.svc, tt.Texts())
	}
	shot(t, tt, "routesx-rules-open")
	// Another group: its own services, none of this one's left open.
	if err := tt.Click(u.route("media").Name); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if u.routes.svc != "" || !hasTextPart(tt, "YouTube") {
		t.Errorf("流媒体's rules: svc %q %q", u.routes.svc, tt.Texts())
	}
	if err := tt.Click("当前分组的代理策略"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if u.home.dtab != "" || !tt.HasText("全部测速") {
		t.Errorf("back on the strategy: dtab %q", u.home.dtab)
	}
}

// TestRoutesXStrategies: the strategies are one choice, 直接连接 among them,
// which keeps the node strategy to come back to; a locked group can't go
// direct.
func TestRoutesXStrategies(t *testing.T) {
	u, tt := routesXFixture("ai")
	pol := func() routes.Policy { return u.shownSettings().Routing.Policy("ai") }
	// click presses one of the strategies: the list's 直连 row says 直接连接
	// too, so 直接连接 is found as the one after 顺序选择.
	click := func(s string) {
		t.Helper()
		auto, ok1 := tt.Find("自动最快")
		fixed, ok2 := tt.Find("选定节点")
		order, ok3 := tt.Find("顺序选择")
		if !ok1 || !ok2 || !ok3 {
			t.Fatalf("no strategies: %q", tt.Texts())
		}
		step := (fixed.X + fixed.W/2) - (auto.X + auto.W/2)
		x := map[string]float32{"自动最快": auto.X + auto.W/2, "选定节点": fixed.X + fixed.W/2, "顺序选择": order.X + order.W/2, "直接连接": order.X + order.W/2 + step}[s]
		tt.ClickAt(x, order.Y+order.H/2)
		tt.Advance(time.Second)
	}
	click("顺序选择")
	if q := pol(); q.Mode != routes.ModeOrder || q.Direct {
		t.Errorf("顺序选择: %+v", q)
	}
	if !hasTextPart(tt, "备用顺序") {
		t.Errorf("no order list: %q", tt.Texts())
	}
	click("直接连接")
	if q := pol(); !q.Direct || q.Mode != routes.ModeOrder {
		t.Errorf("直接连接: %+v", q)
	}
	if tt.HasText("全部测速") || !hasTextPart(tt, "不经过节点") || tt.HasText("出口锁定") {
		t.Errorf("a direct group still shows its nodes or lock: %q", tt.Texts())
	}
	shot(t, tt, "routesx-direct-choice")
	click("顺序选择") // back to the strategy it kept
	if q := pol(); q.Direct || q.Mode != routes.ModeOrder {
		t.Errorf("back from direct: %+v", q)
	}
	click("直接连接")
	click("选定节点") // from direct to another strategy
	if q := pol(); q.Direct || q.Mode != routes.ModeFixed {
		t.Errorf("选定节点 from direct: %+v", q)
	}
	click("自动最快")
	if q := pol(); q.Direct || q.Mode != routes.ModeAuto {
		t.Errorf("自动最快: %+v", q)
	}
	if tt.HasText("拒绝连接") {
		t.Error("a strategy the backend lacks is offered")
	}

	u.changeRouting(func(s *settings.Settings) { s.Routing.SetLocked("ai", true) }, nil)
	tt.Frame()
	tt.Advance(time.Second)
	click("直接连接")
	if pol().Direct {
		t.Error("a locked group went direct")
	}
	if !tt.HasText("已锁定出口") {
		t.Errorf("the lock isn't said: %q", tt.Texts())
	}
}

// TestRoutesXRename: a group's name is its title, edited in place as in
// 路由组; the fixed groups' are not.
func TestRoutesXRename(t *testing.T) {
	u, tt := routesXFixture("ai")
	// The name is under 第 n / m 个匹配, after the group's color.
	k, ok := tt.Find("第 2 / 5 个匹配")
	if !ok {
		t.Fatalf("no place: %q", tt.Texts())
	}
	tt.ClickAt(k.X+40, k.Y+k.H+20)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("AI 工具")
	tt.Advance(time.Second)
	if got := routes.Title(shownRoute(u, "ai")); got != "AI 工具" {
		t.Errorf("renamed to %q", got)
	}
	u.openGroup("direct")
	tt.Frame()
	tt.Advance(time.Second)
	if tt.HasText("路由组名字") {
		t.Error("直连 can be renamed")
	}
}

// shownRoute is group id as the settings shown build it.
func shownRoute(u *UI, id string) routes.Route {
	s := u.shownSettings()
	for _, r := range routes.Build(s.Routing, s.Rules) {
		if r.ID == id {
			return r
		}
	}
	return routes.Route{}
}

// TestRoutesXImported: with an imported config's routing the strategy is
// the config's, its members can be changed, its rules are read-only and
// nothing moves the order.
func TestRoutesXImported(t *testing.T) {
	u := importedFixture()
	u.snap.Routes = []RouteView{
		{ID: "g1", Name: "Streaming", Group: "Streaming", Node: u.snap.Nodes[0].Name},
		{ID: routes.Default, Name: "其他流量", Group: "Japan", Node: u.snap.Nodes[0].Name},
	}
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	u.home.x, u.home.sub = "routes", "g1"
	tt.Frame()
	tt.Advance(2 * time.Second)
	for _, want := range []string{"来自导入的配置「Full config」", "DIRECT", "第 1 / 1 个匹配"} {
		if !hasTextPart(tt, want) {
			t.Errorf("lacks %q: %q", want, tt.Texts())
		}
	}
	for _, not := range []string{"自动最快", "出口锁定", "＋ 新建路由组"} {
		if tt.HasText(not) {
			t.Errorf("offers %q with the config's routing", not)
		}
	}
	if tt.HasText("路由组名字") {
		t.Error("an imported group can be renamed")
	}
	shot(t, tt, "routesx-imported")
	if err := tt.Click("策略明细"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	for _, want := range []string{"共 12 条 · 只读", "其中 9 条规则指向「Streaming」"} {
		if !hasTextPart(tt, want) {
			t.Errorf("rules lack %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("＋ 新建服务") {
		t.Error("an imported config's rules can be edited")
	}
}

// TestOpenCellsCloseOnBlank: a press on the blank part of an open 谁在用,
// 实时事件 or the routes list puts the board back; a press on what answers
// in it does what it does.
func TestOpenCellsCloseOnBlank(t *testing.T) {
	for _, tc := range []struct{ cell, title string }{{"apps", "应用"}, {"events", "实时事件"}, {"routes", "分组策略"}} {
		u := fixtureUI()
		u.home.x = tc.cell
		tt := ui.NewTester(u.view, 1060, 760)
		tt.Advance(2 * time.Second)
		title, ok := tt.Find(tc.title)
		if !ok {
			t.Fatalf("%s: no %q: %q", tc.cell, tc.title, tt.Texts())
		}
		tt.ClickAt(title.X+4, 745) // under what the cell lists, in its own column
		tt.Advance(time.Second)
		if u.home.x != "" {
			t.Errorf("%s: a press on its blank part left it open", tc.cell)
		}
	}
	u := fixtureUI()
	u.home.x = "apps"
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(2 * time.Second)
	if err := tt.Click("Docker"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if u.page != "activity" {
		t.Errorf("a press on an app went to %q, %q", u.page, u.home.x)
	}
}
