package main

// 路由组: where traffic goes. A strict tree: a rule belongs to one service,
// a service to one route group, and only a group has an exit. The left
// column lists the groups, the right is the chosen one: its strategy, the
// same control as 代理's in-place expansion, and its services with their
// rules. Every change applies at once.
//
// Design: docs/product-ia.md and prototype/groups.html.

import (
	"fmt"
	"runtime"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/devnet"
	"github.com/oboo/moho/internal/geo"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

type routesUI struct {
	group string // the group shown
	svc   string // the service open, "" for none
	pol   bool   // the strategy card is open
	test  string // 测试一个地址
	// fillDNS: the imported config's page is asking before it copies the
	// config's DNS into the settings.
	fillDNS bool

	// The group's name as typed, and whose it is.
	name, nameOf, nameErr string
	focusName             bool
	nameH                 ui.Handle

	// The open service's name as typed, and whose it is.
	sname, snameOf, snameErr string

	// The new rule of the open service.
	rule, kind, ruleErr string
	resolve             bool // a rule of addresses looks names up (UserRule.Resolve)
	ruleH               ui.Handle
	focusRule           bool
	conflict            *ruleConflict
	picker              appPicker // the apps a rule of kind 应用 can be for

	// The rule of the user's edited in its row, by its text as mihomo
	// writes it ("" for none), and what it becomes.
	editing                               string
	editVal, editKind, editRoute, editErr string

	armed   string // "g:id" or "s:id": 删除 asks to be pressed again
	delTo   string // who inherits a group being deleted
	delDrop bool   // the user's own rules and services go with it

	// main is the group's column, edit the open service's editor as the
	// last frame laid it out, and reveal a service just opened, made or
	// moved here, to bring into view once it shows.
	main   *ui.ScrollState
	edit   ui.Rect
	reveal string

	rs ruleSetDraft // 导入规则集

	// order is what the list's order makes of the rules, this frame;
	// added is the rule just added, by its routes.ShadowKey, to say what
	// the order makes of it while that holds.
	order routeOrder
	added string
}

// ruleConflict is a rule that is already in another service.
type ruleConflict struct {
	rule routes.UserRule
	from routes.Service
}

// routeKinds are the choices for a new rule's kind; "" guesses. An
// application is among them where a rule for one can work.
func routeKinds() []string {
	out := []string{"", routes.KindSuffix, routes.KindDomain, routes.KindKeyword, routes.KindIP, routes.KindGeo, routes.KindGeoIP, routes.KindPort}
	if routes.AppRules {
		out = append(out, routes.KindApp)
	}
	return out
}

func routeKindLabels() []string {
	out := []string{i18n.T("自动识别", "Detect")}
	for _, k := range routeKinds()[1:] {
		out = append(out, routes.KindName(k))
	}
	return out
}

// openRoutes shows the tab at a group, and in it a service if svc is given.
func (u *UI) openRoutes(group, svc string) {
	u.page = "routes"
	u.selectGroup(group)
	u.routes.svc, u.routes.reveal = svc, svc
}

// ruleHome is where in 路由组 the rule a connection matched lives.
func (u *UI) ruleHome(cn Conn) (group, svc string, ok bool) {
	if u.snap.Imported != nil {
		return "", "", false // the rule is the config's: nowhere here to show it
	}
	st := u.shownSettings()
	sv, found := routes.FindMatched(routes.Build(st.Routing, st.Rules), cn.Rule, cn.Payload)
	return sv.Group, sv.ID, found
}

func (u *UI) selectGroup(id string) {
	r := &u.routes
	r.group, r.svc, r.pol, r.armed, r.nameOf, r.nameErr, r.reveal = id, "", false, "", "", "", ""
	u.home.region, u.home.query, u.home.picking = "", "", ""
	u.clearRuleDraft()
	u.closeRuleSetImport()
}

func (u *UI) clearRuleDraft() {
	r := &u.routes
	r.rule, r.ruleErr, r.conflict, r.snameOf, r.snameErr, r.resolve = "", "", nil, "", "", false
	r.editing, r.editErr, r.added = "", "", ""
}

// changeRouting changes route groups as setOpt changes an option, at once
// on the page and then in the app, from the main window.
func (u *UI) changeRouting(fn func(*settings.Settings), after func()) {
	next := u.shownSettings().Clone()
	fn(&next)
	u.set.over = &next
	u.set.seq++
	if u.app == nil {
		return
	}
	seq := u.set.seq
	go func() {
		err := u.app.updateSettings(fn)
		if err == nil && after != nil {
			after()
		}
		saved := u.app.settings.Get()
		u.win.Update(func() {
			u.snap.Settings = saved
			if u.set.seq == seq {
				u.set.over = nil
			}
			if err != nil {
				u.toasts = append(u.toasts, err.Error())
			}
		})
	}()
}

// setRule puts r in the rules, or takes it out, and closes the connections
// it matches that go elsewhere, so that the change shows.
func (u *UI) setRule(r routes.UserRule, removed bool) {
	keep := r.Route
	if removed {
		keep = ""
	}
	u.changeRouting(func(s *settings.Settings) {
		if removed {
			s.Rules = routes.Remove(s.Rules, r)
			return
		}
		s.Routing.Claim(s.Rules, r)
		s.Rules = routes.Upsert(s.Rules, r)
	}, func() { u.app.reroute(r, keep) })
}

// policy is route rid's policy as the page shows it.
func (u *UI) policy(rid string) routes.Policy {
	q := u.shownSettings().Routing.Policy(rid)
	if q.Mode == "" {
		q.Mode = routes.ModeAuto
	}
	return q
}

func (u *UI) setStrategy(rid, mode string) {
	if u.policy(rid).Mode == mode {
		return
	}
	cur := u.route(rid).Node
	u.home.region, u.home.query, u.home.picking = "", "", ""
	u.changeRouting(func(s *settings.Settings) { s.Routing.SetStrategy(rid, mode, cur) }, nil)
}

// changePolicy edits a group's strategy settings.
func (u *UI) changePolicy(rid string, fn func(*routes.Policy)) {
	u.changeRouting(func(s *settings.Settings) { s.Routing.ChangePolicy(rid, fn) }, nil)
}

func modeName(mode string) string {
	switch mode {
	case routes.ModeOrder:
		return i18n.T("顺序备用", "Backup order")
	case routes.ModeFixed:
		return i18n.T("固定节点", "Fixed node")
	}
	return i18n.T("自动最快", "Fastest")
}

// stratSeg chooses a route group's strategy.
func (u *UI) stratSeg(c *ui.Context, p *pal, rid string) {
	cur := u.policy(rid).Mode
	ui.Row(c).Padding(2).Radius(p.r(8)).Background(p.hair2).Children(func() {
		for _, mode := range routes.Modes {
			on := cur == mode
			b := ui.ButtonBase(c.Key(mode)).Padding(3, 11).Radius(p.r(6))
			if on && !p.brackets() {
				b.Background(p.card).Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, .12))
			}
			picked(b, p, on).OnClick(func() { u.setStrategy(rid, mode) }).Children(func() {
				w := 500
				if on {
					w = 600
				}
				p.word(c, modeName(mode)).FontSize(12).FontWeight(w).TextColor(p.ink).NoWrap()
			})
		}
	})
}

// autoSeg is what a group's in-place expansion offers: its strategy, and
// the way to what it carries.
func (u *UI) autoSeg(c *ui.Context, p *pal, rid string) {
	if u.snap.Imported != nil {
		return // a group's strategy is its kind, and the config's
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		btn(c.Key("services"), p, i18n.T("服务和规则", "Services and rules")).OnClick(func() { u.openRoutes(rid, "") })
		if !u.route(rid).Direct {
			u.stratSeg(c, p, rid)
		}
	})
}

// setExitDirect says whether group rid's traffic goes without a node, and
// closes its connections, so that the change shows.
func (u *UI) setExitDirect(rid string, on bool) {
	u.changeRouting(func(s *settings.Settings) {
		s.Routing.ChangePolicy(rid, func(q *routes.Policy) { q.Direct = on })
	}, func() { u.app.closeRoute(rid) })
}

