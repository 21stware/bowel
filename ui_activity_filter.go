package main

// The connections' filter (活动 → 连接): one bar holds every condition, as a
// chip, and the words typed after them. A condition is a field, 是 or 不是,
// and one value or more, any of which matches; conditions hold together.
// The words match any field, and keep the app: route: node: host: (and
// src: net:) tokens they always took. 状态 is not a condition: it is the
// view, one at a time and each with its count, beside the result's title,
// which names what 断开 closes.
//
// Three ways in, one result: ＋ 筛选 (a field, then its values); typing,
// which offers the fields and values that hold the words, the words
// themselves first so that Enter never surprises; or "route:" and the
// like, which offer that field's values. A row's 只看这个应用 / 只看这台设备,
// a device's 查看它的连接 and the home page's apps add a condition too.
//
// Design: prototype/activity.html.

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// actCond is one condition of the filter.
type actCond struct {
	Field  string
	Neg    bool
	Values []string
}

// actField is what a condition can be about: its words, and the keys the
// bar takes before a colon for it (the first shows in the placeholder).
type actField struct {
	id     string
	zh, en string
	keys   []string
}

var actFields = []actField{
	{"src", "来源", "Source", []string{"src", "dev", "device", "来源", "设备"}},
	{"app", "应用", "App", []string{"app", "应用"}},
	{"route", "路由组", "Route", []string{"route", "group", "路由", "路由组"}},
	{"node", "节点", "Node", []string{"node", "exit", "节点", "出口"}},
	{"net", "协议", "Network", []string{"net", "proto", "协议", "网络"}},
	{"host", "域名", "Host", []string{"host", "domain", "域名", "目标"}},
}

// actSrcLocal is the source value of this computer's own connections.
const actSrcLocal = "local"

func actFieldOf(id string) actField {
	for _, f := range actFields {
		if f.id == id {
			return f
		}
	}
	if id == actRuleField.id {
		return actRuleField
	}
	return actField{id: id, zh: id, en: id}
}

func (f actField) title() string { return i18n.T(f.zh, f.en) }

// actFieldIDs are the fields the filter offers: 来源 where there can be
// devices through the gateway.
func actFieldIDs() []string {
	var out []string
	for _, f := range actFields {
		if f.id == "src" && !gatewaySupported() {
			continue
		}
		out = append(out, f.id)
	}
	return out
}

// actOpt is a value a field can take, and what the interface calls it.
type actOpt struct{ v, label string }

// ---- The conditions ----

func (a *activityUI) cond(field string) *actCond {
	for i := range a.conds {
		if a.conds[i].Field == field {
			return &a.conds[i]
		}
	}
	return nil
}

// setCond makes field's condition values (是), or takes it out when there
// are none.
func (a *activityUI) setCond(field string, values ...string) {
	a.conds = slices.DeleteFunc(a.conds, func(c actCond) bool { return c.Field == field })
	if len(values) > 0 {
		a.conds = append(a.conds, actCond{Field: field, Values: values})
	}
}

// toggleValue puts v in field's condition or takes it out; a condition
// left without values goes.
func (a *activityUI) toggleValue(field, v string) {
	c := a.cond(field)
	if c == nil {
		a.conds = append(a.conds, actCond{Field: field, Neg: a.popNeg, Values: []string{v}})
		a.popNeg = false
		return
	}
	if i := slices.Index(c.Values, v); i >= 0 {
		c.Values = slices.Delete(c.Values, i, i+1)
	} else {
		c.Values = append(c.Values, v)
	}
	if len(c.Values) == 0 {
		a.setCond(field)
	}
}

// filtered says whether anything narrows the connections but the status.
func (a *activityUI) filtered() bool {
	return len(a.conds) > 0 || strings.TrimSpace(a.q) != ""
}

// clearFilter takes every condition and the words out.
func (a *activityUI) clearFilter() {
	a.conds, a.q, a.pop = nil, "", false
}

// showConnsOf opens the connections of one value of a field, in every
// status: a device's, an app's, a host's.
func (a *activityUI) showConnsOf(field, v string) {
	a.logTab, a.devTab, a.open, a.pop = false, false, "", false
	a.conds, a.q = []actCond{{Field: field, Values: []string{v}}}, ""
	a.status = slices.Index(actStatuses, "all")
}

// showAllConns opens every connection there is: the
// status 全部 and no filter.
func (a *activityUI) showAllConns() {
	a.logTab, a.devTab, a.open = false, false, ""
	a.clearFilter()
	a.status = slices.Index(actStatuses, "all")
}

// condsSig is the conditions in a string, for the filter's signature.
func (a *activityUI) condsSig() string {
	var b strings.Builder
	for _, c := range a.conds {
		fmt.Fprintf(&b, "%s|%v|%s\x01", c.Field, c.Neg, strings.Join(c.Values, "\x02"))
	}
	return b.String()
}

// actDevNames are the devices through the gateway by address, as the
// interface names them.
func (u *UI) actDevNames() map[string]string {
	if len(u.snap.Devices) == 0 {
		return nil
	}
	m := make(map[string]string, len(u.snap.Devices))
	for _, d := range u.snap.Devices {
		if d.IP != "" {
			m[d.IP] = deviceTitle(d)
		}
	}
	return m
}

// actHost is the host a connection went to, or its address.
func actHost(c Conn) string {
	if c.Host != "" {
		return c.Host
	}
	return c.IP
}

