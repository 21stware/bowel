package main

// 活动: three sources side by side, each a word of the page's head —
// 连接, every connection Bowel carries; 日志, the core's log; and 设备, who
// uses the gateway, where there can be one. The connections have a filter
// (ui_activity_filter.go), the result's title with its 断开, and a
// virtualized table whose rows open into their detail. While the page
// shows and is not paused, a poller fetches the connections and the log
// once a second and applies them on the main thread.
//
// Design: prototype/activity.html; docs/product-ia.md §5.1.

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
)

const (
	actMaxLogs = 2000
	actArmFor  = 3 * time.Second
	actMono    = "SF Mono, Menlo, monospace"
)

// Statuses in the order of the status control; the zero value is active.
var actStatuses = []string{"active", "closed", "failed", "blocked", "all"}

// Log levels in the order of the level control; the zero value is all.
var actLevels = []struct{ id, zh, en, tag string }{
	{"", "全部", "All", ""}, {"debug", "调试", "Debug", "DBG"}, {"info", "信息", "Info", "INFO"}, {"warning", "警告", "Warning", "WARN"}, {"error", "错误", "Error", "ERR"},
}

type activityUI struct {
	logTab bool // the logs tab, else connections
	devTab bool // the devices tab: who uses the gateway

	// Devices: the query, the filter (all, online, offline) and the one
	// whose comings and goings show.
	devQ     string
	devSt    int
	devOpen  string
	devConds []actCond

	// Connections: the words typed in the filter, its conditions, and
	// the status they are seen in.
	q      string
	conds  []actCond
	status int    // index in actStatuses
	sort   string // rate, down, up, dur, app, host, rule or exit ("" is rate)
	asc    bool
	open   string // the connection whose detail shows

	// 断开筛选结果 waits for a second click: when it was armed, and for
	// which filter.
	armedAt  time.Time
	armedSig string

	// The filter's popover: whether it shows, the field it is about ("" is
	// the list of fields), whether it hangs from that field's chip (else
	// from ＋ 筛选), the search among the values, and 不是 for a condition
	// not made yet.
	pop      bool
	popField string
	popPill  bool
	popQ     string
	popNeg   bool
	sugOpen  bool // the bar's suggestions showed last frame

	// Logs. errSeen is the last line seen on the logs: the errors after it
	// are new, and the head says so.
	level    int // index in actLevels
	logQ     string
	logConds []actCond
	errSeen  int64

	paused bool

	// The phone's layout (ui_activity_phone.go): whether the page is at a
	// phone's width this frame, and its sheets: a connection's detail (open
	// names it), a line of the log (logOpen names it), the sort, the
	// address tester.
	phone               bool
	connSheet, logSheet bool
	testSheet           bool
	// searching says the dock's search has the focus; qGen is bumped by
	// its 取消, to drop it.
	searching bool
	qGen      int
	logOpen   int64
	// What the sheets showed last, which they keep showing as they go away.
	shownConn Conn
	shownLog  LogLine

	// Data, written only on the main thread.
	conns   []Conn
	logs    []LogLine
	lastSeq int64
	polling bool

	list, logList ui.ListState

	// rows is actFiltered's last answer, and what it was for: a frame
	// asks for it more than once, and each frame after it until the
	// connections or the filters change.
	rows     []Conn
	rowsOf   []Conn
	rowsKey  string
	rowsSort string // the filters and the order rows were sorted by
	// hold keeps the rows' order while the pointer is over them or one
	// is open (holdOrder): a table sorted by rate would otherwise move a
	// row away from under the click about to land on it.
	hold bool

	// counts is actCounts' last answer, as rows is actFiltered's.
	counts    map[string]int
	countsOf  []Conn
	countsKey string
}

// filterApp opens the page on one app's connections.
func (a *activityUI) filterApp(app string) { a.showConnsOf("app", app) }

// showLogs opens the page on its logs.
func (a *activityUI) showLogs() { a.logTab, a.devTab = true, false }

// showDevices opens the page on the devices that use the gateway.
func (a *activityUI) showDevices() { a.logTab, a.devTab = false, true }

// ---- Data ----

// apply takes a fetch: the connections as they are, and the log lines
// after the last one seen.
func (a *activityUI) apply(conns []Conn, logs []LogLine) {
	a.conns = conns
	for _, l := range logs {
		if l.Seq > a.lastSeq {
			a.logs = append(a.logs, l)
			a.lastSeq = l.Seq
		}
	}
	if n := len(a.logs) - actMaxLogs; n > 0 {
		a.logs = slices.Delete(a.logs, 0, n)
	}
}

// poll starts the poller unless one runs: while the page shows, the
// window is visible and the page is not paused, it fetches the
// connections and the new log lines once a second.
func (a *activityUI) poll(u *UI) {
	if a.polling || a.paused || u.app == nil || u.win == nil {
		return
	}
	a.polling = true
	win := u.win
	go a.pollWith(func(after int64) ([]Conn, []LogLine) { return u.app.connections(), u.app.logs(after) },
		func(fn func()) { win.Update(fn) },
		func() bool { return u.page == "activity" && !a.paused && win.IsVisible() },
		time.Second)
}

// pollWith is the poller's loop: fetch off the main thread, then on it
// (through update) apply what came if the page still wants it, or stop.
func (a *activityUI) pollWith(fetch func(after int64) ([]Conn, []LogLine), update func(func()), wanted func() bool, every time.Duration) {
	after := int64(-1) // read on the main thread before the first fetch
	for {
		if after < 0 {
			ch := make(chan int64, 1)
			update(func() { ch <- a.lastSeq })
			after = <-ch
		}
		conns, logs := fetch(after)
		if len(logs) > 0 {
			after = max(after, logs[len(logs)-1].Seq)
		}
		more := make(chan bool, 1)
		update(func() {
			if !wanted() {
				a.polling = false
				more <- false
				return
			}
			a.apply(conns, logs)
			more <- true
		})
		if !<-more {
			return
		}
		time.Sleep(every)
	}
}

// close marks connections closed at once and asks the core to close them.
func (a *activityUI) close(u *UI, ids []string) {
	if len(ids) == 0 {
		return
	}
	now := time.Now()
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	for i := range a.conns {
		if set[a.conns[i].ID] && a.conns[i].Status == "active" {
			a.conns[i].Status, a.conns[i].End, a.conns[i].DownRate, a.conns[i].UpRate = "closed", now, 0, 0
		}
	}
	a.rowsKey, a.countsKey = "", "" // changed in place
	if u.app != nil {
		u.do(func() error { return u.app.closeConns(ids) })
	}
}

// ---- Querying ----

func (a *activityUI) statusID() string { return actStatuses[min(max(a.status, 0), len(actStatuses)-1)] }

func (a *activityUI) count(status string) int {
	n := 0
	for _, c := range a.conns {
		if status == "all" || c.Status == status {
			n++
		}
	}
	return n
}

// actNode is the name a connection's exit goes by, 直连 when direct.
func actNode(c Conn) string {
	if c.Node == "" {
		return i18n.T("直连", "Direct")
	}
	return c.Node
}

// actMatch says whether a connection matches the query: words of the form
// app:, route: (id or name), node:, host:, src: (a device's name or
// address, or 本机) or net: match that field, others any.
func (u *UI) actMatch(c Conn, q string, devs map[string]string) bool {
	if strings.TrimSpace(q) == "" {
		return true
	}
	rname := strings.ToLower(u.route(c.Route).Name)
	node := strings.ToLower(actNode(c))
	host := strings.ToLower(c.Host)
	dev, isDev := devs[c.Source]
	src := strings.ToLower(dev + " " + c.Source)
	if !isDev {
		src = strings.ToLower(i18n.T("本机", "This computer") + " local")
	}
	for _, t := range strings.Fields(strings.ToLower(q)) {
		k, v, ok := strings.Cut(t, ":")
		if !ok {
			k, v = "", t
		}
		var hit bool
		switch k {
		case "app":
			hit = strings.Contains(strings.ToLower(c.App), v)
		case "route":
			hit = strings.Contains(rname, v) || strings.Contains(strings.ToLower(c.Route), v)
		case "node":
			hit = strings.Contains(node, v)
		case "host":
			hit = strings.Contains(host, v)
		case "src", "dev":
			hit = strings.Contains(src, v)
		case "net":
			hit = strings.EqualFold(c.Network, v)
		default:
			hay := strings.ToLower(strings.Join([]string{c.App, c.Host, c.IP, c.Rule, c.Payload, rname, node, dev}, " "))
			hit = strings.Contains(hay, t)
		}
		if !hit {
			return false
		}
	}
	return true
}

