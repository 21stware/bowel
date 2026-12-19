package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/devnet"
	"github.com/oboo/moho/internal/mcp"
	"github.com/oboo/moho/internal/monitor"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/ruleset"
	"github.com/oboo/moho/internal/settings"
)

// The saved set takes a name that an earlier GeoSite list may take first.
func setAfterGeoSite(t *testing.T, a *App) (string, string) {
	t.Helper()
	const src = "https://example.org/sites.yaml"
	list, err := ruleset.Read(src, []byte("payload:\n  - '+.youtube.com'\n"))
	if err != nil {
		t.Fatal(err)
	}
	var group, set string
	if _, err := a.settings.Update(func(s *settings.Settings) {
		s.Mode, s.DevOff = "rule", true
		group = s.Routing.AddGroup(nil, "国外穿墙")
		set = s.Routing.AddRuleSet(nil, group, "GFW", src)
	}); err != nil {
		t.Fatal(err)
	}
	if err := a.ruleSets.Save(set, list); err != nil {
		t.Fatal(err)
	}
	return group, set
}

func TestTesterGeoSite(t *testing.T) {
	a, _, _ := mcpApp(t)
	group, set := setAfterGeoSite(t, a)
	u := fixtureUI()
	u.app = a
	u.editSnap(func(s *Snapshot) {
		s.Mode, s.Settings = "rule", a.settings.Get()
		s.RuleSets = a.ruleSetViews(s.Settings)
		s.Routes = append(s.Routes, RouteView{ID: group, Name: "国外穿墙", Node: s.Nodes[6].Name})
	})
	u.openRoutes("ai", "")
	tt := ui.NewTester(u.view, 1500, 800)
	tt.Advance(time.Second)
	const host = "www.youtube.com"
	typeInto(t, tt, "测试地址", host)
	unknown := func() {
		t.Helper()
		tt.Advance(time.Second)
		if !tt.HasText("取决于 GeoSite") || tt.HasText("取决于解析结果") {
			t.Error("expected an uncertain GeoSite result")
		}
	}
	unknown()
	shot(t, tt, "geosite-routes")
	if err := tt.Click("活动"); err != nil {
		t.Fatal(err)
	}
	unknown()
	hit := func(id, provider string) Conn {
		return a.convConn(monitor.Conn{ID: id, Host: host, Port: 443, Network: "tcp", Status: "active", App: "Browser", Rule: "GeoSite", Payload: "youtube", Chains: []string{"测试节点" + core.NodeSep + provider, "流媒体"}})
	}
	c := hit("one", "provider-a")
	if raw, err := json.Marshal(c); err != nil || strings.Contains(string(raw), "provider-a") {
		t.Error("the provider must stay private")
	}
	old := Conn{ID: "old", Host: host, Status: "closed", Network: "tcp", Port: 443, Route: group, Rule: "RuleSet", Payload: routes.RuleSetProvider(set)}
	u.act.apply([]Conn{old}, nil)
	unknown()
	// Two providers can have nodes with the very same display name.
	u.act.apply([]Conn{c, hit("two", "provider-b")}, nil)
	unknown()
	u.act.apply([]Conn{c, hit("two", "provider-a"), old}, nil)
	tt.Advance(time.Second)
	see, ok := tt.AccessByRole(ui.RoleButton, "查看 流媒体："+c.Node)
	if !ok {
		t.Fatal("missing the connection's group and node")
	}
	if strings.Count(see.Description, "上次活动") != 1 {
		t.Errorf("observed rule description: %q", see.Description)
	}
	tt.MoveTo(see.Bounds.Center())
	tt.Advance(time.Second)
	if !tt.HasText("上次 "+c.Node) || !tt.HasText("上次活动 / 流媒体 / YouTube / GeoSite(youtube)") {
		t.Error("missing the source and observed rule")
	}
	shot(t, tt, "geosite-activity")
	tt.ClickAt(see.Bounds.Center())
	tt.Advance(time.Second)
	if u.page.Peek() != "routes" || u.cellSub().Peek() != "media" || u.routes.svc.Peek() != "youtube" || u.cellTab().Peek() != "rules" {
		t.Error("did not open the observed service")
	}
	old.Status = "active"
	u.act.apply([]Conn{c, old}, nil)
	unknown()
	// Retype with the connection already present. Ignore other ports and
	// networks, but don't choose between different exits for the same target.
	u.routes.test.Set(host + ":443")
	old.Port = 80
	u.act.apply([]Conn{old, c}, nil)
	tt.Advance(time.Second)
	if _, ok := tt.AccessByRole(ui.RoleButton, "查看 流媒体："+c.Node); !ok {
		t.Error("a connection to another port hid the match")
	}
	u.routes.test.Set("udp " + host + ":443")
	unknown()
	c.Port = 22
	u.act.apply([]Conn{c}, nil)
	for _, prefix := range []string{"", "tcp ", "tcp:", "tcp/"} {
		u.routes.test.Set(prefix + "https://" + host + "/watch")
		unknown()
	}
	u.act.apply(nil, nil)
	unknown()
}

