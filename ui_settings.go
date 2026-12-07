package main

// 设置: Moho's and the core's options, in a window of their own. Each change is
// checked, saved and applied at once (the core reloads its config); there
// is no Save button. While a change is on its way the window shows it as
// made, and goes back if the core refuses it.
//
// The window draws from the same UI as the main one: u.snap arrives
// through the main window's Update, on the main thread, and setSnapshot
// redraws this window after it.

import (
	"fmt"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/devnet"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/uwploop"
)

// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
type settingsUI struct {
	// win is the open settings window, nil when closed. Set and cleared on
	// the main thread, read from the goroutines that redraw it.
	win atomic.Pointer[mygo.Window]
	// over is the settings as the window shows them while changes are
	// applied; nil shows the snapshot's. seq tells the last change's end.
	over   *settings.Settings
	seq    int
	fields map[string]*optField
	// closing: the window is closing, and the edits it held are being kept.
	closing bool
	toasts  []string
	// section is the page the sidebar has chosen.
	section string
	// winSec: at a phone's width, the page the window shows over its list,
	// "" the list (ui_phone_settings.go).
	winSec string
	// query is the sidebar's search; while it holds words the pane shows
	// the options of every section that match them, in place of section.
	query string
	findH ui.Handle
	// lit is what a jump from the search lights up on its page, and
	// litRun counts the jumps, so that each plays its flash anew.
	lit    *optLight
	litRun uint64
	// uwp is how many of Windows' packaged apps may reach the proxy, nil
	// until read; uwpReading while it is (ui_uwp.go).
	uwp        *uwploop.Status
	uwpReading bool
	// rec is the global shortcut being recorded (ui_hotkey.go).
	rec hotkeyRec
	// busy lists the actions running, by their button's key.
	busy map[string]bool
	// opened counts the times a test's UI, which has no app and so no
	// windows, was asked to open the window.
	opened int
}

// openSettings brings up the settings window, opening it the first time.
// On the main thread.
func (u *UI) openSettings() {
	// Android: settings are a tab of the window (ui_phone_settings.go), not
	// a window of their own; only the first run, with no tabs yet, opens it.
	if onAndroid && !u.setup.on {
		u.page = "settings"
		if u.win != nil {
			// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
			u.win.Invalidate()
		}
		return
	}
	if w := u.set.win.Load(); w != nil {
		w.Show()
		w.Focus()
		return
	}
	if u.app == nil {
		u.set.opened++
		return
	}
	w := mygo.NewWindow(mygo.WindowOptions{
		Title: i18n.T("设置", "Settings"), Width: 760, Height: 660, MinWidth: 680, MinHeight: 440,
		TitleBarStyle: mygo.TitleBarHidden, StateKey: "settings",
		TrafficLightPosition: &mygo.Point{X: 18, Y: 18},
		TitleBarHeight:       50, // as the main window: the controls fill the bar on Windows and Linux
		BackgroundColor:      "light-dark(#f6f4ef, #171615)",
		DisableMinimize:      true, DisableFullScreen: true,
		Content: ui.View(u.settingsView),
	})
	u.set.win.Store(w)
	w.OnClosed(func() {
		u.set.win.CompareAndSwap(w, nil)
		if !u.app.isQuitting() {
			u.keepEdits() // closing the window is done with the field too
		}
		u.set.fields = nil
		u.endHotkeyRec()
		u.app.syncDock()
	})
	u.app.syncDock()
	w.Focus()
	mygo.App.Focus()
}

// settingsRedraw redraws the open settings window. Safe from any goroutine.
func (u *UI) settingsRedraw() {
	if w := u.set.win.Load(); w != nil {
		// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
		w.Invalidate()
	}
}

// settingsUpdate runs fn on the main thread and redraws the settings window.
func (u *UI) settingsUpdate(fn func()) {
	if w := u.set.win.Load(); w != nil {
		w.Update(fn)
	} else if u.win != nil {
		u.win.Update(fn)
	}
}

func (u *UI) settingsToast(msg string) {
	u.settingsUpdate(func() { u.set.toasts = append(u.set.toasts, msg) })
}

// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// optField is a text option's edit: what is typed, its focus, whether it
// had the focus last frame, and how to keep the edit should the window
// close before the field is left; for a list, its entries and the saved
// ones they started from.
type optField struct {
	text       string
	h          ui.Handle
	editing    bool
	keep       func()
	list, base []string
	init       bool
}

func (s *settingsUI) field(key string) *optField {
	if s.fields == nil {
		s.fields = map[string]*optField{}
	}
	f := s.fields[key]
	if f == nil {
		f = &optField{}
		s.fields[key] = f
	}
	return f
}

// shown is the settings the page shows.
func (u *UI) shownSettings() settings.Settings {
	if u.set.over != nil {
		return *u.set.over
	}
	return u.snap.Settings
}

// setOpt changes an option: at once on the page, and in the app. When the
// app is done the page shows the settings as saved, kept or not.
func (u *UI) setOpt(fn func(*settings.Settings)) { u.setOptThen(fn, nil) }

// setOptThen is setOpt, and then, off the main thread and once the change
// is saved and applied, after.
func (u *UI) setOptThen(fn func(*settings.Settings), after func()) {
	next := u.shownSettings().Clone()
	fn(&next)
	u.set.over = &next
	u.set.seq++
	if u.app == nil { // a test's UI, with no app behind it
		return
	}
	seq := u.set.seq
	go func() {
		err := u.app.updateSettings(fn)
		if err == nil && after != nil {
			after()
		}
		saved := u.app.settings.Get()
		u.settingsUpdate(func() {
			u.snap.Settings = saved
			if u.set.seq == seq {
				u.set.over = nil
			}
			if err != nil {
				u.set.toasts = append(u.set.toasts, err.Error())
			}
		})
	}()
}

// gear is the settings icon (Lucide's, ISC licence).
var gear = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z"/><circle cx="12" cy="12" r="3"/></svg>`))

// settingsButton is the title bar's last control: a gear and its name. It
// opens the settings window.
func (u *UI) settingsButton(p *pal) {
	b := ui.ButtonBase().Key("settings").Tooltip(i18n.T("设置", "Settings") + " " + shortcutLabel(","))
	col := ctlFrame(b, p, ctlQuiet, ctlS)
	// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
	b.Gap(5)
	b.OnClick(u.openSettings).Children(func() {
		// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(gear).Size(ctlIcon, ctlIcon).Style(style.TextColor(col))
		// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		p.word(i18n.T("设置", "Settings")).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(col))
	})
}

// ---- The window ----

func (u *UI) settingsView() {
	c := ui.Current()
	useLook(u.shownSettings())
	p := windowPal(palette())
	// The window keeps the system's face, as the Mac's own settings do,
	// unless the skin has a face of its own.
	applyTheme(p, p.font != sans)
	settingsFocus(p)
	// TODO(mygo 1.0): .CaretColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.CaretColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	c.Root().Style(style.CaretColor(p.ink))
	for _, m := range u.set.toasts {
		c.Toast(m)
	}
	u.set.toasts = nil
	// While a shortcut is recorded its keys are the recording's, ⌘W too;
	// Escape ends the recording.
	if !u.set.rec.on {
		// TODO(mygo 1.0): c.OnShortcut is gone: ui.Shortcut(mods, key, fn), for as long as the component is shown; for the keys while the focus is inside an element, el.OnShortcut(mods, key, fn)
		c.OnShortcut(ui.Cmd, ui.KeyW, func() { u.closeWin(&u.set.win) })
		c.OnShortcut(ui.Cmd, ui.KeyF, func() { u.set.findH.Focus() })
	}
	// Escape clears a search, then closes the window as ⌘W does; not in a
	// text field, whose edit is kept only as the focus leaves it. The
	// search field, focused, clears itself on Escape.
	// A TV's window opens with the focus on the search field, which takes no
	// Back while it is empty: Android's own back would then put the whole
	// app away, with the settings still open in it.
	onEmptyFind := tvMode() && u.set.query == "" && u.set.findH.Focused()
	if !c.FocusTakesText() || onEmptyFind {
		escAway(func() {
			if u.set.rec.on { // as the recording takes it, when the click came in this frame
				u.endHotkeyRec()
				return
			}
			if u.set.query != "" {
				u.set.query = ""
				return
			}
			if u.set.winSec != "" && onPhone() { // a phone's back: to the list first
				u.set.winSec = ""
				return
			}
			u.closeWin(&u.set.win)
		})
	}
	if onPhone() {
		u.phoneSettingsWindow(p)
		return
	}
	sec := u.settingsSection()
	words := searchWords(u.set.query)
	title, scroll := sec.name(), sec.id
	if len(words) > 0 {
		title, scroll = i18n.T("搜索", "Search"), "search"
	}
	padX := float32(26)
	if settingsNarrow() {
		padX = 14
	}
	// TODO(mygo 1.0): .Background(p.paper) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch), style.Background(p.paper)).Children(func() {
		u.settingsSidebar(p)
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
			// The pane's title, in the title bar, which it drags by.
			// TODO(mygo 1.0): .Height(max(c.TitleBar().Height, 50)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Padding(c.TitleBar().Right + padX) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Height(max(c.TitleBar().Height, 50)), style.NoShrink(true), style.Padding(0, c.TitleBar().Right+padX, 0, padX), style.Gap(12), style.Align(style.Center)).DragWindow().Children(func() {
				// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				disp(ui.Text(title), p).Style(style.FontSize(textSection), style.FontWeight(700), style.TextColor(p.ink), style.Grow(1))
				if sec.id == "nearby" && len(words) == 0 {
					u.nearbyNetChip(p)
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if busy := u.pending("settings"); busy {
					// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					shimmer(ui.Text(i18n.T("正在应用…", "Applying…")).Style(style.FontSize(12), style.FontWeight(500), style.TextColor(p.mute)), busy, p)
				}
			})
			ui.ScrollView().Key(scroll).Style(style.Grow(1), style.Padding(0, padX, 24, padX)).Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if len(words) > 0 {
					u.searchResults(p, words)
				} else {
					optLit = u.set.lighting(sec.id)
					if optLit != nil {
						// TODO(mygo 1.0): c.WindowActive() returns a ui.Reader[bool] in 1.0: read it with Get in a binding to follow it
						optLit.dim = !c.WindowActive()
					}
					defer func() { optLit = nil }()
					ui.Column().Children(func() { sec.body(u, p, u.shownSettings()) })
				}
			})
		})
		skinDeco(p, "settings")
	})
}

// settingsFocus rings what has the keyboard focus in the settings in the
// ink, a little out from its edge: the theme's ring is the accent, which
// a switch that is on is filled with, and there the ring would vanish.
func settingsFocus(p *pal) {
	c := ui.Current()
	t := *c.Theme()
	t.Focus, t.FocusRingWidth, t.FocusRingOffset = p.ink.Alpha(.75), 2, 2
	c.SetTheme(&t)
}

// settingsSection is a page of the settings window, as the sidebar lists it.
type settingsSection struct {
	id, zh, en string
	icon       *ui.SVG
	body       func(u *UI, c *ui.Context, p *pal, s settings.Settings)
}

func (sec settingsSection) name() string { return i18n.T(sec.zh, sec.en) }

func icon(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
}

// settingsSections is filled in init: its bodies reach the window that
// lists it, which a variable's initializer may not.
var settingsSections []settingsSection

