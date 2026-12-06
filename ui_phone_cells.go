package main

// The views of the phone's board that the desktop's do not fit
// (ui_phone_home.go): the strips a squeezed cell shows, and the open
// 分组策略, 谁在用 and 刚刚. The board itself, its boxes, the views
// crossing over and the pieces flying between them, is the desktop's
// u.cell; these are what it shows at a phone's places.
//
// 分组策略 open is its list; a group chosen, the list goes up into a strip
// of the groups, the chosen one marked, and the group shows under it in
// place, as the desktop's list narrows to a column beside the group: a
// press on another group in the strip shows it there. 谁在用 and 刚刚 open
// a row in its place, its details under it.

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// phoneStrip is cell id squeezed into a strip of the board, v the
// desktop's name for its shape ("strip" across the board, "mini" half of
// it): its title and what it holds, on one line; a press opens it (u.cell).
func (u *UI) phoneStrip(c *ui.Context, p *pal, id, v string) {
	kickAt = ui.Point{X: phoneX, Y: 19}
	ui.Row(c).Fill().Padding(0, phoneX).Gap(space2).AlignItems(ui.Center).Children(func() {
		value := func(s string, col ui.Color) {
			ui.Text(c, s).FontSize(13).TextColor(col).SingleLine().Ellipsis("…").Grow(1).Basis(0).MinWidth(0)
		}
		switch id {
		case "hero":
			// The exit, as the controls show it, and the switch: what the
			// controls are for, at hand.
			rid := u.phoneHeroRoute()
			headline, ex, ok, bad := u.heroHeadline(rid)
			col := p.ink
			if bad {
				col = p.signal
			}
			u.share(c, exitMatch{"default"}, "exit", func(c *ui.Context) ui.Element {
				text := func() {
					disp(ui.Text(c, headline), p).FontSize(16).FontWeight(700).TextColor(col).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0)
				}
				if ok {
					return flagged(c, p, ex, 16, text)
				}
				return ui.Row(c).Children(text)
			}).Grow(1).Shrink(1).Basis(0).MinWidth(0)
			_, dot, _, _ := u.phoneTakeoverState(p)
			ui.Box(c).Size(8, 8).Radius(p.r(4)).Background(dot).Shrink(0)
			u.heroSwitch(c, p)
		case "routes":
			cellKicker(c, p, "", i18n.T("分组策略", "Route groups")).Shrink(0)
			n := len(u.phoneGroupsShown())
			if u.devNetsShown() {
				n++
			}
			value(fmt.Sprintf(i18n.T("%d 组", "%d groups"), n), p.mute)
		case "apps":
			cellKicker(c, p, "", i18n.T("谁在用", "Who's using it")).Shrink(0)
			value(fmt.Sprint(u.tick.Active), p.ink)
		case "events":
			cellKicker(c, p, "", i18n.T("刚刚", "Just now")).Shrink(0)
			if v == "strip" {
				if evs := u.events(); len(evs) > 0 {
					value(evs[0].Text, p.ink2)
				}
			}
		}
	})
}

// phoneCellExpanded is cell id open, w wide: the desktop's open view, or
// the phone's own; along its top, a handle that pulled down folds it.
func (u *UI) phoneCellExpanded(c *ui.Context, p *pal, id string, w float32) {
	ui.Column(c).Fill().Children(func() {
		switch id {
		case "routes":
			u.phoneRoutesExpanded(c, p, w)
		case "apps":
			u.phoneAppsExpanded(c, p)
		case "events":
			u.phoneEventsExpanded(c, p)
		default:
			u.heroExpanded(c, p, w)
		}
	})
	u.phoneCellGrab(c, p, w)
}

