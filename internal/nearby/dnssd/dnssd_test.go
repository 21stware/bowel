package dnssd

import (
	"context"
	"testing"
	"time"

	"github.com/oboo/moho/internal/nearby"
)

func TestTXT(t *testing.T) {
	d := nearby.Device{ID: "x1", Name: "客厅 = 电视", Kind: nearby.KindTV, Version: "0.4.13"}
	if got := FromTXT(TXT(d)); got != d {
		t.Fatalf("round trip = %+v", got)
	}
}

// TestFindsItself advertises and browses on this machine's network. It
// needs one with multicast; without it, it skips.
func TestFindsItself(t *testing.T) {
	if len(Interfaces()) == 0 {
		t.Skip("no local network")
	}
	var a Advertiser
	d := nearby.Device{ID: "test-" + time.Now().Format("150405.000"), Name: "test", Kind: nearby.KindLinux}
	if err := a.Advertise(d, 7901); err != nil {
		t.Skip("can't advertise here:", err)
	}
	defer a.Stop()
	for _, dev := range Browse(context.Background(), "someone-else", 2*time.Second) {
		if dev.ID == d.ID {
			if dev.Name != "test" || dev.Addr == "" {
				t.Fatalf("found %+v", dev)
			}
			return
		}
	}
	t.Skip("multicast doesn't come back on this machine")
}

func TestUnescape(t *testing.T) {
	for in, want := range map[string]string{
		`name=Aobo\226\128\153s Mac Mini`: "name=Aobo’s Mac Mini",
		`name=a\"b\\c`:                    `name=a"b\c`,
		"name=plain":                      "name=plain",
	} {
		if got := unescape(in); got != want {
			t.Errorf("unescape(%q) = %q, want %q", in, got, want)
		}
	}
}
