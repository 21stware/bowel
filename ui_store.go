package main

// What the App Store sells (app_store.go), as the pages offer it: the two
// rows that buy a thing and bring it back, the Apple TV's in 关于, and the
// dialog an Apple TV shows instead of turning on a VPN it hasn't bought.

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

func managerView(s Snapshot) WareView { return s.Manager }
func appleTVView(s Snapshot) WareView { return s.AppleTV }

// buyWord is what the button that buys v says: its price, or, without one,
// that it asks the App Store again.
func buyWord(v WareView) string {
	if v.Price == "" {
		return i18n.T("重试", "Try again")
	}
	return fmt.Sprintf(i18n.T("购买 %s", "Buy for %s"), v.Price)
}

func restoreWord() string { return i18n.T("恢复购买", "Restore purchase") }

// wareBtn is a button about a thing sold: it buys product id, or with
// restore brings it back.
type wareBtn struct {
	key, id string
	view    func(Snapshot) WareView
	restore bool
	make    func(label string) ui.Element // nil for a row's of the settings
	start   func()                        // as it is pressed, nil for nothing
	then    func(error)                   // on the main thread, with what came of it
}

func (u *UI) wareButton(p *pal, w wareBtn) {
	now := func() WareView { return w.view(u.snap.Get()) }
	mk := w.make
	if mk == nil {
		mk = func(label string) ui.Element {
			switch {
			case ui.Untrack(onPhone):
				return phoneBtn(p, label, !w.restore)
			case w.restore:
				return btn(p, label)
			}
			return pill(p, label, true)
		}
	}
	busy := func() bool {
		switch now().Busy {
		case "restore":
			return w.restore
		case "buy", "price":
			return !w.restore
		}
		return false
	}
	ui.DynamicOn(func() string {
		switch {
		case w.restore && busy():
			return i18n.T("正在恢复…", "Restoring…")
		case w.restore:
			return restoreWord()
		case busy():
			return i18n.T("请稍候…", "One moment…")
		}
		return buyWord(now())
	}, func(label string) {
		// Never disabled: a remote's focus would leave it for the button
		// beside it, and the next press be that one's. A press while the App
		// Store is at work does nothing.
		mk(label).Key(w.key).Busy(busy).OnClick(func() {
			if u.app == nil || ui.Untrack(now).Busy != "" {
				return
			}
			if w.start != nil {
				w.start()
			}
			priced := ui.Untrack(now).Price != ""
			go func() {
				var err error
				switch {
				case w.restore:
					err = u.app.restore(w.id)
				case priced:
					err = u.app.buy(w.id)
				default:
					u.app.askPrice(w.id)
				}
				u.settingsUpdate(func() { w.then(err) })
			}()
		})
	})
}

// wareRows are the rows of the settings that sell product id: what paying
// takes, and what to do having paid.
func (u *UI) wareRows(p *pal, key, id string, view func(Snapshot) WareView, once, again string) {
	then := func(done string) func(error) {
		return func(err error) {
			switch {
			case err != nil:
				u.setToast(err.Error())
			case done != "" && view(u.snap.Peek()).Owned:
				u.setToast(done)
			}
		}
	}
	optRow(p, i18n.T("一次付费", "Pay once"), func() string {
		if n := view(u.snap.Get()).Note; n != "" {
			return n
		}
		return once
	}, func() { u.wareButton(p, wareBtn{key: key + "-buy", id: id, view: view, then: then("")}) })
	optRow(p, i18n.T("已经买过", "Already bought it"), again, func() {
		u.wareButton(p, wareBtn{key: key + "-restore", id: id, view: view, restore: true, then: then(i18n.T("已恢复", "Restored"))})
	})
}

// ---- The Apple TV's ----