// phoneCellGrab is the open cell's handle: pulled down far enough, or
// thrown, the cell folds.
func (u *UI) phoneCellGrab(c *ui.Context, p *pal, w float32) {
	ph := &u.phone
	g := ui.Box(c.Key("grab")).Absolute().Left(0).Top(0).Width(max(0, w-64)).Height(14).AccessHidden(true)
	if _, dy, ok := g.Dragged(); ok && dy != 0 {
		ph.dragging = true
	}
	if _, vy, ok := g.DragEnded(); ok {
		ph.dragging = false
		if vy > 300 {
			u.phoneFold()
		}
	}
	g.Children(func() {
		ui.Box(c).Absolute().Left(w/2-18).Top(5).Size(36, 4).Radius(2).Background(p.ink.Alpha(.18))
	})
}

// phoneRoutesExpanded is 分组策略 open: the groups' list, or, a group
// chosen (home.sub), the strip of groups over the group, in place.
func (u *UI) phoneRoutesExpanded(c *ui.Context, p *pal, w float32) {
	h := &u.home
	h.listFrom = 0 // the desktop's list narrowing to its column: not here
	sel := h.sub
	if sel != "" && u.route(sel).ID == "" {
		if _, ok := innerGroup(u.innerGroups(), sel); !ok {
			sel = ""
		}
	}
	if sel != "" && u.routes.group != sel {
		// Chosen from without (the controls' 换节点 sets home.sub alone):
		// open it as a press in the list does.
		h.sub = ""
		u.openGroup(sel)
	}
	box := ui.Box(c.Key("routes-x")).Fill().Clip()
	target := float32(0)
	if sel != "" {
		target = 1
	}
	// The list goes up into the strip as the group comes in under it, on
	// the desktop's motion; as the desktop's views cross over, the one
	// going fades out quickly (leaveFade) and the one coming opens only as
	// it goes, so that the two never show over each other.
	t := box.AnimateTo("group", target, motion)
	open := motion
	open.Delay = 50 * time.Millisecond
	listAnim, groupAnim := open, leaveFade
	if sel != "" {
		listAnim, groupAnim = leaveFade, open
	}
	lq := box.AnimateTo("list-show", 1-target, listAnim)
	gq := box.AnimateTo("group-show", target, groupAnim)
	if sel != "" {
		gq = min(gq, max(0, 1-2*lq))
	} else {
		lq = min(lq, max(0, 1-2*gq))
	}
	shown := sel
	if shown == "" {
		shown = u.phone.groupShown // the group going, while it goes
	}
	u.phone.groupShown = shown
	box.Children(func() {
		if shown != "" && (sel != "" || gq > .001) {
			g := ui.Column(c.Key("group-view")).Absolute().Fill().Background(p.sheet)
			if sel == "" {
				g.IgnoreInput(true)
			}
			g.Opacity(gq*gq).Translate(0, 12*(1-t)).Children(func() {
				u.phoneGroupStrip(c, p, shown)
				ui.Column(c.Key("detail:" + shown)).Grow(1).Basis(0).MinHeight(0).
					Transition(ui.ElementTransition{Animation: &motion, Enter: &ui.Motion{X: 24}, Exit: &ui.Motion{X: -24}}).
					Children(func() { u.routesPhoneDetail(c, p, shown) })
			})
		}
		if sel == "" || lq > .001 {
			l := ui.Column(c.Key("list-view")).Absolute().Fill()
			if sel != "" {
				l.IgnoreInput(true).AccessHidden(true)
			}
			l.Translate(0, -40*t).Opacity((1 - t) * (1 - t)).Children(func() {
				u.detailHead(c, p, "routes", i18n.T("分组策略", "Route groups"), func() {
					detailTitle(c, p, i18n.T("按顺序匹配", "Matched in order"))
				}, nil)
				// The groups' whole management, in place: every group, those
				// only other groups use apart, new and reorder; a group shows
				// here (phoneGroupInPlace). The settings' list.
				u.routesPhoneList(c, p)
			})
		}
	})
	if sel == "" && gq <= .001 {
		u.phone.groupShown = ""
	}
}

