//go:build ios

package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/iosvpn"
	"github.com/oboo/moho/internal/mihomo"
	"github.com/oboo/moho/internal/settings"
)

// On iOS the core runs in the VPN's tunnel, the app's Network Extension
// (mobile/ios/PacketTunnel), with mihomo linked in: an iOS app may start no
// program of its own. The app keeps its data in the App Group folder it
// shares with the tunnel, writes the core's config there as everywhere, and
// reaches the core's controller there once the tunnel is up; with the VPN
// off there is no core (core.ErrIdle). As on Android, taking the device
// over is the VPN alone: no system proxy to set, nothing to install. What
// iOS asks of the app and Android's does not (the tile, the notification,
// the apps left out) has no counterpart here.

const onAndroid = false

var (
	vpnOnce sync.Once
	vpn     iosvpn.VPN
	vpnErr  error
	// coreTun is tunKeyAnyFD of the config the running core started with.
	coreTun atomic.Pointer[string]
	// tunnel is the core the tunnel runs, while it is the manager's.
	tunnel atomic.Pointer[tunnelCore]
	// widgetShown is the state the widgets were last given (platformShown).
	widgetShown string
	widgetMu    sync.Mutex
	readyMu     sync.Mutex
)

func iosVPN() (iosvpn.VPN, error) {
	vpnOnce.Do(func() { vpn, vpnErr = iosvpn.NewVPN() })
	return vpn, vpnErr
}

func init() {
	if appleTV {
		forgetVPN = func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if v, err := iosVPN(); err != nil {
				log.Println("ios: no VPN module:", err)
			} else if err := v.Remove(ctx); err != nil {
				log.Println("ios: removing the VPN:", err)
			}
		}
	}
	// The App Group's folder is the data folder, before newApp opens it, for
	// the tunnel reads the config and the files it names from there. Without
	// one (the simulator, a build signed without the group) the app's own.
	platformData = func() {
		v, err := iosVPN()
		if err != nil {
			log.Println("ios: no VPN module:", err)
			return
		}
		// What the Flutter app kept outside the group, for migrateFlutter:
		// its gallery's skins beside the app's own data folder, and its
		// choices in UserDefaults.
		if own, err := mygo.App.Path(mygo.PathUserData); err == nil {
			flutterIOS.appSupport = filepath.Dir(own)
		}
		flutterIOS.prefs = func() map[string]string {
			var m map[string]string
			if s := v.FlutterPrefs(); s != "" {
				_ = json.Unmarshal([]byte(s), &m)
			}
			return m
		}
		flutterIOS.forget = v.ForgetFlutterPrefs
		if dir := v.GroupDir(); dir != "" {
			mygo.App.SetPath(mygo.PathUserData, dir)
		}
		if appleTV {
			// What the system emptied the folder of, before anything opens it.
			dir, err := mygo.App.Path(mygo.PathUserData)
			if err != nil {
				log.Println("keep:", err)
				return
			}
			if n, err := restoreKept(dir, v.Kept()); err != nil {
				log.Println("keep: restoring:", err)
			} else if n > 0 {
				log.Printf("keep: %d files were gone and are back", n)
			}
		}
	}
}

// platformCore stands for the core, which is the tunnel's: the manager
// wants a file that is there, and starts nothing from it (Spawn).
func platformCore() string {
	exe, _ := os.Executable()
	return exe
}

// platformSetup makes the core the tunnel's.
func platformSetup(a *App) {
	// The config is a phone's (core.BuildConfig with TunFD), and names the
	// descriptor the tunnel started the core with; until it says which, any
	// number, which the tunnel replaces with its own.
	core.TunFD = tunFD(a.core.Dir)
	lockTunnel(a)
	osTun.installed = func(string) bool { return true }
	osTun.needsRule = func(string) bool { return false }
	osTun.install = func(string, string) error { return nil }
	osTun.linkDNS = func(context.Context) (bool, bool) { return true, true }
	osTun.firewall = func() bool { return false }
	a.tunBin = a.coreBin
	a.core.SetBin(a.coreBin)
	// No core in the app to run `mihomo -t`: the tunnel's core refuses what
	// it can't load, as it starts or reloads.
	a.core.Tester = func(string) error { return nil }
	a.core.Attach = nil
	// A reload that changes the TUN closes the tunnel's descriptor
	// (core.TunKey), and one without TUN is the VPN off: the tunnel starts
	// anew, or stops.
	a.core.Renew = func(cfg []byte) bool {
		started := coreTun.Load()
		return started == nil || *started != tunKeyAnyFD(cfg)
	}
	a.core.Spawn = func(string) (core.Process, error) { return startTunnel(a) }
	a.core.KeepSocket = true
	mygo.Power.OnSuspend(func() { a.setAway(true) })
	mygo.Power.OnResume(func() {
		a.setAway(false)
		go a.vpnChangedAway()
	})
	if st := a.settings.Get(); st.SystemProxy {
		_, _ = a.settings.Update(func(s *settings.Settings) { s.SystemProxy, s.Tun = false, true })
	}
}

