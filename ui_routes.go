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

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/devnet"
	"github.com/oboo/moho/internal/geo"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/speed"
)

// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
type routesUI struct {
	// drafts are the groups' unapplied changes to their nodes, by group
	// (ui_routes_draft.go); orderFocus is the button of an order's row
	// that is to take the focus, which follows a row moved from the
	// keyboard, within orderFocusFrames more frames (focusOrder).
	drafts           map[string]*policyDraft
	orderFocus       string
	orderFocusFrames int

	group string // the group shown
	svc   string // the service open, "" for none
	pol   bool   // the strategy card is open
	// pushed and popped: the rules tab has just gone on to a service's page
	// or back to its list, so the side arriving slides in this frame.
	pushed, popped bool
	test           string // 测试一个地址
	// phoneSort: on a phone, the list of groups shows ↑ and ↓ on each row
	// to reorder them, as a desktop drags (ui_phone_routes.go).
	phoneSort bool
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
	apps                []string  // the apps picked for new rules of kind 应用
	appsOpen            bool      // their dropdown shows

	// The rule of the user's edited in its row, by its text as mihomo
	// writes it ("" for none), and what it becomes.
	editing                               string
	editVal, editKind, editRoute, editErr string

	armed   string // "s:id": a service's 删除 asks to be pressed again
	delOf   string // the group 删除分组's dialog is about
	delOpen bool   // that dialog shows
	delTo   string // who inherits a group being deleted
	delDrop bool   // the user's own rules and services go with it

	// main is the group's column, edit the open service's editor as the
	// last frame laid it out, and reveal a service just opened, made or
	// moved here, to bring into view once it shows.
	main   *ui.ScrollState
	edit   ui.Rect
	reveal string

	rs ruleSetDraft // 导入规则集

	// stacked is the service whose page is on 分组规则's stack, kept while
	// it slides back off after svc is cleared (groupRulesTab).
	stacked string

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
// They are on 代理, in the routes cell expanded: the group open, on its
// rules when a service is to be shown, and the service in view.
func (u *UI) openRoutes(group, svc string) {
	u.page = "home"
	h := &u.home
	h.x = "routes"
	if group != "" {
		h.sub = "" // so that the group opens afresh, its drafts cleared
		u.openGroup(group)
	}
	u.routes.svc, u.routes.reveal = svc, svc
	if svc != "" {
		h.dtab = "rules"
	}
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
	if u.home.x == "routes" {
		u.home.sub = id // a group moved to or left for opens in the detail
	}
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

// policy is route rid's policy as the page shows it: the settings', with
// the group's unapplied changes if it has any (savedPolicy is without).
func (u *UI) policy(rid string) routes.Policy {
	q := u.savedPolicy(rid)
	if d := u.draft(rid); d != nil {
		q = draftOnto(q, d.base, d.cur)
	}
	return q
}

// setStrategy switches group rid to mode. That is a selector's position,
// set at once, but for the first switch to 顺序选择: its list is the
// config's, so it begins in the group's draft, with the list it is seeded
// with. Choosing another strategy takes that switch out of the draft again.
func (u *UI) setStrategy(rid, mode string) {
	if u.policy(rid).Mode == mode {
		return
	}
	cur := u.route(rid).Node
	u.home.region, u.home.query, u.home.picking = "", "", ""
	saved := u.savedPolicy(rid)
	if mode == routes.ModeOrder && saved.Mode != routes.ModeOrder && len(saved.Order) == 0 {
		u.draftPolicy(rid, func(q *routes.Policy) {
			if len(q.Order) == 0 && cur != "" {
				q.Order = []string{cur}
			}
			q.Mode = routes.ModeOrder
		})
		return
	}
	u.undraftMode(rid)
	if saved.Mode != mode {
		u.changeRouting(func(s *settings.Settings) { s.Routing.SetStrategy(rid, mode, cur) }, nil)
	}
}

// changePolicy edits a group's strategy settings at once. Which nodes it
// may use is changed in its draft instead (draftPolicy).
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

// setExitDirect says whether group rid's traffic goes without a node, and
// closes its connections, so that the change shows.
func (u *UI) setExitDirect(rid string, on bool) {
	u.changeRouting(func(s *settings.Settings) {
		s.Routing.ChangePolicy(rid, func(q *routes.Policy) { q.Direct = on })
	}, func() { u.app.closeRoute(rid) })
}

// chip is one choice of a row of toggles. It keeps the width widest takes
// chosen, the widest its label gets, so that in a row that wraps, choosing
// never moves a chip to another line from under the pointer. widest is the
// label with its highest count; a lower one has no more digits, but can be
// wider, as 0 is than 1, so the digits are measured as the widest there is.
func chip(p *pal, key, label, widest string, on bool, onClick func()) {
	chipStruck(p, key, label, widest, on, false, onClick)
}

// chipStruck is a chip whose label, if struck, is crossed out: a choice
// that leaves its thing out.
func chipStruck(p *pal, key, label, widest string, on, struck bool, onClick func()) {
	c := ui.Current()
	measure := func(s string) float32 {
		// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
		w, _ := c.MeasureText(0, ui.Span{Text: s, Style: style.Of(style.FontSize(12), style.FontWeight(600))})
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
	// TODO(mygo 1.0): .Radius(p.r(99)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .MinWidth(tw + 20) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key(key).Style(style.Height(ctlChipH), style.Padding(0, 10), style.Radius(p.r(99)), style.NoShrink(true), style.MinWidth(tw+20), style.Justify(style.Center), style.Align(style.Center)).Role(ui.RoleCheckBox).Checked(on)
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case on:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(p.hair2)
	case b.Pressed():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(p.hair)
	case b.Hovered():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(p.hover)
	}
	col, w := p.mute, 500
	if on {
		col, w = p.ink, 600
	}
	b.OnClick(onClick).Children(func() {
		// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		t := ui.Text(label).Style(style.FontSize(12), style.FontWeight(style.Weight(w)), style.TextColor(col), style.NoWrap(true))
		if struck {
			// TODO(mygo 1.0): .Strikethrough is an attribute now: put s.Strikethrough(…) in the element's Style, given a signal or a function of the state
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

// scopeChips is 自动最快's range in the node list's filter box: which
// nodes the fastest is picked from, and how. As 活动's conditions, only
// what is set shows, a chip whose menu changes it and whose × sets it
// back; ＋ 筛选 after the search holds them all.
func (u *UI) scopeChips(p *pal, rid string, q routes.Policy) []scopeField {
	h := &u.home
	fields := []scopeField{u.regionMenu(p, rid, q), u.providerMenu(p, rid, q), u.nodesMenu(p, rid, q), u.byMenu(p, rid, q)}
	for _, f := range fields {
		if f.set {
			scopeChip(p, f)
		}
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if h.picking == rid {
		ui.ButtonBase().Key("done").Style(style.Padding(3, 6)).OnClick(func() { h.picking = "" }).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("完成", "Done")).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.ink), style.Underline(true), style.NoWrap(true))
		})
	}
	return fields
}

// scopeField is one of the node list's filters: its chip's key, what it
// is and what is chosen, whether that is other than all, how to go back
// to all, and its menu.
type scopeField struct {
	key, label, value string
	set               bool
	reset             func()
	build             func(m *ui.Menu)
}

// scopeChip is a filter that is set: its menu, and × setting it back.
func scopeChip(p *pal, f scopeField) {
	ui.Row().Key("chip:"+f.key).Style(style.Align(style.Center), style.NoShrink(true)).Children(func() {
		// TODO(mygo 1.0): .Radius(p.r(6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		scopePill(p, f.key, f.label, f.value, f.build).Style(style.BorderWidth(1, 0, 1, 1), style.Radius(p.r(6), 0, 0, p.r(6)))
		// TODO(mygo 1.0): .Radius(p.r(6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		x := ui.ButtonBase().Key("x:"+f.key).Style(style.Padding(0, 7, 0, 5), style.AlignSelf(style.Stretch), style.Align(style.Center), style.Background(p.hair2), style.BorderWidth(1), style.BorderWidth(1, 1, 1, 0), style.BorderColor(p.hair), style.Radius(0, p.r(6), p.r(6), 0)).
			Label(i18n.T("去掉这个条件", "Remove this condition")).Tooltip(i18n.T("去掉这个条件", "Remove this condition")).OnClick(f.reset)
		col := p.mute
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if x.Hovered() {
			col = p.signal
		}
		x.Children(func() {
			// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("×").Style(style.FontSize(13), style.TextColor(col))
		})
	})
}

// scopeAdd is ＋ 筛选: each filter a submenu, its value beside it.
func scopeAdd(p *pal, fields []scopeField) {
	label := i18n.T("＋ 筛选", "＋ Filter")
	b := ui.ButtonBase().Key("fadd").Label(label)
	col := ctlFrame(b, p, ctlQuiet, ctlChipH)
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
	b.Radius(p.r(ctlR-1)).Padding(0, 9)
	b.Children(func() { ctlWord(p, label, col, 600).Style(style.FontSize(12)) })
	b.Menu(func(m *ui.Menu) {
		m.MaxWidth(320)
		for _, f := range fields {
			m.Submenu(f.label, f.build).ID(f.key).Trailing(f.value)
		}
	})
}

// commonRegionsRow is the common regions being chosen, as chips, under
// the filter box while 地区's 调整常用地区 is on.
func (u *UI) commonRegionsRow(p *pal, q routes.Policy) {
	count := func(match func(NodeView) bool) string {
		n := 0
		for _, v := range u.snap.Nodes {
			if match(v) {
				n++
			}
		}
		return fmt.Sprintf(" %d", n)
	}
	// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("common").Style(style.Wrap(true), style.GapX(2), style.GapY(4), style.Align(style.Center), style.Padding(0, paneX, space3, paneX), style.BorderColor(p.hair2), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		saved := u.shownSettings().CommonRegions
		u.commonEditor(p, saved, regionCounts(u.snap.Nodes), func(r string) (label, widest string) {
			in := func(n NodeView) bool { return n.Where.Place != nil && n.Where.Place.Country == r }
			return r + count(func(n NodeView) bool {
				return in(n) && q.FromProvider(n.Provider)
			}), r + count(in)
		})
	})
}

