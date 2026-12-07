//go:build mygo0

package main

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A rail of three pages beside two rows of content, as a TV shows it: the
// left arrow back to the rail lands on the page shown, the right arrow goes
// into the content, and choosing a page on the rail keeps the focus on it.
func TestTVRailFocus(t *testing.T) {
	// TODO(mygo 1.0): ui.SpatialFocus is not in 1.0: see docs/ui/migration.md
	ui.SpatialFocus = true
	tvRailState = tvRail{}
	t.Cleanup(func() { ui.SpatialFocus = false; tvRailState = tvRail{} })
	page := "settings"
	pages := []string{"home", "activity", "settings"}
	tt := ui.NewTester(func() {
		ui.Row().Style(s.Gap(24)).Children(func() {
			items := map[string]ui.Element{}
			ui.Column().Style(s.Gap(8), s.Width(120)).Children(func() {
				for _, p := range pages {
					items[p] = ui.Button(p).Key(p).OnClick(func() { page = p })
				}
			})
			tvRailFocus(nil, items, page)
			ui.Column().Style(s.Gap(8)).Children(func() {
				// Level with the first item, as content starts at the top.
				ui.Button("top content").OnClick(func() {})
				ui.Button("lower content").OnClick(func() {})
			})
		})
	}, 800, 450)
	// Shown, the focus goes on the top left, the rail's first item, and
	// from there on the page shown.
	tt.Frame()
	if !tt.Focused("settings") {
		t.Fatal("the focus entering the rail is not on the page shown")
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
	if page != "activity" || !tt.Focused("activity") {
		t.Fatalf("OK chose %q, focus on activity %v", page, tt.Focused("activity"))
	}
	// Off, as on a phone, it leaves the focus alone.
	ui.SpatialFocus = false
	page = "home"
	tt.Frame()
	if !tt.Focused("activity") {
		t.Fatal("without a remote the rail moved the focus")
	}
}
