package main

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// lum returns the mean darkness of each 16×16 tile.
func zzTiles(img image.Image) [][]float64 {
	b := img.Bounds()
	tw, th := b.Dx()/16, b.Dy()/16
	out := make([][]float64, th)
	for ty := 0; ty < th; ty++ {
		out[ty] = make([]float64, tw)
		for tx := 0; tx < tw; tx++ {
			var s float64
			for y := 0; y < 16; y++ {
				for x := 0; x < 16; x++ {
					r, g, bb, _ := img.At(b.Min.X+tx*16+x, b.Min.Y+ty*16+y).RGBA()
					s += float64(r+g+bb) / 3 / 65535
				}
			}
			out[ty][tx] = 1 - s/256
		}
	}
	return out
}

func TestZZFlicker(t *testing.T) {
	type plan struct {
		name  string
		steps map[int]string
	}
	plans := []plan{}
	for _, c := range []string{"hero", "routes", "map", "apps", "events"} {
		plans = append(plans, plan{"slow-" + c, map[int]string{0: c, 900: ""}})
		plans = append(plans, plan{"fast-" + c, map[int]string{0: c, 128: "", 256: c, 400: "", 528: c, 1300: ""}})
	}
	dir := os.Getenv("MOHO_SHOTS")
	for _, pl := range plans {
		u := fixtureUI()
		tt := ui.NewTester(u.view, 1060, 760)
		tt.Frame()
		tt.Advance(2 * time.Second)
		var imgs []image.Image
		var tiles [][][]float64
		for ms := 0; ms < 2200; ms += 16 {
			if x, ok := pl.steps[ms]; ok {
				u.home.x = x
				tt.Frame()
			}
			tt.Advance(16 * time.Millisecond)
			img := tt.Image()
			imgs = append(imgs, img)
			tiles = append(tiles, zzTiles(img))
		}
		saved := map[int]bool{}
		for i := 1; i+1 < len(tiles); i++ {
			for ty := range tiles[i] {
				for tx := range tiles[i][ty] {
					a, b, c := tiles[i-1][ty][tx], tiles[i][ty][tx], tiles[i+1][ty][tx]
					d1, d2, back := b-a, c-b, c-a
					if (d1 > .04 && d2 < -.04 || d1 < -.04 && d2 > .04) && abs64(back) < .3*min(abs64(d1), abs64(d2)) {
						fmt.Printf("%s: blink at %dms tile (%d,%d) %.3f %.3f %.3f\n", pl.name, i*16, tx*16, ty*16, a, b, c)
						if dir != "" && !saved[i] {
							saved[i] = true
							for j := i - 1; j <= i+1; j++ {
								f, _ := os.Create(fmt.Sprintf("%s/fl-%s-%04d.png", dir, pl.name, j*16))
								png.Encode(f, imgs[j])
								f.Close()
							}
						}
					}
				}
			}
		}
	}
}

func abs64(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}
