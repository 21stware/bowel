//go:build mygo0

package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/oboo/moho/internal/routes"
)

// TestPhoneHomeBoard: the home is one screen of cells; a press on one
// grows it in place, the desktop's way: the others squeeze into strips
// that stay on the board, one of which opens in its turn; the boxes move,
// and turned back they go back from where they are; back folds the cell.
func TestPhoneHomeBoard(t *testing.T) {
	u := fixtureUI()
	tt := ui.NewTester(u.view, 390, 800)
	tt.SetInsets(32, 0, 16, 0)
	actPhoneSettle(tt)
	shot(t, tt, "phone-board")
	for _, s := range []string{"分组策略", "谁在用", "刚刚", "接管"} {
		if !tt.HasText(s) {
			t.Fatalf("no %q on the board: %q", s, tt.Texts())
		}
	}
	m := u.phone.cells["map"]
	if m.H < phoneMapMin || u.phone.cells["hero"].Y+u.phone.cells["hero"].H > 800 {
		t.Fatalf("board doesn't fit one screen: %v", u.phone.cells)
	}
	board := u.phone.board
	at := func(open, id string) ui.Rect {
		r := phoneBoard(board.W, board.H, open)[id]
		r.X += board.X
		r.Y += board.Y
		return r
	}
	inside := func(s string, r ui.Rect) bool {
		f, ok := tt.Find(s)
		return ok && f.Y >= r.Y-1 && f.Y+f.H <= r.Y+r.H+1
	}

	// A press on the map opens it in place: the rest are strips under it,
	// still there and still saying what they are.
	tt.ClickAt(200, at("", "map").Y+at("", "map").H/2)
	var ys []float32
	for i := 0; i < 45; i++ {
		tt.Frame()
		if i%3 == 0 && i <= 30 {
			shot(t, tt, fmt.Sprintf("phone-map-open-%02d", i))
		}
		if f, ok := tt.Find("分组策略"); ok {
			ys = append(ys, f.Y)
		}
		tt.Advance(16 * time.Millisecond)
	}
	shot(t, tt, "phone-map-open")
	if u.home.x != "map" || u.phone.open != "map" {
		t.Fatalf("map not open: %q", u.home.x)
	}
	for _, c := range []struct{ text, id string }{{"分组策略", "routes"}, {"谁在用", "apps"}, {"刚刚", "events"}} {
		if !inside(c.text, at("map", c.id)) {
			f, _ := tt.Find(c.text)
			t.Errorf("%q at %v, not in its strip %v", c.text, f, at("map", c.id))
		}
	}
	if h := at("map", "routes").H; h != phoneStripH {
		t.Errorf("the groups' strip is %v high", h)
	}
	// The strip went there, through the places between.
	if len(ys) < 3 || ys[1] == ys[len(ys)-1] {
		t.Errorf("分组策略 didn't move to its strip: %v", ys)
	}
	if u.phoneRouter().CanGoBack() {
		t.Error("opening a cell pushed a page")
	}

	// A strip opens in its turn, the map going to a strip.
	r := at("map", "routes")
	tt.ClickAt(r.X+r.W-40, r.Y+r.H/2)
	actPhoneSettle(tt)
	shot(t, tt, "phone-strip-routes")
	if u.home.x != "routes" {
		t.Fatalf("a press on the groups' strip opened %q", u.home.x)
	}

	// Back folds it.
	tt.Key(0, ui.KeyEscape)
	actPhoneSettle(tt)
	if u.home.x != "" || u.phone.open != "" {
		t.Fatalf("still open after back: %q", u.home.x)
	}

	// Turned back on its way: it goes back from where it was, no jump.
	u.phoneExpand("apps")
	for i := 0; i < 8; i++ {
		tt.Frame()
		tt.Advance(16 * time.Millisecond)
	}
	mid, _ := tt.Find("刚刚")
	u.phoneFold()
	tt.Advance(16 * time.Millisecond)
	tt.Frame()
	now, _ := tt.Find("刚刚")
	if d := now.Y - mid.Y; d > 40 || d < -40 {
		t.Errorf("turned back, it jumped from %v to %v", mid, now)
	}
	actPhoneSettle(tt)

	for _, id := range []string{"routes", "hero", "apps", "events"} {
		u.phoneExpand(id)
		actPhoneSettle(tt)
		shot(t, tt, "phone-open-"+id)
		u.phoneFold()
		actPhoneSettle(tt)
	}
	shot(t, tt, "phone-board-after")

	// A press on the open map where nothing answers puts it back.
	u.phoneExpand("map")
	actPhoneSettle(tt)
	tt.ClickAt(200, at("map", "map").Y+60)
	actPhoneSettle(tt)
	if u.home.x != "" {
		t.Errorf("a press on the open map's paper left it open")
	}
	// The controls' cell opens from a press on its paper, not only its
	// corner: here between whose exit it is and 换节点, on their line.
	h := at("", "hero")
	tt.ClickAt(h.X+h.W*.6, h.Y+20)
	actPhoneSettle(tt)
	if u.home.x != "hero" {
		t.Errorf("a press on the controls' cell didn't open it: %q", u.home.x)
	}
}

