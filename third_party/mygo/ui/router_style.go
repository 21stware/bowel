package ui

import (
	"math"
	"runtime"
	"time"
)

// How a Router's pages slide on phones, as each system's own do (Bowel's
// patch; see PATCHES.md). Elsewhere pages slide as they always did.
//
// Android (pageMaterial), from AOSP android14-release:
//
//   - core/res/res/anim/activity_open_enter.xml: translate fromXDelta 10%
//     to 0, 450 ms, @interpolator/fast_out_extra_slow_in; alpha 0 to 1,
//     startOffset 50, 83 ms, linear.
//   - activity_open_exit.xml: translate 0 to -10%, 450 ms,
//     fast_out_extra_slow_in; alpha stays 1.
//   - activity_close_enter.xml: translate -10% to 0, 450 ms,
//     fast_out_extra_slow_in.
//   - activity_close_exit.xml: translate 0 to 10%, 450 ms,
//     fast_out_extra_slow_in; alpha 1 to 0, startOffset 35, 83 ms, linear.
//   - core/res/res/interpolator/fast_out_extra_slow_in.xml: pathData
//     "M 0,0 C 0.05, 0, 0.133333, 0.06, 0.166666, 0.4 C 0.208333, 0.82,
//     0.25, 1, 1, 1" (Material's emphasized easing).
//
// Bowel slides the page in front across the whole width instead of
// AOSP's 10% with a fade, keeping its 450 ms and easing: the fade read as a
// sheet rising over the page (the phone's own system, ColorOS, slides whole
// pages too), and the page under goes 25%, dimmed a little.
//
// Android's predictive back between activities, from AOSP android15-release
// libs/WindowManager/Shell (CrossActivityBackAnimation.kt,
// DefaultCrossActivityBackAnimation.kt, res/values/dimen.xml): the closing
// page scales toward MAX_SCALE 0.9 with rounded corners; the entering
// one, scaled as well, starts cross_activity_back_entering_start_offset
// (96dp) to the left and comes toward its place, under a scrim of
// MAX_SCRIM_ALPHA_DARK 0.8 or MAX_SCRIM_ALPHA_LIGHT 0.2; once committed,
// POST_COMMIT_DURATION 450 ms with the emphasized easing, the closing page's
// alpha max(1 - 5·t, 0), the scrim's 0.8 or 0.2 · (1 - t), t the linear
// progress.
//
// iOS (pageCupertino): the page slides over the one before, which goes 30%
// as far dimmed, the page's leading edge shadowed, as mygo always slid
// them; the time is a spring without bounce, SwiftUI's Spring.smooth
// (duration 0.5 s, bounce 0), as UIKit's navigation transition settles
// without overshooting.
type pageStyle uint8

const (
	pageSlide pageStyle = iota
	pageMaterial
	pageCupertino
)

// routerStyle is the style of the system the app runs on; tests set it.
var routerStyle = func() pageStyle {
	switch runtime.GOOS {
	case "android":
		return pageMaterial
	case "ios":
		return pageCupertino
	}
	return pageSlide
}()

const (
	materialTime        = 450 * time.Millisecond
	materialBackScale   = 0.9
	materialBackOffset  = 96 // DIPs
	materialBackCorner  = 28 // DIPs, about a phone's screen corner
	materialScrimDark   = 0.8
	materialScrimLight  = 0.2
	materialPeekPortion = 0.35 // touch_back.go's swipe for a whole gesture
	materialUnder       = 25   // percent of the width the page under goes
)

// Emphasized is Material's emphasized easing, Android's
// fast_out_extra_slow_in path: two cubic Béziers joined at (0.166666, 0.4).
func Emphasized(t float32) float32 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	type pt struct{ x, y float64 }
	seg := func(p0, p1, p2, p3 pt, x float64) float64 {
		at := func(a, b, c, d, s float64) float64 {
			u := 1 - s
			return u*u*u*a + 3*u*u*s*b + 3*u*s*s*c + s*s*s*d
		}
		lo, hi := 0.0, 1.0
		for range 40 {
			mid := (lo + hi) / 2
			if at(p0.x, p1.x, p2.x, p3.x, mid) < x {
				lo = mid
			} else {
				hi = mid
			}
		}
		return at(p0.y, p1.y, p2.y, p3.y, (lo+hi)/2)
	}
	x := float64(t)
	if x <= 0.166666 {
		return float32(seg(pt{0, 0}, pt{0.05, 0}, pt{0.133333, 0.06}, pt{0.166666, 0.4}, x))
	}
	return float32(seg(pt{0.166666, 0.4}, pt{0.208333, 0.82}, pt{0.25, 1}, pt{1, 1}, x))
}

