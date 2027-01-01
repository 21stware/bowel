package main

// 活动 › 请求: the requests of the sites 请求处理 handles, the newest first.
// Each opens into what was asked and what came back. The tab is there while
// the processing is on, or has something to show. While it shows, a poller
// of its own brings the list; an open request's headers and bodies are
// fetched for it alone.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/process"
)

const actTabReqs = "requests"

// reqMax is how many requests the list takes, and reqShown how much of a
// body shows.
const (
	reqMax   = 1000
	reqShown = 24 << 10
	// reqEvents is how many of a stream's events show, and reqEventShown how
	// much of one.
	reqEvents     = 200
	reqEventShown = 2 << 10
)

// requestsUI is the tab's state.
type requestsUI struct {
	q     *ui.Signal[string]
	conds *ui.Signal[[]actCond]
	list  *ui.Signal[[]process.Exchange]
	open  *ui.Signal[int64] // the request whose detail shows
	sheet *ui.Signal[bool]  // a phone's, for it
	// part is what of it shows: 0 what was asked, 1 what came back.
	part *ui.Signal[int]
	// raw shows a stream as its text: 0 its events, 1 the text.
	raw *ui.Signal[int]
	// detail is the open request, whole; why it couldn't be had, else.
	detail *ui.Signal[reqDetail]
	rule   ruleForm
	shown  process.Exchange // the sheet's last, while it goes

	gen     int64
	polling bool
	// ask has a request whole, in place of the app: a test's.
	ask func(id int64) (process.Detail, error)
}

type reqDetail struct {
	id   int64
	d    process.Detail
	fail string
}

func newRequestsUI() requestsUI {
	return requestsUI{
		q: ui.NewSignal(""), conds: newConds(), open: ui.NewSignal[int64](0), sheet: ui.NewSignal(false), part: ui.NewSignal(1), raw: ui.NewSignal(0),
		list:   ui.NewSignalFunc([]process.Exchange(nil), nil),
		detail: ui.NewSignalFunc(reqDetail{}, nil),
		rule:   newRuleForm(),
	}
}

func (a *activityUI) reqTab() bool { return a.tab.Get() == actTabReqs }

// showRequests opens the page on the requests.
func (a *activityUI) showRequests() { a.tab.Set(actTabReqs) }

// reqHere says whether the tab is there.
func (u *UI) reqHere() bool {
	v := u.snap.Get().Processing
	if !v.Here {
		return false
	}
	return v.State != processOff && v.State != processLocked || len(u.act.reqs.list.Get()) > 0 || u.act.reqTab()
}

// ---- Data ----

// pollReqs brings the list while the tab shows, once a second.
func (a *activityUI) pollReqs(u *UI) {
	x := &a.reqs
	if x.polling || u.app == nil || u.win == nil || u.demo.Load() {
		return
	}
	x.polling = true
	win := u.win
	wanted := func() bool {
		return u.page.Peek() == "activity" && a.tab.Peek() == actTabReqs && !a.paused.Peek() && win.IsVisible()
	}
	go func() {
		gen := int64(0)
		for {
			page, err := u.app.processedPage(gen, reqMax)
			more := make(chan bool, 1)
			win.Update(func() {
				if !wanted() {
					x.polling = false
					more <- false
					return
				}
				if err == nil && (gen == 0 || page.Gen != gen) {
					x.list.Set(page.List)
				}
				more <- true
			})
			if !<-more {
				return
			}
			if err == nil {
				gen = page.Gen
			}
			time.Sleep(time.Second)
		}
	}()
}

// loadReq fetches request id whole.
func (u *UI) loadReq(id int64) {
	x := &u.act.reqs
	take := func(d process.Detail, err error) {
		if x.open.Peek() != id {
			return
		}
		v := reqDetail{id: id, d: d}
		if err != nil {
			if was := x.detail.Peek(); was.id == id && was.fail == "" {
				return // what is shown stays
			}
			v.fail = err.Error()
		}
		x.detail.Set(v)
	}
	if x.ask != nil {
		take(x.ask(id))
		return
	}
	if u.app == nil || u.win == nil {
		return
	}
	go func() {
		d, err := u.app.processed(id)
		u.win.Update(func() { take(d, err) })
	}()
}

