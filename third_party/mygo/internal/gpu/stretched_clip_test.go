package gpu

import (
	"testing"

	"github.com/egoist/mygo/internal/scene"
)

// stretchedList is a rounded card, holding a row's clip, text's and turned
// drawing, in a list that Android's stretch past its end scales down by sy.
func stretchedList(sx, sy float32) *scene.Scene {
	m := scene.Translation(0, 700).Mul(scene.Scaling(sx, sy)).Mul(scene.Translation(0, -700))
	r4 := func(v float32) [4]float32 { return [4]float32{v, v, v, v} }
	red := scene.Color{R: 220, G: 40, B: 40, A: 255}
	pop := scene.Op{Kind: scene.OpPopClip, Transform: m}
	return &scene.Scene{Width: 320, Height: 740, Clear: scene.Color{R: 246, G: 247, B: 249, A: 255}, Ops: []scene.Op{
		{Kind: scene.OpPushClip, Rect: scene.Rect{X: 0, Y: 40, W: 320, H: 660}},
		{Kind: scene.OpPushClip, Rect: scene.Rect{X: 20, Y: 100, W: 280, H: 200}, Radii: r4(24), Transform: m},
		{Kind: scene.OpFill, Rect: scene.Rect{X: 20, Y: 100, W: 280, H: 200}, Color: red, Transform: m},
		{Kind: scene.OpFill, Rect: scene.Rect{X: 10, Y: 90, W: 60, H: 60}, Color: red,
			Transform: m.Mul(scene.Translation(40, 120)).Mul(scene.Rotation(30)).Mul(scene.Translation(-40, -120))},
		{Kind: scene.OpPushClip, Rect: scene.Rect{X: 60, Y: 160, W: 90, H: 20}, Transform: m},
		{Kind: scene.OpFill, Rect: scene.Rect{X: 50, Y: 150, W: 200, H: 50}, Color: red, Transform: m},
		pop, pop, {Kind: scene.OpPopClip},
	}}
}

// TestStretchedClipNeedsNoMask: a rounded clip that is scaled by different
// amounts across and down, as every card of a list is on each frame of
// Android's stretch past its end, is left to the shader where it cuts such
// clips (bowel #779), for drawing that is turned within it too, and gets a
// mask still where the shader does not.
func TestStretchedClipNeedsNoMask(t *testing.T) {
	for _, sc := range [][2]float32{{1, 1.03}, {1.05, 1}, {0.9, 1.1}} {
		for _, cuts := range []bool{true, false} {
			b := Builder{NoCull: true, StretchClips: cuts}
			masks := 0
			b.Build(stretchedList(sc[0], sc[1]), func(img *scene.Image) uintptr { masks++; return uintptr(img.ID()) })
			if !cuts {
				if masks == 0 {
					t.Errorf("scaled by %v: no mask for a renderer that does not cut stretched clips", sc)
				}
				for i, in := range b.Instances {
					if in.Transform2[3] != 0 {
						t.Errorf("scaled by %v: instance %d has a stretch the renderer does not know", sc, i)
					}
				}
				continue
			}
			if masks != 0 || len(b.maskSlots) != 0 {
				t.Errorf("scaled by %v: %d masks made", sc, masks)
			}
			if len(b.Instances) != 3 {
				t.Fatalf("scaled by %v: %d instances", sc, len(b.Instances))
			}
			m := scene.Translation(0, 700).Mul(scene.Scaling(sc[0], sc[1])).Mul(scene.Translation(0, -700))
			card := rect(m.Bounds(scene.Rect{X: 20, Y: 100, W: 280, H: 200}))
			for i, in := range b.Instances[:2] {
				if in.Clip != card || in.ClipRadii[0] != 24*sc[0] || in.Transform2[3] != sc[0]/sc[1] || in.Transform1[3] != 0 {
					t.Errorf("scaled by %v: instance %d is cut by %v, radii %v, stretch %v, mode %v", sc, i, in.Clip, in.ClipRadii, in.Transform2[3], in.Transform1[3])
				}
			}
			// The row's clip lies clear of the card's corners: it alone cuts.
			if in := b.Instances[2]; in.Clip != rect(m.Bounds(scene.Rect{X: 60, Y: 160, W: 90, H: 20})) || in.Transform2[3] != 0 {
				t.Errorf("scaled by %v: the row is cut by %v, stretch %v", sc, in.Clip, in.Transform2[3])
			}
		}
	}
}

