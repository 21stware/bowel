package main

import (
	"fmt"
	"sort"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// anaCell is 分析: the map of where traffic goes, with how much of it goes
// now over it. Expanded, the map takes the top of the cell and the
// traffic under it: the last 90 seconds, then what a range of time carried
// by route, by exit and by site. The map's pane is one element in every
// view, so it grows and shrinks with the cell rather than being drawn anew.
func (u *UI) anaCell(p *pal, v string, box ui.Rect) ui.Element {
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !onPhone() {
		return ui.Column().Key("ana").Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Box().Key("map-pane").Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { u.mapCell(p, v, box) })
		})
	}
	// A phone's board keeps the map and 明细 together in this cell.
	if v == "expanded" {
		return u.anaPhone(p, box)
	}
	mh := box.H
	if v == "expanded" {
		mh = max(min(box.H, 300), box.H*.7)
	}
	return ui.Column().Key("ana").Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		pane := ui.Box().Key("map-pane").Style(s.NoShrink(true))
		// Folding back from the phone's page, a pane of its own: it
		// shrinks from the height it had there (phonePaneH).
		// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
		pane.Height(u.phonePaneH(pane, v, mh))
		pane.Children(func() { u.mapCell(p, v, ui.Rect{X: box.X, Y: box.Y, W: box.W, H: mh}) })
		if v != "expanded" {
			return
		}
		// TODO(mygo 1.0): .Background(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Height(1), s.NoShrink(true), s.Background(p.hair))
		in := ui.ScrollView().Key("ana-detail").Style(s.Grow(1), s.Padding(14, 26, 22, 26))
		open := motion
		open.Delay = 110 * time.Millisecond
		// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
		q := in.AnimateTo("open", 1, open)
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		in.Style(ui.LiveOpacity(q)).Children(func() {
			u.speedDetail(p)
			u.anaDetail(p, box.W-52)
		})
	})
}

// anaPhone is the expanded 分析 at a phone's width: one page that
// scrolls, the map over the traffic and 明细, each a column of its own.
//
// It opens as the desktop's does: the map grows from the height it had on
// the board, laid out at its final size, and 明细 fades in under it a
// moment later.
func (u *UI) anaPhone(p *pal, box ui.Rect) ui.Element {
	mh := min(max(box.H*.42, 220), 340)
	return ui.ScrollView().Key("ana").Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Children(func() {
			pane := ui.Box().Key("map-pane").Style(s.NoShrink(true), s.Overflow(s.Clip))
			// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
			pane.Height(u.phonePaneH(pane, "expanded", mh)).
				Children(func() { u.mapCell(p, "expanded", ui.Rect{X: box.X, Y: box.Y, W: box.W, H: mh}) })
			// TODO(mygo 1.0): .Background(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Height(1), s.NoShrink(true), s.Background(p.hair))
			// Last in the column, so its fade covers nothing after it.
			in := ui.Column().Key("ana-detail").Style(s.NoShrink(true), s.Padding(14, anaPhonePad, 22, anaPhonePad))
			open := motion
			open.Delay = 110 * time.Millisecond
			if u.home.ana.fresh {
				// TODO(mygo 1.0): animations keyed on an element are gone: Jump, Velocity and Settled are methods of the *ui.Animated made once (see docs/ui/migration.md#animation)
				in.Jump("open", 0)
			}
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
			in.Style(ui.LiveOpacity(in.AnimateTo("open", 1, open))).Children(func() {
				u.speedDetail(p)
				u.anaDetail(p, box.W-2*anaPhonePad)
			})
		})
	})
}

// phonePaneH is the height of the map's pane at a phone's width, moving to
// target. The pane is a new element when the view changes (the board's
// column, the expanded page's scroll), so it starts from the height the
// last view's pane had rather than at its target.
func (u *UI) phonePaneH(pane ui.Element, v string, target float32) float32 {
	a := &u.home.ana
	a.fresh = a.paneView != v
	if a.fresh && a.paneH > 0 {
		pane.Jump("h", a.paneH)
	}
	a.paneView = v
	a.paneH = pane.AnimateTo("h", target, motion)
	return a.paneH
}

// anaPhonePad is the phone's margin of 明细.
const anaPhonePad = 16

