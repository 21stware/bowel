package main

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/routes"
)

// phoneNameRoom is the least a node's name has on a phone's line: about
// a dozen letters at its size, the region and a word after it (TG #1217:
// "[] DE…" said neither).
const phoneNameRoom = 100

// longNodeNames gives the fixture's nodes names as long as a
// subscription's, and returns them.
func longNodeNames(u *UI) []string {
	var names []string
	u.editSnap(func(s *Snapshot) {
		for i := range s.Nodes {
			s.Nodes[i].Display = fmt.Sprintf("[] DE-%02d-Frankfurt-hysteria2-56483", i)
			s.Nodes[i].Ping = 300 + i
			s.Nodes[i].Download = &DownloadTest{Mbps: 64}
			names = append(names, s.Nodes[i].Display)
		}
	})
	return names
}

// listedName is the box of the first of names shown below y: a node's
// name is also in the hero, above the list.
func listedName(tt *ui.Tester, names []string, y float32) (string, ui.Rect, bool) {
	for _, n := range names {
		if r, ok := tt.Find(n); ok && r.Y > y && r.W > 0 {
			return n, r, true
		}
	}
	return "", ui.Rect{}, false
}

// onRow says whether the first text s is within the row of the name at r:
// from its top to h below.
func onRow(tt *ui.Tester, s string, r ui.Rect, h float32) bool {
	b, ok := tt.Find(s)
	return ok && b.Y >= r.Y-6 && b.Y < r.Y+h
}

// TG #1217: 分组策略 on a phone, 360 and 412 wide, in 自动最快 and in
// 顺序选择 (whose rows also have ↑ ↓ ×), leaves a node's name room to read,
// not the desktop's columns' leftover; and its Ping says on the row that
// it is direct, apart from the delay through the node.
func TestPhonePickerNameRoom(t *testing.T) {
	for _, w := range []float32{360, 412} {
		for _, mode := range []string{routes.ModeAuto, routes.ModeOrder} {
			u := fixtureUI()
			names := longNodeNames(u)
			u.snap.Update(func(s *Snapshot) {
				s.Settings.Routing.ChangePolicy("ai", func(q *routes.Policy) {
					q.Mode = mode
					if mode == routes.ModeOrder {
						q.Order = []string{s.Nodes[0].Name, s.Nodes[1].Name}
					}
				})
			})
			tt := ui.NewTester(u.view, w, 800)
			tt.SetInsets(32, 0, 16, 0)
			phoneSettle(tt)
			u.phoneOpenCell("routes", "ai")
			u.cellTab().Set("")
			phoneSettle(tt)
			phoneShots(t, tt, fmt.Sprintf("picker-%s-%v", mode, w))
			head, ok := tt.Find("来源顺序")
			if !ok {
				t.Fatalf("%v %s: no head: %q", w, mode, tt.Texts())
			}
			n, r, ok := listedName(tt, names, head.Y)
			if !ok {
				t.Fatalf("%v %s: no node listed: %q", w, mode, tt.Texts())
			}
			if r.W < phoneNameRoom {
				t.Errorf("%v %s: %q has %v wide, under %v", w, mode, n, r.W, phoneNameRoom)
			}
			if !tt.HasExactText("经节点") || !tt.HasExactText("Ping") {
				t.Errorf("%v %s: no via-node and Ping sort controls", w, mode)
			}
			if !onRow(tt, "直连 Ping", r, 60) {
				t.Errorf("%v %s: %q's row doesn't say its Ping is direct", w, mode, n)
			}
			noUntracked(t, tt)
		}
	}
}

// On a computer the node picker keeps its table: Ping is the column's
// name over it, not said on the rows.
func TestDesktopPickerKeepsColumns(t *testing.T) {
	_, tt, _, _ := draftFixture(t, 1100)
	if !tt.HasExactText("Ping") {
		t.Errorf("no Ping column: %q", tt.Texts())
	}
	if tt.HasText("直连 Ping") {
		t.Errorf("a desktop row says 直连 Ping: its column's name says it")
	}
}

// TG #1214: a source's nodes on a phone say which number is which: the
// delay through the node is named, Ping is named direct, and the name
// keeps its room.
func TestPhoneProviderNodeNumbersNamed(t *testing.T) {
	for _, w := range []float32{360, 412} {
		clear(phoneSheets)
		u := providersUIFixture(t)
		names := longNodeNames(u)
		tt := ui.NewTester(u.view, w, 800)
		phoneSettle(tt)
		if err := tt.Click("服务商 A"); err != nil {
			t.Fatal(err)
		}
		phoneSettle(tt)
		phoneShots(t, tt, fmt.Sprintf("provider-%v", w))
		n, r, ok := listedName(tt, names, 0)
		if !ok {
			t.Fatalf("%v: no node listed: %q", w, tt.Texts())
		}
		if r.W < phoneNameRoom {
			t.Errorf("%v: %q has %v wide, under %v", w, n, r.W, phoneNameRoom)
		}
		if !onRow(tt, "经节点", r, r.H) {
			t.Errorf("%v: %q's delay isn't named on its line", w, n)
		}
		if !onRow(tt, "· 直连 Ping", r, 50) {
			t.Errorf("%v: %q's Ping isn't named direct", w, n)
		}
		noUntracked(t, tt)
	}
}
