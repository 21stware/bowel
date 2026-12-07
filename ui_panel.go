package main

// The menu bar panel (L0 of docs/product-ia.md, "看一眼、改一下"): a flyout
// hanging from the tray icon. It reads the same u.snap and u.tick as the
// window; tray.go opens it, closes it and redraws it as they change.
// Nothing in it moves: it opens, changes and closes at once.
//
//	● 正常 · 全局模式               [接管]
//	  (the issue line and its action)
//	↓ 1.31 MB/s  ↑ 60 KB/s     今日 2.4 GB
//	节点
//	✓ 自动   最快 + 故障转移
//	  🇭🇰 香港 03 IPLC     当前  41 ms
//	  …the fastest nodes
//	  全部节点…                  42 个
//	模式                   规则 全局 直连
//	打开 bowel                         ⌘O
//	退出 bowel                         ⌘Q

import (
	"fmt"
	"sort"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// panelUI is the panel's state. The flyout is set and cleared on the main
// thread and read from the goroutines that redraw it.
type panelUI struct {
	win atomic.Pointer[mygo.Window] // the open flyout, nil when closed
}

const (
	panelWidth = 320
	panelNodes = 8 // the fastest nodes the panel lists
)

// panelRedraw redraws the open panel. Safe from any goroutine; queued on
// the main thread after the window's Update that changed the state.
func (u *UI) panelRedraw() {
	if fl := u.panel.win.Load(); fl != nil {
		// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
		fl.Invalidate()
	}
}

func (u *UI) panelClose() {
	if fl := u.panel.win.Load(); fl != nil {
		fl.Close()
	}
}

// panelShow closes the panel and brings the window up, changing what it
// shows first.
func (u *UI) panelShow(apply func()) {
	u.panelClose()
	if u.app == nil {
		return
	}
	if u.win != nil && apply != nil {
		u.win.Update(apply)
	}
	u.app.showWindow()
}

func panelTheme(p *pal) { applyTheme(p, true) }

func (u *UI) panelView() {
	c := ui.Current()
	defer u.watch("panel")()
	c.DisableAnimations() // switches and hovers land at once
	useLook(u.shownSettings())
	p := palette()
	panelTheme(p)
	// TODO(mygo 1.0): c.OnShortcut is gone: ui.Shortcut(mods, key, fn), for as long as the component is shown; for the keys while the focus is inside an element, el.OnShortcut(mods, key, fn)
	c.OnShortcut(ui.Cmd, ui.KeyO, func() { u.panelShow(nil) })
	c.OnShortcut(ui.Cmd, ui.KeyQ, u.askQuit)
	c.Root().Style(style.Background(style.Transparent))
	// The flyout's CornerRadius cuts it and its Shadow outlines it: no border here.
	// TODO(mygo 1.0): .Radius(p.r(12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(p.paper) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(panelWidth), style.Radius(p.r(12)), style.Background(p.paper), style.Padding(0, 0, 6, 0)).Children(func() {
		u.panelHead(p)
		u.panelIssue(p)
		u.panelUpdate(p)
		u.panelSpeed(p)
		panelRule(p)
		u.panelNodes(p)
		panelRule(p)
		u.panelMode(p)
		panelRule(p)
		u.panelCopyProxy(p)
		panelCmd(p, "open", i18n.T("打开 Bowel", "Open Bowel"), shortcutLabel("O")).OnClick(func() { u.panelShow(nil) })
		panelCmd(p, "quit", i18n.T("退出 Bowel", "Quit Bowel"), shortcutLabel("Q")).OnClick(u.askQuit)
	})
}