// anaState is what the expanded 分析 remembers: the range chosen, and what
// the app last said that range carried.
type anaState struct {
	rng   int // an index of anaRanges
	spent Spent
	at    time.Time // when spent was asked for
	// At a phone's width (phonePaneH): the view the map's pane was last
	// drawn in, its height then, and whether this frame is a new view's.
	paneView string
	paneH    float32
	fresh    bool
}

var anaRanges = []time.Duration{time.Minute, 10 * time.Minute, time.Hour, 24 * time.Hour}

func anaRangeLabels() []string {
	return []string{i18n.T("1 分钟", "1 min"), i18n.T("10 分钟", "10 min"), i18n.T("1 小时", "1 hour"), i18n.T("24 小时", "24 hours")}
}

// anaHosts is how many sites 流量最多的网站 lists.
const anaHosts = 8

// spentNow is what the chosen range carried, asked of the app at most once
// a second; ok is false while nothing is known for that range.
func (u *UI) spentNow() (Spent, bool) {
	a := &u.home.ana
	d := anaRanges[a.rng]
	if u.app != nil && (a.spent.Range != d || time.Since(a.at) >= time.Second) {
		a.spent, a.at = u.app.spent(d, anaHosts), time.Now()
	}
	return a.spent, a.spent.Range == d
}

// speedDetail is the top of the open 流量: how fast now, and the
// last 90 seconds by route.
func (u *UI) speedDetail(p *pal) {
	t := u.tick
	ui.Column().Key("speed-detail").Children(func() {
		u.share(speedMatch{}, "speed", func() ui.Element { return speedLine(p, t) }).Style(s.Margin(0, 0, 10, 0))
		u.sharedBars(p, 110)
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(i18n.T("最近 90 秒 · 按路由着色", "Last 90 seconds · Colored by route")).Style(s.FontSize(11), s.TextColor(p.mute), s.Margin(6, 0, 0, 0))
	})
}

