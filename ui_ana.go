package main

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// anaCell is 分析: the map of where traffic goes, with how much of it goes
// now over it. Expanded, the map takes the top of the cell and the
// traffic under it: the last 90 seconds, then what a range of time carried
// by route, by exit and by site. The map's pane is one element in every
// view, so it grows and shrinks with the cell rather than being drawn anew.
func (u *UI) anaCell(c *ui.Context, p *pal, v string, box ui.Rect) ui.Element {
	if !onPhone(c) {
		return ui.Column(c.Key("ana")).Fill().Children(func() {
			ui.Box(c.Key("map-pane")).Fill().Children(func() { u.mapCell(c, p, v, box) })
		})
	}
	// A phone's board keeps the map and 明细 together in this cell.
	if v == "expanded" {
		return u.anaPhone(c, p, box)
	}
	mh := box.H
	if v == "expanded" {
		mh = max(min(box.H, 300), box.H*.7)
	}
	return ui.Column(c.Key("ana")).Fill().Children(func() {
		pane := ui.Box(c.Key("map-pane")).Shrink(0)
		// Folding back from the phone's page, a pane of its own: it
		// shrinks from the height it had there (phonePaneH).
		pane.Height(u.phonePaneH(pane, v, mh))
		pane.Children(func() { u.mapCell(c, p, v, ui.Rect{X: box.X, Y: box.Y, W: box.W, H: mh}) })
		if v != "expanded" {
			return
		}
		ui.Box(c).Height(1).Shrink(0).Background(p.hair)
		in := ui.Scroll(c.Key("ana-detail")).Grow(1).Padding(14, 26, 22, 26)
		open := motion
		open.Delay = 110 * time.Millisecond
		q := in.AnimateTo("open", 1, open)
		in.Opacity(q).Children(func() {
			u.speedDetail(c, p)
			u.anaDetail(c, p, box.W-52)
		})
	})
}

