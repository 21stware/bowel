package main

// A provider's nodes: a table to filter by keywords, state and region, to
// sort by a column and to group, and a tick on each node for whether the
// route groups may use it. A node taken out of use stays in the table,
// unticked, to be brought back.

import (
	"fmt"
	"slices"
	"strings"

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

func provStateColor(p *pal, st string) ui.Color {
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
	return ui.Color{}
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
	provColGrow = []float32{0, 1.5, 1.1, 0, 0, 0, 0, 1}
)

func provCols(c *ui.Context, cells ...func()) {
	for i, cell := range cells {
		e := ui.Row(c).Gap(6).AlignItems(ui.Center).MinWidth(0)
		if provColW[i] > 0 {
			e.Width(provColW[i]).Shrink(0)
		} else {
			e.Grow(provColGrow[i]).Basis(0)
		}
		if i == 5 || i == 6 {
			e.Justify(ui.End)
		}
		e.Children(cell)
	}
}

// provTable is the filters, the head and the rows.
func (u *UI) provTable(c *ui.Context, p *pal, pv ProviderView, nodes []NodeView) {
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
	ui.Row(c.Key("filters")).Gap(8).Padding(10, 26, 8, 26).AlignItems(ui.Center).Children(func() {
		in := ui.TextInput(c.Key("q"), &pr.q).Width(210).Padding(5, 9).Radius(p.r(8)).Background(p.card).Border(1, p.hair).FontSize(12).
			Placeholder(i18n.T("关键字，多个用逗号分开", "Keywords, separated by commas")).Label(i18n.T("筛选节点", "Filter nodes"))
		if in.Focused() {
			in.BorderColor(p.ink)
		}
		var stOpts []provOpt
		for _, st := range provStates {
			if st == stUntested && counts.untested == 0 && !pr.states[st] {
				continue
			}
			stOpts = append(stOpts, provOpt{key: st, word: provStateWord(st), count: counts.of(st), mark: func() { provDot(c, p, st) }})
		}
		u.provMulti(c, p, "states", i18n.T("全部状态", "All states"), counts.total()+counts.off, &pr.stOpen, &pr.states, stOpts)
		if len(regionOrder) > 1 {
			var rgOpts []provOpt
			for _, cc := range regionOrder {
				rgOpts = append(rgOpts, provOpt{key: cc, word: provRegionName(cc), count: regions[cc], mark: func() { flagBadge(c, p, provFlagOf(cc), 14) }})
			}
			u.provMulti(c, p, "regions", i18n.T("全部地区", "All regions"), -1, &pr.regOpen, &pr.regions, rgOpts)
		}
		if len(pr.states) > 0 || len(pr.regions) > 0 || pr.q != "" {
			link(c.Key("clear"), p, i18n.T("清除", "Clear"), func() { pr.states, pr.regions, pr.q = nil, nil, "" })
		}
		ui.Spacer(c)
		ui.Text(c, i18n.T("分组", "Group")).FontSize(12).TextColor(p.mute).NoWrap()
		u.provGroupSelect(c, p)
	})

	// The head: a tick for all, and columns to sort by.
	head := func(col, label string, end bool) func() {
		return func() {
			b := ui.ButtonBase(c.Key("h:" + col)).Row().Gap(4).AlignItems(ui.Center).Label(label)
			on := pr.sortCol == col
			b.OnClick(func() {
				switch {
				case !on:
					pr.sortCol, pr.sortDir = col, 1
				case pr.sortDir > 0:
					pr.sortDir = -1
				default:
					pr.sortCol, pr.sortDir = "", 0
				}
			}).Children(func() {
				col := p.mute
				if on || b.Hovered() {
					col = p.ink
				}
				ui.Text(c, label).FontSize(10.5).FontWeight(600).LetterSpacing(.6).TextColor(col).NoWrap().Shrink(1)
				arrow := "↕"
				switch {
				case on && pr.sortDir > 0:
					arrow = "↑"
				case on:
					arrow = "↓"
				}
				a := ui.Text(c, arrow).FontSize(10).TextColor(p.faint)
				if on {
					a.TextColor(p.ink)
				}
			})
			if end {
				b.Justify(ui.End)
			}
		}
	}
	delayHead := i18n.T("延迟", "Delay")
	if pr.tid != "" {
		delayHead = u.route(pr.tid).Name
	}
	ui.Row(c.Key("head")).Gap(12).Margin(0, 26).Padding(6, 4).BorderWidth(1, 0, 1, 0).BorderColor(p.hair2).Children(func() {
		provCols(c,
			func() { u.provManyCheck(c, p, "all", shown) },
			head("name", i18n.T("节点", "Node"), false), head("place", i18n.T("出口位置", "Exit location"), false), head("proto", i18n.T("协议", "Protocol"), false),
			head("hist", i18n.T("最近 12 次", "Last 12"), false), head("ping", "Ping", true), head("delay", delayHead, true), head("use", i18n.T("正在用", "In use by"), false))
	})

	list := ui.Scroll(c.Key("rows")).Grow(1).Basis(0).MinHeight(0).Padding(0, 26, 18, 26)
	pr.view = list.Bounds()
	list.Children(func() {
		switch {
		case len(rows) == 0:
			msg := i18n.T("这个来源还没有节点。", "This source has no nodes yet.")
			if !pv.Enabled {
				msg = i18n.T("已停用：启用后它的节点会出现在这里。", "Disabled: enable it and its nodes show up here.")
			} else if pv.Error != "" {
				msg = i18n.T("没有拿到节点：", "Couldn't get nodes: ") + pv.Error
			}
			ui.Text(c, msg).FontSize(12).TextColor(p.mute).Padding(10, 4)
		case len(shown) == 0:
			ui.Text(c, i18n.T("没有符合条件的节点。", "No node matches.")).FontSize(12).TextColor(p.mute).Padding(10, 4)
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
					u.provGroupRow(c, p, k, members)
				}
				if pr.shut[pr.drawn+":"+last] {
					continue
				}
			}
			u.provNodeRow(c, p, pv, r)
		}
		if more := pv.Nodes - len(nodes); more > 0 && len(nodes) > 0 && len(shown) > 0 {
			ui.Row(c.Key("more")).Gap(12).Padding(7, 4).BorderWidth(0, 0, 1, 0).BorderColor(p.hair2).Children(func() {
				ui.Box(c).Width(18)
				ui.Text(c, fmt.Sprintf(i18n.T("还有 %d 个节点…", "%d more nodes…"), more)).FontSize(12).TextColor(p.mute)
			})
		}
		if len(rows) > 0 {
			ui.Text(c.Key("note"), fmt.Sprintf(i18n.T("慢或不稳：延迟 %d ms 以上，或最近 12 次里失败 3 次以上。取消勾选的节点不再使用：路由组不会选它，订阅更新后仍保持，也不再测速。", "Slow or unsteady: %d ms or more, or 3 failures in the last 12. An unticked node is not in use: route groups don't pick it, it stays so when the subscription updates, and it isn't tested."), provSlowMs)).
				FontSize(11.5).LineHeight(1.5).TextColor(p.mute).Padding(10, 4, 0, 4)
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
func provDot(c *ui.Context, p *pal, st string) ui.Element {
	d := ui.Box(c).Size(7, 7).Radius(p.r(4)).Shrink(0)
	if st == stOff {
		return d.Border(1.5, p.faint)
	}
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
func (u *UI) provMulti(c *ui.Context, p *pal, key, allWord string, total int, open *bool, sel *map[string]bool, opts []provOpt) {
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
	b := ui.ButtonBase(c.Key(key)).Row().Gap(6).AlignItems(ui.Center).Padding(5, 9).Radius(p.r(8)).Background(p.card).Border(1, p.hair).Label(allWord).Shrink(1).MinWidth(0)
	fs := float32(12)
	if onPhone(c) { // a finger's height, as the page's other controls (provPhoneH)
		b.Height(provPhoneH).Padding(0, 12)
		fs = 14
	}
	if len(picked) > 0 {
		b.Border(1.5, p.ink)
	} else if b.Hovered() || *open {
		b.BorderColor(p.ink)
	}
	b.OnClick(func() { *open = !*open }).Children(func() {
		if len(picked) == 0 {
			ui.Text(c, allWord).FontSize(fs).TextColor(p.ink).NoWrap()
			if total >= 0 {
				ui.Text(c, fmt.Sprint(total)).FontSize(fs).FontFeatures("tnum").TextColor(p.mute).NoWrap()
			}
		} else {
			words := make([]string, len(picked))
			for i, o := range picked {
				if i < 4 {
					o.mark()
				}
				words[i] = o.word
			}
			ui.Text(c, strings.Join(words, i18n.T("、", ", "))).FontSize(fs).FontWeight(600).TextColor(p.ink).SingleLine().Shrink(1).MaxWidth(170)
		}
		chevron(c, p.mute, *open)
	})
	if onPhone(c) { // a sheet of boxes to tick, applied on 确定
		provMultiSheet(c, p, key, open, sel, opts)
		return
	}
	ui.PopoverBase(c.Key(key+"-pop"), b, open, func(panel ui.Element) {
		panel.AttachTo(b, ui.AnchorBottomStart, ui.AnchorTopStart).Margin(4, 0, 0, 0).Padding(4).Radius(p.r(10)).
			Background(p.sheet).Border(1, p.hair).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, .14)).Width(230)
		ui.Scroll(c.Key(key + "-opts")).MaxHeight(320).Children(func() {
			for _, o := range opts {
				it := ui.ButtonBase(c.Key("o:"+o.key)).Row().Gap(9).AlignItems(ui.Center).Padding(6, 8).Radius(p.r(6)).Label(o.word)
				if it.Hovered() {
					it.Background(p.hover)
				}
				k := o.key
				it.OnClick(func() { *sel = msToggle(*sel, k, all) }).Children(func() {
					provCheckMark(c, p, len(*sel) == 0 || (*sel)[k], false)
					o.mark()
					ui.Text(c, o.word).FontSize(12.5).TextColor(p.ink).SingleLine().Grow(1).Basis(0).MinWidth(0)
					ui.Text(c, fmt.Sprint(o.count)).FontSize(11.5).FontFeatures("tnum").TextColor(p.mute).NoWrap()
				})
			}
		})
		ui.Row(c).Gap(8).Padding(8, 8, 4, 8).Margin(4, 0, 0, 0).AlignItems(ui.Center).BorderWidth(1, 0, 0, 0).BorderColor(p.hair2).Children(func() {
			link(c.Key("all"), p, i18n.T("全选", "Select all"), func() { *sel = nil })
			ui.Spacer(c)
			btn(c.Key("done"), p, i18n.T("完成", "Done")).OnClick(func() { *open = false })
		})
	})
}

// provGroupSelect is 分组: none, by exit location, protocol or delay.
func (u *UI) provGroupSelect(c *ui.Context, p *pal) {
	pr := &u.prov
	words := provGroupWords()
	cur := pr.group
	shown := words[max(0, slices.Index(provGroupVals, cur))]
	sel := ui.SelectBase(c.Key("group"), &cur)
	sel.Trigger.Row().Gap(6).Padding(5, 9).Radius(p.r(8)).Border(1, p.hair).Background(p.card).AlignItems(ui.Center).Shrink(0).Label(i18n.T("分组", "Group")).Children(func() {
		ui.Text(c, shown).FontSize(12).TextColor(p.ink).NoWrap()
		chevron(c, p.mute, false)
	})
	if sel.Open() {
		pr.popup = true
	}
	if sel.Trigger.Hovered() || sel.Open() {
		sel.Trigger.BorderColor(p.ink)
	}
	sel.Popup(func(panel ui.Element) {
		panel.Margin(4, 0, 0, 0).Padding(4).Radius(p.r(9)).Background(p.sheet).Border(1, p.hair).
			Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, .14)).MinWidth(130)
		for i, v := range provGroupVals {
			it := sel.Item(v).Padding(5, 10).Radius(p.r(6))
			if it.Highlighted() {
				it.Background(p.hair2)
			}
			it.Children(func() {
				w := ui.Text(c, words[i]).FontSize(12).TextColor(p.ink)
				if v == pr.group {
					w.FontWeight(700)
				}
			})
		}
	})
	if sel.Trigger.Changed() {
		pr.group = cur
	}
}

