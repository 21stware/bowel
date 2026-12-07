package main

// The TV's 活动, 提供商 and 设置 (ui_tv_shell.go): what reads across a room
// and what a remote can do, each ending in the desktop's page for the rest.

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// tvRow is a row of a TV page's list that the remote lands on: large,
// rounded, filled; OK presses it.
func (u *UI) tvRow(key string, p *pal, label string) ui.Element {
	// TODO(mygo 1.0): .Radius(p.r(tvCardR)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(p.card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key(key).Style(s.Direction(s.Horizontal), s.MinHeight(64), s.Padding(10, 22), s.Gap(16), s.Radius(p.r(tvCardR)), s.Align(s.Center), s.Margin(0, 0, 10, 0), s.Background(p.card)).Label(label)
	u.tvRefocus(b, key)
	return tvFocusRoom(b, p)
}

// tvLine is a row that only says something: no focus lands on it.
func tvLine(p *pal) ui.Element {
	// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	return ui.Row().Style(s.MinHeight(46), s.Padding(6, 4), s.Gap(14), s.Align(s.Center), s.BorderColor(p.hair2), s.BorderWidth(0, 0, 1, 0))
}

// tvPage is a TV page's body: a column that scrolls, in from the sides.
func tvPage(key string, body func()) {
	ui.ScrollView().Key(key).Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(4, tvX, tvTop, tvX)).Children(body)
}

// ---- 活动 ----

// tvActivity is 活动: who is online through Bowel and how fast, and what
// just went out, side by side; then the desktop's page with every
// connection.
func (u *UI) tvActivity(p *pal) {
	t := u.tick
	tvPage("tv-activity", func() {
		// The numbers now, set large in a row, a hairline between them.
		// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Margin(10, 0, 4, 0), s.Padding(4, 0, 18, 0), s.BorderColor(p.hair2), s.BorderWidth(0, 0, 1, 0)).Children(func() {
			fail := p.ink
			if t.Failed > 0 {
				fail = p.signal
			}
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for i, n := range []struct {
				label, value string
				col          s.Color
			}{
				{i18n.T("下载", "Down"), fmtRate(t.Down), p.ink},
				{i18n.T("上传", "Up"), fmtRate(t.Up), p.ink},
				{i18n.T("连接", "Connections"), fmt.Sprint(t.Active), p.ink},
				{i18n.T("失败", "Failed"), fmt.Sprint(t.Failed), fail},
			} {
				cell := ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(2), s.Padding(0, 0, 0, 20))
				if i > 0 {
					// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .BorderWidth is an attribute now: put s.BorderWidth(…) in the element's Style, given a signal or a function of the state
					cell.BorderWidth(0, 0, 0, 1).BorderColor(p.hair2)
				} else {
					// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
					cell.Padding(0, 0, 0, 2)
				}
				cell.Children(func() {
					// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(n.label).Style(s.FontSize(tvSmall), s.TextColor(p.mute), s.NoWrap(true))
					// TODO(mygo 1.0): .TextColor(n.col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					disp(ui.Text(n.value), p).Style(s.FontSize(32), s.FontWeight(700), s.FontFeatures("tnum"), s.TextColor(n.col), s.NoWrap(true))
				})
			}
		})
		ui.Row().Style(s.Gap(tvGap*2), s.Align(s.Start)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
				tvSection(p, i18n.T("谁在用", "Who's using it"))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if len(t.Apps) == 0 {
					// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(i18n.T("现在没有经过 Bowel 的连接", "No connections go through Bowel now")).Style(s.FontSize(tvBody), s.TextColor(p.mute))
				}
				top := int64(1)
				for _, a := range t.Apps {
					top = max(top, a.Down+a.Up)
				}
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for i, a := range t.Apps {
					if i == 8 {
						break
					}
					rc := p.routeColor(a.Route)
					// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(s.Gap(6), s.Padding(10, 4), s.BorderColor(p.hair2), s.BorderWidth(0, 0, 1, 0)).Children(func() {
						ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
							// TODO(mygo 1.0): .Background(rc) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Size(10, 10).Style(s.Radius(3), s.Background(rc), s.NoShrink(true))
							// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(appName(a.App)).Style(s.FontSize(tvBody), s.FontWeight(600), s.TextColor(p.ink), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.Basis(0), s.MinWidth(0))
							// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(fmtRate(a.Down)).Style(s.FontSize(tvSmall+1), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(p.ink2), s.NoWrap(true), s.NoShrink(true))
						})
						// Its share of what goes through now, in its group's color.
						// TODO(mygo 1.0): .Background(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(s.Height(3), s.Radius(2), s.Background(p.hair2)).Children(func() {
							// TODO(mygo 1.0): .Background(rc) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .WidthPercent(float32(max(2, 100*(a.Down+a.Up)/top))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.WidthPercent(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(s.Height(3), s.Radius(2), s.Background(rc), s.Width(s.Percent(float32(max(2, 100*(a.Down+a.Up)/top)))))
						})
					})
				}
			})
			ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
				tvSection(p, i18n.T("刚刚", "Just now"))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if len(t.Events) == 0 {
					// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(i18n.T("还没有新的连接", "No new connections yet")).Style(s.FontSize(tvBody), s.TextColor(p.mute))
				}
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for i, e := range t.Events {
					if i == 8 {
						break
					}
					tvLine(p).Children(func() {
						// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(e.Time.Format("15:04")).Style(s.FontSize(tvSmall), s.FontFeatures("tnum"), s.TextColor(p.faint), s.NoWrap(true), s.NoShrink(true))
						col := p.ink
						if e.Failed {
							col = p.signal
						}
						// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(e.Text).Style(s.FontSize(tvSmall+1), s.TextColor(col), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.Basis(0), s.MinWidth(0))
					})
				}
			})
		})
		u.tvFullLink(p, i18n.T("全部连接与日志", "All connections and the log"))
	})
}

