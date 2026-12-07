package main

// 手机上的路由组：设置 → 路由组推进来的列表（/settings/routes），一行一个
// 路由组，点了推进它的详情（/settings/routes/{id}，就是桌面右边那一栏）。
// 桌面靠拖动排顺序；手机上底部「调整顺序」打开后每行出现 ↑ ↓，按一下
// 移一格。桌面宽度下不画这里的东西。设计稿：prototype/mobile-v2.html 的
// subContent('routes')。

import (
	"fmt"
	"net/url"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

func init() {
	phonePage("/settings/routes", func(u *UI, p *pal, r *ui.Route) {
		r.Title(i18n.T("路由组", "Route groups"))
		u.routesPhoneList(p)
	})
	phonePage("/settings/routes/{id}", func(u *UI, p *pal, r *ui.Route) {
		id, err := url.PathUnescape(r.Param("id"))
		if err != nil {
			id = r.Param("id")
		}
		r.Title(u.routesPhoneTitle(id))
		if u.phoneShown(r) && u.home.sub != id {
			u.openGroup(id)
		}
		u.routesPhoneDetail(p, id)
	})
}

// routesPhoneOpen 打开路由组 rid 的详情页。
func (u *UI) routesPhoneOpen(rid string) {
	u.home.sub = "" // as openRoutes: the group opens afresh
	u.openGroup(rid)
	u.phonePush("/home/group/" + url.PathEscape(rid)) // the shell's page of it (ui_phone_home.go)
}

// routesPhoneList 是路由组的列表：从上往下匹配的说明，开发者网络，一行一个
// 路由组（颜色、名字、出口、延迟），其他流量在最后；底部是调整顺序和新建。
func (u *UI) routesPhoneList(p *pal) {
	rest, other, hasOther := u.matchOrder()
	inner := u.innerGroups()
	imported := u.snap.Imported != nil
	if !imported {
		s := u.shownSettings()
		u.routes.order = u.orderOf(s, routes.Build(s.Routing, s.Rules))
	}
	sorting := u.routes.phoneSort && !imported
	ui.Column().Style(style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() {
		ui.ScrollView().Key("phone-routes").Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Padding(0, 0, space4, 0)).Children(func() {
			ui.Column().Style(style.Padding(0, phoneX)).Children(func() { u.routesTop(p) })
			note := i18n.T("从上到下匹配：第一个有规则能认出这个连接的路由组决定它走哪里。", "Tried from the top down: the first group with a rule that knows a connection decides where it goes.")
			if imported {
				note = i18n.T("用的是这份配置自己的路由组，从上往下匹配。", "This config's own route groups are in use, tried top down.")
			} else if sorting {
				note = i18n.T("按 ↑ ↓ 调整顺序，改动马上生效。其他流量总在最后。", "Press ↑ ↓ to reorder; changes apply at once. Other traffic is always last.")
			}
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(note).Style(style.FontSize(13), style.LineHeight(1.4), style.TextColor(p.mute), style.Padding(space2, phoneX, space2, phoneX))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if !imported && !sorting {
				ui.Column().Style(style.Padding(0, space2)).Children(func() { u.devItem(p) })
			}
			order := u.shownSettings().Routing.GroupOrder()
			for i, rv := range rest {
				if i > 0 {
					phoneRule(p)
				}
				u.routesPhoneRow(p, rv, sorting, order)
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if hasOther {
				ui.Column().Style(style.Padding(space2, 0, 0, 0)).Children(func() { u.restLine(p, other) })
				u.routesPhoneRow(p, other, false, order)
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(inner) > 0 && !sorting {
				phoneSec(p, i18n.T("只被其他组使用的组", "Groups only other groups use"))
				for i, g := range inner {
					if i > 0 {
						phoneRule(p)
					}
					name := g.Name
					col := p.hair
					if g.Route != "" {
						col = p.routeColor(g.Route)
					}
					// TODO(mygo 1.0): phoneRow no longer takes a context: give the key to the element it makes with .Key
					phoneRow(p).Style(style.Width(style.Fill)).Label(name).OnClick(func() { u.routesPhoneOpen("g:" + name) }).Children(func() {
						swatch(col, 10).Style(style.NoShrink(true))
						ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
							// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(name).Style(style.FontSize(16), style.FontWeight(500), style.TextColor(p.ink), style.SingleLine(true), style.Ellipsis("…"))
							// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(groupKindWord(g.Kind)+" · "+u.groupNowWord(g)).Style(style.FontSize(13), style.TextColor(p.mute), style.SingleLine(true), style.Ellipsis("…"))
						})
						phoneChevron(p.faint, false)
					})
				}
			}
		})
		if imported {
			return
		}
		// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(p.paper) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Key("dock").Style(style.NoShrink(true), style.Gap(space2), style.Padding(space2, phoneX, space2, phoneX), style.BorderColor(p.hair2), style.Background(p.paper), style.BorderWidth(1, 0, 0, 0)).Children(func() {
			label := i18n.T("调整顺序", "Reorder")
			if sorting {
				label = i18n.T("完成", "Done")
			}
			// TODO(mygo 1.0): phoneBtn no longer takes a context: give the key to the element it makes with .Key
			phoneBtn(p, label, sorting).OnClick(func() { u.routes.phoneSort = !u.routes.phoneSort })
			ui.Spacer()
			if !sorting {
				// TODO(mygo 1.0): phoneBtn no longer takes a context: give the key to the element it makes with .Key
				phoneBtn(p, i18n.T("＋ 新建路由组", "＋ New route group"), false).OnClick(func() {
					u.newGroupHere()
					u.phonePush("/home/group/" + url.PathEscape(u.home.sub))
				})
			}
		})
	})
}

