package main

// The routes cell expanded: the route groups in the order they match, as a
// narrow list on the left, and the open group's detail beside it, with its
// strategy and its rules on two tabs. prototype/home-v11.html draws it
// (expandedView("routes"), narrowRows, detailHTML, cfgHTML, rulesHTML).

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

// routeListW is the width of the list of groups beside the open group.
const routeListW = 226

// routeNarrowH is a group's row in that list.
const routeNarrowH = 54

// matchOrder is the route groups in the order they are tried, the one for
// what none of them matched (其他流量) apart: it is always tried last.
func (u *UI) matchOrder() (rest []RouteView, other RouteView, hasOther bool) {
	for _, r := range u.snap.Routes {
		if r.ID == routes.Default {
			other, hasOther = r, true
			continue
		}
		rest = append(rest, r)
	}
	if u.snap.Imported == nil {
		// The groups of the settings as shown: one just made is listed
		// before the core has it, and one deleted is gone at once.
		s := u.shownSettings()
		built := routes.Build(s.Routing, s.Rules)
		known := func(id string) bool {
			return slices.ContainsFunc(built, func(g routes.Route) bool { return g.ID == id })
		}
		rest = slices.DeleteFunc(rest, func(r RouteView) bool { return !known(r.ID) })
		for _, g := range built {
			if g.ID != routes.Default && !slices.ContainsFunc(rest, func(r RouteView) bool { return r.ID == g.ID }) {
				rest = append(rest, RouteView{ID: g.ID, Name: routes.Title(g)})
			}
		}
		// In the order of the settings as shown, so that a group moved is
		// in its new place at once.
		order := s.Routing.GroupOrder()
		slices.SortStableFunc(rest, func(a, b RouteView) int {
			return cmp.Compare(slices.Index(order, a.ID), slices.Index(order, b.ID))
		})
	}
	return rest, other, hasOther
}

// openGroup shows group rid's detail in the expanded routes cell.
func (u *UI) openGroup(rid string) {
	h := &u.home
	if h.sub == rid {
		return
	}
	h.sub, h.query, h.region, h.picking = rid, "", "", ""
	u.routes.group, u.routes.svc, u.routes.armed, u.routes.reveal = rid, "", "", ""
	u.routes.nameOf, u.routes.nameErr = "", ""
	u.clearRuleDraft()
	u.closeRuleSetImport()
}

func (u *UI) routesExpanded(p *pal, w float32) {
	if onPhone() { // one column: the list, a group's detail a page pushed (ui_phone_routes.go)
		u.routesPhoneList(p)
		return
	}
	h := &u.home
	rest, other, hasOther := u.matchOrder()
	list := slices.Clone(rest)
	if hasOther {
		list = append(list, other)
	}
	// The group open: the one asked for, else the first, so the detail is
	// never empty. h.sub stays as it was until a group is chosen.
	sel := h.sub
	inner := u.innerGroups()
	if _, ok := innerGroup(inner, sel); ok {
		// a group of the imported config that only other groups use
	} else if !slices.ContainsFunc(list, func(r RouteView) bool { return r.ID == sel }) {
		sel = ""
		if len(list) > 0 {
			sel = list[0].ID
		}
	}
	if u.snap.Imported == nil {
		s := u.shownSettings()
		u.routes.order = u.orderOf(s, routes.Build(s.Routing, s.Rules)) // for 开发者网络 and the hidden rules
	}
	ui.Row().Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Align(style.Stretch)).Children(func() {
		// The list is the cell's own paper: a press on it where nothing
		// answers, its head or the space under the groups, puts the cell
		// back, as a press on the hero's head does.
		xl := ui.ButtonBase().Key("xlist")
		lw := float32(routeListW)
		opening := h.listFrom > routeListW
		if opening {
			// Just opened from the board: as wide as the cell was, then
			// narrowing to its column while the detail comes in beside it.
			// TODO(mygo 1.0): animations keyed on an element are gone: Jump, Velocity and Settled are methods of the *ui.Animated made once (see docs/ui/migration.md#animation)
			xl.Jump("w", h.listFrom)
			h.listFrom = 0
		}
		// Done before the rows' copies land, so that they don't chase it.
		narrow := motion
		narrow.Duration = 400 * time.Millisecond
		// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
		lw = xl.AnimateTo("w", routeListW, narrow)
		// What the list has that the board's rows lack waits until the
		// cell is nearly in place and the rows' pieces nearly landed, then
		// comes in from the side it sits on (slideIn): shown at once, it
		// rides up from the bottom with the growing cell.
		if opening {
			xl.Jump("extra", 0)
		}
		h.listIn = xl.AnimateTo("extra", 1, listExtra)
		// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .BorderWidth is an attribute now: put s.BorderWidth(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Shrink is an attribute now: put s.Shrink(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .AlignItems is an attribute now: put s.AlignItems(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Column is an attribute now: put s.Column(…) in the element's Style, given a signal or a function of the state
		xl.Column().AlignItems(style.Stretch).Width(lw).Shrink(0).Background(p.sheet).BorderWidth(0, 1, 0, 0).BorderColor(p.hair).
			Cursor(style.CursorDefault).Role(ui.RoleGroup).Label(i18n.T("分组策略", "Route groups")).OnClick(func() { h.x, h.sub = "", "" }).Children(func() {
			kickAt = ui.Point{X: 18, Y: 16}
			// The title and, at its end, ＋ 新建路由组: the kicker's middle
			// is the button's, 16 DIPs down as kickAt says. Under a config's
			// routing there are no groups to make, and the order is its own.
			// Laid out at the column's width all the way: while the list
			// narrows, only its edge moves, and nothing in it reflows.
			ui.Row().Style(style.Gap(8), style.Height(46), style.Width(routeListW), style.Padding(0, 10, 0, 18), style.Align(style.Center)).Children(func() {
				cellKicker(p, "routes", i18n.T("分组策略", "Route groups"))
				if u.snap.Imported == nil { // how the order works, on the ⓘ
					u.slideIn(infoTip(p, "order-info", i18n.T("从上到下匹配：第一个有规则能认出这个连接的路由组决定它走哪里，规则写得多具体都不改变这个顺序。拖动可以调整顺序。", "Tried from the top down: the first group with a rule that knows a connection decides where it goes, however specific a rule below is. Drag to reorder.")).Style(style.Margin(0, 0, 0, -2)), fromLeft)
				}
				ui.Spacer()
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if u.snap.Imported == nil {
					// TODO(mygo 1.0): quietBtn no longer takes a context: give the key to the element it makes with .Key
					u.slideIn(quietBtn(p, i18n.T("＋ 新建路由组", "＋ New route group")).Style(style.NoShrink(true)).OnClick(u.newGroupHere), fromRight)
				} else {
					// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					u.slideIn(ui.Text(i18n.T("从上往下匹配", "Tried top down")).Style(style.FontSize(11), style.TextColor(p.faint), style.NoWrap(true), style.Margin(0, 8, 0, 0)), fromRight)
				}
			})
			scrollShares(ui.ScrollView().Key("nrows").Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Width(routeListW-1)), func() {
				for _, r := range rest {
					u.narrowRow(p, r, sel)
				}
				if hasOther {
					u.restLine(p, other)
					u.narrowRow(p, other, sel)
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if len(inner) > 0 {
					// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .BorderColor(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					u.slideIn(ui.Text(i18n.T("只被其他组使用的组", "Groups only other groups use")).Style(style.FontSize(11), style.TextColor(p.mute), style.Padding(12, 16, 4, 18), style.BorderColor(p.hair), style.BorderWidth(1, 0, 0, 0)), fromLeft)
					u.slideIn(ui.Column().Style(style.Gap(2), style.Padding(0, 8, 8, 8)), fromLeft).Children(func() {
						for _, g := range inner {
							u.importedItem(p, g, "g:"+g.Name == sel)
						}
					})
				}
			})
		})
		// The detail at its own width all the way, pushed out at the right
		// while the list narrows, and coming in as it does.
		// TODO(mygo 1.0): .Background(p.sheet) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		d := ui.Column().Key("detail").Style(style.Width(max(0, w-routeListW)), style.NoShrink(true), style.Background(p.sheet))
		if opening {
			d.Jump("in", 0)
		}
		in := motion
		in.Delay = 60 * time.Millisecond
		q := d.AnimateTo("in", 1, in)
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		d.Style(ui.LiveOpacity(min(1, q*1.4))).Children(func() {
			u.routesTop(p)
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if g, ok := innerGroup(inner, sel); ok {
				ui.Row().Style(style.NoShrink(true), style.Padding(8, paneX, 0, paneX)).Children(func() {
					ui.Spacer()
					// TODO(mygo 1.0): iconBtn no longer takes a context: give the key to the element it makes with .Key
					iconBtn(p, "×", 18, i18n.T("收起", "Collapse")).Style(style.Margin(0, -10, 0, 0)).OnClick(func() { h.x, h.sub = "", "" })
				})
				ui.ScrollView().Key("inner:"+g.Name).Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Padding(0, paneX, 18, paneX)).Children(func() { u.importedGroupDetail(p, g) })
				return
			}
			if sel != "" {
				u.routeDetail(p, sel, rest, w-routeListW)
			}
		})
	})
}

