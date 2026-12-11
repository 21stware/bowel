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
		r.Title(func() string { return u.routesPhoneTitle(id) })
		// Each time it shows, back from a page over it too: its group is
		// the one open, as it changes only when another was.
		ui.Watch(func() bool { return u.phoneShown(r) }, func(shown, _ bool) {
			if shown && u.home.sub.Peek() != id {
				u.openGroup(id)
			}
		})
		u.routesPhoneDetail(p, id)
	})
}

// routesPhoneOpen 打开路由组 rid 的详情页。
func (u *UI) routesPhoneOpen(rid string) {
	u.home.sub.Set("") // as openRoutes: the group opens afresh
	u.openGroup(rid)
	u.phonePush("/home/group/" + url.PathEscape(rid)) // the shell's page of it (ui_phone_home.go)
}

// routesPhoneList 是路由组的列表：从上往下匹配的说明，开发者网络，一行一个
// 路由组（颜色、名字、出口、延迟），其他流量在最后；底部是调整顺序和新建。
// 调整顺序是这一页自己的：再推进来时不在调整。
func (u *UI) routesPhoneList(p *pal) {
	sorting := ui.NewSignal(false)
	imported := func() bool { return u.snap.Get().Imported != nil }
	sortingNow := func() bool { return sorting.Get() && !imported() }
	rest := func() []RouteView {
		rest, _, _ := u.matchOrder()
		return rest
	}
	ui.Column().Style(style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() {
		ui.ScrollView().Key("phone-routes").Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Padding(0, 0, space4, 0)).Children(func() {
			ui.Column().Style(style.Padding(0, phoneX)).Children(func() { u.routesTop(p) })
			ui.Text(func() string {
				switch {
				case imported():
					return i18n.T("用的是这份配置自己的路由组，从上往下匹配。", "This config's own route groups are in use, tried top down.")
				case sortingNow():
					return i18n.T("按 ↑ ↓ 调整顺序，改动马上生效。其他流量总在最后。", "Press ↑ ↓ to reorder; changes apply at once. Other traffic is always last.")
				}
				return i18n.T("从上到下匹配：第一个有规则能认出这个连接的路由组决定它走哪里。", "Tried from the top down: the first group with a rule that knows a connection decides where it goes.")
			}).Style(style.FontSize(13), style.LineHeight(1.4), style.TextColor(p.mute), style.Padding(space2, phoneX, space2, phoneX))
			ui.Show(func() bool { return !imported() && !sortingNow() }, func() {
				ui.Column().Style(style.Padding(0, space2)).Children(func() { u.devItem(p) })
			})
			ui.For(rest, func(r RouteView) string { return r.ID }, func(r RouteView) {
				rid := r.ID
				ui.Column().Children(func() {
					ui.Show(func() bool { rs := rest(); return len(rs) > 0 && rs[0].ID != rid }, func() { phoneRule(p) })
					u.routesPhoneRow(p, rid, sortingNow)
				})
			})
			ui.DynamicOn(func() string {
				_, other, has := u.matchOrder()
				if !has {
					return ""
				}
				return other.ID
			}, func(other string) {
				if other == "" {
					return
				}
				ui.Column().Style(style.Padding(space2, 0, 0, 0)).Children(func() {
					u.restLine(p, ui.Untrack(func() RouteView {
						_, rv, _ := u.matchOrder()
						return rv
					}), false)
				})
				u.routesPhoneRow(p, other, func() bool { return false })
			})
			inner := func() []GroupView {
				if sortingNow() {
					return nil
				}
				return u.innerGroups()
			}
			ui.Show(func() bool { return len(inner()) > 0 }, func() {
				phoneSec(p, i18n.T("只被其他组使用的组", "Groups only other groups use"))
			})
			ui.For(inner, func(g GroupView) string { return g.Name }, func(g GroupView) {
				name := g.Name
				ui.Column().Children(func() {
					ui.Show(func() bool { gs := inner(); return len(gs) > 0 && gs[0].Name != name }, func() { phoneRule(p) })
					phoneRow(p).Key("inner:" + name).Style(style.Width(style.Fill)).Label(name).OnClick(func() { u.routesPhoneOpen("g:" + name) }).Children(func() {
						group := func() GroupView {
							gv, _ := innerGroup(u.innerGroups(), name)
							return gv
						}
						swatch(p.hair, 10).Style(style.NoShrink(true), style.Background(func() style.Color {
							if r := group().Route; r != "" {
								return p.routeColor(r)
							}
							return p.hair
						}))
						ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
							ui.Text(name).Style(style.FontSize(16), style.FontWeight(500), style.TextColor(p.ink), style.SingleLine(true), style.Ellipsis("…"))
							ui.Text(func() string {
								gv := group()
								return groupKindWord(gv.Kind) + " · " + u.groupNowWord(gv)
							}).Style(style.FontSize(13), style.TextColor(p.mute), style.SingleLine(true), style.Ellipsis("…"))
						})
						phoneChevron(p.faint, false)
					})
				})
			})
		})
		ui.Show(func() bool { return !imported() }, func() {
			ui.Row().Key("dock").Style(style.NoShrink(true), style.Gap(space2), style.Padding(space2, phoneX, space2, phoneX), style.BorderColor(p.hair2), style.Background(p.paper), style.BorderWidth(1, 0, 0, 0)).Children(func() {
				ui.DynamicOn(sorting.Get, func(sort bool) {
					label := i18n.T("调整顺序", "Reorder")
					if sort {
						label = i18n.T("完成", "Done")
					}
					phoneBtn(p, label, sort).Key("sort").OnClick(func() { sorting.Set(!sorting.Peek()) })
					ui.Spacer()
					if !sort {
						phoneBtn(p, i18n.T("＋ 新建路由组", "＋ New route group"), false).Key("new-group").OnClick(func() {
							u.newGroupHere()
							u.phonePush("/home/group/" + url.PathEscape(u.home.sub.Peek()))
						})
					}
				})
			})
		})
	})
}

