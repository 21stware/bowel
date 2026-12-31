package main

// What Bowel sells in itself, through the App Store, each bought once:
//
//   - "Bowel Pro", on an iPhone and an iPad, which unlocks 请求处理
//     (app_process.go), once proForSale;
//   - "Bowel for Apple TV", which lets an Apple TV turn the VPN on. It is
//     bought there, or on an iPhone or an iPad: one app on the App Store,
//     whose purchases an Apple Account has on all of them.
//
// Neither holds the other. On every other system the same is free, and there
// is nothing to buy or to ask.

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/iosstore"
)

// The names are the same in every language, and in the App Store, which
// takes 30 characters; the products are App Store Connect's.
const (
	proName    = "Bowel Pro"
	proProduct = "com.willingforce.bowel.pro"
	tvName     = "Bowel for Apple TV"
	tvProduct  = "com.willingforce.bowel.tv"
)

// proForSale is whether the App Store sells "Bowel Pro" yet. The first
// version there is free and sells nothing: until this is true an iPhone and
// an iPad don't have 请求处理 at all, rather than give away what is sold
// later, or offer what can't be bought. Turning it on takes a new version of
// the app, for Apple to review with the product.
const proForSale = false

// ownedFile keeps what is known to be bought, for a start before the App
// Store answers, or without one. An Apple TV keeps a copy (keepPatterns).
const ownedFile = "purchases.json"

// storeWait is how long a start of the VPN waits for the App Store's first
// answer. It is the device's own, not a server's: soon there.
var storeWait = 10 * time.Second

// ware is one thing sold, as the App Store has it for the user.
type ware struct {
	owned bool
	price string
	note  string // why there is no price, or what a purchase waits for
	busy  string // "buy" or "restore", while one is under way
	// pricing is whether the price is being asked for.
	pricing bool
}

// shop is what the App Store says of the user.
type shop struct {
	store iosstore.Store // nil where nothing is sold
	path  string
	// asked is closed once the App Store has said, or failed to, what is
	// owned.
	asked    chan struct{}
	answered sync.Once

	mu    sync.Mutex
	wares map[string]*ware // by product, those sold here
}

// newStore is the App Store, a var for the tests.
var newStore = iosstore.NewStore

// soldHere is what is bought on this system.
func soldHere() []string {
	switch {
	case !onIOS:
		return nil
	case !processHere || appleTV: // no 请求处理 to unlock
		return []string{tvProduct}
	}
	return []string{proProduct, tvProduct}
}

// openShop reads what is known to be bought, before anything goes by it.
func (a *App) openShop() {
	t := &a.shop
	t.path = filepath.Join(a.dataDir, ownedFile)
	t.asked = make(chan struct{})
	var kept struct{ Owned []string }
	if b, err := os.ReadFile(t.path); err == nil {
		_ = json.Unmarshal(b, &kept)
	}
	t.wares = map[string]*ware{}
	for _, id := range soldHere() {
		t.wares[id] = &ware{owned: slices.Contains(kept.Owned, id)}
	}
}

// askShop asks the App Store for what is owned and what it costs, behind the
// app, which is ready to go by the answer.
func (a *App) askShop() {
	t := &a.shop
	if len(t.wares) == 0 {
		return
	}
	st, err := newStore()
	if err != nil {
		log.Println("store:", err)
		t.mu.Lock()
		for _, w := range t.wares {
			w.note = noStoreSay()
		}
		t.mu.Unlock()
		t.answered.Do(func() { close(t.asked) })
		return
	}
	t.mu.Lock()
	t.store = st
	t.mu.Unlock()
	_ = st.OnChange(func() { go a.askOwned() }) // for the process's life
	go func() {
		if a.askOwned() && !a.owns(tvProduct) && appleTV {
			forgetVPN() // that of an earlier installation, or of a purchase since refunded
		}
	}()
	for id := range t.wares {
		go a.askPrice(id)
	}
}

