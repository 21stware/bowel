package main

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/iosbars"
)

// fakeBars are the system's bars as the tests have them: what they were
// told, and a user's hand on them.
type fakeBars struct {
	look  iosbars.Look
	tabs  []iosbars.Tab
	tab   int
	dock  *iosbars.Dock
	text  string // what the field holds
	texts int    // how often it was set
	shown bool
	dead  bool // it takes no touches
	over  bool // a sheet is over a page pushed
	pad   bool // an iPad's, which can stand at the top
	atTop bool
	ended int

	onTab    func(int)
	onText   func(string)
	onFocus  func(bool)
	onSubmit func()
	onErase  func()
	onButton func(string)
	onSize   func(tabs, dock float64)
}

func (b *fakeBars) Listen(onTab func(int), onText func(string), onFocus func(bool), onSubmit func(), onErase func(), onButton func(string), onSize func(tabs, dock float64)) {
	b.onTab, b.onText, b.onFocus, b.onSubmit, b.onErase, b.onButton, b.onSize = onTab, onText, onFocus, onSubmit, onErase, onButton, onSize
}
func (b *fakeBars) SetLook(l iosbars.Look)             { b.look = l }
func (b *fakeBars) SetTabs(t []iosbars.Tab, shown int) { b.tabs, b.tab = t, shown }
func (b *fakeBars) SetDock(d *iosbars.Dock) {
	if d == nil || b.dock == nil || d.ID != b.dock.ID {
		b.text = ""
	}
	b.dock = d
}
func (b *fakeBars) SetText(s string) { b.text = s; b.texts++ }
func (b *fakeBars) EndEditing()      { b.ended++ }
func (b *fakeBars) SetShown(on bool) { b.shown = on }
func (b *fakeBars) SetLive(on bool)  { b.dead = !on }
func (b *fakeBars) SetOver(on bool)  { b.over = on }
func (b *fakeBars) Top() bool        { return b.pad }

func (b *fakeBars) SetTop(on bool, _ float64) { b.atTop = on }

// typeIn is the user changing what the field holds.
func (b *fakeBars) typeIn(s string) { b.text = s; b.onText(s) }

func (b *fakeBars) button(id string) *iosbars.Button {
	if b.dock != nil {
		if i := slices.IndexFunc(b.dock.Buttons, func(x iosbars.Button) bool { return x.ID == id }); i >= 0 {
			return &b.dock.Buttons[i]
		}
	}
	return nil
}

// withBars gives the app the system's bars, as on an iPhone, until t is done.
func withBars(t *testing.T) *fakeBars {
	t.Helper()
	f := &fakeBars{}
	was := newBars
	reset := func() { bars, barsMade = nil, false }
	reset()
	newBars = func() (iosbars.Bars, error) { return f, nil }
	t.Cleanup(func() { newBars = was; reset() })
	return f
}

// iphone is the app on an iPhone, on tab pg.
func iphone(t *testing.T, pg string) (*UI, *ui.Tester, *fakeBars) {
	t.Helper()
	asIOS(t)
	f := bars.Bars.(*fakeBars)
	clear(phoneSheets)
	u, tt := phoneFixture(t)
	u.page.Set(pg)
	phoneSettle(tt)
	phoneSettle(tt) // the opening is over
	return u, tt, f
}

// The tab bar is the system's: a press on it changes the tab, a tab changed
// by the app shows on it, and nothing of Android's bar is drawn.
func TestPhoneSystemTabs(t *testing.T) {
	u, tt, f := iphone(t, "home")
	if !f.shown || len(f.tabs) != len(phoneTabs) || f.tabs[1].Title != "活动" || f.tab != 0 || f.dock != nil {
		t.Fatalf("shown %v, tabs %+v at %d, dock %+v", f.shown, f.tabs, f.tab, f.dock)
	}
	if tt.HasText("提供商") {
		t.Errorf("a tab bar is drawn under the system's: %q", tt.Texts())
	}
	f.onTab(1)
	phoneSettle(tt)
	if u.page.Peek() != "activity" || f.tab != 1 || f.dock == nil || !f.dock.Search {
		t.Errorf("活动 pressed: page %q, tab %d, dock %+v", u.page.Peek(), f.tab, f.dock)
	}
	u.page.Set("settings")
	phoneSettle(tt)
	if f.tab != 3 || f.dock.ID != "settings" {
		t.Errorf("page set to 设置: tab %d, dock %+v", f.tab, f.dock)
	}
}

