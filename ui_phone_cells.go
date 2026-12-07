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

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// phoneStrip is cell id squeezed into a strip of the board, v the
// desktop's name for its shape ("strip" across the board, "mini" half of
// it): its title and what it holds, on one line; a press opens it (u.cell).
func (u *UI) phoneStrip(p *pal, id, v string) {
	kickAt = ui.Point{X: phoneX, Y: 19}
	ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(0, phoneX), style.Gap(space2), style.Align(style.Center)).Children(func() {
		value := func(s string, col style.Color) {
			ui.Text(s).Style(style.FontSize(13), style.TextColor(col), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.Basis(0), style.MinWidth(0))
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
			u.share(exitMatch{"default"}, "exit", func() ui.Element {
				text := func() {
					// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					disp(ui.Text(headline), p).Style(style.FontSize(16), style.FontWeight(700), style.TextColor(col), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
				}
				if ok {
					return flagged(p, ex, 16, text)
				}
				return ui.Row().Children(text)
			}).Style(style.Grow(1), style.Shrink(1), style.Basis(0), style.MinWidth(0))
			_, dot, _, _ := u.phoneTakeoverState(p)
			// TODO(mygo 1.0): .Radius(p.r(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(dot) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Size(8, 8).Style(style.Radius(p.r(4)), style.Background(dot), style.NoShrink(true))
			u.heroSwitch(p)
		case "routes":
			cellKicker(p, "", i18n.T("分组策略", "Route groups")).Style(style.NoShrink(true))
			n := len(u.phoneGroupsShown())
			if u.devNetsShown() {
				n++
			}
			value(fmt.Sprintf(i18n.T("%d 组", "%d groups"), n), p.mute)
		case "apps":
			cellKicker(p, "", i18n.T("谁在用", "Who's using it")).Style(style.NoShrink(true))
			value(fmt.Sprint(u.tick.Active), p.ink)
		case "events":
			cellKicker(p, "", i18n.T("刚刚", "Just now")).Style(style.NoShrink(true))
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
func (u *UI) phoneCellExpanded(p *pal, id string, w float32) {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		switch id {
		case "routes":
			u.phoneRoutesExpanded(p, w)
		case "apps":
			u.phoneAppsExpanded(p)
		case "events":
			u.phoneEventsExpanded(p)
		default:
			u.heroExpanded(p, w)
		}
	})
	u.phoneCellGrab(p, w)
}

// phoneCellGrab is the open cell's handle: pulled down far enough, or
// thrown, the cell folds.
func (u *UI) phoneCellGrab(p *pal, w float32) {
	ph := &u.phone
	g := ui.Box().Key("grab").Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(max(0, w-64)), style.Height(14)).AccessHidden(true)
	// TODO(mygo 1.0): Dragged is gone: .OnPointer gets the moves of a press on the element (Kind ui.PointerMove, X and Y in its box) wherever the pointer goes; .Draggable(offset, ui.DraggableOptions{…}) moves it with a *ui.Signal[ui.Point]
	if _, dy, ok := g.Dragged(); ok && dy != 0 {
		ph.dragging = true
	}
	// TODO(mygo 1.0): DragEnded() is gone: use .OnDragging(func(bool) { … })
	if _, vy, ok := g.DragEnded(); ok {
		ph.dragging = false
		if vy > 300 {
			u.phoneFold()
		}
	}
	g.Children(func() {
		// TODO(mygo 1.0): .Background(p.ink.Alpha(.18)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Position(style.Absolute), style.Left(w/2-18), style.Top(5), style.Radius(2), style.Background(p.ink.Alpha(.18))).Size(36, 4)
	})
}

