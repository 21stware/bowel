package main

// The window at a phone's width (onPhone): one column, the four places in
// a bar of tabs along the bottom, as the prototype's mobile-v2 has them
// (代理 / 活动 / 提供商 / 设置), pages deeper than a tab pushed over the
// whole screen from the right, and menus as sheets from the bottom. The
// desktop's title bar, its three columns and its separate settings window
// are not drawn here; every place they lead to has its way in below.
//
// The shared parts, for the pages the other files draw (see the notes of
// the parallel phone work):
//
//	phonePage(pattern, build)   a full-screen page, registered in an init
//	u.phonePush(path)           shows it, over the tabs, from the right
//	u.phoneBack()               back a page, as Android's back does
//	phoneSettingsTab            the 设置 tab's body, set by its file
//	phoneSheet / phonePick      a sheet from the bottom; a list of choices in one
//	phoneRow / phoneSec         a 52-DIP row, pressed darker; a section's title
//
// The settings' file (ui_phone_settings.go) has the sizes (phoneX,
// phoneRowH, phoneTap) and the chevrons these use.
//	phoneTitle                  a tab page's big title

import (
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"github.com/oboo/moho/internal/i18n"
)

// phoneTap is the least height of what a finger presses.
const phoneTap = 44

// phoneRowH is a list row's least height, as the prototype's .row.
const phoneRowH = 52

// phoneX is the phone's left and right inset.
const phoneX = space4

// phoneUI is the phone shell's state.
type phoneUI struct {
	// router holds the pages pushed over the tabs; "/" is the tabs.
	router *ui.Router
	// heroPick: the sheet choosing the group whose exit the home shows.
	heroPick bool
	// modePick: the sheet choosing the mode (phoneModeChip).
	modePick bool
	// groupDirect: the group open in 分组策略 came from 换节点 on the
	// controls, not from the list, so back goes to the controls.
	groupDirect bool
	// open is the home's cell open, "" for none, and want that one is:
	// home.x, which says it, as on the desktop's board, as the last frame
	// had it (ui_phone_home.go).
	open string
	want bool
	// row is the row of 谁在用 or 刚刚 open in its place, its details
	// under it ("app:<name>", "ev:<when>"), "" for none.
	row string
	// groupShown is the group 分组策略 open shows under its strip, kept
	// while it goes as the list comes back.
	groupShown string
	// dragging: a finger is pulling the open cell's handle down.
	dragging bool
	// shown: the window is at a phone's width, this frame.
	shown bool
	// board is where the home's board was laid out last, in the window,
	// and cells each one's place in it, the board as it is when no cell
	// is open.
	board ui.Rect
	cells map[string]ui.Rect
	// titles are the pushed pages' titles, by path, as their builds last
	// named them: a page going away keeps its own.
	titles map[string]string
	// pageAt is the tab a page was pushed from: a page that changes the tab
	// (a link to 活动) takes the pushed pages away, to show it.
	pageAt string
	// The opening (ui_phone_splash.go): when it began, when it began to
	// fade, and that it is over.
	splashAt, splashOut time.Time
	splashDone          bool
}

// phoneDef is a page registered with phonePage.
type phoneDef struct {
	pattern string
	build   func(u *UI, c *ui.Context, p *pal, r *ui.Route)
}

var phonePages []phoneDef

// phonePage registers a page pushed over the tabs at a path matching
// pattern ("/settings/routes", "/settings/routes/{id}"): build draws its
// body, under the shell's bar with its back button and r's title
// (r.Title). The body scrolls by itself, in a ui.Scroll of its own. Call
// it in an init.
func phonePage(pattern string, build func(u *UI, c *ui.Context, p *pal, r *ui.Route)) {
	phonePages = append(phonePages, phoneDef{pattern, build})
}

// phoneSettingsTab draws the 设置 tab, set by the settings' file in an
// init; nil, the tab holds the desktop's settings window as it is.
var phoneSettingsTab func(u *UI, c *ui.Context, p *pal)

