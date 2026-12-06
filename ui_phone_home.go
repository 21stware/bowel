package main

// 主控, the home tab at a phone's width: the desktop's board (ui_home.go),
// its cells one under another — the map, 分组策略, 谁在用 and 刚刚 side by
// side, the controls at the bottom by the thumb. A press on a cell grows it
// in place as the desktop's do: the board's tracks change, the others are
// squeezed into strips that say what they hold and open in their turn, the
// views cross over each at its final size, and the pieces they share (the
// cells' titles, the exit's name, an app's) fly between them; it is the
// desktop's u.cell that draws them. In 分组策略 open, a group shows under
// the strip of groups, in place of the list: no page is pushed.

import (
	"cmp"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
)

func init() {
	// A group's page, pushed from the board or from 分组策略 open: the
	// settings' detail of it (ui_phone_routes.go), its policy and rules.
	phonePage("/home/group/{id}", func(u *UI, c *ui.Context, p *pal, r *ui.Route) {
		id, err := url.PathUnescape(r.Param("id"))
		if err != nil {
			id = r.Param("id")
		}
		r.Title(u.routesPhoneTitle(id))
		if u.phoneShown(r) && u.home.sub != id {
			u.openGroup(id) // once, as the group changes
		}
		ui.Column(c.Key("group:" + id)).Grow(1).Basis(0).MinHeight(0).Children(func() { u.routesPhoneDetail(c, p, id) })
	})
}

// phoneOpenCell opens a board cell in place; for the routes cell with
// sub, on group sub, as the desktop's openHeroGroup opens its cell.
func (u *UI) phoneOpenCell(id, sub string) {
	u.phoneExpand(id)
	if id == "routes" && sub != "" {
		u.openGroup(sub)
		u.phone.groupDirect = true
	}
}

// phoneExpand opens cell id on the board, as a press on it does.
func (u *UI) phoneExpand(id string) {
	h := &u.home
	h.x, h.sub, h.query, h.region = id, "", "", ""
	u.phone.row, u.phone.dragging, u.phone.groupDirect = "", false, false
	u.phoneSyncCell()
}

// phoneFold puts the open cell back in its place.
func (u *UI) phoneFold() {
	u.home.x, u.home.sub = "", ""
	u.phone.row, u.phone.dragging = "", false
	u.phoneSyncCell()
}

// phoneSyncCell notes the cell open, which home.x says: the desktop's
// views, its × among them, open and fold it there.
func (u *UI) phoneSyncCell() {
	u.phone.open, u.phone.want = u.home.x, u.home.x != ""
}

// phoneGroupInPlace takes a push of a group's page from 分组策略 open on
// the home as showing it there, under the strip of groups; it reports
// whether it did.
func (u *UI) phoneGroupInPlace(path string) bool {
	id, ok := strings.CutPrefix(path, "/home/group/")
	if !ok || !u.phone.shown || u.page != "home" || u.home.x != "routes" || u.phoneRouter().CanGoBack() {
		return false
	}
	if rid, err := url.PathUnescape(id); err == nil {
		id = rid
	}
	u.openGroup(id)
	return true
}

// phoneCellIDs are the board's cells, top to bottom.
var phoneCellIDs = []string{"map", "routes", "apps", "events", "hero"}

func phoneCellName(id string) string {
	switch id {
	case "map":
		return i18n.T("地图与流量", "Map & traffic")
	case "routes":
		return i18n.T("分组策略", "Route groups")
	case "apps":
		return i18n.T("谁在用", "Who's using it")
	case "events":
		return i18n.T("刚刚", "Just now")
	}
	return i18n.T("模式与接管", "Mode & takeover")
}

// phoneHeroH is the controls' cell: the group, the exit, the mode, and
// the switches of the takeover and of TUN.
const phoneHeroH = 244

// A cell's head on the board (its kicker), and a group's line in 分组策略:
// the board is laid out by them, so that each cell is as tall as what it
// shows and no band of nothing is left under a list.
const (
	phoneHeadH  = 40
	phoneGroupH = 38
	// phoneMapMin is the least the map gives way to the groups.
	phoneMapMin = 120
)

// phoneRoutesH is 分组策略's height on the board for n groups, with the
// room left for the map and it: its head, as many lines as fit with the
// map at least mapMin tall, and a margin under the last.
func phoneRoutesH(n int, room float32) float32 {
	fit := int((room - phoneMapMin - phoneHeadH - space2) / phoneGroupH)
	n = max(1, min(n, fit))
	return phoneHeadH + float32(n)*phoneGroupH + space2
}

// phoneStripH is a squeezed cell's height: a line, as the desktop's strips.
const phoneStripH = 52