// TestPhoneTabIndicatorColors: in every skin, dark and light, the tab
// bar's indicator stands apart from the bar, and the chosen tab's ink
// reads on it.
func TestPhoneTabIndicatorColors(t *testing.T) {
	ratio := contrast
	accents := []string{""}
	for _, a := range accentPresets {
		accents = append(accents, a.hex)
	}
	for i := range skins {
		k := &skins[i]
		for _, dark := range []bool{false, true} {
			sp := k.pal(dark)
			if sp == nil || sp.dark != dark {
				continue
			}
			for _, a := range accents {
				p := *sp
				if a != "" {
					p.setAccent(a)
				}
				ind := phoneTabIndicator(&p)
				bar, ink := ratio(ind, p.card), ratio(p.ink, ind)
				if a == "" {
					t.Logf("%-10s dark=%-5v indicator/bar %.2f  ink/indicator %.2f", k.id, dark, bar, ink)
				}
				if bar < 1.4 || ink < 4.5 {
					t.Errorf("%s dark=%v accent %q: indicator/bar %.2f, ink/indicator %.2f", k.id, dark, a, bar, ink)
				}
			}
		}
	}
}

// TestPhoneTabSwitch: the tab pressed grows its indicator from its middle
// and the one left fades out; nothing slides between them.
func TestPhoneTabSwitch(t *testing.T) {
	u := fixtureUI()
	tt := ui.NewTester(u.view, 390, 800)
	tt.SetInsets(32, 0, 16, 0)
	actPhoneSettle(tt)
	tt.ClickAt(147, 740)
	for i := 0; i < 16; i++ {
		tt.Frame()
		if i%2 == 0 {
			shot(t, tt, fmt.Sprintf("phone-tab-%02d", i))
		}
		tt.Advance(16 * time.Millisecond)
	}
	if u.page != "activity" {
		t.Fatalf("activity tab press went to %q", u.page)
	}
	tt.ClickAt(55, 740)
	actPhoneSettle(tt)
	if u.page != "home" {
		t.Fatalf("home tab press went to %q", u.page)
	}
}

