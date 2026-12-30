package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

// downloadSite is a test file's server that knows which download it is on.
type downloadSite struct {
	mu sync.Mutex
	n  int // the downloads so far
	// on serves the nth download, from 1; nil a short one.
	on func(n int, w http.ResponseWriter, r *http.Request)
}

func (d *downloadSite) set(on func(n int, w http.ResponseWriter, r *http.Request)) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.n, d.on = 0, on
}

func (d *downloadSite) count() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.n
}

func (d *downloadSite) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/down" || r.Method != http.MethodGet {
		time.Sleep(3 * time.Millisecond) // a delay of 0 ms reads as a failure
		w.WriteHeader(http.StatusNoContent)
		return
	}
	d.mu.Lock()
	d.n++
	n, on := d.n, d.on
	d.mu.Unlock()
	if on == nil {
		burst(w, 32)
		return
	}
	on(n, w, r)
}

// burst is a download of a fifth of a second, kb every 20 ms.
func burst(w http.ResponseWriter, kb int) {
	for range 10 {
		_, _ = w.Write(make([]byte, kb<<10))
		w.(http.Flusher).Flush()
		time.Sleep(20 * time.Millisecond)
	}
}

// endless is a download that lasts until its client goes.
func endless(w http.ResponseWriter, r *http.Request) {
	for r.Context().Err() == nil {
		if _, err := w.Write(make([]byte, 16<<10)); err != nil {
			return
		}
		w.(http.Flusher).Flush()
		time.Sleep(20 * time.Millisecond)
	}
}

// reached waits for ch to be closed.
func reached(t *testing.T, what string, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(15 * time.Second):
		t.Fatalf("waited 15 s for %s", what)
	}
}

func waitUntil(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(15 * time.Second); !ok(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("waited 15 s for %s", what)
		}
	}
}

