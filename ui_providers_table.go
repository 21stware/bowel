package main

// A provider's nodes: a table to filter by keywords, state and region, to
// sort by a column and to group, and a tick on each node for whether the
// route groups may use it. A node taken out of use stays in the table,
// unticked, to be brought back.

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
)

// The states of a node, as the table's filter names them.
const (
	stGood     = "good"     // answers, and quickly
	stSlow     = "slow"     // answers slowly, or fails now and then
	stBad      = "bad"      // fails
	stUntested = "untested" // not tested yet
	stOff      = "off"      // taken out of use: not tested
)

var provStates = []string{stGood, stSlow, stBad, stUntested, stOff}

func provStateWord(st string) string {
	switch st {
	case stGood:
		return i18n.T("可用", "Up")
	case stSlow:
		return i18n.T("慢或不稳", "Slow or unsteady")
	case stBad:
		return i18n.T("不通", "Down")
	case stUntested:
		return i18n.T("未测速", "Not tested")
	}
	return i18n.T("不使用", "Not in use")
}

func provStateColor(p *pal, st string) s.Color {
	switch st {
	case stGood:
		return p.good
	case stSlow:
		return p.warn
	case stBad:
		return p.signal
	case stUntested:
		return p.hair
	}
	return s.Color{}
}

// provSlowMs is the delay from which a node is slow.
const provSlowMs = 200

// provOn is node n with its tests of route's main target; "" the default.
// A node not tested there is untested, not its default delays.
func provOn(n NodeView, route string) NodeView {
	if route == "" || route == routes.Default {
		return n
	}
	if _, ok := n.Routes[route]; !ok {
		n.Delay, n.Tested, n.Refused, n.Error, n.History = 0, false, false, "", nil
		return n
	}
	return n.On(route)
}

func provFails(n NodeView) int {
	f := 0
	for _, d := range n.History {
		if d <= 0 {
			f++
		}
	}
	return f
}

// provState is node n's state, n as provOn gives it.
func provState(n NodeView, hidden bool) string {
	switch {
	case hidden:
		return stOff
	case !n.Tested:
		return stUntested
	case n.Delay <= 0:
		return stBad
	case n.Delay >= provSlowMs || provFails(n) >= 3:
		return stSlow
	}
	return stGood
}

// provCount is how many nodes are in each state.
type provCount struct{ good, slow, bad, untested, off int }

func (n provCount) total() int { return n.good + n.slow + n.bad + n.untested }

func (n *provCount) add(st string) {
	switch st {
	case stGood:
		n.good++
	case stSlow:
		n.slow++
	case stBad:
		n.bad++
	case stUntested:
		n.untested++
	default:
		n.off++
	}
}

func (n provCount) of(st string) int {
	return map[string]int{stGood: n.good, stSlow: n.slow, stBad: n.bad, stUntested: n.untested, stOff: n.off}[st]
}

// provCounts are the states of nodes on route tid, and of the hidden ones.
func provCounts(nodes []NodeView, tid string, hidden []string) provCount {
	var n provCount
	for _, node := range nodes {
		n.add(provState(provOn(node, tid), false))
	}
	n.off += len(hidden)
	return n
}

// provNode is a row of the table.
type provNode struct {
	n      NodeView // with the delays of the target shown
	hidden bool
	st     string
	cc     string // its country's code, "" unknown
	used   int    // how many routes use it now
}

func provCC(n NodeView) string { return countryCode(nodeFlag(n)) }

// provRowsOf are provider pv's nodes and those taken out of use, as rows.
func (u *UI) provRowsOf(pv ProviderView, nodes []NodeView) []provNode {
	tid := u.prov.tid
	use := map[string]int{}
	for _, r := range u.snap.Routes {
		if r.Node != "" {
			use[r.Node]++
		}
	}
	rows := make([]provNode, 0, len(nodes)+len(pv.Hidden))
	for _, n := range nodes {
		n = provOn(n, tid)
		rows = append(rows, provNode{n: n, st: provState(n, false), cc: provCC(n), used: use[n.Name]})
	}
	for _, name := range pv.Hidden {
		rows = append(rows, provNode{n: NodeView{Name: provNodeName(pv.ID, name), Display: name, Provider: pv.ID}, hidden: true, st: stOff})
	}
	return rows
}

// provKeywords are the table's keywords: comma separated, any matching.
func provKeywords(q string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(q, func(r rune) bool { return r == ',' || r == '，' || r == '、' }) {
		if w = strings.ToLower(strings.TrimSpace(w)); w != "" {
			out = append(out, w)
		}
	}
	return out
}

