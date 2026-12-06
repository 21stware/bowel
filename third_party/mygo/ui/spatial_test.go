package ui

import (
	"fmt"
	"image/color"
	"testing"
	"time"
)

// spatialOn turns SpatialFocus on for the test.
func spatialOn(t *testing.T) {
	t.Helper()
	SpatialFocus = true
	t.Cleanup(func() { SpatialFocus = false })
}

// tile is a clickable box with a label, as an app builds a card with
// OnClick rather than a Button.
func tile(c *Context, name string, clicked *string) {
	Box(c.Key(name)).Width(100).Height(40).OnClick(func() { *clicked = name }).Children(func() {
		Text(c, name)
	})
}

func focusedOne(tt *Tester, names ...string) string {
	for _, n := range names {
		if tt.Focused(n) {
			return n
		}
	}
	return ""
}

// The arrows move the focus between two rows of buttons by where they
// are, the focus on the one at the top left once it shows, and OK (Enter)
// clicks the focused one, a box with OnClick as a button.
func TestSpatialFocusGrid(t *testing.T) {
	spatialOn(t)
	clicked := ""
	names := []string{"A1", "A2", "A3", "B1", "B2", "B3"}
	tt := NewTester(func(c *Context) {
		Column(c).Gap(20).Children(func() {
			Row(c).Gap(20).Children(func() {
				tile(c, "A1", &clicked)
				Button(c, "A2").OnClick(func() { clicked = "A2" })
				tile(c, "A3", &clicked)
			})
			Row(c).Gap(20).Children(func() {
				tile(c, "B1", &clicked)
				tile(c, "B2", &clicked)
				tile(c, "B3", &clicked)
			})
		})
	}, 600, 400)
	steps := []struct {
		key  Key
		want string
	}{
		{KeyRight, "A2"},
		{KeyRight, "A3"},
		{KeyDown, "B3"},
		{KeyLeft, "B2"},
		{KeyUp, "A2"},
		{KeyLeft, "A1"},
		{KeyLeft, "A1"}, // nothing that way
		{KeyDown, "B1"},
	}
	if got := focusedOne(tt, names...); got != "A1" {
		t.Fatalf("shown with the focus on %q, want A1 at the top left", got)
	}
	for i, s := range steps {
		tt.Key(0, s.key)
		if got := focusedOne(tt, names...); got != s.want {
			t.Fatalf("step %d (%v): focus on %q, want %q", i, s.key, got, s.want)
		}
	}
	if !tt.rt.focusVisible {
		t.Fatal("the focus moved by the arrows shows no ring")
	}
	tt.Key(0, KeyEnter)
	if clicked != "B1" {
		t.Fatalf("Enter clicked %q, want B1", clicked)
	}
	tt.Key(0, KeyUp)
	tt.Key(0, KeyRight)
	tt.Key(0, KeyEnter)
	if clicked != "A2" {
		t.Fatalf("Enter clicked %q, want A2 (a Button)", clicked)
	}
}

// Off, the arrows focus nothing, as before, and boxes with OnClick are
// out of the Tab order.
func TestSpatialFocusOff(t *testing.T) {
	clicked := ""
	tt := NewTester(func(c *Context) {
		Row(c).Children(func() {
			tile(c, "A1", &clicked)
			tile(c, "A2", &clicked)
		})
	}, 400, 200)
	tt.Key(0, KeyRight)
	tt.Key(0, KeyTab)
	if got := focusedOne(tt, "A1", "A2"); got != "" {
		t.Fatalf("focus on %q with SpatialFocus off", got)
	}
}

