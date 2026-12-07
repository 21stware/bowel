//go:build android

package main

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/oboo/moho/internal/droidtv"
)

// On a TV the remote drives the app: its arrows move the focus to the
// nearest button that way, OK clicks it, and the ring is thick enough to
// see from the sofa (mygo's ui.SpatialFocus). The device module that
// tells a TV comes up some time after the app is ready, so it is asked
// until it answers, for up to half a minute.
func init() {
	mygo.App.WhenReady(func() {
		go func() {
			for range 120 {
				if d, err := droidtv.NewDevice(); err == nil {
					// TODO(mygo 1.0): ui.SpatialFocus is not in 1.0: see docs/ui/migration.md
					ui.SpatialFocus = d.TV()
					return
				}
				time.Sleep(250 * time.Millisecond)
			}
		}()
	})
}
