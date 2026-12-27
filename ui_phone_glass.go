package main

// An iPhone's tab bar, and the tools over it, and an iPad's, are the system's own
// (internal/iosbars): UITabBar, a field and buttons, of Liquid Glass from
// iOS 26, over the pages, which scroll under them with the skin's texture.
// They are above all that is drawn, so they are away while a sheet or a
// dialog is open. This file says what they show and hears what is done with
// them; the pages leave them room (underTabs). An iPad's tab bar is at the
// top, where its system has it, over the desktop's pages, whose tools are
// their own (topBar). Android keeps Material's bar (phoneTabBar) and rail
// (navRail) and the tools the pages draw, and an iPad before iPadOS 26 the
// rail.

import (
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/iosbars"
)

// sysBars is the system's bars, and the page's side of them. An app on an
// iPhone has one window, and so one of these (barsNow).
type sysBars struct {
	iosbars.Bars
	// top is whether a tablet's tabs are the bar at the top (topTabs).
	top bool
	// tabs is how much of the screen's bottom the tab bar takes, what the
	// system covers there included.
	tabs *ui.Signal[float32]
	// docks is how tall each tab's dock is, and over what the page draws
	// on top of it (overDock).
	docks, over map[string]*ui.Signal[float32]
	// height is the dock's last told, dock the one it has, and text what
	// its field holds; rest is what the system covers of the screen's
	// bottom without the keyboard. Used on the main thread only.
	height float32
	rest   float32
	dock   *barDock
	text   string
	// post runs what the bars tell in the window showing them, nil while
	// none does.
	post  func(func())
	onTab func(i int)
	// turn counts the components that have shown them. As an iPad's window
	// goes from one shell to another, the new one's begins before the old
	// one's ends.
	turn int
}

// barDock is a tab's dock, and what it does.
type barDock struct {
	iosbars.Dock
	text   *ui.Signal[string]
	focus  func(on bool)
	submit func()
	erase  func()
	press  func(id string)
}

var (
	bars     *sysBars
	barsMade bool
	// newBars makes the system's bars; the tests' are their own.
	newBars = iosbars.NewBars
)

const (
	// tabBarFirst is what the tab bar takes until it has told: iOS 26's
	// on a phone with a home indicator.
	tabBarFirst = 83
	// dockFirst is how tall a dock is until it has told, one line.
	dockFirst = 48
	// barsGap is between the bars, and between them and what a page ends
	// with.
	barsGap = 8
	// barsX is the dock's inset, the tab bar's on iOS 26.
	barsX = 21

	// topTabsH is how tall the tab bar at the top is, and topBarH the strip
	// under the status bar it stands in.
	topTabsH = 44
	topBarH  = topTabsH + barsGap
	// topSide is what the tab bar leaves at each end of the strip, for the
	// state's pill, and topSideNarrow in a window under topNarrowW wide.
	topSide, topSideNarrow = 180, 104
	topNarrowW             = 900
)

// barsNow returns the system's bars, made at the first call; nil where
// there are none.
func barsNow() *sysBars {
	if barsMade || !onIOS || appleTV { // a TV has the rail
		return bars
	}
	barsMade = true
	b, err := newBars()
	if err != nil {
		return nil // the bar and the tools as Android's, drawn
	}
	bars = &sysBars{Bars: b, tabs: ui.NewSignal[float32](tabBarFirst), height: dockFirst, docks: map[string]*ui.Signal[float32]{}, over: map[string]*ui.Signal[float32]{}}
	bars.top = b.Top()
	for _, t := range phoneTabs {
		bars.docks[t.id], bars.over[t.id] = ui.NewSignal[float32](0), ui.NewSignal[float32](0)
	}
	bars.listen()
	return bars
}

// glassTabs says whether the phone's tab bar and tools are the system's.
func glassTabs() bool { return barsNow() != nil }

// topTabs says whether a tablet's tabs are the system's, at the window's top.
func topTabs() bool {
	b := barsNow()
	return b != nil && b.top
}

