package main

// Adding rules to a service: one field, the kind a label at its start,
// chosen there, then what the rule matches; for 应用, a dropdown of the
// applications, several picked at once.

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
)

// kindLabel is the kind of a new rule as the label at the start of its
// field: its mark and name, and a chevron, opening the kinds.
func kindLabel(p *pal, kind *string) (ui.Element, bool) {
	return kindPicker(p, kind, true)
}

// appsField is the field of a rule of kind 应用: the applications picked,
// in a trigger that opens the running ones to pick from, with a box to
// look for one or to type a name that isn't running. box is the field.
func (u *UI) appsField(p *pal, box ui.Element) {
	st := &u.routes
	u.loadApps()
	tr := ui.ButtonBase().Key("apps-pick").Style(style.Direction(style.Horizontal), style.Gap(6), style.Align(style.Center), style.Padding(0, 9), style.Grow(1), style.Basis(0), style.MinWidth(0)).
		Label(i18n.T("选择应用", "Choose apps"))
	fieldState(box, p, st.appsOpen)
	tr.OnClick(func() {
		st.appsOpen = !st.appsOpen
		if st.appsOpen {
			st.focusRule = true
		}
	}).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(st.apps) == 0 {
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("选择应用…", "Choose apps…")).Style(style.FontSize(12.5), style.TextColor(p.faint), style.SingleLine(true), style.Grow(1), style.Basis(0), style.MinWidth(0))
		} else {
			ui.Row().Style(style.Gap(4), style.Align(style.Center), style.Grow(1), style.Basis(0), style.MinWidth(0), style.Overflow(style.Clip)).Children(func() {
				for _, a := range st.apps {
					u.appTag(p, a)
				}
			})
		}
		chevron(p.mute, st.appsOpen)
	})
	// TODO(mygo 1.0): ui.PopoverBase takes a signal in 1.0, not a pointer: keep st.appsOpen in a *ui.Signal and pass it
	ui.PopoverBase(tr, &st.appsOpen, func(panel ui.Element) {
		panel.Margin(4, 0, 0, 0).Padding(6).Radius(p.r(9)).Background(p.card).Border(1, p.hair).
			Shadow(0, 6, 20, 0, style.RGBA(0, 0, 0, .18)).Width(max(260, tr.LayoutBounds().W)).Gap(4)
		panel.Children(func() { u.appsPanel(p) })
	}).Key("apps-pop")

}