// exitChoice is where group rid's traffic leaves: by a node, or directly.
// It comes before the node strategy, which only the first of those has.
func (u *UI) exitChoice(c *ui.Context, p *pal, rid string) {
	q := u.policy(rid)
	opt := func(key, title, sub string, on bool, onClick func()) {
		b := ui.ButtonBase(c.Key(key)).Column().Gap(1).Grow(1).Basis(0).MinWidth(0).Padding(9, 12).Radius(p.r(8)).AlignItems(ui.Start)
		switch {
		case on && p.brackets():
			picked(b.Border(1, p.hair), p, on)
		case on:
			b.Border(1.5, p.ink)
		default:
			b.Border(1, p.hair)
			if b.Hovered() {
				b.Background(p.hover)
			}
		}
		b.OnClick(onClick).Children(func() {
			ui.Text(c, title).FontSize(13.5).FontWeight(600).TextColor(p.ink).NoWrap()
			ui.Text(c, sub).FontSize(11.5).TextColor(p.mute).SingleLine()
		})
	}
	ui.Column(c.Key("exit-choice")).Gap(8).Children(func() {
		ui.Row(c).Gap(8).Children(func() {
			opt("node", i18n.T("走节点", "Via a node"), modeName(q.Mode), !q.Direct, func() {
				if q.Direct {
					u.setExitDirect(rid, false)
				}
			})
			// A locked group never goes direct: its lock comes off first.
			if u.shownSettings().Routing.Locked(rid) {
				opt("direct", i18n.T("直接连接", "Direct"), i18n.T("已锁定出口，先关掉出口锁定", "The exit is locked; turn the lock off first"), false, func() {})
			} else {
				opt("direct", i18n.T("直接连接", "Direct"), i18n.T("不经过节点，用本机网络", "No node, this machine's network"), q.Direct, func() {
					if !q.Direct {
						u.setExitDirect(rid, true)
					}
				})
			}
			u.lockChip(c, p, rid)
		})
		if q.Direct {
			text := i18n.T("没命中规则的网站会用本机网络访问。当前网络打不开的网站，需要加规则送到走节点的路由组。", "Sites no rule matches use this machine's network. A site that won't open on it needs a rule sending it to a route group with a node.")
			if rid != routes.Default {
				text = i18n.T("这个路由组的流量用本机网络访问，不经过节点。节点策略会保留，切回「走节点」后和原来一样。", "This group's traffic uses this machine's network, with no node. Its node strategy is kept, and is as it was once you switch back to a node.")
			}
			if u.snap.Mode == "global" {
				text += i18n.T("现在是全局模式，所有流量仍走节点，回到规则模式后生效。", " Global mode sends everything through a node, so this applies once you're back in rule mode.")
			}
			ui.Text(c, text).FontSize(12).TextColor(p.ink2).Padding(9, 12).Radius(p.r(8)).Background(p.warn.Alpha(.13))
		}
	})
}

// groupExit is the body of a route group's detail: where it leaves, and
// the nodes if a node is what it leaves by.
func (u *UI) groupExit(c *ui.Context, p *pal, rid string, w float32) {
	if u.snap.Imported == nil && routes.ChoosesExit(rid) {
		choice := func() {
			ui.Column(c).Padding(10, 26, 12, 26).Shrink(0).Children(func() { u.exitChoice(c, p, rid) })
		}
		if u.route(rid).Direct {
			choice()
			return
		}
		u.nodePicker(c, p, rid, w, choice)
		return
	}
	u.nodePicker(c, p, rid, w, nil)
}

// The route list's measures: matchLine draws through its swatches by them.
const (
	matchRowH    = 58
	matchLabelH  = 30
	matchNameH   = 22
	matchSwatchY = (matchRowH-40)/2 + matchNameH/2 // from a row's top
	matchSwatchX = 15
	matchGap     = 9 // the line stops this far from a swatch's middle
)

// matchLabel introduces the row for what the others miss.
func (u *UI) matchLabel(c *ui.Context, p *pal, other RouteView) {
	text := i18n.T("以上规则都没命中", "None of the rules above matched")
	if other.Share > 0 {
		text = fmt.Sprintf(i18n.T("以上规则都没命中 · 今日还剩 %d%% 的流量", "None of the rules above matched · %d%% of today's traffic is left"), int(other.Share*100+.5))
	}
	ui.Row(c).Height(matchLabelH).AlignItems(ui.Center).Padding(0, 10, 0, 32).Children(func() {
		ui.Text(c, text).FontSize(11).FontWeight(600).TextColor(p.mute).SingleLine()
	})
}

// matchLine runs down through the route groups' swatches into the row for
// what none of them matched: rules are tried in turn, and what isn't caught
// goes on. A hairline of one quiet color, so the swatches keep theirs.
func (u *UI) matchLine(c *ui.Context, p *pal, rest []RouteView, other RouteView) {
	if len(rest) == 0 {
		return
	}
	n := len(rest)
	col := p.faint
	y := func(i int) float32 { return float32(matchRowH*i + matchSwatchY) }
	endY := float32(matchRowH*n+matchLabelH) + matchSwatchY - matchGap
	ui.Box(c.Key("line")).Absolute().Left(0).Top(0).Bottom(0).Width(30).IgnoreInput(true).AccessHidden(true).Draw(func(pt *ui.Painter, r ui.Rect) {
		x := r.X + matchSwatchX
		var path ui.Path
		path.MoveTo(x, r.Y+2).LineTo(x, r.Y+y(0)-matchGap)
		for i := 0; i < n-1; i++ {
			path.MoveTo(x, r.Y+y(i)+matchGap).LineTo(x, r.Y+y(i+1)-matchGap)
		}
		path.MoveTo(x, r.Y+y(n-1)+matchGap).LineTo(x, r.Y+endY-6)
		path.Cap(ui.RoundCap)
		pt.StrokePath(&path, 1, col)
		var tip ui.Path
		tip.MoveTo(x-3.5, r.Y+endY-6).LineTo(x+3.5, r.Y+endY-6).LineTo(x, r.Y+endY).Close()
		pt.FillPath(&tip, col)
	})
}

// chip is one choice of a row of toggles. It keeps the width widest takes
// chosen, the widest its label gets, so that in a row that wraps, choosing
// never moves a chip to another line from under the pointer. widest is the
// label with its highest count; a lower one has no more digits, but can be
// wider, as 0 is than 1, so the digits are measured as the widest there is.
func chip(c *ui.Context, p *pal, key, label, widest string, on bool, onClick func()) {
	chipStruck(c, p, key, label, widest, on, false, onClick)
}

// chipStruck is a chip whose label, if struck, is crossed out: a choice
// that leaves its thing out.
func chipStruck(c *ui.Context, p *pal, key, label, widest string, on, struck bool, onClick func()) {
	measure := func(s string) float32 {
		w, _ := c.MeasureText(0, ui.Span{Text: s, Size: 12, Weight: 600})
		return w
	}
	digit, dw := '0', float32(0)
	for d := '0'; d <= '9'; d++ {
		if w := measure(string(d)); w > dw {
			digit, dw = d, w
		}
	}
	tw := measure(strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return digit
		}
		return r
	}, widest))
	b := ui.ButtonBase(c.Key(key)).Padding(3, 10).Radius(p.r(99)).Shrink(0).MinWidth(tw + 20).Justify(ui.Center)
	switch {
	case on:
		b.Background(p.hair2)
	case b.Hovered():
		b.Background(p.hover)
	}
	col, w := p.mute, 500
	if on {
		col, w = p.ink, 600
	}
	b.OnClick(onClick).Children(func() {
		t := ui.Text(c, label).FontSize(12).FontWeight(w).TextColor(col).NoWrap()
		if struck {
			t.Strikethrough()
		}
	})
}

// toggled is list with v added, or taken out if it was in.
func toggled(list []string, v string) []string {
	if i := slices.Index(list, v); i >= 0 {
		return slices.Delete(slices.Clone(list), i, i+1)
	}
	return append(slices.Clone(list), v)
}

