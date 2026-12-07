package main

// 全部设置 on a TV: every section of the settings, in the TV's own manner
// rather than the desktop's window with its sidebar and search box. The
// sections are large rows under their groups (settingsGroups); OK opens
// one as a page of large rows, each option a card with its title and what
// it does at the left and its control at the right, where the remote's
// focus lands. A choice opens a list at the right, as a TV's own settings
// do: OK picks, back closes it. Back steps out a level at a time, the
// focus going back to the row it came from. The sections' bodies are the
// desktop's own (generalSection and the rest): their rows, switches and
// choices take the TV's measures while optTV is set.

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// optTV is set while a TV draws a settings section: the settings' rows
// and controls take the TV's measures (optTVScale) and its choices open
// the TV's list. Set and read on the main thread, in one frame.
var optTV bool

// optTVUI is the interface optTV draws for, for the parts that have no u.
var optTVUI *UI

// tvChoice is a choice open in the TV's list at the right: what it is
// called, its labels, the one chosen, and what picking one does.
type tvChoice struct {
	key, title string
	labels     []string
	sel        int
	set        func(int)
}

// tvSettingsAll is 全部设置: the sections' list, or the section open.
func (u *UI) tvSettingsAll(p *pal) {
	c := ui.Current()
	s := u.tvs()
	if s.setSec != "" && sectionByID(s.setSec).id != "" {
		u.tvSettingsSection(p, sectionByID(s.setSec))
		return
	}
	s.setSec = ""
	for _, m := range u.set.toasts {
		c.Toast(m)
	}
	u.set.toasts = nil
	tvPage("tv-set-all", func() {
		first := true
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, g := range settingsGroups {
			secs := groupSections(g.ids)
			if len(secs) == 0 {
				continue
			}
			if g.zh != "" {
				tvSection(p, i18n.T(g.zh, g.en))
			} else {
				ui.Box().Style(style.Height(tvGap + 12))
			}
			for _, sec := range secs {
				id := sec.id
				key := "tv-sec:" + id
				b := u.tvRow(key, p, sec.name()).OnClick(func() {
					s.setSec, u.set.section, u.set.lit = id, id, nil
				})
				if first && s.refocus == "" {
					// Come in from 设置: the focus on the first section.
					b.AutoFocus()
				}
				first = false
				val := u.phoneSectionValue(id)
				b.Children(func() {
					// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(sec.icon).Size(24, 24).Style(style.NoShrink(true), style.TextColor(p.ink2))
					// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					p.word(sec.name()).Style(style.FontSize(tvBody+1), style.FontWeight(700), style.TextColor(p.ink), style.Grow(1), style.Basis(0), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
					if val != "" {
						// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(val).Style(style.FontSize(tvSmall+1), style.TextColor(p.mute), style.NoWrap(true), style.Ellipsis("…"), style.Shrink(1), style.MaxWidth(style.Percent(40)))
					}
					// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("›").Style(style.FontSize(26), style.FontWeight(300), style.TextColor(p.mute), style.NoShrink(true))
				})
			}
		}
	})
}

