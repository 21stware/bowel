package main

// Regression tests for the full-stack audit's fixes: explain must honour the
// proxy mode, a secret change must show in an agent's approval, and automatic
// DHCP must not start without a working gateway or beside another server.

import (
	"net/netip"
	"strings"
	"testing"

	"github.com/oboo/moho/internal/devnet"
	"github.com/oboo/moho/internal/mcp"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

func TestExplainHonoursDirectMode(t *testing.T) {
	a, _, _ := mcpApp(t)
	if _, err := a.settings.Update(func(s *settings.Settings) { s.Mode = "direct" }); err != nil {
		t.Fatal(err)
	}
	out, err := callTool(t, a.mcpServer(), &mcp.Session{}, "explain", map[string]any{"target": "api.openai.com"})
	if err != nil {
		t.Fatal(err)
	}
	if out["route"] != "direct" || out["sure"] != true {
		t.Errorf("direct mode explain = %v, want route direct", out)
	}
}

func TestExplainHonoursGlobalMode(t *testing.T) {
	a, _, _ := mcpApp(t)
	if _, err := a.settings.Update(func(s *settings.Settings) { s.Mode = "global" }); err != nil {
		t.Fatal(err)
	}
	out, err := callTool(t, a.mcpServer(), &mcp.Session{}, "explain", map[string]any{"target": "api.openai.com"})
	if err != nil {
		t.Fatal(err)
	}
	if out["route"] != routes.Default || out["sure"] != true {
		t.Errorf("global mode explain = %v, want route %s", out, routes.Default)
	}
}

// Under a Split DNS domain the address decides, in every mode: explain must
// name the tunnel and be sure of nothing, but for the names a rule before it
// takes and those a rule of the user's does.
func TestExplainUnderSplitDNS(t *testing.T) {
	a, _, _ := mcpApp(t)
	a.dev.mu.Lock()
	a.dev.env = devnet.Env{
		Tailscale: devnet.Tailscale{Installed: true, State: "Running", Iface: "utun4", Suffix: "tail.corp.example.com", MagicDNS: true,
			Subnets:  []netip.Prefix{netip.MustParsePrefix("10.1.0.0/16")},
			SplitDNS: []devnet.SplitDNS{{Domain: "corp.example.com", Servers: []string{"10.1.1.1"}}}},
		VPNs:      []devnet.Tunnel{{Iface: "utun5", Kind: "vpn", Prefixes: []netip.Prefix{netip.MustParsePrefix("10.8.0.0/16")}}},
		Resolvers: []devnet.Resolver{{Domain: "vpn.example.net", Servers: []string{"10.8.0.53"}, Iface: "utun5"}},
	}
	a.dev.mu.Unlock()
	explain := func(host string) map[string]any {
		t.Helper()
		out, err := callTool(t, a.mcpServer(), &mcp.Session{}, "explain", map[string]any{"target": host})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	for mode, route := range map[string]any{"rule": nil, "global": routes.Default, "direct": "direct"} {
		if _, err := a.settings.Update(func(s *settings.Settings) { s.Mode = mode }); err != nil {
			t.Fatal(err)
		}
		for host, by := range map[string]string{"git.corp.example.com": devnet.TailscaleOutbound, "wiki.vpn.example.net": "VPN-utun5"} {
			out := explain(host)
			if note, _ := out["note"].(string); out["sure"] != false || out["route"] != route || !strings.Contains(note, by) {
				t.Errorf("%s mode, %s: %v, want unsure, %s in the note and route %v otherwise", mode, host, out, by, route)
			}
		}
		if out := explain("mybox.tail.corp.example.com"); out["sure"] != true || out["leavesBy"] != devnet.TailscaleOutbound {
			t.Errorf("%s mode, a MagicDNS name: %v", mode, out)
		}
	}
	// Before the developer networks' rules goes only a rule of the user's
	// for the domain or a name under it.
	for value, sure := range map[string]bool{"git.corp.example.com": true, "example.com": false} {
		if _, err := a.settings.Update(func(s *settings.Settings) {
			s.Mode, s.Rules = "rule", []routes.UserRule{{Kind: routes.KindSuffix, Value: value, Route: routes.Default}}
		}); err != nil {
			t.Fatal(err)
		}
		if out := explain("git.corp.example.com"); out["sure"] != sure || out["userRule"] != true || out["route"] != routes.Default {
			t.Errorf("the user's rule for %s: %v, want sure %v", value, out, sure)
		}
	}
}

func TestSettingsDiffReportsSecretChange(t *testing.T) {
	a, _, _ := mcpApp(t)
	old := a.settings.Get()
	next := old.Clone()
	next.ExtSecret = "a-new-secret"
	next.Authentication = []string{"me:newpassword"}
	diff := a.settingsDiff(old, next)
	if len(diff) != 2 {
		t.Fatalf("secret changes hidden from the approval: %q", diff)
	}
	for _, line := range diff {
		if line == "" || strings.Contains(line, "a-new-secret") || strings.Contains(line, "newpassword") {
			t.Errorf("the diff leaked or blanked a secret: %q", line)
		}
	}
}

func TestGatewayAutoRefusedWithoutForwarding(t *testing.T) {
	a, _, f := autoApp(t)
	f.fwd = false
	err := a.setGatewayAuto(true)
	if err == nil && a.serving() {
		t.Error("automatic DHCP started while IP forwarding and DNS were not working")
	}
}

func TestGatewayAutoStopsBesideAnotherServer(t *testing.T) {
	a, l, f := autoApp(t)
	if err := a.setGatewayAuto(true); err != nil || !a.serving() {
		t.Fatalf("initial start: serving %v, error %v", a.serving(), err)
	}
	l.set(func(l *lanFake) { l.others = []netip.Addr{netip.MustParseAddr(f.net.Router)} })
	if _, err := a.checkDHCP(); err != nil {
		t.Fatal(err)
	}
	a.syncDHCP()
	if a.serving() {
		t.Error("kept handing out addresses beside another DHCP server")
	}
}
