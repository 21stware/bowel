package main

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/settings"
)

// TestSettingsShots draws every settings section on each platform, to look
// the settings over before and after a change: the desktop's window, a
// phone upright and on its side, a tablet's page and a TV, in a few skins
// light and dark. Only with MOHO_SETTINGS_SHOTS naming a directory;
// MOHO_SETTINGS_SKINS narrows the skins (comma separated ids).
func TestSettingsShots(t *testing.T) {
	dir := os.Getenv("MOHO_SETTINGS_SHOTS")
	if dir == "" {
		t.Skip("MOHO_SETTINGS_SHOTS not set")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	looks := []struct {
		skin string
		dark bool
	}{{"paper", false}, {"paper", true}, {"phosphor", true}, {"shanshui", false}, {"riso", false}, {"obsidian", true}}
	if only := os.Getenv("MOHO_SETTINGS_SKINS"); only != "" {
		looks = looks[:0]
		for _, id := range strings.Split(only, ",") {
			looks = append(looks, struct {
				skin string
				dark bool
			}{id, false}, struct {
				skin string
				dark bool
			}{id, true})
		}
	}
	save := func(tt *ui.Tester, name string) {
		t.Helper()
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	mk := func(skin string) *UI {
		u := fixtureUI()
		u.editSnap(func(s *Snapshot) {
			s.Settings = settings.Defaults.Clone()
			skinPick(&s.Settings, skin)
		})
		return u
	}
	defer func(was bool) { railTest = was }(railTest)
	defer func(secs []settingsSection) { settingsSections = secs }(settingsSections) // a TV adds 手机
	for _, lk := range looks {
		k := skinByID(lk.skin)
		if f := k.fixed(); f != "" && lk.dark != (f == "dark") {
			continue
		}
		look := lk.skin + map[bool]string{false: "-light", true: "-dark"}[lk.dark]
		opt := ui.TesterOptions{Dark: lk.dark, ReduceMotion: true}
		for _, sec := range settingsSections {
			// The desktop's window, tall enough for the whole section.
			u := mk(lk.skin)
			u.set.section.Set(sec.id)
			tt := ui.NewTesterWith(u.settingsView, 760, 2200, opt)
			tt.Advance(time.Second)
			tt.Frame() // grids that size from the last frame
			save(tt, "desk-"+look+"-"+sec.id)
			// A phone's page for it, upright.
			u = mk(lk.skin)
			u.page.Set("settings")
			tt = ui.NewTesterWith(u.view, phoneW, 2400, opt)
			tt.Advance(time.Second)
			tt.Frame() // grids that size from the last frame
			u.phoneOpenSection(sec.id)
			tt.Frame()
			tt.Advance(time.Second)
			tt.Frame() // grids that size from the last frame
			save(tt, "phone-"+look+"-"+sec.id)
			// A tablet's page.
			railTest = true
			u = mk(lk.skin)
			u.page.Set("settings")
			u.set.section.Set(sec.id)
			tt = ui.NewTesterWith(u.view, 1024, 2000, opt)
			tt.Advance(time.Second)
			tt.Frame() // grids that size from the last frame
			save(tt, "tablet-"+look+"-"+sec.id)
			// And upright, as narrow as the OnePlus Pad's.
			u = mk(lk.skin)
			u.page.Set("settings")
			u.set.section.Set(sec.id)
			tt = ui.NewTesterWith(u.view, 680, 2000, opt)
			tt.Advance(time.Second)
			tt.Frame() // grids that size from the last frame
			save(tt, "tabletup-"+look+"-"+sec.id)
			railTest = false
		}
		// The phone's list, upright and on its side.
		u := mk(lk.skin)
		u.page.Set("settings")
		tt := ui.NewTesterWith(u.view, phoneW, phoneH, opt)
		tt.Advance(time.Second)
		tt.Frame() // grids that size from the last frame
		save(tt, "phone-"+look+"-list")
		railTest = true
		u = mk(lk.skin)
		u.page.Set("settings")
		tt = ui.NewTesterWith(u.view, phoneH, phoneW, opt)
		tt.Advance(time.Second)
		tt.Frame() // grids that size from the last frame
		save(tt, "phone-land-"+look+"-general")
		railTest = false
		// A TV at 1920×1080: the tablet's, by its remote.
		func() {
			was, secs := onTV, settingsSections
			onTV, railTest = true, true
			defer func() { onTV, railTest, settingsSections = was, false, secs }()
			for _, sec := range append([]settingsSection{{id: "phone"}}, settingsSections...) {
				u := mk(lk.skin)
				u.page.Set("settings")
				tt := ui.NewTesterWith(u.view, 960, 540, opt)
				tt.SetScale(2)
				tt.Frame()
				u.set.section.Set(sec.id)
				tt.Advance(time.Second)
				tt.Frame() // grids that size from the last frame
				save(tt, "tv-"+look+"-"+sec.id)
			}
		}()
	}
}
