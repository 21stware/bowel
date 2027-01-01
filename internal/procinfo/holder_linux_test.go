//go:build !android

package procinfo

import (
	"net/netip"
	"testing"
)

// The addresses are as a little-endian machine writes them.
func TestParseProcNet(t *testing.T) {
	const s = `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 0100007F:1F90 00000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 111 1 0 100 0 0 10 0
   1: 0100007F:1F90 0100007F:C350 01 00000000:00000000 00:00000000 00000000  1000        0 222 1 0 20 4 30 10 -1
   2: 00000000:0016 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 333 1 0 100 0 0 10 0
   3: 00000000000000000000000001000000:1F90 00000000000000000000000000000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 444 1 0 100 0 0 10 0
`
	found := map[string]netip.AddrPort{}
	parseProcNet(s, 8080, found)
	if len(found) != 2 || found["111"] != netip.MustParseAddrPort("127.0.0.1:8080") || found["444"] != netip.MustParseAddrPort("[::1]:8080") {
		t.Errorf("%v", found)
	}
}
