package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"time"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/mihomo"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/speed"
)

// bandwidthNodes is how many of a route's nodes a download test takes
// unless it is asked for all of them: the ones with the lowest delay on its
// main target. Each costs up to speed.DownloadCap of the user's traffic.
const bandwidthNodes = 5

// bandwidthResult is a node's last download test.
type bandwidthResult struct {
	bps    int64 // bits a second; 0 with failed
	failed bool
	at     time.Time
}

// bandwidthPlan is what a download test of a route would test, and what it
// may cost at most, for the dialog that asks first.
type bandwidthPlan struct {
	Nodes []string
	// All is every node the test could take, Nodes among them, the lowest
	// delay first (whole); nil when Nodes is all there are.
	All      []string
	MaxBytes int64
	Cap      int64 // the most downloaded through each node
	URL      string
	// Round: the route chooses by download speed, and this is a round of
	// its schedule run now, which puts it on the fastest download.
	Round bool
}

// whole is the plan for every node p could take, in place of the few.
func (p bandwidthPlan) whole() bandwidthPlan {
	if len(p.All) > 0 {
		p.Nodes, p.All = p.All, nil
		p.MaxBytes = int64(len(p.Nodes)) * p.Cap
	}
	return p
}

// takes is about how long the plan's test takes: a download runs its whole
// time but on a very fast node, and has to connect before it.
func (p bandwidthPlan) takes() time.Duration {
	return time.Duration(len(p.Nodes)) * (speed.DownloadTime + time.Second)
}

// planBandwidth is what a download test of route routeID by hand would do
// now, of listed, the rows its node list shows (the range in 自动最快, the
// region and the search otherwise): the few of them that answered fastest,
// and with them the node in use, whatever its delay or region; or, by its
// whole, all of them. Of a group that chooses by download speed it is a
// Round, of the rows in its range alone.
func (a *App) planBandwidth(routeID string, listed []string) bandwidthPlan {
	r := a.route(routeID)
	shown := make(map[string]bool, len(listed))
	for _, n := range listed {
		shown[n] = true
	}
	if r.Policy.ByDownload() && !r.Direct {
		inRange := func(n string) bool { return a.pickInRange(r, n) }
		plan := a.planBandwidthOf(routeID, func(n string) bool { return shown[n] && inRange(n) }, inRange, scheduledCap)
		plan.Round = true
		return plan
	}
	return a.planBandwidthOf(routeID, func(n string) bool { return shown[n] }, func(string) bool { return true }, speed.DownloadCap)
}

// planBandwidthOf is the plan of a test of route routeID: of the nodes
// among says yes to, the bandwidthNodes with the lowest delay on its main
// target, and then the node in use if current says yes to it; up to
// capBytes each. All has the rest of among too.
func (a *App) planBandwidthOf(routeID string, among, current func(string) bool, capBytes int64) bandwidthPlan {
	r := a.route(routeID)
	a.mu.Lock()
	px := a.proxies
	a.mu.Unlock()
	s := a.settings.Get()
	plan := bandwidthPlan{URL: s.DownloadURL, Cap: capBytes}
	if plan.URL == "" {
		plan.URL = settings.Defaults.DownloadURL // cleared in Settings, not yet saved back
	}
	if r.ID == "" || !r.NodeGroups() || a.importedNow() != nil {
		return plan
	}
	main := s.TargetsOf(routeID)[0].URL
	stale, now := speed.StaleAfter(s.HealthInterval, s.URLTestInterval), time.Now()
	type cand struct {
		node  string
		delay int
	}
	var list []cand
	for _, t := range speed.OfRoute(px, r, main) {
		if providerOf(t.Node) == "" || !among(t.Node) {
			continue
		}
		if h, ok := speed.Last(px[t.Node].HistoryOf(main), stale, now); ok && h.Delay > 0 {
			list = append(list, cand{t.Node, h.Delay})
		}
	}
	// The fastest to answer first: a node that is slow to answer is seldom
	// the fastest to download, and each test costs traffic.
	sort.SliceStable(list, func(i, j int) bool { return list[i].delay < list[j].delay })
	for i, c := range list {
		if i < bandwidthNodes {
			plan.Nodes = append(plan.Nodes, c.node)
		}
		plan.All = append(plan.All, c.node)
	}
	// The node in use is worth comparing with, whatever its delay; with
	// nothing to compare it with, it is not worth the traffic alone.
	if n := currentNode(px, r); len(plan.Nodes) > 0 && providerOf(n) != "" && current(n) && !slices.Contains(plan.Nodes, n) {
		plan.Nodes = append(plan.Nodes, n)
		if !slices.Contains(plan.All, n) {
			plan.All = append(plan.All, n)
		}
	}
	if len(plan.All) <= len(plan.Nodes) {
		plan.All = nil
	}
	plan.MaxBytes = int64(len(plan.Nodes)) * capBytes
	return plan
}