// phoneGroupStrip is the list gone up: the cell's title and, in the
// groups' order, one chip each, sel marked; a press shows another, 全部
// the list again.
func (u *UI) phoneGroupStrip(c *ui.Context, p *pal, sel string) {
	h := &u.home
	// Back, before the title: to the list, or to the controls when 换节点
	// opened the group (as Android's back, phoneEscape). The title sits
	// after it, where the kicker flies to. It is a finger's square, pulled
	// out to keep the title where a smaller one put it.
	const backW, backPull = ctlTouch, 18
	kickAt = ui.Point{X: phoneX + backW - backPull + 2, Y: 16}
	// The chips take a finger's height and show ctlTouchFace of it: the
	// gap and the foot are less by the rest, as their faces stood before.
	chipRoom := float32(ctlTouch-ctlTouchFace) / 2
	ui.Column(c.Key("group-strip")).Shrink(0).Gap(8-chipRoom).Padding(16, 0, 10-chipRoom, 0).BorderWidth(0, 0, 1, 0).BorderColor(p.hair).Background(p.paper).Children(func() {
		ui.Row(c).Padding(0, phoneX).AlignItems(ui.Center).Gap(2).Children(func() {
			label := i18n.T("返回分组列表", "Back to the groups")
			if u.phone.groupDirect {
				label = i18n.T("返回主控", "Back to Control")
			}
			back := ui.ButtonBase(c.Key("group-back")).Size(backW, backW).Margin(-14, 0, -14, -backPull).Radius(p.r(backW / 2)).
				AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Label(label).OnClick(u.phoneEscape)
			if back.Pressed() {
				back.Background(p.hair2)
			}
			back.Children(func() { phoneChevron(c, p.ink, true) })
			cellKicker(c, p, "routes", i18n.T("分组策略", "Route groups"))
			ui.Spacer(c)
			iconBtn(c.Key("collapse"), p, "×", 18, i18n.T("收起", "Collapse")).Size(ctlTouch, ctlTouch).Margin(-16, -14, -16, 0).OnClick(u.phoneFold)
		})
		ui.ScrollHorizontal(c.Key("group-chips")).Shrink(0).Children(func() {
			ui.Row(c).Gap(6).Padding(0, phoneX).Children(func() {
				chip := func(key, label string, col ui.Color, on bool, press func()) {
					b := ui.ButtonBase(c.Key(key)).Row().Padding(0, 12).Gap(6).AlignItems(ui.Center).Shrink(0).
						Label(label).Checked(on).OnClick(press)
					fill, edge, ew := ui.Color{}, p.hair, float32(1)
					if on {
						fill, edge, ew = p.card, p.ink, 1.5
					} else if b.Pressed() {
						fill = p.hair2
					}
					touchFace(b, ctlTouchFace, fill, edge, ew, ctlTouchFace/2)
					b.Children(func() {
						if col != (ui.Color{}) {
							swatch(c, col, 8).Shrink(0)
						}
						t := ui.Text(c, label).FontSize(13).FontWeight(500).TextColor(p.ink).NoWrap()
						if on {
							t.FontWeight(700)
						}
					})
				}
				chip("all", i18n.T("全部", "All"), ui.Color{}, false, func() { h.sub, u.phone.groupDirect = "", false })
				rest, other, hasOther := u.matchOrder()
				if hasOther {
					rest = append(rest, other)
				}
				for _, r := range rest {
					rid := r.ID
					chip("g:"+rid, r.Name, p.routeColor(rid), rid == sel, func() { u.openGroup(rid) })
				}
				for _, g := range u.innerGroups() {
					rid := "g:" + g.Name
					col := p.hair
					if g.Route != "" {
						col = p.routeColor(g.Route)
					}
					chip(rid, g.Name, col, rid == sel, func() { u.openGroup(rid) })
				}
			})
		})
	})
}

