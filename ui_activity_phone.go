package main

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// The activity page at a phone's width (onPhone): one column, rows of two
// lines a finger can tap, what a desktop row opens into in a sheet. The top
// holds the title, the numbers and 连接 / 日志 / 设备 as tabs; what is done
// sits at the bottom, over the tab bar, in the thumb's reach: the
// conditions in force, the search, 筛选, 测试 and 实时. Everything the desktop's page
// does has its place: the filter by field, the status, level and online
// views and the sort (the filter sheet), the address tester (a sheet),
// 全部断开, 导出 and 清除筛选 (the result's line).

// actPhonePad is the page's margin at a phone's width.
const actPhonePad = 16

func (u *UI) actPhonePage(p *pal) {
	a := &u.act
	// A sheet belongs to its tab, and to the page: leaving either puts it away.
	if a.logTab || a.devTab {
		a.open, a.connSheet, a.testSheet = "", false, false
	}
	if !a.logTab {
		a.logOpen, a.logSheet = 0, false
	}
	var s *actSrc
	switch {
	case a.devTab:
		s = u.actDevSrc()
	case a.logTab:
		s = u.actLogSrc()
	default:
		s = u.actPhoneConnSrc()
	}
	// The head is what is seen: the title, the numbers and the tabs. What
	// is done is at the bottom, over the tab bar, where the thumb is: the
	// filter's conditions, the search and its tools. The list takes the
	// room between, so the bottom never covers it.
	// TODO(mygo 1.0): OnUnmount is gone: call ui.OnCleanup(fn) in the component
	ui.Column().Key("act-phone").Style(style.Width(style.Fill), style.Height(style.Fill)).OnUnmount(func() {
		a.open, a.logOpen, a.pop, a.testSheet = "", 0, false, false
	}).Children(func() {
		var lines []LogLine
		if a.logTab {
			lines = a.filteredLogs()
		}
		u.actPhoneHead(p, func() {
			switch {
			case a.devTab:
				actResultLine(p, s, len(u.actDevices()), i18n.T("台设备", "devices"), nil, func() {})
			case a.logTab:
				actResultLine(p, s, len(lines), i18n.T("行日志", "log lines"), func() {
					// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
					b := btn(p, fmt.Sprintf(i18n.T("导出这 %d 行", "Export these %d lines"), len(lines))).
						Disabled(len(lines) == 0).Style(style.NoShrink(true))
					b.OnClick(func() { u.actExportLogs(lines) })
				}, func() {})
			default:
				u.actResultHead(p)
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if u.tick.AppsUnknown {
			// TODO(mygo 1.0): .TextColor(p.signal) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(appsUnknownNote()).Style(style.FontSize(12), style.TextColor(p.signal), style.Padding(8, actPhonePad, 0, actPhonePad))
		}
		ui.Column().Key("act-list").Style(style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() {
			switch {
			case a.devTab:
				u.actPhoneDevList(p)
			case a.logTab:
				u.actPhoneLogList(p, lines)
			default:
				u.actPhoneConns(p)
			}
		})
		u.actPhoneDock(p, s)
	})
	u.actPhoneFilterSheet(p, s)
	u.actPhoneConnSheet(p)
	u.actPhoneLogSheet(p)
	u.actPhoneTestSheet(p)
}

// actPhoneConnSrc is the connections' filter on a phone: the desktop's,
// and 规则, the rule a connection matched, which the phone's filter sheet
// offers as a group of its own.
func (u *UI) actPhoneConnSrc() *actSrc {
	s := u.actConnSrc()
	s.fields = append(s.fields, actRuleField)
	return s
}

// actPhoneHead is the page's head: its title and the errors not seen, the
// traffic, and the result's line (how many, 全部断开 or 导出, 清除筛选).
func (u *UI) actPhoneHead(p *pal, result func()) {
	a := &u.act
	// TODO(mygo 1.0): .BorderColor(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Padding(0, actPhonePad, 0, actPhonePad), style.BorderColor(p.hair), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		ui.Row().Style(style.Gap(10), style.Align(style.Center), style.MinHeight(40)).Children(func() {
			// The tabs' one title: as big, and as high, as 提供商's and 设置's.
			phoneTitle(p, i18n.T("活动", "Activity")).Style(style.Padding(space3, 0, space1, 0), style.NoWrap(true))
			ui.Spacer()
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if n := a.newErrors(); n > 0 && !a.logTab {
				label := fmt.Sprintf(i18n.T("%d 条错误", "%d errors"), n)
				if n == 1 {
					label = i18n.T("1 条错误", "1 error")
				}
				// A chip, tinted with the signal's color: a thing to tap, not a
				// link. Its face is ctlM; the press takes a finger's height.
				e := ui.ButtonBase().Key("errors").Style(style.Direction(style.Horizontal), style.Gap(6), style.Align(style.Center), style.NoShrink(true), style.Padding(0, 8, 0, 10)).
					Label(i18n.T("打开日志，只看错误", "Open the log, errors only")).OnClick(a.showErrors)
				fill := p.paper.Mix(p.signal, .12)
				// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
				if e.Pressed() {
					fill = p.paper.Mix(p.signal, .2)
				}
				touchFace(e, ctlM, fill, style.Color{}, 0, p.r(9999))
				e.Children(func() {
					// TODO(mygo 1.0): .Radius(p.r(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(p.signal) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Size(6, 6).Style(style.Radius(p.r(3)), style.Background(p.signal))
					// TODO(mygo 1.0): .TextColor(p.signal) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(label).Style(style.FontSize(13), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(p.signal), style.NoWrap(true))
					phoneChevron(p.signal, false).Size(12, 12)
				})
			}
		})
		sub := fmt.Sprintf(i18n.T("↓ %s · ↑ %s · 今日 %s", "↓ %s · ↑ %s · Today %s"), fmtRate(u.tick.Down), fmtRate(u.tick.Up), fmtBytes(u.tick.TodayDown+u.tick.TodayUp))
		if a.devTab {
			on := 0
			for _, d := range u.snap.Devices {
				if d.Online {
					on++
				}
			}
			sub = fmt.Sprintf(i18n.T("%d / %d 台设备在线 · ", "%d / %d devices online · "), on, len(u.snap.Devices)) + sub
		}
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(sub).Style(style.FontSize(13), style.FontFeatures("tnum"), style.TextColor(p.mute), style.NoWrap(true), style.Ellipsis("…"), style.Margin(0, 0, space1, 0))
		u.actPhoneTabs(p)
	})
	// What the tab shows, in a line over its list: how many, and what can
	// be done with them.
	ui.Column().Style(style.Padding(space3, actPhonePad, 0, actPhonePad)).Children(result)
}

