package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// Small line icons drawn in the text's color.
)

var (
	infoIcon     = icon(`<circle cx="12" cy="12" r="9"/><path d="M12 11v5.5"/><path d="M12 7.6v.01"/>`)
	nextIcon     = icon(`<path d="M9 6l6 6-6 6"/>`)
	scanIcon     = icon(`<path d="M4 8V5.5A1.5 1.5 0 0 1 5.5 4H8"/><path d="M16 4h2.5A1.5 1.5 0 0 1 20 5.5V8"/><path d="M20 16v2.5a1.5 1.5 0 0 1-1.5 1.5H16"/><path d="M8 20H5.5A1.5 1.5 0 0 1 4 18.5V16"/><path d="M7.5 12h9"/>`)
	refreshIcon  = icon(`<path d="M20 11a8 8 0 1 0-2.3 5.7"/><path d="M20 5v6h-6"/>`)
	checkIcon    = icon(`<path d="M5 12.5l4.5 4.5L19 7.5"/>`)
	sortDownIcon = icon(`<path d="M12 5v14"/><path d="M6 13l6 6 6-6"/>`)
	sortUpIcon   = icon(`<path d="M12 19V5"/><path d="M6 11l6-6 6 6"/>`)
	uploadIcon   = icon(`<path d="M12 15V4"/><path d="M7.5 8.5 12 4l4.5 4.5"/><path d="M5 14v4a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2v-4"/>`)
)

// infoTip is an ⓘ whose tooltip says text, and says it to a screen
// reader too.
func infoTip(p *pal, key, text string) ui.Element {
	// TODO(mygo 1.0): .Radius(p.r(9)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key(key).Size(18, 18).Style(s.NoShrink(true), s.Justify(s.Center), s.Align(s.Center), s.Radius(p.r(9)), s.Cursor(s.CursorDefault)).Label(text).Tooltip(text)
	col := p.faint
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		col = p.ink2
	}
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(infoIcon).Size(13, 13).Style(s.TextColor(col))
	})
	return b
}
