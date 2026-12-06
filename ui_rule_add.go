package main

// Adding rules to a service: one field, the kind a label at its start,
// chosen there, then what the rule matches; for 应用, a dropdown of the
// applications, several picked at once.

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
)

// kindLabel is the kind of a new rule as the label at the start of its
// field: its mark and name, and a chevron, opening the kinds.
func kindLabel(c *ui.Context, p *pal, kind *string) (ui.Element, bool) {
	return kindPicker(c, p, kind, true)
}

// appsField is the field of a rule of kind 应用: the applications picked,
// in a trigger that opens the running ones to pick from, with a box to
// look for one or to type a name that isn't running. box is the field.
func (u *UI) appsField(c *ui.Context, p *pal, box ui.Element) {
	st := &u.routes
	u.loadApps()
	tr := ui.ButtonBase(c.Key("apps-pick")).Row().Gap(6).AlignItems(ui.Center).Padding(0, 9).Grow(1).Basis(0).MinWidth(0).
		Label(i18n.T("选择应用", "Choose apps"))
	fieldState(box, p, st.appsOpen)
	tr.OnClick(func() {
		st.appsOpen = !st.appsOpen
		if st.appsOpen {
			st.focusRule = true
		}
	}).Children(func() {
		if len(st.apps) == 0 {
			ui.Text(c, i18n.T("选择应用…", "Choose apps…")).FontSize(12.5).TextColor(p.faint).SingleLine().Grow(1).Basis(0).MinWidth(0)
		} else {
			ui.Row(c).Gap(4).AlignItems(ui.Center).Grow(1).Basis(0).MinWidth(0).Clip().Children(func() {
				for _, a := range st.apps {
					u.appTag(c, p, a)
				}
			})
		}
		chevron(c, p.mute, st.appsOpen)
	})
	ui.PopoverBase(c.Key("apps-pop"), tr, &st.appsOpen, func(panel ui.Element) {
		panel.Margin(4, 0, 0, 0).Padding(6).Radius(p.r(9)).Background(p.card).Border(1, p.hair).
			Shadow(0, 6, 20, 0, ui.RGBA(0, 0, 0, .18)).Width(max(260, tr.LayoutBounds().W)).Gap(4)
		panel.Children(func() { u.appsPanel(c, p) })
	})
}

// appsPanel is the dropdown of the applications: a box narrowing them, or
// naming one not running, then those with connections and the others
// running, each picked or not with a press.
func (u *UI) appsPanel(c *ui.Context, p *pal) {
	st := &u.routes
	pk := &st.picker
	if st.focusRule {
		st.focusRule = false
		if focusUnasked() {
			st.ruleH.Focus(c)
		}
	}
	in := ui.TextInput(c.Key("rule"), &st.rule).Bind(&st.ruleH).Label(i18n.T("新规则", "New rule")).
		Placeholder(i18n.T("搜索，或写应用、进程的名字", "Search, or type an app's or a program's name"))
	ctlField(in, p, ctlM).Font(actMono)
	if in.Changed() {
		st.ruleErr, st.conflict, st.added = "", nil, ""
	}
	q := strings.TrimSpace(st.rule)
	if in.Submitted() && q != "" { // a name as typed, picked
		st.apps = toggled(st.apps, q)
		st.rule = ""
		q = ""
	}
	shown := pickable(pk.apps, q)
	ui.Scroll(c.Key("apps")).MaxHeight(260).Gap(1).Children(func() {
		// What is picked but isn't running: named, or no longer there.
		for _, a := range st.apps {
			if !slices.ContainsFunc(pk.apps, func(o appChoice) bool { return strings.EqualFold(o.Name, a) }) {
				u.appOption(c, p, appChoice{Name: a})
			}
		}
		if q != "" && !slices.ContainsFunc(pk.apps, func(o appChoice) bool { return strings.EqualFold(o.Name, q) }) &&
			!slices.ContainsFunc(st.apps, func(a string) bool { return strings.EqualFold(a, q) }) {
			o := ui.ButtonBase(c.Key("use-typed")).Row().Gap(8).AlignItems(ui.Center).Padding(6, 8).Radius(p.r(6)).
				Label(fmt.Sprintf(i18n.T("使用「%s」", "Use “%s”"), q))
			if o.Hovered() {
				o.Background(p.hover)
			}
			o.OnClick(func() { st.apps, st.rule = toggled(st.apps, q), "" }).Children(func() {
				ui.Text(c, "＋").FontSize(13).TextColor(p.mute).Width(18).Shrink(0)
				ui.Text(c, fmt.Sprintf(i18n.T("使用「%s」", "Use “%s”"), q)).FontSize(12.5).TextColor(p.ink).SingleLine().MinWidth(0)
			})
		}
		switch {
		case pk.at.IsZero() && pk.busy:
			ui.Text(c, i18n.T("正在列出运行中的应用…", "Listing the running apps…")).FontSize(11.5).TextColor(p.faint).Padding(6, 8)
			return
		case len(shown) == 0 && q != "" && len(pk.apps) > 0:
			ui.Text(c, fmt.Sprintf(i18n.T("没有名字含「%s」的应用在运行，可以照样添加。", "No running app has “%s” in its name; it can be added all the same."), q)).
				FontSize(11.5).TextColor(p.faint).Padding(6, 8)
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
			ui.Text(c, title).FontSize(11).FontWeight(600).TextColor(p.mute).Padding(6, 8, 2, 8)
			for _, a := range apps {
				u.appOption(c, p, a)
			}
		}
		section(i18n.T("有连接的应用", "Apps with connections"), shown[:i])
		section(i18n.T("正在运行的应用", "Running apps"), shown[i:])
	})
}