// In a dialog the arrows stay among its elements, and a backdrop over the
// window, which closes the dialog when pressed, is no place for the focus.
func TestSpatialFocusStaysInDialog(t *testing.T) {
	spatialOn(t)
	open := true
	clicked := ""
	tt := NewTester(func(c *Context) {
		Column(c).Gap(10).Children(func() {
			Button(c, "Behind top").OnClick(func() {})
			Button(c, "Behind").OnClick(func() {})
		})
		Modal(c, &open, func() {
			Row(c).Gap(10).Children(func() {
				Button(c, "OK").OnClick(func() { clicked = "OK" })
				Button(c, "Cancel").OnClick(func() { clicked = "Cancel" })
			})
		})
	}, 600, 400)
	names := []string{"Behind top", "Behind", "OK", "Cancel"}
	for i, k := range []Key{KeyDown, KeyUp, KeyLeft, KeyUp, KeyDown, KeyRight, KeyRight, KeyDown, KeyUp, KeyLeft} {
		tt.Key(0, k)
		got := focusedOne(tt, names...)
		if got != "OK" && got != "Cancel" {
			t.Fatalf("step %d (%v): focus on %q, out of the dialog (focused %d)", i, k, got, tt.rt.focused)
		}
	}
	for _, it := range tt.rt.spatial.items {
		if it.r.W*it.r.H >= 0.85*600*400 {
			t.Fatalf("the backdrop %v is a place for the focus", it.r)
		}
	}
	if !open {
		t.Fatal("the dialog closed")
	}
	tt.Key(0, KeyEnter)
	if clicked == "" {
		t.Fatal("Enter clicked nothing in the dialog")
	}
}

// With nothing that way, the arrow scrolls, and the next element coming
// into view takes the focus.
func TestSpatialFocusScrollsWhenNothingThatWay(t *testing.T) {
	spatialOn(t)
	var s ScrollState
	tt := NewTester(func(c *Context) {
		Scroll(c.Key("list")).Height(200).TrackScroll(&s).Children(func() {
			Button(c, "Top").OnClick(func() {})
			// A tall stretch of text with nothing to focus.
			Box(c).Height(600)
			Button(c, "Bottom").OnClick(func() {})
		})
	}, 400, 200)
	tt.Key(0, KeyDown)
	if !tt.Focused("Top") {
		t.Fatal("the first arrow did not focus Top")
	}
	for i := 0; i < 40 && !tt.Focused("Bottom"); i++ {
		y := s.Y
		tt.Key(0, KeyDown)
		if !tt.Focused("Bottom") && s.Y <= y {
			t.Fatalf("press %d: neither scrolled (%v) nor focused Bottom", i, s.Y)
		}
		if !tt.Focused("Top") && !tt.Focused("Bottom") {
			t.Fatalf("press %d: the focus left Top for nothing", i)
		}
	}
	if !tt.Focused("Bottom") {
		t.Fatal("scrolling down never focused Bottom")
	}
	if r, _ := tt.Find("Bottom"); r.Y+r.H > 200 {
		t.Fatalf("Bottom focused out of view at %v", r)
	}
}

// Up a page scrolled down under a bar of tabs goes back up its rows,
// scrolling them in, before it leaves the page for the tabs: a row
// scrolled out of view is still the nearest that way. (A TV's 设置 page,
// whose rows above the focus were off the screen, sent Up to the tabs.)
func TestSpatialFocusScrollsBackBeforeLeaving(t *testing.T) {
	spatialOn(t)
	tt := NewTester(func(c *Context) {
		Column(c).Fill().Children(func() {
			Button(c, "Tab").OnClick(func() {})
			Scroll(c.Key("page")).Grow(1).Basis(0).MinHeight(0).Children(func() {
				for i := range 12 {
					Button(c.Key(i), fmt.Sprintf("Row %d", i)).OnClick(func() {})
					// Text between the rows, as a section's title.
					Box(c).Height(60)
				}
			})
		})
	}, 400, 300)
	tt.Key(0, KeyDown) // Tab
	for range 9 {
		tt.Key(0, KeyDown)
	}
	if !tt.Focused("Row 8") {
		t.Fatalf("downs did not reach Row 8 (focused %d)", tt.rt.focused)
	}
	for i := 7; i >= 0; i-- {
		tt.Key(0, KeyUp)
		tt.Frame() // the frames a line's scroll at a time takes
		if !tt.Focused(fmt.Sprintf("Row %d", i)) {
			if tt.Focused("Tab") {
				t.Fatalf("up from Row %d left the page for the tab", i+1)
			}
			t.Fatalf("up from Row %d did not focus Row %d", i+1, i)
		}
	}
	tt.Key(0, KeyUp)
	if !tt.Focused("Tab") {
		t.Fatal("up from the first row, the page at its top, did not reach the tab")
	}
}

