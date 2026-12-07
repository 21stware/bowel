//go:build mygo0

package main

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// tvFrame draws one more frame of tt and lets what moves settle.
func tvSettle(tt *ui.Tester) {
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
}

// TestTVShellPages: a TV draws its own window, page by page: the pages
// along the top, large cards, and the way to the desktop's page; the
// desktop's window has none of it.
func TestTVShellPages(t *testing.T) {
	u := fixtureUI()
	tt := tvShot(t, u, "tvn-desktop")
	if tt.HasText("全部设置") || tt.HasText("开启接管") || tt.HasText("关闭接管") {
		t.Fatalf("desktop draws the TV's window: %q", tt.Texts())
	}

	asTV(t)
	pages := map[string][]string{
		"home":      {"主页", "分组", "颜色 = 路由", "规则", "全局", "直连"},
		"activity":  {"谁在用", "刚刚", "全部连接与日志"},
		"providers": {"节点来源", "从手机发送链接", "管理提供商"},
		"settings":  {"在手机上设置", "TUN", "共享给局域网", "全部设置"},
	}
	for page, want := range pages {
		u := fixtureUI()
		u.page = page
		tt := tvShot(t, u, "tvn-"+page)
		for _, s := range want {
			if !tt.HasText(s) {
				t.Errorf("%s: no %q in %q", page, s, tt.Texts())
			}
		}
		if tt.HasText("拖动调整顺序") {
			t.Errorf("%s: a desktop tooltip", page)
		}
	}
}

// TestTVShellPicker: OK on a group's card opens its nodes over the page,
// and back closes them, the focus back on the card.
func TestTVShellPicker(t *testing.T) {
	asTV(t)
	u := fixtureUI()
	tt := tvShot(t, u, "tvn-home")
	var r RouteView
	for _, g := range u.phoneGroupsShown() {
		if u.tvCanPick(g) && !g.Direct {
			r = g
			break
		}
	}
	// The card, by its label: the name alone is also the legend's.
	label := r.Name
	for _, s := range tt.Texts() {
		if strings.HasPrefix(s, r.Name+" · ") {
			label = s
			break
		}
	}
	rect, ok := tt.Find(label)
	if !ok {
		t.Fatalf("no card for %s: %q", r.Name, tt.Texts())
	}
	tt.ClickAt(rect.X+rect.W/2, rect.Y+rect.H/2)
	tvSettle(tt)
	shot(t, tt, "tvn-picker")
	if u.tvs().pick != r.ID || !tt.HasText("自动最快") || !tt.HasText("按返回键关闭") {
		t.Fatalf("picker not open for %s (%q): %q", r.ID, u.tvs().pick, tt.Texts())
	}
	if !u.tvTakesBack() {
		t.Fatal("back not taken with the list open")
	}
	u.tvBack()
	tvSettle(tt)
	if u.tvs().pick != "" || tt.HasText("按返回键关闭") {
		t.Fatalf("back left the list open: %q", tt.Texts())
	}
	if u.tvTakesBack() {
		t.Error("back taken on 主页: it is the system's")
	}
}

// tvWalk presses keys on tt, letting each settle, and returns the name of
// what has the focus after each.
func tvWalk(tt *ui.Tester, keys ...ui.Key) []string {
	var out []string
	for _, k := range keys {
		tt.Key(0, k)
		tt.Advance(300 * time.Millisecond)
		out = append(out, tvFocused(tt))
	}
	return out
}

