package main

// 附近的 Bowel on a TV, for a remote: in 设置, the Bowels found on the
// network, OK on one sends this configuration there; the code a phone
// scans to send here; and, when one sends here, a dialog of the TV's own
// that asks merge or overwrite, take it or not. Typing (an address, this
// TV's name) is done in 全部设置 › 附近的 Bowel, the desktop's section
// (nearbySection). The sending and the answering are the desktop's
// (ui_nearby.go, app_nearby.go).

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/configmerge"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/nearby"
	"github.com/oboo/moho/internal/qr"
)

// tvNearby is 设置's part for 附近的 Bowel.
func (u *UI) tvNearby(c *ui.Context, p *pal) {
	n := &u.near
	if !n.searched {
		u.nearbySearch()
	}
	tvSection(c, p, i18n.T("附近的 Bowel", "Nearby Bowels"))
	ui.Text(c, i18n.T("把这台电视的配置发给同一个网络里的 Bowel，对方确认后接收。", "Send this TV's configuration to a Bowel on the same network; it's taken once they confirm.")).
		FontSize(tvSmall).TextColor(p.mute).Margin(0, 0, 12, 4)
	for _, d := range n.found {
		d := d
		key := "tv-near:" + d.ID
		waiting := n.sending != nil && n.sending.ID == d.ID
		label := d.Name + " · " + i18n.T("发送配置", "Send configuration")
		if waiting {
			label = d.Name + " · " + i18n.T("取消发送", "Cancel")
		}
		b := u.tvRow(c, key, p, label)
		switch {
		case waiting:
			b.OnClick(func() {
				if n.cancel != nil {
					n.cancel()
				}
			})
		case n.sending == nil:
			b.OnClick(func() { u.nearbySendTo(d, nearby.ViaList) })
		}
		b.Children(func() {
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
				p.word(c, d.Name).FontSize(tvBody + 1).FontWeight(700).TextColor(p.ink).SingleLine().Ellipsis("…")
				sub := nearbyKindWord(d.Kind) + " · " + d.Addr
				if waiting {
					sub = i18n.T("已发送，等对方确认 · 按确定取消", "Sent, waiting for them to confirm · OK cancels")
				}
				shimmer(ui.Text(c, sub).FontSize(tvSmall).TextColor(p.mute).SingleLine().Ellipsis("…"), waiting, p)
			})
			word, col := i18n.T("发送", "Send"), p.ink2
			if n.sending != nil && !waiting {
				col = p.faint
			}
			if waiting {
				word = i18n.T("取消", "Cancel")
			}
			ui.Text(c, word).FontSize(tvSmall + 1).FontWeight(600).TextColor(col).NoWrap().Shrink(0)
		})
	}
	if len(n.found) == 0 {
		say := i18n.T("没有找到。对方要开着 Bowel，并连在同一个网络。", "None found. The other device needs Bowel open, on the same network.")
		if n.searching {
			say = i18n.T("正在搜索…", "Searching…")
		}
		tvLine(c, p).Margin(0, 0, 10, 0).Children(func() {
			shimmer(ui.Text(c, say).FontSize(tvSmall+1).TextColor(p.mute), n.searching, p)
		})
	}
	again := i18n.T("重新搜索", "Search again")
	if n.searching {
		again = i18n.T("搜索中…", "Searching…")
	}
	b := u.tvRow(c, "tv-near-search", p, again).OnClick(u.nearbySearch)
	b.Children(func() {
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
			shimmer(p.word(c, again).FontSize(tvBody+1).FontWeight(700).TextColor(p.ink), n.searching, p)
			ui.Text(c, i18n.T("没找到时，在全部设置 › 附近的 Bowel 里可以直接填对方的地址", "Not listed? All settings › Nearby takes its address")).FontSize(tvSmall).TextColor(p.mute).SingleLine().Ellipsis("…")
		})
	})
	b = u.tvRow(c, "tv-near-code", p, i18n.T("扫码发给这台电视", "Scan to send to this TV")).OnClick(func() {
		s := u.tvs()
		s.nearCode, s.nearFrom = true, "tv-near-code"
	})
	b.Children(func() {
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
			p.word(c, i18n.T("扫码发给这台电视", "Scan to send to this TV")).FontSize(tvBody + 1).FontWeight(700).TextColor(p.ink)
			ui.Text(c, i18n.T("用装了 Bowel 的手机扫码，手机的配置会发到这里", "A phone with Bowel scans it, and sends its configuration here")).FontSize(tvSmall).TextColor(p.mute).SingleLine().Ellipsis("…")
		})
		ui.Text(c, i18n.T("打开", "Open")).FontSize(tvSmall + 1).FontWeight(600).TextColor(p.ink2).NoWrap().Shrink(0)
	})
	tvLine(c, p).Margin(0, 0, 10, 0).Children(func() {
		ui.Text(c, i18n.T("这台电视的名字", "This TV's name")).FontSize(tvSmall + 1).TextColor(p.mute).Grow(1)
		name := u.shownSettings().Nearby.Name
		if name == "" {
			name = computerName()
		}
		ui.Text(c, name).FontSize(tvSmall + 1).FontWeight(600).TextColor(p.ink).NoWrap()
	})
}