// lockTunnel gives the tunnel's core a config with no port open
// (tunnelConfig), and the app's probes the login of the one listener left,
// theirs. The password is new each run, as on Android (lockCore).
func lockTunnel(a *App) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err) // no randomness: no lock worth having
	}
	l := droidLock{Pass: hex.EncodeToString(b)}
	coreFinish = func(cfg map[string]any) error { return tunnelConfig(cfg, l) }
	login := url.UserPassword(droidUser, l.Pass)
	a.loc.Login = func() *url.Userinfo { return login }
}

// platformTakeOver has takeover follow what the widget, Control Center or the
// system's settings did to the VPN while the app was gone, before the first
// config is applied, which would undo it. The tunnel itself outlives the
// app, and Spawn finds it.
func platformTakeOver(a *App) {
	v, err := iosVPN()
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	status, err := v.Status(ctx)
	if err != nil {
		return // the simulator: there is no tunnel
	}
	_, gone := os.Stat(filepath.Join(a.core.Dir, stoppedFile))
	switch vpnWhileGone(status, gone == nil, a.takeoverOn(a.settings.Get())) {
	case "on":
		_, err = a.settings.Update(func(s *settings.Settings) { *s = readySettings(*s) })
	case "off":
		_, err = a.settings.Update(func(s *settings.Settings) { s.Paused = true })
	}
	if err != nil {
		log.Println("ios: the VPN changed while the app was gone:", err)
	}
}

// vpnChangedAway is platformTakeOver for an app that was in the background,
// where it may have missed the change (tunnelEvent). A tunnel the app itself
// is starting, which waits for the user's word in the system's settings, is
// off and has not gone off.
func (a *App) vpnChangedAway() {
	v, err := iosVPN()
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	p := tunnel.Load()
	status, err := v.Status(ctx)
	if err != nil {
		return
	}
	if status == "on" || status == "off" && p != nil && p.wasUp() {
		a.tunnelEvent(status, "")
	}
}

// platformShown leaves what the widgets show, once for each change of it: a
// node or a mode picked, the language, and the skin and the theme color, which
// they draw with. An Apple TV has none.
func platformShown(_ *App, s Snapshot) {
	if appleTV {
		return
	}
	v, err := iosVPN()
	if err != nil {
		return
	}
	b, err := json.Marshal(widgetOf(s))
	if err != nil {
		return
	}
	widgetMu.Lock()
	defer widgetMu.Unlock()
	if state := string(b); state != widgetShown {
		widgetShown = state
		v.SetWidget(state)
	}
}

// writeReady writes readyConfig, for a start the app does not make. An Apple
// TV that hasn't bought the VPN is left none.
func (a *App) writeReady() {
	if appleTV && !a.owns(tvProduct) {
		readyMu.Lock()
		defer readyMu.Unlock()
		if err := os.Remove(filepath.Join(a.core.Dir, readyConfig)); err != nil && !os.IsNotExist(err) {
			log.Println("ios: the config for a start from outside:", err)
		}
		return
	}
	s := readySettings(a.settings.Get())
	env := a.devEnv()
	env.LocalDNS = a.localDNS(s, env, false)
	b, err := a.buildConfig(s, overlayOf(s, env), a.sourceRouting(s))
	if err == nil {
		readyMu.Lock()
		defer readyMu.Unlock()
		path := filepath.Join(a.core.Dir, readyConfig)
		if err = os.WriteFile(path+".next", b, 0o600); err == nil {
			err = os.Rename(path+".next", path)
		}
	}
	if err != nil {
		log.Println("ios: the config for a start from outside:", err)
	}
}

// platformStart follows the tunnel as the system's side changes it: the
// switch in the Settings app, another VPN taking over, a failure.
func platformStart(a *App) {
	v, err := iosVPN()
	if err != nil {
		return
	}
	sub := v.OnStatus(func(status, reason string) {
		go a.tunnelEvent(status, reason) // off the main thread, where the callback runs
	})
	_ = sub // for the process's life
	if appleTV {
		go a.refill()
		go keepLoop(a.dataDir, v.Keep)
	}
}

