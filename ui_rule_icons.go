package main

// The marks of 分组规则: what kind of rule a line is, and where a service's
// rules come from. Drawn as icon's are, on a 24 grid with a 1.8 stroke, so
// they sit with the lock and the arrows; muted, the words they stand for
// are their tooltips and what assistive technology reads.

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
)

var (
	// 域名及子域名: the globe, the domain and all under it.
	suffixIcon = icon(`<circle cx="12" cy="12" r="8.5"/><path d="M3.5 12h17"/><path d="M12 3.5c2.6 2.4 3.8 5.2 3.8 8.5s-1.2 6.1-3.8 8.5c-2.6-2.4-3.8-5.2-3.8-8.5s1.2-6.1 3.8-8.5z"/>`)
	// 仅此域名: a target, this one and no other.
	domainIcon = icon(`<circle cx="12" cy="12" r="8.5"/><circle cx="12" cy="12" r="3"/>`)
	// 关键词: a letter, text found anywhere in the name.
	keywordIcon = icon(`<path d="M5.5 6.5h13"/><path d="M12 6.5v12"/><path d="M9 18.5h6"/>`)
	// IP 段: a network.
	ipIcon = icon(`<rect x="9" y="3.5" width="6" height="5" rx="1.2"/><rect x="3.5" y="15.5" width="6" height="5" rx="1.2"/><rect x="14.5" y="15.5" width="6" height="5" rx="1.2"/><path d="M12 8.5v3.5"/><path d="M6.5 15.5V12h11v3.5"/>`)
	// 应用: a window.
	appIcon = icon(`<rect x="3.5" y="4.5" width="17" height="15" rx="2.5"/><path d="M3.5 9h17"/><path d="M6.6 6.8h.01"/><path d="M9.2 6.8h.01"/>`)
	// GeoSite 域名库: layers, a list of many domains.
	geoSiteIcon = icon(`<path d="M12 3.5 3.5 8l8.5 4.5L20.5 8z"/><path d="M3.5 12l8.5 4.5 8.5-4.5"/><path d="M3.5 16l8.5 4.5 8.5-4.5"/>`)
	// GeoIP 地址库: a place.
	geoIPIcon = icon(`<path d="M12 21s-6.5-5.6-6.5-11a6.5 6.5 0 0 1 13 0c0 5.4-6.5 11-6.5 11z"/><circle cx="12" cy="10" r="2.3"/>`)
	// 端口: a plug.
	portIcon = icon(`<path d="M9 3.5v4.5"/><path d="M15 3.5v4.5"/><path d="M6.5 8h11v3a5.5 5.5 0 0 1-11 0z"/><path d="M12 16.5v4"/>`)
	// 自动识别: a spark, the kind worked out from what is typed.
	detectIcon = icon(`<path d="M12 3.5l1.9 5.1 5.1 1.9-5.1 1.9L12 17.5l-1.9-5.1-5.1-1.9 5.1-1.9z"/><path d="M18.5 16v4"/><path d="M16.5 18h4"/>`)

	// A service's source: built in, a rule set's link, the user's own
	// service, and 我添加的.
	builtinIcon = icon(`<path d="M20.5 7.8 12 3.5 3.5 7.8v8.4l8.5 4.3 8.5-4.3z"/><path d="M3.5 7.8 12 12l8.5-4.2"/><path d="M12 12v8.5"/>`)
	ruleSetIcon = icon(`<path d="M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1"/><path d="M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1"/>`)
	customIcon  = icon(`<path d="M4.5 19.5h4l10.5-10.5-4-4L4.5 15.5z"/><path d="M13.5 6.5l4 4"/>`)
	mineIcon    = icon(`<circle cx="12" cy="8.5" r="3.8"/><path d="M4.8 20a7.2 7.2 0 0 1 14.4 0"/>`)
)