// tvSettingsSection is one section as a TV page: a way back with its name,
// then its options in the TV's measures.
func (u *UI) tvSettingsSection(p *pal, sec settingsSection) {
	c := ui.Current()
	s := u.tvs()
	for _, m := range u.set.toasts {
		c.Toast(m)
	}
	u.set.toasts = nil
	tvPage("tv-sec-page:"+sec.id, func() {
		ui.Row().Style(style.Gap(16), style.Align(style.Center), style.Margin(10, 0, 6, 0)).Children(func() {
			// TODO(mygo 1.0): .Background(p.card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			back := ui.ButtonBase().Key("tv-sec-back").Style(style.Direction(style.Horizontal), style.Height(48), style.Padding(0, 18), style.Gap(8), style.Radius(24), style.Align(style.Center), style.Background(p.card)).Label(i18n.T("返回全部设置", "Back to all settings")).OnClick(u.tvBack)
			tvFocusRoom(back, p)
			if s.refocus == "" {
				back.AutoFocus()
			}
			back.Children(func() {
				// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("‹").Style(style.FontSize(24), style.FontWeight(300), style.TextColor(p.ink2))
				// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				p.word(i18n.T("全部设置", "All settings")).Style(style.FontSize(tvSmall+1), style.FontWeight(600), style.TextColor(p.ink2), style.NoWrap(true))
			})
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			disp(ui.Text(sec.name()), p).Style(style.FontSize(30), style.FontWeight(800), style.TextColor(p.ink), style.Grow(1), style.Basis(0), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if busy := u.pending("settings"); busy {
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				shimmer(ui.Text(i18n.T("正在应用…", "Applying…")).Style(style.FontSize(tvSmall), style.FontWeight(500), style.TextColor(p.mute)), busy, p)
			}
		})
		optTV, optTVUI = true, u
		optLit = u.set.lighting(sec.id)
		defer func() { optTV, optTVUI, optLit = false, nil, nil }()
		ui.Column().Children(func() { sec.body(u, p, u.shownSettings()) })
	})
}

// tvOptRow is optRow on a TV: a card, its words at the left, its control
// at the right, where the remote's focus lands.
func tvOptRow(p *pal, title, desc string, control func()) {
	sc := optTVScale
	// TODO(mygo 1.0): .Gap(sc.gap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(sc.padY) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .MinHeight(sc.rowH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(p.r(tvCardR)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(p.card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Gap(sc.gap), style.Padding(sc.padY, 22), style.MinHeight(sc.rowH), style.Margin(0, 0, 10, 0), style.Radius(p.r(tvCardR)), style.Background(p.card), style.Align(style.Center)).Children(func() {
		optLabel(p, title, desc).Style(style.Grow(1), style.Basis(0), style.MinWidth(0))
		ui.Row().Style(style.NoShrink(true), style.Gap(10), style.Align(style.Center), style.MaxWidth(style.Percent(60))).Children(control)
	})
}

// tvOptWide is optWide on a TV: a card, its words over its control.
func tvOptWide(p *pal, title, desc string, control func()) {
	sc := optTVScale
	// TODO(mygo 1.0): .Padding(sc.padY + 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(p.r(tvCardR)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(p.card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Gap(10), style.Padding(sc.padY+2, 22), style.Margin(0, 0, 10, 0), style.Radius(p.r(tvCardR)), style.Background(p.card)).Children(func() {
		optLabel(p, title, desc)
		ui.Row().Children(control)
	})
}

// tvChoiceBtn is a choice on a TV: the value chosen and a ›, which OK
// opens as a list (tvChoicePanel). set takes the index picked.
func (u *UI) tvChoiceBtn(p *pal, key, title string, labels []string, sel int, set func(int)) ui.Element {
	cur := ""
	if sel >= 0 && sel < len(labels) {
		cur = labels[sel]
	}
	// TODO(mygo 1.0): .Border(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key("tv-choice:"+key).Style(style.Direction(style.Horizontal), style.Height(48), style.Padding(0, 14, 0, 20), style.Gap(10), style.Radius(24), style.Align(style.Center), style.BorderWidth(1), style.BorderColor(p.hair), style.Shrink(1), style.MinWidth(0)).Label(title + ", " + cur)
	tvFocusRoom(b, p)
	u.tvRefocus(b, "tv-choice:"+key)
	// The open list picks by this frame's choice, as tvEditBtn's panel
	// draws this frame's field: the value may have changed since it opened.
	if ch := u.tvs().choice; ch != nil && ch.key == key {
		ch.labels, ch.sel, ch.set = labels, sel, set
	}
	b.OnClick(func() {
		u.tvs().choice = &tvChoice{key: key, title: title, labels: labels, sel: sel, set: set}
	}).Children(func() {
		// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		p.word(cur).Style(style.FontSize(optTVScale.value), style.FontWeight(600), style.TextColor(p.ink), style.NoWrap(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("›").Style(style.FontSize(24), style.FontWeight(300), style.TextColor(p.mute), style.NoShrink(true))
	})
	return b
}

