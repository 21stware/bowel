package main

// The phone's opening: on a cold start the logo's line draws itself on
// the paper, and as soon as the core and the first snapshot are in, or
// at the latest a second on, it fades into the home. It takes no press:
// what is under it can be used at once.

import (
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	splashDraw  = 450 * time.Millisecond  // the line drawing itself
	splashLeast = 550 * time.Millisecond  // shown at least, the line done
	splashMost  = 1100 * time.Millisecond // shown at most, ready or not
	splashFade  = 250 * time.Millisecond
)

// phoneSplash draws the opening over the window, until it is done.
func (u *UI) phoneSplash(c *ui.Context, p *pal) {
	ph := &u.phone
	if ph.splashDone {
		return
	}
	now := c.Now()
	if ph.splashAt.IsZero() {
		ph.splashAt = now
	}
	el := now.Sub(ph.splashAt)
	ready := u.snap.Core.State != "" && u.snap.Core.State != "starting"
	if ph.splashOut.IsZero() && el >= splashLeast && (ready || el >= splashMost) {
		ph.splashOut = now
	}
	fade := float32(0)
	if !ph.splashOut.IsZero() {
		fade = min(1, float32(now.Sub(ph.splashOut))/float32(splashFade))
		if fade >= 1 {
			ph.splashDone = true
			return
		}
	}
	c.AnimationFrame()
	drawn := ui.CubicBezier(.32, .72, 0, 1)(min(1, float32(el)/float32(splashDraw)))
	ui.Overlay(c, func() {
		ui.Column(c.Key("splash")).Absolute().Left(0).Top(0).Right(0).Bottom(0).Background(p.paper).
			Opacity(1 - fade).IgnoreInput(true).AccessHidden(true).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			logoDrawing(c, p.ink, 96, drawn).Scale(.94+.06*drawn, .94+.06*drawn)
		})
	})
}

// logoDrawing is logoMark with only the first part of its line, frac of
// it, drawn.
func logoDrawing(c *ui.Context, col ui.Color, h, frac float32) ui.Element {
	const x0, y0, span = 15 - logoWidth/2, 18 - logoWidth/2, 182 - 18 + logoWidth
	s := h / span
	w := (185 - 15 + logoWidth) * s
	n := int(float32(len(logoPoints)/2) * frac)
	return ui.Box(c).Size(w, h).Shrink(0).Draw(func(pt *ui.Painter, r ui.Rect) {
		if n < 2 {
			return
		}
		var line ui.Path
		for i := 0; i < n; i++ {
			x, y := r.X+(float32(logoPoints[2*i])-x0)*s, r.Y+(float32(logoPoints[2*i+1])-y0)*s
			if i == 0 {
				line.MoveTo(x, y)
			} else {
				line.LineTo(x, y)
			}
		}
		line.Cap(ui.RoundCap).Join(ui.RoundJoin)
		pt.StrokePath(&line, logoWidth*s, col)
	})
}