// TestStretchedClipAroundAField: a field's square clip near its card's
// round corners, as the names of DNS servers are, needs no mask unless the
// curve reaches into it.
func TestStretchedClipAroundAField(t *testing.T) {
	const r = 45
	for _, tc := range []struct {
		x, y float32 // of the field within the card
		mask bool
	}{{12, 27, false}, {14, 14, false}, {12, 12, true}, {2, 27, true}, {1, 45, false}} {
		for _, sy := range []float32{1.013, 1.07} {
			for corner := range 4 {
				s := stretchedList(1, sy)
				card := scene.Rect{X: 20, Y: 100, W: 280, H: 200}
				field := scene.Rect{X: card.X + tc.x, Y: card.Y + tc.y, W: 60, H: 40}
				if corner == 1 || corner == 2 {
					field.X = card.X + card.W - tc.x - field.W
				}
				if corner == 2 || corner == 3 {
					field.Y = card.Y + card.H - tc.y - field.H
				}
				s.Ops[1].Radii = [4]float32{r, r, r, r}
				s.Ops[4].Rect, s.Ops[5].Rect = field, field
				b := Builder{NoCull: true, StretchClips: true}
				masks := 0
				b.Build(s, func(img *scene.Image) uintptr { masks++; return uintptr(img.ID()) })
				if (masks > 0) != tc.mask {
					t.Errorf("%v in corner %d, stretched by %v: %d masks", tc, corner, sy, masks)
				}
			}
		}
	}
}

// TestStretchedClipIsJudgedByWhatItCuts: a field whose square clip reaches
// into its card's corners needs a mask only for drawing that does too.
func TestStretchedClipIsJudgedByWhatItCuts(t *testing.T) {
	for _, tc := range []struct {
		name string
		draw scene.Op
		mask bool
	}{
		{"text", scene.Op{Kind: scene.OpFill, Rect: scene.Rect{X: 60, Y: 120, W: 90, H: 20}}, false},
		{"the whole field", scene.Op{Kind: scene.OpFill, Rect: scene.Rect{X: 32, Y: 109, W: 200, H: 70}}, true},
		{"a shadow reaching out", scene.Op{Kind: scene.OpShadow, Rect: scene.Rect{X: 60, Y: 125, W: 90, H: 20}, Blur: 24}, true},
		{"a tight shadow", scene.Op{Kind: scene.OpShadow, Rect: scene.Rect{X: 70, Y: 130, W: 90, H: 20}, Blur: 2}, false},
	} {
		s := stretchedList(1, 1.03)
		m := s.Ops[1].Transform
		s.Ops[1].Radii = [4]float32{45, 45, 45, 45}
		s.Ops[4].Rect = scene.Rect{X: 32, Y: 109, W: 200, H: 70}
		tc.draw.Transform, tc.draw.Color = m, scene.Color{A: 255}
		s.Ops[5] = tc.draw
		b := Builder{NoCull: true, StretchClips: true}
		masks := 0
		b.Build(s, func(img *scene.Image) uintptr { masks++; return uintptr(img.ID()) })
		if (masks > 0) != tc.mask {
			t.Errorf("%s: %d masks", tc.name, masks)
		}
	}
}

// TestStretchedClipIsJudgedByAllGlyphs: a run of glyphs finds its clip once,
// for all of them, which is a mask where any of them is cut by the curve.
func TestStretchedClipIsJudgedByAllGlyphs(t *testing.T) {
	for _, tc := range []struct {
		first, last float32 // where the first glyph and the last start
		mask        bool
	}{{60, 200, false}, {32, 200, true}, {200, 32, true}} {
		s := stretchedList(1, 1.03)
		m := s.Ops[1].Transform
		s.Ops[1].Radii = [4]float32{45, 45, 45, 45}
		s.Ops[4].Rect = scene.Rect{X: 32, Y: 109, W: 200, H: 70}
		s.MaskAtlas = scene.NewAtlas(1, 64, 64)
		s.Glyphs = []scene.Glyph{{X: tc.first, Y: 109, UW: 12, VH: 16, Color: scene.Color{A: 255}}, {X: tc.last, Y: 109, UW: 12, VH: 16, Color: scene.Color{A: 255}}}
		s.Ops[5] = scene.Op{Kind: scene.OpGlyphs, Start: 0, End: 2, Transform: m}
		b := Builder{NoCull: true, StretchClips: true}
		masks := 0
		b.Build(s, func(img *scene.Image) uintptr { masks++; return uintptr(img.ID()) })
		if (masks > 0) != tc.mask {
			t.Errorf("glyphs at %v and %v: %d masks", tc.first, tc.last, masks)
		}
	}
}

// TestStretchedClipKeepsMaskWhereItMust: what one rounded rectangle does
// not cut keeps its mask.
func TestStretchedClipKeepsMaskWhereItMust(t *testing.T) {
	for name, change := range map[string]func(s *scene.Scene){
		"turned":     func(s *scene.Scene) { s.Ops[1].Transform = scene.Rotation(3) },
		"continuous": func(s *scene.Scene) { s.Ops[1].Continuous = true },
		"gradient":   func(s *scene.Scene) { s.Ops[1].Paint, s.Ops[1].Color = scene.PaintLinear, scene.Color{A: 255} },
		"rounded in a corner": func(s *scene.Scene) {
			s.Ops[4].Rect, s.Ops[4].Radii = scene.Rect{X: 20, Y: 100, W: 90, H: 40}, [4]float32{12, 12, 12, 12}
		},
	} {
		s := stretchedList(1, 1.03)
		change(s)
		b := Builder{NoCull: true, StretchClips: true}
		masks := 0
		b.Build(s, func(img *scene.Image) uintptr { masks++; return uintptr(img.ID()) })
		if masks == 0 {
			t.Errorf("%s: no mask", name)
		}
	}
}
