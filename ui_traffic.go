package main

// 流量 is a cell of its own, under the map: how fast traffic moves now,
// the last 90 seconds by route, and, open, what a range carried by route,
// by exit and by site.

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

func trafficWord() string { return i18n.T("流量", "Traffic") }

// trafficNormal is the board's: the speed and today's and this month's
// totals at the left, the bars beside them.
func (u *UI) trafficNormal(c *ui.Context, p *pal, box ui.Rect) {
	t := u.tick
	kickAt = ui.Point{X: paneX, Y: 14}
	cellNarrow = box.W < 230
	defer func() { cellNarrow = false }()
	if box.W < 480 {
		// Beside 连接, narrow: the speed over the bars, the totals beside it.
		ui.Column(c).Fill().Padding(14, paneX, 12, paneX).Gap(6).Children(func() {
			cellKicker(c, p, "traffic", trafficWord())
			u.share(c, speedMatch{}, "speed", func(c *ui.Context) ui.Element { return speedLine(c, p, t) })
			u.sharedBars(c, p, max(20, box.H-14-12-15-6-30-6-15-6))
			ui.Row(c).Gap(8).Children(func() {
				ui.Text(c, fmt.Sprintf(i18n.T("今日 %s", "Today %s"), fmtBytes(t.TodayDown))).FontSize(11).TextColor(p.mute).NoWrap().Shrink(0)
				ui.Spacer(c)
				ui.Text(c, i18n.T("最近 90 秒 · 颜色 = 路由", "Last 90 seconds · Color = route")).FontSize(11).TextColor(p.mute).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0)
			})
		})
		return
	}
	ui.Row(c).Fill().Padding(14, paneX, 12, paneX).Gap(24).Children(func() {
		ui.Column(c).Gap(6).Shrink(0).Children(func() {
			cellKicker(c, p, "traffic", trafficWord())
			u.share(c, speedMatch{}, "speed", func(c *ui.Context) ui.Element { return speedLine(c, p, t) })
			ui.Spacer(c)
			ui.Text(c, fmt.Sprintf(i18n.T("今日 %s · 本月 %s", "Today %s · This month %s"), fmtBytes(t.TodayDown), fmtBytes(t.MonthDown))).FontSize(11).TextColor(p.mute).NoWrap()
		})
		ui.Column(c).Grow(1).Shrink(1).Basis(0).MinWidth(0).Gap(5).Children(func() {
			u.sharedBars(c, p, max(20, box.H-14-12-5-15))
			ui.Text(c, i18n.T("最近 90 秒 · 颜色 = 路由", "Last 90 seconds · Color = route")).FontSize(11).TextColor(p.mute).NoWrap().AlignSelf(ui.End)
		})
	})
}

// trafficExpanded is the cell open: the speed and the bars, taller, then
// 明细.
func (u *UI) trafficExpanded(c *ui.Context, p *pal, w float32) {
	u.detailHead(c, p, "traffic", trafficWord(), func() { detailTitle(c, p, i18n.T("流量分析", "Traffic analysis")) }, nil)
	in := ui.Scroll(c.Key("ana-detail")).Grow(1).Padding(14, paneX, 22, paneX)
	open := motion
	open.Delay = 110 * time.Millisecond
	q := in.AnimateTo("open", 1, open)
	scrollShares(in.Opacity(q), func() {
		u.speedDetail(c, p)
		u.anaDetail(c, p, w-2*paneX)
	})
}

// trafficCompact is the cell squeezed: the speed, and where there is
// room, the bars.
func (u *UI) trafficCompact(c *ui.Context, p *pal, v string) {
	t := u.tick
	sub := fmt.Sprintf(i18n.T("今日 %s", "Today %s"), fmtBytes(t.TodayDown))
	var list func()
	if v != "strip" && v != "mini" {
		list = func() { u.sharedBars(c, p, 40) }
	}
	u.compact(c, p, v, "traffic", trafficWord(), func(size float32) {
		u.share(c, speedMatch{}, "speed", func(c *ui.Context) ui.Element {
			return disp(ui.Text(c, "↓ "+fmtRate(t.Down)), p).FontSize(size).FontWeight(600).FontFeatures("tnum").TextColor(p.ink).NoWrap()
		})
	}, sub, list)
}
