package ui

import (
	"bytes"
	"os"
	"os/exec"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/gpu"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// transformedArea returns how much the GPU's renderers draw of s through a
// transform, in windows: the area, within the window, of the instances
// that only the general shader draws (gpu.ClassGeneral). noFold builds s
// as renderers did before they folded translations.
func transformedArea(s *scene.Scene, noFold bool) float32 {
	b := gpu.Builder{Classes: true, ClipSkip: true, NoFold: noFold}
	b.Build(s, func(*scene.Image) uintptr { return 1 })
	w, h := float32(s.Width), float32(s.Height)
	var area float32
	for i := range b.Instances {
		in := &b.Instances[i]
		if in.Transform0[3] <= 0.5 {
			continue
		}
		// Where a translation puts it; anything else counts whole.
		x0, y0 := in.Rect[0]+in.Transform0[2], in.Rect[1]+in.Transform1[2]
		x1, y1 := min(x0+in.Rect[2], w), min(y0+in.Rect[3], h)
		x0, y0 = max(x0, 0), max(y0, 0)
		if x1 > x0 && y1 > y0 {
			area += (x1 - x0) * (y1 - y0)
		}
	}
	return area / (w * h)
}

// slidingPage is a page as an app's: a background over the window, a title
// and rows with rounded backgrounds and text.
func slidingPage(title string) {
	Column().Style(style.Grow(1), style.Background(style.RGB(250, 250, 250))).Children(func() {
		Text(title)
		for range 6 {
			Row().Style(style.Height(48), style.Margin(8), style.Radius(8), style.Background(style.RGB(230, 232, 236))).Children(func() {
				Text("A row of the page")
			})
		}
	})
}

// ownProcess reports whether the test runs in a process of its own, and
// otherwise runs it in one and fails if it failed there. Renderers fold from
// the first call of scene.FoldTranslations to the end of the process, so in
// one process a test would pass without the call it checks after any test
// that moved something. Where no process can be started it runs in this one.
func ownProcess(t *testing.T) bool {
	t.Helper()
	if os.Getenv("MYGO_TEST_OWN_PROCESS") == t.Name() || runtime.GOOS == "js" || runtime.GOOS == "wasip1" || runtime.GOOS == "ios" || runtime.GOOS == "android" {
		return true
	}
	cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$")
	cmd.Env = append(os.Environ(), "MYGO_TEST_OWN_PROCESS="+t.Name())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("%v\n%s", err, out)
	}
	return false
}

// checkMovedDrawsAtRest checks that the scene tt painted last, whose
// content a translation moves, draws as content at rest does: renderers
// fold the translation into its fills, and what is left to the general
// shader is the text between pixels, a fraction of the window, where every
// pixel of each page went through it unfolded.
func checkMovedDrawsAtRest(t *testing.T, tt *Tester) {
	t.Helper()
	s := tt.scene()
	moved := 0
	for i := range s.Ops {
		if _, _, ok := s.Ops[i].Transform.Translation(); ok {
			moved++
		}
	}
	if moved == 0 {
		t.Fatal("nothing of the scene is moved by a translation: the test moves nothing")
	}
	if un := transformedArea(s, true); un < 1 {
		t.Fatalf("unfolded, the pages draw %.2f windows through a transform, want both pages", un)
	}
	var f scene.TranslationFolder
	if f.Fold(s) == s {
		t.Error("renderers do not fold the translations of the scene: nothing called scene.FoldTranslations")
	}
	if got := transformedArea(s, false); got > 0.2 {
		t.Errorf("the pages draw %.2f windows through a transform, want under 0.2 (their text between pixels)", got)
	}
}

// TestSlidingPagesDrawAsPagesAtRest checks that the pages a Router slides,
// going deeper and going back, draw as pages at rest do, with the shaders
// of their kinds: a page that slides is moved by a translation alone, which
// renderers fold into what it paints once package ui says it makes
// translations (scene.FoldTranslations). Without that, every pixel of both
// pages takes the general shader, which no later fill culls anything under.
func TestSlidingPagesDrawAsPagesAtRest(t *testing.T) {
	if !ownProcess(t) {
		return
	}
	r := NewRouter("/notes")
	tt := NewTester(func() {
		r.View(func(rt *Route) {
			switch {
			case rt.Match("/notes"):
				slidingPage("All notes")
			case rt.Match("/notes/{id}"):
				slidingPage("Note " + rt.Param("id"))
			}
		})
	}, 360, 640)
	tt.Frame()
	r.Push("/notes/1")
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	if !tt.HasText("All notes") || !tt.HasText("Note 1") {
		t.Fatalf("as it slides, both pages show: %q", tt.Texts())
	}
	checkMovedDrawsAtRest(t, tt)
	tt.Advance(slideTime)
	tt.Frame()
	r.Back()
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	if !tt.HasText("All notes") || !tt.HasText("Note 1") {
		t.Fatalf("going back, both pages show: %q", tt.Texts())
	}
	checkMovedDrawsAtRest(t, tt)
}