func init() {
	all := []settingsSection{
		{"general", "通用", "General", icon(`<path d="M4 6h10M18 6h2M4 12h4M12 12h8M4 18h12M20 18h0"/><circle cx="16" cy="6" r="2"/><circle cx="10" cy="12" r="2"/><circle cx="18" cy="18" r="2"/>`), (*UI).generalSection},
		{"look", "外观", "Appearance", icon(`<path d="M12 3a9 9 0 1 0 0 18c1.1 0 2-.9 2-2 0-.5-.2-1-.5-1.3-.3-.4-.5-.8-.5-1.3 0-1.1.9-2 2-2h2.4A4.6 4.6 0 0 0 21 9.8C21 6 17 3 12 3z"/><circle cx="7.5" cy="11" r="1.2"/><circle cx="10.5" cy="7" r="1.2"/><circle cx="15.5" cy="7.5" r="1.2"/>`), (*UI).lookSection},
		{"inbound", "入站", "Inbound", icon(`<path d="M12 3v12"/><path d="m7 10 5 5 5-5"/><path d="M4 15v4a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-4"/>`), (*UI).inboundSection},
		{"core", "内核", "Core", icon(`<rect x="5" y="5" width="14" height="14" rx="2"/><rect x="9" y="9" width="6" height="6" rx="1"/><path d="M9 2v3M15 2v3M9 19v3M15 19v3M2 9h3M2 15h3M19 9h3M19 15h3"/>`), (*UI).coreSection},
		{"dns", "DNS", "DNS", icon(`<circle cx="12" cy="12" r="9"/><path d="M3 12h18"/><path d="M12 3a14 14 0 0 1 0 18a14 14 0 0 1 0-18z"/>`), (*UI).dnsSection},
		{"sniffer", "嗅探", "Sniffing", icon(`<circle cx="11" cy="11" r="7"/><path d="m20 20-4-4"/><path d="M8 11h6"/>`), (*UI).snifferSection},
		{"tun", "TUN", "TUN", icon(`<path d="M12 3 3 8l9 5 9-5-9-5z"/><path d="m3 13 9 5 9-5"/>`), (*UI).tunSection},
		{"devnet", "开发者网络", "Developer networks", icon(`<rect x="3" y="4" width="18" height="16" rx="2"/><path d="m7 9 3 3-3 3"/><path d="M13 15h4"/>`), (*UI).devnetSection},
		{"geo", "GeoData", "GeoData", icon(`<circle cx="12" cy="12" r="9"/><path d="M3.6 9h16.8M3.6 15h16.8"/><path d="M12 3c2.5 2.7 3.8 5.7 3.8 9s-1.3 6.3-3.8 9c-2.5-2.7-3.8-5.7-3.8-9S9.5 5.7 12 3z"/>`), (*UI).geoSection},
		{"controller", "外部控制", "Controller", icon(`<rect x="3" y="4" width="18" height="14" rx="2"/><path d="M7 9l3 3-3 3M12 15h5"/>`), (*UI).controllerSection},
		{"mcp", "MCP", "MCP", icon(`<path d="M12 8V4H8"/><rect x="4" y="8" width="16" height="12" rx="2"/><path d="M2 14h2M20 14h2M9 13v2M15 13v2"/>`), (*UI).mcpSection},
		{"nearby", "附近的 Bowel", "Nearby", icon(`<circle cx="12" cy="12" r="2"/><path d="M7.8 7.8a6 6 0 0 0 0 8.4M16.2 7.8a6 6 0 0 1 0 8.4M4.9 4.9a10 10 0 0 0 0 14.2M19.1 4.9a10 10 0 0 1 0 14.2"/>`), (*UI).nearbySection},
		{"backup", "备份与恢复", "Backup & restore", icon(`<path d="M7 18a4 4 0 0 1 0-8 5.5 5.5 0 0 1 10.6-1.5A4 4 0 0 1 18 18"/><path d="M12 19v-6"/><path d="m9 15 3-3 3 3"/>`), (*UI).backupSection},
		{"about", "关于", "About", icon(`<circle cx="12" cy="12" r="9"/><path d="M12 11v5"/><path d="M12 8h.01"/>`), (*UI).aboutSection},
	}
	// The sections in the groups' order (settingsGroups): every one is
	// listed by a group, so none drops out of the window.
	for _, g := range settingsGroups {
		for _, id := range g.ids {
			if i := slices.IndexFunc(all, func(sec settingsSection) bool { return sec.id == id }); i >= 0 {
				settingsSections = append(settingsSections, all[i])
				all = slices.Delete(all, i, i+1)
			}
		}
	}
	settingsSections = append(settingsSections, all...) // a section a group forgot still shows, last
	if onAndroid {                                      // no MCP server runs on Android (app_mcp.go), nor any agent to use one
		settingsSections = slices.DeleteFunc(settingsSections, func(sec settingsSection) bool { return sec.id == "mcp" })
	}
}

// settingsGroups order the sections and gather them under a few names, in
// the desktop's sidebar, the phone's list and the TV's: what most people
// change first, then what joins Bowel to other devices and keeps its data,
// then the core's own options, which a default suits; 关于, with what
// resets, last. The TV's 手机 (ui_tv.go) goes first where it is added.
var settingsGroups = []struct {
	zh, en string
	ids    []string
}{
	{"常用", "Common", []string{"phone", "general", "look", "tun", "inbound", "dns"}},
	{"设备与数据", "Devices & data", []string{"nearby", "devnet", "tailnet", "backup"}}, // tailnet: Android's alone (ui_tailnet.go)
	{"高级", "Advanced", []string{"core", "sniffer", "geo", "controller", "mcp"}},
	{"", "", []string{"about"}},
}

// groupSections are the sections of group g there are on this platform.
func groupSections(ids []string) []settingsSection {
	var out []settingsSection
	for _, id := range ids {
		if sec := sectionByID(id); sec.id != "" {
			out = append(out, sec)
		}
	}
	return out
}

// settingsSection is the page chosen in the sidebar, the first at first.
func (u *UI) settingsSection() settingsSection {
	for _, sec := range settingsSections {
		if sec.id == u.set.section {
			return sec
		}
	}
	u.set.section = settingsSections[0].id
	return settingsSections[0]
}

func coreStateWord(state string) string {
	switch state {
	case "running":
		return i18n.T("运行中", "Running")
	case "starting":
		return i18n.T("正在启动", "Starting")
	case "stopped":
		return i18n.T("未运行", "Stopped")
	case "error":
		return i18n.T("出错", "Error")
	}
	return ""
}

// sideItem is a sidebar's item in a skin with a terminal's manners. The
// toolkit draws every icon in the theme color and fills the chosen row
// only while the sidebar has the focus; here the icon is painted gray in
// the room left for it, and the chosen row is in the theme color, focus
// or not: filled with it, or in a box of brackets where the skin has
// those.
func sideItem(p *pal, id string, icon *ui.SVG, label string, on bool) {
	e := ui.SidebarItem(id, nil, label).Key(id).Style(style.Padding(6, 8, 6, 32))
	col := p.mute
	switch {
	case on && p.brackets():
		// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		e.Background(style.Color{}).TextColor(p.accentLine)
		col = p.accentLine
	case on:
		// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		e.Background(p.accent).TextColor(p.onAccent)
		col = p.onAccent
	}
	e.Draw(func(pt *ui.Painter, r ui.Rect) {
		if on && p.brackets() {
			bracketBox(pt, r, p.accentLine, false)
		}
		pt.Icon(icon, ui.Rect{X: r.X + 8, Y: r.Y + (r.H-16)/2, W: 16, H: 16}, col)
	})
}

// settingsSidebar lists the sections, under the window's controls, with
// the core's version and state at its foot.
// settingsNarrow is a window too narrow for the section list and the
// options at their full widths, as a tablet held upright (640 wide, with
// the rail): the list and the margins give the options room for two skin
// cards a row and words beside their controls.
func settingsNarrow() bool {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w, _ := c.Size()
	return w > 0 && w < 720
}

func (u *UI) settingsSidebar(p *pal) {
	c := ui.Current()
	w := float32(196)
	if p.mono() {
		w = 220 // "Developer networks" in a monospace
	}
	if settingsNarrow() {
		w -= 12 // a tablet held upright: the options get the room
	}
	// TODO(mygo 1.0): .Background(p.paper2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(w), style.NoShrink(true), style.Background(p.paper2), style.BorderColor(p.hair2), style.BorderWidth(0, 1, 0, 0)).Children(func() {
		// TODO(mygo 1.0): .Height(max(c.TitleBar().Height, 50)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Height(max(c.TitleBar().Height, 50)), style.NoShrink(true)).DragWindow()
		ui.Row().Style(style.NoShrink(true), style.Padding(0, 10, 10, 10)).Children(func() {
			// TODO(mygo 1.0): ui.SearchField takes a signal in 1.0, not a pointer: keep u.set.query in a *ui.Signal and pass it
			// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
			ui.SearchField(&u.set.query).
				Placeholder(i18n.T("搜索设置", "Search settings")).Key("find").Bind(&u.set.findH).
				Label(i18n.T("搜索设置", "Search settings")).
				Tooltip(i18n.T("搜索设置", "Search settings")+" "+shortcutLabel("F")).Style(style.Grow(1), style.Basis(0), style.MinWidth(0))
		})
		// While searching no page is chosen, so a click on any goes to it
		// and ends the search.
		sel := u.set.section
		if len(searchWords(u.set.query)) > 0 {
			sel = ""
		}
		// TODO(mygo 1.0): ui.Sidebar takes a signal in 1.0, not a pointer: keep sel in a *ui.Signal and pass it
		// TODO(mygo 1.0): .Background(p.paper2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Sidebar(&sel, func() {
			item := func(sec settingsSection) {
				if p.console {
					sideItem(p, sec.id, sec.icon, sec.name(), sel == sec.id)
					return
				}
				ui.SidebarItem(sec.id, sec.icon, sec.name()).Key(sec.id)
			}
			// The sections under their groups' names (settingsGroups);
			// 关于, in a group of its own, after a gap.
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for gi, g := range settingsGroups {
				secs := groupSections(g.ids)
				if len(secs) == 0 {
					continue
				}
				if g.zh == "" {
					ui.Box().Key(gi).Style(style.Height(10))
					for _, sec := range secs {
						item(sec)
					}
					continue
				}
				ui.SidebarSection(i18n.T(g.zh, g.en), nil, func() {
					for _, sec := range secs {
						item(sec)
					}
				}).Key(gi)

			}
		}).Key("nav").
			Style(style.Grow(1), style.Padding(0, 10), style.Background(p.paper2)).Label(i18n.T("设置", "Settings"))
		if sel != "" && (sel != u.set.section || u.set.query != "") {
			if u.set.query != "" {
				u.searchJump(sel, "")
			} else {
				u.set.section, u.set.lit = sel, nil
			}
		}
		cs := u.snap.Core
		ui.Row().Style(style.Gap(7), style.Padding(12, 18, 16, 18), style.Align(style.Center), style.MinWidth(0)).Children(func() {
			col := p.faint
			switch cs.State {
			case "running":
				col = p.good
			case "error":
				col = p.signal
			case "starting":
				col = p.warn
			}
			// TODO(mygo 1.0): .Radius(p.r(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Size(6, 6).Style(style.Radius(p.r(3)), style.Background(col), style.NoShrink(true))
			ver := "mihomo"
			if cs.Version != "" {
				ver += " " + cs.Version
			}
			// MinWidth(0): a line that doesn't wrap is otherwise as wide as
			// its words, and a long version runs into the pane.
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(ver).Style(style.FontSize(11.5), style.TextColor(p.mute), style.NoWrap(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0)).Tooltip(ver)
		})
	})
}

// ---- Search ----

// optFinder is the settings search as a frame draws its results: the
// words typed, and the section being drawn, whose title goes before its
// first option that matches.
type optFinder struct {
	words []string
	sec   string
	head  func()
	jump  func(title string)
	hits  int
}

// optFind is the search the settings window is drawing; nil while it
// shows one section whole. Set and read on the main thread, in one frame.
var optFind *optFinder

func searchWords(q string) []string { return strings.Fields(strings.ToLower(q)) }

// searching tells whether search results are being drawn, which leave out
// what isn't an option: a section's note, its headings, its other parts.
func searching() bool { return optFind != nil }

// optMatch tells whether an option, by its name and what it does, is
// drawn: always, outside a search; in one, when each word typed is in
// them or in its section's name. The first in a section draws its title.
func optMatch(texts ...string) bool {
	f := optFind
	if f == nil {
		return true
	}
	hay := strings.ToLower(f.sec + "\n" + strings.Join(texts, "\n"))
	for _, w := range f.words {
		if !strings.Contains(hay, w) {
			return false
		}
	}
	if h := f.head; h != nil {
		f.head = nil
		h()
	}
	f.hits++
	return true
}

