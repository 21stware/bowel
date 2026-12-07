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

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

func init() {
	phoneSettingsTab = (*UI).phoneSettingsHome
	phonePage("/settings/sec/{id}", func(u *UI, p *pal, r *ui.Route) {
		u.phoneSettingsPage(p, r, r.Param("id"))
	})
}

// phoneListRow 是设置首页上的一行：图标、标题和说明、右边的值、›。
func phoneListRow(p *pal, key string, icon *ui.SVG, title, sub, value string) ui.Element {
	// TODO(mygo 1.0): phoneRow no longer takes a context: give the key to the element it makes with .Key
	return phoneRow(p).Style(style.Width(style.Fill)).Label(title).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if icon != nil {
			// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(icon).Size(20, 20).Style(style.NoShrink(true), style.TextColor(p.ink2))
		}
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			p.word(title).Style(style.FontSize(16), style.FontWeight(500), style.TextColor(p.ink))
			if sub != "" {
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(sub).Style(style.FontSize(13), style.TextColor(p.mute), style.MaxLines(2), style.Ellipsis("…"))
			}
		})
		if value != "" {
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(value).Style(style.FontSize(15), style.TextColor(p.mute), style.NoWrap(true), style.Ellipsis("…"), style.Shrink(1), style.MaxWidth(style.Percent(45)))
		}
		phoneChevron(p.faint, false)
	})
}

// phoneBtn 是 44 高的按钮；primary 填主题色。
func phoneBtn(p *pal, label string, primary bool) ui.Element {
	rad := p.r(12)
	// TODO(mygo 1.0): .Radius(rad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Style(style.Direction(style.Horizontal), style.Height(phoneTap), style.Padding(0, 16), style.Align(style.Center), style.Justify(style.Center), style.Radius(rad), style.NoShrink(true)).Label(label)
	col := p.ink
	if primary {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		lit(b.Background(p.accent), p)
		col = p.onAccent
	} else {
		// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
		b.Border(1, p.hair)
	}
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	if b.Pressed() {
		if primary {
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			b.Style(ui.LiveOpacity(0.8))
		} else {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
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
		adorn(p, "round-button", rad)
		if primary {
			adorn(p, "primary-button", rad)
		}
		// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		p.word(label).Style(style.FontSize(size), style.FontWeight(600), style.TextColor(col), style.NoWrap(true))
	})
}

