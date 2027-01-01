package procinfo

import (
	"net/netip"
	"path"
	"strings"
)

// listener is a TCP socket that waits for connections, or may: it is bound
// and has no other end.
type listener struct {
	at  netip.AddrPort
	pid int
}

// Holder is the process that keeps others from listening on the TCP
// address at, by its program's name and its pid. ok is false when that
// can't be told: the system doesn't say it to this process, the program has
// gone since, or none holds the port, as for one the system reserves.
func Holder(at netip.AddrPort) (name string, pid int, ok bool) {
	pid = holderOf(listeners(at.Port()), at)
	if pid <= 0 {
		return "", 0, false
	}
	if name = programName(programPath(pid)); name == "" {
		return "", 0, false
	}
	return name, pid, true
}

// holderOf is the process of the listener in the way of at, 0 if none is.
// One on the very address is, before one on all addresses. One on another
// address is not in the way, unless at is all of them.
func holderOf(ls []listener, at netip.AddrPort) int {
	want := at.Addr().Unmap()
	wide := 0
	for _, l := range ls {
		have := l.at.Addr().Unmap()
		switch {
		case l.at.Port() != at.Port() || l.pid <= 0:
		case have == want:
			return l.pid
		case wide == 0 && (have.IsUnspecified() || want.IsUnspecified()):
			wide = l.pid
		}
	}
	return wide
}

// programName is what people call the program at file: on macOS the app it
// is in, else the file's name.
func programName(file string) string {
	file = strings.ReplaceAll(file, `\`, "/")
	if app, _, ok := strings.Cut(file, ".app/Contents/"); ok {
		return path.Base(app)
	}
	if file == "" {
		return ""
	}
	return path.Base(file)
}
