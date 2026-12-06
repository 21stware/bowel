//go:build android

package dnssd

// On Android, the system's NsdManager announces and searches
// (internal/droidnsd), and ConnectivityManager says the address
// (internal/droidtv): Go can't list the interfaces there from Android 11.

import (
	"context"
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/oboo/moho/internal/droidnsd"
	"github.com/oboo/moho/internal/droidtv"
	"github.com/oboo/moho/internal/nearby"
)

// TXT is d as the service's TXT record says it.
func TXT(d nearby.Device) []string {
	return []string{"id=" + d.ID, "name=" + d.Name, "kind=" + d.Kind, "ver=" + d.Version}
}

// FromTXT is the device a TXT record describes.
func FromTXT(fields []string) nearby.Device {
	var d nearby.Device
	for _, f := range fields {
		k, v, _ := strings.Cut(f, "=")
		switch k {
		case "id":
			d.ID = v
		case "name":
			d.Name = v
		case "kind":
			d.Kind = v
		case "ver":
			d.Version = v
		}
	}
	return d
}

var system = sync.OnceValues(droidnsd.NewNsd)

// Advertiser keeps this Bowel advertised until Stop.
type Advertiser struct{}

// Advertise announces d at port, replacing what was announced before.
func (a *Advertiser) Advertise(d nearby.Device, port int) error {
	n, err := system()
	if err != nil {
		return err
	}
	n.Register(port, d.ID, d.Name, d.Kind, d.Version)
	return nil
}

// Stop withdraws the announcement.
func (a *Advertiser) Stop() {
	if n, err := system(); err == nil {
		n.Unregister()
	}
}

// Iface is a network interface the others may be on, with its IPv4
// addresses there.
type Iface struct {
	Net *net.Interface
	IPs []netip.Addr
}

// Interfaces is the device's Wi-Fi or Ethernet, as ConnectivityManager
// says, with its address; none off both.
func Interfaces() []Iface {
	d, err := droidtv.NewDevice()
	if err != nil {
		return nil
	}
	ip, err := netip.ParseAddr(d.LANAddress())
	if err != nil || !ip.Is4() {
		return nil
	}
	return []Iface{{Net: &net.Interface{Name: "wlan0", Flags: net.FlagUp | net.FlagMulticast}, IPs: []netip.Addr{ip}}}
}

// Browse asks the local network who is there for wait, and returns the
// Bowels that answered, but self. Each has Addr set.
func Browse(ctx context.Context, self string, wait time.Duration) []nearby.Device {
	n, err := system()
	if err != nil {
		return nil
	}
	found, err := n.Browse(ctx, int(wait/time.Millisecond), self)
	if err != nil {
		return nil
	}
	var out []nearby.Device
	for _, f := range found {
		if f.ID == "" || f.ID == self || f.Name == "" || f.Addr == "" {
			continue
		}
		out = append(out, nearby.Device{ID: f.ID, Name: f.Name, Kind: f.Kind, Version: f.Ver, Addr: f.Addr})
	}
	return out
}
