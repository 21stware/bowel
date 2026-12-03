package main

import (
	"sync"
	"testing"
	"time"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/mihomo"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/speed"
)

// One failed test of a route's node tests it again before the light says
// so; two in a row, or a second test that never comes, are said.
func TestFailureSureTestsAgainFirst(t *testing.T) {
	const node, url = "Ohio", "https://www.gstatic.com/generate_204"
	var mu sync.Mutex
	asked := 0
	done := make(chan struct{}, 8)
	a := &App{}
	a.tests = speed.New(1, func(speed.Target) bool {
		mu.Lock()
		asked++
		mu.Unlock()
		done <- struct{}{}
		return true
	})
	t0 := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	set := func(delays ...int) {
		var h []mihomo.History
		for i, d := range delays {
			h = append(h, mihomo.History{Time: t0.Add(time.Duration(i) * time.Minute), Delay: d})
		}
		a.mu.Lock()
		a.proxies = map[string]mihomo.Proxy{node: {Name: node, Extra: map[string]mihomo.URLTests{url: {History: h}}}}
		a.mu.Unlock()
	}
	wait := func(want int, ran bool) {
		t.Helper()
		if ran {
			select {
			case <-done:
			case <-time.After(2 * time.Second):
				t.Fatal("the second test was never run")
			}
		}
		mu.Lock()
		defer mu.Unlock()
		if asked != want {
			t.Fatalf("%d second tests, want %d", asked, want)
		}
	}
	now := t0.Add(time.Hour)

	set(300, 0)
	if a.failureSure(node, url, now) {
		t.Fatal("one failure was said before a second test")
	}
	wait(1, true)
	if a.failureSure(node, url, now.Add(time.Second)) {
		t.Fatal("said while the second test may still come")
	}
	wait(1, false) // not asked twice for the same failure
	if !a.failureSure(node, url, now.Add(recheckWait)) {
		t.Fatal("a second test that added nothing kept the failure quiet")
	}

	set(300, 0, 0)
	if !a.failureSure(node, url, now) {
		t.Fatal("two failures in a row weren't said")
	}
	set(300, 0, 280)
	if a.failureSure(node, url, now) {
		t.Fatal("a node that answered again was said to fail")
	}

	set(300, 0, 280, 0) // a new failure, later: tested again too
	if a.failureSure(node, url, now.Add(time.Hour)) {
		t.Fatal("a new single failure was said before a second test")
	}
	wait(2, true)
}

// A partly working light is named by what is wrong.
func TestDegradedSaysWhat(t *testing.T) {
	a := &App{}
	cs := core.Status{State: core.Running}
	st, is := a.judge(true, settings.Settings{Mode: "rule"}, cs, Takeover{}, Snapshot{}, nil)
	if st != StateDegraded || is == nil || stateWord(st, is) != "没有节点" {
		t.Fatalf("no nodes: %v %+v", st, is)
	}
	for warn, want := range map[string]string{"expired": "订阅已到期", "spent": "流量已用完", "quota": "流量快用完", "expire": "订阅快到期"} {
		if got := renewShort(warn); got != want {
			t.Errorf("renewShort(%q) = %q, want %q", warn, got, want)
		}
	}
	if got := stateWord(StateDegraded, &Issue{Text: "x"}); got != "部分可用" {
		t.Errorf("with no short word the light says %q", got)
	}
}
