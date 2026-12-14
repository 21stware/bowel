package main

// The navigation rail: Material 3's, down the left edge, where the window
// is wide (600 DIPs and over) on Android — a phone turned on its side, a
// tablet, a TV. Its items are the tabs' (phoneTabs), one under another,
// each the tabs' face (phoneTabFace): the same indicator, icon and label.
// Under 600 the tabs are along the bottom (ui_phone_shell.go). It is by the
// width, not by how the phone is held: a tablet upright is as wide.
//
// Over it, the state light, which the desktop's title bar has (statePill):
// a dot that opens the same list. The pages beside it are the wide ones,
// the desktop's.
//
// A TV's remote moves the focus between the rail and the page with left
// and right (ui.SpatialFocus finds the items, buttons as they are); what
// it needs more is in railFocus, which the TV's focus code sets
// (ui_tv_focus_android.go). This file is the rail's; that one is the TV's.

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// railW is the rail's width, without the safe area on its left.
const railW float32 = 80

// railKey is the key of item id of the rail ("home", "activity", …), by
// which the TV's focus code finds it.
func railKey(id string) string { return "rail:" + id }

// railFocus, when set, is called as the rail's items are made and each
// time the page shown changes, with its items by id and the page shown:
// the TV's remote focus there (which item to focus coming back from the
// page, the page to go into with right). It is the TV's (tvRailFocus,
// ui_tv_focus.go), which does nothing where the window has no spatial
// focus (a phone, a tablet).
var railFocus func(u *UI, items map[string]ui.Element, page string) = tvRailFocus

// railSelect shows page id, as a press on its item does or the remote's
// OK on it: on the page shown, 主控 folds its cell open.
func (u *UI) railSelect(id string) {
	switch {
	case u.page.Peek() != id:
		u.page.Set(id)
	case id == "home" && u.home.x.Peek() != "":
		u.home.x.Set("")
		u.home.sub.Set("")
	}
}

// navRail is the rail, at the window's left, clear of the camera's hole and
// the system's buttons there (the safe area's left, which the window's root
// keeps).
func (u *UI) navRail(p *pal) {
	items := map[string]ui.Element{}
	// The window's root keeps it inside the safe area already; on the
	// paper, as the page, so the strip under the hole is of a piece with it.
	rail := ui.Column().Key("rail").Style(s.NoShrink(true), s.Width(railW), s.Height(s.Fill), s.Padding(8, 0, 8, 0), s.Gap(2), s.Align(s.Center), s.BorderColor(p.hair2), s.BorderWidth(0, 1, 0, 0)).Role(ui.RoleTabList).
		// One stop, entered on the page shown (a tab list's checked one):
		// a remote's left from the page lands there, not on whichever item
		// is level with where the focus was; up and down move along it.
		FocusGroup(ui.Vertical).FocusHome()
	rail.Children(func() {
		u.railState(p)
		ui.Box().Style(s.Height(6), s.NoShrink(true))
		for _, t := range phoneTabs { // the tabs are fixed
			id := t.id
			on := func() bool { return u.phoneTab() == id }
			label := i18n.T(t.zh, t.en)
			// Material 3's rail item: the indicator and the label under it,
			// 56 high, as wide as the rail; so the four and the light fit a
			// phone on its side under its status bar (about 360 high).
			b := ui.ButtonBase().Key(railKey(id)).Style(s.Direction(s.Vertical), s.Width(railW), s.MinHeight(56), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Gap(4)).
				Role(ui.RoleTab).Label(label).Checked(on).OnClick(func() { u.railSelect(id) })
			u.phoneTabFace(p, b, id, t.icon, label, on)
			items[id] = b
			if remoteUI() {
				b.Style(s.Width(railW - 8)) // its plate clear of the rail's edges
			}
			remoteFollows(b, func() {
				if u.page.Peek() != id {
					u.railSelect(id)
				}
			})
		}
	})
	if remoteUI() {
		ui.Watch(rail.FocusWithin, func(on, _ bool) { u.remoteRail.Set(on) })
	}
	ui.Watch(u.phoneTab, func(page, _ string) {
		if railFocus != nil {
			railFocus(u, items, page)
		}
	})
}

// railState is the state light at the rail's top: the dot of how things
// stand, and its word; a press opens the list the title bar's pill opens.
func (u *UI) railState(p *pal) {
	// The last issue gone, the list that showed it goes too; a dialog
	// opened over it closes it.
	ui.Watch(func() bool { return len(u.stateItems()) > 0 }, func(has, had bool) {
		if had && !has {
			u.stateOpen.Set(false)
		}
	})
	ui.Watch(func() bool {
		return u.quitOpen.Get() || u.lockAsk.Get() != "" || u.drop.open.Get() || u.link.open.Get()
	}, func(v, _ bool) {
		if v {
			u.stateOpen.Set(false)
		}
	})
	word := func() string {
		snap := u.snap.Get()
		return stateWord(snap.State, snap.Issue)
	}
	b := ui.ButtonBase().Key("rail-state").Style(s.Direction(s.Vertical), s.Width(railW), s.MinHeight(44), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Gap(4),
		s.Pressed(s.Background(p.hair2)), s.When(u.stateOpen.Get, s.Background(p.hair2))).
		Label(func() string { return i18n.T("查看状态", "See how things stand") + " · " + word() }).
		OnClick(func() { u.stateOpen.Set(!u.stateOpen.Peek()) })
	b.Children(func() {
		ui.Box().Style(s.Width(10), s.Height(10), s.Radius(p.r(radiusPill)), s.Background(func() s.Color { return u.stateColor(p) }))
		ui.Text(word).Style(s.FontSize(phoneTextLabel), s.FontWeight(600), s.TextColor(p.ink2), s.NoWrap(true), s.MaxWidth(railW-8), s.Ellipsis("…"))
	})
	// The list opens beside the light, over the page, as the pill's opens
	// under it.
	ui.PopoverBase(b, u.stateOpen, func(panel ui.Element) {
		panel.Key("rail-state-why")
		u.stateList(p, panel)
	}, ui.Placement{Side: ui.SideRight, Align: s.Start, Offset: 6})
}

// homeTab is in ui_phone.go: the settings call it.
