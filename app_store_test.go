package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/iosstore"
	"github.com/oboo/moho/internal/settings"
)

// fakeStore is an App Store of a test's own.
type fakeStore struct {
	mu     sync.Mutex
	has    map[string]bool
	prices map[string]string
	buy    string
	err    error
	gate   chan struct{} // what Owned waits for, nil for nothing
	change func()
}

func ownedStore(ids ...string) *fakeStore {
	f := &fakeStore{has: map[string]bool{}, prices: map[string]string{proProduct: "$88.88", tvProduct: "$8.88"}, buy: "bought"}
	for _, id := range ids {
		f.has[id] = true
	}
	return f
}

// set changes what the App Store has, as a purchase elsewhere or a refund
// does, and tells the app.
func (f *fakeStore) set(id string, has bool) {
	f.mu.Lock()
	f.has[id] = has
	change := f.change
	f.mu.Unlock()
	change()
}

func (f *fakeStore) fail(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.err = err
}

func (f *fakeStore) Price(_ context.Context, id string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return "", f.err
	}
	return f.prices[id], nil
}
func (f *fakeStore) Owned(_ context.Context, id string) (bool, error) {
	if f.gate != nil {
		<-f.gate
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.has[id], f.err
}
func (f *fakeStore) Buy(_ context.Context, id string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.buy == "bought" {
		f.has[id] = true
	}
	return f.buy, f.err
}
func (f *fakeStore) Restore(ctx context.Context, id string) (bool, error) { return f.Owned(ctx, id) }
func (f *fakeStore) OnChange(fn func()) io.Closer {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.change = fn
	return io.NopCloser(nil)
}

// phoneStore makes the test's app an iPhone's, with a store of its own.
func phoneStore(t *testing.T, f *fakeStore) {
	t.Helper()
	savedIOS, savedStore := onIOS, newStore
	t.Cleanup(func() { onIOS, newStore = savedIOS, savedStore })
	onIOS = true
	newStore = func() (iosstore.Store, error) { return f, nil }
}

// Until Bowel Pro is sold an iPhone has no 请求处理: nothing asks the App
// Store for it, nothing offers it, and settings that came with it on, from a
// backup or another device, send no site through it.
func TestNoRequestsOnAnIPhoneBeforeTheSale(t *testing.T) {
	if proForSale {
		t.Skip("it is sold")
	}
	was := processHere
	t.Cleanup(func() { processHere = was })
	processHere = processFor(false, true, false)
	phoneStore(t, ownedStore())
	a := tunnelApp(t)
	if got := soldHere(); !slices.Equal(got, []string{tvProduct}) {
		t.Errorf("sold: %v", got)
	}
	processSet(t, a, true, []string{"example.com"})
	if v := a.wareView(proProduct); v.Sold {
		t.Errorf("offered: %+v", v)
	}
	if v := viewOf(a, true); v.State != processOff || v.Here {
		t.Errorf("%+v", v)
	}
	if a.coreProcessing(a.settings.Get()) != nil || a.installCert() == nil {
		t.Error("it works before it is sold")
	}
}

// On an iPhone the tier is bought first; the answer is kept for a start with
// no store to ask, and a refund locks it again.
func TestManagerIsBoughtOnAnIPhone(t *testing.T) {
	f := ownedStore()
	f.buy = "canceled"
	phoneStore(t, f)
	a := tunnelApp(t)
	view := func() WareView { return a.wareView(proProduct) }
	processSet(t, a, true, []string{"example.com"})
	processWait(t, func() bool { return view().Price == "$88.88" })
	if v := view(); !v.Sold || v.Owned {
		t.Errorf("%+v", v)
	}
	if viewOf(a, true).State != processLocked || a.coreProcessing(a.settings.Get()) != nil || a.installCert() == nil {
		t.Error("it works unbought")
	}
	if err := a.buy(proProduct); err != nil || a.ownsPro() {
		t.Errorf("canceled: %v", err)
	}
	f.buy = "pending"
	if err := a.buy(proProduct); err != nil || a.ownsPro() || view().Note == "" || view().Busy != "" {
		t.Errorf("pending: %v %+v", err, view())
	}
	if err := a.restore(proProduct); err == nil {
		t.Error("restored what was never bought")
	}
	f.set(proProduct, true) // approved
	processWait(t, a.ownsPro)
	if v := view(); v.Note != "" {
		t.Errorf("%+v", v)
	}

	processSet(t, a, false, nil)
	f.fail(errors.New("offline"))
	b, err := newApp()
	if err != nil {
		t.Fatal(err)
	}
	if !b.ownsPro() {
		t.Error("forgotten at the next start")
	}
	f.fail(nil)
	f.set(proProduct, false) // refunded
	processWait(t, func() bool { return !b.ownsPro() })
}

// The two are bought apart: neither brings the other, and an iPhone's VPN
// takes neither.
func TestPurchasesAreApart(t *testing.T) {
	f := ownedStore()
	phoneStore(t, f)
	a := tunnelApp(t)
	processWait(t, func() bool { return a.wareView(tvProduct).Price == "$8.88" })
	if err := a.vpnAllowed(); err != nil {
		t.Errorf("an iPhone's VPN asks for a purchase: %v", err)
	}
	if err := a.buy(tvProduct); err != nil || !a.owns(tvProduct) || a.ownsPro() {
		t.Errorf("Apple TV bought: %v, it is owned %v, Pro %v", err, a.owns(tvProduct), a.ownsPro())
	}
	if viewOf(a, true).State != processLocked {
		t.Error("the Apple TV's purchase unlocked 请求处理")
	}
	f.set(tvProduct, false)
	processWait(t, func() bool { return !a.owns(tvProduct) })
	if err := a.buy(proProduct); err != nil || !a.ownsPro() || a.owns(tvProduct) {
		t.Errorf("Pro bought: %v, it is owned %v, the Apple TV's %v", err, a.ownsPro(), a.owns(tvProduct))
	}
}

// A price that didn't come can be asked for again.
func TestPriceIsAskedAgain(t *testing.T) {
	f := ownedStore()
	f.fail(errors.New("offline"))
	phoneStore(t, f)
	a := tunnelApp(t)
	processWait(t, func() bool { return a.wareView(tvProduct).Note != "" })
	f.fail(nil)
	a.askPrice(tvProduct)
	if v := a.wareView(tvProduct); v.Price != "$8.88" || v.Note != "" || v.Busy != "" {
		t.Errorf("%+v", v)
	}
}

// Nothing is sold on a computer, nor on Android.
func TestNothingIsSoldElsewhere(t *testing.T) {
	saved := newStore
	t.Cleanup(func() { newStore = saved })
	newStore = func() (iosstore.Store, error) { t.Error("asked for an App Store"); return nil, errors.ErrUnsupported }
	a, _ := processApp(t)
	for _, id := range []string{proProduct, tvProduct} {
		if v := a.wareView(id); v.Sold || !v.Owned {
			t.Errorf("%s: %+v", id, v)
		}
	}
	if err := a.vpnAllowed(); err != nil {
		t.Error(err)
	}
}

// ---- On an Apple TV ----

// tvStore makes the test's app an Apple TV's, whose VPN no test may turn on.
// forgot counts the times the VPN was taken out of the system's settings.
func tvStore(t *testing.T, f *fakeStore) (forgot func() int) {
	t.Helper()
	asAppleTV(t)
	phoneStore(t, f)
	saved, savedForget := osTun, forgetVPN
	t.Cleanup(func() { osTun, forgetVPN = saved, savedForget })
	osTun.installed = func(string) bool { return true }
	osTun.needsRule = func(string) bool { return false }
	osTun.install = func(string, string) error { t.Error("the test tried to install TUN"); return errors.New("no") }
	var mu sync.Mutex
	n := 0
	forgetVPN = func() { mu.Lock(); n++; mu.Unlock() }
	return func() int { mu.Lock(); defer mu.Unlock(); return n }
}

// tunnelApp is an iPhone's or an Apple TV's app with the VPN off: no core runs in it.
func tunnelApp(t *testing.T) *App {
	t.Helper()
	a, _ := processApp(t)
	a.core.Tester = func(string) error { return nil }
	a.core.Spawn = func(string) (core.Process, error) { return nil, core.ErrIdle }
	t.Cleanup(func() { // what follows the App Store's answers, before the test's system goes
		processWait(t, func() bool {
			b := make([]byte, 1<<20)
			b = b[:runtime.Stack(b, true)]
			return !bytes.Contains(b, []byte("settleVPN")) && !bytes.Contains(b, []byte("askShop.func")) && !bytes.Contains(b, []byte("askOwned"))
		})
		a.emit() // the last thing they did, whose lock orders them before what is put back
		a.snapshot()
	})
	return a
}

// Unbought, no way of turning the VPN on does, and each says what is
// missing; pages and nodes ask for nothing. Bought, it may; the answer is
// kept, in the copy an Apple TV has of its files too.
func TestAppleTVsVPNIsBought(t *testing.T) {
	f := ownedStore()
	forgot := tvStore(t, f)
	a := tunnelApp(t)
	if v := a.wareView(proProduct); v.Sold {
		t.Error("Bowel Pro is sold on an Apple TV")
	}
	if a.processOn(settings.Settings{ProcessingOn: true, Processing: settings.Processing{Sites: []string{"example.com"}}}) {
		t.Error("an Apple TV processes requests")
	}
	processWait(t, func() bool { return forgot() > 0 })
	for name, turn := range map[string]func() error{
		"接管":  func() error { return a.setTakeover(true) },
		"TUN": func() error { return a.setTun(true) },
		"第一次": func() error { return a.setSystemProxy(true) },
	} {
		if err := turn(); !tvLocked(err) {
			t.Errorf("%s: %v", name, err)
		}
		if s := a.settings.Get(); a.takeoverOn(s) || a.busy("takeover") || a.busy("entry:tun") {
			t.Errorf("%s turned the VPN on unbought", name)
		}
	}
	if err := a.setTakeover(false); err != nil {
		t.Errorf("off: %v", err)
	}
	if err := a.buy(tvProduct); err != nil {
		t.Fatal(err)
	}
	if err := a.vpnAllowed(); err != nil {
		t.Errorf("bought: %v", err)
	}
	files, _ := keepFiles(a.dataDir)
	if !slices.Contains(files, ownedFile) {
		t.Errorf("the copy lacks %s: %v", ownedFile, files)
	}
	f.fail(errors.New("offline"))
	b, err := newApp()
	if err != nil {
		t.Fatal(err)
	}
	if err := b.vpnAllowed(); err != nil {
		t.Errorf("offline, at the next start: %v", err)
	}
}

// Opened with the VPN on, an Apple TV whose files are gone waits for the App
// Store before it says no: the purchase is there, only not known yet.
func TestAppleTVWaitsForTheAppStore(t *testing.T) {
	for _, bought := range []bool{true, false} {
		f := ownedStore()
		f.has[tvProduct], f.gate = bought, make(chan struct{})
		forgot := tvStore(t, f)
		a := tunnelApp(t)
		if _, err := a.settings.Update(func(s *settings.Settings) { s.Tun, s.Paused = true, false }); err != nil {
			t.Fatal(err)
		}
		got := make(chan error, 1)
		go func() { got <- a.vpnStart() }()
		select {
		case err := <-got:
			t.Fatalf("bought %v: it did not wait: %v", bought, err)
		case <-time.After(100 * time.Millisecond):
		}
		close(f.gate)
		if err := <-got; tvLocked(err) == bought {
			t.Errorf("bought %v: %v", bought, err)
		}
		if on := a.takeoverOn(a.settings.Get()); on != bought {
			t.Errorf("bought %v, takeover is on: %v", bought, on)
		}
		if _, err := os.Stat(filepath.Join(a.dataDir, ownedFile)); (err == nil) != bought {
			t.Errorf("bought %v: %s: %v", bought, ownedFile, err)
		}
		if !bought {
			processWait(t, func() bool { return forgot() > 0 })
		}
	}
}

// A refund turns the VPN off and takes it out of the system's settings.
func TestAppleTVsRefund(t *testing.T) {
	f := ownedStore(tvProduct)
	forgot := tvStore(t, f)
	a := tunnelApp(t)
	processWait(t, func() bool { return a.owns(tvProduct) })
	if forgot() != 0 {
		t.Error("the VPN of an Apple TV that bought it was removed")
	}
	if _, err := a.settings.Update(func(s *settings.Settings) { s.Tun, s.Paused = true, false }); err != nil {
		t.Fatal(err)
	}
	f.set(tvProduct, false)
	processWait(t, func() bool { return forgot() > 0 })
	processWait(t, func() bool { return !a.takeoverOn(a.settings.Get()) })
	processWait(t, func() bool { return !a.busy("takeover") })
}