// actPhoneTabs are 连接 / 日志 / 设备 as the head's tabs: words, the one
// open in ink over a bar of the accent sitting on the head's line, the
// others quieter. The bar slides to the tab chosen.
func (u *UI) actPhoneTabs(p *pal) {
	a := &u.act
	ids, labels := []string{"conns", "logs"}, []string{i18n.T("连接", "Connections"), i18n.T("日志", "Log")}
	if gatewaySupported() {
		on := 0
		for _, d := range u.snap.Devices {
			if d.Online {
				on++
			}
		}
		ids, labels = append(ids, "devices"), append(labels, fmt.Sprintf(i18n.T("设备 %d", "Devices %d"), on))
	}
	cur := "conns"
	switch {
	case a.logTab:
		cur = "logs"
	case a.devTab:
		cur = "devices"
	}
	ui.Row().Key("act-src").Style(style.Gap(space1), style.Margin(0, -space2)).Role(ui.RoleTabList).Children(func() {
		for i, id := range ids {
			sel := id == cur
			b := ui.ButtonBase().Key("tab:"+id).Style(style.Direction(style.Vertical), style.Align(style.Center), style.Justify(style.End), style.Height(phoneTap), style.Padding(0, space2)).
				Role(ui.RoleTab).AccessSelected(sel).Label(labels[i])
			picked(b, p, sel).OnClick(func() {
				if !sel {
					a.logTab, a.devTab, a.pop = id == "logs", id == "devices", false
				}
			}).Children(func() {
				w, col := 500, p.mute
				// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
				if sel {
					w, col = 700, p.ink
				} else if b.Pressed() {
					col = p.ink2
				}
				// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				p.word(labels[i]).Style(style.FontSize(16), style.FontWeight(style.Weight(w)), style.TextColor(col), style.NoWrap(true), style.Grow(1), style.Padding(space2, 0, 0, 0), style.AlignSelf(style.Center))
				// TODO(mygo 1.0): .Radius(p.r(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				bar := ui.Box().Style(style.Height(3), style.Width(style.Fill), style.Radius(p.r(2)), style.Margin(space1, 0, -1, 0))
				if sel {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					bar.Background(p.accentLine)
				}
			})
		}
	})
}

// actPhoneDock is the bottom of the page: the conditions in force, and the
// search with 筛选, 测试 and 实时.
func (u *UI) actPhoneDock(p *pal, s *actSrc) {
	a := &u.act
	// TODO(mygo 1.0): .Background(p.paper) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .BorderColor(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("act-dock").Style(style.NoShrink(true), style.Background(p.paper), style.BorderColor(p.hair), style.Padding(8, 0, 8, 0), style.Gap(8), style.BorderWidth(1, 0, 0, 0)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if u.actPhoneFiltered(s) {
			ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX)).Key(s.key + "pchips").Children(func() {
				ui.Row().Style(style.Gap(8), style.Padding(0, actPhonePad), style.Align(style.Center)).Children(func() { u.actPhoneInForce(p, s) })
			})
		}
		ui.Row().Style(style.Gap(8), style.Padding(0, actPhonePad), style.Align(style.Center)).Children(func() {
			// Searching, the field takes the row: 筛选, 测试 and 实时 fade
			// out and give it their room over 200 ms, and 取消 comes in;
			// 取消, or the focus gone, puts them back, the words kept.
			// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
			grow := ui.ElementTransition{Width: true, Duration: actDockTurn, Ease: ui.EaseOut}
			// TODO(mygo 1.0): .Radius(p.r(12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(p.paper2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
			field := ui.Row().Key(s.key+"pbar").Style(style.Gap(8), style.Align(style.Center), style.MinHeight(44), style.Padding(0, 6, 0, 12), style.Radius(p.r(12)), style.Background(p.paper2), style.Grow(1), style.Basis(0), style.MinWidth(0)).Transition(grow)
			var input ui.Element
			field.Children(func() {
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(actSearchIcon).Size(19, 19).Style(style.NoShrink(true), style.TextColor(p.mute)).AccessHidden(true)
				input = u.actFilterInput(p, s)
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if *s.q != "" {
					// A finger's square, out to the field's edge.
					// TODO(mygo 1.0): .Radius(p.r(ctlTouch / 2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					x := ui.ButtonBase().Key(s.key+"pq-x").Size(ctlTouch, ctlTouch).Style(style.Margin(0, -6, 0, 0), style.NoShrink(true), style.Radius(p.r(ctlTouch/2)), style.Justify(style.Center), style.Align(style.Center)).
						Label(i18n.T("清空搜索", "Clear the search")).OnClick(func() { *s.q = "" })
					x.Children(func() {
						// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("×").Style(style.FontSize(17), style.TextColor(p.mute))
					})
				}
			})
			// The press on 取消 takes the focus from the field before 取消
			// reads it: 取消 stays the frame after, to catch it.
			focused := input.Focused()
			searching := focused || a.searching
			a.searching = focused
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if searching {
				// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
				field.Border(1.5, p.ink2)
				cancel := ui.ButtonBase().Key(s.key+"pq-cancel").Style(style.MinHeight(44), style.Padding(0, 4), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).
					Label(i18n.T("取消搜索", "Cancel the search")).Transition(actDockFade).
					OnClick(func() {}) // it acts on the press (PressedInside, below)
				// TODO(mygo 1.0): this handler changes a.qGen, a.searching, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				cancel.OnPressInside(func() {
					// At the press, whoever takes the tap (the suggestions'
					// popup, the field losing its focus): a new field, so
					// that the focus and the keyboard go.
					a.qGen++
					a.searching = false
				})
				cancel.Children(func() {
					col := p.ink
					// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
					if cancel.Pressed() {
						col = p.mute
					}
					// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					p.word(i18n.T("取消", "Cancel")).Style(style.FontSize(15), style.FontWeight(600), style.TextColor(col), style.NoWrap(true))
				})
				return
			}
			// 筛选 counts the words searched for too, so that a search
			// kept, the field narrow again, still shows.
			n := u.actPhoneFilterCount(s)
			if *s.q != "" {
				n++
			}
			// TODO(mygo 1.0): .Radius(p.r(12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(p.paper2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			fl := ui.ButtonBase().Key(s.key+"pfilter").Style(style.Direction(style.Horizontal), style.Gap(6), style.Align(style.Center), style.Justify(style.Center), style.MinHeight(44), style.MinWidth(44), style.Padding(0, 12), style.Radius(p.r(12)), style.Background(p.paper2), style.NoShrink(true)).Label(i18n.T("筛选", "Filter")).Transition(actDockFade).
				OnClick(func() { a.pop, a.popField, a.popPill, a.popQ, a.popNeg = true, "", false, "", false })
			if n > 0 {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				fl.Background(p.ink)
			}
			fl.Children(func() {
				col := p.ink
				if n > 0 {
					col = p.paper
				}
				// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				p.word(i18n.T("筛选", "Filter")).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(col), style.NoWrap(true))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if n > 0 {
					// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(strconv.Itoa(n)).Style(style.FontSize(12), style.FontWeight(700), style.FontFeatures("tnum"), style.TextColor(col))
				}
			})
			if !a.logTab && !a.devTab && u.snap.Imported == nil { // the tester has nothing to test against a provider's routing
				// TODO(mygo 1.0): actPhoneIconBtn no longer takes a context: give the key to the element it makes with .Key
				actPhoneIconBtn(p, i18n.T("测试", "Test"), i18n.T("测试一个地址走哪个路由", "Test where an address goes")).
					Transition(actDockFade).OnClick(func() { a.testSheet = true })
			}
			u.actPhoneLive(p)
		})
	})
}

