package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
)

// The hero is the board's first cell: where traffic leaves now (the exit
// of the route group it shows, the switch that takes over), the mode, a
// line on what needs doing, and TUN. Expanded, the same head stays on top,
// on the cell's own paper, and under it are the mode, the takeover, the
// developer tools and their sources.

// heroHeadline is the hero's big line, and whether it is a node's name.
func (u *UI) heroHeadline(rid string) (text string, ex NodeView, ok bool, bad bool) {
	s := u.snap
	r := u.route(rid)
	chosen := rid != routes.Default
	ex, ok = u.heroExit(rid)
	text = i18n.T("直接连接", "Direct")
	switch {
	case !s.Takeover.On && u.phone.shown:
		// A phone's controls show the exit as it would be: only its state
		// line says it is off.
		ex, ok = u.phoneExit(rid)
		switch {
		case ok:
			text = ex.Display
		case len(s.Nodes) == 0 && s.Mode != "direct":
			text = i18n.T("还没有节点", "No nodes yet")
		case s.Mode == "direct":
		case chosen && r.Direct:
			text = noNodeWord(r)
		default:
			text = u.exitWord(r)
		}
	case !s.Takeover.On:
		text = i18n.T("未接管", "Not taken over")
	case s.Takeover.System.Wanted && s.Takeover.System.Status == "hijacked":
		text, bad = i18n.T("接管失效", "Takeover lost"), true
	case ok:
		text = ex.Display
	case len(s.Nodes) == 0 && s.Mode != "direct":
		text = i18n.T("还没有节点", "No nodes yet")
	case chosen && r.Direct:
		text = noNodeWord(r)
	case chosen && s.Mode != "direct":
		text = u.exitWord(r) // no node it can use
	}
	return text, ex, ok, bad
}

// heroStateLine is the line beside BOWEL: whether bowel takes over, and
// where the hero's group goes, which a press there changes.
func (u *UI) heroStateLine(c *ui.Context, p *pal) ui.Element {
	s := u.snap
	t := s.Takeover
	say := func(text string, col ui.Color) {
		ui.Text(c, text).FontSize(12).FontWeight(500).TextColor(col).SingleLine().Shrink(1).MinWidth(0).Ellipsis("…")
	}
	// lead is a word that keeps whole: narrow, the words after it give way
	// first, never "正…".
	lead := func(text string, col ui.Color) {
		ui.Text(c, text).FontSize(12).FontWeight(500).TextColor(col).NoWrap().Shrink(0)
	}
	return ui.Row(c.Key("hero-state")).Gap(5).AlignItems(ui.Center).Shrink(1).MinWidth(0).Children(func() {
		switch {
		case u.pending("takeover"):
			shimmer(ui.Text(c, i18n.T("正在接管…", "Taking over…")).FontSize(12).FontWeight(500).TextColor(p.ink2).NoWrap(), true, p)
		case t.On && t.System.Wanted && t.System.Status == "hijacked":
			say(i18n.T("系统代理被改了", "The system proxy was changed"), p.signal)
		case !t.On:
			say(i18n.T("所有应用直接上网", "Apps go online directly"), p.mute)
		case s.Mode == "direct":
			say(i18n.T("正在接管 · 直连模式", "Taking over · Direct mode"), p.ink2)
		default:
			w := i18n.T("正在接管 ·", "Taking over ·")
			if s.Mode == "global" {
				w = i18n.T("正在接管 · 全局 ·", "Taking over · Global ·")
			}
			lead(w, p.ink2)
			u.heroGroupMenu(c, p)
			if s.Mode == "rule" {
				say(i18n.T("从这里出去", "leaves here"), p.ink2)
			}
		}
	})
}

// heroSwitch is the switch that takes over, shared by every view of the
// hero so that it moves with the cell instead of fading out and in.
func (u *UI) heroSwitch(c *ui.Context, p *pal) ui.Element {
	return u.share(c, heroSwitchMatch{}, "switch", func(c *ui.Context) ui.Element {
		on := u.snap.Takeover.On
		sw := bigToggle(c.Key("master"), p, &on).Label(i18n.T("接管", "Take over")).Disabled(u.pending("takeover")).Shrink(0)
		if sw.Changed() && u.app != nil {
			u.do(func() error { return u.app.setTakeover(on) })
		}
		return sw
	})
}

// heroState is heroStateLine, shared by the views of the hero as the
// switch is.
func (u *UI) heroState(c *ui.Context, p *pal) ui.Element {
	return u.share(c, heroStateMatch{}, "state", func(c *ui.Context) ui.Element { return u.heroStateLine(c, p) })
}

// heroGroupMenu is the name of the group the hero shows; pressed, it lists
// the groups it can show.
func (u *UI) heroGroupMenu(c *ui.Context, p *pal) {
	rid := u.heroRouteOn(c)
	if onPhone(c) && !u.phoneHeroPicks() {
		// The phone's global mode: all traffic leaves by this one.
		name := u.route(rid).Name
		switch u.snap.Mode {
		case "global":
			name += " · " + i18n.T("全局模式", "Global mode")
		case "direct":
			name = i18n.T("直连模式", "Direct mode")
		}
		ui.Text(c, name).FontSize(12).FontWeight(650).TextColor(p.ink).NoWrap()
		return
	}
	say := i18n.T("换一个路由组显示", "Show another route group")
	b := ui.ButtonBase(c.Key("hero-route")).Row().Gap(4).AlignItems(ui.Center).Padding(1, 6).Margin(-1, -2).Radius(p.r(5)).
		Label(say).Tooltip(say)
	if b.Hovered() || b.Pressed() {
		b.Background(p.ink.Alpha(.06))
	}
	b.Children(func() {
		ui.Text(c, u.route(rid).Name).FontSize(12).FontWeight(650).TextColor(p.ink).NoWrap()
		chevron(c, p.ink2, false)
	})
	b.Menu(func(m *ui.Menu) {
		m.MaxWidth(340)
		m.Item(i18n.T("这里显示哪个路由组的出口：", "Show the exit of:")).Disabled(true)
		for _, r := range u.heroChoices() {
			if m.Item(r.Name).Radio(r.ID == rid).Trailing(u.routeExit(r)).Chosen() && r.ID != rid {
				u.setHeroRoute(r.ID)
			}
		}
	})
}

