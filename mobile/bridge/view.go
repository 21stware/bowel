package bridge

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/geo"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/mihomo"
	"github.com/oboo/moho/internal/provider"
	"github.com/oboo/moho/internal/routes"
)

// viewData is what the 代理 page and the sheets draw. It is a cut of the
// desktop's Snapshot, the fields the MVP's pages use.
type viewData struct {
	Language  string         `json:"language"`
	VPN       string         `json:"vpn"`
	VPNError  string         `json:"vpnError,omitempty"`
	Mode      string         `json:"mode"`
	Issue     *issueData     `json:"issue,omitempty"`
	Routes    []routeData    `json:"routes"`
	Nodes     []nodeData     `json:"nodes"`
	Exit      *nodeData      `json:"exit,omitempty"`
	You       *placeData     `json:"you,omitempty"`
	Providers []providerData `json:"providers"`
	// RuleCount is every rule in the config, the 模式 card's hint.
	RuleCount int `json:"ruleCount"`
	// UserRules is how many rules the user added, the 我的规则 row.
	UserRules int `json:"userRules"`
	// AppRules says a rule can name an app here (SetAppRules), which the
	// 我的规则 row then says.
	AppRules bool `json:"appRules"`
	// Lan is the port the proxy is shared with the LAN on, 0 when it isn't:
	// the 局域网 row and the VPN's notification say so.
	Lan int `json:"lan,omitempty"`
	// Core is what the 设置 page says about mihomo.
	Core string `json:"core"`
	// Imported is there while a provider's own routing is in use, without
	// its groups (the 路由组 page asks for those).
	Imported *importedData `json:"imported,omitempty"`
}

// issueData is what the 代理 page says is wrong, the desktop's title bar.
// Action is providers, activity, fix:<route id> or site:<url>; "" has none.
type issueData struct {
	Level  string `json:"level"`
	Text   string `json:"text"`
	Detail string `json:"detail,omitempty"`
	Action string `json:"action,omitempty"`
	Label  string `json:"label,omitempty"`
}

type placeData struct {
	Country string  `json:"country"`
	City    string  `json:"city"`
	Flag    string  `json:"flag"`
	Lat     float64 `json:"lat"`
	Lon     float64 `json:"lon"`
}

type routeData struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Color  string  `json:"color"`
	Direct bool    `json:"direct"`
	Reject bool    `json:"reject,omitempty"`
	Locked bool    `json:"locked,omitempty"` // its exit lock: by a node or not at all
	Auto   bool    `json:"auto"`
	Policy string  `json:"policy"`           // auto, order, fixed
	Broken string  `json:"broken,omitempty"` // scope, order, fixed; "" when it has a way out
	Node   string  `json:"node"`
	Share  float64 `json:"share"`
	Rules  int     `json:"rules"`  // how many rules send traffic here
	Detail string  `json:"detail"` // what it matches, for people
}

type nodeData struct {
	Name     string    `json:"name"`
	Display  string    `json:"display"`
	Provider string    `json:"provider"`
	Type     string    `json:"type"`
	Delay    int       `json:"delay"`
	Where    placeData `json:"where"`
	Source   string    `json:"source"` // 实测, 按名称, 未知
	// IP, ASN and Org are the measured exit and the network it belongs to;
	// empty until the node is measured (and its network known).
	IP  string `json:"ip,omitempty"`
	ASN uint32 `json:"asn,omitempty"`
	Org string `json:"org,omitempty"`
	// ProviderName is the Provider's name as a node row shows it.
	ProviderName string `json:"providerName"`
	// H is the node's latest delays, one bar each, oldest first.
	H []int `json:"h"`
	// Tested says whether Delay is a result: a delay of 0 is then a timeout.
	Tested bool `json:"tested"`
	// Routes is the node's delay as each other route tests it, on that
	// route's main target, by route id: 0 timed out, absent not tested.
	// Delay, H and Tested are the default route's. nil under a config's own
	// routing, where every route shows the node's own.
	Routes map[string]int `json:"routes"`
	// Refused are the routes, by id and the default one included, on whose
	// main target the node's failed test was the site's refusal: it
	// answered, and turned the node away (routes.Expected).
	Refused []string `json:"refused,omitempty"`
}

// on is the node's delay as route id tests it, and whether it was tested.
func (n nodeData) on(id string) (ms int, tested bool) {
	if id == routes.Default || n.Routes == nil {
		return n.Delay, n.Tested
	}
	ms, tested = n.Routes[id]
	return ms, tested
}