// clearReqs forgets the requests.
func (u *UI) clearReqs() {
	x := &u.act.reqs
	x.open.Set(0)
	x.list.Set(nil)
	if u.app != nil {
		u.do(u.app.clearProcessed)
	}
}

// watchReqs keeps the tab's data coming, for as long as the page is there.
func (u *UI) watchReqs(active func() bool) {
	a := &u.act
	x := &a.reqs
	ui.Watch(func() bool { return u.onPage("activity") && a.reqTab() && !a.paused.Get() && active() }, func(on, _ bool) {
		if on {
			a.pollReqs(u)
		}
	})
	type now struct {
		id   int64
		done bool
		size int64
	}
	ui.Watch(func() now {
		n := now{id: x.open.Get()}
		if e, ok := reqByID(x.list.Get(), n.id); ok {
			n.done, n.size = e.Done, e.ReqSize+e.RespSize
		}
		return n
	}, func(n, was now) {
		if n.id == 0 {
			x.detail.Set(reqDetail{})
			return
		}
		u.loadReq(n.id)
	})
}

func reqByID(list []process.Exchange, id int64) (process.Exchange, bool) {
	if i := slices.IndexFunc(list, func(e process.Exchange) bool { return e.ID == id }); id != 0 && i >= 0 {
		return list[i], true
	}
	return process.Exchange{}, false
}

// ---- The filter ----

var actReqFields = []actField{
	{"host", "网站", "Site", []string{"host", "domain", "网站", "域名"}},
	{"status", "结果", "Result", []string{"status", "结果", "状态"}},
	{"method", "方法", "Method", []string{"method", "方法"}},
	{"rule", "规则", "Rule", []string{"rule", "规则"}},
}

// reqResult is what came of e, as a value of the result field.
func reqResult(e process.Exchange) string {
	switch {
	case e.Failed != "":
		return "failed"
	case e.Raw:
		return "raw"
	case e.Status >= 100:
		return strconv.Itoa(e.Status/100) + "xx"
	}
	return "open"
}

func reqResultWord(v string) string {
	switch v {
	case "failed":
		return i18n.T("失败", "Failed")
	case "raw":
		return i18n.T("没有解密", "Not decrypted")
	case "open":
		return i18n.T("进行中", "In progress")
	}
	return v
}

func reqHas(field string, e process.Exchange, v string) bool {
	switch field {
	case "host":
		return e.Host() == v
	case "status":
		return reqResult(e) == v
	case "method":
		return e.Method == v
	case "rule":
		return slices.Contains(e.Rules, v)
	}
	return false
}

// reqWords is what of e words are looked for in, in small letters.
func reqWords(e process.Exchange) string {
	return strings.ToLower(e.Method + " " + e.URL + " " + strconv.Itoa(e.Status) + " " + strings.Join(e.Rules, " "))
}

func (u *UI) reqsBy(q string, conds []actCond) []process.Exchange {
	var out []process.Exchange
	for _, e := range u.act.reqs.list.Get() {
		if actWordsMatch(reqWords(e), q) && actCondsHold(conds, func(f, v string) bool { return reqHas(f, e, v) }) {
			out = append(out, e)
		}
	}
	return out
}

func (u *UI) reqsShown() []process.Exchange {
	return u.reqsBy(u.act.reqs.q.Get(), u.act.reqs.conds.Get())
}

func (u *UI) actReqSrc() *actSrc {
	x := &u.act.reqs
	count := func(f, v string) int {
		n := 0
		for _, e := range x.list.Get() {
			if reqHas(f, e, v) {
				n++
			}
		}
		return n
	}
	s := &actSrc{
		key: "req-", q: x.q, conds: x.conds, fields: actReqFields, count: count,
		countFmt: func(n int) string { return fmt.Sprintf(i18n.T("%d 个", "%d"), n) },
		label:    i18n.T("筛选请求", "Filter the requests"),
		example:  i18n.T("也可以直接在框里输入网址的一部分，或 method:POST", "Or type part of an address in the bar, or method:POST"),
		note:     func(string) string { return "" },
		swatch:   func(*pal, string, string) (style.Color, bool) { return style.Color{}, false },
	}
	s.options = func(field string) []actOpt {
		seen := map[string]int{}
		for _, e := range x.list.Get() {
			switch field {
			case "host":
				seen[e.Host()]++
			case "status":
				seen[reqResult(e)]++
			case "method":
				seen[e.Method]++
			case "rule":
				for _, r := range e.Rules {
					seen[r]++
				}
			}
		}
		var out []actOpt
		for v := range seen {
			label := v
			if field == "status" {
				label = reqResultWord(v)
			}
			if v != "" {
				out = append(out, actOpt{v, label})
			}
		}
		sort.Slice(out, func(i, j int) bool {
			if a, b := seen[out[i].v], seen[out[j].v]; a != b {
				return a > b
			}
			return out[i].v < out[j].v
		})
		return out
	}
	return s
}