// testBandwidth runs plan, as the dialog showed it, on route routeID: one
// download through each of its nodes, one after another, through the probe
// listener. A test chooses nothing, and the results show beside the delays;
// a Round puts the group on the fastest download, as a scheduled one does,
// and the next is due from now. One that was stopped is no failure.
func (a *App) testBandwidth(ctx context.Context, routeID string, plan bandwidthPlan) error {
	var err error
	if plan.Round {
		err = a.downloadRound(ctx, routeID, plan)
	} else {
		_, err = a.runBandwidth(ctx, routeID, plan, plan.Cap)
	}
	if bandwidthEnded(err) {
		return nil
	}
	return err
}

// bandwidthRun is a download test under way: how many of its nodes are
// tested, and what ends it.
type bandwidthRun struct {
	done, total int
	end         context.CancelCauseFunc
}

// bandwidthEnd is why a download test ended before its last node with
// nothing having failed.
type bandwidthEnd string

func (e bandwidthEnd) Error() string { return "download test ended: " + string(e) }

const (
	bandwidthStopped bandwidthEnd = "stopped by the user"
	bandwidthQuit    bandwidthEnd = "bowel is quitting"
	bandwidthMoot    bandwidthEnd = "its route group is gone"
)

func bandwidthEnded(err error) bool {
	var end bandwidthEnd
	return errors.As(err, &end)
}

// stopBandwidth ends route routeID's download test, if one runs: what was
// tested so far stays, and a round chooses nothing.
func (a *App) stopBandwidth(routeID string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if run := a.bwRuns[routeID]; run != nil {
		run.end(bandwidthStopped)
	}
}

// endBandwidths ends every download test under way, for why.
func (a *App) endBandwidths(why bandwidthEnd) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, run := range a.bwRuns {
		run.end(why)
	}
}

// bandwidthRunsLocked is how far each download test under way is, by route
// id. a.mu is held.
func (a *App) bandwidthRunsLocked() map[string]DownloadRun {
	out := make(map[string]DownloadRun, len(a.bwRuns))
	for id, run := range a.bwRuns {
		out[id] = DownloadRun{Done: run.done, Total: run.total}
	}
	return out
}

