//go:build !android

package procinfo

import (
	"encoding/binary"
	"encoding/hex"
	"net/netip"
	"os"
	"strconv"
	"strings"
)

// listeners reads /proc/net/tcp and tcp6 for the sockets, then looks for
// the processes that have them open. Those of another user don't show it.
func listeners(port uint16) []listener {
	found := map[string]netip.AddrPort{} // by inode
	for _, f := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		if b, err := os.ReadFile(f); err == nil {
			parseProcNet(string(b), port, found)
		}
	}
	if len(found) == 0 {
		return nil
	}
	procs, _ := os.ReadDir("/proc")
	var out []listener
	for _, p := range procs {
		pid, err := strconv.Atoi(p.Name())
		if err != nil {
			continue
		}
		dir := "/proc/" + p.Name() + "/fd/"
		fds, _ := os.ReadDir(dir)
		for _, fd := range fds {
			to, _ := os.Readlink(dir + fd.Name())
			inode, ok := strings.CutPrefix(to, "socket:[")
			if !ok {
				continue
			}
			if at, ok := found[strings.TrimSuffix(inode, "]")]; ok {
				out = append(out, listener{at, pid})
			}
		}
	}
	return out
}

// parseProcNet adds to found the sockets of a /proc/net/tcp that listen on
// port. A line has its number, the local address, the other end's, the
// state (0A is listening), and the inode as the tenth field.
func parseProcNet(s string, port uint16, found map[string]netip.AddrPort) {
	for line := range strings.Lines(s) {
		f := strings.Fields(line)
		if len(f) < 10 || f[3] != "0A" || f[9] == "0" {
			continue
		}
		addr, p, _ := strings.Cut(f[1], ":")
		n, err := strconv.ParseUint(p, 16, 16)
		if err != nil || uint16(n) != port {
			continue
		}
		b, err := hex.DecodeString(addr)
		if err != nil || len(b)%4 != 0 {
			continue
		}
		// Each word of it is written as a number of this machine's.
		for i := 0; i < len(b); i += 4 {
			binary.NativeEndian.PutUint32(b[i:], binary.BigEndian.Uint32(b[i:]))
		}
		if a, ok := netip.AddrFromSlice(b); ok {
			found[f[9]] = netip.AddrPortFrom(a, port)
		}
	}
}

func programPath(pid int) string {
	exe, err := os.Readlink("/proc/" + strconv.Itoa(pid) + "/exe")
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(exe, " (deleted)")
}