// appsPanel is the dropdown of the applications: a box narrowing them, or
// naming one not running, then those with connections and the others
// running, each picked or not with a press.
func (u *UI) appsPanel(p *pal) {
	st := &u.routes
	pk := &st.picker
	if st.focusRule {
		st.focusRule = false
		if focusUnasked() {
			st.ruleH.Focus()
		}
	}
	// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep st.rule in a *ui.Signal and pass it
	// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
	in := ui.TextInput(&st.rule).
		Placeholder(i18n.T("搜索，或写应用、进程的名字", "Search, or type an app's or a program's name")).Key("rule").Bind(&st.ruleH).Label(i18n.T("新规则", "New rule"))

	ctlField(in, p, ctlM).Style(style.Font(actMono))
	// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
	if in.Changed() {
		st.ruleErr, st.conflict, st.added = "", nil, ""
	}
	q := strings.TrimSpace(st.rule)
	// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
	if in.Submitted() && q != "" { // a name as typed, picked
		st.apps = toggled(st.apps, q)
		st.rule = ""
		q = ""
	}
	shown := pickable(pk.apps, q)
	ui.ScrollView().Key("apps").Style(style.MaxHeight(260), style.Gap(1)).Children(func() {
		// What is picked but isn't running: named, or no longer there.
		for _, a := range st.apps {
			if !slices.ContainsFunc(pk.apps, func(o appChoice) bool { return strings.EqualFold(o.Name, a) }) {
				u.appOption(p, appChoice{Name: a})
			}
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if q != "" && !slices.ContainsFunc(pk.apps, func(o appChoice) bool { return strings.EqualFold(o.Name, q) }) &&
			!slices.ContainsFunc(st.apps, func(a string) bool { return strings.EqualFold(a, q) }) {
			// TODO(mygo 1.0): .Radius(p.r(6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			o := ui.ButtonBase().Key("use-typed").Style(style.Direction(style.Horizontal), style.Gap(8), style.Align(style.Center), style.Padding(6, 8), style.Radius(p.r(6))).
				Label(fmt.Sprintf(i18n.T("使用「%s」", "Use “%s”"), q))
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if o.Hovered() {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				o.Background(p.hover)
			}
			o.OnClick(func() { st.apps, st.rule = toggled(st.apps, q), "" }).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("＋").Style(style.FontSize(13), style.TextColor(p.mute), style.Width(18), style.NoShrink(true))
				// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf(i18n.T("使用「%s」", "Use “%s”"), q).Style(style.FontSize(12.5), style.TextColor(p.ink), style.SingleLine(true), style.MinWidth(0))
			})
		}
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case pk.at.IsZero() && pk.busy:
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("正在列出运行中的应用…", "Listing the running apps…")).Style(style.FontSize(11.5), style.TextColor(p.faint), style.Padding(6, 8))
			return
		case len(shown) == 0 && q != "" && len(pk.apps) > 0:
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf(i18n.T("没有名字含「%s」的应用在运行，可以照样添加。", "No running app has “%s” in its name; it can be added all the same."), q).
				Style(style.FontSize(11.5), style.TextColor(p.faint), style.Padding(6, 8))
			return
		}
		i := slices.IndexFunc(shown, func(a appChoice) bool { return a.Conns == 0 })
		if i < 0 {
			i = len(shown)
		}
		section := func(title string, apps []appChoice) {
			if len(apps) == 0 {
				return
			}
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(title).Style(style.FontSize(11), style.FontWeight(600), style.TextColor(p.mute), style.Padding(6, 8, 2, 8))
			for _, a := range apps {
				u.appOption(p, a)
			}
		}
		section(i18n.T("有连接的应用", "Apps with connections"), shown[:i])
		section(i18n.T("正在运行的应用", "Running apps"), shown[i:])
	})
}

// appOption is an application in the dropdown: a check while picked, its
// icon, its name, and how many connections it has.
func (u *UI) appOption(p *pal, a appChoice) {
	st := &u.routes
	on := slices.ContainsFunc(st.apps, func(x string) bool { return strings.EqualFold(x, a.Name) })
	label := a.Name
	if a.Conns > 0 {
		label = fmt.Sprintf(i18n.T("%s，%d 个连接", "%s, %d connections"), a.Name, a.Conns)
	}
	// TODO(mygo 1.0): .Radius(p.r(6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	o := ui.ButtonBase().Key("app:"+strings.ToLower(a.Name)).Style(style.Direction(style.Horizontal), style.Gap(8), style.Align(style.Center), style.Padding(5, 8), style.Radius(p.r(6))).
		Label(label).Role(ui.RoleCheckBox).Checked(on)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if o.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		o.Background(p.hover)
	}
	// An app that skips Bowel takes no rule: picking it says why.
	skips := appSkipsBowel(routes.UserRule{Kind: routes.KindApp, Value: a.Name}, excludedApps(u.shownSettings()))
	o.OnClick(func() {
		st.apps = slices.DeleteFunc(slices.Clone(st.apps), func(x string) bool { return strings.EqualFold(x, a.Name) })
		st.ruleErr, st.conflict, st.added = "", nil, ""
		switch {
		case skips && !on:
			st.ruleErr = skipsBowelErr(a.Name).Error()
		case !on:
			st.apps = append(st.apps, a.Name)
		}
	}).Children(func() {
		// TODO(mygo 1.0): .Radius(p.r(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Size(16, 16).Style(style.NoShrink(true), style.Radius(p.r(4)), style.BorderWidth(1), style.BorderColor(p.hair), style.Justify(style.Center), style.Align(style.Center)).AccessHidden(true).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if on {
				// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("✓").Style(style.FontSize(11), style.FontWeight(700), style.TextColor(p.ink))
			}
		})
		u.appIcon(p, a, 18)
		col := p.ink
		if skips {
			col = p.mute
		}
		// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(displayApp(a.Name)).Style(style.FontSize(12.5), style.FontWeight(500), style.TextColor(col), style.SingleLine(true), style.Grow(1), style.Basis(0), style.MinWidth(0))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if skips {
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("不走 Bowel", "skips Bowel")).Style(style.FontSize(11), style.TextColor(p.mute), style.NoWrap(true), style.NoShrink(true))
		}
		if a.Conns > 0 {
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf(i18n.T("%d 个连接", "%d conns"), a.Conns).Style(style.FontSize(11), style.TextColor(p.mute), style.NoWrap(true), style.NoShrink(true))
		}
	})
}