// reqActions are the buttons by the count: the list cleared, and the way to
// what is handled.
func (u *UI) reqActions(p *pal, h float32) {
	for _, it := range []struct {
		key, label string
		run        func()
		off        func() bool
	}{
		{"req-wipe", i18n.T("清空", "Clear"), u.clearReqs, func() bool { return len(u.act.reqs.list.Get()) == 0 }},
		{"req-set", i18n.T("网站和规则", "Sites & rules"), func() { u.openSection("process") }, nil},
	} {
		b := button(p, it.label, ctlPlain, h).Key(it.key).Style(style.NoShrink(true)).OnClick(it.run)
		if it.off != nil {
			b.Disabled(it.off)
		}
	}
}

// openSection opens the settings on one of their sections.
func (u *UI) openSection(id string) {
	u.set.section.Set(id)
	u.openSettings()
	if onMobile && ui.Untrack(onPhone) && !u.setup.on.Peek() {
		u.phonePush("/settings/sec/" + id)
	}
}

// ---- The list ----

// reqStatus is e's result in a word, and its color.
func reqStatus(p *pal, e process.Exchange) (string, style.Color) {
	switch {
	case e.Failed != "":
		return i18n.T("失败", "Failed"), p.signal
	case e.Raw:
		return "—", p.faint
	case e.Status == 0:
		return "…", p.mute
	case e.Status >= 500:
		return strconv.Itoa(e.Status), p.signal
	case e.Status >= 400:
		return strconv.Itoa(e.Status), p.warn
	}
	return strconv.Itoa(e.Status), p.good
}

// reqPath is what follows the site in e's address.
func reqPath(e process.Exchange) string {
	_, rest, _ := strings.Cut(e.URL, "://")
	return strings.TrimPrefix(rest, e.Host())
}

// reqTook is how long e took.
func reqTook(e process.Exchange) string {
	if !e.Done {
		return "…"
	}
	return reqMillis(e.Millis)
}

func reqMillis(ms int64) string {
	if ms < 1000 {
		return strconv.FormatInt(ms, 10) + " ms"
	}
	return fmt.Sprintf("%.1f s", float64(ms)/1000)
}

// reqTiming is how long the first byte of the answer took, and the rest
// after it: "" when none came, or a rule answered.
func reqTiming(e process.Exchange) string {
	if e.FirstByte == 0 {
		return ""
	}
	s := fmt.Sprintf(i18n.T("等待 %s", "Waiting %s"), reqMillis(e.FirstByte))
	if e.Done {
		s += " · " + fmt.Sprintf(i18n.T("接收 %s", "Receiving %s"), reqMillis(max(e.Millis-e.FirstByte, 0)))
	}
	return s
}

// reqTouched is what the rules did to e, in a few words: "" for nothing.
func reqTouched(e process.Exchange) string {
	switch {
	case e.Local:
		return i18n.T("本地返回", "Answered here")
	case len(e.Rules) > 0:
		return i18n.T("已改写", "Rewritten")
	case e.Raw:
		return i18n.T("没有解密", "Not decrypted")
	}
	return ""
}

const (
	reqTimeW   = 62
	reqMethodW = 58
	reqStatusW = 48
	reqTagW    = 74
	reqSizeW   = 66
	reqTookW   = 60
)

func sameReqs(a, b []process.Exchange) bool {
	return slices.EqualFunc(a, b, func(x, y process.Exchange) bool {
		return x.ID == y.ID && x.Done == y.Done && x.Status == y.Status && x.RespSize == y.RespSize && x.Failed == y.Failed && x.Millis == y.Millis && len(x.Rules) == len(y.Rules)
	})
}

