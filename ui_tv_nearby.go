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

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/configmerge"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/nearby"
	"github.com/oboo/moho/internal/qr"
)

// tvNearby is 设置's part for 附近的 Bowel.
func (u *UI) tvNearby(p *pal) {
	n := &u.near
	if !n.searched {
		u.nearbySearch()
	}
	tvSection(p, i18n.T("附近的 Bowel", "Nearby Bowels"))
	// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(i18n.T("把这台电视的配置发给同一个网络里的 Bowel，对方确认后接收。", "Send this TV's configuration to a Bowel on the same network; it's taken once they confirm.")).
		Style(style.FontSize(tvSmall), style.TextColor(p.mute), style.Margin(0, 0, 12, 4))
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, d := range n.found {
		d := d
		key := "tv-near:" + d.ID
		waiting := n.sending != nil && n.sending.ID == d.ID
		label := d.Name + " · " + i18n.T("发送配置", "Send configuration")
		if waiting {
			label = d.Name + " · " + i18n.T("取消发送", "Cancel")
		}
		b := u.tvRow(key, p, label)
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
			ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				p.word(d.Name).Style(style.FontSize(tvBody+1), style.FontWeight(700), style.TextColor(p.ink), style.SingleLine(true), style.Ellipsis("…"))
				sub := nearbyKindWord(d.Kind) + " · " + d.Addr
				if waiting {
					sub = i18n.T("已发送，等对方确认 · 按确定取消", "Sent, waiting for them to confirm · OK cancels")
				}
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				shimmer(ui.Text(sub).Style(style.FontSize(tvSmall), style.TextColor(p.mute), style.SingleLine(true), style.Ellipsis("…")), waiting, p)
			})
			word, col := i18n.T("发送", "Send"), p.ink2
			if n.sending != nil && !waiting {
				col = p.faint
			}
			if waiting {
				word = i18n.T("取消", "Cancel")
			}
			// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(word).Style(style.FontSize(tvSmall+1), style.FontWeight(600), style.TextColor(col), style.NoWrap(true), style.NoShrink(true))
		})
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(n.found) == 0 {
		say := i18n.T("没有找到。对方要开着 Bowel，并连在同一个网络。", "None found. The other device needs Bowel open, on the same network.")
		if n.searching {
			say = i18n.T("正在搜索…", "Searching…")
		}
		tvLine(p).Style(style.Margin(0, 0, 10, 0)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			shimmer(ui.Text(say).Style(style.FontSize(tvSmall+1), style.TextColor(p.mute)), n.searching, p)
		})
	}
	again := i18n.T("重新搜索", "Search again")
	if n.searching {
		again = i18n.T("搜索中…", "Searching…")
	}
	b := u.tvRow("tv-near-search", p, again).OnClick(u.nearbySearch)
	b.Children(func() {
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			shimmer(p.word(again).Style(style.FontSize(tvBody+1), style.FontWeight(700), style.TextColor(p.ink)), n.searching, p)
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("没找到时，在全部设置 › 附近的 Bowel 里可以直接填对方的地址", "Not listed? All settings › Nearby takes its address")).Style(style.FontSize(tvSmall), style.TextColor(p.mute), style.SingleLine(true), style.Ellipsis("…"))
		})
	})
	b = u.tvRow("tv-near-code", p, i18n.T("扫码发给这台电视", "Scan to send to this TV")).OnClick(func() {
		s := u.tvs()
		s.nearCode, s.nearFrom = true, "tv-near-code"
	})
	b.Children(func() {
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			p.word(i18n.T("扫码发给这台电视", "Scan to send to this TV")).Style(style.FontSize(tvBody+1), style.FontWeight(700), style.TextColor(p.ink))
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("用装了 Bowel 的手机扫码，手机的配置会发到这里", "A phone with Bowel scans it, and sends its configuration here")).Style(style.FontSize(tvSmall), style.TextColor(p.mute), style.SingleLine(true), style.Ellipsis("…"))
		})
		// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(i18n.T("打开", "Open")).Style(style.FontSize(tvSmall+1), style.FontWeight(600), style.TextColor(p.ink2), style.NoWrap(true), style.NoShrink(true))
	})
	tvLine(p).Style(style.Margin(0, 0, 10, 0)).Children(func() {
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(i18n.T("这台电视的名字", "This TV's name")).Style(style.FontSize(tvSmall+1), style.TextColor(p.mute), style.Grow(1))
		name := u.shownSettings().Nearby.Name
		if name == "" {
			name = computerName()
		}
		// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(name).Style(style.FontSize(tvSmall+1), style.FontWeight(600), style.TextColor(p.ink), style.NoWrap(true))
	})
}

