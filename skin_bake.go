package main

// Baked textures. A skin's texture is painted in every frame that paints
// the window whole: about once a second at rest, but in every frame of an
// animation, as a cell of the board opening. The few that cost much to
// paint, thousands of specks, strips or dots (pal.bake), are painted once
// into a bitmap of the GPU (ui.Canvas), which those frames draw as one
// image: painted again only when what they show changes, their skin, its
// colors, the size of what they cover or the display's scale. While that
// size keeps changing, as a window is resized, they are painted as they
// were, and baked once it has stood still a moment.

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// bakeSettle is how long the size of what a texture covers must stand
// still before it is baked at that size.
const bakeSettle = 250 * time.Millisecond

// bakeKey is what a baked texture shows: the colors its painting reads,
// and its size in pixels at its scale.
type bakeKey struct {
	look  uint64
	w, h  int
	scale float32
}

// baked is the texture baked in one place, as the main window or a card
// of the skin picker.
type baked struct {
	key bakeKey
	cv  *ui.Canvas
	// sized is the size last asked for, and since when.
	sized bakeKey
	since time.Time
}

// bakes are the textures baked by place. Views are built and painted on
// one goroutine.
var bakes = map[string]*baked{}

// bakeScale, while a texture is baked, is the pixels a DIP of the place it
// is baked for: the canvas is painted in its own pixels, one a DIP.
var bakeScale float32

// pxScale is the pixels a DIP of what pt paints, also while it bakes.
func pxScale(pt *ui.Painter) float32 {
	if bakeScale > 0 {
		return bakeScale
	}
	return pt.Scale()
}

// paintTexture paints p's texture over r, from a bitmap baked for place
// when p's texture is one to bake.
func paintTexture(pt *ui.Painter, r ui.Rect, p *pal, place string) {
	// At one pixel a DIP a canvas loses the masks of its paths and
	// gradients (MyGo v0.11.1): baked there, a texture keeps only its
	// rectangles. It is painted live, which at that scale costs a quarter
	// of the pixels.
	if !p.bake || r.W <= 0 || r.H <= 0 || pt.Scale() == 1 {
		// A skin that bakes nothing keeps no bitmap of the one before.
		delete(bakes, place)
		p.deco(pt, r, p)
		return
	}
	s := pt.Scale()
	key := bakeKey{look: p.look(), w: int(math.Ceil(float64(r.W * s))), h: int(math.Ceil(float64(r.H * s))), scale: s}
	b := bakes[place]
	if b == nil {
		b = &baked{}
		bakes[place] = b
	}
	if b.cv == nil || b.key != key {
		now := pt.Now()
		if b.sized != key {
			b.sized, b.since = key, now
		}
		// Baked before at another size, and the size still changing: as
		// it was, until it stands still.
		if b.cv != nil && b.key.look == key.look && now.Sub(b.since) < bakeSettle {
			p.deco(pt, r, p)
			pt.After(bakeSettle - now.Sub(b.since))
			return
		}
		cv := ui.NewCanvas(key.w, key.h)
		cv.Draw(pt, func(cp *ui.Painter) {
			bakeScale = s
			defer func() { bakeScale = 0 }()
			cp.Transform(ui.Scaling(s, s), 0, 0, func() {
				p.deco(cp, ui.Rect{W: r.W, H: r.H}, p)
			})
		})
		b.key, b.cv = key, cv
	}
	pt.Image(b.cv.Bitmap(), ui.Rect{X: r.X, Y: r.Y, W: float32(key.w) / s, H: float32(key.h) / s}, ui.FillBox)
}

// look is a print of the colors a texture is painted in.
func (p *pal) look() uint64 {
	h := uint64(14695981039346656037)
	mix := func(c ui.Color) {
		for _, v := range [4]uint8{c.R, c.G, c.B, c.A} {
			h = (h ^ uint64(v)) * 1099511628211
		}
	}
	for _, c := range []ui.Color{p.paper, p.ink, p.accent, p.signal, p.good, p.warn} {
		mix(c)
	}
	for _, id := range []string{"default", "ai", "media", "dev", "direct"} {
		mix(p.route[id])
	}
	if p.dark {
		h ^= 1
	}
	return h
}

// fill is pt.Fill as a texture paints it. Baking, the canvas's painter
// rounds rectangles to its own pixels, one a DIP, before the scale it is
// drawn at, which would set a speck of a pixel on a grid of two and turn a
// dot into a dash; so a rectangle is filled in pixels, as it is in a
// window.
func fill(pt *ui.Painter, r ui.Rect, c ui.Color, radius float32) {
	if bakeScale <= 0 {
		pt.Fill(r, c, radius)
		return
	}
	s := bakeScale
	pt.Transform(ui.Scaling(1/s, 1/s), 0, 0, func() { pt.Fill(scaleRect(r, s), c, radius*s) })
}

// fillGradient is pt.FillGradient as fill is pt.Fill.
func fillGradient(pt *ui.Painter, r ui.Rect, g ui.LinearGradient, radius float32) {
	if bakeScale <= 0 {
		pt.FillGradient(r, g, radius)
		return
	}
	s := bakeScale
	pt.Transform(ui.Scaling(1/s, 1/s), 0, 0, func() { pt.FillGradient(scaleRect(r, s), g, radius*s) })
}

// line is pt.Line as fill is pt.Fill.
func line(pt *ui.Painter, x0, y0, x1, y1, w float32, c ui.Color) {
	if bakeScale <= 0 {
		pt.Line(x0, y0, x1, y1, w, c)
		return
	}
	s := bakeScale
	pt.Transform(ui.Scaling(1/s, 1/s), 0, 0, func() { pt.Line(x0*s, y0*s, x1*s, y1*s, w*s, c) })
}

func scaleRect(r ui.Rect, s float32) ui.Rect {
	return ui.Rect{X: r.X * s, Y: r.Y * s, W: r.W * s, H: r.H * s}
}