// anaDetail is 明细: today and this month, the range, and what the range
// carried by route, by exit and by site. w is the room it has.
func (u *UI) anaDetail(p *pal, w float32) {
	t := u.tick
	a := &u.home.ana
	sp, ok := u.spentNow()
	phone := onPhone()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if phone {
		// The words over the range: on a phone they don't fit side by side.
		ui.Column().Key("ana-head").Style(s.Gap(8), s.Margin(18, 0, 0, 0), s.NoShrink(true)).Children(func() {
			kicker(p, i18n.T("明细", "Details"))
			// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf(i18n.T("今日 ↓ %s ↑ %s · 本月 ↓ %s", "Today ↓ %s ↑ %s · This month ↓ %s"), fmtBytes(t.TodayDown), fmtBytes(t.TodayUp), fmtBytes(t.MonthDown)).
				Style(s.FontSize(13), s.FontFeatures("tnum"), s.TextColor(p.ink2))
			if ok && sp.Since.After(time.Now().Add(-sp.Range+time.Minute)) {
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf(i18n.T("从 %s 开始计", "Counted from %s"), sp.Since.Format("15:04")).Style(s.FontSize(12), s.TextColor(p.mute))
			}
			// TODO(mygo 1.0): actSeg no longer takes a context: give the key to the element it makes with .Key
			actSeg(p, &a.rng, anaRangeLabels()).Style(s.AlignSelf(s.Start))
		})
	} else {
		ui.Row().Key("ana-head").Style(s.Gap(12), s.Margin(18, 0, 0, 0), s.Align(s.Center)).Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Baseline), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
				kicker(p, fmt.Sprintf(i18n.T("明细 · 今日 ↓ %s ↑ %s · 本月 ↓ %s", "Details · Today ↓ %s ↑ %s · This month ↓ %s"), fmtBytes(t.TodayDown), fmtBytes(t.TodayUp), fmtBytes(t.MonthDown))).Style(s.Shrink(1), s.MinWidth(0))
				// The ledger lives in memory: a range longer than the app has
				// been counting says where it starts.
				if ok && sp.Since.After(time.Now().Add(-sp.Range+time.Minute)) {
					// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf(i18n.T("从 %s 开始计", "Counted from %s"), sp.Since.Format("15:04")).Style(s.FontSize(11), s.TextColor(p.mute), s.NoWrap(true), s.NoShrink(true)).
						Tooltip(i18n.T("Bowel 启动后才开始按时间记录流量", "Bowel records traffic by time only since it started"))
				}
			})
			// TODO(mygo 1.0): actSeg no longer takes a context: give the key to the element it makes with .Key
			actSeg(p, &a.rng, anaRangeLabels()).Style(s.NoShrink(true))
		})
	}
	// Side by side they share the width; stacked, each is as tall as it
	// is (a zero basis would fold them over each other in the scroll).
	wide := w >= 720 && !phone
	table := func(key string) ui.Element {
		e := ui.Column().Key(key)
		if wide {
			// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Basis is an attribute now: put s.Basis(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
			e.Grow(1).Basis(0).MinWidth(0)
		} else if phone {
			// TODO(mygo 1.0): .Shrink is an attribute now: put s.Shrink(…) in the element's Style, given a signal or a function of the state
			e.Shrink(0)
		}
		return e
	}
	byRoute := func() {
		table("ana-routes").Children(func() {
			kicker(p, i18n.T("按分组", "By group"))
			u.anaRoutes(p, sp)
		})
	}
	byPlace := func() {
		table("ana-places").Children(func() {
			kicker(p, i18n.T("按出口", "By exit"))
			u.anaPlaces(p)
		})
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if wide {
		ui.Row().Key("ana-grid").Style(s.Gap(26), s.Margin(14, 0, 0, 0), s.Align(s.Start)).Children(func() { byRoute(); byPlace() })
	} else {
		grid := ui.Column().Key("ana-grid").Style(s.Gap(18), s.Margin(14, 0, 0, 0))
		if phone {
			// TODO(mygo 1.0): .Shrink is an attribute now: put s.Shrink(…) in the element's Style, given a signal or a function of the state
			grid.Shrink(0)
		}
		grid.Children(func() { byRoute(); byPlace() })
	}
	hosts := ui.Column().Key("ana-hosts").Style(s.Margin(20, 0, 0, 0))
	if phone {
		// TODO(mygo 1.0): .Shrink is an attribute now: put s.Shrink(…) in the element's Style, given a signal or a function of the state
		hosts.Shrink(0)
	}
	hosts.Children(func() {
		kicker(p, i18n.T("流量最多的网站", "Busiest sites"))
		u.anaHostRows(p, sp, ok)
	})
}

// anaRow is a line of 明细's tables.
func anaRow(p *pal, key string) ui.Element {
	// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key(key).Style(s.Direction(s.Horizontal), s.Gap(10), s.Align(s.Center), s.BorderColor(p.hair2), s.BorderWidth(1, 0, 0, 0))
	if onPhone() {
		// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
		return b.MinHeight(48) // a finger's row, as tall as its lines
	}
	// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
	return b.Height(30)
}

func anaNote(p *pal, text string) {
	// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Height(30), s.Align(s.Center), s.BorderColor(p.hair2), s.Margin(6, 0, 0, 0), s.BorderWidth(1, 0, 0, 0)).Children(func() {
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(text).Style(s.FontSize(11.5), s.TextColor(p.mute), s.MaxLines(1), s.Ellipsis("…"), s.Shrink(1), s.MinWidth(0))
	})
}

// anaDelay is a node's delay at the end of a row; "—" without a node.
func anaDelay(p *pal, n NodeView, ok bool) {
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case !ok:
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("—").Style(s.FontSize(12.5), s.TextColor(p.mute), s.MinWidth(48), s.TextAlign(s.End), s.NoShrink(true))
	case p.timedOut(n.Delay, n.Tested):
		failTag(p, fmtDelay(n), 11)
	default:
		// TODO(mygo 1.0): .TextColor(delayColor(p, n.Delay, n.Tested)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(fmtDelay(n)).Style(s.FontSize(12.5), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(delayColor(p, n.Delay, n.Tested)), s.MinWidth(48), s.TextAlign(s.End), s.NoWrap(true), s.NoShrink(true))
	}
}