// nodeRegion is one of the node list's regions: a country, "" for all,
// or "?" for nodes whose place isn't known.
type nodeRegion struct{ id, flag, label string }

// regionChip is the region the list shows outside 自动最快: a chip in the
// filter box while one is chosen, and ＋ 筛选's 地区, whose menu has each
// region's nodes counted.
func (u *UI) regionChip(p *pal, regions []nodeRegion) []scopeField {
	h := &u.home
	count := func(id string) int {
		n := 0
		for _, v := range u.snap.Nodes {
			switch pl := v.Where.Place; {
			case id == "", id == "?" && pl == nil, pl != nil && pl.Country == id:
				n++
			}
		}
		return n
	}
	shown := regions[0]
	for _, r := range regions {
		if r.id == h.region {
			shown = r
		}
	}
	word := func(r nodeRegion) string {
		switch {
		case r.id == "":
			return i18n.T("全部地区", "All regions")
		case r.flag != "" && r.flag != "-":
			return r.flag + " " + r.label
		}
		return r.label
	}
	value := word(shown)
	if shown.id == "" {
		value = i18n.T("全部", "All")
	}
	f := scopeField{key: "region", label: i18n.T("地区", "Where"), value: value, set: h.region != "",
		reset: func() { h.region = "" },
		build: func(m *ui.Menu) {
			for _, r := range regions {
				n := count(r.id)
				if n == 0 && r.id != "" && r.id != h.region {
					continue
				}
				if m.Item(word(r)).ID("r" + r.id).Radio(h.region == r.id).Trailing(fmt.Sprint(n)).Chosen() {
					h.region = r.id
				}
			}
		}}
	if f.set {
		scopeChip(p, f)
	}
	return []scopeField{f}
}

// routeTestBtn is the node list's 测速, as 提供商's: a dropdown of the
// tests, which while one runs says so. byDownload is a group that picks
// by download speed, whose download test is a round of its schedule now
// (issue 267); shown is the nodes the filters leave, which a download
// test takes its nodes from.
func (u *UI) routeTestBtn(p *pal, rid string, testing, downloading, byDownload bool, shown func() []string) {
	h := &u.home
	if testing || downloading {
		label := i18n.T("测速中…", "Testing…")
		if downloading {
			label = i18n.T("下载测速中…", "Downloading…")
		}
		// Busy: the toolkit's dimming would fade the shimmer that says so.
		b := ui.ButtonBase().Key("test").Label(label).Disabled(true).DimDisabled(false).Busy(true)
		col := ctlFrame(b, p, ctlPlain, ctlM)
		b.Children(func() { shimmer(ctlWord(p, label, col, 500), true, p) })
		h.testOpen = false
		return
	}
	// TODO(mygo 1.0): selectBtn no longer takes a context: give the key to the element it makes with .Key
	b := selectBtn(p, i18n.T("测速", "Test"), ctlM, false)
	bwLabel := i18n.T("测下载", "Downloads")
	bwTip := i18n.T("经延迟最低的几个节点各下载一个测速文件，比较真实的下载速度；会用掉一些流量，开始前会先告诉你", "Download a test file through the few nodes with the lowest delay, to compare real download speeds. It uses some traffic; you're told how much before it starts")
	if byDownload {
		bwLabel = i18n.T("现在测一轮", "Test round now")
		bwTip = i18n.T("不等下一轮，现在就测，测完换到下载最快的节点，下一轮从测完时算起；开始前会先告诉你用掉多少流量", "Run the next round now instead of waiting: the fastest download is chosen, and the next round is counted from then. You're told how much traffic it uses before it starts")
	}
	b.Menu(func(m *ui.Menu) {
		if m.Item(i18n.T("全部测速", "Test all")).Subtitle(i18n.T("测列表里每个节点的延迟，在这个分组的测速站点上", "Tests the delay of every node listed, on this group's test sites")).Chosen() {
			u.do(func() error { return u.app.testRoute(bg(), rid) })
		}
		if m.Item(bwLabel).Subtitle(bwTip).Chosen() {
			nodes := shown()
			if u.app != nil {
				h.bwPlan = u.app.planBandwidth(rid, nodes)
			} else { // a test's UI: the rows the plan is made from
				h.bwPlan = bandwidthPlan{Nodes: nodes, Cap: speed.DownloadCap, MaxBytes: int64(len(nodes)) * speed.DownloadCap, URL: settings.Defaults.DownloadURL}
			}
			h.bwOpen = true
		}
		m.Separator()
		if m.Item(i18n.T("测速站点…", "Test sites…")).Subtitle(i18n.T("延迟按第一个站点测，其余的经当前节点测来参考", "Delays are tested on the first site; the rest only through the current node, for reference")).Chosen() {
			h.targetsOpen, h.targetsNew, h.targetsErr = true, "", ""
		}
	})
}

