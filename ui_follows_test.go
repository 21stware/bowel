package main

// What is built once must still follow the data: each test here changes a
// signal after the view is made and looks at what is drawn. A value read
// with Peek, or passed as it was when the view was built, stays as it was,
// and noUntracked does not see it.

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/nearby"
	"github.com/oboo/moho/internal/provider"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

// hasPart reports whether any text drawn contains s.
func hasPart(tt *ui.Tester, s string) bool {
	for _, x := range tt.Texts() {
		if strings.Contains(x, s) {
			return true
		}
	}
	return false
}

// speedTick sets the rates and today's total, and draws a frame.
func speedTick(u *UI, tt *ui.Tester, down, up, today int64) {
	t := u.tick.Peek()
	t.Down, t.Up, t.TodayDown = down, up, today
	u.tick.Set(t)
	tt.Frame()
}

// TestBoardSpeedFollowsTick: 流量's rates on the board, and in the cell
// open, are the tick's as it changes, not the one the cell was built with.
func TestBoardSpeedFollowsTick(t *testing.T) {
	for _, open := range []string{"", "traffic"} {
		t.Run("open="+open, func(t *testing.T) {
			u := fixtureUI()
			u.home.x.Set(open)
			tt := ui.NewTester(u.view, 1280, 800)
			defer tt.Close()
			for i := 0; i < 60; i++ {
				tt.Frame()
			}
			for _, r := range [][2]int64{{2_540_000, 310_000}, {771_000, 12_000}} {
				speedTick(u, tt, r[0], r[1], 5<<30)
				dv, _ := splitRate(r[0])
				uv, _ := splitRate(r[1])
				if !hasExact(tt, "↓ "+dv) || !hasExact(tt, "↑ "+uv) {
					t.Errorf("after a tick of %d down, %d up: no %q and %q in %q", r[0], r[1], "↓ "+dv, "↑ "+uv, tt.Texts())
				}
			}
			noUntracked(t, tt)
		})
	}
}

// TestCompactTrafficTodayFollowsTick: squeezed to a strip beside an open
// cell, 流量 still says today's total as it grows.
func TestCompactTrafficTodayFollowsTick(t *testing.T) {
	u := fixtureUI()
	u.home.x.Set("map")
	tt := ui.NewTester(u.view, 1280, 800)
	defer tt.Close()
	for i := 0; i < 60; i++ {
		tt.Frame()
	}
	for _, today := range []int64{942 << 20, 5 << 30} {
		speedTick(u, tt, 1000, 1000, today)
		want := fmt.Sprintf(i18n.T("今日 %s", "Today %s"), fmtBytes(today))
		if !hasPart(tt, want) {
			t.Errorf("today is %s: no %q in %q", fmtBytes(today), want, tt.Texts())
		}
	}
	noUntracked(t, tt)
}

// settingsOn is the settings window on section, 760×1100.
func settingsOn(t *testing.T, u *UI, section string) *ui.Tester {
	t.Helper()
	tt := ui.NewTesterWith(u.settingsView, 760, 1100, ui.TesterOptions{})
	tt.Advance(time.Second)
	if err := tt.Click(section); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	return tt
}

// turn clicks the switch named title and draws a frame; it returns the
// switch as it then shows.
func turn(t *testing.T, tt *ui.Tester, title string) ui.AccessInfo {
	t.Helper()
	sw, ok := tt.AccessByRole(ui.RoleSwitch, title)
	if !ok {
		t.Fatalf("no switch %q among %q", title, tt.Texts())
	}
	tt.ClickAt(ui.Point{X: sw.Bounds.X + sw.Bounds.W/2, Y: sw.Bounds.Y + sw.Bounds.H/2})
	tt.Frame()
	sw, _ = tt.AccessByRole(ui.RoleSwitch, title)
	return sw
}

// TestDevnetSwitchTurnsBack: 自动放行开发者网络 turned off and on again
// saves each turn, and shows what is saved.
func TestDevnetSwitchTurnsBack(t *testing.T) {
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Settings = settings.Defaults.Clone() })
	tt := settingsOn(t, u, "开发者网络")
	defer tt.Close()
	for i, off := range []bool{true, false, true, false} {
		sw := turn(t, tt, "自动放行开发者网络")
		if got := u.shownSettings().DevOff; got != off || sw.Checked == off {
			t.Errorf("turn %d: DevOff %v and the switch on %v, want DevOff %v", i+1, got, sw.Checked, off)
		}
	}
	noUntracked(t, tt)
}

