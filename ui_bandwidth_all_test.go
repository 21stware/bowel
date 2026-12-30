package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/speed"
)

// manyNodes gives u's snapshot n nodes more, and is the plan of a download
// test of all of them: a few, and the rest on demand.
func manyNodes(u *UI, n int, round bool) bandwidthPlan {
	plan := bandwidthPlan{Cap: speed.DownloadCap, URL: "https://speed.cloudflare.com/__down?bytes=50000000", Round: round}
	if round {
		plan.Cap = scheduledCap
	}
	u.editSnap(func(s *Snapshot) {
		s.Nodes = slices.Clone(s.Nodes)
		for i := range n {
			v := s.Nodes[i%5]
			v.Name = fmt.Sprintf("Relay %02d%s%s", i+1, core.NodeSep, v.Provider)
			v.Display = fmt.Sprintf("Relay %02d", i+1)
			v.Download = nil
			s.Nodes = append(s.Nodes, v)
			plan.All = append(plan.All, v.Name)
		}
	})
	plan.Nodes = append(slices.Clone(plan.All[:bandwidthNodes]), plan.All[n-1])
	plan.MaxBytes = int64(len(plan.Nodes)) * plan.Cap
	return plan
}

func runDownloads(u *UI, rid string, done, total int) {
	u.editSnap(func(s *Snapshot) {
		s.Pending = []string{bandwidthKey(rid)}
		s.Routes = slices.Clone(s.Routes)
		for i := range s.Routes {
			if s.Routes[i].ID == rid {
				s.Routes[i].DownloadRun = &DownloadRun{Done: done, Total: total}
			}
		}
	})
}

// whollyOn is the control called name, all of it on a w×h screen.
func whollyOn(t *testing.T, tt *ui.Tester, name string, w, h float32) ui.Rect {
	t.Helper()
	a, ok := tt.AccessNamed(name)
	if !ok {
		t.Fatalf("no %q: %q", name, tt.Texts())
	}
	if b := a.Bounds; b.X < 0 || b.Y < 0 || b.X+b.W > w || b.Y+b.H > h || b.W == 0 {
		t.Errorf("%q at %v is off a %v×%v screen", name, b, w, h)
	}
	return a.Bounds
}

func hasPrefix(tt *ui.Tester, prefix string) bool {
	return slices.ContainsFunc(tt.Texts(), func(s string) bool { return strings.HasPrefix(s, prefix) })
}