// TestPhoneHeroGroup: in the global mode the controls show and change
// 其他流量's exit, whatever group was chosen, and can't be pointed at
// another; in the rule mode a group other than 其他流量 is named on the
// button; in the direct mode there is no node to change. The takeover's
// switch is on the first screen.
func TestPhoneHeroGroup(t *testing.T) {
	u := fixtureUI()
	u.snap.Settings.HeroRoute = "ai"
	tt := ui.NewTester(u.view, 390, 800)
	tt.SetInsets(32, 0, 16, 0)
	actPhoneSettle(tt)
	shot(t, tt, "phone-hero-rule-ai")
	if !tt.HasText("换「AI 服务」") {
		t.Errorf("rule mode, AI shown: the button doesn't name it: %q", tt.Texts())
	}
	if u.phoneHeroRoute() != "ai" || !u.phoneHeroPicks() {
		t.Errorf("rule mode: shows %q, picks %v", u.phoneHeroRoute(), u.phoneHeroPicks())
	}
	// The switches are the controls', on the first screen, over the tabs.
	for _, w := range []string{"接管", "TUN"} {
		if r, ok := tt.Find(w); !ok || r.Y < 400 || r.Y+r.H > 800-16-phoneTabBarH {
			t.Errorf("%s isn't in the controls on the first screen: %v %v", w, r, ok)
		}
	}

	u.snap.Mode = "global"
	actPhoneSettle(tt)
	shot(t, tt, "phone-hero-global")
	if u.phoneHeroRoute() != routes.Default {
		t.Errorf("global shows %q", u.phoneHeroRoute())
	}
	// 换节点 is a round button by the exit, its label naming the group.
	if !tt.HasText("全局模式 · 所有流量走这里") || hasTextPart(tt, "换「AI 服务」") || !tt.HasText("换「其他流量」的节点") {
		t.Errorf("global mode: %q", tt.Texts())
	}
	// The name has the line; the button by it is no wider than a finger.
	if name, ok := tt.Find("香港 03 IPLC"); ok {
		if b, _ := tt.Find("换「其他流量」的节点"); b.W > phoneTap || name.W < 150 {
			t.Errorf("the exit's name %v, its button %v", name, b)
		}
	}
	u.phone.heroPick = true
	actPhoneSettle(tt)
	if u.phone.heroPick {
		t.Errorf("global mode: the group sheet opened")
	}

	u.snap.Mode = "direct"
	actPhoneSettle(tt)
	shot(t, tt, "phone-hero-direct")
	if hasTextPart(tt, "的节点") || !tt.HasText("直连模式 · 所有流量不经过节点") {
		t.Errorf("direct mode still offers a node change")
	}
}

// TestPhoneStateBar: the top of the home, in each state, with no switch;
// a press on the state opens the controls' cell.
func TestPhoneStateBar(t *testing.T) {
	u := fixtureUI()
	tt := ui.NewTester(u.view, 390, 800)
	tt.SetInsets(32, 0, 16, 0)
	actPhoneSettle(tt)
	shot(t, tt, "phone-state-on")
	u.snap.Takeover.On, u.snap.State, u.snap.Issue, u.snap.More = false, StateOff, nil, nil
	actPhoneSettle(tt)
	shot(t, tt, "phone-state-off")
	if !tt.HasText("未接管") || !tt.HasText("所有应用直接上网") {
		t.Errorf("off: %q", tt.Texts())
	}
	u.snap.Pending = append(u.snap.Pending, "takeover")
	actPhoneSettle(tt)
	shot(t, tt, "phone-state-starting")
	if !tt.HasText("正在开启") {
		t.Errorf("starting: %q", tt.Texts())
	}
	u.snap.Pending = nil
	u.snap.Takeover.On, u.snap.State = true, StateError
	u.snap.Issue = &Issue{Level: "error", Text: "内核没有启动", Short: "内核出错"}
	actPhoneSettle(tt)
	shot(t, tt, "phone-state-error")
	if !tt.HasText("异常") || !tt.HasText("内核没有启动") {
		t.Errorf("error: %q", tt.Texts())
	}
	// The issue is a chip in the controls; a press lists what is wrong.
	r, ok := tt.Find("内核没有启动")
	if !ok {
		t.Fatal("no issue chip")
	}
	if top := float32(800 - 16 - phoneTabBarH - phoneHeroH); r.Y < top {
		t.Errorf("the issue chip is at %v, above the controls (%v)", r.Y, top)
	}
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	actPhoneSettle(tt)
	if !u.stateOpen {
		t.Error("a press on the issue chip didn't open the state")
	}
}

// TestPhoneGroupPage: the group pushed from the settings' list is the
// settings' detail of it, its policy and its rules, titled by its name.
func TestPhoneGroupPage(t *testing.T) {
	u := fixtureUI()
	tt := ui.NewTester(u.view, 390, 800)
	tt.SetInsets(32, 0, 16, 0)
	actPhoneSettle(tt)
	u.page = "settings"
	u.routesPhoneOpen("ai")
	actPhoneSettle(tt)
	shot(t, tt, "phone-group-ai")
	if !u.phoneRouter().CanGoBack() {
		t.Fatal("from the settings, the group wasn't pushed")
	}
	for _, s := range []string{"AI 服务", "分组规则"} {
		if !tt.HasText(s) {
			t.Errorf("the group's page lacks %q: %q", s, tt.Texts())
		}
	}
	if u.home.sub != "ai" {
		t.Errorf("the group opened is %q", u.home.sub)
	}
}