// The focus moving down a long list scrolls each row into view.
func TestSpatialFocusRevealsRows(t *testing.T) {
	spatialOn(t)
	tt := NewTester(func(c *Context) {
		Scroll(c.Key("list")).Height(200).Children(func() {
			for i := range 30 {
				Button(c.Key(i), fmt.Sprintf("Row %d", i)).OnClick(func() {})
			}
		})
	}, 400, 200)
	for range 19 {
		tt.Key(0, KeyDown)
	}
	if !tt.Focused("Row 19") {
		t.Fatalf("19 downs did not reach Row 19 (focused %d)", tt.rt.focused)
	}
	if r, _ := tt.Find("Row 19"); r.Y < 0 || r.Y+r.H > 200 {
		t.Fatalf("Row 19 focused out of view at %v", r)
	}
}

// A text field the remote has not opened is a place the focus stops at:
// all four arrows move on. Opened by OK, left and right move its caret
// and leave it at its ends; up and down leave it.
func TestSpatialFocusTextField(t *testing.T) {
	spatialOn(t)
	text := "abc"
	tt := NewTester(func(c *Context) {
		Column(c).Gap(10).AlignItems(Start).Children(func() {
			Button(c, "Above").OnClick(func() {})
			Row(c).Gap(10).Children(func() {
				Button(c, "West").OnClick(func() {})
				TextInput(c, &text).Label("Name").Width(200)
				Button(c, "East").OnClick(func() {})
			})
			Button(c, "Below").OnClick(func() {})
		})
	}, 500, 300)
	names := []string{"Above", "West", "East", "Below"}
	tt.Key(0, KeyDown) // from Above
	for tt.Focused("West") {
		tt.Key(0, KeyRight)
	}
	field := tt.rt.focused
	if got := focusedOne(tt, names...); got != "" {
		t.Fatalf("focus on %q, want the field", got)
	}
	for _, s := range []struct {
		key  Key
		want string
	}{{KeyLeft, "West"}, {KeyRight, ""}, {KeyRight, "East"}, {KeyLeft, ""}, {KeyDown, "Below"}, {KeyUp, "West"}, {KeyRight, ""}, {KeyUp, "Above"}} {
		tt.Key(0, s.key)
		if got := focusedOne(tt, names...); got != s.want || s.want == "" && tt.rt.focused != field {
			t.Fatalf("%v: focus on %q, want %q", s.key, got, s.want)
		}
	}
	tt.Key(0, KeyDown)  // West
	tt.Key(0, KeyRight) // the field
	tt.Key(0, KeyEnter)
	ed := tt.rt.states[field].editor
	ed.editorSelection = editorSelection{caret: 1, anchor: 1}
	tt.Key(0, KeyLeft)
	if tt.rt.focused != field {
		t.Fatal("left with the caret inside left the opened field")
	}
	tt.Key(0, KeyLeft) // the caret at the start
	if !tt.Focused("West") {
		t.Fatalf("left at the start: focus on %q, want West", focusedOne(tt, names...))
	}
}

// A remote's focus on a text field opens no keyboard, which would take the
// arrows; OK opens it, and up and down leave the field, a text area's
// too, closing it.
func TestSpatialFocusKeyboardOnOK(t *testing.T) {
	spatialOn(t)
	text := "line one\nline two"
	tt := NewTester(func(c *Context) {
		Column(c).Gap(10).Children(func() {
			TextArea(c, &text).Label("Paste").Width(300).Height(120).AutoFocus()
			Button(c, "Add").OnClick(func() {})
		})
	}, 400, 300)
	field := tt.rt.focused
	if field == 0 {
		t.Fatal("the text area did not take the focus")
	}
	if tt.rt.ime.state.Active {
		t.Fatal("the focus on the field opened the keyboard")
	}
	tt.Key(0, KeyEnter)
	tt.Frame()
	if !tt.rt.ime.state.Active || tt.rt.focused != field {
		t.Fatal("OK did not open the field for typing")
	}
	if text != "line one\nline two" {
		t.Fatalf("OK typed into the field: %q", text)
	}
	tt.Key(0, KeyDown)
	tt.Frame()
	if !tt.Focused("Add") {
		t.Fatal("down did not leave the text area")
	}
	if tt.rt.ime.state.Active {
		t.Fatal("leaving the field kept the keyboard")
	}
	tt.Key(0, KeyUp)
	tt.Frame()
	if tt.rt.focused != field || tt.rt.ime.state.Active {
		t.Fatal("up did not come back to the field, closed")
	}
}

