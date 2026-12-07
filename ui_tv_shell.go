package main

// A TV's own window, seen from a sofa and driven by a remote's arrows, OK
// and back: not the desktop's three columns shrunk to a room's distance.
// Everything sits in rows on a fixed grid, so an arrow goes where the eye
// expects (up and down between rows, left and right along one), and every
// row is large enough to read from across a room. What a TV has no use
// for is left out: the map, drag handles, tooltips, search boxes, the
// tables of 活动. What needs typing goes to a phone (ui_tv.go).
//
//	主页     the takeover and where traffic leaves, the day's numbers, the
//	         mode, and the route groups as cards
//	活动     who is online through Bowel, and what just went out
//	提供商   the sources of nodes, updated from here, added from a phone
//	设置     the few switches a TV needs, and the phone's settings page
//
// A group's card opens its nodes over the page, one large row each: OK
// picks one, back closes it. Each page ends in a way to the desktop's own
// page for it (全部…), so nothing the app can do is out of the remote's
// reach. Desktops, phones and tablets never draw any of this: the window
// asks tvNative first.

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
)

// tvNative reports whether the window is a TV's own (tvView).
func tvNative() bool { return tvMode() }

// The TV's measures, in dp of its 960×540 window: tvX in from the screen's
// sides, as a TV's overscan wants; the text never under tvSmall.
const (
	tvX     = 40
	tvTop   = 22
	tvSmall = 15
	tvBody  = 18
	tvGap   = 14
	tvCardR = 14
	// tvRevealRoom is what a scroll shows past the focus: its shadow
	// (tvFocusRoom) and the next row's edge.
	tvRevealRoom = 48
)

// tvShell is what the TV's window keeps between frames.
type tvShell struct {
	// full is the desktop's page shown in place of the TV's own for the
	// page it is on (全部…), "" for the TV's.
	full string
	// pick is the group whose nodes are open over the page, "" for none.
	pick string
	// refocus is the key of the element the focus goes back to, once it
	// is built: the card a closed list was opened from.
	refocus string
	// anchor is where the focus is put as the window first shows: the
	// takeover on 主页, else the page's own name along the top. A remote
	// can only move a focus that is somewhere.
	anchor    ui.Element
	hasAnchor bool
	// focused: the focus was put on the anchor, once.
	focused bool
	// recvFrom is the key of the row that opened the phone's code (tvOpen),
	// where the focus goes back once it is closed.
	recvFrom string
	// nearCode: the code a phone scans to send here (附近的 Bowel) is
	// open, from the row nearFrom.
	nearCode bool
	nearFrom string
	// setSec is the section open in 全部设置 (ui_tv_settings.go), "" for
	// its list; choice is a choice of it open in a list at the right.
	setSec string
	choice *tvChoice
	// edit is a text or list option open in the panel at the right.
	edit *tvEdit
}

var tvShells = map[*UI]*tvShell{}

func (u *UI) tvs() *tvShell {
	s := tvShells[u]
	if s == nil {
		s = &tvShell{}
		tvShells[u] = s
	}
	return s
}

// tvPages are the TV's pages, along the top.
type tvPageDef struct{ id, zh, en string }

var tvPages = []tvPageDef{
	{"home", "主页", "Home"},
	{"activity", "活动", "Activity"},
	{"providers", "提供商", "Providers"},
	{"settings", "设置", "Settings"},
}

// tvView is the TV's window: the pages along the top, the page, and a
// group's nodes over it when open.
func (u *UI) tvView(p *pal) {
	c := ui.Current()
	s := u.tvs()
	if !slices.ContainsFunc(tvPages, func(t tvPageDef) bool { return t.id == u.page }) {
		u.page = "home"
	}
	s.hasAnchor = false
	// TODO(mygo 1.0): .Background(p.paper) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	root := ui.Column().Key("tv").Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(p.paper))
	defer func() {
		// Once, as the window first shows. Not again on a frame reading
		// the focus as nowhere: Android's window has no focus to read
		// until the first key, which would pull that key's move back; the
		// pages put the focus back themselves (tvRefocus).
		if !s.focused && s.pick == "" && s.hasAnchor {
			s.anchor.Focus()
			s.focused = true
		}
	}()
	root.Children(func() {
		u.tvTopBar(p)
		ui.Box().Style(style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() {
			ui.Column().Key("tv-page:"+u.page+":"+s.full).Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				if s.full != "" {
					u.tvFull(p)
					return
				}
				switch u.page {
				case "activity":
					u.tvActivity(p)
				case "providers":
					u.tvProviders(p)
				case "settings":
					u.tvSettings(p)
				default:
					u.tvHome(p)
				}
			})
		})
	})
	if s.pick != "" {
		u.tvPicker(p)
	}
	u.tvChoicePanel(p) // ui_tv_settings.go
	u.tvEditPanel(p)
	u.tvNearbyCode(p)
	// The settings' toasts (附近的 Bowel's outcomes), which the settings
	// window shows elsewhere.
	for _, m := range u.set.toasts {
		c.Toast(m)
	}
	u.set.toasts = nil
}

// tvTakesBack reports whether the remote's back has something to do in
// the app: a list to close, a desktop page to leave, a page other than
// 主页. On 主页 it is the system's, which puts the app away.
func (u *UI) tvTakesBack() bool {
	s := u.tvs()
	return s.pick != "" || s.full != "" || u.page != "home"
}