// phoneBoard places the cells on a board w×h, 1 DIP between them. With
// none open: the controls at the bottom as tall as they need, 谁在用 and
// 刚刚 side by side over them, and the map and the groups sharing the rest.
// With open open: it takes what the others leave, squeezed into strips in
// their order, 谁在用 and 刚刚 still side by side unless one is open.
func phoneBoard(w, h float32, open string) map[string]ui.Rect {
	return phoneBoardN(w, h, open, 6)
}

// phoneBoardN is phoneBoard with groups lines in 分组策略.
func phoneBoardN(w, h float32, open string, groups int) map[string]ui.Rect {
	const gap = 1
	out := map[string]ui.Rect{}
	half := (w - gap) / 2
	if open == "" {
		heroH, pairH := float32(phoneHeroH), float32(100)
		rest := h - heroH - pairH - 3*gap
		mapH := max(phoneMapMin, rest-phoneRoutesH(groups, rest))
		y := float32(0)
		out["map"] = ui.Rect{W: w, H: mapH}
		y += mapH + gap
		out["routes"] = ui.Rect{Y: y, W: w, H: max(0, rest-mapH)}
		y += rest - mapH + gap
		out["apps"] = ui.Rect{Y: y, W: half, H: pairH}
		out["events"] = ui.Rect{X: half + gap, Y: y, W: w - half - gap, H: pairH}
		y += pairH + gap
		out["hero"] = ui.Rect{Y: y, W: w, H: h - y}
		return out
	}
	rows := [][]string{{"map"}, {"routes"}, {"apps", "events"}, {"hero"}}
	if open == "apps" || open == "events" {
		rows = [][]string{{"map"}, {"routes"}, {"apps"}, {"events"}, {"hero"}}
	}
	big := h - float32(len(rows)-1)*(phoneStripH+gap)
	y := float32(0)
	for _, r := range rows {
		rh := float32(phoneStripH)
		if slices.Contains(r, open) {
			rh = big
		}
		if len(r) == 2 {
			out[r[0]] = ui.Rect{Y: y, W: half, H: rh}
			out[r[1]] = ui.Rect{X: half + gap, Y: y, W: w - half - gap, H: rh}
		} else {
			out[r[0]] = ui.Rect{Y: y, W: w, H: rh}
		}
		y += rh + gap
	}
	return out
}

// homePhone is the home tab: the board, its cells drawn by the desktop's
// u.cell at the phone's places, the sheets of the state and of the group
// over it.
func (u *UI) homePhone(c *ui.Context, p *pal) {
	h := &u.home
	u.phoneSyncCell()
	sc := ui.Scroll(c.Key("home-phone")).Grow(1).Basis(0).MinHeight(0)
	view := sc.LayoutBounds()
	w, wh := c.Size()
	if view.W > 0 {
		w = view.W
	}
	bh := view.H
	if bh <= 0 {
		bh = wh - phoneTabBarH
	}
	// Short (the keyboard up, a small screen), it scrolls rather than
	// squeezing the cells.
	bh = max(bh, 540)
	// As the desktop's board (homePage): turned back on their way, the
	// boxes keep their speed; the shared pieces' copies start each frame.
	if now := c.Now(); h.x != h.boardX {
		h.boardTurn = !h.boardAt.IsZero() && now.Sub(h.boardAt) < motion.Duration
		h.boardX, h.boardAt = h.x, now
	}
	h.boxAnim = &motion
	if h.boardTurn {
		h.boxAnim = &turnBack
	}
	groups := len(u.phoneGroupsShown())
	if u.devNetsShown() {
		groups++
	}
	final := phoneBoardN(w, bh, h.x, groups)
	normal := phoneBoardN(w, bh, "", groups)
	u.phone.cells = normal
	h.frame++
	h.placed = 0
	for k, r := range h.copies {
		if r.frame < h.frame-1 {
			delete(h.copies, k)
		}
	}
	sc.Children(func() {
		board := ui.Box(c.Key("phone-board")).Width(w).Height(bh).Shrink(0).Background(p.hair2).BorderWidth(1, 0, 0, 0).BorderColor(p.hair2)
		u.phone.board = board.LayoutBounds()
		board.Children(func() {
			for _, id := range phoneCellIDs {
				u.cell(c, p, cell{id: id}, final[id], normal[id])
			}
		})
	})
	u.phoneStateSheet(c, p)
	u.phoneHeroSheet(c, p)
	u.phoneModeSheet(c, p)
}

// phoneCellNormal is what cell id shows on the board, at r's size.
func (u *UI) phoneCellNormal(c *ui.Context, p *pal, id string, r ui.Rect) {
	switch id {
	case "map":
		u.mapCell(c, p, "normal", ui.Rect{W: r.W, H: r.H})
	case "routes":
		u.phoneRoutesNormal(c, p, r)
	case "apps":
		u.phoneAppsNormal(c, p)
	case "events":
		u.phoneEventsNormal(c, p)
	default:
		u.phoneHeroNormal(c, p)
	}
}