// heroHead is what both the hero's views have on top: BOWEL and the state,
// the exit with the switch, and the line under it. room is the head's
// width, of the last frame.
func (u *UI) heroHead(c *ui.Context, p *pal, expanded bool, room float32) {
	s := u.snap
	rid := u.heroRouteOn(c)
	r := u.route(rid)
	headline, ex, ok, bad := u.heroHeadline(rid)
	switching := u.pending("node:" + rid)
	// The logo and the state on top of the board's hero; expanded, the
	// exit says it in a third smaller type and that line leaves, up with
	// the board's view as it folds (the group's menu goes to its share).
	if !expanded {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			u.heroLogo(c, p, 15)
			u.heroState(c, p)
		})
	}
	big, small, top := float32(38), float32(24), float32(10)
	if expanded {
		big, small, top = 26, 20, 0
	}
	ui.Row(c).Gap(14).Margin(top, 0, 0, 0).AlignItems(ui.Center).Children(func() {
		fit := room - 64 // the switch and the gap
		if ok && p.pick != "" {
			fit -= 10 // the far padding of the box or block round the name
		}
		size, _ := heroSize(c, headline, fit, ok, big, small)
		el := u.share(c, exitMatch{"default"}, "exit", func(c *ui.Context) ui.Element {
			text := func() ui.Element {
				col := p.ink
				switch {
				case bad:
					col = p.signal
				case !s.Takeover.On:
					col = p.mute
				}
				t := disp(ui.Text(c, headline), p).FontSize(size).FontWeight(700).LetterSpacing(-.8 * size / heroBig).TextColor(col).
					MaxLines(1).Ellipsis("…").Tooltip(headline).ContentTransition(morphText)
				return shimmer(t, switching, p)
			}
			if ok && p.pick != "" {
				// A node's name in the skin's box, or on its block, which
				// hugs the flag and the name and juts out of the column so
				// that the flag stays in line with what is under it.
				return ui.Row(c).Margin(-4, 0, -4, -10).Grow(1).Shrink(1).Basis(0).MinWidth(0).Children(func() {
					box := flagged(c, p, ex, size, func() {
						t := text().Shrink(1).MinWidth(0)
						if p.pick == "block" {
							t.TextColor(p.onAccent) // while switching too
						}
					}).Padding(4, 10).Shrink(1).MinWidth(0)
					if p.pick == "block" {
						box.Background(p.accent)
					} else {
						box.Draw(func(pt *ui.Painter, r ui.Rect) { bracketBox(pt, r, p.accentLine, true) })
					}
				})
			}
			if ok {
				return flagged(c, p, ex, size, func() { text().Shrink(1).MinWidth(0) }).Grow(1).Shrink(1).Basis(0).MinWidth(0)
			}
			return text().Grow(1).Shrink(1).Basis(0).MinWidth(0)
		})
		if expanded {
			heroExit = heroExitAt{el: el, size: size}
		}
		u.heroSwitch(c, p)
	})
	// The line under the exit: where it is, what it is, how steady. Not
	// taken over, the headline says it all.
	deck := switching || bad || s.Takeover.On
	ui.Row(c.Key("hero-deck")).Gap(8).Margin(map[bool]float32{true: 8}[deck], 0, 0, 0).AlignItems(ui.Center).MinWidth(0).Children(func() {
		line := func(text string, col ui.Color) {
			ui.Text(c, text).FontSize(12.5).TextColor(col).MaxLines(2).Ellipsis("…").Shrink(1).MinWidth(0)
		}
		switch {
		case switching:
			shimmer(ui.Text(c, i18n.T("正在切换并测速…", "Switching and testing…")).FontSize(12.5).TextColor(p.ink2), true, p)
		case bad:
			line(i18n.T("网页流量没有经过 Bowel", "Web traffic isn't going through Bowel"), p.ink2)
		case !s.Takeover.On:
		case ok:
			ui.Text(c, placeName(ex)).FontSize(12.5).TextColor(p.ink2).NoWrap().Shrink(0)
			locTag(c, p, ex.Where.Source)
			lead := "· "
			if ex.Type != "" {
				lead += ex.Type + " · "
			}
			ui.RichText(c, ui.Span{Text: lead + i18n.T("来自 ", "From "), Size: 12.5, Color: p.ink2},
				ui.Span{Text: u.providerName(ex.Provider), Size: 12.5, Weight: 600, Color: p.ink}).
				MaxLines(1).Ellipsis("…").Shrink(1).MinWidth(0).Tooltip(u.providerName(ex.Provider))
			ui.Spacer(c)
			if hist := ex.History; len(hist) > 0 {
				hist = hist[max(0, len(hist)-8):] // the last eight, as the routes show
				stabilityBars(c, p, hist, 3, 16).Shrink(0).Tooltip(fmt.Sprintf(i18n.T("最近 %d 次测速", "Last %d tests"), len(hist)))
			}
			// The delay big enough to read at a glance: it is what says
			// whether the exit is any good.
			if !ex.Tested {
				ui.Text(c, i18n.T("还没测速", "Not tested yet")).FontSize(12).TextColor(p.mute).NoWrap().Shrink(0)
			} else if p.timedOut(ex.Delay, ex.Tested) {
				failTag(c, p, fmtDelay(ex), 13)
			} else {
				dv, unit, _ := strings.Cut(fmtDelay(ex), " ")
				col := delayColor(p, ex.Delay, ex.Tested)
				ui.Row(c).Gap(2).AlignItems(ui.Baseline).Shrink(0).Children(func() {
					disp(ui.Text(c, dv), p).FontSize(22).FontWeight(650).FontFeatures("tnum").TextColor(col).NoWrap()
					ui.Text(c, unit).FontSize(11.5).FontWeight(600).TextColor(col).NoWrap()
				})
			}
		case rid != routes.Default && r.Direct && s.Mode != "direct":
			line(fmt.Sprintf(i18n.T("%s 的流量不经过节点，约占 %d%%。", "%s traffic uses no node, about %d%%."), r.Name, int(r.Share*100+.5)), p.ink2)
		case rid != routes.Default && len(s.Nodes) > 0 && s.Mode != "direct":
			line(fmt.Sprintf(i18n.T("%s 现在没有能用的节点：换一个节点，或者改它的节点范围。", "%s has no node it can use now: pick another, or change its range of nodes."), r.Name), p.signal)
		case u.route("default").Direct && s.Mode == "rule" && len(s.Nodes) > 0:
			line(fmt.Sprintf(i18n.T("没命中规则的流量不经过节点，约占 %d%%。命中规则的流量仍走各自的节点。", "Traffic no rule matches uses no node, about %d%%. Traffic rules match still takes its own nodes."), int(u.route("default").Share*100+.5)), p.ink2)
		case s.Mode == "direct":
			line(i18n.T("不经过节点，直接从你的网络出去", "No node: straight out of your own network"), p.ink2)
		default:
			line(i18n.T("添加提供商后，这里显示正在用的节点", "Once you add a provider, the node in use shows here"), p.ink2)
			ui.ButtonBase(c.Key("add-provider")).Shrink(0).OnClick(func() { u.page = "providers" }).Children(func() {
				ui.Text(c, i18n.T("添加提供商 →", "Add provider →")).FontSize(12.5).FontWeight(600).TextColor(p.ink).Underline().NoWrap()
			})
		}
	})
	// Under it, on the board as open: the exit's address, the group's
	// share with the way to change its node, and what the exit lock
	// holds.
	if ok {
		if net := exitNet(ex.Where); net != "" {
			ui.Text(c, i18n.T("出口 IP ", "Exit IP ")+net).FontSize(12).FontFeatures("tnum").TextColor(p.mute).Margin(4, 0, 0, 0).MaxLines(1).Ellipsis("…").Tooltip(net)
		}
	}
	ui.Row(c.Key("hero-share")).Gap(12).Margin(8, 0, 0, 0).AlignItems(ui.Center).Children(func() {
		// Which group the hero shows is chosen here, where the board has
		// it beside the state.
		share := fmt.Sprintf(i18n.T("约占今日 %d%% 的流量", "about %d%% of today's traffic"), int(r.Share*100+.5))
		switch {
		case s.Mode == "global" && (rid == routes.Default || !r.Locked):
			share = i18n.T("全局模式：所有流量走这里", "Global mode: all traffic goes here")
		case s.Mode == "direct":
			share = i18n.T("直连模式：不经过节点", "Direct mode: no node")
		}
		ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(1).MinWidth(0).Children(func() {
			if expanded { // the board has it beside the state
				u.heroGroupMenu(c, p)
			}
			ui.Text(c, share).FontSize(12.5).TextColor(p.ink2).Shrink(1).MinWidth(0).MaxLines(1).Ellipsis("…")
		})
		link := func(key, text string, do func()) {
			ui.ButtonBase(c.Key(key)).Shrink(0).OnClick(do).Children(func() {
				ui.Text(c, text).FontSize(12.5).FontWeight(600).TextColor(p.ink).Underline().NoWrap()
			})
		}
		switch {
		case len(s.Nodes) == 0:
		case r.Direct && s.Mode == "rule" && s.Imported == nil && routes.ChoosesExit(rid):
			link("use-node", i18n.T("改为走节点", "Use a node"), func() { u.setExitDirect(rid, false) })
		case expanded: // the nodes are right under it
		case !r.Direct || routes.ChoosesExit(rid) && s.Imported == nil:
			u.heroNodeButtons(c, p, rid)
		}
	})
	var locked []string
	for _, r := range s.Routes {
		if r.Locked {
			locked = append(locked, r.Name)
		}
	}
	if len(locked) > 0 {
		say := i18n.T("走不了节点时断开，不改走直连", "cut off when no node can carry them, never sent direct")
		if !s.Takeover.On {
			say = i18n.T("现在没有接管，这些分组的连接被拦下", "not taken over now, so their connections are refused")
		}
		ui.Row(c.Key("hero-lock")).Gap(6).Margin(6, 0, 0, 0).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, lockIcon).Size(11, 11).Shrink(0).TextColor(p.ink2)
			ui.RichText(c, ui.Span{Text: i18n.T("出口锁定", "Exit lock"), Size: 12, Weight: 600, Color: p.ink},
				ui.Span{Text: " · " + strings.Join(locked, i18n.T("、", ", ")) + i18n.T("：", ": ") + say, Size: 12, Color: p.ink2}).
				MaxLines(2).Ellipsis("…").Shrink(1).MinWidth(0)
		})
	}
}