// actFiltered is the connections the query and the filters keep, sorted.
func (u *UI) actFiltered() []Conn {
	a := &u.act
	now := uiNow()
	sorted := a.sig() + "\x00" + a.sort + "\x00" + strconv.FormatBool(a.asc)
	key := sorted + "\x00" + strconv.FormatBool(a.hold)
	if a.sort == "dur" { // the order of the live ones changes with time
		key += "\x00" + strconv.FormatInt(now.Unix(), 10)
	}
	if key == a.rowsKey && sameSlice(a.conns, a.rowsOf) {
		return a.rows
	}
	rows := u.actFilter(now)
	if a.hold && sorted == a.rowsSort {
		// Only the numbers changed: the rows stay where they are, new
		// ones under them, until the pointer leaves.
		rows = holdOrder(rows, a.rows, func(c Conn) string { return c.ID })
	}
	a.rows, a.rowsOf, a.rowsKey, a.rowsSort = rows, a.conns, key, sorted
	return a.rows
}

// sameSlice says whether a and b are the same slice, not equal ones.
func sameSlice[T any](a, b []T) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

func (u *UI) actFilter(now time.Time) []Conn {
	a := &u.act
	st := a.statusID()
	devs := u.actDevNames()
	var out []Conn
	for _, c := range a.conns {
		switch {
		case st != "all" && c.Status != st:
		case !a.condsMatch(c, devs):
		case !u.actMatch(c, a.q, devs):
		default:
			out = append(out, c)
		}
	}
	if words := u.actWords(a.sort, devs); words != nil {
		// What a column of words shows, without case; a row that shows
		// nothing there goes last either way.
		w := make(map[string]string, len(out))
		for _, c := range out {
			w[c.ID] = strings.ToLower(words(c))
		}
		sort.SliceStable(out, func(i, j int) bool {
			wi, wj := w[out[i].ID], w[out[j].ID]
			switch {
			case (wi == "") != (wj == ""):
				return wj == ""
			case wi != wj:
				return wi < wj == a.asc
			}
			return out[i].Start.After(out[j].Start) // newest first among equals
		})
		return out
	}
	key := func(c Conn) float64 {
		switch a.sort {
		case "down":
			return float64(c.Down)
		case "up":
			return float64(c.Up)
		case "dur":
			return float64(actDuration(c, now))
		}
		return float64(c.DownRate + c.UpRate)
	}
	sort.SliceStable(out, func(i, j int) bool {
		ki, kj := key(out[i]), key(out[j])
		if ki != kj {
			return ki < kj == a.asc
		}
		return out[i].Start.After(out[j].Start) // newest first among equals
	})
	return out
}

// actWords is the text a column of words sorts its rows by, as the row
// shows it, or nil for a column of numbers.
func (u *UI) actWords(key string, devs map[string]string) func(Conn) string {
	switch key {
	case "app":
		return func(c Conn) string { return actSource(c, devs) }
	case "host":
		return actTarget
	case "rule":
		return u.actRuleWord
	case "exit":
		return func(c Conn) string { return u.actRouteName(c) + " · " + actNode(c) }
	}
	return nil
}

// sig names the filter, so an armed 断开 disarms when it changes.
func (a *activityUI) sig() string {
	return strings.Join([]string{a.q, a.statusID(), a.condsSig()}, "\x00")
}

// actSource is who opened a connection: the device through the gateway,
// or the app on this computer.
func actSource(c Conn, devs map[string]string) string {
	if d, ok := devs[c.Source]; ok {
		return d
	}
	return c.App
}

func actDuration(c Conn, now time.Time) time.Duration {
	if c.Start.IsZero() {
		return 0
	}
	end := now
	if !c.End.IsZero() {
		end = c.End
	}
	return max(0, end.Sub(c.Start))
}

func actFmtDur(d time.Duration) string {
	s := int(d.Seconds())
	switch {
	case s < 60:
		return fmt.Sprintf("%ds", s)
	case s < 3600:
		return fmt.Sprintf("%dm %02ds", s/60, s%60)
	case s < 86400:
		return fmt.Sprintf("%dh %02dm", s/3600, s/60%60)
	}
	return fmt.Sprintf("%dd %dh", s/86400, s/3600%24)
}

func actTarget(c Conn) string {
	h := c.Host
	if h == "" {
		h = c.IP
	}
	return fmt.Sprintf("%s:%d", h, c.Port)
}

// actShortErr is the last part of an error, as "i/o timeout" of
// "dial tcp 1.2.3.4:443: i/o timeout", for a row; the detail has it all.
func actShortErr(e string) string {
	if e == "" {
		return i18n.T("连接失败", "Connection failed")
	}
	if i := strings.LastIndex(e, ": "); i >= 0 && i+2 < len(e) {
		return e[i+2:]
	}
	return e
}

func actRule(c Conn) string {
	if c.Payload == "" {
		return c.Rule
	}
	return c.Rule + "(" + c.Payload + ")"
}

// actRuleWord is actRule with a rule set under the name people gave it.
func (u *UI) actRuleWord(c Conn) string {
	return ruleWord(c, u.shownSettings().Routing.Services)
}

// ruleWord is actRule with a rule set of services under the name people
// gave it.
func ruleWord(c Conn, services []routes.ServiceConf) string {
	if c.Rule == "RuleSet" {
		for _, s := range services {
			if s.Source != "" && c.Payload == routes.RuleSetProvider(s.ID) {
				return c.Rule + "(" + s.Name + ")"
			}
		}
	}
	return actRule(c)
}

func (u *UI) actRouteName(c Conn) string {
	if n := u.route(c.Route).Name; n != "" {
		return n
	}
	if c.Route != "" {
		return c.Route
	}
	return i18n.T("未知路由", "Unknown route")
}

// ---- The page ----

func (u *UI) activityPage(c *ui.Context, p *pal) {
	a := &u.act
	a.poll(u)
	if a.logTab {
		a.errSeen = a.lastSeq // the errors on the screen are seen
	}
	if a.phone = onPhone(c); a.phone {
		u.actPhonePage(c, p) // ui_activity_phone.go
		return
	}
	// Escape closes an open connection's detail; with none open it puts
	// the window away (view). An open popover of the filter closes first.
	if a.open != "" && !a.pop {
		c.OnWindowShortcut(0, ui.KeyEscape, func() { a.open = "" })
	}
	ui.Column(c).Fill().Children(func() {
		u.actHead(c, p)
		if u.tick.AppsUnknown {
			ui.Text(c, appsUnknownNote()).FontSize(12).TextColor(p.signal).Padding(10, 26, 0, 26)
		}
		if a.devTab {
			u.actDevBar(c, p)
			u.actDevList(c, p)
		} else if a.logTab {
			u.actLogBar(c, p)
			u.actLogList(c, p)
		} else {
			u.actFilterBar(c, p)
			u.actTable(c, p)
		}
	})
}

// actNewErrors is how many error lines came since the logs were last on
// the screen.
func (a *activityUI) newErrors() int {
	n := 0
	for i := len(a.logs) - 1; i >= 0 && a.logs[i].Seq > a.errSeen; i-- {
		if actLevel(a.logs[i].Level) == "error" {
			n++
		}
	}
	return n
}

// showErrors opens the logs on their errors.
func (a *activityUI) showErrors() {
	a.logTab, a.devTab, a.logQ, a.logConds = true, false, "", nil
	a.level = slices.IndexFunc(actLevels, func(l struct{ id, zh, en, tag string }) bool { return l.id == "error" })
}

