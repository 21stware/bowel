package procinfo

import (
	"encoding/binary"
	"net/netip"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procGetExtendedTcpTable = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")

// listeners asks for the tables of listening sockets with their processes,
// which Windows gives for every user's.
func listeners(port uint16) []listener {
	return append(listenTable(windows.AF_INET, port), listenTable(windows.AF_INET6, port)...)
}

func listenTable(family uint32, port uint16) []listener {
	const ownerPidListener = 3 // TCP_TABLE_OWNER_PID_LISTENER
	if procGetExtendedTcpTable.Find() != nil {
		return nil
	}
	size := uint32(16 << 10)
	for range 5 { // it may grow between two calls
		buf := make([]byte, size)
		r, _, _ := procGetExtendedTcpTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0, uintptr(family), ownerPidListener, 0)
		switch windows.Errno(r) {
		case windows.ERROR_SUCCESS:
			return parseListenTable(buf, family == windows.AF_INET6, port)
		case windows.ERROR_INSUFFICIENT_BUFFER:
			size += 4 << 10
		default:
			return nil
		}
	}
	return nil
}

// parseListenTable reads a MIB_TCPTABLE_OWNER_PID or its IPv6 kind: the
// number of rows, then the rows. Ports are in network order, in the first
// two bytes of their field.
func parseListenTable(b []byte, v6 bool, port uint16) []listener {
	// A row is the state, the address, the port, the other end's two, the pid.
	row, addr, addrLen, portAt, pidAt := 24, 4, 4, 8, 20
	if v6 {
		// The address, its scope, the port, the other end's three, the state, the pid.
		row, addr, addrLen, portAt, pidAt = 56, 0, 16, 20, 52
	}
	if len(b) < 4 {
		return nil
	}
	n := int(binary.LittleEndian.Uint32(b))
	var out []listener
	for b = b[4:]; n > 0 && len(b) >= row; n, b = n-1, b[row:] {
		if binary.BigEndian.Uint16(b[portAt:]) != port {
			continue
		}
		a, _ := netip.AddrFromSlice(b[addr : addr+addrLen])
		out = append(out, listener{netip.AddrPortFrom(a, port), int(binary.LittleEndian.Uint32(b[pidAt:]))})
	}
	return out
}

func programPath(pid int) string { return imagePath(uint32(pid)) }
