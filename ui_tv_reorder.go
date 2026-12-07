package main

// The order of providers, route groups and rule sets, by a TV's remote: on
// the desktop's pages a TV shows (tvFull) the order is dragged, which a
// remote cannot do, so under tvMode() each such row has ↑ and ↓ beside it,
// as a phone's rows have (provPhoneMore, routesPhoneRow).

import (
	"fmt"
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// tvMoves is a row's ↑ and ↓ on a TV, reached from the row with →. key
// names the row, name is said with each; up or down is nil at that end.
// The focus stays with the row as it moves: on the button pressed, or on
// the other one once the row reaches the end.
func (u *UI) tvMoves(p *pal, key, name string, up, down func()) ui.Element {
	s := u.tvs()
	moves := [2]func(){up, down}
	labels := [2]string{
		fmt.Sprintf(i18n.T("上移 %s", "Move %s up"), name),
		fmt.Sprintf(i18n.T("下移 %s", "Move %s down"), name),
	}
	var bs [2]ui.Element
	col := ui.Column().Key("tv-moves:"+key).Style(style.Gap(2), style.NoShrink(true), style.Justify(style.Center))
	col.Children(func() {
		for i, mark := range []string{"↑", "↓"} {
			on := moves[i] != nil
			// TODO(mygo 1.0): .Radius(p.r(8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			b := ui.ButtonBase().Key(i).Size(34, 24).Style(style.Radius(p.r(8)), style.Justify(style.Center), style.Align(style.Center), style.BorderWidth(1), style.BorderColor(p.hair)).Label(labels[i]).Disabled(!on)
			tvFocusRoom(b, p)
			b.OnClick(func() {
				if moves[i] != nil {
					moves[i]()
					s.refocus = "tv-moved:" + key + ":" + strconv.Itoa(i)
				}
			})
			ink := p.ink
			if !on {
				ink = p.faint
				// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
				b.BorderColor(p.hair2)
			}
			b.Children(func() {
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(mark).Style(style.FontSize(15), style.FontWeight(600), style.TextColor(ink))
			})
			bs[i] = b
		}
	})
	for i := range 2 {
		if s.refocus == "tv-moved:"+key+":"+strconv.Itoa(i) {
			s.refocus = ""
			if moves[i] == nil { // at the end now: the way back
				i = 1 - i
			}
			bs[i].Focus()
			break
		}
	}
	return col
}
