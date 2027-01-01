package procinfo

import (
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestHolderOf(t *testing.T) {
	at := netip.MustParseAddrPort
	ls := []listener{
		{at("192.168.1.5:80"), 1},
		{at("0.0.0.0:80"), 2},
		{at("127.0.0.1:80"), 3},
		{at("[::]:81"), 4},
		{at("192.168.1.5:82"), 5},
		{at("127.0.0.1:83"), 0},
	}
	for _, tc := range []struct {
		at   string
		want int
	}{
		{"127.0.0.1:80", 3},          // the very address, before all of them
		{"[::ffff:127.0.0.1]:80", 3}, // the same, as IPv6 writes it
		{"10.0.0.1:80", 2},
		{"127.0.0.1:81", 4}, // IPv6's all takes IPv4's too
		{"127.0.0.1:82", 0}, // another address is not in the way
		{"0.0.0.0:82", 5},   // but is in the way of all
		{"127.0.0.1:83", 0}, // whose, the system doesn't say
		{"127.0.0.1:84", 0},
	} {
		if got := holderOf(ls, at(tc.at)); got != tc.want {
			t.Errorf("%s: %d, want %d", tc.at, got, tc.want)
		}
	}
}

func TestProgramName(t *testing.T) {
	for file, want := range map[string]string{
		"/Applications/Some App.app/Contents/MacOS/some":                               "Some App",
		"/Applications/A.app/Contents/Frameworks/A Helper.app/Contents/MacOS/A Helper": "A",
		"/usr/bin/python3":             "python3",
		`C:\Program Files\App\app.exe`: "app.exe",
		"":                             "",
	} {
		if got := programName(file); got != want {
			t.Errorf("%q: %q, want %q", file, got, want)
		}
	}
}

// A listener of this process is found, and one that has gone is not.
func TestHolderOwn(t *testing.T) {
	switch runtime.GOOS {
	case "darwin", "linux", "windows":
	default:
		t.Skip("not told here")
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	at := ln.Addr().(*net.TCPAddr).AddrPort()
	if runtime.GOOS == "darwin" && len(listeners(at.Port())) == 0 {
		t.Skip("the socket list is hidden from this process")
	}
	self, _ := os.Executable()
	name, pid, ok := Holder(at)
	if !ok || pid != os.Getpid() || name != filepath.Base(self) {
		t.Errorf("%q %d %v, want %q %d", name, pid, ok, filepath.Base(self), os.Getpid())
	}
	ln.Close()
	if name, pid, ok := Holder(at); ok {
		t.Errorf("closed, and still held by %q %d", name, pid)
	}
}