// TestLivePosedPagesDrawAsPagesAtRest checks the same of pages an app
// slides itself, each with a LivePose that only moves it and the one coming
// in with a shadow and a fade, between pixels.
func TestLivePosedPagesDrawAsPagesAtRest(t *testing.T) {
	if !ownProcess(t) {
		return
	}
	const pos = 0.37
	tt := NewTester(func() {
		Box().Style(style.Grow(1)).Children(func() {
			Column().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
				LivePose(func() style.Transform { return style.Transform{X: -360 * 0.3 * pos} })).Children(func() {
				slidingPage("The list")
			})
			Column().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0), style.ZIndex(1),
				LivePose(func() style.Transform { return style.Transform{X: 360 * (1 - pos)} }),
				style.Shadow(style.BoxShadow{X: -4, Blur: 16, Color: style.RGBA(0, 0, 0, .12)})).Children(func() {
				slidingPage("A page over it")
			})
		})
	}, 360, 640)
	tt.Frame()
	checkMovedDrawsAtRest(t, tt)
}

// TestAMovedPageDrawsThePixelsOfThePageThere checks, on the CPU's
// renderer, that a page a pose moves by whole pixels draws the pixels of
// the same page laid out there, its shadow and its text with it, and so
// does a page fading as it moves: folded, what moves is drawn as what does
// not.
func TestAMovedPageDrawsThePixelsOfThePageThere(t *testing.T) {
	if !ownProcess(t) {
		return
	}
	faded := false
	view := func(moved bool) func() {
		return func() {
			Box().Style(style.Grow(1), style.Background(style.RGB(255, 255, 255))).Children(func() {
				at := []style.Attr{style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Width(360),
					style.Shadow(style.BoxShadow{X: -4, Blur: 16, Color: style.RGBA(0, 0, 0, .12)})}
				if moved {
					at = append(at, style.Left(0), style.X(40))
				} else {
					at = append(at, style.Left(40))
				}
				if faded {
					at = append(at, style.Opacity(.5))
				}
				Column().Style(at...).Children(func() { slidingPage("A page") })
			})
		}
	}
	for _, faded = range []bool{false, true} {
		for _, scale := range []float32{1, 2, 2.75} {
			want, got := Render(view(false), 360, 640, scale), Render(view(true), 360, 640, scale)
			if !bytes.Equal(got.Pix, want.Pix) {
				n := 0
				for i := 0; i < len(got.Pix); i += 4 {
					if !bytes.Equal(got.Pix[i:i+4], want.Pix[i:i+4]) {
						n++
					}
				}
				t.Errorf("at scale %v, faded %v, the page moved by 40 differs from the page laid out there in %d pixels", scale, faded, n)
			}
		}
	}
	faded = false
	// The comparison tells pages apart: one more DIP is another picture.
	far := func() {
		Box().Style(style.Grow(1), style.Background(style.RGB(255, 255, 255))).Children(func() {
			Column().Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Width(360), style.Left(0), style.X(41)).Children(func() { slidingPage("A page") })
		})
	}
	if bytes.Equal(Render(far, 360, 640, 1).Pix, Render(view(true), 360, 640, 1).Pix) {
		t.Error("a page moved by 41 draws the pixels of one moved by 40")
	}
}

// movedWays are the ways package ui makes a translation, each a view whose
// content only moves.
var movedWays = map[string]func(){
	"pose": func() {
		Box().Style(style.Width(80), style.Height(40), style.X(12.5), style.Background(style.RGB(200, 0, 0)))
	},
	"painter": func() {
		Box().Style(style.Width(120), style.Height(60)).Draw(func(p *Painter, r Rect) {
			p.Transform(Translation(12.5, 0), func() { p.Fill(Rect{X: r.X, Y: r.Y, W: 80, H: 40}, style.RGB(200, 0, 0), 0) })
		})
	},
	"richtext": func() {
		RichText(func() {
			Text("words at rest and ")
			Text("words moved").Style(style.Y(-4))
		})
	},
}

// TestTranslationsFoldWhereverTheyAreMade checks each way package ui makes
// a translation in a process of its own: renderers fold from the first
// call of scene.FoldTranslations to the end of the process, so that in
// this one a way that forgot its call would pass after any that made it.
func TestTranslationsFoldWhereverTheyAreMade(t *testing.T) {
	if way := os.Getenv("MYGO_TEST_MOVED_WAY"); way != "" {
		tt := NewTester(movedWays[way], 300, 120)
		tt.Frame()
		s := tt.scene()
		moved := false
		for i := range s.Ops {
			if _, _, ok := s.Ops[i].Transform.Translation(); ok {
				moved = true
			}
		}
		if !moved {
			t.Fatalf("%s: nothing of the scene is moved by a translation", way)
		}
		var f scene.TranslationFolder
		if f.Fold(s) == s {
			t.Errorf("%s: renderers do not fold its translation", way)
		}
		return
	}
	if runtime.GOOS == "js" || runtime.GOOS == "wasip1" || runtime.GOOS == "ios" || runtime.GOOS == "android" {
		t.Skip("no processes to run the ways in")
	}
	for way := range movedWays {
		t.Run(way, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestTranslationsFoldWhereverTheyAreMade$")
			cmd.Env = append(os.Environ(), "MYGO_TEST_MOVED_WAY="+way)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("%v\n%s", err, out)
			}
		})
	}
}
