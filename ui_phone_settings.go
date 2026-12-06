package main

// 手机上的设置 tab：首页是分组列表和搜索，一行推进一个二级页（外壳的
// phonePage / phonePush，ui_phone_shell.go）。各页的正文就是桌面设置
// 窗口的那几节（generalSection 等），它们的 optRow / optSwitch / optSeg
// 在手机宽度下自己换成 52 高的行和底部面板（ui_settings.go）。只在
// onPhone(c) 时画；桌面宽度下这里的东西都用不到。设计稿：
// prototype/mobile-v2.html 的 settings()。

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

func init() {
	phoneSettingsTab = (*UI).phoneSettingsHome
	phonePage("/settings/sec/{id}", func(u *UI, c *ui.Context, p *pal, r *ui.Route) {
		u.phoneSettingsPage(c, p, r, r.Param("id"))
	})
}

// phoneListRow 是设置首页上的一行：图标、标题和说明、右边的值、›。
func phoneListRow(c *ui.Context, p *pal, key string, icon *ui.SVG, title, sub, value string) ui.Element {
	return phoneRow(c.Key(key), p).FillWidth().Label(title).Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(20, 20).Shrink(0).TextColor(p.ink2)
		}
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
			p.word(c, title).FontSize(16).FontWeight(500).TextColor(p.ink)
			if sub != "" {
				ui.Text(c, sub).FontSize(13).TextColor(p.mute).MaxLines(2).Ellipsis("…")
			}
		})
		if value != "" {
			ui.Text(c, value).FontSize(15).TextColor(p.mute).NoWrap().Ellipsis("…").Shrink(1).MaxWidthPercent(45)
		}
		phoneChevron(c, p.faint, false)
	})
}

// phoneBtn 是 44 高的按钮；primary 填主题色。
func phoneBtn(c *ui.Context, p *pal, label string, primary bool) ui.Element {
	rad := p.r(12)
	b := ui.ButtonBase(c).Row().Height(phoneTap).Padding(0, 16).AlignItems(ui.Center).Justify(ui.Center).Radius(rad).Label(label).Shrink(0)
	col := p.ink
	if primary {
		lit(b.Background(p.accent), p)
		col = p.onAccent
	} else {
		b.Border(1, p.hair)
	}
	if b.Pressed() {
		if primary {
			b.Opacity(0.8)
		} else {
			b.Background(p.hair2)
		}
	}
	// As the desktop's pill: the skin's adornments, and capitals or a
	// monospace a size smaller so a label stays one line.
	size := float32(15)
	if (p.caps || p.mono()) && latin(label) {
		size = 14
	}
	return b.Children(func() {
		adorn(c, p, "round-button", rad)
		if primary {
			adorn(c, p, "primary-button", rad)
		}
		p.word(c, label).FontSize(size).FontWeight(600).TextColor(col).NoWrap()
	})
}

// phoneBtnSmall 是放在一行里的次要按钮：34 高、描边，不和这一行的主角
// 抢眼（首页出口那一行上的「换节点」）。
func phoneBtnSmall(c *ui.Context, p *pal, label string) ui.Element {
	rad := p.r(10)
	b := ui.ButtonBase(c).Row().Padding(0, 12).AlignItems(ui.Center).Justify(ui.Center).Label(label).Shrink(0)
	fill := ui.Color{}
	if b.Pressed() {
		fill = p.hair2
	}
	touchFace(b, ctlTouchFace, fill, p.hair, 1, rad)
	size := float32(13)
	if (p.caps || p.mono()) && latin(label) {
		size = 12
	}
	return b.Children(func() {
		adorn(c, p, "round-button", rad)
		p.word(c, label).FontSize(size).FontWeight(600).TextColor(p.ink).NoWrap()
	})
}

// dialogW 是对话框内容的宽：桌面是 w；手机上不超过屏幕宽减去对话框的
// 边距，免得伸出屏幕。
func dialogW(c *ui.Context, w float32) float32 {
	if !onPhone(c) {
		return w
	}
	sw, _ := c.Size()
	return max(200, min(w, sw-2*phoneX-48))
}

