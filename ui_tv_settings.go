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
func (u *UI) tvSettingsAll(c *ui.Context, p *pal) {
	s := u.tvs()
	if s.setSec != "" && sectionByID(s.setSec).id != "" {
		u.tvSettingsSection(c, p, sectionByID(s.setSec))
		return
	}
	s.setSec = ""
	for _, m := range u.set.toasts {
		c.Toast(m)
	}
	u.set.toasts = nil
	tvPage(c, "tv-set-all", func() {
		first := true
		for _, g := range settingsGroups {
			secs := groupSections(g.ids)
			if len(secs) == 0 {
				continue
			}
			if g.zh != "" {
				tvSection(c, p, i18n.T(g.zh, g.en))
			} else {
				ui.Box(c).Height(tvGap + 12)
			}
			for _, sec := range secs {
				id := sec.id
				key := "tv-sec:" + id
				b := u.tvRow(c, key, p, sec.name()).OnClick(func() {
					s.setSec, u.set.section, u.set.lit = id, id, nil
				})
				if first && s.refocus == "" {
					// Come in from 设置: the focus on the first section.
					b.AutoFocus()
				}
				first = false
				val := u.phoneSectionValue(id)
				b.Children(func() {
					ui.Icon(c, sec.icon).Size(24, 24).Shrink(0).TextColor(p.ink2)
					p.word(c, sec.name()).FontSize(tvBody + 1).FontWeight(700).TextColor(p.ink).Grow(1).Basis(0).MinWidth(0).SingleLine().Ellipsis("…")
					if val != "" {
						ui.Text(c, val).FontSize(tvSmall + 1).TextColor(p.mute).NoWrap().Ellipsis("…").Shrink(1).MaxWidthPercent(40)
					}
					ui.Text(c, "›").FontSize(26).FontWeight(300).TextColor(p.mute).Shrink(0)
				})
			}
		}
	})
}

// tvSettingsSection is one section as a TV page: a way back with its name,
// then its options in the TV's measures.
func (u *UI) tvSettingsSection(c *ui.Context, p *pal, sec settingsSection) {
	s := u.tvs()
	for _, m := range u.set.toasts {
		c.Toast(m)
	}
	u.set.toasts = nil
	tvPage(c, "tv-sec-page:"+sec.id, func() {
		ui.Row(c).Gap(16).AlignItems(ui.Center).Margin(10, 0, 6, 0).Children(func() {
			back := ui.ButtonBase(c.Key("tv-sec-back")).Row().Height(48).Padding(0, 18).Gap(8).Radius(24).AlignItems(ui.Center).
				Background(p.card).Label(i18n.T("返回全部设置", "Back to all settings")).OnClick(u.tvBack)
			tvFocusRoom(back, p)
			if s.refocus == "" {
				back.AutoFocus()
			}
			back.Children(func() {
				ui.Text(c, "‹").FontSize(24).FontWeight(300).TextColor(p.ink2)
				p.word(c, i18n.T("全部设置", "All settings")).FontSize(tvSmall + 1).FontWeight(600).TextColor(p.ink2).NoWrap()
			})
			disp(ui.Text(c, sec.name()), p).FontSize(30).FontWeight(800).TextColor(p.ink).Grow(1).Basis(0).MinWidth(0).SingleLine().Ellipsis("…")
			if busy := u.pending("settings"); busy {
				shimmer(ui.Text(c, i18n.T("正在应用…", "Applying…")).FontSize(tvSmall).FontWeight(500).TextColor(p.mute), busy, p)
			}
		})
		optTV, optTVUI = true, u
		optLit = u.set.lighting(sec.id)
		defer func() { optTV, optTVUI, optLit = false, nil, nil }()
		ui.Column(c).Children(func() { sec.body(u, c, p, u.shownSettings()) })
	})
}