func (u *UI) actReqBar(p *pal) {
	s := u.actReqSrc()
	list := ui.NewMemoFunc(u.reqsShown, sameReqs)
	u.actBar(p, s, nil, func() {
		actResultLine(p, s, func() int { return len(list.Get()) }, i18n.T("个请求", "requests"), nil, func() { u.reqActions(p, ctlS) })
	})
}

// reqEmpty is what an empty list says: what keeps requests from coming, or
// that none came yet.
func (u *UI) reqEmpty() string {
	v := u.snap.Get().Processing
	switch {
	case len(u.act.reqs.list.Get()) > 0:
		return i18n.T("没有符合条件的请求", "No matching requests")
	case v.State == processOff:
		return i18n.T("请求处理没有开", "Request handling is off")
	case v.Detail != "":
		return v.Detail
	}
	return i18n.T("还没有请求。打开一个你选的网站试试", "No requests yet. Open one of the sites you picked")
}

func (u *UI) actReqList(p *pal) {
	x := &u.act.reqs
	list := ui.NewMemoFunc(u.reqsShown, sameReqs)
	ui.Show(func() bool { return len(list.Get()) > 0 }, func() {
		tableHeadRule(ui.Row().Key("req-head").Style(style.Gap(space3), style.Margin(0, paneX), style.Padding(tableHeadTop, actPadX, tableHeadBottom, actPadX), style.Align(style.Center)), p).Children(func() {
			col := func(s string, w float32) {
				tableHeadText(p, s, p.mute).Style(style.Width(w), style.NoShrink(true))
			}
			col(i18n.T("时间", "Time"), reqTimeW)
			col(i18n.T("方法", "Method"), reqMethodW)
			col(i18n.T("状态", "Status"), reqStatusW)
			tableHeadText(p, i18n.T("网址", "Address"), p.mute).Style(style.Grow(1), style.Basis(0), style.MinWidth(0))
			tableHeadText(p, i18n.T("大小", "Size"), p.mute).Style(style.Width(reqSizeW), style.NoShrink(true), style.TextAlign(style.End))
			tableHeadText(p, i18n.T("用时", "Took"), p.mute).Style(style.Width(reqTookW), style.NoShrink(true), style.TextAlign(style.End))
		})
	})
	ui.Show(func() bool { return len(list.Get()) == 0 }, func() {
		ui.Text(u.reqEmpty).Key("req-empty").Style(style.FontSize(textBody), style.TextColor(p.mute), style.Padding(40, 0), style.TextAlign(style.Center), style.Width(style.Fill))
	})
	ui.List(list, func(e process.Exchange) int64 { return e.ID }, func(e process.Exchange, _ ui.ListRow) { u.reqRow(p, e) }).
		Style(style.Grow(1), style.Padding(0, paneX, space4, paneX)).Key("requests")
	u.ruleEditor(p, &x.rule, func(fn func(*settings.Settings)) { u.setOpt(fn) })
}

func (u *UI) reqRow(p *pal, e process.Exchange) {
	x := &u.act.reqs
	isOpen := func() bool { return x.open.Get() == e.ID }
	status, col := reqStatus(p, e)
	ui.Column().Key(e.ID).Children(func() {
		ui.DynamicOn(isOpen, func(open bool) {
			row := tableRowRule(ui.ButtonBase().Key("row").Style(style.Direction(style.Horizontal), style.Gap(space3), style.Padding(tableRowY, actPadX), style.Align(style.Center)), p).
				Label(strings.TrimSpace(e.Method + " " + e.URL + " " + status))
			tableRowOpen(row, p, open)
			row.OnClick(func() {
				if x.open.Peek() == e.ID {
					x.open.Set(0)
				} else {
					x.open.Set(e.ID)
				}
			}).Children(func() {
				mono := style.Of(style.Font(actMono), style.FontSize(textMeta), style.NoWrap(true), style.NoShrink(true))
				ui.Text(e.Start.Local().Format("15:04:05")).Style(mono, style.FontFeatures("tnum"), style.TextColor(p.faint), style.Width(reqTimeW))
				ui.Text(e.Method).Style(mono, style.TextColor(p.ink2), style.Width(reqMethodW))
				ui.Text(status).Style(style.FontSize(textMeta), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(col), style.Width(reqStatusW), style.NoShrink(true), style.NoWrap(true))
				ui.Row().Style(style.Gap(space2), style.Align(style.Center), style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
					cellClip(ui.RichText(func() {
						ui.Text(e.Host()).Style(style.FontSize(textMeta), style.FontWeight(600), style.TextColor(p.ink))
						ui.Text(reqPath(e)).Style(style.FontSize(textMeta), style.TextColor(p.ink2))
					}), e.URL).Style(style.Shrink(1), style.MinWidth(0))
					if tag := reqTouched(e); tag != "" {
						reqTag(p, tag, textLabel)
					}
				})
				cellNum(fmtBytes(e.RespSize), textMeta, p.ink2).Style(style.Width(reqSizeW), style.NoShrink(true))
				cellNum(reqTook(e), textMeta, p.mute).Style(style.Width(reqTookW), style.NoShrink(true))
			})
		})
		ui.Show(isOpen, func() { rowDetail(p, "detail", func() { u.reqBody(p, e, false) }) })
	})
}