// heroNodeButtons are 换节点, which opens 主控 at its nodes, and the
// group's strategy, which a menu changes in place.
func (u *UI) heroNodeButtons(c *ui.Context, p *pal, rid string) {
	ui.Row(c.Key("hero-node-btns")).Gap(8).Shrink(0).AlignItems(ui.Center).Children(func() {
		btn(c.Key("change-node"), p, i18n.T("换节点", "Change node")).Shrink(0).OnClick(func() {
			u.home.x, u.home.sub, u.home.query, u.home.region = "hero", "", "", ""
		})
		if u.snap.Imported != nil || !routes.ChoosesExit(rid) {
			return // the config's own kind is its strategy
		}
		q := u.policy(rid)
		cur := q.Mode
		if q.Direct {
			cur = "direct"
		}
		label := cur
		for _, t := range policyTypes() {
			if t[0] == cur {
				label = t[1]
			}
		}
		locked := u.shownSettings().Routing.Locked(rid)
		b := btnChevron(c.Key("hero-policy"), p, label, false).Shrink(0).Label(i18n.T("节点策略", "Node strategy")).Tooltip(i18n.T("节点策略", "Node strategy"))
		b.Menu(func(m *ui.Menu) {
			for _, t := range policyTypes() {
				key := t[0]
				it := m.Item(t[1]).Radio(key == cur)
				if key == "direct" && locked && key != cur {
					it.Disabled(true)
				}
				if it.Chosen() && key != cur {
					u.setPolicyType(rid, key)
					// The first 顺序选择 is not applied yet (ui_routes_draft.go):
					// on to the group's nodes, where its list and 应用更改 are.
					if u.drafted(rid) {
						u.home.x, u.home.sub, u.home.query, u.home.region = "hero", "", "", ""
					}
				}
			}
		})
	})
}

