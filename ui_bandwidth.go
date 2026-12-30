package main

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/speed"
)

// fmtMbps is a download rate as the node list shows it.
func fmtMbps(t *DownloadTest) string {
	switch {
	case t == nil:
		return "—"
	case t.Failed:
		return i18n.T("失败", "Failed")
	case t.Mbps >= 1000:
		return fmt.Sprintf("%.1f Gbps", t.Mbps/1000)
	case t.Mbps < 10:
		return fmt.Sprintf("%.1f Mbps", t.Mbps)
	}
	return fmt.Sprintf("%.0f Mbps", t.Mbps)
}

// downloadCell is a node row's download column: faint while a test runs
// and has nothing yet (testing, a value or a binding).
func downloadCell[V bool | func() bool](p *pal, t *DownloadTest, testing V) {
	col := p.ink2
	if t == nil || t.Failed {
		col = p.mute
	}
	waiting := boolOf(testing)
	cell := ui.Text(fmtMbps(t)).Style(s.FontSize(textMeta), s.FontFeatures("tnum"), s.Width(nodeColW), s.NoShrink(true), s.NoWrap(true), s.TextAlign(s.End), s.TextColor(col),
		s.When(func() bool { return t == nil && waiting() }, s.TextColor(p.mute.Alpha(.5))))
	if t != nil {
		cell.Tooltip(func() string { return fmt.Sprintf(i18n.T("%s测的", "Tested %s"), agoNow(t.At)) })
	}
}

// downloadsAlike says whether the recent download tests came out within a
// fifth of each other: when every node runs about as fast, what holds them
// back is likely the user's own line, not the nodes.
func downloadsAlike(nodes []NodeView) bool {
	var lo, hi float64
	n := 0
	for _, v := range nodes {
		t := v.Download
		if t == nil || t.Failed || t.Mbps <= 0 || uiNow().Sub(t.At) > time.Hour {
			continue
		}
		if n == 0 || t.Mbps < lo {
			lo = t.Mbps
		}
		if t.Mbps > hi {
			hi = t.Mbps
		}
		n++
	}
	return n >= 3 && hi <= lo*1.2
}

// planDownloads makes the plan of a download test of route group rid, of
// nodes, the rows its list shows, for its dialog to ask about: of the few,
// unless all of them are chosen there.
func (u *UI) planDownloads(rid string, nodes []string) {
	h := &u.home
	h.bwAll.Set(0)
	if u.app != nil {
		h.bwPlan = u.app.planBandwidth(rid, nodes)
		return
	}
	// A test's UI: the rows the plan is made from.
	h.bwPlan = bandwidthPlan{Nodes: nodes, Cap: speed.DownloadCap, MaxBytes: int64(len(nodes)) * speed.DownloadCap, URL: settings.Defaults.DownloadURL}
}

// bandwidthDialog asks before a download test of route group rid: which
// nodes, and how much traffic it may use. Nothing is chosen when it ends,
// but by a round of a group that chooses by download speed
// (bandwidthPlan.Round). It is open while h.bwOpen is, for the plan in
// h.bwPlan as it opens.
func (u *UI) bandwidthDialog(p *pal, rid string) {
	h := &u.home
	ui.Dialog(h.bwOpen, func(panel ui.Element) {
		panel.Key("bandwidth-dialog")
		// No taller than the window: the nodes scroll between its title and
		// what the test costs, which stays, as the buttons do.
		size, safe := ui.Current().Size(), ui.Current().SafeArea()
		dialogBox(panel, p, 440, func() {
			u.bandwidthBody(p, rid, h.bwPlan, func() { h.bwOpen.Set(false) })
		}).Style(s.MaxHeight(func() float32 { return max(200, size.Get().Height-safe.Get().Top-safe.Get().Bottom-48-2*space3) }))
	})
}

