package main

import (
	"testing"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

// vpnConfig is the config Android's app builds, with or without the VPN.
func vpnConfig(t *testing.T, tun bool, change func(*core.Input)) []byte {
	t.Helper()
	defer func(fd int) { core.TunFD = fd }(core.TunFD)
	core.TunFD = 3
	in := core.Input{
		Routes: routes.Template(), Mode: "rule", MixedPort: 7899, LogLevel: "info", TestURL: "http://x/", ProbePort: 1,
		Options: core.DefaultOptions.Clone(), Tun: tun,
	}
	if change != nil {
		change(&in)
	}
	b, err := core.BuildConfig(in)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The core on the VPN starts anew for a config whose TUN differs, and one
// without it for a config with it, and the other way; anything else is a
// reload.
func TestRenewVPNCore(t *testing.T) {
	plain := vpnConfig(t, false, nil)
	vpn := vpnConfig(t, true, nil)
	none, onVPN := core.TunKey(plain), core.TunKey(vpn)
	cases := []struct {
		name    string
		started *string
		cfg     []byte
		want    bool
	}{
		{"plain, plain", &none, vpnConfig(t, false, func(in *core.Input) { in.Mode = "global" }), false},
		{"plain, VPN", &none, vpn, true},
		{"VPN, plain", &onVPN, plain, true},
		{"VPN, other mode", &onVPN, vpnConfig(t, true, func(in *core.Input) { in.Mode = "direct" }), false},
		{"VPN, LAN", &onVPN, vpnConfig(t, true, func(in *core.Input) { in.AllowLan = true }), false},
		{"VPN, fake-ip range", &onVPN, vpnConfig(t, true, func(in *core.Input) { in.Options.FakeIPRange = "28.0.0.1/8" }), true},
		{"VPN, endpoint-independent NAT", &onVPN, vpnConfig(t, true, func(in *core.Input) { in.Options.EndpointIndependentNAT = !in.Options.EndpointIndependentNAT }), true},
		{"VPN, route-exclude", &onVPN, vpnConfig(t, true, func(in *core.Input) { in.Dev.TunExclude = []string{"10.8.0.0/16"} }), true},
		{"not known", nil, plain, true},
	}
	for _, c := range cases {
		if got := renewVPNCore(c.started, c.cfg); got != c.want {
			t.Errorf("%s: renew = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestVPNEventAction(t *testing.T) {
	cases := []struct {
		ev                              string
		takeover, wanted, vpnUp, failed bool
		want                            string
	}{
		{"on", false, false, false, false, "takeover on"},
		{"on", true, true, true, false, ""},
		{"on", true, true, false, true, "apply"}, // the VPN's core failed: the tile tries again
		{"on", true, true, false, false, ""},     // starting: the app's own start brings it up
		{"off", true, true, true, false, "takeover off"},
		{"revoked", true, true, true, false, "takeover off"},
		{"off", false, false, true, false, "apply"}, // off already, yet the VPN's core runs
		{"revoked", false, false, true, false, "apply"},
		{"off", false, false, false, true, ""},
		{"mode:rule", true, true, true, false, ""},
	}
	for _, c := range cases {
		if got := vpnEventAction(c.ev, c.takeover, c.wanted, c.vpnUp, c.failed); got != c.want {
			t.Errorf("%s (takeover %v, wanted %v, up %v, failed %v) = %q, want %q", c.ev, c.takeover, c.wanted, c.vpnUp, c.failed, got, c.want)
		}
	}
}

// A config with the VPN that takeover went off since starts nothing and asks
// for nothing; any config other than the settings now make is applied again.
func TestVPNSpawnPlan(t *testing.T) {
	cases := []struct {
		cfgTun, wanted bool
		plan           string
		settle         bool
	}{
		{true, true, "vpn", false},
		{true, false, "stale", true},
		{false, true, "plain", true},
		{false, false, "plain", false},
	}
	for _, c := range cases {
		plan, settle := vpnSpawnPlan(c.cfgTun, c.wanted)
		if plan != c.plan || settle != c.settle {
			t.Errorf("config TUN %v, wanted %v: %s %v, want %s %v", c.cfgTun, c.wanted, plan, settle, c.plan, c.settle)
		}
	}
}

// The VPN refused, takeover is off and TUN stays the way it goes: the next
// tap on asks again, and nothing else does.
func TestVPNRefused(t *testing.T) {
	a, _, _ := mcpApp(t)
	if _, err := a.settings.Update(func(s *settings.Settings) { s.Paused, s.Tun, s.SystemProxy = false, true, false }); err != nil {
		t.Fatal(err)
	}
	s, err := a.vpnRefused()
	if err != nil {
		t.Fatal(err)
	}
	if a.takeoverOn(s) || !s.Tun || a.takeoverOn(a.settings.Get()) {
		t.Errorf("after a refusal: paused %v, tun %v", s.Paused, s.Tun)
	}
}