// actSearchIcon and actPlayIcon are the dock's marks: the search field's
// magnifying glass, and 已暂停's play.
var (
	actSearchIcon = icon(`<circle cx="11" cy="11" r="7"/><path d="m20 20-4-4"/>`)
	actPlayIcon   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor"><path d="M8 5.5v13a1 1 0 0 0 1.5.86l10.5-6.5a1 1 0 0 0 0-1.72L9.5 4.64A1 1 0 0 0 8 5.5z"/></svg>`))
)

// actLiveTurn is how 实时 and 已暂停 turn into each other.
const actLiveTurn = 150 * time.Millisecond

// actDockTurn is how long the search takes to widen over the dock's row,
// and actDockFade how the buttons it covers go and come back.
const actDockTurn = 200 * time.Millisecond

// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
var actDockFade = ui.ElementTransition{Duration: actDockTurn, Ease: ui.EaseOut, Enter: &ui.Motion{Opacity: 0}, Exit: &ui.Motion{Opacity: 0}}

// actPhoneLive is 实时 / 已暂停 as one 44pt button, like 筛选 and 测试 by
// it: live, a green dot breathing and 实时; paused, a play mark and 已暂停.
// A tap shows as it lands, and the one turns into the other over 150 ms.
func (u *UI) actPhoneLive(p *pal) {
	a := &u.act
	label := i18n.T("实时，点按暂停", "Live, tap to pause")
	if a.paused {
		label = i18n.T("已暂停，点按继续", "Paused, tap to resume")
	}
	// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
	turn := ui.ElementTransition{Duration: actLiveTurn, Colors: true, Width: true,
		Enter: actDockFade.Enter, Exit: actDockFade.Exit, ExitDuration: actDockTurn} // as the search takes the row
	// TODO(mygo 1.0): .Radius(p.r(12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(p.paper2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
	b := ui.ButtonBase().Key("pause").Style(style.Direction(style.Horizontal), style.Gap(7), style.Align(style.Center), style.Justify(style.Center), style.MinHeight(44), style.MinWidth(44), style.Padding(0, 12), style.Radius(p.r(12)), style.Background(p.paper2), style.NoShrink(true)).Label(label).Checked(!a.paused).Transition(turn).
		OnClick(func() { a.paused = !a.paused })
	if a.paused {
		// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
		b.Border(1, p.hair)
	}
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	if b.Pressed() {
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(p.hair2).Scale(.96, .96)
	}
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	in := ui.ElementTransition{Duration: actLiveTurn, Enter: &ui.Motion{Opacity: 0, Y: 3}}
	b.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.paused {
			ui.Row().Key("paused").Style(style.Gap(6), style.Align(style.Center)).Transition(in).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(actPlayIcon).Size(14, 14).Style(style.TextColor(p.ink2))
				// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				p.word(i18n.T("已暂停", "Paused")).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(p.ink2), style.NoWrap(true))
			})
			return
		}
		ui.Row().Key("live").Style(style.Gap(7), style.Align(style.Center)).Transition(in).Children(func() {
			actBreathingDot(p.good)
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			p.word(i18n.T("实时", "Live")).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(p.ink), style.NoWrap(true))
		})
	})
}

// actBreathingDot is a dot that breathes: its halo swells and fades every
// 1.6 s, painted only (no build), at 15 frames a second, and still when
// the system or the skin asks for less motion.
func actBreathingDot(col style.Color) {
	ui.Box().Size(14, 14).Style(style.NoShrink(true)).AccessHidden(true).Draw(func(pt *ui.Painter, r ui.Rect) {
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		if skinMoves(pt) {
			t := float64(pt.Now().UnixMilli()%1600) / 1600
			k := float32(.5 - .5*math.Cos(2*math.Pi*t)) // 0 → 1 → 0
			var halo ui.Path
			pt.FillPath(halo.Circle(cx, cy, 4+3*k), col.Alpha(.5*(1-k)+.08))
			pt.AnimationFrameRate(15)
		}
		var dot ui.Path
		pt.FillPath(dot.Circle(cx, cy, 4), col)
	})
}

// actPhoneIconBtn is a 44pt button of the phone's dock, with a word in it.
func actPhoneIconBtn(p *pal, word, label string) ui.Element {
	// TODO(mygo 1.0): .Radius(p.r(12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(p.paper2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Style(style.Direction(style.Horizontal), style.Align(style.Center), style.Justify(style.Center), style.MinHeight(44), style.MinWidth(44), style.Padding(0, 12), style.Radius(p.r(12)), style.Background(p.paper2), style.NoShrink(true)).Label(label)
	return b.Children(func() {
		// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		p.word(word).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(p.ink), style.NoWrap(true))
	})
}