func (u *UI) phoneRouter() *ui.Router {
	if u.phone.router == nil {
		u.phone.router = ui.NewRouter("/")
		// No Animation: pages slide as the system's own do, which mygo's
		// Router (patched, third_party/mygo/ui/router_style.go) picks by
		// platform: Android's activity transition and predictive back,
		// iOS's navigation push.
	}
	return u.phone.router
}

// phonePush shows the page at path over the tabs.
func (u *UI) phonePush(path string) {
	if u.phoneGroupInPlace(path) { // from 分组策略 open: in place
		return
	}
	u.phone.pageAt = u.page
	u.phoneRouter().Push(path)
}

// phoneBack goes back a page, if one is pushed.
func (u *UI) phoneBack() {
	if r := u.phoneRouter(); r.CanGoBack() {
		r.Back()
	}
}

// phoneEscape is Android's back (Escape) with nothing over the page to
// close: back a page, else to the first tab.
func (u *UI) phoneEscape() {
	if u.phoneRouter().CanGoBack() {
		u.phoneBack()
		return
	}
	h := &u.home
	if u.page == "home" && h.x != "" {
		// What is under way in the cell first, as the desktop's Escape:
		// a service's page in a group's rules; then the cell folds.
		if h.x == "routes" && h.dtab == "rules" && u.routes.svc != "" {
			u.popService()
			return
		}
		// A group shown from the list goes back to the list first.
		if h.x == "routes" && h.sub != "" && !u.phone.groupDirect {
			h.sub = ""
			return
		}
		u.phoneFold()
		return
	}
	u.page = "home"
}

// phoneTakesBack reports whether back has something to do in the app: a
// page to go back from, a cell to fold, or a tab other than 主控.
func (u *UI) phoneTakesBack() bool {
	return u.phoneRouter().CanGoBack() || u.page != "home" || u.home.x != ""
}

// phoneTabs are the tabs, by the pages of u.page.
var phoneTabs = []struct {
	id, zh, en string
	icon       *ui.SVG
}{
	{"home", "主控", "Control", tabRoute},
	{"activity", "活动", "Activity", tabActivity},
	{"providers", "提供商", "Provider", tabLayers},
	{"settings", "设置", "Settings", gear},
}

// The tabs' icons, in the line of the settings' (icon, as their sidebar
// draws them): 主控 a route between two places, 活动 traffic both ways, 提供商 the
// stack of servers its subscriptions are, 设置 the gear of the title bar.
var (
	tabRoute    = icon(`<circle cx="6" cy="19" r="2.5"/><circle cx="18" cy="5" r="2.5"/><path d="M8.5 19H16a3.5 3.5 0 0 0 0-7H8a3.5 3.5 0 0 1 0-7h7.5"/>`)
	tabActivity = icon(`<path d="M7 20V4"/><path d="M3 8l4-4 4 4"/><path d="M17 4v16"/><path d="M13 16l4 4 4-4"/>`)
	tabLayers   = icon(`<rect x="3" y="4" width="18" height="7" rx="2"/><rect x="3" y="13" width="18" height="7" rx="2"/><path d="M7 7.5h.01M7 16.5h.01"/>`)
)

// phoneView is the window at a phone's width: the tabs, and the pages
// pushed over them.
func (u *UI) phoneView(p *pal) {
	r := u.phoneRouter()
	if r.CanGoBack() && u.page != u.phone.pageAt {
		for r.CanGoBack() {
			r.Back()
		}
	}
	// TODO(mygo 1.0): .Background(p.paper) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("phone").Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Background(p.paper)).Children(func() {
		r.View(func(rt *ui.Route) {
			if rt.Match("/") {
				rt.Title("Bowel")
				u.phoneTabsPage(p, rt)
				return
			}
			for _, d := range phonePages {
				if rt.Match(d.pattern) {
					u.phoneSubPage(p, rt, d.build)
					return
				}
			}
			// A path no page has: nothing to show, so back.
			if rt.Path() == r.Path() {
				r.Back()
			}
		}).Grow(1).Basis(0).MinHeight(0)
		// The skin's texture over the pages, but not over the tabs: what
		// it sets along the bottom (the snow, the presents) would hide
		// their names.
		tabs := float32(0)
		if r.Path() == "/" && phoneTabBarShown() {
			tabs = phoneTabBarH
		}
		ui.Box().Key("phone-deco").Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(tabs)).IgnoreInput(true).AccessHidden(true).
			Children(func() { skinDeco(p, "window") })
	})
	u.phoneSplash(p)
}