func provMatches(r provNode, ws []string) bool {
	if len(ws) == 0 {
		return true
	}
	hay := strings.ToLower(strings.Join([]string{r.n.Display, r.n.Type, placeName(r.n), provRegionName(r.cc)}, " "))
	if r.hidden {
		hay = strings.ToLower(r.n.Display)
	}
	for _, w := range ws {
		if strings.Contains(hay, w) {
			return true
		}
	}
	return false
}

// provShown are the rows the filters let through, sorted and grouped.
func (u *UI) provShown(rows []provNode) []provNode {
	pr := &u.prov
	ws := provKeywords(pr.q)
	var out []provNode
	for _, r := range rows {
		if (len(pr.states) == 0 || pr.states[r.st]) && (len(pr.regions) == 0 || pr.regions[r.cc]) && provMatches(r, ws) {
			out = append(out, r)
		}
	}
	if cmp := provSorts[pr.sortCol]; cmp != nil {
		slices.SortStableFunc(out, func(a, b provNode) int { return cmp(a, b) * pr.sortDir })
	}
	if pr.drawn != "" {
		at := map[string]int{}
		for _, r := range out {
			if k := provGroupKey(pr.drawn, r); !has(at, k) {
				at[k] = len(at)
			}
		}
		order := func(k string) int {
			if pr.drawn == "ms" {
				return int(k[0])
			}
			if k == "~off" {
				return 1 << 20
			}
			return at[k]
		}
		slices.SortStableFunc(out, func(a, b provNode) int {
			return order(provGroupKey(pr.drawn, a)) - order(provGroupKey(pr.drawn, b))
		})
	}
	return out
}

func has(m map[string]int, k string) bool { _, ok := m[k]; return ok }

// provRank orders delays: answered fastest first, then failed, untested,
// out of use.
func provRank(r provNode) int {
	switch r.st {
	case stOff:
		return 1 << 22
	case stUntested:
		return 1 << 21
	case stBad:
		return 1 << 20
	}
	return r.n.Delay
}

var provSorts = map[string]func(a, b provNode) int{
	"name":  func(a, b provNode) int { return strings.Compare(a.n.Display, b.n.Display) },
	"place": func(a, b provNode) int { return strings.Compare(placeName(a.n), placeName(b.n)) },
	"proto": func(a, b provNode) int { return strings.Compare(a.n.Type, b.n.Type) },
	"hist":  func(a, b provNode) int { return provFails(a.n) - provFails(b.n) },
	"ping": func(a, b provNode) int {
		pa, pb := a.n.Ping, b.n.Ping
		if pa <= 0 {
			pa = 1 << 20
		}
		if pb <= 0 {
			pb = 1 << 20
		}
		return pa - pb
	},
	"delay": func(a, b provNode) int { return provRank(a) - provRank(b) },
	"use":   func(a, b provNode) int { return b.used - a.used },
}

// provGroupKey is the group row r falls in; out of use is a group of its
// own, last.
func provGroupKey(group string, r provNode) string {
	if r.hidden {
		if group == "ms" {
			return "f~off"
		}
		return "~off"
	}
	switch group {
	case "place":
		return r.cc
	case "proto":
		return r.n.Type
	case "ms":
		switch {
		case r.st == stUntested:
			return "e"
		case r.st == stBad:
			return "d"
		case r.n.Delay < 100:
			return "a"
		case r.n.Delay < provSlowMs:
			return "b"
		}
		return "c"
	}
	return ""
}

func provGroupWord(group, key string) string {
	if strings.HasSuffix(key, "~off") {
		return provStateWord(stOff)
	}
	switch group {
	case "place":
		return provRegionName(key)
	case "ms":
		return map[string]string{
			"a": i18n.T("100 ms 以内", "Under 100 ms"),
			"b": "100–199 ms",
			"c": i18n.T("200 ms 以上", "200 ms and over"),
			"d": provStateWord(stBad),
			"e": provStateWord(stUntested),
		}[key]
	}
	if key == "" {
		return "—"
	}
	return key
}

var provGroupVals = []string{"", "place", "proto", "ms"}

func provGroupWords() []string {
	return []string{i18n.T("不分组", "No groups"), i18n.T("按出口位置", "By exit location"), i18n.T("按协议", "By protocol"), i18n.T("按延迟", "By delay")}
}

// msToggle ticks or unticks x in a multi-select where nothing picked
// means everything: unticking one from "all" keeps the rest, and ticking
// the last one back means no filter again.
func msToggle(set map[string]bool, x string, all []string) map[string]bool {
	next := map[string]bool{}
	for _, k := range all {
		if len(set) == 0 || set[k] {
			next[k] = true
		}
	}
	if next[x] {
		delete(next, x)
	} else {
		next[x] = true
	}
	if len(next) == len(all) {
		return nil
	}
	return next
}