// TestPhoneCellsInPlace: nothing in an open cell pushes a page. 换节点 opens
// 分组策略 on its group; a group chosen in the list shows under a strip of
// the groups, where another is chosen in place and 全部 brings the list
// back; back folds the cell. An app's or an event's row opens in its place.
func TestPhoneCellsInPlace(t *testing.T) {
	u := fixtureUI()
	tt := ui.NewTester(u.view, 390, 800)
	tt.SetInsets(32, 0, 16, 0)
	actPhoneSettle(tt)

	// 换节点 on the board.
	u.snap.Mode = "rule"
	u.phoneOpenCell("routes", "ai")
	actPhoneSettle(tt)
	shot(t, tt, "phone-routes-ai")
	if u.phoneRouter().CanGoBack() || u.home.x != "routes" || u.home.sub != "ai" {
		t.Fatalf("pushed %v x %q sub %q", u.phoneRouter().CanGoBack(), u.home.x, u.home.sub)
	}
	for _, s := range []string{"全部", "AI 服务", "流媒体", "分组规则"} {
		if !tt.HasText(s) {
			t.Errorf("no %q in the group's place: %q", s, tt.Texts())
		}
	}
	// Another group from the strip, in place.
	r, ok := tt.Find("流媒体")
	if !ok {
		t.Fatal("no 流媒体 chip")
	}
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	tt.Advance(160 * time.Millisecond)
	tt.Frame()
	shot(t, tt, "phone-routes-swap-mid")
	actPhoneSettle(tt)
	if u.home.sub == "ai" || u.phoneRouter().CanGoBack() {
		t.Errorf("the chip didn't show its group in place: sub %q", u.home.sub)
	}
	// 全部: the list again, going down from the strip.
	r, _ = tt.Find("全部")
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	shot(t, tt, "phone-routes-list-mid")
	actPhoneSettle(tt)
	shot(t, tt, "phone-routes-list")
	if u.home.sub != "" || !tt.HasText("按顺序匹配") {
		t.Errorf("全部 left sub %q", u.home.sub)
	}
	// A group from the list: in place too.
	r, ok = tt.Find("AI 服务")
	if !ok {
		t.Fatalf("no AI 服务 in the list: %q", tt.Texts())
	}
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	shot(t, tt, "phone-routes-group-mid")
	actPhoneSettle(tt)
	if u.home.sub != "ai" || u.phoneRouter().CanGoBack() {
		t.Errorf("a group of the list: sub %q pushed %v", u.home.sub, u.phoneRouter().CanGoBack())
	}
	if !u.phoneTakesBack() {
		t.Error("back has nothing to do")
	}
	// Back goes to the list it came from, then folds the cell.
	if err := tt.Click("返回分组列表"); err != nil {
		t.Fatal(err)
	}
	actPhoneSettle(tt)
	if u.home.x != "routes" || u.home.sub != "" || !tt.HasText("按顺序匹配") {
		t.Errorf("back from a group of the list: x %q sub %q", u.home.x, u.home.sub)
	}
	u.phoneEscape()
	actPhoneSettle(tt)
	if u.home.x != "" {
		t.Errorf("back left %q open", u.home.x)
	}
	// From 换节点, back goes to the controls at once.
	u.phoneOpenCell("routes", "ai")
	actPhoneSettle(tt)
	if !tt.HasText("返回主控") {
		t.Errorf("换节点's group has no back to the controls: %q", tt.Texts())
	}
	u.phoneEscape()
	actPhoneSettle(tt)
	if u.home.x != "" {
		t.Errorf("back from 换节点's group left %q open", u.home.x)
	}

	// 谁在用: an app's row opens in place.
	app := u.tick.Apps[0]
	u.phoneExpand("apps")
	actPhoneSettle(tt)
	r, ok = tt.Find(app.App)
	if !ok {
		t.Fatalf("no %q in 谁在用: %q", app.App, tt.Texts())
	}
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	actPhoneSettle(tt)
	shot(t, tt, "phone-apps-row")
	if u.phone.row != "app:"+app.App || u.page != "home" || u.phoneRouter().CanGoBack() || !tt.HasText("最忙的去处") {
		t.Errorf("app row: %q page %q", u.phone.row, u.page)
	}
	u.phoneFold()
	actPhoneSettle(tt)

	// 刚刚: an event's row, and its group opening 分组策略 on it.
	evs := u.events()
	u.phoneExpand("events")
	actPhoneSettle(tt)
	r, ok = tt.Find(evs[0].Text)
	if !ok {
		t.Fatalf("no %q in 刚刚: %q", evs[0].Text, tt.Texts())
	}
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	actPhoneSettle(tt)
	shot(t, tt, "phone-events-row")
	if !tt.HasText("结果") || u.phoneRouter().CanGoBack() {
		t.Errorf("event row not open: %q", u.phone.row)
	}
	if rv := u.route(evs[0].Route); rv.ID != "" {
		g, ok := tt.Find("路由组")
		if !ok {
			t.Fatal("no group in the event's row")
		}
		tt.ClickAt(g.X+100, g.Y+g.H/2)
		actPhoneSettle(tt)
		if u.home.x != "routes" || u.home.sub != rv.ID {
			t.Errorf("the event's group: x %q sub %q", u.home.x, u.home.sub)
		}
	}
}

