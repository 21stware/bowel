package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestSharedCopiesScrollWithView: scrolling the expanded hero while its
// shared pieces are still landing takes their copies as far as the words
// around them, in the same frame, rather than leaving them behind to fly
// after the scroll.
func TestSharedCopiesScrollWithView(t *testing.T) {
	needsPorted(t, "ui_home.go")
	u := fixtureUI()
	tt := ui.NewTester(u.view, 1060, 520) // short enough for the hero to scroll
	tt.Frame()
	tt.Advance(2 * time.Second)
	type frame struct {
		shows ui.Rect
		move  bool
	}
	copies := map[string]frame{}
	shareFrame = func(k string, shows, _ ui.Rect, move bool) { copies[k] = frame{shows, move} }
	defer func() { shareFrame = nil }()

	u.home.x = "takeover"
	tt.Frame()
	const key = "takeover/entry:tun"
	// The scroll takes from about half way: the copies are still landing.
	for i := 0; i < 28; i++ {
		tt.Advance(16 * time.Millisecond)
	}
	if !copies[key].move {
		t.Fatalf("%s has landed already: nothing to test", key)
	}
	probe := func() float32 {
		r, ok := tt.Find("本地端口")
		if !ok {
			t.Fatalf("no 本地端口: %q", tt.Texts())
		}
		return r.Y
	}
	tt.Wheel(ui.Point{X: 300, Y: 400}, 0, 120, false, 0)
	scrolled, rode := false, 0
	for i := 0; i < 12; i++ {
		was, wasY := copies[key], probe()
		tt.Advance(16 * time.Millisecond)
		now, nowY := copies[key], probe()
		if !now.move {
			break
		}
		d, dc := nowY-wasY, now.shows.Y-was.shows.Y
		if abs32(d) > 2 {
			scrolled = true
			// The copy may still be landing, by a pixel or two a frame by
			// now; the scroll moves it as far as the words.
			if abs32(dc-d) > 2.5 {
				t.Errorf("frame %d: the view scrolled %.1f, the copy of %s moved %.1f", i, d, key, dc)
			} else {
				rode++
			}
		}
	}
	if !scrolled || rode == 0 {
		t.Fatalf("the hero didn't scroll while %s was landing (scrolled %v, rode %d)", key, scrolled, rode)
	}
	noUntracked(t, tt)
}
