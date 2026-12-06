package ui

import (
	"math"
	"testing"
	"time"
)

// TestEmphasizedPath checks Material's emphasized easing against its path,
// AOSP's fast_out_extra_slow_in.xml: it passes the joint of its two cubics
// at (0.166666, 0.4), ends at (1, 1), and only rises.
func TestEmphasizedPath(t *testing.T) {
	if v := Emphasized(0.166666); math.Abs(float64(v)-0.4) > 1e-3 {
		t.Errorf("at the joint, %v, want 0.4", v)
	}
	if Emphasized(0) != 0 || Emphasized(1) != 1 {
		t.Errorf("ends at %v and %v", Emphasized(0), Emphasized(1))
	}
	last := float32(0)
	for i := 1; i <= 1000; i++ {
		v := Emphasized(float32(i) / 1000)
		if v < last-1e-6 {
			t.Fatalf("falls at %v: %v after %v", float32(i)/1000, v, last)
		}
		last = v
	}
	// Fast out, extra slow in: most of the way in the first third.
	if v := Emphasized(0.25); v < 0.75 {
		t.Errorf("a quarter of the time in, %v", v)
	}
}

// stylePages pushes and pops a page in style s and calls see with the
// pages, the one going away first, at each of ms since the change.
func stylePages(t *testing.T, s pageStyle, push bool, ms []int, see func(ms int, old, cur *node)) {
	t.Helper()
	saved := routerStyle
	routerStyle = s
	defer func() { routerStyle = saved }()
	r := NewRouter("/a")
	tt, now := clockTester(func(c *context) {
		r.coreView(c, func(rt *Route) { coreText(c, "Page "+rt.Path()) })
	}, 400, 800)
	if !push {
		r.Push("/a/b")
		tt.Frame()
		*now = now.Add(3 * time.Second)
		tt.Frame()
		r.Back()
	} else {
		r.Push("/a/b")
	}
	tt.Frame()
	start := *now
	for _, m := range ms {
		*now = start.Add(time.Duration(m) * time.Millisecond)
		tt.Frame()
		pages := tt.rt.c.root.first.children()
		if len(pages) != 2 {
			if m < 400 {
				t.Fatalf("%d ms in, %d pages", m, len(pages))
			}
			continue
		}
		see(m, pages[0], pages[1])
	}
}

func nearBy(a, b, d float32) bool { return float32(math.Abs(float64(a-b))) <= d }

// TestMaterialPush checks Android's push: on AOSP's 450 ms and emphasized
// easing (activity_open_enter), the page comes across the whole width from
// the right, never fading, as the one going away goes 25% left.
func TestMaterialPush(t *testing.T) {
	stylePages(t, pageMaterial, true, []int{0, 30, 50, 91, 133, 225, 300, 449}, func(ms int, old, cur *node) {
		e := Emphasized(float32(ms) / 450)
		if got, want := cur.translatePct[0], 100*(1-e); !nearBy(got, want, 0.2) {
			t.Errorf("%d ms: page at %v%%, want %v%%", ms, got, want)
		}
		if got, want := old.translatePct[0], -25*e; !nearBy(got, want, 0.1) {
			t.Errorf("%d ms: page going away at %v%%, want %v%%", ms, got, want)
		}
		if cur.opacitySet && cur.opacity != 1 || old.opacitySet && old.opacity != 1 {
			t.Errorf("%d ms: a page fades, %v and %v", ms, cur.opacity, old.opacity)
		}
	})
}

// TestMaterialPop checks Android's back: the page going away slides right
// across the whole width, never fading, the one before coming from 25%
// left.
func TestMaterialPop(t *testing.T) {
	stylePages(t, pageMaterial, false, []int{0, 35, 76, 118, 225, 449}, func(ms int, old, cur *node) {
		e := Emphasized(float32(ms) / 450)
		if got, want := old.translatePct[0], 100*e; !nearBy(got, want, 0.2) {
			t.Errorf("%d ms: page going away at %v%%, want %v%%", ms, got, want)
		}
		if got, want := cur.translatePct[0], -25*(1-e); !nearBy(got, want, 0.1) {
			t.Errorf("%d ms: page at %v%%, want %v%%", ms, got, want)
		}
		if old.opacitySet && old.opacity != 1 {
			t.Errorf("%d ms: page going away fades, %v", ms, old.opacity)
		}
	})
}