// actHead is the page's head: the three sources, each a word, side by
// side; and on the right the traffic, the errors not yet seen, and 实时.
func (u *UI) actHead(c *ui.Context, p *pal) {
	a := &u.act
	on := 0
	for _, d := range u.snap.Devices {
		if d.Online {
			on++
		}
	}
	type lens struct {
		key, label, count string
		logs, devs        bool
	}
	lenses := []lens{{"conns", i18n.T("连接", "Connections"), "", false, false}, {"corelog", i18n.T("日志", "Log"), "", true, false}}
	// 设备 comes and goes with the gateway: last, so the others hold still.
	if gatewaySupported() {
		lenses = append(lenses, lens{"devices", i18n.T("设备", "Devices"), fmt.Sprintf("%d / %d", on, len(u.snap.Devices)), false, true})
	}
	ui.Row(c).Gap(28).Padding(14, 26, 0, 26).AlignItems(ui.End).BorderWidth(0, 0, 1, 0).BorderColor(p.hair).Children(func() {
		for _, l := range lenses {
			sel := a.logTab == l.logs && a.devTab == l.devs
			b := ui.ButtonBase(c.Key(l.key)).Row().Gap(8).AlignItems(ui.Baseline).Padding(0, 0, 10, 0).Margin(0, 0, -1, 0).
				BorderWidth(0, 0, 3, 0).BorderColor(ui.Color{}).Label(l.label).OnClick(func() { a.logTab, a.devTab, a.pop = l.logs, l.devs, false })
			col := p.mute
			switch {
			case sel:
				b.BorderColor(p.ink)
				col = p.ink
			case b.Hovered():
				col = p.ink2
			}
			b.Children(func() {
				dispIn(ui.Text(c, l.label), p, col).FontSize(24).FontWeight(700).LetterSpacing(-.3).TextColor(col).NoWrap()
				if l.count != "" {
					ui.Text(c, l.count).FontSize(12.5).FontWeight(600).FontFeatures("tnum").TextColor(p.mute).NoWrap()
				}
			})
		}
		ui.Spacer(c)
		ui.Row(c).Gap(14).Padding(0, 0, 12, 0).AlignItems(ui.Center).Shrink(1).MinWidth(0).Children(func() {
			if a.devTab {
				ui.Text(c, fmt.Sprintf(i18n.T("%d 台设备在线", "%d devices online"), on)).FontSize(12).FontWeight(600).TextColor(p.ink2).NoWrap().Shrink(0)
			}
			sub := fmt.Sprintf(i18n.T("↓ %s · ↑ %s · 今日 %s", "↓ %s · ↑ %s · Today %s"), fmtRate(u.tick.Down), fmtRate(u.tick.Up), fmtBytes(u.tick.TodayDown+u.tick.TodayUp))
			ui.Text(c, sub).FontSize(11.5).FontFeatures("tnum").TextColor(p.faint).SingleLine().Shrink(1).MinWidth(0).Ellipsis("…")
			if n := a.newErrors(); n > 0 && !a.logTab {
				label := fmt.Sprintf(i18n.T("%d 条错误日志", "%d error logs"), n)
				e := ui.ButtonBase(c.Key("errors")).Row().Gap(6).AlignItems(ui.Center).Shrink(0).Label(label).
					Tooltip(i18n.T("打开日志，只看错误", "Open the log, errors only")).OnClick(a.showErrors)
				e.Children(func() {
					ui.Box(c).Size(6, 6).Radius(p.r(3)).Background(p.signal)
					ui.Text(c, label).FontSize(12).FontWeight(600).Underline().TextColor(p.signal).NoWrap()
				})
			}
			u.actLive(c, p)
		})
	})
}

// actLive is the 实时 / 已暂停 mark and the button that toggles it.
func (u *UI) actLive(c *ui.Context, p *pal) {
	a := &u.act
	// Neither gives way: the traffic beside them does, cut short (a
	// window as narrow as a phone on its side).
	ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
		col, label := p.good, i18n.T("实时", "Live")
		if a.paused {
			col, label = p.faint, i18n.T("已暂停", "Paused")
		}
		ui.Box(c).Size(7, 7).Radius(p.r(4)).Background(col)
		ui.Text(c, label).FontSize(12).TextColor(p.ink2).NoWrap()
	})
	label := i18n.T("❙❙ 暂停", "❙❙ Pause")
	if a.paused {
		label = i18n.T("▶ 继续", "▶ Resume")
	}
	btn(c.Key("pause"), p, label).Shrink(0).OnClick(func() { a.paused = !a.paused })
}

// actSeg is the prototype's .seg: a track of labels, the one chosen raised.
func actSeg(c *ui.Context, p *pal, sel *int, labels []string) ui.Element {
	seg := ui.SegmentedBase(c, sel, len(labels))
	seg.Track.Padding(2).Radius(p.r(8)).Background(p.hair2).Gap(0).Children(func() {
		for i, l := range labels {
			s := seg.Segment(i).Padding(3, 11).Radius(p.r(6))
			col, w := p.ink2, 500
			if i == *sel {
				if !p.brackets() {
					s.Background(p.card).Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, .12))
				}
				col, w = p.ink, 600
			}
			picked(s, p, i == *sel)
			s.Children(func() { p.word(c, l).FontSize(12).FontWeight(w).TextColor(col).NoWrap() })
		}
	})
	return seg.Track
}

// actSelectMaxHeight is the most a value list's options take before they
// scroll: it opens near the top of a window at least 660 tall.
const actSelectMaxHeight = 320

// ---- The table ----

type actCol struct {
	zh, en string  // the title
	sort   string  // the sort key, "" when not sortable
	w      float32 // a fixed width, or 0 to share by grow
	grow   float32
	min    float32
	end    bool // numbers: aligned right, and sorted largest first
}

// The columns that grow keep a least width small enough that every
// column fits beside a tablet's rail, 880 wide (a 960 dp screen): cut,
// their words show whole as a tooltip.
var actCols = []actCol{
	{w: 12},
	{zh: "应用", en: "App", sort: "app", w: 72}, // 来源 where there is a gateway: actColTitle
	{zh: "目标", en: "Target", sort: "host", grow: 1.45, min: 120},
	{zh: "协议", en: "Net", w: 36},
	{zh: "命中规则", en: "Rule", sort: "rule", grow: 1.2, min: 80},
	{zh: "路由 · 出口", en: "Route · Exit", sort: "exit", grow: 1.2, min: 110},
	{zh: "速率", en: "Rate", sort: "rate", w: 76, end: true},
	{zh: "下载", en: "Down", sort: "down", w: 66, end: true},
	{zh: "上传", en: "Up", sort: "up", w: 66, end: true},
	{zh: "时长", en: "Time", sort: "dur", w: 60, end: true},
	{w: 18},
}

const actGap, actPadX = 10, 4

// actRowWidth is the least width of a row: narrower, the table scrolls sideways.
func actRowWidth() float32 {
	w := float32(2*actPadX + actGap*(len(actCols)-1))
	for _, col := range actCols {
		w += col.w + col.min
	}
	return w
}

// actCell sizes an element as column i.
func actCell(e ui.Element, i int) ui.Element {
	col := actCols[i]
	if col.w > 0 {
		return e.Width(col.w).Shrink(0)
	}
	return e.Grow(col.grow).Basis(0).MinWidth(col.min)
}

func actClip(e ui.Element) ui.Element { return e.MaxLines(1).Ellipsis("…") }

// actColTitle is a column's title: the apps' column is 来源 where devices
// can come through the gateway, for it names them too.
func actColTitle(col actCol) string {
	if col.sort == "app" && gatewaySupported() {
		return i18n.T("来源", "Source")
	}
	return i18n.T(col.zh, col.en)
}