// scopeRows is 自动最快's range: which nodes the fastest is picked from.
func (u *UI) scopeRows(c *ui.Context, p *pal, rid string, q routes.Policy) {
	row := func(key, label string, body func()) {
		ui.Row(c.Key(key)).Gap(10).AlignItems(ui.Baseline).Children(func() {
			ui.Text(c, label).FontSize(11.5).TextColor(p.mute).NoWrap().Width(30).Shrink(0)
			// Wrapped, not scrolled: a row this short would be half covered
			// by its scroll bar, which takes presses before the chips do.
			ui.Row(c.Key("chips")).Wrap().GapX(2).GapY(4).AlignItems(ui.Center).Grow(1).Shrink(1).Basis(0).MinWidth(0).Children(body)
		})
	}
	count := func(match func(NodeView) bool) string {
		n := 0
		for _, v := range u.snap.Nodes {
			if match(v) {
				n++
			}
		}
		return fmt.Sprintf(" %d", n)
	}
	ui.Column(c).Gap(6).Padding(10, 26).BorderWidth(0, 0, 1, 0).BorderColor(p.hair2).Children(func() {
		row("regions", i18n.T("地区", "Where"), func() {
			u.regionChips(c, p, rid, q, func(r string) (label, widest string) {
				in := func(n NodeView) bool { return n.Where.Place != nil && n.Where.Place.Country == r }
				return r + count(func(n NodeView) bool {
					return in(n) && q.FromProvider(n.Provider)
				}), r + count(in)
			})
		})
		row("providers", i18n.T("来源", "From"), func() {
			all := i18n.T("全部", "All")
			chip(c, p, "all", all, all, len(q.Providers) == 0, func() { u.changePolicy(rid, func(q *routes.Policy) { q.Providers, q.ExceptProviders = nil, false }) })
			for _, pv := range u.snap.Providers {
				if !pv.Enabled {
					continue
				}
				id := pv.ID
				in := func(n NodeView) bool { return n.Provider == id }
				label := pv.Name + count(func(n NodeView) bool {
					return in(n) && (len(q.Regions) == 0 || n.Where.Place != nil && slices.Contains(q.Regions, n.Where.Place.Country))
				})
				picked := slices.Contains(q.Providers, id)
				chipStruck(c, p, id, label, pv.Name+count(in), picked, picked && q.ExceptProviders, func() {
					u.changePolicy(rid, func(q *routes.Policy) {
						if q.Providers = toggled(q.Providers, id); len(q.Providers) == 0 {
							q.ExceptProviders = false // 全部 again, which starts over at 只用
						}
					})
				})
			}
			// What the picked ones are: the only ones used, or the ones
			// left out (a provider added later is then used too).
			if len(q.Providers) > 0 {
				ui.Box(c).Width(10)
				only, except := i18n.T("只用所选", "Only these"), i18n.T("排除所选", "All but these")
				chip(c, p, "only", only, only, !q.ExceptProviders, func() {
					u.changePolicy(rid, func(q *routes.Policy) { q.ExceptProviders = false })
				})
				chip(c, p, "except", except, except, q.ExceptProviders, func() {
					u.changePolicy(rid, func(q *routes.Policy) { q.ExceptProviders = true })
				})
			}
		})
		row("nodes", i18n.T("节点", "Nodes"), func() {
			h := &u.home
			picking := h.picking == rid
			all := i18n.T("全部", "All")
			chip(c, p, "all", all, all, len(q.Nodes) == 0 && !picking, func() {
				h.picking = ""
				u.changePolicy(rid, func(q *routes.Policy) { q.Nodes, q.ExceptNodes = nil, false })
			})
			// The count says what the picks are, as on the phone: the only
			// nodes used, or the ones left out. The chip keeps the width of
			// the longest so switching between them does not move the row.
			picked := func(n int) string { return fmt.Sprintf(i18n.T("已选 %d", "%d picked"), n) }
			if q.ExceptNodes {
				picked = func(n int) string { return fmt.Sprintf(i18n.T("已排除 %d", "%d excluded"), n) }
			}
			pick := i18n.T("挑选…", "Pick…")
			if len(q.Nodes) > 0 {
				pick = picked(len(q.Nodes))
			}
			widest := i18n.T("挑选…", "Pick…")
			for _, w := range []string{fmt.Sprintf(i18n.T("已选 %d", "%d picked"), max(len(q.Nodes), 10)), fmt.Sprintf(i18n.T("已排除 %d", "%d excluded"), max(len(q.Nodes), 10))} {
				if len(w) > len(widest) {
					widest = w
				}
			}
			chip(c, p, "pick", pick, widest, len(q.Nodes) > 0 || picking, func() {
				if picking {
					h.picking = ""
				} else {
					h.picking = rid
				}
			})
			if picking {
				ui.ButtonBase(c.Key("done")).Padding(3, 10).OnClick(func() { h.picking = "" }).Children(func() {
					ui.Text(c, i18n.T("完成", "Done")).FontSize(12).FontWeight(600).TextColor(p.ink).Underline().NoWrap()
				})
			}
			// What the picked nodes are: the only ones used, or the ones
			// left out, as the providers row above does. Shown as soon as
			// picking starts, before the first node is ticked.
			if picking || len(q.Nodes) > 0 {
				ui.Box(c).Width(10)
				only, except := i18n.T("只用所选", "Only these"), i18n.T("排除所选", "All but these")
				chip(c, p, "nodes-only", only, only, !q.ExceptNodes, func() {
					u.changePolicy(rid, func(q *routes.Policy) { q.ExceptNodes = false })
				})
				chip(c, p, "nodes-except", except, except, q.ExceptNodes, func() {
					u.changePolicy(rid, func(q *routes.Policy) { q.ExceptNodes = true })
				})
			}
		})
		row("by", i18n.T("选法", "By"), func() {
			delay, dl := i18n.T("延迟", "Delay"), i18n.T("下载速度", "Download speed")
			chip(c, p, "delay", delay, delay, q.DownloadEvery == 0, func() {
				u.changePolicy(rid, func(q *routes.Policy) { q.DownloadEvery = 0 })
			})
			chip(c, p, "download", dl, dl, q.DownloadEvery > 0, func() {
				u.changePolicy(rid, func(q *routes.Policy) {
					if q.DownloadEvery == 0 {
						q.DownloadEvery = defaultDownloadEvery
					}
				})
			})
			if q.DownloadEvery > 0 {
				ui.Box(c).Width(10)
				for _, hrs := range routes.DownloadEveries {
					label := fmt.Sprintf(i18n.T("每 %d 小时", "Every %d h"), hrs)
					chip(c, p, fmt.Sprint("every", hrs), label, label, q.DownloadEvery == hrs, func() {
						u.changePolicy(rid, func(q *routes.Policy) { q.DownloadEvery = hrs })
					})
				}
			}
		})
	})
}

// exitWord is where a group leaves now, in a few words.
func (u *UI) exitWord(r RouteView) string {
	if r.Direct {
		return noNodeWord(r)
	}
	switch r.Broken {
	case "":
	case "fixed":
		return fmt.Sprintf(i18n.T("%s 不通", "%s is down"), u.nodeDisplay(r.Policy.Fixed))
	default:
		return i18n.T("没有可用节点", "No usable node")
	}
	if n, ok := u.node(r.Node); ok {
		return nodeFlag2(n) + n.Display
	}
	return "—"
}

func (u *UI) nodeDisplay(name string) string {
	if n, ok := u.node(name); ok {
		return n.Display
	}
	return geo.Visible(display(name))
}

// nodeFlag2 is a node's flag as text, with a space after it.
func nodeFlag2(n NodeView) string {
	if n.Where.Place != nil && n.Where.Place.Flag != "" {
		return n.Where.Place.Flag + " "
	}
	return ""
}

// policyWord is a strategy in a few words: 自动最快 · HK.
func (u *UI) policyWord(r RouteView) string {
	if r.Direct {
		return noNodeWord(r)
	}
	q := u.policy(r.ID)
	switch q.Mode {
	case routes.ModeOrder:
		if i := slices.Index(q.Order, r.Node); i >= 0 && r.Broken == "" {
			return fmt.Sprintf(i18n.T("顺序备用 · 第 %d 位", "Backup order · No. %d"), i+1)
		}
	case routes.ModeAuto:
		name := modeName(q.Mode)
		if q.ByDownload() {
			name = i18n.T("下载最快", "Fastest download")
		}
		if w := scopeWord(q, u.providerName); w != "" {
			return name + " · " + w
		}
		return name
	}
	return modeName(q.Mode)
}

func (u *UI) delayWord(r RouteView) (string, ui.Color, bool) {
	n, ok := u.node(r.Node)
	if r.Direct || r.Broken != "" || !ok {
		return "—", ui.Color{}, false
	}
	n = n.On(r.ID)
	u.see(n.Name, r.Main.URL)
	return fmtDelay(n), ui.Color{}, n.Tested
}

// ---- The page ----

func (u *UI) routesPage(c *ui.Context, p *pal) {
	if u.snap.Imported != nil {
		u.importedPage(c, p)
		return
	}
	s := u.shownSettings()
	all := routes.Build(s.Routing, s.Rules)
	st := &u.routes
	at := slices.IndexFunc(all, func(r routes.Route) bool { return r.ID == st.group })
	if at < 0 {
		u.selectGroup(routes.Default)
		at = max(0, slices.IndexFunc(all, func(r routes.Route) bool { return r.ID == routes.Default }))
	}
	nsvc, nrules := 0, 0
	for _, r := range all {
		for _, sv := range r.Services {
			if !sv.Mine && !sv.Off {
				nsvc++
			}
			nrules += len(sv.Live())
		}
	}
	st.order = u.orderOf(s, all)
	ui.Column(c).Fill().Children(func() {
		pageHead(c, p, i18n.T("路由组 · 流量往哪里去", "Routes · Where traffic goes"),
			fmt.Sprintf(i18n.T("%d 个路由组", "%d route groups"), len(all)),
			fmt.Sprintf(i18n.T("%d 个服务 · %d 条规则，从上到下匹配", "%d services · %d rules, tried from the top down"), nsvc, nrules), true, nil)
		u.routesTester(c, p, s, all)
		u.hiddenBanner(c, p, all)
		ui.Row(c).Grow(1).Basis(0).MinHeight(0).Padding(0, 26, 18, 26).Gap(18).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Width(244).Shrink(0).Gap(8).Children(func() {
				ui.Scroll(c.Key("list")).Grow(1).Basis(0).MinHeight(0).Gap(2).Children(func() {
					u.devItem(c, p)
					for _, r := range all {
						if r.ID != routes.Default {
							u.routesItem(c, p, r)
						}
					}
					ui.Text(c, i18n.T("以上规则都没命中", "None of the rules above matched")).FontSize(11).FontWeight(600).TextColor(p.mute).SingleLine().Padding(8, 10, 2, 10)
					u.routesItem(c, p, all[slices.IndexFunc(all, func(r routes.Route) bool { return r.ID == routes.Default })])
				})
				ui.Text(c, i18n.T("从上到下匹配：第一个有规则能认出这个连接的路由组决定它走哪里，规则写得多具体都不改变这个顺序。拖动可以调整顺序。", "Tried from the top down: the first group with a rule that knows a connection decides where it goes, however specific a rule below is. Drag to reorder.")).
					FontSize(11).TextColor(p.mute).Padding(0, 10)
				btn(c.Key("new"), p, i18n.T("＋ 新建路由组", "＋ New route group")).AlignSelf(ui.Start).OnClick(func() { u.newGroup(all) })
			})
			main := ui.Scroll(c.Key("main:"+st.group)).Grow(1).Basis(0).MinWidth(0).Padding(0, 12, 0, 0)
			// Both last as long as the column: a group comes up at its top,
			// with 我添加的 first if it has rules then, and keeps that order
			// while it shows, so that adding the first rule or removing the
			// last doesn't carry the list away from under the pointer.
			st.main = ui.Local(main, "scroll", func() ui.ScrollState { return ui.ScrollState{} })
			mineUp := *ui.Local(main, "mine-up", func() bool { return hasMine(all[at]) })
			main.TrackScroll(st.main).Children(func() {
				u.routesGroup(c, p, all, all[at], mineUp)
			})
		})
	})
}

