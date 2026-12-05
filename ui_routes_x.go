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

func (u *UI) routesExpanded(c *ui.Context, p *pal, w float32) {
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
	ui.Row(c).Grow(1).Basis(0).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
		// The list is the cell's own paper: a press on it where nothing
		// answers, its head or the space under the groups, puts the cell
		// back, as a press on the hero's head does.
		xl := ui.ButtonBase(c.Key("xlist"))
		lw := float32(routeListW)
		opening := h.listFrom > routeListW
		if opening {
			// Just opened from the board: as wide as the cell was, then
			// narrowing to its column while the detail comes in beside it.
			xl.Jump("w", h.listFrom)
			h.listFrom = 0
		}
		// Done before the rows' copies land, so that they don't chase it.
		narrow := motion
		narrow.Duration = 400 * time.Millisecond
		lw = xl.AnimateTo("w", routeListW, narrow)
		xl.Column().AlignItems(ui.Stretch).Width(lw).Shrink(0).Background(p.paper).BorderWidth(0, 1, 0, 0).BorderColor(p.hair).
			Cursor(ui.CursorDefault).Role(ui.RoleGroup).Label(i18n.T("分组策略", "Route groups")).OnClick(func() { h.x, h.sub = "", "" }).Children(func() {
			kickAt = ui.Point{X: 18, Y: 16}
			// The title and, at its end, ＋ 新建路由组: the kicker's middle
			// is the button's, 16 DIPs down as kickAt says. Under a config's
			// routing there are no groups to make, and the order is its own.
			// Laid out at the column's width all the way: while the list
			// narrows, only its edge moves, and nothing in it reflows.
			ui.Row(c).Gap(8).Height(46).Width(routeListW).Padding(0, 10, 0, 18).AlignItems(ui.Center).Children(func() {
				cellKicker(c, p, "routes", i18n.T("分组策略", "Route groups"))
				if u.snap.Imported == nil { // how the order works, on the ⓘ
					infoTip(c, p, "order-info", i18n.T("从上到下匹配：第一个有规则能认出这个连接的路由组决定它走哪里，规则写得多具体都不改变这个顺序。拖动可以调整顺序。", "Tried from the top down: the first group with a rule that knows a connection decides where it goes, however specific a rule below is. Drag to reorder.")).Margin(0, 0, 0, -2)
				}
				ui.Spacer(c)
				if u.snap.Imported == nil {
					quietBtn(c.Key("new"), p, i18n.T("＋ 新建路由组", "＋ New route group")).Shrink(0).OnClick(u.newGroupHere)
				} else {
					ui.Text(c, i18n.T("从上往下匹配", "Tried top down")).FontSize(11).TextColor(p.faint).NoWrap().Margin(0, 8, 0, 0)
				}
			})
			ui.Scroll(c.Key("nrows")).Grow(1).Basis(0).MinHeight(0).Width(routeListW - 1).Children(func() {
				if u.snap.Imported == nil {
					ui.Column(c).Padding(0, 8, 4, 8).Children(func() { u.devItem(c, p) })
				}
				for _, r := range rest {
					u.narrowRow(c, p, r, sel)
				}
				if hasOther {
					u.restLine(c, p, other)
					u.narrowRow(c, p, other, sel)
				}
				if len(inner) > 0 {
					ui.Text(c, i18n.T("只被其他组使用的组", "Groups only other groups use")).FontSize(11).TextColor(p.mute).Padding(12, 16, 4, 18).BorderWidth(1, 0, 0, 0).BorderColor(p.hair)
					ui.Column(c).Gap(2).Padding(0, 8, 8, 8).Children(func() {
						for _, g := range inner {
							u.importedItem(c, p, g, "g:"+g.Name == sel)
						}
					})
				}
			})
		})
		// The detail at its own width all the way, pushed out at the right
		// while the list narrows, and coming in as it does.
		d := ui.Column(c.Key("detail")).Width(max(0, w-routeListW)).Shrink(0).Background(p.sheet)
		if opening {
			d.Jump("in", 0)
		}
		in := motion
		in.Delay = 60 * time.Millisecond
		q := d.AnimateTo("in", 1, in)
		d.Opacity(min(1, q*1.4)).Children(func() {
			u.routesTop(c, p)
			if g, ok := innerGroup(inner, sel); ok {
				ui.Row(c).Shrink(0).Padding(8, 22, 0, 22).Children(func() {
					ui.Spacer(c)
					iconBtn(c.Key("collapse"), p, "×", 18, i18n.T("收起", "Collapse")).Margin(0, -10, 0, 0).OnClick(func() { h.x, h.sub = "", "" })
				})
				ui.Scroll(c.Key("inner:"+g.Name)).Grow(1).Basis(0).MinHeight(0).Padding(0, 22, 18, 22).Children(func() { u.importedGroupDetail(c, p, g) })
				return
			}
			if sel != "" {
				u.routeDetail(c, p, sel, rest, w-routeListW)
			}
		})
	})
}