// searchResults draws every section's options that match words, under
// their sections' titles.
func (u *UI) searchResults(p *pal, words []string) {
	f := &optFinder{words: words}
	optFind = f
	defer func() { optFind = nil }()
	s := u.shownSettings()
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, sec := range settingsSections {
		f.sec, f.head = sec.name(), func() { u.searchHead(p, sec) }
		f.jump = func(title string) { u.searchJump(sec.id, title) }
		if onPhone() { // a phone has no sidebar: the section is a page pushed
			f.jump = func(title string) {
				u.searchJump(sec.id, title)
				u.phoneShowSection(sec.id)
			}
		}
		ui.Column().Key(sec.id).Children(func() { sec.body(u, p, s) })
	}
	if f.hits == 0 {
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(i18n.T("没有相符的设置", "No settings match")).Style(style.FontSize(13), style.TextColor(p.mute), style.Padding(48, 0), style.AlignSelf(style.Center))
	}
}

// searchHead is a section's title among the search results; a click opens
// the section and ends the search.
func (u *UI) searchHead(p *pal, sec settingsSection) {
	ui.Row().Style(style.Padding(16, 0, 0, 0)).Children(func() {
		// TODO(mygo 1.0): .Radius(p.r(6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		b := ui.ButtonBase().Key("head").Style(style.Padding(3, 7, 3, 5), style.Radius(p.r(6))).Label(sec.name()).
			Tooltip(i18n.T("打开这一页", "Open this page"))
		col := p.mute
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if b.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			b.Background(p.hair2)
			col = p.ink2
		}
		b.OnClick(func() {
			u.searchJump(sec.id, "")
			if onPhone() {
				u.phoneShowSection(sec.id)
			}
		}).Children(func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(sec.icon).Size(13, 13).Style(style.TextColor(col))
				// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(sec.name()).Style(style.FontSize(11.5), style.FontWeight(700), style.TextColor(col))
			})
		})
	})
}

// optLight is what a jump from the search lights up on the section it
// opens: the one option it named, or else every option the search's words
// match there. Its titles flash, and the page scrolls to the first.
type optLight struct {
	sec    string
	words  []string
	title  string
	run    uint64
	at     time.Time
	scroll bool // still to scroll to the first
	// dim is whether the window is not active, where the flash fades to
	// gray as AppKit fades an inactive window's selection.
	dim bool
}

// optLit is the light of the section being drawn, nil when none; as
// optFind, set and read on the main thread, in one frame.
var optLit *optLight

// litFor is how long a jump's flash lasts.
const litFor = 1900 * time.Millisecond

// litFrames is the flash: on, a blink, on, and fading.
var litFrames = []ui.Keyframe{
	{At: 0, Value: 0},
	{At: 120 * time.Millisecond, Value: 1, Ease: ui.EaseOut},
	{At: 420 * time.Millisecond, Value: 1},
	{At: 600 * time.Millisecond, Value: .15, Ease: ui.EaseInOut},
	{At: 780 * time.Millisecond, Value: 1, Ease: ui.EaseInOut},
	{At: 1200 * time.Millisecond, Value: 1},
	{At: litFor, Value: 0, Ease: ui.EaseInOut},
}

// searchJump ends the search on section sec, lighting the option titled
// title there, or with none every option the search matched in it.
func (u *UI) searchJump(sec, title string) {
	u.set.litRun++
	u.set.lit = &optLight{sec: sec, words: searchWords(u.set.query), title: title, run: u.set.litRun, at: time.Now(), scroll: true}
	u.set.section, u.set.query = sec, ""
}

// lighting is the light for section sec as it is drawn: the last jump's,
// while it flashes.
func (s *settingsUI) lighting(sec string) *optLight {
	l := s.lit
	if l == nil || l.sec != sec || time.Since(l.at) > litFor+100*time.Millisecond {
		s.lit = nil
		return nil
	}
	return l
}

// lights tells whether an option, by its title and what it does, is lit.
// Without a title named, a word may be in the section's name, as in the
// search, but one at least must be in the option's own words.
func (l *optLight) lights(texts []string) bool {
	if l.title != "" {
		return len(texts) > 0 && texts[0] == l.title
	}
	hay := strings.ToLower(strings.Join(texts, "\n"))
	own := false
	for _, w := range l.words {
		if strings.Contains(hay, w) {
			own = true
		} else if sec := sectionByID(l.sec); !strings.Contains(strings.ToLower(sec.name()), w) {
			return false
		}
	}
	return own
}

func sectionByID(id string) settingsSection {
	for _, sec := range settingsSections {
		if sec.id == id {
			return sec
		}
	}
	return settingsSection{}
}

// optFlash lights an option's title, e, when the jump that opened its page
// lit it: its title, and texts after, the rest of what it says. The first
// lit comes into view.
func optFlash(e ui.Element, p *pal, texts ...string) ui.Element {
	l := optLit
	if l == nil || !l.lights(texts) {
		return e
	}
	a := e.Keyframes("lit", litFrames, ui.KeyframeOptions{Run: l.run, NonMotion: true})
	col := p.accent.Alpha(.3 * a)
	if l.dim {
		col = p.mute.Alpha(.22 * a)
	}
	e.Background(col).Shadow(0, 0, 0, 4, col).Radius(p.r(3))
	if l.scroll {
		l.scroll = false
		e.ScrollIntoView(ui.ScrollIntoViewOptions{Align: style.Center, Animation: &ui.Smooth})
	}
	return e
}

// sectionNote is the line under a section's title saying what it is about.
func sectionNote(p *pal, s string) {
	if searching() {
		return
	}
	sc := optSc()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if optTV { // the TV's options are cards: no rule between them and this
		// TODO(mygo 1.0): .FontSize(sc.desc) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding(sc.padY) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(s).Style(style.FontSize(sc.desc), style.TextColor(p.mute), style.Padding(0, 2, sc.padY, 2))
		return
	}
	// TODO(mygo 1.0): .FontSize(sc.desc) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(sc.padY/2 + 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .BorderColor(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(s).Style(style.FontSize(sc.desc), style.TextColor(p.mute), style.Padding(0, 0, sc.padY/2+1, 0), style.BorderColor(p.hair), style.BorderWidth(0, 0, 1, 0))
}

// androidRows is onAndroid as the settings' rows go by it, leaving out
// those Android has no use for; a test sets it to see Android's rows.
var androidRows = onAndroid

func (u *UI) generalSection(p *pal, s settings.Settings) {
	note := i18n.T("Bowel 自己的偏好：语言、启动和快捷键", "Bowel's own preferences: language, startup and shortcuts")
	if androidRows {
		note = i18n.T("Bowel 自己的偏好：语言和通知", "Bowel's own preferences: language and the notification")
	}
	sectionNote(p, note)
	optRow(p, i18n.T("语言", "Language"), i18n.T("界面使用的语言", "The language of the interface"), func() {
		names := make([]string, len(i18n.Languages))
		for i, l := range i18n.Languages {
			names[i] = i18n.Names[l]
		}
		sel := max(0, slices.Index(i18n.Languages, s.Language))
		if optSeg(p, "lang", i18n.T("语言", "Language"), &sel, names) && i18n.Languages[sel] != s.Language {
			l := i18n.Languages[sel]
			i18n.Set(l) // at once; the app saves it after
			u.setOpt(func(s *settings.Settings) { s.Language = l })
		}
	})

	// Android has no open at login nor global shortcut (mygo: unsupported).
	// What a restart brings back there is the VPN, with no window
	// (BootReceiver): 开机后恢复 VPN in the VPN's section (ui_vpn_android.go),
	// so 静默启动 has nothing to hide.
	if !androidRows {
		optHeading(p, i18n.T("启动", "Startup"))
		loginDesc := loginLabel(runtime.GOOS)
		if u.snap.LoginNeedsAdmin && u.snap.OpenAtLogin {
			loginDesc = loginAdminNote()
		}
		u.optToggle(p, "login", i18n.T("开机启动", "Open at login"), loginDesc, u.snap.OpenAtLogin, false, func(on bool) {
			u.snap.OpenAtLogin = on // shown at once; the next snapshot says what the system did
			if u.app != nil {
				go func() {
					if err := u.app.setOpenAtLogin(on); err != nil {
						u.settingsToast(err.Error())
						u.app.refresh()
					}
				}()
			}
		})
		// 静默启动 is only for an open at login (app.go): shown under it.
		optSub(p, u.snap.OpenAtLogin || s.StartHidden, func() {
			u.optSwitch(p, "hidden", i18n.T("静默启动", "Start hidden"), startHiddenDesc(), s.StartHidden,
				func(s *settings.Settings, on bool) { s.StartHidden = on })
		})
		u.hotkeyOption(p, s)
	}

	optHeading(p, trayHeading(runtime.GOOS))
	title, desc := traySpeedLabel(runtime.GOOS)
	if androidRows {
		// The VPN's notification has always shown the rates: on unless
		// turned off, where the menu bar's are off unless asked for.
		u.optSwitch(p, "trayspeed", title, desc, !s.NoNotifySpeed,
			func(s *settings.Settings, on bool) { s.NoNotifySpeed = !on })
		return
	}
	u.optSwitch(p, "trayspeed", title, desc, s.TraySpeed,
		func(s *settings.Settings, on bool) { s.TraySpeed = on })
	// Only the menu bar stacks them: the Windows tray tells them in a
	// tooltip, and a Linux indicator's label is one line.
	if traySpeedStacks(runtime.GOOS) {
		optSub(p, s.TraySpeed, func() {
			title, desc := traySpeedTwoLinesLabel()
			u.optSwitch(p, "trayspeed2", title, desc, s.TraySpeedTwoLines,
				func(s *settings.Settings, on bool) { s.TraySpeedTwoLines = on })
		})
	}
}

// trayHeading names the group of the options for the menu bar's icon, as
// the system goos calls the place.
func trayHeading(goos string) string {
	switch goos {
	case "windows", "linux":
		return i18n.T("托盘", "Tray")
	case "android":
		return i18n.T("通知", "Notification")
	}
	return i18n.T("菜单栏", "Menu bar")
}