func reqTag(p *pal, s string, size float32) {
	ui.Text(s).Style(style.FontSize(size), style.TextColor(p.ink2), style.Padding(0, 6), style.Radius(p.r(radiusTag)), style.Background(p.hair2), style.NoShrink(true), style.NoWrap(true))
}

// ---- A request ----

// headerLines are h as lines, by name.
func headerLines(h http.Header) string {
	names := make([]string, 0, len(h))
	for k := range h {
		names = append(names, k)
	}
	sort.Strings(names)
	var b strings.Builder
	for _, k := range names {
		for _, v := range h[k] {
			b.WriteString(k + ": " + v + "\n")
		}
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// bodyText is a body to read, JSON laid out; ok is false for one that is no
// text.
func bodyText(b []byte, whole bool) (s string, ok bool) {
	if !whole { // the cut may be through a letter
		for i := 0; i < utf8.UTFMax && len(b) > 0 && !utf8.Valid(b); i++ {
			b = b[:len(b)-1]
		}
	}
	if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return "", false
	}
	if t := bytes.TrimSpace(b); len(t) > 0 && (t[0] == '{' || t[0] == '[') {
		var out bytes.Buffer
		if json.Indent(&out, t, "", "  ") == nil {
			return out.String(), true
		}
	}
	return string(b), true
}

// reqCurl is e as a curl command.
func reqCurl(d process.Detail) string {
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
	b := "curl -X " + d.Method + " " + quote(d.URL)
	for _, l := range strings.Split(headerLines(d.ReqHeader), "\n") {
		k, _, _ := strings.Cut(l, ":")
		switch strings.ToLower(k) {
		case "", "content-length", "accept-encoding", "connection", "host":
			continue
		}
		b += " \\\n  -H " + quote(l)
	}
	if s, ok := bodyText(d.Req, d.ReqWhole); ok && len(d.Req) > 0 && d.ReqWhole && s != "" {
		b += " \\\n  --data-raw " + quote(string(d.Req))
	}
	return b
}

// reqBody is a request's detail: under its row, or in a phone's sheet.
func (u *UI) reqBody(p *pal, e process.Exchange, phone bool) {
	x := &u.act.reqs
	c := ui.Current()
	size := float32(textBody)
	if phone {
		size = phoneTextNote
	}
	copied := func(s string) {
		c.Clipboard().SetText(s)
		u.toasts.Update(func(m []string) []string { return append(m, i18n.T("已复制", "Copied")) })
	}
	note := func(key, s string, bad bool) {
		col := p.warn
		if bad {
			col = p.signal
		}
		ui.Column().Key(key).Style(style.Padding(space3), style.Radius(p.r(radiusBox)), style.Background(col.Alpha(.07))).Children(func() {
			ui.Text(s).Style(style.FontSize(size), style.LineHeight(leadText), style.TextColor(p.ink2)).Selectable()
		})
	}
	if e.Failed != "" {
		note("req-fail", failSay(e.Failed, e.Error), true)
	}
	if e.Raw && e.Failed == "" {
		note("req-raw", i18n.T("这个连接原样通过，没有解密，所以看不到里面的请求。", "This connection went through as it was, undecrypted, so the requests inside can't be seen."), false)
	}
	switch {
	case e.SkippedStream:
		note("req-skipped", i18n.T("流式内容（SSE）没有固定的结尾，改内容的规则不处理它。", "This is a stream (SSE), which has no fixed end, so rules that change a body leave it as it is."), false)
	case e.Skipped:
		note("req-skipped", i18n.T("内容太大，或者压缩方式读不了，改内容的规则没有动它。", "The body is too big, or packed in a way that can't be read here, so the rules left it as it was."), false)
	}
	rows := [][2]string{{i18n.T("网址", "Address"), e.URL}}
	if e.Sent != "" {
		rows = append(rows, [2]string{i18n.T("实际发到", "Sent to"), e.Sent})
	}
	if len(e.Rules) > 0 {
		rows = append(rows, [2]string{i18n.T("执行的规则", "Rules that ran"), strings.Join(e.Rules, " → ")})
	}
	if !e.Raw {
		line := []string{}
		if e.Proto != "" {
			line = append(line, e.Proto)
		}
		line = append(line, reqTook(e), "↑ "+fmtBytes(e.ReqSize), "↓ "+fmtBytes(e.RespSize))
		rows = append(rows, [2]string{i18n.T("传输", "Transfer"), strings.Join(line, " · ")})
		if s := reqTiming(e); s != "" {
			rows = append(rows, [2]string{i18n.T("用时", "Time"), s})
		}
	}
	ui.Column().Key("facts").Style(style.Gap(6)).Children(func() {
		for _, r := range rows {
			ui.Row().Style(style.Gap(space3), style.Align(style.Start)).Children(func() {
				ui.Text(r[0]).Style(style.FontSize(size-1), style.TextColor(p.mute), style.Width(84), style.NoShrink(true))
				ui.Text(r[1]).Style(style.FontSize(size-1), style.TextColor(p.ink), style.Grow(1), style.Basis(0), style.MinWidth(0)).Selectable()
			})
		}
	})
	if !e.Raw {
		actSeg(p, x.part, []string{i18n.T("请求", "Request"), i18n.T("响应", "Response")}).Key("req-part").Style(style.AlignSelf(style.Start))
		ui.Dynamic(func() {
			v, part := x.detail.Get(), x.part.Get()
			if v.id != e.ID {
				return
			}
			if v.fail != "" {
				ui.Text(v.fail).Style(style.FontSize(size), style.TextColor(p.mute))
				return
			}
			h, b, whole, total := v.d.ReqHeader, v.d.Req, v.d.ReqWhole, v.d.ReqSize
			if part == 1 {
				h, b, whole, total = v.d.RespHeader, v.d.Resp, v.d.RespWhole, v.d.RespSize
			}
			var events []process.Event
			if part == 1 && process.IsStream(h) {
				events = process.Events(b, v.d.Marks)
			}
			u.reqPart(p, h, b, whole, total, events, size, copied)
		})
	}
	detailActions(func() {
		smallBtn(p, i18n.T("复制网址", "Copy the address")).Key("req-copy").OnClick(func() { copied(e.URL) })
		if e.Raw {
			return
		}
		smallBtn(p, i18n.T("复制为 cURL", "Copy as cURL")).Key("req-curl").OnClick(func() {
			if v := x.detail.Peek(); v.id == e.ID {
				copied(reqCurl(v.d))
			}
		})
		smallBtn(p, i18n.T("用它写规则", "Make a rule of it")).Key("req-rule").OnClick(func() {
			url, _, _ := strings.Cut(e.URL, "?")
			if url != e.URL {
				url += "*"
			}
			r := process.Rule{Do: process.DoRespHeader, URL: url, Methods: []string{e.Method}}
			if v := x.detail.Peek(); v.id == e.ID && v.d.RespWhole {
				if s, ok := bodyText(v.d.Resp, true); ok {
					r.Body, r.Type = s, v.d.RespHeader.Get("Content-Type") // for 直接返回内容
				}
			}
			if phone { // one sheet at a time
				x.open.Set(0)
			}
			x.rule.show(r)
		})
	})
}

// reqPart is one side's headers and body, and the events of a stream.
func (u *UI) reqPart(p *pal, h http.Header, b []byte, whole bool, total int64, events []process.Event, size float32, copied func(string)) {
	head := func(s string) {
		ui.Text(s).Style(style.FontSize(textLabel), style.FontWeight(600), style.LetterSpacing(trackLabel), style.TextColor(p.mute))
	}
	block := func(key, s string) {
		ui.ScrollView().Key(key).Style(style.MaxHeight(300), style.Radius(p.r(radiusBox)), style.Background(p.paper2)).Children(func() {
			ui.Text(s).Style(style.Font(actMono), style.FontSize(size-2), style.LineHeight(leadCode), style.TextColor(p.ink2), style.Padding(space2, space3)).Selectable()
		})
	}
	ui.Column().Style(style.Gap(space2)).Children(func() {
		if len(h) > 0 {
			head(i18n.T("Header", "Headers"))
			block("req-headers", headerLines(h))
		}
		if total == 0 && len(b) == 0 {
			ui.Text(i18n.T("没有内容", "No body")).Style(style.FontSize(size), style.TextColor(p.faint))
			return
		}
		s, ok := bodyText(b, whole)
		ui.Row().Style(style.Gap(space3), style.Align(style.Center)).Children(func() {
			head(i18n.T("内容", "Body"))
			if ok {
				link(p, i18n.T("复制", "Copy"), func() { copied(s) }).Key("req-copy-body")
			}
		})
		if len(events) > 0 {
			actSeg(p, u.act.reqs.raw, []string{i18n.T("事件", "Events"), i18n.T("原文", "As text")}).Key("req-raw-text").Style(style.AlignSelf(style.Start))
		}
		asEvents := len(events) > 0 && u.act.reqs.raw.Get() == 0
		switch {
		case asEvents:
			u.reqEventList(p, events, size)
		case !ok:
			ui.Text(fmt.Sprintf(i18n.T("不是文字，共 %s", "Not text, %s"), fmtBytes(total))).Style(style.FontSize(size), style.TextColor(p.mute))
			return
		case len(s) > reqShown:
			cut := s[:reqShown]
			for !utf8.ValidString(cut) {
				cut = cut[:len(cut)-1]
			}
			block("req-text", cut)
		default:
			block("req-text", s)
		}
		switch {
		case !whole:
			ui.Text(fmt.Sprintf(i18n.T("只留了开头的 %s，一共 %s", "Only the first %s of %s is kept"), fmtBytes(int64(len(b))), fmtBytes(total))).Style(style.FontSize(textLabel), style.TextColor(p.mute))
		case !asEvents && len(s) > reqShown:
			ui.Text(fmt.Sprintf(i18n.T("这里只显示开头的 %s，复制会带上全部", "Only the first %s shows here; copying takes it all"), fmtBytes(reqShown))).Style(style.FontSize(textLabel), style.TextColor(p.mute))
		}
	})
}

// reqEventList is a stream's events, the first first, each with when it came.
func (u *UI) reqEventList(p *pal, events []process.Event, size float32) {
	ui.ScrollView().Key("req-events").Style(style.MaxHeight(300), style.Radius(p.r(radiusBox)), style.Background(p.paper2)).Children(func() {
		ui.Column().Style(style.Padding(space2, space3), style.Gap(space2)).Children(func() {
			for i, e := range events[:min(len(events), reqEvents)] {
				ui.Row().Key(i).Style(style.Gap(space3), style.Align(style.Start)).Children(func() {
					at := ""
					if e.Millis > 0 {
						at = reqMillis(e.Millis)
					}
					ui.Text(at).Style(style.Font(actMono), style.FontSize(size-2), style.LineHeight(leadCode), style.TextColor(p.mute), style.Width(64), style.NoShrink(true))
					ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
						if e.Name != "message" {
							ui.Text(e.Name).Style(style.FontSize(size-2), style.FontWeight(600), style.TextColor(p.ink2)).Selectable()
						}
						ui.Text(startOf(e.Data, reqEventShown)).Style(style.Font(actMono), style.FontSize(size-2), style.LineHeight(leadCode), style.TextColor(p.ink2)).Selectable()
					})
				})
			}
		})
	})
	if len(events) > reqEvents {
		ui.Text(fmt.Sprintf(i18n.T("共 %d 个事件，这里显示前 %d 个，复制会带上全部", "%d events; the first %d show here, and copying takes them all"), len(events), reqEvents)).Style(style.FontSize(textLabel), style.TextColor(p.mute))
	}
}