// phoneSpeedTrace, if set, sees where the map strip's speed was laid out.
var phoneSpeedTrace func(r ui.Rect)

// phoneMapSpeed is how fast traffic comes in now, on the phone's map strip
// (a phone has no 流量 cell): ↓ and the rate, small, on a patch of the
// map's ground, in the corner of the w×h strip that covers least of avoid
// (you, the exits and their likely names, in the strip's DIPs). Top left
// wins a tie. It is the same piece as the speed of the open map
// (speedDetail), so it travels as the map opens. It returns where it was
// last laid out, for the names on the map to keep off.
func (u *UI) phoneMapSpeed(c *ui.Context, p *pal, w, h float32, ground ui.Color, avoid []ui.Rect) ui.Rect {
	const mx, my = 12, 8
	// About "↓ 12.3 MB/s" at 12 DIPs, with its patch.
	sw, sh := float32(96), float32(20)
	type corner struct{ right, bottom bool }
	best, least := corner{}, float32(-1)
	for _, k := range []corner{{}, {right: true}, {bottom: true}, {true, true}} {
		at := ui.Rect{X: mx, Y: my, W: sw, H: sh}
		if k.right {
			at.X = w - mx - sw
		}
		if k.bottom {
			at.Y = h - my - sh
		}
		cost := float32(0)
		for _, a := range avoid {
			cost += overlap(at, a)
		}
		if least < 0 || cost < least-1 {
			best, least = k, cost
		}
	}
	box := ui.Box(c.Key("map-speed")).Absolute().Padding(1, 4).Radius(p.r(3)).Background(ground.Alpha(.86)).IgnoreInput(true)
	if best.right {
		box.Right(mx)
	} else {
		box.Left(mx)
	}
	if best.bottom {
		box.Bottom(my)
	} else {
		box.Top(my)
	}
	box.Children(func() {
		u.share(c, speedMatch{}, "speed", func(c *ui.Context) ui.Element {
			return ui.Text(c, "↓ "+fmtRate(u.tick.Down)).FontSize(12).FontWeight(600).FontFeatures("tnum").TextColor(p.ink).NoWrap()
		})
	})
	r := box.LayoutBounds()
	if phoneSpeedTrace != nil {
		phoneSpeedTrace(r)
	}
	return r
}

// phoneCellHead is a cell's label on the board, as the desktop's kicker,
// and what is beside it.
func phoneCellHead(c *ui.Context, p *pal, label string, beside func()) {
	// The title is the cell's, which glides between its views (cellKicker).
	kickAt = ui.Point{X: phoneX, Y: 14}
	ui.Row(c).Height(phoneHeadH).Padding(14, phoneX, 0, phoneX).Gap(space2).AlignItems(ui.Start).Children(func() {
		cellKicker(c, p, "", label).Shrink(0)
		if beside != nil {
			beside()
		}
	})
}

// phoneRoutesNormal is 分组策略 on the board: as many groups as fit, one
// line each, and how many there are.
func (u *UI) phoneRoutesNormal(c *ui.Context, p *pal, r ui.Rect) {
	shown := u.phoneGroupsShown()
	dev := u.devNetsShown()
	n := len(shown)
	if dev {
		n++
	}
	ui.Column(c).Fill().Children(func() {
		phoneCellHead(c, p, i18n.T("分组策略", "Route groups"), func() {
			ui.Text(c, fmt.Sprintf(i18n.T("%d 组", "%d groups"), n)).FontSize(12).TextColor(p.faint)
		})
		fit := int((r.H - phoneHeadH) / phoneGroupH)
		i := 0
		if dev && fit > 0 {
			word := i18n.T("直接连接", "Direct")
			if ts := u.snap.Dev.Env.Tailscale; ts.Installed {
				word = "Tailscale " + meshWord(u.shownSettings(), ts)
			}
			phoneGroupLine(c.Key("devnets"), p, p.faint, i18n.T("开发者网络", "Developer networks"), func() {
				ui.Text(c, word).FontSize(13).TextColor(p.mute).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0)
			})
			i++
		}
		for _, rv := range shown {
			if i >= fit {
				break
			}
			i++
			rv := rv
			line := phoneGroupLine(c.Key("g:"+rv.ID), p, p.routeColor(rv.ID), rv.Name, func() { u.phoneGroupExit(c, p, rv, true) })
			if !u.inMode(rv.ID) {
				line.Opacity(.4)
			}
		}
	})
}