// lookSection is 外观: the short rows first, light or dark, the theme
// color, the board's borders and the skin's motion, so that a remote or a
// thumb reaches them at once; then the skins, a large grid, and the skins
// to install under them.
func (u *UI) lookSection(p *pal, s settings.Settings) {
	c := ui.Current()
	sectionNote(p, i18n.T("皮肤、深浅色和主题色", "The skin, light or dark, and the theme color"))
	optRow(p, i18n.T("深浅色", "Light and dark"), phoneSays(i18n.T("浅色、深色，或跟随 Mac 的设置", "Light, dark, or as the Mac is set")), func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if f := skinByID(s.Skin).fixed(); f != "" {
			word := i18n.T("这款皮肤只有深色", "This skin is dark only")
			if f == "light" {
				word = i18n.T("这款皮肤只有浅色", "This skin is light only")
			}
			// TODO(mygo 1.0): .FontSize(optSc().value) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(word).Style(style.FontSize(optSc().value), style.TextColor(p.mute))
			return
		}
		names := []string{i18n.T("跟随系统", "System"), i18n.T("浅色", "Light"), i18n.T("深色", "Dark")}
		sel := max(0, slices.Index(settings.Appearances, s.Appearance))
		if optSeg(p, "appearance", i18n.T("深浅色", "Light and dark"), &sel, names) && settings.Appearances[sel] != s.Appearance {
			a := settings.Appearances[sel]
			u.setOpt(func(s *settings.Settings) { s.Appearance = a })
		}
	})
	optRow(p, i18n.T("主题色", "Theme color"), i18n.T("按钮、开关和选中项的颜色", "The color of buttons, switches and what is selected"), func() {
		ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
			for _, a := range accentPresets {
				u.accentSwatch(p, a.hex, i18n.T(a.zh, a.en), strings.EqualFold(s.Accent, a.hex))
			}
		})
		custom := s.Accent
		if custom == "ink" {
			custom = ""
		}
		u.optText(p, "accent", i18n.T("主题色", "Theme color"), custom, 86, func(v string) {
			v = strings.ToUpper(strings.TrimSpace(v))
			if v != "" && v[0] != '#' {
				v = "#" + v
			}
			if v == "" {
				v = "ink"
			}
			if !settings.ValidAccent(v) {
				u.settingsToast(i18n.T("主题色要写成 #RRGGBB", "The theme color must be #RRGGBB"))
				return
			}
			u.setOpt(func(s *settings.Settings) { s.Accent = v })
		}).Style(style.Margin(0, 0, 0, 6))
	})
	optRow(p, i18n.T("边框", "Borders"), i18n.T("首页各块之间的线：笔直，或像 logo 一样弯曲", "The lines between the home board's blocks: straight, or bending like the logo's"), func() {
		names := []string{i18n.T("笔直", "Straight"), i18n.T("弯曲", "Twisted")}
		sel := max(0, slices.Index(settings.BorderStyles, s.Borders))
		if optSeg(p, "borders", i18n.T("边框", "Borders"), &sel, names) && settings.BorderStyles[sel] != s.Borders {
			b := settings.BorderStyles[sel]
			u.setOpt(func(s *settings.Settings) { s.Borders = b })
		}
	})
	u.optSwitch(p, "skinmotion", i18n.T("皮肤动效", "Skin motion"),
		i18n.T("飘雪、闪烁的彩灯这类会动的装饰；关掉后静止不动，不再占用 CPU", "Decorations that move, as falling snow and twinkling lights; off, they hold still and use no CPU"),
		!s.SkinStill, func(s *settings.Settings, on bool) { s.SkinStill = !on })
	optWide(p, i18n.T("皮肤", "Skin"), i18n.T("整个界面的颜色、字体、圆角与质感；主题色随之换成皮肤自己的", "The whole interface's colors, type, corners and texture; the theme color changes to the skin's own"), func() {
		// As many columns as cards skinCardW wide fit the width the grid
		// had last frame, which they share: no column of empty room at the
		// right on a wide window, two on a tablet held upright.
		grid := ui.Box().Key("skins").Style(style.Gap(10), style.Grow(1), style.MinWidth(0))
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		win, _ := c.Size()
		cols, ok := skinCols[int(win)]
		if !ok {
			cols = 3
		}
		if w := grid.LayoutBounds().W; w > 0 {
			if fit := max(1, int((w+10)/(skinCardW+10))); fit != cols {
				// Drawn with the wrong count: draw again with this one.
				skinCols[int(win)] = fit
				// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
				// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
				c.Invalidate()
			}
		}
		// TODO(mygo 1.0): .Columns is an attribute now: put s.Columns(…) in the element's Style, given a signal or a function of the state
		grid.Columns(cols).Children(func() {
			for i := range skins {
				u.skinCard(p, &skins[i], skinByID(s.Skin).id == skins[i].id)
			}
		})
	})
	u.skinGallerySection(p, s) // the skins to install, under the built-in ones (ui_skin_gallery.go)
}

// traySpeedTwoLinesLabel names the option that puts the menu bar's rates on
// two lines.
func traySpeedTwoLinesLabel() (title, desc string) {
	return i18n.T("网速分两行显示", "Show the speed on two lines"),
		i18n.T("上传在上、下载在下，在菜单栏里占的宽度更窄", "Upload on top and download below, which takes less room in the menu bar")
}

// loginLabel is what 开机启动 does, in the words of the system.
func loginLabel(goos string) string {
	switch goos {
	case "windows":
		return i18n.T("登录 Windows 时自动打开 Bowel", "Open Bowel when you sign in to Windows")
	case "linux":
		return i18n.T("登录桌面时自动打开 Bowel", "Open Bowel when you log in to the desktop")
	}
	return i18n.T("登录 Mac 时自动打开 Bowel", "Open Bowel when you log in to this Mac")
}

// loginAdminNote is said in place of loginLabel when Windows won't start
// bowel at login because the program is marked to run as administrator.
func loginAdminNote() string {
	return i18n.T("bowel.exe 设成了以管理员身份运行，Windows 登录时会跳过它。在 bowel.exe 的属性 › 兼容性中取消勾选「以管理员身份运行此程序」，「更改所有用户的设置」里也要取消",
		"bowel.exe is set to run as administrator, so Windows skips it at sign-in. In bowel.exe’s Properties › Compatibility, clear “Run this program as an administrator”, under “Change settings for all users” too")
}

// traySpeedLabel names the option that puts the rates by the menu bar icon,
// as the system goos shows them (trayText).
func traySpeedLabel(goos string) (title, desc string) {
	switch goos {
	case "windows":
		return i18n.T("在托盘图标上显示网速", "Show network speed on the tray icon"),
			i18n.T("接管时，鼠标停在托盘图标上会显示实时的下载和上传速度", "While taken over, hovering the tray icon shows the live download and upload rates")
	case "linux":
		return i18n.T("在托盘图标旁显示网速", "Show network speed beside the tray icon"),
			i18n.T("接管时，实时的下载和上传速度显示在图标旁边；有些桌面的面板不显示这段文字", "While taken over, the live download and upload rates stand beside the icon; some desktops’ panels don’t show this text")
	case "android":
		return i18n.T("在通知栏显示网速", "Show network speed in the notification"),
			i18n.T("接管时，实时的下载和上传速度显示在 VPN 的通知里", "While taken over, the live download and upload rates show in the VPN's notification")
	}
	return i18n.T("在菜单栏显示网速", "Show network speed in the menu bar"),
		i18n.T("接管时，实时的下载和上传速度显示在图标旁边", "While taken over, the live download and upload rates stand beside the icon")
}

// skinCard is one skin to pick: a small board in its own colors, faces,
// corners and texture, as the Mac's appearance draws it, with its name
// under it; ringed when it is the one in use.
// skinCardW is a skin card's narrowest width, its ring included; the
// cards share what is left of a row.
const skinCardW = 157

// skinCols is how many skin cards a row held last time in a window as
// wide as the key, the count to draw with until the grid's width says
// otherwise. Keyed by the window's width, so two windows showing the
// skins do not each redraw for the other's count.
var skinCols = map[int]int{}

func (u *UI) skinCard(p *pal, k *skin, on bool) {
	sp := *k.pal(p.dark)
	sp.setAccent(k.accent)
	ring := style.Transparent
	// TODO(mygo 1.0): .Radius(p.r(12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key("skin-"+k.id).Style(style.Direction(style.Vertical), style.MinWidth(0), style.Gap(7), style.Padding(4), style.Radius(p.r(12))).
		Label(k.name()).Tooltip(k.note())
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case on && p.brackets():
		picked(b, p, on)
	case on:
		ring = p.ink
	case b.Hovered():
		ring = p.hair
	}
	// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
	b.Border(1.5, ring).OnClick(func() {
		if !on {
			u.setOpt(func(s *settings.Settings) { skinPick(s, k.id) })
		}
	}).Children(func() {
		// TODO(mygo 1.0): .Radius(max(sp.r(8), 2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(sp.paper) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.AlignSelf(style.Stretch), style.Height(92), style.Radius(max(sp.r(8), 2)), style.Background(sp.paper), style.BorderWidth(1), style.BorderColor(p.hair), style.Overflow(style.Clip)).Children(func() {
			ui.Column().Style(style.Padding(9, 10), style.Gap(5)).Children(func() {
				ui.Row().Style(style.Gap(3)).Children(func() {
					// TODO(mygo 1.0): .Radius(sp.r(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(sp.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					lit(ui.Box().Size(26, 8).Style(style.Radius(sp.r(4)), style.Background(sp.accent)), &sp)
					// TODO(mygo 1.0): .Radius(sp.r(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(sp.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Size(18, 8).Style(style.Radius(sp.r(4)), style.Background(sp.hair))
					// TODO(mygo 1.0): .Radius(sp.r(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(sp.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Size(18, 8).Style(style.Radius(sp.r(4)), style.Background(sp.hair))
				})
				// TODO(mygo 1.0): .TextColor(sp.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				disp(ui.Text(i18n.T("香港 03", "Tokyo 03")), &sp).Style(style.FontSize(19), style.FontWeight(700), style.TextColor(sp.ink), style.NoWrap(true))
				ui.Row().Style(style.Gap(2), style.Height(18), style.Align(style.End)).Children(func() {
					for i := 0; i < 18; i++ {
						id := []string{"media", "default", "ai", "dev", "media", "default"}[i%6]
						h := 5 + 13*hash(i+len(k.id))
						// TODO(mygo 1.0): .Background(sp.routeColor(id)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Size(5, h).Style(style.Background(sp.routeColor(id)))
					}
				})
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if sp.pack.Surface("card") != nil {
				place := "pick-" + k.id
				ui.Box().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill)).IgnoreInput(true).Draw(func(pt *ui.Painter, r ui.Rect) { cardSurface(pt, r, &sp, place) })
			}
		})
		ui.Row().Style(style.Gap(6), style.Padding(0, 2, 2, 2), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(k.name()).Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(p.ink))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if k.fixed() == "dark" {
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(i18n.T("深色", "Dark")).Style(style.FontSize(10.5), style.TextColor(p.mute))
			}
		})
	})
}

// accentSwatch is one theme color to pick: a dot of it, ringed when it
// is the one in use.
func (u *UI) accentSwatch(p *pal, hex, name string, on bool) {
	col := p.ink
	if hex != "ink" {
		col = style.Hex(accentHex(hex, p.dark))
	}
	ring := style.Transparent
	if on {
		ring = p.ink
	}
	// TODO(mygo 1.0): .Radius(p.r(13)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.ButtonBase().Key("accent-"+hex).Size(26, 26).Style(style.Radius(p.r(13)), style.Padding(3), style.BorderWidth(1.5), style.BorderColor(ring)).
		Label(name).Tooltip(name).OnClick(func() {
		u.setOpt(func(s *settings.Settings) { s.Accent = hex })
	}).Children(func() {
		// TODO(mygo 1.0): .Radius(p.r(8.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Size(17, 17).Style(style.Radius(p.r(8.5)), style.Background(col), style.BorderWidth(1), style.BorderColor(p.hair))
	})
}