// tvBack is the remote's back: one step out.
func (u *UI) tvBack() {
	s := u.tvs()
	switch {
	case s.choice != nil:
		s.refocus, s.choice = "tv-choice:"+s.choice.key, nil
	case s.edit != nil:
		u.tvEditClose()
	case s.pick != "":
		s.refocus, s.pick = "tv-group:"+s.pick, ""
	case s.full == "settings" && s.setSec != "":
		s.refocus, s.setSec = "tv-sec:"+s.setSec, ""
	case s.full != "":
		s.refocus, s.full = "tv-full:"+u.page, ""
	default:
		s.refocus, u.page = "tv-tab:"+u.page, "home"
	}
}

// tvRefocus gives e the focus if it is the one back is to land on.
func (u *UI) tvRefocus(e ui.Element, key string) ui.Element {
	if s := u.tvs(); s.refocus == key {
		e.Focus()
		s.refocus = ""
	}
	return e
}

// tvTopBar is the pages along the top, and the speed at the right.
func (u *UI) tvTopBar(p *pal) {
	tabs := map[string]ui.Element{}
	ui.Row().Key("tv-top").Style(style.NoShrink(true), style.Padding(tvTop, tvX, 8, tvX), style.Gap(6), style.Align(style.Center)).Children(func() {
		// The mark alone, no name: a TV shows the app's whole window.
		logoMark(p.ink, 34).Style(style.Margin(0, 24, 0, 0))
		// Up into the pages lands on the one shown, not on whichever is
		// nearest to where the focus was, as on a TV's launcher.
		row := ui.Row().Key("tv-tabs").Style(style.Gap(4), style.Align(style.Center))
		defer func() {
			// TODO(mygo 1.0): .FocusEntry is not in 1.0: see docs/ui/migration.md
			row.FocusEntry(tabs[u.page])
		}()
		row.Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, t := range tvPages {
				id := t.id
				on := u.page == id
				label := i18n.T(t.zh, t.en)
				b := ui.ButtonBase().Key("tv-tab:"+id).Style(style.Direction(style.Vertical), style.Height(42), style.Padding(0, 16), style.Radius(21), style.Align(style.Center), style.Justify(style.Center)).
					Role(ui.RoleTab).Label(label).Checked(on).OnClick(func() {
					s := u.tvs()
					s.full, s.pick, s.setSec, s.choice, s.edit = "", "", "", nil, nil
					u.page = id
				})
				u.tvRefocus(b, "tv-tab:"+id)
				tabs[id] = b
				if on {
					s := u.tvs()
					s.anchor, s.hasAnchor = b, true
				}
				b.Children(func() {
					col, w := p.mute, 500
					if on {
						col, w = p.ink, 700
					}
					// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					p.word(label).Style(style.FontSize(tvBody), style.FontWeight(style.Weight(w)), style.TextColor(col), style.NoWrap(true))
					// The page shown: a short rule under its name, laid
					// apart from it, so that the name sits on the bar's
					// middle, level with the mark and the clock.
					ui.Row().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(5), style.Justify(style.Center)).IgnoreInput(true).Children(func() {
						tvRule(p, on, b.Focused()).Size(18, 2)
					})
				})
			}
		})
		ui.Spacer()
		// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(time.Now().Format("15:04")).Style(style.FontSize(tvBody+2), style.FontWeight(500), style.FontFeatures("tnum"), style.TextColor(p.ink2), style.NoWrap(true))
	})
}

// tvSection is a part's name over it: small, quiet, set a little apart.
func tvSection(p *pal, label string) {
	// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(label).Style(style.FontSize(tvSmall), style.FontWeight(600), style.TextColor(p.mute), style.Padding(tvGap+12, 2, 10, 2))
}

// tvCard is a card the remote lands on: flat, rounded, pressed by OK. The
// focus (ui.SpatialFocus) fills it with the theme's ink and turns its words
// to paper.
func tvCard(key string, p *pal, label string) ui.Element {
	// TODO(mygo 1.0): .Radius(p.r(tvCardR)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(p.card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key(key).Style(style.Direction(style.Vertical), style.Align(style.Stretch), style.Radius(p.r(tvCardR)), style.Background(p.card), style.Padding(16, 20), style.Gap(4)).Label(label)
	return tvFocusRoom(b, p)
}

// tvFocusRoom marks what the remote's focus may land on. The focus is the
// capsule in the theme's ink (ui.SpatialFocus) lifted off the page by a
// soft shadow of that ink, laid over its neighbors: raised as a TV's focus
// is, without growing or moving. Nothing animates, so a press of the
// remote redraws in one frame only the place the focus left and the one it
// reached, not the screen over the frames of an animation, which a TV
// box's GPU draws slowly.
func tvFocusRoom(b ui.Element, p *pal) ui.Element {
	// The capsule draws no ring; the ring's reach is what a scroll keeps
	// in view around the focus, so a row scrolled in isn't flush with the
	// screen's edge.
	b.FocusRingOffset(tvRevealRoom)
	if !b.Focused() {
		return b
	}
	return b.ZIndex(2).Shadow(0, 14, 36, -4, tvLiftShade(p))
}

// tvLiftShade is the shadow under the focus: the ink's own, deep enough
// to read across a room on paper, and darker on a dark skin, where the
// paper is near black.
func tvLiftShade(p *pal) style.Color {
	if p.dark {
		return style.RGBA(0, 0, 0, .55)
	}
	return p.ink.Alpha(.34)
}

// ---- 主页 ----

