package devnet

import (
	"net/netip"
	"slices"
	"testing"
)

const dnsStatusDisabledSample = `
=== 'Use Tailscale DNS' status ===

Tailscale DNS: disabled.

(Run 'tailscale set --accept-dns=true' to start sending DNS queries to the Tailscale DNS resolver)

=== MagicDNS configuration ===

MagicDNS: enabled tailnet-wide (suffix = tail.corp.example.com)

Resolvers (in preference order):
  (no resolvers configured, system default will be used: see 'System DNS configuration' below)

Split DNS Routes:
  - corp.example.com               -> 10.1.1.1
  - corp.internal                  -> 10.2.2.2, 10.2.2.3
  - corp.example.com               -> 10.1.1.2, 198.18.0.2

Search Domains:
  - tail.corp.example.com
`

const dnsStatusEmptySample = `
=== 'Use Tailscale DNS' status ===

Tailscale DNS: enabled.

=== MagicDNS configuration ===

MagicDNS: disabled

Split DNS Routes:
  (none)
`

func TestApplyDNSStatus(t *testing.T) {
	var ts Tailscale
	applyDNSStatus(&ts, dnsStatusDisabledSample)
	if ts.Suffix != "tail.corp.example.com" {
		t.Fatalf("Suffix=%q, want tail.corp.example.com", ts.Suffix)
	}
	want := []SplitDNS{
		{Domain: "corp.example.com", Servers: []string{"10.1.1.1", "10.1.1.2"}},
		{Domain: "corp.internal", Servers: []string{"10.2.2.2", "10.2.2.3"}},
	}
	if len(ts.SplitDNS) != len(want) {
		t.Fatalf("SplitDNS=%+v, want %+v", ts.SplitDNS, want)
	}
	for i := range want {
		if ts.SplitDNS[i].Domain != want[i].Domain || !slices.Equal(ts.SplitDNS[i].Servers, want[i].Servers) {
			t.Errorf("%d: got %+v, want %+v", i, ts.SplitDNS[i], want[i])
		}
	}

	var ts2 Tailscale
	applyDNSStatus(&ts2, dnsStatusEmptySample)
	if len(ts2.SplitDNS) != 0 {
		t.Fatalf("empty sample produced SplitDNS: %+v", ts2.SplitDNS)
	}
}

func TestCompileTailscaleSplitDNS(t *testing.T) {
	env := Env{
		Tailscale: Tailscale{
			Installed: true, State: "Running", Iface: "utun9",
			Suffix: "tail.corp.example.com", MagicDNS: true,
			Subnets: []netip.Prefix{netip.MustParsePrefix("10.1.0.0/16")},
			SplitDNS: []SplitDNS{
				{Domain: "corp.example.com", Servers: []string{"10.1.1.1", "10.1.1.2:5353"}},
				{Domain: "cgnat.example.org", Servers: []string{"100.64.0.10"}},
				{Domain: "public-split.example.org", Servers: []string{"8.8.8.8", "https://dns.example.org/dns-query"}},
			},
		},
		// Even if scutil --dns also reports corp.example.com, it must not duplicate
		// or add a DOMAIN-SUFFIX rule that forces public subdomains into Tailscale-net.
		Resolvers: []Resolver{
			{Domain: "corp.example.com", Servers: []string{magicResolver}, Iface: "utun9"},
		},
	}

	o := Compile(Options{}, env)
	for _, want := range []Policy{
		{"+.corp.example.com", "10.1.1.1#" + TailscaleOutbound},
		{"+.corp.example.com", "10.1.1.2:5353#" + TailscaleOutbound},
		{"+.cgnat.example.org", "100.64.0.10#" + TailscaleOutbound},
		{"+.public-split.example.org", "8.8.8.8"},
		{"+.public-split.example.org", "https://dns.example.org/dns-query"},
		{"+.tail.corp.example.com", magicResolver + "#" + TailscaleOutbound},
	} {
		if !slices.Contains(o.Policy, want) {
			t.Errorf("missing policy %+v in %+v", want, o.Policy)
		}
	}
	for _, d := range []string{"+.corp.example.com", "+.cgnat.example.org", "+.public-split.example.org"} {
		if !slices.Contains(o.FakeIPFilter, d) {
			t.Errorf("missing fake-ip-filter %q in %v", d, o.FakeIPFilter)
		}
	}
	// Public subdomains under a Split DNS domain must not be forced through Tailscale-net.
	if r, ok := o.Match("portal.corp.example.com"); ok {
		t.Errorf("portal.corp.example.com unexpectedly matched rule %+v", r)
	}
	// No duplicate policy from env.Resolvers for corp.example.com.
	count := 0
	for _, p := range o.Policy {
		if p.Pattern == "+.corp.example.com" {
			count++
		}
	}
	if count != 2 {
		t.Errorf("expected 2 policies for +.corp.example.com, got %d: %+v", count, o.Policy)
	}

	// Disabling the Mesh scenario turns off Tailscale Split DNS together with it.
	envNoResolver := env
	envNoResolver.Resolvers = nil
	meshOff := Compile(Options{Disabled: []string{Mesh}}, envNoResolver)
	for _, p := range meshOff.Policy {
		if p.Pattern == "+.corp.example.com" {
			t.Errorf("Mesh disabled still added policy %+v", p)
		}
	}
	if slices.Contains(meshOff.FakeIPFilter, "+.corp.example.com") {
		t.Errorf("Mesh disabled still added fake-ip-filter: %v", meshOff.FakeIPFilter)
	}

	// When Tailscale stops (Iface == ""), Split DNS policy disappears cleanly.
	stopped := envNoResolver
	stopped.Tailscale.Iface = ""
	stopped.Tailscale.State = "Stopped"
	oStopped := Compile(Options{}, stopped)
	for _, p := range oStopped.Policy {
		if p.Pattern == "+.corp.example.com" {
			t.Errorf("stopped Tailscale still has split DNS policy: %+v", p)
		}
	}
}
