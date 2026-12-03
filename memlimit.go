package main

import (
	"os"
	"runtime/debug"
)

// memLimit is the Go heap's soft limit for the app and the daemon. The
// refresh every 2 s decodes the core's groups and, now and then, every
// node of every subscription: garbage at once, but with GOGC's default the
// heap may grow to twice what is live and stay there. After 20 days one
// app held 640 MB, most of it freed objects (#407). Near the limit the
// collector runs sooner and gives pages back; past it, should the live
// heap ever need more, it only works harder, as the runtime caps that.
// What the C side (GTK and the like) holds is not counted.
const memLimit = 256 << 20

// limitMemory sets memLimit unless GOMEMLIMIT asks for something else.
func limitMemory() {
	if os.Getenv("GOMEMLIMIT") != "" {
		return
	}
	debug.SetMemoryLimit(memLimit)
}
