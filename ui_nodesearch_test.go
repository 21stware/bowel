package main

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Searching the nodes until none match keeps the field focused: the empty
// list still holds the header, so the keys that follow land in the field.
func TestNodeSearchKeepsFocusWhenNothingMatches(t *testing.T) {
	u := fixtureUI()
	tt := ui.NewTester(u.view, 1060, 1000)
	u.home.x, u.home.sub = "routes", "media"
	tt.Frame()
	tt.Advance(2 * time.Second)
	// The field sits just before 全部测速.
	b, ok := tt.Find("全部测速")
	if !ok {
		t.Fatalf("no 全部测速: %q", tt.Texts())
	}
	tt.ClickAt(b.X-regionBarGap-regionSearchW/2, b.Y+b.H/2)
	tt.Frame()
	if on, _ := tt.TextInputActive(); !on {
		t.Fatal("clicking the search did not focus it")
	}
	// A key at a time, as typed: nothing matches from the first z.
	for _, k := range "zzzz" {
		tt.Type(string(k))
		tt.Frame()
	}
	if !tt.HasText("没有符合条件的节点") {
		t.Fatalf("no empty state: %q", tt.Texts())
	}
	if on, _ := tt.TextInputActive(); !on || u.home.query != "zzzz" {
		t.Fatalf("query %q, focused %v: the search lost focus once nothing matched", u.home.query, on)
	}
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	tt.Type("y")
	tt.Frame()
	if u.home.query != "zzzy" {
		t.Fatalf("query %q after backspace and y, want zzzy", u.home.query)
	}
}

// The node list's column names order it: by name as people read numbers,
// by ping with the silent ones last, and back by the main target's delay.
func TestNodeSortByColumn(t *testing.T) {
	ns := []NodeView{
		{Display: "香港 10", Delay: 50, Tested: true, Ping: 0},
		{Display: "香港 2", Delay: 300, Tested: true, Ping: 20},
		{Display: "Japan 1", Delay: 120, Tested: true, Ping: 80},
		{Display: "日本 3", Tested: false, Ping: 40},
	}
	order := func(by string) []string {
		l := slices.Clone(ns)
		sortNodes(l, func(n NodeView) NodeView { return n }, by)
		var out []string
		for _, n := range l {
			out = append(out, n.Display)
		}
		return out
	}
	for by, want := range map[string][]string{
		"":     {"香港 10", "Japan 1", "香港 2", "日本 3"},
		"ping": {"香港 2", "日本 3", "Japan 1", "香港 10"},
		"name": {"Japan 1", "日本 3", "香港 2", "香港 10"},
	} {
		if got := order(by); !slices.Equal(got, want) {
			t.Errorf("sort %q: %q, want %q", by, got, want)
		}
	}
	if naturalCompare("node-2", "Node-10") >= 0 || naturalCompare("a01", "a1") != 0 {
		t.Error("naturalCompare: numbers or case compared as text")
	}
}

// Clicking a column's name in the picker sorts by it.
func TestNodeSortHeaderClick(t *testing.T) {
	u := fixtureUI()
	tt := ui.NewTester(u.view, 1060, 1000)
	u.home.x, u.home.sub = "routes", "media"
	tt.Frame()
	tt.Advance(2 * time.Second)
	for _, tc := range []struct{ label, key, shown string }{
		{"名称", "name", "名称 ↑"},
		{"Ping", "ping", "↓ Ping"},
	} {
		b, ok := tt.Find(tc.label)
		if !ok {
			t.Fatalf("no %s head: %q", tc.label, tt.Texts())
		}
		tt.ClickAt(b.X+b.W/2, b.Y+b.H/2)
		tt.Frame()
		if u.home.sortBy != tc.key || !tt.HasText(tc.shown) {
			t.Fatalf("after clicking %s: sortBy %q, texts %q", tc.label, u.home.sortBy, tt.Texts())
		}
	}
}