// routesPhoneRow 是列表里的一个路由组；sorting 时右边是 ↑ ↓（够不着的
// 那头变灰），否则是延迟和 ›，点了推进详情。
func (u *UI) routesPhoneRow(p *pal, r RouteView, sorting bool, order []string) {
	rid := r.ID
	_, lockSays := lockNow(r)
	n, ok := u.node(r.Node)
	n = n.On(rid)
	hasNode := ok && !r.Direct && r.Broken == ""
	down := lockSays != "" || r.Broken != "" || hasNode && n.Tested && n.Delay <= 0
	movable := routes.Movable(rid)
	// TODO(mygo 1.0): phoneRow no longer takes a context: give the key to the element it makes with .Key
	b := phoneRow(p).Style(style.Width(style.Fill)).Label(r.Name)
	if sorting {
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		b.Padding(space1, space2, space1, phoneX)
	}
	// No graying by mode here: the list is where groups are set up, whatever
	// the mode or takeover is now.
	if !sorting {
		b.OnClick(func() { u.routesPhoneOpen(rid) })
	}
	b.Children(func() {
		col := p.routeColor(rid)
		if down {
			col = p.signal
		}
		swatch(col, 10).Style(style.NoShrink(true))
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Center), style.MinWidth(0)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(r.Name).Style(style.FontSize(16), style.FontWeight(600), style.TextColor(p.ink), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
				if r.Locked {
					lockMark(p, r, 12)
				}
			})
			word, wc := u.exitWord(r), p.mute
			if r.Broken != "" && !r.Direct || lockSays != "" {
				wc = p.signal
			}
			if hasNode {
				word = n.Display
			}
			line := word
			if rid != routes.Default {
				line += " · " + fmt.Sprintf(i18n.T("%d 条规则", "%d rules"), r.Rules)
			}
			// TODO(mygo 1.0): .TextColor(wc) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(line).Style(style.FontSize(13), style.TextColor(wc), style.SingleLine(true), style.Ellipsis("…"))
		})
		if sorting {
			at := slices.Index(order, rid)
			canUp := movable && at > 0 && routes.Movable(order[at-1])
			canDown := movable && at >= 0 && at < len(order)-1 && routes.Movable(order[at+1])
			u.routesPhoneMove(p, "up:"+rid, "↑", i18n.T("上移", "Move up"), canUp, func() { u.routesPhoneMoveTo(rid, order[at-1]) })
			u.routesPhoneMove(p, "down:"+rid, "↓", i18n.T("下移", "Move down"), canDown, func() { u.routesPhoneMoveTo(rid, order[at+1]) })
			return
		}
		d, dc := "—", p.mute
		if hasNode {
			u.see(n.Name, r.Main.URL)
			d, dc = fmtDelay(n), delayColor(p, n.Delay, n.Tested)
		}
		// TODO(mygo 1.0): .TextColor(dc) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(d).Style(style.FontSize(14), style.FontFeatures("tnum"), style.TextColor(dc), style.NoWrap(true), style.NoShrink(true))
		phoneChevron(p.faint, false)
	})
}

// routesPhoneMove 是排序时的 ↑ 或 ↓：44×44。
func (u *UI) routesPhoneMove(p *pal, key, mark, label string, on bool, move func()) {
	// TODO(mygo 1.0): .Radius(p.r(10)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key(key).Size(phoneTap, phoneTap).Style(style.NoShrink(true), style.Justify(style.Center), style.Align(style.Center), style.Radius(p.r(10)), style.BorderWidth(1), style.BorderColor(p.hair)).Label(label).Disabled(!on)
	col := p.ink
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	if !on {
		col = p.faint
		// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
		b.BorderColor(p.hair2)
	} else if b.Pressed() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(p.hair2)
	}
	b.OnClick(func() {
		if on {
			move()
		}
	}).Children(func() {
		// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(mark).Style(style.FontSize(18), style.FontWeight(600), style.TextColor(col))
	})
}

