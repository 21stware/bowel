//go:build mygo0

package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/oboo/moho/internal/settings"
)

// TestFormFieldShots renders the pages that hold the most controls in a few
// skins, when BOWEL_FORM_SHOTS names a directory, to compare the buttons,
// fields and menus before and after a change to them:
//
//	BOWEL_FORM_SHOTS=/tmp/shots go test -run FormFieldShots .
func TestFormFieldShots(t *testing.T) {
	dir := os.Getenv("BOWEL_FORM_SHOTS")
	if dir == "" {
		t.Skip("BOWEL_FORM_SHOTS not set")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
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
	type page struct {
		name string
		make func() *UI
		view func(u *UI) func(*ui.Context)
		w, h int
	}
	main := func(u *UI) func(*ui.Context) { return u.view }
	set := func(u *UI) func(*ui.Context) { return u.settingsView }
	pages := []page{
		{"home", fixtureUI, main, 1060, 760},
		{"routes", func() *UI { u := fixtureUI(); u.home.x, u.home.sub = "routes", "ai"; return u }, main, 1060, 760},
		{"proxy", func() *UI { u := fixtureUI(); u.home.x = "hero"; return u }, main, 1060, 760},
		{"activity", actUI, main, 1060, 760},
		{"providers", providersUIFixture, main, 1060, 760},
		{"setup", setupFixture, main, 1060, 760},
	}
	for _, sec := range []string{"general", "inbound", "dns", "tun", "backup"} {
		pages = append(pages, page{"settings-" + sec, func() *UI { u := fixtureUI(); u.set.section = sec; return u }, set, 760, 760})
	}
	for _, sk := range []struct {
		id   string
		dark bool
	}{{"paper", false}, {"paper", true}, {"machine", false}, {"sakura", false}, {"obsidian", true}} {
		for _, pg := range pages {
			u := pg.make()
			u.snap.Settings = settings.Defaults.Clone()
			skinPick(&u.snap.Settings, sk.id)
			tt := ui.NewTesterWith(pg.view(u), pg.w, pg.h, ui.TesterOptions{Dark: sk.dark, Preferences: ui.Preferences{ReduceMotion: true}})
			tt.Advance(2 * time.Second)
			sfx := sk.id
			if sk.dark {
				sfx += "-dark"
			}
			save(tt, pg.name+"-"+sfx)
		}
	}
}
