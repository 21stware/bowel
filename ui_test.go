package main

import (
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

// fixture is a realistic state for rendering the interface without a core.
func fixture() Snapshot {
	place := func(cc, city, flag string, lat, lon float64) *Place {
		return &Place{Country: cc, City: city, Flag: flag, Lat: lat, Lon: lon}
	}
	hk := place("HK", "香港", "🇭🇰", 22.3, 114.2)
	jp := place("JP", "东京", "🇯🇵", 35.7, 139.7)
	sg := place("SG", "新加坡", "🇸🇬", 1.3, 103.8)
	us := place("US", "洛杉矶", "🇺🇸", 34.05, -118.24)
	node := func(name, prov, typ string, delay int, pl *Place, src string) NodeView {
		h := []int{delay, delay + 8, delay - 5, delay + 3, delay, delay + 12, delay - 2, delay, delay + 4, delay - 6}
		if delay == 0 {
			h = []int{0, 0, 120, 0, 0}
		}
		return NodeView{Name: name + "​‹" + prov, Display: name, Provider: prov, Type: typ, UDP: true, Delay: delay, Tested: true, History: h,
			Where: Located{Place: pl, Source: src}}
	}
	nodes := []NodeView{
		node("香港 03 IPLC", "a", "Shadowsocks", 41, hk, "probe"),
		node("香港 02", "a", "Trojan", 64, hk, "probe"),
		node("香港 01", "b", "Trojan", 72, hk, "name"),
		node("东京 01", "a", "VMess", 118, jp, "probe"),
		node("东京 02", "a", "VMess", 0, jp, "name"),
		node("新加坡 01", "a", "Shadowsocks", 143, sg, "probe"),
		node("洛杉矶 VPS", "c", "Hysteria2", 168, us, "probe"),
		node("Relay-7 专线", "d", "VLESS", 212, nil, "unknown"),
	}
	return Snapshot{
		State: StateOK, Core: Core{State: "running", Version: "v1.19.33"}, Mode: "rule", RuleCount: 79,
		Takeover: Takeover{On: true, Port: 7899, System: Entry{Wanted: true, Status: "on"}, Tun: Entry{Status: "install"},
			Bypass: []string{"localhost", "127.0.0.1", "*.local", "192.168.0.0/16"}},
		Routes: []RouteView{
			{ID: "default", Name: "其他流量", Summary: "没命中任何规则的流量", Rules: 1, Auto: true, Node: nodes[0].Name, Share: .31},
			{ID: "ai", Name: "AI 服务", Summary: "OpenAI · Claude · Gemini · Perplexity 等", Rules: 26, Node: nodes[6].Name, Share: .08},
			{ID: "media", Name: "流媒体", Summary: "YouTube · Netflix · Spotify · Disney+ 等", Rules: 10, Node: nodes[5].Name, Share: .52},
			{ID: "dev", Name: "开发", Summary: "GitHub · npm · Docker · PyPI · Go 等", Rules: 24, Auto: true, Node: nodes[3].Name, Share: .04},
			{ID: "direct", Name: "直连", Summary: "国内网站 · 局域网", Rules: 4, Direct: true, Share: .05},
			{ID: "reject", Name: "拦截", Summary: "命中规则的连接会被拒绝", Direct: true, Reject: true},
		},
		Nodes: nodes,
		Exit:  &Exit{Node: nodes[0].Name, Where: nodes[0].Where},
		You:   &Located{Place: place("CN", "上海", "🇨🇳", 31.2, 121.5), Source: "probe"},
		Providers: []ProviderView{
			{ID: "a", Name: "机场 A", Kind: "subscription", Source: "https://sub.example-a.com/…", Enabled: true, AutoUpdate: 12, UpdatedAt: time.Now().Add(-10 * time.Minute), Usage: &Usage{Download: 31 << 30, Total: 100 << 30}, Nodes: 42},
			{ID: "b", Name: "机场 B", Kind: "subscription", Source: "https://b.example.net/…", Enabled: true, UpdatedAt: time.Now().Add(-72 * time.Hour), Usage: &Usage{Download: 188 << 30, Total: 200 << 30}, Nodes: 18, Warn: "quota"},
			{ID: "c", Name: "自建 · 洛杉矶 VPS", Kind: "link", Enabled: true, Nodes: 1},
			{ID: "d", Name: "朋友分享的专线", Kind: "link", Enabled: true, Nodes: 1},
		},
	}
}

func fixtureTick(i int) Tick {
	w := func(base float64, p float64) int64 { return int64(base * (1 + .5*sinf(float64(i)/p))) }
	t := Tick{ByRoute: map[string]int64{"default": w(4e5, 9), "ai": w(1e5, 4), "media": w(7.2e5, 13), "dev": w(6e4, 3), "direct": w(7e4, 6)}, Up: w(6e4, 5),
		Active: 58, TodayDown: 2310 << 20, TodayUp: 186 << 20, MonthDown: 48 << 30,
		Apps: []AppRate{{App: "Arc", Host: "youtube.com", Route: "media", Down: 1210000, Conns: 18}, {App: "Docker", Host: "docker.io", Route: "dev", Down: 210000, Conns: 6},
			{App: "Claude", Host: "api.anthropic.com", Route: "ai", Down: 84000, Conns: 4}, {App: "Slack", Host: "slack.com", Route: "default", Down: 12000, Conns: 3}},
		Events: []Event{{Time: time.Now(), Text: "Arc → googlevideo.com", Route: "media", Node: "新加坡 01"}, {Time: time.Now(), Text: "Claude → api.anthropic.com", Route: "ai", Node: "洛杉矶 VPS"},
			{Time: time.Now(), Text: "git → github.com:22", Route: "dev", Node: "东京 01"}, {Time: time.Now(), Text: "Arc → x.com", Route: "default", Failed: true}}}
	for _, v := range t.ByRoute {
		t.Down += v
	}
	return t
}

var fontsOnce sync.Once

func sinf(x float64) float64 { return float64(float32(x) - float32(int(x/6.283))*6.283) } // cheap wobble

// fixtureUI is a UI over the fixture, with no app behind it, in the
// app's own fonts.
func fixtureUI() *UI {
	fontsOnce.Do(registerFonts)
	u := newUI(nil)
	u.snap = fixture()
	for i := 0; i < 90; i++ {
		t := fixtureTick(i)
		u.tick = t
		u.home.pushTick(t)
	}
	return u
}

// shot saves the tester's frame when MOHO_SHOTS names a directory.
func shot(t *testing.T, tt *ui.Tester, name string) {
	dir := os.Getenv("MOHO_SHOTS")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

func TestHomeBoard(t *testing.T) {
	for _, dark := range []bool{false, true} {
		u := fixtureUI()
		tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{Dark: dark})
		suffix := map[bool]string{false: "", true: "-dark"}[dark]
		tt.Advance(time.Second)
		shot(t, tt, "home"+suffix)
		for _, id := range []string{"hero", "map", "routes", "apps", "events"} {
			u.home.x, u.home.sub = id, ""
			tt.Frame()
			tt.Advance(2 * time.Second)
			if dark && id != "hero" {
				continue
			}
			shot(t, tt, "x-"+id+suffix)
		}
		u.home.x, u.home.sub = "routes", "ai"
		tt.Frame()
		tt.Advance(2 * time.Second)
		shot(t, tt, "x-routes-ai"+suffix)
		u.home.x = ""
		u.snap.Takeover.On = false
		u.snap.State = StateOff
		tt.Frame()
		tt.Advance(2 * time.Second)
		shot(t, tt, "off"+suffix)
		if !tt.HasText("未接管") {
			t.Errorf("off board lacks its headline: %q", tt.Texts())
		}
	}
}

// Switching between expanded cells changes the hero's summary from a strip
// to a column. The direct exit's title keeps to one line throughout.
func TestDirectExitStaysOnOneLine(t *testing.T) {
	u := fixtureUI()
	u.snap.Mode = "direct"
	u.home.x = "routes"
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	u.home.x = "map"
	tt.Frame()
	for elapsed := time.Duration(0); elapsed < time.Second; elapsed += 16 * time.Millisecond {
		if r, ok := tt.Find("直接连接"); ok && r.H > 30 {
			t.Fatalf("the direct exit wraps at %v: %+v", elapsed, r)
		}
		tt.Advance(16 * time.Millisecond)
	}
}

// What the hero holds fits it at every height the window can have: the
// TUN row at its foot shows whole, under the modes, with a name too long
// for one line and in every skin.
func TestExitFitsItsCell(t *testing.T) {
	defer i18n.Set("zh")
	for _, id := range []string{"paper", "samaritan", "machine"} {
		for _, lang := range []string{"zh", "en"} {
			i18n.Set(lang)
			for _, name := range []string{"香港 03 IPLC", "US CN2-NTT Raksmart", "Origin-Hysteria2-443 Los Angeles Premium"} {
				for _, sz := range [][2]int{{960, 660}, {1060, 660}, {960, 700}, {960, 720}, {960, 740}, {1060, 760}, {1060, 800}, {1060, 840}} {
					u, dark := skinned(fixtureUI(), id)
					n := &u.snap.Nodes[0]
					n.Display = name
					n.Where.IP, n.Where.ASN, n.Where.Org = "203.0.113.7", 64500, "Example Networks"
					tt := ui.NewTesterWith(u.view, sz[0], sz[1], ui.TesterOptions{Dark: dark, Preferences: ui.Preferences{ReduceMotion: true}})
					tt.Advance(300 * time.Millisecond)
					at := fmt.Sprintf("%s, %s, %dx%d, %q", id, lang, sz[0], sz[1], name)

					_, rows := u.tracks("")
					board := float32(sz[1]) - 50 // under the title bar
					end := 50 + (board-2)*rows[0]/(rows[0]+rows[1]+rows[2])
					tun, ok := tt.Find("TUN")
					if !ok {
						t.Fatalf("%s: no TUN among %q", at, tt.Texts())
					}
					if tun.H < 12 || tun.Y+tun.H > end+.5 {
						t.Errorf("%s: TUN is at %.0f–%.0f in a cell that ends at %.0f", at, tun.Y, tun.Y+tun.H, end)
					}
					mode, ok := tt.Find(i18n.T("规则", "Rule"))
					if !ok {
						mode, ok = tt.Find(strings.ToUpper(i18n.T("规则", "Rule")))
					}
					if !ok || mode.Y+mode.H > tun.Y {
						t.Errorf("%s: the modes (%+v) run into TUN (%+v)", at, mode, tun)
					}
				}
			}
		}
	}
}

// Not taken over is the same board: nothing moves or goes away when the
// last way in is turned off, and the cells still open.
func TestBoardStaysWhenOff(t *testing.T) {
	u := fixtureUI()
	u.snap.Takeover.On, u.snap.State = false, StateOff
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(2 * time.Second)
	for _, s := range []string{"未接管", "规则", "全局", "直连", "TUN", "分组策略", "谁在用", "刚刚"} {
		if !tt.HasText(s) {
			t.Errorf("no %q on the board: %q", s, tt.Texts())
		}
	}
	if err := tt.Click("所有应用直接上网"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(2 * time.Second)
	if u.home.x != "hero" {
		t.Errorf("the hero did not open: %q", u.home.x)
	}
}

// Only the switch changes a way of taking over: a click on its name opens
// the cell, and a click on the switch stays on the board.
func TestEntrySwitches(t *testing.T) {
	u := fixtureUI()
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(2 * time.Second)
	for _, label := range []string{"接管", "使用 TUN"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		if u.home.x != "" {
			t.Fatalf("%s opened cell %q", label, u.home.x)
		}
	}
	if err := tt.Click("TUN"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(2 * time.Second)
	if u.home.x != "hero" {
		t.Errorf("the name opened %q", u.home.x)
	}
}

func TestHomeMidMorph(t *testing.T) {
	u := fixtureUI()
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	u.home.x = "hero"
	tt.Frame()
	tt.Advance(180 * time.Millisecond)
	shot(t, tt, "morph-180ms")
	tt.Advance(160 * time.Millisecond)
	shot(t, tt, "morph-340ms")
}

func TestPasteAnywhere(t *testing.T) {
	u := fixtureUI()
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	tt.SetClipboard("hello")
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Frame()
	if u.page != "home" {
		t.Fatalf("plain text switched the page to %q", u.page)
	}
	tt.SetClipboard(" trojan://pw@example.com:443#东京 \n")
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Frame()
	if u.page != "providers" || u.prov.input != "trojan://pw@example.com:443#东京" {
		t.Fatalf("page %q, input %q", u.page, u.prov.input)
	}
}

func TestHeader(t *testing.T) {
	u := fixtureUI()
	u.snap.State = StateDegraded
	u.snap.Issue = &Issue{Level: "warn", Text: "还没有节点，流量正在直连", Action: "providers", Label: "添加提供商"}
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	shot(t, tt, "header")
	tabs := []string{"代理", "活动", "提供商"}
	var prev ui.Rect
	for i, s := range tabs {
		r, ok := tt.Find(s)
		if !ok {
			t.Fatalf("no tab %q: %q", s, tt.Texts())
		}
		if r.Y > 50 || (i > 0 && r.X <= prev.X) {
			t.Errorf("tab %q at %+v", s, r)
		}
		prev = r
	}
	if prev.X > 400 {
		t.Errorf("tabs are not on the left: 提供商 at %+v", prev)
	}
	n, ok := tt.Find("还没有节点，流量正在直连")
	if !ok || n.Y > 50 || n.X <= prev.X {
		t.Errorf("the issue is not in the title bar's light after the tabs: %+v %v", n, ok)
	}
	// A tab switches the page in the same frame: no fade.
	if err := tt.Click("活动"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if u.page != "activity" || !tt.HasText("日志") || !tt.HasText("筛选连接") || tt.HasText("此刻速度") {
		t.Errorf("page %q after one frame: %q", u.page, tt.Texts())
	}
	// The issue's action is in the light's popover.
	if err := tt.Click("还没有节点，流量正在直连"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	popClick(t, tt, "添加提供商")
	tt.Frame()
	if u.page != "providers" {
		t.Errorf("the issue's action went to %q", u.page)
	}
	shot(t, tt, "header-providers")
}

// TestNoticeShortens: a long issue ends in "…" inside the title bar's
// light, which keeps its first action and how many more there are in
// view, never reaches the tabs, and leaves 设置 where it is with no issue,
// at every width the window can be (#262 in the group), with the update
// waiting or not.
func TestNoticeShortens(t *testing.T) {
	issues := []*Issue{
		{Level: "warn", Text: "其他流量：🇯🇵 [IPLC]AWS日本03 | 电信移动联通推荐 不可用，已换到 🇭🇰 香港 02", Action: "activity", Label: "查看"},
		{Level: "warn", Text: "其他流量：🇯🇵 [IPLC]AWS日本03 | 电信移动联通推荐 x2.0 不可用，已换到 🇭🇰 [IPLC]香港HKT 05 | 电信移动联通推荐 x1.5 | Netflix | Disney+", Action: "activity", Label: "查看"},
		{Level: "error", Text: "「其他流量」固定的 🇯🇵 [IPLC]AWS日本03 | 电信移动联通推荐 不通", Action: "fix:default", Label: "换节点"},
	}
	render := func(w int, is *Issue, up bool) *ui.Tester {
		u := fixtureUI()
		u.snap.State = StateDegraded
		u.snap.Issue = is
		if up {
			u.snap.Update = &UpdateView{Status: updateAvailable, Version: "9.9.9"}
		}
		tt := ui.NewTester(u.view, w, 760)
		tt.Advance(time.Second)
		return tt
	}
	for _, w := range []int{960, 1060, 1280} {
		for _, up := range []bool{false, true} {
			bare := render(w, nil, up)
			gear, ok := bare.Find("设置")
			if !ok {
				t.Fatalf("no 设置 at %v: %q", w, bare.Texts())
			}
			for i, is := range issues {
				tt := render(w, is, up)
				shot(t, tt, fmt.Sprintf("notice-%d-%d-%v", w, i, up))
				if g, _ := tt.Find("设置"); g != gear {
					t.Errorf("width %d, issue %d, update %v: 设置 moved from %+v to %+v", w, i, up, gear, g)
				}
				tabs, _ := tt.Find("提供商")
				b := statePillBounds(t, tt)
				if b.X < tabs.X+tabs.W || b.X+b.W > gear.X {
					t.Errorf("width %d, issue %d, update %v: the light %+v runs past the tabs (to %v) or 设置 (%v)", w, i, up, b, tabs.X+tabs.W, gear.X)
				}
				want := []string{is.Label}
				if up {
					want = append(want, "+1")
				}
				for _, s := range want {
					if r, ok := tt.Find(s); !ok || r.X+r.W > b.X+b.W || r.X < b.X {
						t.Errorf("width %d, issue %d, update %v: %q at %+v, outside the light %+v", w, i, up, s, r, b)
					}
				}
			}
		}
	}
}

// TestSharedPiecesKeepUp: the pieces shared between a cell's views, as
// the exit's name, go with the cell as it moves and get to their places
// as its box does, on the same curve, rather than chasing them.
func TestSharedPiecesKeepUp(t *testing.T) {
	for _, move := range []string{">routes", "routes>", "routes>apps", "hero>speed", ">apps", ">map", "map>"} {
		from, to, _ := strings.Cut(move, ">")
		u := fixtureUI()
		tt := ui.NewTester(u.view, 1060, 760)
		u.home.x = from
		tt.Frame()
		tt.Advance(2 * time.Second)

		type sample struct {
			at         time.Duration
			copy, here ui.Rect
		}
		var now time.Duration
		seen := map[string][]sample{}
		shareTrace = func(k string, cp, at ui.Rect) { seen[k] = append(seen[k], sample{now, cp, at}) }
		u.home.x = to
		tt.Frame()
		for now = 0; now < 600*time.Millisecond; now += 16 * time.Millisecond {
			tt.Advance(16 * time.Millisecond)
		}
		shareTrace = nil

		gap := func(s sample) float32 { return abs32(s.copy.X-s.here.X) + abs32(s.copy.Y-s.here.Y) }
		moved := 0
		for k, ss := range seen {
			var start float32
			for _, s := range ss {
				if s.copy.W > 0 && s.here.W > 0 {
					start = max(start, gap(s))
				}
			}
			if start < 8 {
				continue
			}
			moved++
			for _, s := range ss {
				// the cell's own box has 13% of its way left at 192 ms
				if s.at == 192*time.Millisecond && gap(s) > .16*start {
					t.Errorf("%s: %s has %.0f of %.0f px left at 192 ms", move, k, gap(s), start)
				}
				if s.at >= 512*time.Millisecond && gap(s) > 1 {
					t.Errorf("%s: %s is %.1f px off at %v", move, k, gap(s), s.at)
				}
			}
		}
		if moved == 0 {
			t.Errorf("%s: no shared piece moved", move)
		}
	}
}

// The expanded map pans as it is dragged, zooms as it is pinched or the
// wheel turns, keeps the place under the pointer where it is, and folds
// up on a click that doesn't drag.
func TestMapPanZoom(t *testing.T) {
	u := fixtureUI()
	tt := ui.NewTester(u.view, 1060, 760)
	u.home.x = "map"
	tt.Frame()
	tt.Advance(2 * time.Second)
	v := &u.home.mapView

	tt.Press(300, 300)
	for i := 1; i <= 10; i++ {
		tt.Move(300+float32(i)*12, 300+float32(i)*6)
	}
	tt.Release(420, 360)
	tt.Advance(100 * time.Millisecond)
	if u.home.x != "map" {
		t.Fatal("a drag folded the map up")
	}
	if v.dlon >= 0 || v.dlat <= 0 {
		t.Errorf("dragging right and down should show what is west and north: dlon %.1f dlat %.1f", v.dlon, v.dlat)
	}

	before := *v
	tt.Pinch(400, 300, 2)
	tt.Advance(100 * time.Millisecond)
	if v.zoom < 1.9 || v.zoom > 2.1 {
		t.Errorf("pinching by 2 zoomed to %.2f", v.zoom)
	}
	tt.Wheel(400, 300, 0, 200)
	tt.Advance(100 * time.Millisecond)
	if v.zoom >= 2 {
		t.Errorf("the wheel turned toward the user should zoom out: %.2f", v.zoom)
	}
	if *v == before {
		t.Error("nothing changed")
	}
	shot(t, tt, "x-map-zoomed")

	tt.ClickAt(400, 300)
	tt.Advance(time.Second)
	if u.home.x != "" {
		t.Error("a click on the map should fold it up")
	}
	if *v != (mapView{}) {
		t.Errorf("the view should reset once folded: %+v", *v)
	}
}

// On the expanded map, a node name too long for its route card ends in …
// inside the card, and the delay keeps one line at the card's right
// (#288: the name ran past the card and pushed "194 ms" onto two lines
// over its edge).
func TestMapCardLongName(t *testing.T) {
	const name = "新加坡 01 Hysteria2 IPv6 直连 · 家宽 · 0.5x 倍率 · 解锁 Netflix"
	u := fixtureUI()
	for i := range u.snap.Nodes {
		if u.snap.Nodes[i].Display == "新加坡 01" {
			u.snap.Nodes[i].Display = name
		}
	}
	const w, h = 1060, 760
	tt := ui.NewTester(u.view, w, h)
	u.home.x = "map"
	tt.Frame()
	tt.Advance(2 * time.Second)
	shot(t, tt, "x-map-long-name")
	// The cards are 270 wide, 18 from the right, with 10 of padding.
	right := float32(w - 18 - 10)
	var r, d ui.Rect
	var ok bool
	cardTrace = func(rid string, name, delay ui.Rect) {
		if rid == "media" {
			r, d, ok = name, delay, true
		}
	}
	tt.Frame()
	cardTrace = nil
	if !ok {
		t.Fatalf("no card for the long name: %q", tt.Texts())
	}
	if r.X+r.W > right {
		t.Errorf("the name ends at %v, past the card's padding at %v", r.X+r.W, right)
	}
	if d.X+d.W > right || d.Y < r.Y-10 || d.Y > r.Y+r.H+10 {
		t.Errorf("the delay at %+v is not beside the name at %+v within the card", d, r)
	}
	if d.H > 24 {
		t.Errorf("the delay takes %v DIPs of height: it broke onto two lines", d.H)
	}
}

// The world goes round: the land repeats east and west, and so do you,
// the routes and the places on it. A view panned a whole turn draws them
// where they were; however far it is dragged, the pan stays within half a
// turn; and zoomed out to the whole world in a wide window, each turn
// that shows draws them, every one on a land dot as the first is.
func TestMapGoesRound(t *testing.T) {
	u := fixtureUI()
	tt := ui.NewTester(u.view, 1060, 760)
	u.home.x = "map"
	tt.Frame()
	tt.Advance(2 * time.Second)
	v := &u.home.mapView
	var x, y, lx, ly float32
	var names []mapName
	var turns []float32
	youTrace = func(a, b, c, d float32) { x, y, lx, ly = a, b, c, d }
	mapTrace = func(_ ui.Rect, n []mapName) { names = slices.Clone(n) }
	turnsTrace = func(s []float32) { turns = slices.Clone(s) }
	defer func() { youTrace, mapTrace, turnsTrace = nil, nil, nil }()
	tt.Frame()
	x0, y0, names0 := x, y, names

	v.dlon += 360
	v.moved = true
	tt.Frame()
	if abs32(x-x0) > .5 || abs32(y-y0) > .5 {
		t.Errorf("a whole turn east: you at %.1f,%.1f, were at %.1f,%.1f", x, y, x0, y0)
	}
	if len(names) != len(names0) {
		t.Errorf("a whole turn east: %d names, were %d", len(names), len(names0))
	}

	// Dragged far west, many turns' worth.
	for i := 0; i < 40; i++ {
		tt.Press(200, 300)
		for j := 1; j <= 5; j++ {
			tt.Move(200+float32(j)*80, 300)
		}
		tt.Release(600, 300)
		tt.Advance(16 * time.Millisecond)
		if v.dlon < -180 || v.dlon > 180 {
			t.Fatalf("drag %d: the pan is %.1f°, past half a turn", i, v.dlon)
		}
	}
	if len(turns) == 0 {
		t.Fatal("no turn drawn")
	}

	// The whole world, in a window wide enough to show more than a turn of
	// it: the map zooms out until its width is the world's.
	tt.SetSize(2600, 700)
	tt.Advance(time.Second)
	for i := 0; i < 30; i++ {
		tt.Wheel(1200, 300, 0, 400)
		tt.Advance(16 * time.Millisecond)
	}
	// The routes dragged to the right edge: the turn west of them shows
	// at the left.
	tt.Press(900, 300)
	for j := 1; j <= 10; j++ {
		tt.Move(900+float32(j)*100, 300)
	}
	tt.Release(1900, 300)
	tt.Advance(16 * time.Millisecond)
	tt.Frame()
	if len(turns) < 2 {
		t.Errorf("zoomed out to the whole world, %d turn drawn: %v", len(turns), turns)
	}
	if x != lx || y != ly {
		t.Errorf("zoomed out: you at %.1f,%.1f but the land's dots go from %.1f,%.1f", x, y, lx, ly)
	}
	shot(t, tt, "x-map-round")
}

// As the map zooms, you go with it smoothly: one of the land's dots stays
// under you rather than sliding past (they were laid out from 0°, 0°,
// half a world away, so each step shifted them up to a pitch around
// you), and where you are not known you stay put in the view rather than
// ease after it.
func TestMapZoomKeepsYou(t *testing.T) {
	for _, known := range []bool{true, false} {
		u := fixtureUI()
		if !known {
			u.snap.You = nil
		}
		tt := ui.NewTester(u.view, 1060, 760)
		u.home.x = "map"
		tt.Frame()
		tt.Advance(2 * time.Second)
		var x, y, lx, ly float32
		youTrace = func(a, b, c, d float32) { x, y, lx, ly = a, b, c, d }
		tt.Frame()
		x0, y0 := x, y
		for i, s := range []float32{1.2, 1.2, 1.2, 1 / 1.2, 1 / 1.2} {
			tt.Pinch(300, 250, s)
			tt.Advance(16 * time.Millisecond)
			if known && (x != lx || y != ly) {
				t.Errorf("step %d: you at %.1f,%.1f but the land's dots go from %.1f,%.1f", i, x, y, lx, ly)
			}
			if !known && (abs32(x-x0) > .01 || abs32(y-y0) > .01) {
				t.Errorf("step %d: you, not known, moved from %.1f,%.1f to %.1f,%.1f", i, x0, y0, x, y)
			}
		}
		youTrace = nil
	}
}

// The names on the map cover neither one another nor a mark, 你 or the
// legend, and stay on it. An exit known only by its country is drawn at
// its main city, 美国 at 洛杉矶, which an exit there shares: one mark,
// both names. So do 香港 and 深圳, a few pixels apart, and two exits not
// located yet, which wait on one spot. A name beside the legend, or
// beside you in your own city, goes to another side of its mark.
func TestMapNamesKeepClear(t *testing.T) {
	pl := func(cc, city string, lat, lon float64) *Place {
		return &Place{Country: cc, City: city, Lat: lat, Lon: lon}
	}
	hz, tokyo := pl("CN", "杭州", 30.27, 120.15), pl("JP", "东京", 35.68, 139.69)
	cases := []struct {
		name  string
		you   *Place
		exits []*Place // nil: not located yet; then "unknown"
		want  []string
	}{
		{"美国 at 洛杉矶", hz, []*Place{pl("HK", "香港", 22.32, 114.17), pl("US", "洛杉矶", 34.05, -118.24), pl("JP", "日本", 35.68, 139.69), pl("US", "美国", 34.05, -118.24)},
			[]string{"香港", "洛杉矶", "日本", "美国"}},
		{"香港 by 深圳", hz, []*Place{pl("HK", "香港", 22.32, 114.17), pl("CN", "深圳", 22.54, 114.06), tokyo}, []string{"香港", "深圳", "东京"}},
		{"not located", hz, []*Place{nil, nil, tokyo}, []string{"定位中…", "位置未知", "东京"}},
		{"by the legend", pl("SG", "新加坡", 1.35, 103.82), []*Place{pl("GB", "伦敦", 51.51, -0.13), pl("NZ", "奥克兰", -36.85, 174.76)}, []string{"伦敦", "奥克兰"}},
		{"you in its city", tokyo, []*Place{pl("JP", "日本", 35.68, 139.69), pl("HK", "香港", 22.32, 114.17)}, []string{"日本", "香港"}},
	}
	for _, k := range cases {
		for _, skin := range []string{"paper", "machine", "samaritan"} {
			for _, size := range [][2]int{{1060, 760}, {1646, 1077}, {2400, 1300}} {
				u, dark := skinned(fixtureUI(), skin)
				s := &u.snap
				s.You = &Located{Place: k.you, Source: "probe"}
				s.Exit = nil
				s.Nodes = nil
				for i, x := range k.exits {
					src := "name"
					if x == nil {
						src = []string{"locating", "unknown"}[i%2]
					}
					s.Nodes = append(s.Nodes, NodeView{Name: itoa(i), Display: itoa(i), Where: Located{Place: x, Source: src}})
				}
				// Nine routes, as many as fill the legend's right side.
				s.Routes = []RouteView{{ID: "default", Name: "其他流量", Direct: true}}
				for i, n := range []string{"Netflix", "Self", "V.PS-JP-Yutoo-AnyTLS", "AI", "Apple", "Duolingo", "Global-Media", "Download", "Meta"} {
					s.Routes = append(s.Routes, RouteView{ID: "r" + itoa(i), Name: n, Node: s.Nodes[i%len(s.Nodes)].Name, Share: .1})
				}
				tt := ui.NewTesterWith(u.view, size[0], size[1], ui.TesterOptions{Dark: dark})
				tt.Advance(2 * time.Second)
				var box ui.Rect
				var names []mapName
				var rows []ui.Rect
				mapTrace = func(r ui.Rect, n []mapName) { box, names = r, slices.Clone(n) }
				legendTrace = func(r []ui.Rect) { rows = slices.Clone(r) }
				tt.Frame()
				mapTrace, legendTrace = nil, nil
				at := fmt.Sprintf("%s, %s, %dx%d", k.name, skin, size[0], size[1])
				shot(t, tt, "map-names-"+strings.ReplaceAll(at, ", ", "-"))
				for _, w := range k.want {
					if !slices.ContainsFunc(names, func(n mapName) bool { return strings.Contains(n.text, w) }) {
						t.Errorf("%s: no %s among %+v", at, w, names)
					}
				}
				var legend []ui.Rect
				for _, b := range rows {
					if inside(b, box) {
						legend = append(legend, b)
					}
				}
				if len(legend) != 9 {
					t.Fatalf("%s: %d of the legend's 9 rows on the map", at, len(legend))
				}
				for i, n := range names {
					if n.label.X < box.X || n.label.X+n.label.W > box.X+box.W {
						t.Errorf("%s: %s at %+v leaves the map %+v", at, n.text, n.label, box)
					}
					for j, o := range names {
						if j > i && meets(n.label, o.label) {
							t.Errorf("%s: %s %+v covers %s %+v", at, n.text, n.label, o.text, o.label)
						}
						if j != i && meets(n.label, o.mark) {
							t.Errorf("%s: %s %+v covers the mark of %s %+v", at, n.text, n.label, o.text, o.mark)
						}
					}
					for _, l := range legend {
						if meets(n.label, l) {
							t.Errorf("%s: %s %+v covers the legend's %+v", at, n.text, n.label, l)
						}
					}
				}
			}
		}
	}
}

// meets says whether a and b overlap by more than half a DIP each way.
func meets(a, b ui.Rect) bool {
	return min(a.X+a.W, b.X+b.W)-max(a.X, b.X) > .5 && min(a.Y+a.H, b.Y+b.H)-max(a.Y, b.Y) > .5
}

func inside(a, b ui.Rect) bool {
	return a.X >= b.X && a.Y >= b.Y && a.X+a.W <= b.X+b.W && a.Y+a.H <= b.Y+b.H
}

// Zooming keeps the place under the pointer where it is.
func TestMapZoomAt(t *testing.T) {
	fit := projection{lon0: 90, lon1: 150, lat0: -10, lat1: 50, span: .7}
	var v mapView
	v.pan(fit, 700, 500, 40, -30)
	where := func() (float64, float64) {
		pr := fit.view(v)
		fx, fy := 300/(700*.7), 200/500.0
		return pr.lon0 + fx*(pr.lon1-pr.lon0), pr.lat1 - fy*(pr.lat1-pr.lat0)
	}
	lon, lat := where()
	for _, s := range []float64{2, 1.5, .3, 4} {
		v.zoomAt(fit, 700, 500, 300, 200, s)
		if l2, a2 := where(); math.Abs(l2-lon) > 1e-6 || math.Abs(a2-lat) > 1e-6 {
			t.Fatalf("zooming by %v moved %.3f,%.3f to %.3f,%.3f", s, lon, lat, l2, a2)
		}
	}
}

// TestRegionMenus: the node picker's regions are menus with each region's
// nodes counted, 🇹🇼 (which the emoji font may not draw) among them: the
// range's 地区 in 自动最快, the list's filter in the others.
func TestRegionMenus(t *testing.T) {
	for _, dark := range []bool{false, true} {
		u := fixtureUI()
		u.snap.Settings = settings.Defaults.Clone()
		tw := &Place{Country: "TW", City: "台北", Flag: "🇹🇼", Lat: 25.03, Lon: 121.57}
		u.snap.Nodes = append(u.snap.Nodes, NodeView{Name: "台北 01​‹b", Display: "台北 01", Provider: "b", Type: "Trojan", Delay: 96, Tested: true, Where: Located{Place: tw, Source: "name"}})
		tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{Dark: dark})
		u.home.x, u.home.sub = "routes", "ai"
		tt.Frame()
		tt.Advance(2 * time.Second)
		if err := tt.Click("地区 全部"); err != nil {
			t.Fatalf("no 地区 menu: %v: %q", err, tt.Texts())
		}
		tt.Advance(time.Second)
		if m := tt.Menu(); !slices.Contains(m, "TW") || !slices.Contains(m, "调整常用地区…") {
			t.Errorf("the range's regions: %q", m)
		}
		if err := tt.ChooseMenuItem("TW"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		if q := u.policy("ai"); !slices.Equal(q.Regions, []string{"TW"}) {
			t.Errorf("range after choosing TW: %v", q.Regions)
		}

		u.setStrategy("ai", routes.ModeFixed)
		tt.Frame()
		tt.Advance(time.Second)
		if err := tt.Click("全部地区"); err != nil {
			t.Fatalf("no region filter: %v: %q", err, tt.Texts())
		}
		tt.Advance(time.Second)
		m := tt.Menu()
		if !slices.Contains(m, "🇹🇼 TW") || !slices.Contains(m, "未知") && !slices.Contains(m, "Unknown") {
			t.Errorf("the filter's regions: %q", m)
		}
		shot(t, tt, "region-menu"+map[bool]string{false: "", true: "-dark"}[dark])
		if err := tt.ChooseMenuItem("🇹🇼 TW"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		if u.home.region != "TW" || !tt.HasText("🇹🇼 TW") || !tt.HasText("台北 01") || tt.HasText("香港 02") {
			t.Errorf("filtered to TW: region %q, %q", u.home.region, tt.Texts())
		}
	}
}

// TestRouteCollapseTarget keeps the routes cell's × a real target, not
// just the glyph's few pixels, and Escape folding the cell from a group,
// as the list and the group show side by side.
func TestRouteCollapseTarget(t *testing.T) {
	u := fixtureUI()
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	u.home.x, u.home.sub = "routes", "ai"
	tt.Frame()
	tt.Advance(2 * time.Second)
	r, ok := tt.Find("收起")
	if !ok {
		t.Fatalf("no ×: %q", tt.Texts())
	}
	if r.W < 30 || r.H < 30 {
		t.Fatalf("× is %.0f×%.0f, want at least 30×30", r.W, r.H)
	}
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	shot(t, tt, "x-routes-ai-collapse-hover")
	tt.ClickAt(r.X+3, r.Y+r.H-3) // a corner, well off the glyph
	tt.Frame()
	if u.home.x != "" || u.home.sub != "" {
		t.Fatalf("after ×: x %q sub %q, want the board", u.home.x, u.home.sub)
	}

	// Off every control: a tooltip under the pointer takes the first Escape.
	tt.Move(1040, 740)
	tt.Advance(time.Second)
	u.home.x, u.home.sub = "routes", "ai"
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if u.home.x != "" {
		t.Fatalf("Escape in a group left x %q", u.home.x)
	}
}

// TestInactiveWindowFades: the main window's chosen tab is the accent
// while the window has the user's input, a gray with ink on it while
// another window has it, and the accent again when it comes back.
func TestInactiveWindowFades(t *testing.T) {
	for _, dark := range []bool{false, true} {
		u := fixtureUI()
		tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{Dark: dark})
		suffix := map[bool]string{false: "", true: "-dark"}[dark]
		tt.Advance(time.Second)
		r, ok := tt.Find("代理")
		if !ok {
			t.Fatalf("no 代理 tab among %q", tt.Texts())
		}
		tab := func() ui.Color {
			img := tt.Image()
			s := float32(img.Bounds().Dx()) / 1060
			c := img.RGBAAt(int((r.X-8)*s), int((r.Y+r.H/2)*s))
			return ui.RGBA(c.R, c.G, c.B, 1)
		}
		p := &lightPal
		if dark {
			p = &darkPal
		}
		near := func(a, b ui.Color) bool {
			d := func(x, y uint8) int { return max(int(x)-int(y), int(y)-int(x)) }
			return d(a.R, b.R)+d(a.G, b.G)+d(a.B, b.B) < 12
		}
		if c := tab(); !near(c, p.accent) {
			t.Errorf("dark %v: active tab %v, not the accent %v", dark, c, p.accent)
		}
		tt.SetWindowActive(false)
		gray := p.paper.Mix(p.ink, inactiveMix(p))
		if c := tab(); !near(c, gray) {
			t.Errorf("dark %v: inactive tab %v, not the gray %v", dark, c, gray)
		}
		shot(t, tt, "home-inactive"+suffix)
		tt.SetWindowActive(true)
		if c := tab(); !near(c, p.accent) {
			t.Errorf("dark %v: tab %v after coming back, not the accent %v", dark, c, p.accent)
		}
	}
}

// TestHomeBackInPlace: coming back to 代理 from another tab, in a window
// that isn't the size the window opens at, the board is in place on its
// first frame. It used to be laid out for 1060×686 on that frame and then
// moved to the window's size: a blank strip at the bottom and a bounce
// (issue 68).
func TestHomeBackInPlace(t *testing.T) {
	u := fixtureUI()
	tt := ui.NewTester(u.view, 1061, 800)
	labels := []string{"规则", "分组策略", "刚刚", "谁在用", "颜色 = 路由"}
	where := func() (out []ui.Rect) {
		t.Helper()
		for _, s := range labels {
			r, ok := tt.Find(s)
			if !ok {
				t.Fatalf("no %q: %q", s, tt.Texts())
			}
			out = append(out, r)
		}
		return out
	}
	tt.Frame()
	opened := where()
	tt.Advance(2 * time.Second)
	settled := where()
	if !slices.Equal(opened, settled) {
		t.Errorf("the board moved after the window opened:\n%v\n%v", opened, settled)
	}
	if low := settled[2]; low.Y < 800-736+500 {
		t.Fatalf("the board doesn't use the window's height: 刚刚 at %v", low)
	}
	u.page = "activity"
	tt.Frame()
	tt.Advance(time.Second)
	u.page = "home"
	tt.Frame()
	shot(t, tt, "home-back-first-frame")
	if back := where(); !slices.Equal(back, settled) {
		t.Errorf("back on 代理 the board is out of place on its first frame:\n%v\n%v", back, settled)
	}
}

// On the system proxy alone, an app that ignores it never reaches bowel,
// and the board has to say beside TUN's switch that TUN is what takes it.
// The word about the one authorization gives way: the card and the system's
// own prompt say that.
func TestBoardSaysWhatTunIsForBesideItsSwitch(t *testing.T) {
	const hint = "不认系统代理的应用要开它"
	u := fixtureUI() // the system proxy in use, TUN never authorized
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	if !tt.HasText(hint) {
		t.Errorf("system proxy alone: no %q on the board: %q", hint, tt.Texts())
	}

	u.snap.Takeover.Tun = Entry{Wanted: true, Status: "on"}
	tt.Frame()
	tt.Advance(time.Second)
	if tt.HasText(hint) {
		t.Errorf("TUN in use: the board still says %q", hint)
	}

	// Nothing taken over: the rows say where they stand, as before.
	u.snap.Takeover.Tun = Entry{Status: "install"}
	u.snap.Takeover.On, u.snap.State = false, StateOff
	tt.Frame()
	tt.Advance(2 * time.Second)
	if tt.HasText(hint) || !tt.HasText("未使用 · 首次需要授权") {
		t.Errorf("not taken over: TUN's row should say it needs authorizing once: %q", tt.Texts())
	}
}

// The card has the room to name one such app.
func TestTakeoverCardNamesAnAppThatIgnoresTheSystemProxy(t *testing.T) {
	u := fixtureUI()
	u.home.x = "hero"
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(2 * time.Second)
	if !tt.HasText("所有应用，包括不认系统代理的，比如 EA App") {
		t.Errorf("TUN's line in the card: %q", tt.Texts())
	}
}