// phoneShown reports whether rt is the page shown, not one going away.
func (u *UI) phoneShown(rt *ui.Route) bool { return rt.Path() == u.phoneRouter().Path() }

// phoneTabsPage is "/": the tab chosen, and the bar of tabs.
func (u *UI) phoneTabsPage(p *pal, rt *ui.Route) {
	page := u.page
	if !phoneTabKnown(page) {
		page = "home"
	}
	// TODO(mygo 1.0): .Background(p.paper) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	host := ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(p.paper))
	host.Children(func() {
		// A tab is a place, not a story: they switch at once.
		ui.Box().Style(style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() {
			// TODO(mygo 1.0): .Padding(decoFoot(p)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Key("tab-"+page).Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Padding(0, 0, decoFoot(p), 0)).Children(func() {
				switch page {
				case "activity":
					u.activityPage(p)
				case "providers":
					u.providersPage(p)
				case "settings":
					if phoneSettingsTab != nil {
						phoneSettingsTab(u, p)
					} else {
						u.settingsView()
					}
				default:
					u.homePhone(p)
				}
			})
		})
		u.phoneTabBar(p, page)
	})
}

func phoneTabKnown(id string) bool {
	for _, t := range phoneTabs {
		if t.id == id {
			return true
		}
	}
	return false
}

// phoneTabBar is the bar of tabs, as the prototype's .tabs: down to the
// screen's edge, under the system's bar, which the window's root keeps
// the content above.
func (u *UI) phoneTabBar(p *pal, page string) {
	c := ui.Current()
	// TODO(mygo 1.0): c.SafeArea() returns a ui.Reader[ui.Insets] in 1.0: read it with Get in a binding to follow it
	_, _, bottom, _ := c.SafeArea()
	if !phoneTabBarShown() { // the keyboard is up: it covers the bar, as the system's
		return
	}
	// Material 3's navigation bar: 80 tall over the system's bar, each
	// tab an indicator 64×32 with the icon in its middle, 12 from the top,
	// and the label 4 under it.
	// TODO(mygo 1.0): .Height(phoneTabBarH + bottom) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(p.card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(bottom) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Margin(-bottom) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Margin(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	bar := ui.Row().Key("tabbar").Style(style.Width(style.Fill), style.NoShrink(true), style.Height(phoneTabBarH+bottom), style.Background(p.card), style.BorderColor(p.hair2), style.Padding(0, 8, bottom, 8), style.Margin(0, 0, -bottom, 0), style.BorderWidth(1, 0, 0, 0)).Role(ui.RoleTabList)
	bar.Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, t := range phoneTabs {
			id := t.id
			on := page == id
			label := i18n.T(t.zh, t.en)
			b := ui.ButtonBase().Key("tab:"+id).Style(style.Direction(style.Vertical), style.Grow(1), style.Basis(0), style.Height(style.Fill), style.Align(style.Center), style.Padding(12, 0, 0, 0), style.Gap(4)).
				Role(ui.RoleTab).Label(label).Checked(on)
			b.OnClick(func() {
				switch {
				case u.page != id:
					u.page = id
				case id == "home" && u.home.x != "":
					u.phoneFold() // the tab shown, pressed again: back to its top
				}
			})
			u.phoneTabFace(p, b, t.id, t.icon, label, on)
		}
	})
}