func TestExplainGeoSiteCandidate(t *testing.T) {
	a, _, run := cliApp(t)
	group, _ := setAfterGeoSite(t, a)
	const host = "www.youtube.com"
	out, err := callTool(t, a.mcpServer(), &mcp.Session{}, "explain", map[string]any{"target": host})
	note, _ := out["note"].(string)
	if err != nil || out["sure"] != false || out["reason"] != "geosite" || out["route"] != group || out["rule"] != "+.youtube.com" || !strings.Contains(note, "GeoSite") {
		t.Errorf("explain: %v %v", out, err)
	}
	code, text, _ := run("", "rules", "test", host)
	if code != 0 || !strings.Contains(text, "GeoSite") || !strings.Contains(text, group) {
		t.Errorf("rules test: %s", text)
	}
	code, raw, _ := run("", "rules", "test", host, "--json")
	var got map[string]any
	if code != 0 || json.Unmarshal([]byte(raw), &got) != nil || !reflect.DeepEqual(got, out) {
		t.Errorf("rules test --json: %s", raw)
	}
}

// The core promotes only the user's rules inside developer networks.
// With an exit lock it still tries the locked groups outside rule mode.
func TestTesterGeoSiteOrder(t *testing.T) {
	a, _, _ := mcpApp(t)
	for _, tc := range []struct {
		mode, host string
		lock, geo  bool
	}{
		{"rule", "git.corp", false, false},
		{"rule", "git.example.org", false, true},
		{"direct", "github.com", true, true},
		{"global", "github.com", true, true},
		{"direct", "github.com", false, false},
		{"global", "github.com", false, false},
	} {
		s, err := a.settings.Update(func(s *settings.Settings) {
			s.Mode, s.DevOff, s.Rules = tc.mode, false, nil
			s.Routing.SetLocked("media", tc.lock)
			s.Routing.SetLocked("dev", tc.lock)
			if tc.mode == "rule" {
				s.Rules = []routes.UserRule{{Kind: routes.KindDomain, Value: tc.host, Route: "dev"}}
			}
		})
		if err != nil {
			t.Fatal(err)
		}
		out, err := callTool(t, a.mcpServer(), &mcp.Session{}, "explain", map[string]any{"target": tc.host})
		if err != nil || out["sure"] != !tc.geo || (out["reason"] == "geosite") != tc.geo || tc.mode == "rule" && out["route"] != "dev" {
			t.Errorf("%+v: %v %v", tc, out, err)
		}
		u := fixtureUI()
		u.page.Set("activity")
		u.editSnap(func(snap *Snapshot) { snap.Mode, snap.Settings = tc.mode, s })
		u.routes.test.Set(tc.host)
		tt := ui.NewTester(u.view, 1500, 800)
		tt.Advance(time.Second)
		if tt.HasText("取决于 GeoSite") != tc.geo {
			t.Errorf("%+v: wrong prediction", tc)
		}
		if tc.lock {
			u.act.apply([]Conn{{ID: "one", Host: tc.host, Network: "tcp", Port: 443, Status: "active", Route: "dev", Rule: "DomainSuffix", Payload: tc.host, Node: "记录节点"}}, nil)
			tt.Advance(time.Second)
			if _, ok := tt.AccessByRole(ui.RoleButton, "查看 开发：记录节点"); !ok {
				t.Errorf("%+v: locked match lost", tc)
			}
		}
		tt.Close()
	}
}

// Only a resolving IP rule promoted ahead of the name can take it first.
func TestTesterGeoSitePromotedDNS(t *testing.T) {
	for _, tc := range []struct {
		ip            string
		resolve, sure bool
	}{
		{"10.42.0.0/16", true, false},
		{"10.42.0.0/16", false, true},
		{"93.184.0.0/16", true, true},
	} {
		s := settings.Settings{Mode: "rule", Rules: []routes.UserRule{
			{Kind: routes.KindIP, Value: tc.ip, Route: "ai", Resolve: tc.resolve},
			{Kind: routes.KindDomain, Value: "git.corp", Route: "dev"},
		}}
		got, _ := predictAddress(routes.Conn{Host: "git.corp"}, s, routes.Build(s.Routing, s.Rules), overlayOf(s, devnet.Env{}), nil)
		if got.Route != "dev" || got.Sure() != tc.sure || got.DependsOnGeoSite() {
			t.Errorf("%+v: %+v", tc, got)
		}
	}
}