func noStoreSay() string {
	return i18n.T("App Store 现在没有回应，稍后再试", "The App Store isn't answering; try again later")
}

// owns is whether the user has what product id unlocks: everyone does where
// it isn't sold.
func (a *App) owns(id string) bool {
	t := &a.shop
	t.mu.Lock()
	defer t.mu.Unlock()
	w := t.wares[id]
	return w == nil || w.owned
}

func (a *App) ownsPro() bool { return a.owns(proProduct) }

func errNotOwned() error {
	return errors.New(i18n.T("这项功能要先解锁 Bowel Pro", "This needs Bowel Pro unlocked first"))
}

// setOwned keeps the App Store's answer for product id, and says whether it
// is news, which followOwned then goes by.
func (a *App) setOwned(id string, owned bool) (changed bool) {
	t := &a.shop
	t.mu.Lock()
	defer t.mu.Unlock()
	w := t.wares[id]
	if w == nil {
		return false
	}
	if owned {
		w.note = ""
	}
	if w.owned == owned {
		return false
	}
	w.owned = owned
	kept := struct{ Owned []string }{[]string{}}
	for id, w := range t.wares {
		if w.owned {
			kept.Owned = append(kept.Owned, id)
		}
	}
	slices.Sort(kept.Owned)
	b, _ := json.Marshal(kept)
	if err := os.WriteFile(t.path, b, 0o600); err != nil {
		log.Println("store:", err)
	}
	return true
}

// followOwned has what product id unlocks follow a change of whether it is
// owned.
func (a *App) followOwned(id string) {
	switch {
	case id == proProduct && a.settings.Get().ProcessingOn:
		if err := a.applyConfigIfChanged(); err != nil {
			log.Println("store:", err)
		}
		a.settleProcessing()
	case id == tvProduct && !a.owns(id) && appleTV:
		a.lockVPN()
	}
	a.emit()
}

// askOwned asks what the device knows, and says whether it answered. No
// answer changes nothing.
func (a *App) askOwned() bool {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	known := true
	var news []string
	for id := range a.shop.wares {
		owned, err := a.shop.store.Owned(ctx, id)
		if err != nil {
			log.Println("store:", err)
			known = false
		} else if a.setOwned(id, owned) {
			news = append(news, id)
		}
	}
	// Before the news is followed: a start of the VPN waits for the answer
	// (vpnAllowed) with the config's lock, which following it takes.
	a.shop.answered.Do(func() { close(a.shop.asked) })
	for _, id := range news {
		a.followOwned(id)
	}
	return known
}

// askPrice asks what product id costs here. The App Store's own words are in
// the log: they say little to a user.
func (a *App) askPrice(id string) {
	t := &a.shop
	t.mu.Lock()
	w := t.wares[id]
	if t.store == nil || w == nil || w.pricing {
		t.mu.Unlock()
		return
	}
	w.pricing = true
	t.mu.Unlock()
	a.emit()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	price, err := t.store.Price(ctx, id)
	if err != nil {
		log.Println("store:", err)
	}
	t.mu.Lock()
	w.pricing = false
	if price != "" {
		w.price, w.note = price, ""
	} else if w.price == "" {
		w.note = noStoreSay()
	}
	t.mu.Unlock()
	a.emit()
}

// take marks one thing at a time under way with the App Store for product
// id.
func (t *shop) take(id, what string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	w := t.wares[id]
	if t.store == nil || w == nil || w.busy != "" {
		return false
	}
	w.busy = what
	return true
}

// done ends it, with what is left to say of it.
func (a *App) done(id, note string) {
	t := &a.shop
	t.mu.Lock()
	w := t.wares[id]
	w.busy, w.note = "", note
	t.mu.Unlock()
	a.emit()
}

