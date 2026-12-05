package main

import (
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
	if err := tt.Click("机场 A"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	check("more", "重命名", "删除", func() { tt.Click("更多") }, func() { tt.Key(0, ui.KeyEscape) })
	check("test", "测 42 个节点", "开发可用性", func() { tt.Click("测速") }, func() { tt.Key(0, ui.KeyEscape) })
}