// heroRouteOn is the group the hero shows: on a phone, phoneHeroRoute;
// the desktop's is the one chosen, whatever the mode.
func (u *UI) heroRouteOn(c *ui.Context) string {
	if onPhone(c) {
		return u.phoneHeroRoute()
	}
	return u.heroRoute()
}

// openHeroGroup opens the group the hero shows, where its node is chosen.
func (u *UI) openHeroGroup() {
	h := &u.home
	rid := u.heroRoute()
	if u.phone.shown { // the group a phone's controls show
		rid = u.phoneHeroRoute()
	}
	h.x, h.sub, h.query, h.region = "routes", rid, "", ""
}

// modeWords are the three modes, the one in use in ink, each in its own
// place, so that the eye finds them where they were.
func (u *UI) modeWords(c *ui.Context, p *pal, room float32) {
	s := u.snap
	size := float32(25)
	if room > 0 {
		for ; size > 17; size-- {
			w := float32(18 * 2)
			for _, m := range []string{"rule", "global", "direct"} {
				mw, _ := c.MeasureText(0, ui.Span{Text: modeWord(m), Size: size, Weight: 600})
				w += mw + round(size*.8) + round(size*.28) // its mark
			}
			if w <= room {
				break
			}
		}
	}
	ui.Row(c).Wrap().GapX(18).GapY(4).AlignItems(ui.Baseline).Children(func() {
		for _, m := range []string{"rule", "global", "direct"} {
			on := s.Mode == m
			b := ui.ButtonBase(c.Key(m)).OnClick(func() {
				if !on {
					u.do(func() error { return u.app.setMode(m) })
				}
			})
			if p.brackets() {
				picked(b.Padding(3, 8).Margin(-3, -8), p, on)
			}
			b.Children(func() {
				col := p.faint
				if on {
					col = p.ink
				} else if b.Hovered() {
					col = p.ink2
				}
				// Each word, and its mark, flies to its card's title when
				// the cell opens.
				ui.Row(c).Gap(round(size * .28)).AlignItems(ui.Center).Children(func() {
					u.modeIcon(c, m, round(size*.8), col)
					u.share(c, modeWordMatch{m}, "mode:"+m, func(c *ui.Context) ui.Element {
						return shimmer(dispIn(ui.Text(c, modeWord(m)), p, col).FontSize(size).FontWeight(600).TextColor(col).NoWrap(), on && u.pending("mode"), p)
					})
				})
				if on {
					// The underline is one element that flies from word to word.
					ui.Box(c).Height(3).Background(p.ink).Margin(4, 0, 0, 0).Opacity(flyAlpha()).Transition(fly(modeMatch{}))
				} else {
					ui.Box(c).Height(3).Margin(4, 0, 0, 0)
				}
			})
		}
	})
}

// heroHint is the one line under the modes: the first thing that needs
// doing, or else what the mode does.
func (u *UI) heroHint(c *ui.Context, p *pal, quiet bool) {
	s := u.snap
	t := s.Takeover
	warn := func(key, text string, col ui.Color, busy bool, do func()) {
		ui.ButtonBase(c.Key(key)).AlignSelf(ui.Start).OnClick(do).Children(func() {
			shimmer(ui.Text(c, text).FontSize(11.5).FontWeight(600).TextColor(col).MaxLines(1).Ellipsis("…").Tooltip(text), busy, p)
		})
	}
	switch {
	case t.On && t.System.Wanted && t.System.Status == "hijacked":
		text := i18n.T("有程序改掉了系统代理 · 重新接管 ›", "Another app changed the system proxy · Take it back ›")
		if u.pending("retake") {
			text = i18n.T("正在重新接管…", "Retaking…")
		}
		warn("retake", text, p.signal, u.pending("retake"), func() { u.issueAction("retake") })
		return
	case t.On && t.System.Wanted && t.System.Status == "error":
		ui.Text(c, i18n.T("接管失败 · ", "Takeover failed · ")+t.System.Detail).FontSize(11.5).FontWeight(600).TextColor(p.signal).MaxLines(1).Ellipsis("…").Tooltip(t.System.Detail)
		return
	case len(s.Nodes) == 0 && s.Mode != "direct":
		warn("add-provider-hint", i18n.T("添加一个提供商的订阅，节点会出现在分组里 ›", "Add a provider's subscription and its nodes show up in the groups ›"), p.ink, false, func() { u.page = "providers" })
		return
	case t.Lock != nil:
		u.lockWord(c, p)
		return
	}
	note := map[string]string{
		"rule":   fmt.Sprintf(i18n.T("按 %[1]d 条规则分流；没命中的归「其他流量」。", "%d %s sort the traffic; what none matches is Other."), s.RuleCount, rulesWord(s.RuleCount)),
		"global": i18n.T("所有流量都走当前出口，规则暂不生效。", "All traffic goes through the current exit; rules are paused."),
		"direct": i18n.T("所有流量直接连接，不经过任何节点。", "All traffic connects directly, through no node."),
	}[s.Mode]
	if s.Mode == "rule" && s.Imported != nil {
		note = fmt.Sprintf(i18n.T("按「%[1]s」自带的 %[2]d 条规则分流。", "Split by the %[2]d rules of %[1]s."), s.Imported.Name, s.Imported.Rules)
	}
	if !t.On || quiet {
		return // the headline says it, or there is no room
	}
	ui.Text(c, note).FontSize(12).TextColor(p.mute).MaxLines(1).Ellipsis("…").Tooltip(note)
}

func (u *UI) heroNormal(c *ui.Context, p *pal) {
	col := pad(c, 18)
	room := col.LayoutBounds().W - 52 // its padding
	h := col.LayoutBounds().H
	col.Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			u.heroLogo(c, p, 15)
			u.heroState(c, p)
			ui.Spacer(c)
			u.heroSwitch(c, p)
		})
		u.heroBoardExit(c, p, room, h)
		// Short, the cell keeps the hint only for what needs doing.
		ui.Column(c).Margin(10, 0, 0, 0).Children(func() { u.heroHint(c, p, h > 0 && h < 300) })
	})
}

