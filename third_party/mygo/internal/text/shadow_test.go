package text

import (
	"math"
	"testing"
)

// TestBlurBitmap blurs a square of coverage: it keeps its sum, spreads
// three standard deviations past it, symmetric, and shades a sharp
// shadow of a color glyph by its alpha.
func TestBlurBitmap(t *testing.T) {
	b := bitmap{left: 2, top: -8, w: 4, h: 4, pix: make([]byte, 16)}
	for i := range b.pix {
		b.pix[i] = 255
	}
	sharp := blurBitmap(b, 0)
	if sharp.w != 4 || sharp.h != 4 || sharp.left != 2 || sharp.top != -8 || sharp.pix[5] != 255 {
		t.Fatalf("unblurred: %dx%d at (%d, %d)", sharp.w, sharp.h, sharp.left, sharp.top)
	}
	soft := blurBitmap(b, 2)
	pad := (soft.w - 4) / 2
	if pad != 7 || soft.h != soft.w || soft.left != 2-pad || soft.top != -8-pad {
		t.Fatalf("blurred: %dx%d at (%d, %d)", soft.w, soft.h, soft.left, soft.top)
	}
	sum := 0
	for _, v := range soft.pix {
		sum += int(v)
	}
	if want := 16 * 255; sum < want*98/100 || sum > want*102/100 {
		t.Errorf("the blur sums %d, the square %d", sum, want)
	}
	center := soft.pix[(soft.h/2)*soft.w+soft.w/2]
	edge := soft.pix[(soft.h/2)*soft.w]
	if center <= edge || center == 255 || soft.pix[(soft.h/2)*soft.w+1] != soft.pix[(soft.h/2)*soft.w+soft.w-2] {
		t.Errorf("the blur shades the center %d, the edge %d, unevenly", center, edge)
	}
	emoji := bitmap{w: 1, h: 1, color: true, pix: []byte{200, 10, 10, 128}}
	if s := blurBitmap(emoji, 0); s.color || s.pix[0] != 128 {
		t.Errorf("a color glyph's shadow is %v", s.pix)
	}
}

// TestBoxBlurNearGaussian: a large sigma, blurred by boxes, keeps the
// square's sum and stays within a few levels of the Gaussian kernel's.
func TestBoxBlurNearGaussian(t *testing.T) {
	b := bitmap{w: 24, h: 30, pix: make([]byte, 24*30)}
	for i := range b.pix {
		if (i/24)%7 != 0 {
			b.pix[i] = 255
		}
	}
	for _, sigma := range []float32{3, 7.5, 21} {
		box := blurBitmap(b, sigma)
		pad := box.left * -1
		w, h := box.w, box.h
		cov := make([]float32, w*h)
		for y := range b.h {
			for x := range b.w {
				cov[(y+pad)*w+x+pad] = float32(b.pix[y*b.w+x]) / 255
			}
		}
		kernel := make([]float64, 2*pad+1)
		var sum float64
		for i := range kernel {
			d := float64(i - pad)
			kernel[i] = math.Exp(-d * d / (2 * float64(sigma) * float64(sigma)))
			sum += kernel[i]
		}
		ref := func(src []float32, n, step, lines, across int) []float32 {
			out := make([]float32, len(src))
			for l := range lines {
				for i := range n {
					var v float64
					for k, kv := range kernel {
						if j := i + k - pad; j >= 0 && j < n {
							v += float64(src[l*across+j*step]) * kv / sum
						}
					}
					out[l*across+i*step] = float32(v)
				}
			}
			return out
		}
		g := ref(ref(cov, w, 1, h, w), h, w, w, 1)
		var worst float64
		var total, want int
		for i, v := range box.pix {
			total += int(v)
			worst = math.Max(worst, math.Abs(float64(v)-float64(g[i])*255))
		}
		for _, v := range b.pix {
			want += int(v)
		}
		if total < want*98/100 || total > want*102/100 {
			t.Errorf("sigma %v: the boxes sum %d, the bitmap %d", sigma, total, want)
		}
		if worst > 6 {
			t.Errorf("sigma %v: the boxes are %v levels off the Gaussian", sigma, worst)
		}
	}
}
