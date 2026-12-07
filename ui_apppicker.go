package main

import (
	"fmt"
	"image"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
)

// appPicker is what the rule editor offers for a rule of kind 应用: the
// applications running now and those with connections, each a click away,
// so that no one has to know a program's name or wait for it in the Log.
type appPicker struct {
	apps  []appChoice
	at    time.Time // when apps was listed; zero: never
	busy  bool      // a listing is under way
	icons map[string]*ui.Bitmap
	tried map[string]bool // bundles whose icon was looked for
}

// none says the list came back empty: no process list here and no
// connections, so there is nothing to pick.
func (pk *appPicker) none() bool { return !pk.at.IsZero() && len(pk.apps) == 0 }

// appsEvery is how old the list may get while the editor shows it.
const appsEvery = 5 * time.Second

// loadApps lists the applications again, off the window's thread, when the
// list is older than appsEvery and none is under way. Icons are read once
// a bundle.
func (u *UI) loadApps() {
	pk := &u.routes.picker
	if u.app == nil || u.win == nil || pk.busy || !pk.at.IsZero() && time.Since(pk.at) < appsEvery {
		return
	}
	pk.busy = true
	tried := make(map[string]bool, len(pk.tried))
	for b := range pk.tried {
		tried[b] = true
	}
	go func() {
		apps := u.app.runningApps()
		icons := map[string]image.Image{}
		for _, a := range apps {
			if a.Bundle == "" || tried[a.Bundle] {
				continue
			}
			tried[a.Bundle] = true
			if img := iconImage(bundleIcon(a.Bundle, 36), 36); img != nil {
				icons[a.Bundle] = img
			}
		}
		u.win.Update(func() {
			pk.apps, pk.at, pk.busy, pk.tried = apps, time.Now(), false, tried
			if pk.icons == nil {
				pk.icons = map[string]*ui.Bitmap{}
			}
			for b, img := range icons {
				pk.icons[b] = ui.NewBitmap(img)
			}
		})
	}()
}

// pickable are the applications shown for what is typed: those whose name
// has it, or all of them when it is the name of one already, so that a
// choice made can be changed.
func pickable(apps []appChoice, typed string) []appChoice {
	q := strings.ToLower(strings.TrimSpace(typed))
	if q == "" || slices.ContainsFunc(apps, func(a appChoice) bool { return strings.ToLower(a.Name) == q }) {
		return apps
	}
	var out []appChoice
	for _, a := range apps {
		if strings.Contains(strings.ToLower(a.Name), q) {
			out = append(out, a)
		}
	}
	return out
}

// appPickerView offers the applications under the new rule: those with
// connections, then the others running. A click puts the name in the rule.
func (u *UI) appPickerView(p *pal) {
	st := &u.routes
	pk := &st.picker
	u.loadApps()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if pk.at.IsZero() {
		if pk.busy {
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("正在列出运行中的应用…", "Listing the running apps…")).Style(s.FontSize(11.5), s.TextColor(p.faint))
		}
		return
	}
	shown := pickable(pk.apps, st.rule)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(shown) == 0 {
		if q := strings.TrimSpace(st.rule); q != "" && len(pk.apps) > 0 {
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf(i18n.T("没有名字含「%s」的应用在运行，可以照样添加。", "No running app has “%s” in its name; it can be added all the same."), q).
				Style(s.FontSize(11.5), s.TextColor(p.faint))
		}
		return
	}
	i := slices.IndexFunc(shown, func(a appChoice) bool { return a.Conns == 0 })
	if i < 0 {
		i = len(shown)
	}
	ui.ScrollView().Key("apps").Style(s.MaxHeight(176), s.Gap(6), s.Padding(2, 0, 2, 0)).Children(func() {
		section := func(key, title string, apps []appChoice) {
			if len(apps) == 0 {
				return
			}
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(title).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(p.mute))
			ui.Row().Key(key).Style(s.Wrap(true), s.GapX(6), s.GapY(6)).Children(func() {
				for _, a := range apps {
					u.appChip(p, a)
				}
			})
		}
		section("with-conns", i18n.T("有连接的应用", "Apps with connections"), shown[:i])
		section("running", i18n.T("正在运行的应用", "Running apps"), shown[i:])
	})
}