// The table's columns: their widths, or how they grow.
var (
	provColW    = []float32{18, 0, 0, 92, 76, 52, 72, 0}
	provColGrow = []float32{0, 2, 1.1, 0, 0, 0, 0, 1}
	// provColMin is the least a column that grows keeps: the node's name
	// leads, so a narrow window cuts the place and the routes first.
	provColMin = []float32{0, 110, 0, 0, 0, 0, 0, 0}
)

func provCols(cells ...func()) {
	for i, cell := range cells {
		e := ui.Row().Style(s.Gap(6), s.Align(s.Center), s.MinWidth(0))
		if provColW[i] > 0 {
			// TODO(mygo 1.0): .Shrink is an attribute now: put s.Shrink(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
			e.Width(provColW[i]).Shrink(0)
		} else {
			// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Basis is an attribute now: put s.Basis(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
			e.Grow(provColGrow[i]).Basis(0).MinWidth(provColMin[i])
		}
		if i == 5 || i == 6 {
			// TODO(mygo 1.0): .Justify is an attribute now: put s.Justify(…) in the element's Style, given a signal or a function of the state
			e.Justify(s.End)
		}
		e.Children(cell)
	}
}

// provTable is the filters, the head and the rows.
func (u *UI) provTable(p *pal, pv ProviderView, nodes []NodeView) {
	pr := &u.prov
	// The grouping this build draws with, read once: a choice from 分组
	// lands while the frame builds, after the rows below were sorted, and
	// takes effect in the next pass.
	pr.drawn = pr.group
	rows := u.provRowsOf(pv, nodes)
	shown := u.provShown(rows)
	ws := provKeywords(pr.q)
	var counts provCount
	regions := map[string]int{}
	var regionOrder []string
	for _, r := range rows {
		if (len(pr.regions) == 0 || pr.regions[r.cc]) && provMatches(r, ws) {
			counts.add(r.st)
		}
		if !r.hidden {
			if _, ok := regions[r.cc]; !ok {
				regionOrder = append(regionOrder, r.cc)
			}
			regions[r.cc]++
		}
	}
	slices.SortStableFunc(regionOrder, func(a, b string) int { return regions[b] - regions[a] })

	// The filters, and the grouping, on one line.
	ui.Row().Key("filters").Style(s.Gap(8), s.Padding(10, 26, 8, 26), s.Align(s.Center)).Children(func() {
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep pr.q in a *ui.Signal and pass it
		in := ctlField(ui.TextInput(&pr.q).Placeholder(i18n.T("关键字，多个用逗号分开", "Keywords, separated by commas")).Key("q").
			Label(i18n.T("筛选节点", "Filter nodes")), p, ctlM).Style(s.Width(210))
		// TODO(mygo 1.0): an element's shortcuts are .OnShortcut(mods, key, fn) in 1.0, or .OnKey(func(ev ui.KeyEvent) bool { … }) returning whether it took the key; window-wide, ui.Shortcut(mods, key, fn)
		if in.Shortcut(0, ui.KeyEscape) && pr.q != "" {
			pr.q = ""
		}
		var stOpts []provOpt
		for _, st := range provStates {
			if st == stUntested && counts.untested == 0 && !pr.states[st] {
				continue
			}
			stOpts = append(stOpts, provOpt{key: st, word: provStateWord(st), count: counts.of(st), mark: func() { provDot(p, st) }})
		}
		u.provMulti(p, "states", i18n.T("全部状态", "All states"), counts.total()+counts.off, &pr.stOpen, &pr.states, stOpts)
		if len(regionOrder) > 1 {
			var rgOpts []provOpt
			for _, cc := range regionOrder {
				rgOpts = append(rgOpts, provOpt{key: cc, word: provRegionName(cc), count: regions[cc], mark: func() { flagBadge(p, provFlagOf(cc), 14) }})
			}
			u.provMulti(p, "regions", i18n.T("全部地区", "All regions"), -1, &pr.regOpen, &pr.regions, rgOpts)
		}
		if len(pr.states) > 0 || len(pr.regions) > 0 || pr.q != "" {
			// TODO(mygo 1.0): link no longer takes a context: give the key to the element it makes with .Key
			link(p, i18n.T("清除", "Clear"), func() { pr.states, pr.regions, pr.q = nil, nil, "" })
		}
		ui.Spacer()
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(i18n.T("分组方式", "Group by")).Style(s.FontSize(12), s.TextColor(p.mute), s.NoWrap(true))
		u.provGroupSelect(p)
	})

	// The head: a tick for all, and columns to sort by.
	head := func(col, label string, end bool) func() {
		return func() {
			on := pr.sortCol == col
			// A click orders by the column, a second reverses it, a
			// third goes back to the source's order.
			tableSortHead(p, "h:"+col, label, on, pr.sortDir > 0, true, end, func() {
				switch {
				case !on:
					pr.sortCol, pr.sortDir = col, 1
				case pr.sortDir > 0:
					pr.sortDir = -1
				default:
					pr.sortCol, pr.sortDir = "", 0
				}
			}).Style(s.Grow(1))
		}
	}
	delayHead := i18n.T("延迟", "Delay")
	if pr.tid != "" {
		delayHead = u.route(pr.tid).Name
	}
	tableHeadRule(ui.Row().Key("head").Style(s.Gap(12), s.Margin(0, 26), s.Padding(tableHeadTop, 4, tableHeadBottom, 4)), p).Children(func() {
		provCols(
			func() { u.provManyCheck(p, "all", shown) },
			head("name", i18n.T("节点", "Node"), false), head("place", i18n.T("出口位置", "Exit location"), false), head("proto", i18n.T("协议", "Protocol"), false),
			head("hist", i18n.T("最近 12 次", "Last 12"), false), head("ping", "Ping", true), head("delay", delayHead, true), head("use", i18n.T("正在用", "In use by"), false))
	})

	list := ui.ScrollView().Key("rows").Style(s.Grow(1), s.Basis(0), s.MinHeight(0), s.Padding(0, 26, 18, 26))
	pr.view = list.Bounds()
	list.Children(func() {
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case len(rows) == 0:
			msg := i18n.T("这个来源还没有节点。", "This source has no nodes yet.")
			if !pv.Enabled {
				msg = i18n.T("已停用：启用后它的节点会出现在这里。", "Disabled: enable it and its nodes show up here.")
			} else if pv.Error != "" {
				msg = i18n.T("没有拿到节点：", "Couldn't get nodes: ") + pv.Error
			}
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(msg).Style(s.FontSize(12), s.TextColor(p.mute), s.Padding(10, 4))
		case len(shown) == 0:
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("没有符合条件的节点。", "No node matches.")).Style(s.FontSize(12), s.TextColor(p.mute), s.Padding(10, 4))
		}
		last := "\x00"
		for i, r := range shown {
			if pr.drawn != "" {
				if k := provGroupKey(pr.drawn, r); k != last {
					last = k
					var members []provNode
					for _, o := range shown[i:] {
						if provGroupKey(pr.drawn, o) == k {
							members = append(members, o)
						}
					}
					u.provGroupRow(p, k, members)
				}
				if pr.shut[pr.drawn+":"+last] {
					continue
				}
			}
			u.provNodeRow(p, pv, r)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if more := pv.Nodes - len(nodes); more > 0 && len(nodes) > 0 && len(shown) > 0 {
			// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Key("more").Style(s.Gap(12), s.Padding(7, 4), s.BorderColor(p.hair2), s.BorderWidth(0, 0, 1, 0)).Children(func() {
				ui.Box().Style(s.Width(18))
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf(i18n.T("还有 %d 个节点…", "%d more nodes…"), more).Style(s.FontSize(12), s.TextColor(p.mute))
			})
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(rows) > 0 {
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf(i18n.T("慢或不稳：延迟 %d ms 以上，或最近 12 次里失败 3 次以上。取消勾选的节点不再使用：路由组不会选它，订阅更新后仍保持，也不再测速。", "Slow or unsteady: %d ms or more, or 3 failures in the last 12. An unticked node is not in use: route groups don't pick it, it stays so when the subscription updates, and it isn't tested."), provSlowMs).Key("note").
				Style(s.FontSize(11.5), s.LineHeight(1.5), s.TextColor(p.mute), s.Padding(10, 4, 0, 4))
		}
	})
}