// actFieldValue says whether c has value v of field.
func actFieldValue(field string, c Conn, v string, devs map[string]string) bool {
	switch field {
	case "src":
		_, dev := devs[c.Source]
		if v == actSrcLocal {
			return !dev
		}
		return dev && c.Source == v
	case "app":
		return c.App == v
	case "route":
		return c.Route == v
	case "node":
		return actNode(c) == v
	case "net":
		return strings.EqualFold(c.Network, v)
	case "host":
		return actHost(c) == v
	case "rule": // the phone's filter sheet only (actRuleField)
		return actRule(c) == v
	}
	return false
}

// actCondsMatch says whether c meets every condition.
func (a *activityUI) condsMatch(c Conn, devs map[string]string) bool {
	for _, cd := range a.conds {
		if cd.Field == "src" && !gatewaySupported() {
			continue
		}
		hit := slices.ContainsFunc(cd.Values, func(v string) bool { return actFieldValue(cd.Field, c, v, devs) })
		if hit == cd.Neg {
			return false
		}
	}
	return true
}

// actOptions are the values field can take: those the connections have
// (the routes and devices there are), and those chosen, which a chip must
// still find.
func (u *UI) actOptions(field string) []actOpt {
	a := &u.act
	var out []actOpt
	seen := map[string]bool{}
	add := func(v, label string) {
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, actOpt{v, label})
		}
	}
	words := func(of func(Conn) string) {
		var vs []string
		for _, c := range a.conns {
			if v := of(c); v != "" && !seen[v] {
				seen[v] = true
				vs = append(vs, v)
			}
		}
		sort.Slice(vs, func(i, j int) bool { return strings.ToLower(vs[i]) < strings.ToLower(vs[j]) })
		for _, v := range vs {
			out = append(out, actOpt{v, v})
		}
	}
	switch field {
	case "src":
		add(actSrcLocal, i18n.T("本机", "This computer"))
		for _, d := range u.snap.Devices {
			add(d.IP, deviceTitle(d))
		}
	case "app":
		words(func(c Conn) string { return c.App })
	case "route":
		for _, r := range u.snap.Routes {
			add(r.ID, r.Name)
		}
	case "node":
		words(actNode)
	case "net":
		add("TCP", "TCP")
		add("UDP", "UDP")
	case "host":
		words(actHost)
	case "rule":
		words(actRule)
	}
	if c := a.cond(field); c != nil {
		for _, v := range c.Values {
			add(v, v)
		}
	}
	return out
}

// actOptLabel is what the interface calls value v of field.
func (u *UI) actOptLabel(field, v string) string {
	for _, o := range u.actOptions(field) {
		if o.v == v {
			return o.label
		}
	}
	return v
}

// actActive is how many active connections have value v of field.
func (u *UI) actActive(field, v string, devs map[string]string) int {
	n := 0
	for _, c := range u.act.conns {
		if c.Status == "active" && actFieldValue(field, c, v, devs) {
			n++
		}
	}
	return n
}

// ---- A tab's filter ----

// actSrc is what one tab's filter works on: its words, its conditions,
// the fields they can be about and the values those take. 连接, 日志 and
// 设备 each have one; the bar, its chips and its popover are the same.
type actSrc struct {
	key     string // put before the bar's keys, "" for the connections
	q       *string
	conds   *[]actCond
	fields  []actField
	options func(field string) []actOpt
	// count is how many items have value v of field, and countFmt says
	// it in the list of values ("%d 个活跃").
	count    func(field, v string) int
	countFmt func(n int) string
	label    string // the bar's name, for assistive technology
	example  string // the last line of the list of fields
	note     func(field string) string
	swatch   func(p *pal, field, v string) (style.Color, bool)
	busiest  func(field string) bool // list field's values busiest first
}

func (s *actSrc) field(id string) actField {
	for _, f := range s.fields {
		if f.id == id {
			return f
		}
	}
	return actField{id: id, zh: id, en: id}
}

func (s *actSrc) has(id string) bool {
	return slices.ContainsFunc(s.fields, func(f actField) bool { return f.id == id })
}

func (s *actSrc) cond(field string) *actCond { return condIn(*s.conds, field) }

func condIn(conds []actCond, field string) *actCond {
	for i := range conds {
		if conds[i].Field == field {
			return &conds[i]
		}
	}
	return nil
}

// setCond makes field's condition values (是), or takes it out when there
// are none.
func (s *actSrc) setCond(field string, values ...string) {
	*s.conds = slices.DeleteFunc(*s.conds, func(c actCond) bool { return c.Field == field })
	if len(values) > 0 {
		*s.conds = append(*s.conds, actCond{Field: field, Values: values})
	}
}

// toggle puts v in field's condition or takes it out; a condition left
// without values goes. A new condition is 不是 when *neg says so, which
// it then clears.
func (s *actSrc) toggle(field, v string, neg *bool) {
	c := s.cond(field)
	if c == nil {
		*s.conds = append(*s.conds, actCond{Field: field, Neg: *neg, Values: []string{v}})
		*neg = false
		return
	}
	if i := slices.Index(c.Values, v); i >= 0 {
		c.Values = slices.Delete(c.Values, i, i+1)
	} else {
		c.Values = append(c.Values, v)
	}
	if len(c.Values) == 0 {
		s.setCond(field)
	}
}

// filtered says whether the words or a condition narrow the tab.
func (s *actSrc) filtered() bool { return len(*s.conds) > 0 || strings.TrimSpace(*s.q) != "" }