// quietBtn is a button that is only its label until the pointer is on it.
func quietBtn(p *pal, label string) ui.Element {
	b := ui.ButtonBase().Label(label)
	col := ctlFrame(b, p, ctlQuiet, ctlS)
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	b.Padding(0, 8)
	return b.Children(func() { ctlWord(p, label, col, 500) })
}

// newGroupHere makes a route group and opens it on its rules, its name
// ready to type over, as 路由组's ＋ does.
func (u *UI) newGroupHere() {
	base := i18n.T("新路由组", "New group")
	s := u.shownSettings().Clone()
	id := s.Routing.AddGroup(s.Rules, base)
	u.changeRouting(func(s *settings.Settings) { s.Routing.AddGroup(s.Rules, base) }, nil)
	u.openGroup(id)
	u.home.dtab = "rules"
	u.routes.focusName = true
}

// restLine introduces 其他流量: what is left once the groups above missed.
func (u *UI) restLine(p *pal, other RouteView) {
	text := i18n.T("以上规则都没命中", "None of the rules above matched")
	if other.Share > 0 {
		text = fmt.Sprintf(i18n.T("以上规则都没命中 · 今日还剩 %d%% 的流量", "None of the rules above matched · %d%% of today's traffic is left"), int(other.Share*100+.5))
	}
	// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .BorderColor(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	u.slideIn(ui.Text(text).Style(style.FontSize(11), style.TextColor(p.mute), style.MaxLines(2), style.Padding(9, 16, 5, 18), style.BorderColor(p.hair), style.BorderWidth(1, 0, 0, 0)), fromLeft)
}

// listExtra is how what only 分组策略's list has comes in: after the
// cell's growth has done most of its way (motion is quick at first).
var listExtra = ui.Animation{Duration: 320 * time.Millisecond, Ease: ui.EaseOut, Delay: 220 * time.Millisecond}

const fromLeft, fromRight = -18, 18

// slideIn brings e, a piece of the list the board's rows lack, in from
// the side it sits on, from (DIPs) away, as the list opens.
func (u *UI) slideIn(e ui.Element, from float32) ui.Element {
	q := u.home.listIn
	if q >= 1 {
		return e
	}
	return e.Translate(from*(1-q), 0).Style(ui.LiveOpacity(q))
}

// narrowRow is a group in the list: the grip to drag it by, its color,
// name and exit, and its delay over its rules and share. On a TV, whose
// remote cannot drag it, ↑ and ↓ beside it (tvMoves).
func (u *UI) narrowRow(p *pal, r RouteView, sel string) {
	rid := r.ID
	if !tvMode() || !routes.Movable(rid) || u.snap.Imported != nil {
		u.narrowEntry(p, r, sel)
		return
	}
	ui.Row().Key("tv:"+rid).Style(style.Gap(4), style.Padding(0, 8, 0, 0), style.Align(style.Center)).Children(func() {
		u.narrowEntry(p, r, sel).Style(style.Grow(1), style.Basis(0), style.MinWidth(0))
		// A phone's ↑ and ↓ (routesPhoneRow): 其他流量 stays last.
		order := u.shownSettings().Routing.GroupOrder()
		at := slices.Index(order, rid)
		var up, down func()
		if at > 0 && routes.Movable(order[at-1]) {
			up = func() { u.routesPhoneMoveTo(rid, order[at-1]) }
		}
		if at >= 0 && at < len(order)-1 && routes.Movable(order[at+1]) {
			down = func() { u.routesPhoneMoveTo(rid, order[at+1]) }
		}
		u.tvMoves(p, "group:"+rid, r.Name, up, down)
	})
}

