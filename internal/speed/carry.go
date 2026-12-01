package speed

import (
	"slices"
	"sync"

	"github.com/oboo/moho/internal/mihomo"
)

// carryKept is how many tests of one URL a node keeps, as the core keeps
// them.
const carryKept = 10

// Carry keeps nodes' tests across a reload of the core that leaves every
// node as it was, such as a route group taking other members (#282). The
// core builds its providers anew on any reload, and a node's tests went
// with the old one: every node read as not tested, and a list sorted by
// speed moved under the user's hand. What Carry holds is laid under what
// the new core tests, as if the reload had not been.
//
// The zero value holds nothing.
type Carry struct {
	mu    sync.Mutex
	nodes map[string]mihomo.Proxy // by node name; only the tests are read
}

// Keep holds the tests of nodes, by name, for the core that comes next;
// what was held before is replaced. nodes are read as the view had them,
// what an earlier Keep carried included.
func (c *Carry) Keep(nodes map[string]mihomo.Proxy) {
	held := make(map[string]mihomo.Proxy, len(nodes))
	for name, n := range nodes {
		if len(n.History) == 0 && len(n.Extra) == 0 {
			continue
		}
		held[name] = mihomo.Proxy{Alive: n.Alive, History: slices.Clone(n.History), Extra: cloneExtra(n.Extra)}
	}
	c.mu.Lock()
	c.nodes = held
	c.mu.Unlock()
}

// Drop forgets what Keep held: the nodes may be other ones now.
func (c *Carry) Drop() {
	c.mu.Lock()
	c.nodes = nil
	c.mu.Unlock()
}

// Fill lays the held tests under the core's in each of nodes, which are
// the core's nodes by name. A test the core has of a node stands; what
// was held of it is only what came before.
func (c *Carry) Fill(nodes map[string]mihomo.Proxy) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for name, held := range c.nodes {
		n, ok := nodes[name]
		if !ok {
			continue
		}
		if len(n.History) == 0 {
			n.Alive = held.Alive
		}
		n.History = carried(held.History, n.History)
		if len(held.Extra) > 0 {
			extra := make(map[string]mihomo.URLTests, len(held.Extra)+len(n.Extra))
			for url, t := range n.Extra {
				extra[url] = t
			}
			for url, h := range held.Extra {
				t, ok := extra[url]
				if !ok || len(t.History) == 0 {
					t.Alive = h.Alive
				}
				t.History = carried(h.History, t.History)
				extra[url] = t
			}
			n.Extra = extra
		}
		nodes[name] = n
	}
}

// carried is the held tests that came before the first of now, then now,
// the last carryKept of them.
func carried(held, now []mihomo.History) []mihomo.History {
	if len(held) == 0 {
		return now
	}
	before := held
	if len(now) > 0 {
		first := now[0].Time
		before = slices.DeleteFunc(slices.Clone(held), func(h mihomo.History) bool { return !h.Time.Before(first) })
	}
	out := append(slices.Clone(before), now...)
	return out[max(0, len(out)-carryKept):]
}

func cloneExtra(extra map[string]mihomo.URLTests) map[string]mihomo.URLTests {
	if len(extra) == 0 {
		return nil
	}
	out := make(map[string]mihomo.URLTests, len(extra))
	for url, t := range extra {
		t.History = slices.Clone(t.History)
		out[url] = t
	}
	return out
}
