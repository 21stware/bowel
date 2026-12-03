package core

import (
	"net/netip"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/oboo/moho/internal/routes"
)

// dnsOf builds the config of in and returns its dns section.
func dnsOf(t *testing.T, in Input) map[string]any {
	t.Helper()
	out, err := BuildConfig(in)
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := yaml.Unmarshal(out, &cfg); err != nil {
		t.Fatal(err)
	}
	dns, _ := cfg["dns"].(map[string]any)
	return dns
}

// With the gateway on, the resolver answers the LAN on port 53, with fake
// IPs whatever the DNS mode chosen; without it, only TUN's own port.
func TestBuildConfigGateway(t *testing.T) {
	in := Input{Routes: routes.Template(), Mode: "rule", MixedPort: 7899, ProbePort: 7900, TestURL: "x", Tun: true}
	in.Options = DefaultOptions.Clone()
	in.DNSMode = "redir-host"

	dns := dnsOf(t, in)
	if dns["listen"] != "127.0.0.1:1053" || dns["enhanced-mode"] != "redir-host" {
		t.Fatalf("TUN alone: listen %v, mode %v", dns["listen"], dns["enhanced-mode"])
	}

	in.Gateway = true
	dns = dnsOf(t, in)
	if dns["enable"] != true || dns["listen"] != "0.0.0.0:53" || dns["enhanced-mode"] != "fake-ip" || dns["fake-ip-range"] == nil {
		t.Fatalf("gateway: %v", dns)
	}

	// The gateway needs TUN: without it, nothing listens on the LAN.
	in.Tun = false
	if dns := dnsOf(t, in); dns != nil && dns["listen"] != nil {
		t.Fatalf("gateway without TUN: %v", dns)
	}
	in.DNS = true
	if dns := dnsOf(t, in); dns["listen"] != nil || dns["enhanced-mode"] != "redir-host" {
		t.Fatalf("gateway without TUN, DNS on: %v", dns)
	}
}

// tunOf builds the config of in and returns its tun section.
func tunOf(t *testing.T, in Input) map[string]any {
	t.Helper()
	out, err := BuildConfig(in)
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := yaml.Unmarshal(out, &cfg); err != nil {
		t.Fatal(err)
	}
	tun, _ := cfg["tun"].(map[string]any)
	return tun
}

// Where the LAN's adapter can't forward without the core's own
// connections coming back into TUN (Windows), TUN takes only the fake IPs
// while the gateway is on; everywhere else, and without the gateway, it
// takes everything.
func TestBuildConfigGatewayFakeIPOnly(t *testing.T) {
	defer func(was bool) { gatewayFakeIPOnly = was }(gatewayFakeIPOnly)
	in := Input{Routes: routes.Template(), Mode: "rule", MixedPort: 7899, ProbePort: 7900, TestURL: "x", Tun: true, Gateway: true}
	in.Options = DefaultOptions.Clone()
	in.FakeIPRange = "198.19.0.1/16"

	gatewayFakeIPOnly = true
	got, _ := tunOf(t, in)["route-address"].([]any)
	if len(got) != 1 || got[0] != "198.19.0.0/16" {
		t.Fatalf("gateway, fake IPs only: route-address %v", got)
	}
	in.Gateway = false
	if ra, ok := tunOf(t, in)["route-address"]; ok {
		t.Fatalf("TUN alone: route-address %v", ra)
	}

	gatewayFakeIPOnly = false
	in.Gateway = true
	if ra, ok := tunOf(t, in)["route-address"]; ok {
		t.Fatalf("gateway where the adapter forwards apart: route-address %v", ra)
	}
}

func TestFakeIPPrefix(t *testing.T) {
	for in, want := range map[string]string{
		"198.18.0.1/16": "198.18.0.0/16",
		"28.0.0.1/8":    "28.0.0.0/8",
		"nonsense":      "198.18.0.0/16",
	} {
		if got := fakeIPPrefix(in); got != want {
			t.Errorf("fakeIPPrefix(%q) = %q, want %q", in, got, want)
		}
	}
}

// Where Internet Connection Sharing may hold 0.0.0.0:53 (Windows), the
// gateway's resolver listens on the LAN address, which takes the devices'
// queries first; with no address known, and elsewhere, on every address.
func TestGatewayDNSListen(t *testing.T) {
	defer func(was bool) { gatewayDNSOnLAN = was }(gatewayDNSOnLAN)
	in := Input{Routes: routes.Template(), Mode: "rule", MixedPort: 7899, ProbePort: 7900, TestURL: "x", Tun: true, Gateway: true}
	in.Options = DefaultOptions.Clone()
	in.GatewayAddr = netip.MustParseAddr("192.168.50.145")

	gatewayDNSOnLAN = true
	if got := dnsOf(t, in)["listen"]; got != "192.168.50.145:53" {
		t.Fatalf("on the LAN address: listen %v", got)
	}
	in.GatewayAddr = netip.Addr{}
	if got := dnsOf(t, in)["listen"]; got != "0.0.0.0:53" {
		t.Fatalf("no address known: listen %v", got)
	}
	gatewayDNSOnLAN = false
	in.GatewayAddr = netip.MustParseAddr("192.168.50.145")
	if got := dnsOf(t, in)["listen"]; got != "0.0.0.0:53" {
		t.Fatalf("on every address: listen %v", got)
	}
}