// The tab shown reads on the glass and is told from the others by its color,
// in every skin and theme color; where the accent reads as it is, it is the
// accent itself.
func TestTabInks(t *testing.T) {
	for _, k := range allSkins() {
		for _, dark := range []bool{false, true} {
			p := *k.pal(dark)
			accents := []string{k.accent, "#ECFF8A", "#101010"}
			for _, a := range accentPresets {
				accents = append(accents, a.hex)
			}
			for _, a := range accents {
				p.setAccent(a)
				on, rest := tabInks(&p)
				if c := min(contrast(on, p.paper), contrast(on, p.card)); c < 3 {
					t.Errorf("%s, dark %v, %s: the tab shown, %v, reads at %.2f", k.id, dark, a, on, c)
				}
				if c := contrast(rest, p.paper); c < 3 {
					t.Errorf("%s, dark %v, %s: the others, %v, read at %.2f", k.id, dark, a, rest, c)
				}
				if c := contrast(on, rest); c < 1.5 {
					t.Errorf("%s, dark %v, %s: the tab shown, %v, is like the others, %v: %.2f", k.id, dark, a, on, rest, c)
				}
				if min(contrast(p.accent, p.paper), contrast(p.accent, p.card)) >= 3 && on != p.accent {
					t.Errorf("%s, dark %v, %s: the tab shown is %v", k.id, dark, a, on)
				}
			}
		}
	}
}

// Above all that is drawn, the bars are away while a sheet or a page is over
// the tabs, and while the first run or the opening is.
func TestPhoneSystemBarsGiveWay(t *testing.T) {
	u, tt, f := iphone(t, "providers")
	step := func(what string, want bool, do func()) {
		t.Helper()
		do()
		phoneSettle(tt)
		if f.shown != want {
			t.Errorf("%s: shown %v, want %v", what, f.shown, want)
		}
	}
	step("a sheet", false, func() { f.onButton("more") })
	step("the sheet gone", true, func() { phoneSheetOpen("prov-add").Set(false) })
	step("a toast", true, func() { u.toasts.Set([]string{"剪贴板里没有文字"}) })
	step("a page", false, func() { u.phonePush("/settings/sec/devnet") })
	step("back", true, u.phoneBack)
	step("the first run", false, func() {
		u.editSnap(func(s *Snapshot) { s.Providers, s.Nodes = nil, nil }) // else it leaves by itself
		u.setup.on.Set(true)
	})
}

// In the system's stack a page has its bar for a head, and draws none; the
// tabs stay under it, for it to go off them, and what is opened over it takes
// the touches from the bar, and the light if it covers the page.
func TestPhoneStackedPage(t *testing.T) {
	was := inSystemStack
	inSystemStack = func(*ui.Router) bool { return true }
	defer func() { inSystemStack = was }()
	u, tt, f := iphone(t, "providers")
	drawn := func() bool { _, ok := tt.AccessByRole(ui.RoleButton, "返回"); return ok }
	if !f.shown || f.dead || f.over {
		t.Fatalf("the tabs: shown %v, dead %v, over %v", f.shown, f.dead, f.over)
	}
	step := func(what string, shown, dead, over bool, do func()) {
		t.Helper()
		do()
		phoneSettle(tt)
		if f.shown != shown || f.dead != dead || f.over != over {
			t.Errorf("%s: shown %v, dead %v, over %v; want %v, %v, %v", what, f.shown, f.dead, f.over, shown, dead, over)
		}
	}
	ended := f.ended
	step("a page", true, false, false, func() { u.provPhoneOpen(u.snap.Peek().Providers[0].ID) })
	if f.ended == ended {
		t.Error("the field under the page keeps the keyboard")
	}
	if drawn() {
		t.Errorf("the page draws a way back under the system's bar: %q", tt.Texts())
	}
	step("its sheet", true, true, true, func() {
		if err := tt.Click("更多"); err != nil {
			t.Fatal(err)
		}
	})
	if !tt.HasText("重命名") {
		t.Fatalf("更多 opened no sheet: %q", tt.Texts())
	}
	step("the sheet gone", true, false, false, func() { tt.Key(0, ui.KeyEscape) })
	step("back", true, false, false, u.phoneBack)
	step("a sheet over the tabs", false, true, true, func() { f.onButton("more") })
}

