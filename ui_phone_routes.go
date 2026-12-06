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

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

func init() {
	phonePage("/settings/routes", func(u *UI, c *ui.Context, p *pal, r *ui.Route) {
		r.Title(i18n.T("路由组", "Route groups"))
		u.routesPhoneList(c, p)
	})
	phonePage("/settings/routes/{id}", func(u *UI, c *ui.Context, p *pal, r *ui.Route) {
		id, err := url.PathUnescape(r.Param("id"))
		if err != nil {
			id = r.Param("id")
		}
		r.Title(u.routesPhoneTitle(id))
		if u.phoneShown(r) && u.home.sub != id {
			u.openGroup(id)
		}
		u.routesPhoneDetail(c, p, id)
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
func (u *UI) routesPhoneList(c *ui.Context, p *pal) {
	rest, other, hasOther := u.matchOrder()
	inner := u.innerGroups()
	imported := u.snap.Imported != nil
	if !imported {
		s := u.shownSettings()
		u.routes.order = u.orderOf(s, routes.Build(s.Routing, s.Rules))
	}
	sorting := u.routes.phoneSort && !imported
	ui.Column(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
		ui.Scroll(c.Key("phone-routes")).Grow(1).Basis(0).MinHeight(0).Padding(0, 0, space4, 0).Children(func() {
			ui.Column(c).Padding(0, phoneX).Children(func() { u.routesTop(c, p) })
			note := i18n.T("从上到下匹配：第一个有规则能认出这个连接的路由组决定它走哪里。", "Tried from the top down: the first group with a rule that knows a connection decides where it goes.")
			if imported {
				note = i18n.T("用的是这份配置自己的路由组，从上往下匹配。", "This config's own route groups are in use, tried top down.")
			} else if sorting {
				note = i18n.T("按 ↑ ↓ 调整顺序，改动马上生效。其他流量总在最后。", "Press ↑ ↓ to reorder; changes apply at once. Other traffic is always last.")
			}
			ui.Text(c, note).FontSize(13).LineHeight(1.4).TextColor(p.mute).Padding(space2, phoneX, space2, phoneX)
			if !imported && !sorting {
				ui.Column(c).Padding(0, space2).Children(func() { u.devItem(c, p) })
			}
			order := u.shownSettings().Routing.GroupOrder()
			for i, rv := range rest {
				if i > 0 {
					phoneRule(c, p)
				}
				u.routesPhoneRow(c, p, rv, sorting, order)
			}
			if hasOther {
				ui.Column(c).Padding(space2, 0, 0, 0).Children(func() { u.restLine(c, p, other) })
				u.routesPhoneRow(c, p, other, false, order)
			}
			if len(inner) > 0 && !sorting {
				phoneSec(c, p, i18n.T("只被其他组使用的组", "Groups only other groups use"))
				for i, g := range inner {
					if i > 0 {
						phoneRule(c, p)
					}
					name := g.Name
					col := p.hair
					if g.Route != "" {
						col = p.routeColor(g.Route)
					}
					phoneRow(c.Key("g:"+name), p).FillWidth().Label(name).OnClick(func() { u.routesPhoneOpen("g:" + name) }).Children(func() {
						swatch(c, col, 10).Shrink(0)
						ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
							ui.Text(c, name).FontSize(16).FontWeight(500).TextColor(p.ink).SingleLine().Ellipsis("…")
							ui.Text(c, groupKindWord(g.Kind)+" · "+u.groupNowWord(g)).FontSize(13).TextColor(p.mute).SingleLine().Ellipsis("…")
						})
						phoneChevron(c, p.faint, false)
					})
				}
			}
		})
		if imported {
			return
		}
		ui.Row(c.Key("dock")).Shrink(0).Gap(space2).Padding(space2, phoneX, space2, phoneX).BorderWidth(1, 0, 0, 0).BorderColor(p.hair2).Background(p.paper).Children(func() {
			label := i18n.T("调整顺序", "Reorder")
			if sorting {
				label = i18n.T("完成", "Done")
			}
			phoneBtn(c.Key("sort"), p, label, sorting).OnClick(func() { u.routes.phoneSort = !u.routes.phoneSort })
			ui.Spacer(c)
			if !sorting {
				phoneBtn(c.Key("new"), p, i18n.T("＋ 新建路由组", "＋ New route group"), false).OnClick(func() {
					u.newGroupHere()
					u.phonePush("/home/group/" + url.PathEscape(u.home.sub))
				})
			}
		})
	})
}

