package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/locate"
	"github.com/oboo/moho/internal/mihomo"
	"github.com/oboo/moho/internal/provider"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/speed"
)

// tests are a node's results, oldest first, a second apart, the last at end.
func testsAt(end time.Time, delays ...int) []mihomo.History {
	var out []mihomo.History
	for i, d := range delays {
		out = append(out, mihomo.History{Time: end.Add(time.Duration(i-len(delays)+1) * time.Second), Delay: d})
	}
	return out
}

// One slow or failed test asks for another; two in a row move the group. A
// failure from before a quiet stretch says nothing of now.
func TestLimitSays(t *testing.T) {
	now := time.Now()
	for _, c := range []struct {
		name  string
		tests []mihomo.History
		want  limitWord
	}{
		{"not tested", nil, limitKeep},
		{"at the limit", testsAt(now, 300), limitKeep},
		{"over once", testsAt(now, 120, 301), limitAsk},
		{"over, the only test", testsAt(now, 301), limitAsk},
		{"over twice", testsAt(now, 120, 301, 420), limitMove},
		{"over, then well", testsAt(now, 420, 301, 290), limitKeep},
		{"failed once", testsAt(now, 120, 0), limitAsk},
		{"failed twice", testsAt(now, 120, 0, 0), limitMove},
		{"over, then failed", testsAt(now, 120, 400, 0), limitMove},
		{"failed long ago", testsAt(now.Add(-2*time.Hour), 120, 0, 0), limitAsk},
	} {
		if got := limitSays(nil, "n", "u", c.tests, 300, time.Hour, now); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// limitApp is an app without a core whose media group goes by a limit of
// 300 ms, with what makes the core's answer: the node its selector is on
// (auto's when the selector is on the automatic group) and the nodes' tests.
func limitApp(t *testing.T) (a *App, want func(on, auto string, nodes map[string][]mihomo.History) string) {
	t.Helper()
	dir := t.TempDir()
	st, err := settings.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	ps, err := provider.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a = &App{settings: st, providers: ps, dataDir: dir, loc: locate.New(filepath.Join(dir, "loc.json"))}
	if _, err := st.Update(func(s *settings.Settings) {
		s.Routing.ChangePolicy("media", func(q *routes.Policy) { q.Mode, q.MaxDelay = routes.ModeAuto, 300 })
	}); err != nil {
		t.Fatal(err)
	}
	return a, func(on, auto string, nodes map[string][]mihomo.History) string {
		r, s := a.route("media"), st.Get()
		if !r.Policy.ByLimit() {
			t.Fatalf("media policy %+v", r.Policy)
		}
		main := s.TargetsOf("media")[0].URL
		all := []string{routes.Auto(r)}
		px := map[string]mihomo.Proxy{}
		for n, h := range nodes {
			px[n+core.NodeSep+"p"] = mihomo.Proxy{Extra: map[string]mihomo.URLTests{main: {History: h}}}
			all = append(all, n+core.NodeSep+"p")
		}
		slices.Sort(all[1:])
		full := func(n string) string {
			if n == "auto" {
				return routes.Auto(r)
			}
			return n + core.NodeSep + "p"
		}
		px[routes.Group(r)] = mihomo.Proxy{Now: full(on), All: all}
		px[routes.Auto(r)] = mihomo.Proxy{Now: full(auto), All: all[1:]}
		return display(a.limitWant(r, s, px))
	}
}

// Which node a group with a limit should be on.
func TestLimitWant(t *testing.T) {
	now := time.Now()
	old := now.Add(-10 * time.Minute)
	for _, c := range []struct {
		name     string
		on, auto string
		nodes    map[string][]mihomo.History
		want     string // "" leaves it to the automatic group
	}{
		{"kept while others are quicker", "a", "b", map[string][]mihomo.History{"a": testsAt(now, 290), "b": testsAt(now, 20)}, "a"},
		{"kept after one slow test", "a", "b", map[string][]mihomo.History{"a": testsAt(now, 90, 900), "b": testsAt(now, 20)}, "a"},
		{"over twice: the quickest", "a", "b", map[string][]mihomo.History{"a": testsAt(now, 400, 500), "b": testsAt(now, 80), "c": testsAt(now, 40)}, "c"},
		{"down: the quickest, though over the limit", "a", "b", map[string][]mihomo.History{"a": testsAt(now, 0, 0), "b": testsAt(now, 800)}, "b"},
		{"over, the others hardly quicker", "a", "b", map[string][]mihomo.History{"a": testsAt(now, 400, 400), "b": testsAt(now, 380)}, "a"},
		{"over, another much quicker, both over", "a", "b", map[string][]mihomo.History{"a": testsAt(now, 900, 900), "b": testsAt(now, 380)}, "b"},
		{"nothing answers: the line is down", "a", "b", map[string][]mihomo.History{"a": testsAt(now, 90, 0, 0), "b": testsAt(now, 20, 0), "c": testsAt(now, 30, 0)}, "a"},
		{"the others answered only long ago", "a", "b", map[string][]mihomo.History{"a": testsAt(now, 90, 0, 0), "b": testsAt(old, 20)}, "a"},
		{"from the automatic group: its node", "auto", "b", map[string][]mihomo.History{"a": testsAt(now, 20), "b": testsAt(now, 45)}, "b"},
		{"the automatic group's node isn't tested yet", "auto", "b", map[string][]mihomo.History{"a": testsAt(now, 20), "b": nil}, ""},
		{"no nodes yet", "auto", "auto", nil, ""},
	} {
		_, want := limitApp(t)
		if got := want(c.on, c.auto, c.nodes); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}

	// A node the range no longer has is left to the automatic group, and one
	// outside it is never moved to.
	a, want := limitApp(t)
	pick := func(names ...string) {
		if _, err := a.settings.Update(func(s *settings.Settings) {
			s.Routing.ChangePolicy("media", func(q *routes.Policy) {
				q.Nodes = nil
				for _, n := range names {
					q.Nodes = append(q.Nodes, n+core.NodeSep+"p")
				}
			})
		}); err != nil {
			t.Fatal(err)
		}
	}
	pick("b", "c")
	if got := want("a", "b", map[string][]mihomo.History{"a": testsAt(now, 50), "b": testsAt(now, 60), "c": testsAt(now, 70)}); got != "" {
		t.Errorf("out of range: %q", got)
	}
	if got := want("b", "b", map[string][]mihomo.History{"a": testsAt(now, 50), "b": testsAt(now, 0, 0), "c": testsAt(now, 70)}); got != "c" {
		t.Errorf("moved to %q, want c: a is out of the range", got)
	}

	// Not on iOS, and not while the group chooses otherwise.
	pick()
	quick := map[string][]mihomo.History{"a": testsAt(now, 50), "b": testsAt(now, 60)}
	was := onIOS
	onIOS = true
	got := want("a", "b", quick)
	onIOS = was
	if got != "" {
		t.Errorf("on iOS: %q", got)
	}
	for _, q := range []routes.Policy{{Mode: routes.ModeFixed, MaxDelay: 300}, {Mode: routes.ModeAuto, MaxDelay: 300, DownloadEvery: 6}, {Mode: routes.ModeAuto, MaxDelay: 300, Follow: true}, {Mode: routes.ModeAuto}} {
		if q.ByLimit() {
			t.Errorf("by a limit: %+v", q)
		}
	}
}

// The nodes tested along with the one in use: those that answered last, the
// quickest first, then the ones tested longest ago, so that a list whose
// first are all down is gone through.
func TestLimitRound(t *testing.T) {
	now, r := time.Now(), routes.Route{ID: "media", Name: "M"}
	px := map[string]mihomo.Proxy{}
	var all []string
	add := func(n string, h ...mihomo.History) {
		n += core.NodeSep + "p"
		all = append(all, n)
		px[n] = mihomo.Proxy{Extra: map[string]mihomo.URLTests{"u": {History: h}}}
	}
	add("held", testsAt(now, 0)...)
	add("slow", testsAt(now, 300)...)
	add("quick", testsAt(now, 30)...)
	add("out", testsAt(now, 10)...)
	for i := range 6 {
		add(fmt.Sprint("dead", i), testsAt(now.Add(-time.Duration(i)*time.Minute), 0)...)
	}
	px[routes.Group(r)] = mihomo.Proxy{All: append([]string{routes.Auto(r)}, all...)}
	var got []string
	for _, k := range limitRound(px, r, "held"+core.NodeSep+"p", "u", func(n string) bool { return display(n) != "out" }) {
		got = append(got, display(k.Node))
	}
	if want := []string{"quick", "slow", "dead5", "dead4", "dead3"}; !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}

// slowExit is a node whose answers take as long as its delay says, in ms;
// below 0 it refuses every connection, as one that is down. Every answer
// is late, not only the first: with unified-delay the core counts the
// second.
func slowExit(t *testing.T, upstream string) (port int, delay *atomic.Int64) {
	t.Helper()
	delay = new(atomic.Int64)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		d := delay.Load()
		if r.Method != http.MethodConnect || d < 0 {
			http.Error(w, "no", http.StatusBadGateway)
			return
		}
		up, err := net.Dial("tcp", upstream)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer up.Close()
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = io.WriteString(conn, "HTTP/1.1 200 Connection established\r\n\r\n")
		go func() { _, _ = io.Copy(up, conn) }()
		buf := make([]byte, 16<<10)
		for {
			n, err := up.Read(buf)
			if n > 0 {
				time.Sleep(time.Duration(d) * time.Millisecond)
				if _, werr := conn.Write(buf[:n]); werr != nil {
					return
				}
			}
			if err != nil {
				return
			}
		}
	}))
	t.Cleanup(srv.Close)
	_, p, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ = strconv.Atoi(p)
	return port, delay
}

