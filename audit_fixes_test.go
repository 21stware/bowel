package main

// Regression tests for the full-stack audit's fixes: explain must honour the
// proxy mode, a secret change must show in an agent's approval, and automatic
// DHCP must not start without a working gateway or beside another server.

import (
	"net/netip"
	"strings"
	"testing"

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