// panelHead: the state, the mode when it is not the usual one, and the
// one switch.
func (u *UI) panelHead(p *pal) {
	s := u.snap
	ui.Row().Style(style.Padding(14, 16, 12, 16), style.Gap(8), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): .Radius(p.r(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(u.stateColor(p)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Size(8, 8).Style(style.Radius(p.r(4)), style.Background(u.stateColor(p)))
		word := stateWord(s.State, s.Issue)
		if !s.Takeover.On {
			word = stateName(StateOff)
		}
		// While the switch applies, and while the core it started comes up,
		// the word shimmers.
		starting := u.pending("takeover") || (s.Takeover.On && s.Core.State == "starting")
		// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		shimmer(disp(ui.Text(word), p).Style(style.FontSize(textTitle), style.FontWeight(700), style.LetterSpacing(-.3), style.TextColor(p.ink)), starting, p)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if s.Takeover.On && s.Mode != "rule" {
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("· "+panelModeName(s.Mode)).Style(style.FontSize(12), style.FontWeight(500), style.TextColor(p.mute))
		}
		ui.Spacer()
		on := s.Takeover.On
		// TODO(mygo 1.0): bigToggle no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if bigToggle(p, &on).Label(i18n.T("接管", "Takeover")).Disabled(u.pending("takeover")).Changed() {
			u.do(func() error { return u.app.setTakeover(on) })
		}
	})
}

// panelIssue is the news line, with its action.
func (u *UI) panelIssue(p *pal) {
	is := u.snap.Issue
	if is == nil || !u.snap.Takeover.On {
		return
	}
	col := p.warn
	if is.Level == "error" {
		col = p.signal
	}
	// TODO(mygo 1.0): .Radius(p.r(8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(col.Alpha(.11)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("issue").Style(style.Margin(0, 10, 10, 10), style.Padding(8, 10), style.Radius(p.r(8)), style.Background(col.Alpha(.11)), style.Gap(10), style.Align(style.Start)).
		Children(func() {
			// TODO(mygo 1.0): .Radius(p.r(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Size(3, 14).Style(style.Radius(p.r(2)), style.Background(col), style.Margin(1, 0, 0, 0))
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(is.Text).Style(style.FontSize(12), style.TextColor(p.ink), style.Grow(1), style.Basis(0))
			if is.Action == "" {
				return
			}
			label, tc := is.Label, p.ink
			if is.Action == "retake" && u.pending("retake") {
				label, tc = i18n.T("正在重新接管…", "Retaking…"), p.mute
			}
			ui.ButtonBase().Key("act").Label(is.Label).OnClick(func() { u.panelIssueAction(is.Action) }).Children(func() {
				// TODO(mygo 1.0): .TextColor(tc) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(label).Style(style.FontSize(12), style.FontWeight(650), style.Underline(true), style.NoWrap(true), style.TextColor(tc))
			})
		})
}

func (u *UI) panelIssueAction(action string) {
	switch action {
	case "retake":
		if u.app != nil {
			u.do(u.app.retake)
		}
	case "take-dns":
		if u.app != nil {
			u.do(u.app.takeDNSNow)
		}
	case authorizeNet:
		if u.app != nil {
			u.do(u.app.authorizeNetsetup)
		}
	case "tun-update":
		if u.app != nil {
			u.do(u.app.updateTun)
		}
	case "activity", "providers":
		u.panelShow(func() { u.page = action })
	default:
		u.openSite(action)
	}
}

// panelSpeed: live down and up, and today's total.
func (u *UI) panelSpeed(p *pal) {
	// Not taken over, the rates still show while there is traffic to tell
	// of: an app pointed at the port passes it either way.
	if !u.snap.Takeover.On && !u.trafficSeen() {
		return
	}
	t := u.tick
	ui.Row().Style(style.Padding(0, 16, 12, 16), style.Gap(14), style.Align(style.Baseline)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, r := range []struct {
			arrow string
			v     int64
		}{{"↓", t.Down}, {"↑", t.Up}} {
			v, unit := splitRate(r.v)
			ui.RichText(func() {
				ui.Text(r.arrow+" ").Style(style.FontSize(12), style.TextColor(p.mute))
				ui.Text(v).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(p.ink))
				ui.Text(" "+unit).Style(style.FontSize(11), style.TextColor(p.mute))
			}).Style(style.FontFeatures("tnum"))
		}
		ui.Spacer()
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(i18n.T("今日 ", "Today ")+fmtBytes(t.TodayDown+t.TodayUp)).Style(style.FontSize(11.5), style.FontFeatures("tnum"), style.TextColor(p.mute))
	})
}

