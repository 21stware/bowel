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
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// railW is the rail's width, without the safe area on its left.
const railW float32 = 80

// railKey is the key of item id of the rail ("home", "activity", …), by
// which the TV's focus code finds it.
func railKey(id string) string { return "rail:" + id }

// railFocus, when set, is called each frame the rail is built, with its
// items by id and the page shown: the TV's remote focus there (which item
// to focus coming back from the page, the page to go into with right).
// It is the TV's (tvRailFocus, ui_tv_focus.go), which does nothing where
// the window has no spatial focus (a phone, a tablet).
var railFocus func(c *ui.Context, u *UI, items map[string]ui.Element, page string) = tvRailFocus

// railTest shows the rail where the platform has none (the tests run on a
// computer).
var railTest bool

// railShown reports whether the window has the rail: Android or a TV, at
// 600 DIPs or more.
func railShown(c *ui.Context) bool {
	w, _ := c.Size()
	return (onAndroid || onTV || railTest) && w >= phoneWidth
}

// railSelect shows page id, as a press on its item does or the remote's
// OK on it: on the page shown, 主控 folds its cell open.
func (u *UI) railSelect(id string) {
	switch {
	case u.page != id:
		u.page = id
	case id == "home" && u.home.x != "":
		u.home.x, u.home.sub = "", ""
	}
}

// navRail is the rail, at the window's left, clear of the camera's hole and
// the system's buttons there (the safe area's left, which the window's root
// keeps).
func (u *UI) navRail(c *ui.Context, p *pal) {
	page := u.page
	if !phoneTabKnown(page) {
		page = "home"
	}
	items := map[string]ui.Element{}
	// The window's root keeps it inside the safe area already; on the
	// paper, as the page, so the strip under the hole is of a piece with it.
	rail := ui.Column(c.Key("rail")).Shrink(0).Width(railW).FillHeight().Padding(8, 0, 8, 0).Gap(2).
		AlignItems(ui.Center).BorderWidth(0, 1, 0, 0).BorderColor(p.hair2).Role(ui.RoleTabList)
	rail.Children(func() {
		u.railState(c, p)
		ui.Box(c).Height(6).Shrink(0)
		for _, t := range phoneTabs {
			id := t.id
			on := page == id
			label := i18n.T(t.zh, t.en)
			// Material 3's rail item: the indicator and the label under it,
			// 56 high, as wide as the rail; so the four and the light fit a
			// phone on its side under its status bar (about 360 high).
			b := ui.ButtonBase(c.Key(railKey(id))).Column().Width(railW).MinHeight(56).Shrink(0).AlignItems(ui.Center).Justify(ui.Center).Gap(4).
				Role(ui.RoleTab).Label(label).Checked(on).OnClick(func() { u.railSelect(id) })
			u.phoneTabFace(c, p, b, id, t.icon, label, on)
			items[id] = b
		}
	})
	if railFocus != nil {
		railFocus(c, u, items, page)
	}
}

// railState is the state light at the rail's top: the dot of how things
// stand, and its word; a press opens the list the title bar's pill opens.
func (u *UI) railState(c *ui.Context, p *pal) {
	items := u.stateItems()
	if len(items) == 0 && u.stateHad || u.quitOpen || u.lockAsk != "" || u.drop.open || u.link.open {
		u.stateOpen = false
	}
	u.stateHad = len(items) > 0
	word := stateWord(u.snap.State, u.snap.Issue)
	b := ui.ButtonBase(c.Key("rail-state")).Column().Width(railW).MinHeight(44).Shrink(0).AlignItems(ui.Center).Justify(ui.Center).Gap(4).
		Label(i18n.T("查看状态", "See how things stand") + " · " + word).OnClick(func() { u.stateOpen = !u.stateOpen })
	if b.Pressed() || u.stateOpen {
		b.Background(p.hair2)
	}
	b.Children(func() {
		ui.Box(c).Size(10, 10).Radius(p.r(5)).Background(u.stateColor(p))
		ui.Text(c, word).FontSize(11).FontWeight(600).TextColor(p.ink2).NoWrap().MaxWidth(railW - 8).Ellipsis("…")
	})
	// The list opens beside the light, over the page, as the pill's opens
	// under it.
	ui.PopoverBase(c.Key("rail-state-why"), b, &u.stateOpen, func(panel ui.Element) {
		panel.AttachTo(b, ui.AnchorTopEnd, ui.AnchorTopStart).Margin(0, 0, 0, 6)
		u.stateList(c, p, panel, items)
	})
}

// homeTab is a text that names the home page by its tab: 主控 where the
// tabs or the rail call it so (a phone's width, Android, a TV), 代理 under
// the desktop's title bar.
func (u *UI) homeTab(zh, en, deskZh, deskEn string) string {
	if u.phone.shown || onAndroid || onTV || railTest {
		return i18n.T(zh, en)
	}
	return i18n.T(deskZh, deskEn)
}
