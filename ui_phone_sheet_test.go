//go:build mygo0

package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestPhoneSheetFits: the providers page's sheets are as tall as what is
// in them, not most of the window: each one's title sits low, its last
// row near the bottom; and none comes higher than 56 under the status bar.
func TestPhoneSheetFits(t *testing.T) {
	u := fixtureUI()
	u.page = "providers"
	tt := ui.NewTester(u.view, phoneW, phoneH)
	tt.SetInsets(32, 0, 16, 0)
	tt.Advance(time.Second)
	check := func(name, title, last string, open func(), close func()) {
		t.Helper()
		open()
		for i := 0; i < 40; i++ {
			tt.Frame()
			tt.Advance(16 * time.Millisecond)
		}
		shot(t, tt, "phone-sheet-"+name)
		top, ok := tt.Find(title)
		end, ok2 := tt.Find(last)
		if !ok || !ok2 {
			t.Errorf("%s: no %q or %q: %q", name, title, last, tt.Texts())
		} else {
			t.Logf("%s: title at %.0f, last row at %.0f, window %d", name, top.Y, end.Y, phoneH)
			if top.Y < 32+56 {
				t.Errorf("%s: higher than 56 under the status bar: %.0f", name, top.Y)
			}
			if gap := phoneH - (end.Y + end.H); gap > 110 {
				t.Errorf("%s: %.0f of room under its last row", name, gap)
			}
		}
		close()
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
	}
	check("add", "从剪贴板粘贴", "创建复合节点…", func() { tt.Click("更多添加方式") }, func() { *phoneSheetOpen("prov-add") = false; tt.Key(0, ui.KeyEscape) })
	if err := tt.Click("服务商 A"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	check("more", "重命名", "删除", func() { tt.Click("更多") }, func() { tt.Key(0, ui.KeyEscape) })
	check("test", "测 42 个节点", "开发可用性", func() { tt.Click("测速") }, func() { tt.Key(0, ui.KeyEscape) })
}

// TestPhoneSheetPulledUp: a sheet pulled up past its height gives a few
// points and no more, and its paper still reaches the window's bottom:
// the page under it never shows below it. Let go, it goes back.
func TestPhoneSheetPulledUp(t *testing.T) {
	// A phone on its side lays out wide, with no sheets: upright only.
	sheetPulledUp(t, phoneW, phoneH)
}

func sheetPulledUp(t *testing.T, W, H float32) {
	t.Helper()
	u := fixtureUI()
	tt := ui.NewTester(u.view, int(W), int(H))
	tt.SetInsets(32, 0, 16, 0)
	settle := func() {
		for i := 0; i < 60; i++ {
			tt.Frame()
			tt.Advance(16 * time.Millisecond)
		}
	}
	settle()
	u.phone.modePick = true
	settle()
	// The sheet's panel is labeled with its title: its top, the grabber.
	sheet, ok := tt.Find("模式")
	if !ok {
		t.Fatalf("no mode sheet: %q", tt.Texts())
	}
	img := tt.Image()
	sx := float32(img.Bounds().Dx()) / W
	px := func(x, y float32) [4]uint8 {
		c := tt.Image().RGBAAt(int(x*sx), int(y*sx))
		return [4]uint8{c.R, c.G, c.B, c.A}
	}
	paper := px(3, sheet.Y+30)
	// Pulled up from the grabber, 200 in steps, held.
	x, y := W/2, sheet.Y+10
	tt.Press(x, y)
	for i := 1; i <= 20; i++ {
		tt.Move(x, y-float32(i)*10)
		tt.Frame()
		tt.Advance(16 * time.Millisecond)
	}
	shot(t, tt, fmt.Sprintf("phone-sheet-pulled-up-%.0f", W))
	up, _ := tt.Find("模式")
	if lift := sheet.Y - up.Y; lift > 24 || lift < 4 {
		t.Errorf("pulled up 200, the sheet went %.0f", lift)
	}
	// Under its last row, to the window's bottom: its paper, nothing else.
	lastUp, _ := tt.Find("不经过任何节点")
	for yy := lastUp.Y + lastUp.H + 2; yy < H; yy += 2 {
		if c := px(3, yy); c != paper {
			t.Fatalf("at %.0f under the sheet: %v, not its paper %v", yy, c, paper)
		}
	}
	for i := 0; i < 10; i++ { // held still a moment: no throw
		tt.Frame()
		tt.Advance(16 * time.Millisecond)
	}
	tt.Release(x, y-200)
	settle()
	if back, _ := tt.Find("模式"); back.Y-sheet.Y > .5 || sheet.Y-back.Y > .5 || !u.phone.modePick {
		t.Errorf("let go, it rests at %.0f, not %.0f; open %v", back.Y, sheet.Y, u.phone.modePick)
	}
}
