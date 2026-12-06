package devnet

import (
	"maps"
	"slices"
	"strings"
)

// WithTsnet is o with the core's own node of a tailnet, t, in it: the
// tailnet's names and addresses go to the node, before any rule of o's,
// and what o had for the Tailscale app's interface (an outbound of the
// same name, its rules and its MagicDNS policies) gives way to it. All
// else of o, a developer network's, stays as it was.
func (o Overlay) WithTsnet(t Tsnet) Overlay {
	ts := TsnetOverlay(t)
	notTs := func(r Rule) bool { return r.Target == TailscaleOutbound }
	out := Overlay{
		Bypass:       slices.Clone(o.Bypass),
		NoProxy:      slices.Clone(o.NoProxy),
		FakeIPFilter: merge(o.FakeIPFilter, ts.FakeIPFilter),
		Policy: slices.DeleteFunc(slices.Clone(o.Policy), func(p Policy) bool {
			return strings.HasSuffix(p.Server, "#"+TailscaleOutbound)
		}),
		SystemDNS:  slices.Clone(o.SystemDNS),
		LocalDNS:   slices.Clone(o.LocalDNS),
		Hosts:      maps.Clone(o.Hosts),
		Rules:      append(slices.Clone(ts.Rules), slices.DeleteFunc(slices.Clone(o.Rules), notTs)...),
		Outbounds:  append(slices.Clone(ts.Outbounds), slices.DeleteFunc(slices.Clone(o.Outbounds), func(b Outbound) bool { return b.Name == TailscaleOutbound })...),
		TunExclude: slices.Clone(o.TunExclude),
		SniffSkip:  slices.Clone(o.SniffSkip),
		domains:    merge(ts.domains, o.domains),
		prefixes:   slices.Clone(ts.prefixes),
	}
	for _, p := range o.prefixes {
		if !slices.Contains(out.prefixes, p) {
			out.prefixes = append(out.prefixes, p)
		}
	}
	if out.Hosts == nil {
		out.Hosts = map[string][]string{}
	}
	return out
}