// phoneAppsExpanded is 谁在用 open: the apps, busiest first; a press opens
// an app's row in its place, with what it moves and where.
func (u *UI) phoneAppsExpanded(c *ui.Context, p *pal) {
	apps := u.tick.Apps
	u.detailHead(c, p, "apps", i18n.T("谁在用", "Who's using it"), func() { detailTitle(c, p, i18n.T("应用", "Apps")) }, func() {
		btn(c, p, i18n.T("活动 →", "Activity →")).OnClick(func() { u.act.showAllConns(); u.page = "activity" })
	})
	scrollShares(ui.Scroll(c.Key("apps-x")).Grow(1).Basis(0).MinHeight(0).Padding(6, 0, 18, 0), func() {
		ui.Column(c).Padding(0, phoneX).Children(func() { u.lanCards(c, p) })
		for _, a := range apps {
			a := a
			key := "app:" + a.App
			open := u.phone.row == key
			row := phoneRow(c.Key(key), p).FillWidth().Label(a.App).Checked(open).OnClick(func() { u.phoneToggleRow(key) })
			row.Children(func() {
				u.share(c, appMatch{a.App}, key, func(c *ui.Context) ui.Element {
					return ui.Text(c, a.App).FontSize(15).FontWeight(700).TextColor(p.ink).MaxLines(1).Ellipsis("…")
				}).Shrink(1).MinWidth(0).MaxWidth(150)
				ui.Text(c, a.Host).FontSize(12).TextColor(p.mute).Grow(1).Basis(0).MinWidth(0).SingleLine().Ellipsis("…")
				ui.Text(c, fmtRate(a.Down)).FontSize(13).FontFeatures("tnum").TextColor(p.ink).NoWrap().Shrink(0)
				phoneChevron(c, p.faint, false).Rotate(phoneChevronTurn(open))
			})
			u.phoneRowDetail(c, p, key, open, func() {
				phoneFact(c, p, i18n.T("下载 / 上传", "Down / up"), func() {
					phoneFactText(c, p, fmtRate(a.Down)+" ↓  "+fmtRate(a.Up)+" ↑").FontFeatures("tnum")
				})
				phoneFact(c, p, i18n.T("连接", "Connections"), func() { phoneFactText(c, p, fmt.Sprint(a.Conns)) })
				if a.Host != "" {
					phoneFact(c, p, i18n.T("最忙的去处", "Busiest to"), func() { phoneFactText(c, p, a.Host) })
				}
				u.phoneGroupFact(c, p, a.Route)
				ui.Row(c).Padding(space2, phoneX, space3, phoneX).Children(func() {
					phoneBtn(c.Key("app-conns"), p, i18n.T("在活动中查看它的连接 →", "Its connections in Activity →"), false).OnClick(func() {
						u.act.filterApp(a.App)
						u.page = "activity"
					})
				})
			})
		}
		if len(apps) == 0 {
			ui.Text(c, i18n.T("现在没有经过 Bowel 的连接", "No connections through Bowel right now")).FontSize(13).TextColor(p.mute).Padding(20, phoneX)
		}
	})
}