// quietBtn is a button that is only its label until the pointer is on it.
func quietBtn(c *ui.Context, p *pal, label string) ui.Element {
	b := ui.ButtonBase(c).Padding(5, 8).Radius(p.r(6))
	col := p.ink2
	if b.Hovered() {
		b.Background(p.hover)
		col = p.ink
	}
	return b.Children(func() { p.word(c, label).FontSize(12).FontWeight(500).TextColor(col).NoWrap() })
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
func (u *UI) restLine(c *ui.Context, p *pal, other RouteView) {
	text := i18n.T("以上规则都没命中", "None of the rules above matched")
	if other.Share > 0 {
		text = fmt.Sprintf(i18n.T("以上规则都没命中 · 今日还剩 %d%% 的流量", "None of the rules above matched · %d%% of today's traffic is left"), int(other.Share*100+.5))
	}
	ui.Text(c, text).FontSize(11).TextColor(p.mute).MaxLines(2).Padding(9, 16, 5, 18).BorderWidth(1, 0, 0, 0).BorderColor(p.hair)
}

// narrowRow is a group in the list: the grip to drag it by, its color,
// name and exit, and its delay over its rules and share.
func (u *UI) narrowRow(c *ui.Context, p *pal, r RouteView, sel string) {
	rid := r.ID
	on := rid == sel
	b := ui.ButtonBase(c.Key(rid)).Row().Gap(9).Height(routeNarrowH).Shrink(0).Padding(0, 14, 0, 18).AlignItems(ui.Center).
		Label(r.Name)
	switch {
	case on:
		b.Background(p.sheet)
	case b.Hovered():
		b.Background(p.hover)
	}
	if !u.inMode(rid) {
		b.Opacity(.35)
	}
	movable := routes.Movable(rid) && u.snap.Imported == nil
	mark := func() {}
	if movable {
		mark = u.sortsGroup(c, p, b, rid)
	}
	_, lockSays := lockNow(r)
	n, ok := u.node(r.Node)
	n = n.On(rid)
	hasNode := ok && !r.Direct && r.Broken == ""
	down := lockSays != "" || r.Broken != "" || hasNode && n.Tested && n.Delay <= 0
	b.OnClick(func() { u.openGroup(rid) }).Children(func() {
		u.shareBox(c, "card:"+rid, rowLine(p))
		mark()
		switch {
		case down:
			ui.Box(c).Absolute().Left(0).Top(0).Bottom(0).Width(2).Background(p.signal).IgnoreInput(true)
		case on:
			ui.Box(c).Absolute().Left(0).Top(0).Bottom(0).Width(2).Background(p.routeColor(rid)).IgnoreInput(true)
		}
		// The grip is always there: the rows are what the order is.
		if movable {
			col := p.faint
			if b.Hovered() || b.Dragging() {
				col = p.ink2
			}
			ui.Column(c).Absolute().Left(4).Top(0).Bottom(0).Width(9).Justify(ui.Center).IgnoreInput(true).Children(func() { grip(c, col, 8) })
		}
		swatch(c, p.routeColor(rid), 9).Shrink(0)
		ui.Column(c).Gap(3).Grow(1).Basis(0).MinWidth(0).Children(func() {
			ui.Row(c).Gap(5).AlignItems(ui.Center).MinWidth(0).Children(func() {
				u.share(c, routeNameMatch{rid}, "route:"+rid, func(c *ui.Context) ui.Element {
					return ui.Text(c, r.Name).FontSize(13).FontWeight(600).TextColor(p.ink).SingleLine().Shrink(1).MinWidth(0).Tooltip(r.Name)
				})
				if r.Locked {
					lockMark(c, p, r, 11)
				}
			})
			exit := func(c *ui.Context) ui.Element {
				word, col := u.exitWord(r), p.mute
				if r.Broken != "" && !r.Direct || lockSays != "" {
					col = p.signal
				}
				if hasNode {
					word = n.Display
				}
				text := func() ui.Element {
					return shimmer(ui.Text(c, word).FontSize(11.5).TextColor(col).SingleLine().Shrink(1).MinWidth(0).ContentTransition(morphText), u.pending("node:"+rid), p)
				}
				if hasNode {
					return flagged(c, p, n, 11.5, func() { text() }).Shrink(1).MinWidth(0)
				}
				return text()
			}
			if rid != routes.Default { // 其他流量's exit is the hero's to fly
				u.share(c, exitMatch{rid}, "exit:"+rid, exit)
			} else {
				exit(c)
			}
		})
		ui.Column(c).Width(62).Shrink(0).Gap(3).AlignItems(ui.End).Children(func() {
			d, col := "—", p.mute
			if hasNode {
				u.see(n.Name, r.Main.URL)
				d, col = fmtDelay(n), delayColor(p, n.Delay, n.Tested)
			}
			ui.Text(c, d).FontSize(12).FontFeatures("tnum").TextColor(col).NoWrap()
			share := int(r.Share*100 + .5)
			line := fmt.Sprintf("%d%%", share)
			if rid != routes.Default {
				line = fmt.Sprintf(i18n.T("%d 条 · %d%%", "%d · %d%%"), r.Rules, share)
			}
			ui.Text(c, line).FontSize(10.5).FontFeatures("tnum").TextColor(p.faint).NoWrap().
				Tooltip(fmt.Sprintf(i18n.T("%d 条规则 · 约占今日 %d%% 的流量", "%d rules · about %d%% of today's traffic"), r.Rules, share))
		})
	})
}

// routeDetail is the open group: where it is in the order, its name, what
// it covers and its lock, then its strategy or its rules. rest is the
// groups in the order they match, 其他流量 apart; w the detail's width.
func (u *UI) routeDetail(c *ui.Context, p *pal, rid string, rest []RouteView, w float32) {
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
	ui.Column(c.Key("head")).Shrink(0).Padding(8, 22, 0, 22).BorderWidth(0, 0, 1, 0).BorderColor(p.hair).Children(func() {
		ui.Row(c).Gap(4).Height(32).AlignItems(ui.Center).Children(func() {
			u.matchPlace(c, p, rid, rest)
			ui.Spacer(c)
			iconBtn(c.Key("collapse"), p, "×", 18, i18n.T("收起", "Collapse")).Margin(0, -10, 0, 0).OnClick(func() { u.home.x, u.home.sub = "", "" })
		})
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			swatch(c, p.routeColor(rid), 12).Shrink(0)
			if found {
				// As wide as the name, so what it covers follows it.
				name := st.name
				if st.nameOf != rid {
					name = routes.Title(group)
				}
				tw, _ := c.MeasureText(0, ui.Span{Text: name, Size: 21, Weight: 700})
				u.groupName(c, p, all, group, 21).Width(min(tw+12, max(120, w*.55))).Shrink(0)
			} else {
				ui.Text(c, r.Name).FontSize(21).FontWeight(700).TextColor(p.ink).SingleLine().Shrink(1).MinWidth(0)
			}
			sub := r.Summary
			if r.Mine > 0 {
				sub = fmt.Sprintf(i18n.T("含你加的 %d 条 · %s", "%d of them yours · %s"), r.Mine, sub)
			}
			if r.Share > 0 && !r.Reject {
				sub += fmt.Sprintf(i18n.T(" · 约占今日 %d%%", " · about %d%% today"), int(r.Share*100+.5))
			}
			ui.Text(c, sub).FontSize(12).TextColor(p.mute).SingleLine().Grow(1).Basis(0).MinWidth(0).Tooltip(sub)
			if !imported && routes.Lockable(rid) && !u.policy(rid).Direct {
				u.lockPill(c, p, rid)
			}
		})
		if found && st.nameErr != "" && st.nameOf == rid {
			ui.Text(c, st.nameErr).FontSize(11.5).TextColor(p.signal).Padding(4, 0, 0, 22)
		}
		ui.Row(c.Key("tabs")).Gap(22).Margin(8, 0, 0, 0).Children(func() {
			count := ""
			switch {
			case imported:
				if g, ok := u.importedGroup(r); ok {
					count = fmt.Sprint(g.Rules)
				}
			case rid != routes.Default:
				count = fmt.Sprint(r.Rules)
			}
			u.detailTab(c, p, "", i18n.T("当前分组的代理策略", "This group's strategy"), "")
			u.detailTab(c, p, "rules", i18n.T("策略明细", "Rules"), count)
		})
	})
	if h.dtab == "rules" {
		u.groupRulesTab(c, p, r, all, group, found)
		return
	}
	u.groupPolicyTab(c, p, r, w)
}