// opts are the values field can take, and those chosen, which a chip
// must still find.
func (s *actSrc) opts(field string) []actOpt {
	out := s.options(field)
	if c := s.cond(field); c != nil {
		for _, v := range c.Values {
			if !slices.ContainsFunc(out, func(o actOpt) bool { return o.v == v }) {
				out = append(out, actOpt{v, v})
			}
		}
	}
	return out
}

// optLabel is what the interface calls value v of field.
func (s *actSrc) optLabel(field, v string) string {
	for _, o := range s.opts(field) {
		if o.v == v {
			return o.label
		}
	}
	return v
}

// placeholder names the keys the bar takes.
func (s *actSrc) placeholder(chips bool) string {
	var keys []string
	for _, f := range s.fields {
		keys = append(keys, f.keys[0]+":")
	}
	if chips {
		return i18n.T("再加关键字，或 ", "More words, or ") + strings.Join(keys, " ")
	}
	return i18n.T("搜索关键字，或按字段 ", "Search, or by field ") + strings.Join(keys, " ")
}

// actWordsMatch says whether hay, in lower case, holds every word of q.
func actWordsMatch(hay, q string) bool {
	for _, t := range strings.Fields(strings.ToLower(q)) {
		if !strings.Contains(hay, t) {
			return false
		}
	}
	return true
}

// actCondsHold says whether an item meets every condition of conds that
// is about one of fields; has says whether it has value v of a field.
func actCondsHold(conds []actCond, has func(field, v string) bool) bool {
	for _, cd := range conds {
		hit := slices.ContainsFunc(cd.Values, func(v string) bool { return has(cd.Field, v) })
		if hit == cd.Neg {
			return false
		}
	}
	return true
}

// mark is the swatch before value v of field, where it has one.
func (s *actSrc) mark(p *pal, field, v string) (style.Color, bool) {
	if s.swatch == nil {
		return style.Color{}, false
	}
	return s.swatch(p, field, v)
}

// actConnSrc is the connections' filter.
func (u *UI) actConnSrc() *actSrc {
	a := &u.act
	devs := u.actDevNames()
	s := &actSrc{
		q: &a.q, conds: &a.conds, options: u.actOptions,
		count:    func(f, v string) int { return u.actActive(f, v, devs) },
		countFmt: func(n int) string { return fmt.Sprintf(i18n.T("%d 个活跃", "%d active"), n) },
		label:    i18n.T("筛选连接", "Filter connections"),
		example:  i18n.T("也可以直接在框里输入，比如 route:游戏 或 app:cur", "Or type in the bar, as route:game or app:cur"),
		note: func(f string) string {
			if f == "src" {
				return i18n.T("本机是这台电脑上的应用，其余是经过网关的设备", "This computer is its own apps; the rest are devices through the gateway")
			}
			return ""
		},
		busiest: func(f string) bool { return f == "route" },
	}
	s.swatch = u.actRouteSwatch("route", false)
	for _, id := range actFieldIDs() {
		s.fields = append(s.fields, actFieldOf(id))
	}
	return s
}

// actRouteSwatch marks the values of field, route groups, with their
// colour: by id, or by name when byName.
func (u *UI) actRouteSwatch(field string, byName bool) func(p *pal, f, v string) (style.Color, bool) {
	return func(p *pal, f, v string) (style.Color, bool) {
		if f != field {
			return style.Color{}, false
		}
		if byName {
			for _, r := range u.snap.Routes {
				if r.Name == v {
					return p.routeColor(r.ID), true
				}
			}
			return style.Color{}, false
		}
		return p.routeColor(v), true
	}
}

// ---- What typing offers ----

// actSug is an offer under the bar: the words as they are, a field, or a
// value of one. key is what the combobox chooses.
type actSug struct {
	kind, field, v, label, key string
}

// actSuggest is what the words in the connections' bar offer.
func (u *UI) actSuggest(q string) []actSug { return u.actConnSrc().suggest(q) }

// suggest is what the words in the bar offer.
func (s *actSrc) suggest(q string) []actSug {
	t := strings.TrimSpace(q)
	if t == "" {
		return nil
	}
	kw := actSug{kind: "kw", label: t, key: "kw"}
	val := func(f, v, label string) actSug {
		return actSug{kind: "val", field: f, v: v, label: label, key: "v:" + f + "\x00" + v}
	}
	// The last word, "route:游", offers that field's values; the words
	// stay a search of their own, first.
	words := strings.Fields(t)
	last := words[len(words)-1]
	if k, rest, ok := strings.Cut(strings.ReplaceAll(last, "：", ":"), ":"); ok {
		for _, f := range s.fields {
			if !slices.Contains(f.keys, strings.ToLower(k)) {
				continue
			}
			out := []actSug{kw}
			rest = strings.ToLower(rest)
			for _, o := range s.opts(f.id) {
				if len(out) > 9 {
					break
				}
				if rest == "" || strings.Contains(strings.ToLower(o.label), rest) {
					out = append(out, val(f.id, o.v, o.label))
				}
			}
			return out
		}
	}
	out := []actSug{kw}
	lt := strings.ToLower(last)
	for _, f := range s.fields {
		if strings.Contains(strings.ToLower(f.title()), lt) || slices.ContainsFunc(f.keys, func(k string) bool { return strings.HasPrefix(k, lt) }) {
			out = append(out, actSug{kind: "field", field: f.id, label: f.title(), key: "f:" + f.id})
		}
	}
	n := 0
	for _, f := range s.fields {
		for _, o := range s.opts(f.id) {
			if n < 8 && strings.Contains(strings.ToLower(o.label), lt) {
				out = append(out, val(f.id, o.v, o.label))
				n++
			}
		}
	}
	return out
}