// phoneGroupLine is a group on the board: its color, its name, and after
// them its exit (trail).
func phoneGroupLine(c *ui.Context, p *pal, col ui.Color, name string, trail func()) ui.Element {
	return ui.Row(c).Height(phoneGroupH).Padding(0, phoneX).Gap(space3).AlignItems(ui.Center).Children(func() {
		swatch(c, col, 10)
		ui.Text(c, name).FontSize(15).FontWeight(600).TextColor(p.ink).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0).MaxWidth(170)
		ui.Row(c).Grow(1).Basis(0).MinWidth(0).Gap(space2).Justify(ui.End).AlignItems(ui.Center).Children(trail)
	})
}

// phoneAppsNormal is 谁在用 on the board: how many connections, and the
// app with the most.
func (u *UI) phoneAppsNormal(c *ui.Context, p *pal) {
	t := u.tick
	ui.Column(c).Fill().Children(func() {
		phoneCellHead(c, p, i18n.T("谁在用", "Who's using it"), nil)
		ui.Column(c).Padding(0, phoneX).Gap(space1).Children(func() {
			ui.RichText(c, ui.Span{Text: fmt.Sprint(t.Active), Size: 24, Weight: 700, Color: p.ink},
				ui.Span{Text: i18n.T(" 个连接", " connections"), Size: 13, Color: p.mute}).FontFeatures("tnum").NoWrap().LineHeight(1)
			sub := i18n.T("现在没人在用", "Nobody right now")
			if len(t.Apps) > 0 {
				sub = t.Apps[0].App + " · " + fmtRate(t.Apps[0].Down)
			}
			ui.Text(c, sub).FontSize(13).TextColor(p.mute).SingleLine().Ellipsis("…")
		})
	})
}

// phoneEventsNormal is 刚刚 on the board: the last two things.
func (u *UI) phoneEventsNormal(c *ui.Context, p *pal) {
	evs := u.events()
	ui.Column(c).Fill().Children(func() {
		phoneCellHead(c, p, i18n.T("刚刚", "Just now"), nil)
		ui.Column(c).Padding(0, phoneX).Gap(space1).Children(func() {
			if len(evs) == 0 {
				ui.Text(c, i18n.T("没有经过 Bowel 的流量", "No traffic through Bowel")).FontSize(13).TextColor(p.mute).MaxLines(2)
				return
			}
			for i, ev := range evs {
				if i >= 2 {
					break
				}
				col := p.ink2
				if ev.Failed {
					col = p.signal
				}
				// No time on a half-width cell: the host is what's read,
				// and with the time before it it was cut to a dozen
				// letters. The open cell has the times.
				ui.Text(c.Key(i), ev.Text).FontSize(13).TextColor(col).SingleLine().Ellipsis("…").Tooltip(ev.Time.Format("15:04:05") + " " + ev.Text)
			}
		})
	})
}

// phoneHeroNormal is the controls on the board, by the thumb: the group
// whose exit it shows, the exit and its delay, the mode, and the switch.
func (u *UI) phoneHeroNormal(c *ui.Context, p *pal) {
	rid := u.phoneHeroRoute()
	headline, ex, ok, bad := u.heroHeadline(rid)
	ui.Column(c).Fill().Children(func() {
		ui.Column(c).Padding(0, phoneX, space2, phoneX).Children(func() {
			// Whose exit, and on its right what is wrong and the mode: the
			// exit below is the cell's one big thing.
			ui.Row(c).Gap(space2).AlignItems(ui.Center).Children(func() {
				u.phoneHeroGroup(c, p, rid)
				ui.Spacer(c)
				u.phoneIssueChip(c, p)
				u.phoneModeChip(c, p)
			})
			// The exit: its name, large, its delay under it, and on its
			// right 换节点, the one press that changes the node.
			ui.Row(c).MinHeight(76).Padding(space1, 0, space2, 0).Gap(space3).AlignItems(ui.Center).Children(func() {
				col := p.ink
				if bad {
					col = p.signal
				} else if !ok {
					col = p.ink2
				}
				ui.Column(c).Grow(1).Shrink(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
					// The exit's name is the one the strip and the open
					// controls show: it flies between them (share).
					u.share(c, exitMatch{"default"}, "exit", func(c *ui.Context) ui.Element {
						text := func() {
							shimmer(disp(ui.Text(c, headline), p).FontSize(phoneExitSize).FontWeight(700).LetterSpacing(-.5).TextColor(col).SingleLine().Ellipsis("…").Grow(1).Shrink(1).Basis(0).MinWidth(0), u.pending("node:"+rid), p)
						}
						if ok {
							return flagged(c, p, ex, phoneExitSize, text)
						}
						return ui.Row(c).Children(text)
					}).Shrink(1).MinWidth(0)
					if ok && ex.Tested {
						if p.timedOut(ex.Delay, ex.Tested) {
							failTag(c, p, fmtDelay(ex), 14).AlignSelf(ui.Start)
						} else {
							ui.RichText(c, ui.Span{Text: fmt.Sprint(ex.Delay), Size: 17, Weight: 700, Color: delayColor(p, ex.Delay, ex.Tested)},
								ui.Span{Text: " ms", Size: 13, Color: p.mute}).FontFeatures("tnum").NoWrap()
						}
					}
				})
				u.phoneSwapIcon(c, p, rid)
			})
		})
		u.phoneMasterRow(c, p)
		u.phoneWayRow(c, p)
	})
}