// anaRoutes is 按分组: each route's bytes in the range against the
// busiest's, what it carries now, and its node's delay; 拦截 counts what
// it refused instead. A row opens the route.
func (u *UI) anaRoutes(p *pal, sp Spent) {
	var peak int64 = 1
	for _, v := range sp.ByRoute {
		peak = max(peak, v)
	}
	phone := onPhone()
	ui.Column().Style(s.Margin(6, 0, 0, 0)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, r := range u.snap.Routes {
			rid := r.ID
			b := anaRow(p, "ana-r-"+rid).OnClick(func() { u.home.x, u.home.sub = "routes", rid })
			if !r.Reject {
				b.Tooltip(fmt.Sprintf(i18n.T("约占今日 %d%% · 此刻 ↓ %s", "About %d%% of today · Now ↓ %s"), int(r.Share*100+.5), fmtRate(u.tick.ByRoute[rid])))
			}
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if b.Hovered() {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				b.Background(p.hover)
			}
			if phone {
				// Two lines: the name and what it carried; under them the
				// bar, what it carries now and its node's delay.
				// TODO(mygo 1.0): .Justify is an attribute now: put s.Justify(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .AlignItems is an attribute now: put s.AlignItems(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Column is an attribute now: put s.Column(…) in the element's Style, given a signal or a function of the state
				b.Column().AlignItems(s.Stretch).Gap(6).Padding(8, 0).Justify(s.Center)
				b.Children(func() { u.anaRoutePhone(p, r, sp, peak) })
				continue
			}
			b.Children(func() {
				swatch(p.routeColor(rid), 8).Style(s.NoShrink(true))
				// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				cellClip(ui.Text(r.Name).Style(s.FontSize(12.5), s.FontWeight(650), s.TextColor(p.ink), s.Width(76), s.NoShrink(true)), r.Name)
				share := float32(0)
				if !r.Reject {
					share = float32(sp.ByRoute[rid]) / float32(peak) * 100
				}
				// TODO(mygo 1.0): .Radius(p.r(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Grow(1), s.Shrink(1), s.MinWidth(24), s.Height(4), s.Radius(p.r(2)), s.Background(p.hair2)).Children(func() {
					// TODO(mygo 1.0): .Radius(p.r(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(p.routeColor(rid)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(s.Width(s.Percent(share)), s.Height(s.Fill), s.Radius(p.r(2)), s.Background(p.routeColor(rid)))
				})
				val := fmtBytes(sp.ByRoute[rid])
				if r.Reject {
					val = fmt.Sprintf(i18n.T("拦截 %d 次", "Blocked %d×"), sp.Blocked)
				}
				// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(val).Style(s.FontSize(12.5), s.FontFeatures("tnum"), s.TextColor(p.ink), s.NoWrap(true), s.NoShrink(true))
				if r.Reject {
					ui.Box().Style(s.Width(76), s.NoShrink(true)) // no rate: its count stays in the bytes' column
				} else {
					cellNum("↓ "+fmtRate(u.tick.ByRoute[rid]), 11.5, p.mute).Style(s.Width(76), s.NoShrink(true))
				}
				n, ok := u.node(r.Node)
				anaDelay(p, n, ok && !r.Direct)
			})
		}
	})
}

// anaRoutePhone is a row of 按分组 on a phone, in two lines.
func (u *UI) anaRoutePhone(p *pal, r RouteView, sp Spent, peak int64) {
	rid := r.ID
	ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
		swatch(p.routeColor(rid), 8).Style(s.NoShrink(true))
		// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(r.Name).Style(s.FontSize(14), s.FontWeight(650), s.TextColor(p.ink), s.Grow(1), s.Basis(0), s.MinWidth(0), s.MaxLines(1), s.Ellipsis("…"))
		val := fmtBytes(sp.ByRoute[rid])
		if r.Reject {
			val = fmt.Sprintf(i18n.T("拦截 %d 次", "Blocked %d×"), sp.Blocked)
		}
		// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(val).Style(s.FontSize(13.5), s.FontFeatures("tnum"), s.TextColor(p.ink), s.NoWrap(true), s.NoShrink(true))
	})
	ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Padding(0, 0, 0, 18)).Children(func() {
		share := float32(0)
		if !r.Reject {
			share = float32(sp.ByRoute[rid]) / float32(peak) * 100
		}
		// TODO(mygo 1.0): .Radius(p.r(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Grow(1), s.Shrink(1), s.MinWidth(24), s.Height(4), s.Radius(p.r(2)), s.Background(p.hair2)).Children(func() {
			// TODO(mygo 1.0): .Radius(p.r(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(p.routeColor(rid)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(s.Percent(share)), s.Height(s.Fill), s.Radius(p.r(2)), s.Background(p.routeColor(rid)))
		})
		if !r.Reject {
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("↓ "+fmtRate(u.tick.ByRoute[rid])).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(p.mute), s.NoWrap(true), s.NoShrink(true))
		}
		n, ok := u.node(r.Node)
		anaDelay(p, n, ok && !r.Direct)
	})
}