// actPick takes what the combobox chose.
func (u *UI) actPick(s *actSrc, key string, sugs []actSug) {
	a := &u.act
	for _, sg := range sugs {
		if sg.key != key {
			continue
		}
		switch sg.kind {
		case "field":
			*s.q = actDropLast(*s.q)
			a.pop, a.popField, a.popPill, a.popQ, a.popNeg = true, sg.field, false, "", false
		case "val":
			if c := s.cond(sg.field); c == nil || !slices.Contains(c.Values, sg.v) {
				s.toggle(sg.field, sg.v, &a.popNeg)
			}
			*s.q = actDropLast(*s.q)
		}
		return
	}
}

// actDropLast is q without its last word: the words that became a
// condition go.
func actDropLast(q string) string {
	w := strings.Fields(q)
	if len(w) == 0 {
		return ""
	}
	return strings.Join(w[:len(w)-1], " ")
}

// actPlaceholder names the keys the connections' bar takes.
func actPlaceholder(chips bool) string {
	s := actSrc{}
	for _, id := range actFieldIDs() {
		s.fields = append(s.fields, actFieldOf(id))
	}
	return s.placeholder(chips)
}

// ---- The bar ----

func (u *UI) actFilterBar(p *pal) {
	// The filter, and at its right where an address would go.
	u.actBar(p, u.actConnSrc(), func() { u.addressTester(p) }, func() { u.actResultHead(p) })
}

// actBar is the bar under a tab's head, the same on every tab: the
// filter, with what goes at its right; then the result's line.
func (u *UI) actBar(p *pal, s *actSrc, right, result func()) {
	// TODO(mygo 1.0): .BorderColor(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Padding(0, 26), style.BorderColor(p.hair), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Start), style.Margin(10, 0, 8, 0)).Children(func() {
			// TODO(mygo 1.0): .Radius(p.r(ctlR)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(p.card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			bar := ui.Row().Key(s.key+"fbar").Style(style.Wrap(true), style.GapX(6), style.GapY(4), style.Align(style.Center), style.Padding(2, 2, 2, 10), style.MinHeight(ctlM), style.Radius(p.r(ctlR)), style.BorderWidth(1), style.BorderColor(p.hair), style.Background(p.card), style.Grow(1), style.Basis(0), style.MinWidth(0))
			var input ui.Element
			bar.Children(func() {
				for _, cd := range slices.Clone(*s.conds) {
					if s.has(cd.Field) {
						u.actChip(p, s, cd)
					}
				}
				input = u.actFilterInput(p, s)
				u.actAddButton(p, s)
			})
			fieldState(bar, p, input.Focused())
			if right != nil {
				right()
			}
		})
		result()
	})
}