// TestTVShellRemote walks the TV's home with the remote alone: shown, the
// focus is on the takeover; down goes row by row (the modes, the groups'
// two rows), up comes back the same way to the pages along the top, and
// left and right stay in a row.
func TestTVShellRemote(t *testing.T) {
	asTV(t)
	// TODO(mygo 1.0): ui.SpatialFocus is not in 1.0: see docs/ui/migration.md
	ui.SpatialFocus = true
	t.Cleanup(func() { ui.SpatialFocus = false })
	u := fixtureUI()
	tt := ui.NewTester(u.view, 960, 540)
	tt.Advance(time.Second)
	if got := tvFocused(tt); !strings.HasPrefix(got, "关闭接管") {
		t.Fatalf("shown with the focus on %q, want the takeover", got)
	}
	got := tvWalk(tt, ui.KeyDown, ui.KeyRight, ui.KeyRight, ui.KeyLeft, ui.KeyLeft)
	want := []string{"规则", "全局", "直连", "全局", "规则"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("modes: step %d on %q, want %q (%q)", i, got[i], want[i], got)
		}
	}
	got = tvWalk(tt, ui.KeyDown, ui.KeyDown, ui.KeyUp, ui.KeyUp, ui.KeyUp, ui.KeyUp)
	for i, pre := range []string{"拦截", "直连 ·", "拦截", "规则", "关闭接管", "主页"} {
		if !strings.HasPrefix(got[i], pre) {
			t.Fatalf("rows: step %d on %q, want %q… (%q)", i, got[i], pre, got)
		}
	}
	got = tvWalk(tt, ui.KeyRight, ui.KeyRight, ui.KeyEnter)
	if got[2] != "提供商" || u.page != "providers" {
		t.Fatalf("pages: %q, on %q", got, u.page)
	}
	if !u.tvTakesBack() {
		t.Fatal("back not taken on 提供商")
	}
	u.tvBack()
	tt.Advance(300 * time.Millisecond)
	if u.page != "home" {
		t.Fatalf("back from 提供商 to %q", u.page)
	}
}