// actPhoneCondChip is a condition as a chip: a tap opens the filter sheet at its field,
// × takes it out.
func (u *UI) actPhoneCondChip(p *pal, s *actSrc, cd actCond) {
	a := &u.act
	f := s.field(cd.Field)
	var labels []string
	for _, v := range cd.Values {
		labels = append(labels, s.optLabel(cd.Field, v))
	}
	shown := strings.Join(labels, "、")
	if len(labels) > 2 {
		shown = strings.Join(labels[:2], "、") + fmt.Sprintf(" +%d", len(labels)-2)
	}
	op := i18n.T("是", "is")
	if cd.Neg {
		op = i18n.T("不是", "is not")
	}
	// TODO(mygo 1.0): actPhoneRemovable no longer takes a context: give the key to the element it makes with .Key
	actPhoneRemovable(p, actPhoneFieldTitle(f)+" "+op, shown, func() { a.pop, a.popField = true, cd.Field }, func() { s.setCond(cd.Field) })
}

// actPhoneRemovable is a chip of what is in force: what, the value, and ×.
func actPhoneRemovable(p *pal, what, value string, open, remove func()) {
	// Its face is provChipH; it and its × take a finger's height.
	chip := ui.Row().Style(style.Align(style.Center), style.NoShrink(true), style.MaxWidth(280))
	touchFace(chip, provChipH, p.ink, style.Color{}, 0, p.r(provChipH/2))
	chip.Children(func() {
		b := ui.ButtonBase().Key("edit").Style(style.Direction(style.Horizontal), style.Gap(5), style.Align(style.Center), style.Padding(0, 2, 0, 13), style.Height(style.Fill), style.Shrink(1), style.MinWidth(0)).
			Label(what + " " + value).OnClick(open)
		b.Children(func() {
			// TODO(mygo 1.0): .TextColor(p.paper.Alpha(.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			p.word(what).Style(style.FontSize(13), style.TextColor(p.paper.Alpha(.7)), style.NoWrap(true))
			// TODO(mygo 1.0): .TextColor(p.paper) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			p.lab(ui.Text(value)).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(p.paper), style.NoWrap(true), style.Shrink(1), style.MinWidth(0), style.Ellipsis("…"))
		})
		x := ui.ButtonBase().Key("x").Size(ctlTouch, ctlTouch).Style(style.Margin(0, 0, 0, -4), style.Justify(style.Center), style.Align(style.Center)).
			Label(i18n.T("去掉", "Remove") + " " + what).OnClick(remove)
		x.Children(func() {
			// TODO(mygo 1.0): .TextColor(p.paper.Alpha(.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("×").Style(style.FontSize(16), style.TextColor(p.paper.Alpha(.8)))
		})
	})
}

// actPhoneInForce are the chips of what narrows the list now: the view
// when it is not the first, the sort when it is not the first, and each
// condition.
func (u *UI) actPhoneInForce(p *pal, s *actSrc) {
	a := &u.act
	open := func() { a.pop, a.popField = true, actDimView }
	switch {
	case a.devTab:
		if a.devSt != 0 {
			// TODO(mygo 1.0): actPhoneRemovable no longer takes a context: give the key to the element it makes with .Key
			actPhoneRemovable(p, i18n.T("状态", "Status"), actDevViewLabels(0, 0)[a.devSt], open, func() { a.devSt = 0 })
		}
	case a.logTab:
		if a.level != 0 {
			l := actLevels[a.level]
			// TODO(mygo 1.0): actPhoneRemovable no longer takes a context: give the key to the element it makes with .Key
			actPhoneRemovable(p, i18n.T("级别", "Level"), i18n.T(l.zh, l.en), open, func() { a.level = 0 })
		}
	default:
		if a.status != 0 {
			// TODO(mygo 1.0): actPhoneRemovable no longer takes a context: give the key to the element it makes with .Key
			actPhoneRemovable(p, i18n.T("状态", "Status"), actStatusWords()[a.status], open, func() { a.status = 0 })
		}
		if a.sort != "" && a.sort != "rate" || a.asc {
			// TODO(mygo 1.0): actPhoneRemovable no longer takes a context: give the key to the element it makes with .Key
			actPhoneRemovable(p, i18n.T("排序", "Sort"), actSortLabel(a.sort, a.asc), func() { a.pop, a.popField = true, actDimSort }, func() { a.sort, a.asc = "", false })
		}
	}
	for _, cd := range slices.Clone(*s.conds) {
		if s.has(cd.Field) {
			u.actPhoneCondChip(p, s, cd)
		}
	}
}

// actPhoneFiltered says whether anything of actPhoneInForce is.
func (u *UI) actPhoneFiltered(s *actSrc) bool { return u.actPhoneFilterCount(s) > 0 }

// actPhoneFilterCount is how many things narrow the list now: 筛选's number.
func (u *UI) actPhoneFilterCount(s *actSrc) int {
	a := &u.act
	n := 0
	for _, cd := range *s.conds {
		if s.has(cd.Field) {
			n++
		}
	}
	switch {
	case a.devTab:
		if a.devSt != 0 {
			n++
		}
	case a.logTab:
		if a.level != 0 {
			n++
		}
	default:
		if a.status != 0 {
			n++
		}
		if a.sort != "" && a.sort != "rate" || a.asc {
			n++
		}
	}
	return n
}

// actStatusWords are the connections' statuses, as the status control names them.
func actStatusWords() []string {
	return []string{i18n.T("活跃", "Active"), i18n.T("已关闭", "Closed"), i18n.T("失败", "Failed"), i18n.T("已拦截", "Blocked"), i18n.T("全部", "All")}
}

// actDevViewLabels are 全部, 在线 and 离线, with their counts when all > 0.
func actDevViewLabels(all, on int) []string {
	if all == 0 && on == 0 {
		return []string{i18n.T("全部", "All"), i18n.T("在线", "Online"), i18n.T("离线", "Offline")}
	}
	return []string{fmt.Sprintf(i18n.T("全部 %d", "All %d"), all), fmt.Sprintf(i18n.T("在线 %d", "Online %d"), on), fmt.Sprintf(i18n.T("离线 %d", "Offline %d"), all-on)}
}

// actSortLabel is the sort in words, its direction an arrow.
func actSortLabel(key string, asc bool) string {
	return actSortTitle(key) + map[bool]string{true: " ↑", false: " ↓"}[asc]
}

// actSortTitle is the name of the column the rows are sorted by.
func actSortTitle(key string) string {
	if key == "" {
		key = "rate"
	}
	for _, col := range actCols {
		if col.sort == key {
			return actColTitle(col)
		}
	}
	return key
}