func (u *UI) newGroup(all []routes.Route) {
	base := i18n.T("新路由组", "New group")
	s := u.shownSettings().Clone()
	id := s.Routing.AddGroup(s.Rules, base)
	u.changeRouting(func(s *settings.Settings) { s.Routing.AddGroup(s.Rules, base) }, nil)
	u.selectGroup(id)
	u.routes.focusName = true
}

// groupDrag and setDrag are a route group and a rule set being dragged to
// another's place, by their ids.
type (
	groupDrag string
	setDrag   string
)

// sortsGroup makes group id's row b one to drag to another group's place,
// and the place of a group dragged to it. mark, called among the row's
// children, draws the edge the dragged group would come in at: under this
// one if it comes from above, over it if from below.
func (u *UI) sortsGroup(c *ui.Context, p *pal, b ui.Element, id string) (mark func()) {
	b.Drag(groupDrag(id)).Tooltip(i18n.T("拖动调整顺序", "Drag to reorder"))
	if b.Dragging() {
		b.Opacity(.35)
	}
	if d, ok := ui.Drop[groupDrag](b); ok && string(d) != id {
		u.changeRouting(func(s *settings.Settings) { s.Routing.MoveGroup(string(d), id) }, nil)
	}
	d, over := ui.DragOver[groupDrag](b)
	return func() {
		if !over || string(d) == id {
			return
		}
		order := u.shownSettings().Routing.GroupOrder()
		line := ui.Box(c.Key("drop")).Absolute().Left(0).Right(0).Height(2).Radius(1).Background(p.accentLine).IgnoreInput(true).AccessHidden(true)
		if slices.Index(order, string(d)) < slices.Index(order, id) {
			line.Bottom(0)
		} else {
			line.Top(0)
		}
	}
}

// grip is three bars, the mark of a row that can be dragged, in a box of
// size.
func grip(c *ui.Context, col ui.Color, size float32) ui.Element {
	return ui.Column(c).Size(size, size).Shrink(0).Justify(ui.Center).AlignItems(ui.Stretch).Gap(2.5).IgnoreInput(true).AccessHidden(true).Children(func() {
		for range 3 {
			ui.Box(c).Height(1.5).Radius(1).Background(col)
		}
	})
}

func (u *UI) routesItem(c *ui.Context, p *pal, r routes.Route) {
	st := &u.routes
	on := st.group == r.ID
	v := u.route(r.ID)
	b := ui.ButtonBase(c.Key(r.ID)).Column().Gap(2).Padding(8, 10).Radius(p.r(8)).AlignItems(ui.Stretch)
	switch {
	case on:
		b.Background(p.hair2)
	case b.Hovered():
		b.Background(p.hover)
	}
	movable := routes.Movable(r.ID)
	mark := func() {}
	if movable {
		mark = u.sortsGroup(c, p, b, r.ID)
	}
	b.OnClick(func() { u.selectGroup(r.ID) }).Children(func() {
		mark()
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			swatch(c, p.routeColor(r.ID), 9).Shrink(0)
			ui.Text(c, routes.Title(r)).FontSize(13).FontWeight(600).TextColor(p.ink).SingleLine().Grow(1).Basis(0).MinWidth(0)
			if d, _, _ := u.delayWord(v); !r.Direct {
				ui.Text(c, d).FontSize(11.5).FontFeatures("tnum").TextColor(p.mute).NoWrap().Shrink(0)
			}
		})
		line := u.exitWord(v)
		if r.Direct && !v.Direct { // just chosen: the app has yet to say so
			line = noNodeWord(v)
		}
		if !r.Direct {
			line = modeName(u.policy(r.ID).Mode) + " · " + line
		}
		col := p.mute
		if v.Broken != "" {
			col = p.signal
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			shimmer(ui.Text(c, line).FontSize(11.5).TextColor(col).SingleLine(), u.pending("node:"+r.ID), p).Margin(0, 0, 0, 17).Grow(1).Basis(0).MinWidth(0)
			if movable {
				gc := p.faint
				if b.Hovered() {
					gc = p.ink2
				}
				grip(c, gc, 10)
			}
		})
	})
}

// routesTester says where an address would go: group, service and rule.
func (u *UI) routesTester(c *ui.Context, p *pal, s settings.Settings, all []routes.Route) {
	st := &u.routes
	ui.Row(c).Margin(0, 26, 12, 26).Padding(8, 14).Gap(12).AlignItems(ui.Center).Radius(p.r(10)).Background(p.card).Border(1, p.hair).Children(func() {
		ui.Text(c, i18n.T("测试一个地址", "Test an address")).FontSize(12.5).FontWeight(600).TextColor(p.ink).NoWrap().Shrink(0)
		ui.TextInput(c.Key("test"), &st.test).Label(i18n.T("测试地址", "Address to test")).Placeholder(i18n.T("api.anthropic.com 或 github.com:22", "api.anthropic.com or github.com:22")).
			Padding(4, 8).Radius(p.r(6)).Background(p.paper).Border(1, p.hair).FontSize(12.5).Font(actMono).Width(280).Shrink(0)
		ui.Row(c).Gap(7).AlignItems(ui.Center).Grow(1).Basis(0).MinWidth(0).Children(func() { u.testerPath(c, p, s, all) })
	})
}

func (u *UI) testerPath(c *ui.Context, p *pal, s settings.Settings, all []routes.Route) {
	st := &u.routes
	sep := func(t string) { ui.Text(c, t).FontSize(12).TextColor(p.faint).Shrink(0) }
	if strings.TrimSpace(st.test) == "" {
		ui.Text(c, i18n.T("输入域名或 IP，可加端口，看它会走哪里", "Type a domain or an IP, a port after it if you like, to see where it goes")).FontSize(12).TextColor(p.faint).SingleLine()
		return
	}
	conn, err := routes.ParseConn(st.test)
	if err != nil {
		ui.Text(c, err.Error()).FontSize(12).TextColor(p.signal).SingleLine()
		return
	}
	host := conn.Host
	if r, ok := u.takenByDev(all, routes.Active(all, s.Rules), host); ok && host != "" { // before every group
		swatch(c, p.faint, 9).Shrink(0)
		ui.Text(c, i18n.T("开发者网络", "Developer networks")).FontSize(12.5).FontWeight(600).TextColor(p.ink).NoWrap().Shrink(0)
		sep("/")
		ui.Text(c, r.Text).FontSize(11.5).Font(actMono).TextColor(p.mute).SingleLine().Shrink(1).MinWidth(0)
		sep("→")
		to := r.Target
		if to == devnet.Direct {
			to = i18n.T("直接连接", "Direct")
		}
		ui.Text(c, to).FontSize(12.5).FontWeight(600).TextColor(p.ink).SingleLine().Shrink(1).MinWidth(0)
		return
	}
	id, rule, set, _, sure := routes.ExplainConn(conn, routes.Active(all, s.Rules), all, u.matchRuleSet())
	seen := false
	if !sure && host != "" {
		for i := len(u.act.conns) - 1; i >= 0; i-- {
			if cn := u.act.conns[i]; (cn.Host == host || cn.IP == host) && cn.Route != "" {
				id, rule, seen = cn.Route, actRule(cn), true
				break
			}
		}
	}
	if id == "" {
		ui.Text(c, i18n.T("没有命中域名规则：国内网站和局域网按 GeoSite / GeoIP 走「直连」，其余归「其他流量」。", "No domain rule matches it: mainland sites and the LAN go Direct by GeoSite / GeoIP, the rest is Other.")).
			FontSize(12).TextColor(p.ink2).SingleLine().Tooltip(host)
		return
	}
	v := u.route(id)
	swatch(c, p.routeColor(id), 9).Shrink(0)
	ui.Text(c, v.Name).FontSize(12.5).FontWeight(600).TextColor(p.ink).NoWrap().Shrink(0)
	var sv routes.Service
	found := false
	if !seen {
		if set != "" {
			sv, found = routes.FindMatched(all, "RuleSet", routes.RuleSetProvider(set))
		} else {
			sv, found = routes.FindRule(all, rule)
		}
		if found {
			sep("/")
			ui.Text(c, routes.ServiceTitle(sv)).FontSize(12.5).TextColor(p.ink).NoWrap().Shrink(0)
		}
	}
	sep("/")
	ui.Text(c, rule).FontSize(11.5).Font(actMono).TextColor(p.mute).SingleLine().Shrink(1).MinWidth(0)
	sep("→")
	ui.Text(c, u.exitWord(v)).FontSize(12.5).FontWeight(600).TextColor(p.ink).SingleLine().Shrink(1).MinWidth(0)
	if found {
		ui.Spacer(c)
		ui.ButtonBase(c.Key("see")).Shrink(0).OnClick(func() { u.openRoutes(id, sv.ID) }).Children(func() {
			ui.Text(c, i18n.T("查看", "View")).FontSize(12).FontWeight(600).Underline().TextColor(p.ink).NoWrap()
		})
	}
}

// hasMine tells whether r's 我添加的 has rules.
func hasMine(r routes.Route) bool {
	for _, s := range r.Services {
		if s.Mine && len(s.Rules) > 0 {
			return true
		}
	}
	return false
}

