package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestRemoteDrawer walks 换节点 on 总控 by a remote: Down leaves the
// strategies for what is under them, and goes on to the nodes, where OK
// fixes the group on the one it is on.
func TestRemoteDrawer(t *testing.T) {
	u, tt := remoteFixture(t, "home", nil)
	defer tt.Close()
	u.openDrawer("ai")
	remoteRun(tt, time.Second)
	strategy := func(s string) bool {
		for _, p := range policyTypes("ai") {
			if p[1] == s {
				return true
			}
		}
		return false
	}
	node := func(s string) bool {
		for _, n := range u.snap.Peek().Nodes {
			if n.Display == s {
				return true
			}
		}
		return false
	}
	step := func(k ui.Key) string {
		tt.Key(0, k)
		remoteRun(tt, 400*time.Millisecond)
		return tvFocused(tt)
	}
	// Down as it opens, then up again onto a strategy.
	way := []string{tvFocused(tt)}
	for i := 0; i < 8 && !node(way[i]); i++ {
		way = append(way, step(ui.KeyDown))
	}
	t.Logf("opened, ↓: %q", way)
	for i := 0; i < 12 && !strategy(tvFocused(tt)); i++ {
		step(ui.KeyUp)
	}
	from := tvFocused(tt)
	if !strategy(from) {
		t.Fatalf("↑ is never on a strategy, on %q", from)
	}
	way = []string{step(ui.KeyDown)}
	shot(t, tt, "remote-drawer-down")
	if strategy(way[0]) {
		t.Errorf("↓ from %q stays on the strategies, on %q", from, way[0])
	}
	for i := 0; i < 8 && !node(way[i]); i++ {
		way = append(way, step(ui.KeyDown))
	}
	t.Logf("from %q, ↓: %q", from, way)
	on := tvFocused(tt)
	if !node(on) {
		t.Fatalf("↓ from %q is never on a node: %q", from, way)
	}
	step(ui.KeyEnter)
	if got := u.nodeDisplay(u.policyNow("ai").Fixed); got != on {
		t.Errorf("OK on %q fixed the group on %q", on, got)
	}
}