// provCheckMark draws a tick box: on, mixed (some of many), or off.
func provCheckMark(c *ui.Context, p *pal, on, mixed bool) ui.Element {
	return ui.Box(c).Size(14, 14).Shrink(0).AccessHidden(true).Draw(func(pt *ui.Painter, r ui.Rect) {
		rad := p.r(4)
		if !on && !mixed {
			pt.Stroke(r, p.faint, rad, 1.5)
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
func (u *UI) provManyCheck(c *ui.Context, p *pal, key string, rows []provNode) {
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
	b := ui.ButtonBase(c.Key("ck:"+key)).Size(18, 18).Justify(ui.Center).AlignItems(ui.Center).Label(label).Tooltip(label)
	b.OnClick(func() {
		var names []string
		for _, r := range rows {
			if r.hidden != all && !r.n.Composite {
				names = append(names, r.n.Name)
			}
		}
		u.provHideMany(names, all)
	}).Children(func() { provCheckMark(c, p, all, on > 0) })
	if len(rows) == 0 {
		b.Disabled(true)
	}
}

// provGroupRow heads a group: its tick, name, how many answer, and the
// fold.
func (u *UI) provGroupRow(c *ui.Context, p *pal, key string, members []provNode) {
	pr := &u.prov
	fold := pr.drawn + ":" + key
	shut := pr.shut[fold]
	ok := 0
	for _, r := range members {
		if r.st == stGood || r.st == stSlow {
			ok++
		}
	}
	ui.Row(c.Key("g:"+key)).Gap(12).Padding(12, 4, 6, 4).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(p.hair).Children(func() {
		ui.Row(c).Width(18).Shrink(0).Children(func() { u.provManyCheck(c, p, "g:"+key, members) })
		b := ui.ButtonBase(c.Key("fold")).Row().Gap(8).AlignItems(ui.Center).Justify(ui.Start).Grow(1).Basis(0).MinWidth(0).Label(provGroupWord(pr.drawn, key))
		b.OnClick(func() {
			if pr.shut == nil {
				pr.shut = map[string]bool{}
			}
			pr.shut[fold] = !shut
		}).Children(func() {
			chevron(c, p.mute, !shut)
			if pr.drawn == "place" && !strings.HasSuffix(key, "~off") {
				flagBadge(c, p, provFlagOf(key), 16)
			}
			t := ui.Text(c, provGroupWord(pr.drawn, key)).FontSize(12.5).FontWeight(700).TextColor(p.ink).NoWrap()
			if b.Hovered() {
				t.Underline()
			}
			word := fmt.Sprintf(i18n.T("%d 个 · %d 可用", "%d · %d up"), len(members), ok)
			if strings.HasSuffix(key, "~off") {
				word = fmt.Sprint(len(members))
			}
			ui.Text(c, word).FontSize(11.5).FontFeatures("tnum").TextColor(p.mute).NoWrap()
		})
	})
}

// provNodeRow is a node: its tick, name, where it leaves, protocol, last
// tests, ping, delay and the routes using it.
func (u *UI) provNodeRow(c *ui.Context, p *pal, pv ProviderView, r provNode) {
	pr := &u.prov
	n := r.n
	row := ui.Row(c.Key(n.Name)).Gap(12).Padding(7, 4).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(p.hair2)
	// Every row is laid out, however many: only those the list has room
	// for are on screen, as the last frame placed them. A frame that is
	// the first to lay a row out marks it a frame later, which a shown
	// window has every second.
	if b := row.Bounds(); !r.hidden && b.H > 0 && b.Y < pr.view.Y+pr.view.H && b.Y+b.H > pr.view.Y {
		u.see(n.Name, u.route("default").Main.URL)
		u.seePing(n.Name)
	}
	dash := func() { ui.Text(c, "—").FontSize(12).TextColor(p.faint) }
	row.Children(func() {
		provCols(c,
			func() {
				if n.Composite {
					return // it is the one node: 删除 takes it
				}
				label := i18n.T("不再使用：路由组不会选它，订阅更新后仍保持", "Take out of use: route groups won't pick it, also after the subscription updates")
				if r.hidden {
					label = i18n.T("恢复使用", "Bring back into use")
				}
				ck := ui.ButtonBase(c.Key("ck")).Size(18, 18).Justify(ui.Center).AlignItems(ui.Center).Label(label).Tooltip(label)
				if pr.drawn != "" {
					ck.Margin(0, 0, 0, 0)
				}
				ck.OnClick(func() {
					if r.hidden {
						u.provRestore(n.Name)
					} else {
						u.provHide(n.Name, n.Display)
					}
				}).Children(func() { provCheckMark(c, p, !r.hidden, false) })
			},
			func() {
				if pr.drawn != "" {
					ui.Box(c).Width(14).Shrink(0) // inside its group
				}
				if pr.drawn != "place" && !r.hidden {
					flagBadge(c, p, nodeFlag(n), 14)
				}
				name := ui.Text(c, n.Display).FontSize(12.5).FontWeight(700).TextColor(p.ink).MaxLines(1).Shrink(1).Tooltip(provStateWord(r.st))
				if r.hidden {
					name.FontWeight(500).TextColor(p.mute)
				}
				if n.MissingDialer != "" {
					ui.Text(c, fmt.Sprintf(i18n.T("经 %s", "via %s"), n.MissingDialer)).FontSize(11).TextColor(p.signal).NoWrap().Shrink(0)
				}
			},
			func() {
				if r.hidden {
					dash()
					return
				}
				place := ui.Text(c, placeName(n)).FontSize(12).TextColor(p.ink2).MaxLines(1).Shrink(1)
				if net := exitNet(n.Where); net != "" {
					place.Tooltip(net)
				}
				locTag(c, p, n.Where.Source)
			},
			func() {
				if r.hidden {
					dash()
					return
				}
				ui.Text(c, n.Type).FontSize(12).TextColor(p.mute).MaxLines(1)
			},
			func() {
				if r.hidden || len(n.History) == 0 {
					dash()
					return
				}
				provHistory(c, p, n.History)
			},
			func() {
				switch {
				case r.hidden:
					dash()
				case n.Composite:
					ui.Text(c, "—").FontSize(12).TextColor(p.faint).Tooltip(i18n.T("复合节点不测 Ping：流量先到入口，Ping 落地测不到它走的路。看右边的延迟", "A composite node has no ping: its traffic goes to the entry first, which a ping of the landing doesn't measure. See the delay"))
				default:
					ui.Text(c, fmtMs(n.Ping, n.Ping > 0)).FontSize(12).FontWeight(600).TextColor(delayColor(p, n.Ping, n.Ping > 0)).NoWrap()
				}
			},
			func() {
				switch {
				case r.hidden:
					dash()
				case p.timedOut(n.Delay, n.Tested):
					failTag(c, p, fmtDelay(n), 11)
				default:
					ui.Text(c, fmtDelay(n)).FontSize(12).FontWeight(600).TextColor(delayColor(p, n.Delay, n.Tested)).NoWrap()
				}
			},
			func() {
				if r.hidden {
					dash()
					return
				}
				u.provUsedBy(c, p, n.Name)
			},
		)
	})
}

// provHistory is a node's last tests as bars, the latest on the right:
// taller is faster, a failure a full bar in the signal color.
func provHistory(c *ui.Context, p *pal, hist []int) {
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
	ui.Row(c).Height(14).Gap(2).AlignItems(ui.End).Tooltip(tip).Children(func() {
		for i := range 12 - len(hist) {
			ui.Box(c.Key(-1-i)).Size(4, 2).Radius(1).Background(p.hair2)
		}
		for i, d := range hist {
			h, col := float32(14), p.signal
			if d > 0 {
				h = max(3, 14*(1-float32(d)/(float32(top)*1.25)))
				col = delayColor(p, d, true).Alpha(.8)
			}
			ui.Box(c.Key(i)).Size(4, h).Radius(1).Background(col)
		}
	})
}

// provUsedBy lists the routes that use node, as many as its column has
// room for, the rest in a +N that names them all when pointed at, so a
// narrow window doesn't push the names over the Ping column (issue 265).
func (u *UI) provUsedBy(c *ui.Context, p *pal, node string) {
	var used []RouteView
	for _, r := range u.snap.Routes {
		if r.Node != "" && r.Node == node {
			used = append(used, r)
		}
	}
	if len(used) == 0 {
		ui.Text(c, "—").FontSize(12).TextColor(p.faint)
		return
	}
	box := ui.Row(c).Gap(6).AlignItems(ui.Center).Grow(1).Basis(0).MinWidth(0).Clip()
	room := box.LayoutBounds().W
	// The room is the last frame's: when it changed, as a window being
	// made narrower changes it, one more frame fits the chips to it.
	if room > 0 && room != u.prov.usedW {
		u.prov.usedW = room
		c.Invalidate()
	}
	shown := fitChips(room, len(used), func(i int) float32 {
		w, _ := c.MeasureText(0, ui.Span{Text: used[i].Name, Size: 12})
		return 8 + 5 + w // the swatch, the gap, the name
	}, func(n int) float32 {
		w, _ := c.MeasureText(0, ui.Span{Text: fmt.Sprintf("+%d", n), Size: 11, Weight: 600})
		return w + 12 // its padding
	})
	box.Children(func() {
		for _, r := range used[:shown] {
			ui.Row(c.Key(r.ID)).Gap(5).AlignItems(ui.Center).Shrink(0).Children(func() {
				swatch(c, p.routeColor(r.ID), 8)
				ui.Text(c, r.Name).FontSize(12).TextColor(p.ink).NoWrap()
			})
		}
		if rest := len(used) - shown; rest > 0 {
			names := make([]string, len(used))
			for i, r := range used {
				names[i] = r.Name
			}
			ui.Text(c.Key("more"), fmt.Sprintf("+%d", rest)).FontSize(11).FontWeight(600).TextColor(p.ink2).NoWrap().Shrink(0).
				Padding(1, 6).Radius(p.r(99)).Background(p.hair2).Tooltip(strings.Join(names, i18n.T("、", ", ")))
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
