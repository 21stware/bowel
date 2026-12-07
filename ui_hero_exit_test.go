package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The exit's name keeps one line in every view of the hero, so that it
// travels between them as one shape: a name that wrapped in a narrow view
// would change its shape on the way.
func TestHeroExitOneLine(t *testing.T) {
	needsPorted(t, "ui_home.go")
	u := fixtureUI()
	const long = "香港 03 IPLC 专线 · 低延迟"
	u.editSnap(func(s *Snapshot) {
		for i, n := range s.Nodes {
			if n.Display == "香港 03 IPLC" {
				s.Nodes[i].Display = long
			}
		}
	})
	tt := ui.NewTester(u.view, 1060, 760)
	for _, x := range []string{"", "hero", "takeover", "routes", "map", "apps", "traffic"} {
		u.home.x.Set(x)
		tt.Frame()
		tt.Advance(2 * time.Second)
		r, ok := tt.Find(long) // the hero is built first
		if !ok || r.X > 300 || r.Y > 200 {
			t.Errorf("%q: no exit name in the hero: %v", x, r)
			continue
		}
		// Squeezed, it is 17 DIPs, or 24 in a wide strip (连接 open,
		// the hero over it): a line is 24 or 34 tall, two 46 or more.
		line := float32(60)
		if x != "" && x != "hero" {
			line = 40
		}
		if r.H > line {
			t.Errorf("%q: the exit's name is %.0f DIPs tall, more than a line", x, r.H)
		}
	}
	noUntracked(t, tt)
}