// actResultLine is a tab's line under its filter: what it keeps, in
// words, what can be done with exactly that and 清除筛选; at its right the
// view, as the connections' status.
func actResultLine(p *pal, s *actSrc, n int, word string, actions func(), view func()) {
	ui.Row().Style(style.Gap(14), style.Padding(0, 0, 10, 0), style.MinHeight(28), style.Align(style.Center)).Children(func() {
		what := ui.Row().Style(style.Gap(12), style.Align(style.Center), style.Grow(1), style.MinWidth(0))
		if onPhone() {
			// TODO(mygo 1.0): .GapY is an attribute now: put s.GapY(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Wrap is an attribute now: put s.Wrap(…) in the element's Style, given a signal or a function of the state
			what.Wrap().GapY(6) // its buttons go under the count rather than off the edge
		}
		what.Children(func() {
			ui.Row().Style(style.Gap(4), style.Align(style.Baseline), style.NoShrink(true)).Children(func() {
				if s.filtered() {
					// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					p.word(i18n.T("筛选出", "Showing")).Style(style.FontSize(13), style.TextColor(p.ink2), style.NoWrap(true))
				}
				// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				disp(ui.Text(fmt.Sprint(n)), p).Style(style.FontSize(18), style.FontWeight(700), style.FontFeatures("tnum"), style.TextColor(p.ink), style.NoWrap(true))
				// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				p.word(word).Style(style.FontSize(13), style.TextColor(p.ink2), style.NoWrap(true))
			})
			if actions != nil {
				actions()
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if s.filtered() {
				clr := ui.ButtonBase().Key(s.key + "clear").Style(style.NoShrink(true)).OnClick(func() { *s.q, *s.conds = "", nil })
				col := p.mute
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if clr.Hovered() {
					col = p.ink
				}
				clr.Children(func() {
					// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					p.word(i18n.T("清除筛选", "Clear filter")).Style(style.FontSize(12), style.TextColor(col), style.NoWrap(true))
				})
			}
		})
		view()
	})
}

// actFilterInput is where the words go: a combobox whose offers are
// actSuggest's. Backspace in it while empty takes the last chip out.
func (u *UI) actFilterInput(p *pal, s *actSrc) ui.Element {
	a := &u.act
	key := s.key + "fq"
	if a.phone { // 取消 makes a new one, which drops the focus (actPhoneDock)
		key += strconv.Itoa(a.qGen)
	}
	cb := ui.ComboboxBase(s.q).Key(key)
	// The suggestions closing while the bar keeps the focus, and nothing
	// chosen (asked below), was Escape: it clears the words too.
	escaped := a.sugOpen && !cb.Open() && cb.Input.Focused()
	minW, size := float32(200), float32(12.5)
	if a.phone { // the bar is the phone's width, and the chips are under it
		minW, size = 0, 15
	}
	hint := s.placeholder(len(*s.conds) > 0)
	// Where the bar is narrow (a tablet upright), the hint was cut in the
	// middle of a key: it names the first two, and an ellipsis.
	if w := cb.Input.LayoutBounds().W; w > 0 && w < 380 && len(s.fields) > 2 {
		short := *s
		short.fields = s.fields[:2]
		hint = short.placeholder(len(*s.conds) > 0) + " …"
	}
	if a.phone { // the field syntax is in the filter sheet's note
		hint = i18n.T("搜索", "Search")
	}
	cb.Input.Grow(1).MinWidth(minW).Padding(4, 2).FontSize(size).TextColor(p.ink).FocusRing(false).
		Placeholder(hint).Label(s.label)
	// The editor takes Backspace for itself, so it is caught before it.
	cb.Input.OnTextKey(func(k ui.TextKey) bool {
		if k.Mods != 0 {
			return false
		}
		switch {
		case k.Key == ui.KeyBackspace && k.Text() == "" && len(*s.conds) > 0:
			*s.conds = (*s.conds)[:len(*s.conds)-1]
			return true
		}
		return false
	})
	// Escape clears the words, as the search field this replaced did.
	if cb.Input.Shortcut(0, ui.KeyEscape) && *s.q != "" {
		*s.q = ""
	}
	sugs := s.suggest(*s.q)
	// Words that match no field or value are a search, which Enter or
	// nothing at all makes: no list for them, so Escape clears them.
	if !slices.ContainsFunc(sugs, func(s actSug) bool { return s.kind != "kw" }) {
		cb.SetOpen(false)
		a.sugOpen = false
		return cb.Input
	}
	cb.Popup(func(panel ui.Element) {
		panel.Margin(6, 0, 0, 0).Padding(6).Radius(p.r(10)).Background(p.sheet).Border(1, p.hair).
			Shadow(0, 10, 30, 0, style.RGBA(0, 0, 0, .16))
		if !a.phone {
			panel.MinWidth(340)
		}
		ui.ScrollView().Key("sugs").Style(style.MaxHeight(actSelectMaxHeight)).Children(func() {
			last := ""
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, sg := range sugs {
				if sg.kind != last && sg.kind != "kw" {
					head := i18n.T("筛选为", "Filter to")
					if sg.kind == "field" {
						head = i18n.T("按字段筛选", "By field")
					}
					// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					p.word(head).Style(style.FontSize(10), style.FontWeight(600), style.LetterSpacing(.8), style.TextColor(p.mute), style.Padding(8, 8, 3, 8))
				}
				last = sg.kind
				item := u.actMenuRow(cb.Item(sg.key), p)
				item.Children(func() {
					switch sg.kind {
					case "kw":
						// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						p.word(i18n.T("关键字", "Words")).Style(style.FontSize(10.5), style.TextColor(p.mute), style.Width(52), style.NoShrink(true))
						// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Textf(i18n.T("搜索 “%s”", "Search “%s”"), sg.label).Style(style.FontSize(12), style.TextColor(p.ink), style.Grow(1), style.MinWidth(0), style.MaxLines(1), style.Ellipsis("…"))
						// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("↵").Style(style.FontSize(11), style.TextColor(p.faint))
					case "field":
						// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						p.word(i18n.T("字段", "Field")).Style(style.FontSize(10.5), style.TextColor(p.mute), style.Width(52), style.NoShrink(true))
						// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Textf(i18n.T("按 %s 筛选…", "Filter by %s…"), sg.label).Style(style.FontSize(12), style.TextColor(p.ink), style.Grow(1), style.MinWidth(0))
						chevronRight(p.faint)
					default:
						// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						p.word(s.field(sg.field).title()).Style(style.FontSize(10.5), style.TextColor(p.mute), style.Width(52), style.NoShrink(true))
						if col, ok := s.mark(p, sg.field, sg.v); ok {
							swatch(col, 8).Style(style.NoShrink(true))
						}
						// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						p.lab(ui.Text(sg.label)).Style(style.FontSize(12), style.TextColor(p.ink), style.Grow(1), style.MinWidth(0), style.MaxLines(1), style.Ellipsis("…"))
						if cd := s.cond(sg.field); cd != nil && slices.Contains(cd.Values, sg.v) {
							// TODO(mygo 1.0): .TextColor(p.good) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("✓").Style(style.FontSize(12), style.FontWeight(700), style.TextColor(p.good))
						} else if n := s.count(sg.field, sg.v); n > 0 {
							// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(fmt.Sprint(n)).Style(style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(p.mute))
						}
					}
				})
			}
		})
	})
	// TODO(mygo 1.0): .Chosen is not in 1.0: see docs/ui/migration.md
	if key, ok := cb.Chosen(); ok {
		u.actPick(s, key, sugs)
	} else if escaped {
		*s.q = ""
	}
	a.sugOpen = cb.Open()
	return cb.Input
}

// actMenuRow styles a row of a popover's list.
func (u *UI) actMenuRow(e ui.Element, p *pal) ui.Element {
	e.Row().Gap(8).AlignItems(style.Center).Padding(6, 8).Radius(p.r(6)).Cursor(style.CursorPointer)
	if u.act.phone {
		e.MinHeight(48) // a finger's row, in the phone's filter sheet
	}
	if e.Highlighted() || e.Hovered() {
		e.Background(p.hover)
	}
	return e
}

// chevronRight is the mark of a row that leads on.
func chevronRight(col style.Color) {
	ui.Box().Size(6, 9).Style(style.NoShrink(true)).AccessHidden(true).Draw(func(pt *ui.Painter, r ui.Rect) {
		var path ui.Path
		path.MoveTo(r.X+1, r.Y+1).LineTo(r.X+r.W-1, r.Y+r.H/2).LineTo(r.X+1, r.Y+r.H-1).Cap(ui.RoundCap)
		pt.StrokePath(&path, 1.3, col)
	})
}

// actChip is one condition: a press edits it, × takes it out.
func (u *UI) actChip(p *pal, s *actSrc, cd actCond) {
	a := &u.act
	f := s.field(cd.Field)
	var labels []string
	for _, v := range cd.Values {
		labels = append(labels, s.optLabel(cd.Field, v))
	}
	shown := strings.Join(labels, "、")
	more := ""
	if len(labels) > 2 {
		shown, more = strings.Join(labels[:2], "、"), fmt.Sprintf(" +%d", len(labels)-2)
	}
	open := a.pop && a.popPill && a.popField == cd.Field
	// TODO(mygo 1.0): .Radius(p.r(6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	chip := ui.Row().Key(s.key+"chip:"+cd.Field).Style(style.Align(style.Center), style.Radius(p.r(6)), style.Background(p.hair2), style.BorderWidth(1), style.BorderColor(p.hair), style.MaxWidth(360), style.Shrink(1), style.MinWidth(0))
	if open {
		// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
		chip.Border(1.5, p.ink)
	}
	chip.Children(func() {
		b := ui.ButtonBase().Key("edit").Style(style.Direction(style.Horizontal), style.Gap(5), style.Align(style.Center), style.Padding(2, 4, 2, 8), style.Shrink(1), style.MinWidth(0)).
			Label(f.title() + " " + shown).OnClick(func() {
			if open {
				a.pop = false
				return
			}
			a.pop, a.popField, a.popPill, a.popQ = true, cd.Field, true, ""
		})
		b.Children(func() {
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			p.word(f.title()).Style(style.FontSize(12), style.TextColor(p.mute), style.NoWrap(true))
			op, opCol, opW := i18n.T("是", "is"), p.mute, 500
			if cd.Neg {
				op, opCol, opW = i18n.T("不是", "is not"), p.signal, 600
			}
			// TODO(mygo 1.0): .TextColor(opCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			p.word(op).Style(style.FontSize(11), style.FontWeight(style.Weight(opW)), style.TextColor(opCol), style.NoWrap(true))
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			p.lab(ui.Text(shown)).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.ink), style.NoWrap(true), style.Shrink(1), style.MinWidth(0), style.Ellipsis("…"))
			if more != "" {
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(more).Style(style.FontSize(12), style.TextColor(p.mute), style.NoWrap(true))
			}
		})
		x := ui.ButtonBase().Key("x").Style(style.Padding(0, 7, 0, 3), style.Height(style.Fill), style.Align(style.Center)).
			Label(i18n.T("去掉这个条件", "Remove this condition")).Tooltip(i18n.T("去掉这个条件", "Remove this condition")).
			OnClick(func() {
				s.setCond(cd.Field)
				if a.popField == cd.Field {
					a.pop = false
				}
			})
		col := p.mute
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if x.Hovered() {
			col = p.signal
		}
		x.Children(func() {
			// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("×").Style(style.FontSize(13), style.TextColor(col))
		})
		if open {
			u.actPopover(p, s, chip)
		}
	})
}