type providerData struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Nodes   int    `json:"nodes"`
	Used    int64  `json:"used"`
	Total   int64  `json:"total"`
	Expire  int64  `json:"expire"`
	Error   string `json:"error,omitempty"`
	Updated int64  `json:"updated"`
	Enabled bool   `json:"enabled"`
	// AutoUpdate is in hours, rounded up; 0 is off. AutoUpdateMinutes is
	// the interval itself.
	AutoUpdate        int    `json:"autoUpdate"`
	AutoUpdateMinutes int    `json:"autoUpdateMinutes"`
	Source            string `json:"source,omitempty"`   // a subscription's host, never its token
	Warn              string `json:"warnKind,omitempty"` // what provider.Usage.Warn says
	// usage and site are what judge's reminder needs, set when Warn is.
	usage  provider.Usage
	site   string
	UsedBy []string `json:"usedBy,omitempty"` // the routes on one of its nodes now
	// Dots is the health of a short list's nodes, when the view only carries
	// some of them; empty means work it out from the nodes.
	Dots []int `json:"dots,omitempty"`
	// Hidden are the names of the nodes the user removed, as its content has them.
	Hidden []string `json:"hidden,omitempty"`
	// Routing is the groups and rules its config brings, nil when it has none.
	Routing *providerRouting `json:"routing,omitempty"`
	// Chain is what a composite node is made of, nil for any other kind.
	// What keeps it from carrying anything, if anything does, is Error.
	Chain *chainData `json:"chain,omitempty"`
}

// chainData is a composite node's two segments, as the desktop's ChainView.
type chainData struct {
	Landing     string `json:"landing"`               // the landing node's name in its file
	LandingFrom string `json:"landingFrom,omitempty"` // its provider's id, "" for a link pasted in
	LandingKind string `json:"landingKind,omitempty"` // ss, hysteria2, …
	EntryFrom   string `json:"entryFrom"`             // the entry's provider's id
	EntryName   string `json:"entryName"`             // and its name
	Entry       string `json:"entry,omitempty"`       // the entry node's name; "" the fastest
	// Now is the entry new connections go out through, as people read it;
	// "" while the core isn't running or hasn't chosen.
	Now string `json:"now,omitempty"`
}

// tickData is the once-a-second push.
type tickData struct {
	Down      int64              `json:"down"`
	Up        int64              `json:"up"`
	ByRoute   map[string]int64   `json:"byRoute"`
	Today     map[string]float64 `json:"today,omitempty"` // each route's part of today's traffic
	Active    int                `json:"active"`
	TodayDown int64              `json:"todayDown"`
	TodayUp   int64              `json:"todayUp"`
	// The rates split by exit, through a node or not, for the notification.
	ProxyDown  int64 `json:"proxyDown"`
	ProxyUp    int64 `json:"proxyUp"`
	DirectDown int64 `json:"directDown"`
	DirectUp   int64 `json:"directUp"`
	// GoNanos and PrevBytes are the previous tick's work in Go and its size.
	GoNanos   int64 `json:"goNanos"`
	PrevBytes int   `json:"prevBytes"`
	SentMs    int64 `json:"sentMs"` // when Go handed it over, for the one-way latency
	MonthDown int64 `json:"monthDown"`
	// Ranges is what each route carried lately. Sent every few seconds, not each tick.
	Ranges *rangesData `json:"ranges,omitempty"`
}

// rangesData is bytes by route, for the last 7 days and the last 30, today included.
type rangesData struct {
	Week  map[string]int64 `json:"week"`
	Month map[string]int64 `json:"month"`
}

type connData struct {
	ID       string `json:"id"`
	Host     string `json:"host"`
	Route    string `json:"route"`
	Node     string `json:"node"`
	Status   string `json:"status"`
	DownRate int64  `json:"downRate"`
	UpRate   int64  `json:"upRate"`
	Start    int64  `json:"start"`
	End      int64  `json:"end,omitempty"`
	Rule     string `json:"rule"` // what matched it, for people
	RuleType string `json:"ruleType,omitempty"`
	Payload  string `json:"payload,omitempty"`
	IP       string `json:"ip"`
	Port     int    `json:"port"`
	Net      string `json:"net"` // TCP, UDP
	Down     int64  `json:"down"`
	Up       int64  `json:"up"`
	Err      string `json:"err,omitempty"`
}

type logData struct {
	Time  int64  `json:"time"`
	Level string `json:"level"` // info, warn
	Text  string `json:"text"`
}

