package main

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/mihomo"
	"github.com/oboo/moho/internal/provider"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/speed"
)

// A download test takes the nodes that answered fastest on the route's main
// target, a few of them, and the node in use whatever its delay; never a
// node that failed or one the route cannot use. They are of the rows the
// node list shows: one filtered to a region tests that region (issue 267).
func TestPlanBandwidth(t *testing.T) {
	st, err := settings.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ps, err := provider.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := &App{settings: st, providers: ps}
	r := a.route(routes.Default)
	main := st.Get().TargetsOf(routes.Default)[0].URL
	now := time.Now()
	tested := func(ms int) mihomo.Proxy {
		return mihomo.Proxy{Extra: map[string]mihomo.URLTests{main: {History: []mihomo.History{{Time: now, Delay: ms}}}}}
	}
	px := map[string]mihomo.Proxy{}
	var members []string
	name := func(i int) string { return fmt.Sprintf("n%d%sp", i, core.NodeSep) }
	for i := range 8 {
		px[name(i)] = tested(100 + 10*(7-i)) // n7 the fastest, n0 the slowest
		members = append(members, name(i))
	}
	px["dead"+core.NodeSep+"p"] = tested(0)
	members = append(members, "dead"+core.NodeSep+"p", routes.Auto(r))
	px[routes.Group(r)] = mihomo.Proxy{Now: name(0), All: members}
	a.proxies = px

	plan := a.planBandwidth(routes.Default, members)
	want := []string{name(7), name(6), name(5), name(4), name(3), name(0)}
	if !slices.Equal(plan.Nodes, want) {
		t.Errorf("nodes %v, want %v", plan.Nodes, want)
	}
	if plan.MaxBytes != int64(len(want))*speed.DownloadCap || plan.Cap != speed.DownloadCap {
		t.Errorf("max bytes %d, cap %d", plan.MaxBytes, plan.Cap)
	}
	if plan.URL != settings.Defaults.DownloadURL {
		t.Errorf("url %q", plan.URL)
	}
	if plan.Round {
		t.Error("a group that chooses by delay got a round")
	}

	// All of them on demand: every node listed that answered, the lowest
	// delay first, and what that may cost (#721).
	want = []string{name(7), name(6), name(5), name(4), name(3), name(2), name(1), name(0)}
	if whole := plan.whole(); !slices.Equal(plan.All, want) || !slices.Equal(whole.Nodes, want) || whole.MaxBytes != 8*speed.DownloadCap || whole.URL != plan.URL || len(whole.All) != 0 {
		t.Errorf("all: %v, as a plan %+v", plan.All, whole)
	}
	if got := plan.whole().takes(); got != 8*(speed.DownloadTime+time.Second) {
		t.Errorf("all take %v", got)
	}
	if len(plan.Nodes) != 6 || plan.MaxBytes != 6*speed.DownloadCap {
		t.Errorf("asking for all changed the few: %+v", plan)
	}
	// Six listed, the node in use not among them: the few are five of them
	// and it, all are the six and it, last.
	p := a.planBandwidth(routes.Default, []string{name(1), name(2), name(3), name(4), name(5), name(6)})
	if want := []string{name(6), name(5), name(4), name(3), name(2), name(1), name(0)}; !slices.Equal(p.All, want) {
		t.Errorf("six listed: all %v, want %v", p.All, want)
	}

	// A list filtered to a few rows: the fastest of those alone, and the
	// node in use to compare with, though the filter leaves it out.
	plan = a.planBandwidth(routes.Default, []string{name(1), name(2), "dead" + core.NodeSep + "p"})
	if want := []string{name(2), name(1), name(0)}; !slices.Equal(plan.Nodes, want) {
		t.Errorf("filtered: %v, want %v", plan.Nodes, want)
	}
	if plan.All != nil || !slices.Equal(plan.whole().Nodes, plan.Nodes) {
		t.Errorf("no more than the few, and all are offered: %v", plan.All)
	}
	// Nothing listed that answered: the node in use alone would be compared
	// with nothing, so the plan is empty and the dialog says to test delays.
	if p := a.planBandwidth(routes.Default, []string{"dead" + core.NodeSep + "p"}); len(p.Nodes) != 0 {
		t.Errorf("none listed answered: %v", p.Nodes)
	}

	// Choosing by download speed, a round by hand may take all of them too,
	// at a round's cap; a scheduled one takes the few, as ever (#721).
	if _, err := st.Update(func(s *settings.Settings) {
		s.Routing.ChangePolicy(routes.Default, func(q *routes.Policy) { q.Mode, q.DownloadEvery = routes.ModeAuto, 12 })
	}); err != nil {
		t.Fatal(err)
	}
	if hand := a.planBandwidth(routes.Default, members); !hand.Round || len(hand.Nodes) != 6 || len(hand.whole().Nodes) != 8 || !hand.whole().Round || hand.whole().MaxBytes != 8*scheduledCap {
		t.Errorf("a round by hand: %+v", hand)
	}
	if by := a.planRound(routes.Default); len(by.Nodes) != 6 || by.MaxBytes != 6*scheduledCap {
		t.Errorf("a scheduled round: %+v", by)
	}

	// A route that has no nodes plans nothing.
	if p := a.planBandwidth("no-such-route", members); len(p.Nodes) != 0 {
		t.Errorf("unknown route: %v", p.Nodes)
	}
}

func TestDownloadsAlike(t *testing.T) {
	now := time.Now()
	nodes := func(mbps ...float64) []NodeView {
		var out []NodeView
		for _, m := range mbps {
			out = append(out, NodeView{Download: &DownloadTest{Mbps: m, At: now}})
		}
		return out
	}
	if !downloadsAlike(nodes(60, 65, 70)) {
		t.Error("60–70 Mbps read as different")
	}
	if downloadsAlike(nodes(20, 65, 70)) {
		t.Error("20 against 70 read as alike")
	}
	if downloadsAlike(nodes(60, 65)) {
		t.Error("two results are too few to tell")
	}
	old := nodes(60, 65, 70)
	old[0].Download.At = now.Add(-2 * time.Hour)
	if downloadsAlike(old) {
		t.Error("an old result counted")
	}
	failed := append(nodes(60, 65, 70), NodeView{Download: &DownloadTest{Failed: true, At: now}})
	if !downloadsAlike(failed) {
		t.Error("a failure counted as a rate")
	}
}

func TestFmtMbps(t *testing.T) {
	for _, c := range []struct {
		t    *DownloadTest
		want string
	}{
		{nil, "—"},
		{&DownloadTest{Mbps: 4.25}, "4.2 Mbps"},
		{&DownloadTest{Mbps: 64.6}, "65 Mbps"},
		{&DownloadTest{Mbps: 1250}, "1.2 Gbps"},
	} {
		if got := fmtMbps(c.t); got != c.want {
			t.Errorf("%+v: %q, want %q", c.t, got, c.want)
		}
	}
}

func TestFmtTakes(t *testing.T) {
	for n, want := range map[int]string{1: "10 秒", 3: "20 秒", 6: "40 秒", 9: "1 分钟", 10: "1 分钟", 11: "2 分钟", 80: "8 分钟", 81: "9 分钟"} {
		if got := fmtTakes((bandwidthPlan{Nodes: make([]string, n)}).takes()); got != want {
			t.Errorf("%d nodes: %q, want %q", n, got, want)
		}
	}
}
