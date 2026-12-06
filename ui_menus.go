package main

// Menus are the system's: on macOS, NSMenu, with its look, its keys and
// its scrolling. Only the button that opens one is drawn here.

import (
	"slices"

	"github.com/egoist/mygo/ui"
)

// selectMenu is a drop-down choosing one of options into *cur, as
// ui.Select, but opening the system's menu: words, if given, are what the
// options read as; a *cur that is none of them (a prompt, as "移到…") shows
// as it is. It reports whether a choice changed *cur.
func selectMenu(c *ui.Context, p *pal, cur *string, options, words []string) (ui.Element, bool) {
	if words == nil {
		words = options
	}
	shown := *cur
	if i := slices.Index(options, *cur); i >= 0 {
		shown = words[i]
	}
	b := ui.ButtonBase(c).Row().Gap(6).AlignItems(ui.Center).Padding(6, 10).Radius(p.r(7)).Background(p.card).Border(1, p.hair)
	if b.Hovered() {
		b.BorderColor(p.ink)
	}
	b.Children(func() {
		ui.Text(c, shown).FontSize(12.5).TextColor(p.ink).SingleLine().Grow(1).Basis(0).MinWidth(0)
		chevron(c, p.mute, false)
	})
	changed := false
	b.Menu(func(m *ui.Menu) {
		radioItems(m, cur, options, words, &changed)
	})
	return b, changed
}

// radioItems fills m with options as radio items, the one *cur marked; a
// choice of another sets *cur and *changed.
func radioItems(m *ui.Menu, cur *string, options, words []string, changed *bool) {
	if words == nil {
		words = options
	}
	for i, o := range options {
		if m.Item(words[i]).Radio(o == *cur).Chosen() && o != *cur {
			*cur, *changed = o, true
		}
	}
}
