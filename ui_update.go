package main

import (
	_ "embed"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	mdparser "github.com/egoist/mygo/ui/markdown/parser"

	"github.com/oboo/moho/internal/i18n"
)

// ---- What the update says ----

func updateInstallHint() string {
	if onAndroid {
		return i18n.T("在浏览器里下载安装包，下载完点开安装", "Downloads the installer in the browser; open it to install")
	}
	return i18n.T("在后台下载并装好，期间网络不受影响；装好后再决定什么时候重启", "Downloads and installs in the background without touching the network; you choose when to restart")
}

func updateRestartHint() string {
	return i18n.T("重启时网络会中断几秒；不重启的话，下次打开 Bowel 时生效", "The network drops for a few seconds while Bowel restarts; otherwise the update takes effect the next time Bowel opens")
}

// updateAction is a link beside the update's words.
type updateAction struct {
	key, label, tip string
	click           func()
}

// updateLine is the update as one line, for the title bar's light and
// its popover, and for the panel.
type updateLine struct {
	dot  string // "accent", "signal" or ""
	text string
	// short is what the title bar's light says when the update heads its
	// list; detail, what the popover says under text.
	short, detail string
	tip           string
	percent       int // of the bar, -1 for none
	busy          bool
	// open, when set, makes the text a link to the new version's notes.
	open    func()
	actions []updateAction
}

// updateLine is what there is to say about updating, nil for nothing.
func (u *UI) updateLine() *updateLine {
	if up := u.snap.Update; up != nil {
		var open func()
		tip := ""
		if up.Notes != "" {
			open = func() {
				u.panelClose()
				u.openUpdateNotes()
			}
			tip = fmt.Sprintf(i18n.T("查看 %s 的更新内容", "See what's new in %s"), up.Version)
		}
		switch up.Status {
		case updateAvailable:
			if updateHidden(up) {
				return nil
			}
			return &updateLine{dot: "accent", percent: -1, text: fmt.Sprintf(i18n.T("新版本 %s", "Version %s"), up.Version), open: open, tip: tip,
				short: i18n.T("有新版本", "Update available"), detail: updateInstallHint(),
				actions: append([]updateAction{{"update-start", updateStartLabel(), updateInstallHint(), func() { go u.app.startUpdate() }}}, u.updateExtraActions(up)...)}
		case updateReady:
			return &updateLine{dot: "accent", percent: -1, text: fmt.Sprintf(i18n.T("%s 已就绪 · 重启以完成更新", "%s is ready · restart to finish"), up.Version), open: open, tip: tip,
				short: i18n.T("重启以完成更新", "Restart to update"), detail: updateRestartHint(),
				actions: []updateAction{{"update-restart", i18n.T("立即重启", "Restart now"), updateRestartHint(), func() { go u.app.restartUpdate() }}}}
		case updateDownloading:
			if up.Percent >= 100 {
				return &updateLine{percent: -1, busy: true, text: i18n.T("正在安装…", "Installing…"), short: i18n.T("正在安装…", "Installing…")}
			}
			return &updateLine{percent: up.Percent, text: fmt.Sprintf(i18n.T("下载 %d%%", "Downloading %d%%"), up.Percent), short: fmt.Sprintf(i18n.T("下载 %d%%", "Downloading %d%%"), up.Percent),
				actions: []updateAction{{"update-cancel", i18n.T("取消", "Cancel"), "", func() { go u.app.cancelUpdate() }}}}
		case updateRestarting:
			return &updateLine{percent: -1, busy: true, text: i18n.T("正在重启…", "Restarting…"), short: i18n.T("正在重启…", "Restarting…")}
		case updateFailed:
			return &updateLine{dot: "signal", percent: -1, text: i18n.T("升级失败", "Update failed"), tip: up.Error, short: i18n.T("升级失败", "Update failed"), detail: firstLine(up.Error),
				actions: []updateAction{{"update-retry", i18n.T("重试", "Retry"), updateInstallHint(), func() { go u.app.startUpdate() }}}}
		}
	}
	just := u.snap.UpdateInfo.Just
	if just == nil {
		return nil
	}
	dismiss := updateAction{"update-dismiss", i18n.T("知道了", "Dismiss"), "", func() { go u.app.dismissUpdated() }}
	if !just.OK {
		return &updateLine{dot: "signal", percent: -1, text: fmt.Sprintf(i18n.T("升级没有完成，现在仍是 %s", "The update did not finish: still on %s"), u.snap.Version),
			short:   i18n.T("升级没有完成", "Update didn't finish"),
			actions: []updateAction{dismiss}}
	}
	done := fmt.Sprintf(i18n.T("已升级到 %s", "Updated to %s"), just.To)
	return &updateLine{dot: "accent", percent: -1, text: done, short: done,
		actions: []updateAction{{"update-log", i18n.T("查看更新内容", "See what's new"), "", func() {
			u.panelClose()
			u.openChangelog(just.From)
			go u.app.dismissUpdated()
		}}, dismiss}}
}

