package main

import (
	"testing"
	"time"
)

// TestTrayDoubleClick tells the second of two clicks within the double
// click time, and no other: not a slower second click, not a third.
func TestTrayDoubleClick(t *testing.T) {
	const within = 500 * time.Millisecond
	t0 := time.Unix(1000, 0)
	var c trayClicks
	steps := []struct {
		at   time.Duration
		want bool
	}{
		{0, false},                      // a click: the panel
		{300 * time.Millisecond, true},  // the second, soon: the window
		{450 * time.Millisecond, false}, // a third begins anew
		{2 * time.Second, false},        // too late for a double
		{2*time.Second + within, true},  // just in time
		{5 * time.Second, false},
	}
	for i, s := range steps {
		if got := c.double(t0.Add(s.at), within); got != s.want {
			t.Errorf("click %d at %v: double %v, want %v", i, s.at, got, s.want)
		}
	}
}

// TestTrayDoubleClickClockBack takes no click after the clock went back as
// the end of a double click.
func TestTrayDoubleClickClockBack(t *testing.T) {
	var c trayClicks
	t0 := time.Unix(1000, 0)
	c.double(t0, time.Second)
	if c.double(t0.Add(-100*time.Millisecond), time.Second) {
		t.Fatal("a click before the last one ended a double click")
	}
}

// TestDoubleClickTime is a time a person can double click in.
func TestDoubleClickTime(t *testing.T) {
	if d := doubleClickTime(); d < 100*time.Millisecond || d > 5*time.Second {
		t.Fatalf("double click time %v", d)
	}
}