// routesPhoneMoveTo 把路由组 id 移到 to 的位置，如桌面拖过去放下。
func (u *UI) routesPhoneMoveTo(id, to string) {
	u.changeRouting(func(s *settings.Settings) { s.Routing.MoveGroup(id, to) }, nil)
}

// routesPhoneTitle is the title of group rid's page.
func (u *UI) routesPhoneTitle(rid string) string {
	if g, ok := innerGroup(u.innerGroups(), rid); ok {
		return g.Name
	}
	if st := &u.routes; st.nameOf == rid && st.nameErr == "" && st.name != "" {
		return st.name // as it is being renamed, before the core says it back
	}
	if rv := u.route(rid); rv.ID != "" {
		return rv.Name
	}
	return i18n.T("路由组", "Route group")
}

// routesPhoneDetail 是一个路由组的详情：桌面右边那一栏（策略、规则两个
// 标签），整屏宽，可以直接嵌进别的页面（首页「分组策略」展开态）。
// 它画的是 u.home.sub 那一组的编辑状态：嵌进去之前先 u.openGroup(rid)
// （ 换了组才调，每帧调会清掉编辑中的东西）。
func (u *UI) routesPhoneDetail(p *pal, rid string) {
	c := ui.Current()
	rest, _, _ := u.matchOrder()
	inner := u.innerGroups()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if g, ok := innerGroup(inner, rid); ok {
		ui.ScrollView().Key("inner:"+g.Name).Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Padding(0, phoneX, space5, phoneX)).Children(func() { u.importedGroupDetail(p, g) })
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if u.route(rid).ID == "" {
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(i18n.T("这个路由组已经删除。", "This route group is gone.")).Style(style.FontSize(15), style.TextColor(p.mute), style.Padding(space4, phoneX))
		return
	}
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w, _ := c.Size()
	// TODO(mygo 1.0): .Background(p.sheet) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("detail").Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Background(p.sheet)).Children(func() {
		u.routeDetail(p, rid, rest, w)
	})
}

// servicesHeadPhone is servicesHead on a phone: the count, then 移入服务,
// 导入规则集 and 新建服务 as buttons of one height and one size, wrapping
// as the width asks; 移入服务's choices come up in a sheet, by group.
func (u *UI) servicesHeadPhone(p *pal, all []routes.Route, r routes.Route) {
	n := servicesListed(r)
	ui.Column().Style(style.Gap(8), style.Padding(4, 0, 10, 0)).Children(func() {
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf(i18n.T("服务 · %d", "Services · %d"), n).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(p.mute), style.NoWrap(true))
		if routes.Pointless(r.ID) { // nothing put here would change anything
			return
		}
		type pull struct {
			group string
			svcs  []routes.Service
		}
		var pulls []pull
		for _, g := range all {
			if g.ID == r.ID {
				continue
			}
			var svcs []routes.Service
			for _, s := range g.Services {
				if !s.Mine {
					svcs = append(svcs, s)
				}
			}
			if len(svcs) > 0 {
				pulls = append(pulls, pull{routes.Title(g), svcs})
			}
		}
		open := phoneSheetOpen("pull:" + r.ID)
		ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
			// TODO(mygo 1.0): provPhoneBtn no longer takes a context: give the key to the element it makes with .Key
			b := provPhoneBtn(p, i18n.T("移入服务…", "Move here…"), true).Style(style.Grow(1))
			if len(pulls) == 0 {
				// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
				b.Disabled(true).Style(ui.LiveOpacity(.5))
			} else {
				b.OnClick(func() { *open = true })
			}
			// TODO(mygo 1.0): provPhoneBtn no longer takes a context: give the key to the element it makes with .Key
			provPhoneBtn(p, i18n.T("＋ 导入规则集", "＋ Import rule set"), false).Style(style.Grow(1), style.Justify(style.Center)).OnClick(u.openRuleSetImport)
			// TODO(mygo 1.0): provPhoneBtn no longer takes a context: give the key to the element it makes with .Key
			provPhoneBtn(p, i18n.T("＋ 新建服务", "＋ New service"), false).Style(style.Grow(1), style.Justify(style.Center)).OnClick(func() { u.newService(r.ID) })
		})
		rid := r.ID
		phoneSheet(p, open, i18n.T("移入已有服务", "Move a service here"), i18n.T("从其他路由组移到这里", "From another route group"), func() {
			for gi, g := range pulls {
				if len(pulls) > 1 { // a heading only where there are groups to tell apart
					// TODO(mygo 1.0): phoneSec no longer takes a context: give the key to the element it makes with .Key
					h := phoneSec(p, g.group)
					if gi == 0 {
						// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
						h.Padding(4, phoneX, 4, phoneX)
					}
				}
				for i, s := range g.svcs {
					if i > 0 {
						phoneRule(p)
					}
					id, title := s.ID, routes.ServiceTitle(s)
					// TODO(mygo 1.0): phoneRow no longer takes a context: give the key to the element it makes with .Key
					phoneRow(p).Style(style.Width(style.Fill)).Label(title).OnClick(func() {
						*open = false
						u.pullService(rid, id)
					}).Children(func() {
						// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(title).Style(style.FontSize(15), style.FontWeight(500), style.TextColor(p.ink), style.Grow(1), style.Basis(0), style.MinWidth(0), style.MaxLines(2), style.Ellipsis("…"))
						if len(pulls) == 1 {
							// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(g.group).Style(style.FontSize(13), style.TextColor(p.mute), style.NoWrap(true), style.Shrink(1), style.MaxWidth(150), style.Ellipsis("…"))
						}
					})
				}
			}
		})
	})
}