// provFlagOf is the flag emoji of country cc.
func provFlagOf(cc string) string {
	if len(cc) != 2 {
		return ""
	}
	return string([]rune{rune(cc[0]-'A') + 0x1F1E6, rune(cc[1]-'A') + 0x1F1E6})
}

// provDot is a state's mark: a dot of its color, a ring for not in use.
func provDot(p *pal, st string) ui.Element {
	// TODO(mygo 1.0): .Radius(p.r(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	d := ui.Box().Size(7, 7).Style(s.Radius(p.r(4)), s.NoShrink(true))
	if st == stOff {
		// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
		return d.Border(1.5, p.faint)
	}
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	return d.Background(provStateColor(p, st))
}

// provOpt is an option of a multi-select.
type provOpt struct {
	key, word string
	count     int
	mark      func()
}

// provMulti is a multi-select: a button naming what is picked, opening a
// list to tick. Nothing picked means all, every box ticked.
func (u *UI) provMulti(p *pal, key, allWord string, total int, open *bool, sel *map[string]bool, opts []provOpt) {
	var picked []provOpt
	for _, o := range opts {
		if (*sel)[o.key] {
			picked = append(picked, o)
		}
	}
	all := make([]string, len(opts))
	for i, o := range opts {
		all[i] = o.key
	}
	b := ui.ButtonBase().Key(key).Label(allWord).Expanded(*open)
	ctlFrame(b, p, ctlPlain, ctlM)
	// TODO(mygo 1.0): .PaddingRight is an attribute now: put s.PaddingRight(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Shrink is an attribute now: put s.Shrink(…) in the element's Style, given a signal or a function of the state
	b.Shrink(1).MinWidth(0).PaddingRight(ctlPadX(ctlM) - 2)
	fs := float32(ctlFont)
	switch {
	case onPhone(): // a finger's height, as the page's other controls (provPhoneH)
		edge, ew := p.hair, float32(1)
		if len(picked) > 0 {
			edge, ew = p.ink, 1.5
		} else if *open {
			edge = p.ink
		}
		// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		touchFace(b.Background(s.Color{}).Border(0, s.Color{}), provChipH, p.card, edge, ew, p.r(9999)).Style(s.Padding(0, 12), s.NoShrink(true))
		fs = 14
	case len(picked) > 0:
		// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
		b.Border(1.5, p.ink)
	case *open:
		// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
		b.BorderColor(p.mute)
	}
	b.OnClick(func() { *open = !*open }).Children(func() {
		if len(picked) == 0 {
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(allWord).Style(s.FontSize(fs), s.TextColor(p.ink), s.NoWrap(true))
			if total >= 0 {
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(fmt.Sprint(total)).Style(s.FontSize(fs), s.FontFeatures("tnum"), s.TextColor(p.mute), s.NoWrap(true))
			}
		} else {
			words := make([]string, len(picked))
			for i, o := range picked {
				if i < 4 {
					o.mark()
				}
				words[i] = o.word
			}
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(strings.Join(words, i18n.T("、", ", "))).Style(s.FontSize(fs), s.FontWeight(600), s.TextColor(p.ink), s.SingleLine(true), s.Shrink(1), s.MaxWidth(170))
		}
		chevron(p.mute, *open)
	})
	if onPhone() { // a sheet of boxes to tick, applied on 确定
		provMultiSheet(p, key, open, sel, opts)
		return
	}
	ui.PopoverBase(b, open, func(panel ui.Element) {
		panel.AttachTo(b, s.AnchorBottomStart, s.AnchorTopStart).Margin(4, 0, 0, 0).Padding(4).Radius(p.r(10)).
			Background(p.sheet).Border(1, p.hair).Shadow(0, 8, 24, 0, s.RGBA(0, 0, 0, .14)).Width(230)
		ui.ScrollView().Key(key + "-opts").Style(s.MaxHeight(320)).Children(func() {
			for _, o := range opts {
				// TODO(mygo 1.0): .Radius(p.r(6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				it := ui.ButtonBase().Key("o:"+o.key).Style(s.Direction(s.Horizontal), s.Gap(9), s.Align(s.Center), s.Padding(6, 8), s.Radius(p.r(6))).Label(o.word)
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if it.Hovered() {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					it.Background(p.hover)
				}
				k := o.key
				it.OnClick(func() { *sel = msToggle(*sel, k, all) }).Children(func() {
					provCheckMark(p, len(*sel) == 0 || (*sel)[k], false)
					o.mark()
					// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(o.word).Style(s.FontSize(12.5), s.TextColor(p.ink), s.SingleLine(true), s.Grow(1), s.Basis(0), s.MinWidth(0))
					// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(fmt.Sprint(o.count)).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(p.mute), s.NoWrap(true))
				})
			}
		})
		// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Gap(8), s.Padding(8, 8, 4, 8), s.Margin(4, 0, 0, 0), s.Align(s.Center), s.BorderColor(p.hair2), s.BorderWidth(1, 0, 0, 0)).Children(func() {
			// TODO(mygo 1.0): link no longer takes a context: give the key to the element it makes with .Key
			link(p, i18n.T("全选", "Select all"), func() { *sel = nil })
			ui.Spacer()
			// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
			btn(p, i18n.T("完成", "Done")).OnClick(func() { *open = false })
		})
	}).Key(key + "-pop")

}