// styleAnimation returns how pages slide in style s, and whether s has its
// own.
func styleAnimation(s pageStyle) (Animation, bool) {
	switch s {
	case pageMaterial:
		return Animation{Duration: materialTime, Ease: Emphasized}, true
	case pageCupertino:
		return Animation{Spring: SpringOptions{Duration: 500 * time.Millisecond}}, true
	}
	return Animation{}, false
}

// ramp returns how far, from 0 to 1, a fade of length d starting at from
// went at elapsed.
func ramp(elapsed, from, d time.Duration) float32 {
	return float32(max(0, min(1, float64(elapsed-from)/float64(d))))
}

// materialSlide places the pages of a Material transition at e, its eased
// progress: upper over lower. The page in front of
// the history slides across the whole width, its leading edge shadowed,
// over the other, which goes materialUnder as far, dimmed: a push reads
// as going sideways, never as something rising or fading in over the page
// as a sheet does.
func materialSlide(upper, lower *node, push bool, e float32) {
	shown := e // how far the upper page is in
	if !push {
		shown = 1 - e
	}
	upper.TranslatePercent(100*(1-shown), 0).Shadow(0, 0, 16, 0, RGBA(0, 0, 0, 0.15))
	lower.TranslatePercent(-materialUnder*shown, 0).DrawOver(func(p *Painter, rc Rect) {
		p.Fill(rc, RGBA(0, 0, 0, 0.08*shown), 0)
	})
}

// materialScrim is the scrim's alpha over the entering page of a back
// gesture.
func materialScrim(dark bool) float32 {
	if dark {
		return materialScrimDark
	}
	return materialScrimLight
}

// materialPeek places the pages as the back gesture shows them at g, from 0
// to 1: closing over entering.
func materialPeek(closing, entering *node, g float32, dark bool) {
	g = max(0, min(g, 1))
	s := 1 - (1-materialBackScale)*g
	closing.TransformOrigin(0.5, 0.5).Scale(s, s).Radius(materialBackCorner * min(1, g*8)).Clip()
	entering.TransformOrigin(0.5, 0.5).Scale(materialBackScale, materialBackScale).
		Translate(-materialBackOffset*(1-g), 0).Radius(materialBackCorner).Clip()
	scrim := materialScrim(dark)
	entering.DrawOver(func(p *Painter, rc Rect) { p.Fill(rc, RGBA(0, 0, 0, scrim), 0) })
}

// materialCommit places the pages as a committed back gesture, let go at
// g0, finishes: lin the linear progress of its 450 ms, e eased.
func materialCommit(closing, entering *node, g0, lin, e float32, dark bool) {
	g0 = max(0, min(g0, 1))
	s0 := 1 - (1-materialBackScale)*g0
	closing.TransformOrigin(0.5, 0.5).Scale(s0, s0).Radius(materialBackCorner).Clip().
		Opacity(float32(math.Max(float64(1-lin*5), 0)))
	s := materialBackScale + (1-materialBackScale)*e
	x := -materialBackOffset * (1 - g0) * (1 - e)
	entering.TransformOrigin(0.5, 0.5).Scale(s, s).Translate(x, 0).Radius(materialBackCorner * (1 - e)).Clip()
	scrim := materialScrim(dark) * (1 - lin)
	entering.DrawOver(func(p *Painter, rc Rect) { p.Fill(rc, RGBA(0, 0, 0, scrim), 0) })
}

// darkColor reports whether c is dark, for the scrim of a back gesture.
func darkColor(c Color) bool {
	return 0.2126*float64(c.R)+0.7152*float64(c.G)+0.0722*float64(c.B) < 128
}
