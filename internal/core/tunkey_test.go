package core

import (
	"testing"

	"github.com/oboo/moho/internal/devnet"
	"github.com/oboo/moho/internal/routes"
)

// tunKeyOf is the key of the config Android's app would build for in: the
// device handed in as a descriptor.
func tunKeyOf(t *testing.T, in Input) string {
	t.Helper()
	defer func(fd int) { TunFD = fd }(TunFD)
	TunFD = 3
	b, err := BuildConfig(in)
	if err != nil {
		t.Fatal(err)
	}
	return TunKey(b)
}

func tunInput() Input {
	in := devInput("rule", devnet.Overlay{TunExclude: []string{"192.168.7.0/24"}})
	in.Tun = true
	return in
}

// A change mihomo reloads without touching its TUN listener keeps the key,
// so Android's core reloads it; one that makes mihomo open the listener
// anew (and with it close the VPN's descriptor) changes it, so the core
// starts anew on a fresh descriptor.
func TestTunKey(t *testing.T) {
	base := tunKeyOf(t, tunInput())
	if base == "" {
		t.Fatal("a config with TUN has no key")
	}
	same := map[string]func(*Input){
		"mode":      func(in *Input) { in.Mode = "global" },
		"lan":       func(in *Input) { in.AllowLan = true },
		"port":      func(in *Input) { in.MixedPort = 7777 },
		"log level": func(in *Input) { in.LogLevel = "debug" },
		"a rule": func(in *Input) {
			in.UserRules = append(in.UserRules, routes.UserRule{Kind: routes.KindSuffix, Value: "x.test", Route: routes.Default})
		},
		"test url":   func(in *Input) { in.TestURL = "http://y/" },
		"nameserver": func(in *Input) { in.Options.Nameservers = []string{"https://9.9.9.9/dns-query"} },
		"stack":      func(in *Input) { in.Options.TunStack = "system" }, // Android's is gvisor whatever the setting
	}
	for name, change := range same {
		in := tunInput()
		change(&in)
		if got := tunKeyOf(t, in); got != base {
			t.Errorf("%s changed the TUN's key:\n%s\nvs\n%s", name, got, base)
		}
	}
	renew := map[string]func(*Input){
		"fake-ip range":            func(in *Input) { in.Options.FakeIPRange = "28.0.0.1/8" },
		"endpoint-independent NAT": func(in *Input) { in.Options.EndpointIndependentNAT = !in.Options.EndpointIndependentNAT },
		"route-exclude-address":    func(in *Input) { in.Dev.TunExclude = []string{"192.168.7.0/24", "10.8.0.0/16"} },
		"no route-exclude-address": func(in *Input) { in.Dev.TunExclude = nil },
		"ipv6":                     func(in *Input) { in.Options.IPv6 = IPv6On },
	}
	for name, change := range renew {
		in := tunInput()
		change(&in)
		if got := tunKeyOf(t, in); got == base {
			t.Errorf("%s left the TUN's key as it was", name)
		}
	}
	in := tunInput()
	in.Tun = false
	if got := tunKeyOf(t, in); got != "" {
		t.Errorf("no TUN, key %q", got)
	}
}

// mihomo's defaults stand for what a config leaves out, and the order of a
// mapping is not a change.
func TestTunKeyDefaults(t *testing.T) {
	a := TunKey([]byte("ipv6: true\ndns: {fake-ip-range: 198.18.0.1/16}\ntun: {enable: true, mtu: 1500, stack: gvisor}\n"))
	b := TunKey([]byte("tun: {stack: gvisor, enable: true, mtu: 1500}\n"))
	if a != b || a == "" {
		t.Errorf("%q vs %q", a, b)
	}
	if k := TunKey([]byte("tun: {enable: false, mtu: 1500}\n")); k != "" {
		t.Errorf("TUN off, key %q", k)
	}
	if k := TunKey([]byte("tun: [")); k == "" || k == a {
		t.Errorf("unreadable: %q", k)
	}
}