func (u *UI) inboundSection(p *pal, s settings.Settings) {
	sectionNote(p, i18n.T("流量从哪里进到 mihomo", "Where traffic enters mihomo"))
	optRow(p, i18n.T("混合端口", "Mixed port"), i18n.T("HTTP 和 SOCKS5 共用一个端口，系统代理指向它", "One port for both HTTP and SOCKS5; the system proxy points at it"), func() {
		u.optNumber(p, "port", i18n.T("混合端口", "Mixed port"), s.MixedPort, "", func(v int) {
			u.setOpt(func(s *settings.Settings) { s.MixedPort = v })
		})
	})
	optRow(p, i18n.T("HTTP 端口", "HTTP port"), i18n.T("只收 HTTP 代理的端口，0 不开", "A port for HTTP proxying only; 0 is off"), func() {
		u.optNumber(p, "http", i18n.T("HTTP 端口", "HTTP port"), s.HTTPPort, "", func(v int) {
			u.setOpt(func(s *settings.Settings) { s.HTTPPort = v })
		})
	})
	optRow(p, i18n.T("SOCKS 端口", "SOCKS port"), i18n.T("只收 SOCKS5 的端口，0 不开", "A port for SOCKS5 only; 0 is off"), func() {
		u.optNumber(p, "socks", i18n.T("SOCKS 端口", "SOCKS port"), s.SocksPort, "", func(v int) {
			u.setOpt(func(s *settings.Settings) { s.SocksPort = v })
		})
	})

	optHeading(p, i18n.T("局域网", "LAN"))
	if gatewaySupported() {
		optRow(p, i18n.T("网关模式", "Gateway mode"), gatewayDesc(), func() { u.gatewaySwitch(p, "gateway", u.settingsToast) })
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if gatewaySupported() && u.gatewayShownOn() && !searching() {
		// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Padding(10, 0, 12, 0), style.BorderColor(p.hair2), style.BorderWidth(0, 0, 1, 0)).Children(func() { u.gatewayGuide(p, u.settingsToast) })
	}
	lan := i18n.T("同一网络里的设备可以把 Bowel 当代理用", "Devices on the same network can use Bowel as their proxy")
	if s.AllowLan && u.snap.Takeover.LanAddr != "" {
		lan = i18n.T("其他设备连 ", "Other devices connect to ") + u.snap.Takeover.LanAddr
		if user, pass, ok := lanLoginOf(s); ok && onAndroid {
			lan += fmt.Sprintf(i18n.T("，用户名 %s，密码 %s", ", user %s, password %s"), user, pass)
		}
	}
	if s.AllowLan && onAndroid && len(usersOf(s.Authentication)) == 0 {
		// A phone shares only with a login (droidlock.go): say so, not "on".
		lan = i18n.T("没有认证：手机不会共享给局域网。在下面的「认证」里加一个用户名:密码", "No login: the phone doesn't share with the LAN. Add a user:password under Authentication below")
	}
	u.optToggle(p, "lan", i18n.T("允许局域网连接", "Allow LAN connections"), lan, s.AllowLan, false, func(on bool) {
		u.setOpt(func(s *settings.Settings) {
			s.AllowLan = on
			if on && onAndroid {
				lanLogin(s) // as setLan: a phone's shared port is never open to anyone
			}
		})
	})
	// Who may connect, and how they sign in: only while the LAN may.
	optSub(p, s.AllowLan, func() {
		optWide(p, i18n.T("允许的地址", "Allowed addresses"), i18n.T("只有这些网段的设备能连，如 192.168.0.0/16", "Only devices in these networks may connect, as 192.168.0.0/16"), func() {
			u.optList(p, "lanips", i18n.T("允许的地址", "Allowed addresses"), s.LanAllowedIPs, func(v []string) {
				u.setOpt(func(s *settings.Settings) { s.LanAllowedIPs = v })
			})
		})
		optWide(p, i18n.T("认证", "Authentication"), i18n.T("用户名:密码；局域网设备要先登录，本机不用", "user:password; LAN devices sign in first, this Mac never does"), func() {
			u.optList(p, "auth", i18n.T("认证", "Authentication"), s.Authentication, func(v []string) {
				u.setOpt(func(s *settings.Settings) { s.Authentication = v })
			})
		})
	})

	optHeading(p, i18n.T("系统代理", "System proxy"))
	optWide(p, i18n.T("不走代理", "Bypass"), i18n.T("系统代理跳过这些域名和网段", "Domains and networks the system proxy skips"), func() {
		u.optList(p, "bypass", i18n.T("不走代理", "Bypass"), s.Bypass, func(v []string) {
			u.setOpt(func(s *settings.Settings) { s.Bypass = v })
		})
	})
	u.uwpRow(p)
}

// ipv6Note says what the IPv6 setting does, and what Auto is doing now.
func ipv6Note(mode core.IPv6Mode, st devnet.IPv6State) string {
	switch {
	case mode == core.IPv6Off:
		return i18n.T("只用 IPv4", "IPv4 only")
	case mode == core.IPv6On:
		return i18n.T("总是解析和连接 IPv6 地址，当前网络没有 IPv6 时可能连不上", "Always resolve and connect to IPv6 addresses. Sites may fail on a network without IPv6")
	case st.Usable:
		return fmt.Sprintf(i18n.T("现在已启用：%s 上的 IPv6 可用", "On now: IPv6 works on %s"), st.Iface)
	case st.Reason == devnet.IPv6NoAddress:
		return i18n.T("现在已停用：当前网络没有公网 IPv6 地址", "Off now: this network has no public IPv6 address")
	case st.Reason == devnet.IPv6Unreachable:
		return i18n.T("现在已停用：当前网络的 IPv6 连不通", "Off now: IPv6 doesn't reach the internet on this network")
	}
	return i18n.T("只在当前网络真正有 IPv6 时启用", "On only while the current network really has IPv6")
}

func (u *UI) coreSection(p *pal, s settings.Settings) {
	sectionNote(p, i18n.T("mihomo 自己的行为", "How mihomo itself behaves"))
	optRow(p, i18n.T("日志级别", "Log level"), i18n.T("「活动 · 日志」里内核日志的详细程度", "How detailed the core's log under Activity · Log is"), func() {
		// Five levels: a menu, not a row of segments.
		u.optSelect(p, "log", i18n.T("日志级别", "Log level"), settings.LogLevels, settings.LogLevels, s.LogLevel, func(v string) {
			u.setOpt(func(s *settings.Settings) { s.LogLevel = v })
		})
	})
	optRow(p, "IPv6", ipv6Note(s.IPv6, u.snap.Dev.Env.IPv6), func() {
		labels := []string{i18n.T("关闭", "Off"), i18n.T("自动", "Auto"), i18n.T("开启", "On")}
		sel := max(0, slices.Index(core.IPv6Modes, string(s.IPv6)))
		if optSeg(p, "ipv6", "IPv6", &sel, labels) && core.IPv6Modes[sel] != string(s.IPv6) {
			u.setOpt(func(s *settings.Settings) { s.IPv6 = core.IPv6Mode(core.IPv6Modes[sel]) })
		}
	})
	u.optSwitch(p, "unified", i18n.T("统一延迟", "Unified delay"), i18n.T("测速时扣掉握手，不同协议的延迟可以直接比较", "Leave out the handshake when testing, so delays of different protocols compare"), s.UnifiedDelay,
		func(s *settings.Settings, on bool) { s.UnifiedDelay = on })
	u.optSwitch(p, "tcpc", i18n.T("TCP 并发", "TCP concurrent"), i18n.T("一个域名有多个 IP 时同时连，用最先连上的", "When a domain has several IPs, dial them all and use the first to connect"), s.TCPConcurrent,
		func(s *settings.Settings, on bool) { s.TCPConcurrent = on })
	optRow(p, i18n.T("进程匹配", "Process matching"), i18n.T("找出连接来自哪个 App；strict 只在规则用到时找", "Find the app behind a connection; strict only when a rule needs it"), func() {
		u.optChoice(p, "findproc", i18n.T("进程匹配", "Process matching"), core.FindProcess, s.FindProcess, func(v string) {
			u.setOpt(func(s *settings.Settings) { s.FindProcess = v })
		})
	})
	optRow(p, i18n.T("TLS 指纹", "TLS fingerprint"), i18n.T("所有节点的 TLS 握手模仿的浏览器", "The browser every node's TLS handshake imitates"), func() {
		labels := make([]string, len(core.Fingerprints))
		for i, f := range core.Fingerprints {
			labels[i] = f
			if f == "" {
				labels[i] = i18n.T("不模仿", "None")
			}
		}
		u.optSelect(p, "fp", i18n.T("TLS 指纹", "TLS fingerprint"), core.Fingerprints, labels, s.Fingerprint, func(v string) {
			u.setOpt(func(s *settings.Settings) { s.Fingerprint = v })
		})
	})
	optRow(p, i18n.T("出站网卡", "Outbound interface"), i18n.T("流量从哪块网卡出去，如 en0；留空自动", "The interface traffic leaves by, as en0; empty picks it"), func() {
		u.optText(p, "iface", i18n.T("出站网卡", "Outbound interface"), s.Interface, 120, func(v string) {
			v = strings.TrimSpace(v)
			u.setOpt(func(s *settings.Settings) { s.Interface = v })
		}).Placeholder(i18n.T("自动", "Automatic"))
	})

	optHeading(p, i18n.T("连接保活", "Keep-alive"))
	optRow(p, i18n.T("保活间隔", "Keep-alive interval"), i18n.T("TCP keep-alive 探测的间隔", "How often TCP keep-alive probes"), func() {
		u.optNumber(p, "keepalive", i18n.T("保活间隔", "Keep-alive interval"), s.KeepAliveInterval, i18n.T("秒", "s"), func(v int) {
			u.setOpt(func(s *settings.Settings) { s.KeepAliveInterval = v })
		})
	})
	u.optSwitch(p, "nokeepalive", i18n.T("关闭保活", "Disable keep-alive"), i18n.T("省电，但空闲连接可能被中间设备断开", "Saves power, but idle connections may be dropped on the way"), s.DisableKeepAlive,
		func(s *settings.Settings, on bool) { s.DisableKeepAlive = on })

	optHeading(p, i18n.T("测速", "Testing"))
	optWide(p, i18n.T("测速地址", "Test URL"), i18n.T("Provider 健康检查用的地址；「其他流量」没改过测速站点时，也是它的主目标。其他路由在各自的节点列表里设置", "Used for provider health checks, and as Other's main target unless you changed its test sites. Other routes set theirs in their node list"), func() {
		u.optText(p, "testurl", i18n.T("测速地址", "Test URL"), s.TestURL, 0, func(v string) {
			v = strings.TrimSpace(v)
			u.setOpt(func(s *settings.Settings) { s.TestURL = v })
		})
	})
	optWide(p, i18n.T("下载测速文件", "Download test file"), i18n.T("「测下载」经节点下载的文件，要够大，能下几秒；可以换成你常用的下载源。留空用默认的", "The file Downloads fetches through each node. It should be big enough to take a few seconds; your usual download source works too. Empty uses the default"), func() {
		u.optText(p, "downloadurl", i18n.T("下载测速文件", "Download test file"), s.DownloadURL, 0, func(v string) {
			v = strings.TrimSpace(v)
			u.setOpt(func(s *settings.Settings) { s.DownloadURL = v })
		})
	})
	optRow(p, i18n.T("自动测速间隔", "Test interval"), i18n.T("「自动」多久测一次所有节点", "How often Auto tests every node"), func() {
		u.optNumber(p, "urltest", i18n.T("自动测速间隔", "Test interval"), s.URLTestInterval, i18n.T("秒", "s"), func(v int) {
			u.setOpt(func(s *settings.Settings) { s.URLTestInterval = v })
		})
	})
	optRow(p, i18n.T("切换容差", "Tolerance"), i18n.T("别的节点快过这么多，「自动」才换过去", "How much faster another node must be before Auto switches"), func() {
		u.optNumber(p, "tolerance", i18n.T("切换容差", "Tolerance"), s.URLTestTolerance, "ms", func(v int) {
			u.setOpt(func(s *settings.Settings) { s.URLTestTolerance = v })
		})
	})
	optRow(p, i18n.T("健康检查间隔", "Health check interval"), i18n.T("Provider 多久检查一次节点是否可用", "How often providers check that their nodes work"), func() {
		u.optNumber(p, "health", i18n.T("健康检查间隔", "Health check interval"), s.HealthInterval, i18n.T("秒", "s"), func(v int) {
			u.setOpt(func(s *settings.Settings) { s.HealthInterval = v })
		})
	})
}

func (u *UI) dnsSection(p *pal, s settings.Settings) {
	tunOn := u.snap.Takeover.Tun.Status == "on"
	note := i18n.T("域名怎么解析成 IP", "How domains resolve to IPs")
	if tunOn {
		note = i18n.T("TUN 开着，内置 DNS 总是启用", "TUN is on, so the built-in DNS is always on")
	}
	sectionNote(p, note)
	u.optSwitch(p, "dns", i18n.T("内置 DNS", "Built-in DNS"), i18n.T("不开 TUN 时也由 mihomo 解析域名，而不是系统", "Let mihomo resolve domains instead of the system, even without TUN"), s.DNS || tunOn,
		func(s *settings.Settings, on bool) { s.DNS = on }, tunOn)
	optRow(p, i18n.T("增强模式", "Enhanced mode"), i18n.T("fake-ip 更快；redir-host 返回真实 IP，兼容性更好", "fake-ip is faster; redir-host returns real IPs and is more compatible"), func() {
		u.optChoice(p, "dnsmode", i18n.T("增强模式", "Enhanced mode"), core.DNSModes, s.DNSMode, func(v string) {
			u.setOpt(func(s *settings.Settings) { s.DNSMode = v })
		})
	})
	if s.DNSMode == "fake-ip" {
		optRow(p, i18n.T("Fake-IP 网段", "Fake-IP range"), i18n.T("分给域名的假地址从这里取", "Where the fake addresses for domains come from"), func() {
			u.optText(p, "fakerange", i18n.T("Fake-IP 网段", "Fake-IP range"), s.FakeIPRange, 150, func(v string) {
				v = strings.TrimSpace(v)
				u.setOpt(func(s *settings.Settings) { s.FakeIPRange = v })
			})
		})
		optWide(p, i18n.T("Fake-IP 过滤", "Fake-IP filter"), i18n.T("这些域名拿真实 IP，如 +.lan、time.*.com", "These domains get real IPs, as +.lan or time.*.com"), func() {
			u.optList(p, "fakefilter", i18n.T("Fake-IP 过滤", "Fake-IP filter"), s.FakeIPFilter, func(v []string) {
				u.setOpt(func(s *settings.Settings) { s.FakeIPFilter = v })
			})
		})
	}

	optHeading(p, i18n.T("服务器", "Servers"))
	optWide(p, i18n.T("上游服务器", "Upstream servers"), i18n.T("DoH、DoT 链接或 IP", "DoH or DoT links, or IPs"), func() {
		u.optList(p, "ns", i18n.T("上游服务器", "Upstream servers"), s.Nameservers, func(v []string) {
			u.setOpt(func(s *settings.Settings) { s.Nameservers = v })
		})
	})
	optWide(p, i18n.T("引导服务器", "Bootstrap servers"), i18n.T("解析上面服务器自己的域名，要写 IP", "Resolve the servers above by name; must be IPs"), func() {
		u.optList(p, "defns", i18n.T("引导服务器", "Bootstrap servers"), s.DefaultNameservers, func(v []string) {
			u.setOpt(func(s *settings.Settings) { s.DefaultNameservers = v })
		})
	})
	optWide(p, i18n.T("备用服务器", "Fallback servers"), i18n.T("上游的结果不可信时（如境外 IP）改问它们；可留空", "Asked when the upstream answer looks wrong, as a foreign IP; may be empty"), func() {
		u.optList(p, "fallback", i18n.T("备用服务器", "Fallback servers"), s.Fallback, func(v []string) {
			u.setOpt(func(s *settings.Settings) { s.Fallback = v })
		})
	})
	optWide(p, i18n.T("节点域名服务器", "Servers for node names"), i18n.T("只用来解析节点的地址；可留空", "Only resolve the nodes' addresses; may be empty"), func() {
		u.optList(p, "proxyns", i18n.T("节点域名服务器", "Servers for node names"), s.ProxyNameservers, func(v []string) {
			u.setOpt(func(s *settings.Settings) { s.ProxyNameservers = v })
		})
	})
	optWide(p, i18n.T("节点域名策略", "Policy for node names"), i18n.T("域名=服务器，只用来解析这些节点的地址，如 +.example.com=https://dns.example/dns-query；其余节点照旧", "domain=server, only for these nodes' addresses, as +.example.com=https://dns.example/dns-query; other nodes stay as they are"), func() {
		u.optList(p, "proxypolicy", i18n.T("节点域名策略", "Policy for node names"), s.ProxyNameserverPolicy, func(v []string) {
			u.setOpt(func(s *settings.Settings) { s.ProxyNameserverPolicy = v })
		})
	})
	optWide(p, i18n.T("直连域名服务器", "Servers for direct connections"), i18n.T("解析走直连的域名；留空用上游服务器，写 system 用系统的 DNS", "Resolve names that connect directly; empty uses the upstream servers, system the system's DNS"), func() {
		u.optList(p, "directns", i18n.T("直连域名服务器", "Servers for direct connections"), s.DirectNameservers, func(v []string) {
			u.setOpt(func(s *settings.Settings) { s.DirectNameservers = v })
		})
	})
	optWide(p, i18n.T("域名策略", "Nameserver policy"), i18n.T("域名=服务器，如 +.corp.example=10.0.0.53；同一域名可写多条", "domain=server, as +.corp.example=10.0.0.53; a domain may repeat"), func() {
		u.optList(p, "policy", i18n.T("域名策略", "Nameserver policy"), s.NameserverPolicy, func(v []string) {
			u.setOpt(func(s *settings.Settings) { s.NameserverPolicy = v })
		})
	})
	u.optSwitch(p, "respect", i18n.T("遵循规则", "Respect rules"), i18n.T("DNS 查询也按分流规则走代理；要先填节点域名服务器", "DNS queries follow the routing rules too; needs servers for node names"), s.RespectRules,
		func(s *settings.Settings, on bool) { s.RespectRules = on })
	u.optSwitch(p, "h3", i18n.T("优先 HTTP/3", "Prefer HTTP/3"), i18n.T("DoH 服务器支持时用 HTTP/3", "Use HTTP/3 with DoH servers that support it"), s.PreferH3,
		func(s *settings.Settings, on bool) { s.PreferH3 = on })

	optHeading(p, "Hosts")
	u.optSwitch(p, "usehosts", i18n.T("使用 Hosts", "Use hosts"), i18n.T("先查下面的 Hosts", "Look up the hosts below first"), s.UseHosts,
		func(s *settings.Settings, on bool) { s.UseHosts = on })
	u.optSwitch(p, "syshosts", i18n.T("使用系统 Hosts", "Use the system's hosts"), i18n.T("也查 /etc/hosts", "Look up /etc/hosts too"), s.UseSystemHosts,
		func(s *settings.Settings, on bool) { s.UseSystemHosts = on })
	optWide(p, "Hosts", i18n.T("域名=IP，如 router.lan=192.168.1.1", "domain=IP, as router.lan=192.168.1.1"), func() {
		u.optList(p, "hosts", "Hosts", s.Hosts, func(v []string) {
			u.setOpt(func(s *settings.Settings) { s.Hosts = v })
		})
	})
	optRow(p, i18n.T("清除 DNS 缓存", "Flush DNS cache"), i18n.T("忘掉解析结果和 Fake-IP 映射，下次重新解析", "Forget resolved names and fake-ip mappings; they resolve again"), func() {
		u.optAction(p, "flush", i18n.T("清除", "Flush"), i18n.T("已清除 DNS 缓存", "DNS cache flushed"), func() error { return u.app.flushDNS() })
	})
}

func (u *UI) snifferSection(p *pal, s settings.Settings) {
	sectionNote(p, i18n.T("从流量里读出域名，让只有 IP 的连接也能按域名分流", "Read domains from the traffic, so connections with only an IP route by domain too"))
	u.optSwitch(p, "sniff", i18n.T("域名嗅探", "Sniffing"), i18n.T("读 HTTP 的 Host、TLS 和 QUIC 的 SNI", "Read HTTP's Host, and TLS's and QUIC's SNI"), s.Sniff,
		func(s *settings.Settings, on bool) { s.Sniff = on })
	u.optSwitch(p, "override", i18n.T("覆盖目标地址", "Override destination"), i18n.T("用嗅到的域名替换连接的目标，而不只用来匹配规则", "Connect to the sniffed domain, not only match rules with it"), s.SniffOverride,
		func(s *settings.Settings, on bool) { s.SniffOverride = on })
	u.optSwitch(p, "forcedns", i18n.T("强制 DNS 映射", "Force DNS mapping"), i18n.T("经 DNS 映射来的连接也嗅探", "Sniff connections mapped by DNS too"), s.SniffForceDNSMapping,
		func(s *settings.Settings, on bool) { s.SniffForceDNSMapping = on })
	u.optSwitch(p, "pureip", i18n.T("嗅探纯 IP", "Sniff pure IPs"), i18n.T("直接连 IP 的连接也嗅探", "Sniff connections made straight to an IP"), s.SniffParsePureIP,
		func(s *settings.Settings, on bool) { s.SniffParsePureIP = on })
	optHeading(p, i18n.T("端口", "Ports"))
	for _, pr := range []struct {
		key, name string
		val       []string
		set       func(*settings.Settings, []string)
	}{
		{"shttp", "HTTP", s.SniffHTTP, func(s *settings.Settings, v []string) { s.SniffHTTP = v }},
		{"stls", "TLS", s.SniffTLS, func(s *settings.Settings, v []string) { s.SniffTLS = v }},
		{"squic", "QUIC", s.SniffQUIC, func(s *settings.Settings, v []string) { s.SniffQUIC = v }},
	} {
		optWide(p, pr.name, i18n.T("在这些端口上嗅探 ", "Sniff ")+pr.name+i18n.T("，如 443 或 8080-8880", " on these ports, as 443 or 8080-8880"), func() {
			u.optList(p, pr.key, pr.name, pr.val, func(v []string) {
				u.setOpt(func(s *settings.Settings) { pr.set(s, v) })
			})
		})
	}
	optWide(p, i18n.T("跳过", "Skip"), i18n.T("这些域名不嗅探，如 +.push.apple.com", "Domains never sniffed, as +.push.apple.com"), func() {
		u.optList(p, "sskip", i18n.T("跳过", "Skip"), s.SniffSkip, func(v []string) {
			u.setOpt(func(s *settings.Settings) { s.SniffSkip = v })
		})
	})
}

func (u *UI) tunSection(p *pal, s settings.Settings) {
	sectionNote(p, u.homeTab("在「主控」页的接管里选用", "Picked under Takeover on the Control page", "在「代理」页的接管里选用", "Picked under Takeover on the Proxy page"))
	// Android has no system proxy, and its VpnService names the device:
	// neither row is there.
	if !androidRows {
		u.optToggle(p, "both", i18n.T("同时开系统代理", "System proxy too"), i18n.T("TUN 之外也设系统代理；「代理」页只选其一", "Set the system proxy beside TUN; the Proxy page picks one or the other"),
			s.SystemProxy && s.Tun, u.pending("entry:sys") || u.pending("entry:tun"), func(on bool) {
				if u.app != nil {
					u.do(func() error { return u.app.setBoth(on) })
				}
			})
	}
	optRow(p, i18n.T("协议栈", "Stack"), i18n.T("mixed：TCP 用 system，UDP 用 gVisor；mips：内核自己的协议栈", "mixed: system for TCP, gVisor for UDP; mips: the core's own stack"), func() {
		u.optChoice(p, "stack", i18n.T("协议栈", "Stack"), core.TunStacks, s.TunStack, func(v string) {
			u.setOpt(func(s *settings.Settings) { s.TunStack = v })
		})
	})
	u.optSwitch(p, "strict", i18n.T("严格路由", "Strict route"), i18n.T("不让流量绕过 TUN；可能影响访问局域网", "Keep traffic from going around TUN; may affect reaching the LAN"), s.StrictRoute,
		func(s *settings.Settings, on bool) { s.StrictRoute = on })
	u.optSwitch(p, "autoif", i18n.T("自动选择网卡", "Detect interface"), i18n.T("出站跟着系统的默认网卡走", "Send traffic out by the system's default interface"), s.AutoDetectInterface,
		func(s *settings.Settings, on bool) { s.AutoDetectInterface = on })
	u.optSwitch(p, "einat", i18n.T("端点独立 NAT", "Endpoint-independent NAT"), i18n.T("改善游戏和语音通话的 UDP；略增开销", "Better UDP for games and calls, at a little cost"), s.EndpointIndependentNAT,
		func(s *settings.Settings, on bool) { s.EndpointIndependentNAT = on })
	if !androidRows {
		optRow(p, i18n.T("网卡名", "Device"), i18n.T("TUN 网卡的名字，如 utun1024；留空由系统分配", "The TUN device's name, as utun1024; empty lets the system pick"), func() {
			u.optText(p, "device", i18n.T("网卡名", "Device"), s.TunDevice, 120, func(v string) {
				v = strings.TrimSpace(v)
				u.setOpt(func(s *settings.Settings) { s.TunDevice = v })
			}).Placeholder(i18n.T("自动", "Automatic"))
		})
	}
	optRow(p, "MTU", i18n.T("一个包最大多少字节", "The largest packet, in bytes"), func() {
		u.optNumber(p, "mtu", "MTU", s.TunMTU, "", func(v int) {
			u.setOpt(func(s *settings.Settings) { s.TunMTU = v })
		})
	})
	if osDNS.firewall {
		u.optSwitch(p, "sysdns", i18n.T("接管系统 DNS", "Take over system DNS"), i18n.T("TUN 开着时用防火墙挡住发往其他 DNS 服务器（如路由器）的查询，让查询都进 TUN；内核停下时一起撤掉。会顺带打开严格路由", "While TUN is on, the firewall stops queries to other DNS servers (as the router's), so that they all enter TUN; gone when the core stops. Turns on strict route with it"), !s.TunKeepDNS,
			func(s *settings.Settings, on bool) { s.TunKeepDNS = !on })
	} else if osDNS.supported {
		u.optSwitch(p, "sysdns", i18n.T("接管系统 DNS", "Take over system DNS"), i18n.T("TUN 开着时把各网络服务的 DNS 设为 1.0.0.1 等公网地址，让查询进 TUN；关闭 TUN 或退出时还原", "While TUN is on, set every network service's DNS to public addresses such as 1.0.0.1, so that queries enter TUN; put back when TUN goes off or Bowel quits"), !s.TunKeepDNS,
			func(s *settings.Settings, on bool) { s.TunKeepDNS = !on })
	}
	optWide(p, i18n.T("DNS 劫持", "DNS hijack"), i18n.T("发到这些地址的 DNS 查询交给 mihomo，如 any:53", "DNS queries to these addresses go to mihomo, as any:53"), func() {
		u.optList(p, "hijack", i18n.T("DNS 劫持", "DNS hijack"), s.DNSHijack, func(v []string) {
			u.setOpt(func(s *settings.Settings) { s.DNSHijack = v })
		})
	})
}

func (u *UI) geoSection(p *pal, s settings.Settings) {
	sectionNote(p, i18n.T("GEOIP、GEOSITE 规则用的地址库", "The databases GEOIP and GEOSITE rules look up"))
	u.optSwitch(p, "geoauto", i18n.T("自动更新", "Update automatically"), i18n.T("按下面的间隔重新下载", "Download them again at the interval below"), s.GeoAutoUpdate,
		func(s *settings.Settings, on bool) { s.GeoAutoUpdate = on })
	optRow(p, i18n.T("更新间隔", "Interval"), i18n.T("多久下载一次", "How often to download them"), func() {
		u.optNumber(p, "geoint", i18n.T("更新间隔", "Interval"), s.GeoUpdateInterval, i18n.T("小时", "h"), func(v int) {
			u.setOpt(func(s *settings.Settings) { s.GeoUpdateInterval = v })
		})
	})
	optRow(p, i18n.T("立即更新", "Update now"), i18n.T("从下面的地址重新下载，在后台进行", "Download again from the links below, in the background"), func() {
		u.optAction(p, "geonow", i18n.T("更新", "Update"), i18n.T("已开始下载，内核下载完会自动载入", "Downloading; the core loads the files when done"), func() error { return u.app.updateGeo() })
	})
	optHeading(p, i18n.T("下载地址", "Links"))
	for _, g := range []struct {
		key, name, val string
		set            func(*settings.Settings, string)
	}{
		{"geoip", "GeoIP", s.GeoIPURL, func(s *settings.Settings, v string) { s.GeoIPURL = v }},
		{"geosite", "GeoSite", s.GeoSiteURL, func(s *settings.Settings, v string) { s.GeoSiteURL = v }},
		{"mmdb", "MMDB", s.MMDBURL, func(s *settings.Settings, v string) { s.MMDBURL = v }},
	} {
		optWide(p, g.name, fmt.Sprintf(i18n.T("%s 的下载链接", "Where %s downloads from"), g.name), func() {
			u.optText(p, g.key, g.name, g.val, 0, func(v string) {
				v = strings.TrimSpace(v)
				u.setOpt(func(s *settings.Settings) { g.set(s, v) })
			})
		})
	}
}

func (u *UI) controllerSection(p *pal, s settings.Settings) {
	own := u.snap.ControllerTCP
	note := i18n.T("给 metacubexd、yacd 等网页面板一个控制接口", "A controller for web dashboards such as metacubexd and yacd")
	if own != "" {
		note = i18n.T("Bowel 的控制接口这次改用了 TCP（", "Bowel's own controller runs on TCP this time (") + own + i18n.T("），这里的设置暂不生效", "), so these do not apply")
	}
	sectionNote(p, note)
	optRow(p, i18n.T("地址", "Address"), i18n.T("如 127.0.0.1:9090；留空关闭。0.0.0.0 会让局域网也能控制，要设密钥", "As 127.0.0.1:9090; empty is off. 0.0.0.0 lets the LAN control it too, so set a secret"), func() {
		u.optText(p, "ctl", i18n.T("地址", "Address"), s.ExtController, 170, func(v string) {
			v = strings.TrimSpace(v)
			u.setOpt(func(s *settings.Settings) { s.ExtController = v })
		}).Placeholder(i18n.T("关闭", "Off")).Disabled(own != "")
	})
	optRow(p, i18n.T("密钥", "Secret"), i18n.T("面板连接时要填的密钥", "What dashboards enter to connect"), func() {
		u.optText(p, "secret", i18n.T("密钥", "Secret"), s.ExtSecret, 170, func(v string) {
			v = strings.TrimSpace(v)
			u.setOpt(func(s *settings.Settings) { s.ExtSecret = v })
		}).Password(true).Disabled(own != "")
	})
}

func (u *UI) aboutSection(p *pal, _ settings.Settings) {
	cs := u.snap.Core
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !searching() {
		moho := u.snap.Version
		if moho == "" {
			moho = "—"
		}
		ui.Row().Style(style.Align(style.Center), style.Gap(14), style.Padding(4, 0, 18, 0)).Children(func() {
			logoTile(p, 56)
			ui.Column().Style(style.Gap(2)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("Bowel").Style(style.FontSize(textTitle), style.FontWeight(700), style.TextColor(p.ink))
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(moho).Style(style.FontSize(12.5), style.TextColor(p.mute))
			})
		})
		// TODO(mygo 1.0): .BorderColor(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Padding(4, 0, 14, 0), style.BorderColor(p.hair), style.BorderWidth(0, 0, 1, 0)).Children(func() {
			ver := cs.Version
			if ver == "" {
				ver = "—"
			}
			state := coreStateWord(cs.State)
			if cs.Error != "" {
				state += " · " + firstLine(cs.Error)
			}
			path := u.snap.ConfigPath
			if path == "" {
				path = "—"
			}
			rows := [][2]string{
				{i18n.T("内核版本", "Core version"), ver},
				{i18n.T("内核状态", "Core state"), state},
				{i18n.T("运行配置", "Running config"), path},
				{i18n.T("代理内核", "Proxy core"), i18n.T("mihomo · GPL-3.0 · 不提供任何担保 · 许可证随应用附带，源码见 github.com/21stware/bowel/releases", "mihomo · GPL-3.0 · no warranty · license included in the app, source at github.com/21stware/bowel/releases")},
			}
			if runtime.GOOS != "darwin" { // a Mac draws with its own PingFang
				rows = append(rows, [2]string{i18n.T("界面字体", "Interface font"), i18n.T("Raise Sans · 由 Figtree 与思源黑体合成 · SIL OFL 1.1 · 许可证随应用附带", "Raise Sans · made from Figtree and Noto Sans SC · SIL OFL 1.1 · license included in the app")})
			}
			rows = append(rows, [2]string{i18n.T("网络归属数据", "Network data"), i18n.T("本产品包含 MaxMind 制作的 GeoLite2 数据，来自 https://www.maxmind.com。", "This product includes GeoLite2 data created by MaxMind, available from https://www.maxmind.com.")})
			kv(p, rows)
		})
	}
	optRow(p, i18n.T("项目主页", "Project"), i18n.T("源码、问题反馈和新版本在 GitHub 上，使用说明在 bowel.dev", "Source, issues and releases are on GitHub; the user guide is at bowel.dev"), func() {
		// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
		btn(p, "GitHub").OnClick(func() { u.browse(projectURL) })
		// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
		btn(p, i18n.T("使用指南", "User guide")).OnClick(func() { u.browse(docsURL()) })
	})
	u.updateRow(p)
	optRow(p, i18n.T("运行配置", "Running config"), i18n.T("Bowel 生成、mihomo 正在用的配置文件", "The config file Bowel writes and mihomo runs on"), func() {
		// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
		btn(p, revealLabel()).OnClick(func() {
			if u.app != nil {
				go func() {
					if err := u.app.revealConfig(); err != nil {
						u.settingsToast(err.Error())
					}
				}()
			}
		})
	})
	optHeading(p, i18n.T("重置", "Reset"))
	u.optDanger(p, "reset", i18n.T("恢复默认", "Restore defaults"), i18n.T("内核的选项回到 Bowel 的默认；端口、局域网、接管和语言不变", "The core's options go back to Bowel's defaults; the port, LAN, takeover and language stay"),
		i18n.T("恢复默认", "Restore defaults"), func() { u.setOpt((*settings.Settings).ResetCore) })
}