// nodesMenu is 自动最快's 节点: every node the regions and sources allow,
// or the ones picked in the list, which are the only ones used or the
// ones left out.
func (u *UI) nodesMenu(p *pal, rid string, q routes.Policy) scopeField {
	h := &u.home
	picking := h.picking == rid
	value := i18n.T("全部", "All")
	switch {
	case len(q.Nodes) > 0 && q.ExceptNodes:
		value = fmt.Sprintf(i18n.T("已排除 %d", "%d excluded"), len(q.Nodes))
	case len(q.Nodes) > 0:
		value = fmt.Sprintf(i18n.T("已选 %d", "%d picked"), len(q.Nodes))
	case picking:
		value = i18n.T("挑选中", "Picking")
	}
	return scopeField{key: "nodes-menu", label: i18n.T("节点", "Nodes"), value: value, set: len(q.Nodes) > 0 || picking,
		reset: func() {
			h.picking = ""
			u.draftPolicy(rid, func(q *routes.Policy) { q.Nodes, q.ExceptNodes = nil, false })
		},
		build: func(m *ui.Menu) {
			if m.Item(i18n.T("全部节点", "All nodes")).ID("all").Radio(len(q.Nodes) == 0 && !picking).Chosen() {
				h.picking = ""
				u.draftPolicy(rid, func(q *routes.Policy) { q.Nodes, q.ExceptNodes = nil, false })
			}
			pick := i18n.T("在列表里挑选…", "Pick in the list…")
			if len(q.Nodes) > 0 {
				pick = i18n.T("在列表里改选…", "Change the picks…")
			}
			if m.Item(pick).ID("pick").Radio(len(q.Nodes) > 0 || picking).Chosen() {
				h.picking = rid
			}
			if picking || len(q.Nodes) > 0 {
				m.Separator()
				if m.Item(i18n.T("只用所选", "Only these")).ID("only").Radio(!q.ExceptNodes).Chosen() {
					u.draftPolicy(rid, func(q *routes.Policy) { q.ExceptNodes = false })
				}
				if m.Item(i18n.T("排除所选", "All but these")).ID("except").Radio(q.ExceptNodes).Chosen() {
					u.draftPolicy(rid, func(q *routes.Policy) { q.ExceptNodes = true })
				}
			}
		}}
}

// byMenu is 自动最快's 选法: by delay, or by download speed on a schedule.
func (u *UI) byMenu(p *pal, rid string, q routes.Policy) scopeField {
	every := func(hrs int) string { return fmt.Sprintf(i18n.T("每 %d 小时", "Every %d h"), hrs) }
	value := i18n.T("延迟", "Delay")
	if q.DownloadEvery > 0 {
		value = i18n.T("下载速度 · ", "Download · ") + every(q.DownloadEvery)
	}
	return scopeField{key: "by-menu", label: i18n.T("选法", "By"), value: value, set: q.DownloadEvery > 0,
		reset: func() { u.changePolicy(rid, func(q *routes.Policy) { q.DownloadEvery = 0 }) },
		build: func(m *ui.Menu) {
			if m.Item(i18n.T("延迟最低", "Lowest delay")).ID("delay").Radio(q.DownloadEvery == 0).Chosen() {
				u.changePolicy(rid, func(q *routes.Policy) { q.DownloadEvery = 0 })
			}
			m.Separator()
			m.Item(i18n.T("下载速度最快，测速间隔：", "Fastest download, tested:")).ID("dl-head").Disabled(true)
			for _, hrs := range routes.DownloadEveries {
				if m.Item(every(hrs)).ID(fmt.Sprint("every", hrs)).Radio(q.DownloadEvery == hrs).Chosen() {
					u.changePolicy(rid, func(q *routes.Policy) { q.DownloadEvery = hrs })
				}
			}
		}}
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
	return geo.Label(display(name))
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

func (u *UI) delayWord(r RouteView) (string, style.Color, bool) {
	n, ok := u.node(r.Node)
	if r.Direct || r.Broken != "" || !ok {
		return "—", style.Color{}, false
	}
	n = n.On(r.ID)
	u.see(n.Name, r.Main.URL)
	return fmtDelay(n), style.Color{}, n.Tested
}

// ---- The page ----

// groupDrag and setDrag are a route group and a rule set being dragged to
// another's place, by their ids.
type (
	groupDrag string
	setDrag   string
)

// sortsGroup makes group id's row b the place of a group dragged to it.
// mark, called among the row's children, draws the edge the dragged group
// would come in at: under this one if it comes from above, over it if from
// below. The group is dragged by its grip (groupGrip), not by the row: the
// rest of the row scrolls the list under a finger, and opens the group.
func (u *UI) sortsGroup(p *pal, b ui.Element, id string) (mark func()) {
	// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if d, ok := ui.Drop[groupDrag](b); ok && string(d) != id {
		u.changeRouting(func(s *settings.Settings) { s.Routing.MoveGroup(string(d), id) }, nil)
	}
	// TODO(mygo 1.0): ui.DragOver is gone: use el.OnDragOver(func(v T, over bool) { … })
	d, over := ui.DragOver[groupDrag](b)
	return func() {
		if !over || string(d) == id {
			return
		}
		order := u.shownSettings().Routing.GroupOrder()
		// TODO(mygo 1.0): .Background(p.accentLine) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		line := ui.Box().Key("drop").Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Height(2), style.Radius(1), style.Background(p.accentLine)).IgnoreInput(true).AccessHidden(true)
		if slices.Index(order, string(d)) < slices.Index(order, id) {
			// TODO(mygo 1.0): .Bottom is an attribute now: put s.Bottom(…) in the element's Style, given a signal or a function of the state
			line.Bottom(0)
		} else {
			// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
			line.Top(0)
		}
	}
}

// groupGrip is the handle group id's row b is dragged by: the row's left
// edge, w wide and as tall as the row, with the grip drawn in it 4 DIPs in. While it
// drags, the row fades where it was.
func (u *UI) groupGrip(p *pal, b ui.Element, id string, w float32) ui.Element {
	g := ui.Column().Key("grip").Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Bottom(0), style.Width(w), style.Padding(0, 0, 0, 4), style.Justify(style.Center), style.Align(style.Start), style.Cursor(style.CursorGrab)).Drag(groupDrag(id)).Tooltip(i18n.T("拖动调整顺序", "Drag to reorder")).AccessHidden(true)
	col := p.faint
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	// TODO(mygo 1.0): Dragging() is gone: use .OnDragging(func(bool) { … })
	if b.Hovered() || g.Hovered() || g.Dragging() {
		col = p.ink2
	}
	// TODO(mygo 1.0): Dragging() is gone: use .OnDragging(func(bool) { … })
	if g.Dragging() {
		b.Style(ui.LiveOpacity(.35))
		// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
		g.Cursor(style.CursorGrabbing)
	}
	return g.Children(func() { grip(col, 8) })
}

