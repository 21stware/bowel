//go:build !ios

package procinfo

import (
	"net/netip"

	"golang.org/x/sys/unix"
)

// listeners reads the kernel's list, which macOS 27 cuts down to this
// process's own sockets for some (see the package's comment).
func listeners(port uint16) []listener {
	b, err := unix.SysctlRaw("net.inet.tcp.pcblist_n")
	if err != nil {
		return nil
	}
	var out []listener
	_ = walk(b, func(at netip.AddrPort, peer uint16, pid int32) {
		if at.Port() == port && peer == 0 {
			out = append(out, listener{at, int(pid)})
		}
	})
	return out
}

func programPath(pid int) string { return pidPath(int32(pid)) }