// phoneSheets 是各个面板开着没有，按 key 记；只在主线程读写。
var phoneSheets = map[string]*bool{}

func phoneSheetOpen(key string) *bool {
	b := phoneSheets[key]
	if b == nil {
		b = new(bool)
		phoneSheets[key] = b
	}
	return b
}

// phoneChoice 是手机上的单选：一个显示当前值和 › 的按钮，点了从底部拉出
// 外壳的 phonePick，当前项打勾，点一项就关。set 收到新选中的序号。
func phoneChoice(c *ui.Context, p *pal, key, title string, labels []string, sel int, set func(int)) ui.Element {
	open := phoneSheetOpen("pick:" + key)
	cur := ""
	if sel >= 0 && sel < len(labels) {
		cur = labels[sel]
	}
	b := ui.ButtonBase(c.Key(key)).Row().MinHeight(phoneTap).Padding(0, 4, 0, 10).Gap(4).AlignItems(ui.Center).Radius(p.r(8)).
		Label(title + ", " + cur).Shrink(1).MinWidth(0)
	if b.Pressed() {
		b.Background(p.hair2)
	}
	b.OnClick(func() { *open = true }).Children(func() {
		p.word(c, cur).FontSize(15).TextColor(p.mute).NoWrap().Ellipsis("…").Shrink(1).MinWidth(0)
		phoneChevron(c, p.faint, false)
	})
	opts := make([]phoneOpt, len(labels))
	for i, l := range labels {
		opts[i] = phoneOpt{ID: fmt.Sprint(i), Label: l}
	}
	phonePick(c, p, open, title, opts, fmt.Sprint(sel), func(id string) {
		var i int
		fmt.Sscan(id, &i)
		set(i)
	})
	return b
}

// phoneAction 是操作菜单里的一项。
type phoneAction struct {
	label  string
	sub    string
	danger bool
	off    bool
	run    func()
}

// phoneActions 是操作菜单：外壳的 phoneSheet 里一行一项，危险的红字、
// 放最后、前面隔一条 8 高的色带。点一项就关并执行。
func phoneActions(c *ui.Context, p *pal, open *bool, title, sub string, acts []phoneAction) {
	phoneSheet(c, p, open, title, sub, func() {
		band := false
		for i, a := range acts {
			if a.danger && !band && i > 0 {
				band = true
				ui.Box(c).Height(8).FillWidth().Background(p.paper2)
			} else if i > 0 {
				phoneRule(c, p)
			}
			col := p.ink
			switch {
			case a.off:
				col = p.faint
			case a.danger:
				col = p.signal
			}
			a := a
			r := phoneRow(c.Key(i), p).FillWidth().Label(a.label).Disabled(a.off)
			r.OnClick(func() {
				if a.off {
					return
				}
				*open = false
				if a.run != nil {
					a.run()
				}
			}).Children(func() {
				ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
					p.word(c, a.label).FontSize(16).TextColor(col)
					if a.sub != "" {
						ui.Text(c, a.sub).FontSize(13).TextColor(p.mute).MaxLines(2).Ellipsis("…")
					}
				})
			})
		}
	})
}

// phonePicked 是面板里刚选中、还没交给 optSeg 的序号：面板画在浮层里，
// 点击在 optSeg 返回之后才到，下一帧再交出去。
var phonePicked = map[string]int{}

// optSeg 是设置里的单选：桌面是一排分段（actSeg），手机是 phoneChoice。
// 返回这一帧改没改。
func optSeg(c *ui.Context, p *pal, key, title string, sel *int, labels []string) bool {
	if optTV || onPhone(c) {
		changed := false
		if v, ok := phonePicked[key]; ok {
			delete(phonePicked, key)
			if v >= 0 && v < len(labels) && v != *sel {
				*sel, changed = v, true
			}
		}
		if optTV { // the TV's list, at the right (ui_tv_settings.go)
			optTVUI.tvChoiceBtn(c, p, key, title, labels, *sel, func(i int) { phonePicked[key] = i })
		} else {
			phoneChoice(c, p, key, title, labels, *sel, func(i int) { phonePicked[key] = i })
		}
		return changed
	}
	return actSeg(c.Key(key), p, sel, labels).Changed()
}