// panelNodes: the default exit's nodes, listed right in the panel:
// automatic, the fastest ones, and the way to all of them. Global mode
// points at the same group, so the list serves rule and global alike.
func (u *UI) panelNodes(p *pal) {
	s := u.snap
	r := u.route("default")
	ui.Column().Style(style.Padding(8, 6, 6, 6)).Children(func() {
		ui.Row().Style(style.Margin(0, 10, 4, 10), style.Align(style.Baseline)).Children(func() {
			kicker(p, i18n.T("节点", "Node"))
			ui.Spacer()
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if u.pending("node:default") {
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(i18n.T("切换中…", "Switching…")).Style(style.FontSize(11), style.TextColor(p.mute))
			}
		})
		// Not taken over, the nodes are listed while traffic is observed: an
		// app pointed at the port leaves through the node chosen here.
		seen := !s.Takeover.On && u.trafficSeen()
		note := ""
		switch {
		case !s.Takeover.On && !seen:
			note = i18n.T("流量不经过 Bowel", "Traffic isn’t going through Bowel")
		case s.Mode == "direct":
			note = i18n.T("直连模式：不经过任何节点", "Direct mode: no node is used")
		case r.ID == "default" && r.Direct && s.Imported == nil:
			note = i18n.T("没命中规则的流量直接连接 · 在 Bowel 里可以改", "Traffic no rule matches goes direct · Change it in Bowel")
		case len(s.Nodes) == 0:
			note = i18n.T("还没有节点 · 在 Bowel 里添加提供商", "No nodes yet · Add a provider in Bowel")
		case r.Reject:
			note = noNodeWord(r)
		case r.ID == "" || r.Direct:
			note = i18n.T("直接连接", "Direct connection")
		}
		if note != "" {
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(note).Style(style.FontSize(12.5), style.TextColor(p.mute), style.Margin(2, 10, 4, 10))
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if seen {
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("只有代理指向 Bowel 端口的应用经过 Bowel", "Only apps pointed at Bowel’s port go through it")).Style(style.FontSize(11.5), style.TextColor(p.mute), style.Margin(2, 10, 4, 10))
		}
		u.panelNodeList(p, r)
	})
}

func (u *UI) panelNodeList(p *pal, r RouteView) {
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if g, ok := u.importedGroup(r); ok {
		if !g.Selectable {
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(u.groupNowWord(g)+i18n.T(" · 由内核自己选择", " · the core chooses by itself")).Style(style.FontSize(12.5), style.TextColor(p.mute), style.Margin(2, 10, 4, 10))
			return
		}
		ui.Column().Children(func() { u.groupMembers(p, g) })
		return
	}
	choose := func(node string) {
		if u.app != nil {
			u.do(func() error { return u.app.selectNode(r.ID, node) })
		}
	}
	panelNodeRow(p, "auto", r.Auto, func() {
		// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(i18n.T("自动", "Auto")).Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(p.ink))
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(i18n.T("最快 + 故障转移", "Fastest + failover")).Style(style.FontSize(11), style.TextColor(p.mute), style.Grow(1))
	}).OnClick(func() {
		if !r.Auto {
			choose("")
		}
	})
	nodes := make([]NodeView, len(u.snap.Nodes))
	for i, n := range u.snap.Nodes {
		nodes[i] = n.On(r.ID)
	}
	sort.SliceStable(nodes, func(i, j int) bool { return rankOf(nodes[i]) < rankOf(nodes[j]) })
	if len(nodes) > panelNodes {
		nodes = nodes[:panelNodes]
	}
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, n := range nodes {
		name := n.Name
		u.see(name, r.Main.URL)
		chosen := !r.Auto && r.Node == name
		panelNodeRow(p, name, chosen, func() {
			flagged(p, n, 12.5, func() {
				// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(n.Display).Style(style.FontSize(12.5), style.TextColor(p.ink), style.MaxLines(1), style.Grow(1), style.Basis(0))
			}).Style(style.Grow(1), style.Basis(0))
			if r.Auto && r.Node == name {
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(i18n.T("当前", "Current")).Style(style.FontSize(10.5), style.FontWeight(600), style.TextColor(p.mute))
			}
			if p.timedOut(n.Delay, n.Tested) {
				failTag(p, fmtDelay(n), 10.5)
			} else {
				// TODO(mygo 1.0): .TextColor(delayColor(p, n.Delay, n.Tested)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(fmtDelay(n)).Style(style.FontSize(11.5), style.FontFeatures("tnum"), style.TextColor(delayColor(p, n.Delay, n.Tested)))
			}
		}).OnClick(func() {
			if !chosen {
				choose(name)
			}
		})
	}
	panelNodeRow(p, "all", false, func() {
		// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(i18n.T("全部节点…", "All nodes…")).Style(style.FontSize(12.5), style.TextColor(p.ink2), style.Grow(1))
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf(i18n.T("%d 个", "%d"), len(u.snap.Nodes)).Style(style.FontSize(11.5), style.FontFeatures("tnum"), style.TextColor(p.mute))
	}).OnClick(func() {
		u.panelShow(func() {
			u.page = "home"
			u.home.x, u.home.sub, u.home.query, u.home.region = "routes", r.ID, "", ""
		})
	})
}