// provGroupSelect is 分组: none, by exit location, protocol or delay.
func (u *UI) provGroupSelect(p *pal) {
	pr := &u.prov
	words := provGroupWords()
	cur := pr.group
	shown := words[max(0, slices.Index(provGroupVals, cur))]
	// TODO(mygo 1.0): selectBtn no longer takes a context: give the key to the element it makes with .Key
	b := selectBtn(p, shown, ctlM, false).Label(i18n.T("分组方式", "Group by"))
	changed := false
	b.Menu(func(m *ui.Menu) { radioItems(m, &cur, provGroupVals, words, &changed) })
	if changed {
		pr.group = cur
	}
}

// provCheckMark draws a tick box: on, mixed (some of many), or off.
func provCheckMark(p *pal, on, mixed bool) ui.Element {
	return ui.Box().Size(14, 14).Style(s.NoShrink(true)).AccessHidden(true).Draw(func(pt *ui.Painter, r ui.Rect) {
		rad := p.r(4)
		if !on && !mixed {
			pt.Border(r, p.faint, 1.5, rad)
			return
		}
		pt.Fill(r, p.ink, rad)
		if mixed && !on {
			pt.Line(r.X+3.5, r.Y+r.H/2, r.X+r.W-3.5, r.Y+r.H/2, 1.8, p.paper)
			return
		}
		var tick ui.Path
		tick.MoveTo(r.X+3.5, r.Y+7.2).LineTo(r.X+6, r.Y+9.6).LineTo(r.X+10.6, r.Y+4.6).Cap(ui.RoundCap)
		pt.StrokePath(&tick, 1.8, p.paper)
	})
}