// actPhoneSortMark is the order the connections are in, at the end of the
// result's line: the column's name and its arrow in ink, as the desktop's
// head marks the column it sorts by. A tap opens the sort in the filter
// sheet, where it changes.
func (u *UI) actPhoneSortMark(p *pal) {
	a := &u.act
	title := actSortTitle(a.sort)
	// A finger's height, its room taken from the line's padding.
	b := ui.ButtonBase().Key("sortmark").Style(style.Direction(style.Horizontal), style.Gap(3), style.Align(style.Center), style.MinHeight(phoneTap), style.Margin(-8, 0), style.Padding(0, 0, 0, space2), style.NoShrink(true)).
		Label(i18n.T("排序：", "Sorted by ") + actSortLabel(a.sort, a.asc)).OnClick(func() { a.pop, a.popField = true, actDimSort })
	col := p.ink
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	if b.Pressed() {
		col = p.ink2
	}
	b.Children(func() {
		tableHeadText(p, title, col)
		sortMark(a.asc, col)
	})
}

// ---- Connections ----

func (u *UI) actPhoneConns(p *pal) {
	c := ui.Current()
	a := &u.act
	rows := u.actFiltered()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !u.snap.Takeover.On && len(a.conns) > 0 {
		// TODO(mygo 1.0): .Background(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Gap(10), style.Padding(8, actPhonePad), style.Background(p.hair2), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(actIdleNote()).
				Style(style.FontSize(13), style.TextColor(p.ink2), style.Grow(1), style.Basis(0), style.MinWidth(0))
			btn(p, i18n.T("去开启 →", "Turn on →")).Style(style.NoShrink(true)).OnClick(func() { u.page = "home" })
		})
	}
	a.list.Key = func(i int) any { return rows[i].ID }
	a.list.KeepOffset = true
	a.list.MoveAnimation = &motion // as the desktop's table: rows glide as they sort again
	devs := u.actDevNames()
	// TODO(mygo 1.0): ui.List takes the items and a key in 1.0, not a *ListState: ui.List(items, func(it T) K { … }, func(it T, r ui.ListRow) { … }); what ListState held are the list's methods (.Select, .SelectMany, .FollowEnd, .RowHeight…)
	list := ui.List(&a.list, len(rows), func(i int) { u.actPhoneConnRow(p, rows[i], devs) }).Key("pconns").
		Style(style.Grow(1), style.Padding(0, actPhonePad, 16, actPhonePad))
	// As the desktop's (hold): under a finger, or with a sheet open, the
	// rows keep their order, so the one about to be tapped stays put.
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if hold := len(rows) > 0 && (list.Hovered() || a.open != ""); hold != a.hold {
		a.hold = hold
		// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		c.Invalidate()
	}
	list.Children(func() {
		if len(rows) > 0 {
			return
		}
		ui.Column().Style(style.Padding(48, 0), style.Gap(6), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if !u.snap.Takeover.On && len(a.conns) == 0 {
				head := i18n.T("流量现在不经过 Bowel", "Traffic isn’t going through Bowel")
				if u.trafficSeen() {
					head = i18n.T("现在没有经过 Bowel 的连接", "No connections through Bowel right now")
				}
				// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(head).Style(style.FontSize(17), style.FontWeight(700), style.TextColor(p.ink2), style.TextAlign(style.Center))
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(i18n.T("开启接管后，经过 Bowel 的连接会显示在这里。", "Turn on Takeover, and connections through Bowel show up here.")).Style(style.FontSize(13), style.TextColor(p.mute), style.TextAlign(style.Center))
				btn(p, i18n.T("去主控开启 →", "Turn on in Control →")).Style(style.Margin(10, 0, 0, 0)).OnClick(func() { u.page = "home" })
				return
			}
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("没有符合条件的连接", "No matching connections")).Style(style.FontSize(13), style.TextColor(p.mute))
		})
	})
}

// actPhoneConnRow is a connection in two lines: the host and its traffic;
// the route and exit, and the rule it matched. A tap opens its sheet.
func (u *UI) actPhoneConnRow(p *pal, cn Conn, devs map[string]string) {
	a := &u.act
	id := cn.ID
	host := cn.Host
	if host == "" {
		host = cn.IP
	}
	// The whole host, route and rule are in the row's sheet, a tap away.
	row := tableRowRule(ui.ButtonBase().Key(id).Style(style.Direction(style.Vertical), style.Align(style.Stretch), style.Gap(4), style.Padding(tableRowYTouch, 0), style.MinHeight(58)), p).
		Label(cn.App + " " + actTarget(cn)).OnClick(func() { a.open = id })
	tableRowOpenTouch(row, p, a.open == id)
	ink, ink2 := p.ink, p.ink2
	if cn.Status != "active" {
		ink, ink2 = p.ink2, p.mute
	}
	dot := p.good
	switch cn.Status {
	case "closed":
		dot = p.faint
	case "failed":
		dot = p.signal
	case "blocked":
		dot = p.warn
	}
	row.Children(func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .Radius(p.r(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(dot) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Size(7, 7).Style(style.Radius(p.r(4)), style.Background(dot), style.NoShrink(true))
			hostCol := ink
			if cn.Status == "failed" {
				hostCol = p.signal
			}
			actClip(ui.RichText(func() {
				ui.Text(host).Style(style.FontSize(15), style.FontWeight(600), style.TextColor(hostCol))
				ui.Textf(":%d", cn.Port).Style(style.FontSize(12), style.TextColor(p.mute))
			})).
				Style(style.Grow(1), style.Shrink(1), style.Basis(0), style.MinWidth(0))
			// What it moves, by the host: the number the eye looks for.
			var right string
			col := ink2
			switch {
			case cn.Status == "failed":
				right, col = i18n.T("失败", "Failed"), p.signal
			case cn.Status == "blocked":
				right, col = i18n.T("已拦截", "Blocked"), p.warn
			case cn.Status == "active" && cn.DownRate+cn.UpRate > 0:
				right, col = fmtRate(cn.DownRate+cn.UpRate), ink
			default:
				right = "↓ " + fmtBytes(cn.Down) + " ↑ " + fmtBytes(cn.Up)
			}
			cellNum(right, 14, col).Style(style.FontWeight(600), style.NoShrink(true))
		})
		ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Padding(0, 0, 0, 15)).Children(func() {
			swatch(p.routeColor(cn.Route), 8).Style(style.NoShrink(true))
			var spans []ui.Span
			if d, ok := devs[cn.Source]; ok {
				spans = append(spans, ui.Span{Text: "LAN " + d + " · ", Style: style.Of(style.FontSize(13), style.TextColor(p.mute))})
			}
			spans = append(spans, ui.Span{Text: u.actRouteName(cn), Style: style.Of(style.FontSize(13), style.TextColor(ink2))})
			if cn.Status == "failed" {
				msg := actShortErr(cn.Error)
				if cn.Node != "" {
					msg = cn.Node + " " + msg
				}
				spans = append(spans, ui.Span{Text: " · " + msg, Style: style.Of(style.FontSize(13), style.TextColor(p.signal))})
			} else if cn.Node != "" || !u.route(cn.Route).Direct {
				spans = append(spans, ui.Span{Text: " · " + actNode(cn), Style: style.Of(style.FontSize(13), style.TextColor(ink2))})
			}
			actClip(ui.Spans(spans)).Style(style.Shrink(1), style.MinWidth(0))
			// The rule it matched, quieter, after where it went.
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			actClip(ui.Text(u.actRuleWord(cn)).Style(style.FontSize(12), style.TextColor(p.mute))).Style(style.Grow(1), style.Shrink(2), style.Basis(0), style.MinWidth(0), style.TextAlign(style.End))
		})
	})
}

