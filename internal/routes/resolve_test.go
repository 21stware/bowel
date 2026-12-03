package routes

import (
	"slices"
	"testing"
)

// TestPastedRuleKeepsResolve: a rule of addresses pasted as mihomo writes
// it resolves unless it says no-resolve; nothing else does.
func TestPastedRuleKeepsResolve(t *testing.T) {
	for _, c := range []struct {
		text string
		want bool
	}{
		{"GEOIP,CN,DIRECT", true},
		{"geoip,cn,DIRECT,No-Resolve", false},
		{"GEOIP,CN", true},
		{"IP-CIDR,10.0.0.0/8,DIRECT", true},
		{"IP-CIDR,10.0.0.0/8,DIRECT,no-resolve", false},
		{"geoip:cn", false},
		{"10.0.0.0/8", false},
		{"DOMAIN,example.com,DIRECT", false},
	} {
		r, err := ParseRule("", c.text, "direct")
		if err != nil {
			t.Fatalf("%s: %v", c.text, err)
		}
		if r.Resolve != c.want {
			t.Errorf("%s: Resolve %v, want %v", c.text, r.Resolve, c.want)
		}
	}
}

// TestResolveLines: a rule that resolves keeps its text, which tells rules
// apart, and is given to the core without no-resolve; a built-in's is set
// in the plan and goes when it is set back.
func TestResolveLines(t *testing.T) {
	users := []UserRule{
		{Kind: KindIP, Value: "10.0.0.0/8", Route: "direct", Resolve: true},
		{Kind: KindSuffix, Value: "example.com", Route: "direct", Resolve: true}, // not one of addresses: ignored
	}
	var p Plan
	p.SetResolve("cn", "GEOIP,CN,no-resolve", true)
	core := map[string]string{}
	for _, l := range Lines(Build(p, users), users) {
		core[l.Text] = l.Core()
	}
	for text, want := range map[string]string{
		"IP-CIDR,10.0.0.0/8,no-resolve": "IP-CIDR,10.0.0.0/8",
		"DOMAIN-SUFFIX,example.com":     "DOMAIN-SUFFIX,example.com",
		"GEOIP,CN,no-resolve":           "GEOIP,CN",
		"GEOIP,private,no-resolve":      "GEOIP,private,no-resolve",
	} {
		if got, ok := core[text]; !ok || got != want {
			t.Errorf("%s: core gets %q, want %q", text, got, want)
		}
	}
	all := Build(p, nil)
	sv, _ := FindRule(all, "GEOIP,CN,no-resolve")
	if i := slices.IndexFunc(sv.Rules, func(r Rule) bool { return r.Text == "GEOIP,CN,no-resolve" }); i < 0 || !sv.Rules[i].Resolve || !sv.Changed {
		t.Errorf("国内网站 doesn't show its rule resolving: %+v", sv)
	}
	p.SetResolve("cn", "GEOIP,CN,no-resolve", false)
	if len(p.Services) != 0 {
		t.Errorf("set back, the plan still keeps %+v", p.Services)
	}
}
