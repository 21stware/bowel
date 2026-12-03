package gateway

import (
	"net"
	"net/netip"
	"strconv"
	"testing"
)

// The system's table has the sockets this test binds, IPv4's and IPv6's,
// on their addresses, and none of them is TUN's core's.
func TestUDPListeners(t *testing.T) {
	c4, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer c4.Close()
	port := uint16(c4.LocalAddr().(*net.UDPAddr).Port)
	c6, err := net.ListenPacket("udp6", net.JoinHostPort("::", strconv.Itoa(int(port))))
	if err != nil {
		t.Skip("no IPv6:", err)
	}
	defer c6.Close()

	got := map[netip.Addr]bool{}
	for _, l := range udpListeners(port) {
		if l.Core {
			t.Errorf("%v counted as the core's", l.Addr)
		}
		got[l.Addr] = true
	}
	if !got[netip.MustParseAddr("127.0.0.1")] || !got[netip.IPv6Unspecified()] {
		t.Fatalf("port %d: %v", port, got)
	}
}
