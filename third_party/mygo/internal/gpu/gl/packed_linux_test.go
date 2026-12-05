//go:build linux && !android && (amd64 || arm64)

package gl

import (
	"testing"

	"github.com/egoist/mygo/internal/gpu/gputest"
)

// TestPackedDrawsAsTheCPURenderer draws with the shader packed into 14
// varyings, as GPUs with fewer than 16 (Mali's 60 components) link it, and
// the batches of classes with their own programs (CLASSES), as those GPUs do.
func TestPackedDrawsAsTheCPURenderer(t *testing.T) {
	testPacked = true
	t.Cleanup(func() { testPacked = false })
	for _, api := range apis {
		t.Run(api.name, func(t *testing.T) {
			s := gputest.Scene()
			read := offscreen(t, api.es, s.Width, s.Height)
			r, err := New()
			if err != nil {
				t.Fatal(err)
			}
			defer r.Release()
			for range 2 {
				if err := r.Render(s); err != nil {
					t.Fatal(err)
				}
				gputest.Compare(t, "gl-packed", read(), s.Width*4, s)
			}
			// Those GPUs draw the batches of classes with their programs.
			n := 0
			for _, p := range r.classes {
				if p != nil && p.program != 0 {
					n++
				}
			}
			if !r.b.Classes || n == 0 {
				t.Errorf("drew with %d programs of classes (Classes %v), want some", n, r.b.Classes)
			}
		})
	}
}