// phoneEventsExpanded is 刚刚 open: the events, newest first; a press
// opens one's row in its place, with how it went and where.
func (u *UI) phoneEventsExpanded(c *ui.Context, p *pal) {
	u.detailHead(c, p, "events", i18n.T("刚刚", "Just now"), func() { detailTitle(c, p, i18n.T("实时事件", "Live events")) }, func() {
		btn(c.Key("all-conns"), p, i18n.T("全部连接 →", "All connections →")).OnClick(func() { u.act.showAllConns(); u.page = "activity" })
	})
	scrollShares(ui.Scroll(c.Key("events-x")).Grow(1).Basis(0).MinHeight(0).Padding(6, 0, 8, 0), func() {
		for i, ev := range u.events() {
			ev := ev
			key := fmt.Sprintf("ev:%d:%d", ev.Time.UnixNano(), i)
			open := u.phone.row == key
			row := phoneRow(c.Key(key), p).FillWidth().MinHeight(44).Label(ev.Text).Checked(open).OnClick(func() { u.phoneToggleRow(key) })
			row.Children(func() {
				ui.Column(c).Grow(1).Basis(0).MinWidth(0).Children(func() { u.eventLine(c, p, ev, i) })
				phoneChevron(c, p.faint, false).Rotate(phoneChevronTurn(open))
			})
			u.phoneRowDetail(c, p, key, open, func() {
				phoneFact(c, p, i18n.T("时间", "Time"), func() { phoneFactText(c, p, ev.Time.Format(time.TimeOnly)).FontFeatures("tnum") })
				phoneFact(c, p, i18n.T("结果", "Result"), func() {
					word, dot := i18n.T("已连上", "Connected"), p.good
					if ev.Failed {
						word, dot = i18n.T("失败", "Failed"), p.signal
					}
					ui.Box(c).Size(8, 8).Radius(p.r(4)).Background(dot).Shrink(0)
					phoneFactText(c, p, word)
				})
				node := ev.Node
				if node == "" {
					node = i18n.T("直接连接", "Direct")
				}
				phoneFact(c, p, i18n.T("出口", "Exit"), func() { phoneFactText(c, p, node) })
				u.phoneGroupFact(c, p, ev.Route)
				ui.Row(c).Padding(space2, phoneX, space3, phoneX).Children(func() {
					phoneBtn(c.Key("event-log"), p, i18n.T("完整日志 →", "Full log →"), false).OnClick(func() {
						u.act.showLogs()
						u.page = "activity"
					})
				})
			})
		}
	})
	ui.Column(c).Padding(0, phoneX, 14, phoneX).Children(func() { u.eventsFoot(c, p) })
}

// phoneToggleRow opens row key in its place, or shuts it if it is open;
// one at a time.
func (u *UI) phoneToggleRow(key string) {
	if u.phone.row == key {
		u.phone.row = ""
		return
	}
	u.phone.row = key
}

// phoneChevronTurn is how far a row's chevron turns: down while the row is
// open.
func phoneChevronTurn(open bool) float32 {
	if open {
		return 90
	}
	return 0
}

// phoneRowDetail is a row's details, opening under it as it opens and
// closing as it does.
func (u *UI) phoneRowDetail(c *ui.Context, p *pal, key string, open bool, body func()) {
	if !open {
		return
	}
	ui.Column(c.Key(key+"/detail")).Background(p.paper).BorderWidth(0, 0, 1, 0).BorderColor(p.hair2).
		Transition(ui.ElementTransition{Animation: &motion, Enter: &ui.Motion{Collapse: true}, Exit: &ui.Motion{Collapse: true}}).
		Children(body)
}

// phoneFact is a line of a row's details: what, and its value.
func phoneFact(c *ui.Context, p *pal, what string, value func()) {
	ui.Row(c).MinHeight(44).Padding(space1, phoneX).Gap(space3).AlignItems(ui.Center).Children(func() {
		ui.Text(c, what).FontSize(13).TextColor(p.mute).Width(84).Shrink(0)
		ui.Row(c).Grow(1).Basis(0).MinWidth(0).Gap(space2).AlignItems(ui.Center).Children(value)
	})
}

func phoneFactText(c *ui.Context, p *pal, s string) ui.Element {
	return ui.Text(c, s).FontSize(14).TextColor(p.ink).MaxLines(2).Ellipsis("…").Shrink(1).MinWidth(0)
}

// phoneGroupFact is the group a row's traffic goes through: a press opens
// 分组策略 on it, in place.
func (u *UI) phoneGroupFact(c *ui.Context, p *pal, rid string) {
	rv := u.route(rid)
	if rv.ID == "" {
		return
	}
	b := phoneRow(c.Key("fact-group"), p).FillWidth().MinHeight(44).Label(i18n.T("路由组", "Route group") + " " + rv.Name).OnClick(func() { u.phoneOpenCell("routes", rid) })
	b.Children(func() {
		ui.Text(c, i18n.T("路由组", "Route group")).FontSize(13).TextColor(p.mute).Width(84).Shrink(0)
		swatch(c, p.routeColor(rid), 9).Shrink(0)
		phoneFactText(c, p, rv.Name).Grow(1).Basis(0)
		phoneChevron(c, p.faint, false)
	})
}