// ---- Parts ----

// optScale is the settings' one type scale and row rhythm on a platform:
// a row's title, the line under it, a value or a control's word, a group's
// heading; how tall a row is at least, the room above and below its words,
// and between its words and its control. Every row of every section takes
// it, so a page reads in one rhythm.
type optScale struct {
	title, desc, value, head float32
	rowH, padY, gap          float32
}

var (
	// optDesk: the settings window and a tablet's page.
	optDesk = optScale{title: 13, desc: 11.5, value: 12.5, head: 11.5, rowH: 52, padY: 11, gap: 18}
	// optPhone: a finger's rows (phoneRowH), the phone's type scale (ui_phone.go).
	optPhone = optScale{title: 16, desc: 13, value: 15, head: 13, rowH: phoneRowH, padY: 10, gap: 8}
	// optTVScale: read across a room (tvBody, tvSmall), rows the remote lands on.
	optTVScale = optScale{title: tvBody + 1, desc: tvSmall, value: tvSmall + 2, head: tvSmall, rowH: 72, padY: 12, gap: 24}
)

// optSc is the scale the settings being drawn take.
func optSc() optScale {
	switch {
	case optTV:
		return optTVScale
	case onPhone():
		return optPhone
	}
	return optDesk
}

// optHeading starts a group of options within a section: a quiet word,
// in the muted ink (faint is for marks, not words), set apart above.
func optHeading(p *pal, s string) {
	if searching() {
		return
	}
	sc := optSc()
	// TODO(mygo 1.0): .FontSize(sc.head) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(sc.rowH * 0.42) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	p.word(s).Style(style.FontSize(sc.head), style.FontWeight(700), style.TextColor(p.mute), style.Padding(sc.rowH*0.42, 0, 2, 0))
}

