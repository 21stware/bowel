package main

import "time"

// trayClicks tells a double click on the tray icon from two clicks. mygo
// reports each click on the icon to OnClick, both clicks of a double click
// included, and no double click of its own: two clicks within the system's
// double click time (doubleClickTime) are one.
type trayClicks struct{ last time.Time }

// double says whether a click at now ends a double click. One that does is
// not the first of another: a third click is a click again.
func (t *trayClicks) double(now time.Time, within time.Duration) bool {
	if !t.last.IsZero() && now.Sub(t.last) >= 0 && now.Sub(t.last) <= within {
		t.last = time.Time{}
		return true
	}
	t.last = now
	return false
}

// defaultDoubleClick is the double click time where the system's cannot be
// read: Windows' own default.
const defaultDoubleClick = 500 * time.Millisecond