// The search in 活动: the words go to the filter, 取消 keeps them, 筛选
// counts them, and an offer opens the filter's sheet.
func TestPhoneSystemSearch(t *testing.T) {
	u, tt, f := iphone(t, "activity")
	a := &u.act
	f.onFocus(true)
	f.typeIn("r")
	f.typeIn("ro")
	phoneSettle(tt)
	if a.q.Peek() != "ro" || !a.searching.Peek() || f.texts > 1 {
		t.Fatalf("typed: q %q, searching %v, field set %d times", a.q.Peek(), a.searching.Peek(), f.texts)
	}
	if b := f.button("filter"); b == nil || b.Title != "1" || !b.On {
		t.Errorf("筛选 with words searched for: %+v", b)
	}
	if !tt.HasText("按 路由组 筛选…") || f.dock.Over <= 0 {
		t.Fatalf("no offers over the field (%v): %q", f.dock.Over, tt.Texts())
	}
	if err := tt.Click("按 路由组 筛选…"); err != nil {
		t.Fatal(err)
	}
	f.onFocus(false)
	phoneSettle(tt)
	if !a.pop.Peek() || a.popField.Peek() == "" || a.q.Peek() != "" || f.text != "" || f.shown {
		t.Errorf("offer taken: sheet %v at %q, q %q, field %q, shown %v", a.pop.Peek(), a.popField.Peek(), a.q.Peek(), f.text, f.shown)
	}
	a.pop.Set(false)
	a.conds.Set([]actCond{{Field: "route", Values: []string{"ai"}}})
	phoneSettle(tt)
	f.onErase()
	phoneSettle(tt)
	if len(a.conds.Peek()) != 0 {
		t.Errorf("delete in the empty field left %+v", a.conds.Peek())
	}
	f.onButton("live")
	phoneSettle(tt)
	if b := f.button("live"); !a.paused.Peek() || b.Symbol != "play.fill" {
		t.Errorf("实时 pressed: paused %v, %+v", a.paused.Peek(), b)
	}
}

// Each tab's field keeps its own words, and 取消 in 设置 goes back to the
// list.
func TestPhoneSystemFields(t *testing.T) {
	u, tt, f := iphone(t, "settings")
	f.typeIn("dns")
	phoneSettle(tt)
	f.onTab(2)
	phoneSettle(tt)
	if f.text != "" || f.button("scan") == nil {
		t.Errorf("提供商's field holds %q, buttons %+v", f.text, f.dock.Buttons)
	}
	f.typeIn("trojan://pw@hk.example.com:443#香港 01")
	phoneSettle(tt)
	if f.button("add") == nil || f.button("scan") != nil || !tt.HasText("将添加为") {
		t.Errorf("a link typed: buttons %+v", f.dock.Buttons)
	}
	f.onTab(3)
	phoneSettle(tt)
	if f.text != "dns" {
		t.Errorf("back in 设置 the field holds %q", f.text)
	}
	f.onButton("cancel")
	phoneSettle(tt)
	if u.set.query.Peek() != "" || f.text != "" {
		t.Errorf("取消 left %q, the field %q", u.set.query.Peek(), f.text)
	}
}

// Without the system's bars, as where they can't be made, Android's bar and
// tools are drawn.
func TestPhoneNoSystemBars(t *testing.T) {
	asIOS(t)
	bars, barsMade = nil, true
	u, tt := phoneFixture(t)
	u.page.Set("activity")
	phoneSettle(tt)
	if !tt.HasText("提供商") || !tt.HasText("筛选") {
		t.Errorf("no bar drawn: %q", tt.Texts())
	}
}