// actPhoneConnSheet is the open connection's detail, and what can be done
// with it, in a sheet (the shell's phoneSheet). It stays while the
// connection is known, closed or not.
func (u *UI) actPhoneConnSheet(p *pal) {
	a := &u.act
	i := -1
	if a.open != "" && !a.logTab && !a.devTab {
		i = slices.IndexFunc(a.conns, func(cn Conn) bool { return cn.ID == a.open })
	}
	a.connSheet = i >= 0
	if i >= 0 {
		a.shownConn = a.conns[i]
	}
	cn := a.shownConn
	phoneSheet(p, &a.connSheet, actHost(cn), u.actPhoneStatusWord(cn), func() {
		if cn.ID != "" {
			u.actDetail(p, cn, u.actDevNames())
		}
	})
	if !a.connSheet {
		a.open = ""
	}
}

// actPhoneStatusWord is a connection's status, and since when, in words.
func (u *UI) actPhoneStatusWord(cn Conn) string {
	switch cn.Status {
	case "":
		return ""
	case "failed":
		return i18n.T("失败", "Failed")
	case "blocked":
		return i18n.T("已拦截", "Blocked")
	case "closed":
		return i18n.T("已关闭", "Closed") + " · " + actFmtDur(actDuration(cn, time.Now()))
	}
	return i18n.T("活跃", "Active") + " · " + fmtRate(cn.DownRate+cn.UpRate) + " · " + actFmtDur(actDuration(cn, time.Now()))
}

// ---- The filter sheet ----

// actRuleField is 规则, the rule a connection matched: the phone's filter
// sheet has it as a dimension of its own (actPhoneConnSrc).
var actRuleField = actField{"rule", "规则", "Rule", []string{"rule", "规则"}}

// actPhoneFieldTitle is a field's title in the filter sheet: the node a
// connection leaves by is its 出口.
func actPhoneFieldTitle(f actField) string {
	if f.id == "node" {
		return i18n.T("出口", "Exit")
	}
	return f.title()
}

// actPhoneFieldOrder is the order of the connections' fields, after 状态:
// where it leaves, by which rule, from which app, then the rest.
var actPhoneFieldOrder = []string{"node", "route", "rule", "app", "src", "net", "host"}

// The filter sheet's dimensions that are not fields: the tab's view
// (status, level, online), and the connections' sort and its direction.
const (
	actDimView = "_view"
	actDimSort = "_sort"
	actDimDir  = "_dir"
)