// routeRowFace is what a group's row in the list shows, its row made
// again as it changes.
type routeRowFace struct {
	name, line, delay string
	locked, chevron   bool
	col, lineCol      style.Color
	delayCol          style.Color
	// sorting: ↑ and ↓ in place of the delay, to move it before up or
	// after down ("" where it can't).
	sorting  bool
	up, down string
}

// routeRowFace is group rid's row as the snapshot has it; while sorting,
// with its ↑ and ↓.
func (u *UI) routeRowFace(p *pal, rid string, sorting bool) routeRowFace {
	r := u.route(rid)
	_, lockSays := lockNow(r)
	n, ok := u.node(r.Node)
	n = n.On(rid)
	hasNode := ok && !r.Direct && r.Broken == ""
	down := lockSays != "" || r.Broken != "" || hasNode && n.Tested && n.Delay <= 0
	f := routeRowFace{name: r.Name, locked: r.Locked, col: p.routeColor(rid), lineCol: p.mute, sorting: sorting}
	if down {
		f.col = p.signal
	}
	word := u.exitWord(r)
	if r.Broken != "" && !r.Direct || lockSays != "" {
		f.lineCol = p.signal
	}
	if hasNode {
		word = n.Display
	}
	f.line = word
	if rid != routes.Default {
		f.line += " · " + fmt.Sprintf(i18n.T("%d 条规则", "%d rules"), r.Rules)
	}
	if sorting {
		order := u.shownSettings().Routing.GroupOrder()
		at := slices.Index(order, rid)
		if movable := routes.Movable(rid); movable && at >= 0 {
			if at > 0 && routes.Movable(order[at-1]) {
				f.up = order[at-1]
			}
			if at < len(order)-1 && routes.Movable(order[at+1]) {
				f.down = order[at+1]
			}
		}
		return f
	}
	f.delay, f.delayCol, f.chevron = "—", p.mute, true
	if hasNode {
		u.see(n.Name, r.Main.URL)
		f.delay, f.delayCol = fmtDelay(n), delayColor(p, n.Delay, n.Tested)
	}
	return f
}