// tvHome is the home page, in the desktop's own manner: the takeover and
// its exit at the left with the three modes as words under it, the last
// minute's traffic by route color at the right; then the groups, and the
// desktop's home, for the rules.
func (u *UI) tvHome(p *pal) {
	ui.ScrollView().Key("tv-home").Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(4, tvX, tvTop, tvX)).Children(func() {
		ui.Row().Style(style.Gap(tvGap), style.Align(style.Stretch), style.Margin(6, 0, 0, 0)).Children(func() {
			ui.Column().Style(style.Grow(1.7), style.Basis(0), style.MinWidth(0)).Children(func() {
				u.tvHero(p)
				u.tvModes(p)
			})
			u.tvTraffic(p)
		})
		// How many, so that groups past the first row, under the screen's
		// edge, are known to be there.
		label := i18n.T("分组", "Route groups")
		if n := len(u.phoneGroupsShown()); n > tvGroupsPerRow {
			label += fmt.Sprintf(" · %d", n)
		}
		tvSection(p, label)
		u.tvGroups(p)
		u.tvFullLink(p, i18n.T("全部分组与规则", "All groups and rules"))
	})
}

// tvHero is the takeover, as the desktop's hero has it: the logo and what
// is taken over, the exit in the largest type on the screen (in the skin's
// box or on its block, as there), and Bowel's switch. OK turns it on or off.
func (u *UI) tvHero(p *pal) {
	s := u.snap
	on := s.Takeover.On
	busy := u.pending("takeover")
	word, _, _, _ := u.phoneTakeoverState(p)
	rid := u.phoneHeroRoute()
	headline, ex, ok, bad := u.heroHeadline(rid)
	if !on {
		// Off, the card shows where traffic would go; only its state line
		// says it is off, as on a phone.
		ex, ok = u.phoneExit(rid)
		switch {
		case ok:
			headline = ex.Display
		case len(s.Nodes) == 0 && s.Mode != "direct":
			headline = i18n.T("还没有节点", "No nodes yet")
		default:
			headline = i18n.T("直接连接", "Direct")
		}
	}
	act := i18n.T("开启接管", "Take over")
	if on {
		act = i18n.T("关闭接管", "Stop taking over")
	}
	b := tvCard("tv-hero", p, act+" · "+word).Style(style.MinHeight(178), style.Padding(20, 26), style.Gap(14)).Role(ui.RoleSwitch).Checked(on)
	if !busy && u.app != nil {
		b.OnClick(func() {
			next := !on
			u.do(func() error { return u.app.setTakeover(next) })
		})
	}
	if st := u.tvs(); st.full == "" {
		st.anchor, st.hasAnchor = b, true
	}
	u.tvRefocus(b, "tv-hero")
	b.Children(func() {
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			logoMark(p.ink2, 20).Style(style.NoShrink(true))
			u.tvStateLine(p, rid)
		})
		ui.Row().Style(style.Gap(20), style.Align(style.Center)).Children(func() {
			const size = 48
			col := p.ink
			switch {
			case bad:
				col = p.signal
			case !on:
				col = p.mute
			}
			text := func() ui.Element {
				// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				t := disp(ui.Text(headline), p).Style(style.FontSize(size), style.FontWeight(700), style.LetterSpacing(-.8*size/heroBig), style.TextColor(col), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
				return shimmer(t, u.pending("node:"+rid), p)
			}
			ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
				if !ok {
					text()
					return
				}
				box := flagged(p, ex, size, func() {
					t := text()
					if p.pick == "block" {
						t.TextColor(p.onAccent)
					}
				}).Style(style.Shrink(1), style.MinWidth(0))
				if p.pick != "" {
					// The skin's box or block round the name, jutting out so the
					// flag stays in line with what is under it.
					// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
					box.Padding(4, 10).Margin(-4, 0, -4, -10)
					if p.pick == "block" {
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						box.Background(p.accent)
					} else {
						picked(box, p, true)
					}
				}
			})
			// Bowel's switch, at a TV's size; the card is what is pressed.
			pos := float32(0)
			if on {
				pos = 1
			}
			// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
			shimmer(tvSwitchFace(ui.Box().Key("tv-switch").Size(64, 38).Style(style.NoShrink(true)).AccessHidden(true), p, b.Animate("knob", pos, 160*time.Millisecond)), busy, p)
		})
		ui.Row().Style(style.Gap(10), style.Align(style.Baseline)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if ok && ex.Tested {
				dcol := delayColor(p, ex.Delay, ex.Tested)
				if ex.Delay <= 0 {
					dcol = p.signal
				}
				// TODO(mygo 1.0): .TextColor(dcol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(fmtDelay(ex)).Style(style.FontSize(tvSmall+1), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(dcol), style.NoWrap(true), style.NoShrink(true))
			}
			if ok && len(ex.History) > 0 {
				// In the focus's capsule, in the capsule's text color: the
				// ink would be the capsule's own and vanish.
				ink := p.ink.Alpha(.7)
				if b.Focused() {
					ink = p.paper.Alpha(.8)
				}
				stabilityBarsIn(p, ink, ex.History, 4, 16).Style(style.NoShrink(true), style.Margin(0, 0, 0, 4))
			}
		})
	})
}