// matchPlace is where group rid is tried, 第 n / m 个匹配, with the arrows
// that move it one place, as dragging it in the list does.
func (u *UI) matchPlace(c *ui.Context, p *pal, rid string, rest []RouteView) {
	if rid == routes.Default {
		kicker(c, p, i18n.T("兜底 · 最后匹配", "Fallback · tried last"))
		return
	}
	at := slices.IndexFunc(rest, func(r RouteView) bool { return r.ID == rid })
	if at < 0 {
		return
	}
	kicker(c, p, fmt.Sprintf(i18n.T("第 %d / %d 个匹配", "Tried %d of %d"), at+1, len(rest))).
		Tooltip(i18n.T("排在前面的先匹配；也可以在左边拖动", "Groups higher up are tried first; you can also drag them on the left"))
	movable := u.snap.Imported == nil && routes.Movable(rid)
	arrow := func(key string, glyph *ui.SVG, label string, to int) {
		b := ui.ButtonBase(c.Key(key)).Size(20, 20).Shrink(0).Radius(p.r(5)).Justify(ui.Center).AlignItems(ui.Center).Label(label).Tooltip(label)
		ok := movable && to >= 0 && to < len(rest) && routes.Movable(rest[to].ID)
		col := p.mute
		switch {
		case !ok:
			b.Disabled(true)
			col = p.faint.Alpha(.6)
		case b.Hovered():
			b.Background(p.hair2)
			col = p.ink
		}
		if ok {
			target := rest[to].ID
			b.OnClick(func() {
				u.changeRouting(func(s *settings.Settings) { s.Routing.MoveGroup(rid, target) }, nil)
			})
		}
		b.Children(func() { ui.Icon(c, glyph).Size(13, 13).TextColor(col) })
	}
	ui.Box(c).Width(4)
	arrow("up", arrowUpIcon, i18n.T("提前匹配", "Try earlier"), at-1)
	arrow("down", arrowDnIcon, i18n.T("推后匹配", "Try later"), at+1)
}