// routesPhoneRow 是列表里的一个路由组；sorting 时右边是 ↑ ↓（够不着的
// 那头变灰），否则是延迟和 ›，点了推进详情。
func (u *UI) routesPhoneRow(p *pal, rid string, sorting func() bool) {
	ui.DynamicOn(func() routeRowFace { return u.routeRowFace(p, rid, sorting()) }, func(f routeRowFace) {
		b := phoneRow(p).Key("route:" + rid).Style(style.Width(style.Fill)).Label(f.name)
		if f.sorting {
			b.Style(style.Padding(space1, space2, space1, phoneX))
		} else {
			// No graying by mode here: the list is where groups are set
			// up, whatever the mode or takeover is now.
			b.OnClick(func() { u.routesPhoneOpen(rid) })
		}
		b.Children(func() {
			swatch(f.col, 10).Style(style.NoShrink(true))
			ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Row().Style(style.Gap(6), style.Align(style.Center), style.MinWidth(0)).Children(func() {
					ui.Text(f.name).Style(style.FontSize(16), style.FontWeight(600), style.TextColor(p.ink), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
					if f.locked {
						lockMark(p, func() RouteView { return u.route(rid) }, 12)
					}
				})
				ui.Text(f.line).Style(style.FontSize(13), style.TextColor(f.lineCol), style.SingleLine(true), style.Ellipsis("…"))
			})
			if f.sorting {
				u.routesPhoneMove(p, "up:"+rid, "↑", i18n.T("上移", "Move up"), f.up != "", func() { u.routesPhoneMoveTo(rid, f.up) })
				u.routesPhoneMove(p, "down:"+rid, "↓", i18n.T("下移", "Move down"), f.down != "", func() { u.routesPhoneMoveTo(rid, f.down) })
				return
			}
			ui.Text(f.delay).Style(style.FontSize(14), style.FontFeatures("tnum"), style.TextColor(f.delayCol), style.NoWrap(true), style.NoShrink(true))
			phoneChevron(p.faint, false)
		})
	})
}

// routesPhoneMove 是排序时的 ↑ 或 ↓：44×44；on 为 false 时变灰、按不动。
func (u *UI) routesPhoneMove(p *pal, key, mark, label string, on bool, move func()) {
	b := ui.ButtonBase().Key(key).Style(style.Width(phoneTap), style.Height(phoneTap), style.NoShrink(true), style.Justify(style.Center), style.Align(style.Center), style.Radius(p.r(10)), style.BorderWidth(1), style.BorderColor(p.hair)).Label(label).Disabled(!on)
	col := p.ink
	if on {
		b.Style(style.Pressed(style.Background(p.hair2)))
	} else {
		col = p.faint
		b.Style(style.BorderColor(p.hair2))
	}
	b.OnClick(func() {
		if on {
			move()
		}
	}).Children(func() {
		ui.Text(mark).Style(style.FontSize(18), style.FontWeight(600), style.TextColor(col))
	})
}

// routesPhoneMoveTo 把路由组 id 移到 to 的位置，如桌面拖过去放下。
func (u *UI) routesPhoneMoveTo(id, to string) {
	u.changeRouting(func(s *settings.Settings) { s.Routing.MoveGroup(id, to) }, nil)
}

// routesPhoneTitle is the title of group rid's page. Read in a binding, it
// follows the snapshot and the name being typed.
func (u *UI) routesPhoneTitle(rid string) string {
	if g, ok := innerGroup(u.innerGroups(), rid); ok {
		return g.Name
	}
	if st := &u.routes; st.nameOf.Get() == rid && st.nameErr.Get() == "" && st.name.Get() != "" {
		return st.name.Get() // as it is being renamed, before the core says it back
	}
	if rv := u.route(rid); rv.ID != "" {
		return rv.Name
	}
	return i18n.T("路由组", "Route group")
}

// routesPhoneDetail 是一个路由组的详情：桌面右边那一栏（策略、规则两个
// 标签），整屏宽，可以直接嵌进别的页面（首页「分组策略」展开态）。
// 它画的是 u.home.sub 那一组的编辑状态：嵌进去之前先 u.openGroup(rid)
// （ 换了组才调，每次都调会清掉编辑中的东西）。它按组的种类（只被
// 别的组用的、已删除的、路由组）和窗口的宽重建。
func (u *UI) routesPhoneDetail(p *pal, rid string) {
	c := ui.Current()
	type shown struct {
		kind string // "inner", "gone" or "route"
		w    float32
	}
	ui.DynamicOn(func() shown {
		if _, ok := innerGroup(u.innerGroups(), rid); ok {
			return shown{kind: "inner"}
		}
		if u.route(rid).ID == "" {
			return shown{kind: "gone"}
		}
		return shown{"route", c.Size().Get().Width}
	}, func(v shown) {
		switch v.kind {
		case "inner":
			g, _ := innerGroup(u.innerGroups(), rid)
			ui.ScrollView().Key("inner:"+g.Name).Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Padding(0, phoneX, space5, phoneX)).Children(func() { u.importedGroupDetail(p, g) })
		case "gone":
			ui.Text(i18n.T("这个路由组已经删除。", "This route group is gone.")).Style(style.FontSize(15), style.TextColor(p.mute), style.Padding(space4, phoneX))
		default:
			ui.Column().Key("detail").Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Background(p.sheet)).Children(func() {
				u.routeDetail(p, rid, nil, v.w)
			})
		}
	})
}