// anaPhone is the expanded 分析 at a phone's width: one page that
// scrolls, the map over the traffic and 明细, each a column of its own.
//
// It opens as the desktop's does: the map grows from the height it had on
// the board, laid out at its final size, and 明细 fades in under it a
// moment later.
func (u *UI) anaPhone(c *ui.Context, p *pal, box ui.Rect) ui.Element {
	mh := min(max(box.H*.42, 220), 340)
	return ui.Scroll(c.Key("ana")).Fill().Children(func() {
		ui.Column(c).Children(func() {
			pane := ui.Box(c.Key("map-pane")).Shrink(0).Clip()
			pane.Height(u.phonePaneH(pane, "expanded", mh)).
				Children(func() { u.mapCell(c, p, "expanded", ui.Rect{X: box.X, Y: box.Y, W: box.W, H: mh}) })
			ui.Box(c).Height(1).Shrink(0).Background(p.hair)
			// Last in the column, so its fade covers nothing after it.
			in := ui.Column(c.Key("ana-detail")).Shrink(0).Padding(14, anaPhonePad, 22, anaPhonePad)
			open := motion
			open.Delay = 110 * time.Millisecond
			if u.home.ana.fresh {
				in.Jump("open", 0)
			}
			in.Opacity(in.AnimateTo("open", 1, open)).Children(func() {
				u.speedDetail(c, p)
				u.anaDetail(c, p, box.W-2*anaPhonePad)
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
func (u *UI) speedDetail(c *ui.Context, p *pal) {
	t := u.tick
	ui.Column(c.Key("speed-detail")).Children(func() {
		u.share(c, speedMatch{}, "speed", func(c *ui.Context) ui.Element { return speedLine(c, p, t) }).Margin(0, 0, 10, 0)
		u.sharedBars(c, p, 110)
		ui.Text(c, i18n.T("最近 90 秒 · 按路由着色", "Last 90 seconds · Colored by route")).FontSize(11).TextColor(p.mute).Margin(6, 0, 0, 0)
	})
}

// anaDetail is 明细: today and this month, the range, and what the range
// carried by route, by exit and by site. w is the room it has.
func (u *UI) anaDetail(c *ui.Context, p *pal, w float32) {
	t := u.tick
	a := &u.home.ana
	sp, ok := u.spentNow()
	phone := onPhone(c)
	if phone {
		// The words over the range: on a phone they don't fit side by side.
		ui.Column(c.Key("ana-head")).Gap(8).Margin(18, 0, 0, 0).Shrink(0).Children(func() {
			kicker(c, p, i18n.T("明细", "Details"))
			ui.Text(c, fmt.Sprintf(i18n.T("今日 ↓ %s ↑ %s · 本月 ↓ %s", "Today ↓ %s ↑ %s · This month ↓ %s"), fmtBytes(t.TodayDown), fmtBytes(t.TodayUp), fmtBytes(t.MonthDown))).
				FontSize(13).FontFeatures("tnum").TextColor(p.ink2)
			if ok && sp.Since.After(time.Now().Add(-sp.Range+time.Minute)) {
				ui.Text(c, fmt.Sprintf(i18n.T("从 %s 开始计", "Counted from %s"), sp.Since.Format("15:04"))).FontSize(12).TextColor(p.mute)
			}
			actSeg(c.Key("ana-range"), p, &a.rng, anaRangeLabels()).AlignSelf(ui.Start)
		})
	} else {
		ui.Row(c.Key("ana-head")).Gap(12).Margin(18, 0, 0, 0).AlignItems(ui.Center).Children(func() {
			ui.Row(c).Gap(10).AlignItems(ui.Baseline).Grow(1).Shrink(1).MinWidth(0).Children(func() {
				kicker(c, p, fmt.Sprintf(i18n.T("明细 · 今日 ↓ %s ↑ %s · 本月 ↓ %s", "Details · Today ↓ %s ↑ %s · This month ↓ %s"), fmtBytes(t.TodayDown), fmtBytes(t.TodayUp), fmtBytes(t.MonthDown))).Shrink(1).MinWidth(0)
				// The ledger lives in memory: a range longer than the app has
				// been counting says where it starts.
				if ok && sp.Since.After(time.Now().Add(-sp.Range+time.Minute)) {
					ui.Text(c, fmt.Sprintf(i18n.T("从 %s 开始计", "Counted from %s"), sp.Since.Format("15:04"))).FontSize(11).TextColor(p.mute).NoWrap().Shrink(0).
						Tooltip(i18n.T("Bowel 启动后才开始按时间记录流量", "Bowel records traffic by time only since it started"))
				}
			})
			actSeg(c.Key("ana-range"), p, &a.rng, anaRangeLabels()).Shrink(0)
		})
	}
	// Side by side they share the width; stacked, each is as tall as it
	// is (a zero basis would fold them over each other in the scroll).
	wide := w >= 720 && !phone
	table := func(key string) ui.Element {
		e := ui.Column(c.Key(key))
		if wide {
			e.Grow(1).Basis(0).MinWidth(0)
		} else if phone {
			e.Shrink(0)
		}
		return e
	}
	byRoute := func() {
		table("ana-routes").Children(func() {
			kicker(c, p, i18n.T("按分组", "By group"))
			u.anaRoutes(c, p, sp)
		})
	}
	byPlace := func() {
		table("ana-places").Children(func() {
			kicker(c, p, i18n.T("按出口", "By exit"))
			u.anaPlaces(c, p)
		})
	}
	if wide {
		ui.Row(c.Key("ana-grid")).Gap(26).Margin(14, 0, 0, 0).AlignItems(ui.Start).Children(func() { byRoute(); byPlace() })
	} else {
		grid := ui.Column(c.Key("ana-grid")).Gap(18).Margin(14, 0, 0, 0)
		if phone {
			grid.Shrink(0)
		}
		grid.Children(func() { byRoute(); byPlace() })
	}
	hosts := ui.Column(c.Key("ana-hosts")).Margin(20, 0, 0, 0)
	if phone {
		hosts.Shrink(0)
	}
	hosts.Children(func() {
		kicker(c, p, i18n.T("流量最多的网站", "Busiest sites"))
		u.anaHostRows(c, p, sp, ok)
	})
}

// anaRow is a line of 明细's tables.
func anaRow(c *ui.Context, p *pal, key string) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Row().Gap(10).AlignItems(ui.Center).BorderWidth(1, 0, 0, 0).BorderColor(p.hair2)
	if onPhone(c) {
		return b.MinHeight(48) // a finger's row, as tall as its lines
	}
	return b.Height(30)
}

func anaNote(c *ui.Context, p *pal, text string) {
	ui.Row(c).Height(30).AlignItems(ui.Center).BorderWidth(1, 0, 0, 0).BorderColor(p.hair2).Margin(6, 0, 0, 0).Children(func() {
		ui.Text(c, text).FontSize(11.5).TextColor(p.mute).MaxLines(1).Ellipsis("…").Shrink(1).MinWidth(0)
	})
}

// anaDelay is a node's delay at the end of a row; "—" without a node.
func anaDelay(c *ui.Context, p *pal, n NodeView, ok bool) {
	switch {
	case !ok:
		ui.Text(c, "—").FontSize(12.5).TextColor(p.mute).MinWidth(48).TextAlign(ui.End).Shrink(0)
	case p.timedOut(n.Delay, n.Tested):
		failTag(c, p, fmtDelay(n), 11)
	default:
		ui.Text(c, fmtDelay(n)).FontSize(12.5).FontWeight(600).FontFeatures("tnum").TextColor(delayColor(p, n.Delay, n.Tested)).
			MinWidth(48).TextAlign(ui.End).NoWrap().Shrink(0)
	}
}

// anaRoutes is 按分组: each route's bytes in the range against the
// busiest's, what it carries now, and its node's delay; 拦截 counts what
// it refused instead. A row opens the route.
func (u *UI) anaRoutes(c *ui.Context, p *pal, sp Spent) {
	var peak int64 = 1
	for _, v := range sp.ByRoute {
		peak = max(peak, v)
	}
	phone := onPhone(c)
	ui.Column(c).Margin(6, 0, 0, 0).Children(func() {
		for _, r := range u.snap.Routes {
			rid := r.ID
			b := anaRow(c, p, "ana-r-"+rid).OnClick(func() { u.home.x, u.home.sub = "routes", rid })
			if !r.Reject {
				b.Tooltip(fmt.Sprintf(i18n.T("约占今日 %d%% · 此刻 ↓ %s", "About %d%% of today · Now ↓ %s"), int(r.Share*100+.5), fmtRate(u.tick.ByRoute[rid])))
			}
			if b.Hovered() {
				b.Background(p.hover)
			}
			if phone {
				// Two lines: the name and what it carried; under them the
				// bar, what it carries now and its node's delay.
				b.Column().AlignItems(ui.Stretch).Gap(6).Padding(8, 0).Justify(ui.Center)
				b.Children(func() { u.anaRoutePhone(c, p, r, sp, peak) })
				continue
			}
			b.Children(func() {
				swatch(c, p.routeColor(rid), 8).Shrink(0)
				ui.Text(c, r.Name).FontSize(12.5).FontWeight(650).TextColor(p.ink).Width(76).Shrink(0).MaxLines(1).Ellipsis("…")
				share := float32(0)
				if !r.Reject {
					share = float32(sp.ByRoute[rid]) / float32(peak) * 100
				}
				ui.Box(c).Grow(1).Shrink(1).MinWidth(24).Height(4).Radius(p.r(2)).Background(p.hair2).Children(func() {
					ui.Box(c).WidthPercent(share).FillHeight().Radius(p.r(2)).Background(p.routeColor(rid))
				})
				val := fmtBytes(sp.ByRoute[rid])
				if r.Reject {
					val = fmt.Sprintf(i18n.T("拦截 %d 次", "Blocked %d×"), sp.Blocked)
				}
				ui.Text(c, val).FontSize(12.5).FontFeatures("tnum").TextColor(p.ink).NoWrap().Shrink(0)
				if !r.Reject {
					ui.Text(c, "↓ "+fmtRate(u.tick.ByRoute[rid])).FontSize(11.5).FontFeatures("tnum").TextColor(p.mute).Width(76).TextAlign(ui.End).NoWrap().Shrink(0)
				}
				n, ok := u.node(r.Node)
				anaDelay(c, p, n, ok && !r.Direct)
			})
		}
	})
}

// anaRoutePhone is a row of 按分组 on a phone, in two lines.
func (u *UI) anaRoutePhone(c *ui.Context, p *pal, r RouteView, sp Spent, peak int64) {
	rid := r.ID
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		swatch(c, p.routeColor(rid), 8).Shrink(0)
		ui.Text(c, r.Name).FontSize(14).FontWeight(650).TextColor(p.ink).Grow(1).Basis(0).MinWidth(0).MaxLines(1).Ellipsis("…")
		val := fmtBytes(sp.ByRoute[rid])
		if r.Reject {
			val = fmt.Sprintf(i18n.T("拦截 %d 次", "Blocked %d×"), sp.Blocked)
		}
		ui.Text(c, val).FontSize(13.5).FontFeatures("tnum").TextColor(p.ink).NoWrap().Shrink(0)
	})
	ui.Row(c).Gap(10).AlignItems(ui.Center).Padding(0, 0, 0, 18).Children(func() {
		share := float32(0)
		if !r.Reject {
			share = float32(sp.ByRoute[rid]) / float32(peak) * 100
		}
		ui.Box(c).Grow(1).Shrink(1).MinWidth(24).Height(4).Radius(p.r(2)).Background(p.hair2).Children(func() {
			ui.Box(c).WidthPercent(share).FillHeight().Radius(p.r(2)).Background(p.routeColor(rid))
		})
		if !r.Reject {
			ui.Text(c, "↓ "+fmtRate(u.tick.ByRoute[rid])).FontSize(12).FontFeatures("tnum").TextColor(p.mute).NoWrap().Shrink(0)
		}
		n, ok := u.node(r.Node)
		anaDelay(c, p, n, ok && !r.Direct)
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
func (u *UI) anaPlaces(c *ui.Context, p *pal) {
	ps := u.exitPlaces()
	if len(ps) == 0 {
		anaNote(c, p, i18n.T("没有经过节点的流量", "No traffic goes through a node"))
		return
	}
	ui.Column(c).Margin(6, 0, 0, 0).Children(func() {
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
			b := anaRow(c, p, "ana-p-"+e.key).OnClick(func() { u.home.x, u.home.sub = "routes", top }).Tooltip(e.node.Display)
			if b.Hovered() {
				b.Background(p.hover)
			}
			b.Children(func() {
				flagBadge(c, p, nodeFlag(e.node), 14)
				ui.Text(c, placeName(e.node)).FontSize(12.5).FontWeight(650).TextColor(p.ink).MaxWidth(110).Shrink(0).MaxLines(1).Ellipsis("…")
				ui.Text(c, strings.Join(names, i18n.T("、", ", "))).FontSize(11.5).TextColor(p.mute).Grow(1).Shrink(1).Basis(0).MinWidth(0).MaxLines(1).Ellipsis("…")
				if hist := e.node.History; len(hist) > 0 {
					hist = hist[max(0, len(hist)-10):]
					stabilityBars(c, p, hist, 3, 12).Shrink(0).Tooltip(fmt.Sprintf(i18n.T("最近 %d 次测速", "Last %d tests"), len(hist)))
				}
				anaDelay(c, p, e.node, true)
			})
		}
	})
}

// anaHostRows is 流量最多的网站: the hosts that took the most in the range,
// with the program and the route.
func (u *UI) anaHostRows(c *ui.Context, p *pal, sp Spent, ok bool) {
	if !ok || len(sp.Hosts) == 0 {
		anaNote(c, p, i18n.T("这段时间没有记录到流量", "No traffic recorded in this range"))
		return
	}
	ui.Column(c).Margin(6, 0, 0, 0).Children(func() {
		phone := onPhone(c)
		for i, h := range sp.Hosts {
			col := p.faint
			where := h.App
			if h.Route != "" {
				col = p.routeColor(h.Route)
				where += " · " + u.route(h.Route).Name
			}
			if phone {
				// Two lines: the site and its bytes; under them who and which route.
				ui.Column(c.Key(i)).Gap(3).Padding(8, 0).MinHeight(52).Justify(ui.Center).BorderWidth(1, 0, 0, 0).BorderColor(p.hair2).Children(func() {
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						swatch(c, col, 8).Shrink(0)
						ui.Text(c, h.Host).FontSize(14).FontWeight(650).TextColor(p.ink).Grow(1).Basis(0).MinWidth(0).MaxLines(1).Ellipsis("…")
						ui.Text(c, fmtBytes(h.Bytes)).FontSize(13.5).FontFeatures("tnum").TextColor(p.ink).NoWrap().Shrink(0)
					})
					ui.Text(c, where).FontSize(12.5).TextColor(p.mute).MaxLines(1).Ellipsis("…").Padding(0, 0, 0, 18)
				})
				continue
			}
			ui.Row(c.Key(i)).Gap(10).Height(30).AlignItems(ui.Center).BorderWidth(1, 0, 0, 0).BorderColor(p.hair2).Children(func() {
				swatch(c, col, 8).Shrink(0)
				ui.Text(c, h.Host).FontSize(12.5).FontWeight(650).TextColor(p.ink).Width(220).Shrink(1).MinWidth(60).MaxLines(1).Ellipsis("…").Tooltip(h.Host)
				ui.Text(c, where).FontSize(11.5).TextColor(p.mute).Grow(1).Shrink(1).Basis(0).MinWidth(0).MaxLines(1).Ellipsis("…")
				ui.Text(c, fmtBytes(h.Bytes)).FontSize(12.5).FontFeatures("tnum").TextColor(p.ink).NoWrap().Shrink(0)
			})
		}
	})
}

// statsTrace, if set, sees where the map's stats readout was laid out.
var statsTrace func(r ui.Rect)

// mapStats is the readout at the map's top right: the live nodes' average
// delay, how many places traffic leaves through, the connections, and the
// dials that failed in the last 10 minutes.
func (u *UI) mapStats(c *ui.Context, p *pal) ui.Element {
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
	stat := func(label, value string, col ui.Color, tip string) {
		e := ui.Column(c).Gap(1).AlignItems(ui.End).Children(func() {
			ui.Text(c, label).FontSize(10.5).TextColor(p.mute).NoWrap()
			ui.Text(c, value).FontSize(15).FontWeight(750).FontFeatures("tnum").TextColor(col).NoWrap()
		})
		if tip != "" {
			e.Tooltip(tip)
		}
	}
	failCol := p.ink
	if u.tick.Failed > 0 {
		failCol = p.signal
	}
	return ui.Row(c.Key("map-stats")).Absolute().Right(20).Top(16).Gap(18).Children(func() {
		stat(i18n.T("平均延迟", "Avg delay"), avg, p.ink, i18n.T("正在用的节点的平均延迟", "Average delay of the nodes in use"))
		stat(i18n.T("出口", "Exits"), itoa(len(ps)), p.ink, i18n.T("流量此刻从几个地方出去", "How many places traffic leaves through now"))
		stat(i18n.T("连接", "Conns"), itoa(u.tick.Active), p.ink, "")
		stat(i18n.T("失败", "Failed"), itoa(u.tick.Failed), failCol, i18n.T("最近 10 分钟连不上的连接", "Connections that failed in the last 10 minutes"))
	})
}
