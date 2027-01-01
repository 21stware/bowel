package core

import (
	"net/netip"
	"strings"
	"testing"
	"time"
)

const takenLine = `level=error msg="Start Mixed(http+socks) server error: listen tcp 127.0.0.1:8899: bind: address already in use"`

// The message says a port is taken at once, and by whom when that is known.
func TestListenErrorNamesTheHolder(t *testing.T) {
	asked, answer := make(chan netip.AddrPort, 1), make(chan bool)
	told := make(chan struct{}, 4)
	m := &Manager{status: Status{State: Running}, OnListenError: func() { told <- struct{}{} }}
	m.PortHolder = func(at netip.AddrPort) (string, int, bool) {
		asked <- at
		return "python3", 4321, <-answer
	}
	m.noteListenError(takenLine)
	<-told
	plain := m.Status().Error
	if !strings.Contains(plain, "8899") || strings.Contains(plain, "python3") {
		t.Fatalf("at first: %q", plain)
	}
	if at := <-asked; at != netip.MustParseAddrPort("127.0.0.1:8899") {
		t.Fatalf("asked about %v", at)
	}
	answer <- true
	select {
	case <-told:
	case <-time.After(5 * time.Second):
		t.Fatal("never told who")
	}
	if got := m.Status().Error; !strings.Contains(got, "python3") || !strings.Contains(got, "4321") || !strings.Contains(got, "8899") {
		t.Errorf("then: %q", got)
	}
}

// An answer that comes after the port was opened says nothing.
func TestLateHolderIsDropped(t *testing.T) {
	m := &Manager{status: Status{State: Running}}
	m.setListenErr("taken")
	m.setListenErr("")
	m.swapListenErr("taken", "taken by python3")
	if got := m.Status().Error; got != "" {
		t.Errorf("%q", got)
	}
}

func TestListenAddr(t *testing.T) {
	for _, tc := range []struct{ host, port, want string }{
		{"127.0.0.1", "80", "127.0.0.1:80"}, {"", "80", "0.0.0.0:80"}, {"[::1]", "80", "[::1]:80"},
	} {
		if at, ok := listenAddr(tc.host, tc.port); !ok || at.String() != tc.want {
			t.Errorf("%q %q: %v %v", tc.host, tc.port, at, ok)
		}
	}
	if _, ok := listenAddr("127.0.0.1", "99999"); ok {
		t.Error("99999 is no port")
	}
}
