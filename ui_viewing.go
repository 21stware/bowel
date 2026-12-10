package main

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/speed"
)

// viewSet is what a window shows now that shows a test's result: each
// test and ping with the number of elements showing it. An element adds
// its own as it is made (see, seePing) and takes them away as it goes, so
// a list that makes only the rows in view counts only those.
type viewSet struct {
	win   string
	tests map[speed.Target]int
	pings map[string]int
	// told is whether the app has been told of the set as it is.
	told bool
}

// watch makes what window win ("window" or "panel") shows that shows a
// test's result known to the app, for as long as the view calling it
// lasts: the app keeps tested what the window shows.
func (u *UI) watch(win string) {
	c := ui.Current()
	if u.views == nil {
		u.views = map[*ui.Context]*viewSet{}
	}
	u.views[c] = &viewSet{win: win, tests: map[speed.Target]int{}, pings: map[string]int{}, told: true}
	ui.OnCleanup(func() { delete(u.views, c) })
}

// see notes that the element being made shows node's delay on url, until
// it goes.
func (u *UI) see(node, url string) {
	if node != "" && url != "" {
		u.seeing(func(v *viewSet, n int) { addCount(v.tests, speed.Target{Node: node, URL: url}, n) })
	}
}

// seePing notes that the element being made shows node's ping, until it
// goes.
func (u *UI) seePing(node string) {
	if node != "" {
		u.seeing(func(v *viewSet, n int) { addCount(v.pings, node, n) })
	}
}

// seeing adds one to the window's count with add now, and takes it away
// as the element being made goes; the app hears of the change once the
// handlers and views of the moment are done.
func (u *UI) seeing(add func(v *viewSet, n int)) {
	c := ui.Current()
	v := u.views[c]
	if v == nil {
		return
	}
	add(v, 1)
	u.tellSoon(c.Post, v)
	ui.OnCleanup(func() {
		add(v, -1)
		u.tellSoon(c.Post, v)
	})
}

func addCount[K comparable](m map[K]int, k K, n int) {
	if m[k] += n; m[k] <= 0 {
		delete(m, k)
	}
}

// tellSoon has the views told on the window's post, once, if they changed:
// it is called from a cleanup too, where the window may be gone.
func (u *UI) tellSoon(post func(func()), v *viewSet) {
	if !v.told {
		return
	}
	v.told = false
	post(func() { u.tell(v) })
}

// tell tells the app what window v shows, if it does not know.
func (u *UI) tell(v *viewSet) {
	v.told = true
	cur := viewing{tests: make([]speed.Target, 0, len(v.tests)), pings: make([]string, 0, len(v.pings))}
	for t := range v.tests {
		cur.tests = append(cur.tests, t)
	}
	for n := range v.pings {
		cur.pings = append(cur.pings, n)
	}
	slices.SortFunc(cur.tests, func(a, b speed.Target) int {
		if c := strings.Compare(a.Node, b.Node); c != 0 {
			return c
		}
		return strings.Compare(a.URL, b.URL)
	})
	slices.Sort(cur.pings)
	last := u.seen[v.win]
	if slices.Equal(last.tests, cur.tests) && slices.Equal(last.pings, cur.pings) {
		return
	}
	if u.seen == nil {
		u.seen = map[string]viewing{}
	}
	u.seen[v.win] = cur
	if u.app != nil {
		u.app.setViewing(v.win, cur)
	}
}
