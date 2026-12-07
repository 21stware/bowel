//go:build mygo0

package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// tvFocused is the accessible name of what has the focus, "" for nothing.
func tvFocused(tt *ui.Tester) string {
	for _, a := range tt.AccessAll() {
		if a.Focused {
			return a.Name
		}
	}
	return ""
}

// The first run's page on a TV, with the remote alone: shown, the focus is
// on 添加提供商 (not 设置, alone at the top right), down goes to the
// buttons under it, along them, and back up into the box.
func TestTVSetupRemote(t *testing.T) {
	asTV(t)
	// TODO(mygo 1.0): ui.SpatialFocus is not in 1.0: see docs/ui/migration.md
	ui.SpatialFocus = true
	t.Cleanup(func() { ui.SpatialFocus = false })
	u := setupFixture()
	tt := ui.NewTester(u.view, 960, 540)
	tt.Advance(2 * time.Second)
	if got := tvFocused(tt); got != "添加提供商" {
		t.Fatalf("shown with the focus on %q, want 添加提供商", got)
	}
	steps := []struct {
		key  ui.Key
		want string
	}{
		{ui.KeyDown, "选择文件…"},
		{ui.KeyLeft, "扫码"},
		{ui.KeyUp, "添加提供商"},
		{ui.KeyDown, "选择文件…"},
		{ui.KeyRight, "添加"},
		{ui.KeyDown, "稍后再添加"},
	}
	for i, s := range steps {
		tt.Key(0, s.key)
		tt.Advance(300 * time.Millisecond)
		if got := tvFocused(tt); got != s.want {
			t.Fatalf("step %d (%v): focus on %q, want %q", i, s.key, got, s.want)
		}
	}
}

// The TV's home is its own window now (ui_tv_shell.go), walked by
// TestTVShellRemote and TestTVShellPickByRemote.