// routesPhoneRow 是列表里的一个路由组；sorting 时右边是 ↑ ↓（够不着的
// 那头变灰），否则是延迟和 ›，点了推进详情。
func (u *UI) routesPhoneRow(c *ui.Context, p *pal, r RouteView, sorting bool, order []string) {
	rid := r.ID
	_, lockSays := lockNow(r)
	n, ok := u.node(r.Node)
	n = n.On(rid)
	hasNode := ok && !r.Direct && r.Broken == ""
	down := lockSays != "" || r.Broken != "" || hasNode && n.Tested && n.Delay <= 0
	movable := routes.Movable(rid)
	b := phoneRow(c.Key(rid), p).FillWidth().Label(r.Name)
	if sorting {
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
		swatch(c, col, 10).Shrink(0)
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).MinWidth(0).Children(func() {
				ui.Text(c, r.Name).FontSize(16).FontWeight(600).TextColor(p.ink).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0)
				if r.Locked {
					lockMark(c, p, r, 12)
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
			ui.Text(c, line).FontSize(13).TextColor(wc).SingleLine().Ellipsis("…")
		})
		if sorting {
			at := slices.Index(order, rid)
			canUp := movable && at > 0 && routes.Movable(order[at-1])
			canDown := movable && at >= 0 && at < len(order)-1 && routes.Movable(order[at+1])
			u.routesPhoneMove(c, p, "up:"+rid, "↑", i18n.T("上移", "Move up"), canUp, func() { u.routesPhoneMoveTo(rid, order[at-1]) })
			u.routesPhoneMove(c, p, "down:"+rid, "↓", i18n.T("下移", "Move down"), canDown, func() { u.routesPhoneMoveTo(rid, order[at+1]) })
			return
		}
		d, dc := "—", p.mute
		if hasNode {
			u.see(n.Name, r.Main.URL)
			d, dc = fmtDelay(n), delayColor(p, n.Delay, n.Tested)
		}
		ui.Text(c, d).FontSize(14).FontFeatures("tnum").TextColor(dc).NoWrap().Shrink(0)
		phoneChevron(c, p.faint, false)
	})
}