// narrowEntry is narrowRow's own: the row, dragged to reorder.
func (u *UI) narrowEntry(p *pal, r RouteView, sel string) ui.Element {
	rid := r.ID
	on := rid == sel
	b := ui.ButtonBase().Key(rid).Style(style.Direction(style.Horizontal), style.Gap(9), style.Height(routeNarrowH), style.NoShrink(true), style.Padding(0, 14, 0, 18), style.Align(style.Center)).
		Label(r.Name)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if !on && b.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(p.hover)
	}
	if !u.inMode(rid) {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		b.Style(ui.LiveOpacity(.35))
	}
	movable := routes.Movable(rid) && u.snap.Imported == nil
	mark := func() {}
	if movable {
		mark = u.sortsGroup(p, b, rid)
	}
	_, lockSays := lockNow(r)
	n, ok := u.node(r.Node)
	n = n.On(rid)
	hasNode := ok && !r.Direct && r.Broken == ""
	down := lockSays != "" || r.Broken != "" || hasNode && n.Tested && n.Delay <= 0
	b.OnClick(func() { u.openGroup(rid) }).Children(func() {
		if on { // the open group, on the panel's own paper as the list is
			// TODO(mygo 1.0): .Background(p.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			u.slideIn(ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0), style.Background(p.hover), style.ZIndex(-1)).IgnoreInput(true), fromLeft)
		}
		u.shareBox("card:"+rid, rowLine(p))
		mark()
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case down:
			// TODO(mygo 1.0): .Background(p.signal) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			u.slideIn(ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Bottom(0), style.Width(2), style.Background(p.signal)).IgnoreInput(true), fromLeft)
		case on:
			// TODO(mygo 1.0): .Background(p.routeColor(rid)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			u.slideIn(ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Bottom(0), style.Width(2), style.Background(p.routeColor(rid))).IgnoreInput(true), fromLeft)
		}
		// The grip is always there: the rows are what the order is. It is
		// the handle too, the row's left edge up to the swatch.
		if movable {
			u.slideIn(u.groupGrip(p, b, rid, 17), fromLeft)
		}
		u.shareMark(rid, func() ui.Element { return swatch(p.routeColor(rid), 9).Style(style.NoShrink(true)) })
		ui.Column().Style(style.Gap(3), style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
			ui.Row().Style(style.Gap(5), style.Align(style.Center), style.MinWidth(0)).Children(func() {
				u.share(routeNameMatch{rid}, "route:"+rid, func() ui.Element {
					// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					return ui.Text(r.Name).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(p.ink), style.SingleLine(true), style.Shrink(1), style.MinWidth(0)).Tooltip(r.Name)
				})
				if r.Locked {
					lockMark(p, r, 11)
				}
				u.draftMark(p, rid)
			})
			exit := func() ui.Element {
				word, col := u.exitWord(r), p.mute
				if r.Broken != "" && !r.Direct || lockSays != "" {
					col = p.signal
				}
				if hasNode {
					word = n.Display
				}
				text := func() ui.Element {
					// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					return shimmer(ui.Text(word).Style(style.FontSize(11.5), style.TextColor(col), style.SingleLine(true), style.Shrink(1), style.MinWidth(0)).ContentTransition(morphText), u.pending("node:"+rid), p)
				}
				if hasNode {
					return flagged(p, n, 11.5, func() { text() }).Style(style.Shrink(1), style.MinWidth(0))
				}
				return text()
			}
			// 其他流量's too: the board's row has its own, apart from
			// the hero's exit, which is the same node.
			u.share(routeExitMatch(rid), "exit:"+rid, exit)
		})
		ui.Column().Style(style.Width(62), style.NoShrink(true), style.Gap(3), style.Align(style.End)).Children(func() {
			d, col := "—", p.mute
			if hasNode {
				u.see(n.Name, r.Main.URL)
				d, col = fmtDelay(n), delayColor(p, n.Delay, n.Tested)
			}
			delay := func() ui.Element {
				// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
				return ui.Text(d).Style(style.FontSize(12), style.FontFeatures("tnum"), style.TextColor(col), style.NoWrap(true)).Transition(colorsMove)
			}
			// The board's delay flies here, as its node's name does.
			if hasNode && n.Tested && !p.timedOut(n.Delay, n.Tested) {
				u.share(delayMatch{rid}, "delay:"+rid, delay)
			} else {
				u.slideIn(delay(), fromRight)
			}
			share := int(r.Share*100 + .5)
			line := fmt.Sprintf("%d%%", share)
			if rid != routes.Default {
				line = fmt.Sprintf(i18n.T("%d 条 · %d%%", "%d · %d%%"), r.Rules, share)
			}
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			u.slideIn(ui.Text(line).Style(style.FontSize(10.5), style.FontFeatures("tnum"), style.TextColor(p.faint), style.NoWrap(true)), fromRight).
				Tooltip(fmt.Sprintf(i18n.T("%d 条规则 · 约占今日 %d%% 的流量", "%d rules · about %d%% of today's traffic"), r.Rules, share))
		})
	})
	return b
}

