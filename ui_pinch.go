//go:build mygo0

package main

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// homePinch is one touchpad pinch over the home board: how far it has
// zoomed so far, when its last step came, and whether it has already
// folded or opened a cell. A pinch comes as steps with no start or end,
// so a pause between steps ends one.
type homePinch struct {
	scale float32
	last  time.Time
	done  bool
}

const (
	pinchPause = 300 * time.Millisecond
	pinchFold  = .85 // a pinch in to this folds the expanded cell up
	pinchOpen  = 1.2 // a pinch out to this opens the cell under it
)

// pinchCell has a cell of the home board take touchpad pinches (on
// Windows, a touchpad's scrolling with Ctrl held): pinching in folds the
// expanded cell up, as × does, and pinching out over another cell opens
// it, as clicking it does. One pinch does it once, and a little zoom
// either way does nothing. The expanded map takes the pinches over it
// itself, to zoom; scrolling and everything else go on as before.
func (u *UI) pinchCell(e ui.Element, id, view string) {
	e.HandleInput(func(ev ui.InputEvent) bool {
		// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
		if ev.Kind != ui.InputZoom {
			return false
		}
		h := &u.home
		pp := &h.pinch
		if pp.last.IsZero() || ev.Time.Sub(pp.last) > pinchPause {
			*pp = homePinch{scale: 1}
		}
		pp.last = ev.Time
		pp.scale *= ev.Scale
		switch {
		case pp.done:
		case pp.scale <= pinchFold && h.x != "":
			h.x, h.sub = "", ""
			pp.done = true
		case pp.scale >= pinchOpen && view != "expanded":
			h.x, h.sub, h.query, h.region = id, "", "", ""
			pp.done = true
		}
		return true
	})
}