// routesPhoneMove 是排序时的 ↑ 或 ↓：44×44。
func (u *UI) routesPhoneMove(c *ui.Context, p *pal, key, mark, label string, on bool, move func()) {
	b := ui.ButtonBase(c.Key(key)).Size(phoneTap, phoneTap).Shrink(0).Justify(ui.Center).AlignItems(ui.Center).Radius(p.r(10)).
		Border(1, p.hair).Label(label).Disabled(!on)
	col := p.ink
	if !on {
		col = p.faint
		b.BorderColor(p.hair2)
	} else if b.Pressed() {
		b.Background(p.hair2)
	}
	b.OnClick(func() {
		if on {
			move()
		}
	}).Children(func() { ui.Text(c, mark).FontSize(18).FontWeight(600).TextColor(col) })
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
func (u *UI) routesPhoneDetail(c *ui.Context, p *pal, rid string) {
	rest, _, _ := u.matchOrder()
	inner := u.innerGroups()
	if g, ok := innerGroup(inner, rid); ok {
		ui.Scroll(c.Key("inner:"+g.Name)).Grow(1).Basis(0).MinHeight(0).Padding(0, phoneX, space5, phoneX).Children(func() { u.importedGroupDetail(c, p, g) })
		return
	}
	if u.route(rid).ID == "" {
		ui.Text(c, i18n.T("这个路由组已经删除。", "This route group is gone.")).FontSize(15).TextColor(p.mute).Padding(space4, phoneX)
		return
	}
	w, _ := c.Size()
	ui.Column(c.Key("detail")).Grow(1).Basis(0).MinHeight(0).Background(p.sheet).Children(func() {
		u.routeDetail(c, p, rid, rest, w)
	})
}

// servicesHeadPhone is servicesHead on a phone: the count, then 移入服务,
// 导入规则集 and 新建服务 as buttons of one height and one size, wrapping
// as the width asks; 移入服务's choices come up in a sheet, by group.
func (u *UI) servicesHeadPhone(c *ui.Context, p *pal, all []routes.Route, r routes.Route) {
	n := 0
	for _, s := range r.Services {
		if !s.Mine {
			n++
		}
	}
	ui.Column(c).Gap(8).Padding(4, 0, 10, 0).Children(func() {
		ui.Text(c, fmt.Sprintf(i18n.T("服务 · %d", "Services · %d"), n)).FontSize(13).FontWeight(600).TextColor(p.mute).NoWrap()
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
		ui.Row(c).Gap(8).Wrap().Children(func() {
			b := provPhoneBtn(c.Key("pull"), p, i18n.T("移入服务…", "Move here…"), true).Grow(1)
			if len(pulls) == 0 {
				b.Disabled(true).Opacity(.5)
			} else {
				b.OnClick(func() { *open = true })
			}
			provPhoneBtn(c.Key("import-set"), p, i18n.T("＋ 导入规则集", "＋ Import rule set"), false).Grow(1).Justify(ui.Center).OnClick(u.openRuleSetImport)
			provPhoneBtn(c.Key("new-svc"), p, i18n.T("＋ 新建服务", "＋ New service"), false).Grow(1).Justify(ui.Center).OnClick(func() { u.newService(r.ID) })
		})
		rid := r.ID
		phoneSheet(c, p, open, i18n.T("移入已有服务", "Move a service here"), i18n.T("从其他路由组移到这里", "From another route group"), func() {
			for gi, g := range pulls {
				if len(pulls) > 1 { // a heading only where there are groups to tell apart
					h := phoneSec(c.Key(gi), p, g.group)
					if gi == 0 {
						h.Padding(4, phoneX, 4, phoneX)
					}
				}
				for i, s := range g.svcs {
					if i > 0 {
						phoneRule(c, p)
					}
					id, title := s.ID, routes.ServiceTitle(s)
					phoneRow(c.Key("svc:"+id), p).FillWidth().Label(title).OnClick(func() {
						*open = false
						u.pullService(rid, id)
					}).Children(func() {
						ui.Text(c, title).FontSize(15).FontWeight(500).TextColor(p.ink).Grow(1).Basis(0).MinWidth(0).MaxLines(2).Ellipsis("…")
						if len(pulls) == 1 {
							ui.Text(c, g.group).FontSize(13).TextColor(p.mute).NoWrap().Shrink(1).MaxWidth(150).Ellipsis("…")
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
func (u *UI) groupRenamePhone(c *ui.Context, p *pal, all []routes.Route, g routes.Route) {
	st := &u.routes
	open := phoneSheetOpen("rename:" + g.ID)
	provPhoneBtn(c.Key("rename"), p, i18n.T("重命名", "Rename"), false).OnClick(func() {
		*open = true
		st.focusName = true
	})
	phoneSheetFit(c, p, open, i18n.T("重命名路由组", "Rename route group"), "", 120, func() {
		ui.Column(c).Gap(8).Padding(4, phoneX, 0, phoneX).Children(func() {
			ui.Row(c).Gap(10).AlignItems(ui.Center).MinHeight(phoneTap).Padding(0, 8).Children(func() {
				swatch(c, p.routeColor(g.ID), 12).Shrink(0)
				u.groupName(c, p, all, g, 17).Grow(1).Basis(0).MinWidth(0)
			})
			if st.nameErr != "" && st.nameOf == g.ID {
				ui.Text(c, st.nameErr).FontSize(13).TextColor(p.signal)
			}
			ui.Row(c).Children(func() {
				ui.Spacer(c)
				phoneBtn(c.Key("done"), p, i18n.T("完成", "Done"), true).OnClick(func() { *open = false })
			})
		})
	})
}

// devItem is the developer networks at the top of the list: before every
// group, and with the user's rules that go before them.
func (u *UI) devItem(c *ui.Context, p *pal) {
	o := u.routes.order
	if o.dev.Empty() {
		return
	}
	b := ui.ButtonBase(c.Key("devnets:")).Column().Gap(2).Padding(8, 10).Radius(p.r(8)).AlignItems(ui.Stretch)
	if b.Hovered() {
		b.Background(p.hover)
	}
	b.Tooltip(i18n.T("在设置的「开发者网络」里查看和调整", "See and change it under Developer networks in Settings")).OnClick(u.openDevnet).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			u.shareMark(c, "devnets", func(c *ui.Context) ui.Element { return swatch(c, p.faint, 9).Shrink(0) })
			ui.Row(c).Grow(1).Basis(0).MinWidth(0).Children(func() {
				// The board's row's name flies here.
				u.share(c, routeNameMatch{"devnets"}, "route:devnets", func(c *ui.Context) ui.Element {
					return ui.Text(c, i18n.T("开发者网络", "Developer networks")).FontSize(13).FontWeight(600).TextColor(p.ink).SingleLine().Shrink(1).MinWidth(0)
				})
			})
			u.slideIn(ui.Text(c, "›").FontSize(13).TextColor(p.mute).Shrink(0), fromRight)
		})
		line := i18n.T("Tailscale、VPN 和开发环境 · 总在最前，不能拖动", "Tailscale, VPNs, dev setups · always first, fixed")
		if ts := u.snap.Dev.Env.Tailscale; ts.Installed {
			line = "Tailscale " + meshWord(u.shownSettings(), ts) + " · " + i18n.T("总在最前", "always first")
		}
		u.slideIn(ui.Text(c, line).FontSize(11.5).TextColor(p.mute).SingleLine().Margin(0, 0, 0, 17), fromLeft)
		if n := len(o.ahead); n > 0 {
			u.slideIn(ui.Text(c, fmt.Sprintf(i18n.T("你的 %d 条规则在这些网络里，排在它前面", "%d of your rules are inside them and go before it"), n)).
				FontSize(11.5).TextColor(p.ink2).SingleLine().Margin(0, 0, 0, 17), fromLeft)
		}
	})
}
