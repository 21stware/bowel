//go:build !android

package main

import (
	"net"
	"regexp"
)

// onTV is whether the device is a TV, driven with a remote: off Android,
// an Apple TV alone. A var, for tests to draw a TV's window.
var onTV = tvosBuild

func tvMode() bool { return onTV }

// Tunnels, VPNs and cellular data: not where a phone beside it reaches it.
var notLAN = regexp.MustCompile(`(?i)^(lo|tun|tap|ppp|ipsec|wg|utun|rmnet|ccmni|pdp|clat|v4-|dummy|docker|veth|p2p|bridge|vmnet|tailscale)`)

// lanIPv4 is this device's IPv4 address on its LAN, "" when it has none.
func lanIPv4() string {
	ifs, _ := net.Interfaces()
	var ips []net.IP
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 || notLAN.MatchString(ifc.Name) {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok {
				ips = append(ips, n.IP)
			}
		}
	}
	return pickLAN(ips)
}
