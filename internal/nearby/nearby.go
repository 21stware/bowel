// Package nearby is how one Bowel hands its configuration to another on the
// same network: each serves a small HTTP endpoint, finds the others by
// DNS-SD (the _bowel._tcp service), and sends an offer that waits until the
// person at the other end takes it (merging or overwriting) or turns it down.
//
// Nothing is taken without that answer. The network is trusted as far as
// the person trusts it: an offer says who sends it, and the receiver sees
// that and what the configuration holds before anything changes.
//
// The package knows the wire, not the apps: what a configuration is comes
// from internal/backup, and the desktop app and the mobile bridge each answer
// offers their own way.
package nearby

import (
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Service is the DNS-SD service type every Bowel advertises.
const Service = "_bowel._tcp"

// DefaultPort is where a Bowel listens unless it is taken; the port in use is
// advertised, and carried by the QR link.
const DefaultPort = 7901

// MaxBundle is the most an offer's configuration may be.
const MaxBundle = 64 << 20

// AnswerTimeout is how long an offer waits for the person at the other end.
const AnswerTimeout = 2 * time.Minute

// Kinds of device, for the icon and the words.
const (
	KindMac     = "mac"
	KindWindows = "windows"
	KindLinux   = "linux"
	KindIOS     = "ios"
	KindAndroid = "android"
	KindTV      = "tv"
)

// Device is a Bowel as the others see it.
type Device struct {
	// ID is the install's own, random and kept: two devices may share a name.
	ID      string `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Version string `json:"version,omitempty"`
	// Addr is host:port, where it is reached; set by whoever found it.
	Addr string `json:"addr,omitempty"`
}

// Answer is what came of an offer.
type Answer string

const (
	Merge     Answer = "merge"     // taken: what the receiver lacked was added
	Overwrite Answer = "overwrite" // taken: the receiver's configuration is now this one
	Reject    Answer = "reject"    // turned down
	Busy      Answer = "busy"      // another offer is waiting there
	Expired   Answer = "expired"   // nobody answered in time
	Failed    Answer = "failed"    // taken, but the import failed there
)

// Taken says whether the receiver took the configuration.
func (a Answer) Taken() bool { return a == Merge || a == Overwrite }

// Via is how the sender picked the receiver.
const (
	ViaList = "list" // from the devices found nearby, or an address typed
	ViaQR   = "qr"   // by scanning the code the receiver shows
)

// LinkPrefix starts the link a receiver's QR code holds. It is https, not
// bowel://, so any scanner opens it: the phone's camera, WeChat. With Bowel
// installed the system opens the app (Universal Links, Android App Links);
// otherwise bowel.dev/s says how to get it. The address is after the #,
// which browsers never send to the server.
const LinkPrefix = "https://bowel.dev/s#"

// Link is the QR link of a Bowel reached at addr.
func Link(addr string) string { return LinkPrefix + addr }

// ParseLink is the address a QR link names, if s is one: the https link, or
// the same address after bowel://send#.
func ParseLink(s string) (string, bool) {
	s = strings.TrimSpace(s)
	var rest string
	switch {
	case strings.HasPrefix(s, LinkPrefix):
		rest = strings.TrimPrefix(s, LinkPrefix)
	case strings.HasPrefix(s, "bowel://send#"):
		rest = strings.TrimPrefix(s, "bowel://send#")
	default:
		return "", false
	}
	if u, err := url.PathUnescape(rest); err == nil {
		rest = u
	}
	ap, err := netip.ParseAddrPort(rest)
	if err != nil || !Local(ap.Addr()) || ap.Port() == 0 {
		return "", false
	}
	return ap.String(), true
}

// Local says whether a is on a local network, where offers may come from
// and go to: an IPv4 private range, link-local or loopback. A port forwarded
// from the internet reaches none of it. IPv6 unique-local (fc00::/7) is not
// local here: Tailscale and ZeroTier hand those out to peers anywhere, and
// discovery finds only IPv4 addresses anyway.
func Local(a netip.Addr) bool {
	a = a.Unmap()
	return a.Is4() && a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsLoopback()
}

// MaxName is the most bytes a name given here may be.
const MaxName = 60

// ShortName is name cut to MaxName bytes, on a character's boundary.
func ShortName(name string) string {
	if len(name) <= MaxName {
		return name
	}
	cut := MaxName
	for cut > 0 && !utf8.RuneStart(name[cut]) {
		cut--
	}
	return name[:cut]
}

// localHost says whether a host:port is on a local network.
func localHost(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		return false
	}
	a, err := netip.ParseAddr(host)
	return err == nil && Local(a)
}

// HostPort is ip and port as an address, IPv6 in brackets.
func HostPort(ip string, port int) string { return net.JoinHostPort(ip, strconv.Itoa(port)) }