// runBandwidth downloads plan's file through each of its nodes, up to
// capBytes each, and keeps the results with the nodes. It returns them too:
// fewer than the plan's nodes, and an error, when it ended before the last
// (bandwidthEnded, ctx, or the core gone for good).
func (a *App) runBandwidth(ctx context.Context, routeID string, plan bandwidthPlan, capBytes int64) (map[string]bandwidthResult, error) {
	if len(plan.Nodes) == 0 {
		return nil, errors.New(i18n.T("没有测得通延迟的节点，先测一次延迟", "No node answered the delay test; test delays first"))
	}
	if _, err := a.core.Client(); err != nil {
		return nil, err
	}
	ctx, end := context.WithCancelCause(ctx)
	defer end(nil)
	run := &bandwidthRun{total: len(plan.Nodes), end: end}
	a.mu.Lock()
	if a.quitting {
		a.mu.Unlock()
		return nil, bandwidthQuit
	}
	if a.bwRuns[routeID] != nil {
		a.mu.Unlock()
		return nil, errors.New(i18n.T("这个路由组正在测下载，等它测完或先停止", "Downloads are already being tested on this group: wait for that, or stop it first"))
	}
	if a.bwRuns == nil {
		a.bwRuns = map[string]*bandwidthRun{}
	}
	a.bwRuns[routeID] = run
	a.mu.Unlock()
	done := a.begin(bandwidthKey(routeID))
	defer done()
	defer func() {
		a.mu.Lock()
		delete(a.bwRuns, routeID)
		a.mu.Unlock()
	}()
	out := map[string]bandwidthResult{}
	failed := 0
	for _, n := range plan.Nodes {
		if a.route(routeID).ID == "" || a.importedNow() != nil {
			return out, bandwidthMoot // removed, or an imported config's groups are in use
		}
		res, err := a.downloadThrough(ctx, n, plan.URL, capBytes)
		switch {
		case ctx.Err() != nil:
			return out, context.Cause(ctx)
		case err != nil:
			return out, fmt.Errorf(i18n.T("下载测速中断了，测了 %d/%d 个，结果已留下：%w", "The download test was cut short after %d of %d nodes, whose results are kept: %w"), len(out), len(plan.Nodes), err)
		}
		if res.failed {
			failed++
		}
		out[n] = res
		a.mu.Lock()
		next := maps.Clone(a.bandwidth)
		if next == nil {
			next = map[string]bandwidthResult{}
		}
		next[n] = res
		a.bandwidth = next
		run.done = len(out)
		a.mu.Unlock()
		a.emit()
	}
	if failed == len(plan.Nodes) {
		return out, errors.New(i18n.T("全部下载失败：测速文件可能打不开，或者被节点拦了。可以在设置里换一个测速文件", "Every download failed: the test file may be unreachable, or blocked by the nodes. You can pick another file in Settings"))
	}
	return out, nil
}

// bandwidthTries is how often a node is tested at most, when the core
// reloads or restarts under each test.
const bandwidthTries = 3

// downloadThrough is a node's download test. One the core reloaded or
// restarted under says nothing of the node, and is done again. The error is
// for no test at all: ctx ended, or no core came back to do it with.
func (a *App) downloadThrough(ctx context.Context, node, file string, capBytes int64) (bandwidthResult, error) {
	for try := 1; ; try++ {
		c, load, err := a.steadyCore(ctx)
		if err != nil {
			return bandwidthResult{}, err
		}
		var res bandwidthResult
		err = a.loc.Through(ctx, c, a.probePort, node, func(proxy *url.URL) error {
			// Counted from here: other probes and tests take their turns
			// before it, which is no time of this node's.
			tctx, cancel := context.WithTimeout(ctx, speed.DownloadTime+15*time.Second)
			defer cancel()
			client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxy), DisableKeepAlives: true}}
			t, err := speed.Download(tctx, client, file, speed.DownloadTime, capBytes)
			res.bps = t.BitsPerSec
			return err
		})
		if ctx.Err() != nil {
			return bandwidthResult{}, ctx.Err() // cut short, a rate of what little came isn't the node's
		}
		if _, now, serr := a.core.Steady(ctx); (serr != nil || now != load) && try < bandwidthTries {
			continue
		}
		if err != nil {
			res.bps, res.failed = 0, true
		}
		res.at = time.Now()
		return res, nil
	}
}

// coreBackWait is how long a download test waits for a core that stopped
// under it: it may be restarting, for an update or for a change of settings.
var coreBackWait = time.Minute

// steadyCore waits for the core to run a config in full, and returns its
// client and which config that is (core.Manager.Steady).
func (a *App) steadyCore(ctx context.Context) (*mihomo.Client, uint64, error) {
	gone := time.Time{} // since when there is no core at all; one that loads does end loading
	for {
		c, load, err := a.core.Steady(ctx)
		switch {
		case err == nil:
			return c, load, nil
		case errors.Is(err, core.ErrLoading):
			gone = time.Time{}
		case gone.IsZero():
			gone = time.Now()
		case time.Since(gone) > coreBackWait:
			return nil, 0, err
		}
		select {
		case <-ctx.Done():
			return nil, 0, ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// downloadView is a node's last download test, for the view.
func downloadView(r bandwidthResult, ok bool) *DownloadTest {
	if !ok {
		return nil
	}
	return &DownloadTest{Mbps: float64(r.bps) / 1e6, Failed: r.failed, At: r.at}
}

// bandwidthKey is the pending key of a route's download test.
func bandwidthKey(routeID string) string { return "bandwidth:" + routeID }