// updateText is the line's words, made by text, and returned to be laid
// out. With notes to read they are a link to them, underlined under the
// pointer only: the actions beside them are underlined always, and two
// links at rest read as one.
func updateText(p *pal, l *updateLine, text func(*ui.Context) ui.Element) ui.Element {
	if l.open == nil {
		t := text()
		if l.tip != "" {
			t.Tooltip(l.tip)
		}
		return shimmer(t, l.busy, p)
	}
	b := ui.ButtonBase().Key("update-notes").Style(s.Justify(s.Start)).Label(l.text).Tooltip(l.tip).OnClick(l.open)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hover := b.Hovered()
	return b.Children(func() {
		if t := text(); hover {
			t.Underline()
		}
	})
}

func updateBar(p *pal, percent int) {
	// TODO(mygo 1.0): .Radius(p.r(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Size(56, 3).Style(s.Radius(p.r(2)), s.Background(p.hair), s.NoShrink(true)).Children(func() {
		// TODO(mygo 1.0): .Radius(p.r(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Size(float32(56*percent)/100, 3).Style(s.Radius(p.r(2)), s.Background(p.accent))
	})
}

func (l *updateLine) dotColor(p *pal) s.Color {
	if l.dot == "signal" {
		return p.signal
	}
	return p.accent
}

// panelUpdate is the update in the menu bar panel, under the issue.
func (u *UI) panelUpdate(p *pal) {
	l := u.updateLine()
	if l == nil {
		return
	}
	col := p.accent
	if l.dot == "signal" {
		col = p.signal
	}
	// TODO(mygo 1.0): .Radius(p.r(8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(col.Alpha(.11)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("update").Style(s.Margin(0, 10, 10, 10), s.Padding(8, 10), s.Radius(p.r(8)), s.Background(col.Alpha(.11)), s.Gap(10), s.Align(s.Center)).Children(func() {
		// TODO(mygo 1.0): .Radius(p.r(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Size(3, 14).Style(s.Radius(p.r(2)), s.Background(col))
		updateText(p, l, func() ui.Element {
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			return ui.Text(l.text).Style(s.FontSize(12), s.TextColor(p.ink))
		}).Style(s.Grow(1), s.Basis(0))
		if l.percent >= 0 {
			updateBar(p, l.percent)
		}
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, a := range l.actions {
			ui.ButtonBase().Key(a.key).Label(a.label).OnClick(a.click).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(a.label).Style(s.FontSize(12), s.FontWeight(650), s.Underline(true), s.NoWrap(true), s.TextColor(p.ink))
			})
		}
	})
}