// phoneRoutesExpanded is 分组策略 open: the groups' list, or, a group
// chosen (home.sub), the strip of groups over the group, in place.
func (u *UI) phoneRoutesExpanded(p *pal, w float32) {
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
	box := ui.Box().Key("routes-x").Style(style.Width(style.Fill), style.Height(style.Fill), style.Overflow(style.Clip))
	target := float32(0)
	if sel != "" {
		target = 1
	}
	// The list goes up into the strip as the group comes in under it, on
	// the desktop's motion; as the desktop's views cross over, the one
	// going fades out quickly (leaveFade) and the one coming opens only as
	// it goes, so that the two never show over each other.
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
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
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if shown != "" && (sel != "" || gq > .001) {
			// TODO(mygo 1.0): .Background(p.sheet) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			g := ui.Column().Key("group-view").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Background(p.sheet))
			if sel == "" {
				g.IgnoreInput(true)
			}
			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			g.Style(ui.LiveOpacity(gq*gq)).Translate(0, 12*(1-t)).Children(func() {
				u.phoneGroupStrip(p, shown)
				// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
				// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
				// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
				ui.Column().Key("detail:"+shown).Style(style.Grow(1), style.Basis(0), style.MinHeight(0)).
					Transition(ui.ElementTransition{Animation: &motion, Enter: &ui.Motion{X: 24}, Exit: &ui.Motion{X: -24}}).
					Children(func() { u.routesPhoneDetail(p, shown) })
			})
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if sel == "" || lq > .001 {
			l := ui.Column().Key("list-view").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill))
			if sel != "" {
				l.IgnoreInput(true).AccessHidden(true)
			}
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			l.Translate(0, -40*t).Style(ui.LiveOpacity((1 - t) * (1 - t))).Children(func() {
				u.detailHead(p, "routes", i18n.T("分组策略", "Route groups"), func() {
					detailTitle(p, i18n.T("按顺序匹配", "Matched in order"))
				}, nil)
				// The groups' whole management, in place: every group, those
				// only other groups use apart, new and reorder; a group shows
				// here (phoneGroupInPlace). The settings' list.
				u.routesPhoneList(p)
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
func (u *UI) phoneGroupStrip(p *pal, sel string) {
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
	// TODO(mygo 1.0): .Gap(8 - chipRoom) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(10 - chipRoom) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .BorderColor(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(p.paper) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("group-strip").Style(style.NoShrink(true), style.Gap(8-chipRoom), style.Padding(16, 0, 10-chipRoom, 0), style.BorderColor(p.hair), style.Background(p.paper), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		ui.Row().Style(style.Padding(0, phoneX), style.Align(style.Center), style.Gap(2)).Children(func() {
			label := i18n.T("返回分组列表", "Back to the groups")
			if u.phone.groupDirect {
				label = i18n.T("返回主控", "Back to Control")
			}
			// TODO(mygo 1.0): .Radius(p.r(backW / 2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			back := ui.ButtonBase().Key("group-back").Size(backW, backW).Style(style.Margin(-14, 0, -14, -backPull), style.Radius(p.r(backW/2)), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Label(label).OnClick(u.phoneEscape)
			// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
			if back.Pressed() {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				back.Background(p.hair2)
			}
			back.Children(func() { phoneChevron(p.ink, true) })
			cellKicker(p, "routes", i18n.T("分组策略", "Route groups"))
			ui.Spacer()
			// TODO(mygo 1.0): iconBtn no longer takes a context: give the key to the element it makes with .Key
			iconBtn(p, "×", 18, i18n.T("收起", "Collapse")).Size(ctlTouch, ctlTouch).Style(style.Margin(-16, -14, -16, 0)).OnClick(u.phoneFold)
		})
		ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.NoShrink(true)).Key("group-chips").Children(func() {
			ui.Row().Style(style.Gap(6), style.Padding(0, phoneX)).Children(func() {
				chip := func(key, label string, col style.Color, on bool, press func()) {
					b := ui.ButtonBase().Key(key).Style(style.Direction(style.Horizontal), style.Padding(0, 12), style.Gap(6), style.Align(style.Center), style.NoShrink(true)).
						Label(label).Checked(on).OnClick(press)
					fill, edge, ew := style.Color{}, p.hair, float32(1)
					// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
					if on {
						fill, edge, ew = p.card, p.ink, 1.5
					} else if b.Pressed() {
						fill = p.hair2
					}
					touchFace(b, ctlTouchFace, fill, edge, ew, ctlTouchFace/2)
					b.Children(func() {
						if col != (style.Color{}) {
							swatch(col, 8).Style(style.NoShrink(true))
						}
						// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						t := ui.Text(label).Style(style.FontSize(13), style.FontWeight(500), style.TextColor(p.ink), style.NoWrap(true))
						if on {
							// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
							t.FontWeight(700)
						}
					})
				}
				chip("all", i18n.T("全部", "All"), style.Color{}, false, func() { h.sub, u.phone.groupDirect = "", false })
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
func (u *UI) phoneAppsExpanded(p *pal) {
	apps := u.tick.Apps
	u.detailHead(p, "apps", i18n.T("谁在用", "Who's using it"), func() { detailTitle(p, i18n.T("应用", "Apps")) }, func() {
		btn(p, i18n.T("活动 →", "Activity →")).OnClick(func() { u.act.showAllConns(); u.page = "activity" })
	})
	scrollShares(ui.ScrollView().Key("apps-x").Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Padding(6, 0, 18, 0)), func() {
		ui.Column().Style(style.Padding(0, phoneX)).Children(func() { u.lanCards(p) })
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, a := range apps {
			a := a
			key := "app:" + a.App
			open := u.phone.row == key
			// TODO(mygo 1.0): phoneRow no longer takes a context: give the key to the element it makes with .Key
			row := phoneRow(p).Style(style.Width(style.Fill)).Label(a.App).Checked(open).OnClick(func() { u.phoneToggleRow(key) })
			row.Children(func() {
				u.share(appMatch{a.App}, key, func() ui.Element {
					// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					return ui.Text(a.App).Style(style.FontSize(15), style.FontWeight(700), style.TextColor(p.ink), style.MaxLines(1), style.Ellipsis("…"))
				}).Style(style.Shrink(1), style.MinWidth(0), style.MaxWidth(150))
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(a.Host).Style(style.FontSize(12), style.TextColor(p.mute), style.Grow(1), style.Basis(0), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
				// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(fmtRate(a.Down)).Style(style.FontSize(13), style.FontFeatures("tnum"), style.TextColor(p.ink), style.NoWrap(true), style.NoShrink(true))
				// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
				phoneChevron(p.faint, false).Rotate(phoneChevronTurn(open))
			})
			u.phoneRowDetail(p, key, open, func() {
				phoneFact(p, i18n.T("下载 / 上传", "Down / up"), func() {
					phoneFactText(p, fmtRate(a.Down)+" ↓  "+fmtRate(a.Up)+" ↑").Style(style.FontFeatures("tnum"))
				})
				phoneFact(p, i18n.T("连接", "Connections"), func() { phoneFactText(p, fmt.Sprint(a.Conns)) })
				if a.Host != "" {
					phoneFact(p, i18n.T("最忙的去处", "Busiest to"), func() { phoneFactText(p, a.Host) })
				}
				u.phoneGroupFact(p, a.Route)
				ui.Row().Style(style.Padding(space2, phoneX, space3, phoneX)).Children(func() {
					// TODO(mygo 1.0): phoneBtn no longer takes a context: give the key to the element it makes with .Key
					phoneBtn(p, i18n.T("在活动中查看它的连接 →", "Its connections in Activity →"), false).OnClick(func() {
						u.act.filterApp(a.App)
						u.page = "activity"
					})
				})
			})
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(apps) == 0 {
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("现在没有经过 Bowel 的连接", "No connections through Bowel right now")).Style(style.FontSize(13), style.TextColor(p.mute), style.Padding(20, phoneX))
		}
	})
}

// phoneEventsExpanded is 刚刚 open: the events, newest first; a press
// opens one's row in its place, with how it went and where.
func (u *UI) phoneEventsExpanded(p *pal) {
	u.detailHead(p, "events", i18n.T("刚刚", "Just now"), func() { detailTitle(p, i18n.T("实时事件", "Live events")) }, func() {
		// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
		btn(p, i18n.T("全部连接 →", "All connections →")).OnClick(func() { u.act.showAllConns(); u.page = "activity" })
	})
	scrollShares(ui.ScrollView().Key("events-x").Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Padding(6, 0, 8, 0)), func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i, ev := range u.events() {
			ev := ev
			key := fmt.Sprintf("ev:%d:%d", ev.Time.UnixNano(), i)
			open := u.phone.row == key
			// TODO(mygo 1.0): phoneRow no longer takes a context: give the key to the element it makes with .Key
			row := phoneRow(p).Style(style.Width(style.Fill), style.MinHeight(44)).Label(ev.Text).Checked(open).OnClick(func() { u.phoneToggleRow(key) })
			row.Children(func() {
				ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() { u.eventLine(p, ev, i) })
				// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
				phoneChevron(p.faint, false).Rotate(phoneChevronTurn(open))
			})
			u.phoneRowDetail(p, key, open, func() {
				phoneFact(p, i18n.T("时间", "Time"), func() { phoneFactText(p, ev.Time.Format(time.TimeOnly)).Style(style.FontFeatures("tnum")) })
				phoneFact(p, i18n.T("结果", "Result"), func() {
					word, dot := i18n.T("已连上", "Connected"), p.good
					if ev.Failed {
						word, dot = i18n.T("失败", "Failed"), p.signal
					}
					// TODO(mygo 1.0): .Radius(p.r(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(dot) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Size(8, 8).Style(style.Radius(p.r(4)), style.Background(dot), style.NoShrink(true))
					phoneFactText(p, word)
				})
				node := ev.Node
				if node == "" {
					node = i18n.T("直接连接", "Direct")
				}
				phoneFact(p, i18n.T("出口", "Exit"), func() { phoneFactText(p, node) })
				u.phoneGroupFact(p, ev.Route)
				ui.Row().Style(style.Padding(space2, phoneX, space3, phoneX)).Children(func() {
					// TODO(mygo 1.0): phoneBtn no longer takes a context: give the key to the element it makes with .Key
					phoneBtn(p, i18n.T("完整日志 →", "Full log →"), false).OnClick(func() {
						u.act.showLogs()
						u.page = "activity"
					})
				})
			})
		}
	})
	ui.Column().Style(style.Padding(0, phoneX, 14, phoneX)).Children(func() { u.eventsFoot(p) })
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
func (u *UI) phoneRowDetail(p *pal, key string, open bool, body func()) {
	if !open {
		return
	}
	// TODO(mygo 1.0): .Background(p.paper) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
	// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	ui.Column().Key(key+"/detail").Style(style.Background(p.paper), style.BorderColor(p.hair2), style.BorderWidth(0, 0, 1, 0)).
		Transition(ui.ElementTransition{Animation: &motion, Enter: &ui.Motion{Collapse: true}, Exit: &ui.Motion{Collapse: true}}).
		Children(body)
}

// phoneFact is a line of a row's details: what, and its value.
func phoneFact(p *pal, what string, value func()) {
	ui.Row().Style(style.MinHeight(44), style.Padding(space1, phoneX), style.Gap(space3), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(what).Style(style.FontSize(13), style.TextColor(p.mute), style.Width(84), style.NoShrink(true))
		ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(space2), style.Align(style.Center)).Children(value)
	})
}

func phoneFactText(p *pal, s string) ui.Element {
	// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	return ui.Text(s).Style(style.FontSize(14), style.TextColor(p.ink), style.MaxLines(2), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
}

// phoneGroupFact is the group a row's traffic goes through: a press opens
// 分组策略 on it, in place.
func (u *UI) phoneGroupFact(p *pal, rid string) {
	rv := u.route(rid)
	if rv.ID == "" {
		return
	}
	// TODO(mygo 1.0): phoneRow no longer takes a context: give the key to the element it makes with .Key
	b := phoneRow(p).Style(style.Width(style.Fill), style.MinHeight(44)).Label(i18n.T("路由组", "Route group") + " " + rv.Name).OnClick(func() { u.phoneOpenCell("routes", rid) })
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(i18n.T("路由组", "Route group")).Style(style.FontSize(13), style.TextColor(p.mute), style.Width(84), style.NoShrink(true))
		swatch(p.routeColor(rid), 9).Style(style.NoShrink(true))
		phoneFactText(p, rv.Name).Style(style.Grow(1), style.Basis(0))
		phoneChevron(p.faint, false)
	})
}
