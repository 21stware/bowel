package bridge

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// Sharing opens the core's mixed port to the LAN behind a password made for
// it, to private networks only; off, the phone has no such port at all.
func TestLanShare(t *testing.T) {
	was := canLan
	canLan = true
	defer func() { canLan = was }()
	x := testBridge(t)
	ctx := context.Background()

	if cfg := config(t, x); cfg["mixed-port"] != nil || cfg["allow-lan"] == true {
		t.Fatalf("off, yet mixed-port %v allow-lan %v", cfg["mixed-port"], cfg["allow-lan"])
	}

	if err := x.setLan(ctx, true); err != nil {
		t.Fatal(err)
	}
	s := x.set.Get()
	if len(s.Authentication) != 1 || !strings.HasPrefix(s.Authentication[0], lanUser+":") || len(s.Authentication[0]) != len(lanUser)+11 {
		t.Fatalf("login = %q", s.Authentication)
	}
	if !slices.Equal(s.LanAllowedIPs, lanPrivate) {
		t.Fatalf("allowed = %v", s.LanAllowedIPs)
	}
	cfg := config(t, x)
	if cfg["mixed-port"] != s.MixedPort || cfg["allow-lan"] != true {
		t.Fatalf("on, yet mixed-port %v allow-lan %v", cfg["mixed-port"], cfg["allow-lan"])
	}
	auth, _ := json.Marshal(cfg["authentication"])
	ips, _ := json.Marshal(cfg["lan-allowed-ips"])
	if !strings.Contains(string(auth), s.Authentication[0]) || string(ips) != mustJSON(lanPrivate) || cfg["skip-auth-prefixes"] != nil {
		t.Fatalf("authentication %s, allowed %s, skip-auth %v", auth, ips, cfg["skip-auth-prefixes"])
	}
	// The core's own listeners keep their own password, not the LAN's.
	for _, l := range cfg["listeners"].([]any) {
		users, _ := json.Marshal(l.(map[string]any)["users"])
		if strings.Contains(string(users), s.Authentication[0][len(lanUser)+1:]) {
			t.Fatalf("a listener took the LAN's password: %v", l)
		}
	}

	// Again: the login and the networks the user set stay.
	old := s.Authentication[0]
	if err := x.setLan(ctx, false); err != nil {
		t.Fatal(err)
	}
	if err := x.setSettings(ctx, json.RawMessage(`{"lanAllowedIps":["192.168.43.0/24"]}`)); err != nil {
		t.Fatal(err)
	}
	if err := x.setLan(ctx, true); err != nil {
		t.Fatal(err)
	}
	if s := x.set.Get(); s.Authentication[0] != old || !slices.Equal(s.LanAllowedIPs, []string{"192.168.43.0/24"}) {
		t.Fatalf("turned on again: %v %v", s.Authentication, s.LanAllowedIPs)
	}
	if err := x.renewLan(ctx); err != nil {
		t.Fatal(err)
	}
	if now := x.set.Get().Authentication[0]; now == old || !strings.HasPrefix(now, lanUser+":") {
		t.Fatalf("renewed: %q (was %q)", now, old)
	}

	for _, p := range []int{80, probePort, selfPort, 70000} {
		if err := x.setSettings(ctx, json.RawMessage(`{"mixedPort":`+itoa(p)+`}`)); err == nil {
			t.Errorf("port %d taken", p)
		}
	}
	if err := x.setSettings(ctx, json.RawMessage(`{"mixedPort":7890}`)); err != nil || x.set.Get().MixedPort != 7890 {
		t.Errorf("port 7890: %v", err)
	}
}

// Where sharing isn't offered (iOS), turning it on does nothing.
func TestLanShareElsewhere(t *testing.T) {
	was := canLan
	canLan = false
	defer func() { canLan = was }()
	x := testBridge(t)
	if err := x.setLan(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if s := x.set.Get(); s.AllowLan {
		t.Fatal("turned on")
	}
	if cfg := config(t, x); cfg["mixed-port"] != nil {
		t.Fatalf("mixed-port %v", cfg["mixed-port"])
	}
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}
