// Package bridge is the app side of bowel on mobile: what the Flutter interface
// calls through the native host, and the view values it draws.
//
// It reuses bowel's own providers, routes, config builder, controller client
// and monitor. mihomo itself lives in the tunnel package, in the extension.
package bridge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/oboo/moho/internal/asn"
	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/geo"
	"github.com/oboo/moho/internal/geodata"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/locate"
	"github.com/oboo/moho/internal/mihomo"
	"github.com/oboo/moho/internal/monitor"
	"github.com/oboo/moho/internal/provider"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/ruleset"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/speed"
	"gopkg.in/yaml.v3"
)

// Sink receives what Go pushes to the interface: "tick", "conns", "view".
type Sink interface {
	Emit(name, payload string)
}

const socketName = "c.sock"

// tunFDFile holds the number of the running core's TUN descriptor.
const tunFDFile = "tun.fd"

const probePort = 17892

type bridge struct {
	dir   string
	sink  Sink
	store *provider.Store
	set   *settings.Store
	mon   *monitor.Monitor
	loc   *locate.Locator

	ruleSets *ruleset.Store

	locating atomic.Bool
	// tailnetStarting is set while tailnetAutoStart's start is under way.
	tailnetStarting atomic.Bool

	// webdavOp serializes a backup and a restore: both write latest.bowel on
	// the server, and a restore changes what a backup would snapshot.
	webdavOp sync.Mutex

	setMu sync.Mutex // one change of the config at a time

	near nearbyState // 附近的 Bowel (nearby.go)

	impMu   sync.Mutex // guards imp and impInfo, never held with mu
	imp     importedCache
	impInfo map[string]routingInfo

	mu          sync.Mutex
	routesNow   []routes.Route
	routesAt    uint64
	routesIm    *core.Imported  // the imported routing routesNow was built from
	impWaiting  importedWaiting // what the imported routing's core has not downloaded
	vpn         string          // off, connecting, on, disconnecting, error
	vpnErr      string
	version     string // the core's, once it has said
	wantConns   bool
	client      *mihomo.Client
	cancel      context.CancelFunc
	proxies     map[string]mihomo.Proxy
	provNodes   map[string][]string
	lastNode    map[string]string    // route id → the node it was last on
	probedAt    map[string]time.Time // when each node was last probed
	youProbed   time.Time            // when the phone's own place was last asked for
	traffic     *routeTraffic        // per-route bytes by day
	rangesSent  time.Time            // when the 7 and 30 day totals last went out
	switched    *switchNote
	updating    bool                 // the automatic Provider update is running
	checked     *ruleset.Checked     // the rule set 导入规则集 last showed
	checkedFrom string               // full fetch location, including the picked file's folder
	setTried    map[string]time.Time // when each rule set's download was last tried

	shareDay   string           // the day routeBytes counts
	routeBytes map[string]int64 // today's bytes per route id
	groupSeen  map[string]int64 // each group's bytes at the last tick
	pushNanos  int64            // the last tick's work in Go
	pushBytes  int

	// Every speed test goes through these (speed.go).
	refused    speed.Refusals             // which failed tests were a site's refusal
	tests      *speed.Queue[speed.Target] // requests through nodes
	sweeps     *speed.Queue[string]       // the providers' own checks
	nodeHome   map[string]string          // node → the core's provider that has it
	carry      speed.Carry                // the nodes' tests across a reload of the groups alone
	shownNodes []shownNode                // what the interface shows now
	shownSites string                     // the route whose other sites it shows
}

// switchNote is a route's automatic group having moved off a failed node.
type switchNote struct {
	route, from, to string
	at              time.Time
}

var (
	bMu sync.Mutex
	b   *bridge
)

// Start opens the App Group folder and begins pushing a tick every second.
func Start(dir string, sink Sink) error {
	bMu.Lock()
	defer bMu.Unlock()
	if b != nil {
		return nil
	}
	store, err := provider.Open(filepath.Join(dir, "providers"))
	if err != nil {
		return err
	}
	set, err := openSettings(dir)
	if err != nil {
		return err
	}
	i18n.Set(set.Get().Language)
	geodata.Use(dir) // the core's, where its GeoSite.dat and GeoIP.dat are
	nb := &bridge{
		dir: dir, sink: sink, store: store, set: set,
		mon: monitor.New(filepath.Join(dir, "stats.json")), vpn: "off", lastNode: map[string]string{},
	}
	nb.mon.SkipGroup = core.ProbeGroup
	nb.startSpeed()
	go nb.webdavAutoLoop()
	store.Vet = nb.vetUpdate
	nb.loc = locate.New(filepath.Join(dir, "locations.json"))
	nb.loc.Login = nb.probeLogin
	nets := asn.New(filepath.Join(dir, "ASN.mmdb"), nil)
	nets.OnLoad = nb.push
	nb.loc.Network = func(ip string) (uint32, string, bool) {
		n, ok := nets.Lookup(ip)
		return n.Number, n.Org, ok
	}
	if err := nb.openRuleSets(); err != nil {
		return err
	}
	b = nb
	go nb.loop()
	return nil
}

// SetAppRules says, before Start, whether the core can tell which app opened
// a connection: on Android from 10, where the VPN service answers it
// (mobile/android/owner). Only then is a rule for an app offered, and the
// core asks.
func SetAppRules(on bool) { routes.AppRules = on }

// SetVPNStatus is how the host reports NEVPNStatus changes.
func SetVPNStatus(status, errText string) {
	bMu.Lock()
	x := b
	bMu.Unlock()
	if x == nil {
		return
	}
	x.setVPN(status, errText)
}