// phoneSwitch 是手机上的开关行：整行都能点，至少 52 高，右边一个 51×31
// 的开关。
func (u *UI) phoneSwitch(c *ui.Context, p *pal, key, title, desc string, val, off bool, set func(bool)) {
	if !optMatch(title, desc) {
		return
	}
	b := ui.ButtonBase(c.Key(key)).Row().FillWidth().MinHeight(phoneRowH).Padding(10, 0).Gap(12).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(p.hair2).Role(ui.RoleSwitch).Label(title).Checked(val).Disabled(off)
	if b.Pressed() && !off {
		b.Background(p.hair2)
	}
	target := float32(0)
	if val {
		target = 1
	}
	pos := b.Animate("knob", target, 180*time.Millisecond)
	b.OnClick(func() {
		if !off {
			set(!val)
		}
	}).Children(func() {
		optLabel(c, p, title, desc).Grow(1).Basis(0).MinWidth(0)
		phoneSwitchMark(c, p, pos, off)
	})
}

// phoneSwitchMark 画开关本身（不接点击，点击归它所在的行）；pos 0 关 1 开。
// 样子与桌面的 switchOf 相同（switchFace），只是大到手指好认。
func phoneSwitchMark(c *ui.Context, p *pal, pos float32, off bool) ui.Element {
	return switchFace(ui.Box(c).Size(51, 31).Shrink(0).AccessHidden(true), p, pos, off)
}

// ---- 设置 tab ----

// phoneSays is s, written for a Mac, as a phone says it: i18n has made the
// Mac the computer off macOS (internal/i18n/computer.go); on Android the
// computer is the phone.
func phoneSays(s string) string {
	if !onAndroid {
		return s
	}
	return phoneWords.Replace(s)
}

var phoneWords = strings.NewReplacer("电脑", "手机", "電腦", "手機", "パソコン", "スマホ", "computer", "phone", "Computer", "Phone")

// startHiddenDesc is what 静默启动 does.
func startHiddenDesc() string {
	if onAndroid {
		return i18n.T("开机启动时只在后台运行，不打开界面", "When opened at startup, run in the background without opening the app")
	}
	return i18n.T("开机启动时只留在菜单栏，不打开窗口", "When opened at login, stay in the menu bar without a window")
}

// phoneSectionValue 是设置首页上一页的那一行右边显示的值。
func (u *UI) phoneSectionValue(id string) string {
	s := u.shownSettings()
	switch id {
	case "general":
		return i18n.Names[s.Language]
	case "look":
		return skinByID(s.Skin).name()
	case "inbound":
		return fmt.Sprint(s.MixedPort)
	case "dns":
		if !s.DNS && u.snap.Takeover.Tun.Status != "on" {
			return i18n.T("系统", "System")
		}
		return s.DNSMode
	case "tun":
		// What the TUN setting does, said beside 接管: on while taking over,
		// else used the next time it does — not "on" under a switched-off VPN.
		if !s.Tun {
			return i18n.T("已关闭", "Off")
		}
		if u.snap.Takeover.On {
			return i18n.T("生效中", "In use")
		}
		return i18n.T("接管时使用", "Used when on")
	case "core":
		cs := u.snap.Core
		if cs.Version != "" {
			return cs.Version
		}
		return coreStateWord(cs.State)
	case "about":
		return u.snap.Version
	case "tailnet":
		return tailnetStateWord(u.tailnetNow(s.Tailnet), u.snap.Core.State == "running")
	}
	return ""
}

// phoneSettingsToasts 说出设置攒下的提示：手机上没有设置窗口来说它们。
func (u *UI) phoneSettingsToasts(c *ui.Context) {
	for _, m := range u.set.toasts {
		c.Toast(m)
	}
	u.set.toasts = nil
}