// actPhoneFilterSheet is the tab's filter in the shared phoneFilterSheet:
// the view first, then each field (its values, busiest first, 排除 to
// leave them out), then for the connections the sort. 确定 applies it all;
// the words searched for stay as they are.
func (u *UI) actPhoneFilterSheet(p *pal, s *actSrc) {
	a := &u.act
	if !a.pop {
		// Built only to let the sheet go: the spec as it was is enough.
		phoneFilterSheet(p, &a.pop, phoneFilterSpec{Title: s.label})
		return
	}
	spec := phoneFilterSpec{Title: s.label, Expand: a.popField, Cur: phoneFilterPicks{}}
	var fields []actField
	switch {
	case a.devTab:
		all, on := 0, 0
		for _, d := range u.snap.Devices {
			if u.devKept(d) {
				all++
				if d.Online {
					on++
				}
			}
		}
		words := actDevViewLabels(0, 0)
		counts := []int{all, on, all - on}
		view := phoneFilterDim{ID: actDimView, Title: i18n.T("状态", "Status"), Single: true, Default: "0"}
		for i, w := range words {
			view.Opts = append(view.Opts, phoneFilterOpt{ID: strconv.Itoa(i), Label: w, Count: counts[i]})
		}
		spec.Dims = append(spec.Dims, view)
		spec.Cur[actDimView] = phoneFilterPick{Values: []string{strconv.Itoa(a.devSt)}}
		fields = s.fields
		spec.Unit = i18n.T(" 台", "")
	case a.logTab:
		counts := a.levelCounts()
		view := phoneFilterDim{ID: actDimView, Title: i18n.T("级别", "Level"), Single: true, Default: "0"}
		for i, l := range actLevels {
			view.Opts = append(view.Opts, phoneFilterOpt{ID: strconv.Itoa(i), Label: i18n.T(l.zh, l.en), Count: counts[l.id]})
		}
		spec.Dims = append(spec.Dims, view)
		spec.Cur[actDimView] = phoneFilterPick{Values: []string{strconv.Itoa(a.level)}}
		fields = s.fields
		spec.Unit = i18n.T(" 行", " lines")
	default:
		counts := u.actCounts()
		view := phoneFilterDim{ID: actDimView, Title: i18n.T("状态", "Status"), Single: true, Default: "0"}
		for i, w := range actStatusWords() {
			view.Opts = append(view.Opts, phoneFilterOpt{ID: strconv.Itoa(i), Label: w, Count: counts[actStatuses[i]]})
		}
		spec.Dims = append(spec.Dims, view)
		spec.Cur[actDimView] = phoneFilterPick{Values: []string{strconv.Itoa(a.status)}}
		for _, id := range actPhoneFieldOrder {
			if s.has(id) {
				fields = append(fields, s.field(id))
			}
		}
		spec.Unit = i18n.T(" 个", "")
	}
	for _, f := range fields {
		d := phoneFilterDim{ID: f.id, Title: actPhoneFieldTitle(f), Exclude: true}
		for _, o := range s.opts(f.id) {
			d.Opts = append(d.Opts, phoneFilterOpt{ID: o.v, Label: o.label, Count: s.count(f.id, o.v)})
		}
		sort.SliceStable(d.Opts, func(i, j int) bool { return d.Opts[i].Count > d.Opts[j].Count })
		spec.Dims = append(spec.Dims, d)
		if cd := s.cond(f.id); cd != nil {
			spec.Cur[f.id] = phoneFilterPick{Values: slices.Clone(cd.Values), Exclude: cd.Neg}
		}
	}
	if !a.logTab && !a.devTab {
		so := phoneFilterDim{ID: actDimSort, Title: i18n.T("排序", "Sort"), Single: true, Default: "rate"}
		for _, col := range actCols {
			if col.sort != "" {
				so.Opts = append(so.Opts, phoneFilterOpt{ID: col.sort, Label: actColTitle(col), Count: -1})
			}
		}
		dir := phoneFilterDim{ID: actDimDir, Title: i18n.T("顺序", "Order"), Single: true, Default: "desc", Opts: []phoneFilterOpt{
			{ID: "desc", Label: i18n.T("降序 ↓（大的、Z 在前）", "Descending ↓"), Count: -1},
			{ID: "asc", Label: i18n.T("升序 ↑（小的、A 在前）", "Ascending ↑"), Count: -1},
		}}
		spec.Dims = append(spec.Dims, so, dir)
		if a.sort != "" {
			spec.Cur[actDimSort] = phoneFilterPick{Values: []string{a.sort}}
		}
		if a.asc {
			spec.Cur[actDimDir] = phoneFilterPick{Values: []string{"asc"}}
		}
	}
	apply := func(pk phoneFilterPicks) {
		view, _ := strconv.Atoi(pk.One(actDimView, "0"))
		switch {
		case a.devTab:
			a.devSt = view
		case a.logTab:
			a.level = view
		default:
			a.status = view
			a.sort = pk.One(actDimSort, "rate")
			if a.sort == "rate" {
				a.sort = ""
			}
			a.asc = pk.One(actDimDir, "desc") == "asc"
		}
		var conds []actCond
		for _, f := range fields {
			if v := pk[f.id]; len(v.Values) > 0 {
				conds = append(conds, actCond{Field: f.id, Values: slices.Clone(v.Values), Neg: v.Exclude})
			}
		}
		// A condition on a field this sheet does not show stays.
		for _, cd := range *s.conds {
			if !slices.ContainsFunc(fields, func(f actField) bool { return f.id == cd.Field }) {
				conds = append(conds, cd)
			}
		}
		*s.conds = conds
	}
	spec.Apply = func(pk phoneFilterPicks) { apply(pk); a.popField = "" }
	// The count: the picks applied for a moment, counted, and put back.
	spec.Count = func(pk phoneFilterPicks) int {
		saved := *s.conds
		st, lv, ds, so, asc := a.status, a.level, a.devSt, a.sort, a.asc
		apply(pk)
		var n int
		switch {
		case a.devTab:
			n = len(u.actDevices())
		case a.logTab:
			n = len(a.filteredLogs())
		default:
			n = len(u.actFilter(time.Now()))
		}
		*s.conds = saved
		a.status, a.level, a.devSt, a.sort, a.asc = st, lv, ds, so, asc
		return n
	}
	phoneFilterSheet(p, &a.pop, spec)
}

// ---- The address tester ----

func (u *UI) actPhoneTestSheet(p *pal) {
	a := &u.act
	phoneSheet(p, &a.testSheet, i18n.T("测试地址", "Test an address"), i18n.T("输入域名或 IP，看它会走哪个路由", "Type a domain or IP to see the route it takes"), func() {
		// The tester is as wide as on a desktop: narrower phones scroll it.
		ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX)).Key("test-body").Children(func() {
			ui.Row().Style(style.Padding(4, actPhonePad)).Children(func() { u.addressTester(p) })
		})
	})
}

// ---- Logs ----

func (u *UI) actPhoneLogList(p *pal, lines []LogLine) {
	a := &u.act
	a.logList.Key = func(i int) any { return lines[i].Seq }
	a.logList.FollowEnd = true
	// TODO(mygo 1.0): ui.List takes the items and a key in 1.0, not a *ListState: ui.List(items, func(it T) K { … }, func(it T, r ui.ListRow) { … }); what ListState held are the list's methods (.Select, .SelectMany, .FollowEnd, .RowHeight…)
	ui.List(&a.logList, len(lines), func(i int) { u.actPhoneLogRow(p, lines[i]) }).Key("plogs").Style(style.Grow(1), style.Padding(0, actPhonePad, 16, actPhonePad)).Children(func() {
		if len(lines) > 0 {
			return
		}
		msg := i18n.T("还没有日志", "No logs yet")
		if len(a.logs) > 0 {
			msg = i18n.T("没有符合条件的日志", "No matching logs")
		}
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(msg).Style(style.FontSize(13), style.TextColor(p.mute), style.Padding(40, 0), style.TextAlign(style.Center), style.Width(style.Fill))
	})
}

// actLogColors are a level's tag color and its text's.
func actLogColors(p *pal, level string) (tag, text style.Color) {
	switch actLevel(level) {
	case "debug":
		return p.faint, p.mute
	case "warning":
		return p.warn, p.warn
	case "error":
		return p.signal, p.signal
	}
	return p.mute, p.ink2
}