// routesGroup is the chosen group: name, strategy, services. 我添加的 is
// listed first when mineUp, and last otherwise.
func (u *UI) routesGroup(c *ui.Context, p *pal, all []routes.Route, r routes.Route, mineUp bool) {
	st := &u.routes
	v := u.route(r.ID)
	fixedName := routes.Fixed(r.ID)
	if st.nameOf != r.ID {
		st.name, st.nameOf, st.nameErr = routes.Title(r), r.ID, ""
	}
	named := 0
	live := 0
	for _, sv := range r.Services {
		if !sv.Mine && !sv.Off {
			named++
		}
		live += len(sv.Live())
	}
	share := int(v.Share*100 + .5)
	count := fmt.Sprintf(i18n.T("今日 %d%% 的流量", "%d%% of today's traffic"), share)
	if r.ID != routes.Default {
		count = fmt.Sprintf(i18n.T("%d 个服务 · %d 条规则 · 今日 %d%% 的流量", "%d services · %d rules · %d%% of today's traffic"), named, live, share)
	}
	if r.Reject { // it carries none
		count = fmt.Sprintf(i18n.T("%d 个服务 · %d 条规则", "%d services · %d rules"), named, live)
	}
	ui.Row(c).Gap(10).AlignItems(ui.Center).Padding(2, 0, 10, 0).Children(func() {
		swatch(c, p.routeColor(r.ID), 12).Shrink(0)
		if fixedName {
			ui.Text(c, routes.Title(r)).FontSize(22).FontWeight(700).TextColor(p.ink).NoWrap()
		} else {
			in := ui.TextInput(c.Key("name"), &st.name).Bind(&st.nameH).Label(i18n.T("路由组名字", "Route group name")).
				FontSize(22).FontWeight(700).TextColor(p.ink).Padding(0, 4).Margin(0, 0, 0, -4).Radius(p.r(6)).Grow(1).Basis(0).MinWidth(0)
			if st.focusName {
				st.focusName = false
				st.nameH.Focus(c)
			}
			switch {
			case st.nameErr != "":
				in.Border(1, p.signal)
			case st.nameH.Focused(c):
				in.Border(1, p.hair)
			default: // reads as the title until it's being edited
				in.Border(1, ui.RGBA(0, 0, 0, 0)).Background(ui.RGBA(0, 0, 0, 0))
			}
			if in.Changed() {
				st.nameErr = routes.GroupNameError(all, r.ID, st.name)
				if st.nameErr == "" {
					name := st.name
					u.changeRouting(func(s *settings.Settings) { s.Routing.RenameGroup(r.ID, name) }, nil)
				}
			}
		}
		if fixedName {
			ui.Spacer(c)
		}
		ui.Text(c, count).FontSize(12).FontFeatures("tnum").TextColor(p.mute).NoWrap().Shrink(0)
	})
	if st.nameErr != "" {
		ui.Text(c, st.nameErr).FontSize(11.5).TextColor(p.signal).Padding(0, 0, 8, 22)
	}
	note := func(t string) {
		ui.Text(c, t).FontSize(12).TextColor(p.mute).Padding(9, 12).Radius(p.r(8)).Background(p.hair2).Margin(0, 0, 10, 0)
	}
	if r.Reject {
		note(i18n.T("命中这里规则的连接会被拒绝，不经过节点，所以没有节点策略。", "Connections matching the rules here are refused, with no node, so there's no node strategy."))
	} else if !routes.ChoosesExit(r.ID) {
		note(i18n.T("这里的流量直接连接，不经过节点，所以没有节点策略。", "Traffic here connects directly, with no node, so there's no node strategy."))
	} else {
		ui.Column(c).Margin(0, 0, 14, 0).Children(func() { u.exitChoice(c, p, r.ID) })
		if !r.Direct {
			u.strategyCard(c, p, v)
		}
	}
	if routes.Pointless(r.ID) {
		note(pointlessNote())
	}
	u.servicesHead(c, p, all, r)
	if st.rs.open {
		u.ruleSetImport(c, p, all, r)
	}
	list := slices.Clone(r.Services)
	mineAt := func(s routes.Service) int {
		switch {
		case s.Source != "": // up here, so that one just imported is in view
			return 1
		case !s.Mine:
			return 2
		case mineUp:
			return 0
		}
		return 3
	}
	slices.SortStableFunc(list, func(a, b routes.Service) int { return mineAt(a) - mineAt(b) })
	ui.Column(c).Children(func() {
		for _, sv := range list {
			if sv.Mine && routes.Pointless(r.ID) && len(sv.Rules) == 0 { // nothing can be added there
				continue
			}
			u.serviceRow(c, p, all, r, sv)
		}
	})
	if !fixedName {
		u.groupDelete(c, p, all, r)
	}
}

// strategyCard is one line until opened, then the same control and node
// list as 代理's in-place expansion.
func (u *UI) strategyCard(c *ui.Context, p *pal, v RouteView) {
	st := &u.routes
	pol := ui.Column(c.Key("pol")).Radius(p.r(10)).Background(p.card).Border(1, p.hair).Margin(0, 0, 14, 0).ClipX()
	winW, _ := c.Size()
	lastWinW := ui.Local(pol, "winW", func() float32 { return 0 })
	winChanged := winW != *lastWinW
	*lastWinW = winW
	pol.Children(func() {
		b := ui.ButtonBase(c.Key("head")).Row().Gap(10).Padding(10, 14).AlignItems(ui.Center)
		b.Label(i18n.T("节点策略", "Node strategy")).OnClick(func() {
			st.pol = !st.pol
			u.home.region, u.home.query, u.home.picking = "", "", ""
		}).Children(func() {
			ui.Text(c, i18n.T("节点策略", "Node strategy")).FontSize(12.5).FontWeight(600).TextColor(p.ink).NoWrap().Shrink(0)
			ui.Text(c, u.policyWord(v)).FontSize(12.5).TextColor(p.ink2).NoWrap().Shrink(0).Margin(0, 0, 0, 4)
			ui.Text(c, "→").FontSize(12).TextColor(p.faint).Shrink(0)
			col := p.ink
			if v.Broken != "" {
				col = p.signal
			}
			shimmer(ui.Text(c, u.exitWord(v)).FontSize(12.5).FontWeight(600).TextColor(col).SingleLine().Shrink(1).MinWidth(0), u.pending("node:"+v.ID), p)
			ui.Spacer(c)
			d, _, _ := u.delayWord(v)
			ui.Text(c, d).FontSize(12).FontFeatures("tnum").TextColor(p.mute).NoWrap().Shrink(0)
			chevron(c, p.mute, st.pol)
		})
		if st.pol {
			ui.Row(c).Padding(2, 14, 10, 14).Children(func() { u.stratSeg(c, p, v.ID) })
			picker := ui.Column(c.Key("picker")).Height(420).BorderWidth(1, 0, 0, 0).BorderColor(p.hair2)
			w := picker.LayoutBounds().W
			if w <= 0 {
				w = max(0, pol.LayoutBounds().W-2) // pol's 1 DIP border on each side
			}
			if w <= 0 || winChanged {
				c.Invalidate()
			}
			picker.Children(func() {
				u.nodePicker(c, p, v.ID, w, nil)
			})
		}
	})
}