// phoneSettingsHome 是设置 tab：大标题、分组列表，搜索在最下面（单手够得
// 到）；搜索时列出相符的选项，像桌面一样能直接改。
func (u *UI) phoneSettingsHome(c *ui.Context, p *pal) {
	u.phoneSettingsList(c, p, u.phoneOpenSection, true)
}

// phoneSettingsList 是设置首页的正文；open 打开一页，main 说它在主窗口
// 的 tab 里（有接管、路由与规则；首次引导时的设置窗口里没有）。
func (u *UI) phoneSettingsList(c *ui.Context, p *pal, open func(id string), main bool) {
	u.phoneSettingsToasts(c)
	words := searchWords(u.set.query)
	ui.Column(c).Fill().Background(p.paper).Children(func() {
		ui.Row(c).Shrink(0).AlignItems(ui.Center).Padding(0, phoneX, 0, 0).Children(func() {
			phoneTitle(c, p, i18n.T("设置", "Settings")).Grow(1)
			if busy := u.pending("settings"); busy {
				shimmer(ui.Text(c, i18n.T("正在应用…", "Applying…")).FontSize(13).FontWeight(500).TextColor(p.mute), busy, p)
			}
		})
		ui.Scroll(c.Key("phone-set")).Grow(1).Basis(0).MinHeight(0).Padding(0, 0, space5, 0).Children(func() {
			if len(words) > 0 {
				ui.Column(c).Padding(0, phoneX).Children(func() { u.searchResults(c, p, words) })
				return
			}
			if main {
				// 路由组 and 提供商 are not settings: the board's 分组策略 and the
				// 提供商 tab have them.
				u.phoneTakeover(c, p)
			}
			for gi, g := range settingsGroups {
				if g.zh != "" {
					phoneSec(c, p, i18n.T(g.zh, g.en))
				} else {
					ui.Box(c).Height(space4)
				}
				ui.Column(c.Key(gi)).Children(func() {
					for i, s := range groupSections(g.ids) {
						if i > 0 {
							phoneRule(c, p)
						}
						id := s.id
						phoneListRow(c, p, "sec:"+id, s.icon, s.name(), "", u.phoneSectionValue(id)).OnClick(func() { open(id) })
					}
				})
			}
			cs := u.snap.Core
			ui.Row(c).Gap(space2).Padding(space5, phoneX, 0, phoneX).AlignItems(ui.Center).Children(func() {
				col := p.faint
				switch cs.State {
				case "running":
					col = p.good
				case "error":
					col = p.signal
				case "starting":
					col = p.warn
				}
				ui.Box(c).Size(7, 7).Radius(p.r(4)).Background(col).Shrink(0)
				ver := "mihomo"
				if cs.Version != "" {
					ver += " " + cs.Version
				}
				ui.Text(c, ver+" · "+coreStateWord(cs.State)).FontSize(13).TextColor(p.mute)
			})
		})
		// The search at the bottom, within a thumb's reach: on the tab bar,
		// and on the keyboard while it is up (the root keeps above it, and
		// the tab bar hides). What it finds lists in the page above it.
		ui.Row(c).Shrink(0).Padding(space2, phoneX, space2, phoneX).Background(p.paper).BorderWidth(1, 0, 0, 0).BorderColor(p.hair2).Children(func() {
			ui.SearchField(c.Key("find"), &u.set.query).Bind(&u.set.findH).Height(phoneTap).FontSize(15).
				Placeholder(i18n.T("搜索设置", "Search settings")).Label(i18n.T("搜索设置", "Search settings")).Grow(1).Basis(0).MinWidth(0)
		})
	})
}

// phoneTakeover 是设置首页最上面的「接管」：VPN（TUN）的总开关，和代理
// 页上的那个是同一个。
func (u *UI) phoneTakeover(c *ui.Context, p *pal) {
	phoneSec(c, p, i18n.T("接管", "Takeover"))
	on := u.snap.Takeover.On
	sub := i18n.T("已关闭", "Off")
	if on {
		sub = i18n.T("生效中", "On")
	}
	title := "VPN"
	if !onAndroid {
		title = i18n.T("接管流量", "Take over traffic")
	}
	ui.Column(c).Padding(0, phoneX).Children(func() {
		u.phoneSwitch(c, p, "takeover", title, sub, on, u.pending("takeover"), func(v bool) {
			if u.app != nil {
				u.do(func() error { return u.app.setTakeover(v) })
			}
		})
	})
}