// optSub draws the options that depend on the one above them, in from its
// edge, only while they apply (show). A search shows them always: it must
// find every option.
func optSub(p *pal, show bool, body func()) {
	if !show && !searching() {
		return
	}
	if searching() {
		body()
		return
	}
	in := float32(16)
	if optTV {
		in = 28
	}
	ui.Column().Style(style.Padding(0, 0, 0, in)).Children(body)
}

// optLabel is an option's name and what it does.
func optLabel(p *pal, title, desc string) ui.Element {
	sc := optSc()
	return ui.Column().Style(style.Gap(2)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if f := optFind; f != nil && f.jump != nil {
			// Among search results, the title opens the option's page.
			jump := f.jump
			// TODO(mygo 1.0): .Radius(p.r(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			b := ui.ButtonBase().Key("title").Style(style.AlignSelf(style.Start), style.Radius(p.r(3))).Label(title).
				Tooltip(i18n.T("在设置页中显示", "Show on its page"))
			col := p.ink
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if b.Hovered() {
				col = p.accentLine
			}
			b.OnClick(func() { jump(title) }).Children(func() {
				// TODO(mygo 1.0): .FontSize(sc.title) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(title).Style(style.FontSize(sc.title), style.FontWeight(600), style.TextColor(col))
			})
		} else {
			// TODO(mygo 1.0): .FontSize(sc.title) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			optFlash(ui.Text(title).Style(style.FontSize(sc.title), style.FontWeight(600), style.TextColor(p.ink), style.AlignSelf(style.Start)), p, title, desc)
		}
		if desc != "" {
			// TODO(mygo 1.0): .FontSize(sc.desc) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(desc).Style(style.FontSize(sc.desc), style.LineHeight(1.35), style.TextColor(p.mute))
		}
	})
}

// optRow is an option with its control on the right.
// optLabelMinW is the narrowest an option's words get beside its control.
const optLabelMinW = 180