// detailTab is one of the detail's two tabs, underlined while chosen.
func (u *UI) detailTab(c *ui.Context, p *pal, key, label, count string) {
	h := &u.home
	on := h.dtab == key
	b := ui.ButtonBase(c.Key("tab:"+key)).Row().Gap(4).AlignItems(ui.Baseline).Padding(6, 0, 8, 0).BorderWidth(0, 0, 2, 0).
		BorderColor(ui.RGBA(0, 0, 0, 0)).Label(label)
	col, wgt := p.mute, 500
	switch {
	case on:
		b.BorderColor(p.ink)
		col, wgt = p.ink, 650
	case b.Hovered():
		col = p.ink2
	}
	b.OnClick(func() { h.dtab = key }).Children(func() {
		p.word(c, label).FontSize(12.5).FontWeight(wgt).TextColor(col).NoWrap()
		if count != "" {
			ui.Text(c, count).FontSize(10.5).FontFeatures("tnum").TextColor(p.mute).NoWrap()
		}
	})
}

// lockPill is the exit lock of the detail's header: chosen while the group
// is locked, the first lock said before it is put on (setLocked).
func (u *UI) lockPill(c *ui.Context, p *pal, rid string) {
	r := u.route(rid)
	on := u.shownSettings().Routing.Locked(rid)
	word, tip, col := i18n.T("出口锁定", "Exit lock"), lockSay(), p.ink2
	if on {
		word, col = i18n.T("已锁定出口", "Exit locked"), p.ink
	}
	if w, say := lockNow(r); on && w != "" { // refusing, or not holding: said, not only hinted
		word, tip, col = w, say, p.signal
	}
	b := ui.ButtonBase(c.Key("lock")).Row().Gap(5).AlignItems(ui.Center).Padding(4, 10).Radius(p.r(99)).Shrink(0).
		Label(i18n.T("出口锁定", "Exit lock")).Tooltip(tip)
	switch {
	case on:
		b.Background(p.ink.Alpha(.07)).Border(1, col)
	case b.Hovered():
		b.Border(1, p.ink)
	default:
		b.Border(1, p.hair)
	}
	b.OnClick(func() { u.setLocked(rid, !on) }).Children(func() {
		ui.Icon(c, lockIcon).Size(12, 12).Shrink(0).TextColor(col)
		p.word(c, word).FontSize(12).FontWeight(600).TextColor(col).NoWrap()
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
func (u *UI) policySeg(c *ui.Context, p *pal, rid string) {
	q := u.policy(rid)
	cur := q.Mode
	if q.Direct {
		cur = "direct"
	}
	locked := u.shownSettings().Routing.Locked(rid)
	ui.Row(c.Key("policy")).Padding(2).Radius(p.r(8)).Background(p.hair2).Children(func() {
		for _, t := range policyTypes() {
			key, label := t[0], t[1]
			on := cur == key
			b := ui.ButtonBase(c.Key(key)).Grow(1).Basis(0).MinWidth(0).Padding(5, 4).Radius(p.r(6)).Justify(ui.Center).Label(label)
			if on && !p.brackets() {
				b.Background(p.card).Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, .12))
			}
			col, wgt := p.ink, 500
			if on {
				wgt = 650
			}
			// A locked group never goes direct: its lock comes off first.
			if key == "direct" && locked && !on {
				b.Disabled(true).Tooltip(i18n.T("已锁定出口，先关掉出口锁定", "The exit is locked; turn the lock off first"))
				col = p.faint
			} else if !on && b.Hovered() {
				b.Background(p.hover)
			}
			picked(b, p, on).OnClick(func() { u.setPolicyType(rid, key) }).Children(func() {
				p.word(c, label).FontSize(12).FontWeight(wgt).TextColor(col).NoWrap()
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
		u.changeRouting(func(s *settings.Settings) {
			s.Routing.ChangePolicy(rid, func(q *routes.Policy) { q.Direct = false })
			s.Routing.SetStrategy(rid, key, cur)
		}, func() { u.app.closeRoute(rid) })
	}
}

// detailNote is a line of the detail on a quiet fill.
func detailNote(c *ui.Context, p *pal, text string) ui.Element {
	return ui.Text(c, text).FontSize(12).TextColor(p.ink2).Padding(9, 12).Radius(p.r(8)).Background(p.hair2)
}

// groupPolicyTab is the detail's 当前分组的代理策略: the strategy, then the
// nodes it chooses among.
func (u *UI) groupPolicyTab(c *ui.Context, p *pal, r RouteView, w float32) {
	rid := r.ID
	if im := u.snap.Imported; im != nil {
		// The config's kind is the strategy: its members can be changed.
		if g, ok := u.importedGroup(r); ok {
			ui.Column(c).Shrink(0).Padding(12, 22, 0, 22).Children(func() {
				detailNote(c, p, fmt.Sprintf(i18n.T("这个分组来自导入的配置「%s」，类型是%s。策略在配置文件里改；下面可以换成员节点。", "This group is from the imported config %s, of kind %s. Its strategy is changed in the config; its members can be changed below."), im.Name, groupKindWord(g.Kind)))
			})
		}
		u.groupPicker(c, p, r)
		return
	}
	if !routes.ChoosesExit(rid) {
		ui.Scroll(c.Key("pol:"+rid)).Grow(1).Basis(0).MinHeight(0).Padding(14, 22).Children(func() {
			if r.Reject {
				detailNote(c, p, i18n.T("命中这里规则的连接会被拒绝，不经过节点，所以没有节点策略。", "Connections matching the rules here are refused, with no node, so there's no node strategy."))
			} else {
				detailNote(c, p, i18n.T("这里的流量直接连接，不经过节点，所以没有节点策略。", "Traffic here connects directly, with no node, so there's no node strategy."))
			}
		})
		return
	}
	q := u.policy(rid)
	lead := func() {
		ui.Column(c.Key("lead")).Gap(10).Padding(12, 26, 12, 26).Children(func() {
			u.policySeg(c, p, rid)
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
			ui.Text(c, text).FontSize(12).TextColor(p.ink2).Padding(9, 12).Radius(p.r(8)).Background(p.warn.Alpha(.13))
		})
	}
	if q.Direct {
		ui.Scroll(c.Key("pol:" + rid)).Grow(1).Basis(0).MinHeight(0).Children(lead)
		return
	}
	u.nodePicker(c, p, rid, w, lead)
}

// groupRulesTab is the detail's 策略明细: the group's services and rules,
// as 路由组 edits them, or the imported config's, which only it changes.
func (u *UI) groupRulesTab(c *ui.Context, p *pal, r RouteView, all []routes.Route, group routes.Route, found bool) {
	if im := u.snap.Imported; im != nil {
		ui.Scroll(c.Key("rules:"+r.ID)).Grow(1).Basis(0).MinHeight(0).Padding(14, 22).Gap(8).Children(func() {
			detailNote(c, p, fmt.Sprintf(i18n.T("按「%s」自带的规则分流，共 %d 条 · 只读，在配置文件里修改。", "Routed by the rules %s comes with, %d of them · read-only, changed in the config."), im.Name, im.Rules))
			if g, ok := u.importedGroup(r); ok {
				what := i18n.T("没有规则直接指向这里", "No rule points here directly")
				if g.Rules > 0 {
					what = fmt.Sprintf(i18n.T("其中 %d 条规则指向「%s」", "%d of them point to %s"), g.Rules, g.Name)
				}
				ui.Text(c, what).FontSize(12).TextColor(p.mute).Padding(0, 2)
			}
		})
		return
	}
	if !found {
		return
	}
	st := &u.routes
	st.order = u.orderOf(u.shownSettings(), all)
	sc := ui.Scroll(c.Key("rules:"+r.ID)).Grow(1).Basis(0).MinHeight(0).Padding(12, 22, 18, 22)
	// 我添加的 keeps its place while the group shows, as in 路由组.
	mineUp := *ui.Local(sc, "mine-up", func() bool { return hasMine(group) })
	sc.Children(func() {
		u.groupServices(c, p, all, group, mineUp)
		if !routes.Fixed(group.ID) {
			u.groupDelete(c, p, all, group)
		}
	})
}

// ddButton is a dropdown: label and a chevron, opening the menu build fills.
func ddButton(c *ui.Context, p *pal, key, label string, build func(m *ui.Menu)) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Row().Gap(6).AlignItems(ui.Center).Padding(4, 10).Radius(p.r(7)).Border(1, p.hair).Shrink(0).Label(label)
	if b.Hovered() {
		b.BorderColor(p.ink)
	}
	b.Children(func() {
		p.word(c, label).FontSize(12).FontWeight(500).TextColor(p.ink).NoWrap()
		chevron(c, p.ink2, false)
	})
	b.PopoverMenuButton(func(m *ui.Menu) {
		m.MaxWidth(320)
		build(m)
	})
	return b
}

// scopePill is one of 自动最快's range choices in the look of 提供商's
// 自动更新: what it is, muted, what is chosen, and a chevron opening build.
func scopePill(c *ui.Context, p *pal, key, label, value string, build func(m *ui.Menu)) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Row().Gap(5).Padding(5, 9).Radius(p.r(7)).Border(1, p.hair2).AlignItems(ui.Center).Shrink(0).
		Label(label + " " + value)
	if b.Hovered() {
		b.BorderColor(p.ink)
	}
	b.Children(func() {
		p.word(c, label).FontSize(11.5).TextColor(p.mute).NoWrap()
		p.word(c, value).FontSize(12).FontWeight(600).TextColor(p.ink).NoWrap()
		chevron(c, p.mute, false)
	})
	b.PopoverMenuButton(func(m *ui.Menu) {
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
func (u *UI) regionMenu(c *ui.Context, p *pal, rid string, q routes.Policy) {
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
	scopePill(c, p, "regions-menu", i18n.T("地区", "Where"), label, func(m *ui.Menu) {
		if m.Item(i18n.T("全部地区", "All regions")).ID("all").Radio(len(q.Regions) == 0).Chosen() {
			u.changePolicy(rid, func(q *routes.Policy) { q.Regions = nil })
		}
		item := func(r string) {
			if m.Item(r).ID("r:" + r).Checked(slices.Contains(q.Regions, r)).Trailing(fmt.Sprint(inRange(r))).Chosen() {
				u.changePolicy(rid, func(q *routes.Policy) { q.Regions = toggled(q.Regions, r) })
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
	})
}

// providerMenu is 自动最快's 来源: the providers whose nodes it picks from,
// each with how many of its nodes the regions leave.
func (u *UI) providerMenu(c *ui.Context, p *pal, rid string, q routes.Policy) {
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
	scopePill(c, p, "providers-menu", i18n.T("来源", "From"), label, func(m *ui.Menu) {
		if m.Item(i18n.T("全部来源", "All sources")).ID("all").Radio(len(q.Providers) == 0).Chosen() {
			u.changePolicy(rid, func(q *routes.Policy) { q.Providers, q.ExceptProviders = nil, false })
		}
		m.Separator()
		for _, pv := range u.snap.Providers {
			if !pv.Enabled {
				continue
			}
			id := pv.ID
			if m.Item(pv.Name).ID("p:" + id).Checked(slices.Contains(q.Providers, id)).Trailing(fmt.Sprint(inRange(id))).Chosen() {
				u.changePolicy(rid, func(q *routes.Policy) {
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
				u.changePolicy(rid, func(q *routes.Policy) { q.ExceptProviders = false })
			}
			if m.Item(i18n.T("排除所选", "All but these")).ID("except").Radio(q.ExceptProviders).Chosen() {
				u.changePolicy(rid, func(q *routes.Policy) { q.ExceptProviders = true })
			}
		}
	})
}