// phoneBtnSmall 是放在一行里的次要按钮：34 高、描边，不和这一行的主角
// 抢眼（首页出口那一行上的「换节点」）。
func phoneBtnSmall(p *pal, label string) ui.Element {
	rad := p.r(10)
	b := ui.ButtonBase().Style(style.Direction(style.Horizontal), style.Padding(0, 12), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Label(label)
	fill := style.Color{}
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	if b.Pressed() {
		fill = p.hair2
	}
	touchFace(b, ctlTouchFace, fill, p.hair, 1, rad)
	size := float32(13)
	if (p.caps || p.mono()) && latin(label) {
		size = 12
	}
	return b.Children(func() {
		adorn(p, "round-button", rad)
		// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		p.word(label).Style(style.FontSize(size), style.FontWeight(600), style.TextColor(p.ink), style.NoWrap(true))
	})
}

// dialogW 是对话框内容的宽：桌面是 w；手机上不超过屏幕宽减去对话框的
// 边距，免得伸出屏幕。
func dialogW(w float32) float32 {
	c := ui.Current()
	if !onPhone() {
		return w
	}
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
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
func phoneChoice(p *pal, key, title string, labels []string, sel int, set func(int)) ui.Element {
	open := phoneSheetOpen("pick:" + key)
	cur := ""
	if sel >= 0 && sel < len(labels) {
		cur = labels[sel]
	}
	// TODO(mygo 1.0): .Radius(p.r(8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key(key).Style(style.Direction(style.Horizontal), style.MinHeight(phoneTap), style.Padding(0, 4, 0, 10), style.Gap(4), style.Align(style.Center), style.Radius(p.r(8)), style.Shrink(1), style.MinWidth(0)).Label(title + ", " + cur)
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	if b.Pressed() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(p.hair2)
	}
	b.OnClick(func() { *open = true }).Children(func() {
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		p.word(cur).Style(style.FontSize(15), style.TextColor(p.mute), style.NoWrap(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
		phoneChevron(p.faint, false)
	})
	opts := make([]phoneOpt, len(labels))
	for i, l := range labels {
		opts[i] = phoneOpt{ID: fmt.Sprint(i), Label: l}
	}
	phonePick(p, open, title, opts, fmt.Sprint(sel), func(id string) {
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
func phoneActions(p *pal, open *bool, title, sub string, acts []phoneAction) {
	phoneSheet(p, open, title, sub, func() {
		band := false
		for i, a := range acts {
			if a.danger && !band && i > 0 {
				band = true
				// TODO(mygo 1.0): .Background(p.paper2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Height(8), style.Width(style.Fill), style.Background(p.paper2))
			} else if i > 0 {
				phoneRule(p)
			}
			col := p.ink
			switch {
			case a.off:
				col = p.faint
			case a.danger:
				col = p.signal
			}
			a := a
			// TODO(mygo 1.0): phoneRow no longer takes a context: give the key to the element it makes with .Key
			r := phoneRow(p).Style(style.Width(style.Fill)).Label(a.label).Disabled(a.off)
			r.OnClick(func() {
				if a.off {
					return
				}
				*open = false
				if a.run != nil {
					a.run()
				}
			}).Children(func() {
				ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
					// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					p.word(a.label).Style(style.FontSize(16), style.TextColor(col))
					if a.sub != "" {
						// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(a.sub).Style(style.FontSize(13), style.TextColor(p.mute), style.MaxLines(2), style.Ellipsis("…"))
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
func optSeg(p *pal, key, title string, sel *int, labels []string) bool {
	if optTV || onPhone() {
		changed := false
		if v, ok := phonePicked[key]; ok {
			delete(phonePicked, key)
			if v >= 0 && v < len(labels) && v != *sel {
				*sel, changed = v, true
			}
		}
		if optTV { // the TV's list, at the right (ui_tv_settings.go)
			optTVUI.tvChoiceBtn(p, key, title, labels, *sel, func(i int) { phonePicked[key] = i })
		} else {
			phoneChoice(p, key, title, labels, *sel, func(i int) { phonePicked[key] = i })
		}
		return changed
	}
	// TODO(mygo 1.0): actSeg no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
	return actSeg(p, sel, labels).Changed()
}

// phoneSwitch 是手机上的开关行：整行都能点，至少 52 高，右边一个 51×31
// 的开关。
func (u *UI) phoneSwitch(p *pal, key, title, desc string, val, off bool, set func(bool)) {
	if !optMatch(title, desc) {
		return
	}
	// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key(key).Style(style.Direction(style.Horizontal), style.Width(style.Fill), style.MinHeight(phoneRowH), style.Padding(10, 0), style.Gap(12), style.Align(style.Center), style.BorderColor(p.hair2), style.BorderWidth(0, 0, 1, 0)).Role(ui.RoleSwitch).Label(title).Checked(val).Disabled(off)
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	if b.Pressed() && !off {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(p.hair2)
	}
	target := float32(0)
	if val {
		target = 1
	}
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	pos := b.Animate("knob", target, 180*time.Millisecond)
	b.OnClick(func() {
		if !off {
			set(!val)
		}
	}).Children(func() {
		optLabel(p, title, desc).Style(style.Grow(1), style.Basis(0), style.MinWidth(0))
		phoneSwitchMark(p, pos, off)
	})
}

// phoneSwitchMark 画开关本身（不接点击，点击归它所在的行）；pos 0 关 1 开。
// 样子与桌面的 switchOf 相同（switchFace），只是大到手指好认。
func phoneSwitchMark(p *pal, pos float32, off bool) ui.Element {
	return switchFace(ui.Box().Size(51, 31).Style(style.NoShrink(true)).AccessHidden(true), p, pos, off)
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

// startHiddenDesc is what 静默启动 does. Not on Android, which shows no
// such row (generalSection).
func startHiddenDesc() string {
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
func (u *UI) phoneSettingsToasts() {
	c := ui.Current()
	for _, m := range u.set.toasts {
		c.Toast(m)
	}
	u.set.toasts = nil
}

// phoneSettingsHome 是设置 tab：大标题、分组列表，搜索在最下面（单手够得
// 到）；搜索时列出相符的选项，像桌面一样能直接改。
func (u *UI) phoneSettingsHome(p *pal) {
	u.phoneSettingsList(p, u.phoneOpenSection, true)
}

// phoneSettingsList 是设置首页的正文；open 打开一页，main 说它在主窗口
// 的 tab 里（有接管、路由与规则；首次引导时的设置窗口里没有）。
func (u *UI) phoneSettingsList(p *pal, open func(id string), main bool) {
	u.phoneSettingsToasts()
	words := searchWords(u.set.query)
	// TODO(mygo 1.0): .Background(p.paper) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(p.paper)).Children(func() {
		ui.Row().Style(style.NoShrink(true), style.Align(style.Center), style.Padding(0, phoneX, 0, 0)).Children(func() {
			phoneTitle(p, i18n.T("设置", "Settings")).Style(style.Grow(1))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if busy := u.pending("settings"); busy {
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				shimmer(ui.Text(i18n.T("正在应用…", "Applying…")).Style(style.FontSize(13), style.FontWeight(500), style.TextColor(p.mute)), busy, p)
			}
		})
		ui.ScrollView().Key("phone-set").Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Padding(0, 0, space5, 0)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(words) > 0 {
				ui.Column().Style(style.Padding(0, phoneX)).Children(func() { u.searchResults(p, words) })
				return
			}
			if main {
				// 路由组 and 提供商 are not settings: the board's 分组策略 and the
				// 提供商 tab have them.
				u.phoneTakeover(p)
			}
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for gi, g := range settingsGroups {
				if g.zh != "" {
					phoneSec(p, i18n.T(g.zh, g.en))
				} else {
					ui.Box().Style(style.Height(space4))
				}
				ui.Column().Key(gi).Children(func() {
					for i, s := range groupSections(g.ids) {
						if i > 0 {
							phoneRule(p)
						}
						id := s.id
						phoneListRow(p, "sec:"+id, s.icon, s.name(), "", u.phoneSectionValue(id)).OnClick(func() { open(id) })
					}
				})
			}
			cs := u.snap.Core
			ui.Row().Style(style.Gap(space2), style.Padding(space5, phoneX, 0, phoneX), style.Align(style.Center)).Children(func() {
				col := p.faint
				switch cs.State {
				case "running":
					col = p.good
				case "error":
					col = p.signal
				case "starting":
					col = p.warn
				}
				// TODO(mygo 1.0): .Radius(p.r(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Size(7, 7).Style(style.Radius(p.r(4)), style.Background(col), style.NoShrink(true))
				ver := "mihomo"
				if cs.Version != "" {
					ver += " " + cs.Version
				}
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(ver+" · "+coreStateWord(cs.State)).Style(style.FontSize(13), style.TextColor(p.mute))
			})
		})
		// The search at the bottom, within a thumb's reach: on the tab bar,
		// and on the keyboard while it is up (the root keeps above it, and
		// the tab bar hides). What it finds lists in the page above it.
		// TODO(mygo 1.0): .Background(p.paper) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.NoShrink(true), style.Padding(space2, phoneX, space2, phoneX), style.Background(p.paper), style.BorderColor(p.hair2), style.BorderWidth(1, 0, 0, 0)).Children(func() {
			// TODO(mygo 1.0): ui.SearchField takes a signal in 1.0, not a pointer: keep u.set.query in a *ui.Signal and pass it
			// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
			ui.SearchField(&u.set.query).
				Placeholder(i18n.T("搜索设置", "Search settings")).Key("find").Bind(&u.set.findH).Style(style.Height(phoneTap), style.FontSize(15), style.Grow(1), style.Basis(0), style.MinWidth(0)).Label(i18n.T("搜索设置", "Search settings"))
		})
	})
}

// phoneTakeover 是设置首页最上面的「接管」：VPN（TUN）的总开关，和代理
// 页上的那个是同一个。
func (u *UI) phoneTakeover(p *pal) {
	phoneSec(p, i18n.T("接管", "Takeover"))
	on := u.snap.Takeover.On
	sub := i18n.T("已关闭", "Off")
	if on {
		sub = i18n.T("生效中", "On")
	}
	title := "VPN"
	if !onAndroid {
		title = i18n.T("接管流量", "Take over traffic")
	}
	ui.Column().Style(style.Padding(0, phoneX)).Children(func() {
		u.phoneSwitch(p, "takeover", title, sub, on, u.pending("takeover"), func(v bool) {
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
func (u *UI) phoneSettingsPage(p *pal, r *ui.Route, id string) {
	sec := sectionByID(id)
	r.Title(sec.name())
	if u.phoneShown(r) {
		u.phoneSettingsToasts()
	}
	ui.ScrollView().Key("phone-sec:"+id).Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Padding(0, phoneX, space5, phoneX)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if busy := u.pending("settings"); busy {
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			shimmer(ui.Text(i18n.T("正在应用…", "Applying…")).Style(style.FontSize(13), style.FontWeight(500), style.TextColor(p.mute)), busy, p).Style(style.Padding(0, 0, space2, 0))
		}
		optLit = u.set.lighting(sec.id)
		defer func() { optLit = nil }()
		ui.Column().Children(func() { sec.body(u, p, u.shownSettings()) })
	})
}

// ---- 设置窗口（首次引导时） ----

// phoneSettingsWindow 是手机上单独打开的设置窗口：首次引导的「设置」开的
// 就是它（那时还没有底部 tab）。首页和各页同设置 tab，自己管推进和返回：
// u.set.winSec 是打开的那一页，"" 是首页。
func (u *UI) phoneSettingsWindow(p *pal) {
	c := ui.Current()
	// TODO(mygo 1.0): c.SafeArea() returns a ui.Reader[ui.Insets] in 1.0: read it with Get in a binding to follow it
	top, _, bottom, _ := c.SafeArea()
	// TODO(mygo 1.0): .Background(p.paper) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(top) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Background(p.paper), style.Padding(top, 0, 0, 0)).Children(func() {
		ui.Row().Style(style.Height(52), style.NoShrink(true), style.Padding(0, phoneX, 0, 4), style.Gap(4), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .Radius(p.r(22)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			back := ui.ButtonBase().Key("back").Size(phoneTap, phoneTap).Style(style.Radius(p.r(22)), style.Align(style.Center), style.Justify(style.Center)).
				Label(i18n.T("返回", "Back")).OnClick(func() {
				if u.set.winSec != "" {
					u.set.winSec = ""
				} else {
					u.closeWin(&u.set.win)
				}
			})
			// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
			if back.Pressed() {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				back.Background(p.hair2)
			}
			back.Children(func() { phoneChevron(p.ink, true) })
			title := ""
			if u.set.winSec != "" {
				title = sectionByID(u.set.winSec).name()
			}
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			p.word(title).Style(style.FontSize(17), style.FontWeight(650), style.TextColor(p.ink), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.Shrink(1), style.MinWidth(0))
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if u.set.winSec == "" {
			ui.Column().Style(style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() {
				u.phoneSettingsList(p, func(id string) { u.set.section, u.set.lit, u.set.winSec = id, nil, id }, false)
			})
			return
		}
		sec := sectionByID(u.set.winSec)
		// TODO(mygo 1.0): .Padding(space5 + bottom) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.ScrollView().Key("win-sec:"+sec.id).Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Padding(0, phoneX, space5+bottom, phoneX)).Children(func() {
			optLit = u.set.lighting(sec.id)
			defer func() { optLit = nil }()
			ui.Column().Children(func() { sec.body(u, p, u.shownSettings()) })
		})
	})
}
