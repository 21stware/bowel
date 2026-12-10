//go:build android

package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"

	"github.com/egoist/mygo"
	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/droidvpn"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
)

// On Android the core is the mihomo the app ships as libmihomo.so, run as a
// child from nativeLibraryDir, the one place an app may run its files. Taking
// the device over is TUN alone, which VpnService makes: the core is handed
// its descriptor as fd 3 and reads it (core.TunFD), and makes no device of its
// own. There is no system proxy to set, and no installation to ask for.

const onAndroid = true

var (
	// vpnCoreUp is whether the core running is spawnWithVPN's, reading the
	// VPN's descriptor.
	vpnCoreUp atomic.Bool
	// coreTun is the core.TunKey of the config the running core started
	// with: "" for one without the VPN (renewVPNCore).
	coreTun atomic.Pointer[string]
	vpnOnce sync.Once
	vpn     droidvpn.VPN
	vpnErr  error
)

func androidVPN() (droidvpn.VPN, error) {
	vpnOnce.Do(func() { vpn, vpnErr = droidvpn.NewVPN() })
	return vpn, vpnErr
}

// platformCore is the core the app ships.
func platformCore() string {
	v, err := androidVPN()
	if err != nil {
		log.Println("android: no VPN module:", err)
		return ""
	}
	return filepath.Join(v.LibDir(), "libmihomo.so")
}

// platformSetup makes the app's TUN Android's.
func platformSetup(a *App) {
	core.TunFD = 3
	lockCore(a) // every listener asks for a login (app_android_listen.go)
	osTun.installed = func(string) bool { return true }
	osTun.needsRule = func(string) bool { return false }
	osTun.install = func(string, string) error { return nil }
	osTun.linkDNS = func(context.Context) (bool, bool) { return true, true }
	osTun.firewall = func() bool { return false }
	a.tunBin = a.coreBin
	a.core.SetBin(a.coreBin)
	// A reload can't change the core's TUN (core.TunKey), nor take it up or
	// down: such a config starts a new core, decided under Apply's lock.
	a.core.Renew = func(cfg []byte) bool { return renewVPNCore(coreTun.Load(), cfg) }
	a.core.Spawn = func(bin string) (core.Process, error) {
		// The config about to start says whether the VPN is in it, not the
		// settings, which may have changed since it was built (a tap on and
		// off at once): a core without the VPN on a config with it would
		// make mihomo read fd 3, which is no device.
		cfg, _ := os.ReadFile(a.core.ConfigPath())
		key := core.TunKey(cfg)
		plan, settle := vpnSpawnPlan(key != "", a.tunWanted(a.settings.Get()))
		if settle {
			go a.settleVPN()
		}
		switch plan {
		case "stale":
			return nil, errors.New(i18n.T("VPN 还没建立就被关掉了", "The VPN was turned off before it came up"))
		case "plain":
			coreTun.Store(&key)
			return nil, nil // the manager runs it as its child, with no TUN
		}
		p, err := spawnWithVPN(a, bin)
		if err != nil {
			// The log the user can read (活动 › 日志): why the VPN's core is not up.
			a.mon.Note("android: VPN core did not start: " + err.Error())
			log.Println("android: VPN core did not start:", err)
			return nil, err
		}
		coreTun.Store(&key)
		return p, nil
	}
	a.core.Attach = nil
	// The background is Power's suspend on a phone, and coming back its
	// resume. With the VPN on, a foreground service keeps the process
	// running there: what only the window needs slows down (setAway).
	mygo.Power.OnSuspend(func() { a.setAway(true) })
	mygo.Power.OnResume(func() { a.setAway(false) })
	// A system proxy chosen before (or from the desktop's choice of two) is
	// the VPN here.
	if st := a.settings.Get(); st.SystemProxy {
		_, _ = a.settings.Update(func(s *settings.Settings) { s.SystemProxy, s.Tun = false, true })
	}
}

