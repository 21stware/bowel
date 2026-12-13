package main

// The demo state: the interface over a realistic snapshot with no core
// behind it. The tests draw it, the website's screenshots are of it, and
// bowel skin render --surface app shows a pack wearing it (skin_cli.go).

import (
	"sync"
	"time"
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
			{ID: "a", Name: "服务商 A", Kind: "subscription", Source: "https://sub.example-a.com/…", Enabled: true, AutoUpdate: 12, AutoUpdateMinutes: 720, UpdatedAt: demoNow().Add(-10 * time.Minute), Usage: &Usage{Download: 31 << 30, Total: 100 << 30}, Nodes: 42},
			{ID: "b", Name: "服务商 B", Kind: "subscription", Source: "https://b.example.net/…", Enabled: true, UpdatedAt: demoNow().Add(-72 * time.Hour), Usage: &Usage{Download: 188 << 30, Total: 200 << 30}, Nodes: 18, Warn: "quota"},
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
		Events: []Event{{Time: demoNow(), Text: "Arc → googlevideo.com", Route: "media", Node: "新加坡 01"}, {Time: demoNow(), Text: "Claude → api.anthropic.com", Route: "ai", Node: "洛杉矶 VPS"},
			{Time: demoNow(), Text: "git → github.com:22", Route: "dev", Node: "东京 01"}, {Time: demoNow(), Text: "Arc → x.com", Route: "default", Failed: true}}}
	for _, v := range t.ByRoute {
		t.Down += v
	}
	t.Failed, t.Blocked = 1, 1284
	t.Routes = map[string]RouteTick{
		"media": {Conns: 21, Up: t.Up / 3, Apps: t.Apps[:1]}, "dev": {Conns: 6, Up: t.Up / 6, Apps: t.Apps[1:2]},
		"ai": {Conns: 9, Up: t.Up / 6, Apps: t.Apps[2:3]}, "default": {Conns: 14, Up: t.Up / 6, Failed: 1, Apps: t.Apps[3:4]},
		"direct": {Conns: 8, Up: t.Up / 6},
	}
	ago := func(d time.Duration) time.Time { return demoNow().Add(-d) }
	t.Notes = []Note{
		{Time: ago(20 * time.Second), Kind: noteFail, Route: "default", Name: "x.com", From: "Arc", Bad: true},
		{Time: ago(2 * time.Minute), Kind: noteSwitch, Route: "media", Name: "新加坡 01", From: "香港 03"},
		{Time: ago(6 * time.Minute), Kind: noteSwitch, Route: "dev", Name: "东京 01", From: "东京 02", Bad: true},
		{Time: ago(11 * time.Minute), Kind: noteProvider, Name: "服务商 A", Added: 2, Removed: 1},
		{Time: ago(14 * time.Minute), Kind: noteTakeover, Name: "sys", On: true},
	}
	return t
}

// demoNow is the moment the demo's times are relative to: the wall clock,
// or a fixed instant while bowel skin render draws a cover, so the same
// pack gives the same bytes.
var demoNow = time.Now

var fontsOnce sync.Once

func sinf(x float64) float64 { return float64(float32(x) - float32(int(x/6.283))*6.283) } // cheap wobble

// fixtureUI is a UI over the fixture, with no app behind it, in the
// app's own fonts.
func fixtureUI() *UI {
	fontsOnce.Do(registerFonts)
	u := newUI(nil)
	u.snap.Set(fixture())
	for i := 0; i < 90; i++ {
		t := fixtureTick(i)
		u.tick.Set(t)
		u.home.pushTick(t)
	}
	return u
}