// phoneExitSize is the exit's name on the phone's controls: the cell's
// one big thing.
const phoneExitSize = 32

// phoneModeChip is the mode, on the controls' first line: a press opens
// the three with what each does (phoneModeSheet). The mode is changed
// seldom, so it takes a word rather than a row of its own.
func (u *UI) phoneModeChip(c *ui.Context, p *pal) {
	m := u.snap.Mode
	word := panelModeWord(m)
	k := ui.ButtonBase(c.Key("mode-chip")).Row().Padding(0, 12).Gap(6).AlignItems(ui.Center).Shrink(0).
		Label(i18n.T("模式", "Mode") + " · " + word).OnClick(func() { u.phone.modePick = true })
	fill := p.hair2
	if k.Pressed() {
		fill = p.hair
	}
	touchFace(k, ctlM, fill, ui.Color{}, 0, p.r(ctlM/2))
	k.Children(func() {
		shimmer(p.word(c, word).FontSize(13).FontWeight(600).TextColor(p.ink).NoWrap(), u.pending("mode"), p)
		chevron(c, p.mute, false)
	})
}

// phoneModeSheet chooses the mode: rule, global, direct, each with what
// it does.
func (u *UI) phoneModeSheet(c *ui.Context, p *pal) {
	var opts []phoneOpt
	for _, m := range []string{"rule", "global", "direct"} {
		opts = append(opts, phoneOpt{ID: m, Label: panelModeWord(m), Sub: u.modeNoteNow(m)})
	}
	phonePick(c, p, &u.phone.modePick, i18n.T("模式", "Mode"), opts, u.snap.Mode, func(m string) {
		if m != u.snap.Mode && u.app != nil {
			u.do(func() error { return u.app.setMode(m) })
		}
	})
}

// phoneHeroRoute is the group whose exit the phone's controls show and
// change. In the global mode every flow leaves by 其他流量's exit (the
// core's GLOBAL is that group), so it is that one, whatever was chosen;
// otherwise the one chosen, 其他流量 unless another was.
func (u *UI) phoneHeroRoute() string {
	if u.snap.Mode == "global" {
		return routes.Default
	}
	return u.heroRoute()
}

// phoneExit is the node group rid leaves by, taken over or not: what a
// phone's controls show while off, as they would be on.
func (u *UI) phoneExit(rid string) (NodeView, bool) {
	r := u.route(rid)
	if r.Direct || u.snap.Mode == "direct" && !r.Locked {
		return NodeView{}, false
	}
	n, ok := u.node(r.Node)
	if !ok {
		return NodeView{}, false
	}
	u.see(n.Name, r.Main.URL)
	return n.On(rid), true
}

// phoneHeroPicks is whether the group the controls show may be changed:
// in the rule mode only, and only with more than one to choose from.
func (u *UI) phoneHeroPicks() bool {
	return u.snap.Mode == "rule" && len(u.heroChoices()) > 1
}

// phoneHeroGroup is the line over the exit: whose exit it is, which a
// press changes; in the global mode it says that all traffic leaves here
// and can't be changed.
func (u *UI) phoneHeroGroup(c *ui.Context, p *pal, rid string) {
	picks := u.phoneHeroPicks()
	label := u.heroLabel(rid)
	switch u.snap.Mode {
	case "global":
		label = i18n.T("全局模式 · 所有流量走这里", "Global mode · all traffic leaves here")
	case "direct":
		label = i18n.T("直连模式 · 所有流量不经过节点", "Direct mode · no traffic goes by a node")
	}
	// Its label is a kicker, as the other cells' heads, on the same line
	// from the top (phoneCellHead).
	head := ui.ButtonBase(c.Key("hero-route")).Row().Gap(6).MinHeight(phoneHeadH).AlignItems(ui.Center).AlignSelf(ui.Start).
		Padding(0, space2).Margin(0, -space2).Radius(p.r(8)).Label(label).Shrink(1).MinWidth(0)
	if picks {
		head.Label(label + " · " + i18n.T("换一个路由组显示", "Show another route group")).OnClick(func() { u.phone.heroPick = true })
		if head.Pressed() {
			head.Background(p.hair2)
		}
	}
	head.Children(func() {
		kicker(c, p, label).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0)
		if picks {
			chevron(c, p.mute, false)
		}
	})
}

