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