// updateRow is 软件更新 on the 关于 page: where the user can look for a new
// version and install it without waiting for the reminder.
func (u *UI) updateRow(p *pal) {
	info, up := u.snap.UpdateInfo, u.snap.Update
	title := i18n.T("软件更新", "Software update")
	current := fmt.Sprintf(i18n.T("当前版本 %s", "Version %s"), u.snap.Version)
	// 更新内容 is the new version's, once one is found with notes; its
	// window links to the versions before.
	log := func() {
		if up != nil && up.Notes != "" {
			// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
			btn(p, fmt.Sprintf(i18n.T("%s 更新内容", "What's new in %s"), up.Version)).OnClick(u.openUpdateNotes)
			return
		}
		// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
		btn(p, i18n.T("更新内容", "What's new")).OnClick(func() { u.openChangelog("") })
	}
	check := func() {
		// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
		shimmer(btn(p, i18n.T("检查更新", "Check for updates")).OnClick(func() {
			if u.app != nil {
				go func() {
					if err := u.app.checkUpdateNow(); err != nil {
						u.settingsToast(fmt.Sprintf(i18n.T("检查更新失败：%s", "Could not check for updates: %s"), firstLine(err.Error())))
					}
				}()
			}
		}), info.Checking, p)
	}
	start := func(label string) {
		// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
		btn(p, label).OnClick(func() { go u.app.startUpdate() })
	}
	switch {
	case !info.Can:
		optRow(p, title, i18n.T("这个版本不能自己升级：开发版，或由系统的包管理器负责更新", "This copy cannot update itself: it is a development build, or its package manager updates it"), log)
	case up == nil:
		desc := current
		if info.Checking {
			desc = i18n.T("正在检查…", "Checking…")
		} else if info.Latest {
			desc = fmt.Sprintf(i18n.T("已是最新版本 %s", "%s is the latest version"), u.snap.Version)
		}
		optRow(p, title, desc, func() { log(); check() })
	case up.Status == updateAvailable:
		optRow(p, title, fmt.Sprintf(i18n.T("新版本 %s", "Version %s"), up.Version)+"，"+updateInstallHint(), func() { log(); start(updateStartLabel()) })
	case up.Status == updateReady:
		optRow(p, title, fmt.Sprintf(i18n.T("新版本 %s 已装好，重启后生效。", "Version %s is installed and takes effect after a restart. "), up.Version)+updateRestartHint(), func() {
			log()
			// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
			btn(p, i18n.T("立即重启", "Restart now")).OnClick(func() { go u.app.restartUpdate() })
		})
	case up.Status == updateDownloading && up.Percent < 100:
		optRow(p, title, fmt.Sprintf(i18n.T("下载 %d%%", "Downloading %d%%"), up.Percent), func() {
			updateBar(p, up.Percent)
			// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
			btn(p, i18n.T("取消", "Cancel")).OnClick(func() { go u.app.cancelUpdate() })
		})
	case up.Status == updateFailed:
		optRow(p, title, i18n.T("升级失败", "Update failed")+"："+firstLine(up.Error), func() { log(); start(i18n.T("重试", "Retry")) })
	case up.Status == updateRestarting:
		optRow(p, title, i18n.T("正在重启…", "Restarting…"), func() {})
	default:
		optRow(p, title, i18n.T("正在安装…", "Installing…"), func() {})
	}
}

// ---- The changelog ----

//go:embed CHANGELOG.md
var changelogText string

// changelogEntry is one version's section of CHANGELOG.md.
type changelogEntry struct {
	Version, Date string
	// Notes are what the version changed: the Markdown under its heading,
	// as a release's manifest carries it.
	Notes string
	// Next: the new version that was found, from its release's notes.
	Next bool
}

var changelogHeading = regexp.MustCompile(`^## \[?v?(\d+\.\d+\.\d+[^\]\s]*)\]?(?:\s+-\s+(\S+))?`)

// parseChangelog reads the versions, newest first as the file has them,
// each with the Markdown of its section as mygo build takes a release's
// notes from it. Sections that are not a version, as Unreleased, are no
// one's to read yet.
func parseChangelog(text string) []changelogEntry {
	var all []changelogEntry
	var notes []string
	in := false
	end := func() {
		if in {
			all[len(all)-1].Notes = strings.TrimSpace(strings.Join(notes, "\n"))
		}
		notes = nil
	}
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(line, "## ") {
			end()
			m := changelogHeading.FindStringSubmatch(line)
			in = m != nil
			if in {
				all = append(all, changelogEntry{Version: m[1], Date: m[2]})
			}
			continue
		}
		if in {
			notes = append(notes, line)
		}
	}
	end()
	return all
}

