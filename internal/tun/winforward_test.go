package tun

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// The adapters forwarded on are the LAN's and TUN's: not a VPN's, not a
// virtual switch without a router, not one that is down.
func TestForwardTargets(t *testing.T) {
	ads := []fwdAdapter{
		{Name: "Ethernet", Index: 4, Type: ifTypeEthernet, Up: true, Gateways: []string{"192.168.1.1"}},
		{Name: "Wi-Fi", Index: 7, Type: ifTypeWiFi, Up: true, Gateways: []string{"fe80::1", "10.0.0.1"}},
		{Name: "vEthernet (WSL)", Index: 9, Type: ifTypeEthernet, Up: true},
		{Name: "Ethernet 2", Index: 11, Type: ifTypeEthernet, Up: false, Gateways: []string{"192.168.2.1"}},
		{Name: "Wi-Fi 6", Index: 12, Type: ifTypeWiFi, Up: true, Gateways: []string{"fe80::1"}},
		{Name: "Meta", Index: 20, Type: ifTypePropVirtual, Up: true},
		{Name: "Tailscale", Index: 21, Type: ifTypePropVirtual, Up: true, Gateways: []string{"100.100.100.100"}},
		{Name: "meta", Index: 0, Type: ifTypePropVirtual, Up: true},
	}
	if got := forwardTargets(ads, "Meta"); !slices.Equal(got, []uint32{4, 7, 20}) {
		t.Errorf("targets %v", got)
	}
	// An Ethernet adapter named as TUN's is not TUN's.
	if got := forwardTargets(ads, "vEthernet (WSL)"); !slices.Equal(got, []uint32{4, 7}) {
		t.Errorf("targets %v", got)
	}
}

func TestCoreDevice(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "config.yaml")
	if got := coreDevice(cfg); got != winDefaultDevice {
		t.Errorf("no config: %q", got)
	}
	os.WriteFile(cfg, []byte("mixed-port: 7899\ntun:\n  enable: true\n  stack: mixed\n"), 0o600)
	if got := coreDevice(cfg); got != winDefaultDevice {
		t.Errorf("no device: %q", got)
	}
	os.WriteFile(cfg, []byte("tun:\n  enable: true\n  device: bowel-tun\n"), 0o600)
	if got := coreDevice(cfg); got != "bowel-tun" {
		t.Errorf("device: %q", got)
	}
	if got := configArg(launcherArgs(appRef{1, 2, 3, 4}, `C:\P\mihomo.exe`, `C:\core`)[4:]); got != `C:\core\config.yaml` {
		t.Errorf("config %q", got)
	}
}

func TestFirewallRule(t *testing.T) {
	core := `C:\ProgramData\bowel\tun\S-1-5-21-1-2-3-1001\mihomo.exe`
	name := ruleName(core)
	if name != "bowel-gateway-S-1-5-21-1-2-3-1001" || strings.ContainsAny(name, " \"") {
		t.Errorf("name %q", name)
	}
	if got := addRule(name, core); got != `advfirewall firewall add rule name=bowel-gateway-S-1-5-21-1-2-3-1001 dir=in action=allow enable=yes profile=any program="`+core+`"` {
		t.Errorf("add %s", got)
	}
}

// fakeNet is the system as the forwarder sees it.
type fakeNet struct {
	mu     sync.Mutex
	ads    []fwdAdapter
	fwd    map[uint32]bool
	setErr map[uint32]error
	netsh  []string
}

func (n *fakeNet) install(t *testing.T) {
	old := []any{fwdAdapters, fwdGet, fwdSet, fwdNetsh, fwdEvery}
	t.Cleanup(func() {
		fwdAdapters, fwdGet, fwdSet, fwdNetsh, fwdEvery = old[0].(func() []fwdAdapter), old[1].(func(uint32) (bool, error)),
			old[2].(func(uint32, bool) error), old[3].(func(string) error), old[4].(time.Duration)
	})
	fwdAdapters = func() []fwdAdapter { n.mu.Lock(); defer n.mu.Unlock(); return slices.Clone(n.ads) }
	fwdGet = func(i uint32) (bool, error) { n.mu.Lock(); defer n.mu.Unlock(); return n.fwd[i], nil }
	fwdSet = func(i uint32, on bool) error {
		n.mu.Lock()
		defer n.mu.Unlock()
		if err := n.setErr[i]; err != nil {
			return err
		}
		n.fwd[i] = on
		return nil
	}
	fwdNetsh = func(p string) error {
		n.mu.Lock()
		defer n.mu.Unlock()
		n.netsh = append(n.netsh, strings.Fields(p)[2])
		return nil
	}
}