// routeDetail is the open group: where it is in the order, its name, what
// it covers and its lock, then its strategy or its rules. rest is the
// groups in the order they match, 其他流量 apart; w the detail's width.
func (u *UI) routeDetail(p *pal, rid string, rest []RouteView, w float32) {
	c := ui.Current()
	h := &u.home
	r := u.route(rid)
	imported := u.snap.Imported != nil
	st := &u.routes
	var all []routes.Route
	var group routes.Route
	found := false
	if !imported {
		s := u.shownSettings()
		all = routes.Build(s.Routing, s.Rules)
		if i := slices.IndexFunc(all, func(g routes.Route) bool { return g.ID == rid }); i >= 0 {
			group, found = all[i], true
		}
	}
	// The title folds away while the body is scrolled down, leaving the
	// tabs, and comes back as it is scrolled up; × goes with it to the
	// tabs' end.
	folds := u.headFolds(st.nameErr != "" && st.nameOf == rid, h.titleH)
	h.dsc = nil // the body, built after, reports its scroll anew
	// Its head is the cell's paper too: a press on it where nothing
	// answers puts the cell back, as on the list's head.
	head := ui.ButtonBase().Key("head").Style(style.Direction(style.Vertical), style.Align(style.Stretch), style.Justify(style.Start), style.NoShrink(true), style.Cursor(style.CursorDefault)).Role(ui.RoleGroup).
		OnClick(func() { h.x, h.sub = "", "" })
	gone := float32(0)
	if folds {
		gone = 1
	}
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	f := head.AnimateTo("fold", gone, motion)
	// Folded, the tabs come up near the top too: space1 over them, not
	// space3 and their own space1.
	// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .BorderWidth is an attribute now: put s.BorderWidth(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	head.Padding(space3-(space3-space1)*f, paneX, 0, paneX).BorderWidth(0, 0, 1, 0).BorderColor(p.hair).Children(func() {
		// Clipped as it folds; out into the padding as far as × hangs, so
		// that the clip leaves × whole.
		wrap := ui.Column().Key("title-fold").Style(style.Overflow(style.Clip), style.Margin(0, -8, 0, 0), style.Padding(0, 8, 0, 0))
		if full := h.titleH; f > 0 && full > 0 {
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
			wrap.Height(full * (1 - f)).Style(ui.LiveOpacity((1 - f) * (1 - f))).AccessHidden(folds)
		}
		wrap.Children(func() {
			title := ui.Row().Key("title").Style(style.Gap(10), style.Align(style.Center), style.NoShrink(true))
			if onPhone() { // what the group covers and its lock go under the name
				// TODO(mygo 1.0): .GapY is an attribute now: put s.GapY(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Wrap is an attribute now: put s.Wrap(…) in the element's Style, given a signal or a function of the state
				title.Wrap().GapY(6)
			}
			title.Children(func() {
				// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				switch {
				case onPhone():
					// The page's head says the name already: here only 重命名,
					// which edits it in a sheet.
					if found && !routes.Fixed(group.ID) {
						u.groupRenamePhone(p, all, group)
					}
				case found:
					swatch(p.routeColor(rid), 12).Style(style.NoShrink(true))
					// As wide as the name, so what it covers follows it.
					name := st.name
					if st.nameOf != rid {
						name = routes.Title(group)
					}
					// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
					tw, _ := c.MeasureText(0, ui.Span{Text: name, Style: style.Of(style.FontSize(21), style.FontWeight(700))})
					// TODO(mygo 1.0): .Width(min(tw+12, max(120, w*.55))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					u.groupName(p, all, group, 21).Style(style.Width(min(tw+12, max(120, w*.55))), style.NoShrink(true))
				default:
					swatch(p.routeColor(rid), 12).Style(style.NoShrink(true))
					// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(r.Name).Style(style.FontSize(textTitle), style.FontWeight(700), style.TextColor(p.ink), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
				}
				// The lock, put on in 更多, still shows by the name, and
				// says so when it can't hold.
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if on := u.snap.Imported == nil && u.shownSettings().Routing.Locked(rid); on || r.Locked {
					ui.Row().Key("locked").Style(style.Gap(4), style.Align(style.Center), style.NoShrink(true)).Children(func() {
						word, col := i18n.T("已锁定出口", "Exit locked"), p.mute
						if w, _ := lockNow(r); w != "" {
							word, col = w, p.signal
						}
						lockMark(p, r, 12)
						// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(word).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(col), style.NoWrap(true))
					})
				}
				// What the group covers is its rules tab; the examples a
				// summary lists (OpenAI · Claude · …) aren't repeated here.
				var parts []string
				if r.Mine > 0 {
					parts = append(parts, fmt.Sprintf(i18n.T("含你加的 %d 条", "%d of them yours"), r.Mine))
				}
				if r.Share > 0 && !r.Reject {
					parts = append(parts, fmt.Sprintf(i18n.T("约占今日 %d%%", "about %d%% today"), int(r.Share*100+.5)))
				}
				sub := strings.Join(parts, " · ")
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(sub).Style(style.FontSize(12), style.TextColor(p.mute), style.SingleLine(true), style.Grow(1), style.Basis(0), style.MinWidth(0)).Tooltip(sub)
				// On a service's page, its 停用 where 出口锁定 was; the rest of
				// what can be done, to it and to the group, in 更多.
				svc, onSvc := u.openService(group, found)
				if onSvc {
					u.serviceToggle(p, svc)
				}
				u.groupMore(p, all, group, found, rid, svc, onSvc)
				if f < 1 && !onPhone() { // a phone's page has its back instead
					detailClose(p, "collapse", u).Style(style.Margin(0, -8, 0, 0))
				}
			})
			h.titleH = title.LayoutBounds().H
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if found && st.nameErr != "" && st.nameOf == rid && !onPhone() {
				// TODO(mygo 1.0): .TextColor(p.signal) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(st.nameErr).Style(style.FontSize(11.5), style.TextColor(p.signal), style.Padding(4, 0, 0, 22))
			}
		})
		// TODO(mygo 1.0): .Margin(space1 * (1 - f)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Margin(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Key("tabs").Style(style.Gap(space5), style.Margin(space1*(1-f), 0, 0, 0)).Children(func() {
			count := ""
			switch {
			case imported:
				if g, ok := u.importedGroup(r); ok {
					count = fmt.Sprint(g.Rules)
				}
			case rid != routes.Default:
				count = fmt.Sprint(r.Rules)
			}
			u.detailTab(p, "", i18n.T("当前分组的代理策略", "This group's strategy"), "")
			u.detailTab(p, "rules", i18n.T("分组规则", "Group rules"), count)
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if f > 0 && !onPhone() {
				ui.Spacer()
				// TODO(mygo 1.0): .Opacity(f) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				detailClose(p, "collapse-tabs", u).Style(style.AlignSelf(style.Center), style.Margin(0, -8, 0, 0), style.Opacity(f))
			}
		})
	})
	if h.dtab == "rules" {
		u.groupRulesTab(p, r, all, group, found)
		return
	}
	u.groupPolicyTab(p, r, w)
}

// openService is the service whose page 分组规则 shows, if it does.
func (u *UI) openService(group routes.Route, found bool) (routes.Service, bool) {
	st := &u.routes
	if !found || u.home.dtab != "rules" || st.svc == "" {
		return routes.Service{}, false
	}
	i := slices.IndexFunc(group.Services, func(s routes.Service) bool { return s.ID == st.svc })
	if i < 0 {
		return routes.Service{}, false
	}
	return group.Services[i], true
}

// serviceToggle is 停用 or 启用 of the service whose page shows, in the
// group's title, for a service that can be turned off.
func (u *UI) serviceToggle(p *pal, s routes.Service) {
	if !s.Builtin && s.Source == "" {
		return
	}
	label := i18n.T("停用", "Turn off")
	if s.Off {
		label = i18n.T("启用", "Turn on")
	}
	// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
	btn(p, label).Style(style.NoShrink(true)).OnClick(func() {
		u.changeRouting(func(st *settings.Settings) { st.Routing.ToggleService(s.ID) }, nil)
	})
}

