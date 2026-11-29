package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/netsetup"
	"github.com/oboo/moho/internal/sysproxy"
	"github.com/oboo/moho/internal/tun"
)

// adminRefused is networksetup's refusal as sysproxy and sysdns wrap it.
var adminRefused = fmt.Errorf("networksetup -setwebproxy: %w", netsetup.ErrAdmin)

// TestFailureTellsWhereTheOptionIs: the refusal of a Mac that asks for an
// administrator password names the option and where it is; anything else
// is its first line, as before (issue 189).
func TestFailureTellsWhereTheOptionIs(t *testing.T) {
	i18n.Set("en")
	defer i18n.Set("zh")
	got := failure(errors.Join(errors.New("networksetup -setwebproxystate: The parameters were not valid."), adminRefused))
	if !strings.Contains(got, "Privacy & Security › Advanced") || !strings.Contains(got, "administrator password") {
		t.Errorf("admin refusal: %q", got)
	}
	if got := failure(errors.New("first\nsecond")); got != "first" {
		t.Errorf("other failure: %q", got)
	}
}

// TestProxyRefusedForAdmin: the system proxy's entry carries the
// explanation, not networksetup's words.
func TestProxyRefusedForAdmin(t *testing.T) {
	i18n.Set("en")
	defer i18n.Set("zh")
	a := retakeApp(t)
	saved := coreUp
	coreUp = func(*App) bool { return true }
	t.Cleanup(func() { coreUp = saved })
	osProxy.snapshot = func() (sysproxy.Saved, error) { return sysproxy.Saved{}, nil }
	osProxy.enable = func(string, int, []string) error { return adminRefused }
	a.applySystemProxy()
	if a.proxyErr != failure(adminRefused) || strings.Contains(a.proxyErr, "networksetup") {
		t.Errorf("proxyErr %q", a.proxyErr)
	}
}

// TestDNSRefusedForAdmin: so does the DNS issue's reason.
func TestDNSRefusedForAdmin(t *testing.T) {
	i18n.Set("en")
	defer i18n.Set("zh")
	f := twoServices()
	f.refuse = fmt.Errorf("networksetup -setdnsservers: %w", netsetup.ErrAdmin)
	f.install(t)
	a := &App{dataDir: t.TempDir()}
	a.syncDNS(context.Background(), true, true)
	why := a.dnsErr.Load()
	if why == nil || *why != failure(f.refuse) {
		t.Errorf("dnsErr %v", why)
	}
}

// fakeAuthorize stands in for the administrator dialog: it counts the
// times it was shown and answers with err.
func fakeAuthorize(t *testing.T, err error, then func()) *int {
	t.Helper()
	saved := osNetsetup
	t.Cleanup(func() { osNetsetup = saved })
	shown := 0
	osNetsetup.supported = true
	osNetsetup.authorize = func(prompt string) error {
		shown++
		if !strings.Contains(prompt, "DNS") {
			t.Errorf("the dialog does not say what it gives: %q", prompt)
		}
		if err == nil && then != nil {
			then()
		}
		return err
	}
	return &shown
}

// TestAdminRefusalOffersAuthorization: the button of both issues gives the
// authorization where another try would be refused the same way, and is
// the old one for any other failure.
func TestAdminRefusalOffersAuthorization(t *testing.T) {
	fakeAuthorize(t, nil, nil)
	running := core.Status{State: core.Running}
	a := retakeApp(t)
	saved := coreUp
	coreUp = func(*App) bool { return true }
	t.Cleanup(func() { coreUp = saved })
	osProxy.snapshot = func() (sysproxy.Saved, error) { return sysproxy.Saved{}, nil }
	osProxy.enable = func(string, int, []string) error { return adminRefused }
	a.applySystemProxy()
	failed := Takeover{System: Entry{Wanted: true, Status: "error", Detail: a.proxyErr}}
	if st, is := a.judge(true, a.settings.Get(), running, failed, Snapshot{}, nil); st != StateError || is == nil || is.Action != authorizeNet || is.Label == "" {
		t.Errorf("proxy: %v %+v", st, is)
	}
	osProxy.enable = func(string, int, []string) error { return errors.New("networksetup -setwebproxy: no") }
	a.applySystemProxy()
	if _, is := a.judge(true, a.settings.Get(), running, failed, Snapshot{}, nil); is == nil || is.Action != "retake" {
		t.Errorf("proxy, another failure: %+v", is)
	}

	f := twoServices()
	f.refuse = fmt.Errorf("networksetup -setdnsservers: %w", netsetup.ErrAdmin)
	d := dnsApp(t, f)
	lanEnv(d)
	d.syncDNS(context.Background(), true, true)
	if is := d.dnsIssue(d.settings.Get(), running); is == nil || is.Action != authorizeNet {
		t.Errorf("dns: %+v", is)
	}
	f.refuse = errors.New("networksetup -setdnsservers: no")
	d.syncDNS(context.Background(), true, true)
	if is := d.dnsIssue(d.settings.Get(), running); is == nil || is.Action != "take-dns" {
		t.Errorf("dns, another failure: %+v", is)
	}
}

// TestAuthorizeMakesTheRefusedChange: once the rule is there, the system
// proxy that was refused is set without another click.
func TestAuthorizeMakesTheRefusedChange(t *testing.T) {
	a := retakeApp(t)
	twoServices().install(t)
	saved := coreUp
	coreUp = func(*App) bool { return true }
	t.Cleanup(func() { coreUp = saved })
	allowed, enabled := false, 0
	osProxy.snapshot = func() (sysproxy.Saved, error) { return sysproxy.Saved{}, nil }
	osProxy.enable = func(string, int, []string) error {
		if !allowed {
			return adminRefused
		}
		enabled++
		return nil
	}
	shown := fakeAuthorize(t, nil, func() { allowed = true })
	a.applySystemProxy()
	if !a.proxyAdmin.Load() || a.proxyErr == "" {
		t.Fatalf("before: admin %v, proxyErr %q", a.proxyAdmin.Load(), a.proxyErr)
	}
	if err := a.authorizeNetsetup(); err != nil {
		t.Fatal(err)
	}
	if *shown != 1 || enabled != 1 || a.proxyAdmin.Load() || a.proxyErr != "" {
		t.Errorf("shown %d, enabled %d, admin %v, proxyErr %q", *shown, enabled, a.proxyAdmin.Load(), a.proxyErr)
	}
}

// TestAuthorizeCanceled: a dialog the user dismissed is no failure, and
// leaves the refusal as it was; any other failure of it is told.
func TestAuthorizeCanceled(t *testing.T) {
	a := retakeApp(t)
	twoServices().install(t)
	saved := coreUp
	coreUp = func(*App) bool { return true }
	t.Cleanup(func() { coreUp = saved })
	enabled := 0
	osProxy.snapshot = func() (sysproxy.Saved, error) { return sysproxy.Saved{}, nil }
	osProxy.enable = func(string, int, []string) error { enabled++; return adminRefused }
	a.applySystemProxy()
	fakeAuthorize(t, tun.ErrCanceled, nil)
	if err := a.authorizeNetsetup(); err != nil {
		t.Errorf("canceled: %v", err)
	}
	if enabled != 1 || !a.proxyAdmin.Load() {
		t.Errorf("enabled %d, admin %v", enabled, a.proxyAdmin.Load())
	}
	fakeAuthorize(t, errors.New("visudo: syntax error"), nil)
	if err := a.authorizeNetsetup(); err == nil || enabled != 1 {
		t.Errorf("failed: err %v, enabled %d", err, enabled)
	}
}