// grip is three bars, the mark of a row that can be dragged, in a box of
// size.
func grip(col style.Color, size float32) ui.Element {
	return ui.Column().Size(size, size).Style(style.NoShrink(true), style.Justify(style.Center), style.Align(style.Stretch), style.Gap(2.5)).IgnoreInput(true).AccessHidden(true).Children(func() {
		for range 3 {
			ui.Box().Style(style.Height(1.5), style.Radius(1), style.Background(col))
		}
	})
}

// testerPath is where the address being tested goes, as one chip: the
// node it leaves by, which opens its group at the rule; the group, the
// service and the rule in its tooltip. Nothing while the field is empty.
func (u *UI) testerPath(p *pal, s settings.Settings, all []routes.Route) {
	st := &u.routes
	quiet := func(word, tip string, col style.Color) {
		ui.Text(word).Style(style.FontSize(12), style.TextColor(col), style.NoWrap(true), style.NoShrink(true), style.Margin(0, 6, 0, 0)).Tooltip(tip)
	}
	if strings.TrimSpace(st.test) == "" {
		return
	}
	conn, err := routes.ParseConn(st.test)
	if err != nil {
		quiet(i18n.T("看不懂", "Can't read it"), err.Error(), p.signal)
		return
	}
	host := conn.Host
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if r, ok := u.takenByDev(all, routes.Active(all, s.Rules), host); ok && host != "" { // before every group
		to := r.Target
		if to == devnet.Direct {
			to = i18n.T("直接连接", "Direct")
		}
		// TODO(mygo 1.0): .Radius(p.r(6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(p.paper) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		chip := ui.Row().Key("dev").Style(style.Gap(6), style.Align(style.Center), style.Padding(3, 8), style.Radius(p.r(6)), style.Background(p.paper), style.Shrink(1), style.MinWidth(0)).
			Tooltip(i18n.T("开发者网络", "Developer networks") + " / " + r.Text + " → " + to)
		chip.Children(func() {
			swatch(p.faint, 8).Style(style.NoShrink(true))
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(to).Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(p.ink), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
		})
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
		quiet(i18n.T("没有命中规则", "No rule matches"), i18n.T("没有命中域名规则：国内网站和局域网按 GeoSite / GeoIP 走「直连」，其余归「其他流量」。", "No domain rule matches it: mainland sites and the LAN go Direct by GeoSite / GeoIP, the rest is Other."), p.ink2)
		return
	}
	v := u.route(id)
	var sv routes.Service
	found := false
	if !seen {
		if set != "" {
			sv, found = routes.FindMatched(all, "RuleSet", routes.RuleSetProvider(set))
		} else {
			sv, found = routes.FindRule(all, rule)
		}
	}
	tip := v.Name
	if found {
		tip += " / " + routes.ServiceTitle(sv)
	}
	tip += " / " + rule
	svc := ""
	if found {
		svc = sv.ID
	}
	node := u.exitWord(v)
	// TODO(mygo 1.0): .Radius(p.r(6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(p.paper) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.ButtonBase().Key("see").Style(style.Direction(style.Horizontal), style.Gap(6), style.Align(style.Center), style.Padding(3, 8), style.Radius(p.r(6)), style.Background(p.paper), style.Shrink(1), style.MinWidth(0)).
		Label(fmt.Sprintf(i18n.T("查看 %s：%s", "View %s: %s"), v.Name, node)).Tooltip(tip).
		OnClick(func() { u.openRoutes(id, svc) }).Children(func() {
		swatch(p.routeColor(id), 8).Style(style.NoShrink(true))
		// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(node).Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(p.ink), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
		// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(nextIcon).Size(11, 11).Style(style.NoShrink(true), style.TextColor(p.faint))
	})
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

// groupName is a route group's name as a title, which can be edited in
// place where the group can be renamed: in 路由组 and in the home page's
// detail of the group.
func (u *UI) groupName(p *pal, all []routes.Route, r routes.Route, size float32) ui.Element {
	st := &u.routes
	if st.nameOf != r.ID {
		st.name, st.nameOf, st.nameErr = routes.Title(r), r.ID, ""
	}
	if routes.Fixed(r.ID) {
		// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		return ui.Text(routes.Title(r)).Style(style.FontSize(size), style.FontWeight(700), style.TextColor(p.ink), style.NoWrap(true))
	}
	// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep st.name in a *ui.Signal and pass it
	// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(p.r(6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
	in := ui.TextInput(&st.name).Key("name").Bind(&st.nameH).Label(i18n.T("路由组名字", "Route group name")).
		Style(style.FontSize(size), style.FontWeight(700), style.TextColor(p.ink), style.Padding(0, 4), style.Margin(0, 0, 0, -4), style.Radius(p.r(6)))
	if st.focusName {
		st.focusName = false
		st.nameH.Focus()
	}
	switch {
	case st.nameErr != "":
		// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
		in.Border(1, p.signal)
	case st.nameH.Focused():
		// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
		in.Border(1, p.hair)
	default: // reads as the title until it's being edited
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
		in.Border(1, style.RGBA(0, 0, 0, 0)).Background(style.RGBA(0, 0, 0, 0))
	}
	// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
	if in.Changed() {
		st.nameErr = routes.GroupNameError(all, r.ID, st.name)
		if st.nameErr == "" {
			name := st.name
			u.changeRouting(func(s *settings.Settings) { s.Routing.RenameGroup(r.ID, name) }, nil)
		}
	}
	return in
}

// groupServices is a route group's services and their rules, to open, edit
// and add to: 路由组's, and the 策略明细 of the home page's detail.
func (u *UI) groupServices(p *pal, all []routes.Route, r routes.Route, mineUp bool) {
	st := &u.routes
	if routes.Pointless(r.ID) {
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(p.r(8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(pointlessNote()).Style(style.FontSize(12), style.TextColor(p.mute), style.Padding(9, 12), style.Radius(p.r(8)), style.Background(p.hair2), style.Margin(0, 0, 10, 0))
	}
	u.servicesHead(p, all, r)
	if st.rs.open {
		u.ruleSetImport(p, all, r)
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
	ui.Column().Children(func() {
		for _, sv := range list {
			if sv.Mine && routes.Pointless(r.ID) && len(sv.Rules) == 0 { // nothing can be added there
				continue
			}
			u.serviceRow(p, all, r, sv)
		}
	})
}

func (u *UI) servicesHead(p *pal, all []routes.Route, r routes.Route) {
	if onPhone() { // a finger's buttons, and the menu in a sheet
		u.servicesHeadPhone(p, all, r)
		return
	}
	st := &u.routes
	n := servicesListed(r)
	head := ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Padding(4, 0, 8, 0))
	if onPhone() { // the buttons go on a line of their own when they don't fit
		// TODO(mygo 1.0): .Wrap is an attribute now: put s.Wrap(…) in the element's Style, given a signal or a function of the state
		head.Wrap()
	}
	head.Children(func() {
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf(i18n.T("服务 · %d", "Services · %d"), n).Style(style.FontSize(11.5), style.FontWeight(700), style.TextColor(p.mute), style.NoWrap(true), style.NoShrink(true))
		if routes.Pointless(r.ID) { // nothing put here would change anything
			return
		}
		ui.Box().Style(style.Grow(1), style.Basis(0), style.MaxWidth(8)) // a little air after the count
		// Short, so it is read whole in the detail's narrow column; the
		// select's label says it in full.
		head := i18n.T("移入服务…", "Move here…")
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
		// It gives way where the detail is narrow, so the buttons stay in view.
		// The prompt shows on the button, not as a choice in the menu.
		// TODO(mygo 1.0): selectMenu no longer takes a context: give the key to the element it makes with .Key
		sel, changed := selectMenu(p, &cur, labels[1:], nil)
		sel.Label(i18n.T("移入已有服务…", "Move a service here…")).Grow(1).Basis(0).MinWidth(96).MaxWidth(200)
		if changed {
			if i := slices.Index(labels, cur) - 1; i >= 0 {
				id := ids[i]
				u.changeRouting(func(s *settings.Settings) { s.Routing.MoveService(s.Rules, id, r.ID) }, nil)
				st.svc, st.reveal = id, id
				u.clearRuleDraft()
			}
		}
		// As tall as the menu beside them: one row of controls.
		// TODO(mygo 1.0): button no longer takes a context: give the key to the element it makes with .Key
		button(p, i18n.T("＋ 导入规则集", "＋ Import rule set"), ctlPlain, ctlM).OnClick(u.openRuleSetImport)
		// TODO(mygo 1.0): button no longer takes a context: give the key to the element it makes with .Key
		button(p, i18n.T("＋ 新建服务", "＋ New service"), ctlPlain, ctlM).OnClick(func() {
			base := i18n.T("新服务", "New service")
			s := u.shownSettings().Clone()
			id := s.Routing.AddService(s.Rules, r.ID, base)
			u.changeRouting(func(s *settings.Settings) { s.Routing.AddService(s.Rules, r.ID, base) }, nil)
			st.svc, st.reveal = id, id // it is listed last, often out of view
			u.clearRuleDraft()
		})
	})
}

// servicesListed is the count over a group's services: those it has, and
// 我添加的 once it holds rules, which is then a row like them. Empty, that
// row is only where a rule is added, and is not counted.
func servicesListed(r routes.Route) int {
	n := 0
	for _, s := range r.Services {
		if !s.Mine || len(s.Rules) > 0 {
			n++
		}
	}
	return n
}

// ruleNames is how the first rules of a service read in its row. Two that
// read alike, as GeoSite's private and GeoIP's, or cn and CN, say their
// kind.
func ruleNames(live []routes.Rule) []string {
	shown := make([]string, 0, len(live))
	for _, l := range live {
		shown = append(shown, l.Shown())
	}
	for i, l := range live {
		for j, o := range live {
			if j != i && o.Kind != l.Kind && strings.EqualFold(o.Shown(), l.Shown()) {
				shown[i] = fmt.Sprintf(i18n.T("%s（%s）", "%s (%s)"), l.Shown(), routes.KindName(l.Kind))
				break
			}
		}
	}
	return shown
}

func (u *UI) serviceRow(p *pal, all []routes.Route, r routes.Route, s routes.Service) {
	st := &u.routes
	live := s.Live()
	sub := i18n.T("还没有规则", "No rules yet")
	subBad := false
	switch {
	case s.Source != "":
		sub, subBad = u.ruleSetRowWord(s)
	case s.Off:
		sub = i18n.T("已停用，这些流量回到「其他流量」", "Off: its traffic goes back to Other")
	case len(live) > 0:
		shown := ruleNames(live[:min(2, len(live))])
		sub = fmt.Sprintf(i18n.T("%d 条规则 · %s", "%d rules · %s"), len(live), strings.Join(shown, i18n.T("、", ", ")))
		if len(live) > 2 {
			sub += i18n.T(" 等", " and more")
		}
	}
	// Edge to edge: out through the list's padding, its line and its
	// hover the detail's width, its words where the padding had them.
	// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := ui.Column().Key(s.ID).Style(style.Margin(0, -paneX), style.BorderColor(p.hair2), style.BorderWidth(0, 0, 1, 0))
	if st.reveal == s.ID { // as little as shows it, gliding
		st.reveal = ""
		row.ScrollIntoView(ui.ScrollIntoViewOptions{Animation: &ui.Smooth})
	}
	row.Children(func() {
		if !tvMode() || s.Source == "" {
			u.serviceHead(p, s, sub, subBad)
			return
		}
		// On a TV, whose remote cannot drag a rule set, ↑ and ↓ beside it
		// (tvMoves), among the group's rule sets as dragging moves it.
		ui.Row().Key("tv").Style(style.Gap(4), style.Padding(0, paneX, 0, 0), style.Align(style.Center)).Children(func() {
			u.serviceHead(p, s, sub, subBad).Style(style.Grow(1), style.Basis(0), style.MinWidth(0))
			var sets []string
			for _, o := range r.Services {
				if o.Source != "" {
					sets = append(sets, o.ID)
				}
			}
			at := slices.Index(sets, s.ID)
			move := func(to string) func() {
				return func() {
					u.changeRouting(func(st *settings.Settings) { st.Routing.MoveRuleSet(s.ID, to) }, nil)
				}
			}
			var up, down func()
			if at > 0 {
				up = move(sets[at-1])
			}
			if at >= 0 && at < len(sets)-1 {
				down = move(sets[at+1])
			}
			u.tvMoves(p, "set:"+s.ID, routes.ServiceTitle(s), up, down)
		})
	})
}

// serviceHead is serviceRow's own: the service's row, which opens it; a
// rule set's is dragged to reorder.
func (u *UI) serviceHead(p *pal, s routes.Service, sub string, subBad bool) ui.Element {
	b := ui.ButtonBase().Key("head").Style(style.Direction(style.Horizontal), style.Gap(10), style.Padding(9, paneX), style.Align(style.Center))
	over := false
	if s.Source != "" { // rule sets apply in the order they are listed in
		b.Drag(setDrag(s.ID))
		// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if id, ok := ui.Drop[setDrag](b); ok {
			u.changeRouting(func(st *settings.Settings) { st.Routing.MoveRuleSet(string(id), s.ID) }, nil)
		}
		// TODO(mygo 1.0): ui.DragOver is gone: use el.OnDragOver(func(v T, over bool) { … })
		id, ok := ui.DragOver[setDrag](b)
		over = ok && string(id) != s.ID
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case over: // it would take this one's place
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(p.hair)
	case b.Hovered():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(p.hover)
	}
	if s.Off {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		b.Style(ui.LiveOpacity(.5))
	}
	// A press goes on to the service's own page (servicePage), with a
	// way back to this list.
	b.Label(routes.ServiceTitle(s)).OnClick(func() { u.pushService(s.ID) }).Children(func() {
		// Where its rules come from leads it, as a rule's kind does.
		sourceMark(p.mute, s, 16)
		ui.Column().Style(style.Gap(2), style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(routes.ServiceTitle(s)).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(p.ink), style.SingleLine(true))
			subCol := p.mute
			if subBad {
				subCol = p.signal
			}
			// TODO(mygo 1.0): .TextColor(subCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(sub).Style(style.FontSize(11.5), style.TextColor(subCol), style.SingleLine(true))
		})
		chevronRight(p.mute)
	})
	return b
}

