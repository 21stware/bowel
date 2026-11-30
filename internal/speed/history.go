package speed

import (
	"time"

	"github.com/oboo/moho/internal/mihomo"
)

// DownAfter is how many failed tests in a row make a node read as down.
//
// One timeout is not a verdict. The core tests a node's URL again only while
// traffic passes through it, a test site answers slowly now and then, and a
// group that took the first failure as final moved off a node that had
// nothing wrong with it — and then moved again when the node answered.
const DownAfter = 2

// StaleAfter is how long a failed test stands: three rounds of the slower
// of the core's two timers, given in seconds. The core tests a node again
// only while traffic passes, so a failure from before a quiet stretch would
// otherwise be the node's last word for as long as the quiet lasts.
func StaleAfter(healthInterval, testInterval int) time.Duration {
	return 3 * time.Duration(max(healthInterval, testInterval)) * time.Second
}

// Last is a node's word on a URL: its last test, unless that test failed.
//
// A node that failed once and answered before is still up, and its last good
// test is what counts; DownAfter failures in a row are down. A list of
// failures shorter than that is no result: nothing has been proven either
// way, and reading it as down is what moved groups for nothing.
//
// A failure older than stale is no result at all: the node reads as not
// tested. A success stands however old.
func Last(tests []mihomo.History, stale time.Duration, now time.Time) (mihomo.History, bool) {
	if len(tests) == 0 {
		return mihomo.History{}, false
	}
	fails := 0
	for i := len(tests) - 1; i >= 0; i-- {
		if tests[i].Delay > 0 {
			// The last good test: whatever came after it did not stick.
			if fails < DownAfter {
				return tests[i], true
			}
			break
		}
		fails++
		if fails >= DownAfter {
			break
		}
	}
	last := tests[len(tests)-1]
	if fails < DownAfter {
		// Only failures so far, fewer than it takes to say so: no result.
		return mihomo.History{}, false
	}
	if !last.Time.IsZero() && now.Sub(last.Time) > stale {
		return mihomo.History{}, false
	}
	return last, true
}

// Failed says whether the last of tests failed. The core's own url-test
// groups move on one failure, not DownAfter, so the note that a group moved
// off a failed node asks this rather than Last.
func Failed(tests []mihomo.History) bool {
	return len(tests) > 0 && tests[len(tests)-1].Delay == 0
}