// actAddButton is ＋ 筛选, and the popover it opens: the fields, then a
// field's values.
func (u *UI) actAddButton(p *pal, s *actSrc) {
	a := &u.act
	open := a.pop && !a.popPill
	label := i18n.T("＋ 筛选", "＋ Filter")
	b := ui.ButtonBase().Key(s.key + "fadd").Label(label).Expanded(open).OnClick(func() {
		if open {
			a.pop = false
			return
		}
		a.pop, a.popField, a.popPill, a.popQ, a.popNeg = true, "", false, "", false
	})
	col := ctlFrame(b, p, ctlQuiet, ctlChipH)
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
	b.Radius(p.r(ctlR-1)).Padding(0, 9)
	if open {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(p.hair2)
		col = p.ink
	}
	b.Children(func() { ctlWord(p, label, col, 600).Style(style.FontSize(12)) })
	if open {
		u.actPopover(p, s, b)
	}
}

// actPopover is the filter's popover under anchor: the fields while none
// is chosen, else the chosen field's values to tick.
func (u *UI) actPopover(p *pal, s *actSrc, anchor ui.Element) {
	a := &u.act
	// TODO(mygo 1.0): ui.PopoverBase takes a signal in 1.0, not a pointer: keep a.pop in a *ui.Signal and pass it
	ui.PopoverBase(anchor, &a.pop, func(panel ui.Element) {
		panel.Margin(6, 0, 0, 0).Padding(6).Radius(p.r(10)).Background(p.sheet).Border(1, p.hair).
			Shadow(0, 10, 30, 0, style.RGBA(0, 0, 0, .16)).Width(290)
		if a.popField == "" {
			u.actFieldList(p, s)
			return
		}
		u.actValueList(p, s)
	}).Key(s.key + "fpop")

}