// buy has the user buy product id, in the App Store's own sheet.
func (a *App) buy(id string) error {
	if a.owns(id) || !a.shop.take(id, "buy") {
		return nil
	}
	note := ""
	defer func() { a.done(id, note) }()
	a.emit()
	got, err := a.shop.store.Buy(context.Background(), id) // as long as the user takes
	if err != nil {
		return errors.New(i18n.T("没有买成：", "The purchase didn't go through: ") + err.Error())
	}
	switch got {
	case "bought":
		a.setOwned(id, true)
		a.followOwned(id)
	case "pending":
		note = i18n.T("购买在等批准，批准后会自动解锁", "The purchase awaits approval; it unlocks by itself once approved")
	}
	return nil
}

// restore asks the App Store again, for a purchase of another device or an
// earlier installation. It brings back everything the Apple Account has, and
// fails when product id isn't among it.
func (a *App) restore(id string) error {
	if a.owns(id) || !a.shop.take(id, "restore") {
		return nil
	}
	defer a.done(id, "")
	a.emit()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute) // it may have them sign in
	defer cancel()
	owned, err := a.shop.store.Restore(ctx, id)
	if err != nil {
		return errors.New(i18n.T("没有恢复成：", "Couldn't restore: ") + err.Error())
	}
	if !owned {
		return errors.New(i18n.T("这个 Apple 账户没有买过它", "This Apple Account hasn't bought it"))
	}
	a.setOwned(id, true)
	a.followOwned(id)
	a.askOwned() // the other one with it
	return nil
}

// WareView is one of the things sold, as it is sold here.
type WareView struct {
	Sold  bool   `json:"sold"` // it is bought here, rather than free
	Owned bool   `json:"owned"`
	Price string `json:"price,omitempty"`
	Note  string `json:"note,omitempty"`
	Busy  string `json:"busy,omitempty"` // "buy", "restore" or "price"
}

func (a *App) wareView(id string) WareView {
	t := &a.shop
	t.mu.Lock()
	defer t.mu.Unlock()
	w := t.wares[id]
	if w == nil {
		return WareView{Owned: true}
	}
	v := WareView{Sold: true, Owned: w.owned, Price: w.price, Note: w.note, Busy: w.busy}
	if v.Busy == "" && w.pricing {
		v.Busy = "price"
	}
	return v
}

// ---- The Apple TV's VPN ----

// tvLockedError is why an Apple TV doesn't turn the VPN on: it isn't bought.
// What the user did opens the purchase (UI.do), so its words are for a log.
type tvLockedError struct{}

func (tvLockedError) Error() string {
	return i18n.T("在 Apple TV 上开启 VPN 需要先购买", "On an Apple TV, the VPN has to be bought before it turns on")
}

func tvLocked(err error) bool { return errors.As(err, new(tvLockedError)) }

// vpnAllowed is nil where the VPN may be turned on: everywhere but on an
// Apple TV that hasn't bought it. The App Store is given time to answer the
// first time, for a purchase of another device isn't known before.
func (a *App) vpnAllowed() error {
	if !appleTV || a.owns(tvProduct) {
		return nil
	}
	select {
	case <-a.shop.asked:
	case <-time.After(storeWait):
	}
	if a.owns(tvProduct) {
		return nil
	}
	return tvLockedError{}
}

// forgetVPN takes the VPN out of the system's settings, from which it could
// be turned on without the app: app_ios.go's, on an Apple TV.
var forgetVPN = func() {}

// lockVPN turns the VPN off for an Apple TV whose purchase was refunded: at
// once, and then the switch, whose config may take a while to apply.
func (a *App) lockVPN() {
	forgetVPN()
	if s := a.settings.Get(); a.takeoverOn(s) {
		if err := a.setTakeover(false); err != nil {
			log.Println("store: VPN off:", err)
		}
	}
}

// vpnStart says whether the VPN may start for an apply under way
// (startTunnel), whoever asked for it: the app that opens with takeover on,
// a config brought from elsewhere. Where it may not, takeover goes off, as
// the switch is to show.
func (a *App) vpnStart() error {
	err := a.vpnAllowed()
	if err != nil {
		if _, uerr := a.vpnRefused(); uerr == nil {
			go a.settleVPN()
		}
	}
	return err
}
