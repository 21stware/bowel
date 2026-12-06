package main

// 附近的 Bowel in the windows: the settings page that sends this
// configuration and shows the code a phone scans to send here, and the
// dialog an offer brings up in the main window (app_nearby.go).

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/configmerge"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/nearby"
	"github.com/oboo/moho/internal/qr"
	"github.com/oboo/moho/internal/settings"
)

// nearbyUI is the page's state and the offer waiting here. Main thread.
type nearbyUI struct {
	searched, searching bool
	found               []nearby.Device
	// sending is the Bowel an offer of ours waits on; cancel withdraws it.
	sending *nearby.Device
	cancel  context.CancelFunc
	// The code a phone scans, made again when the link changes.
	qrLink string
	qrBmp  *ui.Bitmap
	ask    nearbyAsk
}

// nearbyAsk is an offer someone sent here, waiting for the person.
type nearbyAsk struct {
	open  bool
	from  nearby.Device
	via   string
	sum   nearby.Summary
	mode  configmerge.Mode
	reply chan nearby.Answer
}

// nearbyUpdate runs fn on the main thread and redraws both windows.
func (u *UI) nearbyUpdate(fn func()) {
	run := func() { fn(); u.settingsRedraw() }
	if u.win != nil {
		u.win.Update(run)
		return
	}
	if u.app == nil { // tests
		run()
		return
	}
	mygo.RunOnMain(run)
}

// nearbySearch asks the network who is there.
func (u *UI) nearbySearch() {
	if u.near.searching || u.app == nil {
		return
	}
	u.near.searched, u.near.searching = true, true
	go func() {
		found := u.app.nearbyBrowse(context.Background(), 2500*time.Millisecond)
		u.nearbyUpdate(func() { u.near.found, u.near.searching = found, false })
	}()
}

// nearbySendTo offers this configuration to d, and says what came of it.
func (u *UI) nearbySendTo(d nearby.Device, via string) {
	if u.near.sending != nil || u.app == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	u.near.sending, u.near.cancel = &d, cancel
	go func() {
		ans, err := u.app.nearbySend(ctx, d.Addr, via)
		cancel()
		u.nearbyUpdate(func() {
			u.near.sending, u.near.cancel = nil, nil
			if msg := nearbyOutcome(d.Name, ans, err); msg != "" {
				u.set.toasts = append(u.set.toasts, msg)
			}
		})
	}()
}

// nearbyOutcome is what the sender is told; "" when they withdrew it.
func nearbyOutcome(name string, ans nearby.Answer, err error) string {
	switch {
	case errors.Is(err, context.Canceled):
		return ""
	case err != nil:
		return err.Error()
	case ans.Taken():
		return fmt.Sprintf(i18n.T("%s 已接收", "%s took it"), name)
	case ans == nearby.Busy:
		return fmt.Sprintf(i18n.T("%s 正在处理别的配置，稍后再发", "%s is answering another offer; send again later"), name)
	case ans == nearby.Expired:
		return fmt.Sprintf(i18n.T("%s 没有回应", "%s didn't answer"), name)
	}
	return fmt.Sprintf(i18n.T("%s 没有接收", "%s turned it down"), name)
}

// nearbySendAddr sends to an address typed: the Bowel there says who it is
// first.
func (u *UI) nearbySendAddr(addr string) {
	addr = strings.TrimSpace(addr)
	if addr == "" || u.near.sending != nil {
		return
	}
	if !strings.Contains(addr, ":") || strings.Count(addr, ":") > 1 && !strings.HasPrefix(addr, "[") {
		addr = nearby.HostPort(addr, nearby.DefaultPort)
	}
	go func() {
		d, err := nearby.Hello(context.Background(), addr)
		u.nearbyUpdate(func() {
			if err != nil {
				u.set.toasts = append(u.set.toasts, err.Error())
				return
			}
			u.nearbySendTo(d, nearby.ViaList)
		})
	}()
}

func nearbyKindWord(kind string) string {
	switch kind {
	case nearby.KindMac:
		return "macOS"
	case nearby.KindWindows:
		return "Windows"
	case nearby.KindLinux:
		return "Linux"
	case nearby.KindIOS:
		return "iOS"
	case nearby.KindAndroid:
		return "Android"
	case nearby.KindTV:
		return "Android TV"
	}
	return "Bowel"
}

// nearbyNetChip is the network, at the page's top right: the Wi-Fi's name,
// or the addresses' range where the system keeps the name.
func (u *UI) nearbyNetChip(c *ui.Context, p *pal) {
	wifi, lan := nearbyNetwork()
	kind, name := "Wi-Fi", wifi
	if wifi == "" {
		kind, name = i18n.T("局域网", "Network"), lan
	}
	if name == "" {
		kind, name = i18n.T("没有连上局域网", "Not on a local network"), ""
	}
	ui.Row(c).Gap(7).Padding(5, 12).Radius(p.r(999)).AlignItems(ui.Center).Background(p.accent.Alpha(.16)).Border(1, p.accent.Alpha(.4)).Children(func() {
		ui.Text(c, kind).FontSize(11).FontWeight(600).TextColor(p.mute).NoWrap()
		if name != "" {
			ui.Text(c, name).FontSize(14).FontWeight(800).TextColor(p.ink).NoWrap()
		}
	})
}