// tvNearbyCode is the code a phone scans to send here, over the page.
func (u *UI) tvNearbyCode(p *pal) {
	s := u.tvs()
	if !s.nearCode {
		return
	}
	shut := func() { s.nearCode, s.refocus = false, s.nearFrom }
	n := &u.near
	link := nearbyLink()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if link != n.qrLink {
		n.qrLink, n.qrBmp = link, nil
		if link != "" {
			if code, err := qr.Encode(link); err == nil {
				n.qrBmp = ui.NewBitmap(code).Pixelated()
			}
		}
	}
	tvDialog(p, "tv-near-code-box", shut, func() {
		ui.Row().Style(style.Gap(30), style.Align(style.Center)).Children(func() {
			// Black on white in either skin, as scanners expect.
			// TODO(mygo 1.0): .Radius(p.r(16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Size(260, 260).Style(style.NoShrink(true), style.Padding(12), style.Radius(p.r(16)), style.Background(style.Hex("#ffffff"))).Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if n.qrBmp != nil {
					ui.Image(n.qrBmp).Style(style.Width(style.Fill), style.Height(style.Fill)).Label(i18n.T("二维码", "QR code"))
				}
			})
			ui.Column().Style(style.Gap(12), style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				disp(ui.Text(i18n.T("扫码发给这台电视", "Scan to send to this TV")), p).Style(style.FontSize(30), style.FontWeight(800), style.TextColor(p.ink))
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(i18n.T("用装了 Bowel 的手机扫码，相机、微信扫一扫都可以。手机的配置会发到这台电视，这里确认后才接收。", "Scan with a phone that has Bowel: the camera or WeChat will do. The phone's configuration comes to this TV, and is taken once you confirm here.")).
					Style(style.FontSize(tvSmall), style.LineHeight(1.45), style.TextColor(p.mute))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if link == "" {
					// TODO(mygo 1.0): .TextColor(p.signal) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(i18n.T("没有连上局域网", "Not on a local network")).Style(style.FontSize(tvSmall+1), style.FontWeight(600), style.TextColor(p.signal))
				} else {
					// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(p.r(10)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(p.card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(nearbyLinkAddr(link)).Style(style.FontSize(tvBody+2), style.FontWeight(700), style.FontFeatures("tnum"), style.TextColor(p.ink), style.Padding(8, 12), style.Radius(p.r(10)), style.Background(p.card))
				}
			})
		})
		ui.Row().Style(style.Gap(12)).Children(func() {
			ui.Spacer()
			tvDialogButton(p, "tv-near-close", i18n.T("关闭", "Close"), false, shut).AutoFocus()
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
func (u *UI) tvNearbyAsk(p *pal) {
	k := &u.near.ask
	if k.reply == nil {
		return
	}
	answer := func(a nearby.Answer) {
		reply := k.reply
		*k = nearbyAsk{}
		reply <- a
	}
	tvDialog(p, "tv-near-ask", func() { answer(nearby.Reject) }, func() {
		ui.Column().Style(style.Gap(4)).Children(func() {
			// The address beside the name, which anyone can choose.
			ui.Row().Style(style.Gap(14), style.Align(style.Baseline)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				disp(ui.Text(k.from.Name), p).Style(style.FontSize(30), style.FontWeight(800), style.TextColor(p.ink), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(k.from.Addr).Style(style.FontSize(tvSmall), style.FontFeatures("tnum"), style.TextColor(p.mute), style.NoWrap(true), style.NoShrink(true))
			})
			sub := i18n.T("想把配置发给你", "wants to send you its configuration")
			if k.via == nearby.ViaQR {
				sub = i18n.T("扫了你的码，想把配置发给你", "scanned your code and wants to send you its configuration")
			}
			// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(nearbyKindWord(k.from.Kind)+" · "+sub).Style(style.FontSize(tvSmall+1), style.TextColor(p.ink2))
		})
		// What it holds, as the desktop's dialog lists it.
		ui.Column().Children(func() {
			line := func(key, val string) {
				// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Padding(10, 2), style.Gap(10), style.BorderColor(p.hair2), style.BorderWidth(0, 0, 1, 0)).Children(func() {
					// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(key).Style(style.FontSize(tvSmall+1), style.TextColor(p.mute), style.Grow(1))
					// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(val).Style(style.FontSize(tvSmall+1), style.FontWeight(600), style.TextColor(p.ink))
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
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(i18n.T("你的端口、TUN、局域网共享这些本机设置不会变。", "Your ports, TUN, LAN sharing and the rest of this machine's own settings stay.")).Style(style.FontSize(tvSmall), style.TextColor(p.mute))
		ui.Row().Style(style.Gap(14)).Children(func() {
			choice := func(m configmerge.Mode, title, desc string) {
				on := k.mode == m
				key := "tv-near-mode:" + string(m)
				// TODO(mygo 1.0): .Radius(p.r(tvCardR)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				b := ui.ButtonBase().Key(key).Style(style.Direction(style.Vertical), style.Align(style.Start), style.Gap(4), style.Grow(1), style.Basis(0), style.Padding(14, 18), style.Radius(p.r(tvCardR))).
					Role(ui.RoleRadio).Checked(on).Label(title).OnClick(func() { k.mode = m })
				if on {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					b.Background(p.card)
				} else {
					// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
					b.Border(1, p.hair2)
				}
				tvFocusRoom(b, p)
				b.Children(func() {
					ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
						// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						p.word(title).Style(style.FontSize(tvBody+1), style.FontWeight(800), style.TextColor(p.ink))
						if on {
							// TODO(mygo 1.0): .Background(p.accentLine) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Size(8, 8).Style(style.Radius(4), style.Background(p.accentLine), style.NoShrink(true))
						}
					})
					// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(desc).Style(style.FontSize(tvSmall), style.TextColor(p.mute))
				})
			}
			choice(configmerge.Compatible, i18n.T("合并", "Merge"), i18n.T("只添加你没有的订阅，你原来的都不动", "Adds only the subscriptions you lack; nothing of yours changes"))
			choice(configmerge.Overwrite, i18n.T("覆盖", "Overwrite"), i18n.T("换成对方的配置，可以在「备份与恢复」撤销", "Takes theirs instead; undo it under Backup & restore"))
		})
		// Down from the choices lands on 接收, the step after choosing. The
		// offer comes unasked, so it opens on 拒绝: a stray OK takes nothing.
		var yes ui.Element
		buttons := ui.Row().Key("tv-near-buttons").Style(style.Gap(12))
		defer func() {
			// TODO(mygo 1.0): .FocusEntry is not in 1.0: see docs/ui/migration.md
			buttons.FocusEntry(yes)
		}()
		buttons.Children(func() {
			ui.Spacer()
			tvDialogButton(p, "tv-near-no", i18n.T("拒绝", "Decline"), false, func() { answer(nearby.Reject) }).AutoFocus()
			yes = tvDialogButton(p, "tv-near-yes", i18n.T("接收", "Accept"), true, func() {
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
func tvDialog(p *pal, key string, shut func(), body func()) {
	// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	fade := ui.ElementTransition{Enter: &ui.Motion{}, Exit: &ui.Motion{}, Duration: 160 * time.Millisecond}
	// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
	ui.Box().Key(key+"-scrim").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGBA(0, 0, 0, .6)), style.Align(style.Center), style.Justify(style.Center)).Modal().Transition(fade).
		Children(func() {
			escAway(shut)
			// TODO(mygo 1.0): .Radius(p.r(24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(p.paper) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Key(key).Style(style.Width(780), style.Padding(30, 34), style.Gap(20), style.Radius(p.r(24)), style.Background(p.paper), style.BorderWidth(1), style.BorderColor(p.hair2)).
				Transition(ui.ElementTransition{Enter: &ui.Motion{Y: 24, Scale: .96, Opacity: 1}, Animation: &ui.Snappy}).
				Children(body)
		})
}

// tvDialogButton is a dialog's button; main is the one it is for, on the
// theme color.
func tvDialogButton(p *pal, key, label string, main bool, do func()) ui.Element {
	b := ui.ButtonBase().Key(key).Style(style.Direction(style.Horizontal), style.Height(48), style.Padding(0, 28), style.Radius(24), style.Align(style.Center)).Label(label).OnClick(do)
	col := p.ink
	if main {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(p.accent)
		col = p.onAccent
	} else {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(p.card)
	}
	tvFocusRoom(b, p)
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		p.word(label).Style(style.FontSize(tvBody-1), style.FontWeight(700), style.TextColor(col), style.NoWrap(true))
	})
	return b
}