func (x *bridge) setVPN(status, errText string) {
	x.mu.Lock()
	was := x.vpn
	x.vpn, x.vpnErr = status, errText
	var start, stop bool
	if status == "on" && was != "on" {
		start = true
	}
	if status != "on" && x.cancel != nil {
		stop = true
	}
	x.mu.Unlock()
	if stop {
		x.disconnect()
	}
	if start {
		x.connect()
	}
	x.push()
}

func (x *bridge) connect() {
	c := mihomo.NewUnix(filepath.Join(x.dir, socketName))
	ctx, cancel := context.WithCancel(context.Background())
	x.mu.Lock()
	x.client, x.cancel = c, cancel
	x.mu.Unlock()
	x.tests.Forget() // a core just started has no results
	x.carry.Drop()   // and the nodes may be other ones since the last
	go x.mon.Run(ctx, c)
	go func() {
		// The core answers a moment after the tunnel reports connected.
		for range 20 {
			if ctx.Err() != nil {
				return
			}
			if x.refresh(ctx) == nil {
				_ = x.pointGlobal(ctx, c)
				x.push()
				x.measure(ctx)
				return
			}
			time.Sleep(300 * time.Millisecond)
		}
	}()
}

// measure tests every node once. The auto groups are lazy and start on the
// first node, which in many subscriptions is a fake one saying how much
// traffic is left, with no place and no flag. It is each provider's own
// check, and those of an imported config's own node providers, which have
// no p- provider of bowel's.
func (x *bridge) measure(ctx context.Context) {
	var names []string
	for _, p := range x.store.List() {
		if p.Enabled {
			names = append(names, "p-"+p.ID)
		}
	}
	if im := x.importedNow(); im != nil {
		names = append(names, im.ProviderNames()...)
	}
	x.sweeps.Now(ctx, names)
	if x.refresh(ctx) == nil {
		x.push()
	}
	x.locateExits()
}