// TestLimitEndToEnd runs a group with a limit on the real core (issue 776):
// it stays on its node while another is quicker, through one slow test, and
// while nothing answers; it leaves it once it is over the limit twice, or
// down, and the note says why.
func TestLimitEndToEnd(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	t.Cleanup(site.Close)
	_, sitePort, _ := net.SplitHostPort(site.Listener.Addr().String())
	a, _ := routingApp(t, func(s *settings.Settings) {
		s.Hosts = []string{"limit.bowel.test=127.0.0.1"}
		s.DevOff = true
		s.RouteTargets = map[string][]routes.Target{"media": {{Name: "Local", URL: "http://limit.bowel.test:" + sitePort + "/204"}}}
	})
	ctx := context.Background()
	names := []string{"One", "Two", "Three"}
	delays := map[string]*atomic.Int64{}
	list := "proxies:\n"
	for _, n := range names {
		port, d := slowExit(t, site.Listener.Addr().String())
		delays[n] = d
		list += "  - {name: " + n + ", type: http, server: 127.0.0.1, port: " + strconv.Itoa(port) + "}\n"
	}
	set := func(one, two, three int64) {
		delays["One"].Store(one)
		delays["Two"].Store(two)
		delays["Three"].Store(three)
	}
	set(20, 200, 400)
	sub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, list) }))
	t.Cleanup(sub.Close)
	pv, err := a.addProvider(ctx, sub.URL+"/limit")
	if err != nil {
		t.Fatal(err)
	}
	const limit = 600
	if err := a.updateSettings(func(s *settings.Settings) {
		s.Routing.ChangePolicy("media", func(q *routes.Policy) {
			q.Mode, q.Providers, q.MaxDelay = routes.ModeAuto, []string{pv.ID}, limit
		})
	}); err != nil {
		t.Fatal(err)
	}
	r := routeOf(t, a, "media")
	on := func() string { return display(coreProxies(t, a)[routes.Group(r)].Now) }
	round := func() { // every node tested once, and what follows from it
		t.Helper()
		if err := a.testRoute(ctx, "media"); err != nil {
			t.Fatal(err)
		}
		a.refresh()
		a.refresh() // sees what the first moved
	}
	quiet := func() { // no round of its own beside the test's
		a.mu.Lock()
		a.limitAsked = map[string]time.Time{"media": time.Now().Add(time.Hour)}
		a.mu.Unlock()
	}
	waitOn := func(what, want string) {
		t.Helper()
		for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
			a.refresh()
			if on() == want {
				return
			}
		}
		t.Fatalf("%s: on %q, want %q", what, on(), want)
	}
	round()
	waitOn("at first, the quickest", "One")
	// The delays are what the core measures, or the rest proves nothing.
	measured := func(n string) int {
		a.mu.Lock() // the app's: the core keeps a subscription's results apart from /proxies
		defer a.mu.Unlock()
		return lastTest(a.proxies[n+core.NodeSep+pv.ID], a.settings.Get().TargetsOf("media")[0].URL).Delay
	}
	if two, three := measured("Two"), measured("Three"); two < 200 || three < 400 {
		t.Fatalf("the core measured Two %d ms, Three %d ms", two, three)
	}

	quiet()
	set(500, 20, 20)
	round()
	round()
	if n := on(); n != "One" {
		t.Fatalf("within the limit, and others quicker: on %q", n)
	}

	set(1200, 200, 20)
	round()
	if n := on(); n != "One" {
		t.Fatalf("after one slow test: on %q", n)
	}
	// Its own second look decides, with nobody asking for a test.
	a.mu.Lock()
	a.limitAsked = nil
	a.mu.Unlock()
	waitOn("over the limit twice", "Three")
	slow := func(n Note) bool { return n.Kind == noteSwitch && n.Route == "media" && n.Slow > limit && !n.Bad }
	a.refresh()
	a.mu.Lock()
	notes := slices.Clone(a.journal.notes)
	a.mu.Unlock()
	if !slices.ContainsFunc(notes, slow) {
		t.Errorf("no note of why it moved: %+v", notes)
	}

	// The line goes down: nothing answers, and the group stays.
	set(-1, -1, -1)
	for range speed.DownAfter + 1 {
		round()
	}
	if n := on(); n != "Three" {
		t.Errorf("with nothing answering: on %q", n)
	}
	// It is back, but for the node in use.
	a.mu.Lock()
	a.limitAsked = nil
	a.mu.Unlock()
	set(200, 20, -1)
	waitOn("the node in use is down", "Two")

	// Back to the lowest delay: the automatic group's again.
	if err := a.updateSettings(func(s *settings.Settings) {
		s.Routing.ChangePolicy("media", func(q *routes.Policy) { q.MaxDelay = 0 })
	}); err != nil {
		t.Fatal(err)
	}
	a.refresh()
	if n := coreProxies(t, a)[routes.Group(r)].Now; n != routes.Auto(r) {
		t.Errorf("by delay again: on %q", n)
	}
}

