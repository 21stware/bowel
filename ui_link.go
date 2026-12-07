package main

import (
	"context"
	"fmt"
	"log"
	"net/url"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/nearby"
	"github.com/oboo/moho/internal/provider"
)

// linkAsk is a bowel:// link waiting for the user: what it would add, or
// why it can't be taken.
type linkAsk struct {
	open *ui.Signal[bool]
	link provider.AddLink
	err  string
	// add adds the subscription once confirmed; nil uses the app's, which
	// is the add bar's.
	add func(ctx context.Context, src string) (ProviderView, error)
}

// onOpenURL takes a bowel:// link the system opened Bowel with, at launch
// or while it runs. Any web page can open one, so nothing is added here:
// the window comes up and asks first. On the main thread.
func (a *App) onOpenURL(raw string) {
	if a.leaving || a.isQuitting() {
		return
	}
	if id, ok := skinLinkID(raw); ok {
		log.Println("link: open skin", id)
		if u := a.uiRef(); u != nil {
			u.openSkinLink(id) // ui_skin_link.go
		}
		return
	}
	// A Bowel's code, https://bowel.dev/s#<address>, the camera scanned.
	if addr, ok := nearby.ParseLink(raw); ok {
		log.Println("link: send to the Bowel at", addr)
		a.showWindow()
		if u := a.uiRef(); u != nil {
			u.openNearbyLink(addr) // ui_link_nearby.go
		}
		return
	}
	l, err := provider.ParseAddLink(raw)
	// The link is not logged: a subscription's address carries its token.
	if err != nil {
		log.Println("link:", err)
	} else {
		log.Println("link: add a subscription from", l.Host)
	}
	a.showWindow()
	if u := a.uiRef(); u != nil {
		u.askLink(l, err)
	}
}

func newLinkAsk() linkAsk { return linkAsk{open: ui.NewSignal(false)} }

// askLink opens the dialog for a link.
func (u *UI) askLink(l provider.AddLink, err error) {
	set := func() {
		k := &u.link
		k.link, k.err, k.add = l, "", nil
		if err != nil {
			k.err = err.Error()
		}
		k.open.Set(true)
	}
	if u.win == nil {
		set()
		return
	}
	u.win.Update(set)
}

// linkWhere is a subscription's address as the dialog shows it: host and
// path, without the query, which most often holds the token.
func linkWhere(raw string) string {
	s, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(s.Host+s.EscapedPath(), "/")
}

// linkDialog asks before a bowel://add-provider link adds anything. Its
// content is made as it opens, from the link askLink kept.
func (u *UI) linkDialog(p *pal) {
	k := &u.link
	ui.Dialog(k.open, func(panel ui.Element) {
		panel.Key("link-ask")
		ui.Column().Style(style.Gap(10), style.Width(dialogW(420))).Children(func() {
			if k.err != "" {
				ui.Text(i18n.T("打不开这个链接", "Can't open this link")).Style(style.FontSize(18), style.FontWeight(700), style.TextColor(p.ink))
				ui.Text(k.err).Style(style.FontSize(12.5), style.TextColor(p.ink2))
				ui.Row().Style(style.Gap(8), style.Margin(4, 0, 0, 0)).Children(func() {
					btn(p, i18n.T("知道了", "OK")).Key("link-ok").OnClick(func() { k.open.Set(false) })
				})
				return
			}
			ui.Text(i18n.T("添加订阅", "Add a subscription")).Style(style.FontSize(18), style.FontWeight(700), style.TextColor(p.ink))
			ui.Textf(i18n.T("一个链接要添加来自 %s 的订阅。", "A link asks to add a subscription from %s."), k.link.Host).Style(style.FontSize(12.5), style.TextColor(p.ink2))
			ui.Text(linkWhere(k.link.URL)).Style(style.FontSize(12), style.TextColor(p.mute), style.MaxLines(1), style.Ellipsis("…"))
			ui.Text(i18n.T("网页也能打开这种链接。只在你认得这个来源时添加：添加后 Bowel 会下载它的节点，并按设定自动更新。", "Any web page can open such a link. Add it only if you know this source: Bowel then downloads its nodes and keeps them updated.")).Style(style.FontSize(12.5), style.TextColor(p.ink2))
			ui.Row().Style(style.Gap(8), style.Margin(4, 0, 0, 0)).Children(func() {
				pill(p, i18n.T("添加", "Add"), true).Key("link-add").OnClick(func() {
					src, add := k.link.URL, k.add
					k.open.Set(false)
					u.page.Set("providers")
					if add == nil {
						add = u.app.addProvider
					}
					go func() {
						v, err := add(context.Background(), src)
						if err != nil {
							u.toast(err.Error())
							return
						}
						u.toast(fmt.Sprintf(i18n.T("已添加 %s", "Added %s"), v.Name))
					}()
				})
				btn(p, i18n.T("取消", "Cancel")).Key("link-cancel").OnClick(func() { k.open.Set(false) })
			})
		})
	})
}
