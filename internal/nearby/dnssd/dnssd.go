//go:build !android

// Package dnssd advertises this Bowel on the local network and finds the
// others, by multicast DNS (the _bowel._tcp service of internal/nearby).
//
// It is for the desktop: on Android Go can't list the interfaces (netlink is
// refused from Android 11), so the phone uses the system's NsdManager, and
// iOS its Bonjour; all of them speak the same records.
package dnssd

import (
	"context"
	"io"
	"log"
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/hashicorp/mdns"

	"github.com/oboo/moho/internal/nearby"
)

var quiet = log.New(io.Discard, "", 0)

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

// Advertiser keeps this Bowel advertised until Stop.
type Advertiser struct {
	mu  sync.Mutex
	srv *mdns.Server
}

// Advertise announces d at port on the local network's addresses, replacing
// what was announced before.
func (a *Advertiser) Advertise(d nearby.Device, port int) error {
	a.Stop()
	var ips []net.IP
	for _, ifc := range Interfaces() {
		for _, ip := range ifc.IPs {
			ips = append(ips, ip.AsSlice())
		}
	}
	if len(ips) == 0 {
		return nil // no network yet; the app advertises again when one comes
	}
	host := "bowel-" + d.ID + ".local."
	svc, err := mdns.NewMDNSService(d.ID, nearby.Service, "local.", host, port, ips, TXT(d))
	if err != nil {
		return err
	}
	srv, err := mdns.NewServer(&mdns.Config{Zone: svc, Logger: quiet})
	if err != nil {
		return err
	}
	a.mu.Lock()
	a.srv = srv
	a.mu.Unlock()
	return nil
}

// Stop withdraws the announcement.
func (a *Advertiser) Stop() {
	a.mu.Lock()
	srv := a.srv
	a.srv = nil
	a.mu.Unlock()
	if srv != nil {
		_ = srv.Shutdown()
	}
}

// Iface is a network interface the others may be on, with its IPv4
// addresses there.
type Iface struct {
	Net *net.Interface
	IPs []netip.Addr
}

// Interfaces are the interfaces of the local network: up, multicast, with a
// private IPv4 address. Tunnels are not: TUN's utun, Tailscale, VPNs.
func Interfaces() []Iface {
	ifs, err := net.Interfaces()
	if err != nil {
		return nil
	}
	tunnel := []netip.Prefix{netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("100.64.0.0/10")}
	var out []Iface
	for i := range ifs {
		ifc := &ifs[i]
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagMulticast == 0 || ifc.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		var ips []netip.Addr
	next:
		for _, a := range addrs {
			pn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip, ok := netip.AddrFromSlice(pn.IP)
			if !ok || !ip.Unmap().Is4() || !ip.IsPrivate() {
				continue
			}
			ip = ip.Unmap()
			for _, t := range tunnel {
				if t.Contains(ip) {
					continue next
				}
			}
			ips = append(ips, ip)
		}
		if len(ips) > 0 {
			out = append(out, Iface{Net: ifc, IPs: ips})
		}
	}
	return out
}

// Browse asks the local network who is there for wait, and returns the
// Bowels that answered, but self. Each has Addr set.
func Browse(ctx context.Context, self string, wait time.Duration) []nearby.Device {
	entries := make(chan *mdns.ServiceEntry, 64)
	var wg sync.WaitGroup
	for _, ifc := range Interfaces() {
		wg.Add(1)
		go func(ifc *net.Interface) {
			defer wg.Done()
			_ = mdns.QueryContext(ctx, &mdns.QueryParam{
				Service: nearby.Service, Domain: "local", Timeout: wait, Interface: ifc,
				Entries: entries, DisableIPv6: true, Logger: quiet,
			})
		}(ifc.Net)
	}
	go func() { wg.Wait(); close(entries) }()
	seen := map[string]int{}
	var out []nearby.Device
	for e := range entries {
		d := FromTXT(e.InfoFields)
		if d.ID == "" || d.ID == self || d.Name == "" || e.AddrV4 == nil || e.Port == 0 {
			continue
		}
		d.Addr = nearby.HostPort(e.AddrV4.String(), e.Port)
		if i, ok := seen[d.ID]; ok {
			out[i] = d // the later answer, in case it moved
			continue
		}
		seen[d.ID] = len(out)
		out = append(out, d)
	}
	return out
}