// phoneTabFace is a tab's face in b, its button: Material 3's indicator,
// 64×32 with the icon in its middle, growing out from its middle when the
// tab is chosen, and the label under it. The bar's and the rail's
// (ui_phone_rail.go) are this one.
func (u *UI) phoneTabFace(p *pal, b ui.Element, id string, icon *ui.SVG, label string, on bool) {
	// The tab chosen: its indicator grows out from its middle; the
	// one left fades where it is. Its ink turns as it does.
	fade := b.AnimateTo("ind-a", map[bool]float32{false: 0, true: 1}[on], phoneTabFade)
	iw := float32(0)
	switch {
	case on:
		iw = b.AnimateTo("ind-w", 64, phoneTabGrow)
	case fade > 0:
		iw = b.AnimateTo("ind-w", 64, phoneTabGrow)
	default:
		b.Jump("ind-w", 0) // gone: the next time it grows from nothing
	}
	lit := b.AnimateTo("lit", map[bool]float32{false: 0, true: 1}[on], phoneTabInk)
	press := b.AnimateTo("press", map[bool]float32{false: 0, true: 1}[b.Pressed()], phoneTabPress)
	b.Children(func() {
		col := p.ink2.Mix(p.ink, lit)
		ui.Box().Key("ind").Size(64, 32).Style(style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if iw > 0 && fade > 0 {
				// Its fade is in its color: a layer of its own would be put
				// over the icon on the phone's GPU.
				// TODO(mygo 1.0): .Left((64 - iw) / 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(phoneTabIndicator(p).Alpha(fade)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Key("pill").Style(style.Position(style.Absolute), style.Left((64-iw)/2), style.Top(0), style.Radius(16), style.Background(phoneTabIndicator(p).Alpha(fade))).Size(iw, 32).
					IgnoreInput(true).AccessHidden(true)
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if press > 0 { // the state layer under the finger
				// TODO(mygo 1.0): .Background(p.ink.Alpha(.08 * press)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Key("press").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Radius(16), style.Background(p.ink.Alpha(.08*press))).IgnoreInput(true).AccessHidden(true)
			}
			// Placed as the pill is, so that it is drawn over it: what is
			// placed draws over what flows.
			ui.Box().Key("glyph").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).IgnoreInput(true).Children(func() {
				// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(icon).Size(22, 22).Style(style.TextColor(col))
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if id == "providers" && u.providerWarn() {
				// TODO(mygo 1.0): .Radius(p.r(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(p.warn) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Position(style.Absolute), style.Top(5), style.Right(18), style.Radius(p.r(4)), style.Background(p.warn)).Size(7, 7)
			}
		})
		w := 500
		if on {
			w = 700
		}
		// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		p.word(label).Style(style.FontSize(12), style.LineHeight(16.0/12), style.FontWeight(style.Weight(w)), style.TextColor(col), style.NoWrap(true))
	})
}

// phoneTabIndicator is the chosen tab's indicator, as Material's
// secondaryContainer: the bar's own color drawn toward the skin's accent,
// far enough to stand out from it, not so far as to glare.
func phoneTabIndicator(p *pal) style.Color {
	k := float32(.24)
	if p.dark {
		k = .30
	}
	// A deep accent in the dark, or a pale one in the light, hardly shows
	// on the bar: the pill is then drawn on toward the ink until it stands
	// as clear of the bar as Material's secondary container does of its
	// surface.
	c := p.card.Mix(p.accent, k)
	for i := 0; i < 12 && contrast(c, p.card) < 1.45; i++ {
		c = c.Mix(p.ink, .06)
	}
	// And never so near the ink that the icon on it stops reading.
	for i := 0; i < 12 && contrast(p.ink, c) < 4.5 && contrast(c, p.card) > 1.45; i++ {
		c = c.Mix(p.card, .08)
	}
	return c
}

// How the tab bar moves: the indicator grows out from its middle in 200
// ms, Material's emphasized decelerate; the one left fades in 120; the ink
// turns in 200; a press shows in 90.
var (
	phoneTabGrow  = ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.CubicBezier(.05, .7, .1, 1)}
	phoneTabFade  = ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut, NonMotion: true}
	phoneTabInk   = ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut, NonMotion: true}
	phoneTabPress = ui.Animation{Duration: 90 * time.Millisecond, Ease: ui.EaseOut, NonMotion: true}
)

// phoneTabBarH is how tall the bar of tabs stands over the system's bar:
// Material's 80, and its top rule.
const phoneTabBarH = 80 + 1