// listen has the bars tell the window showing them what is done with them.
func (b *sysBars) listen() {
	in := func(fn func()) {
		if b.post != nil {
			b.post(fn)
		}
	}
	dock := func(fn func(d *barDock)) {
		in(func() {
			if b.dock != nil {
				fn(b.dock)
			}
		})
	}
	b.Listen(
		func(i int) { in(func() { b.onTab(i) }) },
		func(s string) {
			dock(func(d *barDock) {
				b.text = s // before the signal, whose watch would tell the field
				d.text.Set(s)
			})
		},
		func(on bool) {
			dock(func(d *barDock) {
				if d.focus != nil {
					d.focus(on)
				}
			})
		},
		func() {
			dock(func(d *barDock) {
				if d.submit != nil {
					d.submit()
				}
			})
		},
		func() {
			dock(func(d *barDock) {
				if d.erase != nil {
					d.erase()
				}
			})
		},
		func(id string) { dock(func(d *barDock) { d.press(id) }) },
		func(tabs, h float64) {
			in(func() {
				b.tabs.Set(float32(tabs))
				if h > 0 {
					b.height = float32(h)
				}
				b.measured()
			})
		},
	)
}

// measured gives the tab whose dock it is the dock's height.
func (b *sysBars) measured() {
	if b.dock != nil {
		page, _, _ := strings.Cut(b.dock.ID, ":")
		b.docks[page].Set(b.height)
	}
}

// phoneBars has the system's bars show over the phone's pages for as long as
// they are the window's view: the skin's look, the tabs, and the tab's dock.
func (u *UI) phoneBars(p *pal) {
	b := barsNow()
	c := ui.Current()
	r := u.phone.router
	b.SetTop(false, 0)
	u.sysTabs(p, phoneTabs, u.phoneTab, func(id string) {
		switch {
		case u.page.Peek() != id:
			u.page.Set(id)
		case id == "home" && u.home.x.Peek() != "":
			u.phoneFold() // the tab shown, pressed again: back to its top
		}
	})
	ui.WatchFunc(func() *barDock { return u.barDock(u.phoneTab()) }, func(d, _ *barDock) {
		b.dock = d
		if d == nil {
			b.SetDock(nil)
			return
		}
		b.SetDock(&d.Dock)
		b.measured()
	}, func(x, y *barDock) bool {
		return x == y || x != nil && y != nil && reflect.DeepEqual(x.Dock, y.Dock)
	})
	// What a field holds, when it isn't the user who changed it there: a
	// page's own as the tab changes, a word taken out.
	type held struct{ id, text string }
	ui.Watch(func() held {
		if d := u.barDock(u.phoneTab()); d != nil {
			return held{d.ID, d.text.Get()}
		}
		return held{}
	}, func(h, was held) {
		if h.id != "" && (h.id != was.id || h.text != b.text) {
			b.text = h.text
			b.SetText(h.text)
		}
	})
	safe := c.SafeArea()
	ui.Watch(func() float32 { return safe.Get().Bottom }, func(v, _ float32) {
		if ui.Untrack(phoneTabBarShown) {
			b.rest = v
		}
	})
	covered := c.Covered()
	ui.Watch(func() bool {
		if !u.phone.splashDone.Get() || u.setup.on.Get() {
			return false
		}
		// Under a page pushed they stand, for it to go off them, whatever
		// is over that page.
		if u.phone.stacked && r.Path() != "/" {
			return true
		}
		return r.Path() == "/" && covered.Get() == ui.Uncovered
	}, func(on, _ bool) { b.SetShown(on) })
	if !u.phone.stacked {
		return
	}
	ui.Watch(func() bool { return covered.Get() == ui.Uncovered }, func(on, _ bool) { b.SetLive(on) })
	ui.Watch(func() bool { return covered.Get() == ui.CoveredWhole }, func(on, _ bool) { b.SetOver(on) })
	ui.Watch(r.Path, func(path, _ string) {
		if path != "/" {
			b.EndEditing() // the field stays on the page under
		}
	})
}

// sysTabs has the system's tab bar be defs' in p's look, page the one shown
// and press what a press on one does, for as long as the component calling it
// lasts, which then shows it.
func (u *UI) sysTabs(p *pal, defs []phoneTabDef, page func() string, press func(id string)) {
	b := barsNow()
	b.turn++
	turn := b.turn
	b.post = ui.Current().Post
	b.onTab = func(i int) { press(defs[i].id) }
	on, rest := tabInks(p)
	b.SetLook(iosbars.Look{Dark: p.dark, Tint: rgba(on), Rest: rgba(rest), Ink: rgba(p.ink), Hint: rgba(p.mute), Warn: rgba(p.warn)})
	b.SetLive(true)
	type tabs struct {
		shown int
		warn  bool
	}
	ui.Watch(func() tabs {
		return tabs{max(slices.IndexFunc(defs, func(d phoneTabDef) bool { return d.id == page() }), 0), u.providerWarn()}
	}, func(t, _ tabs) {
		var l []iosbars.Tab
		for _, d := range defs {
			l = append(l, iosbars.Tab{Title: i18n.T(d.zh, d.en), Symbol: d.symbol, Badge: t.warn && d.id == "providers"})
		}
		b.SetTabs(l, t.shown)
	})
	ui.OnCleanup(func() {
		if b.turn == turn {
			b.post = nil
			b.SetShown(false)
		}
	})
}

