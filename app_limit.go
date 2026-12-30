package main

import (
	"context"
	"maps"
	"slices"
	"sort"
	"time"

	"github.com/oboo/moho/internal/mihomo"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/speed"
)

// A group that keeps its node while it is quick enough (routes.Policy.
// ByLimit, issue 776) moves on only when the node's delay on the group's
// main target is over the group's limit, or the node is down: some sites
// mind an address that changes, and the automatic group moves for any node
// that is quicker by the tolerance. Its selector is on the node itself, as
// a fixed one's, and the core remembers it (store-selected): which node it
// keeps needs no record of its own.
//
// One slow or failed test is no verdict, as in speed.Last: the node is
// tested again at once, and the next result decides. The likeliest to take
// over are tested along with it, so that the choice is made on what they
// answer now, and so that a line that is down, where nothing answers, is
// not taken for a node that is: then the node is kept.

const (
	// limitRivals is how many nodes are tested along with the one in use
	// when that one does badly.
	limitRivals = 5
	// limitFresh is how old, beside the test the node in use did badly in,
	// a rival's test may be to count.
	limitFresh = time.Minute
	// limitAgain is the least between two rounds of those tests for one
	// group while its node is down and nothing else answers; limitSoon,
	// between one that did badly and the test that decides.
	limitAgain = time.Minute
	limitSoon  = 10 * time.Second
)

// limitWord is what a node's tests say of it, for a group with a limit.
type limitWord int

const (
	limitKeep limitWord = iota // quick enough, or not known to be otherwise
	limitAsk                   // did badly once: test it again
	limitMove                  // over the limit, or down
)

// limitSays is what node's tests of url say of it under limit.
func limitSays(refused *speed.Refusals, node, url string, tests []mihomo.History, limit int, stale time.Duration, now time.Time) limitWord {
	bad := func(h mihomo.History) bool { return h.Delay <= 0 || h.Delay > limit }
	n := len(tests)
	if n == 0 || !bad(tests[n-1]) {
		return limitKeep
	}
	last := tests[n-1]
	switch {
	case last.Delay <= 0 && !last.Time.IsZero() && now.Sub(last.Time) > stale:
		return limitAsk // from before a quiet stretch: it says nothing of now
	case refused.Is(node, url, last):
		return limitMove // the site answered: once more says the same
	case n >= speed.DownAfter && bad(tests[n-speed.DownAfter]):
		return limitMove
	}
	return limitAsk
}

// limitWant is the node route r's selector should be on when it goes by a
// limit, from px, the core's groups and nodes: the one in use, or the one
// to move to. "" leaves it to the automatic group: r goes by no limit, or
// there is no node to keep yet. It asks for the tests that are missing.
func (a *App) limitWant(r routes.Route, s settings.Settings, px map[string]mihomo.Proxy) string {
	if !limitsHere() || !r.Policy.ByLimit() || r.Direct {
		return ""
	}
	g := px[routes.Group(r)]
	url, now := s.TargetsOf(r.ID)[0].URL, time.Now()
	held := currentNode(px, r)
	own := held != "" && g.Now == held // put there, not where the automatic group is just now
	if !slices.ContainsFunc(g.All, func(m string) bool { return providerOf(m) != "" }) {
		if own {
			return held
		}
		return "" // no subscription's nodes in it yet (just started)
	}
	if providerOf(held) == "" || !slices.Contains(g.All, held) || !a.pickInRange(r, held) {
		return "" // the automatic group finds one in the range as it is now
	}
	tests := px[held].HistoryOf(url)
	if !own && (len(tests) == 0 || speed.Failed(tests)) {
		return "" // the automatic group is still finding one
	}
	word := limitSays(&a.refused, held, url, tests, r.Policy.MaxDelay, speed.StaleAfter(s.HealthInterval, s.URLTestInterval), now)
	if word == limitKeep {
		if a.dialsFailed(routes.Group(r), tests, now) {
			a.askLimit(r, held, url, px, limitAgain)
		}
		return held
	}
	if word == limitAsk {
		a.askLimit(r, held, url, px, limitSoon)
		return held
	}
	last := tests[len(tests)-1]
	down := last.Delay <= 0
	// The quickest whose last test passed, about when held's did not.
	best, delay, heard := "", 0, false
	for _, m := range g.All {
		if m == held || providerOf(m) == "" {
			continue
		}
		h := lastTest(px[m], url)
		if h.Time.IsZero() || last.Time.Sub(h.Time) > limitFresh {
			continue
		}
		if h.Delay <= 0 || best != "" && h.Delay >= delay {
			heard = heard || h.Delay > 0
			continue
		}
		if a.pickInRange(r, m) {
			best, delay, heard = m, h.Delay, true
		}
	}
	switch {
	case best != "" && (down || delay <= r.Policy.MaxDelay || delay+s.URLTestTolerance < last.Delay):
		return best
	case heard && !down:
		// Every node is over the limit, and none is enough quicker to be
		// worth the move: look again at the usual pace.
		a.askLimit(r, held, url, px, max(limitAgain, time.Duration(s.URLTestInterval)*time.Second))
	default:
		a.askLimit(r, held, url, px, limitAgain)
	}
	return held
}

