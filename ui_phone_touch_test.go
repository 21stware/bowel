package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestPhoneTouchTargets: on a phone every chip and small button takes a
// finger (ctlTouch), whatever face it shows: the home's mode and issue
// chips, the route group chips, the activity's errors chip, the search's ×
// and a condition's chip and ×, and the filter sheet's 只看 / 排除 and
// 清除这一项. BOWEL_PHONE_SHOTS names a directory for the frames, at
// 390×844.
func TestPhoneTouchTargets(t *testing.T) {
	const W, H = 390, 844
	dir := os.Getenv("BOWEL_PHONE_SHOTS")
	save := func(tt *ui.Tester, name string) {
		t.Helper()
		if dir == "" {
			return
		}
		os.MkdirAll(dir, 0o755)
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		png.Encode(f, tt.Image())
	}
	tall := func(tt *ui.Tester, what, label string) {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Errorf("%s: nothing labeled %q: %q", what, label, tt.Texts())
			return
		}
		if r.H < ctlTouch-0.5 {
			t.Errorf("%s (%q) is %v tall, under %d", what, label, r.H, ctlTouch)
		}
	}

	// The home: the mode chip and an issue chip.
	u := fixtureUI()
	u.snap.Issue = &Issue{Level: "error", Text: "内核没有启动", Short: "内核出错"}
	tt := ui.NewTester(u.view, W, H)
	tt.SetInsets(32, 0, 16, 0)
	actPhoneSettle(tt)
	save(tt, "phone-home")
	tall(tt, "mode chip", "模式 · "+panelModeWord(u.snap.Mode))
	if items := u.stateItems(); len(items) > 0 {
		label := items[0].short
		if len(items) > 1 {
			label += " +" + itoa(len(items)-1)
		}
		tall(tt, "issue chip", "查看状态 · "+label)
	} else {
		t.Error("no issue to show")
	}

	// The routes cell open: its group chips.
	u.phoneOpenCell("routes", "ai")
	actPhoneSettle(tt)
	save(tt, "phone-routes")
	tall(tt, "group chip", "全部")
	tall(tt, "back", "返回主控")
	tall(tt, "collapse", "收起")

	// The filter sheet: 类型 open, with a pick, so 清除这一项 shows.
	p := palOf("", false)
	open := true
	view := func() {
		// TODO(mygo 1.0): .Background(p.paper) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(p.paper)).Children(func() {
			phoneFilterSheet(p, &open, phoneFilterSpec{
				Title: "筛选提供商",
				Dims: []phoneFilterDim{
					{ID: "st", Title: "状态", Single: true, Default: "all", Opts: []phoneFilterOpt{
						{ID: "all", Label: "全部", Count: 9}, {ID: "up", Label: "可用", Count: 6}, {ID: "down", Label: "不可用", Count: 3}}},
					{ID: "kind", Title: "类型", Exclude: true, Opts: []phoneFilterOpt{
						{ID: "ss", Label: "Shadowsocks", Count: 4}, {ID: "vmess", Label: "VMess", Count: 3}, {ID: "hy2", Label: "Hysteria2", Count: 2}}},
				},
				Cur:   phoneFilterPicks{"kind": {Values: []string{"vmess"}}},
				Count: func(pk phoneFilterPicks) int { return 6 },
				Unit:  " 个",
				Apply: func(phoneFilterPicks) {},
			})
		})
	}
	tf := ui.NewTester(view, W, H)
	actPhoneSettle(tf)
	save(tf, "phone-filter")
	tall(tf, "只看选中的", "只看选中的")
	tall(tf, "排除选中的", "排除选中的")
	tall(tf, "清除这一项", "清除 类型")

	// The activity: the errors chip, a search with its ×, a condition.
	ua := actUI()
	ua.act.errSeen = 0
	ua.act.q = "goo"
	ua.act.conds = []actCond{{Field: "net", Values: []string{"UDP"}}}
	ta := ui.NewTester(ua.view, W, H)
	ta.SetInsets(32, 0, 16, 0)
	actPhoneSettle(ta)
	save(ta, "phone-activity")
	if ua.act.newErrors() > 0 {
		tall(ta, "errors chip", "打开日志，只看错误")
	}
	tall(ta, "search ×", "清空搜索")
	for _, s := range ta.Texts() {
		if len(s) > len("去掉 ") && s[:len("去掉 ")] == "去掉 " {
			tall(ta, "condition ×", s)
			return
		}
	}
	t.Errorf("no condition chip: %q", ta.Texts())
}