// Changing the limit reloads nothing: which node a group is on is a
// selector's position.
func TestLimitReloadsNothing(t *testing.T) {
	a := settings.Defaults.Clone().Routing
	b := a.Clone()
	a.ChangePolicy("media", func(q *routes.Policy) { q.Mode = routes.ModeAuto })
	b.ChangePolicy("media", func(q *routes.Policy) { q.Mode, q.MaxDelay = routes.ModeAuto, 300 })
	if !routingCoreSame(a, b) {
		t.Error("a limit changes the core's config")
	}
}

// 选法 offers the limits, the chip and the note say which holds, and
// choosing another way of choosing puts it away.
func TestChooseByLimit(t *testing.T) {
	onTablet(t)
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Settings.Paused, s.Settings.SystemProxy = false, true })
	tt := ui.NewTester(u.view, 1060, 1000)
	u.home.x.Set("routes")
	u.home.sub.Set("media")
	tt.Frame()
	tt.Advance(2 * time.Second)
	chooseScope(t, tt, "选法", "300 ms")
	if q := u.policy("media"); q.MaxDelay != 300 || !q.ByLimit() {
		t.Fatalf("policy %+v", q)
	}
	tt.Frame()
	tt.Advance(time.Second)
	if !slices.ContainsFunc(tt.Texts(), func(s string) bool { return strings.HasPrefix(s, "一直用现在的节点，延迟超过 300 ms") }) {
		t.Errorf("no note: %q", tt.Texts())
	}
	shot(t, tt, "limit")
	// One set elsewhere is in the list too.
	u.changePolicy("media", func(q *routes.Policy) { q.MaxDelay = 250 })
	tt.Frame()
	if items := menuItems(t, tt, "选法 超过 250 ms 才换"); !slices.Contains(items, "250 ms") {
		t.Errorf("items %q", items)
	}
	chooseIn(t, tt, "选法 超过 250 ms 才换", "每 12 小时")
	if q := u.policy("media"); q.MaxDelay != 0 || !q.ByDownload() {
		t.Errorf("by download: %+v", q)
	}
	chooseIn(t, tt, "选法 下载速度 · 每 12 小时", "500 ms")
	if q := u.policy("media"); q.MaxDelay != 500 || q.DownloadEvery != 0 {
		t.Errorf("by a limit again: %+v", q)
	}
	chooseIn(t, tt, "选法 超过 500 ms 才换", "延迟最低")
	if q := u.policy("media"); q.MaxDelay != 0 || q.DownloadEvery != 0 {
		t.Errorf("back to delay: %+v", q)
	}
	noUntracked(t, tt)
}