// topBar is the strip an iPad's pages begin under, in place of the rail: the
// system's tab bar in its middle, over what is drawn here, and the state's
// pill at its end, as in the desktop's title bar.
func (u *UI) topBar(p *pal) {
	b := barsNow()
	c := ui.Current()
	b.dock = nil
	b.SetDock(nil)
	side := func() float32 {
		if c.Size().Get().Width < topNarrowW {
			return topSideNarrow
		}
		return topSide
	}
	ui.Watch(side, func(w, _ float32) { b.SetTop(true, float64(w)) })
	u.sysTabs(p, railTabs(u.hasRoutesTab()), u.railPage, u.railSelect)
	covered := c.Covered()
	ui.Watch(func() bool { return !u.setup.on.Get() && covered.Get() != ui.CoveredWhole }, func(on, _ bool) { b.SetShown(on) })
	// A press on it while a menu is open closes the menu.
	ui.Watch(func() bool { return covered.Get() == ui.Uncovered }, func(on, _ bool) { b.SetLive(on) })
	// Over the pages: the map goes on behind it (mapHeadView).
	ui.Row().Key("top-bar").Style(style.Height(topBarH), style.NoShrink(true), style.Padding(0, paneX, barsGap, paneX), style.Align(style.Center), style.Justify(style.End), style.ZIndex(1)).Children(func() {
		pill := touchPad(u.statePill(p).Style(style.MaxWidth(func() float32 { return side() - paneX })), 0, 24)
		head := &u.hero.head
		head.bar = []ui.Element{pill}
		ui.Watch(pill.Size().Get, func(_, _ ui.Size) { head.repaint() })
	})
}

// overPages is what stands over the wide window's pages, which the map on
// 总控 goes on behind: the desktop's title bar, or an iPad's tabs and the
// status bar over them. Read in a binding, it follows it.
func overPages() float32 {
	if topTabs() {
		return ui.Current().SafeArea().Get().Top + topBarH
	}
	return titleBarHeight()
}

// barDock is the dock of tab pg, nil for none. Read in a binding, it
// follows what it shows, but for the field's words.
func (u *UI) barDock(pg string) *barDock {
	switch pg {
	case "activity":
		return u.actBarDock()
	case "providers":
		return u.provBarDock()
	case "settings":
		return u.setBarDock()
	}
	return nil
}

// actBarDock is 活动's: the search, 筛选, 测试 and 实时.
func (u *UI) actBarDock() *barDock {
	a := &u.act
	tab := a.tab.Get()
	s := u.actPhoneSrc(tab)
	filter := iosbars.Button{ID: "filter", Symbol: "line.3.horizontal.decrease", Label: i18n.T("筛选", "Filter")}
	if n := u.actPhoneFilterNumber(s); n > 0 {
		filter.Title, filter.On = strconv.Itoa(n), true
	}
	btns := []iosbars.Button{filter}
	if u.snap.Get().Imported == nil { // else there is no routing to test
		btns = append(btns, iosbars.Button{ID: "test", Title: i18n.T("测试", "Test"), Label: i18n.T("测试一个地址走哪个路由", "Test where an address goes")})
	}
	live := iosbars.Button{ID: "live", Symbol: "pause.fill", Label: i18n.T("实时，点按暂停", "Live, tap to pause")}
	if a.paused.Get() {
		live.Symbol, live.On, live.Label = "play.fill", true, i18n.T("已暂停，点按继续", "Paused, tap to resume")
	}
	btns = append(btns, live)
	return &barDock{
		Dock: iosbars.Dock{ID: "activity:" + tab, Placeholder: i18n.T("搜索", "Search"), Label: s.label, Search: true,
			Cancel: i18n.T("取消", "Cancel"), Buttons: btns, Over: float64(barsNow().over["activity"].Get())},
		text:  s.q,
		focus: a.searching.Set,
		erase: func() { s.dropCond() },
		press: func(id string) {
			switch id {
			case "filter":
				u.actPhoneFilterOpen()
			case "test":
				a.testSheet.Set(true)
			case "live":
				a.paused.Set(!a.paused.Peek())
			}
		},
	}
}