// heroBoardExit is the exit as the board shows it: the node's name big
// with its flag, where it is and who it comes from, how much traffic
// leaves through it, its delay big with the last tests, and the buttons
// that change it.
func (u *UI) heroBoardExit(c *ui.Context, p *pal, room, h float32) {
	s := u.snap
	rid := u.heroRouteOn(c)
	r := u.route(rid)
	chosen := rid != routes.Default
	headline, ex, ok, bad := u.heroHeadline(rid)
	switching := u.pending("node:" + rid)
	fit := room
	if ok && p.pick != "" && room > 10 {
		fit -= 10 // the far padding of the box or block round the name
	}
	size, _ := heroSize(c, headline, fit, ok, heroBig, heroSmall)
	// What doesn't fit gives way as the cell gets shorter: the note keeps
	// to one line, then the exit's IP goes, then the name gets smaller.
	short := ok && h > 0 && h < 340
	if short {
		size, _ = heroSize(c, headline, fit, ok, heroShort, heroLeast)
	}
	noNet := h > 0 && h < 400
	oneNote := h > 0 && h < 420
	// Shorter still, the gaps close, the delay gets smaller and its tests
	// lose their label; then the note goes.
	tight := h > 0 && h < 300
	noNote := h > 0 && h < 250
	// As short as a phone on its side: the name, then one line with the
	// delay leading; the buttons are the open hero's, a press away.
	cramped := h > 0 && h < 200
	if cramped && ok {
		size, _ = heroSize(c, headline, fit, ok, 28, heroLeast)
	}
	top := map[bool]float32{false: 14, true: 8}[tight]
	u.share(c, exitMatch{"default"}, "exit", func(c *ui.Context) ui.Element {
		text := func() ui.Element {
			colr := p.ink
			switch {
			case bad:
				colr = p.signal
			case !s.Takeover.On:
				colr = p.mute
			}
			t := disp(ui.Text(c, headline), p).FontSize(size).FontWeight(700).LetterSpacing(-.8 * size / heroBig).TextColor(colr).
				MaxLines(1).Ellipsis("…").Tooltip(headline).ContentTransition(morphText)
			return shimmer(t, switching, p)
		}
		if ok && p.pick != "" {
			return ui.Row(c).Margin(top-4, 0, -4, -10).Children(func() {
				box := flagged(c, p, ex, size, func() {
					t := text().Shrink(1).MinWidth(0)
					if p.pick == "block" {
						t.TextColor(p.onAccent)
					}
				}).Padding(4, 10).Shrink(1).MinWidth(0)
				if p.pick == "block" {
					box.Background(p.accent)
				} else {
					box.Draw(func(pt *ui.Painter, r ui.Rect) { bracketBox(pt, r, p.accentLine, true) })
				}
			})
		}
		if ok {
			return flagged(c, p, ex, size, func() { text().Shrink(1).MinWidth(0) }).Margin(top, 0, 0, 0)
		}
		return text().Margin(top, 0, 0, 0)
	})

	say := func(text string, col ui.Color) {
		ui.Text(c, text).FontSize(13.5).TextColor(col)
	}
	ui.Box(c).Margin(top-4, 0, 0, 0).Children(func() {
		switch {
		case switching:
			shimmer(ui.Text(c, i18n.T("正在切换并测速…", "Switching and testing…")).FontSize(13.5).TextColor(p.ink2), true, p)
		case bad:
			say(i18n.T("网页流量没有经过 Bowel", "Web traffic isn't going through Bowel"), p.ink2)
		case !s.Takeover.On: // the headline says it
		case ok:
			ui.Column(c).Gap(4).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).MinWidth(0).Children(func() {
					if cramped && ex.Tested && ex.Delay > 0 {
						ui.Text(c, fmtDelay(ex)).FontSize(13.5).FontWeight(650).FontFeatures("tnum").TextColor(delayColor(p, ex.Delay, ex.Tested)).NoWrap().Shrink(0)
						ui.Text(c, "·").FontSize(13.5).TextColor(p.ink2)
					}
					ui.Text(c, placeName(ex)).FontSize(13.5).TextColor(p.ink2).NoWrap().Shrink(0)
					locTag(c, p, ex.Where.Source)
					lead := "· "
					if ex.Type != "" {
						lead += ex.Type + " · "
					}
					ui.RichText(c, ui.Span{Text: lead + i18n.T("来自 ", "From "), Size: 13.5, Color: p.ink2},
						ui.Span{Text: u.providerName(ex.Provider), Size: 13.5, Weight: 600, Color: p.ink}).
						MaxLines(1).Ellipsis("…").Shrink(1).MinWidth(0).Tooltip(u.providerName(ex.Provider))
				})
				if net := exitNet(ex.Where); net != "" && !noNet {
					ui.Text(c, i18n.T("出口 IP ", "Exit IP ")+net).FontSize(12.5).FontFeatures("tnum").TextColor(p.mute).
						MaxLines(1).Ellipsis("…").Tooltip(net)
				}
				note := fmt.Sprintf(i18n.T("没命中规则的流量从这里出去，约占 %d%%。", "Traffic no rule matches leaves through here, about %d%%."), int(u.route("default").Share*100+.5))
				if s.Mode == "global" {
					note = i18n.T("全局模式下，所有流量都从这里出去。", "In global mode, all traffic leaves through here.")
				}
				if chosen {
					note = fmt.Sprintf(i18n.T("%s 的流量从这里出去，约占 %d%%。", "%s traffic leaves through here, about %d%%."), r.Name, int(r.Share*100+.5))
					if s.Mode == "global" && !r.Locked {
						note = fmt.Sprintf(i18n.T("全局模式下 %s 的流量也走全局的出口，回到规则模式后才从这里出去。", "In global mode %s traffic takes the global exit too; back in rule mode it leaves through here."), r.Name)
					}
				}
				if noNote {
					return
				}
				t := ui.Text(c, note).FontSize(13.5).TextColor(p.ink2)
				if oneNote {
					t.MaxLines(1).Ellipsis("…").Tooltip(note)
				}
			})
		case chosen && r.Direct && s.Mode != "direct":
			say(fmt.Sprintf(i18n.T("%s 的流量不经过节点，约占 %d%%。", "%s traffic uses no node, about %d%%."), r.Name, int(r.Share*100+.5)), p.ink2)
		case chosen && len(s.Nodes) > 0 && s.Mode != "direct":
			say(fmt.Sprintf(i18n.T("%s 现在没有能用的节点：换一个节点，或者改它的节点范围。", "%s has no node it can use now: pick another, or change its range of nodes."), r.Name), p.signal)
		case u.route("default").Direct && s.Mode == "rule" && len(s.Nodes) > 0:
			say(fmt.Sprintf(i18n.T("没命中规则的流量不经过节点，约占 %d%%。命中规则的流量仍走各自的节点。", "Traffic no rule matches uses no node, about %d%%. Traffic rules match still takes its own nodes."), int(u.route("default").Share*100+.5)), p.ink2)
		case s.Mode == "direct":
			say(i18n.T("直连模式：所有流量不经过任何节点，规则暂停。适合排查网络问题。", "Direct mode: no traffic goes through any node and rules are paused. Useful for troubleshooting the network."), p.ink2)
		default:
			say(i18n.T("添加一个提供商（订阅链接、节点链接或配置文件），节点就会出现在这里。现在所有流量都在直接连接。", "Add a provider (a subscription link, node link or config file) and its nodes show up here. For now all traffic connects directly."), p.ink2)
		}
	})
	if cramped {
		return
	}
	ui.Spacer(c).MinHeight(8)
	if ok && s.Takeover.On {
		ui.Row(c).Gap(18).AlignItems(ui.Baseline).Children(func() {
			if !ex.Tested {
				ui.Text(c, i18n.T("还没测速", "Not tested yet")).FontSize(15).FontWeight(500).TextColor(p.mute)
				return
			}
			ui.Row(c).AlignItems(ui.Baseline).Gap(3).Children(func() {
				d, dsize := fmt.Sprint(ex.Delay), map[bool]float32{false: 38, true: 30}[tight]
				if ex.Delay <= 0 {
					d, dsize = failWord(ex.Refused), 26
				}
				if p.timedOut(ex.Delay, ex.Tested) {
					failTag(c, p, d, 20)
					return
				}
				disp(ui.Text(c, d), p).FontSize(dsize).NoWrap().FontWeight(600).LetterSpacing(-1).FontFeatures("tnum").TextColor(delayColor(p, ex.Delay, ex.Tested)).ContentTransition(morphText)
				if ex.Delay > 0 {
					ui.Text(c, "ms").FontSize(14).FontWeight(500).TextColor(p.mute)
				}
			})
			if len(ex.History) > 0 && tight {
				stabilityBars(c, p, ex.History, 5, 16).Tooltip(fmt.Sprintf(i18n.T("最近 %d 次测速", "Last %d tests"), len(ex.History)))
			} else if len(ex.History) > 0 {
				ui.Column(c).Gap(4).Children(func() {
					ui.Text(c, fmt.Sprintf(i18n.T("最近 %d 次测速", "Last %d tests"), len(ex.History))).FontSize(10.5).LetterSpacing(.6).TextColor(p.mute).NoWrap()
					stabilityBars(c, p, ex.History, 5, 20)
				})
			}
		})
	}
	row := ui.Row(c.Key("hero-node-btns")).Gap(10).Margin(top, 0, 0, 0)
	row.Children(func() {
		change := func() { u.home.x, u.home.sub, u.home.query, u.home.region = "hero", "", "", "" }
		switch {
		case ok && s.Takeover.On:
			pill(c, p, i18n.T("换节点", "Change node"), true).OnClick(change)
			g := pill(c, p, i18n.T("自动选最快", "Auto-pick fastest"), false)
			if r.Auto && !p.brackets() {
				g.Border(1.5, p.ink)
			}
			picked(g, p, r.Auto)
			g.OnClick(func() {
				if !r.Auto {
					u.do(func() error { return u.app.selectNode(rid, "") })
				}
			})
			// A locked group never goes direct (exitChoice).
			if s.Mode == "rule" && s.Imported == nil && (!chosen || routes.ChoosesExit(rid) && !r.Locked) {
				pill(c, p, i18n.T("直接连接", "Direct"), false).OnClick(func() { u.setExitDirect(rid, true) })
			}
		case len(s.Nodes) == 0 && s.Mode != "direct":
			pill(c, p, i18n.T("添加提供商", "Add provider"), true).OnClick(func() { u.page = "providers" })
		case r.Direct && s.Mode == "rule" && s.Imported == nil && routes.ChoosesExit(rid):
			pill(c, p, i18n.T("改为走节点", "Use a node"), true).OnClick(func() { u.setExitDirect(rid, false) })
		case chosen && !r.Direct && s.Takeover.On && s.Mode != "direct":
			pill(c, p, i18n.T("换节点", "Change node"), true).OnClick(change)
		}
	})
}

