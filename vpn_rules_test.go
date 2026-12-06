package main

import (
	"strings"
	"testing"

	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

// A rule for an app on the list of apps that skip Bowel: refused when
// new, marked when its app was put on the list after it. Only an app's
// rule, by its exact package; only where the list keeps apps out (Android).
func TestAppSkipsBowel(t *testing.T) {
	excluded := []string{"com.tencent.mm", "tv.danmaku.bili"}
	for _, tc := range []struct {
		r    routes.UserRule
		want bool
	}{
		{routes.UserRule{Kind: routes.KindApp, Value: "com.tencent.mm", Route: "ai"}, true},
		{routes.UserRule{Kind: routes.KindApp, Value: "com.tencent.mmx", Route: "ai"}, false},
		{routes.UserRule{Kind: routes.KindApp, Value: "com.android.chrome", Route: "ai"}, false},
		// Not an app's rule, though its value is the package.
		{routes.UserRule{Kind: routes.KindKeyword, Value: "com.tencent.mm", Route: "ai"}, false},
		{routes.UserRule{Kind: routes.KindSuffix, Value: "bilibili.com", Route: "ai"}, false},
	} {
		if got := appSkipsBowel(tc.r, excluded); got != tc.want {
			t.Errorf("%+v: %v, want %v", tc.r, got, tc.want)
		}
	}
	if appSkipsBowel(routes.UserRule{Kind: routes.KindApp, Value: "com.tencent.mm"}, nil) {
		t.Error("an empty list skips an app")
	}
	if err := skipsBowelErr("微信"); err == nil || !strings.Contains(err.Error(), "微信") || !strings.Contains(err.Error(), "不走 Bowel 的 App") {
		t.Errorf("refusal %v", err)
	}

	s := settings.Settings{VPNExcluded: excluded}
	was := vpnExcludes
	t.Cleanup(func() { vpnExcludes = was })
	vpnExcludes = false
	if excludedApps(s) != nil {
		t.Error("the list read where it keeps nothing out")
	}
	vpnExcludes = true
	if got := excludedApps(s); len(got) != 2 {
		t.Errorf("excludedApps = %q", got)
	}

	rules := []routes.UserRule{{Kind: routes.KindSuffix, Value: "qq.com", Route: "cn"}, {Kind: routes.KindApp, Value: "com.tencent.mm", Route: "ai"}}
	if route, ok := appRuleRoute(rules, "com.tencent.mm"); !ok || route != "ai" {
		t.Errorf("appRuleRoute = %q %v", route, ok)
	}
	if _, ok := appRuleRoute(rules, "qq.com"); ok {
		t.Error("a site's rule taken as an app's")
	}
}

// The app refuses such a rule however it comes (the rules page, Activity,
// MCP, the phone's page for a TV), and takes it once the app is off the
// list.
func TestAddRuleRefusesAppThatSkipsBowel(t *testing.T) {
	if !routes.AppRules {
		t.Skip("no app rules on this system")
	}
	was := vpnExcludes
	t.Cleanup(func() { vpnExcludes = was })
	vpnExcludes = true
	a, _ := routingApp(t, func(s *settings.Settings) { s.VPNExcluded = []string{"com.tencent.mm"} })
	route := a.routes()[0].ID
	r := routes.UserRule{Kind: routes.KindApp, Value: "com.tencent.mm", Route: route}
	if _, err := a.addRule(r); err == nil || !strings.Contains(err.Error(), "不走 Bowel") {
		t.Fatalf("added a rule for an app that skips Bowel: %v", err)
	}
	if appRules := func() int {
		n := 0
		for _, x := range a.settings.Get().Rules {
			if x.Kind == routes.KindApp {
				n++
			}
		}
		return n
	}; appRules() != 0 {
		t.Fatalf("rules %+v", a.settings.Get().Rules)
	}
	if err := a.updateSettings(func(s *settings.Settings) { s.VPNExcluded = nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := a.addRule(r); err != nil {
		t.Fatalf("refused once off the list: %v", err)
	}
}