func (u *UI) actTable(c *ui.Context, p *pal) {
	a := &u.act
	rows := u.actFiltered()
	if !u.snap.Takeover.On && len(a.conns) > 0 {
		ui.Row(c).Gap(10).Padding(8, 26).Background(p.hair2).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(7, 7).Radius(p.r(4)).Background(p.faint)
			ui.Text(c, i18n.T("Bowel 现在没有接管流量，只有代理指向 Bowel 端口的应用会出现在这里。", "Bowel is not taking over traffic; only apps pointed at its port show up here.")).FontSize(12).TextColor(p.ink2).Grow(1)
			btn(c, p, u.homeTab("去主控开启 →", "Turn on in Control →", "去代理开启 →", "Turn on in Proxy →")).OnClick(func() { u.page = "home" })
		})
	}
	head := tableHeadRule(ui.Row(c).Gap(actGap).Margin(0, 26).Padding(tableHeadTop, actPadX, tableHeadBottom, actPadX).AlignItems(ui.Center).ClipX(), p)
	head.Children(func() {
		for i, col := range actCols {
			if col.sort == "" {
				actCell(tableHeadText(c, p, actColTitle(col), p.mute).Ellipsis("…"), i)
				continue
			}
			key := col.sort
			on := a.sort == key || a.sort == "" && key == "rate"
			// Words sort A to Z first, numbers largest first.
			words := !col.end
			actCell(tableSortHead(c, p, "sort:"+key, actColTitle(col), on, a.asc, words, col.end, func() {
				if on {
					a.asc = !a.asc
				} else {
					a.sort, a.asc = key, words
				}
			}), i)
		}
	})
	a.list.Key = func(i int) any { return rows[i].ID }
	a.list.KeepOffset = true
	// Sorted again as the numbers change, rows glide to their places
	// rather than jump; under the pointer they hold still (hold).
	a.list.MoveAnimation = &motion
	devs := u.actDevNames()
	list := ui.List(c.Key("conns"), &a.list, len(rows), func(i int) { u.actRow(c, p, i, rows[i], devs) }).
		Grow(1).Padding(0, 26, 16, 26).RowWidth(actRowWidth())
	if hold := len(rows) > 0 && (list.Hovered() || a.open != ""); hold != a.hold {
		// Let go, the rows sort again in the next frame.
		a.hold = hold
		c.Invalidate()
	}
	list.Children(func() {
		if len(rows) > 0 {
			return
		}
		ui.Column(c).Padding(48, 0).Gap(6).AlignItems(ui.Center).Children(func() {
			if !u.snap.Takeover.On && len(a.conns) == 0 {
				// Only when nothing was observed: a connection the first fetch
				// has yet to list, or traffic a moment ago, went through bowel.
				head := i18n.T("流量现在不经过 Bowel", "Traffic isn’t going through Bowel")
				if u.trafficSeen() {
					head = i18n.T("现在没有经过 Bowel 的连接", "No connections through Bowel right now")
				}
				ui.Text(c, head).FontSize(17).FontWeight(700).TextColor(p.ink2)
				ui.Text(c, i18n.T("开启接管后，经过 Bowel 的连接会显示在这里。", "Turn on Takeover, and connections through Bowel show up here.")).FontSize(12.5).TextColor(p.mute)
				btn(c, p, u.homeTab("去主控开启 →", "Turn on in Control →", "去代理开启 →", "Turn on in Proxy →")).Margin(10, 0, 0, 0).OnClick(func() { u.page = "home" })
				return
			}
			ui.Text(c, i18n.T("没有符合条件的连接", "No matching connections")).FontSize(12.5).TextColor(p.mute)
		})
	})
	head.ScrollWith(list)
}

func (u *UI) actRow(c *ui.Context, p *pal, i int, cn Conn, devs map[string]string) {
	a := &u.act
	open := a.open == cn.ID
	id := cn.ID
	ui.Column(c.Key(id)).Children(func() {
		row := tableRowRule(ui.ButtonBase(c.Key("row")).Row().Gap(actGap).Padding(tableRowY, actPadX).AlignItems(ui.Center), p).
			Label(cn.App + " " + actTarget(cn)).Cursor(ui.CursorPointer)
		tableRowOpen(row, p, open)
		row.OnClick(func() {
			if a.open == id {
				a.open = ""
			} else {
				// Its detail opens under it: a row near the bottom brings
				// the detail into view rather than open it off the edge.
				a.open = id
				a.list.ScrollIntoView(i)
			}
		})
		ink, ink2 := p.ink, p.ink2
		if cn.Status != "active" {
			ink, ink2 = p.ink2, p.mute
		}
		row.Children(func() {
			dot := p.good
			switch cn.Status {
			case "closed":
				dot = p.faint
			case "failed":
				dot = p.signal
			case "blocked":
				dot = p.warn
			}
			actCell(ui.Row(c), 0).Children(func() { ui.Box(c).Size(7, 7).Radius(p.r(4)).Background(dot) })
			if d, ok := devs[cn.Source]; ok {
				// A device through the gateway: its name, marked as one.
				actCell(ui.Row(c).Gap(5).AlignItems(ui.Center), 1).Children(func() {
					ui.Text(c, "LAN").FontSize(8.5).FontWeight(700).LetterSpacing(.4).TextColor(p.mute).Padding(1, 3).Radius(p.r(3)).Border(1, p.hair).Shrink(0)
					cellClip(ui.Text(c, d).FontSize(12).TextColor(ink2), d).Shrink(1).MinWidth(0)
				})
			} else {
				actCell(cellClip(ui.Text(c, cn.App).FontSize(12).TextColor(ink2), cn.App), 1)
			}
			host := cn.Host
			if host == "" {
				host = cn.IP
			}
			hostPort := fmt.Sprintf(":%d", cn.Port)
			actCell(cellClip(ui.RichText(c, ui.Span{Text: host, Size: 12, Weight: 600, Color: ink}, ui.Span{Text: hostPort, Size: 11, Color: p.mute}), host+hostPort), 2)
			actCell(ui.Text(c, strings.ToUpper(cn.Network)).FontSize(11.5).TextColor(p.mute).NoWrap(), 3)
			rule := u.actRuleWord(cn)
			actCell(cellClip(ui.Text(c, rule).FontSize(11.5).TextColor(p.mute), rule), 4)
			actCell(ui.Row(c).Gap(6).AlignItems(ui.Center), 5).Children(func() {
				swatch(c, p.routeColor(cn.Route), 8).Shrink(0)
				spans := []ui.Span{{Text: u.actRouteName(cn), Size: 12, Color: ink2}}
				if cn.Status == "failed" {
					msg := actShortErr(cn.Error)
					if cn.Node != "" {
						msg = cn.Node + " " + msg
					}
					spans = append(spans, ui.Span{Text: " · " + msg, Size: 12, Color: p.signal})
				} else if cn.Node != "" || !u.route(cn.Route).Direct {
					spans = append(spans, ui.Span{Text: " · " + actNode(cn), Size: 12, Color: ink2})
				}
				var whole string
				for _, sp := range spans {
					whole += sp.Text
				}
				cellClip(ui.RichText(c, spans...), whole).Grow(1).Shrink(1).MinWidth(0)
			})
			rate := "—"
			if cn.Status == "active" {
				rate = fmtRate(cn.DownRate + cn.UpRate)
			}
			num := func(i int, s string, col ui.Color) {
				actCell(cellNum(c, s, 12, col), i)
			}
			num(6, rate, ink)
			if (cn.Status == "failed" || cn.Status == "blocked") && cn.Down == 0 && cn.Up == 0 {
				num(7, "—", p.mute)
				num(8, "—", p.mute)
			} else {
				num(7, fmtBytes(cn.Down), ink)
				num(8, fmtBytes(cn.Up), p.mute)
			}
			if cn.Status == "failed" && p.console {
				actCell(ui.Row(c).Justify(ui.End).AlignItems(ui.Center), 9).Children(func() { failTag(c, p, i18n.T("失败", "Failed"), 11) })
			} else if cn.Status == "failed" {
				num(9, i18n.T("失败", "Failed"), p.signal)
			} else if cn.Status == "blocked" {
				num(9, i18n.T("已拦截", "Blocked"), p.warn)
			} else {
				num(9, actFmtDur(actDuration(cn, uiNow())), ink2)
			}
			actCell(ui.Row(c).Justify(ui.Center), 10).Children(func() {
				if cn.Status != "active" {
					return
				}
				x := ui.ButtonBase(c.Key("x")).Size(26, 26).Margin(-6, -4, -6, -4).Radius(p.r(6)).Justify(ui.Center).AlignItems(ui.Center).
					Label(i18n.T("断开", "Close")).Tooltip(i18n.T("断开", "Close")).OnClick(func() { a.close(u, []string{id}) })
				col := p.mute
				if x.Hovered() {
					col = p.signal
					x.Background(p.signal.Alpha(.1))
				}
				x.Children(func() { ui.Text(c, "×").FontSize(15).TextColor(col) })
			})
		})
		if open {
			u.actDetail(c, p, cn, devs)
		}
	})
}