// groupMore is 更多 at the end of the open group's title: on a service's
// page, moving it to another group (a submenu), giving it a group of its
// own, resetting or deleting it; for the group, its exit lock and
// deleting it.
func (u *UI) groupMore(p *pal, all []routes.Route, group routes.Route, found bool, rid string, s routes.Service, onSvc bool) {
	st := &u.routes
	canLock := u.snap.Imported == nil && routes.Lockable(rid) && !u.policy(rid).Direct
	canDel := found && !routes.Fixed(group.ID)
	svcActs := onSvc && !s.Mine
	if found && st.delOf == group.ID {
		u.groupDeleteDialog(p, all, group)
	}
	if !canLock && !canDel && !svcActs {
		return
	}
	n := 0
	for _, o := range group.Services {
		if !o.Mine {
			n++
		}
	}
	canSplit := svcActs && !group.Direct && n >= 2
	// TODO(mygo 1.0): btnChevron no longer takes a context: give the key to the element it makes with .Key
	b := btnChevron(p, i18n.T("更多", "More"), false)
	b.Menu(func(m *ui.Menu) {
		m.MaxWidth(300)
		if svcActs {
			m.Submenu(i18n.T("移动到", "Move to"), func(m *ui.Menu) {
				gl, gids := groupChoices(all, "")
				for i, id := range gids {
					if id == s.Group {
						continue
					}
					if m.Item(gl[i]).Chosen() {
						u.changeRouting(func(st *settings.Settings) { st.Routing.MoveService(st.Rules, s.ID, id) }, nil)
						u.selectGroup(id)
						st.svc, st.reveal = s.ID, s.ID
					}
				}
			})
			if canSplit && m.Item(i18n.T("单独成组", "Own group")).Chosen() {
				next := u.shownSettings().Clone()
				id := next.Routing.SplitService(next.Rules, s.ID)
				u.changeRouting(func(st *settings.Settings) { st.Routing.SplitService(st.Rules, s.ID) }, nil)
				u.selectGroup(id)
				st.svc = s.ID
			}
			if s.Builtin && s.Changed && m.Item(i18n.T("恢复默认", "Reset")).Chosen() {
				u.changeRouting(func(st *settings.Settings) { st.Rules = st.Routing.RemoveService(st.Rules, s.ID) }, nil)
			}
			if !s.Builtin && m.Item(i18n.T("删除服务", "Delete service")).Danger().Chosen() {
				u.popService()
				var after func()
				if s.Source != "" {
					after = func() { u.app.ruleSets.Delete(s.ID) } // once the core no longer reads it
				}
				u.changeRouting(func(st *settings.Settings) { st.Rules = st.Routing.RemoveService(st.Rules, s.ID) }, after)
			}
			if canLock || canDel {
				m.Separator()
			}
		}
		if canLock {
			on := u.shownSettings().Routing.Locked(rid)
			tip := lockSay()
			if w, say := lockNow(u.route(rid)); on && w != "" {
				tip = say
			}
			if m.Item(i18n.T("出口锁定", "Exit lock")).Checked(on).Tooltip(tip).Chosen() {
				u.setLocked(rid, !on)
			}
		}
		if canDel && m.Item(i18n.T("删除分组", "Delete group")).Danger().Chosen() {
			st.delOf, st.delOpen, st.delDrop, st.delTo = group.ID, true, false, routes.Default
		}
	})
}

// detailClose is the open group's ×, which puts the cell back.
func detailClose(p *pal, key string, u *UI) ui.Element {
	// TODO(mygo 1.0): iconBtn no longer takes a context: give the key to the element it makes with .Key
	return iconBtn(p, "×", 18, i18n.T("收起", "Collapse")).OnClick(func() { u.home.x, u.home.sub = "", "" })
}

// detailScroll has e, the open group's body scroll, report how far it
// is scrolled, by which the group's header folds its title (headFolds).
func (u *UI) detailScroll(e ui.Element) ui.Element {
	// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	st := ui.Local(e, "detail-scroll", func() ui.ScrollState { return ui.ScrollState{} })
	u.home.dsc = st
	return e.TrackScroll(st)
}

// headFolds tells whether the open group's title is folded away: once its
// body is scrolled down, until it is scrolled up again or back to its
// top. A body with too little to scroll keeps it, as one that, with the
// title folded, would fit and scroll back to its top, unfolding it again.
// held keeps the title, as while its name is refused; full is the
// title's height, unfolded.
func (u *UI) headFolds(held bool, full float32) bool {
	h := &u.home
	const (
		top  = 4 // DIPs from the top that count as the top
		move = 2 // a smaller move goes either way, as a wheel's last tick
	)
	st := h.dsc
	if st == nil || st != h.dscWas || held {
		// Another body (a tab, a group, a service's page): from its top.
		h.dscWas, h.dfold = st, false
		if st != nil {
			h.dscY = st.Y
		}
		return false
	}
	y := st.Y
	switch {
	case y <= top:
		h.dfold = false
	case y > h.dscY+move && (h.dfold || st.MaxY > full+top):
		h.dfold = true
	case y < h.dscY-move && y < st.MaxY-1:
		// Up, not the scroll held to a body grown by the fold.
		h.dfold = false
	}
	if y <= top || abs32(y-h.dscY) > move {
		h.dscY = y
	}
	return h.dfold
}

// detailTab is one of the detail's two tabs, underlined while chosen.
func (u *UI) detailTab(p *pal, key, label, count string) {
	h := &u.home
	on := h.dtab == key
	b := ui.ButtonBase().Key("tab:"+key).Style(style.Direction(style.Horizontal), style.Gap(4), style.Align(style.Baseline), style.Padding(4, 0, 6, 0), style.BorderColor(style.RGBA(0, 0, 0, 0)), style.BorderWidth(0, 0, 2, 0)).Label(label)
	col, wgt := p.mute, 500
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case on:
		// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
		b.BorderColor(p.ink)
		col, wgt = p.ink, 650
	case b.Hovered():
		col = p.ink2
	}
	b.OnClick(func() {
		if on && key == "rules" { // the chosen tab again: back to its list
			u.popService()
		}
		h.dtab = key
	}).Children(func() {
		// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		p.word(label).Style(style.FontSize(12.5), style.FontWeight(style.Weight(wgt)), style.TextColor(col), style.NoWrap(true))
		if count != "" {
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(count).Style(style.FontSize(10.5), style.FontFeatures("tnum"), style.TextColor(p.mute), style.NoWrap(true))
		}
	})
}