// servicesHeadPhone is servicesHead on a phone: the count, then 移入服务,
// 导入规则集 and 新建服务 as buttons of one height and one size, wrapping
// as the width asks; 移入服务's choices come up in a sheet, by group. It
// follows the routing: made again when the count or the choices change.
func (u *UI) servicesHeadPhone(p *pal, rid string) {
	type pullSvc struct{ id, title string }
	type pull struct {
		group string
		svcs  []pullSvc
	}
	type head struct {
		n     int
		pulls []pull
	}
	now := ui.NewMemoFunc(func() head {
		all := u.built()
		r, _ := groupOf(all, rid)
		h := head{n: servicesListed(r)}
		for _, g := range all {
			if g.ID == rid {
				continue
			}
			var svcs []pullSvc
			for _, s := range g.Services {
				if !s.Mine {
					svcs = append(svcs, pullSvc{s.ID, routes.ServiceTitle(s)})
				}
			}
			if len(svcs) > 0 {
				h.pulls = append(h.pulls, pull{routes.Title(g), svcs})
			}
		}
		return h
	}, func(a, b head) bool {
		return a.n == b.n && slices.EqualFunc(a.pulls, b.pulls, func(x, y pull) bool { return x.group == y.group && slices.Equal(x.svcs, y.svcs) })
	})
	ui.Dynamic(func() {
		h := now.Get()
		pulls := h.pulls
		ui.Column().Style(style.Gap(8), style.Padding(4, 0, 10, 0)).Children(func() {
			ui.Textf(i18n.T("服务 · %d", "Services · %d"), h.n).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(p.mute), style.NoWrap(true))
			if routes.Pointless(rid) { // nothing put here would change anything
				return
			}
			open := phoneSheetOpen("pull:" + rid)
			ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
				b := provPhoneBtn(p, i18n.T("移入服务…", "Move here…"), true).Key("pull").Style(style.Grow(1))
				if len(pulls) == 0 {
					b.Disabled(true).Style(ui.LiveOpacity(.5))
				} else {
					b.OnClick(func() { open.Set(true) })
				}
				provPhoneBtn(p, i18n.T("＋ 导入规则集", "＋ Import rule set"), false).Key("ruleset").Style(style.Grow(1), style.Justify(style.Center)).OnClick(u.openRuleSetImport)
				provPhoneBtn(p, i18n.T("＋ 新建服务", "＋ New service"), false).Key("new-svc").Style(style.Grow(1), style.Justify(style.Center)).OnClick(func() { u.newService(rid) })
			})
			phoneSheet(p, open, i18n.T("移入已有服务", "Move a service here"), i18n.T("从其他路由组移到这里", "From another route group"), func() {
				for gi, g := range pulls {
					if len(pulls) > 1 { // a heading only where there are groups to tell apart
						h := phoneSec(p, g.group)
						if gi == 0 {
							h.Style(style.Padding(4, phoneX, 4, phoneX))
						}
					}
					for i, s := range g.svcs {
						if i > 0 {
							phoneRule(p)
						}
						id, title := s.id, s.title
						phoneRow(p).Key("pull:" + id).Style(style.Width(style.Fill)).Label(title).OnClick(func() {
							open.Set(false)
							u.pullService(rid, id)
						}).Children(func() {
							ui.Text(title).Style(style.FontSize(15), style.FontWeight(500), style.TextColor(p.ink), style.Grow(1), style.Basis(0), style.MinWidth(0), style.MaxLines(2), style.Ellipsis("…"))
							if len(pulls) == 1 {
								ui.Text(g.group).Style(style.FontSize(13), style.TextColor(p.mute), style.NoWrap(true), style.Shrink(1), style.MaxWidth(150), style.Ellipsis("…"))
							}
						})
					}
				}
			})
		})
	})
}