// Without SpatialFocus a focused field takes text at once, as before.
func TestSpatialFocusOffKeyboardAtOnce(t *testing.T) {
	text := ""
	tt := NewTester(func(c *Context) {
		TextInput(c, &text).Label("Name").AutoFocus()
	}, 400, 200)
	if !tt.rt.ime.state.Active {
		t.Fatal("a focused field takes no text without SpatialFocus")
	}
}

// A card that clicks gives way to the controls in it, and down from a
// tab goes to what is under it, not to a rail item beside it that starts
// a little lower.
func TestSpatialFocusCardsAndRail(t *testing.T) {
	spatialOn(t)
	card := ""
	tt := NewTester(func(c *Context) {
		Row(c).AlignItems(Start).Children(func() {
			Column(c).Width(80).Gap(0).Children(func() {
				Box(c).Height(25)
				Button(c, "Rail").OnClick(func() {})
			})
			Box(c.Key("card")).Width(300).Padding(10).OnClick(func() { card = "card" }).Children(func() {
				Column(c).Gap(10).Children(func() {
					Button(c, "Tab").OnClick(func() {})
					Box(c).Height(40)
					Button(c, "Inside").OnClick(func() {})
				})
			})
		})
	}, 600, 400)
	tt.Key(0, KeyRight) // nothing focused: the nearest to the top left
	if got := focusedOne(tt, "Rail", "Tab", "Inside"); got != "Tab" && got != "Rail" {
		t.Fatalf("first arrow focused %q", got)
	}
	if tt.Focused("Rail") {
		tt.Key(0, KeyRight)
	}
	if !tt.Focused("Tab") {
		r, _ := tt.FocusedRect()
		t.Fatalf("did not reach Tab inside the card: focus at %v, places %v", r, tt.rt.spatial.items)
	}
	tt.Key(0, KeyDown)
	if !tt.Focused("Inside") {
		t.Fatalf("down from Tab: focus on %q, want Inside", focusedOne(tt, "Rail", "Tab", "Inside"))
	}
	if card != "" {
		t.Fatal("moving clicked the card")
	}
}

// Down from a tab goes down the tab's column, to a switch off to its right
// and then the rows under it, not to the rail beside the column, even
// where a rail item ends before the rows start.
func TestSpatialFocusDownStaysInColumn(t *testing.T) {
	spatialOn(t)
	tt := NewTester(func(c *Context) {
		Row(c).AlignItems(Start).Gap(20).Children(func() {
			Column(c).Width(80).Gap(0).Children(func() {
				Button(c, "Rail1").Height(30).OnClick(func() {})
				Box(c).Height(30)
				Button(c, "Rail2").Height(30).OnClick(func() {})
			})
			Column(c).Width(300).Gap(10).Children(func() {
				Button(c, "Tab").Width(60).Height(30).OnClick(func() {})
				Row(c).Children(func() {
					Box(c).Width(240)
					Button(c, "Switch").Width(40).Height(20).OnClick(func() {})
				})
				Box(c).Height(60)
				Button(c, "Row").Width(300).Height(30).OnClick(func() {})
			})
		})
	}, 600, 400)
	names := []string{"Rail1", "Rail2", "Tab", "Switch", "Row"}
	tt.Key(0, KeyDown)
	for tt.Focused("Rail1") || tt.Focused("Rail2") {
		tt.Key(0, KeyRight)
	}
	for _, want := range []string{"Switch", "Row"} {
		tt.Key(0, KeyDown)
		if got := focusedOne(tt, names...); got != want {
			t.Fatalf("down: focus on %q, want %q", got, want)
		}
	}
	tt.Key(0, KeyLeft)
	if got := focusedOne(tt, names...); got != "Rail2" {
		t.Fatalf("left from Row: focus on %q, want Rail2", got)
	}
}

