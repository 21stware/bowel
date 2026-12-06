package main

// The TV's 活动, 提供商 and 设置 (ui_tv_shell.go): what reads across a room
// and what a remote can do, each ending in the desktop's page for the rest.

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// tvRow is a row of a TV page's list that the remote lands on: large,
// rounded, filled; OK presses it.
func (u *UI) tvRow(c *ui.Context, key string, p *pal, label string) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Row().MinHeight(64).Padding(10, 22).Gap(16).Radius(p.r(tvCardR)).AlignItems(ui.Center).
		Margin(0, 0, 10, 0).Background(p.card).Label(label)
	u.tvRefocus(b, key)
	return tvLift(b, p, 1.02)
}

// tvLine is a row that only says something: no focus lands on it.
func tvLine(c *ui.Context, p *pal) ui.Element {
	return ui.Row(c).MinHeight(46).Padding(6, 4).Gap(14).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(p.hair2)
}

// tvPage is a TV page's body: a column that scrolls, in from the sides.
func tvPage(c *ui.Context, key string, body func()) {
	ui.Scroll(c.Key(key)).Fill().Padding(4, tvX, tvTop, tvX).Children(body)
}

// ---- 活动 ----

// tvActivity is 活动: who is online through Bowel and how fast, and what
// just went out, side by side; then the desktop's page with every
// connection.
func (u *UI) tvActivity(c *ui.Context, p *pal) {
	t := u.tick
	tvPage(c, "tv-activity", func() {
		// The numbers now, set large in a row, a hairline between them.
		ui.Row(c).Margin(10, 0, 4, 0).Padding(4, 0, 18, 0).BorderWidth(0, 0, 1, 0).BorderColor(p.hair2).Children(func() {
			fail := p.ink
			if t.Failed > 0 {
				fail = p.signal
			}
			for i, n := range []struct {
				label, value string
				col          ui.Color
			}{
				{i18n.T("下载", "Down"), fmtRate(t.Down), p.ink},
				{i18n.T("上传", "Up"), fmtRate(t.Up), p.ink},
				{i18n.T("连接", "Connections"), fmt.Sprint(t.Active), p.ink},
				{i18n.T("失败", "Failed"), fmt.Sprint(t.Failed), fail},
			} {
				cell := ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Padding(0, 0, 0, 20)
				if i > 0 {
					cell.BorderWidth(0, 0, 0, 1).BorderColor(p.hair2)
				} else {
					cell.Padding(0, 0, 0, 2)
				}
				cell.Children(func() {
					ui.Text(c, n.label).FontSize(tvSmall).TextColor(p.mute).NoWrap()
					disp(ui.Text(c, n.value), p).FontSize(32).FontWeight(700).FontFeatures("tnum").TextColor(n.col).NoWrap()
				})
			}
		})
		ui.Row(c).Gap(tvGap * 2).AlignItems(ui.Start).Children(func() {
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Children(func() {
				tvSection(c, p, i18n.T("谁在用", "Who's using it"))
				if len(t.Apps) == 0 {
					ui.Text(c, i18n.T("现在没有经过 Bowel 的连接", "No connections go through Bowel now")).FontSize(tvBody).TextColor(p.mute)
				}
				top := int64(1)
				for _, a := range t.Apps {
					top = max(top, a.Down+a.Up)
				}
				for i, a := range t.Apps {
					if i == 8 {
						break
					}
					rc := p.routeColor(a.Route)
					ui.Column(c).Gap(6).Padding(10, 4).BorderWidth(0, 0, 1, 0).BorderColor(p.hair2).Children(func() {
						ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
							ui.Box(c).Size(10, 10).Radius(3).Background(rc).Shrink(0)
							ui.Text(c, appName(a.App)).FontSize(tvBody).FontWeight(600).TextColor(p.ink).SingleLine().Ellipsis("…").Grow(1).Basis(0).MinWidth(0)
							ui.Text(c, fmtRate(a.Down)).FontSize(tvSmall + 1).FontWeight(600).FontFeatures("tnum").TextColor(p.ink2).NoWrap().Shrink(0)
						})
						// Its share of what goes through now, in its group's color.
						ui.Box(c).Height(3).Radius(2).Background(p.hair2).Children(func() {
							ui.Box(c).Height(3).Radius(2).Background(rc).WidthPercent(float32(max(2, 100*(a.Down+a.Up)/top)))
						})
					})
				}
			})
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Children(func() {
				tvSection(c, p, i18n.T("刚刚", "Just now"))
				if len(t.Events) == 0 {
					ui.Text(c, i18n.T("还没有新的连接", "No new connections yet")).FontSize(tvBody).TextColor(p.mute)
				}
				for i, e := range t.Events {
					if i == 8 {
						break
					}
					tvLine(c, p).Children(func() {
						ui.Text(c, e.Time.Format("15:04")).FontSize(tvSmall).FontFeatures("tnum").TextColor(p.faint).NoWrap().Shrink(0)
						col := p.ink
						if e.Failed {
							col = p.signal
						}
						ui.Text(c, e.Text).FontSize(tvSmall + 1).TextColor(col).SingleLine().Ellipsis("…").Grow(1).Basis(0).MinWidth(0)
					})
				}
			})
		})
		u.tvFullLink(c, p, i18n.T("全部连接与日志", "All connections and the log"))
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
func (u *UI) tvProviders(c *ui.Context, p *pal) {
	if len(u.snap.Providers) == 0 {
		tvPage(c, "tv-providers", func() {
			u.tvEmpty(c, p)
		})
		return
	}
	tvPage(c, "tv-providers", func() {
		tvSection(c, p, i18n.T("节点来源", "Node sources"))
		for _, pv := range u.snap.Providers {
			pv := pv
			busy := u.pending("provider:" + pv.ID)
			say := fmt.Sprintf(i18n.T("%d 个节点", "%d nodes"), pv.Nodes)
			if !pv.UpdatedAt.IsZero() {
				say += " · " + fmt.Sprintf(i18n.T("%s更新", "updated %s"), tvAgo(pv.UpdatedAt))
			}
			b := u.tvRow(c, "tv-prov:"+pv.ID, p, pv.Name+" · "+i18n.T("更新", "Update"))
			if !busy && u.app != nil && pv.Kind != "file" {
				b.OnClick(func() { u.do(func() error { return u.app.updateProvider(bg(), pv.ID) }) })
			}
			b.Children(func() {
				ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
					p.word(c, pv.Name).FontSize(tvBody + 1).FontWeight(700).TextColor(p.ink).SingleLine().Ellipsis("…")
					col := p.mute
					if pv.Error != "" {
						say, col = pv.Error, p.signal
					}
					ui.Text(c, say).FontSize(tvSmall).TextColor(col).SingleLine().Ellipsis("…")
				})
				if pv.Kind != "file" {
					shimmer(ui.Text(c, i18n.T("更新", "Update")).FontSize(tvSmall+1).FontWeight(600).TextColor(p.ink2).NoWrap().Shrink(0), busy, p)
				}
			})
		}
		b := u.tvRow(c, "tv-prov-add", p, i18n.T("从手机发送链接", "Send a link from a phone")).OnClick(func() { u.tvOpenFrom("tv-prov-add", false) })
		b.Children(func() {
			ui.Text(c, "+").FontSize(26).FontWeight(300).TextColor(p.ink2).Shrink(0).Width(22)
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
				p.word(c, i18n.T("从手机发送链接", "Send a link from a phone")).FontSize(tvBody + 1).FontWeight(700).TextColor(p.ink)
				ui.Text(c, i18n.T("手机扫码后粘贴，不用在这里输入", "Paste it on a phone instead of typing it here")).FontSize(tvSmall).TextColor(p.mute)
			})
		})
		u.tvFullLink(c, p, i18n.T("管理提供商", "Manage providers"))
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
func (u *UI) tvSettings(c *ui.Context, p *pal) {
	t := u.snap.Takeover
	tvPage(c, "tv-settings", func() {
		tvSection(c, p, i18n.T("手机", "Phone"))
		open := i18n.T("打开", "Open")
		b := u.tvRow(c, "tv-set-phone", p, i18n.T("在手机上设置", "Set up from a phone")+" · "+open).OnClick(func() { u.tvOpenFrom("tv-set-phone", true) })
		b.Children(func() {
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
				p.word(c, i18n.T("在手机上设置", "Set up from a phone")).FontSize(tvBody + 1).FontWeight(700).TextColor(p.ink)
				ui.Text(c, i18n.T("显示二维码，用手机扫码打开设置页", "Shows a code: scan it with a phone to open the settings page")).FontSize(tvSmall).TextColor(p.mute)
			})
			ui.Text(c, open).FontSize(tvSmall + 1).FontWeight(600).TextColor(p.ink2).NoWrap().Shrink(0)
		})
		tvSection(c, p, i18n.T("网络", "Network"))
		tun := t.On && t.Tun.Wanted
		status, _ := u.tunStatus()
		u.tvSwitchRow(c, p, "tv-set-tun", "TUN", status, tun, u.pending("entry:tun"), func(on bool) error { return u.app.setTun(on) })
		u.tvSwitchRow(c, p, "tv-set-lan", i18n.T("共享给局域网", "Share with LAN"),
			i18n.T("同一网络的设备可以把代理设成这台电视", "Devices on the same network may use this TV as their proxy"), t.Lan, false,
			func(on bool) error { return u.app.setLan(on) })
		u.tvLook(c, p) // ui_tv_look.go
		u.tvNearby(c, p)
		// Every other option, in the TV's own pages (ui_tv_settings.go),
		// before 关于, which says only what this is.
		u.tvFullLink(c, p, i18n.T("全部设置", "All settings"))
		tvSection(c, p, i18n.T("关于", "About"))
		ui.Row(c).MinHeight(64).Padding(10, 22).Gap(16).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Bowel").FontSize(tvBody + 1).FontWeight(700).TextColor(p.ink).Grow(1)
			ui.Text(c, u.snap.Version).FontSize(tvSmall + 1).FontFeatures("tnum").TextColor(p.mute).NoWrap()
		})
	})
}