// phoneSwapButton changes the exit of the group shown: none in the direct
// mode, where no exit is used; for a group other than 其他流量 it names
// the group, so that it isn't taken for the one most traffic uses.
func (u *UI) phoneSwapButton(c *ui.Context, p *pal, rid string) {
	swap, label, name := u.phoneSwap(rid)
	if !swap {
		return
	}
	phoneBtnSmall(c.Key("pick-node"), p, label).Label(fmt.Sprintf(i18n.T("换「%s」的节点", "Change %s's node"), name)).
		OnClick(func() { u.phoneOpenCell("routes", rid) })
}

// phoneSwapIcon is 换节点 by the exit on the controls: a round button with
// the swap mark, which leaves the name its line in any language; its
// label says what it does.
func (u *UI) phoneSwapIcon(c *ui.Context, p *pal, rid string) {
	swap, _, name := u.phoneSwap(rid)
	if !swap {
		return
	}
	b := ui.ButtonBase(c.Key("pick-node")).Size(phoneTap, phoneTap).Shrink(0).Radius(p.r(phoneTap/2)).Border(1, p.hair).
		AlignItems(ui.Center).Justify(ui.Center).Label(fmt.Sprintf(i18n.T("换「%s」的节点", "Change %s's node"), name)).
		OnClick(func() { u.phoneOpenCell("routes", rid) })
	if b.Pressed() {
		b.Background(p.hair2)
	}
	b.Children(func() {
		adorn(c, p, "round-button", p.r(phoneTap/2))
		ui.Icon(c, phoneSwapMark).Size(20, 20).TextColor(p.ink).AccessHidden(true)
	})
}

// phoneSwapMark is two arrows going opposite ways: one exit for another.
var phoneSwapMark = icon(`<path d="M7 4 3 8l4 4"/><path d="M3 8h13"/><path d="m17 20 4-4-4-4"/><path d="M21 16H8"/>`)

// phoneSwap is whether the exit of group rid may be changed from the
// controls, the words that say so, and the group's name.
func (u *UI) phoneSwap(rid string) (bool, string, string) {
	if u.snap.Mode == "direct" {
		return false, "", ""
	}
	r := u.route(rid)
	if r.Direct && (!routes.ChoosesExit(rid) || u.snap.Imported != nil) {
		return false, "", ""
	}
	label := i18n.T("换节点", "Change node")
	if rid != routes.Default {
		label = fmt.Sprintf(i18n.T("换「%s」", "Change %s"), r.Name)
		if n := len([]rune(r.Name)); n > 5 {
			label = i18n.T("换此组节点", "Change its node")
		}
	}
	return true, label, r.Name
}

// phoneMasterRow is the switch that takes over, a row of its own: the whole
// row turns it.
func (u *UI) phoneMasterRow(c *ui.Context, p *pal) {
	s := u.snap
	on := s.Takeover.On
	busy := u.pending("takeover")
	label := i18n.T("接管", "Take over")
	row := phoneRow(c.Key("takeover-row"), p).Label(label).Role(ui.RoleSwitch).Checked(on)
	if !busy {
		row.OnClick(func() {
			if u.app != nil {
				next := !on
				u.do(func() error { return u.app.setTakeover(next) })
			}
		})
	}
	row.Children(func() {
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
			ui.Row(c).Gap(space2).AlignItems(ui.Center).Children(func() {
				p.word(c, label).FontSize(16).FontWeight(600).TextColor(p.ink)
				word, dot, col, moving := u.phoneTakeoverState(p)
				ui.Box(c).Size(8, 8).Radius(p.r(4)).Background(dot).Shrink(0)
				shimmer(ui.Text(c, word).FontSize(13).FontWeight(600).TextColor(col).NoWrap(), moving, p)
			})
			sub := i18n.T("所有应用直接上网", "Apps go online directly")
			if on {
				sub = i18n.T("流量经过 Bowel 分流", "Traffic goes through Bowel")
			}
			shimmer(ui.Text(c, sub).FontSize(13).TextColor(p.mute), busy, p)
		})
		if toggle(c.Key("master"), p, &on).Label(label).Disabled(busy).Shrink(0).Changed() && u.app != nil {
			u.do(func() error { return u.app.setTakeover(on) })
		}
	})
}