// phoneTabBarShown says whether the bar of tabs is drawn: not while the
// keyboard is up, which covers it.
func phoneTabBarShown() bool {
	c := ui.Current()
	// TODO(mygo 1.0): c.SafeArea() returns a ui.Reader[ui.Insets] in 1.0: read it with Get in a binding to follow it
	_, _, bottom, _ := c.SafeArea()
	return bottom <= 120
}

// decoFoot is how tall p's texture stands along the window's bottom at
// c's width, so that a page can end above it: the snow and presents of a
// Christmas skin; nothing in a skin whose texture is a wash.
func decoFoot(p *pal) float32 {
	c := ui.Current()
	if !packFoot(p) {
		return 0
	}
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w, _ := c.Size()
	return 46*min(1, w/1000) + 6
}

// packFoot reports whether p's pack lays something along the window's
// bottom edge (a snowbank's ridge), which a page ends above.
func packFoot(p *pal) bool {
	if p.pack == nil || tvPlain() {
		return false
	}
	sf := p.pack.Surface("window")
	if sf == nil {
		return false
	}
	for _, l := range sf.Layers {
		for _, it := range l.Items {
			if m, ok := it.(map[string]any); ok && m["edge"] == "bottom" {
				return true
			}
		}
	}
	return false
}

// phoneSubPage is a page pushed over the tabs: a bar with the way back
// and the page's title, over its body.
func (u *UI) phoneSubPage(p *pal, rt *ui.Route, build func(u *UI, c *ui.Context, p *pal, r *ui.Route)) {
	path := rt.Path()
	// TODO(mygo 1.0): .Background(p.paper) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(p.paper)).Children(func() {
		// The body first, which names the page (r.Title), under the bar.
		// TODO(mygo 1.0): .Padding(decoFoot(p)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Key("subbody").Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Margin(phoneSubHeadH, 0, 0, 0), style.Padding(0, 0, decoFoot(p), 0), style.Overflow(style.Clip)).Children(func() { build(u, p, rt) })
		if u.phoneShown(rt) {
			if u.phone.titles == nil {
				u.phone.titles = map[string]string{}
			}
			u.phone.titles[path] = u.phoneRouter().Title()
		}
		// No bar of its own: the page's big title, with the way back just
		// before it, the chevron on the title's middle. It stays: every
		// page scrolls its own body under it, and back is always at hand.
		// TODO(mygo 1.0): .Background(p.paper) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Key("subbar").Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Height(phoneSubHeadH), style.Background(p.paper), style.Padding(space1, phoneX, 0, 4), style.Gap(2), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .Radius(p.r(22)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			back := ui.ButtonBase().Key("back").Size(phoneTap, phoneTap).Style(style.NoShrink(true), style.Radius(p.r(22)), style.Align(style.Center), style.Justify(style.Center)).
				Label(i18n.T("返回", "Back")).OnClick(u.phoneBack)
			// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
			if back.Pressed() {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				back.Background(p.hair2)
			}
			back.Children(func() { phoneChevron(p.ink, true) })
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			disp(p.word(u.phone.titles[path]), p).Style(style.FontSize(22), style.FontWeight(700), style.LineHeight(1.2), style.TextColor(p.ink), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Role(ui.RoleHeading)
		})
	})
}

// phoneSubHeadH is a pushed page's head: its title, back before it.
const phoneSubHeadH = 60

// phoneChevron is a chevron pointing back (left) or on (right).
func phoneChevron(col style.Color, back bool) ui.Element {
	return ui.Box().Size(20, 20).Style(style.NoShrink(true)).AccessHidden(true).Draw(func(pt *ui.Painter, r ui.Rect) {
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		d := float32(5)
		pts := [][2]float32{{cx - d/2 - 1, cy - d - 1}, {cx + d/2, cy}, {cx - d/2 - 1, cy + d + 1}}
		if back {
			pts = [][2]float32{{cx + d/2 + 1, cy - d - 1}, {cx - d/2, cy}, {cx + d/2 + 1, cy + d + 1}}
		}
		pt.StrokePolyline(pts, 2, col)
	})
}

