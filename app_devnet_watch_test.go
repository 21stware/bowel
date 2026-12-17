package main

import (
	"context"
	"fmt"
	"net/netip"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/devnet"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/sysproxy"
)

func newWatchTestApp(t *testing.T) *App {
	t.Helper()
	dir, err := os.MkdirTemp("", "mh-watch")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	mygo.App.SetPath(mygo.PathUserData, dir)
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathUserData, "") })

	a, err := newApp()
	if err != nil {
		t.Fatal(err)
	}
	port, err := core.FreePort()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.settings.Update(func(s *settings.Settings) { s.MixedPort = port }); err != nil {
		t.Fatal(err)
	}
	a.headless = true
	return a
}

// TestDevLoopWatchImmediateAndSettled verifies that devLoop reacts immediately
// to devWatch notifications (instead of waiting for devEvery), still routes
// them through TunnelSettler (#621), respects away/tools ticks, and cancels
// the watcher cleanly on shutdown.
func TestDevLoopWatchImmediateAndSettled(t *testing.T) {
	savedProxy := osProxy
	osProxy.enable = func(string, int, []string) error { return nil }
	osProxy.disable = func() error { return nil }
	osProxy.snapshot = func() (sysproxy.Saved, error) { return sysproxy.Saved{}, nil }
	osProxy.restore = func(context.Context, sysproxy.Saved) error { return nil }
	defer func() { osProxy = savedProxy }()

	savedDetect, savedNow, savedWatch, savedFollowUp, savedIPv6 := devDetect, devNow, devWatch, devFollowUp, ipv6Watch
	defer func() {
		devDetect, devNow, devWatch, devFollowUp, ipv6Watch = savedDetect, savedNow, savedWatch, savedFollowUp, savedIPv6
	}()
	devFollowUp = 0

	var mu sync.Mutex
	curEnv := devnet.Env{PrimaryIface: "en0"}
	curNow := time.Now()
	synced := make(chan struct{}, 32)
	devDetect = func(context.Context, bool) devnet.Env {
		mu.Lock()
		e := curEnv
		mu.Unlock()
		select {
		case synced <- struct{}{}:
		default:
		}
		return e
	}
	devNow = func() time.Time {
		mu.Lock()
		n := curNow
		mu.Unlock()
		return n
	}
	ipv6Watch = &fakeIPv6{state: ipv6Down}

	events := make(chan struct{}, 1)
	watchCtxDone := make(chan struct{})
	devWatch = func(ctx context.Context) <-chan struct{} {
		go func() {
			<-ctx.Done()
			close(watchCtxDone)
		}()
		return events
	}

	a := newWatchTestApp(t)

	loopDone := make(chan struct{})
	go func() {
		defer close(loopDone)
		a.devLoop()
	}()
	defer func() {
		a.shutdown()
		<-loopDone
	}()

	trigger := func(d time.Duration, update func(*devnet.Env)) {
		t.Helper()
		a.dev.mu.Lock()
		prevAt := a.dev.at
		a.dev.mu.Unlock()
		mu.Lock()
		curNow = curNow.Add(d)
		update(&curEnv)
		mu.Unlock()
		events <- struct{}{}
		select {
		case <-synced:
		case <-time.After(2 * time.Second):
			t.Fatal("devLoop did not react immediately to devWatch event")
		}
		deadline := time.Now().Add(time.Second)
		for time.Now().Before(deadline) {
			a.dev.mu.Lock()
			at := a.dev.at
			a.dev.mu.Unlock()
			if at.After(prevAt) {
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
	}

	// 1. Tailscale connects: picked up immediately without waiting 20s.
	trigger(time.Second, func(e *devnet.Env) {
		e.Tailscale = devnet.Tailscale{
			Installed: true, State: "Running", Iface: "utun9",
			Suffix: "tail.corp.example.com", MagicDNS: true,
			SplitDNS: []devnet.SplitDNS{{Domain: "corp.example.com", Servers: []string{"10.1.1.1"}}},
		}
	})
	got := a.devEnv()
	if got.Tailscale.Iface != "utun9" || len(got.Tailscale.SplitDNS) != 1 {
		t.Fatalf("expected immediate Tailscale detection, got %+v", got.Tailscale)
	}
	// Watch events must not increment periodic tools ticks.
	if a.tools.ticks != 0 {
		t.Fatalf("tools.ticks=%d, want 0", a.tools.ticks)
	}

	// 2. Flapping tunnel delivered via devWatch still goes through TunnelSettler (#621).
	for i := range 6 {
		prefix := netip.MustParsePrefix(fmt.Sprintf("fd5c:%x:7c9b::/64", i+1))
		trigger(30*time.Second, func(e *devnet.Env) {
			e.VPNs = []devnet.Tunnel{{Iface: "utun5", Kind: "vpn", Prefixes: []netip.Prefix{prefix}}}
		})
		trigger(30*time.Second, func(e *devnet.Env) {
			e.VPNs = nil
		})
	}
	// One more flap with a new prefix: utun5 must be held out of devEnv().VPNs.
	trigger(30*time.Second, func(e *devnet.Env) {
		e.VPNs = []devnet.Tunnel{{Iface: "utun5", Kind: "vpn", Prefixes: []netip.Prefix{netip.MustParsePrefix("fd5c:ff:7c9b::/64")}}}
	})
	for _, v := range a.devEnv().VPNs {
		if v.Iface == "utun5" {
			t.Fatalf("flapping tunnel utun5 should be held by TunnelSettler, got %+v", a.devEnv().VPNs)
		}
	}

	// 3. Background/away suppresses devSync on watch events.
	a.away.Store(true)
	events <- struct{}{}
	select {
	case <-synced:
		t.Fatal("devSync ran while away was true")
	case <-time.After(100 * time.Millisecond):
	}
	a.away.Store(false)

	// 4. shutdown cancels devWatch's context and ends devLoop promptly.
	a.shutdown()
	select {
	case <-watchCtxDone:
	case <-time.After(time.Second):
		t.Fatal("shutdown did not cancel devWatch context")
	}
	select {
	case <-loopDone:
	case <-time.After(time.Second):
		t.Fatal("devLoop did not exit after shutdown")
	}
}

// TestDevLoopFollowUpCatchesLateSplitDNS verifies that when a VPN brings up
// routes first (firing AF_ROUTE) and registers split DNS shortly after (without
// another AF_ROUTE event), devLoop's follow-up check catches the split DNS
// without waiting for devEvery, and TunnelSettler merges both into one change.
func TestDevLoopFollowUpCatchesLateSplitDNS(t *testing.T) {
	savedProxy := osProxy
	osProxy.enable = func(string, int, []string) error { return nil }
	osProxy.disable = func() error { return nil }
	osProxy.snapshot = func() (sysproxy.Saved, error) { return sysproxy.Saved{}, nil }
	osProxy.restore = func(context.Context, sysproxy.Saved) error { return nil }
	defer func() { osProxy = savedProxy }()

	savedDetect, savedNow, savedWatch, savedFollowUp, savedIPv6 := devDetect, devNow, devWatch, devFollowUp, ipv6Watch
	defer func() {
		devDetect, devNow, devWatch, devFollowUp, ipv6Watch = savedDetect, savedNow, savedWatch, savedFollowUp, savedIPv6
	}()
	devFollowUp = 40 * time.Millisecond

	var mu sync.Mutex
	curEnv := devnet.Env{PrimaryIface: "en0"}
	curNow := time.Now()
	synced := make(chan struct{}, 32)
	devDetect = func(context.Context, bool) devnet.Env {
		mu.Lock()
		e := curEnv
		mu.Unlock()
		select {
		case synced <- struct{}{}:
		default:
		}
		return e
	}
	devNow = func() time.Time {
		mu.Lock()
		n := curNow
		mu.Unlock()
		return n
	}
	ipv6Watch = &fakeIPv6{state: ipv6Down}

	events := make(chan struct{}, 1)
	devWatch = func(context.Context) <-chan struct{} { return events }

	a := newWatchTestApp(t)

	loopDone := make(chan struct{})
	go func() {
		defer close(loopDone)
		a.devLoop()
	}()
	defer func() {
		a.shutdown()
		<-loopDone
	}()

	waitSync := func(prevAt time.Time) time.Time {
		t.Helper()
		select {
		case <-synced:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for devSync")
		}
		deadline := time.Now().Add(time.Second)
		for time.Now().Before(deadline) {
			a.dev.mu.Lock()
			at := a.dev.at
			a.dev.mu.Unlock()
			if at.After(prevAt) {
				return at
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatal("timed out waiting for detectDev to store env")
		return prevAt
	}

	vpn := devnet.Tunnel{Iface: "utun6", Kind: "vpn", Prefixes: []netip.Prefix{netip.MustParsePrefix("10.8.0.0/16")}}
	resolver := devnet.Resolver{Domain: "corp.example", Servers: []string{"10.8.0.53"}, Iface: "utun6"}

	var at time.Time
	// Two full on/off cycles where routes arrive on AF_ROUTE and split DNS
	// arrives before the follow-up check (no second AF_ROUTE event).
	for round := range 2 {
		mu.Lock()
		curNow = curNow.Add(time.Minute)
		curEnv = devnet.Env{PrimaryIface: "en0", VPNs: []devnet.Tunnel{vpn}}
		mu.Unlock()
		events <- struct{}{}
		at = waitSync(at)
		if got := a.devEnv(); len(got.VPNs) != 1 || len(got.Resolvers) != 0 {
			t.Fatalf("round %d routes-only: %+v", round, got)
		}

		// Split DNS appears 3s later; the scheduled follow-up catches it.
		mu.Lock()
		curNow = curNow.Add(3 * time.Second)
		curEnv.Resolvers = []devnet.Resolver{resolver}
		mu.Unlock()
		at = waitSync(at)
		if got := a.devEnv(); len(got.VPNs) != 1 || len(got.Resolvers) != 1 || got.Resolvers[0].Domain != "corp.example" {
			t.Fatalf("round %d follow-up missed late split DNS: %+v", round, got)
		}

		// Disconnect on AF_ROUTE, wait for initial sync + follow-up sync.
		mu.Lock()
		curNow = curNow.Add(time.Minute)
		curEnv = devnet.Env{PrimaryIface: "en0"}
		mu.Unlock()
		events <- struct{}{}
		at = waitSync(at)
		at = waitSync(at)
		if got := a.devEnv(); len(got.VPNs) != 0 || len(got.Resolvers) != 0 {
			t.Fatalf("round %d off: %+v", round, got)
		}
	}

	// Follow-up must not re-arm itself indefinitely.
	select {
	case <-synced:
		t.Fatal("unexpected extra devSync after follow-up completed")
	case <-time.After(120 * time.Millisecond):
	}
	if a.tools.ticks != 0 {
		t.Fatalf("tools.ticks=%d, want 0", a.tools.ticks)
	}
}