// tvChoicePanel is the open choice's list, at the right over the page:
// the one chosen first in the focus, OK picks and closes, back closes.
func (u *UI) tvChoicePanel(p *pal) {
	s := u.tvs()
	ch := s.choice
	if ch == nil {
		return
	}
	// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
	// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	ui.Box().Key("tv-choice-scrim").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGBA(0, 0, 0, .55))).Modal().
		Transition(ui.ElementTransition{Enter: &ui.Motion{}, Exit: &ui.Motion{}, Duration: 160 * time.Millisecond}).Children(func() {
		escAway(u.tvBack) // the window's back is not heard past a modal's edge
		// TODO(mygo 1.0): .Background(p.paper) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Key("tv-choice").Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Right(0), style.Width(480), style.Background(p.paper), style.BorderColor(p.hair2), style.Padding(tvTop+8, tvX, tvTop, tvX-4), style.BorderWidth(0, 0, 0, 1)).
			Transition(ui.ElementTransition{Enter: &ui.Motion{X: 80, Opacity: 1}, Exit: &ui.Motion{X: 80, Opacity: 1}, Animation: &ui.Snappy}).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			disp(ui.Text(ch.title), p).Style(style.FontSize(30), style.FontWeight(800), style.TextColor(p.ink), style.NoShrink(true))
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("按确认键选择，按返回键关闭", "OK picks, back closes")).Style(style.FontSize(tvSmall), style.TextColor(p.mute), style.Margin(2, 0, 14, 0), style.NoShrink(true))
			ui.ScrollView().Key("tv-choice-list").Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Margin(0, -12), style.Padding(0, 12)).Children(func() {
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for i, l := range ch.labels {
					on := i == ch.sel
					// TODO(mygo 1.0): .Radius(p.r(12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					b := ui.ButtonBase().Key(fmt.Sprintf("tv-opt:%d", i)).Style(style.Direction(style.Horizontal), style.MinHeight(58), style.Padding(8, 18), style.Gap(14), style.Radius(p.r(12)), style.Align(style.Center), style.Margin(0, 0, 6, 0)).Label(l).Role(ui.RoleRadio).Checked(on).OnClick(func() {
						s.choice, s.refocus = nil, "tv-choice:"+ch.key
						if !on {
							ch.set(i)
						}
					})
					if on {
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						b.Background(p.card).AutoFocus()
					}
					tvFocusRoom(b, p)
					b.Children(func() {
						// TODO(mygo 1.0): .FontWeight(map[bool]int{true: 700, false: 500}[on]) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						p.word(l).Style(style.FontSize(tvBody+1), style.FontWeight(style.Weight(map[bool]int{true: 700, false: 500}[on])), style.TextColor(p.ink), style.Grow(1), style.Basis(0), style.MinWidth(0))
						if on {
							// TODO(mygo 1.0): .Background(p.accentLine) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Size(10, 10).Style(style.Radius(5), style.Background(p.accentLine), style.NoShrink(true))
						}
					})
				}
			})
		})
	})
}

// tvEdit is a text or list option open in the TV's panel at the right, for
// typing: OK on the field opens the system's keyboard. draw draws the
// option's own field (optText, optList) while optTVField is set.
type tvEdit struct {
	key, title, desc string
	draw             func(c *ui.Context, p *pal)
}

// optTVField is set while the TV's panel draws an option's field: optText
// and optList draw the field itself, not the value that opens it.
var optTVField bool

// optSecret are the text options whose value a TV's row does not show.
var optSecret = map[string]bool{"secret": true, "tn-key": true}

