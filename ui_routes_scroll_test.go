//go:build mygo0

package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func manyRoutesUI() *UI {
	u := fixtureUI()
	node := u.snap.Nodes[0].Name
	u.snap.Routes = nil
	for i := 1; i <= 14; i++ {
		id := fmt.Sprintf("custom-%d", i)
		u.snap.Routes = append(u.snap.Routes, RouteView{
			ID:   id,
			Name: fmt.Sprintf("Group%02d", i),
			Node: node,
		})
	}
	u.snap.Routes = append(u.snap.Routes, RouteView{
		ID:   "default",
		Name: "其他流量",
		Node: node,
	})
	return u
}

func TestHomeRoutesScrollWithManyGroups(t *testing.T) {
	t.Run("routesNormal shows what fits and opens the rest", func(t *testing.T) {
		u := manyRoutesUI()
		tt := ui.NewTester(func() {
			p := windowPal(palette())
			ui.Column().Style(style.Width(340), style.Height(220), style.Overflow(style.Clip)).Children(func() { u.routesNormal(p, 340, 220) })
		}, 340, 220)
		tt.Advance(time.Second)
		shot(t, tt, "routes-normal-overflow")

		if _, ok := tt.Find("Group01"); !ok {
			t.Fatalf("first group missing: %q", tt.Texts())
		}
		if _, ok := tt.Find("其他流量"); !ok {
			t.Errorf("其他流量 not on the board: %q", tt.Texts())
		}
		if _, ok := tt.Find("Group14"); ok {
			t.Errorf("Group14 shown in a cell with no room for it")
		}
		more, ok := tt.Find("个分组策略")
		if !ok {
			for _, s := range tt.Texts() {
				if strings.Contains(s, "个分组策略") {
					ok = true
				}
			}
		}
		if !ok || more.Y >= 220 {
			t.Fatalf("no +N row in view: %q", tt.Texts())
		}
		tt.Click("Group01")
		tt.Advance(time.Second)
		if u.home.x != "routes" || u.home.sub != "custom-1" {
			t.Errorf("clicking Group01: got x=%q sub=%q, want routes/custom-1", u.home.x, u.home.sub)
		}
		u.home.x, u.home.sub = "", ""
		tt.Advance(time.Second)
		for _, s := range tt.Texts() {
			if strings.HasPrefix(s, "+") && strings.Contains(s, "个分组策略") {
				if err := tt.Click(s); err != nil {
					t.Fatal(err)
				}
				break
			}
		}
		tt.Advance(time.Second)
		if u.home.x != "routes" || u.home.sub != "" {
			t.Errorf("clicking +N: got x=%q sub=%q, want routes and the list", u.home.x, u.home.sub)
		}
	})

	t.Run("mapExpanded route cards scroll and click without zooming map", func(t *testing.T) {
		u := manyRoutesUI()
		u.home.x = "map"
		tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{})
		tt.Advance(time.Second)
		shot(t, tt, "map-expanded-many-routes-before")

		place := placeName(u.snap.Nodes[0])
		firstLabel := "Group01 · " + place
		lastLabel := "Group14 · " + place
		g1Before, ok1 := tt.Find(firstLabel)
		g14Before, ok14 := tt.Find(lastLabel)
		if !ok1 || !ok14 {
			t.Fatalf("missing map card labels %q(%v) / %q(%v)", firstLabel, ok1, lastLabel, ok14)
		}
		zoomBefore := u.home.mapView.zoom

		tt.Wheel(g1Before.X+20, g1Before.Y+20, 0, 2000) // to the end of the cards
		tt.Advance(time.Second)
		shot(t, tt, "map-expanded-many-routes-after")

		g14After, _ := tt.Find(lastLabel)
		if g14After.Y >= 760 || g14After.Y <= 50 || g14After.H == 0 {
			t.Fatalf("Group14 card not scrolled into expanded map viewport: got %+v (before %+v)", g14After, g14Before)
		}
		if u.home.mapView.zoom != zoomBefore {
			t.Errorf("scrolling over map route cards zoomed the map: %v -> %v", zoomBefore, u.home.mapView.zoom)
		}

		tt.Click(lastLabel)
		tt.Advance(time.Second)
		if u.home.x != "routes" || u.home.sub != "custom-14" {
			t.Errorf("clicking scrolled map card: got x=%q sub=%q, want routes/custom-14", u.home.x, u.home.sub)
		}
	})

	t.Run("mapExpanded with few groups leaves map below cards interactive", func(t *testing.T) {
		u := fixtureUI()
		u.home.x = "map"
		tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{})
		tt.Advance(time.Second)

		tt.Wheel(600, 250, 0, -120) // on the map, left of the cards
		tt.Advance(time.Second)
		if u.home.mapView.zoom == 0 {
			t.Errorf("scrolling map below few route cards did not zoom map")
		}
	})

	t.Run("map legend stays inside squeezed map and scrolls", func(t *testing.T) {
		u := manyRoutesUI()
		box := ui.Rect{X: 0, Y: 0, W: 700, H: 190}
		tt := ui.NewTester(func() {
			p := windowPal(palette())
			ui.Box().Style(style.Width(box.W), style.Height(box.H), style.Overflow(style.Clip)).Children(func() { u.mapCell(p, "compact", box) })
		}, 700, 190)
		tt.Advance(time.Second)

		g1Before, ok1 := tt.Find("Group01")
		if !ok1 || g1Before.Y < 40 || g1Before.H == 0 {
			t.Fatalf("Group01 in squeezed map legend clipped near/above top edge: %+v", g1Before)
		}

		tt.Wheel(g1Before.X+10, g1Before.Y+20, 0, 400)
		tt.Advance(time.Second)

		g14After, _ := tt.Find("Group14")
		if g14After.Y >= 190 || g14After.Y < 40 || g14After.H == 0 {
			t.Errorf("Group14 in squeezed map legend not scrolled into view: %+v", g14After)
		}
	})
}
