package main

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// shows says whether a text reads s exactly.
func shows(tt *ui.Tester, s string) bool { return slices.Contains(tt.Texts(), s) }

// 接受子网路由 on a phone and a tablet: off by default, the list of subnets
// hidden; on, the list under it, which keeps what is typed as a network
// address (issue 474).
func TestTailnetSubnetsPage(t *testing.T) {
	for _, form := range []struct {
		name  string
		w, h  float32
		setup func(*testing.T)
	}{
		{"phone", phoneW, phoneH, func(*testing.T) {}},
		{"tablet", 1133, 744, asTablet},
		{"tablet-upright", 744, 1133, asTablet},
	} {
		t.Run(form.name, func(t *testing.T) {
			form.setup(t)
			onTailnetPage(t)
			u := fixtureUI()
			u.page.Set("settings")
			u.editSnap(func(s *Snapshot) {
				s.Settings.Tailnet.On = true
				s.Core.State = "running"
			})
			if form.name != "phone" {
				u.set.section.Set("tailnet")
			}
			tt := ui.NewTester(u.view, form.w, form.h)
			if form.name != "phone" {
				tt.SetInsets(40, 0, 16, 0)
			}
			tt.Advance(time.Second)
			if form.name == "phone" {
				u.phonePush("/settings/tailnet")
				tt.Advance(time.Second)
			}
			down := func() {
				for range 12 {
					tt.Scroll(ui.Point{X: form.w / 2, Y: form.h / 2}, 0, 400)
				}
				tt.Advance(time.Second)
			}
			down()
			if !shows(tt, "接受子网路由") {
				t.Fatalf("no switch: %q", tt.Texts())
			}
			if shows(tt, "子网") || u.shownSettings().Tailnet.AcceptRoutes {
				t.Errorf("on by default, or the subnets show while it is off")
			}
			shot(t, tt, "tailnet-routes-"+form.name+"-off")

			if err := tt.Click("接受子网路由"); err != nil {
				t.Fatal(err)
			}
			tt.Advance(time.Second)
			if !u.shownSettings().Tailnet.AcceptRoutes || !shows(tt, "子网") {
				t.Fatalf("the switch did not show the subnets: %q", tt.Texts())
			}
			// Typed as an address in the network: kept as the network.
			for _, typed := range []string{"192.168.50.7/24", "10.20.0.0/16"} {
				down()
				ok, f := tvField(tt, "子网")
				if !ok {
					t.Fatalf("no field for the subnets: %+v", tt.AccessAll())
				}
				tt.ClickAt(ui.Point{X: f.Bounds.X + f.Bounds.W/2, Y: f.Bounds.Y + f.Bounds.H/2})
				tt.Type(typed)
				tt.Key(0, ui.KeyEnter)
				tt.Advance(time.Second)
			}
			if got := u.shownSettings().Tailnet.Subnets; !slices.Equal(got, []string{"192.168.50.0/24", "10.20.0.0/16"}) {
				t.Errorf("kept %q", got)
			}
			down()
			shot(t, tt, "tailnet-routes-"+form.name+"-on")
			noUntracked(t, tt)
		})
	}
}

// tvField is the text field named name.
func tvField(tt *ui.Tester, name string) (bool, ui.AccessInfo) {
	for _, a := range tt.AccessAll() {
		if a.Name == name && a.Role == ui.RoleTextField {
			return true, a
		}
	}
	return false, ui.AccessInfo{}
}