func (x *bridge) view() viewData {
	x.mu.Lock()
	vpn, vErr, px, prov, version, sw := x.vpn, x.vpnErr, x.proxies, x.provNodes, x.version, x.switched
	x.mu.Unlock()
	st := x.set.Get()
	im := x.importedNow()
	all := x.routes()
	rd := readingOf(st, im)
	rd.refusals = &x.refused
	v := viewData{Language: i18n.Lang(), VPN: vpn, VPNError: vErr, Mode: st.Mode, Routes: []routeData{}, Nodes: []nodeData{}, Providers: []providerData{}}
	v.You = x.youPlace()
	if im != nil {
		v.Imported = x.imported(st, im, all, px, prov)
		v.Imported.Groups = nil
	}
	used := map[string][]string{}
	for _, r := range all {
		if r.Direct || r.Reject {
			continue
		}
		if p := providerOf(x.nodeOf(px, prov, r, im)); p != "" {
			used[p] = append(used[p], routes.Title(r))
		}
	}
	for _, p := range x.store.List() {
		pname := p.Name
		// The core lists a Provider's nodes while it runs; the file does otherwise.
		names := prov[p.ID]
		if len(names) == 0 {
			names = fullNames(x.store.Names(p.ID), p.ID)
		}
		pv := providerData{ID: p.ID, Name: p.Name, Kind: string(p.Kind), Nodes: len(names), Error: p.Error, Updated: p.UpdatedAt.UnixMilli(),
			Enabled: p.Enabled, AutoUpdate: (p.IntervalMinutes() + 59) / 60, AutoUpdateMinutes: p.IntervalMinutes(), Source: maskSource(p), UsedBy: used[p.ID], Hidden: p.Hidden, Routing: x.providerRouting(p, st.ImportedRouting)}
		broken := false
		if p.Chain != nil {
			pv.Chain = x.chainOf(p, px)
			pv.Error = x.store.Problem(p.ID)
			broken = pv.Error != "" // left out of the config: its node is on offer nowhere
		}
		if u := p.Usage; u != nil {
			pv.Used, pv.Total, pv.Expire = u.Upload+u.Download, u.Total, u.Expire
			if pv.Warn = u.Warn(time.Now()); pv.Warn != "" && p.Enabled {
				pv.usage, pv.site = *u, x.store.Site(p)
			}
		}
		v.Providers = append(v.Providers, pv)
		if !p.Enabled || broken {
			continue // its nodes are not on offer
		}
		for _, n := range names {
			nv := x.located(nodeView(n, p.ID, px[n], rd))
			nv.ProviderName = pname
			// A pasted link's node, and a composite node, go by their
			// Provider's name, so renaming the Provider renames the node, as
			// on the desktop.
			if len(names) == 1 && (p.Kind == provider.Link || p.Kind == provider.Composite) {
				nv.Display = geo.Label(pname)
			}
			v.Nodes = append(v.Nodes, nv)
		}
	}
	v.UserRules = len(st.Rules)
	v.AppRules = routes.AppRules
	if lanShared(st) {
		v.Lan = st.MixedPort
	}
	v.Core = i18n.T("mihomo · 未运行", "mihomo · stopped")
	if vpn == "on" {
		v.Core = i18n.T("mihomo · 运行中", "mihomo · running")
		if version != "" {
			v.Core = "mihomo " + version
		}
	}
	for _, r := range all {
		rv := routeData{ID: r.ID, Name: routes.Title(r), Color: routeColor(r.Color), Direct: r.Direct, Reject: r.Reject, Locked: r.Locked && im == nil, Policy: r.Policy.Mode, Rules: x.routeRules(r), Detail: routes.Describe(r)}
		v.RuleCount += rv.Rules
		if im != nil {
			x.importedRoute(&rv, &v, r, im, px, prov, rd)
			v.Routes = append(v.Routes, rv)
			continue
		}
		if !r.Direct && !r.Reject {
			rv.Broken = brokenWhy(r.Policy, v.Nodes, r.ID, r.Locked)
			rv.Auto = r.Policy.Mode != routes.ModeFixed
			if r.Policy.Mode == routes.ModeFixed {
				rv.Node = r.Policy.Fixed // what it will be on, with the VPN off too
			}
			if px != nil {
				g := px[routes.Group(r)]
				rv.Auto = g.Now == routes.Auto(r) || g.Now == routes.Backup(r)
				if now := currentNode(px, r); now != "" && now != "DIRECT" {
					rv.Node = now
				}
				if r.ID == routes.Default && rv.Node != "" {
					n := x.located(nodeView(rv.Node, providerOf(rv.Node), px[rv.Node], rd))
					v.Exit = &n
				}
			}
		}
		v.Routes = append(v.Routes, rv)
	}
	if im != nil {
		v.RuleCount = len(im.Rules)
	}
	v.Issue = x.importedIssue(st, im, vpn == "on")
	if vpn == "on" && v.Issue == nil {
		v.Issue = judge(st.Mode, v, sw)
	}
	return v
}