// phoneShowSection 是从搜索结果跳到一页：在设置窗口里（首次引导时）换到
// 那一页，在设置 tab 里推进它。
func (u *UI) phoneShowSection(id string) {
	if u.set.win.Load() != nil {
		u.set.winSec = id
		return
	}
	u.phonePush("/settings/sec/" + id)
}

// phoneOpenSection 推进设置的一页。
func (u *UI) phoneOpenSection(id string) {
	u.set.section, u.set.lit = id, nil
	u.phonePush("/settings/sec/" + id)
}

// phoneSettingsPage 是设置的一页：桌面设置窗口那一节的正文，在一个滚动里。
func (u *UI) phoneSettingsPage(c *ui.Context, p *pal, r *ui.Route, id string) {
	sec := sectionByID(id)
	r.Title(sec.name())
	if u.phoneShown(r) {
		u.phoneSettingsToasts(c)
	}
	ui.Scroll(c.Key("phone-sec:"+id)).Grow(1).Basis(0).MinHeight(0).Padding(0, phoneX, space5, phoneX).Children(func() {
		if busy := u.pending("settings"); busy {
			shimmer(ui.Text(c, i18n.T("正在应用…", "Applying…")).FontSize(13).FontWeight(500).TextColor(p.mute), busy, p).Padding(0, 0, space2, 0)
		}
		optLit = u.set.lighting(sec.id)
		defer func() { optLit = nil }()
		ui.Column(c).Children(func() { sec.body(u, c, p, u.shownSettings()) })
	})
}

// ---- 设置窗口（首次引导时） ----

// phoneSettingsWindow 是手机上单独打开的设置窗口：首次引导的「设置」开的
// 就是它（那时还没有底部 tab）。首页和各页同设置 tab，自己管推进和返回：
// u.set.winSec 是打开的那一页，"" 是首页。
func (u *UI) phoneSettingsWindow(c *ui.Context, p *pal) {
	top, _, bottom, _ := c.SafeArea()
	ui.Column(c).Absolute().Fill().Background(p.paper).Padding(top, 0, 0, 0).Children(func() {
		ui.Row(c).Height(52).Shrink(0).Padding(0, phoneX, 0, 4).Gap(4).AlignItems(ui.Center).Children(func() {
			back := ui.ButtonBase(c.Key("back")).Size(phoneTap, phoneTap).Radius(p.r(22)).AlignItems(ui.Center).Justify(ui.Center).
				Label(i18n.T("返回", "Back")).OnClick(func() {
				if u.set.winSec != "" {
					u.set.winSec = ""
				} else {
					u.closeWin(&u.set.win)
				}
			})
			if back.Pressed() {
				back.Background(p.hair2)
			}
			back.Children(func() { phoneChevron(c, p.ink, true) })
			title := ""
			if u.set.winSec != "" {
				title = sectionByID(u.set.winSec).name()
			}
			p.word(c, title).FontSize(17).FontWeight(650).TextColor(p.ink).SingleLine().Ellipsis("…").Grow(1).Shrink(1).MinWidth(0)
		})
		if u.set.winSec == "" {
			ui.Column(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
				u.phoneSettingsList(c, p, func(id string) { u.set.section, u.set.lit, u.set.winSec = id, nil, id }, false)
			})
			return
		}
		sec := sectionByID(u.set.winSec)
		ui.Scroll(c.Key("win-sec:"+sec.id)).Grow(1).Basis(0).MinHeight(0).Padding(0, phoneX, space5+bottom, phoneX).Children(func() {
			optLit = u.set.lighting(sec.id)
			defer func() { optLit = nil }()
			ui.Column(c).Children(func() { sec.body(u, c, p, u.shownSettings()) })
		})
	})
}
