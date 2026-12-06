package devnet

import (
	"net/netip"
	"slices"
	"strings"
	"testing"
)

// The core's own node joins a developer network's overlay: the tailnet goes
// to the node first, the catalog's direct ways stay, and the Tailscale
// app's interface (none on a phone, but a config may name one) gives way.
func TestWithTsnet(t *testing.T) {
	app := Tailscale{Iface: "utun4", Suffix: "tail1234.ts.net", MagicDNS: true,
		Peers: []Peer{{Name: "box", FQDN: "box.tail1234.ts.net", IPs: []netip.Addr{netip.MustParseAddr("100.64.0.9")}}}}
	dev := Compile(Options{Extra: []string{"corp.example"}}, Env{Tailscale: app})
	if dev.Empty() {
		t.Fatal("no developer overlay to merge with")
	}
	o := dev.WithTsnet(Tsnet{Hostname: "bowel-android", Domain: "tail.example.com", StateDir: "tailscale/ab12"})

	if len(o.Outbounds) != 1 || o.Outbounds[0].Tsnet == nil || o.Outbounds[0].Iface != "" {
		t.Fatalf("the app's outbound stays beside the node: %+v", o.Outbounds)
	}
	if o.Outbounds[0].Tsnet.StateDir != "tailscale/ab12" {
		t.Errorf("state dir lost: %+v", o.Outbounds[0].Tsnet)
	}
	for _, p := range o.Policy {
		if strings.HasSuffix(p.Server, "#"+TailscaleOutbound) {
			t.Errorf("a MagicDNS policy of the app's interface stays: %+v", p)
		}
	}
	// The tailnet's first, then the catalog's own.
	want := map[string]string{
		"x.ts.net":             TailscaleOutbound,
		"nas.tail.example.com": TailscaleOutbound,
		"100.100.1.2":          TailscaleOutbound,
		"git.corp.example":     Direct,
		"192.168.1.5":          Direct,
	}
	for host, target := range want {
		r, ok := o.Match(host)
		if !ok || r.Target != target {
			t.Errorf("%s goes by %+v (%v), want %s", host, r, ok, target)
		}
	}
	if !o.Covers("DOMAIN-SUFFIX,a.tail.example.com") || !o.Covers("IP-CIDR,100.70.0.0/16") || !o.Covers("DOMAIN,git.corp.example") {
		t.Error("Covers lost a side of the merge")
	}
	if !slices.Equal(o.TunExclude, dev.TunExclude) || !slices.Equal(o.SystemDNS, dev.SystemDNS) {
		t.Error("the developer overlay's own lists changed")
	}
	// dev is left as it was.
	if dev.Outbounds[0].Iface != "utun4" || dev.Outbounds[0].Tsnet != nil {
		t.Errorf("the merge wrote into its receiver: %+v", dev.Outbounds)
	}
}

// With no developer overlay (turned off) the merge is the node's alone.
func TestWithTsnetAlone(t *testing.T) {
	ts := Tsnet{Hostname: "h"}
	a, b := Overlay{}.WithTsnet(ts), TsnetOverlay(ts)
	if a.Fingerprint() != b.Fingerprint() {
		t.Errorf("merge with nothing:\n%s\nwant\n%s", a.Fingerprint(), b.Fingerprint())
	}
}
