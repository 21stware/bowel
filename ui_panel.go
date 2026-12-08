package main

// The menu bar panel (L0 of docs/product-ia.md, "看一眼、改一下"): a flyout
// hanging from the tray icon. It reads the same u.snap and u.tick as the
// window, and follows them as they change; tray.go opens and closes it.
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

// panelRedraw repaints the open panel. Safe from any goroutine. What the
// panel shows follows u.snap and u.tick by itself; tray.go asks for a
// repaint after the window's Update that changed them.
func (u *UI) panelRedraw() {
	if fl := u.panel.win.Load(); fl != nil {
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

func (u *UI) panelView() {
	c := ui.Current()
	u.watch("panel")
	c.DisableAnimations() // switches and hovers land at once
	ui.Shortcut(ui.Cmd, ui.KeyO, func() { u.panelShow(nil) })
	ui.Shortcut(ui.Cmd, ui.KeyQ, u.askQuit)
	c.Root().Style(style.Background(style.Transparent))
	ui.DynamicOn(func() look { return u.lookIn(c.Theme) }, func(lk look) {
		lk.use()
		applyTheme(true)
		p := palette()
		// The flyout's CornerRadius cuts it and its Shadow outlines it: no border here.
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
	})
}

// panelHead: the state, the mode when it is not the usual one, and the
// one switch.
func (u *UI) panelHead(p *pal) {
	on := ui.NewSignal(u.snap.Peek().Takeover.On)
	ui.Watch(func() bool { return u.snap.Get().Takeover.On }, func(v, _ bool) { on.Set(v) })
	ui.Row().Style(style.Padding(14, 16, 12, 16), style.Gap(8), style.Align(style.Center)).Children(func() {
		ui.Box().Style(style.Width(8), style.Height(8), style.Radius(p.r(4)), style.Background(func() style.Color { return u.stateColor(p) }))
		word := func() string {
			s := u.snap.Get()
			if !s.Takeover.On {
				return stateName(StateOff)
			}
			return stateWord(s.State, s.Issue)
		}
		// While the switch applies, and while the core it started comes up,
		// the word shimmers.
		starting := func() bool {
			s := u.snap.Get()
			return u.pending("takeover") || (s.Takeover.On && s.Core.State == "starting")
		}
		ui.DynamicOn(starting, func(busy bool) {
			shimmer(disp(ui.Text(word), p).Style(style.FontSize(textTitle), style.FontWeight(700), style.LetterSpacing(-.3), style.TextColor(p.ink)), busy, p)
		})
		mode := func() string { return u.snap.Get().Mode }
		ui.Show(func() bool { return u.snap.Get().Takeover.On && mode() != "rule" }, func() {
			ui.Text(func() string { return "· " + panelModeName(mode()) }).Style(style.FontSize(12), style.FontWeight(500), style.TextColor(p.mute))
		})
		ui.Spacer()
		bigToggle(p, on).Key("takeover").Label(i18n.T("接管", "Takeover")).Disabled(func() bool { return u.pending("takeover") }).OnChange(func() {
			v := on.Peek()
			u.do(func() error { return u.app.setTakeover(v) })
		})
	})
}

// panelIssue is the news line, with its action.
func (u *UI) panelIssue(p *pal) {
	issue := func() Issue {
		s := u.snap.Get()
		if s.Issue == nil || !s.Takeover.On {
			return Issue{}
		}
		return *s.Issue
	}
	ui.DynamicOn(issue, func(is Issue) {
		if is.Text == "" && is.Action == "" {
			return
		}
		col := p.warn
		if is.Level == "error" {
			col = p.signal
		}
		ui.Row().Key("issue").Style(style.Margin(0, 10, 10, 10), style.Padding(8, 10), style.Radius(p.r(8)), style.Background(col.Alpha(.11)), style.Gap(10), style.Align(style.Start)).
			Children(func() {
				ui.Box().Style(style.Width(3), style.Height(14), style.Radius(p.r(2)), style.Background(col), style.Margin(1, 0, 0, 0))
				ui.Text(is.Text).Style(style.FontSize(12), style.TextColor(p.ink), style.Grow(1), style.Basis(0))
				if is.Action == "" {
					return
				}
				retaking := func() bool { return is.Action == "retake" && u.pending("retake") }
				label := func() string {
					if retaking() {
						return i18n.T("正在重新接管…", "Retaking…")
					}
					return is.Label
				}
				ui.ButtonBase().Key("act").Label(is.Label).OnClick(func() { u.panelIssueAction(is.Action) }).Children(func() {
					ui.Text(label).Style(style.FontSize(12), style.FontWeight(650), style.Underline(true), style.NoWrap(true), style.TextColor(p.ink),
						style.When(retaking, style.TextColor(p.mute)))
				})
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
		u.panelShow(func() { u.page.Set(action) })
	default:
		u.openSite(action)
	}
}

// panelSpeed: live down and up, and today's total.
func (u *UI) panelSpeed(p *pal) {
	// Not taken over, the rates still show while there is traffic to tell
	// of: an app pointed at the port passes it either way.
	shown := func() bool { return u.snap.Get().Takeover.On || u.trafficSeen() }
	ui.Show(shown, func() {
		ui.Row().Style(style.Padding(0, 16, 12, 16), style.Gap(14), style.Align(style.Baseline)).Children(func() {
			for _, r := range []struct {
				arrow string
				v     func() int64
			}{{"↓", func() int64 { return u.tick.Get().Down }}, {"↑", func() int64 { return u.tick.Get().Up }}} {
				num := func() string { v, _ := splitRate(r.v()); return v }
				unit := func() string { _, unit := splitRate(r.v()); return " " + unit }
				ui.RichText(func() {
					ui.Text(r.arrow+" ").Style(style.FontSize(12), style.TextColor(p.mute))
					ui.Text(num).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(p.ink))
					ui.Text(unit).Style(style.FontSize(11), style.TextColor(p.mute))
				}).Style(style.FontFeatures("tnum"))
			}
			ui.Spacer()
			ui.Text(func() string { t := u.tick.Get(); return i18n.T("今日 ", "Today ") + fmtBytes(t.TodayDown+t.TodayUp) }).
				Style(style.FontSize(11.5), style.FontFeatures("tnum"), style.TextColor(p.mute))
		})
	})
}

// panelNodes: the default exit's nodes, listed right in the panel:
// automatic, the fastest ones, and the way to all of them. Global mode
// points at the same group, so the list serves rule and global alike.
func (u *UI) panelNodes(p *pal) {
	// Not taken over, the nodes are listed while traffic is observed: an
	// app pointed at the port leaves through the node chosen here. A memo,
	// so that the ticks change the list only as that does.
	seen := ui.NewMemo(func() bool { return !u.snap.Get().Takeover.On && u.trafficSeen() })
	ui.Column().Style(style.Padding(8, 6, 6, 6)).Children(func() {
		ui.Row().Style(style.Margin(0, 10, 4, 10), style.Align(style.Baseline)).Children(func() {
			kicker(p, i18n.T("节点", "Node"))
			ui.Spacer()
			ui.Show(func() bool { return u.pending("node:default") }, func() {
				ui.Text(i18n.T("切换中…", "Switching…")).Style(style.FontSize(11), style.TextColor(p.mute))
			})
		})
		// Made again as the snapshot changes: a handful of rows.
		ui.Dynamic(func() {
			s := u.snap.Get()
			r := s.route("default")
			note := ""
			switch {
			case !s.Takeover.On && !seen.Get():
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
				ui.Text(note).Style(style.FontSize(12.5), style.TextColor(p.mute), style.Margin(2, 10, 4, 10))
				return
			}
			if seen.Get() {
				ui.Text(i18n.T("只有代理指向 Bowel 端口的应用经过 Bowel", "Only apps pointed at Bowel’s port go through it")).Style(style.FontSize(11.5), style.TextColor(p.mute), style.Margin(2, 10, 4, 10))
			}
			u.panelNodeList(p, s, r)
		})
	})
}

// panelNodeList is the rows of route r's nodes in snapshot s.
func (u *UI) panelNodeList(p *pal, s Snapshot, r RouteView) {
	if g, ok := u.importedGroup(r); ok {
		if !g.Selectable {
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
		ui.Text(i18n.T("自动", "Auto")).Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(p.ink))
		ui.Text(i18n.T("最快 + 故障转移", "Fastest + failover")).Style(style.FontSize(11), style.TextColor(p.mute), style.Grow(1))
	}).OnClick(func() {
		if !r.Auto {
			choose("")
		}
	})
	nodes := make([]NodeView, len(s.Nodes))
	for i, n := range s.Nodes {
		nodes[i] = n.On(r.ID)
	}
	sort.SliceStable(nodes, func(i, j int) bool { return rankOf(nodes[i]) < rankOf(nodes[j]) })
	if len(nodes) > panelNodes {
		nodes = nodes[:panelNodes]
	}
	for _, n := range nodes {
		name := n.Name
		chosen := !r.Auto && r.Node == name
		panelNodeRow(p, name, chosen, func() {
			u.see(name, r.Main.URL)
			flagged(p, n, 12.5, func() {
				ui.Text(n.Display).Style(style.FontSize(12.5), style.TextColor(p.ink), style.MaxLines(1), style.Grow(1), style.Basis(0))
			}).Style(style.Grow(1), style.Basis(0))
			if r.Auto && r.Node == name {
				ui.Text(i18n.T("当前", "Current")).Style(style.FontSize(10.5), style.FontWeight(600), style.TextColor(p.mute))
			}
			if p.timedOut(n.Delay, n.Tested) {
				failTag(p, fmtDelay(n), 10.5)
			} else {
				ui.Text(fmtDelay(n)).Style(style.FontSize(11.5), style.FontFeatures("tnum"), style.TextColor(delayColor(p, n.Delay, n.Tested)))
			}
		}).OnClick(func() {
			if !chosen {
				choose(name)
			}
		})
	}
	panelNodeRow(p, "all", false, func() {
		ui.Text(i18n.T("全部节点…", "All nodes…")).Style(style.FontSize(12.5), style.TextColor(p.ink2), style.Grow(1))
		ui.Textf(i18n.T("%d 个", "%d"), len(s.Nodes)).Style(style.FontSize(11.5), style.FontFeatures("tnum"), style.TextColor(p.mute))
	}).OnClick(func() {
		u.panelShow(func() {
			u.page.Set("home")
			u.home.open("routes", r.ID)
		})
	})
}

func panelNodeRow(p *pal, key string, checked bool, content func()) ui.Element {
	b := ui.ButtonBase().Key(key).Style(style.Direction(style.Horizontal), style.Gap(8), style.Padding(5, 10, 5, 6), style.Radius(p.r(6)), style.Align(style.Center),
		style.Hover(style.Background(p.hair2)))
	return b.Children(func() {
		mark := ""
		if checked {
			mark = "✓"
		}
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
	ui.Row().Style(style.Padding(10, 16), style.Align(style.Center)).Children(func() {
		ui.Text(i18n.T("模式", "Mode")).Style(style.FontSize(12.5), style.FontWeight(500), style.TextColor(p.ink2))
		ui.Spacer()
		segTrack(ui.Row(), p, ctlS).Children(func() {
			for _, m := range []string{"rule", "global", "direct"} {
				on := func() bool { return u.snap.Get().Mode == m }
				b := ui.ButtonBase().Key("mode-" + m).Label(panelModeName(m))
				word := segItem(b, p, on)
				b.Style(style.Padding(0, 12)).OnClick(func() {
					if u.snap.Peek().Mode != m && u.app != nil {
						u.do(func() error { return u.app.setMode(m) })
					}
				}).Children(func() {
					ctlWord(p, panelModeWord(m), p.ink2, 500).Style(word,
						style.When(func() bool { return on() && u.pending("mode") }, style.TextColor(p.mute)))
				})
			}
		})
	})
}

// panelCmd is a command row at the bottom, with its shortcut.
func panelCmd[L string | func() string](p *pal, key string, label L, kbd string) ui.Element {
	b := ui.ButtonBase().Key(key).Style(style.Direction(style.Horizontal), style.Padding(6, 10), style.Margin(0, 6), style.Radius(p.r(7)), style.Align(style.Center),
		style.Hover(style.Background(p.hair2))).Label(label)
	return b.Children(func() {
		ui.Text(label).Style(style.FontSize(13), style.TextColor(p.ink), style.Grow(1))
		ui.Text(kbd).Style(style.FontSize(12), style.TextColor(p.mute))
	})
}

// panelCopyProxy copies the command that puts a terminal window on the
// proxy. The panel stays open, so the row itself says it is done, for two
// seconds.
func (u *UI) panelCopyProxy(p *pal) {
	c := ui.Current()
	copied := ui.NewSignal(false)
	var cancel func()
	label := func() string {
		if copied.Get() {
			return i18n.T("已复制", "Copied")
		}
		return i18n.T("复制终端代理命令", "Copy terminal proxy command")
	}
	panelCmd(p, "copy-proxy", label, "").OnClick(func() {
		c.WriteClipboard(u.snap.Peek().Dev.Exports)
		copied.Set(true)
		if cancel != nil {
			cancel()
		}
		cancel = c.After(2*time.Second, func() { copied.Set(false) })
	})
}

func panelRule(p *pal) {
	ui.Box().Style(style.Height(1), style.Margin(4, 16), style.Background(p.hair2))
}