// tvSwitchFace is Bowel's switch (switchFace) painted rather than filled,
// so that it keeps its colors in a remote's focus capsule, where a fill as
// large as a switch's gives way to the capsule's.
func tvSwitchFace(e ui.Element, p *pal, pos float32) ui.Element {
	if p.console {
		return switchFace(e, p, pos, false)
	}
	off := toContrast(p.ink, p.paper, 2).Over(p.paper)
	return e.Draw(func(pt *ui.Painter, r ui.Rect) {
		pt.Fill(r, off.Mix(p.accent, pos), r.H/2)
		in := float32(3)
		d := r.H - 2*in
		knob := ui.Rect{X: r.X + in + pos*(r.W-r.H), Y: r.Y + in, W: d, H: d}
		pt.Shadow(knob, d/2, 0, 1, 3, 0, style.RGBA(0, 0, 0, .25))
		pt.Fill(knob, style.RGB(255, 255, 255), d/2)
	})
}

// tvRule is the short rule under what is chosen (a page, a mode, a way),
// painted rather than filled so that it stays in a remote's focus capsule,
// in the capsule's text color there. Not chosen, it holds the room alone.
func tvRule(p *pal, on, focused bool) ui.Element {
	e := ui.Box().Style(style.NoShrink(true)).AccessHidden(true)
	if !on {
		return e
	}
	col := p.ink
	if focused {
		col = p.paper // the capsule's text (Theme.inverse)
	}
	return e.Draw(func(pt *ui.Painter, r ui.Rect) { pt.Fill(r, col, r.H/2) })
}

// tvStateLine is the desktop's line over the exit: what is taken over and
// which group the exit is for, in words.
func (u *UI) tvStateLine(p *pal, rid string) {
	s := u.snap
	t := s.Takeover
	text, col := "", p.ink2
	switch {
	case u.pending("takeover"):
		text = i18n.T("正在接管…", "Taking over…")
	case t.On && t.System.Wanted && t.System.Status == "hijacked":
		text, col = i18n.T("系统代理被改了", "The system proxy was changed"), p.signal
	case !t.On:
		text, col = i18n.T("所有应用直接上网", "Apps go online directly"), p.mute
	case s.Mode == "direct":
		text = i18n.T("正在接管 · 直连模式", "Taking over · Direct mode")
	case s.Mode == "global":
		text = i18n.T("正在接管 · 全局", "Taking over · Global")
	default:
		// The desktop's words: "正在接管 ·", the group, "从这里出去".
		lead := i18n.T("正在接管 ·", "Taking over ·")
		text = strings.TrimSuffix(lead, " ·")
		if r := u.route(rid); r.Name != "" {
			text = lead + " " + r.Name + " · " + i18n.T("从这里出去", "leaves here")
		}
	}
	// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	shimmer(ui.Text(text).Style(style.FontSize(tvSmall+1), style.FontWeight(500), style.TextColor(col), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0)), u.pending("takeover"), p)
}

// tvModes are 规则, 全局 and 直连 as the desktop's hero sets them: words in
// the display type, the one in use in ink over a short rule, the others
// faint; OK on another switches to it. Under them, what the mode does.
func (u *UI) tvModes(p *pal) {
	s := u.snap
	busy := u.pending("mode")
	// Down from the takeover lands on the mode in use, wherever it sits.
	words := map[string]ui.Element{}
	row := ui.Row().Key("tv-modes").Style(style.Gap(6), style.Margin(16, 0, 0, 10), style.Align(style.End))
	defer func() {
		if e, ok := words[s.Mode]; ok {
			// TODO(mygo 1.0): .FocusEntry is not in 1.0: see docs/ui/migration.md
			row.FocusEntry(e)
		}
	}()
	row.Children(func() {
		for _, m := range []string{"rule", "global", "direct"} {
			m := m
			on := s.Mode == m
			key := "tv-mode:" + m
			// TODO(mygo 1.0): .Radius(p.r(12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			b := ui.ButtonBase().Key(key).Style(style.Direction(style.Vertical), style.Padding(6, 16, 8, 16), style.Radius(p.r(12)), style.Align(style.Start)).
				Role(ui.RoleRadio).Checked(on).Label(panelModeWord(m))
			if !on && !busy && u.app != nil {
				b.OnClick(func() { u.do(func() error { return u.app.setMode(m) }) })
			}
			u.tvRefocus(b, key)
			words[m] = b
			tvFocusRoom(b, p)
			if p.brackets() {
				picked(b, p, on)
			}
			b.Children(func() {
				col := p.faint
				if on {
					col = p.ink
				}
				// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				shimmer(dispIn(ui.Text(modeWord(m)), p, col).Style(style.FontSize(30), style.FontWeight(600), style.TextColor(col), style.NoWrap(true)), on && busy, p)
				tvRule(p, on, b.Focused()).Style(style.Height(3), style.Width(style.Fill), style.Margin(5, 0, 0, 0))
			})
		}
	})
	note := map[string]string{
		"rule":   fmt.Sprintf(i18n.T("按 %[1]d 条规则分流；没命中的归「其他流量」。", "%d %s sort the traffic; what none matches is Other."), s.RuleCount, rulesWord(s.RuleCount)),
		"global": i18n.T("所有流量都走当前出口，规则暂不生效。", "All traffic goes through the current exit; rules are paused."),
		"direct": i18n.T("所有流量直接连接，不经过任何节点。", "All traffic connects directly, through no node."),
	}[s.Mode]
	if s.Mode == "rule" && s.Imported != nil {
		note = fmt.Sprintf(i18n.T("按「%[1]s」自带的 %[2]d 条规则分流。", "Split by the %[2]d rules of %[1]s."), s.Imported.Name, s.Imported.Rules)
	}
	// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(note).Style(style.FontSize(tvSmall), style.TextColor(p.mute), style.SingleLine(true), style.Ellipsis("…"), style.Margin(12, 0, 0, 26))
}