// tvSwitchRow is a setting that is on or off: the whole row turns it.
func (u *UI) tvSwitchRow(c *ui.Context, p *pal, key, label, sub string, on, busy bool, set func(bool) error) {
	b := u.tvRow(c, key, p, label).Role(ui.RoleSwitch).Checked(on)
	if !busy && u.app != nil {
		b.OnClick(func() {
			next := !on
			u.do(func() error { return set(next) })
		})
	}
	b.Children(func() {
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
			p.word(c, label).FontSize(tvBody + 1).FontWeight(700).TextColor(p.ink)
			shimmer(ui.Text(c, sub).FontSize(tvSmall).TextColor(p.mute).SingleLine().Ellipsis("…"), busy, p)
		})
		word := i18n.T("关", "Off")
		if on {
			word = i18n.T("开", "On")
		}
		ui.Text(c, word).FontSize(tvSmall + 1).FontWeight(700).TextColor(p.ink2).NoWrap().Shrink(0)
		// Bowel's switch, as the phone's switch rows draw it.
		pos := float32(0)
		if on {
			pos = 1
		}
		tvSwitchFace(ui.Box(c.Key("knob")).Size(54, 32).Shrink(0).AccessHidden(true), p, b.Animate("knob", pos, 160*time.Millisecond))
	})
}