func (u *UI) serviceEditor(p *pal, all []routes.Route, r routes.Route, s routes.Service) {
	st := &u.routes
	ed := ui.Column().Key("editor").Style(style.Gap(8), style.Padding(2, 4, 12, 4))
	st.edit = ed.Bounds()
	ed.Children(func() {
		if !s.Builtin && !s.Mine {
			u.serviceName(p, all, s)
		}
		if s.Source != "" {
			u.ruleSetBody(p, s)
		} else {
			// Adding comes first, over the rules it adds to.
			if !routes.Pointless(s.Group) {
				u.ruleInput(p, all, s)
			}
			if s.Mine {
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(i18n.T("在「活动」里点「让它走…」加的规则放在这里。", "Rules made with Send via… in Activity land here.")).Style(style.FontSize(12), style.TextColor(p.mute))
			}
			if len(s.Rules) == 0 {
				// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(i18n.T("还没有规则，在上面加一条。", "No rules yet. Add one above.")).Style(style.FontSize(12), style.TextColor(p.faint), style.Padding(6, 0))
			}
			ui.Column().Children(func() {
				for _, l := range s.Rules {
					u.ruleLine(p, all, s, l)
				}
			})
			exceptNote(p, s)
		}
		// Moving it, its own group, 停用 and deleting it are in the group's
		// title (serviceToggle, groupMore).
	})
}