// ipad is the app on an iPad from iPadOS 26, in a window of that size.
func ipad(t *testing.T, w, h float32) (*UI, *ui.Tester, *fakeBars) {
	t.Helper()
	asIOS(t)
	f := bars.Bars.(*fakeBars)
	f.pad, bars.top = true, true
	clear(phoneSheets)
	u := fixtureUI()
	tt := ui.NewTester(u.view, w, h)
	tt.SetInsets(32, 0, 20, 0)
	phoneSettle(tt)
	phoneSettle(tt)
	return u, tt, f
}

// An iPad's tabs are the system's at the window's top: every page is one of
// them, no rail is drawn, and the state's pill has its place beside them.
func TestIPadSystemTabs(t *testing.T) {
	u, tt, f := ipad(t, 1024, 1366)
	defs := railTabs(true)
	if !f.shown || !f.atTop || f.dead || len(f.tabs) != len(defs) || f.tab != 0 || f.dock != nil {
		t.Fatalf("shown %v, at the top %v, dead %v, tabs %+v at %d, dock %+v", f.shown, f.atTop, f.dead, f.tabs, f.tab, f.dock)
	}
	for i, d := range defs {
		if _, ok := tt.AccessByRole(ui.RoleTab, d.zh); ok {
			t.Errorf("%s is drawn under the system's tabs", d.id)
		}
		f.onTab(i)
		phoneSettle(tt)
		if u.page.Peek() != d.id || f.tab != i {
			t.Errorf("tab %d pressed: page %q, tab %d", i, u.page.Peek(), f.tab)
		}
	}
	pill, ok := tt.Find("正常")
	if !ok || pill.Y < 32 || pill.Y+pill.H > 32+topBarH || pill.X < 1024-topSide {
		t.Errorf("the state's pill is at %+v (%v), not beside the tabs", pill, ok)
	}
	noUntracked(t, tt)
}

// Above all that is drawn, an iPad's tabs let a press by them close an open
// menu, and are away under a dialog and the first run.
func TestIPadSystemTabsGiveWay(t *testing.T) {
	u, tt, f := ipad(t, 1366, 1024)
	u.stateOpen.Set(true)
	phoneSettle(tt)
	if !f.shown || !f.dead {
		t.Errorf("the state's list open: shown %v, takes no touches %v", f.shown, f.dead)
	}
	u.stateOpen.Set(false)
	phoneSettle(tt)
	if !f.shown || f.dead {
		t.Errorf("the list gone: shown %v, takes no touches %v", f.shown, f.dead)
	}
	u.editSnap(func(s *Snapshot) { s.Providers, s.Nodes = nil, nil })
	u.setup.on.Set(true)
	phoneSettle(tt)
	if f.shown {
		t.Error("the tabs are over the first run")
	}
}

// As an iPad's window is made narrow and wide again its tabs go to the
// bottom and back, and work at each place.
func TestIPadWindowChangesTabs(t *testing.T) {
	u, tt, f := ipad(t, 1024, 1366)
	for _, size := range []ui.Size{{Width: 400, Height: 1000}, {Width: 1024, Height: 1000}, {Width: 800, Height: 500}, {Width: 400, Height: 800}} {
		w := size.Width
		tt.Resize(w, size.Height)
		phoneSettle(tt)
		phoneSettle(tt)
		defs, top := phoneTabs, w > 600
		if top {
			defs = railTabs(size.Height > 600) // in a low window the home has the groups
		}
		if !f.shown || f.atTop != top || len(f.tabs) != len(defs) {
			t.Fatalf("%v wide: shown %v, at the top %v, %d tabs", w, f.shown, f.atTop, len(f.tabs))
		}
		if got := tt.HasText("条线路"); got != (len(defs) == len(railTabs(true))) {
			t.Errorf("%v wide: the wide board's words on the map: %v", w, got)
		}
		for i := len(defs) - 1; i >= 0; i-- {
			f.onTab(i)
			phoneSettle(tt)
			if u.page.Peek() != defs[i].id || f.tab != i {
				t.Errorf("%v wide, tab %d pressed: page %q, tab %d", w, i, u.page.Peek(), f.tab)
			}
		}
	}
}