// The forwarder turns on what is off while wanted, takes TUN's adapter
// when it comes, and puts back only what it changed: an adapter that
// already forwarded stays as it was.
func TestForwarderPutsBack(t *testing.T) {
	n := &fakeNet{
		ads: []fwdAdapter{
			{Name: "Ethernet", Index: 4, Type: ifTypeEthernet, Up: true, Gateways: []string{"192.168.1.1"}},
			{Name: "Wi-Fi", Index: 7, Type: ifTypeWiFi, Up: true, Gateways: []string{"10.0.0.1"}},
		},
		fwd:    map[uint32]bool{7: true},
		setErr: map[uint32]error{},
	}
	n.install(t)
	f := &forwarder{core: `C:\P\b\tun\S\mihomo.exe`, rule: "r", on: map[uint32]bool{}}
	f.tick(true)
	if !n.fwd[4] || !n.fwd[7] || !f.ruled || !slices.Equal(n.netsh, []string{"delete", "add"}) {
		t.Fatalf("on: %v, netsh %v", n.fwd, n.netsh)
	}
	n.ads = append(n.ads, fwdAdapter{Name: winDefaultDevice, Index: 30, Type: ifTypePropVirtual, Up: true})
	f.tick(true)
	if !n.fwd[30] || len(n.netsh) != 2 {
		t.Fatalf("TUN came: %v, netsh %v", n.fwd, n.netsh)
	}
	f.tick(false)
	if n.fwd[4] || !n.fwd[7] || n.fwd[30] || f.ruled || n.netsh[2] != "delete" {
		t.Errorf("off: %v, netsh %v", n.fwd, n.netsh)
	}
	f.tick(false)
	if len(n.netsh) != 3 {
		t.Errorf("a second off ran netsh: %v", n.netsh)
	}
}

// An adapter that refused is tried again at the next look, and never put
// back: it was not changed.
func TestForwarderRetries(t *testing.T) {
	n := &fakeNet{
		ads:    []fwdAdapter{{Name: "Ethernet", Index: 4, Type: ifTypeEthernet, Up: true, Gateways: []string{"192.168.1.1"}}},
		fwd:    map[uint32]bool{},
		setErr: map[uint32]error{4: errors.New("access denied")},
	}
	n.install(t)
	f := &forwarder{rule: "r", on: map[uint32]bool{}}
	f.tick(true)
	if n.fwd[4] || f.on[4] {
		t.Fatal("turned on")
	}
	delete(n.setErr, 4)
	f.tick(true)
	if !n.fwd[4] || !f.on[4] {
		t.Fatal("not retried")
	}
}

// The forwarder follows wanted as it runs, and stop puts everything back.
func TestForwarderRuns(t *testing.T) {
	n := &fakeNet{
		ads: []fwdAdapter{{Name: "Ethernet", Index: 4, Type: ifTypeEthernet, Up: true, Gateways: []string{"192.168.1.1"}}},
		fwd: map[uint32]bool{}, setErr: map[uint32]error{},
	}
	n.install(t)
	fwdEvery = 5 * time.Millisecond
	var mu sync.Mutex
	want := false
	f := newForwarder(func() bool { mu.Lock(); defer mu.Unlock(); return want }, `C:\P\mihomo.exe`, nil)
	on := func() bool { v, _ := fwdGet(4); return v }
	wait := func(v bool) {
		t.Helper()
		for deadline := time.Now().Add(2 * time.Second); on() != v; time.Sleep(time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("forwarding stayed %v", !v)
			}
		}
	}
	mu.Lock()
	want = true
	mu.Unlock()
	wait(true)
	f.stop()
	if on() {
		t.Error("stop left forwarding on")
	}
}
