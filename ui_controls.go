package main

// The controls: buttons, fields, selects (the buttons that open the
// system's menus), segmented controls and chips. Every one is drawn from
// the tokens here, so that a button beside a field is as tall as it, its
// word sits on the field's baseline, and a skin changes them all at once.
//
// Three heights, one for each place a control stands:
//
//	ctlS 28  a head's actions and a row's own buttons: 更新, 更多, 删除
//	ctlM 32  a line of controls: a field, a search, a select, a segmented
//	         control, and the buttons that stand beside them
//	ctlL 38  the add bar of 提供商 and the first step's field
//
// and, on a touch screen, ctlTouch 44: no finger target is less, though
// a chip may show a smaller face of it (touchFace, ctlTouchFace 34).

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	ctlS     = 28
	ctlM     = 32
	ctlL     = 38
	ctlTouch = 44

	// ctlTouchFace is the face a phone's chip or small button shows of
	// its ctlTouch (touchFace): a row of them stays light.
	ctlTouchFace = 34

	ctlR      = 7    // a control's corners, before the skin's rounding
	ctlFont   = 12.5 // a control's word (textBody)
	ctlIcon   = 14   // a glyph beside a control's word
	ctlGap    = 6    // between a glyph or a chevron and the word
	ctlChipH  = 26   // a chip: one choice of a row of toggles, pill-round
	ctlSegPad = 2    // a segmented control's track around its segments
)

// ctlPadX is the room either side of a control's word at height h.
func ctlPadX(h float32) float32 {
	switch {
	case h >= ctlL:
		return space4
	case h >= ctlM:
		return space3
	}
	return 10
}

// ctlKind is what a button does, and so how it looks.
type ctlKind int

const (
	// ctlPlain is a button among others: a hairline frame on the card.
	ctlPlain ctlKind = iota
	// ctlPrimary is the one thing to do here: filled with the accent.
	ctlPrimary
	// ctlDanger takes something away: its word in the signal color.
	ctlDanger
	// ctlDangerArmed is ctlDanger asking to be pressed once more, or the
	// danger a dialog is there for: filled with the signal color.
	ctlDangerArmed
	// ctlQuiet is a button with no frame until the pointer is on it: ＋
	// 筛选, a close ×.
	ctlQuiet
)

// ctlFrame makes b, a ButtonBase, a control of kind k h tall: its size,
// corners, frame, fill and their hover and pressed states. It returns the
// color its word and glyphs take. Callers give it their own children; a
// disabled one is dimmed by the toolkit (Disabled), and takes no hover.
func ctlFrame(b ui.Element, p *pal, k ctlKind, h float32) style.Color {
	b.Row().Gap(ctlGap).AlignItems(style.Center).Justify(style.Center).Height(h).Shrink(0).
		Padding(0, ctlPadX(h)).Radius(p.r(ctlR))
	hov, down := b.Hovered(), b.Pressed()
	switch k {
	case ctlPrimary:
		col := p.onAccent
		if p.console {
			// A terminal's primary is the accent's outline, its word.
			b.Border(1, p.accentLine)
			col = p.accentLine
			if down {
				b.Background(p.accent.Alpha(.18))
			} else if hov {
				b.Background(p.accent.Alpha(.10))
			}
			return col
		}
		fill := p.accent
		if down {
			fill = fill.Mix(p.onAccent, .2)
		} else if hov {
			fill = fill.Mix(p.onAccent, .1)
		}
		lit(b.Background(fill), p)
		return col
	case ctlDangerArmed:
		// White on the red: the skin's onAccent is made for its accent
		// and reads dark on some skins.
		fill := p.signal
		if down {
			fill = fill.Mix(style.RGB(0, 0, 0), .15)
		} else if hov {
			fill = fill.Mix(style.RGB(0, 0, 0), .08)
		}
		b.Background(fill).Border(1, fill)
		return style.Hex("#ffffff")
	case ctlQuiet:
		if down {
			b.Background(p.hair)
		} else if hov {
			b.Background(p.hair2)
		}
		if hov || down {
			return p.ink
		}
		return p.ink2
	}
	// ctlPlain and ctlDanger: a hairline frame on the card.
	b.Background(p.card).Border(1, p.hair)
	edge := p.mute
	col := p.ink
	if k == ctlDanger {
		edge, col = p.signal, p.signal
	}
	switch {
	case down:
		b.Background(p.hair2).BorderColor(edge)
	case hov:
		b.BorderColor(edge)
	}
	return col
}

