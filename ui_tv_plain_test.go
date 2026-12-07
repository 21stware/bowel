package main

import (
	"testing"
	"time"
)

// TestTVHoldsStill: the home at rest asks a desktop for frames, for the
// map's pulse around you, and a TV for none (ui_tv_plain.go).
func TestTVHoldsStill(t *testing.T) {
	needsPorted(t, tvWindow...)
	var n int
	_, tt := perfUI("home", "straight", &n)
	tt.Advance(time.Second)
	if !tt.FrameRequested() {
		t.Fatal("desktop: the home at rest asks for no frame; the test finds nothing")
	}

	asTV(t)
	_, tt = perfUI("home", "straight", &n)
	tt.Advance(time.Second)
	if tt.FrameRequested() {
		t.Fatal("TV: the home at rest still asks for frames")
	}
}