// keepLoop has an Apple TV keep what the user set up (app_tvkeep.go): every
// change within keepEvery, and at once as the app leaves the screen, after
// which the system may end it.
func keepLoop(dir string, keep func([]byte)) {
	k := &keeper{dir: dir, keep: keep}
	left := make(chan struct{}, 1)
	mygo.Power.OnSuspend(func() {
		select {
		case left <- struct{}{}:
		default:
		}
	})
	for {
		k.look()
		select {
		case <-left:
		case <-time.After(keepEvery):
		}
	}
}

// platformUseCore does nothing: the apply itself starts or stops the
// tunnel (Renew, Spawn).
func platformUseCore(*App, settings.Settings) {}

// startTunnel is the manager's Spawn: the tunnel, started for the config
// about to run, or taken as it runs when it is up already or on its way (the
// app opened again with the VPN on, or Control Center or the widget turned it
// on).
func startTunnel(a *App) (core.Process, error) {
	cfg, _ := os.ReadFile(a.core.ConfigPath())
	key := tunKeyAnyFD(cfg)
	plan, settle := vpnSpawnPlan(key != "", a.tunWanted(a.settings.Get()))
	if settle {
		go a.settleVPN()
	}
	switch plan {
	case "stale":
		return nil, errors.New(i18n.T("VPN 还没建立就被关掉了", "The VPN was turned off before it came up"))
	case "plain":
		coreTun.Store(&key)
		go a.writeReady()
		return nil, core.ErrIdle // no VPN, no core
	}
	if err := a.vpnStart(); err != nil { // an Apple TV that hasn't bought it
		a.mon.Note("ios: VPN did not start: " + err.Error())
		stopVPN() // one the system started before the app opened
		return nil, err
	}
	v, err := iosVPN()
	if err != nil {
		return nil, err
	}
	// Long enough for the user to read the system's dialog the first time.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	p := &tunnelCore{vpn: v, up: make(chan struct{}), done: make(chan struct{})}
	tunnel.Store(p)
	was, err := v.Status(ctx)
	if err == nil && was == "on" {
		p.markUp(a.core.Dir)
		a.takeTunnel(ctx)
		coreTun.Store(&key)
		return p, nil
	}
	outside := err == nil && was == "connecting"
	if outside {
		go p.watch(ctx, a.core.Dir) // it may be up before the app hears of it
	} else if err := v.Start(ctx, a.settings.Get().VPNOnDemand); err != nil {
		tunnel.CompareAndSwap(p, nil)
		// Refused, or no tunnel to start (the simulator): takeover goes
		// off, as the switch is to show, and nothing asks again until the
		// user turns it on.
		if _, uerr := a.vpnRefused(); uerr == nil {
			go a.settleVPN()
		}
		a.mon.Note("ios: VPN did not start: " + err.Error())
		return nil, fmt.Errorf("VPN: %w", err)
	}
	// The manager waits for the controller once this returns: not before
	// the tunnel is up, which the user's dialog may hold.
	select {
	case <-p.up:
	case <-p.done:
		if err := p.err(); err != nil {
			return nil, err
		}
		return nil, errors.New(i18n.T("VPN 没有建立", "The VPN did not come up"))
	case <-ctx.Done():
		p.Stop()
		return nil, errors.New(i18n.T("VPN 没有建立", "The VPN did not come up"))
	}
	if outside {
		a.takeTunnel(ctx)
	}
	coreTun.Store(&key)
	return p, nil
}

// stopVPN stops a tunnel that runs, if one does.
func stopVPN() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if v, err := iosVPN(); err != nil {
		log.Println("ios: no VPN module:", err)
	} else if err := v.Stop(ctx); err != nil {
		log.Println("ios: stopping the VPN:", err)
	}
}

// takeTunnel gives a tunnel this run of the app did not start the config about
// to run: it has that of the run that wrote it, with that run's probe login.
func (a *App) takeTunnel(ctx context.Context) {
	cfg, err := os.ReadFile(a.core.ConfigPath())
	if err == nil {
		if b, changed := withTunFD(cfg, core.TunFD); changed {
			err = os.WriteFile(a.core.ConfigPath(), b, 0o600)
		}
	}
	// The core opens its controller beside its start, maybe a moment after.
	for end := time.Now().Add(3 * time.Second); err == nil; time.Sleep(200 * time.Millisecond) {
		rerr := reloadTunnel(ctx, a)
		if rerr == nil {
			return
		}
		if time.Now().After(end) {
			err = rerr
		}
	}
	log.Println("ios: the tunnel's core did not take the config:", err)
	a.mon.Note("ios: the tunnel's core did not take the config: " + err.Error())
}

