package core

import (
	"fmt"
	"io"
	"net/http"
	"slices"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/oboo/moho/internal/devnet"
	"github.com/oboo/moho/internal/routes"
)

// policyKeys are the patterns of a policy of the config, in its order.
func policyKeys(t *testing.T, in Input, key string) []string {
	t.Helper()
	b, err := BuildConfig(in)
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct{ DNS map[string]yaml.Node }
	if err := yaml.Unmarshal(b, &cfg); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for i, n := range cfg.DNS[key].Content {
		if i%2 == 0 {
			keys = append(keys, n.Value)
		}
	}
	return keys
}

// TestPolicyOrder: the user's patterns stay in the order they list them, in
// both policies and whatever takes over the traffic, and bowel's own come
// where a list of the user's can't take their names (#732).
func TestPolicyOrder(t *testing.T) {
	users := []routes.UserRule{
		{Kind: routes.KindDomain, Value: "www.held.bowel-test.dev", Route: "ai"},
		{Kind: routes.KindGeo, Value: "netflix", Route: "ai"},
	}
	vpn := devnet.Overlay{Policy: []devnet.Policy{{Pattern: "+.corp-bowel.cn", Server: "10.0.0.9"}, {Pattern: "+.mine.cn", Server: "10.0.0.9"}}}
	for name, c := range map[string]struct {
		user []string
		dev  devnet.Overlay
		lock bool
		want []string // in this order, others may stand between
	}{
		"as listed": {
			user: []string{"rbb.abc.com=10.0.0.1", "geosite:cn=10.0.0.2", "+.abc.com=10.0.0.3", "geosite:cn=10.0.0.4", "a.com=10.0.0.5"},
			want: []string{"rbb.abc.com", "geosite:cn", "+.abc.com", "a.com"},
		},
		"the issue's": {
			user: []string{"rbb.abc.com=10.0.0.1", "+.abc.com=10.0.0.3", "geosite:cn,private=10.0.0.2"},
			want: []string{"rbb.abc.com", "+.abc.com", "geosite:cn,private"},
		},
		"a name and all below it, the name first": {
			user: []string{"b.com=10.0.0.1", "a.com=10.0.0.2", ".c.com,d.com=10.0.0.3", "+.A.com=10.0.0.4", "+.c.com=10.0.0.5"},
			want: []string{"b.com", "+.A.com", "a.com", "+.c.com", ".c.com,d.com"},
		},
		"a name and all below it, a list between": {
			user: []string{"a.com=10.0.0.1", "geosite:cn=10.0.0.2", "+.a.com=10.0.0.3"},
			want: []string{"a.com", "geosite:cn", "+.a.com"},
		},
		"a locked group's name, and the user's for all below it": {
			user: []string{"+.www.held.bowel-test.dev=10.0.0.1"},
			lock: true,
			want: []string{"+.www.held.bowel-test.dev", "www.held.bowel-test.dev"},
		},
		"a VPN's domains before the first list": {
			user: []string{"z.com=10.0.0.1", "GeoSite:cn=10.0.0.2", "+.mine.cn=10.0.0.3"},
			dev:  vpn,
			want: []string{"+.corp-bowel.cn", "z.com", "GeoSite:cn", "+.mine.cn"},
		},
		"a locked group's names, then its lists, before the first list": {
			user: []string{"+.bowel-test.dev=10.0.0.1", "rule-set:mine=10.0.0.2", "+.a.com=10.0.0.3"},
			lock: true,
			want: []string{"www.held.bowel-test.dev", "+.bowel-test.dev", "geosite:netflix", "rule-set:mine", "+.a.com"},
		},
		"a locked group with no list of the user's": {
			user: []string{"+.bowel-test.dev=10.0.0.1"},
			lock: true,
			want: []string{"www.held.bowel-test.dev", "+.bowel-test.dev", "geosite:netflix"},
		},
	} {
		in := devInput("rule", c.dev)
		in.Options.NameserverPolicy = c.user
		if c.lock {
			in.Routes, in.UserRules = lockedWith(users), users
		}
		for _, tun := range []bool{false, true} {
			in.Tun = tun
			got := slices.DeleteFunc(policyKeys(t, in, "nameserver-policy"), func(k string) bool { return !slices.Contains(c.want, k) })
			if !slices.Equal(got, c.want) {
				t.Errorf("%s, tun=%v: %q, want %q", name, tun, got, c.want)
			}
		}
	}

	in := devInput("rule", devnet.Overlay{})
	in.Options.ProxyNameserverPolicy = []string{"b.node.example=10.0.0.1", "geosite:cn=10.0.0.2", "+.node.example=10.0.0.3"}
	if got, want := policyKeys(t, in, "proxy-server-nameserver-policy"), []string{"b.node.example", "geosite:cn", "+.node.example"}; !slices.Equal(got, want) {
		t.Errorf("the nodes' policy: %q, want %q", got, want)
	}
}

// Through the real core: with the config of #732 the more specific name asks
// its own server and the rest of the domain the wider one's, though a list
// that sorts between them stands below; and a VPN's domain asks the VPN's
// server, though the user's list, all of .cn, has it too.
func TestPolicyOrderRuns(t *testing.T) {
	bin, geo := bundledMihomo(t)
	dir := coreDir(t, geo)
	servers := map[string]func(string) int{}
	at := map[string]string{}
	for _, s := range []string{"own", "wide", "list", "vpn", "upstream"} {
		addr, heard := tcpDNS(t)
		at[s], servers[s] = "tcp://"+addr, heard
	}
	ctl, err := FreePort()
	if err != nil {
		t.Fatal(err)
	}
	in := devInput("rule", devnet.Overlay{Policy: []devnet.Policy{{Pattern: "+.corp-bowel.cn", Server: at["vpn"]}}})
	in.FindProcess, in.DNS = "off", true
	in.Options.Nameservers = []string{at["upstream"]}
	in.Options.NameserverPolicy = []string{"rbb.abc.com=" + at["own"], "+.abc.com=" + at["wide"], "one.example=" + at["own"], "+.one.example=" + at["wide"], "geosite:cn=" + at["list"]}
	in.Controller = map[string]any{"external-controller": fmt.Sprintf("127.0.0.1:%d", ctl)}
	_, log := runCore(t, bin, dir, in)
	for name, want := range map[string]string{
		"rbb.abc.com": "own", "www.abc.com": "wide", "one.example": "own", "www.one.example": "wide", "www.listed.cn": "list", "git.corp-bowel.cn": "vpn", "other.example": "upstream",
	} {
		res, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/dns/query?name=%s&type=TXT", ctl, name))
		if err != nil {
			t.Fatalf("%s: %v\n%s", name, err, log.String())
		}
		io.Copy(io.Discard, res.Body)
		res.Body.Close()
		for s, heard := range servers {
			if got := heard(name) > 0; got != (s == want) {
				t.Errorf("%s: the %s server was asked: %v, want only %s", name, s, got, want)
			}
		}
	}
}