// spatialTheme is the light theme with a red Focus, which a remote's
// focus must not show, and an ink of its own.
func spatialTheme() *Theme {
	th := LightTheme()
	th.Focus = Hex("#ff0000")
	th.Inverse, th.InverseText = Hex("#203040"), Hex("#ffffff")
	return th
}

func inkNear(got color.RGBA, want Color) bool {
	d := func(a, b uint8) int { return max(int(a)-int(b), int(b)-int(a)) }
	return d(got.R, want.R) <= 8 && d(got.G, want.G) <= 8 && d(got.B, want.B) <= 8
}

// A remote's focus fills a capsule in the theme's ink, not its Focus,
// under the button's text, turned to the paper; and a capsule stays off
// the window's side the button touches.
func TestSpatialFocusCapsule(t *testing.T) {
	spatialOn(t)
	th := spatialTheme()
	tt := NewTester(func(c *Context) {
		Themed(c, th).Fill().Children(func() {
			Column(c).Children(func() {
				Button(c, "Go").Width(120).Height(40).OnClick(func() {})
			})
		})
	}, 400, 200)
	tt.Key(0, KeyDown)
	if !tt.Focused("Go") {
		t.Fatal("not focused")
	}
	tt.Frame()
	r, _ := tt.FocusedRect()
	img := tt.Image()
	s := float32(img.Bounds().Dx()) / 400
	at := func(x, y float32) color.RGBA { return img.RGBAAt(int(x*s), int(y*s)) }
	if got := at(r.X+spatialEdge+6, r.Y+r.H/2); !inkNear(got, th.Inverse) {
		t.Fatalf("inside the capsule: %v, want the ink %v", got, th.Inverse)
	}
	if got := at(r.X+spatialEdge/2, r.Y+r.H/2); inkNear(got, th.Inverse) {
		t.Fatalf("the capsule reaches the window's side: %v", got)
	}
	light, red := 0, 0
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			got := at(x, y)
			if got.R > 200 && got.G > 200 && got.B > 200 && x > r.X+spatialEdge && x < r.X+r.W-spatialEdge {
				light++
			}
			if got.R > 200 && got.G < 80 && got.B < 80 {
				red++
			}
		}
	}
	if light == 0 {
		t.Fatal("no text in the paper on the capsule")
	}
	if red > 0 {
		t.Fatalf("%d pixels of the red Focus", red)
	}
}

// A small control with no text flush with the edge of a card that clips
// shows its ring inside its edge, where the card would cut it outside;
// with room around it, the ring stands off it.
func TestSpatialFocusRingInsideClip(t *testing.T) {
	spatialOn(t)
	th := spatialTheme()
	tt := NewTester(func(c *Context) {
		Themed(c, th).Fill().Padding(40).Children(func() {
			Row(c).Gap(40).AlignItems(Start).Children(func() {
				Box(c).Width(30).Height(30).Clip().Children(func() {
					Box(c.Key("flush")).Width(30).Height(30).OnClick(func() {})
				})
				Box(c.Key("free")).Width(30).Height(30).OnClick(func() {})
			})
		})
	}, 400, 200)
	tt.Key(0, KeyDown)
	img := func() (func(x, y float32) color.RGBA, Rect) {
		tt.Frame()
		r, _ := tt.FocusedRect()
		im := tt.Image()
		s := float32(im.Bounds().Dx()) / 400
		return func(x, y float32) color.RGBA { return im.RGBAAt(int(x*s), int(y*s)) }, r
	}
	at, r := img()
	if r.X > 60 {
		t.Fatalf("the first arrow focused %v, not the flush one", r)
	}
	if got := at(r.X+spatialStroke/2, r.Y+r.H/2); !inkNear(got, th.Inverse) {
		t.Fatalf("inside the flush one's edge: %v, want the ink ring", got)
	}
	tt.Key(0, KeyRight)
	at, r = img()
	if r.X < 60 {
		t.Fatal("right did not reach the free one")
	}
	if got := at(r.X-spatialGap-spatialStroke/2, r.Y+r.H/2); !inkNear(got, th.Inverse) {
		t.Fatalf("out from the free one: %v, want the ink ring", got)
	}
	if got := at(r.X+r.W/2, r.Y+r.H/2); inkNear(got, th.Inverse) {
		t.Fatal("a small control filled")
	}
}

