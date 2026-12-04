package main

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// anaCell is 分析: the map of where traffic goes, with how much of it goes
// now over it. Expanded, the map takes the top of the cell and the
// traffic by route is under it. The map's pane is one element in every
// view, so it grows and shrinks with the cell rather than being drawn anew.
func (u *UI) anaCell(c *ui.Context, p *pal, v string, box ui.Rect) {
	mh := box.H
	if v == "expanded" {
		mh = max(min(box.H, 300), box.H*.7)
	}
	ui.Column(c.Key("ana")).Fill().Children(func() {
		ui.Box(c.Key("map-pane")).Height(mh).Shrink(0).
			Transition(ui.ElementTransition{Animation: &motion, Size: true}).
			Children(func() { u.mapCell(c, p, v, ui.Rect{X: box.X, Y: box.Y, W: box.W, H: mh}) })
		if v != "expanded" {
			return
		}
		ui.Box(c).Height(1).Shrink(0).Background(p.hair)
		in := ui.Scroll(c.Key("ana-detail")).Grow(1).Padding(14, 26, 18, 26)
		open := motion
		open.Delay = 110 * time.Millisecond
		q := in.AnimateTo("open", 1, open)
		in.Opacity(q).Children(func() { u.speedDetail(c, p) })
	})
}