func (u *UI) servicesHead(c *ui.Context, p *pal, all []routes.Route, r routes.Route) {
	st := &u.routes
	n := 0
	for _, s := range r.Services {
		if !s.Mine {
			n++
		}
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(4, 0, 8, 0).Children(func() {
		ui.Text(c, fmt.Sprintf(i18n.T("服务 · %d", "Services · %d"), n)).FontSize(11.5).FontWeight(700).TextColor(p.mute).Grow(1)
		if routes.Pointless(r.ID) { // nothing put here would change anything
			return
		}
		head := i18n.T("移入已有服务…", "Move a service here…")
		labels := []string{head}
		var ids []string
		for _, g := range all {
			if g.ID == r.ID {
				continue
			}
			for _, s := range g.Services {
				if !s.Mine {
					labels = append(labels, routes.Title(g)+" / "+routes.ServiceTitle(s))
					ids = append(ids, s.ID)
				}
			}
		}
		cur := head
		if ui.Select(c.Key("pull"), &cur, labels).Label(head).Width(170).Changed() {
			if i := slices.Index(labels, cur) - 1; i >= 0 {
				id := ids[i]
				u.changeRouting(func(s *settings.Settings) { s.Routing.MoveService(s.Rules, id, r.ID) }, nil)
				st.svc, st.reveal = id, id
				u.clearRuleDraft()
			}
		}
		btn(c.Key("import-set"), p, i18n.T("＋ 导入规则集", "＋ Import rule set")).OnClick(u.openRuleSetImport)
		btn(c.Key("new-svc"), p, i18n.T("＋ 新建服务", "＋ New service")).OnClick(func() {
			base := i18n.T("新服务", "New service")
			s := u.shownSettings().Clone()
			id := s.Routing.AddService(s.Rules, r.ID, base)
			u.changeRouting(func(s *settings.Settings) { s.Routing.AddService(s.Rules, r.ID, base) }, nil)
			st.svc, st.reveal = id, id // it is listed last, often out of view
			u.clearRuleDraft()
		})
	})
}

func (u *UI) serviceRow(c *ui.Context, p *pal, all []routes.Route, r routes.Route, s routes.Service) {
	st := &u.routes
	open := st.svc == s.ID
	live := s.Live()
	sub := i18n.T("还没有规则", "No rules yet")
	subBad := false
	switch {
	case s.Source != "":
		sub, subBad = u.ruleSetRowWord(s)
	case s.Off:
		sub = i18n.T("已停用，这些流量回到「其他流量」", "Off: its traffic goes back to Other")
	case len(live) > 0:
		shown := make([]string, 0, 2)
		for _, l := range live[:min(2, len(live))] {
			shown = append(shown, l.Shown())
		}
		sub = fmt.Sprintf(i18n.T("%d 条规则 · %s", "%d rules · %s"), len(live), strings.Join(shown, i18n.T("、", ", ")))
		if len(live) > 2 {
			sub += i18n.T(" 等", " and more")
		}
	}
	row := ui.Column(c.Key(s.ID)).BorderWidth(0, 0, 1, 0).BorderColor(p.hair2)
	if st.reveal == s.ID { // as little as shows it, gliding
		st.reveal = ""
		row.ScrollIntoView(ui.ScrollIntoViewOptions{Animation: &ui.Smooth})
	}
	row.Children(func() {
		b := ui.ButtonBase(c.Key("head")).Row().Gap(10).Padding(9, 4).AlignItems(ui.Center)
		at := b.Bounds()
		over := false
		if s.Source != "" { // rule sets apply in the order they are listed in
			b.Drag(setDrag(s.ID))
			if id, ok := ui.Drop[setDrag](b); ok {
				u.changeRouting(func(st *settings.Settings) { st.Routing.MoveRuleSet(string(id), s.ID) }, nil)
			}
			id, ok := ui.DragOver[setDrag](b)
			over = ok && string(id) != s.ID
		}
		switch {
		case over: // it would take this one's place
			b.Background(p.hair)
		case b.Hovered():
			b.Background(p.hover)
		}
		if s.Off {
			b.Opacity(.5)
		}
		b.Label(routes.ServiceTitle(s)).OnClick(func() {
			if open {
				st.svc = ""
			} else {
				// The editor open above this row closes as it opens: scroll
				// up as far, so that the row stays under the pointer, then
				// glide only as far as shows its editor. At the top of the
				// list there is nothing to scroll up, and the row moves up.
				if st.svc != "" && st.edit.H > 0 && st.edit.Y < at.Y && st.main != nil {
					st.main.Y -= st.edit.H
				}
				st.svc, st.reveal = s.ID, s.ID
			}
			st.armed = ""
			u.clearRuleDraft()
		}).Children(func() {
			ui.Column(c).Gap(2).Grow(1).Basis(0).MinWidth(0).Children(func() {
				ui.Text(c, routes.ServiceTitle(s)).FontSize(13).FontWeight(600).TextColor(p.ink).SingleLine()
				subCol := p.mute
				if subBad {
					subCol = p.signal
				}
				ui.Text(c, sub).FontSize(11.5).TextColor(subCol).SingleLine()
			})
			tag := ""
			switch {
			case s.Builtin:
				tag = i18n.T("内置", "Built-in")
			case s.Source != "":
				tag = i18n.T("规则集", "Rule set")
			case !s.Mine:
				tag = i18n.T("自定义", "Custom")
			}
			if tag != "" {
				ui.Text(c, tag).FontSize(11).TextColor(p.faint).NoWrap().Shrink(0)
			}
			chevron(c, p.mute, open)
		})
		if open {
			u.serviceEditor(c, p, all, r, s)
		}
	})
}

func (u *UI) serviceEditor(c *ui.Context, p *pal, all []routes.Route, r routes.Route, s routes.Service) {
	st := &u.routes
	ed := ui.Column(c.Key("editor")).Gap(8).Padding(2, 4, 12, 4)
	st.edit = ed.Bounds()
	ed.Children(func() {
		if !s.Builtin && !s.Mine {
			u.serviceName(c, p, all, s)
		}
		if s.Source != "" {
			u.ruleSetBody(c, p, s)
		} else {
			if s.Mine {
				ui.Text(c, i18n.T("在「日志」里点「让它走…」加的规则放在这里。", "Rules made with Send via… in Log land here.")).FontSize(12).TextColor(p.mute)
			}
			if len(s.Rules) == 0 {
				ui.Text(c, i18n.T("还没有规则，在下面加一条。", "No rules yet. Add one below.")).FontSize(12).TextColor(p.faint).Padding(6, 0)
			}
			ui.Column(c).Children(func() {
				for _, l := range s.Rules {
					u.ruleLine(c, p, all, s, l)
				}
			})
			exceptNote(c, p, s)
			if !routes.Pointless(s.Group) {
				u.ruleInput(c, p, all, s)
			}
		}
		if s.Mine {
			return
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(6, 0, 0, 0).Children(func() {
			head := i18n.T("移到…", "Move to…")
			labels := []string{head}
			var ids []string
			gl, gids := groupChoices(all, "")
			for i, id := range gids {
				if id != s.Group {
					labels, ids = append(labels, gl[i]), append(ids, id)
				}
			}
			cur := head
			if ui.Select(c.Key("move"), &cur, labels).Label(head).Width(130).Changed() {
				if i := slices.Index(labels, cur) - 1; i >= 0 {
					to := ids[i]
					u.changeRouting(func(st *settings.Settings) { st.Routing.MoveService(st.Rules, s.ID, to) }, nil)
					u.selectGroup(to)
					st.svc, st.reveal = s.ID, s.ID
				}
			}
			n := 0
			for _, o := range r.Services {
				if !o.Mine {
					n++
				}
			}
			if !r.Direct && n >= 2 {
				btn(c.Key("split"), p, i18n.T("单独成组", "Own group")).OnClick(func() {
					next := u.shownSettings().Clone()
					id := next.Routing.SplitService(next.Rules, s.ID)
					u.changeRouting(func(st *settings.Settings) { st.Routing.SplitService(st.Rules, s.ID) }, nil)
					u.selectGroup(id)
					st.svc = s.ID
				})
			}
			ui.Spacer(c)
			if s.Builtin && s.Changed {
				btn(c.Key("reset"), p, i18n.T("恢复默认", "Reset")).OnClick(func() {
					u.changeRouting(func(st *settings.Settings) { st.Rules = st.Routing.RemoveService(st.Rules, s.ID) }, nil)
				})
			}
			if s.Builtin || s.Source != "" {
				label := i18n.T("停用", "Turn off")
				if s.Off {
					label = i18n.T("启用", "Turn on")
				}
				btn(c.Key("off"), p, label).OnClick(func() {
					u.changeRouting(func(st *settings.Settings) { st.Routing.ToggleService(s.ID) }, nil)
				})
			}
			if s.Builtin {
				return
			}
			armed := st.armed == "s:"+s.ID
			label := i18n.T("删除", "Delete")
			if armed {
				label = i18n.T("确定删除", "Really delete")
			}
			dangerBtn(c.Key("del"), p, label, armed).OnClick(func() {
				if !armed {
					st.armed = "s:" + s.ID
					return
				}
				st.armed, st.svc = "", ""
				var after func()
				if s.Source != "" {
					after = func() { u.app.ruleSets.Delete(s.ID) } // once the core no longer reads it
				}
				u.changeRouting(func(st *settings.Settings) { st.Rules = st.Routing.RemoveService(st.Rules, s.ID) }, after)
			})
		})
	})
}

func dangerBtn(c *ui.Context, p *pal, label string, armed bool) ui.Element {
	b := ui.ButtonBase(c).Padding(5, 11).Radius(p.r(7)).Border(1, p.hair)
	col := p.signal
	if armed {
		b.Background(p.signal).BorderColor(p.signal)
		col = p.onAccent
	} else if b.Hovered() {
		b.BorderColor(p.signal)
	}
	return b.Children(func() { p.word(c, label).FontSize(12).FontWeight(500).TextColor(col).NoWrap() })
}

func (u *UI) serviceName(c *ui.Context, p *pal, all []routes.Route, s routes.Service) {
	st := &u.routes
	if st.snameOf != s.ID {
		st.sname, st.snameOf, st.snameErr = s.Name, s.ID, ""
	}
	ui.Column(c).Gap(4).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, i18n.T("名字", "Name")).FontSize(12).TextColor(p.mute).NoWrap().Shrink(0)
			in := ui.TextInput(c.Key("sname"), &st.sname).Label(i18n.T("服务名字", "Service name")).Padding(4, 8).Radius(p.r(6)).
				Background(p.paper).Border(1, p.hair).FontSize(12.5).Width(220)
			if st.snameErr != "" {
				in.BorderColor(p.signal)
			}
			if in.Changed() {
				st.snameErr = routes.ServiceNameError(all, s.ID, st.sname)
				if st.snameErr == "" {
					name := st.sname
					u.changeRouting(func(st *settings.Settings) { st.Routing.RenameService(s.ID, name) }, nil)
				}
			}
		})
		if st.snameErr != "" {
			ui.Text(c, st.snameErr).FontSize(11.5).TextColor(p.signal).Margin(0, 0, 0, 36)
		}
	})
}

func (u *UI) ruleLine(c *ui.Context, p *pal, all []routes.Route, s routes.Service, l routes.Rule) {
	st := &u.routes
	if !l.Builtin && st.editing == l.Text {
		u.ruleEdit(c, p, all, s, l)
		return
	}
	_, hid := st.order.shadows[routes.ShadowKey(s.ID, l.Text)]
	ui.Column(c.Key(l.Text)).BorderWidth(0, 0, 1, 0).BorderColor(p.hair2).Children(func() {
		ui.Row(c).Gap(10).Padding(5, 0).AlignItems(ui.Center).Children(func() { u.ruleRow(c, p, s, l, hid) })
		u.ruleOrderNote(c, p, all, s, l)
	})
}