// changelogSince is the versions down to from, which it includes. Without
// from, or when the file does not know it, it is all of them.
func changelogSince(all []changelogEntry, from string) []changelogEntry {
	for i, e := range all {
		if e.Version == from {
			return all[:i+1]
		}
	}
	return all
}

// nextEntry is the new version that was found, as an entry of the
// changelog, when its release has notes.
func (u *UI) nextEntry() (changelogEntry, bool) {
	up := u.snap.Update
	if up == nil || strings.TrimSpace(up.Notes) == "" {
		return changelogEntry{}, false
	}
	e := changelogEntry{Version: up.Version, Notes: strings.TrimSpace(up.Notes), Next: true}
	if !up.Date.IsZero() {
		e.Date = up.Date.Local().Format(time.DateOnly)
	}
	return e, true
}

// changelogUI is the 更新内容 window.
type changelogUI struct {
	win atomic.Pointer[mygo.Window]
	// from is the version the list goes back to, "" for all of them.
	from string
	// next: the list is the new version that was found, alone.
	next bool
	// md is how the notes show as Markdown, shared by every version's.
	md markdown.Options
}

// openChangelog shows the changes since from, or all of them. On the main
// thread.
func (u *UI) openChangelog(from string) { u.showChangelog(from, false) }

// openUpdateNotes shows what the new version that was found changes,
// before it is installed. On the main thread.
func (u *UI) openUpdateNotes() { u.showChangelog("", true) }

func (u *UI) showChangelog(from string, next bool) {
	u.clog.from, u.clog.next = from, next
	if u.app == nil {
		return
	}
	if w := u.clog.win.Load(); w != nil {
		// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
		w.Invalidate()
		w.Show()
		w.Focus()
		return
	}
	w := mygo.NewWindow(mygo.WindowOptions{
		Title: i18n.T("更新内容", "What's new"), Width: 560, Height: 620, MinWidth: 420, MinHeight: 360,
		TitleBarStyle: mygo.TitleBarHidden, StateKey: "changelog",
		TrafficLightPosition: &mygo.Point{X: 18, Y: 18},
		TitleBarHeight:       50, // as the main window: the controls fill the bar on Windows and Linux
		BackgroundColor:      "light-dark(#f6f4ef, #171615)",
		DisableMinimize:      true, DisableFullScreen: true,
		Content: ui.View(u.changelogView),
	})
	u.clog.win.Store(w)
	w.OnClosed(func() {
		u.clog.win.CompareAndSwap(w, nil)
		u.app.syncDock()
	})
	u.app.syncDock()
	w.Focus()
	mygo.App.Focus()
	// A first frame with this much new text can come out with its glyphs
	// missing, and nothing here changes to draw it again.
	time.AfterFunc(100*time.Millisecond, w.Invalidate)
}

