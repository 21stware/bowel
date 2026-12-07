//go:build mygo0

package main

import "github.com/egoist/mygo/ui"

// phoneWidth is the width under which a page lays itself out for a phone:
// one column, sheets for menus, room for a thumb. Desktop windows are wider
// than this (the window's minimum), so their layouts are untouched.
const phoneWidth = 600

// The phone's type scale, in DIPs: 12 for times and tags, 13 for the line
// under a title, 14 and 15 for body and values, 16 for a row's title, 17
// for a section's, 20 and up for a page's and the big numbers. No half
// sizes: between two steps they read as a mistake. Weights are the
// desktop's; Android's text engine sets them a step heavier
// (third_party/mygo/internal/text/paint_android.go, paintWeight).

// onPhone is whether c is laid out at a phone's width.
func onPhone() bool {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w, _ := c.Size()
	return w > 0 && w < phoneWidth
}