func (u *UI) actFieldList(p *pal, s *actSrc) {
	a := &u.act
	ui.Column().Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, f := range s.fields {
			id := f.id
			hint := fmt.Sprintf(i18n.T("%d 个", "%d"), len(s.opts(id)))
			if cd := s.cond(id); cd != nil {
				hint = fmt.Sprintf(i18n.T("已选 %d 项", "%d chosen"), len(cd.Values))
			}
			row := u.actMenuRow(ui.ButtonBase().Key("field:"+id), p).OnClick(func() {
				a.popField, a.popQ, a.popNeg = id, "", false
				if s.cond(id) != nil {
					a.popPill = true // hang it from its chip
				}
			})
			row.Children(func() {
				// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				p.word(f.title()).Style(style.FontSize(12.5), style.TextColor(p.ink), style.Grow(1))
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(hint).Style(style.FontSize(11), style.TextColor(p.mute), style.NoWrap(true))
				chevronRight(p.faint)
			})
		}
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(s.example).
			Style(style.FontSize(11), style.TextColor(p.mute), style.Padding(8, 8, 4, 8), style.BorderColor(p.hair2), style.Margin(4, 0, 0, 0), style.BorderWidth(1, 0, 0, 0))
	})
}

func (u *UI) actValueList(p *pal, s *actSrc) {
	a := &u.act
	field := a.popField
	f := s.field(field)
	cd := s.cond(field)
	opts := s.opts(field)
	if s.busiest != nil && s.busiest(field) { // a long list of groups, most idle
		n := map[string]int{}
		for _, o := range opts {
			n[o.v] = s.count(field, o.v)
		}
		sort.SliceStable(opts, func(i, j int) bool { return n[opts[i].v] > n[opts[j].v] })
	}
	ui.Column().Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Padding(4, 6, 8, 6)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			p.word(f.title()).Style(style.FontSize(13), style.FontWeight(700), style.TextColor(p.ink), style.Grow(1))
			neg := 0
			if (cd != nil && cd.Neg) || (cd == nil && a.popNeg) {
				neg = 1
			}
			was := neg
			// TODO(mygo 1.0): actSeg no longer takes a context: give the key to the element it makes with .Key
			actSeg(p, &neg, []string{i18n.T("是", "is"), i18n.T("不是", "is not")})
			if neg != was {
				if cd != nil {
					cd.Neg = neg == 1
				} else {
					a.popNeg = neg == 1
				}
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(opts) > 8 {
			// TODO(mygo 1.0): ui.SearchField takes a signal in 1.0, not a pointer: keep a.popQ in a *ui.Signal and pass it
			sf := ui.SearchField(&a.popQ).Placeholder(fmt.Sprintf(i18n.T("搜索%s", "Search %s"), f.title())).Key(s.key + "popq").
				Label(fmt.Sprintf(i18n.T("搜索%s", "Search %s"), f.title())).Style(style.Margin(0, 2, 6, 2))
			if focusUnasked() {
				sf.AutoFocus()
			}
		}
		q := strings.ToLower(strings.TrimSpace(a.popQ))
		ui.ScrollView().Key("vals").Style(style.MaxHeight(actSelectMaxHeight)).Children(func() {
			shown := false
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, o := range opts {
				if q != "" && !strings.Contains(strings.ToLower(o.label), q) {
					continue
				}
				shown = true
				on := cd != nil && slices.Contains(cd.Values, o.v)
				row := u.actMenuRow(ui.ButtonBase().Key("val:"+o.v), p).Label(o.label).OnClick(func() { s.toggle(field, o.v, &a.popNeg) })
				row.Children(func() {
					// TODO(mygo 1.0): .Radius(p.r(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					box := ui.Box().Size(14, 14).Style(style.NoShrink(true), style.Radius(p.r(4)), style.BorderWidth(1), style.BorderColor(p.faint), style.Justify(style.Center), style.Align(style.Center))
					if on {
						// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						box.Background(p.ink).Border(0, p.ink).Children(func() {
							// TODO(mygo 1.0): .TextColor(p.paper) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("✓").Style(style.FontSize(10), style.FontWeight(700), style.TextColor(p.paper))
						})
					}
					if col, ok := s.mark(p, field, o.v); ok {
						swatch(col, 8).Style(style.NoShrink(true))
					}
					// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					t := p.lab(ui.Text(o.label)).Style(style.FontSize(12), style.TextColor(p.ink2), style.Grow(1), style.MinWidth(0), style.MaxLines(1), style.Ellipsis("…"))
					if on {
						// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
						// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
						t.TextColor(p.ink).FontWeight(600)
					}
					label := "—"
					if n := s.count(field, o.v); n > 0 {
						label = s.countFmt(n)
					}
					// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(label).Style(style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(p.mute), style.NoWrap(true))
				})
			}
			if !shown {
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(i18n.T("没有匹配的项", "Nothing matches")).Style(style.FontSize(12), style.TextColor(p.mute), style.Padding(10, 8))
			}
		})
		note := ""
		if s.note != nil {
			note = s.note(field)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if note != "" || cd != nil {
			// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Padding(8, 8, 2, 8), style.Margin(4, 0, 0, 0), style.BorderColor(p.hair2), style.BorderWidth(1, 0, 0, 0)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(note).Style(style.FontSize(11), style.TextColor(p.mute), style.Grow(1), style.MinWidth(0))
				if cd != nil {
					// TODO(mygo 1.0): link no longer takes a context: give the key to the element it makes with .Key
					link(p, i18n.T("清除", "Clear"), func() { s.setCond(field); a.pop = false })
				}
			})
		}
	})
}

