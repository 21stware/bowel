//go:build mygo0

package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The rules every table of the window draws by: 连接, 设备, a source's
// nodes in 提供商, a route group's nodes, 明细's tables. A table is a head
// over rows divided by hairlines (no zebra); its numbers are right-aligned
// in tabular figures, its words left-aligned, and a head stands over its
// cells' edge. Text that doesn't fit ends in "…" and shows whole in a
// tooltip, never cut off silently. Status colors (a delay's good, slow or
// failed, a connection blocked or failed) say something; everything else
// is ink, ink2 or mute.
const (
	tableHeadTop    = 9 // a head's padding above its names
	tableHeadBottom = 7 // and below them, over its rule
	tableRowY       = 8 // a row's padding above and below its line
	// tableRowYTouch is a phone list's row padding: the desktop's, and a
	// finger's room more, the rows lines of a card rather than a table's.
	tableRowYTouch = 10
	tableHeadTrack = .6
)

// tableHeadRule is the line under a table's head: a shade firmer than the
// lines between rows, so the head reads as one.
func tableHeadRule(e ui.Element, p *pal) ui.Element {
	return e.BorderWidth(0, 0, 1, 0).BorderColor(p.hair)
}

// tableRowRule is the line under a row.
func tableRowRule(e ui.Element, p *pal) ui.Element {
	return e.BorderWidth(0, 0, 1, 0).BorderColor(p.hair2)
}

// tableHeadText is a column's name in a head.
func tableHeadText(p *pal, s string, col style.Color) ui.Element {
	return p.word(s).Style(style.FontSize(textLabel), style.FontWeight(600), style.LetterSpacing(tableHeadTrack), style.TextColor(col), style.NoWrap(true))
}

// tableSortHead is the name of a column the rows can be ordered by, as a
// button: on is whether they are, asc which way, which the arrow shows,
// in ink. Over a column they are not ordered by, the name darkens and a
// faint arrow shows the way a click orders them (next). A column of
// numbers (end) has its name at the right, over the numbers' last digit,
// and the arrow before it, so neither moves the name.
func tableSortHead(p *pal, key any, label string, on, asc, next, end bool, onClick func()) ui.Element {
	b := ui.ButtonBase().Key(key).Style(style.Direction(style.Horizontal), style.Gap(3), style.Align(style.Center), style.MinWidth(0)).Label(label).OnClick(onClick)
	if end {
		// TODO(mygo 1.0): .Justify is an attribute now: put s.Justify(…) in the element's Style, given a signal or a function of the state
		b.Justify(style.End)
	} else {
		// TODO(mygo 1.0): .Justify is an attribute now: put s.Justify(…) in the element's Style, given a signal or a function of the state
		b.Justify(style.Start)
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hover := b.Hovered()
	b.Children(func() {
		col, arrow := p.mute, p.faint
		up := asc
		switch {
		case on:
			col, arrow = p.ink, p.ink
		case hover:
			col, up = p.ink2, next
		}
		mark := func() {
			if !on && !hover {
				return
			}
			ic := sortDownIcon
			if up {
				ic = sortUpIcon
			}
			// TODO(mygo 1.0): .TextColor(arrow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(ic).Style(style.Width(10), style.Height(10), style.NoShrink(true), style.TextColor(arrow))
		}
		if end {
			mark()
		}
		tableHeadText(p, label, col).Style(style.Shrink(1), style.MinWidth(0), style.Ellipsis("…"))
		if !end {
			mark()
		}
	})
	return b
}

// tableRowFill colors a row: chosen (open, the current one) a faint wash
// of ink, a shade more under the pointer; else the hover color under it.
// Ink's wash reads on every skin's paper, light or dark.
func tableRowFill(row ui.Element, p *pal, chosen bool) ui.Element {
	hover := row.Hovered()
	switch {
	case chosen && hover:
		row.Background(p.ink.Alpha(.09))
	case chosen:
		row.Background(p.ink.Alpha(.06))
	case hover:
		row.Background(p.hover)
	}
	return row
}

// tableRowOpen colors a row open on its detail (a connection's, a
// device's record): the detail's paper2, so the two read as one block.
func tableRowOpen(row ui.Element, p *pal, open bool) ui.Element {
	switch {
	case open:
		row.Background(p.paper2)
	case row.Hovered():
		row.Background(p.hover)
	}
	return row
}

// tableRowOpenTouch is tableRowOpen on a touch screen: open, the detail's
// paper2; pressed, the hover color, as a finger has no hover. A finger
// resting on a list as it scrolls lights no row this way.
func tableRowOpenTouch(row ui.Element, p *pal, open bool) ui.Element {
	switch {
	case open:
		row.Background(p.paper2)
	case row.Pressed():
		row.Background(p.hover)
	}
	return row
}

// holdFull is cellClip's tooltip on a touch screen, which has none: a long
// press of row, whose text was cut short (cut), shows full as a toast.
func (u *UI) holdFull(row ui.Element, cut bool, full string) {
	if cut && row.LongPressed() {
		u.toasts = append(u.toasts, full)
	}
}

// sortMark is the arrow by the name of the order rows are in, as a
// table's head shows it (tableSortHead): up for ascending.
func sortMark(asc bool, col style.Color) ui.Element {
	ic := sortDownIcon
	if asc {
		ic = sortUpIcon
	}
	return ui.Icon(ic).Style(style.Width(10), style.Height(10), style.NoShrink(true), style.TextColor(col))
}

// cellClip cuts e, a cell's text, to one line ending in "…", and gives it
// full as a tooltip once a frame has cut it.
func cellClip(e ui.Element, full string) ui.Element {
	e = e.MaxLines(1).Ellipsis("…")
	if e.Truncated() {
		e.Tooltip(full)
	}
	return e
}

// cellNum is a number in a cell: tabular figures, on one line, at the
// cell's right.
func cellNum(s string, size float32, col style.Color) ui.Element {
	return ui.Text(s).Style(style.FontSize(size), style.FontFeatures("tnum"), style.TextColor(col), style.NoWrap(true), style.TextAlign(style.End))
}

// holdOrder keeps rows where they were while held: the rows of prev still
// shown keep their order, and the new ones follow it in the order sorted
// gives them. A live table sorted by a changing number (a rate) holds
// still under the pointer this way, and sorts again once it leaves.
func holdOrder[T any, K comparable](sorted, prev []T, key func(T) K) []T {
	at := make(map[K]int, len(sorted))
	for i, r := range sorted {
		at[key(r)] = i
	}
	out := make([]T, 0, len(sorted))
	used := make([]bool, len(sorted))
	for _, r := range prev {
		if i, ok := at[key(r)]; ok && !used[i] {
			out = append(out, sorted[i]) // the row as it is now
			used[i] = true
		}
	}
	for i, r := range sorted {
		if !used[i] {
			out = append(out, r)
		}
	}
	return out
}