// provManyCheck is the tick of many rows: on when all are in use, mixed
// when some are. Pressed, it takes all out of use, or brings all back.
func (u *UI) provManyCheck(p *pal, key string, rows []provNode) {
	on := 0
	for _, r := range rows {
		if !r.hidden {
			on++
		}
	}
	all := on == len(rows) && on > 0
	label := i18n.T("这些都不再使用", "Take these out of use")
	if !all {
		label = i18n.T("这些都恢复使用", "Bring these back into use")
	}
	b := ui.ButtonBase().Key("ck:"+key).Size(18, 18).Style(s.Justify(s.Center), s.Align(s.Center)).Label(label).Tooltip(label)
	b.OnClick(func() {
		var names []string
		for _, r := range rows {
			if r.hidden != all && !r.n.Composite {
				names = append(names, r.n.Name)
			}
		}
		u.provHideMany(names, all)
	}).Children(func() { provCheckMark(p, all, on > 0) })
	if len(rows) == 0 {
		b.Disabled(true)
	}
}

// provGroupRow heads a group: its tick, name, how many answer, and the
// fold.
func (u *UI) provGroupRow(p *pal, key string, members []provNode) {
	pr := &u.prov
	fold := pr.drawn + ":" + key
	shut := pr.shut[fold]
	ok := 0
	for _, r := range members {
		if r.st == stGood || r.st == stSlow {
			ok++
		}
	}
	// TODO(mygo 1.0): .BorderColor(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("g:"+key).Style(s.Gap(12), s.Padding(12, 4, 6, 4), s.Align(s.Center), s.BorderColor(p.hair), s.BorderWidth(0, 0, 1, 0)).Children(func() {
		ui.Row().Style(s.Width(18), s.NoShrink(true)).Children(func() { u.provManyCheck(p, "g:"+key, members) })
		b := ui.ButtonBase().Key("fold").Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Justify(s.Start), s.Grow(1), s.Basis(0), s.MinWidth(0)).Label(provGroupWord(pr.drawn, key))
		b.OnClick(func() {
			if pr.shut == nil {
				pr.shut = map[string]bool{}
			}
			pr.shut[fold] = !shut
		}).Children(func() {
			chevron(p.mute, !shut)
			if pr.drawn == "place" && !strings.HasSuffix(key, "~off") {
				flagBadge(p, provFlagOf(key), 16)
			}
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			t := ui.Text(provGroupWord(pr.drawn, key)).Style(s.FontSize(12.5), s.FontWeight(700), s.TextColor(p.ink), s.NoWrap(true))
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if b.Hovered() {
				// TODO(mygo 1.0): .Underline is an attribute now: put s.Underline(…) in the element's Style, given a signal or a function of the state
				t.Underline()
			}
			word := fmt.Sprintf(i18n.T("%d 个 · %d 可用", "%d · %d up"), len(members), ok)
			if strings.HasSuffix(key, "~off") {
				word = fmt.Sprint(len(members))
			}
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(word).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(p.mute), s.NoWrap(true))
		})
	})
}

