package gateway

import (
	"encoding/binary"
	"net/netip"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/oboo/moho/internal/tun"
)

var procGetExtendedUdpTable = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedUdpTable")

const udpTableOwnerPID = 1 // UDP_TABLE_OWNER_PID

// udpListeners are the sockets bound to port, IPv4's and IPv6's, each
// marked with whether TUN's core holds it: the process is the copy of
// the core TUN runs, whose path this user's processes may read although
// it runs elevated. A process whose path can't be read (a service's) is
// not the core.
func udpListeners(port uint16) []udpListener {
	core := tun.Path("", "mihomo.exe")
	isCore := map[uint32]bool{}
	coreOf := func(pid uint32) bool {
		v, ok := isCore[pid]
		if !ok {
			v = strings.EqualFold(processImage(pid), core)
			isCore[pid] = v
		}
		return v
	}
	var out []udpListener
	for _, row := range udpTable(windows.AF_INET) {
		if row.port == port {
			out = append(out, udpListener{Addr: row.addr, Core: coreOf(row.pid)})
		}
	}
	for _, row := range udpTable(windows.AF_INET6) {
		if row.port == port {
			out = append(out, udpListener{Addr: row.addr, Core: coreOf(row.pid)})
		}
	}
	return out
}

type udpRow struct {
	addr netip.Addr
	port uint16
	pid  uint32
}

// udpTable reads the system's table of UDP sockets for family, with their
// processes.
func udpTable(family uint32) []udpRow {
	size := uint32(16 << 10)
	var buf []byte
	for range 4 {
		buf = make([]byte, size)
		r, _, _ := procGetExtendedUdpTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0,
			uintptr(family), udpTableOwnerPID, 0)
		if r == 0 {
			return parseUDPTable(buf[:size], family)
		}
		if windows.Errno(r) != windows.ERROR_INSUFFICIENT_BUFFER {
			return nil
		}
	}
	return nil
}

// parseUDPTable reads MIB_UDPTABLE_OWNER_PID (12-byte rows: address,
// port, process) or MIB_UDP6TABLE_OWNER_PID (28-byte rows: address,
// scope, port, process). Ports are in network order in the low two bytes
// of their field, addresses in network order.
func parseUDPTable(b []byte, family uint32) []udpRow {
	if len(b) < 4 {
		return nil
	}
	n := int(binary.LittleEndian.Uint32(b))
	rowLen, addrLen, portAt := 12, 4, 4
	if family == windows.AF_INET6 {
		rowLen, addrLen, portAt = 28, 16, 20
	}
	var out []udpRow
	for i, off := 0, 4; i < n && off+rowLen <= len(b); i, off = i+1, off+rowLen {
		row := b[off : off+rowLen]
		addr, _ := netip.AddrFromSlice(row[:addrLen])
		out = append(out, udpRow{
			addr: addr,
			port: binary.BigEndian.Uint16(row[portAt : portAt+2]),
			pid:  binary.LittleEndian.Uint32(row[portAt+4 : portAt+8]),
		})
	}
	return out
}

// processImage is the path of the process's program, "" when it can't be
// read.
func processImage(pid uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}