func optRow(p *pal, title, desc string, control func()) {
	if !optMatch(title, desc) {
		return
	}
	sc := optSc()
	if optTV {
		tvOptRow(p, title, desc, control)
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if onPhone() {
		// A phone: the control beside the words when both fit, else on a
		// line of its own under them.
		// TODO(mygo 1.0): .Gap(sc.gap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding(sc.padY) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .MinHeight(sc.rowH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Wrap(true), style.Gap(sc.gap), style.Padding(sc.padY, 0), style.MinHeight(sc.rowH), style.Align(style.Center), style.BorderColor(p.hair2), style.BorderWidth(0, 0, 1, 0)).Children(func() {
			optLabel(p, title, desc).Style(style.Grow(1), style.Basis(180), style.MinWidth(0))
			ui.Row().Style(style.NoShrink(true), style.MinHeight(phoneTap), style.Gap(8), style.Align(style.Center), style.MaxWidth(style.Percent(100))).Children(control)
		})
		return
	}
	// The words keep room for a few words a line; a control too wide to
	// leave them that, as the four languages on a narrow tablet, goes on a
	// line of its own under them.
	// TODO(mygo 1.0): .Gap(sc.gap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(sc.padY) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .MinHeight(sc.rowH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Wrap(true), style.Gap(sc.gap), style.Padding(sc.padY, 0), style.MinHeight(sc.rowH), style.Align(style.Center), style.BorderColor(p.hair2), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		optLabel(p, title, desc).Style(style.Grow(1), style.Basis(optLabelMinW), style.MinWidth(0))
		ui.Row().Style(style.NoShrink(true), style.Gap(6), style.Align(style.Center), style.MaxWidth(style.Percent(100))).Children(control)
	})
}

// optWide is an option whose control, a long text or a list, goes under it.
func optWide(p *pal, title, desc string, control func()) {
	if !optMatch(title, desc) {
		return
	}
	sc := optSc()
	if optTV {
		tvOptWide(p, title, desc, control)
		return
	}
	// TODO(mygo 1.0): .Gap(sc.gap / 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(sc.padY + 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Gap(sc.gap/2), style.Padding(sc.padY+1, 0), style.BorderColor(p.hair2), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		optLabel(p, title, desc)
		ui.Row().Children(control)
	})
}

// optDangerFor is how long a destructive action waits for its second press.
const optDangerFor = 4 * time.Second

// optDangerAt is when each destructive action, by its key, was pressed
// once; the main thread's alone.
var optDangerAt = map[string]time.Time{}

// optDanger is an option that takes something away: set apart under its
// own heading by the caller, its button in the signal color, and done only
// on a second press within optDangerFor, the button asking for it.
func (u *UI) optDanger(p *pal, key, title, desc, label string, run func()) {
	c := ui.Current()
	optRow(p, title, desc, func() {
		at, ok := optDangerAt[key]
		armed := ok && c.Now().Sub(at) < optDangerFor
		if armed {
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(optDangerFor - c.Now().Sub(at))
		} else if ok {
			delete(optDangerAt, key)
		}
		word := label
		if armed {
			word = i18n.T("再按一次确认", "Press again to confirm")
		}
		press := func() {
			if armed {
				delete(optDangerAt, key)
				run()
				return
			}
			optDangerAt[key] = c.Now()
		}
		if !optTV && !onPhone() {
			// The form controls' danger button (ui_controls.go), filled
			// while it asks for the second press.
			k := ctlDanger
			if armed {
				k = ctlDangerArmed
			}
			// TODO(mygo 1.0): button no longer takes a context: give the key to the element it makes with .Key
			button(p, word, k, ctlS).OnClick(press)
			return
		}
		sc := optSc()
		// TODO(mygo 1.0): .Radius(p.r(7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		b := ui.ButtonBase().Key(key).Style(style.Direction(style.Horizontal), style.Align(style.Center), style.Justify(style.Center), style.Radius(p.r(7)), style.NoShrink(true)).Label(word)
		switch {
		case optTV:
			// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
			b.Height(52).Padding(0, 24).Radius(p.r(tvCardR))
			tvFocusRoom(b, p)
		case onPhone():
			// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
			b.MinHeight(phoneTap).Padding(0, 16).Radius(p.r(10))
		}
		col := p.signal
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		switch {
		case armed:
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			b.Background(p.signal)
			col = style.Hex("#ffffff")
		case b.Hovered():
			// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
			b.Border(1, p.signal)
		default:
			// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
			b.Border(1, p.hair)
		}
		b.OnClick(press).Children(func() {
			// TODO(mygo 1.0): .FontSize(sc.value - 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			p.word(word).Style(style.FontSize(sc.value-0.5), style.FontWeight(600), style.TextColor(col), style.NoWrap(true))
		})
	})
}

func (u *UI) optSwitch(p *pal, key, title, desc string, val bool, set func(*settings.Settings, bool), disabled ...bool) {
	u.optToggle(p, key, title, desc, val, len(disabled) > 0 && disabled[0], func(on bool) {
		u.setOpt(func(s *settings.Settings) { set(s, on) })
	})
}

// optToggle is an option that is on or off, change taking the new value:
// a switch at the row's right; on a phone the whole row, a finger's size.
func (u *UI) optToggle(p *pal, key, title, desc string, val, off bool, change func(bool)) {
	if onPhone() && !searching() {
		u.phoneSwitch(p, key, title, desc, val, off, change)
		return
	}
	optRow(p, title, desc, func() {
		on := val
		// TODO(mygo 1.0): toggle no longer takes a context: give the key to the element it makes with .Key
		sw := toggle(p, &on).Label(title)
		if off {
			sw.Disabled(true)
		}
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if sw.Changed() {
			change(on)
		}
	})
}

// optChoice is a segmented choice among a few values.
func (u *UI) optChoice(p *pal, key, title string, values []string, val string, set func(string)) {
	sel := max(0, slices.Index(values, val))
	if optSeg(p, key, title, &sel, values) && values[sel] != val {
		set(values[sel])
	}
}

// optSelect is a drop-down choice among values, shown as labels.
func (u *UI) optSelect(p *pal, key, label string, values, labels []string, val string, set func(string)) {
	if optTV {
		u.tvChoiceBtn(p, key, label, labels, max(0, slices.Index(values, val)), func(i int) {
			if values[i] != val {
				set(values[i])
			}
		})
		return
	}
	if onPhone() {
		phoneChoice(p, key, label, labels, max(0, slices.Index(values, val)), func(i int) {
			if values[i] != val {
				set(values[i])
			}
		})
		return
	}
	cur := labels[max(0, slices.Index(values, val))]
	// TODO(mygo 1.0): selectMenu no longer takes a context: give the key to the element it makes with .Key
	sel, changed := selectMenu(p, &cur, labels, nil)
	sel.Label(label).Width(140)
	if changed {
		if v := values[max(0, slices.Index(labels, cur))]; v != val {
			set(v)
		}
	}
}

// optText is a text option. It shows the saved value until edited, and
// keeps the edit on Enter or when the focus leaves it. width 0 fills the row.
func (u *UI) optText(p *pal, key, label, saved string, width float32, commit func(string)) ui.Element {
	if optTV && !optTVField && optTVUI != nil {
		// A TV's row shows the value; OK opens the field in a panel.
		return optTVUI.tvEditBtn(p, key, label, saved, func(p *pal) {
			in := u.optText(p, key, label, saved, 0, commit).AutoFocus()
			if optSecret[key] {
				in.Password()
			}
		})
	}
	f := u.set.field(key)
	focused := f.h.Focused()
	// The frame the focus leaves on is no longer focused, but still holds
	// the edit for FocusLeft to keep: the saved value comes back after it.
	if !focused && !f.editing {
		f.text = saved
	}
	f.editing = focused
	// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep f.text in a *ui.Signal and pass it
	// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
	in := ctlField(ui.TextInput(&f.text).Key(key).Bind(&f.h).Label(label), p, ctlM).Style(style.Font("SF Mono, Menlo"))
	if optTV {
		// Large enough to read across a room; OK opens it for typing.
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .FontSize is an attribute now: put s.FontSize(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
		in.MinHeight(48).Padding(10, 14).FontSize(optTVScale.value).Radius(p.r(10))
		if width > 0 {
			width = max(width*1.6, 180)
		}
	} else if onPhone() {
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .FontSize is an attribute now: put s.FontSize(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
		in.Height(phoneTap).Padding(0, 12).FontSize(15).Radius(p.r(10))
		// One width for every short field, so their left edges line up
		// down a page; it fits beside the words at 360 wide.
		if width > 0 {
			width = optPhoneFieldW
		}
	}
	if width > 0 {
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		in.Width(width)
	} else {
		// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Basis is an attribute now: put s.Basis(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
		in.Grow(1).Basis(0).MinWidth(0)
	}
	changed := strings.TrimSpace(f.text) != saved
	f.keep = nil
	// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
	// TODO(mygo 1.0): FocusLeft() is gone: run the code in .OnFocusLeave(func() { … })
	if (in.Submitted() || in.FocusLeft()) && changed {
		commit(f.text)
	} else if focused && changed {
		f.keep = func() { commit(f.text) }
	}
	return in
}

// keepEdits keeps the edit of the field that has the focus, as leaving it
// would: the window is closing, and with it the field.
func (u *UI) keepEdits() {
	u.set.closing = true
	defer func() { u.set.closing = false }()
	for _, f := range u.set.fields {
		if f.keep != nil {
			keep := f.keep
			f.keep = nil
			keep()
		}
	}
}

// optPhoneFieldW is a short text or number field's width on a phone.
const optPhoneFieldW = 140

// optNumber is a whole-number option, kept as optText keeps text, with
// its unit after it.
func (u *UI) optNumber(p *pal, key, label string, saved int, unit string, commit func(int)) {
	c := ui.Current()
	u.optText(p, key, label, strconv.Itoa(saved), 76, func(v string) {
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			if !u.set.closing { // no window left to say it in
				c.Toast(label + i18n.T("要是整数", " must be a whole number"))
			}
			return
		}
		if n != saved {
			commit(n)
		}
	})
	if unit != "" {
		sc := optSc()
		// TODO(mygo 1.0): .FontSize(sc.desc + 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(unit).Style(style.FontSize(sc.desc+0.5), style.TextColor(p.mute), style.MinWidth(26))
	}
}

// optList is a list option: its entries as chips; Enter or a comma adds
// what was typed, each chip's button takes it out. Every change applies.
func (u *UI) optList(p *pal, key, label string, saved []string, commit func([]string)) {
	if optTV && !optTVField && optTVUI != nil {
		// A TV's row shows the entries; OK opens the list in a panel.
		optTVUI.tvEditBtn(p, key, label, strings.Join(saved, ", "), func(p *pal) {
			u.optList(p, key, label, saved, commit)
		})
		return
	}
	f := u.set.field(key)
	if !slices.Equal(f.base, saved) { // saved anew, or a change refused
		f.list, f.base = slices.Clone(saved), slices.Clone(saved)
	}
	// The field edits f.list between frames; a difference is an edit.
	// TODO(mygo 1.0): ui.TokenField takes a signal in 1.0, not a pointer: keep f.list in a *ui.Signal and pass it
	tf := ui.TokenField(&f.list, nil).Key(key).Label(label).Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.FontSize(12.5))
	if optTV {
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .FontSize is an attribute now: put s.FontSize(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
		tf.MinHeight(48).FontSize(optTVScale.value).Radius(p.r(10)).AutoFocus()
	} else if onPhone() { // a finger's height, as optText's, and a word on how to add
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .FontSize is an attribute now: put s.FontSize(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
		tf.MinHeight(phoneTap).FontSize(15).Radius(p.r(10)).Placeholder(i18n.T("输入后按回车添加", "Type, then Enter to add"))
	}
	if !slices.Equal(f.list, f.base) {
		var clean []string
		for _, e := range f.list {
			if e = strings.TrimSpace(e); e != "" {
				if k, v, ok := core.Pair(e); ok {
					e = k + "=" + v // "a = b" as "a=b"
				}
				clean = append(clean, e)
			}
		}
		f.list, f.base = clean, slices.Clone(clean)
		if !slices.Equal(clean, saved) {
			commit(clean)
		}
	}
}

// optAction is a button running an action of the app, which says when it
// is done.
func (u *UI) optAction(p *pal, key, label, done string, run func() error) {
	if u.set.busy[key] {
		label += "…"
	}
	// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
	btn(p, label).OnClick(func() {
		if u.app == nil || u.set.busy[key] {
			return
		}
		if u.set.busy == nil {
			u.set.busy = map[string]bool{}
		}
		u.set.busy[key] = true
		go func() {
			err := run()
			u.settingsUpdate(func() {
				delete(u.set.busy, key)
				if err != nil {
					u.set.toasts = append(u.set.toasts, err.Error())
				} else {
					u.set.toasts = append(u.set.toasts, done)
				}
			})
		}()
	})
}