// actPhoneLogRow is a line of the log, compact: the time and the level in
// small type, then at most three lines of it. A tap shows it whole.
func (u *UI) actPhoneLogRow(p *pal, l LogLine) {
	a := &u.act
	tag, text := actLogColors(p, l.Level)
	seq := l.Seq
	// The log's rows are the desktop's, compact: its row padding, not a
	// card's. Three lines of a line at most; its sheet has it whole.
	row := tableRowRule(ui.ButtonBase().Key(l.Seq).Style(style.Direction(style.Vertical), style.Align(style.Stretch), style.Gap(3), style.Padding(tableRowY, 0), style.MinHeight(44)), p).
		Label(l.Text).OnClick(func() { a.logOpen = seq })
	tableRowOpenTouch(row, p, a.logOpen == seq)
	row.Children(func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(l.Time.Format("15:04:05")).Style(style.Font(actMono), style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(p.faint), style.NoWrap(true))
			// TODO(mygo 1.0): .TextColor(tag) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(actLogTag(l.Level)).Style(style.Font(actMono), style.FontSize(11), style.FontWeight(700), style.TextColor(tag), style.NoWrap(true))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if k := actLogKind(l.Text); k != actLogOther {
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(k).Style(style.Font(actMono), style.FontSize(11), style.TextColor(p.mute), style.NoWrap(true))
			}
		})
		body := l.Text
		if k := actLogKind(l.Text); k != actLogOther {
			body = strings.TrimSpace(body[strings.IndexByte(body, ']')+1:]) // the kind is in the line above
		}
		// TODO(mygo 1.0): .TextColor(text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(body).Style(style.Font(actMono), style.FontSize(13), style.LineHeight(1.4), style.TextColor(text), style.MaxLines(3), style.Ellipsis("…"))
	})
}

// actPhoneLogSheet is the line tapped, whole, to read, select and copy.
func (u *UI) actPhoneLogSheet(p *pal) {
	c := ui.Current()
	a := &u.act
	i := -1
	if a.logOpen != 0 && a.logTab {
		i = slices.IndexFunc(a.logs, func(l LogLine) bool { return l.Seq == a.logOpen })
	}
	a.logSheet = i >= 0
	if i >= 0 {
		a.shownLog = a.logs[i]
	}
	l := a.shownLog
	tag, text := actLogColors(p, l.Level)
	sub := ""
	if l.Seq != 0 {
		sub = l.Time.Format("2006-01-02 15:04:05") + " · " + actLogTag(l.Level)
	}
	phoneSheet(p, &a.logSheet, i18n.T("日志", "Log line"), sub, func() {
		if l.Seq == 0 {
			return
		}
		ui.Column().Style(style.Gap(14), style.Padding(4, actPhonePad, 16, actPhonePad)).Children(func() {
			// TODO(mygo 1.0): .TextColor(tag) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(actLogTag(l.Level)).Style(style.Font(actMono), style.FontSize(12), style.FontWeight(700), style.TextColor(tag))
			// TODO(mygo 1.0): .TextColor(text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(l.Text).Style(style.Font(actMono), style.FontSize(13), style.LineHeight(1.5), style.TextColor(text)).Selectable()
			ui.Row().Style(style.Wrap(true), style.Gap(8)).Children(func() {
				// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
				btn(p, i18n.T("复制这一行", "Copy the line")).OnClick(func() {
					c.WriteClipboard(l.Text)
					u.toasts = append(u.toasts, i18n.T("已复制", "Copied"))
				})
			})
		})
	})
	if !a.logSheet {
		a.logOpen = 0
	}
}

// ---- Devices ----

func (u *UI) actPhoneDevList(p *pal) {
	a := &u.act
	g := u.snap.Takeover.Gateway
	devs := u.actDevices()
	ui.ScrollView().Key("pdevices").Style(style.Grow(1), style.Padding(0, actPhonePad, 16, actPhonePad)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(devs) == 0 {
			msg := i18n.T("没有符合条件的设备", "No matching devices")
			switch {
			case !g.Wanted:
				msg = i18n.T("网关没有打开。在「主控」页的「接管」里打开后，经过这台设备的其他设备会列在这里。", "The gateway is off. Turn it on under Takeover on the Control page, and the devices that go through this one are listed here.")
			case len(u.snap.Devices) == 0:
				msg = i18n.T("还没有设备经过这里", "No device has come through yet")
			}
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(msg).Style(style.FontSize(13), style.TextColor(p.mute), style.Padding(40, 0), style.TextAlign(style.Center), style.Width(style.Fill))
			return
		}
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, d := range devs {
			open := a.devOpen == devKey(d)
			title := deviceTitle(d)
			row := tableRowRule(ui.ButtonBase().Key("pdev-"+devKey(d)).Style(style.Direction(style.Vertical), style.Align(style.Stretch), style.Gap(4), style.Padding(tableRowYTouch, 0), style.MinHeight(58)), p).
				Label(title).OnClick(func() {
				if open {
					a.devOpen = ""
				} else {
					a.devOpen = devKey(d)
				}
			})
			tableRowOpenTouch(row, p, open)
			cut, line := false, ""
			row.Children(func() {
				dot, name := p.faint, p.mute
				if d.Online {
					dot, name = p.good, p.ink
				}
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					// TODO(mygo 1.0): .Radius(p.r(3.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(dot) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Size(7, 7).Style(style.Radius(p.r(3.5)), style.Background(dot), style.NoShrink(true))
					// TODO(mygo 1.0): .TextColor(name) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Truncated() returns a ui.Reader[bool] in 1.0: read it with Get in a binding
					cut = cellClip(dispIn(ui.Text(title), p, name).Style(style.FontSize(15), style.FontWeight(600), style.TextColor(name), style.Grow(1), style.Basis(0), style.MinWidth(0)), title).Truncated()
					actDevRouteTag(p, d)
					chevron(p.mute, open)
				})
				ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Padding(0, 0, 0, 15)).Children(func() {
					via := i18n.T("手动", "Manual")
					if d.Via == "auto" {
						via = i18n.T("自动", "Automatic")
					}
					line = d.IP + " · " + via + " · " + deviceNow(d)
					// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Truncated() returns a ui.Reader[bool] in 1.0: read it with Get in a binding
					if cellClip(ui.Text(line).Style(style.FontSize(13), style.TextColor(p.mute), style.Grow(1), style.Basis(0), style.MinWidth(0)), line).Truncated() {
						cut = true
					}
					if d.Down+d.Up > 0 {
						cellNum("↓ "+fmtBytes(d.Down)+" ↑ "+fmtBytes(d.Up), 13, p.ink2).Style(style.NoShrink(true))
					}
				})
			})
			// The name or its line cut short shows whole on a long press.
			u.holdFull(row, cut, title+"\n"+line)
			if open {
				u.actDevEvents(p, d)
			}
		}
	})
}