// TestPhoneMapGrows: the map opens on a phone as on the desktop: its pane
// grows from the board's height to the page's, through the heights between,
// and 明细 fades in after it; folded, it shrinks back the same way.
func TestPhoneMapGrows(t *testing.T) {
	u := fixtureUI()
	tt := ui.NewTester(u.view, 390, 800)
	tt.SetInsets(32, 0, 16, 0)
	actPhoneSettle(tt)
	from := u.home.ana.paneH
	if from <= 0 {
		t.Fatalf("no map pane on the board: %v", from)
	}
	u.phoneExpand("map")
	var hs []float32
	for i := range 30 {
		tt.Frame()
		hs = append(hs, u.home.ana.paneH)
		if i == 4 || i == 10 {
			shot(t, tt, fmt.Sprintf("phone-map-grow-%02d", i))
		}
		tt.Advance(16 * time.Millisecond)
	}
	to := hs[len(hs)-1]
	if to <= from {
		t.Fatalf("pane didn't grow: %v → %v", from, to)
	}
	between := 0
	for _, h := range hs {
		if h > from+2 && h < to-2 {
			between++
		}
	}
	if between < 3 {
		t.Fatalf("pane jumped rather than grew: %v", hs)
	}
	shot(t, tt, "phone-map-open")
	// Back folds it: it shrinks from the page's height.
	u.phoneFold()
	tt.Frame()
	tt.Advance(16 * time.Millisecond)
	tt.Frame()
	if h := u.home.ana.paneH; h < from+20 {
		t.Fatalf("folding, the pane is %v at once (board %v, page %v)", h, from, to)
	}
	actPhoneSettle(tt)
}

// TestPhoneModeChip: the mode is a chip on the controls' first line; a
// press opens the three modes, each with what it does.
func TestPhoneModeChip(t *testing.T) {
	u := fixtureUI()
	u.snap.Mode = "rule"
	tt := ui.NewTester(u.view, 390, 800)
	tt.SetInsets(32, 0, 16, 0)
	actPhoneSettle(tt)
	r, ok := tt.Find("规则")
	if !ok {
		t.Fatalf("no mode chip: %q", tt.Texts())
	}
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	actPhoneSettle(tt)
	if !u.phone.modePick {
		t.Fatal("a press on the chip didn't open the modes")
	}
	shot(t, tt, "phone-mode-sheet")
	for _, m := range []string{"rule", "global", "direct"} {
		if !tt.HasText(panelModeWord(m)) || !tt.HasText(u.modeNoteNow(m)) {
			t.Errorf("the sheet lacks %s or what it does: %q", m, tt.Texts())
		}
	}
}