// ruleRow is a rule's line: what it matches, and what can be done to it. A
// rule that never matches, a group above taking it all, reads as off.
func (u *UI) ruleRow(c *ui.Context, p *pal, s routes.Service, l routes.Rule, hid bool) {
	st := &u.routes
	col := p.ink
	if l.Off || s.Off || hid {
		col = p.faint
	}
	ui.Text(c, l.Shown()).Font(actMono).FontSize(12.5).TextColor(col).SingleLine().Grow(1).Basis(0).MinWidth(0)
	ui.Text(c, routes.KindName(l.Kind)).FontSize(11).TextColor(p.mute).NoWrap().Shrink(0)
	if !l.Builtin && l.User(s).Unlisted() {
		ui.Text(c, unlistedWord()).FontSize(11).TextColor(p.signal).NoWrap().Shrink(0)
	}
	if routes.Resolvable(l.Kind) {
		on := l.Resolve
		if ui.Checkbox(c.Key("r"), &on, resolveWord()).FontSize(11).Shrink(0).Changed() {
			u.setResolve(s, l, on)
		}
	}
	if l.Builtin {
		label := i18n.T("停用", "Turn off")
		if l.Off {
			label = i18n.T("启用", "Turn on")
		}
		btn(c.Key("t"), p, label).OnClick(func() {
			u.changeRouting(func(st *settings.Settings) { st.Routing.ToggleRule(s.ID, l.Text) }, nil)
		})
		return
	}
	if slices.Contains(routeKinds()[1:], l.Kind) {
		btn(c.Key("e"), p, i18n.T("编辑", "Edit")).OnClick(func() {
			st.editing, st.editVal, st.editKind, st.editRoute, st.editErr = l.Text, l.Value, l.Kind, s.Group, ""
		})
	}
	btn(c.Key("d"), p, i18n.T("删除", "Delete")).OnClick(func() { u.setRule(l.User(s), true) })
}

// setResolve says whether rule l of service s, one of addresses, looks
// names up to match (UserRule.Resolve).
func (u *UI) setResolve(s routes.Service, l routes.Rule, on bool) {
	if l.Builtin {
		u.changeRouting(func(st *settings.Settings) { st.Routing.SetResolve(s.ID, l.Text, on) }, nil)
		return
	}
	old := l.User(s)
	next := old
	next.Resolve = on
	u.changeRouting(func(st *settings.Settings) { st.Rules = routes.Edit(st.Rules, old, next) }, func() { u.app.reroute(next, next.Route) })
}

// resolveWord names UserRule.Resolve, beside a rule of addresses.
func resolveWord() string { return i18n.T("匹配时解析域名", "Resolve to match") }

// resolveNote says what UserRule.Resolve does and costs.
func resolveNote() string {
	return i18n.T("连接只带域名、没有 IP 时（TUN 的 fake-ip、代理端口），先查 DNS 拿到 IP 再匹配；不勾选时这样的连接直接交给下一条规则。勾选后，前面规则没认出的每个域名都要多查一次 DNS。",
		"When a connection comes with a domain and no IP (TUN's fake-ip, the proxy ports), look the domain up and match its IP; unticked, such a connection goes on to the next rule. Ticked, every domain the rules before this one miss costs a DNS lookup.")
}

// ruleEdit is the row of a rule of the user's being edited: what it
// matches, how, and the route group it goes by. Saving it refuses a rule
// another service has; Escape leaves the rule as it was.
func (u *UI) ruleEdit(c *ui.Context, p *pal, all []routes.Route, s routes.Service, l routes.Rule) {
	st := &u.routes
	old := l.User(s)
	typed := strings.TrimSpace(st.editVal) != ""
	next, err := routes.ParseRule(st.editKind, st.editVal, st.editRoute)
	next.Resolve = next.Resolve || old.Resolve && routes.Resolvable(next.Kind)
	save := func() {
		if !typed || err != nil {
			return
		}
		st.editErr = ""
		if next.Mihomo() != old.Mihomo() {
			if from, ok := routes.FindRule(all, next.Mihomo()); ok {
				if from.ID == s.ID && next.Route == s.Group {
					st.editErr = i18n.T("这条规则已经在这个服务里了", "That rule is already in this service")
				} else {
					path := u.route(from.Group).Name + " / " + routes.ServiceTitle(from)
					st.editErr = fmt.Sprintf(i18n.T("%s 已经在 %s 里，一条规则只能属于一个服务。", "%s is already in %s; a rule belongs to one service."), next.Describe(), path)
				}
				return
			}
		}
		st.editing = ""
		u.changeRouting(func(set *settings.Settings) { set.Rules = routes.Edit(set.Rules, old, next) }, func() {
			u.app.reroute(old, "")
			u.app.reroute(next, next.Route)
		})
	}
	c.OnWindowShortcut(0, ui.KeyEscape, func() { st.editing, st.editErr = "", "" })
	ui.Column(c.Key(l.Text)).Gap(4).Padding(6, 0).BorderWidth(0, 0, 1, 0).BorderColor(p.hair2).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			in := ui.TextInput(c.Key("edit"), &st.editVal).Label(i18n.T("编辑规则", "Edit rule")).AutoFocus().
				Padding(5, 9).Radius(p.r(7)).Background(p.paper).Border(1, p.hair).FontSize(12.5).Font(actMono).Grow(1).Basis(0).MinWidth(0)
			if st.editErr != "" || typed && err != nil {
				in.BorderColor(p.signal)
			}
			if in.Changed() {
				st.editErr = ""
			}
			if in.Submitted() {
				save()
			}
			kl, kinds := routeKindLabels(), routeKinds()
			cur := kl[max(0, slices.Index(kinds, st.editKind))]
			if ui.Select(c.Key("kind"), &cur, kl).Label(i18n.T("匹配方式", "Match")).Width(128).Changed() {
				st.editKind, st.editErr = kinds[max(0, slices.Index(kl, cur))], ""
			}
			ui.Text(c, i18n.T("走", "via")).FontSize(12).TextColor(p.mute).NoWrap().Shrink(0)
			// In the sidebar's order; 其他流量 only for a rule already there.
			gl, gids := groupChoices(all, old.Route)
			gcur := gl[max(0, slices.Index(gids, st.editRoute))]
			if ui.Select(c.Key("route"), &gcur, gl).Label(i18n.T("路由组", "Route group")).Width(130).Changed() {
				st.editRoute, st.editErr = gids[max(0, slices.Index(gl, gcur))], ""
			}
			b := btn(c.Key("save"), p, i18n.T("保存", "Save"))
			if typed && err == nil {
				b.OnClick(save)
			} else {
				b.Opacity(.45)
			}
			btn(c.Key("cancel"), p, i18n.T("取消", "Cancel")).OnClick(func() { st.editing, st.editErr = "", "" })
		})
		switch {
		case st.editErr != "":
			ui.Text(c, st.editErr).FontSize(11.5).TextColor(p.signal)
		case !typed:
		case err != nil:
			ui.Text(c, err.Error()).FontSize(11.5).TextColor(p.signal)
		default:
			ui.Text(c, fmt.Sprintf(i18n.T("保存后：%s · %s", "Will save: %s · %s"), next.Value, routes.KindName(next.Kind))).FontSize(11.5).TextColor(p.ink2)
		}
	})
}