// bandwidthBody is what bandwidthDialog has for few, the plan it opened
// with, which offers all of the nodes too when there are more; done ends
// it. In a box of a limited height the nodes scroll, and the rest stays.
func (u *UI) bandwidthBody(p *pal, rid string, few bandwidthPlan, done func()) {
	r := u.snap.Peek().route(rid)
	dialogTitle(p, fmt.Sprintf(i18n.T("测%s的下载速度", "Test downloads on %s"), r.Name))
	if len(few.Nodes) == 0 {
		ui.Text(i18n.T("列表里的节点还没有测得通延迟的。先点「全部测速」，再来测下载。", "None of the nodes listed has answered a delay test yet. Click Test all first, then test downloads.")).Style(s.FontSize(textMeta), s.TextColor(p.mute))
		dialogFoot(func() {
			button(p, i18n.T("关闭", "Close"), ctlPlain, ctlM).Key("bw-close").OnClick(done)
		})
		return
	}
	all := u.home.bwAll
	choice := len(few.All) > len(few.Nodes)
	whole := func() bool { return choice && all.Get() == 1 }
	if choice {
		labels := []string{i18n.T("延迟最低的几个", "Lowest delay"), fmt.Sprintf(i18n.T("全部 %d 个", "All %d"), len(few.All))}
		// By a remote too the segments are buttons: actSeg's take Up and Down
		// for themselves, and the focus would never leave them.
		if ui.Untrack(onPhone) || remoteUI() {
			ui.Column().Style(s.NoShrink(true), s.MaxWidth(392)).Children(func() {
				phoneSeg(p, []string{"few", "all"}, labels, func() string {
					if whole() {
						return "all"
					}
					return "few"
				}, func() bool { return false }, func(id string) {
					all.Set(0)
					if id == "all" {
						all.Set(1)
					}
				})
			})
		} else {
			actSeg(p, all, labels).Key("bw-which").Style(s.AlignSelf(s.Start))
		}
	}
	planned := func(whole bool) bandwidthPlan {
		if whole {
			return few.whole()
		}
		return few
	}
	ui.ScrollView().Key("bw-says").Style(s.Gap(space3), s.Shrink(1), s.MinHeight(0)).Children(func() {
		ui.DynamicOn(whole, func(whole bool) { u.bandwidthSays(p, rid, planned(whole), whole) })
	})
	ui.DynamicOn(whole, func(whole bool) { bandwidthCosts(p, planned(whole)) })
	dialogFoot(func() {
		button(p, i18n.T("取消", "Cancel"), ctlPlain, ctlM).Key("bw-cancel").OnClick(done)
		button(p, i18n.T("开始测试", "Start"), ctlPrimary, ctlM).Key("bw-start").OnClick(func() {
			plan := planned(ui.Untrack(whole))
			done()
			startBandwidth(u, rid, plan)
		})
	})
}

// startBandwidth runs plan, as the dialog has it when 开始测试 is pressed: a
// variable, for a test to see which.
var startBandwidth = func(u *UI, rid string, plan bandwidthPlan) {
	u.do(func() error { return u.app.testBandwidth(bg(), rid, plan) })
}