// phoneWayRow is how 接管 takes over, under its switch, as on the
// desktop's board (wayLine): one switch, and the way under it. On Android
// the way is always TUN, the VPN (setTakeover, setSystemProxy): it says so
// and how TUN stands, with no switch of its own beside 接管's, which did
// the same thing. In a phone-wide window on a computer the two ways are
// there to pick, as on the board.
func (u *UI) phoneWayRow(c *ui.Context, p *pal) {
	if !onAndroid {
		ui.Column(c.Key("way-row")).Padding(0, phoneX, space2, phoneX).Children(func() { u.wayLine(c, p) })
		return
	}
	t := u.snap.Takeover
	busy := u.pending("entry:tun") || u.pending("takeover")
	ui.Row(c.Key("tun-row")).MinHeight(phoneRowH).Padding(space2, phoneX).Gap(space3).AlignItems(ui.Center).Children(func() {
		ui.Text(c, i18n.T("方式", "Way")).FontSize(13).TextColor(p.mute).Shrink(0)
		p.word(c, "TUN").FontSize(16).FontWeight(600).TextColor(p.ink).Shrink(0)
		status, active := u.tunStatus()
		if !t.On && !busy {
			status = i18n.T("接管时建立 VPN，所有应用经过它", "Taking over sets up a VPN every app goes through")
		}
		st := ui.Text(c, status).FontSize(13).TextColor(p.mute).SingleLine().Ellipsis("…").Grow(1).Basis(0).MinWidth(0)
		switch {
		case active:
			st.TextColor(p.good)
		case t.Tun.Status == "error" && !busy:
			st.TextColor(p.signal)
		}
		shimmer(st, busy, p)
	})
}

// phoneMore is a quiet row that leads on: its words and a chevron.
func phoneMore(c *ui.Context, p *pal, label string) ui.Element {
	b := phoneRow(c, p).MinHeight(phoneTap).Label(label)
	return b.Children(func() {
		ui.Text(c, label).FontSize(14).TextColor(p.ink2).Grow(1).Basis(0).MinWidth(0).MaxLines(2).Ellipsis("…")
		phoneChevron(c, p.faint, false)
	})
}

// phoneIssueChip is what is wrong, if anything, by its color: the first
// issue and how many more; a press lists them all with their actions
// (phoneStateSheet). It sits on the controls' first line.
func (u *UI) phoneIssueChip(c *ui.Context, p *pal) {
	items := u.stateItems()
	if len(items) == 0 {
		return
	}
	it := items[0]
	label := it.short
	if len(items) > 1 {
		label += fmt.Sprintf(" +%d", len(items)-1)
	}
	k := ui.ButtonBase(c.Key("state-issue")).Row().Padding(0, 10).Gap(6).AlignItems(ui.Center).Shrink(1).MinWidth(0).
		Label(i18n.T("查看状态", "See how things stand") + " · " + label).OnClick(func() { u.stateOpen = true })
	touchFace(k, ctlM, it.dotColor(p).Alpha(.16), ui.Color{}, 0, ctlM/2)
	k.Children(func() {
		ui.Box(c).Size(7, 7).Radius(p.r(4)).Background(it.dotColor(p)).Shrink(0)
		ui.Text(c, label).FontSize(12).FontWeight(600).TextColor(p.ink).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0)
	})
}

// phoneTakeoverState is how the takeover stands, in a word and its color,
// beside 接管: the state line the home no longer has.
func (u *UI) phoneTakeoverState(p *pal) (word string, dot, col ui.Color, moving bool) {
	s := u.snap
	busy := u.pending("takeover")
	on := s.Takeover.On
	items := u.stateItems()
	dot, col = u.stateColor(p), p.mute
	if len(items) > 0 {
		dot = items[0].dotColor(p)
	}
	word = stateWord(s.State, s.Issue)
	switch {
	case busy && !on || on && s.Core.State == "starting":
		return i18n.T("正在开启", "Starting"), p.warn, p.mute, true
	case busy && on:
		return i18n.T("正在关闭", "Stopping"), p.faint, p.mute, true
	case !on:
		return stateName(StateOff), p.faint, p.mute, false
	case s.State == StateError:
		col = p.signal
	}
	return word, dot, col, false
}

// phoneStateSheet lists every issue with its actions, or how things stand:
// the title bar's light, on the desktop.
func (u *UI) phoneStateSheet(c *ui.Context, p *pal) {
	items := u.stateItems()
	if u.quitOpen || u.lockAsk != "" || u.drop.open || u.link.open {
		u.stateOpen = false
	}
	phoneSheet(c, p, &u.stateOpen, i18n.T("状态", "Status"), "", func() {
		ui.Column(c).Padding(0, space1).Children(func() {
			if len(items) == 0 {
				u.stateCalm(c, p)
				return
			}
			for i, it := range items {
				u.stateEntry(c, p, it, i > 0)
			}
		})
	})
}

