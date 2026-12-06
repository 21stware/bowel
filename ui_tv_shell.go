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
func (u *UI) tvView(c *ui.Context, p *pal) {
	s := u.tvs()
	if !slices.ContainsFunc(tvPages, func(t tvPageDef) bool { return t.id == u.page }) {
		u.page = "home"
	}
	s.hasAnchor = false
	root := ui.Column(c.Key("tv")).Fill().Background(p.paper)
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
		u.tvTopBar(c, p)
		ui.Box(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
			ui.Column(c.Key("tv-page:" + u.page + ":" + s.full)).Absolute().Fill().Children(func() {
				if s.full != "" {
					u.tvFull(c, p)
					return
				}
				switch u.page {
				case "activity":
					u.tvActivity(c, p)
				case "providers":
					u.tvProviders(c, p)
				case "settings":
					u.tvSettings(c, p)
				default:
					u.tvHome(c, p)
				}
			})
		})
	})
	if s.pick != "" {
		u.tvPicker(c, p)
	}
	u.tvChoicePanel(c, p) // ui_tv_settings.go
	u.tvEditPanel(c, p)
	u.tvNearbyCode(c, p)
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
func (u *UI) tvTopBar(c *ui.Context, p *pal) {
	tabs := map[string]ui.Element{}
	ui.Row(c.Key("tv-top")).Shrink(0).Padding(tvTop, tvX, 8, tvX).Gap(6).AlignItems(ui.Center).Children(func() {
		// The mark alone, no name: a TV shows the app's whole window.
		logoMark(c, p.ink, 34).Margin(0, 24, 0, 0)
		// Up into the pages lands on the one shown, not on whichever is
		// nearest to where the focus was, as on a TV's launcher.
		row := ui.Row(c.Key("tv-tabs")).Gap(4).AlignItems(ui.Center)
		defer func() { row.FocusEntry(tabs[u.page]) }()
		row.Children(func() {
			for _, t := range tvPages {
				id := t.id
				on := u.page == id
				label := i18n.T(t.zh, t.en)
				b := ui.ButtonBase(c.Key("tv-tab:"+id)).Column().Height(42).Padding(0, 16).Radius(21).AlignItems(ui.Center).Justify(ui.Center).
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
					p.word(c, label).FontSize(tvBody).FontWeight(w).TextColor(col).NoWrap()
					// The page shown: a short rule under its name, laid
					// apart from it, so that the name sits on the bar's
					// middle, level with the mark and the clock.
					ui.Row(c).Absolute().Left(0).Right(0).Bottom(5).Justify(ui.Center).IgnoreInput(true).Children(func() {
						tvRule(c, p, on, b.Focused()).Size(18, 2)
					})
				})
			}
		})
		ui.Spacer(c)
		ui.Text(c, time.Now().Format("15:04")).FontSize(tvBody + 2).FontWeight(500).FontFeatures("tnum").TextColor(p.ink2).NoWrap()
	})
}

// tvSection is a part's name over it: small, quiet, set a little apart.
func tvSection(c *ui.Context, p *pal, label string) {
	ui.Text(c, label).FontSize(tvSmall).FontWeight(600).TextColor(p.mute).Padding(tvGap+12, 2, 10, 2)
}

// tvCard is a card the remote lands on: flat, rounded, pressed by OK. The
// focus (ui.SpatialFocus) fills it with the theme's ink and turns its words
// to paper.
func tvCard(c *ui.Context, key string, p *pal, label string) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Column().AlignItems(ui.Stretch).Radius(p.r(tvCardR)).Background(p.card).Padding(16, 20).Gap(4).Label(label)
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
func tvLiftShade(p *pal) ui.Color {
	if p.dark {
		return ui.RGBA(0, 0, 0, .55)
	}
	return p.ink.Alpha(.34)
}

// ---- 主页 ----

// tvHome is the home page, in the desktop's own manner: the takeover and
// its exit at the left with the three modes as words under it, the last
// minute's traffic by route color at the right; then the groups, and the
// desktop's home, for the rules.
func (u *UI) tvHome(c *ui.Context, p *pal) {
	ui.Scroll(c.Key("tv-home")).Fill().Padding(4, tvX, tvTop, tvX).Children(func() {
		ui.Row(c).Gap(tvGap).AlignItems(ui.Stretch).Margin(6, 0, 0, 0).Children(func() {
			ui.Column(c).Grow(1.7).Basis(0).MinWidth(0).Children(func() {
				u.tvHero(c, p)
				u.tvModes(c, p)
			})
			u.tvTraffic(c, p)
		})
		// How many, so that groups past the first row, under the screen's
		// edge, are known to be there.
		label := i18n.T("分组", "Route groups")
		if n := len(u.phoneGroupsShown()); n > tvGroupsPerRow {
			label += fmt.Sprintf(" · %d", n)
		}
		tvSection(c, p, label)
		u.tvGroups(c, p)
		u.tvFullLink(c, p, i18n.T("全部分组与规则", "All groups and rules"))
	})
}

