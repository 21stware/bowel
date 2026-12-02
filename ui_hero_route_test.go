package main

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/routes"
)

// TestHeroShowsChosenRoute: with a route group chosen for it, the hero is
// that group's: its name, its node in use, its share, and its expansion
// the group's own nodes and strategy.
func TestHeroShowsChosenRoute(t *testing.T) {
	u := fixtureUI()
	u.snap.Settings.HeroRoute = "ai"
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	shot(t, tt, "hero-route-ai")
	if got := u.heroRoute(); got != "ai" {
		t.Fatalf("hero shows %q", got)
	}
	for _, want := range []string{"AI 服务 的出口", "洛杉矶 VPS", "AI 服务 的流量从这里出去，约占 8%。"} {
		if !hasTextPart(tt, want) {
			t.Errorf("hero lacks %q: %q", want, tt.Texts())
		}
	}
	if hasTextPart(tt, "其他流量的出口") || hasTextPart(tt, "没命中规则的流量从这里出去") {
		t.Errorf("still the default route's: %q", tt.Texts())
	}

	u.home.x = "hero"
	tt.Frame()
	tt.Advance(2 * time.Second)
	shot(t, tt, "hero-route-ai-expanded")
	for _, want := range []string{"AI 服务 的出口", "洛杉矶 VPS", "服务和规则"} {
		if !hasTextPart(tt, want) {
			t.Errorf("expanded hero lacks %q: %q", want, tt.Texts())
		}
	}
}

// TestHeroDirectRoute: a group chosen for the hero that goes without a
// node says so, and offers to go by a node again.
func TestHeroDirectRoute(t *testing.T) {
	u := fixtureUI()
	i := slices.IndexFunc(u.snap.Routes, func(r RouteView) bool { return r.ID == "media" })
	u.snap.Routes[i].Direct, u.snap.Routes[i].Node = true, ""
	u.snap.Settings.HeroRoute = "media"
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	for _, want := range []string{"流媒体 的出口", "直接连接", "流媒体 的流量不经过节点，约占 52%。", "改为走节点"} {
		if !hasTextPart(tt, want) {
			t.Errorf("hero lacks %q: %q", want, tt.Texts())
		}
	}
}

// TestHeroRouteFallsBack: a group chosen for the hero that is gone, or
// that has no exit to choose, leaves the hero the default route's.
func TestHeroRouteFallsBack(t *testing.T) {
	for _, chosen := range []string{"", "g9", "direct", "reject"} {
		u := fixtureUI()
		u.snap.Settings.HeroRoute = chosen
		tt := ui.NewTester(u.view, 1060, 760)
		tt.Advance(time.Second)
		if got := u.heroRoute(); got != routes.Default {
			t.Errorf("%q: hero shows %q", chosen, got)
		}
		if !hasTextPart(tt, "其他流量的出口") || !hasTextPart(tt, "香港 03 IPLC") {
			t.Errorf("%q: not the default route's hero: %q", chosen, tt.Texts())
		}
	}
}

// TestHeroRoutePicker: the hero's title lists the groups it can show, and
// choosing one shows it from then on; choosing the default route clears
// the choice.
func TestHeroRoutePicker(t *testing.T) {
	u := fixtureUI()
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	if err := tt.Click("换一个路由组显示"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	shot(t, tt, "hero-route-menu")
	menu := tt.Menu()
	for _, want := range []string{"其他流量", "AI 服务", "流媒体", "开发"} {
		if !slices.Contains(menu, want) {
			t.Errorf("menu lacks %q: %q", want, menu)
		}
	}
	for _, not := range []string{"直连", "拦截"} {
		if slices.Contains(menu, not) {
			t.Errorf("menu offers %q: %q", not, menu)
		}
	}
	if err := tt.ChooseMenuItem("AI 服务"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if got := u.shownSettings().HeroRoute; got != "ai" {
		t.Fatalf("chose %q", got)
	}
	if !hasTextPart(tt, "AI 服务 的出口") {
		t.Errorf("hero after choosing: %q", tt.Texts())
	}

	if err := tt.Click("换一个路由组显示"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if err := tt.ChooseMenuItem("其他流量"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if got := u.shownSettings().HeroRoute; got != "" {
		t.Errorf("default route chosen as %q, want none", got)
	}
}

// TestFixOpensTheHeroItShows: a broken group's notice opens the hero when
// the hero shows that group, and the route list for the default route
// once the hero shows another.
func TestFixOpensTheHeroItShows(t *testing.T) {
	u := fixtureUI()
	u.page = "home"
	u.snap.Settings.HeroRoute = "ai"
	u.issueAction("fix:ai")
	if u.home.x != "hero" {
		t.Errorf("fix:ai: %q %q", u.home.x, u.home.sub)
	}
	u.issueAction("fix:default")
	if u.home.x != "routes" || u.home.sub != routes.Default {
		t.Errorf("fix:default: %q %q", u.home.x, u.home.sub)
	}
}