// dangerBtn takes something away; armed, it asks to be pressed again.
func dangerBtn(p *pal, label string, armed bool) ui.Element {
	if armed {
		return button(p, label, ctlDangerArmed, ctlS)
	}
	return button(p, label, ctlDanger, ctlS)
}

func (u *UI) serviceName(p *pal, all []routes.Route, s routes.Service) {
	st := &u.routes
	if st.snameOf != s.ID {
		st.sname, st.snameOf, st.snameErr = s.Name, s.ID, ""
	}
	ui.Column().Style(style.Gap(4)).Children(func() {
		ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("名字", "Name")).Style(style.FontSize(12), style.TextColor(p.mute), style.NoWrap(true), style.NoShrink(true))
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep st.sname in a *ui.Signal and pass it
			in := ctlField(ui.TextInput(&st.sname).Key("sname").Label(i18n.T("服务名字", "Service name")), p, ctlS).Style(style.Width(220))
			if st.snameErr != "" {
				// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
				in.BorderColor(p.signal)
			}
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if in.Changed() {
				st.snameErr = routes.ServiceNameError(all, s.ID, st.sname)
				if st.snameErr == "" {
					name := st.sname
					u.changeRouting(func(st *settings.Settings) { st.Routing.RenameService(s.ID, name) }, nil)
				}
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if st.snameErr != "" {
			// TODO(mygo 1.0): .TextColor(p.signal) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(st.snameErr).Style(style.FontSize(11.5), style.TextColor(p.signal), style.Margin(0, 0, 0, 36))
		}
	})
}

func (u *UI) ruleLine(p *pal, all []routes.Route, s routes.Service, l routes.Rule) {
	st := &u.routes
	if !l.Builtin && st.editing == l.Text {
		u.ruleEdit(p, all, s, l)
		return
	}
	_, hid := st.order.shadows[routes.ShadowKey(s.ID, l.Text)]
	// Edge to edge, as 分组规则's rows: out through the page's padding and
	// the editor's.
	// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key(l.Text).Style(style.Margin(0, -ruleEdge), style.Padding(0, ruleEdge), style.BorderColor(p.hair2), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		ui.Row().Style(style.Gap(10), style.Padding(5, 0), style.Align(style.Center)).Children(func() { u.ruleRow(p, s, l, hid) })
		u.ruleOrderNote(p, all, s, l)
	})
}

// ruleEdge is how far a service page's rows reach out past its editor's
// content to the page's edges: the page's padding and the editor's.
const ruleEdge = paneX + 4

// ruleRow is a rule's line: what it matches, and what can be done to it. A
// rule that never matches, a group above taking it all, reads as off.
func (u *UI) ruleRow(p *pal, s routes.Service, l routes.Rule, hid bool) {
	st := &u.routes
	col := p.ink
	if l.Off || s.Off || hid {
		col = p.faint
	}
	// Its kind leads it as a mark, so a long list reads at a glance; the
	// kind in words is the mark's tooltip.
	mark := p.mute
	if col == p.faint {
		mark = p.faint
	}
	kindMark(mark, l.Kind)
	// A long rule wraps rather than ends in "…": all of it is what it matches.
	// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(l.Shown()).Style(style.Font(actMono), style.FontSize(12.5), style.TextColor(col), style.Grow(1), style.Basis(0), style.MinWidth(0))
	if !l.Builtin && l.User(s).Unlisted() {
		// TODO(mygo 1.0): .TextColor(p.signal) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(unlistedWord()).Style(style.FontSize(11), style.TextColor(p.signal), style.NoWrap(true), style.NoShrink(true))
	}
	// Its app was put on the list of apps that skip Bowel after it (vpn_rules.go).
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !l.Builtin && appSkipsBowel(l.User(s), excludedApps(u.shownSettings())) {
		// TODO(mygo 1.0): .TextColor(p.signal) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(skipsBowelWord()).Style(style.FontSize(11), style.TextColor(p.signal), style.NoShrink(true))
	}
	if routes.Resolvable(l.Kind) {
		on := l.Resolve
		// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep on in a *ui.Signal and pass it
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ui.Checkbox(&on, resolveWord()).Key("r").Style(style.FontSize(11), style.NoShrink(true)).Changed() {
			u.setResolve(s, l, on)
		}
	}
	if l.Builtin {
		label := i18n.T("停用", "Turn off")
		if l.Off {
			label = i18n.T("启用", "Turn on")
		}
		// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
		btn(p, label).OnClick(func() {
			u.changeRouting(func(st *settings.Settings) { st.Routing.ToggleRule(s.ID, l.Text) }, nil)
		})
		return
	}
	if slices.Contains(routeKinds()[1:], l.Kind) {
		// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
		btn(p, i18n.T("编辑", "Edit")).OnClick(func() {
			st.editing, st.editVal, st.editKind, st.editRoute, st.editErr = l.Text, l.Value, l.Kind, s.Group, ""
		})
	}
	// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
	btn(p, i18n.T("删除", "Delete")).OnClick(func() { u.setRule(l.User(s), true) })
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
func (u *UI) ruleEdit(p *pal, all []routes.Route, s routes.Service, l routes.Rule) {
	c := ui.Current()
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
		if appSkipsBowel(next, excludedApps(u.shownSettings())) {
			st.editErr = skipsBowelErr(next.Value).Error()
			return
		}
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
	// TODO(mygo 1.0): c.OnWindowShortcut is gone: ui.Shortcut(mods, key, fn), for as long as the component is shown
	c.OnWindowShortcut(0, ui.KeyEscape, func() { st.editing, st.editErr = "", "" })
	// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key(l.Text).Style(style.Gap(4), style.Padding(6, 0), style.BorderColor(p.hair2), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep st.editVal in a *ui.Signal and pass it
			in := ctlField(ui.TextInput(&st.editVal).Key("edit").Label(i18n.T("编辑规则", "Edit rule")).AutoFocus(), p, ctlM).
				Style(style.Font(actMono), style.Grow(1), style.Basis(0), style.MinWidth(0))
			if st.editErr != "" || typed && err != nil {
				// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
				in.BorderColor(p.signal)
			}
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if in.Changed() {
				st.editErr = ""
			}
			in.OnSubmit(func() {
				save()
			})
			// TODO(mygo 1.0): kindSelect no longer takes a context: give the key to the element it makes with .Key
			if _, changed := kindSelect(p, &st.editKind); changed {
				st.editErr = ""
			}
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("走", "via")).Style(style.FontSize(12), style.TextColor(p.mute), style.NoWrap(true), style.NoShrink(true))
			// In the sidebar's order; 其他流量 only for a rule already there.
			gl, gids := groupChoices(all, old.Route)
			gcur := gl[max(0, slices.Index(gids, st.editRoute))]
			// TODO(mygo 1.0): selectMenu no longer takes a context: give the key to the element it makes with .Key
			sel, changed := selectMenu(p, &gcur, gl, nil)
			sel.Label(i18n.T("路由组", "Route group")).Width(130)
			if changed {
				st.editRoute, st.editErr = gids[max(0, slices.Index(gl, gcur))], ""
			}
			// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
			b := btn(p, i18n.T("保存", "Save"))
			if typed && err == nil {
				b.OnClick(save)
			} else {
				// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
				b.Style(ui.LiveOpacity(.45))
			}
			// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
			btn(p, i18n.T("取消", "Cancel")).OnClick(func() { st.editing, st.editErr = "", "" })
		})
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case st.editErr != "":
			// TODO(mygo 1.0): .TextColor(p.signal) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(st.editErr).Style(style.FontSize(11.5), style.TextColor(p.signal))
		case !typed:
		case err != nil:
			// TODO(mygo 1.0): .TextColor(p.signal) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(err.Error()).Style(style.FontSize(11.5), style.TextColor(p.signal))
		default:
			// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf(i18n.T("保存后：%s · %s", "Will save: %s · %s"), next.Value, routes.KindName(next.Kind)).Style(style.FontSize(11.5), style.TextColor(p.ink2))
		}
	})
}