// provNodeRow is a node: its tick, name, where it leaves, protocol, last
// tests, ping, delay and the routes using it.
func (u *UI) provNodeRow(p *pal, pv ProviderView, r provNode) {
	pr := &u.prov
	n := r.n
	row := tableRowRule(ui.Row().Key(n.Name).Style(s.Gap(12), s.Padding(tableRowY, 4), s.Align(s.Center)), p)
	// Every row is laid out, however many: only those the list has room
	// for are on screen, as the last frame placed them. A frame that is
	// the first to lay a row out marks it a frame later, which a shown
	// window has every second.
	if b := row.Bounds(); !r.hidden && b.H > 0 && b.Y < pr.view.Y+pr.view.H && b.Y+b.H > pr.view.Y {
		u.see(n.Name, u.route("default").Main.URL)
		u.seePing(n.Name)
	}
	dash := func() {
		// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("—").Style(s.FontSize(12), s.TextColor(p.faint))
	}
	row.Children(func() {
		provCols(
			func() {
				if n.Composite {
					return // it is the one node: 删除 takes it
				}
				label := i18n.T("不再使用：路由组不会选它，订阅更新后仍保持", "Take out of use: route groups won't pick it, also after the subscription updates")
				if r.hidden {
					label = i18n.T("恢复使用", "Bring back into use")
				}
				ck := ui.ButtonBase().Key("ck").Size(18, 18).Style(s.Justify(s.Center), s.Align(s.Center)).Label(label).Tooltip(label)
				if pr.drawn != "" {
					// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
					ck.Margin(0, 0, 0, 0)
				}
				ck.OnClick(func() {
					if r.hidden {
						u.provRestore(n.Name)
					} else {
						u.provHide(n.Name, n.Display)
					}
				}).Children(func() { provCheckMark(p, !r.hidden, false) })
			},
			func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if pr.drawn != "" {
					ui.Box().Style(s.Width(14), s.NoShrink(true)) // inside its group
				}
				if pr.drawn != "place" && !r.hidden {
					flagBadge(p, nodeFlag(n), 14)
				}
				// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				name := ui.Text(n.Display).Style(s.FontSize(12.5), s.FontWeight(700), s.TextColor(p.ink), s.MaxLines(1), s.Ellipsis("…"), s.Shrink(1), s.MinWidth(0))
				// TODO(mygo 1.0): .Truncated() returns a ui.Reader[bool] in 1.0: read it with Get in a binding
				if tip := provStateWord(r.st); name.Truncated() {
					name.Tooltip(n.Display + " · " + tip)
				} else {
					name.Tooltip(tip)
				}
				if r.hidden {
					// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
					name.FontWeight(500).TextColor(p.mute)
				}
				if n.MissingDialer != "" {
					// TODO(mygo 1.0): .TextColor(p.signal) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf(i18n.T("经 %s", "via %s"), n.MissingDialer).Style(s.FontSize(11), s.TextColor(p.signal), s.NoWrap(true), s.NoShrink(true))
				}
			},
			func() {
				if r.hidden {
					dash()
					return
				}
				// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				place := ui.Text(placeName(n)).Style(s.FontSize(12), s.TextColor(p.ink2), s.MaxLines(1), s.Ellipsis("…"), s.Shrink(1), s.MinWidth(0))
				// TODO(mygo 1.0): .Truncated() returns a ui.Reader[bool] in 1.0: read it with Get in a binding
				if net := exitNet(n.Where); net != "" {
					place.Tooltip(net)
				} else if place.Truncated() {
					place.Tooltip(placeName(n))
				}
				locTag(p, n.Where.Source)
			},
			func() {
				if r.hidden {
					dash()
					return
				}
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				cellClip(ui.Text(n.Type).Style(s.FontSize(12), s.TextColor(p.mute)), n.Type)
			},
			func() {
				if r.hidden || len(n.History) == 0 {
					dash()
					return
				}
				provHistory(p, n.History)
			},
			func() {
				switch {
				case r.hidden:
					dash()
				case n.Composite:
					// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("—").Style(s.FontSize(12), s.TextColor(p.faint)).Tooltip(i18n.T("复合节点不测 Ping：流量先到入口，Ping 落地测不到它走的路。看右边的延迟", "A composite node has no ping: its traffic goes to the entry first, which a ping of the landing doesn't measure. See the delay"))
				default:
					cellNum(fmtMs(n.Ping, n.Ping > 0), 12, delayColor(p, n.Ping, n.Ping > 0)).Style(s.FontWeight(600))
				}
			},
			func() {
				switch {
				case r.hidden:
					dash()
				case p.timedOut(n.Delay, n.Tested):
					failTag(p, fmtDelay(n), 11)
				default:
					cellNum(fmtDelay(n), 12, delayColor(p, n.Delay, n.Tested)).Style(s.FontWeight(600))
				}
			},
			func() {
				if r.hidden {
					dash()
					return
				}
				u.provUsedBy(p, n.Name)
			},
		)
	})
}

