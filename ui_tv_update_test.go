package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestTVUpdateRemote updates a TV from 关于 with the remote alone. Only the
// release's lookup, its transfer and Android's screens are stood in for: a
// permission to give first, then the installer, which backing out of leaves
// the download there to install again.
func TestTVUpdateRemote(t *testing.T) {
	asTV(t)
	u, tt := remoteFixture(t, "home", nil)
	defer tt.Close()
	a := &App{}
	a.upd.can = true
	changed := make(chan struct{}, 32)
	a.upd.notify = func() { changed <- struct{}{} }
	before, blocked := osUpdate.check, updateBlocked
	t.Cleanup(func() { osUpdate.check, updateBlocked = before, blocked })
	updateBlocked = func() string { return "" }
	transfer := make(chan error, 1)
	attempts := 0
	osUpdate.check = func(context.Context) (*foundUpdate, error) {
		return &foundUpdate{Version: "0.4.14", install: func(ctx context.Context, progress func(int64, int64)) error {
			progress(42, 100)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case err := <-transfer:
				return err
			}
		}, confirmAPK: func() error {
			attempts++
			if attempts == 1 {
				return errors.New("允许安装后，请再次按安装")
			}
			return nil
		}}, nil
	}
	syncView := func() {
		u.editSnap(func(s *Snapshot) {
			s.Version = "0.4.13"
			s.UpdateInfo, s.Update = a.updateInfo(), a.updateView()
		})
		remoteRun(tt, 500*time.Millisecond)
	}
	wait := func(status string, matches func(*UpdateView) bool) {
		t.Helper()
		late := time.NewTimer(3 * time.Second)
		defer late.Stop()
		for {
			select {
			case <-changed:
				if up := a.updateView(); up != nil && up.Status == status && matches(up) {
					syncView()
					return
				}
			case <-late.C:
				t.Fatalf("wanted %s; got %+v", status, a.updateView())
			}
		}
	}
	anyView := func(*UpdateView) bool { return true }
	press := func(name string) {
		t.Helper()
		remoteTo(t, tt, name)
		tt.Key(0, ui.KeyEnter)
	}
	says := func(s string) {
		t.Helper()
		if !hasTextPart(tt, s) {
			t.Errorf("no %q: %q", s, tt.Texts())
		}
	}
	syncView()
	u.page.Set("settings")
	remoteRun(tt, 500*time.Millisecond)
	for i := 0; i < 20 && tvFocused(tt) != "关于"; i++ {
		tt.Key(0, ui.KeyDown)
		remoteRun(tt, 300*time.Millisecond)
	}
	tt.Key(0, ui.KeyEnter)
	remoteRun(tt, 300*time.Millisecond)
	u.app = a // after 附近的 Bowel, which would search with it
	press("检查更新")
	wait(updateAvailable, anyView)
	press(updateStartLabel())
	wait(updateDownloading, func(v *UpdateView) bool { return v.Percent == 42 })
	says("下载 42%")
	press("取消")
	wait(updateAvailable, anyView)
	transfer <- errors.New("连接中断")
	press(updateStartLabel())
	wait(updateFailed, anyView)
	says("连接中断")
	transfer <- nil
	press("重试")
	wait(updateAPKReady, anyView)
	says("0.4.14 已下载")
	shot(t, tt, "tv-update-ready")
	press("安装")
	wait(updateAPKReady, func(v *UpdateView) bool { return v.Error != "" })
	says("允许安装后，请再次按安装")
	press("安装")
	wait(updateAPKReady, func(v *UpdateView) bool { return v.Error == "" })
	press("安装")
	wait(updateAPKReady, anyView)
	if attempts != 3 {
		t.Errorf("the installer was asked for %d times, want 3", attempts)
	}
	// 总控 says it too.
	if l := ui.Untrack(u.updateLine); l == nil || len(l.actions) != 1 || l.actions[0].key != "update-install" {
		t.Errorf("总控 has no 安装: %+v", l)
	}
}