// lockPill is the exit lock of the detail's header: chosen while the group
// is locked, the first lock said before it is put on (setLocked).
func (u *UI) lockPill(p *pal, rid string) {
	r := u.route(rid)
	on := u.shownSettings().Routing.Locked(rid)
	word, tip, col := i18n.T("出口锁定", "Exit lock"), lockSay(), p.ink2
	if on {
		word, col = i18n.T("已锁定出口", "Exit locked"), p.ink
	}
	if w, say := lockNow(r); on && w != "" { // refusing, or not holding: said, not only hinted
		word, tip, col = w, say, p.signal
	}
	// The size and corners of 删除分组 beside it (btn): one row, one kind of button.
	b := ui.ButtonBase().Key("lock").Label(i18n.T("出口锁定", "Exit lock")).Tooltip(tip).Role(ui.RoleCheckBox).Checked(on)
	ctlFrame(b, p, ctlPlain, ctlS)
	// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
	b.Gap(5)
	if on {
		// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(p.ink.Alpha(.07)).BorderColor(col)
	}
	b.OnClick(func() { u.setLocked(rid, !on) }).Children(func() {
		// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(lockIcon).Size(12, 12).Style(style.NoShrink(true), style.TextColor(col))
		ctlWord(p, word, col, 600)
	})
}

// policyTypes are the strategies a group with an exit of its own can take,
// as one choice: the node strategies, then no node at all. Refusing is not
// among them: only 拦截 refuses, and it has no choice.
func policyTypes() [][2]string {
	return [][2]string{
		{routes.ModeAuto, i18n.T("自动最快", "Fastest")},
		{routes.ModeFixed, i18n.T("选定节点", "Chosen node")},
		{routes.ModeOrder, i18n.T("顺序选择", "In order")},
		{"direct", i18n.T("直接连接", "Direct")},
	}
}

// policySeg chooses group rid's strategy, direct among them.
func (u *UI) policySeg(p *pal, rid string) {
	q := u.policy(rid)
	cur := q.Mode
	if q.Direct {
		cur = "direct"
	}
	locked := u.shownSettings().Routing.Locked(rid)
	segTrack(ui.Row().Key("policy"), p, controlH).Style(style.Shrink(1)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, t := range policyTypes() {
			key, label := t[0], t[1]
			on := cur == key
			b := ui.ButtonBase().Key(key).Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Label(label)
			col, wgt := segItem(b, p, on)
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			b.Padding(0, 4)
			// A locked group never goes direct: its lock comes off first.
			if key == "direct" && locked && !on {
				b.Disabled(true).Tooltip(i18n.T("已锁定出口，先关掉出口锁定", "The exit is locked; turn the lock off first"))
			}
			b.OnClick(func() { u.setPolicyType(rid, key) }).Children(func() {
				ctlWord(p, label, col, wgt).Style(style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
			})
		}
	})
}

// setPolicyType gives group rid the strategy key: a node strategy, which
// brings a direct group back to a node, or "direct".
func (u *UI) setPolicyType(rid, key string) {
	q := u.policy(rid)
	switch {
	case key == "direct":
		if !q.Direct {
			u.setExitDirect(rid, true)
		}
	case !q.Direct:
		u.setStrategy(rid, key)
	case q.Mode == key: // back to the node strategy it kept
		u.setExitDirect(rid, false)
	default:
		cur := u.route(rid).Node
		u.home.region, u.home.query, u.home.picking = "", "", ""
		if key != routes.ModeOrder {
			u.undraftMode(rid) // another strategy than the one its draft switches to
		}
		u.changeRouting(func(s *settings.Settings) {
			s.Routing.ChangePolicy(rid, func(q *routes.Policy) { q.Direct = false })
			s.Routing.SetStrategy(rid, key, cur)
		}, func() { u.app.closeRoute(rid) })
	}
}

// detailNote is a line of the detail on a quiet fill.
func detailNote(p *pal, text string) ui.Element {
	// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(p.r(8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	return ui.Text(text).Style(style.FontSize(12), style.TextColor(p.ink2), style.Padding(9, 12), style.Radius(p.r(8)), style.Background(p.hair2))
}

// groupPolicyTab is the detail's 当前分组的代理策略: the strategy, then the
// nodes it chooses among.
func (u *UI) groupPolicyTab(p *pal, r RouteView, w float32) {
	rid := r.ID
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if im := u.snap.Imported; im != nil {
		// The config's kind is the strategy: its members can be changed.
		if g, ok := u.importedGroup(r); ok {
			ui.Column().Style(style.NoShrink(true), style.Padding(12, paneX, 0, paneX)).Children(func() {
				detailNote(p, fmt.Sprintf(i18n.T("这个分组来自导入的配置「%s」，类型是%s。策略在配置文件里改；下面可以换成员节点。", "This group is from the imported config %s, of kind %s. Its strategy is changed in the config; its members can be changed below."), im.Name, groupKindWord(g.Kind)))
			})
		}
		u.groupPicker(p, r)
		return
	}
	if !routes.ChoosesExit(rid) {
		u.detailScroll(ui.ScrollView().Key("pol:"+rid).Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Padding(14, paneX))).Children(func() {
			if r.Reject {
				detailNote(p, i18n.T("命中这里规则的连接会被拒绝，不经过节点，所以没有节点策略。", "Connections matching the rules here are refused, with no node, so there's no node strategy."))
			} else {
				detailNote(p, i18n.T("这里的流量直接连接，不经过节点，所以没有节点策略。", "Traffic here connects directly, with no node, so there's no node strategy."))
			}
		})
		return
	}
	q := u.policy(rid)
	lead := func() {
		// The strategy, then (going by a node) its filters right under it:
		// one group, space2 apart.
		ui.Column().Key("lead").Style(style.Gap(space3), style.Padding(space4, paneX, space2, paneX)).Children(func() {
			u.policySeg(p, rid)
			if !q.Direct {
				return
			}
			text := i18n.T("没命中规则的网站会用本机网络访问。当前网络打不开的网站，需要加规则送到走节点的路由组。", "Sites no rule matches use this machine's network. A site that won't open on it needs a rule sending it to a route group with a node.")
			if rid != routes.Default {
				text = i18n.T("这个路由组的流量用本机网络访问，不经过节点。节点策略会保留，切回「走节点」后和原来一样。", "This group's traffic uses this machine's network, with no node. Its node strategy is kept, and is as it was once you switch back to a node.")
			}
			if u.snap.Mode == "global" {
				text += i18n.T("现在是全局模式，所有流量仍走节点，回到规则模式后生效。", " Global mode sends everything through a node, so this applies once you're back in rule mode.")
			}
			// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(p.r(8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(p.warn.Alpha(.13)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(text).Style(style.FontSize(12), style.TextColor(p.ink2), style.Padding(9, 12), style.Radius(p.r(8)), style.Background(p.warn.Alpha(.13)))
		})
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if q.Direct {
		u.detailScroll(ui.ScrollView().Key("pol:"+rid).Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Padding(0, 0, space2, 0))).Children(lead)
		u.draftBar(p, rid)
		return
	}
	u.nodePicker(p, rid, w, lead)
	// Under the nodes, where it stays as they scroll.
	u.draftBar(p, rid)
}