// tvNearbyCode is the code a phone scans to send here, over the page.
func (u *UI) tvNearbyCode(c *ui.Context, p *pal) {
	s := u.tvs()
	if !s.nearCode {
		return
	}
	shut := func() { s.nearCode, s.refocus = false, s.nearFrom }
	n := &u.near
	link := nearbyLink()
	if link != n.qrLink {
		n.qrLink, n.qrBmp = link, nil
		if link != "" {
			if code, err := qr.Encode(link); err == nil {
				n.qrBmp = ui.NewBitmap(code).Pixelated()
			}
		}
	}
	tvDialog(c, p, "tv-near-code-box", shut, func() {
		ui.Row(c).Gap(30).AlignItems(ui.Center).Children(func() {
			// Black on white in either skin, as scanners expect.
			ui.Box(c).Size(260, 260).Shrink(0).Padding(12).Radius(p.r(16)).Background(ui.Hex("#ffffff")).Children(func() {
				if n.qrBmp != nil {
					ui.Image(c, n.qrBmp).Fill().Label(i18n.T("二维码", "QR code"))
				}
			})
			ui.Column(c).Gap(12).Grow(1).Basis(0).MinWidth(0).Children(func() {
				disp(ui.Text(c, i18n.T("扫码发给这台电视", "Scan to send to this TV")), p).FontSize(30).FontWeight(800).TextColor(p.ink)
				ui.Text(c, i18n.T("用装了 Bowel 的手机扫码，相机、微信扫一扫都可以。手机的配置会发到这台电视，这里确认后才接收。", "Scan with a phone that has Bowel: the camera or WeChat will do. The phone's configuration comes to this TV, and is taken once you confirm here.")).
					FontSize(tvSmall).LineHeight(1.45).TextColor(p.mute)
				if link == "" {
					ui.Text(c, i18n.T("没有连上局域网", "Not on a local network")).FontSize(tvSmall + 1).FontWeight(600).TextColor(p.signal)
				} else {
					ui.Text(c, nearbyLinkAddr(link)).FontSize(tvBody+2).FontWeight(700).FontFeatures("tnum").TextColor(p.ink).
						Padding(8, 12).Radius(p.r(10)).Background(p.card)
				}
			})
		})
		ui.Row(c).Gap(12).Children(func() {
			ui.Spacer(c)
			tvDialogButton(c, p, "tv-near-close", i18n.T("关闭", "Close"), false, shut).AutoFocus()
		})
	})
}

// nearbyLinkAddr is the address a code's link holds, as a person reads it.
func nearbyLinkAddr(link string) string {
	if a, ok := nearby.ParseLink(link); ok {
		return a
	}
	return link
}

