package main

import (
	"math/rand"
	"sort"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Opened and shut at random, quickly, as a restless hand does, the board's
// shared pieces stay smooth: no piece jumps for a frame on its way (a snap
// stands out as one frame's step far larger than those around it), each
// lands where its piece in place is before that shows, and none is lost
// on the way. A view turned back as it opens or folds goes on from as
// much of it as showed, never all of it or none at once, and two views of
// a cell never show over each other.
func TestSharedPiecesMonkey(t *testing.T) {
	needsPorted(t, "ui_home.go")
	cells := []string{"", "hero", "takeover", "routes", "map", "apps", "traffic"}
	for seed := int64(1); seed <= 6; seed++ {
		u := fixtureUI()
		tt := ui.NewTester(u.view, 1060, 760)
		tt.Frame()
		tt.Advance(2 * time.Second)

		type sample struct {
			at          time.Duration
			shows, here ui.Rect
			move        bool
			first, last int // the board's frames it was drawn in, at the time
		}
		var now time.Duration
		seen := map[string][]sample{}
		shareFrame = func(k string, shows, here ui.Rect, move bool) {
			ss := seen[k]
			first := u.home.frame
			if n := len(ss); n > 0 && ss[n-1].at == now {
				first = ss[n-1].first
				ss = ss[:n-1] // the frame's last say
			}
			seen[k] = append(ss, sample{now, shows, here, move, first, u.home.frame})
		}
		rng := rand.New(rand.NewSource(seed))
		var next time.Duration
		var slow, total time.Duration
		frames := 0
		showed := map[string]float32{}
		for now = 0; now < 5*time.Second; now += 16 * time.Millisecond {
			if now >= next {
				// Mostly back and forth on one cell, which turns its
				// pieces on their way; now and then another cell.
				if u.home.x != "" && rng.Intn(3) > 0 {
					u.home.x = ""
				} else {
					u.home.x = cells[rng.Intn(len(cells))]
				}
				tt.Frame()
				next = now + time.Duration(16+rng.Intn(400))*time.Millisecond
			}
			t0 := time.Now()
			tt.Advance(16 * time.Millisecond)
			d := time.Since(t0)
			total += d
			slow = max(slow, d)
			frames++
			for cell, views := range u.home.showing {
				for v, q := range views {
					k := cell + "/" + v
					// A leaving view fades in 120 ms, by up to .36 a
					// frame at first (leaveFade): more is a jump.
					if was, ok := showed[k]; ok && abs32(q-was) > .4 {
						t.Errorf("seed %d: %s goes from %.2f of it showing to %.2f in a frame at %v", seed, k, was, q, now)
					}
				}
			}
			// One view of a cell at a time: never two of them over half
			// shown, as the same rows twice would be.
			for cell, views := range u.home.showing {
				n := 0
				for _, q := range views {
					if q > .5 {
						n++
					}
				}
				if n > 1 {
					t.Errorf("seed %d: %s shows %v at once at %v", seed, cell, views, now)
				}
			}
			clear(showed)
			for cell, views := range u.home.showing {
				for v, q := range views {
					showed[cell+"/"+v] = q
				}
			}
		}
		shareFrame = nil
		noUntracked(t, tt)
		t.Logf("seed %d: %d frames, %v a frame on average, %v at most", seed, frames, total/time.Duration(frames), slow)

		keys := make([]string, 0, len(seen))
		for k := range seen {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			ss := seen[k]
			step := func(a, b ui.Rect) float32 {
				// Not its width: a piece is laid out at its own width all
				// the way and only scaled, and a row's box is often far
				// wider than its words; what shows is its words.
				return max(abs32(b.X-a.X), abs32(b.Y-a.Y), abs32(b.H-a.H))
			}
			// A piece the leaving view lacked, new as its view arrives,
			// has nowhere to fly from: its copy, showing where it is all
			// along, would be drawn over its view as that opens.
			for i := 0; i < len(ss); {
				if !ss[i].move {
					i++
					continue
				}
				j, still := i, true
				for ; j < len(ss) && ss[j].move; j++ {
					s := ss[j]
					still = still && max(abs32(s.shows.X-s.here.X), abs32(s.shows.Y-s.here.Y), abs32(s.shows.H-s.here.H)) < .5
				}
				// Not drawn in the frame before its first at the time: the
				// frames at one time count as one, and it moves by the last.
				newcomer := i == 0 || ss[i].first-ss[i-1].last > 1
				if still && newcomer && j-i > 3 {
					t.Errorf("seed %d: %s shows its copy where its piece is, from %v to %v", seed, k, ss[i].at, ss[j-1].at)
				}
				i = j
			}
			for i := 1; i < len(ss); i++ {
				a, b := ss[i-1], ss[i]
				gapped := b.at-a.at > 16*time.Millisecond
				// A copy that stops showing hands over to its piece in
				// place, which shows where the copy was.
				if a.move && !b.move && !gapped {
					if off := max(abs32(a.shows.X-a.here.X), abs32(a.shows.Y-a.here.Y), abs32(a.shows.H-a.here.H)); off > 1.5 {
						t.Errorf("seed %d: %s hands over %.1f DIPs off its place at %v", seed, k, off, a.at)
					}
				}
				if !a.move || !b.move || gapped || i+1 >= len(ss) || !ss[i+1].move || ss[i+1].at-b.at > 16*time.Millisecond {
					continue
				}
				// Heights and places change frame by frame as a curve
				// or spring has them: never one frame's leap.
				before, d, after := step(ss[max(i-2, 0)].shows, a.shows), step(a.shows, b.shows), step(b.shows, ss[i+1].shows)
				if d > 6 && d > 3*max(before, after) {
					t.Errorf("seed %d: %s leaps %.1f DIPs at %v, between steps of %.1f and %.1f: %v to %v", seed, k, d, b.at, before, after, a.shows, b.shows)
				}
			}
		}
	}
}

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
		u.home.x = x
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
