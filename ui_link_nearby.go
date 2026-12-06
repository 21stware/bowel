package main

// A Bowel's code opened from outside: the phone's camera (or WeChat)
// scans the QR code another Bowel shows on its 附近的 Bowel page, a
// https://bowel.dev/s#<address> link (nearby.Link), and Android opens
// Bowel with it (mygo.json's android.appLinks). As in the Flutter app
// (nearbyOpenLink), Bowel asks who is there, then asks before sending
// this configuration to it.

import (
	"context"
	"fmt"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/nearby"
)

// nearbyLinkAsk is the Bowel a code named, waiting for the person.
type nearbyLinkAsk struct {
	open bool
	to   nearby.Device
}

// nearbyHello asks the Bowel at an address who it is; tests replace it.
var nearbyHello = nearby.Hello

// openNearbyLink asks the Bowel at addr who it is, then whether to send it
// this configuration. Any web page can open such a link, so nothing is
// sent until confirmed; a Bowel that doesn't answer is a toast, as in the
// Flutter app.
func (u *UI) openNearbyLink(addr string) {
	go func() {
		d, err := nearbyHello(context.Background(), addr)
		u.nearbyUpdate(func() { u.nearbyLinkHello(d, err) })
	}()
}

// nearbyLinkHello is the answer of the Bowel a code named. Main thread.
func (u *UI) nearbyLinkHello(d nearby.Device, err error) {
	if err != nil {
		u.set.toasts = append(u.set.toasts, err.Error())
		return
	}
	u.nearLink = nearbyLinkAsk{open: true, to: d}
}

// nearbyLinkDialog asks before a code's link sends anything.
func (u *UI) nearbyLinkDialog(c *ui.Context, p *pal) {
	if !u.nearLink.open {
		return
	}
	k := &u.nearLink
	ui.Modal(c.Key("nearby-link-ask"), &k.open, func() {
		ui.Column(c).Gap(10).Width(dialogW(c, 420)).Children(func() {
			ui.Text(c, fmt.Sprintf(i18n.T("把配置发给 %s？", "Send the configuration to %s?"), k.to.Name)).FontSize(18).FontWeight(700).TextColor(p.ink)
			// The address and the kind beside the name, which anyone can choose.
			ui.Text(c, nearbyKindWord(k.to.Kind)+" · "+k.to.Addr).FontSize(12).FontFeatures("tnum").TextColor(p.mute)
			ui.Text(c, fmt.Sprintf(i18n.T("订阅、规则和其他设置都会发过去，%s 确认后才会接收。", "Subscriptions, rules and the other settings all go; %s takes them once it confirms."), k.to.Name)).FontSize(12.5).TextColor(p.ink2)
			ui.Row(c).Gap(8).Margin(4, 0, 0, 0).Children(func() {
				pill(c.Key("nearby-link-send"), p, i18n.T("发送", "Send"), true).OnClick(func() {
					d := k.to
					*k = nearbyLinkAsk{}
					u.nearbySendTo(d, nearby.ViaQR)
				})
				btn(c.Key("nearby-link-no"), p, i18n.T("取消", "Cancel")).OnClick(func() { *k = nearbyLinkAsk{} })
			})
		})
	})
}