// tvTraffic is the last minute's traffic, as under the desktop's map: the
// speed in the display type, each second's download stacked by route in
// the routes' colors, and which color is which. OK opens 活动.
func (u *UI) tvTraffic(p *pal) {
	t := u.tick
	b := tvCard("tv-numbers", p, i18n.T("活动", "Activity")).Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Padding(20, 24), style.Gap(12)).
		OnClick(func() { u.page = "activity" })
	u.tvRefocus(b, "tv-numbers")
	b.Children(func() {
		ui.Row().Style(style.Gap(18), style.Align(style.Baseline)).Children(func() {
			dv, du := splitRate(t.Down)
			uv, uu := splitRate(t.Up)
			ui.Row().Style(style.Align(style.Baseline), style.Gap(4)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				disp(ui.Text("↓ "+dv), p).Style(style.FontSize(36), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(p.ink), style.NoWrap(true))
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(du).Style(style.FontSize(tvSmall), style.TextColor(p.mute), style.NoWrap(true))
			})
			ui.Row().Style(style.Align(style.Baseline), style.Gap(4)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("↑ "+uv).Style(style.FontSize(tvBody+2), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(p.ink2), style.NoWrap(true))
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(uu).Style(style.FontSize(tvSmall-1), style.TextColor(p.mute), style.NoWrap(true))
			})
		})
		u.trafficBars(p, 60).Style(style.Grow(1), style.MinHeight(56))
		ui.Row().Style(style.Gap(10)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf(i18n.T("今日 %s · 本月 %s", "Today %s · This month %s"), fmtBytes(t.TodayDown), fmtBytes(t.MonthDown)).Style(style.FontSize(tvSmall-1), style.TextColor(p.mute), style.NoWrap(true), style.Grow(1))
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("颜色 = 路由", "Color = route")).Style(style.FontSize(tvSmall-1), style.TextColor(p.mute), style.NoWrap(true))
		})
		// Which color is which: the groups that carry traffic, as the map's
		// legend.
		ui.Row().Style(style.Wrap(true), style.GapX(16), style.GapY(6)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, r := range u.phoneGroupsShown() {
				if r.Reject {
					continue
				}
				ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
					// TODO(mygo 1.0): .Background(p.routeColor(r.ID)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Size(12, 3).Style(style.Radius(1), style.Background(p.routeColor(r.ID)), style.NoShrink(true))
					// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(r.Name).Style(style.FontSize(tvSmall-1), style.TextColor(p.ink2), style.NoWrap(true))
				})
			}
		})
	})
}

// tvGroupsPerRow is how many group cards a row holds.
const tvGroupsPerRow = 4

// tvGroups are the route groups as cards, in rows of four: a group's name
// and where it leaves by; OK opens its nodes.
func (u *UI) tvGroups(p *pal) {
	shown := u.phoneGroupsShown()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(shown) == 0 {
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(i18n.T("还没有分组", "No route groups yet")).Style(style.FontSize(tvBody), style.TextColor(p.mute))
		return
	}
	ui.Column().Style(style.Gap(tvGap)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i := 0; i < len(shown); i += tvGroupsPerRow {
			row := shown[i:min(i+tvGroupsPerRow, len(shown))]
			ui.Row().Style(style.Gap(tvGap)).Children(func() {
				for _, r := range row {
					u.tvGroupCard(p, r)
				}
				for range tvGroupsPerRow - len(row) { // the row's grid, kept
					ui.Box().Style(style.Grow(1), style.Basis(0), style.Padding(16, 20))
				}
			})
		}
	})
}

// tvGroupCard is a group's card: its color as a small square, its name,
// and the exit with its delay.
func (u *UI) tvGroupCard(p *pal, r RouteView) {
	rid := r.ID
	key := "tv-group:" + rid
	exit, delay, dcol := u.tvGroupExit(p, r)
	b := tvCard(key, p, r.Name+" · "+exit).Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.MinHeight(96), style.Justify(style.SpaceBetween))
	if u.tvCanPick(r) {
		b.OnClick(func() {
			u.tvs().pick = rid
			if u.app != nil && !u.pending("test:"+rid) {
				go u.app.testRoute(bg(), rid) //nolint:errcheck // the delays show as they come
			}
		})
	}
	u.tvRefocus(b, key)
	b.Children(func() {
		ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .Background(p.routeColor(rid)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Size(10, 10).Style(style.Radius(3), style.Background(p.routeColor(rid)), style.NoShrink(true))
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			p.word(r.Name).Style(style.FontSize(tvBody+1), style.FontWeight(700), style.TextColor(p.ink), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
		})
		ui.Row().Style(style.Gap(8), style.Align(style.Baseline)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			shimmer(ui.Text(exit).Style(style.FontSize(tvSmall), style.TextColor(p.ink2), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.Basis(0), style.MinWidth(0)), u.pending("node:"+rid), p)
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if delay != "" {
				// TODO(mygo 1.0): .TextColor(dcol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(delay).Style(style.FontSize(tvSmall), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(dcol), style.NoWrap(true), style.NoShrink(true))
			}
		})
	})
}