// kindIcon is the mark of a rule of kind ("" for 自动识别).
func kindIcon(kind string) *ui.SVG {
	switch kind {
	case "":
		return detectIcon
	case routes.KindDomain:
		return domainIcon
	case routes.KindKeyword:
		return keywordIcon
	case routes.KindIP:
		return ipIcon
	case routes.KindApp:
		return appIcon
	case routes.KindGeo:
		return geoSiteIcon
	case routes.KindGeoIP:
		return geoIPIcon
	case routes.KindPort:
		return portIcon
	}
	return suffixIcon
}

// kindMark is a rule's kind in front of it: its mark, the kind in words on
// the pointer and to assistive technology.
func kindMark(c *ui.Context, col ui.Color, kind string) ui.Element {
	name := routes.KindName(kind)
	return ui.Icon(c, kindIcon(kind)).Size(14, 14).Shrink(0).TextColor(col).Label(name).Tooltip(name)
}

// serviceSource is where service s's rules come from, as a mark and its
// words: built in, a rule set, the user's own service, or 我添加的.
func serviceSource(s routes.Service) (*ui.SVG, string) {
	switch {
	case s.Builtin:
		return builtinIcon, i18n.T("内置", "Built-in")
	case s.Source != "":
		return ruleSetIcon, i18n.T("规则集", "Rule set")
	case s.Mine:
		return mineIcon, i18n.T("你在「活动」里加的规则", "Rules you added in Activity")
	}
	return customIcon, i18n.T("自定义", "Custom")
}

// sourceMark is serviceSource as a mark, its words on the pointer.
func sourceMark(c *ui.Context, col ui.Color, s routes.Service, size float32) ui.Element {
	glyph, word := serviceSource(s)
	return ui.Icon(c, glyph).Size(size, size).Shrink(0).TextColor(col).Label(word).Tooltip(word)
}

// kindSelect chooses a rule's kind into *kind, each kind with its mark, as
// the rules list shows them.
func kindSelect(c *ui.Context, p *pal, kind *string) ui.Element {
	kinds := routeKinds()
	labels := routeKindLabels()
	if !slices.Contains(kinds, *kind) {
		*kind = ""
	}
	name := func(k string) string { return labels[max(0, slices.Index(kinds, k))] }
	sel := ui.SelectBase(c, kind)
	b := sel.Trigger
	b.Row().Gap(7).AlignItems(ui.Center).Width(140).Shrink(0).Padding(5, 9).Radius(p.r(7)).Background(p.card).Border(1, p.hair).
		Label(i18n.T("匹配方式", "Match"))
	if b.Hovered() || sel.Open() {
		b.BorderColor(p.ink)
	}
	b.Children(func() {
		ui.Icon(c, kindIcon(*kind)).Size(14, 14).Shrink(0).TextColor(p.ink2)
		p.word(c, name(*kind)).FontSize(12).TextColor(p.ink).SingleLine().Grow(1).Basis(0).MinWidth(0)
		chevron(c, p.mute, false)
	})
	sel.Popup(func(panel ui.Element) {
		panel.Margin(4, 0, 0, 0).Padding(4).Radius(p.r(9)).Background(p.card).Border(1, p.hair).
			Shadow(0, 6, 20, 0, ui.RGBA(0, 0, 0, .18)).MinWidth(180)
		for _, k := range kinds {
			item := sel.Item(k).Row().Gap(8).AlignItems(ui.Center).Padding(6, 9).Radius(p.r(6)).Label(name(k))
			col := p.ink2
			switch {
			case item.Highlighted():
				item.Background(p.hover)
				col = p.ink
			case k == *kind:
				item.Background(p.hair2)
			}
			item.Children(func() {
				ui.Icon(c, kindIcon(k)).Size(14, 14).Shrink(0).TextColor(col)
				p.word(c, name(k)).FontSize(12.5).TextColor(p.ink).NoWrap()
			})
		}
	})
	return b
}
