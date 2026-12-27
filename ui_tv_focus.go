package main

import (
	"sync/atomic"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// tvRemote is set once the device is known to be a TV, driven by a remote
// (ui_tv_focus_android.go, tv_apple.go): its arrows then move the focus by
// where things are.
var tvRemote atomic.Bool

// tvRailFocus keeps the remote's focus sensible on the navigation rail
// (railFocus, called as the rail's items are made and each time the page
// shown changes): the page changing while the focus is on the rail takes
// the focus with it. The arrows go between the rail and the page by where
// things are (SetSpatialFocus). It does nothing without a remote.
func tvRailFocus(u *UI, items map[string]ui.Element, page string) {
	if !tvRemote.Load() {
		return
	}
	ui.Current().SetSpatialFocus(true)
	cur, ok := items[page]
	if !ok {
		return
	}
	for _, e := range items {
		if ui.Untrack(e.Focused) {
			if e != cur {
				cur.Focus()
			}
			return
		}
	}
}

// tvRevealRoom is what a scroll shows past the focus: its shadow
// (tvFocusRoom) and the next row's edge.
const tvRevealRoom = 48

// tvFocusRoom marks what the remote's focus may land on. The focus lifts
// it, as 0.4.13's did: a surface a step lighter than the cards (tvLifted),
// rimmed in the theme color, raised off the page by a soft shadow over its
// neighbors, its words in their own colors; it neither grows nor moves.
// The rim is painted inside the edge, so it takes no room: out of the
// focus a thing keeps its own edge, a hairline or none, and nothing inside
// shifts as the focus comes. A hairline of its own takes the theme color
// too, over the rim.
// Nothing animates, so a press of the remote redraws in one frame only the
// place the focus left and the one it reached, not the screen over the
// frames of an animation, which a TV box's GPU draws slowly.
func tvFocusRoom(b ui.Element, p *pal) ui.Element {
	// The ring's reach is what a scroll keeps in view around the focus, so
	// a row scrolled in isn't flush with the screen's edge; the ring itself
	// is not drawn, a card's width out from the card.
	b.FocusRingOffset(tvRevealRoom).FocusRing(false)
	return b.Style(style.Focused(style.ZIndex(2), style.Background(tvLifted(p)), style.BorderColor(p.accentLine),
		style.Shadow(style.BoxShadow{Y: 8, Blur: 24, Spread: -4, Color: tvLiftShade(p)}, style.BoxShadow{Spread: 2, Color: p.accentLine, Inset: true})))
}

// tvLifted is the surface under the focus: a step lighter than anything a
// dark skin draws, white on a light one.
func tvLifted(p *pal) style.Color {
	if p.dark {
		return p.card.Mix(p.ink, .10)
	}
	return style.RGB(255, 255, 255)
}

// tvLiftShade is the shadow under the focus: soft, and darker on a dark
// skin, where the paper is near black.
func tvLiftShade(p *pal) style.Color {
	if p.dark {
		return style.RGBA(0, 0, 0, .45)
	}
	return p.ink.Alpha(.16)
}