// lastTest is the last of p's tests of url, zero with none.
func lastTest(p mihomo.Proxy, url string) mihomo.History {
	if h := p.HistoryOf(url); len(h) > 0 {
		return h[len(h)-1]
	}
	return mihomo.History{}
}

// dialsFailed says whether a connection of the core's group failed to open
// since the last of tests, its node's: one that goes down between two tests
// is told by the connections that need it, as the core does for its own
// groups. The core's log names the group, not the node.
func (a *App) dialsFailed(group string, tests []mihomo.History, now time.Time) bool {
	if a.mon == nil {
		return false
	}
	var at time.Time
	if n := len(tests); n > 0 {
		at = tests[n-1].Time
	}
	for _, e := range a.mon.Events(0) { // newest first
		if now.Sub(e.Time) > limitAgain || e.Time.Before(at) {
			return false
		}
		if e.Failed && slices.Contains(e.Chains, group) {
			return true
		}
	}
	return false
}

// askLimit tests, in the background, route r's node held on url, and with
// it the nodes likeliest to take over: those whose last test passed, the
// quickest first, then those tested longest ago, so that a list whose
// first ones are all down is gone through. Not more often than every.
func (a *App) askLimit(r routes.Route, held, url string, px map[string]mihomo.Proxy, every time.Duration) {
	if a.tests == nil {
		return
	}
	now := time.Now()
	a.mu.Lock()
	if now.Sub(a.limitAsked[r.ID]) < every {
		a.mu.Unlock()
		return
	}
	next := maps.Clone(a.limitAsked)
	if next == nil {
		next = map[string]time.Time{}
	}
	next[r.ID] = now
	a.limitAsked = next
	a.mu.Unlock()
	keys := append([]speed.Target{{Node: held, URL: url}}, limitRound(px, r, held, url, func(n string) bool { return a.pickInRange(r, n) })...)
	go a.tests.Now(context.Background(), keys)
}

// limitRound is the nodes tested along with held (askLimit).
func limitRound(px map[string]mihomo.Proxy, r routes.Route, held, url string, inRange func(string) bool) []speed.Target {
	list := speed.OfRoute(px, r, url)
	list = slices.DeleteFunc(list, func(t speed.Target) bool { return t.Node == held || providerOf(t.Node) == "" })
	at := make(map[string]mihomo.History, len(list))
	for _, t := range list {
		at[t.Node] = lastTest(px[t.Node], url)
	}
	sort.SliceStable(list, func(i, j int) bool {
		x, y := at[list[i].Node], at[list[j].Node]
		if (x.Delay > 0) != (y.Delay > 0) {
			return x.Delay > 0
		}
		if x.Delay > 0 {
			return x.Delay < y.Delay
		}
		return x.Time.Before(y.Time)
	})
	var out []speed.Target
	for _, t := range list {
		if len(out) == limitRivals {
			break
		}
		if inRange(t.Node) {
			out = append(out, t)
		}
	}
	return out
}

// limitsHere says whether groups can go by a limit on this system. On iOS
// the core runs on in the VPN while the app sleeps, and nothing would move
// a group off a node that went down: there it goes by delay.
func limitsHere() bool { return !onIOS }

// followLimits puts the selectors of the groups that go by a limit on the
// node each should use now, from px, the core's groups and nodes as just
// read.
func (a *App) followLimits(px map[string]mihomo.Proxy) {
	if a.importedNow() != nil {
		return
	}
	s := a.settings.Get()
	var moves [][2]string
	for _, r := range a.routes() {
		if !r.Policy.ByLimit() || !r.NodeGroups() {
			continue
		}
		g, ok := px[routes.Group(r)]
		if !ok {
			continue
		}
		want := a.limitWant(r, s, px)
		if want == "" {
			want = routes.Auto(r)
		}
		if g.Now != want && slices.Contains(g.All, want) {
			moves = append(moves, [2]string{routes.Group(r), want})
		}
	}
	if len(moves) == 0 {
		return
	}
	logPolicyErr(a.coreCall(5*time.Second, func(ctx context.Context, c *mihomo.Client) error {
		var first error
		for _, m := range moves {
			if err := c.Select(ctx, m[0], m[1]); err != nil && first == nil {
				first = err
			}
		}
		return first
	}))
}