// groupRulesTab is the detail's 分组规则: the group's services, each going
// on to its own page (servicePage) with a way back, as 路由组 edits them,
// or the imported config's rules, which only it changes.
func (u *UI) groupRulesTab(p *pal, r RouteView, all []routes.Route, group routes.Route, found bool) {
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if im := u.snap.Imported; im != nil {
		u.detailScroll(ui.ScrollView().Key("rules:"+r.ID).Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Padding(14, paneX), style.Gap(8))).Children(func() {
			detailNote(p, fmt.Sprintf(i18n.T("按「%s」自带的规则分流，共 %d 条 · 只读，在配置文件里修改。", "Routed by the rules %s comes with, %d of them · read-only, changed in the config."), im.Name, im.Rules))
			if g, ok := u.importedGroup(r); ok {
				what := i18n.T("没有规则直接指向这里", "No rule points here directly")
				if g.Rules > 0 {
					what = fmt.Sprintf(i18n.T("其中 %d 条规则指向「%s」", "%d of them point to %s"), g.Rules, g.Name)
				}
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(what).Style(style.FontSize(12), style.TextColor(p.mute), style.Padding(0, 2))
			}
		})
		return
	}
	if !found {
		return
	}
	st := &u.routes
	st.order = u.orderOf(u.shownSettings(), all)
	find := func(id string) (routes.Service, bool) {
		if i := slices.IndexFunc(group.Services, func(s routes.Service) bool { return s.ID == id }); id != "" && i >= 0 {
			return group.Services[i], true
		}
		return routes.Service{}, false
	}
	// A stack, as iOS's navigation: a service's page slides in over the
	// list from the right edge, whole, the list going a third of the way
	// off to the left under it and dimming; going back, the reverse. One
	// spring moves both, so that a page turned back on its way goes on
	// from where it shows, as fast.
	top, pushed := find(st.svc)
	if pushed {
		st.stacked = st.svc
	} else if t, ok := find(st.stacked); ok {
		top = t // still sliding back off
	}
	stack := ui.Column().Key("rules-stack:"+r.ID).Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Overflow(style.Clip))
	at := float32(0)
	if pushed {
		at = 1
	}
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	pos := stack.AnimateTo("nav", at, stackMove)
	if !pushed && pos <= 0 {
		st.stacked, top = "", routes.Service{}
	}
	w := stack.LayoutBounds().W
	if w <= 0 {
		w = 560
	}
	list := func() {
		l := ui.Column().Key("stack-list").Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0))
		if pos > 0 {
			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
			l.Translate(-w*stackPeek*pos, 0).IgnoreInput(true)
		}
		l.Children(func() {
			sc := u.detailScroll(ui.ScrollView().Key("rules:"+r.ID).Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Padding(12, paneX, 18, paneX)))
			// 我添加的 keeps its place while the group shows, as in 路由组.
			// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
			mineUp := *ui.Local(sc, "mine-up", func() bool { return hasMine(group) })
			sc.Children(func() { u.groupServices(p, all, group, mineUp) })
			if pos > 0 { // under the page coming over it
				// TODO(mygo 1.0): .Background(style.RGBA(0, 0, 0, .08*pos)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0), style.Background(style.RGBA(0, 0, 0, .08*pos))).IgnoreInput(true).AccessHidden(true)
			}
		})
	}
	page := func() {
		// TODO(mygo 1.0): .Background(p.sheet) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		pg := ui.Column().Key("stack-page:"+top.ID).Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0), style.ZIndex(1), style.Background(p.sheet))
		if pos < 1 {
			// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(…) in the element's Style, given a signal or a function of the state
			pg.Translate(w*(1-pos), 0).Shadow(-4, 0, 16, 0, style.RGBA(0, 0, 0, .12*min(1, pos*3)))
			if !pushed {
				pg.IgnoreInput(true).AccessHidden(true)
			}
		}
		pg.Children(func() { u.servicePage(p, all, group, top) })
	}
	stack.Children(func() {
		// The one arriving is built last: the header folds by its scroll.
		paged := top.ID != "" && pos > 0
		if pushed {
			if pos < 1 {
				list()
			}
			page()
			return
		}
		if paged {
			page()
		}
		list()
	})
}

// stackMove is how 分组规则's stack moves: a spring without bounce, as
// UIKit's push, quick to start and settling softly. 500 ms dragged: the
// last of its way read as a page still creeping in.
var stackMove = ui.Animation{Spring: ui.SpringOptions{Duration: 380 * time.Millisecond}}

// stackPeek is how far the list goes off to the left under a page, of its
// width, as UIKit's parallax.
const stackPeek = .3

// pushService goes on from 分组规则's list to service id's page.
func (u *UI) pushService(id string) {
	st := &u.routes
	st.svc, st.armed, st.pushed, st.popped = id, "", true, false
	u.clearRuleDraft()
}

// popService goes back from a service's page to 分组规则's list.
func (u *UI) popService() {
	st := &u.routes
	if st.svc == "" {
		return
	}
	st.svc, st.armed, st.popped, st.pushed = "", "", true, false
	u.clearRuleDraft()
}

// servicePage is service s on a page of its own, gone on to from
// 分组规则's list: a way back to it, the service's name, and its editor.
func (u *UI) servicePage(p *pal, all []routes.Route, group routes.Route, s routes.Service) {
	page := ui.Column().Key("svc:"+s.ID).Style(style.Grow(1), style.Basis(0), style.MinHeight(0))
	page.Children(func() {
		// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Key("svc-head").Style(style.Gap(6), style.Align(style.Center), style.NoShrink(true), style.Padding(8, paneX, 8, 12), style.BorderColor(p.hair2), style.BorderWidth(0, 0, 1, 0)).Children(func() {
			back := ui.ButtonBase().Key("back").Label(i18n.T("返回分组规则", "Back to group rules")).Tooltip(i18n.T("返回分组规则 · Esc", "Back to group rules · Esc"))
			col := ctlFrame(back, p, ctlQuiet, ctlS)
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			back.Padding(0, 10, 0, 8)
			back.OnClick(u.popService).Children(func() {
				ui.Box().Size(6, 10).Style(style.NoShrink(true)).AccessHidden(true).Draw(func(pt *ui.Painter, r ui.Rect) {
					var path ui.Path
					path.MoveTo(r.X+r.W-1, r.Y+1).LineTo(r.X+1, r.Y+r.H/2).LineTo(r.X+r.W-1, r.Y+r.H-1).Cap(ui.RoundCap)
					pt.StrokePath(&path, 1.4, col)
				})
				ctlWord(p, i18n.T("分组规则", "Group rules"), col, 500)
			})
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("/").Style(style.FontSize(12), style.TextColor(p.faint), style.NoShrink(true))
			sourceMark(p.mute, s, 15).Style(style.Margin(0, 0, 0, 2))
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(routes.ServiceTitle(s)).Style(style.FontSize(14), style.FontWeight(650), style.TextColor(p.ink), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
		})
		u.detailScroll(ui.ScrollView().Key("svc-body:"+s.ID).Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Padding(10, paneX, 18, paneX))).Children(func() {
			u.serviceEditor(p, all, group, s)
		})
	})
}

