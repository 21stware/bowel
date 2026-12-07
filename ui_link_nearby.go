package main

// A Bowel's code opened from outside: the phone's camera (or WeChat)
// scans the QR code another Bowel shows on its 附近的 Bowel page, a
// https://bowel.dev/s#<address> link (nearby.Link), and Android opens
// Bowel with it (mygo.json's android.appLinks). As in the Flutter app
// (nearbyOpenLink), Bowel asks who is there, then asks before sending
// this configuration to it.

import (
	"context"

	s "github.com/egoist/mygo/style"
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
func (u *UI) nearbyLinkDialog(p *pal) {
	if !u.nearLink.open {
		return
	}
	k := &u.nearLink
	// TODO(mygo 1.0): ui.Modal takes a signal in 1.0, not a pointer: keep k.open in a *ui.Signal and pass it
	// TODO(mygo 1.0): ui.Modal is gone: use ui.Dialog(open, func(panel ui.Element) { … })
	ui.Modal(&k.open, func() {
		ui.Column().Style(s.Gap(10), s.Width(dialogW(420))).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf(i18n.T("把配置发给 %s？", "Send the configuration to %s?"), k.to.Name).Style(s.FontSize(18), s.FontWeight(700), s.TextColor(p.ink))
			// The address and the kind beside the name, which anyone can choose.
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(nearbyKindWord(k.to.Kind)+" · "+k.to.Addr).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(p.mute))
			// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf(i18n.T("订阅、规则和其他设置都会发过去，%s 确认后才会接收。", "Subscriptions, rules and the other settings all go; %s takes them once it confirms."), k.to.Name).Style(s.FontSize(12.5), s.TextColor(p.ink2))
			ui.Row().Style(s.Gap(8), s.Margin(4, 0, 0, 0)).Children(func() {
				// TODO(mygo 1.0): pill no longer takes a context: give the key to the element it makes with .Key
				pill(p, i18n.T("发送", "Send"), true).OnClick(func() {
					d := k.to
					*k = nearbyLinkAsk{}
					u.nearbySendTo(d, nearby.ViaQR)
				})
				// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
				btn(p, i18n.T("取消", "Cancel")).OnClick(func() { *k = nearbyLinkAsk{} })
			})
		})
	}).Key("nearby-link-ask")

}
