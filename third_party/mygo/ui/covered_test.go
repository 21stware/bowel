package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// Covered follows what is open over the view: a popover, a dialog with
// another in it, an overlay made modal, as a sheet is, but not a toast.
func TestCovered(t *testing.T) {
	pop, dialog, inner, sheet, away := NewSignal(false), NewSignal(false), NewSignal(false), NewSignal(false), NewSignal(false)
	var covered Reader[Covering]
	var c *Context
	tt := NewTester(func() {
		c = Current()
		covered = c.Covered()
		Popover(Button("More"), pop, func(Element) { Text("in the popover") })
		DialogBase(dialog, func(_, panel Element) {
			panel.Style(style.Width(100), style.Height(100)).Children(func() {
				DialogBase(inner, func(_, panel Element) { panel.Children(func() { Text("inner") }) })
			})
		})
		Box().Hidden(away.Get).Children(func() {
			Show(sheet.Get, func() {
				Overlay(func() { Box().Modal().Children(func() { Text("in the sheet") }) })
			})
		})
	}, 400, 600)
	var seen []Covering
	step := func(what string, want Covering, do func()) {
		t.Helper()
		do()
		tt.Frame()
		seen = append(seen, covered.Get())
		if got := covered.Get(); got != want {
			t.Errorf("%s: covered %v, want %v (%v)", what, got, want, seen)
		}
	}
	step("nothing open", Uncovered, func() {})
	step("a popover", CoveredInPart, func() { pop.Set(true) })
	step("the popover closed", Uncovered, func() { pop.Set(false) })
	step("a toast", Uncovered, func() { c.Toast("Saved") })
	step("a dialog", CoveredWhole, func() { dialog.Set(true) })
	step("one in it", CoveredWhole, func() { inner.Set(true) })
	step("the inner closed", CoveredWhole, func() { inner.Set(false) })
	step("both closed", Uncovered, func() { dialog.Set(false) })
	step("a sheet", CoveredWhole, func() { sheet.Set(true) })
	step("hidden with its page", Uncovered, func() { away.Set(true) })
	step("shown again", CoveredWhole, func() { away.Set(false) })
	step("the sheet closed", Uncovered, func() { sheet.Set(false) })
}