// bandwidthSays is what a download test by plan will do, and the nodes it
// takes: the first of them alone when it takes all (whole).
func (u *UI) bandwidthSays(p *pal, rid string, plan bandwidthPlan, whole bool) {
	secs := int(speed.DownloadTime / time.Second)
	var say string
	switch {
	case plan.Round && whole:
		say = i18n.T("现在就测一轮：经范围里测得通延迟的全部 %d 个节点依次下载测速文件，延迟低的先测，每个最多 %d 秒。测完换到下载最快的节点（正在用的慢不到五分之一就不换），下一轮从测完时算起。以后按时测的每一轮仍然只测延迟最低的几个。", "A round, now: the test file is downloaded through each of the %d nodes in the range that answered a delay test, lowest delay first, for up to %d seconds each. The fastest download is then used (the node in use stays if it came within a fifth of it), and the next round is counted from then. Scheduled rounds still test only the few with the lowest delay.")
	case plan.Round:
		say = i18n.T("现在就测一轮：经下面 %d 个节点依次下载测速文件，每个最多 %d 秒。测完换到下载最快的节点（正在用的慢不到五分之一就不换），下一轮从测完时算起。", "A round, now: the test file is downloaded through each of these %d nodes in turn, for up to %d seconds each. The fastest download is then used (the node in use stays if it came within a fifth of it), and the next round is counted from then.")
	case whole:
		say = i18n.T("经列表里测得通延迟的全部 %d 个节点依次下载测速文件，延迟低的先测，每个最多 %d 秒，比较真实的下载速度。测完不会自动换节点，由你来选。", "The test file is downloaded through each of the %d nodes listed that answered a delay test, lowest delay first, for up to %d seconds each, to compare real download speeds. No node is switched to afterwards: you choose.")
	default:
		say = i18n.T("经下面 %d 个节点依次下载测速文件，每个最多 %d 秒，比较真实的下载速度。测完不会自动换节点，由你来选。", "The test file is downloaded through each of these %d nodes in turn, for up to %d seconds each, to compare real download speeds. No node is switched to afterwards: you choose.")
	}
	ui.Textf(say, len(plan.Nodes), secs).Style(s.FontSize(textMeta), s.TextColor(p.mute))
	rows := plan.Nodes
	if whole { // hundreds, for some: the buttons stay on the screen
		rows = rows[:min(len(rows), bandwidthNodes)]
	}
	ui.Column().Children(func() {
		for _, name := range rows {
			ui.Row().Key(name).Style(s.Gap(10), s.Padding(6, 0), s.Align(s.Center), s.BorderColor(p.hair2), s.BorderWidth(0, 0, 1, 0)).Children(func() {
				n := ui.Untrack(func() NodeView { n, _ := u.node(name); return n })
				shown := ui.Untrack(func() string { return u.nodeDisplay(name) })
				ui.Box().Style(s.Width(22), s.NoShrink(true)).Children(func() { flagBadge(p, nodeFlag(n), 12) })
				ui.Text(shown).Style(s.FontSize(textBody), s.FontWeight(600), s.TextColor(p.ink), s.MaxLines(1), s.Ellipsis("…"), s.Grow(1), s.Shrink(1), s.Basis(0), s.MinWidth(0))
				// The group's node now: it may move while the dialog is open.
				ui.Show(func() bool { return u.route(rid).Node == name }, func() {
					ui.Text(i18n.T("当前", "Current")).Style(s.FontSize(textLabel), s.FontWeight(600), s.TextColor(p.ink2), s.NoWrap(true), s.NoShrink(true))
				})
			})
		}
		if more := len(plan.Nodes) - len(rows); more > 0 {
			ui.Textf(i18n.T("还有 %d 个，按延迟从低到高接着测", "And %d more after these, by delay"), more).Style(s.FontSize(textMeta), s.TextColor(p.ink2), s.Padding(8, 0, 0, 0))
		}
	})
	ui.Textf(i18n.T("测速文件：%s（可以在设置里换）", "Test file: %s (you can change it in Settings)"), plan.URL).Style(s.FontSize(textLabel), s.TextColor(p.mute), s.MaxLines(2), s.Ellipsis("…")).Tooltip(plan.URL)
}

// bandwidthCosts is what a download test by plan may cost: traffic and
// time.
func bandwidthCosts(p *pal, plan bandwidthPlan) {
	ui.Textf(i18n.T("最多会用掉约 %s 流量（每个节点最多 %s）。订阅按流量计费的话请留意；有的服务商不允许测速。", "This uses up to about %s of traffic (%s at most per node). Mind it if your subscription is metered; some providers don't allow speed tests."), fmtBytes(plan.MaxBytes), fmtBytes(plan.Cap)).Style(s.FontSize(textMeta), s.TextColor(p.ink2))
	long := i18n.T("大约要 %s，有节点连不上时会更久。中途可以停止，测完的结果会留下。", "Takes about %s, longer if some nodes don't connect. You can stop it midway: the results so far stay.")
	if plan.Round {
		long = i18n.T("大约要 %s，有节点连不上时会更久。中途可以停止，测完的结果会留下，但不会换节点。", "Takes about %s, longer if some nodes don't connect. You can stop it midway: the results so far stay, and no node is switched to.")
	}
	ui.Textf(long, fmtTakes(plan.takes())).Style(s.FontSize(textMeta), s.TextColor(p.ink2))
}

// fmtTakes is about how long d is, for what hasn't begun: to ten seconds
// under a minute, and to the minute from there, rounded up.
func fmtTakes(d time.Duration) string {
	if d <= 50*time.Second {
		return fmt.Sprintf(i18n.T("%d 秒", "%d seconds"), int((d+10*time.Second-1)/(10*time.Second))*10)
	}
	if n := int((d + time.Minute - 1) / time.Minute); n > 1 {
		return fmt.Sprintf(i18n.T("%d 分钟", "%d minutes"), n)
	}
	return i18n.T("1 分钟", "a minute")
}

