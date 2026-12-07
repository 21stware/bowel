//go:build mygo0

package main

// The main window's title bar on a desktop: the tabs, the state light
// and its popover of issues, and the settings button.

import (
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// pages are the window's tabs, named in each language.
var pages = []struct{ id, zh, en string }{
	{"home", "代理", "Proxy"},
	{"activity", "活动", "Activity"},
	{"providers", "提供商", "Provider"},
}

// titleBar: the window's controls, the tabs, what needs attention, and the
// state on the right. No line under it. Its 50 is what app.go's
// TrafficLightPosition gives, so the controls center with the tabs.
func (u *UI) titleBar(p *pal) {
	c := ui.Current()
	// TODO(mygo 1.0): c.TitleBar() returns a ui.Reader[ui.TitleBar] in 1.0: read it with Get in a binding to follow it
	bar := c.TitleBar()
	// TODO(mygo 1.0): .Height(titleBarHeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(bar.Right + 16) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Height(titleBarHeight()), style.Padding(0, bar.Right+16, 0, bar.Left+14), style.Gap(16), style.Align(style.Center)).DragWindow().Children(func() {
		track := ui.Row().Style(style.Gap(2), style.Padding(3), style.Radius(p.r(10)), style.NoShrink(true))
		if !p.brackets() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			track.Background(p.hair2)
		}
		track.Children(func() {
			adorn(p, "tab-track", p.r(10))
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, pg := range pages {
				id := pg.id
				on := u.page == id
				b := ui.ButtonBase().Key(id).Style(style.Padding(4, 16), style.Radius(p.r(7)))
				if on && !p.brackets() {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					lit(b.Background(p.accent), p)
				}
				picked(b, p, on).OnClick(func() { u.page = id }).Children(func() {
					ui.Row().Style(style.Gap(6)).Children(func() {
						col := p.ink2
						switch {
						case on && p.brackets():
							col = p.ink
						case on:
							col = p.onAccent
						}
						// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						p.word(i18n.T(pg.zh, pg.en)).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(col))
						if id == "providers" && u.providerWarn() {
							ui.Box().Style(style.Width(5), style.Height(5), style.Radius(p.r(3)), style.Background(p.warn))
						}
					})
				})
			}
		})
		ui.Spacer()
		u.statePill(p)
		// An Android tablet's settings are a page (settingsPage): the
		// button shows it is the one open.
		set := ui.Box().Key("settings-on").Style(style.Radius(p.r(7)), style.NoShrink(true))
		if u.page == "settings" {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			set.Background(p.hair2)
		}
		set.Children(func() { u.settingsButton(p) })
	})
}