// tvGroupExit is where group r leaves by, in words, its delay and the
// delay's color.
func (u *UI) tvGroupExit(p *pal, r RouteView) (exit, delay string, col style.Color) {
	col = p.mute
	switch {
	case r.Reject:
		return noNodeWord(r), "", col
	case r.Direct:
		return i18n.T("直接连接", "Direct"), "", col
	}
	n, ok := u.node(r.Node)
	if !ok {
		return i18n.T("没有可用节点", "No node available"), "", p.signal
	}
	n = n.On(r.ID)
	exit = n.Display
	if q := u.policy(r.ID); q.Mode == routes.ModeAuto {
		exit = i18n.T("自动", "Auto") + " · " + exit
	}
	if !n.Tested {
		return exit, "", col
	}
	if n.Delay <= 0 { // timed out or refused, in words
		return exit, fmtDelay(n), p.signal
	}
	return exit, fmtDelay(n), delayColor(p, n.Delay, n.Tested)
}

// tvCanPick reports whether group r has nodes to choose among: not one
// whose traffic is refused, and not an imported group's.
func (u *UI) tvCanPick(r RouteView) bool {
	return !r.Reject && u.snap.Imported == nil
}

// ---- A group's nodes ----

// tvPicker is a group's nodes over the page: its strategy as a row of
// cards, then its nodes one large row each, fastest first. OK on a node
// uses it; back closes the list.
func (u *UI) tvPicker(p *pal) {
	s := u.tvs()
	rid := s.pick
	r := u.route(rid)
	if r.ID == "" {
		s.pick = ""
		return
	}
	q := u.policy(rid)
	// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
	// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	ui.Box().Key("tv-pick-scrim").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGBA(0, 0, 0, .55))).Modal().
		Transition(ui.ElementTransition{Enter: &ui.Motion{}, Exit: &ui.Motion{}, Duration: 160 * time.Millisecond}).Children(func() {
		// Back closes the list: the window's own back is not heard past a
		// modal's edge.
		escAway(u.tvBack)
		// The list is a panel at the right, as a TV's own settings open:
		// the page it came from stays in sight, dimmed.
		// TODO(mygo 1.0): .Background(p.paper) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Key("tv-pick").Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Right(0), style.Width(580), style.Background(p.paper), style.BorderColor(p.hair2), style.Padding(tvTop+8, tvX, tvTop, tvX-4), style.BorderWidth(0, 0, 0, 1)).
			Transition(ui.ElementTransition{Enter: &ui.Motion{X: 80, Opacity: 1}, Exit: &ui.Motion{X: 80, Opacity: 1}, Animation: &ui.Snappy}).Children(func() {
			ui.Row().Style(style.Gap(12), style.Align(style.Center), style.NoShrink(true)).Children(func() {
				// TODO(mygo 1.0): .Background(p.routeColor(rid)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Size(14, 14).Style(style.Radius(4), style.Background(p.routeColor(rid)), style.NoShrink(true))
				// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				disp(ui.Text(r.Name), p).Style(style.FontSize(32), style.FontWeight(700), style.TextColor(p.ink), style.Grow(1))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if u.pending("test:" + rid) {
					// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					shimmer(ui.Text(i18n.T("正在测速…", "Testing…")).Style(style.FontSize(tvSmall), style.TextColor(p.mute)), true, p)
				}
			})
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("按返回键关闭", "Press back to close")).Style(style.FontSize(tvSmall), style.TextColor(p.faint), style.Margin(2, 0, 0, 0), style.NoShrink(true))
			cur := q.Mode
			if q.Direct {
				cur = "direct"
			}
			pills := map[string]ui.Element{}
			// Up from the nodes lands on the way chosen now.
			ways := ui.Row().Key("tv-ways").Style(style.Gap(8), style.Wrap(true), style.Margin(16, 0, 8, 0), style.NoShrink(true))
			defer func() {
				// TODO(mygo 1.0): .FocusEntry is not in 1.0: see docs/ui/migration.md
				ways.FocusEntry(pills[cur])
			}()
			ways.Children(func() {
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for _, t := range policyTypes() {
					key, label := t[0], t[1]
					on := cur == key
					// TODO(mygo 1.0): .Background(p.card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					b := ui.ButtonBase().Key("tv-policy:"+key).Style(style.Direction(style.Vertical), style.Height(46), style.Padding(0, 18), style.Radius(23), style.Align(style.Center), style.Justify(style.Center), style.Background(p.card)).Role(ui.RoleRadio).Checked(on).Label(label).OnClick(func() {
						// A TV's list has no draft to apply: at once, as before.
						u.setPolicyType(rid, key)
						u.applyDraft(rid)
					})
					pills[key] = b
					b.Children(func() {
						// The way chosen: in ink over a short rule, as a page's
						// name in the bar is; the others quieter.
						col := p.ink2
						if on {
							col = p.ink
						}
						// TODO(mygo 1.0): .FontWeight(map[bool]int{true: 700, false: 500}[on]) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						p.word(label).Style(style.FontSize(tvBody-1), style.FontWeight(style.Weight(map[bool]int{true: 700, false: 500}[on])), style.TextColor(col), style.NoWrap(true))
						tvRule(p, on, b.Focused()).Size(16, 2).Style(style.Margin(3, 0, 0, 0))
					})
				}
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if q.Direct {
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(i18n.T("这个分组的流量不经过节点。", "This group's traffic goes by no node.")).Style(style.FontSize(tvBody), style.TextColor(p.mute), style.Margin(12, 0, 0, 0))
				return
			}
			// Wider than the rows by the focus's room on each side, so that a row's
			// capsule and its shadow (tvFocusRoom) are not cut at the list's edge.
			ui.ScrollView().Key("tv-nodes").Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Margin(6, -40, 0, -40), style.Padding(0, 40)).Children(func() {
				nodes := u.tvNodes(rid)
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if len(nodes) == 0 {
					// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(i18n.T("还没有节点：在「提供商」里从手机添加。", "No nodes yet: add some under Providers, from a phone.")).Style(style.FontSize(tvBody), style.TextColor(p.mute), style.Margin(12, 0, 0, 0))
				}
				first := true
				for _, n := range nodes {
					u.tvNodeRow(p, r, n, &first)
				}
			})
		})
	})
}