// focusUnasked says whether a field may take the focus the user did not
// ask for by tapping it: a page opening on its field, a panel on its
// search, the rule field again after a rule is added. On a desktop that
// saves a click; on Android the focus brings the on-screen keyboard up
// over the page, so there a field waits to be tapped.
func focusUnasked() bool { return unaskedFocus }

// unaskedFocus is focusUnasked's answer; a test turns it off to see the
// pages as Android has them.
var unaskedFocus = !onAndroid

// ctlOff is a primary button that can't be pressed yet (nothing typed to
// add): the accent would say "press me", and the toolkit's dimming makes
// its word unreadable on a dark skin, so it is a quiet gray block with
// its word in mute, in every skin. It is said to be disabled, but keeps
// the focus a TV's remote walks through (AccessDisabled): its click must
// do nothing. It returns the word's color.
func ctlOff(b ui.Element, p *pal) style.Color {
	b.AccessDisabled(true).Background(p.hair2).Border(1, p.hair2).Shadow(0, 0, 0, 0, style.Color{})
	return p.mute
}

// ctlWord is a control's word, one line: a label never breaks, as
// "ドメインをコピー" on two lines reads as two buttons. Capitals and a
// monospace are wider, so their Latin is a size smaller.
func ctlWord(p *pal, label string, col style.Color, weight int) ui.Element {
	size := float32(ctlFont)
	if (p.caps || p.mono()) && latin(label) {
		size = 11.5
	}
	return p.word(label).Style(style.FontSize(size), style.FontWeight(style.Weight(weight)), style.TextColor(col), style.NoWrap(true))
}

// button is a button of kind k h tall reading label.
func button(p *pal, label string, k ctlKind, h float32) ui.Element {
	b := ui.ButtonBase().Label(label)
	col := ctlFrame(b, p, k, h)
	w := 500
	if k == ctlPrimary || k == ctlDangerArmed {
		w = 600
	}
	return b.Children(func() { ctlWord(p, label, col, w) })
}

// busyButton is button while what it started runs: its word says so, it
// takes no second press, and assistive technology hears it is busy.
func busyButton(p *pal, label, busyLabel string, k ctlKind, h float32, busy bool) ui.Element {
	if !busy {
		return button(p, label, k, h)
	}
	return button(p, busyLabel, k, h).Disabled(true).Busy(true)
}