// tvOptRow is optRow on a TV: a card, its words at the left, its control
// at the right, where the remote's focus lands.
func tvOptRow(c *ui.Context, p *pal, title, desc string, control func()) {
	sc := optTVScale
	ui.Row(c).Gap(sc.gap).Padding(sc.padY, 22).MinHeight(sc.rowH).Margin(0, 0, 10, 0).Radius(p.r(tvCardR)).
		Background(p.card).AlignItems(ui.Center).Children(func() {
		optLabel(c, p, title, desc).Grow(1).Basis(0).MinWidth(0)
		ui.Row(c).Shrink(0).Gap(10).AlignItems(ui.Center).MaxWidthPercent(60).Children(control)
	})
}

// tvOptWide is optWide on a TV: a card, its words over its control.
func tvOptWide(c *ui.Context, p *pal, title, desc string, control func()) {
	sc := optTVScale
	ui.Column(c).Gap(10).Padding(sc.padY+2, 22).Margin(0, 0, 10, 0).Radius(p.r(tvCardR)).Background(p.card).Children(func() {
		optLabel(c, p, title, desc)
		ui.Row(c).Children(control)
	})
}

// tvChoiceBtn is a choice on a TV: the value chosen and a ›, which OK
// opens as a list (tvChoicePanel). set takes the index picked.
func (u *UI) tvChoiceBtn(c *ui.Context, p *pal, key, title string, labels []string, sel int, set func(int)) ui.Element {
	cur := ""
	if sel >= 0 && sel < len(labels) {
		cur = labels[sel]
	}
	b := ui.ButtonBase(c.Key("tv-choice:"+key)).Row().Height(48).Padding(0, 14, 0, 20).Gap(10).Radius(24).AlignItems(ui.Center).
		Border(1, p.hair).Label(title + ", " + cur).Shrink(1).MinWidth(0)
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
		p.word(c, cur).FontSize(optTVScale.value).FontWeight(600).TextColor(p.ink).NoWrap().Ellipsis("…").Shrink(1).MinWidth(0)
		ui.Text(c, "›").FontSize(24).FontWeight(300).TextColor(p.mute).Shrink(0)
	})
	return b
}