// tvHero is the takeover, as the desktop's hero has it: the logo and what
// is taken over, the exit in the largest type on the screen (in the skin's
// box or on its block, as there), and Bowel's switch. OK turns it on or off.
func (u *UI) tvHero(c *ui.Context, p *pal) {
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
	b := tvCard(c, "tv-hero", p, act+" · "+word).MinHeight(178).Padding(20, 26).Gap(14).Role(ui.RoleSwitch).Checked(on)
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
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			logoMark(c, p.ink2, 20).Shrink(0)
			u.tvStateLine(c, p, rid)
		})
		ui.Row(c).Gap(20).AlignItems(ui.Center).Children(func() {
			const size = 48
			col := p.ink
			switch {
			case bad:
				col = p.signal
			case !on:
				col = p.mute
			}
			text := func() ui.Element {
				t := disp(ui.Text(c, headline), p).FontSize(size).FontWeight(700).LetterSpacing(-.8 * size / heroBig).TextColor(col).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0)
				return shimmer(t, u.pending("node:"+rid), p)
			}
			ui.Row(c).Grow(1).Basis(0).MinWidth(0).Children(func() {
				if !ok {
					text()
					return
				}
				box := flagged(c, p, ex, size, func() {
					t := text()
					if p.pick == "block" {
						t.TextColor(p.onAccent)
					}
				}).Shrink(1).MinWidth(0)
				if p.pick != "" {
					// The skin's box or block round the name, jutting out so the
					// flag stays in line with what is under it.
					box.Padding(4, 10).Margin(-4, 0, -4, -10)
					if p.pick == "block" {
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
			shimmer(tvSwitchFace(ui.Box(c.Key("tv-switch")).Size(64, 38).Shrink(0).AccessHidden(true), p, b.Animate("knob", pos, 160*time.Millisecond)), busy, p)
		})
		ui.Row(c).Gap(10).AlignItems(ui.Baseline).Children(func() {
			if ok && ex.Tested {
				dcol := delayColor(p, ex.Delay, ex.Tested)
				if ex.Delay <= 0 {
					dcol = p.signal
				}
				ui.Text(c, fmtDelay(ex)).FontSize(tvSmall + 1).FontWeight(600).FontFeatures("tnum").TextColor(dcol).NoWrap().Shrink(0)
			}
			if ok && len(ex.History) > 0 {
				// In the focus's capsule, in the capsule's text color: the
				// ink would be the capsule's own and vanish.
				ink := p.ink.Alpha(.7)
				if b.Focused() {
					ink = p.paper.Alpha(.8)
				}
				stabilityBarsIn(c, p, ink, ex.History, 4, 16).Shrink(0).Margin(0, 0, 0, 4)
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
		pt.Shadow(knob, d/2, 0, 1, 3, 0, ui.RGBA(0, 0, 0, .25))
		pt.Fill(knob, ui.RGB(255, 255, 255), d/2)
	})
}

// tvRule is the short rule under what is chosen (a page, a mode, a way),
// painted rather than filled so that it stays in a remote's focus capsule,
// in the capsule's text color there. Not chosen, it holds the room alone.
func tvRule(c *ui.Context, p *pal, on, focused bool) ui.Element {
	e := ui.Box(c).Shrink(0).AccessHidden(true)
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
func (u *UI) tvStateLine(c *ui.Context, p *pal, rid string) {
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
	shimmer(ui.Text(c, text).FontSize(tvSmall+1).FontWeight(500).TextColor(col).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0), u.pending("takeover"), p)
}

// tvModes are 规则, 全局 and 直连 as the desktop's hero sets them: words in
// the display type, the one in use in ink over a short rule, the others
// faint; OK on another switches to it. Under them, what the mode does.
func (u *UI) tvModes(c *ui.Context, p *pal) {
	s := u.snap
	busy := u.pending("mode")
	// Down from the takeover lands on the mode in use, wherever it sits.
	words := map[string]ui.Element{}
	row := ui.Row(c.Key("tv-modes")).Gap(6).Margin(16, 0, 0, 10).AlignItems(ui.End)
	defer func() {
		if e, ok := words[s.Mode]; ok {
			row.FocusEntry(e)
		}
	}()
	row.Children(func() {
		for _, m := range []string{"rule", "global", "direct"} {
			m := m
			on := s.Mode == m
			key := "tv-mode:" + m
			b := ui.ButtonBase(c.Key(key)).Column().Padding(6, 16, 8, 16).Radius(p.r(12)).AlignItems(ui.Start).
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
				shimmer(dispIn(ui.Text(c, modeWord(m)), p, col).FontSize(30).FontWeight(600).TextColor(col).NoWrap(), on && busy, p)
				tvRule(c, p, on, b.Focused()).Height(3).FillWidth().Margin(5, 0, 0, 0)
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
	ui.Text(c, note).FontSize(tvSmall).TextColor(p.mute).SingleLine().Ellipsis("…").Margin(12, 0, 0, 26)
}

// tvTraffic is the last minute's traffic, as under the desktop's map: the
// speed in the display type, each second's download stacked by route in
// the routes' colors, and which color is which. OK opens 活动.
func (u *UI) tvTraffic(c *ui.Context, p *pal) {
	t := u.tick
	b := tvCard(c, "tv-numbers", p, i18n.T("活动", "Activity")).Grow(1).Basis(0).MinWidth(0).Padding(20, 24).Gap(12).
		OnClick(func() { u.page = "activity" })
	u.tvRefocus(b, "tv-numbers")
	b.Children(func() {
		ui.Row(c).Gap(18).AlignItems(ui.Baseline).Children(func() {
			dv, du := splitRate(t.Down)
			uv, uu := splitRate(t.Up)
			ui.Row(c).AlignItems(ui.Baseline).Gap(4).Children(func() {
				disp(ui.Text(c, "↓ "+dv), p).FontSize(36).FontWeight(600).FontFeatures("tnum").TextColor(p.ink).NoWrap()
				ui.Text(c, du).FontSize(tvSmall).TextColor(p.mute).NoWrap()
			})
			ui.Row(c).AlignItems(ui.Baseline).Gap(4).Children(func() {
				ui.Text(c, "↑ "+uv).FontSize(tvBody + 2).FontWeight(600).FontFeatures("tnum").TextColor(p.ink2).NoWrap()
				ui.Text(c, uu).FontSize(tvSmall - 1).TextColor(p.mute).NoWrap()
			})
		})
		u.trafficBars(c, p, 60).Grow(1).MinHeight(56)
		ui.Row(c).Gap(10).Children(func() {
			ui.Text(c, fmt.Sprintf(i18n.T("今日 %s · 本月 %s", "Today %s · This month %s"), fmtBytes(t.TodayDown), fmtBytes(t.MonthDown))).FontSize(tvSmall - 1).TextColor(p.mute).NoWrap().Grow(1)
			ui.Text(c, i18n.T("颜色 = 路由", "Color = route")).FontSize(tvSmall - 1).TextColor(p.mute).NoWrap()
		})
		// Which color is which: the groups that carry traffic, as the map's
		// legend.
		ui.Row(c).Wrap().GapX(16).GapY(6).Children(func() {
			for _, r := range u.phoneGroupsShown() {
				if r.Reject {
					continue
				}
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(12, 3).Radius(1).Background(p.routeColor(r.ID)).Shrink(0)
					ui.Text(c, r.Name).FontSize(tvSmall - 1).TextColor(p.ink2).NoWrap()
				})
			}
		})
	})
}

// tvGroupsPerRow is how many group cards a row holds.
const tvGroupsPerRow = 4

// tvGroups are the route groups as cards, in rows of four: a group's name
// and where it leaves by; OK opens its nodes.
func (u *UI) tvGroups(c *ui.Context, p *pal) {
	shown := u.phoneGroupsShown()
	if len(shown) == 0 {
		ui.Text(c, i18n.T("还没有分组", "No route groups yet")).FontSize(tvBody).TextColor(p.mute)
		return
	}
	ui.Column(c).Gap(tvGap).Children(func() {
		for i := 0; i < len(shown); i += tvGroupsPerRow {
			row := shown[i:min(i+tvGroupsPerRow, len(shown))]
			ui.Row(c).Gap(tvGap).Children(func() {
				for _, r := range row {
					u.tvGroupCard(c, p, r)
				}
				for range tvGroupsPerRow - len(row) { // the row's grid, kept
					ui.Box(c).Grow(1).Basis(0).Padding(16, 20)
				}
			})
		}
	})
}

// tvGroupCard is a group's card: its color as a small square, its name,
// and the exit with its delay.
func (u *UI) tvGroupCard(c *ui.Context, p *pal, r RouteView) {
	rid := r.ID
	key := "tv-group:" + rid
	exit, delay, dcol := u.tvGroupExit(p, r)
	b := tvCard(c, key, p, r.Name+" · "+exit).Grow(1).Basis(0).MinWidth(0).MinHeight(96).Justify(ui.SpaceBetween)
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
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(10, 10).Radius(3).Background(p.routeColor(rid)).Shrink(0)
			p.word(c, r.Name).FontSize(tvBody + 1).FontWeight(700).TextColor(p.ink).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0)
		})
		ui.Row(c).Gap(8).AlignItems(ui.Baseline).Children(func() {
			shimmer(ui.Text(c, exit).FontSize(tvSmall).TextColor(p.ink2).SingleLine().Ellipsis("…").Grow(1).Basis(0).MinWidth(0), u.pending("node:"+rid), p)
			if delay != "" {
				ui.Text(c, delay).FontSize(tvSmall).FontWeight(600).FontFeatures("tnum").TextColor(dcol).NoWrap().Shrink(0)
			}
		})
	})
}