// heroExpanded is 主控 open: the head as on the board, the modes, and
// the nodes of the group it shows, to pick from as in that group's own
// page. One paper from top to bottom: the head is not set apart.
func (u *UI) heroExpanded(c *ui.Context, p *pal, w float32) {
	if onPhone(c) {
		u.heroExpandedPhone(c, p, w)
		return
	}
	h := &u.home
	kickAt = ui.Point{X: 26, Y: 18}
	shut := func() { h.x, h.sub = "", "" }
	// A press on the head where nothing answers puts the cell back.
	head := ui.ButtonBase(c.Key("hero-head")).Column().AlignItems(ui.Stretch).Justify(ui.Start).Shrink(0).Padding(18, 26, 6, 26).
		Cursor(ui.CursorDefault).Role(ui.RoleGroup).OnClick(shut) // its × says how to close, to a screen reader
	head.Children(func() {
		ui.Row(c).AlignItems(ui.Start).Children(func() {
			ui.Column(c).Grow(1).Shrink(1).Basis(0).MinWidth(0).Children(func() {
				u.heroHead(c, p, true, min(w-52-40, 640))
			})
			iconBtn(c.Key("collapse"), p, "×", 18, i18n.T("收起", "Collapse")).Margin(-4, -6, 0, 12).OnClick(shut)
		})
		ui.Column(c).Margin(14, 0, 0, 0).Children(func() {
			kicker(c, p, i18n.T("模式", "Mode"))
			u.modeCards(c, p)
		})
	})
	heroExit = heroExitAt{} // nothing scrolls it away into a bar here
	rid := u.heroRouteOn(c)
	ui.Column(c.Key("hero-nodes")).Grow(1).Basis(0).MinHeight(0).Children(func() {
		h.inHero = true
		u.groupPolicyTab(c, p, u.route(rid), w)
		h.inHero = false
	})
}

