package main

// The light mode (设置 › 轻量模式): closing the window lets the interface
// go, rather than keeping it hidden. The window, the scenes it drew, its
// GPU textures and glyph caches and the UI state all become garbage, and
// the process gives the pages back; the tray, the core, the monitor, the
// MCP and CLI sockets and the app's own loops run on. Opening the window
// again — the tray, the global shortcut, a second start or a bowel:// link
// — makes the interface and the window anew (openWindow).
//
// Only the window is let go: the settings window, What's new and the panel
// hold the interface while they are open, so the release waits for them to
// close. It waits a moment too (lightReleaseAfter), so that closing and
// reopening at once costs nothing.

import (
	"time"

	"github.com/egoist/mygo"
)

// lightReleaseAfter is how long the window must stay out of sight before
// the light mode lets the interface go. Variable for the tests.
var lightReleaseAfter = 5 * time.Second

// makeMainWindow is openWindow as a value: a test, which has no MyGo loop,
// replaces it to see the window asked for. It is set in init rather than
// with its declaration, as a function value declared with its body would
// bring the window's whole view into this package's initialization order,
// which leads back here through the tray's menu.
var makeMainWindow func(a *App, hidden bool) *mygo.Window

func init() {
	makeMainWindow = func(a *App, hidden bool) *mygo.Window { return a.openWindow(hidden) }
}

// maybeLightRelease lets the interface go once it has been out of sight
// long enough, if 轻量模式 is on. Safe from any goroutine; the release
// itself runs on the main thread.
func (a *App) maybeLightRelease() {
	if !a.lightReleaseDue(time.Now()) {
		return
	}
	mygo.RunOnMain(a.releaseUI)
}

// lightReleaseDue says whether the interface may be let go now. It reads
// what only the main thread changes, so releaseUI asks it again there.
func (a *App) lightReleaseDue(now time.Time) bool {
	if a.headless || onMobile || !desktopServices() || !a.settings.Get().Lightweight {
		return false
	}
	if a.winShown.Load() || a.isQuitting() || a.tunAsking.Load() {
		return false
	}
	hiddenAt := a.winHiddenAt.Load()
	if hiddenAt == 0 || now.Sub(time.Unix(0, hiddenAt)) < lightReleaseAfter {
		return false
	}
	a.mu.Lock()
	win, u := a.win, a.ui
	a.mu.Unlock()
	if win == nil || u == nil {
		return false
	}
	// These windows hold the interface as long as they are open: the
	// settings being changed, what's new being read, the panel being used.
	return u.set.win.Load() == nil && u.clog.win.Load() == nil && u.panel.win.Load() == nil
}

// releaseUI lets the interface go: it closes every window, drops the UI
// that drew them and hands back what no longer serves. The core, the tray
// and the app's jobs are untouched. On the main thread.
func (a *App) releaseUI() {
	if a.leaving || !a.lightReleaseDue(time.Now()) {
		return
	}
	a.mu.Lock()
	u, win := a.ui, a.win
	a.mu.Unlock()
	if u == nil || win == nil {
		return
	}
	// A trim the tray asked for has nothing left to trim.
	a.cancelTrayTrim()
	// destroy, not Close: the main window's OnClose keeps the app in the
	// tray, which is what is being taken away.
	for _, w := range mygo.Windows() {
		w.Destroy()
	}
	a.mu.Lock()
	if a.ui == u { // no ensureMainWindow made another meanwhile
		a.ui, a.win = nil, nil
		a.released = true
	}
	a.mu.Unlock()
	skinsUI.CompareAndSwap(u, nil)
	// The baked textures are window-sized bitmaps kept by place: the next
	// window bakes them again.
	clearBakes()
	a.winShown.Store(false)
	a.winHiddenAt.Store(0)
	// The window's native memory went with it; the Go heap it left is
	// handed back now rather than at the next collection, so that what the
	// user sees in the task manager drops at once.
	trimProcessMemory()
}