// ---- The result's title ----

// actResultHead is what the filter keeps, in words, the 断开 of exactly
// that, and the status it is seen in, each status with its count.
func (u *UI) actResultHead(p *pal) {
	c := ui.Current()
	a := &u.act
	rows := u.actFiltered()
	var live []string
	for _, cn := range rows {
		if cn.Status == "active" {
			live = append(live, cn.ID)
		}
	}
	armed := !a.armedAt.IsZero() && c.Now().Sub(a.armedAt) < actArmFor && a.armedSig == a.sig()
	if armed {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(actArmFor - c.Now().Sub(a.armedAt))
	}
	st := a.statusID()
	n := len(rows)
	if len(a.conns) == 0 && (st == "active" || st == "all") {
		n = u.tick.Active // before the first fetch, taken over or not
	}
	word := map[string]string{"active": i18n.T("活跃", "active "), "closed": i18n.T("已关闭", "closed "), "failed": i18n.T("失败", "failed "), "blocked": i18n.T("已拦截", "blocked ")}[st]
	counts := u.actCounts()
	ui.Row().Style(style.Gap(14), style.Padding(0, 0, 10, 0), style.Align(style.Center)).Children(func() {
		what := ui.Row().Style(style.Gap(12), style.Align(style.Center), style.Grow(1), style.MinWidth(0))
		if a.phone {
			// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .GapY is an attribute now: put s.GapY(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Wrap is an attribute now: put s.Wrap(…) in the element's Style, given a signal or a function of the state
			what.Wrap().GapY(6).MinHeight(28)
		}
		what.Children(func() {
			ui.Row().Style(style.Gap(4), style.Align(style.Baseline), style.NoShrink(true)).Children(func() {
				if a.filtered() {
					// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					p.word(i18n.T("筛选出", "Showing")).Style(style.FontSize(13), style.TextColor(p.ink2), style.NoWrap(true))
				}
				// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				disp(ui.Text(fmt.Sprint(n)), p).Style(style.FontSize(18), style.FontWeight(700), style.FontFeatures("tnum"), style.TextColor(p.ink), style.NoWrap(true))
				// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				p.word(fmt.Sprintf(i18n.T("个%s连接", "%sconnections"), word)).Style(style.FontSize(13), style.TextColor(p.ink2), style.NoWrap(true))
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(live) > 0 || armed {
				label := i18n.T("全部断开", "Close all")
				switch {
				case armed:
					label = fmt.Sprintf(i18n.T("确认断开 %d 个？", "Close %d? Click again"), len(live))
				case st == "all":
					label = fmt.Sprintf(i18n.T("断开其中 %d 个活跃", "Close the %d active"), len(live))
				case a.filtered():
					label = fmt.Sprintf(i18n.T("断开这 %d 个", "Close these %d"), len(live))
				}
				b := ui.ButtonBase().Key("closeall").Label(label)
				kind := ctlDanger
				if armed {
					kind = ctlDangerArmed
				}
				col := ctlFrame(b, p, kind, ctlS)
				b.OnClick(func() {
					if armed {
						a.armedAt = time.Time{}
						a.close(u, live)
						return
					}
					a.armedAt, a.armedSig = c.Now(), a.sig()
				}).Children(func() { ctlWord(p, label, col, 500) })
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if a.filtered() {
				clr := ui.ButtonBase().Key("clear").Style(style.NoShrink(true)).OnClick(a.clearFilter)
				col := p.mute
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if clr.Hovered() {
					col = p.ink
				}
				clr.Children(func() {
					// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					p.word(i18n.T("清除筛选", "Clear filter")).Style(style.FontSize(12), style.TextColor(col), style.NoWrap(true))
				})
			}
		})
		if a.phone {
			// The status is in the filter sheet; the order the rows are in
			// shows at the line's end, as a table's head shows it.
			u.actPhoneSortMark(p)
			return
		}
		// TODO(mygo 1.0): actSeg no longer takes a context: give the key to the element it makes with .Key
		actSeg(p, &a.status, actStatusLabels(counts)).Style(style.NoShrink(true))
	})
}

// actStatusLabels are the status control's labels, each with its count.
func actStatusLabels(counts map[string]int) []string {
	return []string{
		fmt.Sprintf(i18n.T("活跃 %d", "Active %d"), counts["active"]), fmt.Sprintf(i18n.T("已关闭 %d", "Closed %d"), counts["closed"]),
		fmt.Sprintf(i18n.T("失败 %d", "Failed %d"), counts["failed"]), fmt.Sprintf(i18n.T("已拦截 %d", "Blocked %d"), counts["blocked"]),
		fmt.Sprintf(i18n.T("全部 %d", "All %d"), counts["all"])}
}

// actCounts are the connections the filter keeps in each status, and in
// all: the status control's numbers.
func (u *UI) actCounts() map[string]int {
	a := &u.act
	key := a.q + "\x00" + a.condsSig()
	if key == a.countsKey && sameSlice(a.conns, a.countsOf) && a.counts != nil {
		return a.counts
	}
	devs := u.actDevNames()
	m := map[string]int{}
	for _, c := range a.conns {
		if a.condsMatch(c, devs) && u.actMatch(c, a.q, devs) {
			m[c.Status]++
			m["all"]++
		}
	}
	a.counts, a.countsOf, a.countsKey = m, a.conns, key
	return m
}