// heroExpandedPhone is 主控 opened on a phone: all of it scrolls, the head
// too, with what it takes over under the mode; the desktop's (heroExpanded)
// has those in 接管's own cell.
func (u *UI) heroExpandedPhone(c *ui.Context, p *pal, w float32) {
	h := &u.home
	kickAt = ui.Point{X: 26, Y: 18}
	shut := func() { h.x, h.sub = "", "" }
	// All of it scrolls, the head too, which is where the board had it; a
	// press on the head where nothing answers puts the cell back.
	sc := ui.Scroll(c.Key("hero-scroll")).Grow(1).Basis(0).MinHeight(0)
	st := ui.Local(sc, "scroll", func() ui.ScrollState { return ui.ScrollState{} })
	sc.TrackScroll(st).Children(func() {
		was := shareScroll
		shareScroll = st // the shared pieces in it go as far as it scrolls
		defer func() { shareScroll = was }()
		head := ui.ButtonBase(c.Key("hero-head")).Column().AlignItems(ui.Stretch).Padding(18, 26, 14, 26).Background(p.paper).
			BorderWidth(0, 0, 1, 0).BorderColor(p.hair).Cursor(ui.CursorDefault).Role(ui.RoleGroup).OnClick(shut) // its × says how to close, to a screen reader
		head.Children(func() {
			ui.Row(c).AlignItems(ui.Start).Children(func() {
				ui.Column(c).Grow(1).Shrink(1).Basis(0).MinWidth(0).Children(func() {
					u.heroHead(c, p, true, min(w-52-40, 640))
				})
				iconBtn(c.Key("collapse"), p, "×", 18, i18n.T("收起", "Collapse")).Margin(-4, -6, 0, 12).OnClick(shut)
			})
		})
		ui.Column(c).Padding(16, 26, 18, 26).AlignItems(ui.Stretch).Children(func() {
			kicker(c, p, i18n.T("模式", "Mode"))
			u.modeCards(c, p)
			ui.Box(c).Height(22)
			kicker(c, p, i18n.T("接管范围", "What it takes over"))
			// A phone has no system proxy to set: taking over is its VPN,
			// and TUN is how that VPN carries the traffic.
			u.phoneVPNSection(c, p)
			ui.Box(c).Height(14)
			u.tunCard(c, p)
			u.toolsSection(c, p)
			u.sourcesSection(c, p)
		})
	})
	u.heroBar(c, p, st.Y, u.heroExitMorph(sc, st.Y), shut)
}

// heroExitAt is the expanded head's exit as last built, and its type size.
type heroExitAt struct {
	el   ui.Element
	size float32
}

var heroExit heroExitAt

// heroBarText is the size of the exit in the bar the head collapses to.
const heroBarText = 16

// heroMorph is the head's exit on its way into the bar: k from 0, where
// the head shows it, to 1, where the bar does; the exit's place in the
// cell then, its height and its type size.
type heroMorph struct {
	k       float32
	x, y, h float32
	size    float32
	ok      bool
}

// heroMorphSpan is how far the head scrolls while its exit goes into the
// bar.
const heroMorphSpan = 56

// heroExitMorph measures the head's exit for the bar, which draws it on
// its way, and hides the head's own while it does.
func (u *UI) heroExitMorph(sc ui.Element, y float32) heroMorph {
	at := heroExit
	heroExit = heroExitAt{}
	if at.el == (ui.Element{}) || at.size <= 0 {
		return heroMorph{}
	}
	b, v := at.el.LayoutBounds(), sc.LayoutBounds()
	if b.H <= 0 {
		return heroMorph{}
	}
	m := heroMorph{k: min(max(y/heroMorphSpan, 0), 1), x: b.X - v.X, y: b.Y - v.Y, h: b.H, size: at.size, ok: true}
	if m.k > 0 {
		at.el.Opacity(0) // the bar's copy shows it
	}
	return m
}

