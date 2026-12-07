//go:build mygo0

package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// railItem is the box of the rail's item id, by its label.
func railItem(tt *ui.Tester, id string) (ui.Rect, bool) {
	for _, t := range phoneTabs {
		if t.id == id {
			a, ok := tt.AccessByRole(ui.RoleTab, t.zh)
			return a.Bounds, ok
		}
	}
	return ui.Rect{}, false
}

// TestNavRail: at 600 wide and over, on Android or a TV, the pages are down
// the left on the rail, clear of the safe area's left (a phone on its side:
// the camera's hole, the system's buttons), and the title bar's tabs are
// gone; under 600 the tabs are at the bottom again. The page shown, and
// the cell open on 主控, stay through the turn.
func TestNavRail(t *testing.T) {
	railTest = true
	defer func() { railTest = false }()
	u := fixtureUI()
	// A phone on its side, the hole on the left: 792×363 with 32 on the left
	// and the system's buttons, 48, on the right.
	tt := ui.NewTester(u.view, 792, 363)
	tt.SetInsets(0, 48, 0, 32)
	actPhoneSettle(tt)
	shot(t, tt, "rail-home")
	if u.phone.shown {
		t.Fatal("the phone's shell at 792 wide")
	}
	for _, id := range []string{"home", "activity", "providers", "settings"} {
		f, ok := railItem(tt, id)
		if !ok {
			t.Fatalf("no rail item %q", id)
		}
		if f.X < 31 || f.X+f.W > 32+railW+1 {
			t.Fatalf("rail item %q at %v, not clear of the left 32", id, f)
		}
	}
	// As short as the phone's, under its status bar: the route groups all
	// there, in a scroll, none folded into a row of how many more.
	tt.SetSize(792, 335)
	actPhoneSettle(tt)
	shot(t, tt, "rail-home-short")
	for _, r := range u.snap.Routes {
		if _, ok := tt.Find(r.Name); !ok {
			t.Fatalf("route group %q not on the short board: %q", r.Name, tt.Texts())
		}
	}
	tt.SetSize(792, 363)
	actPhoneSettle(tt)
	// The pages, by the rail.
	for _, pg := range []struct{ id string }{{"activity"}, {"providers"}, {"settings"}, {"home"}} {
		f, _ := railItem(tt, pg.id)
		tt.ClickAt(f.X+f.W/2, f.Y+f.H/2)
		actPhoneSettle(tt)
		if u.page != pg.id {
			t.Fatalf("rail %q shows page %q", pg.id, u.page)
		}
		shot(t, tt, "rail-"+pg.id)
	}
	// The light opens the state's list.
	a, ok := tt.Access("查看状态 · " + stateWord(u.snap.State, u.snap.Issue))
	if !ok {
		t.Fatal("no state light on the rail")
	}
	f := a.Bounds
	tt.ClickAt(f.X+f.W/2, f.Y+f.H/2)
	actPhoneSettle(tt)
	if !u.stateOpen {
		t.Fatal("the light doesn't open the list")
	}
	shot(t, tt, "rail-state")
	tt.Key(0, ui.KeyEscape)
	actPhoneSettle(tt)

	// The other way round: the hole on the right, the buttons on the left.
	tt.SetInsets(0, 32, 0, 48)
	actPhoneSettle(tt)
	f, _ = railItem(tt, "home")
	if f.X < 47 {
		t.Fatalf("rail item at %v, under the left 48", f)
	}
	shot(t, tt, "rail-home-reverse")

	// Turned upright, mid-page: the tabs at the bottom, the same page.
	f, _ = railItem(tt, "activity")
	tt.ClickAt(f.X+f.W/2, f.Y+f.H/2)
	actPhoneSettle(tt)
	tt.SetSize(390, 800)
	tt.SetInsets(32, 0, 16, 0)
	actPhoneSettle(tt)
	if !u.phone.shown || u.page != "activity" {
		t.Fatalf("upright: phone %v, page %q", u.phone.shown, u.page)
	}
	// 主控's tab is the bottom tabs', not a rail's.
	if f, ok := railItem(tt, "home"); !ok || f.Y < 700 {
		t.Fatalf("主控's tab at %v at 390 wide, not along the bottom", f)
	}
	// 主控 with a cell open, turned on its side and back: still open.
	u.page = "home"
	u.phoneExpand("apps")
	actPhoneSettle(tt)
	tt.SetSize(792, 363)
	tt.SetInsets(0, 48, 0, 32)
	actPhoneSettle(tt)
	if u.home.x != "apps" {
		t.Fatalf("on its side, cell %q", u.home.x)
	}
	shot(t, tt, "rail-home-apps")
	tt.SetSize(390, 800)
	tt.SetInsets(32, 0, 16, 0)
	actPhoneSettle(tt)
	if u.home.x != "apps" || u.phone.open != "apps" {
		t.Fatalf("upright again, cell %q / %q", u.home.x, u.phone.open)
	}

	// A tablet on its side (the OPPO Pad's 1280×800): the rail, and the
	// desktop's board beside it at its own proportions.
	u.phoneFold()
	tt.SetSize(1280, 800)
	tt.SetInsets(24, 0, 0, 0)
	actPhoneSettle(tt)
	if f, ok := railItem(tt, "home"); !ok || f.X > 1 || u.phone.shown {
		t.Fatalf("tablet: rail item at %v, phone %v", f, u.phone.shown)
	}
	shot(t, tt, "rail-tablet")
}