// appName is an app's name as a TV shows it: Android's package names are
// long, and their last part says most.
func appName(app string) string {
	if app == "" {
		return i18n.T("未知应用", "Unknown app")
	}
	return app
}

// ---- 提供商 ----

// tvProviders is 提供商: each source of nodes, OK updating it; adding one
// is from a phone, as typing a link with a remote is no way to add it.
func (u *UI) tvProviders(p *pal) {
	if len(u.snap.Providers) == 0 {
		tvPage("tv-providers", func() {
			u.tvEmpty(p)
		})
		return
	}
	tvPage("tv-providers", func() {
		tvSection(p, i18n.T("节点来源", "Node sources"))
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, pv := range u.snap.Providers {
			pv := pv
			busy := u.pending("provider:" + pv.ID)
			say := fmt.Sprintf(i18n.T("%d 个节点", "%d nodes"), pv.Nodes)
			if !pv.UpdatedAt.IsZero() {
				say += " · " + fmt.Sprintf(i18n.T("%s更新", "updated %s"), tvAgo(pv.UpdatedAt))
			}
			b := u.tvRow("tv-prov:"+pv.ID, p, pv.Name+" · "+i18n.T("更新", "Update"))
			if !busy && u.app != nil && pv.Kind != "file" {
				b.OnClick(func() { u.do(func() error { return u.app.updateProvider(bg(), pv.ID) }) })
			}
			b.Children(func() {
				ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(2)).Children(func() {
					// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					p.word(pv.Name).Style(s.FontSize(tvBody+1), s.FontWeight(700), s.TextColor(p.ink), s.SingleLine(true), s.Ellipsis("…"))
					col := p.mute
					if pv.Error != "" {
						say, col = pv.Error, p.signal
					}
					// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(say).Style(s.FontSize(tvSmall), s.TextColor(col), s.SingleLine(true), s.Ellipsis("…"))
				})
				if pv.Kind != "file" {
					// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					shimmer(ui.Text(i18n.T("更新", "Update")).Style(s.FontSize(tvSmall+1), s.FontWeight(600), s.TextColor(p.ink2), s.NoWrap(true), s.NoShrink(true)), busy, p)
				}
			})
		}
		b := u.tvRow("tv-prov-add", p, i18n.T("从手机发送链接", "Send a link from a phone")).OnClick(func() { u.tvOpenFrom("tv-prov-add", false) })
		b.Children(func() {
			// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("+").Style(s.FontSize(26), s.FontWeight(300), s.TextColor(p.ink2), s.NoShrink(true), s.Width(22))
			ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(2)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				p.word(i18n.T("从手机发送链接", "Send a link from a phone")).Style(s.FontSize(tvBody+1), s.FontWeight(700), s.TextColor(p.ink))
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(i18n.T("手机扫码后粘贴，不用在这里输入", "Paste it on a phone instead of typing it here")).Style(s.FontSize(tvSmall), s.TextColor(p.mute))
			})
		})
		u.tvFullLink(p, i18n.T("管理提供商", "Manage providers"))
	})
}