// actDetail is what a connection's row opens into.
func (u *UI) actDetail(c *ui.Context, p *pal, cn Conn, devs map[string]string) {
	a := &u.act
	dev, fromDev := devs[cn.Source]
	failed := cn.Status == "failed"
	kv := func(rows func(pair func(k string, v func()))) {
		// The labels' column is as wide as its widest: "ネットワーク" is
		// half again as wide as "网络" and must not break.
		ui.Grid(c).ColumnTracks(ui.FitContent(), ui.Fr(1)).GapX(12).GapY(5).Grow(1).Basis(0).MinWidth(0).AlignContent(ui.Start).Children(func() {
			rows(func(k string, v func()) {
				ui.Text(c, k).FontSize(12).TextColor(p.mute).NoWrap()
				ui.Box(c).MinWidth(0).Children(v)
			})
		})
	}
	mono := func(s string, col ui.Color) func() {
		return func() { ui.Text(c, s).Font(actMono).FontSize(11.5).TextColor(col) }
	}
	host := actHost(cn)
	// On a phone it is a sheet's (ui_activity_phone.go): one column, the
	// pairs over the buttons, which wrap.
	phone := a.phone
	if phone {
		kv = func(rows func(pair func(k string, v func()))) {
			ui.Grid(c).ColumnTracks(ui.FitContent(), ui.Fr(1)).GapX(12).GapY(8).MinWidth(0).Children(func() {
				rows(func(k string, v func()) {
					ui.Text(c, k).FontSize(13).TextColor(p.mute).NoWrap()
					ui.Box(c).MinWidth(0).Children(v)
				})
			})
		}
		mono = func(s string, col ui.Color) func() {
			return func() { ui.Text(c, s).Font(actMono).FontSize(12.5).TextColor(col).Selectable() }
		}
	}
	box := ui.Column(c.Key("detail"))
	if phone {
		box.Padding(4, 16, 16, 16)
	} else {
		box.Padding(12, 18, 16, 26).Background(p.paper2).BorderWidth(0, 0, 1, 0).BorderColor(p.hair).
			Transition(ui.ElementTransition{Animation: &motion, Enter: &ui.Motion{Collapse: true, Opacity: 0}}).ClipY()
	}
	box.Children(func() {
		inner := ui.Row(c).Gap(18)
		if phone {
			inner.Column().Gap(14).AlignItems(ui.Stretch)
		}
		inner.Children(func() {
			left := func() {
				kv(func(pair func(string, func())) {
					if fromDev {
						pair(i18n.T("来源", "Source"), mono(dev+" · "+cn.Source, p.ink))
					}
					proc := cn.Process
					if proc == "" {
						proc = cn.App
					}
					pair(i18n.T("进程", "Process"), mono(proc, p.ink))
					pair(i18n.T("目标", "Target"), mono(actTarget(cn), p.ink))
					ip := cn.IP
					if ip == "" {
						ip = "—"
					}
					pair(i18n.T("目标 IP", "Target IP"), mono(ip, p.ink))
					pair(i18n.T("网络", "Network"), mono(strings.ToUpper(cn.Network), p.ink))
					if !cn.Start.IsZero() {
						pair(i18n.T("开始", "Started"), mono(cn.Start.Format("15:04:05"), p.ink))
					}
				})
			}
			right := func() {
				kv(func(pair func(string, func())) {
					rule := cn.Rule
					if cn.Payload != "" {
						rule += "," + cn.Payload
					}
					_, mine := u.ruleOf(cn)
					pair(i18n.T("规则", "Rule"), func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Text(c, rule).Font(actMono).FontSize(11.5).TextColor(p.ink).Shrink(1).MinWidth(0)
							if mine {
								mineTag(c, p)
							}
							if group, svc, ok := u.ruleHome(cn); ok {
								ui.ButtonBase(c.Key("see-rule")).Shrink(0).OnClick(func() {
									u.openRoutes(group, svc)
									if phone { // the sheet is the activity page's, which goes
										a.open = ""
									}
								}).Children(func() {
									ui.Text(c, i18n.T("查看", "View")).FontSize(11.5).FontWeight(600).Underline().TextColor(p.ink).NoWrap()
								})
							}
						})
					})
					pair(i18n.T("链路", "Chain"), func() { u.actChain(c, p, cn) })
					exit := i18n.T("本机网络", "Local network")
					if cn.Node != "" {
						exit = cn.Node
						for _, n := range u.snap.Nodes {
							if n.Display == cn.Node || n.Name == cn.Node {
								exit = placeName(n) + " · " + n.Type
								break
							}
						}
					}
					pair(i18n.T("出口", "Exit"), mono(exit, p.ink))
					pair(i18n.T("流量", "Traffic"), mono(fmt.Sprintf("↓ %s · ↑ %s", fmtBytes(cn.Down), fmtBytes(cn.Up)), p.ink))
					if failed || cn.Error != "" {
						msg := cn.Error
						if msg == "" {
							msg = i18n.T("连接失败", "Connection failed")
						}
						pair(i18n.T("错误", "Error"), mono(msg, p.signal))
					}
				})
			}
			actions := func() {
				var acts func(func())
				if phone {
					// One line that scrolls sideways: wrapped, the last button
					// sat alone on a second line.
					acts = func(body func()) {
						ui.ScrollHorizontal(c.Key("acts")).Children(func() { ui.Row(c).Gap(8).AlignItems(ui.Center).Children(body) })
					}
				} else {
					acts = func(body func()) { ui.Column(c).Gap(6).MinWidth(96).Shrink(0).Children(body) }
				}
				// leave is what a button that shows another list does on a
				// phone too: the sheet goes, so the list is in sight.
				leave := func() {
					if phone {
						a.open = ""
					}
				}
				acts(func() {
					if cn.Status == "active" {
						b := ui.ButtonBase(c.Key("kill")).Padding(5, 11).Radius(p.r(7)).Border(1, p.hair).OnClick(func() { a.close(u, []string{cn.ID}) })
						if b.Hovered() {
							b.BorderColor(p.signal)
						}
						b.Children(func() {
							p.word(c, i18n.T("断开", "Close")).FontSize(12).FontWeight(500).TextColor(p.signal)
						})
					}
					if u.snap.Imported == nil {
						u.actRouteBtn(c, p, cn)
					}
					btn(c.Key("copy"), p, i18n.T("复制域名", "Copy domain")).OnClick(func() {
						c.WriteClipboard(host)
						u.toasts = append(u.toasts, i18n.T("已复制 ", "Copied ")+host)
					})
					if fromDev {
						btn(c.Key("only-dev"), p, i18n.T("只看这台设备", "Only this device")).OnClick(func() { a.showConnsOf("src", cn.Source); leave() })
					} else if cn.App != "" {
						btn(c.Key("only-app"), p, i18n.T("只看这个应用", "Only this app")).OnClick(func() { a.showConnsOf("app", cn.App); leave() })
					}
					btn(c.Key("logs"), p, i18n.T("相关日志", "Related logs")).OnClick(func() { a.relatedLogs(host); leave() })
				})
			}
			// On a phone the buttons come first, in sight as the sheet opens.
			if phone {
				actions()
				left()
				right()
			} else {
				left()
				right()
				actions()
			}
		})
		// A connection that failed or was refused shows the log's lines
		// about its host here, so its reason is in sight.
		if cn.Status == "failed" || cn.Status == "blocked" {
			u.actInlineLogs(c, p, host)
		}
	})
}

