package main

// What a phone's and a TV's views show must follow the data after they are
// made (ui_follows_test.go says why): each test here changes what the app
// knows once the view is there, and looks at what is drawn.

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/sysproxy"
)

// takeoverApp is an app in a directory of its own that takes over by TUN
// alone, as a phone's does, and touches nothing of the system. Its core's
// check of a config waits: each one sends on checking, and goes on once
// something is sent on release.
func takeoverApp(t *testing.T) (a *App, checking, release chan struct{}) {
	t.Helper()
	savedProxy, savedNone, savedDNS := osProxy, noSystemProxy, osDNS
	osProxy.enable = func(string, int, []string) error { return nil }
	osProxy.disable = func() error { return nil }
	osProxy.snapshot = func() (sysproxy.Saved, error) { return sysproxy.Saved{}, nil }
	osProxy.restore = func(context.Context, sysproxy.Saved) error { return nil }
	noSystemProxy, osDNS.supported = true, false
	dir, err := os.MkdirTemp("", "mh")
	if err != nil {
		t.Fatal(err)
	}
	mygo.App.SetPath(mygo.PathUserData, dir)
	t.Cleanup(func() {
		mygo.App.SetPath(mygo.PathUserData, "")
		os.RemoveAll(dir)
		osProxy, noSystemProxy, osDNS = savedProxy, savedNone, savedDNS
	})
	a, err = newApp()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.settings.Update(func(s *settings.Settings) { s.Tun, s.SystemProxy, s.Paused = true, false, false }); err != nil {
		t.Fatal(err)
	}
	checking, release = make(chan struct{}), make(chan struct{})
	a.core.Tester = func(string) error {
		checking <- struct{}{}
		<-release
		return nil
	}
	a.core.Spawn = func(string) (core.Process, error) { return nil, errors.New("no core in this test") }
	return a, checking, release
}

// TestPhoneSaysWhichWayTakeoverTurns: while the app turns takeover off the
// phone's state says it is stopping, and while it turns it on, starting.
// What is drawn is drawn from the snapshot the app makes in the middle of
// each, where the settings already say where the switch is going.
func TestPhoneSaysWhichWayTakeoverTurns(t *testing.T) {
	a, checking, release := takeoverApp(t)
	u, tt := phoneFixture(t)
	defer tt.Close()
	for _, c := range []struct {
		on        bool
		want, not string
	}{
		{false, "正在关闭", "正在开启"},
		{true, "正在开启", "正在关闭"},
	} {
		done := make(chan struct{})
		go func() {
			_ = a.setTakeover(c.on) // it ends without a core, which this test has none of
			close(done)
		}()
		select {
		case <-checking:
		case <-time.After(10 * time.Second):
			t.Fatalf("takeover %v: the app never came to check its config", c.on)
		}
		s := a.snapshot()
		release <- struct{}{}
		<-done
		if s.Takeover.On != c.on || !slices.Contains(s.Pending, "takeover") {
			t.Fatalf("takeover %v: in the middle the app says on %v, pending %q", c.on, s.Takeover.On, s.Pending)
		}
		u.editSnap(func(x *Snapshot) { x.Takeover.On, x.Pending, x.Core = s.Takeover.On, s.Pending, s.Core })
		phoneSettle(tt)
		if !tt.HasText(c.want) || tt.HasText(c.not) {
			t.Errorf("while takeover turns %v the phone says %q", c.on, tt.Texts())
		}
		if tt.Checked("接管") != c.on {
			t.Errorf("while takeover turns %v the switch shows %v", c.on, !c.on)
		}
	}
	noUntracked(t, tt)
}

// TestTVSaysWhichWayTakeoverTurns: the line over a TV's exit says it is
// taking over while takeover turns on, and not while it turns off.
func TestTVSaysWhichWayTakeoverTurns(t *testing.T) {
	asTV(t)
	u := fixtureUI()
	tt := ui.NewTester(u.view, 960, 540)
	defer tt.Close()
	tvSettle(tt)
	for _, c := range []struct {
		on        bool
		want, not string
	}{
		{false, "正在关闭", "正在接管…"},
		{true, "正在接管…", "正在关闭"},
	} {
		u.editSnap(func(s *Snapshot) { s.Takeover.On, s.Pending = c.on, []string{"takeover"} })
		tvSettle(tt)
		if !tt.HasText(c.want) || tt.HasText(c.not) {
			t.Errorf("while takeover turns %v the TV says %q", c.on, tt.Texts())
		}
	}
	noUntracked(t, tt)
}