// reloadTunnel has the core the tunnel runs load the config at ConfigPath,
// which names the descriptor the tunnel started it with.
func reloadTunnel(ctx context.Context, a *App) error {
	f := a.core.ControllerFields()
	var c *mihomo.Client
	if s, _ := f["external-controller-unix"].(string); s != "" {
		c = mihomo.NewUnix(s)
	} else {
		addr, _ := f["external-controller"].(string)
		secret, _ := f["secret"].(string)
		c = mihomo.NewTCP(addr, secret)
	}
	return c.Reload(ctx, a.core.ConfigPath())
}

// tunnelEvent does what a change of the tunnel's status asks.
func (a *App) tunnelEvent(status, reason string) {
	p := tunnel.Load()
	switch status {
	case "on":
		if p != nil {
			p.markUp(a.core.Dir)
		} else {
			core.TunFD = tunFD(a.core.Dir) // for the config that takes it over
		}
	case "off":
		if p != nil {
			tunnel.CompareAndSwap(p, nil)
			p.end(reason)
		}
	default:
		return
	}
	if reason != "" {
		log.Println("ios: the VPN went off:", reason)
		a.mon.Note("ios: VPN went off: " + reason)
	}
	s := a.settings.Get()
	failed := a.core.Status().State == core.Failed
	var err error
	switch vpnEventAction(status, a.takeoverOn(s), a.tunWanted(s), p != nil, failed) {
	case "takeover on":
		if err = a.setTakeover(true); tvLocked(err) {
			forgetVPN() // turned on in the system's settings, unbought
		}
	case "takeover off":
		err = a.setTakeover(false)
	case "apply":
		err = a.applyConfigIfChanged()
	}
	if err != nil {
		log.Println("ios: VPN", status+":", err)
		a.mon.Note("ios: VPN " + status + ": " + err.Error())
		if status == "on" {
			a.showFailed()
		}
	}
}

// showFailed has the widgets and Control Center say that the VPN did not
// start: one they turned on, which the app could not take over and turned off.
func (a *App) showFailed() {
	if err := os.WriteFile(filepath.Join(a.core.Dir, failedFile), nil, 0o600); err != nil {
		log.Println("ios:", err)
	}
	widgetMu.Lock()
	widgetShown = "" // have them look again
	widgetMu.Unlock()
	a.emitAgain()
}

// tunFD is the descriptor the tunnel last started the core with, which it
// writes beside the config (mobile/bridge/tunnel); 3 before any did.
func tunFD(dir string) int {
	b, err := os.ReadFile(filepath.Join(dir, "tun.fd"))
	if err == nil {
		if fd, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && fd > 0 {
			return fd
		}
	}
	return 3
}

// tunnelCore is the core the tunnel runs, as the manager waits for it and
// ends it: up once the tunnel is, done once it is off.
type tunnelCore struct {
	vpn      iosvpn.VPN
	up, done chan struct{}
	upOnce   sync.Once
	endOnce  sync.Once
	reason   string
}

func (c *tunnelCore) markUp(dir string) {
	c.upOnce.Do(func() {
		core.TunFD = tunFD(dir) // what the next config names
		close(c.up)
	})
}

// watch asks for the status of a tunnel that was on its way up when the app
// found it, until it is up or off.
func (c *tunnelCore) watch(ctx context.Context, dir string) {
	for {
		switch st, err := c.vpn.Status(ctx); {
		case err != nil:
			return
		case st == "on":
			c.markUp(dir)
			return
		case st == "off":
			time.Sleep(time.Second) // tunnelEvent knows why
			c.end("")
			return
		}
		select {
		case <-c.up:
			return
		case <-c.done:
			return
		case <-time.After(300 * time.Millisecond):
		}
	}
}

// wasUp is whether the tunnel came up.
func (c *tunnelCore) wasUp() bool {
	select {
	case <-c.up:
		return true
	default:
		return false
	}
}

func (c *tunnelCore) end(reason string) {
	c.endOnce.Do(func() {
		c.reason = reason
		close(c.done)
	})
}

func (c *tunnelCore) err() error {
	if c.reason == "" {
		return nil
	}
	return errors.New(c.reason)
}

// Pid is none: the tunnel is the system's process, not one to signal.
func (c *tunnelCore) Pid() int { return 0 }

func (c *tunnelCore) Wait() error {
	<-c.done
	return c.err()
}

// Stop asks the system to stop the tunnel; asked again, it asks again.
func (c *tunnelCore) Stop() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := c.vpn.Stop(ctx); err != nil {
		log.Println("ios: stopping the VPN:", err)
	}
}
