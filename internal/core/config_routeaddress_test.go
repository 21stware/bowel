package core

import (
	"slices"
	"strings"
	"testing"

	"github.com/oboo/moho/internal/routes"
)

// routeInput is a TUN config to check what the core is told to take.
func routeInput() Input {
	in := Input{Routes: routes.Template(), Mode: "rule", MixedPort: 7899, ProbePort: 7900, TestURL: "x", Tun: true}
	in.Options = DefaultOptions.Clone()
	return in
}

// The user's typical allowlist: the fake-IP range, the public resolvers,
// and Telegram's networks.
var routeAddresses = []string{
	"28.0.0.0/8", "223.5.5.5/32", "119.29.29.29/32", "114.114.114.114/32",
	"91.108.4.0/22", "91.108.8.0/22", "91.108.12.0/22", "91.108.16.0/22", "91.108.56.0/22", "149.154.160.0/20",
}

// An empty allowlist leaves the key out; a filled one is written verbatim,
// alongside route-exclude-address rather than replacing it.
func TestBuildConfigTunRouteAddress(t *testing.T) {
	in := routeInput()
	if ra, ok := tunOf(t, in)["route-address"]; ok {
		t.Fatalf("empty route addresses: route-address %v", ra)
	}

	in.Options.TunRouteAddress = slices.Clone(routeAddresses)
	in.Dev.TunExclude = []string{"192.168.0.0/16"}
	tun := tunOf(t, in)
	if got := strs(tun["route-address"]); !slices.Equal(got, routeAddresses) {
		t.Errorf("route-address %v, want %v", got, routeAddresses)
	}
	if got := strs(tun["route-exclude-address"]); !slices.Equal(got, in.Dev.TunExclude) {
		t.Errorf("route-exclude-address %v, want %v", got, in.Dev.TunExclude)
	}
}

// The user's allowlist wins over the gateway's fake-IP-only fallback; with
// none given, that old Windows behaviour stays exactly as it was.
func TestBuildConfigTunRouteAddressGateway(t *testing.T) {
	defer func(was bool) { gatewayFakeIPOnly = was }(gatewayFakeIPOnly)
	gatewayFakeIPOnly = true
	in := routeInput()
	in.Gateway = true
	in.FakeIPRange = "198.19.0.1/16"
	if got := strs(tunOf(t, in)["route-address"]); !slices.Equal(got, []string{"198.19.0.0/16"}) {
		t.Fatalf("gateway default: route-address %v", got)
	}

	in.Options.TunRouteAddress = []string{"28.0.0.0/8"}
	if got := strs(tunOf(t, in)["route-address"]); !slices.Equal(got, in.Options.TunRouteAddress) {
		t.Errorf("gateway with an allowlist: route-address %v", got)
	}
}

// Entries must be networks: a domain or a bare address would be a silent
// mistake in the generated config. Clone must not share the new list.
func TestTunRouteAddressValidateAndClone(t *testing.T) {
	o := DefaultOptions.Clone()
	for _, p := range routeAddresses {
		o.TunRouteAddress = append(o.TunRouteAddress, p)
	}
	if err := o.Validate(); err != nil {
		t.Fatalf("valid route addresses: %v", err)
	}
	o.TunRouteAddress = []string{"telegram.example"}
	if err := o.Validate(); err == nil || !strings.Contains(err.Error(), "telegram.example") {
		t.Errorf("invalid route address: %v", err)
	}

	o.TunRouteAddress = []string{"28.0.0.0/8"}
	c := o.Clone()
	c.TunRouteAddress[0] = "149.154.160.0/20"
	if o.TunRouteAddress[0] != "28.0.0.0/8" {
		t.Errorf("Clone shares the route addresses: %v", o.TunRouteAddress)
	}
}