// statePill is the one light and its word, as the prototype's .state: the
// most important issue and how many more, the update, or the update's
// progress; with none of them, the state. Pressed, it lists every issue,
// each with its actions, or says how things stand.
func (u *UI) statePill(p *pal) {
	items := u.stateItems()
	// The last issue gone, the list that showed it goes too; a dialog
	// opened from it takes Escape and the window.
	if len(items) == 0 && u.stateHad || u.quitOpen || u.lockAsk != "" || u.drop.open || u.link.open {
		u.stateOpen = false
	}
	u.stateHad = len(items) > 0
	l, progress := u.updating()
	bg, dot, strong := p.hair2, u.stateColor(p), p.ink
	switch {
	case progress:
		bg, dot = p.accent.Alpha(.2), p.accent
	case len(items) > 0 && items[0].up != nil:
		bg, dot = p.accent.Alpha(.2), items[0].up.dotColor(p)
		if items[0].level == "error" {
			bg, strong = p.signal.Alpha(.14), p.signal
		}
	case u.snap.State == StateError:
		bg, strong = p.signal.Alpha(.14), p.signal
	case u.snap.State == StateDegraded:
		bg, strong = p.warn.Alpha(.16), p.warn
	}
	// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	pill := ui.ButtonBase().Key("state").Style(style.Padding(4, 11), style.Radius(p.r(999)), style.Background(bg), style.Shrink(1), style.MinWidth(0), style.MaxWidth(460), style.Overflow(style.Clip), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut}, Colors: true})).
		Tooltip(i18n.T("查看状态", "See how things stand")).OnClick(func() { u.stateOpen = !u.stateOpen })
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if pill.Hovered() || u.stateOpen {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		pill.Background(bg.Mix(p.hover, .5))
	}
	pill.Children(func() {
		adorn(p, "status-pill", 999)
		ui.Row().Style(style.Gap(6), style.Align(style.Center), style.MinWidth(0)).Children(func() {
			// TODO(mygo 1.0): .Background(dot) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(7), style.Height(7), style.Radius(p.r(4)), style.Background(dot), style.NoShrink(true), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut}, Colors: true}))
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch {
			case progress:
				shimmer(p.word(pillProgress(u.snap.Update)).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.ink), style.FontFeatures("tnum"), style.NoWrap(true)), l != nil && l.busy, p)
			case len(items) > 0:
				top := items[0]
				p.word(top.short).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.ink), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
				if len(items) > 1 {
					ui.Textf("+%d", len(items)-1).Style(style.FontSize(11), style.FontWeight(600), style.TextColor(p.mute), style.NoWrap(true), style.NoShrink(true))
				}
				if a := top.firstAction(); a != "" {
					ui.Text("·").Style(style.FontSize(12), style.TextColor(p.mute), style.NoShrink(true))
					// TODO(mygo 1.0): .TextColor(strong) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(a).Style(style.FontSize(12), style.FontWeight(700), style.TextColor(strong), style.NoWrap(true), style.NoShrink(true))
				}
			default:
				p.word(stateName(u.snap.State)).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.ink2), style.NoWrap(true))
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if progress && u.snap.Update.Percent > 0 {
			pct := float32(min(100, u.snap.Update.Percent))
			// TODO(mygo 1.0): .WidthPercent(pct) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.WidthPercent(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Key("state-bar").Style(style.Position(style.Absolute), style.Left(0), style.Bottom(0), style.Height(2), style.Width(style.Percent(pct)), style.Background(p.accent))
		}
	})
	// TODO(mygo 1.0): ui.PopoverBase takes a signal in 1.0, not a pointer: keep u.stateOpen in a *ui.Signal and pass it
	ui.PopoverBase(pill, &u.stateOpen, func(panel ui.Element) {
		panel.AttachTo(pill, style.AnchorBottomEnd, style.AnchorTopEnd).Margin(6, 0, 0, 0)
		u.stateList(p, panel, items)
	}).Key("state-why")

}

// stateList fills the state's popover panel: the items, or the calm line.
// The title bar's pill opens it, and the navigation rail's light.
func (u *UI) stateList(p *pal, panel ui.Element, items []stateItem) {
	panel.Padding(5).Radius(p.r(12)).Background(p.sheet).Border(1, p.hair).Shadow(0, 16, 40, 0, style.RGBA(0, 0, 0, .2)).
		Width(340)
	ui.Column().Children(func() {
		if len(items) == 0 {
			u.stateCalm(p)
			return
		}
		for i, it := range items {
			u.stateEntry(p, it, i > 0)
		}
	})
}

// stateEntry is one item of the popover: its dot, what it is, more about
// it, and its actions.
func (u *UI) stateEntry(p *pal, it stateItem, rule bool) {
	ui.Column().Key(it.key).Children(func() {
		if rule {
			ui.Box().Style(style.Height(1), style.Background(p.hair2), style.Margin(0, 12))
		}
		ui.Row().Style(style.Gap(11), style.Padding(11, 12, 12, 12), style.Align(style.Start)).Children(func() {
			// TODO(mygo 1.0): .Background(it.dotColor(p)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(8), style.Height(8), style.Radius(p.r(4)), style.Background(it.dotColor(p)), style.Margin(5, 0, 0, 0), style.NoShrink(true))
			ui.Column().Style(style.Gap(3), style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
				if it.up != nil {
					updateText(p, it.up, func() ui.Element {
						return ui.Text(it.text).Style(style.FontSize(13), style.FontWeight(650), style.TextColor(p.ink))
					})
				} else {
					ui.Text(it.text).Style(style.FontSize(13), style.FontWeight(650), style.LineHeight(1.35), style.TextColor(p.ink))
				}
				if it.detail != "" {
					ui.Text(it.detail).Style(style.FontSize(12), style.LineHeight(1.5), style.TextColor(p.ink2))
				}
				ui.Row().Style(style.Gap(14), style.Align(style.Center), style.Margin(6, 0, 0, 0)).Children(func() {
					if it.issue != nil {
						u.issueButtons(p, it.issue)
						return
					}
					if it.up.percent >= 0 {
						updateBar(p, it.up.percent)
					}
					for _, a := range it.up.actions {
						ui.ButtonBase().Key(a.key).Style(style.NoShrink(true), style.Padding(5, 6), style.Margin(-5, -6)).OnClick(func() {
							u.stateOpen = false
							a.click()
						}).Children(func() {
							t := ui.Text(a.label).Style(style.FontSize(12.5), style.FontWeight(600), style.Underline(true), style.TextColor(p.ink), style.NoWrap(true))
							if a.tip != "" {
								t.Tooltip(a.tip)
							}
						})
					}
				})
			})
		})
	})
}