// TestSecondLinkWhileAsking: a second bowel://add-provider link opened
// while the first one's dialog still asks is what the dialog then names,
// and what 添加 adds: the dialog is the only thing between a web page and
// a subscription.
func TestSecondLinkWhileAsking(t *testing.T) {
	link := func(host, token string) provider.AddLink {
		l, err := provider.ParseAddLink("bowel://add-provider?url=" + url.QueryEscape("https://"+host+"/sub?token="+token))
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	u := snapUI()
	added := make(chan string, 1)
	// askLink forgets the test's add with the link before it.
	ask := func(l provider.AddLink, err error) {
		u.askLink(l, err)
		u.link.add = func(_ context.Context, src string) (ProviderView, error) {
			added <- src
			return ProviderView{Name: "x"}, nil
		}
	}
	ask(link("first.example", "a"), nil)
	tt := dialogParts(u.linkDialog)
	defer tt.Close()
	tt.Advance(time.Second)
	if !hasTextPart(tt, "first.example") {
		t.Fatalf("the dialog doesn't name the first source: %q", tt.Texts())
	}
	ask(link("second.example", "b"), nil)
	tt.Advance(time.Second)
	if hasTextPart(tt, "first.example") || !hasTextPart(tt, "second.example") {
		t.Errorf("after the second link the dialog says %q", tt.Texts())
	}
	if err := tt.Click("添加"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	select {
	case src := <-added:
		if hasTextPart(tt, "first.example") || src != "https://second.example/sub?token=b" {
			t.Errorf("added %s under a dialog saying %q", src, tt.Texts())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("添加 added nothing")
	}
	// A link that can't be taken, over one that can: it says so, and
	// offers nothing to add.
	ask(link("third.example", "c"), nil)
	tt.Advance(time.Second)
	ask(provider.AddLink{}, errors.New("not a link"))
	tt.Advance(time.Second)
	if !hasTextPart(tt, "打不开这个链接") || hasTextPart(tt, "third.example") || hasExact(tt, "添加") {
		t.Errorf("a refused link over an asked one: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// TestSecondNearbyCodeWhileAsking: a second Bowel's code scanned while
// the first one's dialog still asks is the one the dialog names, and the
// one 发送 sends to.
func TestSecondNearbyCodeWhileAsking(t *testing.T) {
	u := snapUI()
	u.nearbyLinkHello(nearby.Device{Name: "客厅的电视", Kind: nearby.KindTV, Addr: "192.168.1.60:7901"}, nil)
	tt := dialogParts(u.nearbyLinkDialog)
	defer tt.Close()
	tt.Advance(time.Second)
	if !hasTextPart(tt, "把配置发给 客厅的电视？") {
		t.Fatalf("the dialog doesn't name the first Bowel: %q", tt.Texts())
	}
	u.nearbyLinkHello(nearby.Device{Name: "书房的 Mac", Kind: nearby.KindMac, Addr: "192.168.1.61:7901"}, nil)
	tt.Advance(time.Second)
	if hasTextPart(tt, "客厅的电视") || !hasTextPart(tt, "把配置发给 书房的 Mac？") || !hasTextPart(tt, "192.168.1.61:7901") {
		t.Errorf("after the second code the dialog says %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// TestNewGroupStrategyActs: a route group just made, which the snapshot
// does not hold yet, has its strategy changed from 当前分组的代理策略 as
// any other: the tab is the group's, not the empty one's it was built
// with.
func TestNewGroupStrategyActs(t *testing.T) {
	u := fixtureUI()
	u.home.x.Set("routes")
	tt := ui.NewTester(u.view, 1280, 800)
	defer tt.Close()
	tt.Advance(time.Second)
	u.newGroupHere()
	id := u.routes.group.Peek()
	if id == "" || u.snap.Peek().route(id).ID != "" {
		t.Fatalf("the new group %q: in the snapshot already, or not made", id)
	}
	tt.Advance(time.Second)
	u.cellTab().Set("")
	tt.Advance(time.Second)
	// The strategy's 直接连接, not the 直连 group's row in the list.
	b, ok := tt.AccessByRole(ui.RoleButton, "直接连接")
	if !ok {
		t.Fatalf("no 直接连接 among %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: b.Bounds.X + b.Bounds.W/2, Y: b.Bounds.Y + b.Bounds.H/2})
	tt.Advance(time.Second)
	if !u.policyNow(id).Direct {
		t.Errorf("直接连接 on the new group's tab left it going by a node: %+v", u.policyNow(id))
	}
}

// TestAppListArrivesWhileOpen: the rule editor's list of applications,
// opened before the listing came back, shows the applications once it
// does, with nothing typed or picked in between.
func TestAppListArrivesWhileOpen(t *testing.T) {
	withAppRules(t, true)
	u := routesFixture(t)
	u.selectGroup("ai")
	u.routes.svc.Set(routes.MineID("ai"))
	u.routes.kind.Set(routes.KindApp)
	u.routes.picker = appPicker{busy: true}
	tt := ui.NewTester(u.view, 1060, 2200)
	defer tt.Close()
	tt.Advance(time.Second)
	if err := tt.Click("选择应用"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !hasTextPart(tt, "正在列出运行中的应用") {
		t.Fatalf("no word that the list is on its way: %q", tt.Texts())
	}
	u.appsListed([]appChoice{{Name: "Zed.app", Bundle: "/Applications/Zed.app"}}, nil, nil)
	tt.Frame()
	if hasTextPart(tt, "正在列出运行中的应用") || !hasTextPart(tt, "Zed.app") {
		t.Errorf("the list came back, and the dropdown says %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// TestEscapeLeavesATextField: Escape in a text field with nothing to
// clear gives the focus up, as it did before the window's own Escape was
// always declared, and the next one is the window's.
func TestEscapeLeavesATextField(t *testing.T) {
	for _, sz := range [][2]float32{{1060, 760}, {390, 844}} {
		t.Run(fmt.Sprint(sz), func(t *testing.T) {
			u := fixtureUI()
			u.page.Set("activity")
			tt := ui.NewTester(u.view, sz[0], sz[1])
			defer tt.Close()
			tt.Advance(time.Second)
			if err := tt.Click("筛选连接"); err != nil {
				t.Fatal(err)
			}
			tt.Advance(time.Second)
			// The first Escape closes the list the click opened under the
			// field, empty as it is; the second is the field's.
			escape(tt)
			escape(tt)
			tt.Type("z")
			tt.Advance(time.Second)
			if u.act.q.Peek() != "" || u.closes != 0 || u.page.Peek() != "activity" {
				t.Fatalf("two Escapes in the empty field: typing still goes to it (q %q), closes %d, page %s", u.act.q.Peek(), u.closes, u.page.Peek())
			}
			escape(tt)
			if sz[0] > 600 && u.closes != 1 {
				t.Errorf("the next Escape: closes %d, want the window put away", u.closes)
			}
			if sz[0] < 600 && u.page.Peek() != "home" {
				t.Errorf("the next back on a phone: page %s, want 代理", u.page.Peek())
			}
			noUntracked(t, tt)
		})
	}
}

// TestFilterOffersFollowWords: the offers under 活动's filter are for the
// words as they are now: the row that searches for them names them all,
// and each kind of offer has its head once, as letters are added and
// taken away.
func TestFilterOffersFollowWords(t *testing.T) {
	u := fixtureUI()
	u.page.Set("activity")
	u.act.apply(actFixtureConns(), nil)
	tt := ui.NewTester(u.view, 1060, 760)
	defer tt.Close()
	tt.Advance(time.Second)
	if err := tt.Click("筛选连接"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	check := func(words string) {
		t.Helper()
		tt.Advance(time.Second)
		sugs := u.actSuggest(words)
		heads := map[string]int{}
		for _, x := range tt.Texts() {
			if x == "筛选为" || x == "按字段筛选" {
				heads[x]++
			}
		}
		want := map[string]int{}
		for _, sg := range sugs {
			switch sg.kind {
			case "val":
				want["筛选为"] = 1
			case "field":
				want["按字段筛选"] = 1
			}
		}
		if len(want) > 0 && !hasPart(tt, "“"+words+"”") {
			t.Errorf("%q typed: no row searching for it in %q", words, tt.Texts())
		}
		if heads["筛选为"] != want["筛选为"] || heads["按字段筛选"] != want["按字段筛选"] {
			t.Errorf("%q typed: heads %v, want %v, in %q", words, heads, want, tt.Texts())
		}
	}
	// d offers Claude first and Docker after it; do, Docker first: a row
	// kept from one to the other is first of its kind in one only.
	for _, words := range []string{"do", "co"} {
		typed := ""
		for _, r := range words {
			tt.Type(string(r))
			typed += string(r)
			check(typed)
		}
		for len(typed) > 0 {
			tt.Key(0, ui.KeyBackspace)
			typed = typed[:len(typed)-1]
			if typed != "" {
				check(typed)
			}
		}
		tt.Advance(time.Second)
	}
	noUntracked(t, tt)
}

// TestRefusedSwitchGoesBack: a switch the app did not turn (a failure, a
// refusal: here no app at all) shows what holds once the app says so
// again, not what the user asked for.
func TestRefusedSwitchGoesBack(t *testing.T) {
	again := func(u *UI) { u.editSnap(func(s *Snapshot) { s.Pending = []string{} }) }
	// mirror itself, which the board's LAN switch, the settings' switches
	// and choices and a device's route are made with: get worked out
	// again with the same answer takes the control back.
	t.Run("mirror", func(t *testing.T) {
		held, said := ui.NewSignal(false), ui.NewSignal(0)
		var asked []bool
		var m *ui.Signal[bool]
		tt := ui.NewTester(func() {
			m = mirror(func() bool { said.Get(); return held.Get() }, func(on bool) { asked = append(asked, on) })
		}, 100, 100)
		defer tt.Close()
		m.Set(true)
		tt.Frame()
		if len(asked) != 1 || !asked[0] {
			t.Fatalf("the user's turn asked %v", asked)
		}
		said.Set(1)
		tt.Frame()
		if m.Peek() || len(asked) != 1 {
			t.Errorf("refused, the control says %v and asked %v", m.Peek(), asked)
		}
	})
	t.Run("system proxy beside TUN", func(t *testing.T) {
		if onAndroid {
			t.Skip("no such row on Android")
		}
		u := fixtureUI()
		u.editSnap(func(s *Snapshot) { s.Settings = settings.Defaults.Clone() })
		tt := settingsOn(t, u, "TUN")
		defer tt.Close()
		if sw := turn(t, tt, "同时开系统代理"); !sw.Checked {
			t.Fatal("the click did not turn the switch")
		}
		again(u)
		tt.Advance(time.Second)
		if sw, _ := tt.AccessByRole(ui.RoleSwitch, "同时开系统代理"); sw.Checked {
			t.Error("neither is on, and the switch says both are")
		}
	})
}

// TestAgoFollowsTheClock: 「更新于 10 分钟前」 on a page left open goes on
// counting.
func TestAgoFollowsTheClock(t *testing.T) {
	defer func(now func() time.Time) { uiNow = now }(uiNow)
	u := providersUIFixture(t)
	tt := ui.NewTester(u.view, 1060, 760)
	defer tt.Close()
	tt.Advance(time.Second)
	if !hasPart(tt, "更新于 10 分钟前") {
		t.Fatalf("no 更新于 10 分钟前 in %q", tt.Texts())
	}
	later := uiNow().Add(5 * time.Minute)
	uiNow = func() time.Time { return later }
	tt.Advance(time.Minute)
	if hasPart(tt, "更新于 10 分钟前") || !hasPart(tt, "更新于 15 分钟前") {
		t.Errorf("five minutes on: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// TestMapLegendComesBack: in one column, with a cell opened, the window
// resized and the cell closed again, the map has its legend of routes
// back.
func TestMapLegendComesBack(t *testing.T) {
	u := fixtureUI()
	railTest = true // a tablet's width, beside the rail, not a phone's
	defer func() { railTest = false }()
	tt := ui.NewTester(u.view, 660, 1000)
	defer tt.Close()
	tt.Advance(time.Second)
	names := func() int {
		n := 0
		for _, x := range tt.Texts() {
			if x == "流媒体" {
				n++
			}
		}
		return n
	}
	before := names()
	u.home.x.Set("routes")
	tt.Advance(time.Second)
	tt.Resize(680, 1000)
	tt.Advance(time.Second)
	u.home.x.Set("")
	tt.Advance(time.Second)
	if after := names(); after != before {
		t.Errorf("流媒体 is named %d times on the board, %d after a cell was opened, the window resized and the cell closed", before, after)
	}
	noUntracked(t, tt)
}
