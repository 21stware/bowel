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
	vpnOnce   sync.Once
	vpn       droidvpn.VPN
	vpnErr    error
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
	a.core.Spawn = func(bin string) (core.Process, error) {
		if !a.tunWanted(a.settings.Get()) {
			return nil, nil // the manager runs it as its child, with no TUN
		}
		p, err := spawnWithVPN(a, bin)
		if err != nil {
			// The log the user can read (活动 › 日志): why the VPN's core is not up.
			a.mon.Note("android: VPN core did not start: " + err.Error())
			log.Println("android: VPN core did not start:", err)
		}
		return p, err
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

// platformUseCore stops a core that runs the other way than the settings
// now want, with the VPN or without: whether it reads a TUN descriptor is
// fixed at its start, so the config about to be applied starts it anew.
// Stopping one on the VPN takes the VPN down (vpnCore.Wait).
func platformUseCore(a *App, s settings.Settings) {
	androidApply(a, s) // app_android_system.go
	if a.tunWanted(s) != vpnCoreUp.Load() {
		a.core.Stop()
	}
}

// spawnWithVPN brings the VPN up, asking the user the first time, and runs
// the core with its TUN descriptor as fd 3.
func spawnWithVPN(a *App, bin string) (core.Process, error) {
	v, err := androidVPN()
	if err != nil {
		return nil, err
	}
	ok, err := v.Prepare()
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New(i18n.T("没有允许 Bowel 建立 VPN", "The VPN permission was not given"))
	}
	args, dir, env := a.core.Args()
	// The core asks which app opened a connection here (its owner module,
	// in mobile/android/build.sh's core), for app rules and the app a
	// connection shows; the VPN service answers.
	owners := filepath.Join(dir, "owner.sock")
	env = append(env, "BOWEL_OWNER_SOCKET="+owners)
	fd, err := v.Open(droidvpn.Options{Session: "Bowel", MTU: 1500, OwnerSocket: owners, Excluded: a.settings.Get().VPNExcluded})
	if err != nil {
		return nil, fmt.Errorf("VPN: %w", err)
	}
	tunFile := os.NewFile(uintptr(fd), "tun")
	logf, _ := os.OpenFile(filepath.Join(dir, "core.android.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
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
	if logf != nil {
		logf.Close()
	}
	return &vpnCore{cmd: cmd, vpn: v}, nil
}

// vpnCore is a core running on the VPN's descriptor: ending it takes the VPN
// down.
type vpnCore struct {
	cmd  *exec.Cmd
	vpn  droidvpn.VPN
	once sync.Once
	err  error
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

func (c *vpnCore) Stop() { _ = c.cmd.Process.Signal(syscall.SIGTERM) }