// TestDownloadAllNodes runs download tests of every node of a group on the
// real core (#721): in the order of the delays, stopped halfway, over a
// core that reloads and restarts, and as a round that chooses.
func TestDownloadAllNodes(t *testing.T) {
	file := &downloadSite{}
	site := httptest.NewServer(file)
	t.Cleanup(site.Close)
	_, sitePort, _ := net.SplitHostPort(site.Listener.Addr().String())
	base := "http://dl.bowel.test:" + sitePort
	a, _ := routingApp(t, func(s *settings.Settings) {
		s.Hosts = []string{"dl.bowel.test=127.0.0.1"}
		s.DevOff = true
		s.DownloadURL = base + "/down"
		s.RouteTargets = map[string][]routes.Target{"media": {{Name: "Local", URL: base + "/204"}}}
	})
	ctx := context.Background()
	const nodes = 9
	sub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "proxies:\n")
		for i := range nodes {
			_, _ = io.WriteString(w, "  - {name: N"+strconv.Itoa(i)+", type: direct}\n")
		}
	}))
	t.Cleanup(sub.Close)
	pv, err := a.addProvider(ctx, sub.URL+"/dl")
	if err != nil {
		t.Fatal(err)
	}
	change := func(by func(*routes.Policy)) {
		t.Helper()
		if err := a.updateSettings(func(s *settings.Settings) { s.Routing.ChangePolicy("media", by) }); err != nil {
			t.Fatal(err)
		}
	}
	change(func(q *routes.Policy) { q.Mode, q.Providers = routes.ModeAuto, []string{pv.ID} })
	var listed []string
	for i := range nodes {
		listed = append(listed, "N"+strconv.Itoa(i)+core.NodeSep+pv.ID)
	}
	planned := func() bandwidthPlan {
		t.Helper()
		var plan bandwidthPlan
		waitUntil(t, "every node to answer a delay test", func() bool {
			if err := a.testRoute(ctx, "media"); err != nil {
				t.Fatal(err)
			}
			a.refresh()
			plan = a.planBandwidth("media", listed)
			return len(plan.All) == nodes
		})
		return plan
	}
	forget := func() {
		a.mu.Lock()
		a.bandwidth = nil
		a.mu.Unlock()
	}
	results := func() map[string]bandwidthResult {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.bandwidth
	}
	run := func() *DownloadRun { return routeViewOf(t, a, "media").DownloadRun }
	pick := func() downloadPick {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.picks["media"]
	}
	// start runs plan and returns what waits for its end.
	start := func(plan bandwidthPlan) (wait func() error) {
		ended := make(chan error, 1)
		go func() { ended <- a.testBandwidth(ctx, "media", plan) }()
		return func() error {
			t.Helper()
			select {
			case err := <-ended:
				return err
			case <-time.After(30 * time.Second):
				t.Fatal("the test didn't end in 30 s")
				return nil
			}
		}
	}

	few := planned()
	if len(few.Nodes) > bandwidthNodes+1 || few.Round {
		t.Fatalf("the few: %+v", few)
	}
	all := few.whole()

	t.Run("stopped", func(t *testing.T) {
		forget()
		file.set(func(n int, w http.ResponseWriter, r *http.Request) {
			if n < 4 {
				burst(w, 32)
				return
			}
			endless(w, r)
		})
		wait := start(all)
		waitUntil(t, "the fourth node", func() bool { r := run(); return r != nil && r.Done == 3 && file.count() == 4 })
		if r := run(); r.Total != nodes {
			t.Errorf("of %d nodes, want %d", r.Total, nodes)
		}
		if err := a.testBandwidth(ctx, "media", few); err == nil {
			t.Error("a second test ran beside the first")
		}
		time.Sleep(300 * time.Millisecond) // it has a rate by now, of what came so far
		began := time.Now()
		a.stopBandwidth("media")
		if err := wait(); err != nil {
			t.Errorf("stopping is said to be a failure: %v", err)
		}
		if took := time.Since(began); took > 2*time.Second {
			t.Errorf("it took %v to stop", took)
		}
		got := results()
		if len(got) != 3 {
			t.Errorf("%d results, want the 3 nodes tested", len(got))
		}
		for _, n := range all.Nodes[:3] {
			if r, ok := got[n]; !ok || r.failed || r.bps <= 0 {
				t.Errorf("%s, tested before the stop: %+v %v", display(n), r, ok)
			}
		}
		if run() != nil || a.busy(bandwidthKey("media")) {
			t.Error("still said to be running")
		}
	})

	t.Run("core", func(t *testing.T) {
		forget()
		third, fifth := make(chan struct{}), make(chan struct{})
		file.set(func(n int, w http.ResponseWriter, r *http.Request) {
			switch n {
			case 3: // the third node's first
				close(third)
				endless(w, r)
			case 6: // the fifth node's, one having been done again
				close(fifth)
				endless(w, r)
			default:
				burst(w, 32)
			}
		})
		wait := start(all)
		reached(t, "the third node", third)
		a.core.Stop()
		time.Sleep(500 * time.Millisecond)
		if err := a.applyConfig(); err != nil {
			t.Fatal(err)
		}
		reached(t, "the fifth node", fifth)
		if err := a.applyConfig(); err != nil { // a reload
			t.Fatal(err)
		}
		if err := wait(); err != nil {
			t.Errorf("over a restart and a reload: %v", err)
		}
		got := results()
		for _, n := range all.Nodes {
			if r, ok := got[n]; !ok || r.failed {
				t.Errorf("%s: %+v %v", display(n), r, ok)
			}
		}
		if n := file.count(); n != nodes+2 {
			t.Errorf("%d downloads, want the %d nodes' and two done again", n, nodes)
		}
	})

	// A round, from here. The refreshes start none of their own beside it:
	// tried just now, they wait.
	a.downloadTriedNow("media")
	change(func(q *routes.Policy) { q.DownloadEvery = 12 })
	round := planned()
	if !round.Round || round.Cap != scheduledCap {
		t.Fatalf("by hand: %+v", round)
	}
	if n := len(a.planRound("media").Nodes); n > bandwidthNodes+1 {
		t.Errorf("a scheduled round would take %d nodes", n)
	}
	wholeRound := round.whole()
	due := func() bool {
		a.mu.Lock()
		p, ok := a.picks["media"]
		a.mu.Unlock()
		return downloadDue(a.route("media"), p, ok, time.Time{}, time.Now())
	}
	stopAt := func(n int) {
		t.Helper()
		file.set(func(i int, w http.ResponseWriter, r *http.Request) {
			if i < n {
				burst(w, 32)
				return
			}
			endless(w, r)
		})
		wait := start(wholeRound)
		waitUntil(t, "node "+strconv.Itoa(n), func() bool { return file.count() == n })
		a.stopBandwidth("media")
		if err := wait(); err != nil {
			t.Errorf("stopping a round is said to be a failure: %v", err)
		}
	}

	t.Run("round stopped", func(t *testing.T) {
		if !due() {
			t.Fatal("the first round isn't due")
		}
		stopAt(8) // past the few: they alone would be a round
		if p := pick(); p.Node != "" || !p.At.IsZero() || p.Stopped.IsZero() {
			t.Errorf("a stopped round chose: %+v", p)
		}
		if due() {
			t.Error("the round just stopped would start again by itself")
		}
		d := routeViewOf(t, a, "media").Download
		if d == nil || !d.Stopped || time.Until(d.Next) < 11*time.Hour {
			t.Errorf("the view: %+v", d)
		}
	})

	t.Run("round", func(t *testing.T) {
		file.set(func(n int, w http.ResponseWriter, r *http.Request) {
			burst(w, map[bool]int{false: 16, true: 160}[n == 8])
		})
		if err := start(wholeRound)(); err != nil {
			t.Fatal(err)
		}
		p := pick()
		if want := wholeRound.Nodes[7]; p.Node != want || !p.Stopped.IsZero() {
			t.Errorf("chose %+v, want %s, the fastest, eighth by its delay", p, display(want))
		}
		if now := coreProxies(t, a)[routes.Group(routeOf(t, a, "media"))].Now; now != p.Node {
			t.Errorf("the group is on %q", now)
		}

		// One stopped before the next was due leaves the choice, and when
		// the next is, as they were.
		stopAt(3)
		if again := pick(); again != p {
			t.Errorf("a stopped round turned %+v into %+v", p, again)
		}
	})

	t.Run("no core", func(t *testing.T) {
		forget()
		was := coreBackWait
		coreBackWait = 300 * time.Millisecond
		defer func() { coreBackWait = was }()
		before := pick()
		third := make(chan struct{})
		file.set(func(n int, w http.ResponseWriter, r *http.Request) {
			if n == 3 {
				close(third)
				endless(w, r)
				return
			}
			burst(w, 32)
		})
		wait := start(wholeRound)
		reached(t, "the third node", third)
		a.core.Stop()
		if err := wait(); err == nil || !strings.Contains(err.Error(), "2/9") {
			t.Errorf("with the core gone: %v", err)
		}
		if got := results(); len(got) != 2 {
			t.Errorf("%d results, want the 2 before", len(got))
		}
		if p := pick(); p != before {
			t.Errorf("a round cut short chose %+v", p)
		}
		if err := a.applyConfig(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("quit", func(t *testing.T) {
		before := pick()
		file.set(func(n int, w http.ResponseWriter, r *http.Request) { endless(w, r) })
		wait := start(wholeRound)
		waitUntil(t, "the first node", func() bool { return file.count() == 1 })
		began := time.Now()
		a.shutdown()
		if err := wait(); err != nil {
			t.Errorf("quitting is said to be a failure: %v", err)
		}
		if took := time.Since(began); took > 5*time.Second {
			t.Errorf("it took %v to quit", took)
		}
		if p := pick(); p != before {
			t.Errorf("quitting turned %+v into %+v", before, p)
		}
		if _, err := a.runBandwidth(ctx, "media", few, few.Cap); err == nil {
			t.Error("a test started while quitting")
		}
	})
	if !slices.Equal(all.Nodes, few.All) {
		t.Error("the plan changed under the tests")
	}
}

func routeViewOf(t *testing.T, a *App, id string) RouteView {
	t.Helper()
	for _, r := range a.snapshot().Routes {
		if r.ID == id {
			return r
		}
	}
	t.Fatalf("no route %q", id)
	return RouteView{}
}
