package gateway

import (
	"errors"
	"testing"
	"time"
)

// Windows is a gateway: forwarding is asked of TUN's launcher, which
// answers by changing the LAN's adapter. Nothing is asked of the user.
func TestWindowsAsksTheLauncher(t *testing.T) {
	sys := OS()
	if !Supported() || !sys.Ready() {
		t.Fatal("the gateway reads as unsupported")
	}
	if err := sys.Prepare("p"); err != nil {
		t.Errorf("Prepare with nothing to install: %v", err)
	}
	n := sys.Network()
	t.Logf("network %+v, primary %q", n, PrimaryInterface())
	if n.Iface != "" && n.IP == "" {
		t.Errorf("an adapter with no address: %+v", n)
	}
	if _, err := sys.Forwarding(); err != nil {
		t.Errorf("Forwarding: %v", err)
	}

	oldF, oldG, oldW := winForward, winGet, winWait
	t.Cleanup(func() { winForward, winGet, winWait = oldF, oldG, oldW })
	winWait = 300 * time.Millisecond
	var asked []bool
	cur := false
	winForward = func(on bool) error { asked = append(asked, on); return nil }
	winGet = func(uint32) (bool, error) { return cur, nil }
	if n.Iface == "" {
		t.Skip("no LAN adapter to read")
	}
	// No launcher runs: the adapter does not follow, and that is said.
	if err := sys.SetForwarding(true); err == nil || len(asked) != 1 || !asked[0] {
		t.Errorf("SetForwarding with nothing following: %v, asked %v", err, asked)
	}
	cur = true
	if err := sys.SetForwarding(true); err != nil {
		t.Errorf("SetForwarding: %v", err)
	}
	winForward = func(bool) error { return errors.New("no event") }
	if err := sys.SetForwarding(false); err == nil {
		t.Error("an event that could not be set went unsaid")
	}
}

func TestWindowsKeepAwake(t *testing.T) {
	stop, err := OS().KeepAwake()
	if err != nil {
		t.Fatal(err)
	}
	stop()
	stop() // twice is fine
}