// appTag is an application picked, in the field: its icon and name.
func (u *UI) appTag(p *pal, name string) {
	a := appChoice{Name: name}
	if i := slices.IndexFunc(u.routes.picker.apps, func(o appChoice) bool { return strings.EqualFold(o.Name, name) }); i >= 0 {
		a = u.routes.picker.apps[i]
	}
	// TODO(mygo 1.0): .Radius(p.r(99)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("tag:"+strings.ToLower(name)).Style(style.Gap(4), style.Align(style.Center), style.Padding(1, 7, 1, 3), style.Radius(p.r(99)), style.Background(p.hair2), style.NoShrink(true)).Children(func() {
		u.appIcon(p, a, 15)
		// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(displayApp(name)).Style(style.FontSize(12), style.FontWeight(500), style.TextColor(p.ink), style.NoWrap(true))
	})
}

// appIcon is an application's icon, or its initial in a square.
func (u *UI) appIcon(p *pal, a appChoice, size float32) {
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if bmp := u.routes.picker.icons[a.Bundle]; bmp != nil && a.Bundle != "" {
		ui.Image(bmp).Size(size, size).Style(style.NoShrink(true)).AccessHidden(true)
		return
	}
	r, _ := utf8.DecodeRuneInString(strings.TrimSuffix(a.Name, ".app"))
	// TODO(mygo 1.0): .Radius(p.r(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Size(size, size).Style(style.NoShrink(true), style.Radius(p.r(4)), style.Background(p.hair2), style.Justify(style.Center), style.Align(style.Center)).
		AccessHidden(true).Children(func() {
		// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(strings.ToUpper(string(r))).Style(style.FontSize(size*.55), style.FontWeight(600), style.TextColor(p.ink2))
	})
}

// addApps adds a rule of kind 应用 to service s for each application
// picked. One a rule of another service has already is offered to be
// moved here (the first of them); one this service has is left as it is.
func (u *UI) addApps(all []routes.Route, s routes.Service) {
	st := &u.routes
	st.ruleErr, st.conflict = "", nil
	var keep []string
	// Last first: each new rule goes to the top, so that they list in the
	// order they were picked.
	for _, a := range slices.Backward(st.apps) {
		r, err := routes.ParseRule(routes.KindApp, a, s.Group)
		if err == nil && appSkipsBowel(r, excludedApps(u.shownSettings())) {
			err = skipsBowelErr(a) // vpn_rules.go
		}
		if err != nil {
			st.ruleErr = fmt.Sprintf("%s：%v", a, err)
			keep = append(keep, a)
			continue
		}
		if !s.Mine {
			r.Service = s.ID
		}
		if from, ok := routes.FindRule(all, r.Mihomo()); ok {
			if from.ID != s.ID && st.conflict == nil {
				st.conflict = &ruleConflict{r, from}
			}
			continue
		}
		u.setRule(r, false)
		st.added = routes.ShadowKey(s.ID, r.Mihomo())
	}
	slices.Reverse(keep)
	st.apps, st.rule, st.appsOpen = keep, "", false
}
