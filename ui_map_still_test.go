package main

import (
	"bytes"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// In a window that is not in use the map holds still, however often what it
// shows is refreshed: the ring around you used to jump with each refresh,
// and the comets too where two came close together, as in a delay test. In
// use again, they go on from where they were.
func TestMapStillWhileInactive(t *testing.T) {
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Takeover.On, s.State = true, StateOK })
	tt := ui.NewTester(u.view, 1280, 800)
	tt.Advance(3 * time.Second)
	comets := func() (out []float32) {
		for _, id := range []string{"default", "ai", "media", "dev"} {
			if f := u.hero.flows[id]; f != nil {
				out = append(out, f.along...)
			}
		}
		return out
	}
	if len(comets()) == 0 {
		t.Fatal("no comets with the window in use")
	}
	tt.SetWindowActive(false)
	tt.Advance(time.Second)
	still, at := tt.Image(), comets()
	for _, every := range []time.Duration{time.Second, 100 * time.Millisecond} {
		for range 3 {
			tt.Advance(every)
			n := tt.Stats().Frames
			u.editSnap(func(*Snapshot) {})
			if tt.Frame(); tt.Stats().Frames == n {
				t.Fatal("the refresh drew nothing")
			}
			if !bytes.Equal(tt.Image().Pix, still.Pix) {
				t.Errorf("a refresh every %v moved the map", every)
			}
		}
	}
	tt.Advance(time.Minute)
	tt.SetWindowActive(true)
	if tt.Frame(); !slices.Equal(comets(), at) {
		t.Errorf("the comets leapt from %v to %v as the window came back", at, comets())
	}
	if tt.Advance(100 * time.Millisecond); slices.Equal(comets(), at) {
		t.Error("the comets hold still in a window in use")
	}
}