// tvChoicePanel is the open choice's list, at the right over the page:
// the one chosen first in the focus, OK picks and closes, back closes.
func (u *UI) tvChoicePanel(c *ui.Context, p *pal) {
	s := u.tvs()
	ch := s.choice
	if ch == nil {
		return
	}
	ui.Box(c.Key("tv-choice-scrim")).Absolute().Fill().Background(ui.RGBA(0, 0, 0, .55)).Modal().
		Transition(ui.ElementTransition{Enter: &ui.Motion{}, Exit: &ui.Motion{}, Duration: 160 * time.Millisecond}).Children(func() {
		escAway(c, u.tvBack) // the window's back is not heard past a modal's edge
		ui.Column(c.Key("tv-choice")).Absolute().Top(0).Bottom(0).Right(0).Width(480).Background(p.paper).
			BorderWidth(0, 0, 0, 1).BorderColor(p.hair2).Padding(tvTop+8, tvX, tvTop, tvX-4).
			Transition(ui.ElementTransition{Enter: &ui.Motion{X: 80, Opacity: 1}, Exit: &ui.Motion{X: 80, Opacity: 1}, Animation: &ui.Snappy}).Children(func() {
			disp(ui.Text(c, ch.title), p).FontSize(30).FontWeight(800).TextColor(p.ink).Shrink(0)
			ui.Text(c, i18n.T("按确认键选择，按返回键关闭", "OK picks, back closes")).FontSize(tvSmall).TextColor(p.mute).Margin(2, 0, 14, 0).Shrink(0)
			ui.Scroll(c.Key("tv-choice-list")).Grow(1).Basis(0).MinHeight(0).Margin(0, -12).Padding(0, 12).Children(func() {
				for i, l := range ch.labels {
					on := i == ch.sel
					b := ui.ButtonBase(c.Key(fmt.Sprintf("tv-opt:%d", i))).Row().MinHeight(58).Padding(8, 18).Gap(14).Radius(p.r(12)).AlignItems(ui.Center).
						Margin(0, 0, 6, 0).Label(l).Role(ui.RoleRadio).Checked(on).OnClick(func() {
						s.choice, s.refocus = nil, "tv-choice:"+ch.key
						if !on {
							ch.set(i)
						}
					})
					if on {
						b.Background(p.card).AutoFocus()
					}
					tvFocusRoom(b, p)
					b.Children(func() {
						p.word(c, l).FontSize(tvBody + 1).FontWeight(map[bool]int{true: 700, false: 500}[on]).TextColor(p.ink).Grow(1).Basis(0).MinWidth(0)
						if on {
							ui.Box(c).Size(10, 10).Radius(5).Background(p.accentLine).Shrink(0)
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
func (u *UI) tvEditBtn(c *ui.Context, p *pal, key, title, value string, draw func(c *ui.Context, p *pal)) ui.Element {
	shown, col := value, p.ink
	switch {
	case optSecret[key] && value != "":
		shown = "••••••"
	case value == "":
		shown, col = i18n.T("未填写", "Not set"), p.mute
	}
	b := ui.ButtonBase(c.Key("tv-edit:"+key)).Row().Height(48).Padding(0, 14, 0, 20).Gap(10).Radius(24).AlignItems(ui.Center).
		Border(1, p.hair).Label(title + ", " + shown).Shrink(1).MinWidth(0)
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
		p.word(c, shown).FontSize(optTVScale.value).FontWeight(600).Font("SF Mono, Menlo").TextColor(col).NoWrap().Ellipsis("…").Shrink(1).MinWidth(0)
		ui.Text(c, "›").FontSize(24).FontWeight(300).TextColor(p.mute).Shrink(0)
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
func (u *UI) tvEditPanel(c *ui.Context, p *pal) {
	s := u.tvs()
	e := s.edit
	if e == nil {
		return
	}
	ui.Box(c.Key("tv-edit-scrim")).Absolute().Fill().Background(ui.RGBA(0, 0, 0, .55)).Modal().
		Transition(ui.ElementTransition{Enter: &ui.Motion{}, Exit: &ui.Motion{}, Duration: 160 * time.Millisecond}).Children(func() {
		escAway(c, u.tvBack)
		ui.Column(c.Key("tv-edit")).Absolute().Top(0).Bottom(0).Right(0).Width(560).Background(p.paper).Gap(14).
			BorderWidth(0, 0, 0, 1).BorderColor(p.hair2).Padding(tvTop+8, tvX, tvTop, tvX-4).
			Transition(ui.ElementTransition{Enter: &ui.Motion{X: 80, Opacity: 1}, Exit: &ui.Motion{X: 80, Opacity: 1}, Animation: &ui.Snappy}).Children(func() {
			disp(ui.Text(c, e.title), p).FontSize(30).FontWeight(800).TextColor(p.ink).Shrink(0)
			ui.Text(c, i18n.T("按确认键输入，按返回键关闭；改动在离开输入框时保存", "OK to type, back to close; a change is kept as you leave the field")).
				FontSize(tvSmall).LineHeight(1.4).TextColor(p.mute).Shrink(0)
			ui.Row(c.Key("tv-edit-field")).Margin(8, 0, 0, 0).Children(func() {
				optTV, optTVField = true, true
				defer func() { optTV, optTVField = false, false }()
				e.draw(c, p)
			})
			ui.Spacer(c)
			ui.Row(c).Children(func() {
				ui.Spacer(c)
				b := ui.ButtonBase(c.Key("tv-edit-done")).Row().Height(48).Padding(0, 28).Radius(24).AlignItems(ui.Center).
					Background(p.card).Label(i18n.T("完成", "Done")).OnClick(u.tvEditClose)
				tvFocusRoom(b, p)
				b.Children(func() {
					p.word(c, i18n.T("完成", "Done")).FontSize(tvBody - 1).FontWeight(700).TextColor(p.ink).NoWrap()
				})
			})
		})
	})
}