// relatedLogs opens the logs on the lines about host, of every level.
func (a *activityUI) relatedLogs(host string) {
	a.logTab, a.devTab, a.logQ, a.level = true, false, host, 0
}

// actInlineLogs are the last lines of the log about host, under a failed
// connection's detail.
func (u *UI) actInlineLogs(c *ui.Context, p *pal, host string) {
	a := &u.act
	h := strings.ToLower(host)
	var lines []LogLine
	for _, l := range a.logs {
		if h != "" && strings.Contains(strings.ToLower(l.Text), h) {
			lines = append(lines, l)
		}
	}
	if len(lines) == 0 {
		return
	}
	total := len(lines)
	if len(lines) > 5 {
		lines = lines[len(lines)-5:]
	}
	ui.Column(c.Key("inlog")).Margin(12, 0, 0, 0).Padding(10, 0, 0, 0).BorderWidth(1, 0, 0, 0).BorderColor(p.hair).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Padding(0, 0, 4, 0).Children(func() {
			p.word(c, fmt.Sprintf(i18n.T("相关日志 · %d 行", "Related logs · %d lines"), total)).FontSize(10.5).FontWeight(600).LetterSpacing(.8).TextColor(p.mute).Grow(1)
			link(c.Key("all-logs"), p, i18n.T("在日志中看全部 →", "See all in the log →"), func() { a.relatedLogs(host) })
		})
		for _, l := range lines {
			u.actLogLine(c, p, l)
		}
	})
}

// actChain is the way a connection went: the app, its route, the chain
// of groups and nodes, the last red when it failed.
func (u *UI) actChain(c *ui.Context, p *pal, cn Conn) {
	steps := []string{cn.App}
	chain := cn.Chain
	rname := u.actRouteName(cn)
	if len(chain) == 0 {
		chain = []string{actNode(cn)}
	}
	ui.Row(c).Wrap().GapX(6).GapY(2).AlignItems(ui.Center).Children(func() {
		arrow := func() { ui.Text(c, "→").FontSize(12).TextColor(p.faint) }
		for _, s := range steps {
			ui.Text(c, s).FontSize(12).FontWeight(600).TextColor(p.ink)
		}
		arrow()
		ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
			swatch(c, p.routeColor(cn.Route), 8)
			ui.Text(c, rname).FontSize(12).FontWeight(600).TextColor(p.ink)
		})
		for i, s := range chain {
			if i == 0 && s == rname && len(chain) > 1 {
				continue
			}
			arrow()
			col := p.ink
			if cn.Status == "failed" && i == len(chain)-1 {
				col = p.signal
			}
			ui.Text(c, s).FontSize(12).FontWeight(600).TextColor(col)
		}
	})
}

// ---- Logs ----

func (a *activityUI) filteredLogs() []LogLine {
	lv := actLevels[min(max(a.level, 0), len(actLevels)-1)].id
	var out []LogLine
	for _, l := range a.logs {
		if (lv == "" || actLevel(l.Level) == lv) && a.logKept(l) {
			out = append(out, l)
		}
	}
	return out
}

// logKept says whether the log's words and conditions keep l, whatever
// its level.
func (a *activityUI) logKept(l LogLine) bool {
	text := strings.ToLower(l.Text)
	return actWordsMatch(text, a.logQ) && actCondsHold(a.logConds, func(f, v string) bool { return actLogHas(f, l, text, v) })
}

// The log's fields: what kind of line it is, as its [TCP] says, and the
// apps and route groups it names.
var actLogFields = []actField{
	{"kind", "类型", "Kind", []string{"kind", "type", "类型"}},
	{"app", "应用", "App", []string{"app", "应用"}},
	{"route", "路由组", "Route", []string{"route", "group", "路由", "路由组"}},
}

// actLogOther is the kind of a line without a [TCP] or the like.
const actLogOther = "other"

// actLogKind is the kind a line's leading [TCP], [UDP] or [DNS] says.
func actLogKind(text string) string {
	if strings.HasPrefix(text, "[") {
		if i := strings.IndexByte(text, ']'); i > 1 && i <= 8 {
			return strings.ToUpper(text[1:i])
		}
	}
	return actLogOther
}

// actLogHas says whether l, whose text in lower case is text, has value v
// of field: its kind, or an app or route group it names.
func actLogHas(field string, l LogLine, text, v string) bool {
	switch field {
	case "kind":
		return actLogKind(l.Text) == v
	case "app", "route":
		return strings.Contains(text, strings.ToLower(v))
	}
	return false
}

// levelCounts are the lines the log's filter keeps at each level, and in
// all: the level control's numbers.
func (a *activityUI) levelCounts() map[string]int {
	m := map[string]int{}
	for _, l := range a.logs {
		if a.logKept(l) {
			m[actLevel(l.Level)]++
			m[""]++
		}
	}
	return m
}

// logCount is how many lines have value v of field.
func (a *activityUI) logCount(field, v string) int {
	n := 0
	for _, l := range a.logs {
		if actLogHas(field, l, strings.ToLower(l.Text), v) {
			n++
		}
	}
	return n
}

// actLogSrc is the log's filter. Its apps and route groups are those the
// lines name.
func (u *UI) actLogSrc() *actSrc {
	a := &u.act
	s := &actSrc{
		key: "log-", q: &a.logQ, conds: &a.logConds, fields: actLogFields,
		count:    a.logCount,
		countFmt: func(n int) string { return fmt.Sprintf(i18n.T("%d 行", "%d lines"), n) },
		label:    i18n.T("筛选日志", "Filter the log"),
		example:  i18n.T("也可以直接在框里输入，比如 kind:dns 或 app:arc", "Or type in the bar, as kind:dns or app:arc"),
		note: func(f string) string {
			if f == "app" || f == "route" {
				return i18n.T("提到它的行", "The lines that name it")
			}
			return ""
		},
		swatch: u.actRouteSwatch("route", true),
	}
	s.options = func(field string) []actOpt {
		var out []actOpt
		named := func(v string) {
			if v != "" && !slices.ContainsFunc(out, func(o actOpt) bool { return o.v == v }) && a.logCount(field, v) > 0 {
				out = append(out, actOpt{v, v})
			}
		}
		switch field {
		case "kind":
			var kinds []string
			for _, l := range a.logs {
				if k := actLogKind(l.Text); !slices.Contains(kinds, k) {
					kinds = append(kinds, k)
				}
			}
			sort.Strings(kinds) // 其他 last
			if i := slices.Index(kinds, actLogOther); i >= 0 {
				kinds = append(slices.Delete(kinds, i, i+1), actLogOther)
			}
			for _, k := range kinds {
				label := k
				if k == actLogOther {
					label = i18n.T("其他", "Other")
				}
				out = append(out, actOpt{k, label})
			}
		case "app":
			var apps []string
			for _, c := range a.conns {
				if c.App != "" && !slices.Contains(apps, c.App) {
					apps = append(apps, c.App)
				}
			}
			sort.Slice(apps, func(i, j int) bool { return strings.ToLower(apps[i]) < strings.ToLower(apps[j]) })
			for _, v := range apps {
				named(v)
			}
		case "route":
			for _, r := range u.snap.Routes {
				named(r.Name)
			}
		}
		return out
	}
	return s
}

// actLevel folds the names a level goes by into the four of actLevels.
func actLevel(s string) string {
	switch strings.ToLower(s) {
	case "debug", "dbg", "silent":
		return "debug"
	case "warning", "warn":
		return "warning"
	case "error", "err", "fatal":
		return "error"
	}
	return "info"
}

