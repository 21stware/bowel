package main

// 流量 is a cell of its own, under the map: how fast traffic moves now,
// the last 90 seconds by route, and, open, what a range carried by route,
// by exit and by site.

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

func trafficWord() string { return i18n.T("流量", "Traffic") }

// trafficNormal is the board's: the speed and today's and this month's
// totals at the left, the bars beside them.
func (u *UI) trafficNormal(p *pal, box ui.Rect) {
	t := u.tick
	kickAt = ui.Point{X: paneX, Y: 14}
	cellNarrow = box.W < 230
	defer func() { cellNarrow = false }()
	if box.W < 480 {
		// Beside 连接, narrow: the speed over the bars, the totals beside it.
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(14, paneX, 12, paneX), s.Gap(6)).Children(func() {
			cellKicker(p, "traffic", trafficWord())
			u.share(speedMatch{}, "speed", func() ui.Element { return speedLine(p, t) })
			u.sharedBars(p, max(20, box.H-14-12-15-6-30-6-15-6))
			ui.Row().Style(s.Gap(8)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf(i18n.T("今日 %s", "Today %s"), fmtBytes(t.TodayDown)).Style(s.FontSize(11), s.TextColor(p.mute), s.NoWrap(true), s.NoShrink(true))
				ui.Spacer()
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(i18n.T("最近 90 秒 · 颜色 = 路由", "Last 90 seconds · Color = route")).Style(s.FontSize(11), s.TextColor(p.mute), s.SingleLine(true), s.Ellipsis("…"), s.Shrink(1), s.MinWidth(0))
			})
		})
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(14, paneX, 12, paneX), s.Gap(24)).Children(func() {
		ui.Column().Style(s.Gap(6), s.NoShrink(true)).Children(func() {
			cellKicker(p, "traffic", trafficWord())
			u.share(speedMatch{}, "speed", func() ui.Element { return speedLine(p, t) })
			ui.Spacer()
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf(i18n.T("今日 %s · 本月 %s", "Today %s · This month %s"), fmtBytes(t.TodayDown), fmtBytes(t.MonthDown)).Style(s.FontSize(11), s.TextColor(p.mute), s.NoWrap(true))
		})
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.Basis(0), s.MinWidth(0), s.Gap(5)).Children(func() {
			u.sharedBars(p, max(20, box.H-14-12-5-15))
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("最近 90 秒 · 颜色 = 路由", "Last 90 seconds · Color = route")).Style(s.FontSize(11), s.TextColor(p.mute), s.NoWrap(true), s.AlignSelf(s.End))
		})
	})
}

// trafficExpanded is the cell open: the speed and the bars, taller, then
// 明细.
func (u *UI) trafficExpanded(p *pal, w float32) {
	u.detailHead(p, "traffic", trafficWord(), func() { detailTitle(p, i18n.T("流量分析", "Traffic analysis")) }, nil)
	in := ui.ScrollView().Key("ana-detail").Style(s.Grow(1), s.Padding(14, paneX, 22, paneX))
	open := motion
	open.Delay = 110 * time.Millisecond
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	q := in.AnimateTo("open", 1, open)
	// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
	scrollShares(in.Style(ui.LiveOpacity(q)), func() {
		u.speedDetail(p)
		u.anaDetail(p, w-2*paneX)
	})
}

// trafficCompact is the cell squeezed: the speed, and where there is
// room, the bars.
func (u *UI) trafficCompact(p *pal, v string) {
	t := u.tick
	sub := fmt.Sprintf(i18n.T("今日 %s", "Today %s"), fmtBytes(t.TodayDown))
	var list func()
	if v != "strip" && v != "mini" {
		list = func() { u.sharedBars(p, 40) }
	}
	u.compact(p, v, "traffic", trafficWord(), func(size float32) {
		u.share(speedMatch{}, "speed", func() ui.Element {
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			return disp(ui.Text("↓ "+fmtRate(t.Down)), p).Style(s.FontSize(size), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(p.ink), s.NoWrap(true))
		})
	}, sub, list)
}