// phoneTitle is a tab page's big title, as the prototype's .ptitle.
func phoneTitle(p *pal, s string) ui.Element {
	// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	return disp(ui.Text(s), p).Style(style.FontSize(30), style.FontWeight(700), style.LineHeight(1.2), style.TextColor(p.ink), style.Padding(space3, phoneX, space2, phoneX)).Role(ui.RoleHeading)
}

// phoneSec is a section's title in a list, as the prototype's .sec.
func phoneSec(p *pal, s string) ui.Element {
	// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	return p.word(s).Style(style.FontSize(13), style.FontWeight(500), style.TextColor(p.mute), style.Padding(20, phoneX, 4, phoneX))
}

// phoneRow is a row of a list: at least 52 high, 16 in at the sides,
// darker while pressed. Its content and its click are the caller's.
func phoneRow(p *pal) ui.Element {
	b := ui.ButtonBase().Style(style.Direction(style.Horizontal), style.MinHeight(phoneRowH), style.Padding(space2, phoneX), style.Gap(space3), style.Align(style.Center))
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	if b.Pressed() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(p.hair2)
	}
	return b
}

// phoneRule is the line between two rows, in from the left as the rows' text.
func phoneRule(p *pal) {
	// TODO(mygo 1.0): .Background(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(style.Height(1), style.NoShrink(true), style.Margin(0, 0, 0, phoneX), style.Background(p.hair2))
}

// phoneSheet is a sheet up from the bottom while *open: dragged down, a tap
// outside it and back put it away. Its head is title in 17, sub under it
// in 13, then body.
func phoneSheet(p *pal, open *bool, title, sub string, body func()) {
	phoneSheetFit(p, open, title, sub, 0, body)
}

// phoneSheetFit is phoneSheet as tall as need DIPs of content under its
// head, when it knows; 0, most of the window.
func phoneSheetFit(p *pal, open *bool, title, sub string, need float32, body func()) {
	c := ui.Current()
	bg := p.sheet
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	_, h := c.Size()
	// TODO(mygo 1.0): c.SafeArea() returns a ui.Reader[ui.Insets] in 1.0: read it with Get in a binding to follow it
	top, _, _, _ := c.SafeArea()
	d := phoneSheetMax(h, top)
	if need <= 0 {
		// Not told: as tall as its body was the frame before. The frame
		// it is born in it is still under the window, so it comes up at
		// its own height.
		need = phoneSheetMeasured[open]
	}
	if need > 0 && h > 0 {
		// TODO(mygo 1.0): c.SafeArea() returns a ui.Reader[ui.Insets] in 1.0: read it with Get in a binding to follow it
		_, _, bottom, _ := c.SafeArea()
		head := float32(20 + space2) // the grabber
		if title != "" {
			head += 30
		}
		if sub != "" {
			head += 22
		}
		d = min(d, max(.15, (head+need+space5+bottom)/h))
	}
	// Up to 56 under the top (the prototype's): the detents are of the
	// window's height.
	mobile.Sheet(open, mobile.SheetOptions{Detents: []float32{d}, Background: &bg, Label: title}, func() {
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() {
			if title != "" {
				ui.Column().Style(style.Padding(4, phoneX, space2, phoneX), style.Gap(2), style.NoShrink(true)).Children(func() {
					// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					p.word(title).Style(style.FontSize(17), style.FontWeight(650), style.TextColor(p.ink))
					if sub != "" {
						// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(sub).Style(style.FontSize(13), style.LineHeight(1.35), style.TextColor(p.mute))
					}
				})
			}
			ui.ScrollView().Key("sheet-body").Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Padding(0, 0, space5, 0)).Children(func() {
				m := ui.Column().Key("sheet-measure").Style(style.NoShrink(true)).Children(body)
				if hh := m.LayoutBounds().H; hh > 0 {
					phoneSheetMeasured[open] = hh
				}
			})
		})
	})
}

// phoneSheetMeasured is how tall each sheet's body was, by its open flag.
var phoneSheetMeasured = map[*bool]float32{}

// phoneSheetMax is the most of a window h high a sheet takes: all but
// the status bar, top high, and 56 under it.
func phoneSheetMax(h, top float32) float32 {
	if h <= 0 {
		return .6
	}
	return min(1, max(.4, (h-top-56)/h))
}