// tvAgo is how long ago t was, in a word: 刚刚, 5 分钟前, 3 小时前, 2 天前.
func tvAgo(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return i18n.T("刚刚", "just now")
	case d < time.Hour:
		return fmt.Sprintf(i18n.T("%d 分钟前", "%d min ago"), int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf(i18n.T("%d 小时前", "%d h ago"), int(d.Hours()))
	}
	return fmt.Sprintf(i18n.T("%d 天前", "%d days ago"), int(d.Hours()/24))
}

// ---- 设置 ----

// tvSettings is 设置: the phone's settings page first, as everything that
// takes typing is done there; the switches a TV needs; then the desktop's
// settings, every one of them.
func (u *UI) tvSettings(p *pal) {
	t := u.snap.Takeover
	tvPage("tv-settings", func() {
		tvSection(p, i18n.T("手机", "Phone"))
		open := i18n.T("打开", "Open")
		b := u.tvRow("tv-set-phone", p, i18n.T("在手机上设置", "Set up from a phone")+" · "+open).OnClick(func() { u.tvOpenFrom("tv-set-phone", true) })
		b.Children(func() {
			ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(2)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				p.word(i18n.T("在手机上设置", "Set up from a phone")).Style(s.FontSize(tvBody+1), s.FontWeight(700), s.TextColor(p.ink))
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(i18n.T("显示二维码，用手机扫码打开设置页", "Shows a code: scan it with a phone to open the settings page")).Style(s.FontSize(tvSmall), s.TextColor(p.mute))
			})
			// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(open).Style(s.FontSize(tvSmall+1), s.FontWeight(600), s.TextColor(p.ink2), s.NoWrap(true), s.NoShrink(true))
		})
		tvSection(p, i18n.T("网络", "Network"))
		tun := t.On && t.Tun.Wanted
		status, _ := u.tunStatus()
		u.tvSwitchRow(p, "tv-set-tun", "TUN", status, tun, u.pending("entry:tun"), func(on bool) error { return u.app.setTun(on) })
		u.tvSwitchRow(p, "tv-set-lan", i18n.T("共享给局域网", "Share with LAN"),
			i18n.T("同一网络的设备可以把代理设成这台电视", "Devices on the same network may use this TV as their proxy"), t.Lan, false,
			func(on bool) error { return u.app.setLan(on) })
		u.tvLook(p) // ui_tv_look.go
		u.tvNearby(p)
		// Every other option, in the TV's own pages (ui_tv_settings.go),
		// before 关于, which says only what this is.
		u.tvFullLink(p, i18n.T("全部设置", "All settings"))
		tvSection(p, i18n.T("关于", "About"))
		ui.Row().Style(s.MinHeight(64), s.Padding(10, 22), s.Gap(16), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("Bowel").Style(s.FontSize(tvBody+1), s.FontWeight(700), s.TextColor(p.ink), s.Grow(1))
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(u.snap.Version).Style(s.FontSize(tvSmall+1), s.FontFeatures("tnum"), s.TextColor(p.mute), s.NoWrap(true))
		})
	})
}

// tvSwitchRow is a setting that is on or off: the whole row turns it.
func (u *UI) tvSwitchRow(p *pal, key, label, sub string, on, busy bool, set func(bool) error) {
	b := u.tvRow(key, p, label).Role(ui.RoleSwitch).Checked(on)
	if !busy && u.app != nil {
		b.OnClick(func() {
			next := !on
			u.do(func() error { return set(next) })
		})
	}
	b.Children(func() {
		ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(2)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			p.word(label).Style(s.FontSize(tvBody+1), s.FontWeight(700), s.TextColor(p.ink))
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			shimmer(ui.Text(sub).Style(s.FontSize(tvSmall), s.TextColor(p.mute), s.SingleLine(true), s.Ellipsis("…")), busy, p)
		})
		word := i18n.T("关", "Off")
		if on {
			word = i18n.T("开", "On")
		}
		// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(word).Style(s.FontSize(tvSmall+1), s.FontWeight(700), s.TextColor(p.ink2), s.NoWrap(true), s.NoShrink(true))
		// Bowel's switch, as the phone's switch rows draw it.
		pos := float32(0)
		if on {
			pos = 1
		}
		// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
		tvSwitchFace(ui.Box().Key("knob").Size(54, 32).Style(s.NoShrink(true)).AccessHidden(true), p, b.Animate("knob", pos, 160*time.Millisecond))
	})
}