func (u *UI) nearbySection(c *ui.Context, p *pal, s settings.Settings) {
	sectionNote(c, p, i18n.T("把配置发给同一个局域网里的 Bowel，对方确认后接收。", "Send this configuration to a Bowel on the same network; it's taken once they confirm."))
	if !u.near.searched {
		u.nearbySearch()
	}
	if d := u.near.sending; d != nil && !searching() {
		ui.Row(c).Gap(10).Margin(12, 0, 0, 0).Padding(10, 13).Radius(p.r(10)).AlignItems(ui.Center).Background(p.warn.Alpha(.13)).Children(func() {
			shimmer(ui.Text(c, fmt.Sprintf(i18n.T("已发给 %s，等对方确认", "Sent to %s, waiting for them to confirm"), d.Name)), true, p).FontSize(12.5).Grow(1)
			btn(c.Key("nearby-cancel"), p, i18n.T("取消", "Cancel")).OnClick(func() {
				if u.near.cancel != nil {
					u.near.cancel()
				}
			})
		})
	}

	if !searching() {
		ui.Row(c).Padding(20, 0, 2, 0).AlignItems(ui.Center).Children(func() {
			p.word(c, i18n.T("附近的 Bowel", "Nearby Bowels")).FontSize(11.5).FontWeight(700).TextColor(p.faint).Grow(1)
			label := i18n.T("搜索", "Search")
			if u.near.searching {
				label = i18n.T("搜索中…", "Searching…")
			}
			btn(c.Key("nearby-search"), p, label).OnClick(u.nearbySearch)
		})
	}
	for _, d := range u.near.found {
		d := d
		optRow(c, p, d.Name, nearbyKindWord(d.Kind)+" · "+d.Addr, func() {
			b := btn(c.Key("nearby-send-"+d.ID), p, i18n.T("发送配置", "Send configuration"))
			if u.near.sending == nil {
				b.OnClick(func() { u.nearbySendTo(d, nearby.ViaList) })
			}
		})
	}
	if len(u.near.found) == 0 && !u.near.searching && !searching() {
		ui.Text(c, i18n.T("没有找到。对方要开着 Bowel，并连在同一个网络。", "None found. The other device needs Bowel open, on the same network.")).FontSize(12).TextColor(p.mute).Padding(10, 0)
	}
	optRow(c, p, i18n.T("直接输入地址", "Send to an address"), i18n.T("没搜到时，填对方 Bowel 的局域网地址", "When it isn't found: the other Bowel's address on this network"), func() {
		f := u.set.field("nearby-addr")
		ctlField(ui.TextInput(c.Key("nearby-addr"), &f.text).Bind(&f.h).Label(i18n.T("地址", "Address")).Placeholder("192.168.1.x"), p, ctlM).
			Width(150).OnSubmit(func() { u.nearbySendAddr(f.text) })
		button(c.Key("nearby-addr-go"), p, i18n.T("发送", "Send"), ctlPlain, ctlM).OnClick(func() { u.nearbySendAddr(f.text) })
	})

	if !searching() {
		optHeading(c, p, i18n.T("扫码发给我", "Scan to send here"))
		link := nearbyLink()
		if link != u.near.qrLink {
			u.near.qrLink, u.near.qrBmp = link, nil
			if link != "" {
				if code, err := qr.Encode(link); err == nil {
					u.near.qrBmp = ui.NewBitmap(code).Pixelated()
				}
			}
		}
		ui.Row(c).Gap(16).Padding(12, 0).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(p.hair2).Children(func() {
			if u.near.qrBmp != nil {
				ui.Box(c).Size(116, 116).Shrink(0).Radius(p.r(8)).Background(ui.Hex("#ffffff")).Padding(6).Children(func() {
					ui.Image(c, u.near.qrBmp).Fill().Label(i18n.T("二维码", "QR code"))
				})
			}
			ui.Column(c).Gap(3).Grow(1).Basis(0).MinWidth(0).Children(func() {
				ui.Text(c, i18n.T("用装了 Bowel 的手机扫码", "Scan with a phone that has Bowel")).FontSize(13).FontWeight(600).TextColor(p.ink)
				ui.Text(c, phoneSays(i18n.T("相机、微信扫一扫都可以。手机的配置会发到这台电脑，这里确认后才接收。", "The camera or WeChat will do. The phone's configuration comes here, and is taken once you confirm."))).FontSize(11.5).TextColor(p.mute)
			})
		})
	}

	optRow(c, p, phoneSays(i18n.T("这台电脑的名字", "This computer's name")), i18n.T("附近的 Bowel 看到的", "What the Bowels nearby see"), func() {
		name := s.Nearby.Name
		if name == "" {
			name = computerName()
		}
		u.optText(c, p, "nearby-name", i18n.T("名字", "Name"), name, 200, func(v string) {
			if u.app != nil {
				u.do(func() error { return u.app.setNearbyName(v) })
			}
		})
	})
}

