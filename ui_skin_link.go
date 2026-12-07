package main

// bowel://skin/<id>: the website's 在 Bowel 中打开 (site/skins/gallery.js).
// It opens the skin gallery on that one skin; nothing downloads until the
// user presses 下载并使用, since any web page can open such a link.

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/provider"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/skingallery"
)

// skinLinkID reads a bowel://skin/<id> link (or bowel:skin/<id>). ok says
// whether it is a skin link at all; id may still be one the gallery can't
// have, which the gallery then says.
func skinLinkID(raw string) (id string, ok bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !strings.EqualFold(u.Scheme, provider.LinkScheme) {
		return "", false
	}
	path := u.Host + u.Path
	if u.Host == "" {
		path = strings.TrimPrefix(u.Opaque, "//") + u.Path
	}
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if !strings.EqualFold(parts[0], "skin") {
		return "", false
	}
	if len(parts) == 2 {
		id = strings.ToLower(parts[1])
	}
	return id, true
}

// openSkinLink shows 设置 > 外观 with the gallery open on skin id (or on
// every skin, for a link with none), reading the gallery if it hasn't been
// read. On the main thread.
func (u *UI) openSkinLink(id string) {
	g := &skinGal
	g.open, g.focus = true, id
	u.set.section, u.set.query, u.set.lit = "look", "", nil
	if st := skinStoreFor(u.app); st != nil && !g.loading && (g.idx == nil || g.err != "") {
		u.fetchSkinIndex(uiNow(), st)
	}
	u.openSettings()
}

// skinLinkFocus is the gallery as a link opened it: the one skin, with
// what can be done with it, and a way to the rest. The dialog's own
// loading and error lines come before it.
func (u *UI) skinLinkFocus(p *pal, st *skingallery.Store, s settings.Settings) {
	c := ui.Current()
	g := &skinGal
	showAll := func() {
		// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
		btn(p, i18n.T("显示全部皮肤", "Show all skins")).OnClick(func() {
			g.focus = ""
			if g.idx == nil && !g.loading {
				u.fetchSkinIndex(c.Now(), st)
			}
		})
	}
	var e *skingallery.Entry
	if g.idx != nil && skingallery.ValidID(g.focus) {
		for i := range g.idx.Packs {
			if g.idx.Packs[i].ID == g.focus {
				e = &g.idx.Packs[i]
			}
		}
	}
	if e == nil {
		// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf(i18n.T("皮肤库里没有「%s」这款皮肤。", "The gallery has no skin “%s”."), g.focus).Style(style.FontSize(13), style.TextColor(p.ink2), style.Padding(16, 0, 8, 0))
		ui.Row().Children(showAll)
		return
	}
	var pk skingallery.Pack
	has := false
	for _, x := range st.Installed() {
		if x.ID == e.ID {
			pk, has = x, true
		}
	}
	on := s.Skin == e.ID
	// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(i18n.T("一个链接要打开这款皮肤：", "A link opened this skin:")).Style(style.FontSize(12.5), style.TextColor(p.ink2), style.Margin(6, 0, 0, 0))
	ui.Row().Style(style.Gap(16), style.Align(style.Start)).Children(func() {
		u.galleryCard(p, st, *e, pk, has, on)
		ui.Column().Style(style.Gap(10), style.Grow(1), style.Padding(8, 0, 0, 0)).Children(func() {
			current := (st.IsBuiltin(e.ID) && !has && !st.BuiltinUpdate(*e)) || (has && skingallery.Compare(e.Version, pk.Version) <= 0)
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch {
			case g.busy[e.ID] == "install":
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(i18n.T("正在下载…", "Downloading…")).Style(style.FontSize(13), style.TextColor(p.mute))
			case on && current:
				// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(i18n.T("你正在用这款皮肤。", "You're using this skin.")).Style(style.FontSize(13), style.TextColor(p.ink2))
			case current && skinUsable(e.ID):
				// TODO(mygo 1.0): pill no longer takes a context: give the key to the element it makes with .Key
				pill(p, i18n.T("使用这款皮肤", "Use this skin"), true).OnClick(func() {
					id := e.ID
					u.setOpt(func(s *settings.Settings) { skinPick(s, id) })
				})
			case st.Installable(*e) != nil:
				// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf(i18n.T("这款皮肤需要 Bowel %s 或更新。", "This skin needs Bowel %s or later."), e.MinApp).Style(style.FontSize(13), style.TextColor(p.ink2))
			default:
				label := i18n.T("下载并使用", "Download and use")
				if has || st.IsBuiltin(e.ID) {
					label = fmt.Sprintf(i18n.T("更新到 %s 并使用", "Update to %s and use"), e.Version)
				}
				entry := *e
				// TODO(mygo 1.0): pill no longer takes a context: give the key to the element it makes with .Key
				pill(p, label, true).OnClick(func() { u.installSkin(st, entry, true) })
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(i18n.T("下载前会核对皮肤库的签名和每个文件的哈希。", "The gallery's signature and each file's hash are checked first.")).Style(style.FontSize(11.5), style.TextColor(p.mute))
			}
			ui.Row().Children(showAll)
		})
	})
}
