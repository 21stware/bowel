//go:build mygo0

package main

import "github.com/egoist/mygo/ui"

// tvRail is what the remote's focus remembers of the navigation rail
// between frames.
type tvRail struct {
	in   bool   // the focus was on one of its items
	page string // the item chosen
}

var tvRailState tvRail

// tvRailFocus keeps the remote's focus sensible on the navigation rail
// (railFocus, called once its items are built each frame): the focus coming
// back to the rail, by the left arrow from the content, lands on the page
// shown rather than on the item nearest to where it was; and the page
// changing while the focus is on the rail takes the focus with it. The
// right arrow goes into the content by where things are (ui.SpatialFocus).
// It does nothing without a remote.
func tvRailFocus(u *UI, items map[string]ui.Element, page string) {
	// TODO(mygo 1.0): ui.SpatialFocus is not in 1.0: see docs/ui/migration.md
	if !ui.SpatialFocus {
		return
	}
	s := &tvRailState
	cur, ok := items[page]
	in := false
	for _, e := range items {
		if e.Focused() {
			in = true
			break
		}
	}
	if ok && in && !cur.Focused() && (!s.in || s.page != page) {
		cur.Focus()
	}
	s.in, s.page = in, page
}
