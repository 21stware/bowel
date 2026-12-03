package core

import (
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/oboo/moho/internal/routes"
	"gopkg.in/yaml.v3"
)

// stunInput is a plain config's input, with STUN blocked or not.
func stunInput(block bool, mode string) Input {
	o := DefaultOptions.Clone()
	o.BlockSTUN = block
	return Input{Routes: routes.Build(routes.Plan{}, nil), Mode: mode, Options: o, Tun: true}
}

// isSTUN says whether r is one of the lines that refuse STUN.
func isSTUN(r string) bool {
	return strings.HasSuffix(r, ",REJECT") && (strings.Contains(r, "stun[0-9]") || strings.Contains(r, "DST-PORT,3478") ||
		strings.Contains(r, "DST-PORT,5349") || strings.Contains(r, "DST-PORT,19302"))
}

// TestBlockSTUNRuleMode: in rule mode under TUN the STUN lines are there,
// and taking them out leaves the rules as they are with the switch off.
// The core's mode is the user's.
func TestBlockSTUNRuleMode(t *testing.T) {
	mode, on, _ := lockConfig(t, stunInput(true, "rule"))
	if mode != "rule" {
		t.Errorf("core mode %q", mode)
	}
	n := 0
	for _, r := range on {
		if isSTUN(r) {
			n++
		}
	}
	if n != len(stunDomains)+len(stunPorts) {
		t.Fatalf("%d STUN lines, want %d: %q", n, len(stunDomains)+len(stunPorts), on)
	}
	_, off, _ := lockConfig(t, stunInput(false, "rule"))
	if !slices.Equal(slices.DeleteFunc(slices.Clone(on), isSTUN), off) {
		t.Errorf("rules without the STUN lines differ from the rules with the switch off")
	}
}

// TestBlockSTUNOnlyRuleModeAndTun: in global and direct mode, and without
// TUN, the switch changes nothing, the core's mode included.
func TestBlockSTUNOnlyRuleModeAndTun(t *testing.T) {
	for _, c := range []struct {
		mode string
		tun  bool
	}{{"global", true}, {"direct", true}, {"rule", false}} {
		in := stunInput(true, c.mode)
		in.Tun = c.tun
		mode, rules, _ := lockConfig(t, in)
		if mode != c.mode {
			t.Errorf("%s tun=%v: core mode %q", c.mode, c.tun, mode)
		}
		if slices.ContainsFunc(rules, isSTUN) {
			t.Errorf("%s tun=%v: STUN lines: %q", c.mode, c.tun, rules)
		}
	}
}

// TestBlockSTUNFirstLeavesOwnNetworks: the STUN lines come before the
// routes, and pass over private names and addresses and the tailnet's, so
// that a STUN server on the LAN still answers.
func TestBlockSTUNFirstLeavesOwnNetworks(t *testing.T) {
	_, rules, _ := lockConfig(t, stunInput(true, "rule"))
	n := len(stunDomains) + len(stunPorts)
	if slices.ContainsFunc(rules[:n], func(r string) bool { return !isSTUN(r) }) {
		t.Fatalf("rules don't start with the STUN lines: %q", rules[:n])
	}
	for _, r := range rules[:len(stunDomains)] {
		if !strings.Contains(r, "(NOT,((GEOSITE,private)))") {
			t.Errorf("name line %q takes private names", r)
		}
	}
	for _, r := range rules[len(stunDomains):n] {
		if !strings.Contains(r, "(NOT,((OR,((GEOIP,private),(IP-CIDR,100.64.0.0/10)))))") {
			t.Errorf("port line %q takes private or tailnet addresses", r)
		}
	}
}

// TestBlockSTUNUDPOnly: the name lines and the port lines refuse UDP
// alone, so that TCP to a STUN server's name or port goes by the rules.
func TestBlockSTUNUDPOnly(t *testing.T) {
	in := stunInput(true, "rule")
	lines := stunLines(in, in.Options)
	for _, r := range lines[:len(stunDomains)] {
		if !strings.HasPrefix(r, "AND,((NETWORK,UDP),(DOMAIN-REGEX,") {
			t.Errorf("name line %q is not UDP only", r)
		}
	}
	for _, r := range lines[len(stunDomains):] {
		if !strings.HasPrefix(r, "AND,((NETWORK,UDP),(DST-PORT,") {
			t.Errorf("port line %q is not UDP only", r)
		}
	}
}

