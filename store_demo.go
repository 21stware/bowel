//go:build storedemo

package main

import (
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/skinpack"
)

// A build of the App Store's pictures (scripts/store-shots.sh, -tags
// storedemo), never one that ships: it opens the demo (demo_store.go) in
// place of the app, for the simulator, which can't run the core. In its
// environment, BOWEL_DEMO_LANG is the interface's language and
// BOWEL_DEMO_SCENE one of storeScenes, or a skin's id for the home page in it;
// BOWEL_DEMO_SKINS is the folder of the skins that are not built in.
func init() {
	storeDemo = func() error {
		if l := os.Getenv("BOWEL_DEMO_LANG"); l != "" {
			i18n.Set(l)
		}
		name := os.Getenv("BOWEL_DEMO_SCENE")
		sc := storeScene{skin: name}
		if name == "" {
			sc = storeScenes[0]
		}
		for _, s := range storeScenes {
			if s.name == name {
				sc = s
			}
		}
		// A skin that isn't built in, from the repository's folder of them.
		if dir := os.Getenv("BOWEL_DEMO_SKINS"); dir != "" && sc.skin != "" && !slices.Contains(skinpack.Builtin(), sc.skin) {
			if _, err := skinpack.Register(filepath.Join(dir, sc.skin)); err != nil {
				return err
			}
			skinsMade.remake()
		}
		// The status bar over the pictures says 9:41, so what happened just
		// now is of then.
		now := time.Now()
		shift := time.Date(now.Year(), now.Month(), now.Day(), 9, 41, 0, 0, time.Local).Sub(now)
		storeNoted = func(t time.Time) time.Time { return t.Add(shift) }
		mygo.App.WhenReady(func() {
			u := storeUI(sc.skin)
			u.win = mygo.NewWindow(mygo.WindowOptions{Title: "Bowel", BackgroundColor: "light-dark(#f6f4ef, #171615)", Content: ui.View(u.view)})
			if sc.open != nil {
				// Once the window is laid out, and knows which shell it is.
				time.AfterFunc(time.Second, func() { mygo.RunOnMain(func() { sc.open(u) }) })
			}
		})
		return mygo.App.Run()
	}
}
