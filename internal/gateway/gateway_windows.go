package gateway

import (
	"errors"
	"net"
	"net/netip"
	"runtime"
	"sync"
	"time"

	"golang.org/x/sys/windows"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/netif"
	"github.com/oboo/moho/internal/tun"
)

// OS is Windows.
//
// Windows forwards per adapter, both the LAN's and TUN's must forward,
// and changing either takes an elevated process; TUN's adapter is also
// made anew at each start of the core, and the firewall drops what the
// devices send to the core until a rule lets it in. No rule like a
// sudoers file lets the app do any of that unasked, so it is done by the
// process that is already elevated while TUN runs: the launcher of TUN's
// core (see the tun package's forward_windows.go), which the gateway only
// tells what it wants. Nothing more is asked of the user than TUN's own
// prompt, and what the launcher changed goes back when it ends.
//
// Forwarding reads the LAN's adapter, which anyone may: what the devices
// send arrives there.
func OS() System { return &windowsOS{} }

// Supported says whether this system can be made a gateway.
func Supported() bool { return true }

type windowsOS struct{}

// What the system does. Tests replace them.
var (
	winForward = tun.Forward
	winGet     = netif.Forwarding
	winWait    = 8 * time.Second // the launcher looks every second
)

func (w *windowsOS) Forwarding() (bool, error) {
	n := w.Network()
	if n.Iface == "" {
		return false, nil
	}
	a, ok := netif.ByName(n.Iface)
	if !ok {
		return false, nil
	}
	return winGet(a.Index)
}

// Ready: nothing needs installing, as long as TUN's core runs, which the
// gateway needs anyway.
func (w *windowsOS) Ready() bool { return true }

// SetForwarding tells the launcher, and waits for the LAN's adapter to
// follow.
func (w *windowsOS) SetForwarding(on bool) error {
	if err := winForward(on); err != nil {
		return err
	}
	for deadline := time.Now().Add(winWait); ; {
		if cur, err := w.Forwarding(); err == nil && cur == on {
			return nil
		}
		if time.Now().After(deadline) {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if on {
		return errors.New(i18n.T("IP 转发没有打开：TUN 的内核没在以管理员身份运行，或者没能更改网卡",
			"IP forwarding didn't turn on: TUN's core isn't running as administrator, or couldn't change the adapter"))
	}
	return errors.New(i18n.T("IP 转发没有关上，重启电脑后会还原", "IP forwarding didn't turn off; restarting the computer puts it back"))
}

// Prepare is never needed (Ready), but for TUN's installation, which
// asks on its own.
func (w *windowsOS) Prepare(prompt string, before ...tun.Step) error {
	if len(before) == 0 {
		return nil
	}
	return tun.Admin(prompt, before...)
}

var procSetThreadExecutionState = windows.NewLazySystemDLL("kernel32.dll").NewProc("SetThreadExecutionState")

const (
	esContinuous     = 0x80000000 // ES_CONTINUOUS
	esSystemRequired = 0x00000001 // ES_SYSTEM_REQUIRED
)

// KeepAwake keeps the system from sleeping while the display may: Windows
// holds the request for the thread that made it, so one thread is kept
// for it until stop.
func (w *windowsOS) KeepAwake() (func(), error) {
	ready, quit, done := make(chan error, 1), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if r, _, err := procSetThreadExecutionState.Call(esContinuous | esSystemRequired); r == 0 {
			ready <- err
			return
		}
		ready <- nil
		<-quit
		procSetThreadExecutionState.Call(esContinuous)
	}()
	if err := <-ready; err != nil {
		return nil, err
	}
	var once sync.Once
	return func() { once.Do(func() { close(quit); <-done }) }, nil
}

// AnswersDNS asks addr, and when nothing answers, looks at what is bound
// to its port instead. TUN's strict route, which keeps the system's
// queries from going around TUN, drops every query to port 53 that
// doesn't go through TUN but the core's own, this app's to the gateway's
// address among them, while the devices' come in and are answered: an
// unanswered query then says nothing of them. The core bound to the port,
// with nothing that would take the devices' queries before it, does.
func (w *windowsOS) AnswersDNS(addr string) bool {
	if answersDNS(addr, time.Second) {
		return true
	}
	ap, err := netip.ParseAddrPort(addr)
	return err == nil && coreTakesDNS(ap.Addr(), udpListeners(ap.Port()))
}

// onLAN says whether an adapter can be on the LAN: Ethernet or Wi-Fi, as
// Windows has it.
func onLAN(name string) bool { return netif.Physical(name) }

// Network leaves Firewall false: the launcher's rule lets the devices in,
// so there is nothing for the user to do about Windows' firewall.
func (w *windowsOS) Network() Network {
	n := Network{}
	if iface, router := netif.DefaultRoute(); iface != "" {
		if ifc, err := net.InterfaceByName(iface); err == nil {
			n.IP, n.Iface, n.Router = ifaceIPv4(ifc), iface, router
		}
	}
	if n.IP == "" {
		n = scanLAN()
	}
	if a, ok := netif.ByName(n.Iface); ok {
		n.WiFi, n.DHCP = netif.WiFi(a.Name), a.DHCP
	}
	return n
}

// PrimaryInterface is the adapter the machine reaches the network
// through, "" if it has none.
func PrimaryInterface() string {
	iface, _ := netif.DefaultRoute()
	return iface
}

// TunFirewall is Linux's: a firewall here does not filter what comes back
// on the TUN device.
func TunFirewall() bool { return false }