// tvGroupExit is where group r leaves by, in words, its delay and the
// delay's color.
func (u *UI) tvGroupExit(p *pal, r RouteView) (exit, delay string, col ui.Color) {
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
func (u *UI) tvPicker(c *ui.Context, p *pal) {
	s := u.tvs()
	rid := s.pick
	r := u.route(rid)
	if r.ID == "" {
		s.pick = ""
		return
	}
	q := u.policy(rid)
	ui.Box(c.Key("tv-pick-scrim")).Absolute().Fill().Background(ui.RGBA(0, 0, 0, .55)).Modal().
		Transition(ui.ElementTransition{Enter: &ui.Motion{}, Exit: &ui.Motion{}, Duration: 160 * time.Millisecond}).Children(func() {
		// Back closes the list: the window's own back is not heard past a
		// modal's edge.
		escAway(c, u.tvBack)
		// The list is a panel at the right, as a TV's own settings open:
		// the page it came from stays in sight, dimmed.
		ui.Column(c.Key("tv-pick")).Absolute().Top(0).Bottom(0).Right(0).Width(580).Background(p.paper).
			BorderWidth(0, 0, 0, 1).BorderColor(p.hair2).Padding(tvTop+8, tvX, tvTop, tvX-4).
			Transition(ui.ElementTransition{Enter: &ui.Motion{X: 80, Opacity: 1}, Exit: &ui.Motion{X: 80, Opacity: 1}, Animation: &ui.Snappy}).Children(func() {
			ui.Row(c).Gap(12).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Box(c).Size(14, 14).Radius(4).Background(p.routeColor(rid)).Shrink(0)
				disp(ui.Text(c, r.Name), p).FontSize(32).FontWeight(700).TextColor(p.ink).Grow(1)
				if u.pending("test:" + rid) {
					shimmer(ui.Text(c, i18n.T("正在测速…", "Testing…")).FontSize(tvSmall).TextColor(p.mute), true, p)
				}
			})
			ui.Text(c, i18n.T("按返回键关闭", "Press back to close")).FontSize(tvSmall).TextColor(p.faint).Margin(2, 0, 0, 0).Shrink(0)
			cur := q.Mode
			if q.Direct {
				cur = "direct"
			}
			pills := map[string]ui.Element{}
			// Up from the nodes lands on the way chosen now.
			ways := ui.Row(c.Key("tv-ways")).Gap(8).Wrap().Margin(16, 0, 8, 0).Shrink(0)
			defer func() { ways.FocusEntry(pills[cur]) }()
			ways.Children(func() {
				for _, t := range policyTypes() {
					key, label := t[0], t[1]
					on := cur == key
					b := ui.ButtonBase(c.Key("tv-policy:"+key)).Column().Height(46).Padding(0, 18).Radius(23).AlignItems(ui.Center).Justify(ui.Center).
						Background(p.card).Role(ui.RoleRadio).Checked(on).Label(label).OnClick(func() {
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
						p.word(c, label).FontSize(tvBody - 1).FontWeight(map[bool]int{true: 700, false: 500}[on]).TextColor(col).NoWrap()
						tvRule(c, p, on, b.Focused()).Size(16, 2).Margin(3, 0, 0, 0)
					})
				}
			})
			if q.Direct {
				ui.Text(c, i18n.T("这个分组的流量不经过节点。", "This group's traffic goes by no node.")).FontSize(tvBody).TextColor(p.mute).Margin(12, 0, 0, 0)
				return
			}
			// Wider than the rows by the focus's room on each side, so that a row's
			// capsule and its shadow (tvFocusRoom) are not cut at the list's edge.
			ui.Scroll(c.Key("tv-nodes")).Grow(1).Basis(0).MinHeight(0).Margin(6, -40, 0, -40).Padding(0, 40).Children(func() {
				nodes := u.tvNodes(rid)
				if len(nodes) == 0 {
					ui.Text(c, i18n.T("还没有节点：在「提供商」里从手机添加。", "No nodes yet: add some under Providers, from a phone.")).FontSize(tvBody).TextColor(p.mute).Margin(12, 0, 0, 0)
				}
				first := true
				for _, n := range nodes {
					u.tvNodeRow(c, p, r, n, &first)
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
func (u *UI) tvNodeRow(c *ui.Context, p *pal, r RouteView, n NodeView, first *bool) {
	rid := r.ID
	on := r.Node == n.Name && r.Broken == ""
	u.see(n.Name, r.Main.URL)
	b := ui.ButtonBase(c.Key("tv-node:"+n.Name)).Row().MinHeight(58).Padding(8, 18).Gap(14).Radius(p.r(12)).AlignItems(ui.Center).
		Margin(0, 0, 6, 0).Label(n.Display).Role(ui.RoleRadio).Checked(on).OnClick(func() {
		if u.app == nil { // a test's or demo's UI, with no app behind it
			return
		}
		u.do(func() error { return u.app.selectNode(rid, n.Name) })
	})
	if on {
		b.Background(p.card)
	}
	tvFocusRoom(b, p)
	if on || *first && r.Node == "" {
		if s := u.tvs(); s.refocus != "tv-picked:"+rid {
			s.refocus = "tv-picked:" + rid
			b.Focus()
		}
	}
	*first = false
	b.Children(func() {
		flagged(c, p, n, tvBody+2, func() {
			p.word(c, n.Display).FontSize(tvBody + 2).FontWeight(map[bool]int{true: 700, false: 500}[on]).TextColor(p.ink).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0)
		}).Grow(1).Basis(0).MinWidth(0)
		if on {
			// In use: the theme's dot and the words, a mark small enough
			// to keep its color in the focus's capsule.
			ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Box(c).Size(8, 8).Radius(4).Background(p.accentLine).Shrink(0)
				ui.Text(c, i18n.T("正在使用", "In use")).FontSize(tvSmall).FontWeight(600).TextColor(p.ink2).NoWrap()
			})
		}
		switch {
		case !n.Tested:
			ui.Text(c, "—").FontSize(tvBody).TextColor(p.faint).Shrink(0)
		case n.Delay <= 0: // timed out or refused: in words, in any skin
			failTag(c, p, fmtDelay(n), tvSmall).Shrink(0)
		default:
			ui.RichText(c, ui.Span{Text: fmt.Sprint(n.Delay), Size: tvBody + 2, Weight: 700, Color: delayColor(p, n.Delay, n.Tested)},
				ui.Span{Text: " ms", Size: tvSmall, Color: p.mute}).FontFeatures("tnum").NoWrap().Shrink(0)
		}
	})
}

// ---- The desktop's pages ----

// tvFullLink is the last row of a TV page: the desktop's own page for it,
// with every detail the TV's leaves out.
func (u *UI) tvFullLink(c *ui.Context, p *pal, label string) {
	key := "tv-full:" + u.page
	b := ui.ButtonBase(c.Key(key)).Row().Height(62).Padding(0, 22).Gap(14).Radius(p.r(tvCardR)).AlignItems(ui.Center).
		Margin(tvGap+10, 0, 0, 0).Border(1, p.hair2).Label(label).OnClick(func() { u.tvs().full = u.page })
	tvFocusRoom(b, p)
	u.tvRefocus(b, key)
	sub := i18n.T("桌面版的完整页面，每个功能都在这里", "The desktop's full page: every feature is here")
	if u.page == "settings" { // the TV's own pages (ui_tv_settings.go)
		sub = i18n.T("每一项设置，都能用遥控器改", "Every setting, each changed by the remote")
	}
	b.Children(func() {
		ui.Column(c).Gap(1).Grow(1).Basis(0).MinWidth(0).Children(func() {
			p.word(c, label).FontSize(tvBody).FontWeight(700).TextColor(p.ink).NoWrap()
			ui.Text(c, sub).FontSize(tvSmall - 1).TextColor(p.mute).SingleLine().Ellipsis("…")
		})
		ui.Text(c, "›").FontSize(26).FontWeight(300).TextColor(p.mute).Shrink(0)
	})
}

// tvFull is the desktop's page for the page the TV is on, as a tablet has
// it, under the TV's bar: back leaves it.
func (u *UI) tvFull(c *ui.Context, p *pal) {
	ui.Column(c.Key("tv-full")).Fill().BorderWidth(1, 0, 0, 0).BorderColor(p.hair2).Children(func() {
		switch u.page {
		case "activity":
			u.activityPage(c, p)
		case "providers":
			u.providersPage(c, p)
		case "settings":
			u.tvSettingsAll(c, p) // the TV's own, not the desktop's window (ui_tv_settings.go)
		default:
			u.homePage(c, p)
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
func (u *UI) tvRecvView(c *ui.Context, p *pal, title string) {
	t := u.tv()
	if !t.open {
		return
	}
	fade := ui.ElementTransition{Enter: &ui.Motion{}, Exit: &ui.Motion{}, Duration: 160 * time.Millisecond}
	ui.Box(c.Key("tv-recv-scrim")).Absolute().Fill().Background(ui.RGBA(0, 0, 0, .6)).Modal().Transition(fade).
		AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		escAway(c, func() { t.open = false })
		card := ui.Column(c.Key("tv-recv")).Width(780).Padding(30, 34).Gap(22).Radius(p.r(24)).Background(p.paper).
			Border(1, p.hair2).
			Transition(ui.ElementTransition{Enter: &ui.Motion{Y: 24, Scale: .96, Opacity: 1}, Animation: &ui.Snappy})
		card.Children(func() {
			live := t.r != nil && t.r.state().Listening
			ui.Row(c).Gap(30).AlignItems(ui.Center).Children(func() {
				// Black on white in either skin, as scanners expect.
				ui.Box(c.Key("tv-code")).Size(260, 260).Shrink(0).Padding(12).Radius(p.r(16)).Background(ui.Hex("#ffffff")).Children(func() {
					if live && t.bmp != nil {
						ui.Image(c, t.bmp).Fill().Label(i18n.T("二维码", "QR code"))
					}
				})
				ui.Column(c).Gap(12).Grow(1).Basis(0).MinWidth(0).Children(func() {
					disp(ui.Text(c, title), p).FontSize(30).FontWeight(800).TextColor(p.ink)
					say := i18n.T("用手机扫描二维码，或在浏览器里打开这个地址，粘贴链接后发送。手机要和这台设备在同一个网络。", "Scan the code with a phone, or open this address in its browser, then paste the link and send it. The phone must be on the same network as this device.")
					if t.settings {
						say = i18n.T("用手机扫描二维码，或在浏览器里打开这个地址，就能在手机上添加 Provider、规则和规则集，改主题色、内核选项等要打字的设置。手机要和这台设备在同一个网络。", "Scan the code with a phone, or open this address in its browser, to add Providers, rules and rule sets there, and change the theme color, core options and the other settings that take typing. The phone must be on the same network as this device.")
					}
					ui.Text(c, say).FontSize(tvSmall).LineHeight(1.45).TextColor(p.mute)
					if live {
						ui.Text(c.Key("tv-url"), t.r.state().URL).FontSize(tvBody+2).FontWeight(700).FontFeatures("tnum").TextColor(p.ink).
							Padding(8, 12).Radius(p.r(10)).Background(p.card)
					}
					msg, bad := t.status()
					col := p.ink2
					if bad {
						col = p.signal
					}
					ui.Text(c.Key("tv-status"), msg).FontSize(tvSmall).LineHeight(1.4).TextColor(col)
				})
			})
			ui.Row(c).Gap(12).Children(func() {
				ui.Spacer(c)
				btn := func(key, label string, do func()) ui.Element {
					b := ui.ButtonBase(c.Key(key)).Row().Height(46).Padding(0, 26).Radius(23).AlignItems(ui.Center).Background(p.card).Label(label).OnClick(do)
					tvFocusRoom(b, p)
					b.Children(func() {
						p.word(c, label).FontSize(tvBody - 1).FontWeight(700).TextColor(p.ink).NoWrap()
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
