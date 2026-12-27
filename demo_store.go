package main

// The demo as the App Store's pictures show it: an iPhone's or an iPad's, with
// no core and no app behind it, in the interface's language, and no one
// else's names in it. store_demo.go opens it in the simulator, where
// scripts/store-shots.sh photographs it.

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

// storeScene is one of the App Store's pictures: the skin it is in, and what
// opens it, nil for the home page.
type storeScene struct {
	name string
	skin string
	dark bool
	open func(u *UI)
}

var storeScenes = []storeScene{
	{"1-home", "paper", false, nil},
	{"2-groups", "paper", false, func(u *UI) {
		if u.hasRoutesTab() {
			u.openRoutes("media", "")
		} else {
			u.phoneOpenCell("routes", "media")
		}
	}},
	{"3-activity", "paper", false, func(u *UI) { u.page.Set("activity") }},
	{"4-providers", "paper", false, func(u *UI) { u.page.Set("providers") }},
	{"5-dark", "obsidian", true, nil},
}

// storeUI is the interface over the demo, in skin.
func storeUI(skin string) *UI {
	u := siteUI()
	short := strings.NewReplacer(" IPLC", "")
	u.editSnap(func(s *Snapshot) {
		s.Settings = settings.Defaults.Clone()
		skinPick(&s.Settings, skin)
		s.You = &Located{Place: &Place{Country: "KR", City: "首尔", Flag: "🇰🇷", Lat: 37.57, Lon: 126.98}, Source: "probe"}
		s.Providers = s.Providers[:3]
		s.Providers[0].Usage.Expire = time.Now().Add(48 * 24 * time.Hour).Unix()
		b := &s.Providers[1]
		b.Usage, b.Warn, b.UpdatedAt = &Usage{Download: 62 << 30, Total: 200 << 30}, "", time.Now().Add(-3*time.Hour)
		s.Nodes = slices.Clone(s.Nodes[:7])
		s.Providers[0].Nodes, s.Providers[1].Nodes = 5, 1 // as many as are there
		slow := &s.Nodes[4]                               // the demo's one that times out
		slow.Delay, slow.History = 96, []int{96, 101, 94, 99, 96, 104, 95, 96, 98, 93}
		s.Settings.Routing.SetStrategy("ai", routes.ModeFixed, s.Nodes[6].Name)
		s.Settings.Routing.SetStrategy("media", routes.ModeFixed, s.Nodes[5].Name)
		replaceWords(s, short)
	})
	conns := storeConns()
	shotWords(&conns)
	replaceWords(&conns, short)
	u.act.apply(conns, nil)
	for i := range 90 {
		t := storeTick(i)
		shotWords(&t)
		replaceWords(&t, short)
		u.tick.Set(t)
		u.home.pushTick(t)
	}
	return u
}

// storeConns are connections as an iPhone knows them, of no app, to names
// kept for examples: a store's pictures show no one else's.
func storeConns() []Conn {
	out := make([]Conn, 0, len(storeSites))
	for i, s := range storeSites {
		c := Conn{ID: fmt.Sprintf("s%02d", i+1), Host: s.host, IP: fmt.Sprintf("203.0.113.%d", 10+i), Port: 443, Network: s.net,
			Rule: "DOMAIN-SUFFIX", Payload: routes.Site(s.host), Route: s.route, Node: s.node,
			Down: s.down, Up: s.down / 40, DownRate: s.rate, UpRate: s.rate / 20, Start: time.Now().Add(-s.age), Status: "active"}
		if s.route == routes.Default {
			c.Rule, c.Payload = "MATCH", ""
		}
		if c.Node == "" {
			c.Chain = []string{"DIRECT"}
		} else {
			c.Chain = []string{c.Node}
		}
		out = append(out, c)
	}
	return out
}

var storeSites = []struct {
	host, net, route, node string
	down, rate             int64
	age                    time.Duration
}{
	{"cdn.video.example", "tcp", "media", "新加坡 01", 117e6, 1.1e6, 61 * time.Second},
	{"registry.packages.example", "tcp", "dev", "东京 01", 398e6, 220e3, 40 * time.Second},
	{"meet.calls.example", "udp", "default", "香港 02", 14e6, 180e3, 22 * time.Minute},
	{"www.video.example", "tcp", "media", "新加坡 01", 50.6e6, 160e3, 3 * time.Minute},
	{"api.assistant.example", "tcp", "ai", "洛杉矶 VPS", 2.2e6, 84e3, 12 * time.Second},
	{"nas.home.example", "tcp", "direct", "", 5.8e6, 64e3, 6 * time.Minute},
	{"audio.music.example", "tcp", "media", "新加坡 01", 19e6, 41e3, 7 * time.Minute},
	{"chat.assistant.example", "tcp", "ai", "洛杉矶 VPS", 620e3, 22e3, 9 * time.Minute},
	{"push.team.example", "tcp", "default", "香港 03 IPLC", 430e3, 12e3, 2 * time.Hour},
	{"git.code.example", "tcp", "dev", "东京 01", 1.4e6, 9e3, 4 * time.Minute},
	{"www.news.example", "udp", "default", "香港 03 IPLC", 920e3, 3e3, 90 * time.Second},
	{"photos.cloud.example", "tcp", "default", "香港 02", 3.1e6, 2.2e3, 38 * time.Minute},
	{"printer.home.example", "tcp", "direct", "", 88e3, 900, 25 * time.Minute},
}

// storeNoted is when a note of the demo's says it was, for one of that time.
var storeNoted = func(t time.Time) time.Time { return t }