// downloadStopBtn stands in 测速's place while a download test of route
// group rid runs: how far it is, and pressed, it stops the test. What it
// says follows the test and the button stays, so that it keeps the focus.
func (u *UI) downloadStopBtn(p *pal, rid string) {
	far := func() string {
		if run := u.route(rid).DownloadRun; run != nil {
			return fmt.Sprintf(" %d/%d", run.Done, run.Total)
		}
		return ""
	}
	stop := i18n.T("停止", "Stop")
	b := ui.ButtonBase().Key("test").Busy(true).
		Label(func() string { return i18n.T("停止下载测速", "Stop the download test") + far() }).
		Tooltip(i18n.T("停止下载测速，测完的结果会留下", "Stop the download test. The results so far stay"))
	col := ctlFrame(b, p, ctlPlain, ctlM)
	b.OnClick(func() {
		if u.app != nil {
			go u.app.stopBandwidth(rid)
		}
	}).Children(func() {
		if ui.Untrack(onPhone) { // beside the search box, there is room for one word
			stopMark(p)
			shimmer(ctlWord(p, func() string { return stop + far() }, col, 500).Style(s.FontFeatures("tnum")), true, p)
			return
		}
		shimmer(ctlWord(p, func() string { return i18n.T("下载测速", "Downloads") + far() }, col, 500).Style(s.FontFeatures("tnum")), true, p)
		stopMark(p)
		ctlWord(p, stop, col, 500)
	})
}

// stopMark is the square of a button that stops what runs.
func stopMark(p *pal) {
	ui.Box().Style(s.Width(8), s.Height(8), s.Radius(p.r(radiusMark)), s.Background(p.signal), s.NoShrink(true))
}

// defaultDownloadEvery is the hours between scheduled download tests when
// a group is first set to choose by download speed.
const defaultDownloadEvery = 12

// downloadSay is the note under a group that chooses by download speed:
// what its last test chose, when the next runs, and what the tests cost.
func (u *UI) downloadSay(r RouteView, q routes.Policy) string {
	runs := 24 / max(1, q.DownloadEvery)
	round := int64(bandwidthNodes+1) * scheduledCap
	cost := fmt.Sprintf(i18n.T("每轮测延迟最低的 %d 个节点（加上正在用的），每个最多 %d MB，每天 %d 轮，最多约 %s/月。", "Each round tests the %d nodes with the lowest delay (and the one in use), %d MB at most each, %d rounds a day: about %s a month at most."),
		bandwidthNodes, scheduledCap>>20, runs, fmtBytes(round*int64(runs)*30))
	var state string
	d := r.Download
	switch {
	case u.pending(bandwidthKey(r.ID)):
		state = i18n.T("正在测这一轮…", "This round is being tested…")
	case d != nil && d.At.IsZero() && d.Stopped:
		state = fmt.Sprintf(i18n.T("第一轮停在了中途，没有选节点，先用延迟最低的，下一轮 %s。", "The first round was stopped and chose no node: the lowest delay is used, next round %s."), d.Next.Local().Format("15:04"))
	case d == nil || d.At.IsZero():
		state = i18n.T("马上测第一轮；测完前先用延迟最低的。", "The first round runs now; until it's done, the lowest delay is used.")
	case d.Node == "":
		state = fmt.Sprintf(i18n.T("%s测的那轮没选出节点（下载都失败了，或者选中的节点后来不通），先用延迟最低的，下一轮 %s。", "The round %s chose no node (every download failed, or the node chosen stopped answering since): the lowest delay is used, next round %s."),
			agoNow(d.At), d.Next.Local().Format("15:04"))
	default:
		state = fmt.Sprintf(i18n.T("%s测的：%s 下载最快（%s），一直用它；不通了先换回延迟最低的，下一轮 %s。", "Tested %s: %s downloaded fastest (%s) and is used; if it stops answering, the lowest delay is used. Next round %s."),
			agoNow(d.At), u.nodeDisplay(d.Node), fmtMbps(&DownloadTest{Mbps: d.Mbps}), d.Next.Local().Format("15:04"))
	}
	return state + cost + i18n.T("按流量计费或不允许测速的服务商请留意。", " Mind it if your subscription is metered or forbids speed tests.")
}