// scopePill is one of the node list's filters, a chip in its filter box
// as 活动's conditions are: what it is, muted, what is chosen, and a
// chevron opening build.
func scopePill(p *pal, key, label, value string, build func(m *ui.Menu)) ui.Element {
	// TODO(mygo 1.0): .Radius(p.r(6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key(key).Style(style.Direction(style.Horizontal), style.Gap(5), style.Padding(2, 7, 2, 8), style.Radius(p.r(6)), style.Background(p.hair2), style.BorderWidth(1), style.BorderColor(p.hair), style.Align(style.Center), style.NoShrink(true)).
		Label(label + " " + value)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
		b.BorderColor(p.ink)
	}
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		p.word(label).Style(style.FontSize(11.5), style.TextColor(p.mute), style.NoWrap(true))
		// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		p.word(value).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.ink), style.NoWrap(true))
		chevron(p.mute, false)
	})
	b.Menu(func(m *ui.Menu) {
		m.MaxWidth(320)
		build(m)
	})
	return b
}

// pickedWord is a dropdown's label for the picks of a list of n: 全部 for
// none, their names for one or two, how many for more.
func pickedWord(picks []string, name func(string) string, all, many string) string {
	switch {
	case len(picks) == 0:
		return all
	case len(picks) <= 2:
		names := make([]string, len(picks))
		for i, s := range picks {
			names[i] = name(s)
		}
		return strings.Join(names, i18n.T("、", ", "))
	}
	return fmt.Sprintf(many, len(picks))
}

// regionMenu is 自动最快's 地区: the regions to pick the fastest in, each
// with how many of its nodes the sources leave, the common ones first.
func (u *UI) regionMenu(p *pal, rid string, q routes.Policy) scopeField {
	counts := regionCounts(u.snap.Nodes)
	common, rest := regionLists(u.shownSettings().CommonRegions, q.Regions, counts)
	inRange := func(r string) int {
		n := 0
		for _, v := range u.snap.Nodes {
			if v.Where.Place != nil && v.Where.Place.Country == r && q.FromProvider(v.Provider) {
				n++
			}
		}
		return n
	}
	label := pickedWord(q.Regions, func(s string) string { return s }, i18n.T("全部", "All"), i18n.T("%d 个", "%d"))
	return scopeField{key: "regions-menu", label: i18n.T("地区", "Where"), value: label, set: len(q.Regions) > 0,
		reset: func() { u.draftPolicy(rid, func(q *routes.Policy) { q.Regions = nil }) },
		build: func(m *ui.Menu) {
			if m.Item(i18n.T("全部地区", "All regions")).ID("all").Radio(len(q.Regions) == 0).Chosen() {
				u.draftPolicy(rid, func(q *routes.Policy) { q.Regions = nil })
			}
			item := func(r string) {
				if m.Item(r).ID("r:" + r).Checked(slices.Contains(q.Regions, r)).Trailing(fmt.Sprint(inRange(r))).Chosen() {
					u.draftPolicy(rid, func(q *routes.Policy) { q.Regions = toggled(q.Regions, r) })
				}
			}
			for i, group := range [][]string{common, rest} {
				if len(group) > 0 && (i == 0 || len(common) > 0) {
					m.Separator()
				}
				for _, r := range group {
					item(r)
				}
			}
			m.Separator()
			if m.Item(i18n.T("调整常用地区…", "Edit common regions…")).ID("edit").Chosen() {
				u.home.regionsEdit = true
			}
		}}
}

// providerMenu is 自动最快's 来源: the providers whose nodes it picks from,
// each with how many of its nodes the regions leave.
func (u *UI) providerMenu(p *pal, rid string, q routes.Policy) scopeField {
	inRange := func(id string) int {
		n := 0
		for _, v := range u.snap.Nodes {
			if v.Provider == id && (len(q.Regions) == 0 || v.Where.Place != nil && slices.Contains(q.Regions, v.Where.Place.Country)) {
				n++
			}
		}
		return n
	}
	label := pickedWord(q.Providers, u.providerName, i18n.T("全部", "All"), i18n.T("%d 个", "%d"))
	if q.ExceptProviders && len(q.Providers) > 0 {
		label = fmt.Sprintf(i18n.T("除了 %s", "All but %s"), label)
	}
	return scopeField{key: "providers-menu", label: i18n.T("来源", "From"), value: label, set: len(q.Providers) > 0,
		reset: func() { u.draftPolicy(rid, func(q *routes.Policy) { q.Providers, q.ExceptProviders = nil, false }) },
		build: func(m *ui.Menu) {
			if m.Item(i18n.T("全部来源", "All sources")).ID("all").Radio(len(q.Providers) == 0).Chosen() {
				u.draftPolicy(rid, func(q *routes.Policy) { q.Providers, q.ExceptProviders = nil, false })
			}
			m.Separator()
			for _, pv := range u.snap.Providers {
				if !pv.Enabled {
					continue
				}
				id := pv.ID
				if m.Item(pv.Name).ID("p:" + id).Checked(slices.Contains(q.Providers, id)).Trailing(fmt.Sprint(inRange(id))).Chosen() {
					u.draftPolicy(rid, func(q *routes.Policy) {
						if q.Providers = toggled(q.Providers, id); len(q.Providers) == 0 {
							q.ExceptProviders = false // 全部 again, which starts over at 只用
						}
					})
				}
			}
			// What the picked ones are: the only ones used, or the ones left
			// out (a provider added later is then used too).
			if len(q.Providers) > 0 {
				m.Separator()
				if m.Item(i18n.T("只用所选", "Only these")).ID("only").Radio(!q.ExceptProviders).Chosen() {
					u.draftPolicy(rid, func(q *routes.Policy) { q.ExceptProviders = false })
				}
				if m.Item(i18n.T("排除所选", "All but these")).ID("except").Radio(q.ExceptProviders).Chosen() {
					u.draftPolicy(rid, func(q *routes.Policy) { q.ExceptProviders = true })
				}
			}
		}}
}