// TestBlockSTUNGateway: with the gateway on, every line leaves the devices
// of the LAN it serves alone, so that a console's NAT test still gets
// through; with that LAN unknown, every private range stands for it.
func TestBlockSTUNGateway(t *testing.T) {
	for _, c := range []struct {
		lan  netip.Prefix
		want string
	}{
		{netip.MustParsePrefix("192.168.31.0/24"), "(NOT,((SRC-IP-CIDR,192.168.31.0/24)))"},
		{netip.Prefix{}, "(NOT,((OR,((SRC-IP-CIDR,10.0.0.0/8),(SRC-IP-CIDR,172.16.0.0/12),(SRC-IP-CIDR,192.168.0.0/16)))))"},
	} {
		in := stunInput(true, "rule")
		in.Gateway, in.GatewayLAN = true, c.lan
		lines := stunLines(in, in.Options)
		if len(lines) != len(stunDomains)+len(stunPorts) {
			t.Fatalf("lan %v: lines %q", c.lan, lines)
		}
		for _, r := range lines {
			if !strings.Contains(r, c.want) {
				t.Errorf("lan %v: line %q doesn't leave the LAN's devices alone", c.lan, r)
			}
			if strings.Count(r, "(") != strings.Count(r, ")") {
				t.Errorf("lan %v: line %q is unbalanced", c.lan, r)
			}
		}
	}
	in := stunInput(true, "rule")
	for _, r := range stunLines(in, in.Options) {
		if strings.Contains(r, "SRC-IP-CIDR") {
			t.Errorf("gateway off: line %q leaves sources out", r)
		}
	}
}

// TestSTUNDomain: the name rules take STUN servers and leave names that
// merely contain the word.
func TestSTUNDomain(t *testing.T) {
	match := func(host string) bool {
		for _, d := range stunDomains {
			if regexp.MustCompile("(?i)" + d).MatchString(host) {
				return true
			}
		}
		return false
	}
	for _, host := range []string{"stun.l.google.com", "stun1.l.google.com", "stun.cloudflare.com", "global.stun.twilio.com", "STUN.example.org"} {
		if !match(host) {
			t.Errorf("%s not matched", host)
		}
	}
	for _, host := range []string{"stunning.com", "www.example.com", "mystun.com", "stun", "a.stunning.com"} {
		if match(host) {
			t.Errorf("%s matched", host)
		}
	}
}

// TestBlockSTUNFakeIP: in effect, STUN servers' names get fake addresses,
// so that the name rules see them; the user's other entries stay. Off,
// outside rule mode, or with the gateway on, the default entry stays.
func TestBlockSTUNFakeIP(t *testing.T) {
	filter := func(block bool, mode string, gateway ...bool) []string {
		in := stunInput(block, mode)
		in.Gateway = len(gateway) > 0 && gateway[0]
		in.Options.DNSMode = "fake-ip"
		in.Options.FakeIPFilter = append(slices.Clone(in.Options.FakeIPFilter), "+.mine.example")
		in.MixedPort, in.ProbePort, in.TestURL = 7899, 7900, "x"
		in.Providers = []ProviderRef{{ID: "a", Path: "a.yaml"}}
		out, err := BuildConfig(in)
		if err != nil {
			t.Fatal(err)
		}
		var cfg struct {
			DNS struct {
				Filter []string `yaml:"fake-ip-filter"`
			} `yaml:"dns"`
		}
		if err := yaml.Unmarshal(out, &cfg); err != nil {
			t.Fatal(err)
		}
		return cfg.DNS.Filter
	}
	on := filter(true, "rule")
	if slices.Contains(on, "+.stun.*.*") {
		t.Errorf("on: STUN entry still in the fake-ip filter: %q", on)
	}
	if !slices.Contains(on, "+.msftconnecttest.com") || !slices.Contains(on, "+.mine.example") {
		t.Errorf("on: other entries lost: %q", on)
	}
	for _, f := range [][]string{filter(false, "rule"), filter(true, "global"), filter(true, "rule", true)} {
		if !slices.Contains(f, "+.stun.*.*") {
			t.Errorf("default STUN entry missing: %q", f)
		}
	}
}

// TestBlockSTUNWithoutFakeIP: under another DNS mode the name rules may
// not see a name, so the port lines are what refuses STUN: they are there.
func TestBlockSTUNWithoutFakeIP(t *testing.T) {
	in := stunInput(true, "rule")
	in.Options.DNSMode = "redir-host"
	_, rules, _ := lockConfig(t, in)
	for _, p := range stunPorts {
		if !slices.ContainsFunc(rules, func(r string) bool { return isSTUN(r) && strings.Contains(r, "(NETWORK,UDP),(DST-PORT,"+p+")") }) {
			t.Errorf("port %s line missing: %q", p, rules)
		}
	}
}
