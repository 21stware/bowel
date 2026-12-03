package gateway

import (
	"net/netip"
	"testing"
)

// Queries reach the core when it holds a socket that takes them and no
// other program holds one that takes them first.
func TestCoreTakesDNS(t *testing.T) {
	lan := netip.MustParseAddr("192.168.1.5")
	any4, any6 := netip.IPv4Unspecified(), netip.IPv6Unspecified()
	l := func(a netip.Addr, core bool) udpListener { return udpListener{Addr: a, Core: core} }
	for _, c := range []struct {
		name string
		ls   []udpListener
		want bool
	}{
		{"nothing bound", nil, false},
		{"core on ::", []udpListener{l(any6, true)}, true},
		{"core on 0.0.0.0", []udpListener{l(any4, true)}, true},
		{"core on the address", []udpListener{l(lan, true)}, true},
		{"another program alone", []udpListener{l(any4, false)}, false},
		{"ICS on 0.0.0.0 before the core on ::", []udpListener{l(any4, false), l(any6, true)}, false},
		{"the core on the address before ICS on 0.0.0.0", []udpListener{l(any4, false), l(lan, true)}, true},
		{"the core on 0.0.0.0 before another on ::", []udpListener{l(any6, false), l(any4, true)}, true},
		{"the core on another address", []udpListener{l(netip.MustParseAddr("10.0.0.2"), true)}, false},
		{"loopback only", []udpListener{l(netip.MustParseAddr("127.0.0.1"), true)}, false},
		{"IPv4 in IPv6", []udpListener{l(netip.AddrFrom16(lan.As16()), true)}, true},
	} {
		if got := coreTakesDNS(lan, c.ls); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