// startOf is s, or its first n bytes or so with a … after them.
func startOf(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}

// ---- On a phone ----

func (u *UI) actPhoneReqList(p *pal) {
	x := &u.act.reqs
	list := ui.NewMemoFunc(u.reqsShown, sameReqs)
	// Above the list, which takes the room down to the bars, and under them.
	ui.Show(func() bool { return len(list.Get()) == 0 }, func() {
		ui.Text(u.reqEmpty).Key("req-empty").Style(style.FontSize(phoneTextMeta), style.TextColor(p.mute), style.Padding(40, actPhonePad), style.TextAlign(style.Center), style.Width(style.Fill))
	})
	ui.List(list, func(e process.Exchange) int64 { return e.ID }, func(e process.Exchange, _ ui.ListRow) {
		status, col := reqStatus(p, e)
		row := tableRowRule(ui.ButtonBase().Key(e.ID).Style(style.Direction(style.Vertical), style.Align(style.Stretch), style.Gap(3), style.Padding(tableRowYTouch, 0), style.MinHeight(phoneTap)), p).
			Label(strings.TrimSpace(e.Method + " " + e.URL + " " + status)).OnClick(func() { x.open.Set(e.ID) })
		tableRowOpenTouch(row, p, false)
		row.Children(func() {
			ui.Row().Style(style.Gap(space2), style.Align(style.Center)).Children(func() {
				ui.Text(status).Style(style.FontSize(phoneTextLabel), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(col), style.NoWrap(true))
				ui.Text(e.Method).Style(style.Font(actMono), style.FontSize(phoneTextLabel), style.TextColor(p.ink2), style.NoWrap(true))
				if tag := reqTouched(e); tag != "" {
					reqTag(p, tag, phoneTextLabel)
				}
				ui.Spacer()
				ui.Text(fmtBytes(e.RespSize)+" · "+reqTook(e)).Style(style.FontSize(phoneTextLabel), style.FontFeatures("tnum"), style.TextColor(p.mute), style.NoWrap(true))
			})
			ui.RichText(func() {
				ui.Text(e.Host()).Style(style.FontSize(phoneTextMeta), style.FontWeight(600), style.TextColor(p.ink))
				ui.Text(reqPath(e)).Style(style.FontSize(phoneTextMeta), style.TextColor(p.ink2))
			}).Style(style.MaxLines(2), style.Ellipsis("…"))
		})
	}).Style(style.Grow(1), u.underTabs("activity", actPhonePad, 16)).Key("prequests")
}