// platformUseCore follows the settings on the system's side. A core that
// runs the other way than the config about to be applied, with the VPN or
// without, is started anew by the apply itself (core.Manager.Renew), under
// its lock: stopped here, before it, an apply already under way would
// start the core the old way.
func platformUseCore(a *App, s settings.Settings) {
	androidApply(a, s) // app_android_system.go
}

// spawnWithVPN brings the VPN up, asking the user the first time, and runs
// the core with its TUN descriptor as fd 3.
func spawnWithVPN(a *App, bin string) (core.Process, error) {
	v, err := androidVPN()
	if err != nil {
		return nil, err
	}
	ok, err := v.Prepare()
	if err != nil || !ok {
		// Refused, or no dialog to ask with (some TVs): takeover goes off,
		// as the switch is to show, and the core runs without the VPN once
		// this apply is done. Left on, every apply and every start of the
		// app would ask again, with no core meanwhile.
		if s, uerr := a.vpnRefused(); uerr == nil {
			v.SetWanted(false, !s.NoBootStart)
		}
		go a.settleVPN()
		if err != nil {
			log.Println("android: VPN permission:", err)
		}
		return nil, errors.New(i18n.T("没有允许 Bowel 建立 VPN", "The VPN permission was not given"))
	}
	args, dir, env := a.core.Args()
	// The core asks which app opened a connection here (its owner module,
	// in the mihomo mobile/android/build.sh builds), for app rules and the app a
	// connection shows; the VPN service answers.
	owners := filepath.Join(dir, "owner.sock")
	env = append(env, "BOWEL_OWNER_SOCKET="+owners)
	// mihomo drops the TUN's IPv6 address at each load when the phone has
	// no global IPv6 address of its own: moving between networks would
	// make a reload another TUN, which closes fd 3, and that no config
	// shows (core.TunKey). The address is the config's alone then; the
	// VPN routes no IPv6 to the device either way.
	env = append(env, "SKIP_SYSTEM_IPV6_CHECK=true")
	fd, err := v.Open(droidvpn.Options{Session: "Bowel", MTU: 1500, OwnerSocket: owners, Excluded: a.settings.Get().VPNExcluded})
	if err != nil {
		return nil, fmt.Errorf("VPN: %w", err)
	}
	tunFile := os.NewFile(uintptr(fd), "tun")
	logf, _ := os.OpenFile(filepath.Join(dir, "core.android.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if logf != nil {
		defer logf.Close() // a started core has its own
	}
	cmd := exec.Command(bin, args...)
	cmd.Dir, cmd.Env = dir, env
	cmd.ExtraFiles = []*os.File{tunFile} // fd 3, core.TunFD
	if logf != nil {
		cmd.Stdout, cmd.Stderr = logf, logf
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	if err := cmd.Start(); err != nil {
		tunFile.Close()
		_ = v.Shut()
		return nil, err
	}
	tunFile.Close() // the core has its own; the service keeps the device up
	vpnCoreUp.Store(true)
	return &vpnCore{cmd: cmd, vpn: v}, nil
}

// vpnCore is a core running on the VPN's descriptor: ending it takes the VPN
// down.
type vpnCore struct {
	cmd   *exec.Cmd
	vpn   droidvpn.VPN
	once  sync.Once
	err   error
	asked atomic.Bool
}

func (c *vpnCore) Pid() int { return c.cmd.Process.Pid }

func (c *vpnCore) Wait() error {
	c.once.Do(func() {
		c.err = c.cmd.Wait()
		vpnCoreUp.Store(false)
		_ = c.vpn.Shut()
	})
	return c.err
}

// Stop asks it to end, and kills it when asked again (the manager insists
// after stopGrace): a core that ignores SIGTERM would keep the VPN up with
// nothing it is to read.
func (c *vpnCore) Stop() {
	if c.asked.Swap(true) {
		_ = c.cmd.Process.Kill()
		return
	}
	_ = c.cmd.Process.Signal(syscall.SIGTERM)
}
