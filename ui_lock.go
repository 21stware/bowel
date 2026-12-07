package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

// The exit lock: a route group whose traffic leaves by a node or not at
// all. Takeover's switch keeps its meaning; a locked group's traffic is
// refused while it is off, and never goes direct for want of a node.

var lockIcon = icon(`<rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V7a4 4 0 0 1 8 0v4"/>`)

// lockSay is what the lock does, in one line.
func lockSay() string {
	return i18n.T("只走节点；走不了就断开，不改走直连", "Only through a node; if none can carry it, it's cut, never sent direct")
}

// refusedSay is why a locked group's connections fail now.
func refusedSay() string {
	return i18n.T("接管已关闭，这个路由组走系统代理的连接被拦下", "Takeover is off, so this group's connections through the system proxy are refused")
}

// proxyOnlySay is what the lock cannot do without TUN.
func proxyOnlySay() string {
	return i18n.T("没开 TUN 时，出口锁定只管得住跟随系统代理的程序；不读系统代理的命令行工具、SDK 和应用仍会直连", "Without TUN the exit lock only holds programs that follow the system proxy; command-line tools, SDKs and apps that ignore it still go direct")
}

// lockNow is how a locked group's lock stands when that is not simply
// "held": a word for its chip, a sentence for its row and tooltip. Both
// are "" while it goes by a node as set.
func lockNow(r RouteView) (word, say string) {
	switch {
	case !r.Locked:
	case r.Unheld:
		return i18n.T("现在没有守住", "Not holding now"), unheldSay()
	case r.Refused:
		return i18n.T("接管已关，正在拦下", "Takeover off, refusing"), refusedSay()
	case r.Broken != "" && !r.Direct:
		return i18n.T("没有可用节点，正在拦下", "No usable node, refusing"), lockedOutSay()
	}
	return "", ""
}

// lockMark is the lock beside a group's name: quiet while the group goes by
// a node, in the signal color while its traffic is refused or the lock
// does not hold.
func lockMark(p *pal, r RouteView, size float32) ui.Element {
	col, tip := p.mute, i18n.T("出口锁定：", "Exit lock: ")+lockSay()
	if _, say := lockNow(r); say != "" {
		col, tip = p.signal, say
	}
	// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	return ui.Icon(lockIcon).Size(size, size).Style(style.NoShrink(true), style.TextColor(col)).Tooltip(tip).Label(tip)
}

// anyLocked says whether a group shown has the lock.
func (u *UI) anyLocked() bool {
	for _, r := range u.snap.Routes {
		if r.Locked {
			return true
		}
	}
	return false
}

// setLocked turns group rid's lock on or off. The first lock is said
// before it is put on; the ones after it are a click.
func (u *UI) setLocked(rid string, on bool) {
	if on && !u.anyLocked() && u.lockAsk == "" {
		u.lockAsk = rid
		return
	}
	u.lockAsk = ""
	u.changeRouting(func(s *settings.Settings) { s.Routing.SetLocked(rid, on) }, func() { u.app.closeRoute(rid) })
}

// lockChip is the lock's choice in a group's detail, after 走节点 and
// 直接连接, as tall as they are: chosen while the group is locked.
func (u *UI) lockChip(p *pal, rid string) {
	if u.snap.Imported != nil || !routes.Lockable(rid) {
		return
	}
	r := u.route(rid)
	on := u.shownSettings().Routing.Locked(rid)
	sub, subCol := i18n.T("只走节点，不改走直连", "Node only, never direct"), p.mute
	tip := lockSay()
	if word, say := lockNow(r); on && word != "" {
		sub, subCol, tip = word, p.signal, say
	} else if on {
		sub = i18n.T("已锁定 · 走不了就断开", "Locked · cut if no node")
	}
	// TODO(mygo 1.0): .Radius(p.r(8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key("lock").Style(style.Direction(style.Vertical), style.Gap(1), style.NoShrink(true), style.Padding(9, 12), style.Radius(p.r(8)), style.Align(style.Start)).
		Label(i18n.T("出口锁定", "Exit lock")).Tooltip(tip)
	switch {
	case on && p.brackets():
		// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
		picked(b.Border(1, p.hair), p, on)
	case on:
		// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
		b.Border(1.5, p.ink)
	default:
		// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
		b.Border(1, p.hair)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if b.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			b.Background(p.hover)
		}
	}
	b.OnClick(func() { u.setLocked(rid, !on) }).Children(func() {
		ui.Row().Style(style.Gap(5), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(lockIcon).Size(12, 12).Style(style.NoShrink(true), style.TextColor(p.ink))
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("出口锁定", "Exit lock")).Style(style.FontSize(textRow), style.FontWeight(600), style.TextColor(p.ink), style.NoWrap(true))
		})
		// TODO(mygo 1.0): .TextColor(subCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(sub).Style(style.FontSize(11.5), style.TextColor(subCol), style.NoWrap(true))
	})
}

// lockDialog says what the first lock does before it is put on.
func (u *UI) lockDialog(p *pal) {
	if u.lockAsk == "" {
		return
	}
	open := true
	r := u.route(u.lockAsk)
	// TODO(mygo 1.0): ui.Modal takes a signal in 1.0, not a pointer: keep open in a *ui.Signal and pass it
	// TODO(mygo 1.0): ui.Modal is gone: use ui.Dialog(open, func(panel ui.Element) { … })
	ui.Modal(&open, func() {
		ui.Column().Style(style.Gap(10), style.Width(dialogW(420))).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			disp(ui.Text(i18n.T("锁定「", "Lock the exit of ")+r.Name+i18n.T("」的出口", "")), p).Style(style.FontSize(18), style.FontWeight(700), style.TextColor(p.ink))
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, line := range []string{
				i18n.T("这个路由组的流量只走节点。下面这些时候，它的连接会断开，不会改走本机网络：", "This group's traffic only goes through a node. At these times its connections are cut rather than sent over this machine's network:"),
				i18n.T("· 关闭接管时：其他流量照常直连，只有它被拦下", "· With takeover off: everything else goes direct as usual, only this is refused"),
				i18n.T("· 节点全部连不上时", "· When no node can be reached"),
				i18n.T("· 在全局或直连模式下，它仍走自己的节点", "· In global or direct mode it still goes by its own node"),
				"· " + proxyOnlySay() + i18n.T("。要全部管住，请开着 TUN", ". To hold everything, keep TUN on"),
				i18n.T("关闭接管后，或者只开了 TUN 而 TUN 没有生效时，系统代理会指向 Bowel 来守住它。退出 Bowel 后不再拦截。", "With takeover off, or with only TUN on and TUN not working, the system proxy points at Bowel to hold it. Once Bowel quits, nothing is refused."),
			} {
				// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(line).Style(style.FontSize(12.5), style.TextColor(p.ink2))
			}
			ui.Row().Style(style.Gap(8), style.Margin(4, 0, 0, 0)).Children(func() {
				rid := u.lockAsk
				// TODO(mygo 1.0): pill no longer takes a context: give the key to the element it makes with .Key
				pill(p, i18n.T("锁定", "Lock"), true).OnClick(func() {
					u.lockAsk = ""
					u.changeRouting(func(s *settings.Settings) { s.Routing.SetLocked(rid, true) }, func() { u.app.closeRoute(rid) })
				})
				// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
				btn(p, i18n.T("取消", "Cancel")).OnClick(func() { u.lockAsk = "" })
			})
		})
	}).Key("lock-ask")

	if !open {
		u.lockAsk = ""
	}
}
