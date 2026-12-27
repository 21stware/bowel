package main

import (
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

// TestSiteShots renders the screenshots the README and the website show, at
// 2× for Retina screens, in each of the interface's languages, when BOWEL_SITE_SHOTS names
// a directory:
//
//	BOWEL_SITE_SHOTS=site/shots CGO_ENABLED=0 go test -run SiteShots .
//
// BOWEL_SITE_SHOTS_LANG renders one language alone, and
// BOWEL_SITE_SHOTS_SKINS=0 leaves the skins out.
//
// scripts/site-shots.sh runs it and compresses the PNGs.
func TestSiteShots(t *testing.T) {
	dir := os.Getenv("BOWEL_SITE_SHOTS")
	if dir == "" {
		t.Skip("BOWEL_SITE_SHOTS not set")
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
	render := func(view func(), w, h float32, dark bool, settle func(*ui.Tester)) *ui.Tester {
		// A still picture: what blinks holds on.
		tt := ui.NewTesterWith(view, w, h, ui.TesterOptions{Dark: dark, ReduceMotion: true})
		tt.SetScale(2)
		tt.Advance(time.Second)
		if settle != nil {
			settle(tt)
		}
		return tt
	}
	defer i18n.Set("zh")
	defer func(f func() string) { mcpCommand = f }(mcpCommand)
	mcpCommand = func() string { return "/Applications/bowel.app/Contents/MacOS/bowel" }
	for _, lang := range i18n.Languages {
		if only := os.Getenv("BOWEL_SITE_SHOTS_LANG"); only != "" && only != lang {
			continue
		}
		i18n.Set(lang)
		for _, dark := range []bool{false, true} {
			sfx := "-" + lang
			if dark {
				sfx += "-dark"
			}

			u := siteUI()
			save(render(u.view, 1060, 760, dark, nil), "home"+sfx)

			// 路由组 at a group: how it leaves, and what it takes.
			for name, tab := range map[string]string{"routes": "", "groups": "rules"} {
				u = siteUI()
				siteGroups(u)
				save(render(u.view, 1060, 760, dark, func(tt *ui.Tester) {
					u.openRoutes("ai", "")
					u.cellTab().Set(tab)
					tt.Frame()
					tt.Advance(2 * time.Second)
				}), name+sfx)
				if got := u.page.Peek(); got != "routes" {
					t.Fatalf("%s: the window is at %q, not 路由组", name, got)
				}
			}

			u = siteUI()
			save(render(u.view, 1060, 760, dark, func(tt *ui.Tester) {
				u.home.x.Set("map")
				tt.Frame()
				tt.Advance(2 * time.Second)
			}), "map"+sfx)

			u = siteUI()
			u.page.Set("activity")
			conns, logs := actFixtureConns(), actFixtureLogs()
			shotWords(&conns)
			shotWords(&logs)
			u.act.apply(conns, logs)
			save(render(u.view, 1060, 760, dark, nil), "activity"+sfx)

			u = siteUI()
			provFixture(u)
			u.editSnap(func(s *Snapshot) { shotWords(&s.Providers) })
			save(render(u.view, 1060, 760, dark, nil), "providers"+sfx)

			u = siteUI()
			save(render(u.panelView, 320, 490, dark, nil), "panel"+sfx)

			for _, sec := range []string{"rules", "mcp"} {
				u = siteUI()
				u.set.section.Set(sec)
				save(render(u.settingsView, 760, 760, dark, nil), "settings-"+sec+sfx)
			}
		}

		if os.Getenv("BOWEL_SITE_SHOTS_SKINS") == "0" {
			continue
		}
		for _, k := range allSkins() {
			dark := k.fixed() == "dark"
			u := siteUI()
			u.editSnap(func(s *Snapshot) { s.Settings = settings.Defaults.Clone(); skinPick(&s.Settings, k.id) })
			save(render(u.view, 1060, 760, dark, nil), "skin-"+k.id+"-"+lang)
		}
	}
}

// siteGroups gives u a group of the user's own, above the built-in ones,
// with an app and sites of theirs in it.
func siteGroups(u *UI) {
	name := i18n.T("工作", "Work")
	if l := map[string]string{"ja": "仕事", "zh-Hant": "工作"}[i18n.Lang()]; l != "" {
		name = l
	}
	u.editSnap(func(s *Snapshot) {
		s.Settings = settings.Defaults.Clone()
		st := &s.Settings
		for _, id := range []string{routes.Default, "work", routes.Reject, "ai", "media", "dev", "direct"} {
			g := routes.GroupConf{ID: id}
			if id == "work" {
				g.Name = name
			}
			st.Routing.Groups = append(st.Routing.Groups, g)
		}
		st.Routing.Services = append(st.Routing.Services, routes.ServiceConf{ID: "corp", Custom: true, Name: "Acme", Group: "work"})
		st.Rules = append(st.Rules,
			routes.UserRule{Kind: routes.KindSuffix, Value: "corp.example", Route: "work", Service: "corp"},
			routes.UserRule{Kind: routes.KindSuffix, Value: "git.corp.example", Route: "work", Service: "corp"})
		s.Routes = slices.Insert(s.Routes, 1, RouteView{ID: "work", Name: name, Rules: 2, Auto: true, Node: s.Nodes[3].Name})
	})
}