// phoneSheetDetent is phoneSheetMax with no status bar known.
func phoneSheetDetent(h float32) float32 {
	if h <= 0 {
		return .6
	}
	return min(.92, max(.4, (h-56)/h))
}

// phoneOpt is a choice of phonePick.
type phoneOpt struct {
	ID, Label, Sub, Trail string
}

// phonePick is a sheet of choices: the one chosen ticked, and a press on
// one picks it and puts the sheet away.
func phonePick(p *pal, open *bool, title string, opts []phoneOpt, cur string, pick func(id string)) {
	need := float32(len(opts)) * (phoneRowH + 1)
	for _, o := range opts {
		if o.Sub != "" {
			need += 18
		}
	}
	phoneSheetFit(p, open, title, "", need, func() {
		for i, o := range opts {
			if i > 0 {
				phoneRule(p)
			}
			id := o.ID
			// TODO(mygo 1.0): phoneRow no longer takes a context: give the key to the element it makes with .Key
			phoneRow(p).Role(ui.RoleRadio).Checked(id == cur).Label(o.Label).OnClick(func() {
				*open = false
				if id != cur {
					pick(id)
				}
			}).Children(func() {
				ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
					// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(o.Label).Style(style.FontSize(15), style.FontWeight(500), style.TextColor(p.ink), style.MaxLines(2), style.Ellipsis("…"))
					if o.Sub != "" {
						// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(o.Sub).Style(style.FontSize(13), style.TextColor(p.mute), style.MaxLines(2), style.Ellipsis("…"))
					}
				})
				if o.Trail != "" {
					// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(o.Trail).Style(style.FontSize(14), style.TextColor(p.mute), style.NoWrap(true), style.Shrink(1), style.MaxWidth(150), style.Ellipsis("…"))
				}
				mark := ""
				if id == cur {
					mark = "✓"
				}
				// TODO(mygo 1.0): .TextColor(p.accentLine) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(mark).Style(style.FontSize(16), style.FontWeight(700), style.TextColor(p.accentLine), style.Width(18), style.NoShrink(true))
			})
		}
	})
}

// phoneSeg is a segmented control of 44-DIP segments, as the prototype's
// .seg: ids and their labels, the one on raised.
func phoneSeg(p *pal, ids, labels []string, on string, busy bool, pick func(id string)) {
	// TODO(mygo 1.0): .Radius(p.r(12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Gap(2), style.Padding(3), style.Radius(p.r(12)), style.Background(p.hair2)).Children(func() {
		for i, id := range ids {
			sel := id == on
			// TODO(mygo 1.0): .Radius(p.r(9)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			b := ui.ButtonBase().Key("seg:"+id).Style(style.Grow(1), style.Basis(0), style.Height(phoneTap-4), style.Radius(p.r(9)), style.Align(style.Center), style.Justify(style.Center)).
				Role(ui.RoleRadio).Checked(sel).Label(labels[i])
			// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
			if sel && !p.brackets() {
				// Raised off the track: on a dark paper the card is all but
				// the track's own color, so it is lifted toward the ink.
				lift := p.card
				if p.dark {
					lift = p.paper.Mix(p.ink, .16)
				}
				// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				b.Background(lift).Shadow(0, 1, 3, 0, style.RGBA(0, 0, 0, .18))
			} else if b.Pressed() {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				b.Background(p.hair2)
			}
			picked(b, p, sel).OnClick(func() {
				if !sel {
					pick(id)
				}
			}).Children(func() {
				w, col := 500, p.ink2
				if sel {
					w, col = 700, p.ink
					if busy {
						col = p.mute
					}
				}
				// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				p.word(labels[i]).Style(style.FontSize(15), style.FontWeight(style.Weight(w)), style.TextColor(col), style.NoWrap(true))
			})
		}
	})
}

// phoneTrim cuts s to its first line.
func phoneTrim(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// phonePickSheet is phonePick, by the name the notes once gave it.
func phonePickSheet(p *pal, open *bool, title string, opts []phoneOpt, cur string, pick func(id string)) {
	phonePick(p, open, title, opts, cur, pick)
}