// storeTick is the demo's traffic at second i as an iPhone counts it: by
// site (tickApp, eventWords), to the same names as storeConns.
func storeTick(i int) Tick {
	// Two waves of their own for each group, so that it looks like use.
	w := func(base, p, q float64) int64 {
		x := float64(i)
		return int64(base * (1 + .45*math.Sin(x/p) + .22*math.Sin(x/q+p)))
	}
	t := fixtureTick(i)
	t.ByRoute = map[string]int64{"default": w(3.6e5, 9, 3.1), "ai": w(1.2e5, 5, 2.3), "media": w(1.2e6, 13, 4.7), "dev": w(2.2e5, 7, 2.9), "direct": w(7e4, 6, 2.1)}
	t.Down, t.Up, t.Failed, t.Active = 0, w(9e4, 5, 2.7), 0, len(storeSites)
	for _, v := range t.ByRoute {
		t.Down += v
	}
	sites := map[string]*AppRate{}
	t.Apps, t.Routes, t.Events = nil, map[string]RouteTick{}, nil
	for _, s := range storeSites {
		site := tickApp("", s.host)
		a := sites[site]
		if a == nil {
			a = &AppRate{App: site, Host: s.host, Route: s.route}
			sites[site] = a
		}
		a.Down, a.Up, a.Conns = a.Down+s.rate, a.Up+s.rate/20, a.Conns+1
		rt := t.Routes[s.route]
		rt.Conns++
		rt.Up += s.rate / 20
		t.Routes[s.route] = rt
		t.Events = append(t.Events, Event{Time: demoNow().Add(-time.Duration(3*len(t.Events)) * time.Second), Text: eventWords("", s.host), Route: s.route, Node: s.node})
	}
	for _, a := range sites {
		t.Apps = append(t.Apps, *a)
	}
	for i := range t.Notes {
		t.Notes[i].Time = storeNoted(t.Notes[i].Time)
	}
	t.Apps = topApps(t.Apps)
	for id, rt := range t.Routes {
		for _, a := range t.Apps {
			if a.Route == id {
				rt.Apps = append(rt.Apps, a)
			}
		}
		t.Routes[id] = rt
	}
	t.Notes = slices.DeleteFunc(slices.Clone(t.Notes), func(n Note) bool { return n.Kind == noteFail || n.Bad })
	for i, n := range t.Notes {
		if n.Kind == noteTakeover {
			t.Notes[i].Name = "tun"
		}
	}
	return t
}

// siteUI is fixtureUI with its groups, nodes and providers named in the
// interface's language, as the app and a person using it in that language
// would.
func siteUI() *UI {
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) {
		for i, r := range s.Routes {
			s.Routes[i].Name = routes.Title(routes.Route{ID: r.ID, Name: r.Name})
			s.Routes[i].Summary = routes.Describe(routes.Route{ID: r.ID, Summary: r.Summary})
		}
		shotWords(s)
	})
	t := u.tick.Peek()
	shotWords(&t)
	u.tick.Set(t)
	return u
}

// shotWords puts what the fixture says in Chinese in the interface's
// language, in every string under v, which is a pointer. Places keep their
// Chinese names: those are keys the app translates itself.
func shotWords(v any) {
	words := map[string][]string{
		"en": {"其他流量", "Other", "AI 服务", "AI", "流媒体", "Streaming", "开发", "Dev", "直连", "Direct", "默认", "Other",
			"香港", "Hong Kong", "东京", "Tokyo", "新加坡", "Singapore", "洛杉矶", "Los Angeles",
			"朋友分享的专线", "Shared by a friend", "Relay-7 专线", "Relay 7", "服务商", "Provider", "自建", "My own",
			"订阅下载失败：", "Couldn't download the subscription: ", "健康检查超时（连续第 3 次）", "health check timed out (3rd in a row)"},
		"zh-Hant": {"AI 服务", "AI 服務", "流媒体", "串流媒體", "开发", "開發", "直连", "直連", "默认", "預設",
			"东京", "東京", "洛杉矶", "洛杉磯", "朋友分享的专线", "朋友分享的專線", "专线", "專線", "服务商", "供應商",
			"订阅下载失败", "訂閱下載失敗", "健康检查超时（连续第 3 次）", "健康檢查逾時（連續第 3 次）"},
		"ja": {"其他流量", "その他", "AI 服务", "AI", "流媒体", "ストリーミング", "开发", "開発", "直连", "直接接続", "默认", "その他",
			"东京", "東京", "新加坡", "シンガポール", "洛杉矶", "ロサンゼルス", "朋友分享的专线", "友人の共有ノード", "专线", "専用線",
			"服务商", "プロバイダ", "自建", "自前", "订阅下载失败：", "サブスクリプションをダウンロードできません: ", "健康检查超时（连续第 3 次）", "ヘルスチェックがタイムアウト（3 回連続）"},
	}[i18n.Lang()]
	if words == nil {
		return
	}
	replaceWords(v, strings.NewReplacer(words...))
}

// replaceWords has rep replace in every string under v, which is a pointer,
// but a Place's.
func replaceWords(v any, rep *strings.Replacer) {
	var walk func(v reflect.Value)
	walk = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.Pointer, reflect.Interface:
			if !v.IsNil() && v.Type() != reflect.TypeFor[*Place]() {
				walk(v.Elem())
			}
		case reflect.Struct:
			for i := range v.NumField() {
				if v.Type().Field(i).IsExported() {
					walk(v.Field(i))
				}
			}
		case reflect.Slice, reflect.Array:
			for i := range v.Len() {
				walk(v.Index(i))
			}
		case reflect.String:
			if v.CanSet() {
				v.SetString(rep.Replace(v.String()))
			}
		}
	}
	walk(reflect.ValueOf(v))
}