func (x *bridge) disconnect() {
	x.mu.Lock()
	cancel := x.cancel
	x.client, x.cancel, x.proxies, x.provNodes = nil, nil, nil, nil
	x.lastNode, x.switched = map[string]string{}, nil
	x.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (x *bridge) refresh(ctx context.Context) error {
	x.mu.Lock()
	c := x.client
	x.mu.Unlock()
	if c == nil {
		return fmt.Errorf("not connected")
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	px, err := c.Proxies(ctx)
	if err != nil {
		return err
	}
	pv, err := c.ProxyProviders(ctx)
	if err != nil {
		return err
	}
	im := x.importedNow()
	nodes, home, found := map[string][]string{}, map[string]string{}, map[string]mihomo.Proxy{}
	for name, p := range pv {
		id, ok := strings.CutPrefix(name, "p-")
		if im != nil && slices.Contains(im.ProviderNames(), name) { // the nodes of a source's own provider count as its
			id, ok = x.set.Get().ImportedRouting, true
		}
		if !ok {
			continue
		}
		for _, n := range p.Proxies {
			nodes[id] = append(nodes[id], n.Name)
			// /proxies has the groups only: a node and its tests are here.
			found[n.Name] = n
			home[n.Name] = name
		}
	}
	x.carry.Fill(found)
	maps.Copy(px, found)
	version := ""
	x.mu.Lock()
	known := x.version != ""
	x.mu.Unlock()
	if !known {
		if v, err := c.Version(ctx); err == nil {
			version = v.Version
		}
	}
	x.noteWaiting(ctx, c, im, pv)
	x.refused.Note(px)
	all := x.routes()
	x.mu.Lock()
	x.proxies, x.provNodes, x.nodeHome = px, nodes, home
	if version != "" {
		x.version = version
	}
	if im == nil { // an imported config's groups switch by their own rules
		x.noticeSwitchesLocked(all, x.set.Get())
	}
	x.mu.Unlock()
	return nil
}

// noticeSwitchesLocked records a route's automatic group moving off a failed
// node, which the 代理 page says for a while.
func (x *bridge) noticeSwitchesLocked(all []routes.Route, s settings.Settings) {
	for _, r := range all {
		if r.Direct {
			continue
		}
		n := currentNode(x.proxies, r)
		prev := x.lastNode[r.ID]
		x.lastNode[r.ID] = n
		if now := x.proxies[routes.Group(r)].Now; prev == "" || prev == n || (now != routes.Auto(r) && now != routes.Backup(r)) {
			continue
		}
		if speed.Failed(x.proxies[prev].HistoryOf(s.TargetsOf(r.ID)[0].URL)) {
			x.switched = &switchNote{route: r.ID, from: display(prev), to: display(n), at: time.Now()}
		}
	}
}

// loop is the one-second heartbeat of the interface.
func (x *bridge) loop() {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	n := 0
	for range t.C {
		n++
		x.tick()
		if n%5 == 0 {
			x.mu.Lock()
			real := x.client != nil
			x.mu.Unlock()
			if real && x.refresh(context.Background()) == nil {
				x.push()
				x.keepMeasured()
				go x.locateExits()
			}
		}
		if n%60 == 1 {
			go x.autoUpdate()
			go x.locateYou()
		}
	}
}

func (x *bridge) tick() {
	began := time.Now()
	x.mu.Lock()
	want := x.wantConns
	x.mu.Unlock()

	s := x.mon.Now()
	tk := tickData{Down: s.Down, Up: s.Up, Active: s.Active, TodayDown: s.TodayDown, TodayUp: s.TodayUp, MonthDown: s.MonthDown, ByRoute: map[string]int64{}}
	for _, r := range x.routes() {
		tk.ByRoute[r.ID] = s.ByGroup[routes.Group(r)]
	}
	sp := x.mon.Split()
	tk.ProxyDown, tk.ProxyUp, tk.DirectDown, tk.DirectUp = sp.ProxyDown, sp.ProxyUp, sp.DirectDown, sp.DirectUp
	tk.Today = x.todayShare(s.GroupBytes)
	tk.Ranges = x.trafficRanges(began)
	var conns []connData
	if want {
		conns = x.realConns()
	}
	x.mu.Lock()
	tk.GoNanos, tk.PrevBytes = x.pushNanos, x.pushBytes
	x.mu.Unlock()
	tk.SentMs = time.Now().UnixMilli()
	tick, _ := json.Marshal(tk)
	x.sink.Emit("tick", string(tick))
	size := len(tick)
	if want {
		data, _ := json.Marshal(conns)
		x.sink.Emit("conns", string(data))
		size += len(data)
	}
	x.mu.Lock()
	x.pushNanos, x.pushBytes = time.Since(began).Nanoseconds(), size
	x.mu.Unlock()
}

func (x *bridge) realConns() []connData {
	list := x.mon.Conns()
	out := make([]connData, 0, len(list))
	byGroup := map[string]string{}
	all := x.routes()
	for _, r := range all {
		byGroup[routes.Group(r)] = r.ID
	}
	for _, c := range list {
		cv := connData{ID: c.ID, Host: c.Host, Status: c.Status, DownRate: c.DownRate, UpRate: c.UpRate, Start: c.Start.UnixMilli(),
			Rule: ruleWords(all, c.Rule, c.Payload), RuleType: c.Rule, Payload: c.Payload, IP: c.IP, Port: c.Port, Net: strings.ToUpper(c.Network), Down: c.Down, Up: c.Up, Err: c.Error}
		if !c.End.IsZero() {
			cv.End = c.End.UnixMilli()
		}
		if n := len(c.Chains); n > 0 {
			cv.Route = byGroup[c.Chains[n-1]]
			cv.Node = display(c.Chains[0])
			if c.Chains[n-1] == monitor.Reject { // refused by a rule: no node was used
				cv.Route, cv.Node = routes.Reject, ""
			}
		}
		out = append(out, cv)
	}
	return out
}

func (x *bridge) push() {
	v := x.view()
	data, _ := json.Marshal(v)
	x.sink.Emit("view", string(data))
}

// Call runs one request from the interface. payload and the result are JSON.
func Call(method, payload string) (string, error) {
	if method == "ping" {
		// The latency probe does nothing else, on purpose.
		return payload, nil
	}
	if method == "qr" {
		// Needs nothing started, so the receive sheet shows its code
		// whatever state the core is in.
		var args struct {
			Input string `json:"input"`
		}
		if err := json.Unmarshal([]byte(payload), &args); err != nil {
			return "", err
		}
		return encode(qrData(args.Input))
	}
	if method == "parseLink" {
		// A bowel:// link Android opened the app with, read before the core
		// is up: the app asks before adding, and adds through addProvider.
		var args struct {
			Input string `json:"input"`
		}
		if err := json.Unmarshal([]byte(payload), &args); err != nil {
			return "", err
		}
		return encode(parseLink(args.Input))
	}
	if r, ok, err := skinCall(method, payload); ok {
		// The skin gallery needs nothing started either (skins.go).
		return r, err
	}
	bMu.Lock()
	x := b
	bMu.Unlock()
	if x == nil {
		return "", fmt.Errorf("bridge not started")
	}
	var args callArgs
	if payload != "" {
		if err := json.Unmarshal([]byte(payload), &args); err != nil {
			return "", err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	switch method {
	case "view":
		return encode(x.view())
	case "conns":
		x.mu.Lock()
		x.wantConns = args.On
		x.mu.Unlock()
		return "null", nil
	case "setMode":
		return "null", x.setMode(ctx, args.Mode)
	case "select":
		return "null", x.selectNode(ctx, args.Route, args.Node)
	case "addProvider":
		return "null", x.addProvider(ctx, args.Input)
	case "prepareTunnel":
		return "null", x.prepareTunnel()
	case "addFile":
		return "null", x.addFile(ctx, args.Path)
	case "updateProvider":
		return "null", x.updateProvider(ctx, args.ID)
	case "updateAll":
		return encode(x.updateAll())
	case "renameProvider":
		return "null", x.renameProvider(ctx, args.ID, args.Name)
	case "moveProvider":
		return "null", x.moveProvider(ctx, args.ID, args.To)
	case "useRouting": // a provider's own groups and rules, or bowel's for ""
		return "null", x.setImportedRouting(ctx, args.ID)
	case "selectMember": // a member of an imported config's group
		return "null", x.selectMember(ctx, args.Name, args.Node)
	case "segments": // what a composite node's form offers
		return encode(x.segments())
	case "addComposite":
		id, err := x.addComposite(ctx, args.Chain, args.Input)
		if err != nil {
			return "", err
		}
		return encode(map[string]string{"id": id})
	case "editComposite":
		return "null", x.editComposite(ctx, args.ID, args.Chain, args.Input)
	case "deleteProvider":
		return "null", x.deleteProvider(ctx, args.ID)
	case "hideNode":
		picked, err := x.hideNode(ctx, args.Node, true)
		if err != nil {
			return "", err
		}
		return encode(picked)
	case "restoreNode": // by the Provider and the name its Hidden lists
		_, err := x.hideNode(ctx, args.Name+core.NodeSep+args.ID, false)
		return "null", err
	case "setProviderEnabled":
		return "null", x.setProviderEnabled(ctx, args.ID, args.On)
	case "setAutoUpdate":
		return "null", x.setAutoUpdate(args.ID, args.intervalMinutes())
	case "shareProvider":
		return encode(x.shareProvider(args.ID))
	case "decodeQR":
		return encode(decodeQR(args.Path))
	case "testRoute":
		return "null", x.testRoute(ctx, args.Route)
	case "testProvider":
		return "null", x.testProvider(ctx, args.ID)
	case "closeConn":
		return "null", x.closeConn(ctx, args.ID)
	case "closeConns":
		return "null", x.closeConns(ctx, args.IDs)
	case "addRule":
		return "null", x.addRule(ctx, args.Host, args.Route)
	case "logs":
		return encode(x.logs())
	case "routing":
		return encode(x.routing())
	case "routeOp":
		return "null", x.routeOp(ctx, args)
	case "checkRuleSet":
		d, err := x.checkRuleSet(ctx, args)
		if err != nil {
			return "", err
		}
		return encode(d)
	case "importRuleSet":
		id, err := x.importRuleSet(ctx, args)
		if err != nil {
			return "", err
		}
		return encode(map[string]string{"id": id})
	case "updateRuleSet":
		return "null", x.updateRuleSet(ctx, args.ID)
	case "explain":
		return encode(x.explain(args.Host))
	case "parseRule":
		return encode(parseRule(args.Kind, args.Text))
	case "ruleHome":
		return encode(x.ruleHome(args.Kind, args.Text))
	case "setTargets":
		return "null", x.setTargets(ctx, args.Route, args.Targets)
	case "testSites":
		return "null", x.testSites(ctx, args.Route)
	case "viewing": // what the interface shows now, to keep tested; nothing when it shows none
		x.setViewing(args.Nodes, args.Sites)
		return "null", nil
	case "settings":
		return encode(x.settingsData())
	case "setLanguage":
		return "null", x.setLanguage(args.Name)
	case "setSettings":
		return "null", x.setSettings(ctx, args.Patch)
	case "resetCore":
		return "null", x.resetCore(ctx)
	case "flushDNS":
		return "null", x.flushDNS(ctx)
	case "updateGeo":
		return "null", x.updateGeo()
	case "setLan": // share the proxy with the LAN, or stop
		return "null", x.setLan(ctx, args.On)
	case "setLanLogin": // a user name and password of the user's own
		return "null", x.setLanLogin(ctx, args.User, args.Password)
	case "renewLan": // a new password for it
		return "null", x.renewLan(ctx)
	case "tailnet":
		return encode(x.tailnet())
	case "tailnetLogin":
		d, err := x.tailnetLogin(ctx)
		if err != nil {
			return "", err
		}
		return encode(d)
	case "tailnetKick":
		x.tailnetAutoStart()
		return "null", nil
	case "tailnetLogout":
		return "null", x.tailnetLogout(ctx)
	case "checkUpdate":
		d, err := x.checkUpdate(ctx, args.Version)
		if err != nil {
			return "", err
		}
		return encode(d)
	case "webdav":
		return encode(x.webdavData())
	case "setWebdav":
		return "null", x.saveWebdav(args.Webdav)
	case "webdavBackup":
		name, n, err := x.webdavBackup(ctx)
		if err != nil {
			return "", err
		}
		return encode(map[string]any{"name": name, "bytes": n})
	case "webdavRestore":
		if err := x.webdavRestore(ctx, args.Mode); err != nil {
			return "", err
		}
		return encode(map[string]any{"ok": true})
	case "webdavPreview":
		v, err := x.webdavPreview(ctx, args.Mode)
		if err != nil {
			return "", err
		}
		return encode(v)
	case "bundlePreview":
		v, err := x.bundlePreview(ctx, args.Path, args.Password, args.Mode)
		if err != nil {
			return "", err
		}
		return encode(v)
	case "exportBundle":
		p, n, err := x.exportBundle(args.Password)
		if err != nil {
			return "", err
		}
		return encode(map[string]any{"path": p, "bytes": n})
	case "importBundleFile":
		if err := x.importBundleFile(ctx, args.Path, args.Password, args.Mode); err != nil {
			return "", err
		}
		return encode(map[string]any{"ok": true})
	case "nearbyStart":
		return encodeErr(x.nearbyStart(args.Kind, args.Name))
	case "nearbyInfo":
		return encode(x.nearbyInfo())
	case "nearbySetName":
		return encodeErr(x.nearbySetName(args.Name))
	case "nearbyHello":
		return encodeErr(nearbyHello(ctx, args.Input))
	case "nearbySend":
		return "null", x.nearbySend(args.Host, args.Via, args.Name)
	case "nearbyCancel":
		x.nearbyCancel()
		return "null", nil
	case "nearbyAnswer":
		return "null", x.nearbyAnswer(args.ID, args.Op)
	case "undoImport":
		if err := x.undoImport(ctx); err != nil {
			return "", err
		}
		return encode(map[string]any{"ok": true})
	}
	return "", fmt.Errorf("unknown method %q", method)
}

// intervalMinutes is setAutoUpdate's interval: its minutes when given, the
// hours of an interface that knows no other when not.
func (a callArgs) intervalMinutes() int {
	if a.Minutes != 0 {
		return a.Minutes
	}
	return a.Hours * 60
}

type callArgs struct {
	Mode      string          `json:"mode"`
	Via       string          `json:"via"`
	Route     string          `json:"route"`
	Node      string          `json:"node"`
	Input     string          `json:"input"`
	On        bool            `json:"on"`
	ID        string          `json:"id"`
	IDs       []string        `json:"ids"`
	Name      string          `json:"name"`
	Path      string          `json:"path"`
	Host      string          `json:"host"`
	Hours     int             `json:"hours"`
	Minutes   int             `json:"minutes"`
	Op        string          `json:"op"`
	To        string          `json:"to"`
	Drop      bool            `json:"drop"` // deleteGroup's: the user's rules and services in it go too
	Text      string          `json:"text"`
	Kind      string          `json:"kind"`
	Service   string          `json:"service"`
	Regions   []string        `json:"regions"`
	Providers []string        `json:"providers"`
	Except    *bool           `json:"exceptProviders"` // setScope's: Providers are left out; unsent keeps it
	PickNodes *[]string       `json:"pickNodes"`       // setScope's: the nodes Auto picks among; unsent keeps them
	Order     []string        `json:"order"`
	Targets   []routes.Target `json:"targets"`
	Patch     json.RawMessage `json:"patch"`
	Version   string          `json:"version"`

	PickNodesExcept *bool `json:"pickNodesExcept"`

	// Old is the rule editRule changes, as stored.
	Old routes.UserRule `json:"old"`
	// Resolve is addRule's and setResolve's: a rule of addresses looks
	// names up to match (routes.UserRule.Resolve).
	Resolve bool `json:"resolve"`
	// Nodes and Sites are what "viewing" says the interface shows.
	Nodes []shownNode `json:"nodes"`
	Sites string      `json:"sites"`
	// Webdav is setWebdav's: the server, account and folders to keep.
	Webdav webdavSettings `json:"webdav"`
	// User and Password are setLanLogin's; Password also seals an exported
	// file and opens an imported one.
	User     string `json:"user"`
	Password string `json:"password"`
	// Chain is what addComposite and editComposite make a composite node
	// of; Input is then its landing's link, when Chain takes none.
	Chain provider.Chain `json:"chain"`
}

func encodeErr[T any](v T, err error) (string, error) {
	if err != nil {
		return "", err
	}
	return encode(v)
}

func encode(v any) (string, error) {
	data, err := json.Marshal(v)
	return string(data), err
}

func (x *bridge) setMode(ctx context.Context, mode string) error {
	x.setMu.Lock()
	defer x.setMu.Unlock()
	s, err := x.set.Update(func(s *settings.Settings) { s.Mode = mode })
	if err != nil {
		return err
	}
	if c, _ := x.core(); c != nil {
		// With the tailnet's rules the core stays in rule mode, and the mode
		// is the list's last line (core.BuildConfig): it takes a new config.
		// So it does with an exit lock, whose groups keep their rules in
		// every mode.
		if !tailnetOverlay(s.Tailnet).Empty() || s.ImportedRouting == "" && s.Routing.AnyLocked() {
			err = x.reload(ctx, c)
		} else {
			err = c.Patch(ctx, map[string]any{"mode": mode})
		}
		if err != nil {
			return err
		}
		_ = x.pointGlobal(ctx, c)
		_ = c.CloseAllConnections(ctx) // old connections keep their old route otherwise
		_ = x.refresh(ctx)
	}
	x.push()
	return nil
}

// routes are the route groups as the user has them now, built once per
// change: bowel's, or those of the imported config in use.
func (x *bridge) routes() []routes.Route {
	gen := x.set.Gen()
	im := x.importedNow()
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.routesNow == nil || x.routesAt != gen || x.routesIm != im {
		if im != nil {
			x.routesNow = im.Routes()
		} else {
			s := x.set.Get()
			x.routesNow = routes.Build(s.Routing, s.Rules)
		}
		x.routesAt, x.routesIm = gen, im
	}
	return x.routesNow
}

func (x *bridge) route(id string) (routes.Route, error) {
	all := x.routes()
	if i := slices.IndexFunc(all, func(r routes.Route) bool { return r.ID == id }); i >= 0 {
		return all[i], nil
	}
	return routes.Route{}, errors.New(i18n.T("没有这条路由", "No such route"))
}

// selectNode makes a group's strategy that one node, or the fastest for "".
func (x *bridge) selectNode(ctx context.Context, routeID, node string) error {
	r, err := x.route(routeID)
	if err != nil {
		return err
	}
	if x.importedNow() != nil {
		if r.Direct {
			return errors.New(i18n.T("没有这条路由", "No such route"))
		}
		return x.selectMember(ctx, routes.Group(r), x.sourceName(node))
	}
	return x.change(ctx, func(s *settings.Settings) { s.Routing.PickNode(routeID, node) })
}

// change edits the settings with fn, as one step: checked, saved, and made
// the core's. If the core refuses the result, the old settings come back.
func (x *bridge) change(ctx context.Context, fn func(*settings.Settings)) error {
	return x.changeErr(ctx, func(s *settings.Settings) error {
		fn(s)
		return nil
	})
}

func (x *bridge) changeErr(ctx context.Context, fn func(*settings.Settings) error) error {
	x.setMu.Lock()
	defer x.setMu.Unlock()
	old := x.set.Get()
	next := old.Clone()
	if err := fn(&next); err != nil {
		return err
	}
	if err := next.Validate(); err != nil {
		return err
	}
	if _, err := x.set.Update(func(s *settings.Settings) { *s = next }); err != nil {
		return err
	}
	if c, _ := x.core(); c != nil {
		if !coreSame(old, next) {
			if err := x.reloadNodes(ctx, c, routingOnly(old, next)); err != nil {
				_, _ = x.set.Update(func(s *settings.Settings) { *s = old })
				_ = x.writeConfig()
				x.push()
				return err
			}
		}
		_ = x.followPolicies(ctx, c)
		_ = x.pointGlobal(ctx, c)
		_ = x.refresh(ctx)
	}
	x.push()
	return nil
}

// applyConfig makes the core use the Providers as they are now.
func (x *bridge) applyConfig(ctx context.Context) error {
	x.setMu.Lock()
	defer x.setMu.Unlock()
	if c, _ := x.core(); c != nil {
		if err := x.reload(ctx, c); err != nil {
			x.push()
			return err
		}
		_ = x.followPolicies(ctx, c)
		_ = x.pointGlobal(ctx, c)
		_ = x.refresh(ctx)
		x.tailnetAutoStart()
	}
	x.push()
	return nil
}

// autoUpdate refreshes the subscriptions and the rule sets that are due. The
// app only runs while it is open, so what fell due meanwhile is done on the
// next opening.
func (x *bridge) autoUpdate() {
	x.mu.Lock()
	busy := x.updating
	x.updating = true
	x.mu.Unlock()
	if busy {
		return
	}
	defer func() {
		x.mu.Lock()
		x.updating = false
		x.mu.Unlock()
	}()
	x.updateDue(time.Now())
	x.updateRuleSets(time.Now())
}

// updateDue downloads the subscriptions due at now, and has the core load
// them only if one came back different: loading is a reload of its config,
// which tests every node again and closes the connections through a
// subscription's nodes, too much for one checked each half hour that says
// what it said (#460). It reports whether the config was applied.
func (x *bridge) updateDue(now time.Time) bool {
	ids := x.store.Due(now)
	if len(ids) == 0 {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	changed := false
	for _, id := range ids {
		_, diff, _ := x.store.UpdateChanged(ctx, x.httpClient(), id)
		changed = changed || diff
	}
	if changed {
		_ = x.applyConfig(ctx)
	} else {
		x.push() // when it was updated, its usage, or why it failed
	}
	return changed
}

func (x *bridge) addProvider(ctx context.Context, input string) error {
	if _, err := x.store.Add(ctx, x.httpClient(), input); err != nil {
		return err
	}
	return x.applyConfig(ctx)
}

// prepareTunnel writes the config the extension or service starts from.
func (x *bridge) prepareTunnel() error {
	if !slices.ContainsFunc(x.store.List(), func(p provider.Provider) bool { return p.Enabled }) {
		return errors.New(i18n.T("还没有 Provider", "No Provider yet"))
	}
	return x.writeConfig()
}

// writeConfig writes config.yaml for the tunnel: bowel's own config, with
// the desktop-only parts replaced by what a phone's VPN needs.
func (x *bridge) writeConfig() error {
	cfg, err := x.config(x.set.Get(), x.importedNow())
	if err != nil {
		return err
	}
	out, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(x.dir, "config.yaml"), out, 0o600)
}

// config is the tunnel's config for s, with im's routing when that is set.
func (x *bridge) config(s settings.Settings, im *core.Imported) (map[string]any, error) {
	refs := []core.ProviderRef{}
	var entries []core.Entry
	for _, p := range x.store.List() {
		if !p.Enabled {
			continue
		}
		if p.Chain != nil {
			// A composite node, as on the desktop (App.buildConfig): its
			// landing dials out through its entry group. One that can't
			// carry anything is left out; its row says why.
			if _, err := x.store.SyncLanding(p.ID); err != nil {
				log.Println("composite node", p.ID+":", err)
			}
			if x.store.Problem(p.ID) != "" {
				continue
			}
			refs = append(refs, core.ProviderRef{ID: p.ID, Path: x.store.Path(p.ID), Only: []string{p.Chain.Landing}, Via: core.EntryGroup(p.ID)})
			entries = append(entries, core.Entry{ID: p.ID, Provider: p.Chain.EntryFrom, Nodes: x.store.EntryNodes(p.ID), Fastest: p.Chain.Entry == ""})
			continue
		}
		// As on the desktop (App.buildConfig): inline proxy-providers are a
		// config's nodes unless its routing, which brings them, is in use.
		ref := core.ProviderRef{ID: p.ID, Path: x.store.Path(p.ID), Hidden: p.Hidden}
		if im == nil || s.ImportedRouting != p.ID {
			ref.Payload = x.store.Payload(p.ID)
		}
		if ref.Payload != nil || x.store.OwnNodes(p.ID) {
			refs = append(refs, ref)
		}
	}
	all := routes.Build(s.Routing, s.Rules)
	scopes, orders := x.nodeLists(all)
	opts := s.Options.Clone()
	opts.FindProcess, opts.Interface = "off", ""
	if routes.AppRules {
		// Asked only for the connections a rule for an app looks at.
		opts.FindProcess = "strict"
	}
	if opts.IPv6 == core.IPv6Auto {
		opts.IPv6 = core.IPv6On // nothing here reads the network: as it always was
	}
	raw, err := core.BuildConfig(core.Input{
		Providers: refs, Entries: entries, Routes: all, UserRules: routes.Active(all, s.Rules), RuleSets: x.ruleSetRefs(s), Scopes: scopes, Orders: orders,
		Mode: s.Mode, Tun: true, LogLevel: s.LogLevel, MixedPort: s.MixedPort, AllowLan: lanShared(s), TestURL: s.TestURL, MainURLs: mainURLs(s), ProbePort: probePort, Options: opts,
		Dev: tailnetOverlay(s.Tailnet), Imported: im,
	})
	if err != nil {
		return nil, err
	}
	var cfg map[string]any
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return nil, err
	}
	tun := cfg["tun"].(map[string]any)
	tun["stack"], tun["mtu"] = "gvisor", 1500
	tun["auto-route"], tun["auto-detect-interface"], tun["strict-route"] = false, false, false
	tun["inet4-address"] = []string{"198.18.0.1/30"}
	tun["dns-hijack"] = []string{"any:53"}
	// A reload has to name the descriptor the running core was started with.
	// Without it the core drops the TUN and can't open another. Whoever
	// starts the core next writes its own number over this one.
	if fd, ok := x.tunFD(); ok {
		tun["file-descriptor"] = fd
	}
	if !lanShared(s) {
		// Nothing on the phone needs the port: apps go by the TUN.
		delete(cfg, "mixed-port")
	}
	addTailnetListener(cfg, s.Tailnet)
	addSelfListener(cfg)
	if err := x.lockProbe(cfg); err != nil {
		return nil, err
	}
	if runtime.GOOS == "ios" {
		// The extension has little memory; the rule data ships with the app.
		cfg["geo-auto-update"] = false
	}
	return cfg, nil
}

// tunFD is the TUN descriptor the service or extension last started the core with.
func (x *bridge) tunFD() (int, bool) {
	raw, err := os.ReadFile(filepath.Join(x.dir, tunFDFile))
	if err != nil {
		return 0, false
	}
	fd, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	return fd, err == nil
}

func (x *bridge) core() (*mihomo.Client, error) {
	x.mu.Lock()
	c := x.client
	x.mu.Unlock()
	if c == nil {
		return nil, errors.New(i18n.T("未接管时不能这样做", "Turn Bowel on first"))
	}
	return c, nil
}

func (x *bridge) addFile(ctx context.Context, path string) error {
	if _, err := x.store.AddFile(path); err != nil {
		return err
	}
	return x.applyConfig(ctx)
}

func (x *bridge) updateProvider(ctx context.Context, id string) error {
	if _, err := x.store.Update(ctx, x.httpClient(), id); err != nil {
		x.push()
		return err
	}
	return x.applyConfig(ctx)
}

// updateAll refreshes every enabled subscription; it says how many failed.
func (x *bridge) updateAll() int {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	failed := 0
	for _, p := range x.store.List() {
		if p.Kind != provider.Subscription || !p.Enabled {
			continue
		}
		if _, err := x.store.Update(ctx, x.httpClient(), p.ID); err != nil {
			failed++
		}
	}
	_ = x.applyConfig(ctx)
	return failed
}

func (x *bridge) renameProvider(ctx context.Context, id, name string) error {
	p, err := x.store.Rename(id, name)
	if err != nil {
		return err
	}
	// A config's local file is found by its name: one in use may have just
	// gained or lost its file.
	if p.Kind == provider.File && x.set.Get().ImportedRouting != "" {
		return x.applyConfig(ctx)
	}
	x.push()
	return nil
}

// moveProvider gives provider id the place of provider to, as on the
// desktop (App.moveProvider): their order is that of the nodes everywhere,
// the core's groups too.
func (x *bridge) moveProvider(ctx context.Context, id, to string) error {
	moved, err := x.store.Move(id, to)
	if err != nil || !moved {
		return err
	}
	return x.applyConfig(ctx)
}

func (x *bridge) deleteProvider(ctx context.Context, id string) error {
	if err := x.store.Delete(id); err != nil {
		return err
	}
	if x.set.Get().ImportedRouting == id { // deleting it ends the choice
		if _, err := x.set.Update(func(s *settings.Settings) { s.ImportedRouting = "" }); err != nil {
			return err
		}
	}
	return x.applyConfig(ctx)
}

// hideNode removes node (its full name) from its provider, or with hide
// false brings it back; it stays removed through the provider's updates, as
// on the desktop (App.hideNode). With hide, it answers the titles of the
// route groups that picked the node by hand, which are left as they are.
func (x *bridge) hideNode(ctx context.Context, node string, hide bool) ([]string, error) {
	i := strings.LastIndex(node, core.NodeSep)
	if i < 0 {
		return nil, fmt.Errorf(i18n.T("「%s」不是来自 Provider 的节点", "%s is no Provider's node"), node)
	}
	id, name := node[i+len(core.NodeSep):], node[:i]
	if _, err := x.store.Hide(id, name, hide); err != nil {
		return nil, err
	}
	picked := []string{}
	if hide {
		for _, r := range x.routes() {
			q := r.Policy
			if q.Fixed == node || slices.Contains(q.Order, node) || (!q.ExceptNodes && slices.Contains(q.Nodes, node)) {
				picked = append(picked, routes.Title(r))
			}
		}
	}
	return picked, x.applyConfig(ctx)
}

func (x *bridge) setProviderEnabled(ctx context.Context, id string, on bool) error {
	if _, err := x.store.SetEnabled(id, on); err != nil {
		return err
	}
	return x.applyConfig(ctx)
}

func (x *bridge) setAutoUpdate(id string, minutes int) error {
	if _, err := x.store.SetAutoUpdateMinutes(id, minutes); err != nil {
		return err
	}
	x.push()
	return nil
}

// testRoute tests, now, what a route's page shows: each node the route can
// use on its main target, one request per node and a few at a time, and the
// route's other sites through the node it uses. Tests ctx does not wait for
// go on, and the view has their results when the last is over.
func (x *bridge) testRoute(ctx context.Context, routeID string) error {
	if _, err := x.core(); err != nil {
		return err
	}
	r, err := x.route(routeID)
	if err != nil {
		return err
	}
	if !r.NodeGroups() {
		return errors.New(i18n.T("没有这条路由", "No such route"))
	}
	im := x.importedNow()
	x.mu.Lock()
	px, prov := x.proxies, x.provNodes
	x.mu.Unlock()
	targets := x.set.Get().TargetsOf(routeID)
	list := speed.OfRoute(px, r, targets[0].URL)
	if n := x.nodeOf(px, prov, r, im); providerOf(n) != "" {
		for _, t := range targets[1:] {
			list = append(list, speed.Target{Node: n, URL: t.URL})
		}
	}
	x.tests.Now(ctx, list)
	x.readTests()
	return nil
}

// testProvider runs a provider's own check, once however many ask. The
// row of a config in use lists its own node providers' nodes too, which
// have no p- provider of bowel's: theirs are run with it.
func (x *bridge) testProvider(ctx context.Context, id string) error {
	if _, err := x.core(); err != nil {
		return err
	}
	names := []string{"p-" + id}
	if im := x.importedNow(); im != nil && x.set.Get().ImportedRouting == id {
		names = append(names, im.ProviderNames()...)
	}
	x.sweeps.Now(ctx, names)
	x.readTests()
	return nil
}

func (x *bridge) closeConns(ctx context.Context, ids []string) error {
	c, err := x.core()
	if err != nil {
		return err
	}
	var first error
	for _, id := range ids {
		if err := c.CloseConnection(ctx, id); err != nil && first == nil {
			first = err
		}
	}
	x.mon.Wake()
	return first
}

func (x *bridge) closeConn(ctx context.Context, id string) error {
	c, err := x.core()
	if err != nil {
		return err
	}
	return c.CloseConnection(ctx, id)
}

// addRule sends a domain and everything under it to a route, ahead of the
// template's rules, and closes what it matches that goes elsewhere.
func (x *bridge) addRule(ctx context.Context, host, routeID string) error {
	if err := x.rulesEditable(); err != nil {
		return err
	}
	r, err := routes.ParseRule(routes.KindSuffix, host, routeID)
	if err != nil {
		return err
	}
	return x.setRule(ctx, r, false)
}

func (x *bridge) reload(ctx context.Context, c *mihomo.Client) error {
	return x.reloadNodes(ctx, c, false)
}

// reloadNodes is reload; sameNodes says that every node stays as it was,
// as when 勾选自动选择的节点 ticks one: the tests of them the view shows are
// kept, which the core drops with its old providers. Were they dropped,
// every node would read as not tested and the list would move while the
// user picks (#282).
func (x *bridge) reloadNodes(ctx context.Context, c *mihomo.Client, sameNodes bool) error {
	if sameNodes {
		x.mu.Lock()
		shown := make(map[string]mihomo.Proxy, len(x.nodeHome))
		for name := range x.nodeHome {
			shown[name] = x.proxies[name]
		}
		x.mu.Unlock()
		x.carry.Keep(shown)
	}
	path := filepath.Join(x.dir, "config.yaml")
	looked := findsApps(path) // the config the core has now
	if err := x.writeConfig(); err != nil {
		return err
	}
	err := c.Reload(ctx, path)
	if err != nil || !sameNodes {
		x.carry.Drop() // the nodes may be other ones now
	}
	x.tests.Forget() // the core has none of its results any more, but what carry holds
	if err == nil && !looked && findsApps(path) {
		x.closeUnlooked(ctx, c)
	}
	return err
}

func (x *bridge) logs() []logData {
	out := []logData{}
	list := x.mon.Logs(0)
	for i := len(list) - 1; i >= 0; i-- {
		l := list[i]
		level := "info"
		if l.Level == "warning" || l.Level == "error" {
			level = "warn"
		}
		out = append(out, logData{Time: l.Time.UnixMilli(), Level: level, Text: l.Text})
	}
	return out
}

// ruleWords is ruleText, with a rule set by its name: the core only knows
// the file's.
func ruleWords(all []routes.Route, kind, payload string) string {
	if kind == "RuleSet" {
		if sv, ok := routes.FindMatched(all, kind, payload); ok {
			return i18n.T("规则集 ", "Rule set ") + routes.ServiceTitle(sv)
		}
	}
	return ruleText(kind, payload)
}

// ruleText says in words which rule matched a connection.
func ruleText(kind, payload string) string {
	switch kind {
	case "", "Match":
		return i18n.T("未命中，归其他流量", "No rule matched, Other")
	case "ProcessName": // on Android, the app's package
		return fmt.Sprintf(i18n.T("应用 %s", "App %s"), payload)
	case "DomainSuffix":
		return i18n.T("域名后缀 ", "Domain suffix ") + payload
	case "Domain":
		return i18n.T("域名 ", "Domain ") + payload
	case "DomainKeyword":
		return i18n.T("域名关键词 ", "Domain keyword ") + payload
	case "GeoSite":
		return "GeoSite " + payload
	case "GeoIP":
		return "GeoIP " + payload
	case "IPCIDR", "IPCIDR6":
		return i18n.T("IP 段 ", "IP range ") + payload
	}
	return kind + " " + payload
}

func display(node string) string {
	if n, _, ok := strings.Cut(node, core.NodeSep); ok {
		return n
	}
	return node
}

func placeOf(name string) placeData {
	p, ok := geo.FromName(display(name))
	if !ok {
		return placeData{}
	}
	return placeData{Country: p.Country, City: geo.Display(p.City), Flag: p.Flag, Lat: p.Lat, Lon: p.Lon}
}