// importedRoute fills in rv, a route of an imported config's: its group's
// chain says the node, and its kind whether the core chooses by itself.
func (x *bridge) importedRoute(rv *routeData, v *viewData, r routes.Route, im *core.Imported, px map[string]mihomo.Proxy, prov map[string][]string, rd reading) {
	rv.Rules = im.RulesTo(r.Name)
	if r.Direct || r.Reject {
		return
	}
	if g, ok := im.GroupOf(r.Name); ok {
		rv.Auto = core.GroupKind(g) != "select"
	}
	if px == nil {
		return
	}
	if now := x.nodeOf(px, prov, r, im); now != "" && now != "DIRECT" && now != "REJECT" && now != "REJECT-DROP" {
		rv.Node = now
		if r.ID == routes.Default {
			n := x.located(nodeView(now, providerOf(now), px[now], rd))
			v.Exit = &n
		}
	}
}

// judge is the first thing worth saying about a running tunnel.
func judge(mode string, v viewData, sw *switchNote) *issueData {
	if len(v.Nodes) == 0 && mode != "direct" {
		return &issueData{Level: "warn", Text: i18n.T("还没有节点，流量正在直连", "No nodes yet; traffic is going direct"), Action: "providers", Label: i18n.T("添加提供商", "Add Provider")}
	}
	// A plan that has ended is why its nodes are down: said before the
	// groups and switches that follow from it.
	if is := renewIssue(v.Providers, provider.Expired, provider.Spent); is != nil {
		return is
	}
	if sw != nil && time.Since(sw.at) < 10*time.Minute {
		name := sw.route
		if i := slices.IndexFunc(v.Routes, func(r routeData) bool { return r.ID == sw.route }); i >= 0 {
			name = v.Routes[i].Name
		}
		return &issueData{Level: "warn", Text: fmt.Sprintf(i18n.T("%s：%s 不可用，已换到 %s", "%s: %s is down, switched to %s"), name, sw.from, sw.to), Action: "activity", Label: i18n.T("查看", "View")}
	}
	// A locked group keeps to its node in every mode.
	inUse := func(r routeData) bool { return mode == "rule" || r.ID == routes.Default || r.Locked }
	for _, r := range v.Routes {
		if r.Broken == "" || !inUse(r) {
			continue
		}
		is := &issueData{Level: "error", Action: "fix:" + r.ID}
		switch r.Broken {
		case "fixed":
			is.Text = fmt.Sprintf(i18n.T("「%s」固定的节点不通", "%s: its fixed node is down"), r.Name)
			is.Label = i18n.T("换节点", "Change node")
		case "order":
			is.Text = fmt.Sprintf(i18n.T("「%s」备用列表里的节点都不通", "%s: every node on its list is down"), r.Name)
			is.Label = i18n.T("调整顺序", "Edit order")
		case "all":
			is.Text = fmt.Sprintf(i18n.T("「%s」的节点都不通", "%s: every node is down"), r.Name)
			is.Label = i18n.T("换节点", "Change node")
		default:
			is.Text = fmt.Sprintf(i18n.T("「%s」的范围里没有可用节点", "%s: no usable node in its range"), r.Name)
			is.Label = i18n.T("改范围", "Change range")
		}
		is.Detail = i18n.T("这个路由组现在连不上。", "This route group can't connect now.")
		if r.Locked {
			// Not a group that merely can't connect: the lock is what refuses.
			is.Detail = i18n.T("出口锁定正在拦下这个路由组的连接，不会改走直连。换一个能用的节点，或解除出口锁定。",
				"The exit lock is refusing this group's connections rather than sending them direct. Pick a node that works, or unlock.")
		}
		return is
	}
	for _, r := range v.Routes {
		if r.Direct || r.Reject || r.Node == "" || !inUse(r) {
			continue
		}
		for _, n := range v.Nodes {
			if ms, tested := n.on(r.ID); n.Name == r.Node && tested && ms == 0 {
				return &issueData{Level: "warn", Text: fmt.Sprintf(i18n.T("%s：%s 测速失败", "%s: %s failed the speed test"), r.Name, n.Display)}
			}
		}
	}
	return renewIssue(v.Providers, provider.Quota, provider.Expire)
}

