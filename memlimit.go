package main

import (
	"os"
	"runtime"
	"runtime/debug"
)

// memLimit is the Go heap's soft limit for the app and the daemon, and
// defaultGOGC keeps the idle heap tighter than Go's 100% default. The
// refresh every 2 s decodes the core's groups and, now and then, every
// node of every subscription: garbage at once, which with a 256 MB cap and
// GOGC=100 let the desktop client idle at 50+ MB of Go heap for ~14 MB of
// live objects (#407, #490). Near the limit the collector runs sooner and
// gives pages back; past it, should the live heap ever need more, it only
// works harder, as the runtime caps that.
const (
	memLimit    = 96 << 20
	defaultGOGC = 50
)

// limitMemory sets memLimit and defaultGOGC unless the user's environment
// asks for something else.
func limitMemory() {
	if os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(memLimit)
	}
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(defaultGOGC)
	}
}

// trimProcessMemory runs a collection, returns unused heap spans to the OS,
// and on Windows trims the process working set (used once the window has
// stayed hidden in the system tray).
func trimProcessMemory() {
	runtime.GC()
	debug.FreeOSMemory()
	trimWorkingSet()
}