// TestCupertinoPush checks iOS's push: the page slides over the whole
// width as a spring without bounce of 0.5 s (SwiftUI's Spring.smooth),
// critically damped, ω = 2π / 0.5 s: 1 − (1 + ωt)·e^(−ωt) of the way at t,
// never past its place, the page under it going 30% as far.
func TestCupertinoPush(t *testing.T) {
	w := 2 * math.Pi / 0.5
	var xs []float32
	stylePages(t, pageCupertino, true, []int{16, 50, 100, 150, 200, 300, 400, 500, 700}, func(ms int, old, cur *node) {
		ts := float64(ms) / 1000
		p := 1 - (1+w*ts)*math.Exp(-w*ts)
		x := cur.st.x
		xs = append(xs, x)
		if want := float32(400 * (1 - p)); !nearBy(x, want, 4) {
			t.Errorf("%d ms: page at %v, want %v (critically damped, 0.5 s)", ms, x, want)
		}
		if x < 0 {
			t.Errorf("%d ms: page past its place, %v", ms, x)
		}
		if want := float32(-0.3 * 400 * p); !nearBy(old.st.x, want, 4) {
			t.Errorf("%d ms: page under it at %v, want %v", ms, old.st.x, want)
		}
	})
	for i := 1; i < len(xs); i++ {
		if xs[i] > xs[i-1] {
			t.Errorf("the page goes back: %v", xs)
		}
	}
}

// TestDesktopSlideUnchanged checks that elsewhere pages slide as before:
// 250 ms, easing out, from the right.
func TestDesktopSlideUnchanged(t *testing.T) {
	if a := (&Router{}).animation(1); routerStyle == pageSlide && (a.Duration != slideTime || a.Spring != (SpringOptions{})) {
		t.Errorf("the desktop's slide is %+v", a)
	}
}

// TestMaterialBackGesture checks Android's predictive back (AOSP
// CrossActivityBackAnimation): the page shrinks toward 0.9 as the gesture
// goes, the one before at 0.9 coming from 96 DIPs left; let go, the page
// going away fades in the first fifth of 450 ms as the one before grows to
// its place.
func TestMaterialBackGesture(t *testing.T) {
	saved := routerStyle
	routerStyle = pageMaterial
	defer func() { routerStyle = saved }()
	r := NewRouter("/a")
	tt, now := clockTester(func(c *context) {
		r.coreView(c, func(rt *Route) { coreText(c, "Page "+rt.Path()) })
	}, 400, 800)
	r.Push("/a/b")
	tt.Frame()
	*now = now.Add(3 * time.Second)
	tt.Frame()
	scale := func(n *node) float32 { return n.transform.m.A }
	for _, g := range []float32{0.25, 0.5, 1} {
		r.swiping, r.swipe = true, g*materialPeekPortion
		tt.Frame()
		pages := tt.rt.c.root.first.children()
		if len(pages) != 2 {
			t.Fatalf("at %v, %d pages", g, len(pages))
		}
		lower, cur := pages[0], pages[1]
		if want := 1 - 0.1*g; !nearBy(scale(cur), want, 1e-3) {
			t.Errorf("at %v the page is scaled %v, want %v", g, scale(cur), want)
		}
		if !nearBy(scale(lower), 0.9, 1e-3) {
			t.Errorf("at %v the page before is scaled %v", g, scale(lower))
		}
	}
	// Let go: the gesture commits, and the slide goes on from it.
	r.Back()
	r.endSwipe()
	tt.Frame()
	start := *now
	for _, ms := range []int{45, 90, 225, 440} {
		*now = start.Add(time.Duration(ms) * time.Millisecond)
		tt.Frame()
		pages := tt.rt.c.root.first.children()
		if len(pages) != 2 {
			t.Fatalf("%d ms after letting go, %d pages", ms, len(pages))
		}
		old, cur := pages[0], pages[1]
		lin := float32(ms) / 450
		if want := float32(math.Max(float64(1-5*lin), 0)); !nearBy(old.opacity, want, 0.02) {
			t.Errorf("%d ms: page going away at alpha %v, want %v", ms, old.opacity, want)
		}
		if want := 0.9 + 0.1*Emphasized(lin); !nearBy(scale(cur), want, 2e-3) {
			t.Errorf("%d ms: page before scaled %v, want %v", ms, scale(cur), want)
		}
	}
}