// heroBar is the head collapsed: as the head scrolls away, a bar along the
// top with the exit, the mode, the switch and ×. The exit comes from the
// head, shrinking to the bar's size and going to its place, and the rest
// comes in with it, with the scrolling, not on a timer, so it follows the
// hand.
func (u *UI) heroBar(c *ui.Context, p *pal, y float32, m heroMorph, shut func()) {
	k := m.k
	if !m.ok {
		const from, span = 24, 56 // no exit measured: by the scroll alone
		k = min(max((y-from)/span, 0), 1)
	}
	if k <= 0 {
		return
	}
	rid := u.heroRouteOn(c)
	headline, ex, ok, bad := u.heroHeadline(rid)
	col := p.ink
	switch {
	case bad:
		col = p.signal
	case !u.snap.Takeover.On:
		col = p.mute
	}
	ui.Box(c.Key("hero-bar-paper")).Absolute().Left(0).Top(0).Right(0).Height(50).Background(p.paper).
		BorderWidth(0, 0, 1, 0).BorderColor(p.hair).Opacity(min(1, k*2.5)).IgnoreInput(true)
	exit := func(size float32) ui.Element {
		text := func() ui.Element {
			return disp(ui.Text(c, headline), p).FontSize(size).FontWeight(700).LetterSpacing(-.8 * size / heroBig).TextColor(col).SingleLine().Shrink(1).MinWidth(0).Tooltip(headline)
		}
		if ok {
			return flagged(c, p, ex, size, func() { text() }).Shrink(1).MinWidth(0)
		}
		return text()
	}
	// The paper is whole early, so what scrolls under it doesn't show
	// through; the bar's own controls come once the exit is nearly there.
	rest := k
	if m.ok {
		rest = max(0, (k-.8)/.2)
	}
	bar := ui.Row(c.Key("hero-bar")).Absolute().Left(0).Top(0).Right(0).Height(50).Padding(0, 20, 0, 26).Gap(12).AlignItems(ui.Center).Opacity(rest)
	if k < 1 {
		bar.IgnoreInput(true)
	}
	bar.Children(func() {
		if m.ok {
			// Its room, kept while the copy below is on its way.
			ui.Box(c.Key("exit-room")).Width(u.home.heroBarExitW).Height(1).Shrink(1)
		} else {
			exit(heroBarText)
		}
		ui.Text(c, modeWord(u.snap.Mode)).FontSize(12).TextColor(p.mute).NoWrap().Shrink(0)
		ui.Spacer(c)
		on := u.snap.Takeover.On
		if toggle(c.Key("bar-master"), p, &on).Label(i18n.T("接管", "Take over")).Disabled(u.pending("takeover")).Shrink(0).Changed() && u.app != nil {
			u.do(func() error { return u.app.setTakeover(on) })
		}
		iconBtn(c.Key("bar-collapse"), p, "×", 18, i18n.T("收起", "Collapse")).Margin(0, -6, 0, 0).OnClick(shut)
	})
	if !m.ok {
		return
	}
	// The exit, at the head's size, scaled down to the bar's on the way.
	q := 1 + (float32(heroBarText)/m.size-1)*k
	lerp := func(a, b float32) float32 { return a + (b-a)*k }
	x, top := lerp(m.x, 26), lerp(m.y, (50-m.h*float32(heroBarText)/m.size)/2) // m.y is where the scroll has it
	e := ui.Row(c.Key("hero-bar-exit")).Absolute().Left(x).Top(top).AlignItems(ui.Center).MaxWidth(max(0, u.home.winW*.5)).
		TransformOrigin(0, 0).Scale(q, q).IgnoreInput(k < 1).Children(func() { exit(m.size) })
	if w := e.LayoutBounds().W * float32(heroBarText) / m.size; w > 0 {
		u.home.heroBarExitW = w
	}
}

// modeCards are the three modes as cards side by side, one of them picked.
func (u *UI) modeCards(c *ui.Context, p *pal) {
	s := u.snap
	// A phone has no room for three side by side: one under the other.
	phone := onPhone(c)
	var cards ui.Element
	if phone {
		cards = ui.Column(c.Key("mode-cards"))
	} else {
		cards = ui.Row(c.Key("mode-cards"))
	}
	cards.Gap(10).Margin(10, 0, 0, 0).AlignItems(ui.Stretch).Children(func() {
		for _, m := range [][3]string{
			{"rule", i18n.T("规则", "Rule"), i18n.T("按规则把流量分到不同路由。日常就用这个。", "Sends traffic to routes by rule. Use this day to day.")},
			{"global", i18n.T("全局", "Global"), i18n.T("所有流量都走节点，规则暂停。临时需要时用。", "All traffic goes through a node and rules are paused. For when you need it briefly.")},
			{"direct", i18n.T("直连", "Direct"), i18n.T("所有流量直接连接，不经过任何节点。排查网络问题时用。", "All traffic connects directly, through no node. For troubleshooting the network.")},
		} {
			id := m[0]
			on := s.Mode == id
			b := ui.ButtonBase(c.Key(id)).Column().AlignItems(ui.Stretch).Gap(6).Padding(12, 14).MinWidth(0).Radius(p.r(10)).Border(1, p.hair).
				Label(m[1])
			if !phone {
				b.Grow(1).Shrink(1).Basis(0)
			}
			b.OnClick(func() {
				if !on {
					u.do(func() error { return u.app.setMode(id) })
				}
			})
			if on {
				b.Border(1.5, p.ink).Background(p.card)
			} else if b.Hovered() {
				b.Background(p.hover)
			}
			b.Transition(ui.ElementTransition{Colors: true, Duration: 150 * time.Millisecond})
			b.Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					col := p.mute
					if on {
						col = p.ink
					}
					u.modeIcon(c, id, 17, col)
					u.share(c, modeWordMatch{id}, "mode:"+id, func(c *ui.Context) ui.Element {
						return shimmer(disp(ui.Text(c, m[1]), p).FontSize(17).FontWeight(700).TextColor(p.ink).NoWrap(), on && u.pending("mode"), p)
					})
					if on {
						ui.Text(c, i18n.T("当前", "Current")).FontSize(11).TextColor(p.mute)
					}
				})
				ui.Text(c, m[2]).FontSize(12).TextColor(p.mute)
			})
		}
	})
}

// phoneVPNSection is what taking over is on a phone: the system's VPN,
// which every app's traffic goes through, and whether it is up.
func (u *UI) phoneVPNSection(c *ui.Context, p *pal) {
	on := u.snap.Takeover.On
	ui.Column(c.Key("vpn")).Gap(4).Padding(14, 0).BorderWidth(0, 0, 1, 0).BorderColor(p.hair2).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Baseline).Children(func() {
			disp(ui.Text(c, "VPN"), p).FontSize(18).FontWeight(700).TextColor(p.ink)
			word, col := i18n.T("未连接", "Not connected"), p.mute
			if on {
				word, col = i18n.T("已连接", "Connected"), p.good
			}
			shimmer(ui.Text(c, word).FontSize(13).FontWeight(600).TextColor(col), u.pending("takeover"), p)
		})
		ui.Text(c, i18n.T("接管时，Bowel 建立一条 VPN，所有应用的流量都经过它分流；第一次接管时，安卓会问是否允许 Bowel 建立 VPN 连接。",
			"Taking over, Bowel sets up a VPN that every app's traffic goes through and is routed by; the first time, Android asks whether to let Bowel set up a VPN connection.")).
			FontSize(12.5).LineHeight(1.45).TextColor(p.mute)
	})
}
