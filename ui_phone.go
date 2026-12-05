package main

import "github.com/egoist/mygo/ui"

// phoneWidth is the width under which a page lays itself out for a phone:
// one column, sheets for menus, room for a thumb. Desktop windows are wider
// than this (the window's minimum), so their layouts are untouched.
const phoneWidth = 600

// onPhone is whether c is laid out at a phone's width.
func onPhone(c *ui.Context) bool {
	w, _ := c.Size()
	return w > 0 && w < phoneWidth
}
