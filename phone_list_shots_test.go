//go:build mygo0

package main

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
)

// TestPhoneListShots renders the phone's lists that the desktop shows as
// tables (connections, the log, devices, sources, a source's nodes, a
// group's nodes) at 390×844 in paper, paper dark and obsidian, when
// BOWEL_PHONE_SHOTS names a directory:
//
//	BOWEL_PHONE_SHOTS=/tmp/phone go test -run PhoneListShots .
func TestPhoneListShots(t *testing.T) {
	dir := os.Getenv("BOWEL_PHONE_SHOTS")
	if dir == "" {
		t.Skip("BOWEL_PHONE_SHOTS not set")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	defer i18n.Set("zh")
	i18n.Set("zh")
	const W, H = 390, 844
	devices := func() *UI {
		u := gatewayFixture()
		now := time.Now()
		u.snap.Devices = []DeviceView{
			{IP: "192.168.31.101", MAC: "a4:83:e7:01:02:03", Name: "Living-Room-TV-in-the-big-room-downstairs", Via: "auto", Online: true, Conns: 3, Down: 6_100_000_000, Up: 41_000_000, Seen: now},
			{IP: "192.168.31.40", Via: "manual", Online: true, Conns: 7, Down: 1_300_000_000, Up: 90_000_000, Seen: now},
			{IP: "192.168.31.102", Name: "MiTV", Via: "auto", Seen: now.Add(-2 * time.Hour)},
		}
		u.page = "activity"
		u.act.showDevices()
		return u
	}
	scenes := []struct {
		name string
		ui   func() *UI
		open func(u *UI, tt *ui.Tester)
	}{
		{"conns", actUI, nil},
		{"conns-open", actUI, func(u *UI, tt *ui.Tester) {
			u.act.open = "c04"
			actPhoneSettle(tt)
			u.act.connSheet = false // the row as it shows under its sheet
		}},
		{"logs", actUI, func(u *UI, tt *ui.Tester) { u.act.showLogs() }},
		{"devices", devices, func(u *UI, tt *ui.Tester) {
			for _, d := range u.snap.Devices {
				if d.Name == "MiTV" {
					u.act.devOpen = devKey(d)
				}
			}
		}},
		{"providers", providersUIFixture, nil},
		{"provider-nodes", providersUIFixture, func(u *UI, tt *ui.Tester) {
			if err := tt.Click("服务商 A"); err != nil {
				t.Fatal(err)
			}
			actPhoneSettle(tt)
			tt.Scroll(W/2, H/2, 0, 420)
		}},
		{"provider-nodes-by-delay", providersUIFixture, func(u *UI, tt *ui.Tester) {
			if err := tt.Click("服务商 A"); err != nil {
				t.Fatal(err)
			}
			u.prov.sortCol, u.prov.sortDir = "delay", 1
			actPhoneSettle(tt)
			tt.Scroll(W/2, H/2, 0, 420)
		}},
		{"group-nodes", fixtureUI, func(u *UI, tt *ui.Tester) {
			u.snap.Mode = "rule"
			u.phoneOpenCell("routes", "ai")
		}},
	}
	looks := []struct {
		skin string
		dark bool
	}{{"paper", false}, {"paper", true}, {"obsidian", true}}
	only := os.Getenv("BOWEL_PHONE_SHOTS_SCENE")
	for _, sc := range scenes {
		if only != "" && !strings.Contains(only, sc.name) {
			continue
		}
		for _, lk := range looks {
			clear(phoneSheets)
			u := sc.ui()
			u.snap.Settings = settings.Defaults.Clone()
			skinPick(&u.snap.Settings, lk.skin)
			dark := lk.dark
			if f := skinByID(lk.skin).fixed(); f != "" {
				dark = f == "dark"
			}
			tt := ui.NewTesterWith(u.view, W, H, ui.TesterOptions{Dark: dark, Preferences: ui.Preferences{ReduceMotion: true}})
			tt.SetInsets(32, 0, 16, 0)
			actPhoneSettle(tt)
			if sc.open != nil {
				sc.open(u, tt)
				actPhoneSettle(tt)
			}
			name := sc.name + "-" + lk.skin
			if dark {
				name += "-dark"
			}
			f, err := os.Create(filepath.Join(dir, name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, tt.Image()); err != nil {
				t.Fatal(err)
			}
			f.Close()
		}
	}
}
