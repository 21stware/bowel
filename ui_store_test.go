package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
)

// A press that would turn an unbought Apple TV's VPN on opens its purchase
// instead, over the pages and over the first run; the remote alone reaches
// every button of it, and back or 以后再说 closes it.
func TestAppleTVsPurchaseByRemote(t *testing.T) {
	asAppleTV(t)
	for name, u := range map[string]*UI{"home": fixtureUI(), "setup": setupFixture(t)} {
		u.editSnap(func(s *Snapshot) { s.AppleTV = WareView{Sold: true, Price: "$8.88"} })
		tt := appleTVTester(t, u)
		open := func() {
			u.failed(tvLockedError{})
			remoteRun(tt, time.Second)
		}
		open()
		shot(t, tt, "appletv-buy-"+name)
		appleTVCheck(t, tt, name)
		if got := tvFocused(tt); got != "购买 $8.88" {
			t.Fatalf("%s: opened with the focus on %q: %q", name, got, tt.Texts())
		}
		if len(u.toasts.Peek()) != 0 {
			t.Errorf("%s: it says %q too", name, u.toasts.Peek())
		}
		remoteKeys(t, tt, "恢复购买", ui.KeyLeft)
		remoteKeys(t, tt, "以后再说", ui.KeyLeft)
		remoteKeys(t, tt, "恢复购买", ui.KeyRight)
		remoteKeys(t, tt, "购买 $8.88", ui.KeyRight)
		remoteKeys(t, tt, "以后再说", ui.KeyLeft, ui.KeyLeft)
		tt.Key(0, ui.KeyEnter)
		remoteRun(tt, time.Second)
		if tt.HasText(tvName) {
			t.Errorf("%s: 以后再说 did not close it", name)
		}
		if _, ok := focusedRect(tt); !ok {
			t.Errorf("%s: closed, nothing has the focus", name)
		}
		open()
		tt.Key(0, ui.KeyEscape)
		remoteRun(tt, time.Second)
		if tt.HasText(tvName) {
			t.Errorf("%s: back did not close it", name)
		}
		noUntracked(t, tt)
	}
}