// Focused wins over selected: a selected item's pill inside what has a
// remote's focus gives way to the capsule; a small dot of color shows.
func TestSpatialFocusCapsuleOverPill(t *testing.T) {
	spatialOn(t)
	th := spatialTheme()
	pill, dot := Hex("#f0c0c0"), Hex("#00c000")
	tt := NewTester(func(c *Context) {
		Themed(c, th).Fill().Padding(40).Children(func() {
			Column(c).Children(func() {
				Box(c.Key("item")).Width(100).Height(60).Padding(10).OnClick(func() {}).Children(func() {
					Row(c).Gap(4).Children(func() {
						Box(c).Width(40).Height(30).Background(pill)
						Box(c).Width(8).Height(8).Background(dot)
						Text(c, "Item")
					})
				})
			})
		})
	}, 400, 200)
	tt.Key(0, KeyDown)
	tt.Frame()
	r, ok := tt.FocusedRect()
	if !ok {
		t.Fatal("not focused")
	}
	img := tt.Image()
	s := float32(img.Bounds().Dx()) / 400
	at := func(x, y float32) color.RGBA { return img.RGBAAt(int(x*s), int(y*s)) }
	if got := at(r.X+30, r.Y+25); !inkNear(got, th.Inverse) {
		t.Fatalf("in the pill: %v, want the capsule's ink", got)
	}
	if got := at(r.X+10+44+4, r.Y+25); !inkNear(got, dot) {
		t.Fatalf("the dot: %v, want it to show", got)
	}
}

// Arrows a list around the focus takes as shortcuts (moving its
// selection) still move a remote's focus out of its search field.
func TestSpatialFocusPastShortcuts(t *testing.T) {
	spatialOn(t)
	text := ""
	tt := NewTester(func(c *Context) {
		Column(c).Gap(10).AlignItems(Start).OnShortcut(0, KeyDown, func() {}).OnShortcut(0, KeyUp, func() {}).Children(func() {
			TextInput(c, &text).Label("Search").Width(200).AutoFocus()
			Button(c, "Chip").OnClick(func() {})
		})
	}, 400, 200)
	tt.Key(0, KeyDown)
	if !tt.Focused("Chip") {
		t.Fatal("down stayed in the search field")
	}
	tt.Key(0, KeyUp)
	if tt.Focused("Chip") {
		t.Fatal("up stayed on the chip")
	}
}

// A press that builds the focused row again, under a new key, leaves the
// focus on the element nearest to where it was, not on none.
func TestSpatialFocusKeptWhenRebuilt(t *testing.T) {
	spatialOn(t)
	gen := 0
	tt := NewTester(func(c *Context) {
		Column(c).Gap(10).AlignItems(Start).Children(func() {
			Button(c, "Top").OnClick(func() {})
			Button(c.Key(fmt.Sprint("row", gen)), "Row").OnClick(func() { gen++ })
			Button(c, "Bottom").OnClick(func() {})
		})
	}, 400, 200)
	tt.Key(0, KeyDown)
	if !tt.Focused("Row") {
		t.Fatal("down did not reach Row")
	}
	tt.Key(0, KeyEnter)
	tt.Frame()
	if gen != 1 || !tt.Focused("Row") {
		t.Fatalf("after OK built Row again (gen %d): focus on %q", gen, focusedOne(tt, "Top", "Row", "Bottom"))
	}
}