// stateCalm is the popover with nothing to fix: how things stand.
func (u *UI) stateCalm(p *pal) {
	off := u.snap.State == StateOff
	ui.Row().Key("calm").Style(style.Gap(11), style.Padding(11, 12, 12, 12), style.Align(style.Start)).Children(func() {
		col := p.good
		if off {
			col = p.faint
		}
		// TODO(mygo 1.0): .Background(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(8), style.Height(8), style.Radius(p.r(4)), style.Background(col), style.Margin(5, 0, 0, 0), style.NoShrink(true))
		ui.Column().Style(style.Gap(3), style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
			title, line := i18n.T("一切正常", "All good"), u.calmLine()
			if off {
				title, line = stateName(StateOff), i18n.T("所有应用直接上网。打开主区域的总开关开始接管。", "Every app goes online directly. Turn on the main switch to take over.")
			}
			ui.Text(title).Style(style.FontSize(13), style.FontWeight(650), style.TextColor(p.ink))
			ui.Text(line).Style(style.FontSize(12), style.LineHeight(1.5), style.FontFeatures("tnum"), style.TextColor(p.ink2))
			ui.Row().Style(style.Margin(6, 0, 0, 0)).Children(func() {
				ui.ButtonBase().Key("state-log").Style(style.NoShrink(true), style.Padding(5, 6), style.Margin(-5, -6)).OnClick(func() {
					u.stateOpen = false
					u.page = "activity"
				}).Children(func() {
					ui.Text(i18n.T("查看日志", "View log")).Style(style.FontSize(12.5), style.FontWeight(600), style.Underline(true), style.TextColor(p.ink), style.NoWrap(true))
				})
			})
		})
	})
}

// issueButtons are an issue's actions, in the popover the light opens.
func (u *UI) issueButtons(p *pal, is *Issue) {
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if is.Action != "" {
		busy := (is.Action == "retake" || is.Action == "tun-update" || is.Action == authorizeNet) && u.pending(is.Action)
		label := is.Label
		if busy && is.Action == "retake" {
			label = i18n.T("正在重新接管…", "Retaking…")
		} else if busy && is.Action == authorizeNet {
			label = i18n.T("正在授权…", "Authorizing…")
		} else if busy && u.snap.Settings.Tun && u.snap.Takeover.Tun.Detail != "" { // the missing rule, not a stale core
			label = i18n.T("正在授权…", "Authorizing…")
		} else if busy {
			label = i18n.T("正在更新…", "Updating…")
		}
		ui.ButtonBase().Style(style.NoShrink(true), style.Padding(5, 6), style.Margin(-5, -6)).OnClick(func() { u.issueAction(is.Action) }).Children(func() {
			shimmer(ui.Text(label).Style(style.FontSize(12.5), style.FontWeight(600), style.Underline(true), style.TextColor(p.ink), style.NoWrap(true)), busy, p)
		})
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if id, ok := strings.CutPrefix(is.Action, "fix:"); ok {
		ui.ButtonBase().Key("all-auto").Style(style.NoShrink(true), style.Padding(5, 6), style.Margin(-5, -6)).OnClick(func() {
			u.undraftScope(id) // the range is set here, at once: not the draft's any more
			u.changePolicy(id, func(q *routes.Policy) {
				q.Mode, q.Regions = routes.ModeAuto, nil
				q.Providers, q.ExceptProviders = nil, false
				q.Nodes, q.ExceptNodes = nil, false
			})
		}).Children(func() {
			ui.Text(i18n.T("改用全部节点自动", "Use all nodes")).Style(style.FontSize(12.5), style.FontWeight(600), style.Underline(true), style.TextColor(p.ink), style.NoWrap(true))
		})
	}
}
