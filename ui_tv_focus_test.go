package main

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// needsSpatial skips t until the vendored MyGo moves the focus by where
// things are (Context.SetSpatialFocus), as a remote's arrows need.
func needsSpatial(t testing.TB) {
	t.Helper()
	var c *ui.Context
	if _, ok := any(c).(interface{ SetSpatialFocus(bool) }); !ok {
		t.Skip("needs spatial focus (ui.Context.SetSpatialFocus) in the vendored MyGo")
	}
}

// A rail of three pages beside two rows of content, as a TV shows it: the
// left arrow back to the rail lands on the page shown (the tab list's
// checked one), the right arrow goes into the content, and choosing a page
// on the rail keeps the focus on it.
func TestTVRailFocus(t *testing.T) {
	needsSpatial(t)
	tvRemote.Store(true)
	t.Cleanup(func() { tvRemote.Store(false) })
	page := ui.NewSignal("settings")
	pages := []string{"home", "activity", "settings"}
	tt := ui.NewTester(func() {
		ui.Row().Style(s.Gap(24)).Children(func() {
			items := map[string]ui.Element{}
			ui.Column().Role(ui.RoleTabList).FocusGroup(ui.Vertical).Style(s.Gap(8), s.Width(120)).Children(func() {
				for _, p := range pages {
					items[p] = ui.Button(p).Key(p).Role(ui.RoleTab).Checked(func() bool { return page.Get() == p }).OnClick(func() { page.Set(p) })
				}
			})
			ui.Watch(page.Get, func(pg, _ string) { tvRailFocus(nil, items, pg) })
			ui.Column().Style(s.Gap(8)).Children(func() {
				// Level with the first item, as content starts at the top.
				ui.Button("top content").OnClick(func() {})
				ui.Button("lower content").OnClick(func() {})
			})
		})
	}, 800, 450)
	tt.Frame()
	if err := tt.Focus("settings"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyRight)
	if !tt.Focused("top content") && !tt.Focused("lower content") {
		t.Fatal("right did not go into the content")
	}
	tt.Key(0, ui.KeyUp)
	if !tt.Focused("top content") {
		t.Fatal("up in the content did not reach the top")
	}
	tt.Key(0, ui.KeyLeft) // nearest is home, level with it
	tt.Frame()
	if !tt.Focused("settings") {
		t.Fatal("left back to the rail did not land on the page shown")
	}
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	if !tt.Focused("activity") {
		t.Fatal("up on the rail did not move along it")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if page.Peek() != "activity" || !tt.Focused("activity") {
		t.Fatalf("OK chose %q, focus on activity %v", page.Peek(), tt.Focused("activity"))
	}
	noUntracked(t, tt)
}

// The page changing while the focus is on the rail takes the focus with
// it; without a remote, as on a phone, the rail leaves the focus alone.
func TestTVRailFollowsPage(t *testing.T) {
	for _, remote := range []bool{true, false} {
		tvRemote.Store(remote)
		page := ui.NewSignal("home")
		tt := ui.NewTester(func() {
			items := map[string]ui.Element{}
			ui.Column().Children(func() {
				for _, p := range []string{"home", "activity"} {
					items[p] = ui.Button(p).Key(p).OnClick(func() {})
				}
			})
			ui.Watch(page.Get, func(pg, _ string) { tvRailFocus(nil, items, pg) })
		}, 400, 300)
		tt.Frame()
		if err := tt.Focus("home"); err != nil {
			t.Fatal(err)
		}
		page.Set("activity")
		tt.Frame()
		if got := tt.Focused("activity"); got != remote {
			t.Errorf("remote %v: the focus followed the page %v, want %v", remote, got, remote)
		}
		noUntracked(t, tt)
	}
	tvRemote.Store(false)
}