// TestTVShellPickByRemote: OK on a group's card opens its nodes with the
// focus on the one in use; down and OK uses another; back closes the
// list with the focus on the card again.
func TestTVShellPickByRemote(t *testing.T) {
	asTV(t)
	// TODO(mygo 1.0): ui.SpatialFocus is not in 1.0: see docs/ui/migration.md
	ui.SpatialFocus = true
	t.Cleanup(func() { ui.SpatialFocus = false })
	u := fixtureUI()
	tt := ui.NewTester(u.view, 960, 540)
	tt.Advance(time.Second)
	got := tvWalk(tt, ui.KeyDown, ui.KeyDown, ui.KeyRight, ui.KeyEnter)
	if !strings.HasPrefix(got[2], "AI 服务") || u.tvs().pick == "" {
		t.Fatalf("no list opened: %q, pick %q", got, u.tvs().pick)
	}
	r := u.route(u.tvs().pick)
	n, _ := u.node(r.Node)
	if got[3] != n.Display {
		t.Fatalf("list opened with the focus on %q, want %q, in use", got[3], n.Display)
	}
	// Up from the list lands on the way it chooses now, wherever the
	// arrow would have gone.
	want := ""
	for _, t := range policyTypes() {
		if q := u.policy(r.ID); t[0] == q.Mode && !q.Direct {
			want = t[1]
		}
	}
	labels := map[string]bool{}
	for _, t := range policyTypes() {
		labels[t[1]] = true
	}
	up := ""
	for i := 0; i < 20 && !labels[up]; i++ {
		up = tvWalk(tt, ui.KeyUp)[0]
	}
	if want == "" || up != want {
		t.Fatalf("up from the list on %q, want %q", up, want)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(300 * time.Millisecond)
	if u.tvs().pick != "" || !strings.HasPrefix(tvFocused(tt), "AI 服务") {
		t.Fatalf("back: pick %q, focus on %q", u.tvs().pick, tvFocused(tt))
	}
}

// TestTVShellLook takes the TV's window as a TV shows it, dark and with
// the remote's focus, at each stop of a walk: only with MOHO_SHOTS.
func TestTVShellLook(t *testing.T) {
	if os.Getenv("MOHO_SHOTS") == "" {
		t.Skip()
	}
	asTV(t)
	// TODO(mygo 1.0): ui.SpatialFocus is not in 1.0: see docs/ui/migration.md
	ui.SpatialFocus = true
	t.Cleanup(func() { ui.SpatialFocus = false })
	for _, dark := range []bool{true, false} {
		name := map[bool]string{true: "dark", false: "light"}[dark]
		u := fixtureUI()
		tt := ui.NewTesterWith(u.view, 960, 540, ui.TesterOptions{Dark: dark})
		tt.Advance(time.Second)
		look := func(stop string, keys ...ui.Key) {
			tvWalk(tt, keys...)
			tt.Advance(400 * time.Millisecond)
			tt.Frame()
			shot(t, tt, "look-"+name+"-"+stop)
		}
		look("1-hero")
		look("2-numbers", ui.KeyRight)
		look("3-mode", ui.KeyDown)
		look("4-group", ui.KeyDown, ui.KeyRight)
		look("5-picker", ui.KeyEnter)
		look("6-policy", ui.KeyUp, ui.KeyUp, ui.KeyUp, ui.KeyUp, ui.KeyUp)
		look("7-home-end", ui.KeyEscape, ui.KeyDown, ui.KeyDown, ui.KeyDown)
		for _, pg := range []string{"activity", "providers", "settings"} {
			u.page = pg
			look("8-"+pg, ui.KeyDown)
		}
	}
}

// TestTVShellPhoneCode: OK on 在手机上设置 opens the phone's code with the
// focus on 关闭, in the TV's own dialog; back closes it, with the focus on
// the row again.
func TestTVShellPhoneCode(t *testing.T) {
	asTV(t)
	// TODO(mygo 1.0): ui.SpatialFocus is not in 1.0: see docs/ui/migration.md
	ui.SpatialFocus = true
	t.Cleanup(func() { ui.SpatialFocus = false })
	u := fixtureUI()
	u.page = "settings"
	tt := ui.NewTesterWith(u.view, 960, 540, ui.TesterOptions{Dark: true})
	tt.Advance(time.Second)
	got := tvWalk(tt, ui.KeyDown, ui.KeyEnter)
	tt.Advance(time.Second)
	tt.Frame()
	shot(t, tt, "tvn-phone-code")
	if !u.tv().open || got[1] != i18n.T("关闭", "Close") {
		t.Fatalf("code not open with the focus on 关闭: open %v, %q", u.tv().open, got)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(300 * time.Millisecond)
	if u.tv().open || !strings.HasPrefix(tvFocused(tt), "在手机上设置") {
		t.Fatalf("back: open %v, focus on %q", u.tv().open, tvFocused(tt))
	}
}

// TestTVShellFastKeys: arrows pressed faster than frames come (a TV busy
// starting up) each go where they should: up then right from the
// takeover is 活动, not 主页 again.
func TestTVShellFastKeys(t *testing.T) {
	asTV(t)
	// TODO(mygo 1.0): ui.SpatialFocus is not in 1.0: see docs/ui/migration.md
	ui.SpatialFocus = true
	t.Cleanup(func() { ui.SpatialFocus = false })
	u := fixtureUI()
	tt := ui.NewTester(u.view, 960, 540)
	tt.Advance(time.Second)
	tt.Key(0, ui.KeyUp)
	tt.Key(0, ui.KeyRight)
	tt.Key(0, ui.KeyRight)
	tt.Advance(300 * time.Millisecond)
	if got := tvFocused(tt); got != "提供商" {
		t.Fatalf("up, right, right in one frame: on %q, want 提供商", got)
	}
}

// TestTVShellUpFromHero: one up from the takeover, as the window shows,
// is the pages along the top: the card's lift doesn't make the page
// scroll first.
func TestTVShellUpFromHero(t *testing.T) {
	asTV(t)
	// TODO(mygo 1.0): ui.SpatialFocus is not in 1.0: see docs/ui/migration.md
	ui.SpatialFocus = true
	t.Cleanup(func() { ui.SpatialFocus = false })
	for _, on := range []bool{true, false} {
		u := fixtureUI()
		u.snap.Takeover.On = on
		tt := ui.NewTester(u.view, 960, 540)
		tt.Advance(time.Second)
		if got := tvWalk(tt, ui.KeyUp); got[0] != "主页" {
			t.Fatalf("taken over %v: up from the takeover on %q, want 主页", on, got[0])
		}
	}
}