// appOption is an application in the dropdown: a check while picked, its
// icon, its name, and how many connections it has.
func (u *UI) appOption(c *ui.Context, p *pal, a appChoice) {
	st := &u.routes
	on := slices.ContainsFunc(st.apps, func(x string) bool { return strings.EqualFold(x, a.Name) })
	label := a.Name
	if a.Conns > 0 {
		label = fmt.Sprintf(i18n.T("%s，%d 个连接", "%s, %d connections"), a.Name, a.Conns)
	}
	o := ui.ButtonBase(c.Key("app:"+strings.ToLower(a.Name))).Row().Gap(8).AlignItems(ui.Center).Padding(5, 8).Radius(p.r(6)).
		Label(label).Role(ui.RoleCheckBox).Checked(on)
	if o.Hovered() {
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
		ui.Box(c).Size(16, 16).Shrink(0).Radius(p.r(4)).Border(1, p.hair).Justify(ui.Center).AlignItems(ui.Center).AccessHidden(true).Children(func() {
			if on {
				ui.Text(c, "✓").FontSize(11).FontWeight(700).TextColor(p.ink)
			}
		})
		u.appIcon(c, p, a, 18)
		col := p.ink
		if skips {
			col = p.mute
		}
		ui.Text(c, displayApp(a.Name)).FontSize(12.5).FontWeight(500).TextColor(col).SingleLine().Grow(1).Basis(0).MinWidth(0)
		if skips {
			ui.Text(c, i18n.T("不走 Bowel", "skips Bowel")).FontSize(11).TextColor(p.mute).NoWrap().Shrink(0)
		}
		if a.Conns > 0 {
			ui.Text(c, fmt.Sprintf(i18n.T("%d 个连接", "%d conns"), a.Conns)).FontSize(11).TextColor(p.mute).NoWrap().Shrink(0)
		}
	})
}

// appTag is an application picked, in the field: its icon and name.
func (u *UI) appTag(c *ui.Context, p *pal, name string) {
	a := appChoice{Name: name}
	if i := slices.IndexFunc(u.routes.picker.apps, func(o appChoice) bool { return strings.EqualFold(o.Name, name) }); i >= 0 {
		a = u.routes.picker.apps[i]
	}
	ui.Row(c.Key("tag:"+strings.ToLower(name))).Gap(4).AlignItems(ui.Center).Padding(1, 7, 1, 3).Radius(p.r(99)).Background(p.hair2).Shrink(0).Children(func() {
		u.appIcon(c, p, a, 15)
		ui.Text(c, displayApp(name)).FontSize(12).FontWeight(500).TextColor(p.ink).NoWrap()
	})
}

// appIcon is an application's icon, or its initial in a square.
func (u *UI) appIcon(c *ui.Context, p *pal, a appChoice, size float32) {
	if bmp := u.routes.picker.icons[a.Bundle]; bmp != nil && a.Bundle != "" {
		ui.Image(c, bmp).Size(size, size).Shrink(0).AccessHidden(true)
		return
	}
	r, _ := utf8.DecodeRuneInString(strings.TrimSuffix(a.Name, ".app"))
	ui.Box(c).Size(size, size).Shrink(0).Radius(p.r(4)).Background(p.hair2).Justify(ui.Center).AlignItems(ui.Center).
		AccessHidden(true).Children(func() {
		ui.Text(c, strings.ToUpper(string(r))).FontSize(size * .55).FontWeight(600).TextColor(p.ink2)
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