// tvEditBtn is a text or list option on a TV's row: its value, and a ›;
// OK opens it in the panel (tvEditPanel). On the row, rather than the
// field itself, so that back leaves the page in one press and the arrows
// never stop in a field the remote cannot type into.
func (u *UI) tvEditBtn(p *pal, key, title, value string, draw func(c *ui.Context, p *pal)) ui.Element {
	shown, col := value, p.ink
	switch {
	case optSecret[key] && value != "":
		shown = "••••••"
	case value == "":
		shown, col = i18n.T("未填写", "Not set"), p.mute
	}
	// TODO(mygo 1.0): .Border(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key("tv-edit:"+key).Style(style.Direction(style.Horizontal), style.Height(48), style.Padding(0, 14, 0, 20), style.Gap(10), style.Radius(24), style.Align(style.Center), style.BorderWidth(1), style.BorderColor(p.hair), style.Shrink(1), style.MinWidth(0)).Label(title + ", " + shown)
	tvFocusRoom(b, p)
	u.tvRefocus(b, "tv-edit:"+key)
	// The open panel draws this frame's field, not the one it opened
	// with: that one holds the value saved then, and would take each
	// entry after the first back to it. The page is drawn before the
	// panel (tvView), so the panel draws it the same frame.
	if e := u.tvs().edit; e != nil && e.key == key {
		e.draw = draw
	}
	b.OnClick(func() {
		u.tvs().edit = &tvEdit{key: key, title: title, draw: draw}
	}).Children(func() {
		// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		p.word(shown).Style(style.FontSize(optTVScale.value), style.FontWeight(600), style.Font("SF Mono, Menlo"), style.TextColor(col), style.NoWrap(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("›").Style(style.FontSize(24), style.FontWeight(300), style.TextColor(p.mute), style.NoShrink(true))
	})
	return b
}

// tvEditClose closes the panel, keeping what was typed, as leaving the
// field would.
func (u *UI) tvEditClose() {
	s := u.tvs()
	e := s.edit
	if e == nil {
		return
	}
	if f := u.set.fields[e.key]; f != nil && f.keep != nil {
		keep := f.keep
		f.keep = nil
		keep()
	}
	s.refocus, s.edit = "tv-edit:"+e.key, nil
}

// tvEditPanel is the open text or list option, at the right over the
// page: its name, the field, and 完成.
func (u *UI) tvEditPanel(p *pal) {
	s := u.tvs()
	e := s.edit
	if e == nil {
		return
	}
	// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
	// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	ui.Box().Key("tv-edit-scrim").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGBA(0, 0, 0, .55))).Modal().
		Transition(ui.ElementTransition{Enter: &ui.Motion{}, Exit: &ui.Motion{}, Duration: 160 * time.Millisecond}).Children(func() {
		escAway(u.tvBack)
		// TODO(mygo 1.0): .Background(p.paper) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Key("tv-edit").Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Right(0), style.Width(560), style.Background(p.paper), style.Gap(14), style.BorderColor(p.hair2), style.Padding(tvTop+8, tvX, tvTop, tvX-4), style.BorderWidth(0, 0, 0, 1)).
			Transition(ui.ElementTransition{Enter: &ui.Motion{X: 80, Opacity: 1}, Exit: &ui.Motion{X: 80, Opacity: 1}, Animation: &ui.Snappy}).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			disp(ui.Text(e.title), p).Style(style.FontSize(30), style.FontWeight(800), style.TextColor(p.ink), style.NoShrink(true))
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("按确认键输入，按返回键关闭；改动在离开输入框时保存", "OK to type, back to close; a change is kept as you leave the field")).
				Style(style.FontSize(tvSmall), style.LineHeight(1.4), style.TextColor(p.mute), style.NoShrink(true))
			ui.Row().Key("tv-edit-field").Style(style.Margin(8, 0, 0, 0)).Children(func() {
				optTV, optTVField = true, true
				defer func() { optTV, optTVField = false, false }()
				e.draw(p)
			})
			ui.Spacer()
			ui.Row().Children(func() {
				ui.Spacer()
				// TODO(mygo 1.0): .Background(p.card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				b := ui.ButtonBase().Key("tv-edit-done").Style(style.Direction(style.Horizontal), style.Height(48), style.Padding(0, 28), style.Radius(24), style.Align(style.Center), style.Background(p.card)).Label(i18n.T("完成", "Done")).OnClick(u.tvEditClose)
				tvFocusRoom(b, p)
				b.Children(func() {
					// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					p.word(i18n.T("完成", "Done")).Style(style.FontSize(tvBody-1), style.FontWeight(700), style.TextColor(p.ink), style.NoWrap(true))
				})
			})
		})
	})
}
