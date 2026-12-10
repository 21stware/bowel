package main

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
)

// lightApp is an app whose settings say the light mode is on or off, with a
// window and an interface, as one that just hid its window.
func lightApp(t *testing.T, on bool) *App {
	t.Helper()
	st, err := settings.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Update(func(s *settings.Settings) { s.Lightweight = on }); err != nil {
		t.Fatal(err)
	}
	return &App{settings: st, win: &mygo.Window{}, ui: &UI{}}
}

// TestLightReleaseDue: the interface is let go only once the window has
// been out of sight long enough, and no window of the interface is open.
func TestLightReleaseDue(t *testing.T) {
	saved := lightReleaseAfter
	lightReleaseAfter = time.Minute
	defer func() { lightReleaseAfter = saved }()

	now := time.Now()
	a := lightApp(t, false)
	a.winHiddenAt.Store(now.Add(-2 * time.Minute).UnixNano())
	if a.lightReleaseDue(now) {
		t.Error("the light mode is off, and the interface was let go")
	}

	a = lightApp(t, true)
	a.winHiddenAt.Store(now.UnixNano())
	if a.lightReleaseDue(now.Add(30 * time.Second)) {
		t.Error("the window hid a moment ago, and the interface was let go")
	}
	a.winHiddenAt.Store(now.Add(-2 * time.Minute).UnixNano())
	if !a.lightReleaseDue(now) {
		t.Fatal("a window out of sight for two minutes, and the interface is kept")
	}

	// The settings window, What's new and the panel hold the interface.
	for name, w := range map[string]*atomic.Pointer[mygo.Window]{
		"settings":  &a.ui.set.win,
		"changelog": &a.ui.clog.win,
		"panel":     &a.ui.panel.win,
	} {
		w.Store(&mygo.Window{})
		if a.lightReleaseDue(now) {
			t.Errorf("%s is open, and the interface was let go", name)
		}
		w.Store(nil)
	}

	// Shown, quitting, or a run with no window at all.
	a.winShown.Store(true)
	if a.lightReleaseDue(now) {
		t.Error("the window shows, and the interface was let go")
	}
	a.winShown.Store(false)
	a.mu.Lock()
	a.quitting = true
	a.mu.Unlock()
	if a.lightReleaseDue(now) {
		t.Error("quitting, and the interface was let go")
	}
	a.mu.Lock()
	a.quitting = false
	a.mu.Unlock()
	a.headless = true
	if a.lightReleaseDue(now) {
		t.Error("the daemon has no window, and the interface was let go")
	}
	a.headless = false
	if !a.lightReleaseDue(now) {
		t.Fatal("due again once the daemon is not")
	}
}

// TestReleaseUI: letting the interface go drops the window, the UI and the
// baked textures, and says that the window is to be made again.
func TestReleaseUI(t *testing.T) {
	saved := lightReleaseAfter
	lightReleaseAfter = 0
	defer func() { lightReleaseAfter = saved }()

	a := lightApp(t, true)
	a.winHiddenAt.Store(time.Now().Add(-time.Minute).UnixNano())
	bakes["main#0"] = &baked{}
	a.releaseUI()
	if a.win != nil || a.ui != nil || !a.released {
		t.Errorf("after the release: window %v, ui %v, released %v", a.win, a.ui, a.released)
	}
	if len(bakes) != 0 {
		t.Errorf("the baked textures were kept: %d", len(bakes))
	}
	if a.winShown.Load() || a.winHiddenAt.Load() != 0 {
		t.Error("the hidden window was not forgotten")
	}
	// A second release has nothing to let go.
	a.releaseUI()
}

// TestEnsureMainWindowMakesItAgain: once the light mode let the interface
// go, the window and the interface are made again, shown or hidden as the
// caller needs, and only once.
func TestEnsureMainWindowMakesItAgain(t *testing.T) {
	saved := makeMainWindow
	defer func() { makeMainWindow = saved }()
	var made []bool
	makeMainWindow = func(a *App, hidden bool) *mygo.Window {
		made = append(made, hidden)
		w := &mygo.Window{}
		a.mu.Lock()
		a.win, a.ui, a.released = w, &UI{}, false
		a.mu.Unlock()
		return w
	}

	a := &App{released: true}
	w := a.ensureMainWindow(true)
	if w == nil || len(made) != 1 || made[0] {
		t.Fatalf("shown window: %v, made %v", w, made)
	}
	if same := a.ensureMainWindow(true); same != w || len(made) != 1 {
		t.Errorf("the window was made again: %v, made %v", same, made)
	}

	// Only the interface is wanted: the window is made hidden.
	b := &App{released: true}
	if u := b.ensureUI(false); u == nil || len(made) != 2 || !made[1] {
		t.Fatalf("hidden window: %v, made %v", u, made)
	}

	// A run that never had a window, as the daemon, makes none.
	c := &App{}
	if w := c.ensureMainWindow(true); w != nil || len(made) != 2 {
		t.Errorf("the daemon made a window: %v, made %v", w, made)
	}
}

// TestLightModeSwitch: 设置 › 通用 offers 轻量模式, off, and turning it on
// changes the setting.
func TestLightModeSwitch(t *testing.T) {
	u := snapUI()
	tt := ui.NewTesterWith(u.settingsView, 760, 2000, ui.TesterOptions{})
	defer tt.Close()
	tt.Advance(time.Second)
	if err := sideClick(tt, i18n.T("通用", "General")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	title := i18n.T("轻量模式", "Lightweight mode")
	sw, ok := tt.AccessByRole(ui.RoleSwitch, title)
	if !ok {
		t.Fatalf("no switch %q among %q", title, tt.Texts())
	}
	if sw.Checked {
		t.Error("the light mode is on before anyone asked")
	}
	tt.ClickAt(ui.Point{X: sw.Bounds.X + sw.Bounds.W/2, Y: sw.Bounds.Y + sw.Bounds.H/2})
	tt.Advance(100 * time.Millisecond)
	if !u.shownSettings().Lightweight {
		t.Error("the switch did not turn the light mode on")
	}
	if sw, ok := tt.AccessByRole(ui.RoleSwitch, title); !ok || !sw.Checked {
		t.Error("the switch shows off once it is on")
	}
}