// selectBtn is the button that opens a menu (the system's, b.Menu) or a
// list: label, and a chevron pointing down, or up while open. A select's
// word may be cut short where the row is tight, so it ellipsizes rather
// than pushing its chevron out, and the whole of it is its tooltip.
func selectBtn(p *pal, label string, h float32, open bool) ui.Element {
	b := ui.ButtonBase().Label(label)
	col := ctlFrame(b, p, ctlPlain, h)
	// TODO(mygo 1.0): .PaddingRight is an attribute now: put s.PaddingRight(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Justify is an attribute now: put s.Justify(…) in the element's Style, given a signal or a function of the state
	b.Justify(style.SpaceBetween).PaddingRight(ctlPadX(h) - 2)
	return b.Children(func() {
		ctlWord(p, label, col, 500).Style(style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
		chevron(p.mute, open)
	})
}

// ctlField makes in, a text input, a field h tall: the card, a hairline
// that darkens under the pointer and takes the accent with the focus, with
// a soft halo of it, as the controls' focus ring.
func ctlField(in ui.Element, p *pal, h float32) ui.Element {
	in.Height(h).Padding(0, ctlPadX(h)-2).Radius(p.r(ctlR)).Background(p.card).Border(1, p.hair).
		FontSize(ctlFont).FocusRing(false)
	return fieldState(in, p, in.Focused())
}

// ctlFieldBox is ctlField for a box that holds an input and more (a glyph,
// a button): the box is the frame, its input bare; focused is whether the
// input has the focus.
func ctlFieldBox(box ui.Element, p *pal, h float32, focused bool) ui.Element {
	box.Row().AlignItems(style.Center).Height(h).Padding(0, ctlPadX(h)-2).Gap(ctlGap).Radius(p.r(ctlR)).
		Background(p.card).Border(1, p.hair)
	return fieldState(box, p, focused)
}

// fieldState gives a field's frame, f, its hover and focus: a hairline
// that darkens under the pointer, and the accent with a soft halo of it
// while what is typed into it has the focus. Call it after the children,
// where whether the input has the focus is known.
func fieldState(f ui.Element, p *pal, focused bool) ui.Element {
	switch {
	case focused:
		f.BorderColor(p.accentLine).Shadow(0, 0, 0, 3, p.accentLine.Alpha(.16))
	case f.Hovered():
		f.BorderColor(p.mute)
	}
	return f
}

// ctlBareInput is an input inside a ctlFieldBox: no frame of its own.
func ctlBareInput(in ui.Element) ui.Element {
	return in.Grow(1).MinWidth(0).Padding(0).Background(style.Color{}).Border(0, style.Color{}).FontSize(ctlFont).FocusRing(false)
}

// segTrack is a segmented control's track h tall: segments sit inside it,
// ctlSegPad in, each segItem.
func segTrack(e ui.Element, p *pal, h float32) ui.Element {
	return e.Row().Height(h).Padding(ctlSegPad).Gap(0).Radius(p.r(ctlR + 1)).Background(p.hair2).Shrink(0)
}

// segItem makes s, a ButtonBase or a SegmentedBase's segment, one segment
// of a segTrack; on is whether it is the one chosen, raised off the track
// (or, in a skin that brackets, bracketed). It returns its word's color
// and weight. A disabled segment is the toolkit's dimmed.
func segItem(s ui.Element, p *pal, on bool) (style.Color, int) {
	s.AlignSelf(style.Stretch).Padding(0, 10).Radius(p.r(ctlR - 1)).Justify(style.Center).AlignItems(style.Center)
	if on {
		if !p.brackets() {
			// On a dark paper the card is all but the track's color, so
			// the raised one is lifted toward the ink.
			lift := p.card
			if p.dark {
				lift = p.paper.Mix(p.ink, .14)
			}
			s.Background(lift).Shadow(0, 1, 2, 0, style.RGBA(0, 0, 0, .14))
		}
		picked(s, p, true)
		return p.ink, 600
	}
	if s.Pressed() {
		s.Background(p.hair)
	} else if s.Hovered() {
		s.Background(p.hover)
	}
	return p.ink2, 500
}

// touchFace makes b, a ButtonBase on a touch screen, a finger's height
// (ctlTouch) while it shows only h of it: its face, a fill and an edge of
// width ew with corners radius, is drawn h tall in its middle. A row of
// chips keeps its look, and no finger misses one.
func touchFace(b ui.Element, h float32, fill, edge style.Color, ew, radius float32) ui.Element {
	return b.Height(ctlTouch).Draw(func(pt *ui.Painter, r ui.Rect) {
		f := ui.Rect{X: r.X, Y: r.Y + (r.H-h)/2, W: r.W, H: h}
		rad := min(radius, h/2)
		pt.Fill(f, fill, rad)
		if ew > 0 && edge.A > 0 {
			pt.Border(f, edge, ew, rad)
		}
	})
}