// phoneExitCard is where traffic leaves: the group it shows, which a
// sheet changes, its exit large, the delay, and the way to its nodes.
func (u *UI) phoneExitCard(c *ui.Context, p *pal) {
	rid := u.phoneHeroRoute()
	headline, ex, ok, bad := u.heroHeadline(rid)
	switching := u.pending("node:" + rid)
	ui.Column(c.Key("exit-card")).Padding(space2, phoneX, space2, phoneX).Children(func() {
		u.phoneHeroGroup(c, p, rid)
		col := p.ink
		if bad {
			col = p.signal
		} else if !ok {
			col = p.ink2
		}
		text := func() {
			shimmer(disp(ui.Text(c, headline), p).FontSize(26).FontWeight(700).LineHeight(1.2).TextColor(col).MaxLines(2).Ellipsis("…").Grow(1).Shrink(1).Basis(0).MinWidth(0), switching, p)
		}
		if ok {
			flagged(c, p, ex, 26, text)
		} else {
			ui.Row(c).Children(text)
		}
		ui.Row(c).Gap(space2).Margin(space3, 0, 0, 0).AlignItems(ui.Center).Children(func() {
			if ok && ex.Tested {
				if p.timedOut(ex.Delay, ex.Tested) {
					failTag(c, p, fmtDelay(ex), 14)
				} else {
					ui.RichText(c, ui.Span{Text: fmt.Sprint(ex.Delay), Size: 26, Weight: 700, Color: delayColor(p, ex.Delay, ex.Tested)},
						ui.Span{Text: " ms", Size: 13, Color: p.mute}).FontFeatures("tnum")
				}
			} else if ok {
				ui.Text(c, fmtDelay(ex)).FontSize(14).TextColor(p.mute)
			}
			ui.Spacer(c)
			u.phoneSwapButton(c, p, rid)
		})
	})
}

// phoneHeroSheet chooses the group whose exit the home shows: the
// desktop's menu on the group's name.
func (u *UI) phoneHeroSheet(c *ui.Context, p *pal) {
	rid := u.phoneHeroRoute()
	if !u.phoneHeroPicks() {
		u.phone.heroPick = false
	}
	var opts []phoneOpt
	for _, r := range u.heroChoices() {
		opts = append(opts, phoneOpt{ID: r.ID, Label: r.Name, Trail: u.routeExit(r)})
	}
	phonePick(c, p, &u.phone.heroPick, i18n.T("这里显示哪个路由组的出口", "Show the exit of"), opts, rid, u.setHeroRoute)
}

// phoneGroupsShown are the groups in the order they match, 其他流量 last.
func (u *UI) phoneGroupsShown() []RouteView {
	var shown []RouteView
	var other *RouteView
	for _, r := range u.snap.Routes {
		if r.ID == routes.Default {
			r := r
			other = &r
			continue
		}
		shown = append(shown, r)
	}
	if u.snap.Imported == nil {
		order := u.shownSettings().Routing.GroupOrder()
		slices.SortStableFunc(shown, func(a, b RouteView) int {
			return cmp.Compare(slices.Index(order, a.ID), slices.Index(order, b.ID))
		})
	}
	if other != nil {
		shown = append(shown, *other)
	}
	return shown
}

// phoneGroupExit is a group's exit and its delay; small, on one line for
// the board.
func (u *UI) phoneGroupExit(c *ui.Context, p *pal, r RouteView, small bool) {
	rid := r.ID
	name, delay := i18n.T("直接连接", "Direct"), i18n.T("国内 · 局域网", "Domestic · LAN")
	if r.Reject {
		name, delay = noNodeWord(r), ""
	}
	n, hasNode := u.node(r.Node)
	n = n.On(rid)
	hasNode = hasNode && !r.Direct
	if hasNode {
		u.see(n.Name, r.Main.URL)
		name, delay = n.Display, fmtDelay(n)
	} else if r.Direct && routes.ChoosesExit(rid) && u.snap.Imported == nil {
		delay = "—"
	}
	if small {
		if !hasNode {
			name, delay = delay, ""
			if r.Reject {
				name = noNodeWord(r)
			}
		}
		exit := func() {
			shimmer(ui.Text(c, name).FontSize(13).TextColor(p.ink2).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0), u.pending("node:"+rid), p)
		}
		if hasNode {
			flagged(c, p, n, 13, exit).Shrink(1).MinWidth(0)
		} else {
			exit()
		}
	}
	if hasNode && p.timedOut(n.Delay, n.Tested) {
		failTag(c, p, delay, 12)
	} else if delay != "" {
		col := p.mute
		if hasNode {
			col = delayColor(p, n.Delay, n.Tested)
		}
		ui.Text(c, delay).FontSize(13).FontFeatures("tnum").TextColor(col).NoWrap().Shrink(0)
	}
}