func (u *UI) ruleInput(p *pal, all []routes.Route, s routes.Service) {
	st := &u.routes
	if st.focusRule {
		st.focusRule = false
		if focusUnasked() {
			st.ruleH.Focus()
		}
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
	apps := st.kind == routes.KindApp
	if apps {
		add = func() { u.addApps(all, s) }
	}
	ready := typed && err == nil
	if apps {
		ready = len(st.apps) > 0
	}
	// [kind | what] [添加]: the kind a label in the field, chosen there; for
	// 应用 the field is a dropdown of the apps, several at once.
	ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Padding(4, 0, 0, 0)).Children(func() {
		// TODO(mygo 1.0): .Radius(p.r(ctlR)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(p.card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		box := ui.Row().Key("rule-box").Style(style.Align(style.Stretch), style.Height(controlH), style.Grow(1), style.Basis(0), style.MinWidth(0), style.Radius(p.r(ctlR)), style.Background(p.card), style.BorderWidth(1), style.BorderColor(p.hair), style.Overflow(style.Clip))
		box.Children(func() {
			// TODO(mygo 1.0): kindLabel no longer takes a context: give the key to the element it makes with .Key
			if _, changed := kindLabel(p, &st.kind); changed {
				st.ruleErr, st.conflict, st.added = "", nil, ""
			}
			if apps {
				u.appsField(p, box)
				return
			}
			hint := i18n.T("*.netflix.com、openai.com 或 10.0.0.0/8", "*.netflix.com, openai.com or 10.0.0.0/8")
			switch st.kind {
			case routes.KindGeo:
				hint = i18n.T("youtube、netflix 或 google@cn", "youtube, netflix or google@cn")
			case routes.KindGeoIP:
				hint = i18n.T("CN、private 或 telegram", "CN, private or telegram")
			case routes.KindPort:
				hint = i18n.T("22、6881-6889 或 udp 3478-3481", "22, 6881-6889 or udp 3478-3481")
			}
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep st.rule in a *ui.Signal and pass it
			// TODO(mygo 1.0): .Background(p.card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
			in := ui.TextInput(&st.rule).
				Placeholder(hint).Key("rule").Bind(&st.ruleH).Label(i18n.T("新规则", "New rule")).
				Style(style.Padding(0, 9), style.Background(p.card), style.FontSize(ctlFont), style.Font(actMono), style.Grow(1), style.Basis(0), style.MinWidth(0), style.BorderWidth(0, 0, 0, 0)).FocusRing(false)
			fieldState(box, p, in.Focused())
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if in.Changed() {
				st.ruleErr, st.conflict, st.added = "", nil, ""
			}
			in.OnSubmit(func() {
				add()
			})
		})
		// TODO(mygo 1.0): button no longer takes a context: give the key to the element it makes with .Key
		b := button(p, i18n.T("添加", "Add"), ctlPlain, ctlM)
		if ready {
			b.OnClick(add)
		} else {
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			b.Style(ui.LiveOpacity(.45))
		}
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if routes.Resolvable(st.kind) || typed && err == nil && routes.Resolvable(r.Kind) {
		ui.Column().Key("resolve").Style(style.Gap(2)).Children(func() {
			// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep st.resolve in a *ui.Signal and pass it
			ui.Checkbox(&st.resolve, resolveWord()).Key("resolve-box").Style(style.FontSize(12))
			if r.Resolve {
				// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(resolveNote()).Style(style.FontSize(11.5), style.TextColor(p.faint))
			}
		})
	}
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case st.ruleErr != "":
		// TODO(mygo 1.0): .TextColor(p.signal) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(st.ruleErr).Style(style.FontSize(11.5), style.TextColor(p.signal))
	case u.addedWord(all) != "" && !typed:
		// TODO(mygo 1.0): .TextColor(p.signal) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(u.addedWord(all)).Style(style.FontSize(11.5), style.TextColor(p.signal))
	case st.kind == routes.KindApp && u.shownSettings().FindProcess == "off":
		// TODO(mygo 1.0): .TextColor(p.signal) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(i18n.T("「进程匹配」已在设置里关闭，按应用的规则不会生效。", "Process matching is off in Settings, so a rule for an app won't match.")).Style(style.FontSize(11.5), style.TextColor(p.signal))
	case st.kind == routes.KindApp && u.tick.AppsUnknown:
		// TODO(mygo 1.0): .TextColor(p.signal) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(appsUnknownNote()).Style(style.FontSize(11.5), style.TextColor(p.signal))
	case apps && len(st.apps) > 0:
		// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf(i18n.T("添加后：%s · 应用", "Will add: %s · App"), strings.Join(st.apps, i18n.T("、", ", "))).Style(style.FontSize(11.5), style.TextColor(p.ink2))
	case apps && st.picker.none():
		// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(i18n.T("在下拉的搜索框里写应用或进程的名字，或粘贴活动里「进程」一栏的路径。它的连接走这个路由组，上面路由组认得的网站除外：要它的全部连接都走这里，把这个路由组拖到最上面。只管这台电脑上的应用。", "In the dropdown's search box, type the app's or the program's name, or paste the path from Activity's Process row. Its connections go by this group, but for the sites a group above knows: for all of them to, drag this group to the top. Only apps on this computer.")).Style(style.FontSize(11.5), style.TextColor(p.faint))
	case apps:
		// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(i18n.T("在下拉里选一个或几个正在运行的应用，或在它的搜索框里写应用、进程的名字，也可以粘贴活动里「进程」一栏的路径。它的连接走这个路由组，上面路由组认得的网站除外：要它的全部连接都走这里，把这个路由组拖到最上面。只管这台电脑上的应用。", "Pick one or more running apps in the dropdown, or type the app's or the program's name in its search box, or paste the path from Activity's Process row. Its connections go by this group, but for the sites a group above knows: for all of them to, drag this group to the top. Only apps on this computer.")).Style(style.FontSize(11.5), style.TextColor(p.faint))
	case !typed && (st.kind == routes.KindGeo || st.kind == routes.KindGeoIP):
		// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(geoKindNote(st.kind)).Style(style.FontSize(11.5), style.TextColor(p.faint))
	case !typed && st.kind == routes.KindPort:
		// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(portKindNote()).Style(style.FontSize(11.5), style.TextColor(p.faint))
	case !typed:
		// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(i18n.T("粘贴链接也可以，会自动提取域名；mihomo 的规则写法也认，如 GEOSITE,youtube。", "A pasted link works too: the domain is taken from it. So does a rule as mihomo writes it, as GEOSITE,youtube.")).Style(style.FontSize(11.5), style.TextColor(p.faint))
	case err != nil:
		// TODO(mygo 1.0): .TextColor(p.signal) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(err.Error()).Style(style.FontSize(11.5), style.TextColor(p.signal))
	default:
		added := fmt.Sprintf(i18n.T("添加后：%s · %s", "Will add: %s · %s"), routes.Rule{Kind: r.Kind, Value: r.Value}.Shown(), routes.KindName(r.Kind))
		if r.Resolve {
			added += " · " + resolveWord()
		}
		// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(added).Style(style.FontSize(11.5), style.TextColor(p.ink2))
	}
	if apps {
		for _, a := range st.apps {
			if routes.AppNote(a) != "" {
				u.appNoteView(p, a)
				break
			}
		}
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if cf := st.conflict; cf != nil {
		// TODO(mygo 1.0): .Radius(p.r(8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Padding(7, 10), style.Radius(p.r(8)), style.Background(p.hair2)).Children(func() {
			path := u.route(cf.from.Group).Name + " / " + routes.ServiceTitle(cf.from)
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf(i18n.T("%s 已经在 %s 里，一条规则只能属于一个服务。", "%s is already in %s; a rule belongs to one service."), cf.rule.Describe(), path).
				Style(style.FontSize(12), style.TextColor(p.ink), style.Grow(1), style.Basis(0), style.MinWidth(0))
			// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
			btn(p, i18n.T("移过来", "Move it here")).OnClick(func() {
				u.setRule(cf.rule, false)
				st.rule, st.conflict, st.focusRule = "", nil, true
				st.added = routes.ShadowKey(s.ID, cf.rule.Mihomo())
			})
			// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
			btn(p, i18n.T("取消", "Cancel")).OnClick(func() { st.conflict = nil })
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

// groupDelete is 删除分组 at the end of the open group's title. It asks in
// a dialog (groupDeleteDialog) before anything goes.
func (u *UI) groupDelete(p *pal, all []routes.Route, r routes.Route) {
	st := &u.routes
	// TODO(mygo 1.0): dangerBtn no longer takes a context: give the key to the element it makes with .Key
	dangerBtn(p, i18n.T("删除分组", "Delete group"), false).Style(style.NoShrink(true)).OnClick(func() {
		st.delOf, st.delOpen, st.delDrop, st.delTo = r.ID, true, false, routes.Default
	})
	if st.delOf == r.ID {
		u.groupDeleteDialog(p, all, r)
	}
}

// groupDeleteDialog is 删除分组's question: who gets the group's services,
// whether what the user made in it goes too, and the press that deletes.
func (u *UI) groupDeleteDialog(p *pal, all []routes.Route, r routes.Route) {
	st := &u.routes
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
	// TODO(mygo 1.0): ui.Modal takes a signal in 1.0, not a pointer: keep st.delOpen in a *ui.Signal and pass it
	// TODO(mygo 1.0): ui.Modal is gone: use ui.Dialog(open, func(panel ui.Element) { … })
	ui.Modal(&st.delOpen, func() {
		drop := st.delDrop && rules+services > 0
		ui.Column().Style(style.Gap(12), style.Width(dialogW(400))).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf(i18n.T("删除「%s」？", "Delete “%s”?"), routes.Title(r)).Style(style.FontSize(18), style.FontWeight(700), style.TextColor(p.ink), style.MaxLines(2))
			text := i18n.T("分组的服务和规则会交给另一个分组，流量从那里出去。", "The group's services and rules go to another group, and their traffic leaves from there.")
			if len(r.Services) == 0 {
				text = i18n.T("这个分组里没有服务，删除不影响现在的流量。", "This group has no services; deleting it doesn't change current traffic.")
			}
			// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(text).Style(style.FontSize(12.5), style.LineHeight(1.45), style.TextColor(p.ink2))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(r.Services) > 0 && (builtins || !drop) {
				ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
					// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(i18n.T("服务交给", "Hand services to")).Style(style.FontSize(12.5), style.TextColor(p.mute), style.NoWrap(true))
					cur := names[max(0, slices.Index(ids, st.delTo))]
					// TODO(mygo 1.0): selectMenu no longer takes a context: give the key to the element it makes with .Key
					sel, changed := selectMenu(p, &cur, names, nil)
					sel.Label(i18n.T("服务交给", "Hand services to")).Grow(1).Basis(0).MinWidth(0)
					if changed {
						st.delTo = ids[max(0, slices.Index(names, cur))]
					}
				})
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if rules+services > 0 {
				// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep st.delDrop in a *ui.Signal and pass it
				ui.Checkbox(&st.delDrop, routes.OwnLabel(rules, services)).Key("drop")
			}
			ui.Row().Style(style.Gap(8), style.Margin(4, 0, 0, 0)).Children(func() {
				ui.Spacer()
				// TODO(mygo 1.0): button no longer takes a context: give the key to the element it makes with .Key
				button(p, i18n.T("取消", "Cancel"), ctlPlain, ctlM).OnClick(func() { st.delOpen = false })
				// TODO(mygo 1.0): button no longer takes a context: give the key to the element it makes with .Key
				button(p, i18n.T("删除", "Delete"), ctlDangerArmed, ctlM).OnClick(func() {
					st.delOpen = false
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
		})
	}).Key("del-dialog")

}

// pullService moves service id of another group into group rid, and opens it.
func (u *UI) pullService(rid, id string) {
	st := &u.routes
	u.changeRouting(func(s *settings.Settings) { s.Routing.MoveService(s.Rules, id, rid) }, nil)
	st.svc, st.reveal = id, id
	u.clearRuleDraft()
}

// newService adds a service to group rid, and opens it.
func (u *UI) newService(rid string) {
	st := &u.routes
	base := i18n.T("新服务", "New service")
	s := u.shownSettings().Clone()
	id := s.Routing.AddService(s.Rules, rid, base)
	u.changeRouting(func(s *settings.Settings) { s.Routing.AddService(s.Rules, rid, base) }, nil)
	st.svc, st.reveal = id, id // it is listed last, often out of view
	u.clearRuleDraft()
}