func (u *UI) actPhoneReqSheet(p *pal) {
	x := &u.act.reqs
	shown := ui.NewMemoFunc(func() process.Exchange {
		if e, ok := reqByID(x.list.Get(), x.open.Get()); ok {
			return e
		}
		return x.shown
	}, func(a, b process.Exchange) bool { return sameReqs([]process.Exchange{a}, []process.Exchange{b}) })
	ui.Watch(func() bool { _, ok := reqByID(x.list.Get(), x.open.Get()); return ok }, func(on, _ bool) {
		if on {
			x.shown = shown.Peek()
		}
		x.sheet.Set(on)
	})
	ui.Watch(x.sheet.Get, func(on, _ bool) {
		if !on {
			x.open.Set(0)
		}
	})
	title := func() string { e := shown.Get(); return e.Host() }
	sub := func() string {
		e := shown.Get()
		if e.ID == 0 {
			return ""
		}
		s, _ := reqStatus(p, e)
		return strings.TrimSpace(e.Method + " · " + s + " · " + e.Start.Local().Format("15:04:05"))
	}
	actSheet(p, x.sheet, title, sub, func() {
		ui.DynamicOn(func() int64 { return shown.Get().ID }, func(id int64) {
			if id == 0 {
				return
			}
			ui.Dynamic(func() {
				e := shown.Get()
				ui.Column().Key("req").Style(style.Gap(space3), style.Padding(4, actPhonePad, 16, actPhonePad)).Children(func() { u.reqBody(p, e, true) })
			})
		})
	})
	u.ruleEditor(p, &x.rule, func(fn func(*settings.Settings)) { u.setOpt(fn) })
}