// exitPlace is a place traffic leaves through now, with the routes that
// leave there; the busiest route's node speaks for it.
type exitPlace struct {
	key    string
	node   NodeView
	routes []RouteView
	share  float64
}

// exitPlaces are the places the live routes leave through, busiest first:
// by city where it is known, else by node.
func (u *UI) exitPlaces() []exitPlace {
	var out []exitPlace
	at := map[string]int{}
	for _, r := range u.snap.Routes {
		if r.Direct || !u.active(r.ID) {
			continue
		}
		n, ok := u.node(r.Node)
		if !ok {
			continue
		}
		k := "node:" + n.Name
		if n.Where.Place != nil {
			k = n.Where.Place.Country + "/" + n.Where.Place.City
		}
		i, seen := at[k]
		if !seen {
			i = len(out)
			at[k] = i
			out = append(out, exitPlace{key: k, node: n})
		}
		e := &out[i]
		if len(e.routes) == 0 || r.Share > e.share {
			e.node = n
		}
		e.routes = append(e.routes, r)
		e.share = max(e.share, r.Share)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].share > out[j].share })
	return out
}

// anaPlaces is 按出口: each place, the routes that use it, its node's last
// tests and its delay.
func (u *UI) anaPlaces(p *pal) {
	ps := u.exitPlaces()
	if len(ps) == 0 {
		anaNote(p, i18n.T("没有经过节点的流量", "No traffic goes through a node"))
		return
	}
	ui.Column().Style(s.Margin(6, 0, 0, 0)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, e := range ps {
			names := make([]string, len(e.routes))
			for i, r := range e.routes {
				names[i] = r.Name
			}
			top := e.routes[0].ID
			for _, r := range e.routes {
				if r.Share > u.route(top).Share {
					top = r.ID
				}
			}
			b := anaRow(p, "ana-p-"+e.key).OnClick(func() { u.home.x, u.home.sub = "routes", top }).Tooltip(e.node.Display)
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if b.Hovered() {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				b.Background(p.hover)
			}
			b.Children(func() {
				flagBadge(p, nodeFlag(e.node), 14)
				// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				cellClip(ui.Text(placeName(e.node)).Style(s.FontSize(12.5), s.FontWeight(650), s.TextColor(p.ink), s.MaxWidth(110), s.NoShrink(true)), placeName(e.node))
				joined := strings.Join(names, i18n.T("、", ", "))
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				cellClip(ui.Text(joined).Style(s.FontSize(11.5), s.TextColor(p.mute), s.Grow(1), s.Shrink(1), s.Basis(0), s.MinWidth(0)), joined)
				if hist := e.node.History; len(hist) > 0 {
					hist = hist[max(0, len(hist)-10):]
					stabilityBars(p, hist, 3, 12).Style(s.NoShrink(true)).Tooltip(fmt.Sprintf(i18n.T("最近 %d 次测速", "Last %d tests"), len(hist)))
				}
				anaDelay(p, e.node, true)
			})
		}
	})
}