// groupRenamePhone is 重命名 in a group's page on a phone: the page's head
// shows the name, and the sheet edits it as the desktop's title does, each
// keystroke kept when the name is good.
func (u *UI) groupRenamePhone(p *pal, all []routes.Route, g routes.Route) {
	st := &u.routes
	open := phoneSheetOpen("rename:" + g.ID)
	// TODO(mygo 1.0): provPhoneBtn no longer takes a context: give the key to the element it makes with .Key
	provPhoneBtn(p, i18n.T("重命名", "Rename"), false).OnClick(func() {
		*open = true
		st.focusName = true
	})
	phoneSheetFit(p, open, i18n.T("重命名路由组", "Rename route group"), "", 120, func() {
		ui.Column().Style(style.Gap(8), style.Padding(4, phoneX, 0, phoneX)).Children(func() {
			ui.Row().Style(style.Gap(10), style.Align(style.Center), style.MinHeight(phoneTap), style.Padding(0, 8)).Children(func() {
				swatch(p.routeColor(g.ID), 12).Style(style.NoShrink(true))
				u.groupName(p, all, g, 17).Style(style.Grow(1), style.Basis(0), style.MinWidth(0))
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if st.nameErr != "" && st.nameOf == g.ID {
				// TODO(mygo 1.0): .TextColor(p.signal) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(st.nameErr).Style(style.FontSize(13), style.TextColor(p.signal))
			}
			ui.Row().Children(func() {
				ui.Spacer()
				// TODO(mygo 1.0): phoneBtn no longer takes a context: give the key to the element it makes with .Key
				phoneBtn(p, i18n.T("完成", "Done"), true).OnClick(func() { *open = false })
			})
		})
	})
}

// devItem is the developer networks at the top of the list: before every
// group, and with the user's rules that go before them.
func (u *UI) devItem(p *pal) {
	o := u.routes.order
	if o.dev.Empty() {
		return
	}
	// TODO(mygo 1.0): .Radius(p.r(8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key("devnets:").Style(style.Direction(style.Vertical), style.Gap(2), style.Padding(8, 10), style.Radius(p.r(8)), style.Align(style.Stretch))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(p.hover)
	}
	b.Tooltip(i18n.T("在设置的「开发者网络」里查看和调整", "See and change it under Developer networks in Settings")).OnClick(u.openDevnet).Children(func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			u.shareMark("devnets", func() ui.Element { return swatch(p.faint, 9).Style(style.NoShrink(true)) })
			ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
				// The board's row's name flies here.
				u.share(routeNameMatch{"devnets"}, "route:devnets", func() ui.Element {
					// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					return ui.Text(i18n.T("开发者网络", "Developer networks")).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(p.ink), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
				})
			})
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			u.slideIn(ui.Text("›").Style(style.FontSize(13), style.TextColor(p.mute), style.NoShrink(true)), fromRight)
		})
		line := i18n.T("Tailscale、VPN 和开发环境 · 总在最前，不能拖动", "Tailscale, VPNs, dev setups · always first, fixed")
		if ts := u.snap.Dev.Env.Tailscale; ts.Installed {
			line = "Tailscale " + meshWord(u.shownSettings(), ts) + " · " + i18n.T("总在最前", "always first")
		}
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		u.slideIn(ui.Text(line).Style(style.FontSize(11.5), style.TextColor(p.mute), style.SingleLine(true), style.Margin(0, 0, 0, 17)), fromLeft)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if n := len(o.ahead); n > 0 {
			// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			u.slideIn(ui.Textf(i18n.T("你的 %d 条规则在这些网络里，排在它前面", "%d of your rules are inside them and go before it"), n).
				Style(style.FontSize(11.5), style.TextColor(p.ink2), style.SingleLine(true), style.Margin(0, 0, 0, 17)), fromLeft)
		}
	})
}