// tvNodes are the nodes group rid may use, the fastest on its target first,
// those untested after them and those that failed last.
func (u *UI) tvNodes(rid string) []NodeView {
	var out []NodeView
	for _, n := range u.snap.Nodes {
		out = append(out, n.On(rid))
	}
	rank := func(n NodeView) int {
		switch {
		case n.Tested && n.Delay > 0:
			return 0
		case !n.Tested:
			return 1
		}
		return 2
	}
	slices.SortStableFunc(out, func(a, b NodeView) int {
		if c := cmp.Compare(rank(a), rank(b)); c != 0 {
			return c
		}
		return cmp.Compare(a.Delay, b.Delay)
	})
	return out
}

// tvNodeRow is one node of the list: its flag and name, where it is, and
// its delay; the one in use marked. The list's focus starts on it.
func (u *UI) tvNodeRow(p *pal, r RouteView, n NodeView, first *bool) {
	rid := r.ID
	on := r.Node == n.Name && r.Broken == ""
	u.see(n.Name, r.Main.URL)
	// TODO(mygo 1.0): .Radius(p.r(12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key("tv-node:"+n.Name).Style(style.Direction(style.Horizontal), style.MinHeight(58), style.Padding(8, 18), style.Gap(14), style.Radius(p.r(12)), style.Align(style.Center), style.Margin(0, 0, 6, 0)).Label(n.Display).Role(ui.RoleRadio).Checked(on).OnClick(func() {
		if u.app == nil { // a test's or demo's UI, with no app behind it
			return
		}
		u.do(func() error { return u.app.selectNode(rid, n.Name) })
	})
	if on {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(p.card)
	}
	tvFocusRoom(b, p)
	if on || *first && r.Node == "" {
		if s := u.tvs(); s.refocus != "tv-picked:"+rid {
			s.refocus = "tv-picked:" + rid
			// TODO(mygo 1.0): .Focus() gives the focus once and returns nothing in 1.0 (called every frame, it kept it): in a view, .AutoFocus(); from a handler, el.Focus()
			b.Focus()
		}
	}
	*first = false
	b.Children(func() {
		flagged(p, n, tvBody+2, func() {
			// TODO(mygo 1.0): .FontWeight(map[bool]int{true: 700, false: 500}[on]) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			p.word(n.Display).Style(style.FontSize(tvBody+2), style.FontWeight(style.Weight(map[bool]int{true: 700, false: 500}[on])), style.TextColor(p.ink), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
		}).Style(style.Grow(1), style.Basis(0), style.MinWidth(0))
		if on {
			// In use: the theme's dot and the words, a mark small enough
			// to keep its color in the focus's capsule.
			ui.Row().Style(style.Gap(8), style.Align(style.Center), style.NoShrink(true)).Children(func() {
				// TODO(mygo 1.0): .Background(p.accentLine) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Size(8, 8).Style(style.Radius(4), style.Background(p.accentLine), style.NoShrink(true))
				// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(i18n.T("正在使用", "In use")).Style(style.FontSize(tvSmall), style.FontWeight(600), style.TextColor(p.ink2), style.NoWrap(true))
			})
		}
		switch {
		case !n.Tested:
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("—").Style(style.FontSize(tvBody), style.TextColor(p.faint), style.NoShrink(true))
		case n.Delay <= 0: // timed out or refused: in words, in any skin
			failTag(p, fmtDelay(n), tvSmall).Style(style.NoShrink(true))
		default:
			ui.RichText(func() {
				ui.Text(fmt.Sprint(n.Delay)).Style(style.FontSize(tvBody+2), style.FontWeight(700), style.TextColor(delayColor(p, n.Delay, n.Tested)))
				ui.Text(" ms").Style(style.FontSize(tvSmall), style.TextColor(p.mute))
			}).Style(style.FontFeatures("tnum"), style.NoWrap(true), style.NoShrink(true))
		}
	})
}

// ---- The desktop's pages ----

// tvFullLink is the last row of a TV page: the desktop's own page for it,
// with every detail the TV's leaves out.
func (u *UI) tvFullLink(p *pal, label string) {
	key := "tv-full:" + u.page
	// TODO(mygo 1.0): .Radius(p.r(tvCardR)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key(key).Style(style.Direction(style.Horizontal), style.Height(62), style.Padding(0, 22), style.Gap(14), style.Radius(p.r(tvCardR)), style.Align(style.Center), style.Margin(tvGap+10, 0, 0, 0), style.BorderWidth(1), style.BorderColor(p.hair2)).Label(label).OnClick(func() { u.tvs().full = u.page })
	tvFocusRoom(b, p)
	u.tvRefocus(b, key)
	sub := i18n.T("桌面版的完整页面，每个功能都在这里", "The desktop's full page: every feature is here")
	if u.page == "settings" { // the TV's own pages (ui_tv_settings.go)
		sub = i18n.T("每一项设置，都能用遥控器改", "Every setting, each changed by the remote")
	}
	b.Children(func() {
		ui.Column().Style(style.Gap(1), style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			p.word(label).Style(style.FontSize(tvBody), style.FontWeight(700), style.TextColor(p.ink), style.NoWrap(true))
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(sub).Style(style.FontSize(tvSmall-1), style.TextColor(p.mute), style.SingleLine(true), style.Ellipsis("…"))
		})
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("›").Style(style.FontSize(26), style.FontWeight(300), style.TextColor(p.mute), style.NoShrink(true))
	})
}