// anaHostRows is 流量最多的网站: the hosts that took the most in the range,
// with the program and the route.
func (u *UI) anaHostRows(p *pal, sp Spent, ok bool) {
	if !ok || len(sp.Hosts) == 0 {
		anaNote(p, i18n.T("这段时间没有记录到流量", "No traffic recorded in this range"))
		return
	}
	ui.Column().Style(s.Margin(6, 0, 0, 0)).Children(func() {
		phone := onPhone()
		for i, h := range sp.Hosts {
			col := p.faint
			where := h.App
			if h.Route != "" {
				col = p.routeColor(h.Route)
				where += " · " + u.route(h.Route).Name
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if phone {
				// Two lines: the site and its bytes; under them who and which route.
				// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Key(i).Style(s.Gap(3), s.Padding(8, 0), s.MinHeight(52), s.Justify(s.Center), s.BorderColor(p.hair2), s.BorderWidth(1, 0, 0, 0)).Children(func() {
					ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
						swatch(col, 8).Style(s.NoShrink(true))
						// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(h.Host).Style(s.FontSize(14), s.FontWeight(650), s.TextColor(p.ink), s.Grow(1), s.Basis(0), s.MinWidth(0), s.MaxLines(1), s.Ellipsis("…"))
						// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(fmtBytes(h.Bytes)).Style(s.FontSize(13.5), s.FontFeatures("tnum"), s.TextColor(p.ink), s.NoWrap(true), s.NoShrink(true))
					})
					// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(where).Style(s.FontSize(12.5), s.TextColor(p.mute), s.MaxLines(1), s.Ellipsis("…"), s.Padding(0, 0, 0, 18))
				})
				continue
			}
			// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Key(i).Style(s.Gap(10), s.Height(30), s.Align(s.Center), s.BorderColor(p.hair2), s.BorderWidth(1, 0, 0, 0)).Children(func() {
				swatch(col, 8).Style(s.NoShrink(true))
				// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				cellClip(ui.Text(h.Host).Style(s.FontSize(12.5), s.FontWeight(650), s.TextColor(p.ink), s.Width(220), s.Shrink(1), s.MinWidth(60)), h.Host)
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				cellClip(ui.Text(where).Style(s.FontSize(11.5), s.TextColor(p.mute), s.Grow(1), s.Shrink(1), s.Basis(0), s.MinWidth(0)), where)
				cellNum(fmtBytes(h.Bytes), 12.5, p.ink).Style(s.NoShrink(true))
			})
		}
	})
}

// statsTrace, if set, sees where the map's stats readout was laid out.
var statsTrace func(r ui.Rect)

// mapStats is the readout at the map's top right: the live nodes' average
// delay, how many places traffic leaves through, the connections, and the
// dials that failed in the last 10 minutes.
func (u *UI) mapStats(p *pal) ui.Element {
	ps := u.exitPlaces()
	sum, n := 0, 0
	for _, e := range ps {
		for _, r := range e.routes {
			if nd, ok := u.node(r.Node); ok && nd.Tested && nd.Delay > 0 {
				sum, n = sum+nd.Delay, n+1
			}
		}
	}
	avg := "—"
	if n > 0 {
		avg = fmt.Sprintf("%d ms", (sum+n/2)/n)
	}
	stat := func(label, value string, col s.Color, tip string) {
		e := ui.Column().Style(s.Gap(1), s.Align(s.End)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(label).Style(s.FontSize(10.5), s.TextColor(p.mute), s.NoWrap(true))
			ui.Text(value).Style(s.FontSize(15), s.FontWeight(750), s.FontFeatures("tnum"), s.TextColor(col), s.NoWrap(true))
		})
		if tip != "" {
			e.Tooltip(tip)
		}
	}
	failCol := p.ink
	if u.tick.Failed > 0 {
		failCol = p.signal
	}
	return ui.Row().Key("map-stats").Style(s.Position(s.Absolute), s.Right(20), s.Top(16), s.Gap(18)).Children(func() {
		stat(i18n.T("平均延迟", "Avg delay"), avg, p.ink, i18n.T("正在用的节点的平均延迟", "Average delay of the nodes in use"))
		stat(i18n.T("出口", "Exits"), itoa(len(ps)), p.ink, i18n.T("流量此刻从几个地方出去", "How many places traffic leaves through now"))
		stat(i18n.T("连接", "Conns"), itoa(u.tick.Active), p.ink, "")
		stat(i18n.T("失败", "Failed"), itoa(u.tick.Failed), failCol, i18n.T("最近 10 分钟连不上的连接", "Connections that failed in the last 10 minutes"))
	})
}