func (u *UI) ruleInput(c *ui.Context, p *pal, all []routes.Route, s routes.Service) {
	st := &u.routes
	if st.focusRule {
		st.focusRule = false
		st.ruleH.Focus(c)
	}
	typed := strings.TrimSpace(st.rule) != ""
	r, err := routes.ParseRule(st.kind, st.rule, s.Group)
	if !s.Mine {
		r.Service = s.ID
	}
	r.Resolve = r.Resolve || st.resolve && routes.Resolvable(r.Kind)
	add := func() {
		if !typed || err != nil {
			return
		}
		st.ruleErr, st.conflict = "", nil
		if from, ok := routes.FindRule(all, r.Mihomo()); ok {
			if from.ID == s.ID {
				st.ruleErr = i18n.T("这条规则已经在这个服务里了", "That rule is already in this service")
			} else {
				st.conflict = &ruleConflict{r, from}
			}
			return
		}
		u.setRule(r, false)
		st.rule, st.focusRule = "", true
		st.added = routes.ShadowKey(s.ID, r.Mihomo())
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(4, 0, 0, 0).Children(func() {
		hint := i18n.T("*.netflix.com、openai.com 或 10.0.0.0/8", "*.netflix.com, openai.com or 10.0.0.0/8")
		switch st.kind {
		case routes.KindApp:
			hint = appExample()
		case routes.KindGeo:
			hint = i18n.T("youtube、netflix 或 google@cn", "youtube, netflix or google@cn")
		case routes.KindGeoIP:
			hint = i18n.T("CN、private 或 telegram", "CN, private or telegram")
		case routes.KindPort:
			hint = i18n.T("22、6881-6889 或 udp 3478-3481", "22, 6881-6889 or udp 3478-3481")
		}
		in := ui.TextInput(c.Key("rule"), &st.rule).Bind(&st.ruleH).Label(i18n.T("新规则", "New rule")).
			Placeholder(hint).
			Padding(5, 9).Radius(p.r(7)).Background(p.paper).Border(1, p.hair).FontSize(12.5).Font(actMono).Grow(1).Basis(0).MinWidth(0)
		if in.Changed() {
			st.ruleErr, st.conflict, st.added = "", nil, ""
		}
		if in.Submitted() {
			add()
		}
		kl := routeKindLabels()
		kinds := routeKinds()
		cur := kl[max(0, slices.Index(kinds, st.kind))]
		if ui.Select(c.Key("kind"), &cur, kl).Label(i18n.T("匹配方式", "Match")).Width(128).Changed() {
			st.kind = kinds[max(0, slices.Index(kl, cur))]
			st.ruleErr, st.conflict, st.added = "", nil, ""
		}
		b := btn(c.Key("add"), p, i18n.T("添加", "Add"))
		if typed && err == nil {
			b.OnClick(add)
		} else {
			b.Opacity(.45)
		}
	})
	if routes.Resolvable(st.kind) || typed && err == nil && routes.Resolvable(r.Kind) {
		ui.Column(c.Key("resolve")).Gap(2).Children(func() {
			ui.Checkbox(c.Key("resolve-box"), &st.resolve, resolveWord()).FontSize(12)
			if r.Resolve {
				ui.Text(c, resolveNote()).FontSize(11.5).TextColor(p.faint)
			}
		})
	}
	switch {
	case st.ruleErr != "":
		ui.Text(c, st.ruleErr).FontSize(11.5).TextColor(p.signal)
	case u.addedWord(all) != "" && !typed:
		ui.Text(c, u.addedWord(all)).FontSize(11.5).TextColor(p.signal)
	case st.kind == routes.KindApp && u.shownSettings().FindProcess == "off":
		ui.Text(c, i18n.T("「进程匹配」已在设置里关闭，按应用的规则不会生效。", "Process matching is off in Settings, so a rule for an app won't match.")).FontSize(11.5).TextColor(p.signal)
	case st.kind == routes.KindApp && u.tick.AppsUnknown:
		ui.Text(c, appsUnknownNote()).FontSize(11.5).TextColor(p.signal)
	case !typed && st.kind == routes.KindApp && st.picker.none():
		ui.Text(c, i18n.T("写应用或进程的名字，或粘贴日志里「进程」一栏的路径。它的连接走这个路由组，上面路由组认得的网站除外：要它的全部连接都走这里，把这个路由组拖到最上面。只管这台电脑上的应用。", "Type the app's or the program's name, or paste the path from the Log's Process row. Its connections go by this group, but for the sites a group above knows: for all of them to, drag this group to the top. Only apps on this computer.")).FontSize(11.5).TextColor(p.faint)
	case !typed && st.kind == routes.KindApp:
		ui.Text(c, i18n.T("在下面点一个正在运行的应用，或写应用、进程的名字，也可以粘贴日志里「进程」一栏的路径。它的连接走这个路由组，上面路由组认得的网站除外：要它的全部连接都走这里，把这个路由组拖到最上面。只管这台电脑上的应用。", "Pick a running app below, or type the app's or the program's name, or paste the path from the Log's Process row. Its connections go by this group, but for the sites a group above knows: for all of them to, drag this group to the top. Only apps on this computer.")).FontSize(11.5).TextColor(p.faint)
	case !typed && (st.kind == routes.KindGeo || st.kind == routes.KindGeoIP):
		ui.Text(c, geoKindNote(st.kind)).FontSize(11.5).TextColor(p.faint)
	case !typed && st.kind == routes.KindPort:
		ui.Text(c, portKindNote()).FontSize(11.5).TextColor(p.faint)
	case !typed:
		ui.Text(c, i18n.T("粘贴链接也可以，会自动提取域名；mihomo 的规则写法也认，如 GEOSITE,youtube。", "A pasted link works too: the domain is taken from it. So does a rule as mihomo writes it, as GEOSITE,youtube.")).FontSize(11.5).TextColor(p.faint)
	case err != nil:
		ui.Text(c, err.Error()).FontSize(11.5).TextColor(p.signal)
	default:
		added := fmt.Sprintf(i18n.T("添加后：%s · %s", "Will add: %s · %s"), routes.Rule{Kind: r.Kind, Value: r.Value}.Shown(), routes.KindName(r.Kind))
		if r.Resolve {
			added += " · " + resolveWord()
		}
		ui.Text(c, added).FontSize(11.5).TextColor(p.ink2)
	}
	if st.kind == routes.KindApp && typed && err == nil {
		u.appNoteView(c, p, r.Value)
	}
	if st.kind == routes.KindApp {
		u.appPickerView(c, p)
	}
	if cf := st.conflict; cf != nil {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Padding(7, 10).Radius(p.r(8)).Background(p.hair2).Children(func() {
			path := u.route(cf.from.Group).Name + " / " + routes.ServiceTitle(cf.from)
			ui.Text(c, fmt.Sprintf(i18n.T("%s 已经在 %s 里，一条规则只能属于一个服务。", "%s is already in %s; a rule belongs to one service."), cf.rule.Describe(), path)).
				FontSize(12).TextColor(p.ink).Grow(1).Basis(0).MinWidth(0)
			btn(c.Key("cf-move"), p, i18n.T("移过来", "Move it here")).OnClick(func() {
				u.setRule(cf.rule, false)
				st.rule, st.conflict, st.focusRule = "", nil, true
				st.added = routes.ShadowKey(s.ID, cf.rule.Mihomo())
			})
			btn(c.Key("cf-x"), p, i18n.T("取消", "Cancel")).OnClick(func() { st.conflict = nil })
		})
	}
}

// appExample is a program's name as this system writes one.
// unlistedWord says a rule's GeoSite or GeoIP list is not in the data now.
func unlistedWord() string {
	return i18n.T("数据里没有这个列表，未生效", "Not in the data: not in use")
}

// geoKindNote says what a rule of a GeoSite or GeoIP list is, before one
// is typed.
func geoKindNote(kind string) string {
	if kind == routes.KindGeoIP {
		return i18n.T("写 GeoIP 列表的名字，列表里的地址都走这个路由组。列表来自「设置 › GeoData」。", "Type a GeoIP list's name: the addresses in it go by this group. The lists come from Settings › GeoData.")
	}
	return i18n.T("写 GeoSite 列表的名字，列表里的域名都走这个路由组。列表来自「设置 › GeoData」。", "Type a GeoSite list's name: the domains in it go by this group. The lists come from Settings › GeoData.")
}

// portKindNote says what a rule for ports is, before one is typed.
func portKindNote() string {
	return i18n.T("写端口、范围，或用逗号隔开的几个；前面加 tcp 或 udp 只管一种，不加两种都管。去这些端口的连接，不管连哪个网站，都走这个路由组（上面路由组认得的网站除外）。53、80、443 所有网站都用，不能写。", "Type a port, a range, or several split by commas; put tcp or udp before them for that one alone, or neither for both. Connections to these ports go by this group whatever site they're to (but for the sites a group above knows). 53, 80 and 443 can't be used: every site uses them.")
}

func appExample() string {
	switch runtime.GOOS {
	case "windows":
		return "Telegram.exe"
	case "darwin":
		return "Telegram.app"
	}
	return "telegram-desktop"
}

func (u *UI) groupDelete(c *ui.Context, p *pal, all []routes.Route, r routes.Route) {
	st := &u.routes
	armed := st.armed == "g:"+r.ID
	ui.Row(c).Gap(8).AlignItems(ui.Center).Justify(ui.End).Padding(14, 0, 4, 0).Children(func() {
		var ids, names []string
		for _, g := range all {
			if g.ID != r.ID {
				ids, names = append(ids, g.ID), append(names, routes.Title(g))
			}
		}
		if !slices.Contains(ids, st.delTo) {
			st.delTo = routes.Default
		}
		rules, services := routes.Own(r, u.shownSettings().Rules)
		builtins := slices.ContainsFunc(r.Services, func(s routes.Service) bool { return s.Builtin })
		drop := st.delDrop && rules+services > 0
		if armed {
			if rules+services > 0 {
				ui.Checkbox(c.Key("drop"), &st.delDrop, routes.OwnLabel(rules, services))
			}
			if builtins || !drop {
				ui.Text(c, i18n.T("服务交给", "Hand services to")).FontSize(12).TextColor(p.mute).NoWrap()
				cur := names[max(0, slices.Index(ids, st.delTo))]
				if ui.Select(c.Key("to"), &cur, names).Label(i18n.T("服务交给", "Hand services to")).Width(130).Changed() {
					st.delTo = ids[max(0, slices.Index(names, cur))]
				}
			}
			btn(c.Key("del-x"), p, i18n.T("取消", "Cancel")).OnClick(func() { st.armed = "" })
		}
		label := i18n.T("删除路由组", "Delete route group")
		if armed {
			label = i18n.T("确定删除", "Really delete")
		}
		dangerBtn(c.Key("del"), p, label, armed).OnClick(func() {
			if !armed {
				st.armed, st.delDrop = "g:"+r.ID, false
				return
			}
			to := st.delTo
			var gone []string
			u.changeRouting(func(s *settings.Settings) {
				ok := false
				if drop {
					s.Rules, gone, ok = s.Routing.DropGroup(s.Rules, r.ID, to)
				} else {
					ok = s.Routing.DeleteGroup(s.Rules, r.ID, to)
				}
				if ok {
					delete(s.RouteTargets, r.ID)
				}
			}, func() {
				for _, id := range gone {
					u.app.ruleSets.Delete(id) // once the core no longer reads it
				}
			})
			u.selectGroup(to)
		})
	})
}