// groupRenamePhone is 重命名 in a group's page on a phone: the page's head
// shows the name, and the sheet edits it as the desktop's title does, each
// keystroke kept when the name is good.
func (u *UI) groupRenamePhone(p *pal, all []routes.Route, g routes.Route) {
	st := &u.routes
	open := phoneSheetOpen("rename:" + g.ID)
	provPhoneBtn(p, i18n.T("重命名", "Rename"), false).Key("rename").OnClick(func() {
		open.Set(true)
		st.focusName = true
	})
	phoneSheetFit(p, open, i18n.T("重命名路由组", "Rename route group"), "", func(float32) float32 { return 120 }, func() {
		ui.Column().Style(style.Gap(8), style.Padding(4, phoneX, 0, phoneX)).Children(func() {
			ui.Row().Style(style.Gap(10), style.Align(style.Center), style.MinHeight(phoneTap), style.Padding(0, 8)).Children(func() {
				swatch(p.routeColor(g.ID), 12).Style(style.NoShrink(true))
				u.groupName(p, all, g, 17).Style(style.Grow(1), style.Basis(0), style.MinWidth(0))
			})
			// What is wrong with the name typed.
			ui.Text(func() string {
				if st.nameOf.Get() == g.ID {
					return st.nameErr.Get()
				}
				return ""
			}).Style(style.FontSize(13), style.TextColor(p.signal))
			ui.Row().Children(func() {
				ui.Spacer()
				phoneBtn(p, i18n.T("完成", "Done"), true).Key("rename-done").OnClick(func() { open.Set(false) })
			})
		})
	})
}

// devShown is what the developer networks' item says, made again as it
// changes.
type devShown struct {
	empty bool
	line  string
	ahead int
}

// devItem is the developer networks at the top of the list: before every
// group, and with the user's rules that go before them.
func (u *UI) devItem(p *pal) {
	ui.DynamicOn(func() devShown {
		s := u.shownSettings()
		o := u.orderOf(s, routes.Build(s.Routing, s.Rules))
		if o.dev.Empty() {
			return devShown{empty: true}
		}
		line := i18n.T("Tailscale、VPN 和开发环境 · 总在最前，不能拖动", "Tailscale, VPNs, dev setups · always first, fixed")
		if ts := u.snap.Get().Dev.Env.Tailscale; ts.Installed {
			line = "Tailscale " + meshWord(s, ts) + " · " + i18n.T("总在最前", "always first")
		}
		return devShown{line: line, ahead: len(o.ahead)}
	}, func(v devShown) {
		if v.empty {
			return
		}
		b := ui.ButtonBase().Key("devnets:").Style(style.Direction(style.Vertical), style.Gap(2), style.Padding(8, 10), style.Radius(p.r(8)), style.Align(style.Stretch),
			style.Hover(style.Background(p.hover)))
		b.Tooltip(i18n.T("在设置的「开发者网络」里查看和调整", "See and change it under Developer networks in Settings")).OnClick(u.openDevnet).Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				u.shareMark("devnets", func() ui.Element { return swatch(p.faint, 9).Style(style.NoShrink(true)) })
				ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
					// The board's row's name flies here.
					u.share(routeNameMatch{"devnets"}, "route:devnets", func() ui.Element {
						return ui.Text(i18n.T("开发者网络", "Developer networks")).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(p.ink), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
					})
				})
				u.slideIn(ui.Text("›").Style(style.FontSize(13), style.TextColor(p.mute), style.NoShrink(true)), fromRight)
			})
			u.slideIn(ui.Text(v.line).Style(style.FontSize(11.5), style.TextColor(p.mute), style.SingleLine(true), style.Margin(0, 0, 0, 17)), fromLeft)
			if v.ahead > 0 {
				u.slideIn(ui.Textf(i18n.T("你的 %d 条规则在这些网络里，排在它前面", "%d of your rules are inside them and go before it"), v.ahead).
					Style(style.FontSize(11.5), style.TextColor(p.ink2), style.SingleLine(true), style.Margin(0, 0, 0, 17)), fromLeft)
			}
		})
	})
}