func (u *UI) changelogView() {
	c := ui.Current()
	useLook(u.shownSettings())
	p := windowPal(palette())
	applyTheme(p, p.font != sans)
	// TODO(mygo 1.0): c.OnShortcut is gone: ui.Shortcut(mods, key, fn), for as long as the component is shown; for the keys while the focus is inside an element, el.OnShortcut(mods, key, fn)
	c.OnShortcut(ui.Cmd, ui.KeyW, func() { u.closeWin(&u.clog.win) })
	escAway(func() { u.closeWin(&u.clog.win) })
	all := parseChangelog(changelogText)
	// The new version, found and not yet run, heads the list: this one's
	// CHANGELOG.md was written before it.
	next, hasNext := u.nextEntry()
	if hasNext && !slices.ContainsFunc(all, func(e changelogEntry) bool { return e.Version == next.Version }) {
		all = append([]changelogEntry{next}, all...)
	}
	list := changelogSince(all, u.clog.from)
	if u.clog.next && hasNext && all[0].Next {
		list = all[:1]
	}
	// TODO(mygo 1.0): .Background(p.paper) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Background(p.paper)).Children(func() {
		// TODO(mygo 1.0): .Height(max(c.TitleBar().Height, 50)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding(c.TitleBar().Right + 26) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Height(max(c.TitleBar().Height, 50)), s.NoShrink(true), s.Padding(0, c.TitleBar().Right+26, 0, 92), s.Gap(12), s.Align(s.Center)).DragWindow().Children(func() {
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			disp(ui.Text(i18n.T("更新内容", "What's new")), p).Style(s.FontSize(textSection), s.FontWeight(700), s.TextColor(p.ink), s.Grow(1))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(list) < len(all) {
				ui.ButtonBase().Key("all").Style(s.NoShrink(true)).OnClick(func() { u.clog.from, u.clog.next = "", false }).Children(func() {
					// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(i18n.T("查看全部版本", "All versions")).Style(s.FontSize(12.5), s.FontWeight(600), s.Underline(true), s.TextColor(p.ink), s.NoWrap(true))
				})
			}
		})
		ui.ScrollView().Key("list").Style(s.Grow(1), s.Padding(6, 26, 24, 26)).Children(func() {
			ui.Column().Style(s.Gap(24)).Children(func() {
				for _, e := range list {
					u.changelogEntry(p, e)
				}
			})
		})
	})
}

func (u *UI) changelogEntry(p *pal, e changelogEntry) {
	ui.Column().Key(e.Version).Style(s.Gap(8)).Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			disp(ui.Text(e.Version), p).Style(s.FontSize(textSection), s.FontWeight(700), s.TextColor(p.ink))
			if e.Version == u.snap.Version {
				changelogTag(p, i18n.T("当前版本", "Current"), true)
			}
			if e.Version == u.snap.UpdateInfo.From {
				changelogTag(p, i18n.T("升级前版本", "Before the update"), false)
			}
			if e.Next {
				label := i18n.T("新版本", "New version")
				if up := u.snap.Update; up != nil && up.Status == updateReady {
					label = i18n.T("已装好，待重启", "Installed, restart to finish")
				}
				changelogTag(p, label, false)
			}
			ui.Spacer()
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(e.Date).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(p.mute))
		})
		markdown.View(e.Notes, u.notesMarkdown(p))
	})
}

// notesMarkdown is how the notes read: GitHub's Markdown, as the release
// page shows them, in the window's colors, with room between the items so
// that each long one stands apart, and #123 a link to its issue.
func (u *UI) notesMarkdown(p *pal) *markdown.Options {
	o := &u.clog.md
	o.Extensions = mdparser.GFM | mdparser.ExtReferences
	o.Theme = &markdown.Theme{
		FontSize: 13, LineHeight: 1.5,
		Text: p.ink2, Muted: p.mute, Link: p.accentLine, LinkWeight: 500, Strong: p.ink,
		Code: p.ink2, CodeBackground: p.hair2,
		BlockSpacing: .9, ItemSpacing: .7,
		Headings: [6]markdown.HeadingStyle{2: {Size: 1, Weight: 650, Color: p.ink, Top: 1.1, Bottom: .3}},
	}
	o.Resolve = issueLink
	return o
}

// issueLink is where a reference to one of bowel's issues or pull
// requests goes, as #123: GitHub sends an issue's address on to the pull
// request when it is one. Another repository's stays text.
func issueLink(in mdparser.Inline) (string, bool) {
	repo, n := in.Ref()
	if in.Kind != mdparser.Reference || n <= 0 || repo != "" && !strings.EqualFold(repo, "21stware/bowel") {
		return "", false
	}
	return fmt.Sprintf("%s/issues/%d", projectURL, n), true
}

func changelogTag(p *pal, label string, now bool) {
	bg, col := p.hair2, p.ink2
	if now {
		bg, col = p.accent, p.onAccent
	}
	// TODO(mygo 1.0): .Radius(p.r(999)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(s.Padding(2, 8), s.Radius(p.r(999)), s.Background(bg)).Children(func() {
		// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(s.FontSize(11), s.FontWeight(650), s.TextColor(col), s.NoWrap(true))
	})
}