// Without a price the button asks the App Store again, and keeps the focus as
// the price comes; what a purchase waits for, and what went wrong, is said in
// the dialog; and bought elsewhere, it closes.
func TestAppleTVsPurchaseFollows(t *testing.T) {
	asAppleTV(t)
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.AppleTV = WareView{Sold: true, Note: noStoreSay()} })
	tt := appleTVTester(t, u)
	u.failed(tvLockedError{})
	remoteRun(tt, time.Second)
	if got := tvFocused(tt); got != "重试" || !tt.HasText(noStoreSay()) {
		t.Fatalf("no price: the focus is on %q: %q", got, tt.Texts())
	}
	shot(t, tt, "appletv-buy-noprice")
	u.editSnap(func(s *Snapshot) { s.AppleTV.Busy = "price" })
	remoteRun(tt, time.Second)
	if got := tvFocused(tt); got != "请稍候…" {
		t.Errorf("asking for the price, the focus is on %q", got)
	}
	u.editSnap(func(s *Snapshot) { s.AppleTV = WareView{Sold: true, Price: "$8.88"} })
	remoteRun(tt, time.Second)
	if got := tvFocused(tt); got != "购买 $8.88" {
		t.Errorf("the price came, and the focus is on %q", got)
	}
	remoteKeys(t, tt, "恢复购买", ui.KeyLeft)
	u.editSnap(func(s *Snapshot) { s.AppleTV.Busy = "restore" })
	remoteRun(tt, time.Second)
	if got := tvFocused(tt); got != "正在恢复…" {
		t.Errorf("restoring, the focus is on %q", got)
	}
	u.editSnap(func(s *Snapshot) { s.AppleTV.Busy = "" })
	remoteRun(tt, time.Second)
	if got := tvFocused(tt); got != "恢复购买" {
		t.Errorf("not restored, the focus is on %q", got)
	}
	u.editSnap(func(s *Snapshot) { s.AppleTV.Note = "购买在等批准，批准后会自动解锁" })
	remoteRun(tt, time.Second)
	if !tt.HasText("购买在等批准，批准后会自动解锁") {
		t.Errorf("it doesn't say what it waits for: %q", tt.Texts())
	}
	u.editSnap(func(s *Snapshot) { s.AppleTV = WareView{Sold: true, Owned: true, Price: "$8.88"} })
	remoteRun(tt, time.Second)
	if tt.HasText(tvName) {
		t.Error("bought on an iPhone, it still shows")
	}
	if !tt.HasText("已购买，可以开启 VPN 了") {
		t.Errorf("it doesn't say so: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// The dialog is whole on the screen in every language, and with a long price.
func TestAppleTVsPurchaseFits(t *testing.T) {
	asAppleTV(t)
	prev := i18n.Lang()
	t.Cleanup(func() { i18n.Set(prev) })
	for _, lang := range []string{"zh", "zh-Hant", "en", "ja"} {
		i18n.Set(lang)
		u := fixtureUI()
		u.editSnap(func(s *Snapshot) { s.AppleTV = WareView{Sold: true, Price: "Rp 1.499.000,00", Note: noStoreSay()} })
		tt := appleTVTester(t, u)
		u.failed(tvLockedError{})
		remoteRun(tt, time.Second)
		shot(t, tt, "appletv-buy-"+lang)
		for _, want := range []string{i18n.T("以后再说", "Not now"), restoreWord(), buyWord(u.snap.Peek().AppleTV)} {
			a, ok := tt.AccessNamed(want)
			if b := a.Bounds; !ok || b.X < 0 || b.Y < 0 || b.X+b.W > 960 || b.Y+b.H > 540 {
				t.Errorf("%s: %q at %v (%v)", lang, want, fmt.Sprint(b), ok)
			}
		}
	}
}

// The first run of an unbought Apple TV says what turning it on takes before
// it is pressed.
func TestAppleTVsFirstRunSaysItIsBought(t *testing.T) {
	asAppleTV(t)
	u := setupFixture(t)
	from := fixtureUI().snap.Peek()
	u.editSnap(func(s *Snapshot) {
		s.Providers, s.Nodes = from.Providers, from.Nodes
		s.AppleTV = WareView{Sold: true, Price: "$8.88"}
	})
	tt := appleTVTester(t, u)
	shot(t, tt, "appletv-ready-unbought")
	if !hasTextPart(tt, "单独购买") {
		t.Errorf("%q", tt.Texts())
	}
	u.editSnap(func(s *Snapshot) { s.AppleTV.Owned = true })
	remoteRun(tt, time.Second)
	if hasTextPart(tt, "单独购买") {
		t.Error("bought, it still says so")
	}
}

// 关于 sells and restores the Apple TV's: on the Apple TV always, on an
// iPhone once the App Store has it for sale, and on nothing else.
func TestAppleTVsPurchaseInAbout(t *testing.T) {
	about := func(t *testing.T, u *UI, v WareView, name string) *ui.Tester {
		u.editSnap(func(s *Snapshot) { s.Settings = settings.Defaults.Clone(); s.AppleTV = v })
		u.page.Set("settings")
		if appleTV {
			u.set.section.Set("about")
			tt := ui.NewTester(u.view, 960, 1200)
			t.Cleanup(tt.Close)
			remoteRun(tt, time.Second)
			shot(t, tt, name)
			return tt
		}
		tt := settled(u.view, 390, 1100)
		u.phoneOpenSection("about")
		phoneSettle(tt)
		shot(t, tt, name)
		return tt
	}
	t.Run("computer", func(t *testing.T) {
		u := fixtureUI()
		u.set.section.Set("about")
		tt := settled(u.settingsView, 760, 900)
		if tt.HasText(tvName) {
			t.Error("a computer sells it")
		}
	})
	t.Run("iphone", func(t *testing.T) {
		asIOS(t)
		if tt := about(t, fixtureUI(), WareView{Sold: true, Note: noStoreSay()}, "phone-about-unsold"); tt.HasText(tvName) {
			t.Error("shown before the App Store has it")
		}
		tt := about(t, fixtureUI(), WareView{Sold: true, Price: "$8.88"}, "phone-about-appletv")
		if miss := lacks(tt, tvName, "购买 $8.88", "恢复购买"); miss != "" {
			t.Errorf("lacks %q: %q", miss, tt.Texts())
		}
		tt = about(t, fixtureUI(), WareView{Sold: true, Owned: true}, "phone-about-bought")
		if lacks(tt, tvName, "已购买") != "" || tt.HasText("恢复购买") {
			t.Errorf("bought: %q", tt.Texts())
		}
	})
	t.Run("tv", func(t *testing.T) {
		asAppleTV(t)
		tt := about(t, fixtureUI(), WareView{Sold: true, Note: noStoreSay()}, "appletv-about")
		if miss := lacks(tt, tvName, "重试", "恢复购买", noStoreSay()); miss != "" {
			t.Errorf("lacks %q: %q", miss, tt.Texts())
		}
		// From the list of the settings into the page, and down it.
		remoteTo(t, tt, "关于")
		tt.Key(0, ui.KeyRight)
		remoteRun(tt, 600*time.Millisecond)
		for range 8 {
			if tvFocused(tt) == "重试" {
				break
			}
			tt.Key(0, ui.KeyDown)
			remoteRun(tt, 600*time.Millisecond)
		}
		remoteKeys(t, tt, "恢复购买", ui.KeyDown)
		remoteKeys(t, tt, "重试", ui.KeyUp)
	})
}