// appChip is one application to pick: its icon (or its initial) and name.
func (u *UI) appChip(p *pal, a appChoice) {
	st := &u.routes
	on := strings.EqualFold(strings.TrimSpace(st.rule), a.Name)
	label := a.Name
	if a.Conns > 0 {
		label = fmt.Sprintf(i18n.T("%s，%d 个连接", "%s, %d connections"), a.Name, a.Conns)
	}
	// TODO(mygo 1.0): .Radius(p.r(99)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key("app:"+strings.ToLower(a.Name)).Style(s.Height(ctlChipH), s.Padding(0, 10, 0, 4), s.Radius(p.r(99)), s.BorderWidth(1), s.BorderColor(p.hair), s.Align(s.Center), s.NoShrink(true), s.MaxWidth(240)).Label(label).Role(ui.RoleRadio).Checked(on)
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case on:
		// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(p.hair2).BorderColor(p.ink)
	case b.Pressed():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(p.hair)
	case b.Hovered():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(p.hover)
	}
	b.OnClick(func() {
		st.rule, st.ruleErr, st.conflict, st.focusRule = a.Name, "", nil, true
	}).Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.MinWidth(0)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if bmp := st.picker.icons[a.Bundle]; bmp != nil {
				ui.Image(bmp).Size(18, 18).Style(s.NoShrink(true)).AccessHidden(true)
			} else {
				r, _ := utf8.DecodeRuneInString(strings.TrimSuffix(a.Name, ".app"))
				// TODO(mygo 1.0): .Radius(p.r(5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Size(18, 18).Style(s.NoShrink(true), s.Radius(p.r(5)), s.Background(p.hair2), s.Justify(s.Center), s.Align(s.Center)).
					AccessHidden(true).Children(func() {
					// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(strings.ToUpper(string(r))).Style(s.FontSize(10), s.FontWeight(600), s.TextColor(p.ink2))
				})
			}
			col, w := p.ink2, 500
			if on {
				col, w = p.ink, 600
			}
			// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(displayApp(a.Name)).Style(s.FontSize(12), s.FontWeight(s.Weight(w)), s.TextColor(col), s.SingleLine(true), s.MinWidth(0))
		})
	})
}

// appNoteView says, under a new rule for app, what the rule does that the
// name does not (routes.AppNote). For an app whose pages the WebKit process
// loads it offers that process in its place, one click away.
func (u *UI) appNoteView(p *pal, app string) {
	note := routes.AppNote(app)
	if note == "" {
		return
	}
	st := &u.routes
	// TODO(mygo 1.0): .Radius(p.r(8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("app-note").Style(s.Gap(10), s.Align(s.Center), s.Padding(7, 10), s.Radius(p.r(8)), s.Background(p.hair2)).Children(func() {
		// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(note).Style(s.FontSize(12), s.TextColor(p.ink), s.Grow(1), s.Basis(0), s.MinWidth(0))
		if routes.UsesWebKit(app) {
			// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
			btn(p, i18n.T("改用 WebKit 网络进程", "Use the WebKit process")).OnClick(func() {
				// The process in the app's place among those picked.
				if i := slices.Index(st.apps, app); i >= 0 {
					st.apps = slices.Compact(slices.Replace(slices.Clone(st.apps), i, i+1, routes.WebKitProcess))
				}
				st.rule, st.ruleErr, st.conflict = routes.WebKitProcess, "", nil
			})
		}
	})
}

// displayApp is an application's name as a person knows it: a macOS
// bundle without ".app". The rule keeps the whole name.
func displayApp(name string) string {
	if runtime.GOOS == "darwin" && len(name) > 4 && strings.EqualFold(name[len(name)-4:], ".app") {
		return name[:len(name)-4]
	}
	return name
}
