package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestTurnedBackPiecesKeepUpWithViews: 分组策略 opened and shut quickly, as
// a user clicking it and pressing Escape a few times in a row, its pieces
// turned back on their way (names, exits, delays) get to their places as
// soon as the view they fly into opens round them, not a third of the way
// off while its rows already show in place.
func TestTurnedBackPiecesKeepUpWithViews(t *testing.T) {
	needsPorted(t, "ui_home.go")
	u := fixtureUI()
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Frame()
	tt.Advance(2 * time.Second)
	var worst float32
	shareFrame = func(k string, shows, here ui.Rect, move bool) {
		if move && strings.HasPrefix(k, "routes/") {
			worst = max(worst, abs32(shows.X-here.X), abs32(shows.Y-here.Y))
		}
	}
	defer func() { shareFrame = nil }()
	// Open, shut, open, shut, at a quick click's pace.
	for _, x := range []string{"routes", "", "routes"} {
		u.home.x = x
		tt.Frame()
		for i := 0; i < 16; i++ {
			tt.Advance(16 * time.Millisecond)
		}
	}
	u.home.x = ""
	tt.Frame()
	tt.Advance(16 * time.Millisecond)
	worst = 0
	tt.Advance(16 * time.Millisecond)
	from := worst // how far the furthest piece has to go, as it turns
	if from < 50 {
		t.Fatalf("the pieces barely turned: %.1f DIPs to go", from)
	}
	for at := 32; at < 216; at += 16 {
		tt.Advance(16 * time.Millisecond)
	}
	worst = 0
	tt.Advance(16 * time.Millisecond)
	left := worst / from
	opened := u.home.showing["routes"]["normal"]
	if left > 1-opened {
		t.Errorf("216 ms after turning back, the pieces have %.0f%% of their way to go while the view they fly into is %.0f%% open", left*100, opened*100)
	}
	noUntracked(t, tt)
}
