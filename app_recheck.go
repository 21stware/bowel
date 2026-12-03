package main

import (
	"context"
	"time"

	"github.com/oboo/moho/internal/speed"
)

// recheckWait is how long a failure's second test may take before the
// failure is said anyway: the main target's timeout, and the queue's turn.
const recheckWait = mainTimeout + 10*time.Second

// recheck is a second test asked for one failure: the failed test's time,
// and when the second was asked for.
type recheck struct{ failed, asked time.Time }

// failureSure says whether the failed test of url through node, the node a
// route uses, is worth the light. One failure alone is not: a test lost to
// a wake from sleep or a moment's packet loss would turn the light yellow
// until the next round, minutes later, while traffic goes through. So the
// first failure has the node tested again at once, and the light waits for
// that; a second failure in a row is said. If the second test adds no
// result within recheckWait, the failure is said as it stands.
func (a *App) failureSure(node, url string, now time.Time) bool {
	t := speed.Target{Node: node, URL: url}
	a.mu.Lock()
	tests := a.proxies[node].ResultsOf(url)
	if len(tests) == 0 {
		a.mu.Unlock()
		return true // nothing here to test again by: as the view says
	}
	last := tests[len(tests)-1]
	if last.Delay > 0 {
		a.mu.Unlock()
		return false // answered since the view was made
	}
	if len(tests) >= 2 && tests[len(tests)-2].Delay == 0 {
		a.mu.Unlock()
		return true
	}
	if rc, ok := a.rechecks[t]; ok && rc.failed.Equal(last.Time) {
		a.mu.Unlock()
		return now.Sub(rc.asked) >= recheckWait
	}
	if a.rechecks == nil {
		a.rechecks = map[speed.Target]recheck{}
	}
	a.rechecks[t] = recheck{failed: last.Time, asked: now}
	q := a.tests
	a.mu.Unlock()
	if q != nil {
		// The queue refreshes the view when it is done (readTests).
		go q.Now(context.Background(), []speed.Target{t})
	}
	return false
}
