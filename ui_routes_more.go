package main

// What 路由组, the tab, had besides the groups: the rules that never match
// and, while a provider's own routing is used, what that config holds
// back, now over the open group in the routes cell expanded; and testing
// an address, now in 活动 over the connections, where what did match is.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
)

// routesTop is over the open group: the config's notes while its routing
// is used, else the rules that never match.
func (u *UI) routesTop(p *pal) {
	if im := u.snap.Imported; im != nil {
		u.importedNotes(p, im)
		return
	}
	s := u.shownSettings()
	ui.Column().Style(style.NoShrink(true), style.Margin(12, -4, 0, -4)).Children(func() { u.hiddenBanner(p, routes.Build(s.Routing, s.Rules)) })
}

// addressTester says where an address would go: at the right of 活动's
// filter, the node it leaves by, which leads to the group and the rule;
// the group, service and rule are in its tooltip. Not while a config's
// routing is used: its rules are the core's to match.
// testerW is the tester's width.
const testerW = 380

func (u *UI) addressTester(p *pal) {
	c := ui.Current()
	if u.snap.Imported != nil {
		return
	}
	s := u.shownSettings()
	all := routes.Build(s.Routing, s.Rules)
	// One width whatever the answer, so the filter beside it keeps still:
	// the label, the field, and the answer in what is left.
	// One box, as the filter beside it: the field inside has no frame of
	// its own, and its focus shows on the box's.
	// On a phone it is the screen's width less 活动's margins (it sits in a
	// sheet that scrolls sideways, so it cannot take its width from there),
	// a finger's height, and the field and the answer share what is left.
	phone := onPhone()
	// TODO(mygo 1.0): .Radius(p.r(ctlR)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(p.card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	bar := ui.Row().Key("tester").Style(style.NoShrink(true), style.Height(ctlM), style.Padding(0, space1, 0, space3), style.Gap(space2), style.Align(style.Center), style.Radius(p.r(ctlR)), style.Background(p.card), style.BorderWidth(1), style.BorderColor(p.hair))
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	if phone {
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		sw, _ := c.Size()
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		bar.Width(max(200, min(testerW, sw-2*actPhonePad-8))).Height(phoneTap).Radius(p.r(10))
	} else if sw, _ := c.Size(); railShown() && sw < 1100 {
		// Beside the navigation rail, in a window as narrow as a phone on
		// its side: a third of the page, the filter the rest.
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		bar.Width(min(testerW, max(220, (sw-railW)/3)))
	} else {
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		bar.Width(testerW)
	}
	bar.Children(func() {
		lfs, ffs := float32(12), float32(12.5)
		if phone {
			lfs, ffs = 14, 15
		}
		// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(i18n.T("测试", "Test")).Style(style.FontSize(lfs), style.FontWeight(600), style.TextColor(p.ink2), style.NoWrap(true), style.NoShrink(true))
		// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep u.routes.test in a *ui.Signal and pass it
		// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		f := ui.TextInputBase(&u.routes.test).Placeholder(i18n.T("域名或 IP", "Domain or IP")).Key("test").Label(i18n.T("测试地址", "Address to test")).
			Style(style.Padding(4, 2), style.FontSize(ffs), style.TextColor(p.ink)).FocusRing(false)
		if phone {
			// TODO(mygo 1.0): .Shrink is an attribute now: put s.Shrink(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Basis is an attribute now: put s.Basis(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
			f.Grow(1).Basis(0).MinWidth(0).Shrink(1)
		} else {
			// TODO(mygo 1.0): .Shrink is an attribute now: put s.Shrink(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
			f.Width(172).Shrink(0)
		}
		fieldState(bar, p, f.Focused())
		ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Justify(style.End), style.Align(style.Center)).Children(func() { u.testerPath(p, s, all) })
	})
}

// importedNotes is what the routing of a provider's config holds back,
// and the way back to Bowel's.
func (u *UI) importedNotes(p *pal, im *ImportedView) {
	st := &u.routes
	// TODO(mygo 1.0): .Radius(p.r(10)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(p.card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("imported").Style(style.NoShrink(true), style.Margin(12, 22, 4, 22), style.Padding(10, 12), style.Gap(6), style.Radius(p.r(10)), style.Background(p.card), style.BorderWidth(1), style.BorderColor(p.hair)).Children(func() {
		ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf(i18n.T("路由来自「%s」 · %d 个路由组 · %d 条规则，按配置里的顺序生效", "Routing from %s · %d route groups · %d rules, in the config's order"), im.Name, len(im.Groups), im.Rules).
				Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(p.ink), style.MaxLines(2), style.Grow(1), style.Basis(0), style.MinWidth(0))
			// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
			btn(p, i18n.T("改回 Bowel 路由", "Back to Bowel's routing")).Style(style.NoShrink(true)).OnClick(func() { u.useRouting("") })
		})
		note := i18n.T("新建路由组、改规则和测试一个地址现在不可用；实际命中了哪条规则，可以在「活动」里看。", "New route groups, rule changes and testing an address aren't available now; Activity shows which rule each connection matched.")
		if im.PausedRules+im.PausedSets > 0 {
			note = fmt.Sprintf(i18n.T("你的 %d 条规则和 %d 个规则集已暂停，改回 Bowel 路由后恢复。", "Your %d rules and %d rule sets are paused until you go back to Bowel's routing. "), im.PausedRules, im.PausedSets) + note
		}
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(note).Style(style.FontSize(12), style.TextColor(p.mute))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(im.Unused) > 0 {
			// Someone who wrote them expects them to work.
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf(i18n.T("这份配置里的 %s 不会生效：DNS、TUN 和本机端口用的是 Bowel 自己的设置。", "Not used from this config: %s. DNS, TUN and local ports follow Bowel's own settings."), strings.Join(im.Unused, i18n.T("、", ", "))).
				Style(style.FontSize(12), style.TextColor(p.mute))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(im.DNSFill) == 0 {
			st.fillDNS = false
		} else {
			ui.Column().Style(style.Margin(0, -26, -12, -26)).Children(func() { u.importedDNSFill(p, im) })
		}
	})
}

// innerGroups are the imported config's groups that are no route: only
// other groups point at them.
func (u *UI) innerGroups() []GroupView {
	im := u.snap.Imported
	if im == nil {
		return nil
	}
	var out []GroupView
	for _, g := range im.Groups {
		if g.Route == "" {
			out = append(out, g)
		}
	}
	return out
}

// innerGroup is the one of inner that sel, "g:" and its name, opens.
func innerGroup(inner []GroupView, sel string) (GroupView, bool) {
	name, ok := strings.CutPrefix(sel, "g:")
	if !ok {
		return GroupView{}, false
	}
	i := slices.IndexFunc(inner, func(g GroupView) bool { return g.Name == name })
	if i < 0 {
		return GroupView{}, false
	}
	return inner[i], true
}