func (u *UI) actLogBar(c *ui.Context, p *pal) {
	a := &u.act
	s := u.actLogSrc()
	lines := a.filteredLogs()
	counts := a.levelCounts()
	u.actBar(c, p, s, nil, func() {
		actResultLine(c, p, s, len(lines), i18n.T("行日志", "log lines"), func() {
			b := btn(c.Key("export"), p, fmt.Sprintf(i18n.T("导出这 %d 行", "Export these %d lines"), len(lines))).
				Tooltip(i18n.T("导出现在列出的行：当前的级别和筛选都算在内", "Exports the lines listed now: the level and the filter as they are")).
				Disabled(len(lines) == 0).Shrink(0)
			b.OnClick(func() { u.actExportLogs(lines) })
		}, func() {
			labels := make([]string, len(actLevels))
			for i, l := range actLevels {
				labels[i] = i18n.T(l.zh, l.en) + " " + strconv.Itoa(counts[l.id])
			}
			actSeg(c.Key("level"), p, &a.level, labels).Shrink(0)
		})
	})
}

// actExportLogs asks where, and saves lines there as text.
func (u *UI) actExportLogs(lines []LogLine) {
	var b strings.Builder
	for _, l := range lines {
		fmt.Fprintf(&b, "%s %-4s %s\n", l.Time.Format("2006-01-02 15:04:05"), actLogTag(l.Level), l.Text)
	}
	text, n := b.String(), len(lines)
	name := "bowel-log-" + time.Now().Format("2006-01-02-150405") + ".log"
	go func() {
		var path string
		var err error
		if onAndroid {
			// A phone's app has no path into another's folders: the file is
			// made in bowel's own, and the system's picker takes a copy.
			tmp := filepath.Join(u.app.dataDir, name)
			if err = os.WriteFile(tmp, []byte(text), 0o644); err == nil {
				path, err = mygo.Dialog.SaveCopy(tmp, name)
				os.Remove(tmp)
			}
		} else {
			path, err = mygo.Dialog.Save(mygo.SaveDialogOptions{
				Parent: u.win, Title: i18n.T("导出日志", "Export log"), DefaultPath: name,
			})
			if err == nil && path != "" {
				err = os.WriteFile(path, []byte(text), 0o644)
			}
		}
		switch {
		case err != nil:
			u.toast(err.Error())
		case path != "":
			u.toast(fmt.Sprintf(i18n.T("已导出 %d 行到 %s", "Exported %d lines to %s"), n, filepath.Base(path)))
		}
	}()
}

// actLogTag is a level as a line of the log shows it.
func actLogTag(level string) string {
	switch actLevel(level) {
	case "debug":
		return "DBG"
	case "warning":
		return "WARN"
	case "error":
		return "ERR"
	}
	return "INFO"
}

// actLogLine is one line of the log.
func (u *UI) actLogLine(c *ui.Context, p *pal, l LogLine) {
	col, text := p.mute, p.ink2
	switch actLevel(l.Level) {
	case "debug":
		col, text = p.faint, p.mute
	case "warning":
		col, text = p.warn, p.warn
	case "error":
		col, text = p.signal, p.signal
	}
	tableRowRule(ui.Row(c.Key(l.Seq)).Gap(12).Padding(5, 4), p).Children(func() {
		ui.Text(c, l.Time.Format("15:04:05")).Font(actMono).FontSize(11.5).FontFeatures("tnum").TextColor(p.faint).Width(64).Shrink(0)
		ui.Text(c, actLogTag(l.Level)).Font(actMono).FontSize(11.5).FontWeight(700).TextColor(col).Width(40).Shrink(0)
		ui.Text(c, l.Text).Font(actMono).FontSize(11.5).LineHeight(1.5).TextColor(text).Grow(1).Shrink(1).MinWidth(0).Selectable()
	})
}

func (u *UI) actLogList(c *ui.Context, p *pal) {
	a := &u.act
	lines := a.filteredLogs()
	a.logList.Key = func(i int) any { return lines[i].Seq }
	a.logList.FollowEnd = true
	// New lines come up from below rather than jump in.
	a.logList.FollowAnimation = &motion
	ui.List(c.Key("logs"), &a.logList, len(lines), func(i int) { u.actLogLine(c, p, lines[i]) }).Grow(1).Padding(0, 26, 16, 26).Children(func() {
		if len(lines) > 0 {
			return
		}
		msg := i18n.T("还没有日志", "No logs yet")
		if len(a.logs) > 0 {
			msg = i18n.T("没有符合条件的日志", "No matching logs")
		}
		ui.Text(c, msg).FontSize(12.5).TextColor(p.mute).Padding(40, 0).TextAlign(ui.Center).FillWidth()
	})
}

// ---- Devices: who uses the gateway ----

// actDevices are the devices the filter and the status leave.
func (u *UI) actDevices() []DeviceView {
	a := &u.act
	var out []DeviceView
	for _, d := range u.snap.Devices {
		if (a.devSt == 1 && !d.Online) || (a.devSt == 2 && d.Online) || !u.devKept(d) {
			continue
		}
		out = append(out, d)
	}
	return out
}

// devKept says whether the devices' words and conditions keep d, online
// or not: the words match its name, address or MAC.
func (u *UI) devKept(d DeviceView) bool {
	a := &u.act
	hay := strings.ToLower(deviceTitle(d) + " " + d.IP + " " + d.MAC)
	return actWordsMatch(hay, a.devQ) && actCondsHold(a.devConds, func(f, v string) bool { return actDevHas(f, d, v) })
}

// The devices' fields: how each came to the gateway, and where its
// traffic goes.
var actDevFields = []actField{
	{"via", "接入", "Joined", []string{"via", "join", "接入"}},
	{"route", "路由", "Route", []string{"route", "group", "路由", "路由组"}},
}

// The route values of a device that has no group of its own.
const (
	actDevRules  = "rules"
	actDevBypass = "bypass"
)

// actDevRoute is where d's traffic goes, as a value of the route field.
func actDevRoute(d DeviceView) string {
	switch {
	case d.Bypass:
		return actDevBypass
	case d.Route == "":
		return actDevRules
	}
	return d.Route
}

func actDevHas(field string, d DeviceView, v string) bool {
	switch field {
	case "via":
		return d.Via == v
	case "route":
		return actDevRoute(d) == v
	}
	return false
}

// actDevSrc is the devices' filter.
func (u *UI) actDevSrc() *actSrc {
	a := &u.act
	count := func(f, v string) int {
		n := 0
		for _, d := range u.snap.Devices {
			if actDevHas(f, d, v) {
				n++
			}
		}
		return n
	}
	s := &actSrc{
		key: "dev-", q: &a.devQ, conds: &a.devConds, fields: actDevFields, count: count,
		countFmt: func(n int) string { return fmt.Sprintf(i18n.T("%d 台", "%d"), n) },
		label:    i18n.T("筛选设备", "Filter devices"),
		example:  i18n.T("也可以直接在框里输入名字、IP、MAC，或 via:手动", "Or type a name, IP or MAC in the bar, or via:manual"),
		note: func(f string) string {
			if f == "via" {
				return i18n.T("自动：地址由 Bowel 分配；手动：在设备上把网关指向这里", "Automatic: Bowel gave it its address; manual: pointed here on the device")
			}
			return ""
		},
	}
	routeSwatch := u.actRouteSwatch("route", false)
	s.swatch = func(p *pal, f, v string) (ui.Color, bool) {
		if v == actDevRules || v == actDevBypass {
			return ui.Color{}, false
		}
		return routeSwatch(p, f, v)
	}
	s.options = func(field string) []actOpt {
		var out []actOpt
		switch field {
		case "via":
			out = []actOpt{{"auto", i18n.T("自动", "Automatic")}, {"manual", i18n.T("手动", "Manual")}}
		case "route":
			out = []actOpt{{actDevRules, i18n.T("按规则分流", "By the rules")}}
			for _, d := range u.snap.Devices {
				if v := actDevRoute(d); v != actDevRules && v != actDevBypass && !slices.ContainsFunc(out, func(o actOpt) bool { return o.v == v }) {
					name := d.RouteName
					if name == "" {
						name = u.route(v).Name
					}
					out = append(out, actOpt{v, name})
				}
			}
			out = append(out, actOpt{actDevBypass, i18n.T("不经过网关", "Left out of the gateway")})
		}
		return out
	}
	return s
}

