package bridge

import (
	"testing"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/hub/executor"
	"gopkg.in/yaml.v3"
)

// TestNodeNamePolicyParses: the phone's config carries the policy for the
// nodes' names, and the core takes it. The core refuses the policy without
// servers for the nodes beside it, which the user may not have given (#413).
func TestNodeNamePolicyParses(t *testing.T) {
	x := testBridge(t)
	s := x.set.Get()
	s.ProxyNameservers = nil
	s.ProxyNameserverPolicy = []string{"+.node.example=https://223.5.5.5/dns-query"}
	cfg, err := x.config(s, nil)
	if err != nil {
		t.Fatal(err)
	}
	dns := cfg["dns"].(map[string]any)
	if dns["proxy-server-nameserver-policy"] == nil || dns["proxy-server-nameserver"] == nil {
		t.Fatalf("dns = %v", dns)
	}
	raw, err := yaml.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	// The providers' files are under the bridge's folder, as on the phone.
	home := C.Path.HomeDir()
	C.SetHomeDir(x.dir)
	t.Cleanup(func() { C.SetHomeDir(home) })
	got, err := executor.ParseWithBytes(raw)
	if err != nil {
		t.Fatalf("the core refuses it: %v", err)
	}
	if len(got.DNS.ProxyServerPolicy) != 1 || len(got.DNS.ProxyServerNameserver) == 0 {
		t.Errorf("node-name DNS = %d servers, policy %v", len(got.DNS.ProxyServerNameserver), got.DNS.ProxyServerPolicy)
	}
}