// nearbyDialog asks about an offer: who sends it, what it holds, merge or
// overwrite. Closing it turns the offer down.
func (u *UI) nearbyDialog(c *ui.Context, p *pal) {
	k := &u.near.ask
	if k.reply == nil {
		return
	}
	answer := func(a nearby.Answer) {
		reply := k.reply
		*k = nearbyAsk{}
		reply <- a
	}
	if !k.open { // closed by Escape or a click outside
		answer(nearby.Reject)
		return
	}
	ui.Modal(c.Key("nearby-ask"), &k.open, func() {
		ui.Column(c).Gap(10).Width(dialogW(c, 440)).Children(func() {
			// The address beside the name, which anyone can choose.
			ui.Row(c).Gap(8).AlignItems(ui.Baseline).Children(func() {
				ui.Text(c, k.from.Name).FontSize(18).FontWeight(700).TextColor(p.ink).Shrink(1).MinWidth(0).SingleLine().Ellipsis("…")
				ui.Text(c, k.from.Addr).FontSize(11.5).FontFeatures("tnum").TextColor(p.mute).NoWrap().Shrink(0)
			})
			sub := i18n.T("想把配置发给你", "wants to send you its configuration")
			if k.via == nearby.ViaQR {
				sub = i18n.T("扫了你的码，想把配置发给你", "scanned your code and wants to send you its configuration")
			}
			ui.Text(c, nearbyKindWord(k.from.Kind)+" · "+sub).FontSize(12.5).TextColor(p.ink2)
			ui.Column(c).Margin(4, 0, 0, 0).Radius(p.r(10)).Border(1, p.hair).Children(func() {
				line := func(key, val string, good bool) {
					ui.Row(c).Padding(6, 11).Gap(10).BorderWidth(0, 0, 1, 0).BorderColor(p.hair2).Children(func() {
						ui.Text(c, key).FontSize(12).TextColor(p.mute).Grow(1)
						col := p.ink
						if good {
							col = p.good
						}
						ui.Text(c, val).FontSize(12).FontWeight(600).TextColor(col)
					})
				}
				sum := k.sum
				subs := fmt.Sprintf(i18n.T("%d 个", "%d"), len(sum.Providers))
				if sum.New > 0 {
					subs += fmt.Sprintf(i18n.T(" · %d 个你没有", " · %d new to you"), sum.New)
				}
				line(i18n.T("订阅", "Subscriptions"), subs, false)
				line(i18n.T("规则", "Rules"), fmt.Sprintf(i18n.T("%d 条", "%d"), sum.Rules), false)
				line(i18n.T("规则集", "Rule sets"), fmt.Sprintf(i18n.T("%d 个", "%d"), sum.RuleSets), false)
				line(i18n.T("其他设置", "Other settings"), i18n.T("DNS、嗅探、外观等", "DNS, sniffing, looks…"), false)
			})
			ui.Text(c, i18n.T("你的端口、TUN、局域网共享这些本机设置不会变。", "Your ports, TUN, LAN sharing and the rest of this machine's own settings stay.")).FontSize(11.5).TextColor(p.mute)
			ui.Row(c).Gap(8).Margin(4, 0, 0, 0).Children(func() {
				choice := func(m configmerge.Mode, title, desc string) {
					on := k.mode == m
					b := ui.ButtonBase(c.Key("nearby-mode-"+string(m))).Column().AlignItems(ui.Start).Gap(3).Grow(1).Basis(0).Padding(10, 12).Radius(p.r(11)).Border(1, p.hair)
					if on {
						b.Border(1.5, p.ink).Background(p.sheet)
					}
					b.OnClick(func() { k.mode = m }).Children(func() {
						ui.Text(c, title).FontSize(14).FontWeight(800).TextColor(p.ink)
						ui.Text(c, desc).FontSize(11).TextColor(p.mute)
					})
				}
				choice(configmerge.Compatible, i18n.T("合并", "Merge"), i18n.T("只添加你没有的订阅，你原来的都不动", "Adds only the subscriptions you lack; nothing of yours changes"))
				choice(configmerge.Overwrite, i18n.T("覆盖", "Overwrite"), i18n.T("换成对方的配置，可以在「备份与恢复」撤销", "Takes theirs instead; undo it under Backup & restore"))
			})
			ui.Row(c).Gap(8).Margin(6, 0, 0, 0).Justify(ui.End).Children(func() {
				btn(c.Key("nearby-no"), p, i18n.T("拒绝", "Decline")).OnClick(func() { answer(nearby.Reject) })
				pill(c.Key("nearby-yes"), p, i18n.T("接收", "Accept"), true).OnClick(func() {
					if k.mode == configmerge.Overwrite {
						answer(nearby.Overwrite)
					} else {
						answer(nearby.Merge)
					}
				})
			})
		})
	})
}