// A remote's focus on what clicks shows no tip, written for a pointer.
func TestSpatialFocusNoTips(t *testing.T) {
	spatialOn(t)
	tt := NewTester(func(c *Context) {
		Column(c).Padding(40).Gap(20).Children(func() {
			Button(c, "Row").Tooltip("Drag to reorder").OnClick(func() {})
		})
	}, 400, 300)
	tt.Frame()
	if !tt.Focused("Row") {
		t.Fatal("not focused")
	}
	tt.Advance(time.Second)
	if tt.HasText("Drag to reorder") {
		t.Fatal("the tip shows")
	}
}

// Back (Escape, as Android hands it on) closes a field the remote opened,
// and leaves one not open, rather than going to the field.
func TestSpatialFocusBackLeavesField(t *testing.T) {
	spatialOn(t)
	text := "abc"
	tt := NewTester(func(c *Context) {
		Column(c).Gap(10).AlignItems(Start).Children(func() {
			TextInput(c, &text).Label("Search").Width(200).AutoFocus()
			Button(c, "Chip").OnClick(func() {})
		})
	}, 400, 200)
	field := tt.rt.focused
	tt.Key(0, KeyEnter)
	if tt.rt.spatial.editing != field {
		t.Fatal("OK did not open the field")
	}
	tt.Key(0, KeyEscape)
	if tt.rt.spatial.editing != 0 || tt.rt.focused != field {
		t.Fatal("back did not close the field, keeping the focus on it")
	}
	tt.Key(0, KeyEscape)
	if !tt.Focused("Chip") || text != "abc" {
		t.Fatalf("back on the closed field: focus on Chip %v, text %q", tt.Focused("Chip"), text)
	}
}

// Down into a sideways row whose entry, the one chosen, is scrolled out
// of it lands on the entry all the same, scrolled into view.
func TestSpatialFocusEntryOutOfView(t *testing.T) {
	spatialOn(t)
	tt := NewTester(func(c *Context) {
		Column(c).Fill().Children(func() {
			Button(c, "Tab").OnClick(func() {})
			var entry Element
			row := ScrollHorizontal(c.Key("row")).FillWidth()
			row.Children(func() {
				for i := range 12 {
					b := Button(c.Key(i), fmt.Sprintf("Card %d", i)).Width(120).Shrink(0).OnClick(func() {})
					if i == 9 {
						entry = b
					}
				}
			})
			row.FocusEntry(entry)
		})
	}, 400, 300)
	tt.Key(0, KeyDown) // the first focus
	tt.Key(0, KeyUp)
	if !tt.Focused("Tab") {
		t.Fatalf("up did not reach the tab (focused %d)", tt.rt.focused)
	}
	tt.Key(0, KeyDown)
	tt.Frame()
	if !tt.Focused("Card 9") {
		t.Fatalf("down into the row did not land on its entry, Card 9 (focused %d)", tt.rt.focused)
	}
	if r, _ := tt.Find("Card 9"); r.X < 0 || r.X+r.W > 400 {
		t.Fatalf("Card 9 focused out of view at %v", r)
	}
}

// Down from a place at the right, with the rows below shorter, goes to
// the next row, not to one further down that reaches nearer sideways.
func TestSpatialFocusNextRowFirst(t *testing.T) {
	spatialOn(t)
	tt := NewTester(func(c *Context) {
		Column(c).Fill().Gap(20).Children(func() {
			Row(c).Children(func() {
				Box(c).Grow(1)
				Button(c, "Right").Width(80).AutoFocus().OnClick(func() {})
			})
			Row(c).Children(func() {
				Button(c, "Near row").Width(80).OnClick(func() {})
			})
			Row(c).Gap(10).Children(func() {
				for i := range 4 {
					Button(c.Key(i), fmt.Sprintf("Far %d", i)).Width(60).Shrink(0).OnClick(func() {})
				}
			})
		})
	}, 600, 300)
	if !tt.Focused("Right") {
		t.Fatalf("could not reach Right (focused %d)", tt.rt.focused)
	}
	tt.Key(0, KeyDown)
	if !tt.Focused("Near row") {
		t.Fatalf("down from Right skipped the next row (focused %d)", tt.rt.focused)
	}
}