func (u *UI) actDevBar(c *ui.Context, p *pal) {
	a := &u.act
	s := u.actDevSrc()
	all, on := 0, 0
	for _, d := range u.snap.Devices {
		if u.devKept(d) {
			all++
			if d.Online {
				on++
			}
		}
	}
	u.actBar(c, p, s, nil, func() {
		actResultLine(c, p, s, len(u.actDevices()), i18n.T("台设备", "devices"), nil, func() {
			actSeg(c.Key("dev-st"), p, &a.devSt, []string{fmt.Sprintf(i18n.T("全部 %d", "All %d"), all),
				fmt.Sprintf(i18n.T("在线 %d", "Online %d"), on), fmt.Sprintf(i18n.T("离线 %d", "Offline %d"), all-on)}).Shrink(0)
		})
	})
}

// actDevCols are the widths of the columns after the name, which takes
// what is left: address, how it came, what it does now, traffic.
var actDevCols = [4]float32{130, 64, 190, 150}

func (u *UI) actDevList(c *ui.Context, p *pal) {
	a := &u.act
	g := u.snap.Takeover.Gateway
	devs := u.actDevices()
	if len(devs) > 0 {
		// The head stays over the rows as they scroll.
		head := func(s string, w float32, end bool) {
			t := tableHeadText(c, p, s, p.mute)
			if end {
				t.TextAlign(ui.End)
			}
			if w > 0 {
				t.Width(w).Shrink(0)
			} else {
				t.Grow(1).Basis(0).MinWidth(0)
			}
		}
		tableHeadRule(ui.Row(c.Key("dev-head")).Gap(12).Margin(0, 26).Padding(tableHeadTop, 4, tableHeadBottom, 4).AlignItems(ui.Center), p).Children(func() {
			ui.Box(c).Width(7).Shrink(0)
			head(i18n.T("设备", "Device"), 0, false)
			head(i18n.T("地址", "Address"), actDevCols[0], false)
			head(i18n.T("接入", "Via"), actDevCols[1], false)
			head(i18n.T("现在", "Now"), actDevCols[2], false)
			head(i18n.T("流量", "Traffic"), actDevCols[3], true)
			ui.Box(c).Width(10).Shrink(0)
		})
	}
	ui.Scroll(c.Key("devices")).Grow(1).Padding(0, 26, 16, 26).Children(func() {
		if len(devs) == 0 {
			msg := i18n.T("没有符合条件的设备", "No matching devices")
			switch {
			case !g.Wanted:
				msg = u.homeTab("网关没有打开。在「主控」页的「接管」里打开后，经过这台电脑的设备会列在这里。", "The gateway is off. Turn it on under Takeover on the Control page, and the devices that go through this computer are listed here.",
					"网关没有打开。在「代理」页的「接管」里打开后，经过这台电脑的设备会列在这里。", "The gateway is off. Turn it on under Takeover on the Proxy page, and the devices that go through this computer are listed here.")
			case len(u.snap.Devices) == 0:
				msg = i18n.T("还没有设备经过这里", "No device has come through yet")
			}
			ui.Text(c, msg).FontSize(12.5).TextColor(p.mute).Padding(40, 0).TextAlign(ui.Center).FillWidth()
			return
		}
		for _, d := range devs {
			open := a.devOpen == devKey(d)
			row := tableRowRule(ui.ButtonBase(c.Key("dev-"+devKey(d))).Padding(tableRowY, 4), p).OnClick(func() {
				if open {
					a.devOpen = ""
				} else {
					a.devOpen = devKey(d)
				}
			})
			tableRowOpen(row, p, open)
			row.Children(func() {
				ui.Row(c).Gap(12).AlignItems(ui.Center).FillWidth().Children(func() {
					dot, name := p.faint, p.mute
					if d.Online {
						dot, name = p.good, p.ink
					}
					ui.Box(c).Size(7, 7).Radius(p.r(3.5)).Background(dot).Shrink(0)
					title := deviceTitle(d)
					cellClip(dispIn(ui.Text(c, title), p, name).FontSize(textRow).FontWeight(600).TextColor(name).Grow(1).Basis(0).MinWidth(0), title)
					actDevRouteTag(c, p, d) // ui_gateway_devices.go
					ui.Text(c, d.IP).Font(actMono).FontSize(11.5).FontFeatures("tnum").TextColor(p.ink2).Width(actDevCols[0]).Shrink(0).NoWrap()
					via := i18n.T("手动", "Manual")
					if d.Via == "auto" {
						via = i18n.T("自动", "Automatic")
					}
					ui.Text(c, via).FontSize(12).TextColor(p.ink2).Width(actDevCols[1]).Shrink(0).NoWrap()
					now := deviceNow(d)
					cellClip(ui.Text(c, now).FontSize(12).TextColor(p.mute).Width(actDevCols[2]).Shrink(0), now)
					traffic := "—"
					if d.Down+d.Up > 0 {
						traffic = "↓ " + fmtBytes(d.Down) + "  ↑ " + fmtBytes(d.Up)
					}
					cellNum(c, traffic, 12, p.ink2).Width(actDevCols[3]).Shrink(0)
					chevron(c, p.mute, open)
				})
			})
			if open {
				u.actDevEvents(c, p, d)
			}
		}
	})
}

// deviceNow is what a device does now, or since when it is gone.
func deviceNow(d DeviceView) string {
	switch {
	case d.Online && d.Conns > 0:
		return fmt.Sprintf(i18n.T("%d 个连接", "%d connections"), d.Conns)
	case d.Online:
		return i18n.T("没有连接", "No connections")
	case d.Seen.IsZero():
		return i18n.T("离线", "Offline")
	}
	return i18n.T("离线 · ", "Offline · ") + ago(d.Seen)
}

// actDevEvents is when a device came and went, newest first.
func (u *UI) actDevEvents(c *ui.Context, p *pal, d DeviceView) {
	ui.Column(c.Key("dev-ev-"+devKey(d))).Gap(3).Padding(9, 18, 12, 23).Background(p.paper2).BorderWidth(0, 0, 1, 0).BorderColor(p.hair).Children(func() {
		u.actDevRoute(c, p, d) // ui_gateway_devices.go
		if d.IP != "" {
			ui.Row(c).Margin(0, 0, 6, 0).Children(func() {
				btn(c.Key("dev-conns"), p, i18n.T("查看它的连接", "See its connections")).OnClick(func() { u.act.showConnsOf("src", d.IP) })
			})
		}
		if d.MAC != "" {
			ui.Text(c, d.MAC).Font(actMono).FontSize(11).TextColor(p.faint).Selectable().Margin(0, 0, 3, 0)
		}
		if len(d.Events) == 0 {
			ui.Text(c, i18n.T("还没有记录", "Nothing recorded yet")).FontSize(11.5).TextColor(p.mute)
		}
		for i, e := range d.Events {
			word, col, note := i18n.T("离线", "Offline"), p.mute, ""
			if e.Kind == "on" {
				word, col = i18n.T("上线", "Online"), p.good
				if e.Note == "first" {
					note = i18n.T("第一次经过这里", "First time through here")
				}
			}
			ui.Row(c.Key(i)).Gap(12).Children(func() {
				ui.Text(c, e.At.Local().Format("01-02 15:04")).Font(actMono).FontSize(11.5).FontFeatures("tnum").TextColor(p.faint).Width(96).Shrink(0)
				ui.Text(c, word).Font(actMono).FontSize(11.5).FontWeight(700).TextColor(col).Width(52).Shrink(0)
				ui.Text(c, note).Font(actMono).FontSize(11.5).TextColor(p.ink2).Grow(1).MinWidth(0)
			})
		}
	})
}
