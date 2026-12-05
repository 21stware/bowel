package main

// bowel://skin/<id>: the website's 在 Bowel 中打开 (site/skins/gallery.js).
// It opens the skin gallery on that one skin; nothing downloads until the
// user presses 下载并使用, since any web page can open such a link.

import (
	"fmt"
	"net/url"
	"strings"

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

// openSkinLink shows 设置 > 通用 with the gallery open on skin id (or on
// every skin, for a link with none), reading the gallery if it hasn't been
// read. On the main thread.
func (u *UI) openSkinLink(id string) {
	g := &skinGal
	g.open, g.focus = true, id
	u.set.section, u.set.query, u.set.lit = "general", "", nil
	if st := skinStoreFor(u.app); st != nil && !g.loading && (g.idx == nil || g.err != "") {
		u.fetchSkinIndex(uiNow(), st)
	}
	u.openSettings()
}

// skinLinkFocus is the gallery as a link opened it: the one skin, with
// what can be done with it, and a way to the rest. The dialog's own
// loading and error lines come before it.
func (u *UI) skinLinkFocus(c *ui.Context, p *pal, st *skingallery.Store, s settings.Settings) {
	g := &skinGal
	showAll := func() {
		btn(c.Key("skin-link-all"), p, i18n.T("显示全部皮肤", "Show all skins")).OnClick(func() {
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
		ui.Text(c, fmt.Sprintf(i18n.T("皮肤库里没有「%s」这款皮肤。", "The gallery has no skin “%s”."), g.focus)).FontSize(13).TextColor(p.ink2).Padding(16, 0, 8, 0)
		ui.Row(c).Children(showAll)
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
	ui.Text(c, i18n.T("一个链接要打开这款皮肤：", "A link opened this skin:")).FontSize(12.5).TextColor(p.ink2).Margin(6, 0, 0, 0)
	ui.Row(c).Gap(16).AlignItems(ui.Start).Children(func() {
		u.galleryCard(c, p, st, *e, pk, has, on)
		ui.Column(c).Gap(10).Grow(1).Padding(8, 0, 0, 0).Children(func() {
			current := (st.IsBuiltin(e.ID) && !has && !st.BuiltinUpdate(*e)) || (has && skingallery.Compare(e.Version, pk.Version) <= 0)
			switch {
			case g.busy[e.ID] == "install":
				ui.Text(c, i18n.T("正在下载…", "Downloading…")).FontSize(13).TextColor(p.mute)
			case on && current:
				ui.Text(c, i18n.T("你正在用这款皮肤。", "You're using this skin.")).FontSize(13).TextColor(p.ink2)
			case current && skinUsable(e.ID):
				pill(c.Key("skin-link-use"), p, i18n.T("使用这款皮肤", "Use this skin"), true).OnClick(func() {
					id := e.ID
					u.setOpt(func(s *settings.Settings) { skinPick(s, id) })
				})
			case st.Installable(*e) != nil:
				ui.Text(c, fmt.Sprintf(i18n.T("这款皮肤需要 Bowel %s 或更新。", "This skin needs Bowel %s or later."), e.MinApp)).FontSize(13).TextColor(p.ink2)
			default:
				label := i18n.T("下载并使用", "Download and use")
				if has || st.IsBuiltin(e.ID) {
					label = fmt.Sprintf(i18n.T("更新到 %s 并使用", "Update to %s and use"), e.Version)
				}
				entry := *e
				pill(c.Key("skin-link-get"), p, label, true).OnClick(func() { u.installSkin(st, entry, true) })
				ui.Text(c, i18n.T("下载前会核对皮肤库的签名和每个文件的哈希。", "The gallery's signature and each file's hash are checked first.")).FontSize(11.5).TextColor(p.mute)
			}
			ui.Row(c).Children(showAll)
		})
	})
}
