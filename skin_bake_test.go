package main

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// bakedSkins are the palettes whose textures are baked.
func bakedSkins() map[string]*pal {
	out := map[string]*pal{}
	for i := range skins {
		k := &skins[i]
		for _, p := range []*pal{k.light, k.dark} {
			if p != nil && p.bake {
				name := k.id
				if p.dark {
					name += "-dark"
				}
				out[name] = p
			}
		}
	}
	return out
}

// textureImage is p's texture on its paper, w×h DIPs at scale, painted from
// place once its size has stood still.
func textureImage(p *pal, place string, w, h int, scale float32) *image.RGBA {
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Background(p.paper).Draw(func(pt *ui.Painter, r ui.Rect) { paintTexture(pt, r, p, place) })
	}, w, h)
	tt.SetScale(scale)
	tt.Advance(time.Second)
	tt.Frame()
	return tt.Image()
}

// TestBakedTextureLooksLive: a baked texture shows as the texture painted
// live does: its specks, dots and hairlines on the same pixels, at the
// same size, and its gradients within a step of each channel.
func TestBakedTextureLooksLive(t *testing.T) {
	for name, p := range bakedSkins() {
		for _, sz := range [][3]float32{{1180, 760, 2}, {220, 92, 2}, {1180, 760, 1.25}, {1180, 760, 1}} {
			w, h, scale := int(sz[0]), int(sz[1]), sz[2]
			live := *p
			live.bake = false
			want := textureImage(&live, "test-live", w, h, scale)
			got := textureImage(p, "test-baked-"+name, w, h, scale)
			// At scale 1 the texture is painted live (paintTexture).
			if b := bakes["test-baked-"+name]; scale != 1 && (b == nil || b.key.scale != scale) {
				t.Fatalf("%s: not baked at scale %v: %+v", name, scale, b)
			}
			if want.Bounds() != got.Bounds() {
				t.Fatalf("%s: bounds %v, want %v", name, got.Bounds(), want.Bounds())
			}
			var far, total int
			for i := 0; i < len(want.Pix); i++ {
				d := int(want.Pix[i]) - int(got.Pix[i])
				if d < 0 {
					d = -d
				}
				total += d
				if d > 24 {
					far++
				}
			}
			mean := float64(total) / float64(len(want.Pix))
			if mean > .35 || far > 20 {
				t.Errorf("%s %dx%d at %v: baked differs from live: mean %.3f per channel, %d channels off by more than 24", name, w, h, scale, mean, far)
			}
			delete(bakes, "test-baked-"+name)
		}
	}
}

// TestTextureBakedOnce: a baked texture is painted once, not in each frame
// that paints the window whole; resized, it is painted live while the size
// keeps changing, and baked again once it stands still.
func TestTextureBakedOnce(t *testing.T) {
	base := *skinByID("aurora").pal(true)
	var calls int
	p := base
	p.deco = func(pt *ui.Painter, r ui.Rect, q *pal) { calls++; base.deco(pt, r, q) }
	var n int
	tt := ui.NewTester(func(c *ui.Context) {
		n++
		ui.Box(c.Key(itoa(n))).Fill().Draw(func(pt *ui.Painter, r ui.Rect) { paintTexture(pt, r, &p, "test-once") })
	}, 800, 500)
	// The tester paints its first frame at scale 1, live (paintTexture),
	// and paints again as its scale changes: that frame bakes.
	calls = 0
	tt.SetScale(2)
	defer delete(bakes, "test-once")
	tt.Frame()
	if calls != 1 {
		t.Fatalf("first frame: %d paintings, want 1 (the bake)", calls)
	}
	for i := 0; i < 5; i++ {
		tt.Frame()
	}
	if calls != 1 {
		t.Fatalf("after 5 more frames: %d paintings, want 1", calls)
	}
	// Resized: live while the size changes.
	for i := 1; i <= 3; i++ {
		tt.SetSize(800+10*i, 500)
		tt.Advance(16 * time.Millisecond)
	}
	live := calls - 1
	if live == 0 {
		t.Fatalf("resizing: no live paintings")
	}
	if k := bakes["test-once"].key; k.w != 1600 {
		t.Fatalf("resizing: baked again at %d px, want the old bake kept (1600)", k.w)
	}
	tt.Advance(time.Second)
	if k := bakes["test-once"].key; k.w != 1660 {
		t.Fatalf("still: baked at %d px, want 1660", k.w)
	}
	before := calls
	for i := 0; i < 5; i++ {
		tt.Frame()
	}
	if calls != before {
		t.Fatalf("still: %d paintings in 5 frames, want 0", calls-before)
	}
}

// BenchmarkTexturePaint is what painting each baked skin's texture over a
// 1180×760 window at scale 2 costs in a frame that paints the window
// whole, baked and as it was painted before: the time spent in its Draw
// callback, as µs/paint.
//
//	CGO_ENABLED=0 go test -run xxx -bench TexturePaint .
func BenchmarkTexturePaint(b *testing.B) {
	for name, p := range bakedSkins() {
		for _, bake := range []bool{true, false} {
			q := *p
			q.bake = bake
			label := name + "/live"
			if bake {
				label = name + "/baked"
			}
			b.Run(label, func(b *testing.B) {
				place := "bench-" + label
				defer delete(bakes, place)
				var spent time.Duration
				var n int
				tt := ui.NewTester(func(c *ui.Context) {
					ui.Box(c).Fill().Draw(func(pt *ui.Painter, r ui.Rect) {
						t0 := time.Now()
						paintTexture(pt, r, &q, place)
						spent += time.Since(t0)
						n++
					})
				}, 1180, 760)
				tt.SetScale(2)
				tt.Advance(time.Second)
				spent, n = 0, 0
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					tt.Frame()
				}
				b.ReportMetric(float64(spent.Nanoseconds())/1e3/float64(max(n, 1)), "µs/paint")
			})
		}
	}
}

// TestBakeDroppedForPlainSkin: a place that turns to a skin baking nothing
// lets go of the bitmap it held.
func TestBakeDroppedForPlainSkin(t *testing.T) {
	p := skinByID("aurora").pal(true)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Draw(func(pt *ui.Painter, r ui.Rect) { paintTexture(pt, r, p, "test-drop") })
	}, 400, 300)
	tt.SetScale(2)
	defer delete(bakes, "test-drop")
	tt.Frame()
	if bakes["test-drop"] == nil {
		t.Fatal("aurora: nothing baked")
	}
	p = skinByID("neon").pal(true)
	tt.Frame()
	if bakes["test-drop"] != nil {
		t.Fatal("neon: aurora's bitmap still held")
	}
}