// provHistory is a node's last tests as bars, the latest on the right:
// taller is faster, a failure a full bar in the signal color.
func provHistory(p *pal, hist []int) {
	hist = hist[max(0, len(hist)-12):]
	f, top := 0, 1
	for _, d := range hist {
		if d <= 0 {
			f++
		}
		top = max(top, d)
	}
	tip := i18n.T("最近 12 次：都成功", "Last 12: all fine")
	if f > 0 {
		tip = fmt.Sprintf(i18n.T("最近 12 次：失败 %d 次", "Last 12: %d failed"), f)
	}
	ui.Row().Style(s.Height(14), s.Gap(2), s.Align(s.End)).Tooltip(tip).Children(func() {
		for i := range 12 - len(hist) {
			// TODO(mygo 1.0): .Background(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Key(-1-i).Size(4, 2).Style(s.Radius(1), s.Background(p.hair2))
		}
		for i, d := range hist {
			h, col := float32(14), p.signal
			if d > 0 {
				h = max(3, 14*(1-float32(d)/(float32(top)*1.25)))
				col = delayColor(p, d, true).Alpha(.8)
			}
			// TODO(mygo 1.0): .Background(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Key(i).Size(4, h).Style(s.Radius(1), s.Background(col))
		}
	})
}

// provUsedBy lists the routes that use node, as many as its column has
// room for, the rest in a +N that names them all when pointed at, so a
// narrow window doesn't push the names over the Ping column (issue 265).
func (u *UI) provUsedBy(p *pal, node string) {
	c := ui.Current()
	var used []RouteView
	for _, r := range u.snap.Routes {
		if r.Node != "" && r.Node == node {
			used = append(used, r)
		}
	}
	if len(used) == 0 {
		// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("—").Style(s.FontSize(12), s.TextColor(p.faint))
		return
	}
	box := ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Grow(1), s.Basis(0), s.MinWidth(0), s.Overflow(s.Clip))
	room := box.LayoutBounds().W
	// The room is the last frame's: when it changed, as a window being
	// made narrower changes it, one more frame fits the chips to it.
	if room > 0 && room != u.prov.usedW {
		u.prov.usedW = room
		// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		c.Invalidate()
	}
	shown := fitChips(room, len(used), func(i int) float32 {
		// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
		w, _ := c.MeasureText(0, ui.Span{Text: used[i].Name, Style: s.FontSize(12)})
		return 8 + 5 + w // the swatch, the gap, the name
	}, func(n int) float32 {
		w, _ := c.MeasureText(0, ui.Span{Text: fmt.Sprintf("+%d", n), Style: s.Of(s.FontSize(11), s.FontWeight(600))})
		return w + 12 // its padding
	})
	box.Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, r := range used[:shown] {
			ui.Row().Key(r.ID).Style(s.Gap(5), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				swatch(p.routeColor(r.ID), 8)
				// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(r.Name).Style(s.FontSize(12), s.TextColor(p.ink), s.NoWrap(true))
			})
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if rest := len(used) - shown; rest > 0 {
			names := make([]string, len(used))
			for i, r := range used {
				names[i] = r.Name
			}
			// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(p.r(99)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("+%d", rest).Key("more").Style(s.FontSize(11), s.FontWeight(600), s.TextColor(p.ink2), s.NoWrap(true), s.NoShrink(true), s.Padding(1, 6), s.Radius(p.r(99)), s.Background(p.hair2)).Tooltip(strings.Join(names, i18n.T("、", ", ")))
		}
	})
}

// fitChips is how many of n chips, chip(i) wide and 6 apart, fit in room,
// with a more(rest) wide +N after them for the rest. It is all of them
// when they fit, or before the room is known; at least none.
func fitChips(room float32, n int, chip func(int) float32, more func(int) float32) int {
	const gap = 6
	if room <= 0 {
		return n
	}
	ws := make([]float32, n)
	total := float32(0)
	for i := range n {
		ws[i] = chip(i)
		total += ws[i]
		if i > 0 {
			total += gap
		}
	}
	if total <= room {
		return n
	}
	used := float32(0)
	for k := range n {
		next := used + ws[k]
		if k > 0 {
			next += gap
		}
		if next+gap+more(n-k-1) > room {
			return k
		}
		used = next
	}
	return n
}