// tvNearbyAsk asks about an offer sent here, for a remote: who sends it
// and what it holds, merge or overwrite, take it or not. Back declines.
func (u *UI) tvNearbyAsk(c *ui.Context, p *pal) {
	k := &u.near.ask
	if k.reply == nil {
		return
	}
	answer := func(a nearby.Answer) {
		reply := k.reply
		*k = nearbyAsk{}
		reply <- a
	}
	tvDialog(c, p, "tv-near-ask", func() { answer(nearby.Reject) }, func() {
		ui.Column(c).Gap(4).Children(func() {
			// The address beside the name, which anyone can choose.
			ui.Row(c).Gap(14).AlignItems(ui.Baseline).Children(func() {
				disp(ui.Text(c, k.from.Name), p).FontSize(30).FontWeight(800).TextColor(p.ink).Shrink(1).MinWidth(0).SingleLine().Ellipsis("…")
				ui.Text(c, k.from.Addr).FontSize(tvSmall).FontFeatures("tnum").TextColor(p.mute).NoWrap().Shrink(0)
			})
			sub := i18n.T("想把配置发给你", "wants to send you its configuration")
			if k.via == nearby.ViaQR {
				sub = i18n.T("扫了你的码，想把配置发给你", "scanned your code and wants to send you its configuration")
			}
			ui.Text(c, nearbyKindWord(k.from.Kind)+" · "+sub).FontSize(tvSmall + 1).TextColor(p.ink2)
		})
		// What it holds, as the desktop's dialog lists it.
		ui.Column(c).Children(func() {
			line := func(key, val string) {
				ui.Row(c).Padding(10, 2).Gap(10).BorderWidth(0, 0, 1, 0).BorderColor(p.hair2).Children(func() {
					ui.Text(c, key).FontSize(tvSmall + 1).TextColor(p.mute).Grow(1)
					ui.Text(c, val).FontSize(tvSmall + 1).FontWeight(600).TextColor(p.ink)
				})
			}
			sum := k.sum
			subs := fmt.Sprintf(i18n.T("%d 个", "%d"), len(sum.Providers))
			if sum.New > 0 {
				subs += fmt.Sprintf(i18n.T(" · %d 个你没有", " · %d new to you"), sum.New)
			}
			line(i18n.T("订阅", "Subscriptions"), subs)
			line(i18n.T("规则", "Rules"), fmt.Sprintf(i18n.T("%d 条", "%d"), sum.Rules))
			line(i18n.T("规则集", "Rule sets"), fmt.Sprintf(i18n.T("%d 个", "%d"), sum.RuleSets))
			line(i18n.T("其他设置", "Other settings"), i18n.T("DNS、嗅探、外观等", "DNS, sniffing, looks…"))
		})
		ui.Text(c, i18n.T("你的端口、TUN、局域网共享这些本机设置不会变。", "Your ports, TUN, LAN sharing and the rest of this machine's own settings stay.")).FontSize(tvSmall).TextColor(p.mute)
		ui.Row(c).Gap(14).Children(func() {
			choice := func(m configmerge.Mode, title, desc string) {
				on := k.mode == m
				key := "tv-near-mode:" + string(m)
				b := ui.ButtonBase(c.Key(key)).Column().AlignItems(ui.Start).Gap(4).Grow(1).Basis(0).Padding(14, 18).Radius(p.r(tvCardR)).
					Role(ui.RoleRadio).Checked(on).Label(title).OnClick(func() { k.mode = m })
				if on {
					b.Background(p.card)
				} else {
					b.Border(1, p.hair2)
				}
				tvFocusRoom(b, p)
				b.Children(func() {
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						p.word(c, title).FontSize(tvBody + 1).FontWeight(800).TextColor(p.ink)
						if on {
							ui.Box(c).Size(8, 8).Radius(4).Background(p.accentLine).Shrink(0)
						}
					})
					ui.Text(c, desc).FontSize(tvSmall).TextColor(p.mute)
				})
			}
			choice(configmerge.Compatible, i18n.T("合并", "Merge"), i18n.T("只添加你没有的订阅，你原来的都不动", "Adds only the subscriptions you lack; nothing of yours changes"))
			choice(configmerge.Overwrite, i18n.T("覆盖", "Overwrite"), i18n.T("换成对方的配置，可以在「备份与恢复」撤销", "Takes theirs instead; undo it under Backup & restore"))
		})
		// Down from the choices lands on 接收, the step after choosing. The
		// offer comes unasked, so it opens on 拒绝: a stray OK takes nothing.
		var yes ui.Element
		buttons := ui.Row(c.Key("tv-near-buttons")).Gap(12)
		defer func() { buttons.FocusEntry(yes) }()
		buttons.Children(func() {
			ui.Spacer(c)
			tvDialogButton(c, p, "tv-near-no", i18n.T("拒绝", "Decline"), false, func() { answer(nearby.Reject) }).AutoFocus()
			yes = tvDialogButton(c, p, "tv-near-yes", i18n.T("接收", "Accept"), true, func() {
				if k.mode == configmerge.Overwrite {
					answer(nearby.Overwrite)
				} else {
					answer(nearby.Merge)
				}
			})
		})
	})
}

// tvDialog is a TV's dialog: a card in the middle over the page dimmed,
// which back closes with shut.
func tvDialog(c *ui.Context, p *pal, key string, shut func(), body func()) {
	fade := ui.ElementTransition{Enter: &ui.Motion{}, Exit: &ui.Motion{}, Duration: 160 * time.Millisecond}
	ui.Box(c.Key(key + "-scrim")).Absolute().Fill().Background(ui.RGBA(0, 0, 0, .6)).Modal().Transition(fade).
		AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		escAway(c, shut)
		ui.Column(c.Key(key)).Width(780).Padding(30, 34).Gap(20).Radius(p.r(24)).Background(p.paper).Border(1, p.hair2).
			Transition(ui.ElementTransition{Enter: &ui.Motion{Y: 24, Scale: .96, Opacity: 1}, Animation: &ui.Snappy}).
			Children(body)
	})
}

// tvDialogButton is a dialog's button; main is the one it is for, on the
// theme color.
func tvDialogButton(c *ui.Context, p *pal, key, label string, main bool, do func()) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Row().Height(48).Padding(0, 28).Radius(24).AlignItems(ui.Center).Label(label).OnClick(do)
	col := p.ink
	if main {
		b.Background(p.accent)
		col = p.onAccent
	} else {
		b.Background(p.card)
	}
	tvFocusRoom(b, p)
	b.Children(func() {
		p.word(c, label).FontSize(tvBody - 1).FontWeight(700).TextColor(col).NoWrap()
	})
	return b
}
