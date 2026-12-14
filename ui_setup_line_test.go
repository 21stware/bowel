package main

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestSetupLineGrows: the welcome's line drawn in pieces as it grows looks
// as drawn whole, but for a few pixels of its edges where the pieces meet.
func TestSetupLineGrows(t *testing.T) {
	for _, k := range []float32{.02, .1, .125, .33, .5, .77, .97, .9999} {
		draw := func(alpha uint8) []byte {
			tt := ui.NewTester(func() {
				ui.Box().Style(style.Width(600), style.Height(600), style.Background(style.Hex("#DDFB4C"))).Draw(func(pt *ui.Painter, r ui.Rect) {
					setupDraw(pt, r, style.Color{R: 23, G: 22, B: 21, A: alpha}, k, -1, 0, nil)
				})
			}, 600, 600)
			tt.Frame()
			return tt.Image().Pix
		}
		pieces, whole := draw(255), draw(254) // of a color not opaque it is drawn whole
		off, most := 0, 0
		for i := range pieces {
			d := max(int(pieces[i])-int(whole[i]), int(whole[i])-int(pieces[i]))
			if d > 8 {
				off++
			}
			most = max(most, d)
		}
		t.Logf("%v of it: %d bytes off, by %d at most", k, off, most)
		if off > 400 || most > 70 {
			t.Errorf("%v of the line: %d bytes differ from it whole, by %d at most", k, off, most)
		}
	}
}
