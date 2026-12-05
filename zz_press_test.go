package main

import (
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// zzStrip stacks a region of consecutive frames, 2× zoomed, top to bottom.
func TestZZPress(t *testing.T) {
	u := fixtureUI()
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Frame()
	tt.Advance(2 * time.Second)
	clicks := map[int]bool{0: true, 128: true, 256: true, 400: true, 528: true}
	r := image.Rect(0, 50, 300, 230)
	var frames []image.Image
	for ms := 0; ms < 700; ms += 16 {
		if clicks[ms] {
			tt.ClickAt(560, 420)
		}
		tt.Advance(16 * time.Millisecond)
		frames = append(frames, tt.Image())
	}
	for _, span := range [][2]int{{100, 200}, {230, 330}} {
		var sel []image.Image
		for i, f := range frames {
			if ms := i * 16; ms >= span[0] && ms <= span[1] {
				sel = append(sel, f)
			}
		}
		out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()*len(sel)))
		for i, f := range sel {
			draw.Draw(out, image.Rect(0, i*r.Dy(), r.Dx(), (i+1)*r.Dy()), f, r.Min, draw.Src)
		}
		fo, _ := os.Create(fmt.Sprintf("%s/strip-%d.png", os.Getenv("MOHO_SHOTS"), span[0]))
		png.Encode(fo, out)
		fo.Close()
	}
}
