package main

// What 路由组, the tab, had besides the groups: the rules that never match
// and, while a provider's own routing is used, what that config holds
// back, now over the open group in the routes cell expanded; and testing
// an address, now in 活动 over the connections, where what did match is.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
)

// routesTop is over the open group: the config's notes while its routing
// is used, else the rules that never match.
func (u *UI) routesTop(c *ui.Context, p *pal) {
	if im := u.snap.Imported; im != nil {
		u.importedNotes(c, p, im)
		return
	}
	s := u.shownSettings()
	ui.Column(c).Shrink(0).Margin(12, -4, 0, -4).Children(func() { u.hiddenBanner(c, p, routes.Build(s.Routing, s.Rules)) })
}

// addressTester says where an address would go: at the right of 活动's
// filter, the node it leaves by, which leads to the group and the rule;
// the group, service and rule are in its tooltip. Not while a config's
// routing is used: its rules are the core's to match.
// testerW is the tester's width.
const testerW = 380

func (u *UI) addressTester(c *ui.Context, p *pal) {
	if u.snap.Imported != nil {
		return
	}
	s := u.shownSettings()
	all := routes.Build(s.Routing, s.Rules)
	// One width whatever the answer, so the filter beside it keeps still:
	// the label, the field, and the answer in what is left.
	// One box, as the filter beside it: the field inside has no frame of
	// its own, and its focus shows on the box's.
	bar := ui.Row(c.Key("tester")).Shrink(0).Width(testerW).Height(34).Padding(0, space1, 0, space3).Gap(space2).AlignItems(ui.Center).Radius(p.r(9)).Background(p.card).Border(1, p.hair)
	bar.Children(func() {
		ui.Text(c, i18n.T("测试", "Test")).FontSize(12).FontWeight(600).TextColor(p.ink2).NoWrap().Shrink(0)
		f := ui.TextInputBase(c.Key("test"), &u.routes.test).Label(i18n.T("测试地址", "Address to test")).Placeholder(i18n.T("域名或 IP", "Domain or IP")).
			Padding(4, 2).FontSize(12.5).TextColor(p.ink).Width(172).Shrink(0)
		if f.Focused() {
			bar.BorderColor(p.ink2)
		}
		ui.Row(c).Grow(1).Basis(0).MinWidth(0).Justify(ui.End).AlignItems(ui.Center).Children(func() { u.testerPath(c, p, s, all) })
	})
}

// importedNotes is what the routing of a provider's config holds back,
// and the way back to Bowel's.
func (u *UI) importedNotes(c *ui.Context, p *pal, im *ImportedView) {
	st := &u.routes
	ui.Column(c.Key("imported")).Shrink(0).Margin(12, 22, 4, 22).Padding(10, 12).Gap(6).Radius(p.r(10)).Background(p.card).Border(1, p.hair).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, fmt.Sprintf(i18n.T("路由来自「%s」 · %d 个路由组 · %d 条规则，按配置里的顺序生效", "Routing from %s · %d route groups · %d rules, in the config's order"), im.Name, len(im.Groups), im.Rules)).
				FontSize(12.5).FontWeight(600).TextColor(p.ink).MaxLines(2).Grow(1).Basis(0).MinWidth(0)
			btn(c.Key("back"), p, i18n.T("改回 Bowel 路由", "Back to Bowel's routing")).Shrink(0).OnClick(func() { u.useRouting("") })
		})
		note := i18n.T("新建路由组、改规则和测试一个地址现在不可用；实际命中了哪条规则，可以在「活动」里看。", "New route groups, rule changes and testing an address aren't available now; Activity shows which rule each connection matched.")
		if im.PausedRules+im.PausedSets > 0 {
			note = fmt.Sprintf(i18n.T("你的 %d 条规则和 %d 个规则集已暂停，改回 Bowel 路由后恢复。", "Your %d rules and %d rule sets are paused until you go back to Bowel's routing. "), im.PausedRules, im.PausedSets) + note
		}
		ui.Text(c, note).FontSize(12).TextColor(p.mute)
		if len(im.Unused) > 0 {
			// Someone who wrote them expects them to work.
			ui.Text(c, fmt.Sprintf(i18n.T("这份配置里的 %s 不会生效：DNS、TUN 和本机端口用的是 Bowel 自己的设置。", "Not used from this config: %s. DNS, TUN and local ports follow Bowel's own settings."), strings.Join(im.Unused, i18n.T("、", ", ")))).
				FontSize(12).TextColor(p.mute)
		}
		if len(im.DNSFill) == 0 {
			st.fillDNS = false
		} else {
			ui.Column(c).Margin(0, -26, -12, -26).Children(func() { u.importedDNSFill(c, p, im) })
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
