package main

import (
	"slices"
	"testing"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"
	"github.com/oboo/moho/internal/i18n"
)

// TestWindowsFollowTheLanguage: a language chosen while the app runs (in
// the settings, or `bowel settings set language`) shows in the main window
// and the tray's panel at once, the words made once with them (the tabs,
// 设置, 分组策略, 暂停…) as well as those bound to the state, as on main.
// What is still Chinese after the change is what a window opened in
// English shows in Chinese too: the data's own names.
func TestWindowsFollowTheLanguage(t *testing.T) {
	defer i18n.Set("zh")
	han := func(texts []string) []string {
		var out []string
		for _, s := range texts {
			if slices.ContainsFunc([]rune(s), func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
				out = append(out, s)
			}
		}
		return out
	}
	for _, w := range []struct {
		name          string
		view          func(u *UI) func()
		page          string
		width, height float32
	}{
		{"home", func(u *UI) func() { return u.view }, "home", 1060, 760},
		{"activity", func(u *UI) func() { return u.view }, "activity", 1060, 760},
		{"panel", func(u *UI) func() { return u.panelView }, "", panelWidth, 600},
	} {
		t.Run(w.name, func(t *testing.T) {
			open := func(lang string) (*UI, *ui.Tester) {
				i18n.Set(lang)
				u := snapUI()
				u.editSnap(func(s *Snapshot) { s.Settings.Language = lang })
				if w.page != "" {
					u.page.Set(w.page)
				}
				tt := ui.NewTesterWith(w.view(u), w.width, w.height, ui.TesterOptions{})
				tt.Advance(time.Second)
				return u, tt
			}
			_, fresh := open("en")
			names := han(fresh.Texts())

			u, tt := open("zh")
			if !slices.Contains(tt.Texts(), "设置") && w.name != "panel" {
				t.Fatalf("the %s in Chinese has no 设置: %q", w.name, tt.Texts())
			}
			// As the app does: i18n.Set, then the snapshot with the settings
			// saved comes to the window.
			i18n.Set("en")
			u.editSnap(func(s *Snapshot) { s.Settings.Language = "en" })
			tt.Advance(time.Second)
			var left []string
			for _, s := range han(tt.Texts()) {
				if !slices.Contains(names, s) {
					left = append(left, s)
				}
			}
			if len(left) > 0 {
				t.Errorf("in English the %s still shows %q", w.name, left)
			}
		})
	}
}