// renewIssue is the reminder about the first enabled provider whose plan
// warns of one of warns, with the way to its website when there is one.
func renewIssue(provs []providerData, warns ...string) *issueData {
	for _, p := range provs {
		if !p.Enabled || !slices.Contains(warns, p.Warn) {
			continue
		}
		text, detail := provider.Reminder(p.Name, p.Warn, &p.usage, time.Now())
		is := &issueData{Level: "warn", Text: text, Detail: detail, Action: "providers", Label: i18n.T("查看", "View")}
		if p.site != "" {
			is.Action, is.Label = "site:"+p.site, i18n.T("去续费", "Renew")
		}
		return is
	}
	return nil
}

// brokenWhy says why a group has no way out now, "" if it has one: only
// what route rid has tested counts as down.
func brokenWhy(q routes.Policy, nodes []nodeData, rid string, locked bool) string {
	if len(nodes) == 0 {
		return ""
	}
	alive := func(n nodeData) bool {
		ms, tested := n.on(rid)
		return !tested || ms > 0
	}
	switch q.Mode {
	case routes.ModeFixed:
		if !slices.ContainsFunc(nodes, func(n nodeData) bool { return n.Name == q.Fixed && alive(n) }) {
			return "fixed"
		}
	case routes.ModeOrder:
		if !slices.ContainsFunc(nodes, func(n nodeData) bool { return slices.Contains(q.Order, n.Name) && alive(n) }) {
			return "order"
		}
	default:
		if q.Scoped() && !slices.ContainsFunc(nodes, func(n nodeData) bool { return inScope(q, n.Name, n.Provider, n.Where.Country) && alive(n) }) {
			return "scope"
		}
		// A group that picks among every node goes on by the best of bad
		// ones, unless it is locked: then it refuses, which is to be said.
		if locked && !q.Scoped() && !slices.ContainsFunc(nodes, alive) {
			return "all"
		}
	}
	return ""
}

// routeRules is how many live rules send traffic to r, its user's included.
func (x *bridge) routeRules(r routes.Route) int {
	n := 0
	for _, s := range r.Services {
		if s.Off {
			continue
		}
		if s.Source != "" {
			if m, ok := x.ruleSets.Get(s.ID); ok {
				n += m.Count
			}
		} else {
			n += len(s.Live())
		}
	}
	return n
}

// currentNode is the node a route's selector ends up on, "" if none.
func currentNode(px map[string]mihomo.Proxy, r routes.Route) string {
	now := px[routes.Group(r)].Now
	for range 4 { // through its automatic or fallback groups
		if now == "" || !routes.Internal(r, now) {
			break
		}
		now = px[now].Now
	}
	// A locked group holds REJECT among its members, which is what it is
	// left on when no node works: that is no node to name.
	if now == "REJECT" || now == "REJECT-DROP" {
		return ""
	}
	return now
}

// fullNames are a Provider's nodes as the core calls them.
func fullNames(names []string, id string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = n + core.NodeSep + id
	}
	return out
}

// maskSource hides a subscription's token: only scheme and host are shown.
func maskSource(p provider.Provider) string {
	if p.Kind == provider.Subscription {
		if u, err := url.Parse(p.Source); err == nil {
			return u.Scheme + "://" + u.Host + "/…"
		}
	}
	return ""
}

// barHeight turns a delay into the height of its bar, 2 (timed out or slow) to 11.
func barHeight(d int) int {
	if d <= 0 {
		return 2
	}
	return max(2, min(11, 12-d/25))
}

func routeColor(c string) string { return strings.TrimPrefix(c, "--") }

func providerOf(node string) string {
	_, id, _ := strings.Cut(node, core.NodeSep)
	return id
}

func nodeView(name, provider string, p mihomo.Proxy, rd reading) nodeData {
	n := nodeData{Name: name, Display: geo.Label(display(name)), Provider: provider, Type: p.Type, Where: placeOf(name), Source: "按名称"}
	if n.Where.City == "" && n.Where.Country == "" {
		n.Source = "未知"
	}
	tests, others := rd.tests(name, p)
	n.Routes = others
	n.Delay, n.Tested = rd.last(name, rd.urls[routes.Default], tests)
	n.Refused = rd.refused(name, p)
	for _, h := range tests[max(0, len(tests)-10):] {
		n.H = append(n.H, barHeight(h.Delay))
	}
	return n
}