// The download test's dialog lets the user take the few or every node, says
// for each how many, how much traffic and how long, and keeps its buttons
// on the screen however many there are (#721).
func TestBandwidthAllChoice(t *testing.T) {
	var started []bandwidthPlan
	was := startBandwidth
	startBandwidth = func(_ *UI, _ string, plan bandwidthPlan) { started = append(started, plan) }
	t.Cleanup(func() { startBandwidth = was })
	for _, c := range []struct {
		name  string
		w, h  float32
		dark  bool
		round bool
		lang  string
	}{
		{"tablet", 1060, 760, false, false, "zh"},
		{"tablet-dark", 1060, 760, true, false, "zh"},
		{"tablet-round", 1060, 760, false, true, "zh"},
		{"tablet-short-en", 960, 540, false, true, "en"},
		{"phone", 360, 640, false, false, "zh"},
		{"phone-dark", 360, 640, true, false, "zh"},
		{"phone-round", 360, 640, false, true, "zh"},
		{"phone-round-en", 360, 640, false, true, "en"},
		{"phone-round-ja", 360, 640, false, true, "ja"},
	} {
		t.Run(c.name, func(t *testing.T) {
			i18n.Set(c.lang)
			t.Cleanup(func() { i18n.Set("zh") })
			if c.w > 500 {
				onTablet(t)
			}
			u := fixtureUI()
			plan := manyNodes(u, 80, c.round)
			tt := ui.NewTesterWith(u.view, c.w, c.h, ui.TesterOptions{Dark: c.dark})
			defer tt.Close()
			if c.w < 500 {
				tt.SetInsets(32, 0, 16, 0)
				phoneSettle(tt)
				u.phoneOpenCell("routes", "media")
			} else {
				u.home.x.Set("routes")
				u.home.sub.Set("media")
			}
			phoneSettle(tt)
			u.home.bwPlan = plan
			u.home.bwOpen.Set(true)
			phoneSettle(tt)
			shot(t, tt, "bandwidth-few-"+c.name)
			start, all, few := i18n.T("开始测试", "Start"), fmt.Sprintf(i18n.T("全部 %d 个", "All %d"), 80), i18n.T("延迟最低的几个", "Lowest delay")
			whollyOn(t, tt, start, c.w, c.h)
			press := func(name string) {
				t.Helper()
				b := whollyOn(t, tt, name, c.w, c.h)
				tt.ClickAt(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
				phoneSettle(tt)
			}
			says := func(which string, want ...string) {
				t.Helper()
				if c.lang != "zh" {
					return
				}
				for _, s := range want {
					if !slices.ContainsFunc(tt.Texts(), func(have string) bool { return strings.Contains(have, s) }) {
						t.Errorf("%s: no %q: %q", which, s, tt.Texts())
					}
				}
			}
			mb := fmtBytes(plan.Cap)
			fewSay := []string{"经下面 6 个节点", "约 " + fmtBytes(6*plan.Cap) + " 流量（每个节点最多 " + mb + "）", "大约要 40 秒", "中途可以停止"}
			says("the few", fewSay...)
			if hasPrefix(tt, "还有") {
				t.Errorf("the few leave some out: %q", tt.Texts())
			}
			press(all)
			shot(t, tt, "bandwidth-all-"+c.name)
			whollyOn(t, tt, start, c.w, c.h)
			whollyOn(t, tt, i18n.T("取消", "Cancel"), c.w, c.h)
			says("all", "全部 80 个节点", "约 "+fmtBytes(80*plan.Cap)+" 流量（每个节点最多 "+mb+"）", "大约要 8 分钟", "还有 75 个")
			press(few)
			says("the few again", fewSay...)
			press(all)
			press(start)
			if len(started) != 1 || !slices.Equal(started[0].Nodes, plan.All) || started[0].Round != c.round {
				t.Errorf("all chosen, started %+v", started)
			}
			if u.home.bwOpen.Peek() {
				t.Error("still open")
			}
			started = nil

			// The next one starts from the few again.
			u.planDownloads("media", plan.Nodes)
			u.home.bwPlan = plan
			u.home.bwOpen.Set(true)
			phoneSettle(tt)
			says("opened again", fewSay...)
			press(start)
			if len(started) != 1 || !slices.Equal(started[0].Nodes, plan.Nodes) {
				t.Errorf("the few chosen, started %+v", started)
			}
			started = nil

			// With no more than the few there is nothing to choose.
			u.home.bwPlan = bandwidthPlan{Nodes: plan.Nodes, MaxBytes: plan.MaxBytes, Cap: plan.Cap, URL: plan.URL, Round: plan.Round}
			u.home.bwOpen.Set(true)
			phoneSettle(tt)
			if _, ok := tt.AccessNamed(few); ok {
				t.Error("a choice of one")
			}
			noUntracked(t, tt)
		})
	}
}

// While a download test runs, 测速's place says how far it is and stops it
// (#721), and stays the same button as it goes on, so that a keyboard's or
// a remote's focus stays on it.
func TestBandwidthRunningStops(t *testing.T) {
	for _, c := range []struct {
		name string
		w, h float32
		dark bool
	}{
		{"tablet", 1060, 760, false},
		{"tablet-dark", 1060, 760, true},
		{"phone", 360, 640, false},
		{"phone-dark", 360, 640, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.w > 500 {
				onTablet(t)
			}
			u := fixtureUI()
			tt := ui.NewTesterWith(u.view, c.w, c.h, ui.TesterOptions{Dark: c.dark})
			defer tt.Close()
			if c.w < 500 {
				tt.SetInsets(32, 0, 16, 0)
				phoneSettle(tt)
				u.phoneOpenCell("routes", "media")
			} else {
				u.home.x.Set("routes")
				u.home.sub.Set("media")
			}
			phoneSettle(tt)
			runDownloads(u, "media", 12, 80)
			phoneSettle(tt)
			shot(t, tt, "bandwidth-running-"+c.name)
			if !slices.ContainsFunc(tt.Texts(), func(s string) bool { return strings.HasSuffix(s, " 12/80") }) || !hasPrefix(tt, "停止") {
				t.Errorf("not said how far, or how to stop: %q", tt.Texts())
			}
			b := whollyOn(t, tt, "停止下载测速 12/80", c.w, c.h)
			if _, ok := tt.AccessByRole(ui.RoleMenuButton, "测速"); ok {
				t.Error("another test is offered beside it")
			}
			runDownloads(u, "media", 13, 80)
			phoneSettle(tt)
			b = whollyOn(t, tt, "停止下载测速 13/80", c.w, c.h)

			stopped := make(chan error, 1)
			u.app = &App{bwRuns: map[string]*bandwidthRun{"media": {done: 13, total: 80, end: func(why error) { stopped <- why }}}}
			tt.ClickAt(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
			tt.Frame()
			select {
			case why := <-stopped:
				if why != bandwidthStopped {
					t.Errorf("ended for %v", why)
				}
			case <-time.After(3 * time.Second):
				t.Error("pressed, it stopped nothing")
			}
			u.app = nil
			u.editSnap(func(s *Snapshot) { s.Pending = nil })
			phoneSettle(tt)
			if _, ok := tt.AccessByRole(ui.RoleMenuButton, "测速"); !ok {
				t.Errorf("no 测速 once it ended: %q", tt.Texts())
			}
			noUntracked(t, tt)
		})
	}
}

// 换节点's drawer, which a computer and a TV open on 总控, asks and stops
// the same way, its buttons on the screen of a TV too; the remote reaches
// the choice, the buttons and the stop, and stays on that as the test goes
// on.
func TestBandwidthAllInDrawer(t *testing.T) {
	var started []bandwidthPlan
	was := startBandwidth
	startBandwidth = func(_ *UI, _ string, plan bandwidthPlan) { started = append(started, plan) }
	t.Cleanup(func() { startBandwidth = was })

	for _, dark := range []bool{false, true} {
		suffix := map[bool]string{false: "", true: "-dark"}[dark]
		u := fixtureUI()
		plan := manyNodes(u, 80, false)
		tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{Dark: dark})
		phoneSettle(tt)
		u.openDrawer("media")
		phoneSettle(tt)
		u.home.bwPlan = plan
		u.drawer.sub.Set("bw")
		phoneSettle(tt)
		if err := tt.Click("全部 80 个"); err != nil {
			t.Fatal(err)
		}
		phoneSettle(tt)
		shot(t, tt, "bandwidth-all-drawer"+suffix)
		whollyOn(t, tt, "开始测试", 1060, 760)
		u.drawer.sub.Set("")
		runDownloads(u, "media", 12, 80)
		phoneSettle(tt)
		shot(t, tt, "bandwidth-running-drawer"+suffix)
		whollyOn(t, tt, "停止下载测速 12/80", 1060, 760)
		noUntracked(t, tt)
		tt.Close()
	}

	u, tt := remoteFixture(t, "home", nil)
	defer tt.Close()
	plan := manyNodes(u, 80, true)
	u.openDrawer("media")
	remoteRun(tt, time.Second)
	u.home.bwPlan = plan
	u.drawer.sub.Set("bw")
	remoteRun(tt, time.Second)
	shot(t, tt, "bandwidth-few-tv")
	remoteTo(t, tt, "全部 80 个")
	remoteKeys(t, tt, "全部 80 个", ui.KeyEnter)
	shot(t, tt, "bandwidth-all-tv")
	whollyOn(t, tt, "取消", 960, 540)
	whollyOn(t, tt, "开始测试", 960, 540)
	if !hasPrefix(tt, "还有 75 个") || !hasPrefix(tt, "大约要 8 分钟") {
		t.Errorf("OK on 全部: %q", tt.Texts())
	}
	remoteTo(t, tt, "开始测试")
	tt.Key(0, ui.KeyEnter)
	remoteRun(tt, 600*time.Millisecond)
	if len(started) != 1 || !slices.Equal(started[0].Nodes, plan.All) {
		t.Fatalf("started %+v", started)
	}
	runDownloads(u, "media", 0, 80)
	remoteRun(tt, 600*time.Millisecond)
	t.Logf("as it starts, the focus is on %q", tvFocused(tt))
	remoteTo(t, tt, "停止下载测速 0/80")
	runDownloads(u, "media", 12, 80)
	remoteRun(tt, 600*time.Millisecond)
	shot(t, tt, "bandwidth-running-tv")
	if on := tvFocused(tt); on != "停止下载测速 12/80" {
		t.Errorf("as the test goes on, the focus is on %q", on)
	}
	stopped := make(chan error, 1)
	u.app = &App{bwRuns: map[string]*bandwidthRun{"media": {end: func(why error) { stopped <- why }}}}
	tt.Key(0, ui.KeyEnter)
	select {
	case <-stopped:
	case <-time.After(3 * time.Second):
		t.Error("OK stopped nothing")
	}
	u.app = nil
}
