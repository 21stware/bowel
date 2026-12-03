package tun

// The launcher's part of the gateway on Windows (see forward_windows.go),
// apart from the calls only Windows has, so that every system's tests
// read it.

import (
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// forwarder is the launcher's side of it.
type forwarder struct {
	wanted func() bool // the app's event is set
	core   string      // the core's file, which the firewall rule lets in
	config string      // the core's config, which may name TUN's adapter
	rule   string      // the firewall rule's name

	on    map[uint32]bool // adapters this turned forwarding on for
	ruled bool            // the rule is added

	quit, done chan struct{}
}

// fwdAdapter is an adapter as the forwarder needs it.
type fwdAdapter struct {
	Name     string
	Index    uint32
	Type     uint32 // IF_TYPE_*
	Up       bool
	Gateways []string
}

// What the forwarder does to the system: Windows' (forward_windows.go),
// or the tests'.
var (
	fwdAdapters func() []fwdAdapter
	fwdGet      func(index uint32) (bool, error)
	fwdSet      func(index uint32, on bool) error
	fwdNetsh    func(params string) error
	fwdEvery    = time.Second
)

// newForwarder starts watching wanted for the core at core, started with
// args.
func newForwarder(wanted func() bool, core string, args []string) *forwarder {
	f := &forwarder{wanted: wanted, core: core, config: configArg(args), rule: ruleName(core),
		on: map[uint32]bool{}, quit: make(chan struct{}), done: make(chan struct{})}
	go f.run()
	return f
}

func (f *forwarder) run() {
	defer close(f.done)
	t := time.NewTicker(fwdEvery)
	defer t.Stop()
	for {
		f.tick(f.wanted())
		select {
		case <-f.quit:
			f.tick(false)
			return
		case <-t.C:
		}
	}
}

// stop puts back what the forwarder changed, and waits for it.
func (f *forwarder) stop() {
	close(f.quit)
	<-f.done
}

// tick makes the system follow want. Adapters come and go (TUN's comes a
// moment after the core starts), so each look turns on those that are off.
func (f *forwarder) tick(want bool) {
	if !want {
		for idx := range f.on {
			_ = fwdSet(idx, false)
			delete(f.on, idx)
		}
		if f.ruled {
			_ = fwdNetsh(deleteRule(f.rule))
			f.ruled = false
		}
		return
	}
	for _, idx := range forwardTargets(fwdAdapters(), coreDevice(f.config)) {
		if on, err := fwdGet(idx); err != nil || on {
			continue // not this one's to put back
		}
		if fwdSet(idx, true) == nil {
			f.on[idx] = true
		}
	}
	if !f.ruled {
		_ = fwdNetsh(deleteRule(f.rule)) // one a launcher that crashed left
		f.ruled = fwdNetsh(addRule(f.rule, f.core)) == nil
	}
}

const (
	ifTypeEthernet    = 6  // IF_TYPE_ETHERNET_CSMACD
	ifTypeWiFi        = 71 // IF_TYPE_IEEE80211
	ifTypePropVirtual = 53 // IF_TYPE_PROP_VIRTUAL: Wintun's
)

// forwardTargets are the adapters to forward on: those on a LAN (Ethernet
// or Wi-Fi, up, with an IPv4 router) and TUN's, the virtual one called
// device. A VPN's adapter or a virtual switch is none of them.
func forwardTargets(ads []fwdAdapter, device string) []uint32 {
	var out []uint32
	for _, a := range ads {
		if !a.Up || a.Index == 0 {
			continue
		}
		lan := (a.Type == ifTypeEthernet || a.Type == ifTypeWiFi) && hasIPv4(a.Gateways)
		tun := a.Type == ifTypePropVirtual && device != "" && strings.EqualFold(a.Name, device)
		if lan || tun {
			out = append(out, a.Index)
		}
	}
	return out
}

func hasIPv4(addrs []string) bool {
	for _, a := range addrs {
		if strings.Contains(a, ".") {
			return true
		}
	}
	return false
}

// winDefaultDevice is what the core calls TUN's adapter on Windows when the
// config names none.
const winDefaultDevice = "Meta"

// coreDevice is the name of TUN's adapter in the core's config at path.
func coreDevice(path string) string {
	var cfg struct {
		Tun struct {
			Device string `yaml:"device"`
		} `yaml:"tun"`
	}
	if b, err := os.ReadFile(path); err == nil && yaml.Unmarshal(b, &cfg) == nil && cfg.Tun.Device != "" {
		return cfg.Tun.Device
	}
	return winDefaultDevice
}

// configArg is the config the core is started with: what follows -f.
func configArg(args []string) string {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "-f" {
			return args[i+1]
		}
	}
	return ""
}

// ruleName is the firewall rule's: one per copy of the core, which is one
// per user (its directory is named by the user's SID).
func ruleName(core string) string {
	dir := winDir(core)
	if i := strings.LastIndexAny(dir, `\/`); i >= 0 {
		dir = dir[i+1:]
	}
	return "bowel-gateway-" + dir
}

// addRule lets what comes in to the core through, on every profile: the
// LAN a gateway serves is often one Windows calls public.
func addRule(name, core string) string {
	return `advfirewall firewall add rule name=` + name + ` dir=in action=allow enable=yes profile=any program="` + core + `"`
}

func deleteRule(name string) string {
	return `advfirewall firewall delete rule name=` + name
}