// provBarDock is 提供商's: the field a link is pasted in, with 添加 once
// there is one, 扫码 before, and the other ways to add.
func (u *UI) provBarDock() *barDock {
	pr := &u.prov
	add := func() { u.provAdd(pr.input.Peek()) }
	do := iosbars.Button{ID: "scan", Symbol: "qrcode.viewfinder", Label: i18n.T("扫码", "Scan QR")}
	switch {
	case u.pending("add"):
		w := i18n.T("添加中…", "Adding…")
		do = iosbars.Button{ID: "add", Title: w, Label: w, On: true, Off: true}
	case strings.TrimSpace(pr.input.Get()) != "":
		w := i18n.T("添加", "Add")
		do = iosbars.Button{ID: "add", Title: w, Label: w, On: true}
	}
	return &barDock{
		Dock: iosbars.Dock{ID: "providers", Placeholder: i18n.T("粘贴订阅或节点链接", "Paste a link"), Label: i18n.T("添加提供商", "Add provider"),
			Buttons: []iosbars.Button{do, {ID: "more", Symbol: "plus", Label: i18n.T("更多添加方式", "More ways to add")}}},
		text:   pr.input,
		submit: add,
		press: func(id string) {
			switch id {
			case "add":
				add()
				barsNow().EndEditing()
			case "scan":
				phoneSheetOpen("prov-scan").Set(true)
			case "more":
				phoneSheetOpen("prov-add").Set(true)
			}
		},
	}
}

// setBarDock is 设置's: its search.
func (u *UI) setBarDock() *barDock {
	w := i18n.T("搜索设置", "Search settings")
	return &barDock{
		Dock:  iosbars.Dock{ID: "settings", Placeholder: w, Label: w, Search: true, Cancel: i18n.T("取消", "Cancel")},
		text:  u.set.query,
		press: func(string) { u.set.query.Set("") }, // 取消: back to the list
	}
}

// rgba is col as iosbars has it.
func rgba(col style.Color) int64 {
	col = col.SRGB()
	return int64(col.R)<<24 | int64(col.G)<<16 | int64(col.B)<<8 | int64(col.A)
}

// barsFoot is how far over a page's bottom a tab's dock stands: over the
// tab bar, or over the keyboard while it is up. Read in a binding, it
// follows them.
func barsFoot() float32 {
	if !phoneTabBarShown() {
		return barsGap
	}
	return barsNow().tabs.Get() - ui.Current().SafeArea().Get().Bottom + barsGap
}

// glassTabsRoom is what the tab bar takes of a page's bottom, over what the
// system covers there, for a page that ends over it: 0 with no such bar, or
// the keyboard over it. Read in a binding, it follows it.
func glassTabsRoom() float32 {
	if !glassTabs() || !phoneTabBarShown() {
		return 0
	}
	return barsFoot()
}

// phoneTabsFoot is the room tab pg leaves at its bottom. Under the glass
// only 主控, a board that fits its screen, ends above it: the others scroll
// on under it, and their lists end with underTabs.
func phoneTabsFoot(p *pal, pg string) float32 {
	switch {
	case !glassTabs():
		return decoFoot(p)
	case pg == "home":
		return glassTabsRoom()
	}
	return 0
}

// dockRoom is what tab pg's dock takes of its page's bottom, with what is
// drawn on it and what is under it.
func dockRoom(pg string) float32 {
	h := barsFoot()
	for _, s := range []*ui.Signal[float32]{barsNow().docks[pg], barsNow().over[pg]} {
		if v := s.Get(); v > 0 {
			h += v + barsGap
		}
	}
	return h
}

// underTabs is the padding of the list tab pg scrolls, x at its sides and
// foot at its end, which comes to rest clear of the tab's dock and of the
// tab bar.
func (u *UI) underTabs(pg string, x, foot float32) style.Attr {
	return style.Padding(func() style.Edges {
		e := style.Edges{Right: x, Bottom: foot, Left: x}
		if glassTabs() {
			e.Bottom += dockRoom(pg)
		}
		return e
	})
}

// overDock is what tab pg's page draws on top of its dock, over the list,
// while show says so.
func (u *UI) overDock(p *pal, pg string, show func() bool, body func()) {
	u.tabEdge(p, pg)
	h := barsNow().over[pg]
	ui.Watch(show, func(on, _ bool) {
		if !on {
			h.Set(0)
		}
	})
	ui.Show(show, func() {
		box := ui.Column().Key("over-dock").Style(style.Position(style.Absolute), style.Left(barsX), style.Right(barsX), style.Gap(barsGap),
			style.Bottom(func() float32 { return barsFoot() + barsNow().docks[pg].Get() + barsGap }))
		ui.Watch(box.Size().Get, func(s, _ ui.Size) {
			if ui.Untrack(show) {
				h.Set(s.Height)
			}
		})
		box.Children(body)
	})
}

