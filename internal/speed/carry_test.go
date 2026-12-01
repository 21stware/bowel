package speed

import (
	"testing"
	"time"

	"github.com/oboo/moho/internal/mihomo"
)

// What was held lies under the new core's tests, which stand; a node the
// core no longer has gets nothing, and Drop holds nothing again.
func TestCarryLaysHeldTestsUnderTheCores(t *testing.T) {
	const u = "https://test.example/204"
	t0 := time.Now().Add(-time.Hour)
	at := func(m int, ms int) mihomo.History { return mihomo.History{Time: t0.Add(time.Duration(m) * time.Minute), Delay: ms} }
	tests := func(h ...mihomo.History) mihomo.Proxy {
		return mihomo.Proxy{Type: "Trojan", History: h, Extra: map[string]mihomo.URLTests{u: {History: h}}}
	}
	var c Carry
	c.Keep(map[string]mihomo.Proxy{"a": tests(at(1, 100), at(2, 120)), "b": tests(at(1, 300)), "gone": tests(at(1, 50)), "untested": {}})

	nodes := map[string]mihomo.Proxy{"a": tests(at(3, 90)), "b": {Type: "Trojan"}, "new": {Type: "Trojan"}}
	c.Fill(nodes)
	if h := nodes["a"].HistoryOf(u); len(h) != 3 || h[0].Delay != 100 || h[2].Delay != 90 {
		t.Errorf("a: %+v, want the held two then the new one", h)
	}
	if h := nodes["b"].HistoryOf(u); len(h) != 1 || h[0].Delay != 300 || nodes["b"].Type != "Trojan" {
		t.Errorf("b: %+v", nodes["b"])
	}
	if len(nodes["new"].History) != 0 || len(nodes) != 3 {
		t.Errorf("filled what was not held: %+v", nodes)
	}

	// A core that kept its tests (the reload failed) has them once.
	again := map[string]mihomo.Proxy{"a": tests(at(1, 100), at(2, 120))}
	c.Fill(again)
	if h := again["a"].HistoryOf(u); len(h) != 2 {
		t.Errorf("tests counted twice: %+v", h)
	}

	// Only the last carryKept of them.
	var many []mihomo.History
	for i := range carryKept {
		many = append(many, at(10+i, 10+i))
	}
	full := map[string]mihomo.Proxy{"a": tests(many...)}
	c.Fill(full)
	if h := full["a"].HistoryOf(u); len(h) != carryKept || h[0].Delay != 10 {
		t.Errorf("%d tests, first %+v", len(h), h[0])
	}

	c.Drop()
	empty := map[string]mihomo.Proxy{"a": {}}
	c.Fill(empty)
	if len(empty["a"].History) != 0 {
		t.Errorf("dropped, and still filled: %+v", empty["a"])
	}
}