// appleTVGroup is the Apple TV's purchase in 关于. An iPhone and an iPad
// have it once the App Store sells it: before that there is no Apple TV app
// to speak of.
func (u *UI) appleTVGroup(p *pal) {
	type look struct{ show, owned bool }
	ui.DynamicOn(func() look {
		v := appleTVView(u.snap.Get())
		return look{v.Sold && (appleTV || v.Owned || v.Price != ""), v.Owned}
	}, func(l look) {
		if !l.show {
			return
		}
		optGroup(p, tvName, func() {
			if l.owned {
				optRow(p, i18n.T("已购买", "Bought"), i18n.T("用同一个 Apple 账户登录的 Apple TV 上都能开启 VPN", "The VPN works on every Apple TV signed in with the same Apple Account"), func() {})
				return
			}
			u.wareRows(p, "appletv", tvProduct, appleTVView,
				i18n.T("在 Apple TV 上开启 VPN 需要单独购买。没有订阅，由 App Store 收款", "On an Apple TV, the VPN is a separate purchase. No subscription; the App Store takes the payment"),
				i18n.T("在 iPhone、iPad 或 Apple TV 上买过的，用同一个 Apple 账户恢复", "Bought on an iPhone, an iPad or an Apple TV: restore it with the same Apple Account"))
		})
	})
}

// tvBuyAsk shows the Apple TV's purchase, in place of the VPN turning on.
func (u *UI) tvBuyAsk() {
	t := u.tv()
	t.buySay.Set("")
	t.buying = false
	t.buyOpen.Set(true)
}

// tvBuyDialog is that purchase, over any page, the first run's too. Bought
// or restored from here, the VPN turns on, which is what it was opened for.
func (u *UI) tvBuyDialog(p *pal) {
	t := u.tv()
	ui.Watch(func() bool { return t.buyOpen.Get() && appleTVView(u.snap.Get()).Owned }, func(owned, _ bool) {
		if !owned {
			return
		}
		t.buyOpen.Set(false)
		if !t.buying { // approved, or bought on an iPhone, while it shows
			u.toasts.Update(func(m []string) []string {
				return append(m, i18n.T("已购买，可以开启 VPN 了", "Bought. You can turn the VPN on now"))
			})
		}
	})
	then := func(err error) {
		t.buying = false
		switch {
		case err != nil:
			t.buySay.Set(err.Error())
		case u.app.owns(tvProduct):
			t.buyOpen.Set(false)
			u.do(func() error { return u.app.setTakeover(true) })
		}
	}
	say := func() string {
		if s := t.buySay.Get(); s != "" {
			return s
		}
		return appleTVView(u.snap.Get()).Note
	}
	ui.Dialog(t.buyOpen, func(panel ui.Element) {
		panel.Key("tv-buy")
		dialogBox(panel, p, 600, func() {
			dialogTitle(p, tvName)
			line := func(s string, col style.Color) {
				ui.Text(s).Style(style.FontSize(tvBody), style.LineHeight(leadText), style.TextColor(col))
			}
			line(i18n.T("在 Apple TV 上开启 VPN 需要单独购买。一次付费，没有订阅。", "On an Apple TV, the VPN is a separate purchase. You pay once; there is no subscription."), p.ink)
			line(i18n.T("也可以在 iPhone 或 iPad 上买，在 Bowel 的「设置 › 关于」里。用同一个 Apple 账户买过的，在这里恢复就行。", "You can buy it on an iPhone or iPad too, in Bowel's Settings › About. If the same Apple Account has bought it, restore it here."), p.ink2)
			ui.Show(func() bool { return say() != "" }, func() {
				ui.Text(say).Style(style.FontSize(tvSmall), style.LineHeight(leadText), style.TextColor(p.signal))
			})
			dialogFoot(func() {
				pill(p, i18n.T("以后再说", "Not now"), false).Key("tv-buy-close").OnClick(func() { t.buyOpen.Set(false) })
				start := func() {
					t.buying = true
					t.buySay.Set("")
				}
				u.wareButton(p, wareBtn{key: "tv-buy-restore", id: tvProduct, view: appleTVView, restore: true, start: start, then: then,
					make: func(label string) ui.Element { return pill(p, label, false) }})
				u.wareButton(p, wareBtn{key: "tv-buy-buy", id: tvProduct, view: appleTVView, start: start, then: then,
					make: func(label string) ui.Element { return pill(p, label, true).AutoFocus() }})
			})
		})
	})
}