// actOverDock is what 活动 draws on its dock: the conditions in force, and
// while words are typed what they offer to filter to.
func (u *UI) actOverDock(p *pal, s *actSrc) {
	a := &u.act
	offers := ui.NewMemoFunc(s.offers, slices.Equal)
	offering := func() bool { return a.searching.Get() && len(offers.Get()) > 0 }
	filtered := func() bool { return u.actPhoneFiltered(s) }
	u.overDock(p, "activity", func() bool { return offering() || filtered() }, func() {
		ui.Show(offering, func() {
			popFrame(ui.Column().Key(s.key+"offers"), p).Style(style.Padding(6)).Children(func() {
				ui.ScrollView().Key("sugs").Style(style.MaxHeight(actSelectMaxHeight)).Children(func() {
					option := func(string) ui.Element { return ui.ButtonBase() } // actPick sets the words
					ui.For(offers, func(sg actSug) string { return sg.key }, func(sg actSug) {
						u.actSugRow(p, s, option, barsNow().EndEditing, sg, offers.Get)
					})
				})
			})
		})
		ui.Show(filtered, func() {
			ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX)).Key(s.key + "pchips").Children(func() {
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() { u.actPhoneInForce(p, s) })
			})
		})
	})
}

// tabEdge is what a tab's list fades under before it reaches the tab's dock
// and the tab bar, the scroll edge effect of iOS 26: the page's paper over
// it, more and more down to the dock's foot, so that a row's words don't
// show whole between the bars.
func (u *UI) tabEdge(p *pal, pg string) {
	safe := ui.Current().SafeArea()
	ui.Box().Key("tab-edge").Style(style.Position(style.Absolute), style.Left(0), style.Right(0),
		style.Bottom(func() float32 { return -safe.Get().Bottom }),
		style.Height(func() float32 { return safe.Get().Bottom + dockRoom(pg) })).
		IgnoreInput(true).AccessHidden(true).
		Draw(func(pt *ui.Painter, r ui.Rect) {
			const most = .72
			h := ui.Untrack(func() float32 { return dockRoom(pg) - barsFoot() })
			pt.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: h}, ui.LinearGradient{From: p.paper.Alpha(0), To: p.paper.Alpha(most), Angle: 180}, 0)
			pt.Fill(ui.Rect{X: r.X, Y: r.Y + h, W: r.W, H: r.H - h}, p.paper.Alpha(most), 0)
		})
}

// phoneToasts places the window's toasts over the tab bar and the dock of
// the tab shown, which would otherwise cover them.
func (u *UI) phoneToasts() {
	if !glassTabs() {
		return
	}
	safe := ui.Current().SafeArea()
	ui.ToastViewport(func(v ui.Element) {
		v.Style(style.AlignSelf(style.Center), style.Margin(func() style.Edges {
			e := style.Edges{Top: style.AutoMargin, Right: 16, Bottom: 16, Left: 16}
			if r := u.phone.router; onPhone() && !u.setup.on.Get() && r != nil && r.Path() == "/" {
				e.Bottom = barsGap + dockRoom(u.phoneTab())
			}
			e.Bottom += safe.Get().Bottom // the toasts' layer is the whole screen
			return e
		}))
	})
}

// decoBleed places the skin's texture out to the screen's edges, under what
// the system covers of them, but above foot of the bottom when there is
// some: a bar that stands there.
func decoBleed(foot func() float32) style.Attr {
	safe := ui.Current().SafeArea()
	return style.Of(style.Position(style.Absolute),
		style.Left(func() float32 { return -safe.Get().Left }),
		style.Top(func() float32 { return -safe.Get().Top }),
		style.Right(func() float32 { return -safe.Get().Right }),
		style.Bottom(func() float32 {
			if f := foot(); f > 0 {
				return f
			}
			return -safe.Get().Bottom
		}))
}

// tabInks are what the tab bar's tabs are drawn in. on is the one shown: the
// accent, and as much of the ink in it as it takes to read on the glass,
// which takes after the page. rest is the others: the ink, muted where the
// one shown is as good as ink itself.
func tabInks(p *pal) (on, rest style.Color) {
	on = p.accent
	for i := 1; i <= 10 && min(contrast(on, p.paper), contrast(on, p.card)) < 3; i++ {
		on = p.accent.Mix(p.ink, float32(i)/10)
	}
	if contrast(on, p.ink) < 1.5 {
		return on, p.mute
	}
	return on, p.ink
}