func panelNodeRow(p *pal, key string, checked bool, content func()) ui.Element {
	// TODO(mygo 1.0): .Radius(p.r(6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key(key).Style(style.Direction(style.Horizontal), style.Gap(8), style.Padding(5, 10, 5, 6), style.Radius(p.r(6)), style.Align(style.Center))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(p.hair2)
	}
	return b.Children(func() {
		mark := ""
		if checked {
			mark = "✓"
		}
		// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(mark).Style(style.FontSize(11.5), style.FontWeight(700), style.TextColor(p.ink), style.Width(12))
		content()
	})
}

// panelModeWord is a mode's short name; panelModeName its name in full.
func panelModeWord(m string) string {
	switch m {
	case "rule":
		return i18n.T("规则", "Rule")
	case "global":
		return i18n.T("全局", "Global")
	case "direct":
		return i18n.T("直连", "Direct")
	}
	return m
}

func panelModeName(m string) string {
	return fmt.Sprintf(i18n.T("%s模式", "%s mode"), panelModeWord(m))
}

// panelMode: the three modes in one segmented control.
func (u *UI) panelMode(p *pal) {
	s := u.snap
	ui.Row().Style(style.Padding(10, 16), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(i18n.T("模式", "Mode")).Style(style.FontSize(12.5), style.FontWeight(500), style.TextColor(p.ink2))
		ui.Spacer()
		segTrack(ui.Row(), p, ctlS).Children(func() {
			for _, m := range []string{"rule", "global", "direct"} {
				on := s.Mode == m
				b := ui.ButtonBase().Key("mode-" + m).Label(panelModeName(m))
				col, w := segItem(b, p, on)
				// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
				b.Padding(0, 12).OnClick(func() {
					if !on && u.app != nil {
						u.do(func() error { return u.app.setMode(m) })
					}
				}).Children(func() {
					if on && u.pending("mode") {
						col = p.mute
					}
					ctlWord(p, panelModeWord(m), col, w)
				})
			}
		})
	})
}

// panelCmd is a command row at the bottom, with its shortcut.
func panelCmd(p *pal, key, label, kbd string) ui.Element {
	// TODO(mygo 1.0): .Radius(p.r(7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key(key).Style(style.Direction(style.Horizontal), style.Padding(6, 10), style.Margin(0, 6), style.Radius(p.r(7)), style.Align(style.Center)).Label(label)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(p.hair2)
	}
	return b.Children(func() {
		// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(style.FontSize(13), style.TextColor(p.ink), style.Grow(1))
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(kbd).Style(style.FontSize(12), style.TextColor(p.mute))
	})
}

// panelCopyProxy copies the command that puts a terminal window on the
// proxy. The panel stays open, so the row itself says it is done.
func (u *UI) panelCopyProxy(p *pal) {
	c := ui.Current()
	label := i18n.T("复制终端代理命令", "Copy terminal proxy command")
	if c.Now().Sub(u.panelCopied) < 2*time.Second {
		label = i18n.T("已复制", "Copied")
	}
	panelCmd(p, "copy-proxy", label, "").OnClick(func() {
		c.WriteClipboard(u.snap.Dev.Exports)
		u.panelCopied = c.Now()
	})
}

func panelRule(p *pal) {
	// TODO(mygo 1.0): .Background(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(style.Height(1), style.Margin(4, 16), style.Background(p.hair2))
}