// tvFull is the desktop's page for the page the TV is on, as a tablet has
// it, under the TV's bar: back leaves it.
func (u *UI) tvFull(p *pal) {
	// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("tv-full").Style(style.Width(style.Fill), style.Height(style.Fill), style.BorderColor(p.hair2), style.BorderWidth(1, 0, 0, 0)).Children(func() {
		switch u.page {
		case "activity":
			u.activityPage(p)
		case "providers":
			u.providersPage(p)
		case "settings":
			u.tvSettingsAll(p) // the TV's own, not the desktop's window (ui_tv_settings.go)
		default:
			u.homePage(p)
		}
	})
}

// ---- A phone's code ----

// tvOpenFrom opens the phone's code (tvOpen) from the row key.
func (u *UI) tvOpenFrom(key string, settings bool) {
	u.tvs().recvFrom = key
	u.tvOpen(settings)
}

// tvRecvView is the phone's code over the page, on a TV: the code large
// beside the address and what to do with it, in the skin's colors; back
// or 关闭 closes it.
func (u *UI) tvRecvView(p *pal, title string) {
	t := u.tv()
	if !t.open {
		return
	}
	// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	fade := ui.ElementTransition{Enter: &ui.Motion{}, Exit: &ui.Motion{}, Duration: 160 * time.Millisecond}
	// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
	ui.Box().Key("tv-recv-scrim").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGBA(0, 0, 0, .6)), style.Align(style.Center), style.Justify(style.Center)).Modal().Transition(fade).
		Children(func() {
			escAway(func() { t.open = false })
			// TODO(mygo 1.0): .Radius(p.r(24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(p.paper) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			card := ui.Column().Key("tv-recv").Style(style.Width(780), style.Padding(30, 34), style.Gap(22), style.Radius(p.r(24)), style.Background(p.paper), style.BorderWidth(1), style.BorderColor(p.hair2)).
				Transition(ui.ElementTransition{Enter: &ui.Motion{Y: 24, Scale: .96, Opacity: 1}, Animation: &ui.Snappy})
			card.Children(func() {
				live := t.r != nil && t.r.state().Listening
				ui.Row().Style(style.Gap(30), style.Align(style.Center)).Children(func() {
					// Black on white in either skin, as scanners expect.
					// TODO(mygo 1.0): .Radius(p.r(16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Key("tv-code").Size(260, 260).Style(style.NoShrink(true), style.Padding(12), style.Radius(p.r(16)), style.Background(style.Hex("#ffffff"))).Children(func() {
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if live && t.bmp != nil {
							ui.Image(t.bmp).Style(style.Width(style.Fill), style.Height(style.Fill)).Label(i18n.T("二维码", "QR code"))
						}
					})
					ui.Column().Style(style.Gap(12), style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
						// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						disp(ui.Text(title), p).Style(style.FontSize(30), style.FontWeight(800), style.TextColor(p.ink))
						say := i18n.T("用手机扫描二维码，或在浏览器里打开这个地址，粘贴链接后发送。手机要和这台设备在同一个网络。", "Scan the code with a phone, or open this address in its browser, then paste the link and send it. The phone must be on the same network as this device.")
						if t.settings {
							say = i18n.T("用手机扫描二维码，或在浏览器里打开这个地址，就能在手机上添加 Provider、规则和规则集，改主题色、内核选项等要打字的设置。手机要和这台设备在同一个网络。", "Scan the code with a phone, or open this address in its browser, to add Providers, rules and rule sets there, and change the theme color, core options and the other settings that take typing. The phone must be on the same network as this device.")
						}
						// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(say).Style(style.FontSize(tvSmall), style.LineHeight(1.45), style.TextColor(p.mute))
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if live {
							// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(p.r(10)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(p.card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(t.r.state().URL).Key("tv-url").Style(style.FontSize(tvBody+2), style.FontWeight(700), style.FontFeatures("tnum"), style.TextColor(p.ink), style.Padding(8, 12), style.Radius(p.r(10)), style.Background(p.card))
						}
						msg, bad := t.status()
						col := p.ink2
						if bad {
							col = p.signal
						}
						// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(msg).Key("tv-status").Style(style.FontSize(tvSmall), style.LineHeight(1.4), style.TextColor(col))
					})
				})
				ui.Row().Style(style.Gap(12)).Children(func() {
					ui.Spacer()
					btn := func(key, label string, do func()) ui.Element {
						// TODO(mygo 1.0): .Background(p.card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						b := ui.ButtonBase().Key(key).Style(style.Direction(style.Horizontal), style.Height(46), style.Padding(0, 26), style.Radius(23), style.Align(style.Center), style.Background(p.card)).Label(label).OnClick(do)
						tvFocusRoom(b, p)
						b.Children(func() {
							// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							p.word(label).Style(style.FontSize(tvBody-1), style.FontWeight(700), style.TextColor(p.ink), style.NoWrap(true))
						})
						return b
					}
					if t.again() {
						btn("tv-again", i18n.T("重新开始", "Start again"), func() { u.tvStart(t.settings, false) })
					}
					btn("tv-close", i18n.T("关闭", "Close"), func() { t.open = false }).AutoFocus()
				})
			})
		})
}
