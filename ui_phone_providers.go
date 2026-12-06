package main

// 手机上的提供商：tab 里是来源的列表（一行一个，点进详情），底部是导入
// 栏（粘贴的输入框、扫码、＋更多添加方式）；详情是推进来的一页
// （/providers/{id}），更新、测速、启用在上面，其余操作收进「更多」的
// 操作菜单；节点表换成一行一个节点的列表。桌面宽度下不画这里的东西。
// 设计稿：prototype/mobile-v2.html 的 provider()。

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

func init() {
	phonePage("/providers/{id}", func(u *UI, c *ui.Context, p *pal, r *ui.Route) {
		u.provPhoneDetail(c, p, r, r.Param("id"))
	})
}

// provPhoneList 是提供商 tab：标题、全部更新、来源列表，底部导入栏。
func (u *UI) provPhoneList(c *ui.Context, p *pal) {
	main, local, off := u.provListed()
	ui.Column(c).Fill().Children(func() {
		ui.Row(c).Shrink(0).AlignItems(ui.Center).Padding(0, phoneX, 0, 0).Children(func() {
			phoneTitle(c, p, i18n.T("提供商", "Providers")).Grow(1)
			u.provPhoneUpdateAll(c, p)
		})
		ui.Scroll(c.Key("phone-provs")).Grow(1).Basis(0).MinHeight(0).Padding(0, 0, space4, 0).Children(func() {
			if len(u.snap.Providers) == 0 {
				ui.Column(c).Padding(0, phoneX).Children(func() { u.provEmpty(c, p) })
				return
			}
			list := func(pvs []ProviderView) {
				for i, pv := range pvs {
					if i > 0 {
						phoneRule(c, p)
					}
					u.provPhoneItem(c, p, pv)
				}
			}
			// With other sections under it, the first has its title too.
			if len(main) > 0 && len(local)+len(off) > 0 {
				word := i18n.T("订阅", "Subscriptions")
				if slices.ContainsFunc(main, func(pv ProviderView) bool { return pv.Kind != "subscription" }) {
					word = i18n.T("订阅和配置文件", "Subscriptions and files")
				}
				phoneSec(c, p, word).Padding(space2, phoneX, 4, phoneX)
			}
			list(main)
			if len(local) > 0 {
				phoneSec(c, p, i18n.T("本地节点", "Local nodes"))
				list(local)
			}
			if len(off) > 0 {
				phoneSec(c, p, i18n.T("已停用", "Disabled"))
				list(off)
			}
			if len(u.snap.Providers) > 1 {
				ui.Text(c, i18n.T("节点按这里的顺序排列；在来源的「更多」里上移、下移。", "Nodes are listed in this order; move a source up or down under its More.")).
					FontSize(13).TextColor(p.mute).Padding(space4, phoneX, 0, phoneX)
			}
		})
		u.provPhoneDock(c, p)
	})
}

// provPhoneUpdateAll 是标题右边的「全部更新」，有订阅时才有。
func (u *UI) provPhoneUpdateAll(c *ui.Context, p *pal) {
	subs := 0
	for _, pv := range u.snap.Providers {
		if pv.Kind == "subscription" && pv.Enabled {
			subs++
		}
	}
	if subs == 0 {
		return
	}
	busy := u.pending("providers")
	label := i18n.T("全部更新", "Update all")
	if busy {
		label = i18n.T("正在更新…", "Updating…")
	}
	b := ui.ButtonBase(c.Key("update-all")).Row().Gap(6).Height(phoneTap).Padding(0, 12).AlignItems(ui.Center).Radius(p.r(12)).Label(i18n.T("全部更新", "Update all"))
	if b.Pressed() {
		b.Background(p.hair2)
	}
	b.OnClick(func() {
		if u.app != nil && !busy {
			u.do(func() error { return u.app.updateAll(bg()) })
		}
	}).Children(func() {
		ui.Icon(c, refreshIcon).Size(16, 16).Shrink(0).TextColor(p.ink2)
		shimmer(p.word(c, label).FontSize(15).FontWeight(600).TextColor(p.ink2).NoWrap(), busy, p)
	})
}

// provPhoneItem 是列表里的一个来源：灯、名字、还剩多少，节点数和 ›；
// 有流量额度时下面一条用量，再下面一行小字。点了推进它的详情。
func (u *UI) provPhoneItem(c *ui.Context, p *pal, pv ProviderView) {
	pr := &u.prov
	busy := u.provBusy(pv)
	nodes := u.provNodesOf(pv.ID)
	counts := provCounts(nodes, pr.tid, nil)
	id := pv.ID
	b := phoneRow(c.Key(pv.ID), p).FillWidth().Column().AlignItems(ui.Stretch).Gap(6).Padding(12, phoneX).Label(pv.Name)
	b.OnClick(func() {
		u.provSelect(id)
		u.phonePush("/providers/" + id)
	}).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(8, 8).Radius(p.r(4)).Background(u.provDot(p, pv, counts)).Shrink(0)
			name := p.word(c, pv.Name).FontSize(16).FontWeight(600).TextColor(p.ink).SingleLine().Ellipsis("…").Grow(1).Basis(0).MinWidth(0)
			if !pv.Enabled {
				name.TextColor(p.mute)
			}
			shimmer(name, busy, p)
			total := counts.total()
			word := fmt.Sprintf("%d/%d", counts.good+counts.slow, total)
			switch {
			case !pv.Enabled:
				word = nodesCount(max(pv.Nodes, len(nodes)))
			case total == 0:
				word = nodesCount(pv.Nodes)
			case counts.untested == total:
				word = nodesCount(total)
			}
			cellNum(c, word, 14, p.mute).Shrink(0)
			phoneChevron(c, p.faint, false)
		})
		if us := pv.Usage; us != nil && us.Total > 0 {
			frac := float32(us.Upload+us.Download) / float32(us.Total)
			frac = min(1, max(0, frac))
			col := p.ink2
			if frac > .9 {
				col = p.warn
			}
			ui.Box(c).Height(4).Radius(p.r(2)).Background(p.paper2).Margin(0, 0, 0, 18).Children(func() {
				ui.Box(c).Absolute().Left(0).Top(0).Bottom(0).WidthPercent(frac * 100).Radius(p.r(2)).Background(col)
			})
		}
		ui.Row(c).Gap(6).AlignItems(ui.Center).Padding(0, 0, 0, 18).MinWidth(0).Children(func() {
			left, col := provLeft(p, pv)
			line := provKindWord(pv.Kind)
			if pv.Kind == "subscription" {
				line += " · " + i18n.T("自动更新：", "Auto-update: ") + provAutoWord(pv.AutoUpdate)
			}
			ui.Text(c, line).FontSize(13).TextColor(p.mute).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0)
			if left != "" {
				ui.Spacer(c)
				cellNum(c, left, 13, col).Shrink(0)
			}
		})
	})
}

// provPhoneDock 是底部的导入栏：粘贴订阅或节点链接的输入框，有字时是
// 「添加」，没字时是扫码；＋ 是其余的添加方式。
func (u *UI) provPhoneDock(c *ui.Context, p *pal) {
	pr := &u.prov
	more := phoneSheetOpen("prov-add")
	scan := phoneSheetOpen("prov-scan")
	typed := strings.TrimSpace(pr.input) != ""
	ui.Column(c.Key("dock")).Shrink(0).Background(p.paper).BorderWidth(1, 0, 0, 0).BorderColor(p.hair2).Padding(space2, phoneX, space2, phoneX).Gap(space2).Children(func() {
		if typed {
			u.provDetectLine(c, p)
		}
		ui.Row(c).Gap(space2).AlignItems(ui.End).Children(func() {
			ui.Box(c.Key("field")).Grow(1).Basis(0).MinWidth(0).Children(func() {
				in := u.provField(c, p, u.provAdd).Lines(1, 4).FillWidth().MinHeight(phoneTap).Padding(11, 12).Radius(p.r(12)).
					Background(p.card).Border(1, p.hair).FontSize(15).
					Placeholder(i18n.T("粘贴订阅或节点链接", "Paste a link")) // the longer English wrapped in the one line
				if in.Focused() {
					in.BorderColor(p.ink)
				}
			})
			if typed || u.pending("add") {
				adding := u.pending("add")
				label := i18n.T("添加", "Add")
				if adding {
					label = i18n.T("添加中…", "Adding…")
				}
				phoneBtn(c.Key("add-btn"), p, label, true).OnClick(func() {
					if !adding {
						u.provAdd(pr.input)
					}
				})
			} else {
				u.provPhoneIcon(c, p, "scan", scanIcon, i18n.T("扫码", "Scan QR")).OnClick(func() { *scan = true })
			}
			u.provPhoneIcon(c, p, "more", nil, i18n.T("更多添加方式", "More ways to add")).OnClick(func() { *more = true })
		})
	})
	paste := phoneAction{label: i18n.T("从剪贴板粘贴", "Paste from the clipboard"), sub: i18n.T("订阅链接、节点链接或 Clash 配置", "A subscription link, node links or a Clash config"), run: func() {
		if s := strings.TrimSpace(c.ReadClipboard()); s != "" {
			pr.input, pr.focus = s, true
		} else {
			u.toast(i18n.T("剪贴板里没有文字", "There is no text on the clipboard"))
		}
	}}
	phoneActions(c, p, scan, i18n.T("扫码添加", "Add by QR code"), "", u.provPhoneScanActs())
	acts := []phoneAction{paste}
	acts = append(acts, u.tvPhoneAction()...) // 从手机发送链接 (ui_tv.go)
	acts = append(acts, u.provPhoneScanActs()...)
	acts = append(acts,
		phoneAction{label: i18n.T("选择文件…", "Choose file…"), sub: i18n.T("上传 Clash 配置或节点文件", "Upload a Clash config or a file of nodes"), run: func() { u.provPickFile(u.toast) }},
		phoneAction{label: i18n.T("创建复合节点…", "Create composite node…"), sub: i18n.T("先经过一个节点（入口），再从另一个节点（落地）出去", "Go through one node (the entry), then out by another (the landing)"), run: func() { u.provChainOpen(nil) }},
	)
	phoneActions(c, p, more, i18n.T("添加提供商", "Add provider"), "", acts)
}

// provPhoneScanActs 是读二维码的几种方式，桌面「扫码」菜单里的那些。
func (u *UI) provPhoneScanActs() []phoneAction {
	acts := []phoneAction{
		{label: i18n.T("用摄像头扫描", "Scan with the camera"), sub: i18n.T("对准手机或纸上的二维码", "Hold up a code on a phone or paper"), run: u.provCameraOpen},
	}
	if !onAndroid { // a phone has no other displays to read
		acts = append(acts, phoneAction{label: i18n.T("扫描屏幕上的二维码", "Scan the screen"), run: func() {
			if u.app != nil {
				u.provQRScreen()
			}
		}})
	}
	acts = append(acts,
		phoneAction{label: i18n.T("从图片读取…", "From a picture…"), run: func() {
			if u.app != nil {
				u.provQR(u.app.qrImageFile)
			}
		}},
		phoneAction{label: i18n.T("从剪贴板里的图片读取", "From a picture on the clipboard"), run: func() {
			if u.app == nil {
				return
			}
			u.provQR(func(context.Context) (string, error) {
				s, ok, err := u.app.qrClipboard()
				if !ok && err == nil {
					err = errors.New(i18n.T("剪贴板里没有图片", "There is no picture on the clipboard"))
				}
				return s, err
			})
		}},
	)
	return acts
}

// provPhoneIcon 是导入栏里 44×44 的图标按钮；icon 为 nil 时画一个 ＋。
func (u *UI) provPhoneIcon(c *ui.Context, p *pal, key string, icon *ui.SVG, label string) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Size(phoneTap, phoneTap).Shrink(0).Justify(ui.Center).AlignItems(ui.Center).Radius(p.r(12)).
		Border(1, p.hair).Background(p.card).Label(label)
	if b.Pressed() {
		b.Background(p.hair2)
	}
	return b.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(20, 20).TextColor(p.ink2)
			return
		}
		ui.Text(c, "＋").FontSize(20).TextColor(p.ink2)
	})
}

// ---- 详情 ----

// provPhoneDetail 是推进来的来源详情：名字和用量，更新 / 测速 / 启用，
// 说明，再是节点列表；其余操作在「更多」里。
func (u *UI) provPhoneDetail(c *ui.Context, p *pal, r *ui.Route, id string) {
	pr := &u.prov
	// The dialogs this page opens (分享, 删除, 链, …) show over it: drawn
	// on the list's page under it, this page would cover them.
	if u.phoneShown(r) {
		defer u.provDialogs(c, p)
	}
	pv := u.providerView(id)
	if pv.ID == "" {
		r.Title(i18n.T("提供商", "Provider"))
		ui.Text(c, i18n.T("这个来源已经删除。", "This source is gone.")).FontSize(15).TextColor(p.mute).Padding(space4, phoneX)
		return
	}
	r.Title(pv.Name)
	if u.phoneShown(r) && pr.open != id {
		u.provSelect(id)
	}
	busy := u.provBusy(pv)
	nodes := u.provNodesOf(pv.ID)
	more := phoneSheetOpen("prov-more:" + id)
	list := ui.Scroll(c.Key("prov:" + id)).Grow(1).Basis(0).MinHeight(0)
	pr.view = list.Bounds()
	list.Children(func() {
		ui.Column(c).Gap(space2).Padding(space1, phoneX, space3, phoneX).Children(func() {
			if pr.renaming == id {
				in := ui.TextInput(c.Key("rename"), &pr.newName).FillWidth().MinHeight(phoneTap).Padding(10, 12).Radius(p.r(10)).Background(p.card).
					Border(1, p.ink).FontSize(20).FontWeight(700).Label(i18n.T("名称", "Name")).AutoFocus()
				if in.Submitted() || in.FocusLeft() && pr.renaming == id {
					u.provRename(id, pr.newName)
				}
				ui.Row(c).Gap(space2).Children(func() {
					ui.Spacer(c)
					phoneBtn(c.Key("rename-cancel"), p, i18n.T("取消", "Cancel"), false).OnClick(func() { pr.renaming = "" })
					phoneBtn(c.Key("rename-save"), p, i18n.T("保存", "Save"), true).OnClick(func() { u.provRename(id, pr.newName) })
				})
			} // else the page's head says the name: it isn't said twice
			ui.Row(c).Wrap().GapX(space3).GapY(space2).AlignItems(ui.Center).Children(func() {
				u.provGauge(c, p, pv)
				u.provPhoneMeta(c, p, pv, busy)
			})
			ui.Row(c).Wrap().Gap(space2).AlignItems(ui.Center).Margin(space1, 0, 0, 0).Children(func() {
				if pv.Enabled {
					switch pv.Kind {
					case "subscription":
						provPhoneBtn(c.Key("update"), p, i18n.T("更新", "Update"), false).OnClick(func() {
							if u.app != nil && !busy {
								u.do(func() error { return u.app.updateProvider(bg(), id) })
							}
						})
					case "file":
						provPhoneBtn(c.Key("reload"), p, i18n.T("重新读取", "Reload"), false).OnClick(func() {
							if u.app != nil && !busy {
								u.do(func() error { return u.app.reloadProvider(bg(), id) })
							}
						})
					}
				}
				if pv.Enabled && pv.Nodes > 0 {
					u.provPhoneTest(c, p, pv)
				}
				if pv.Chain != nil {
					provPhoneBtn(c.Key("chain-edit"), p, i18n.T("修改入口和落地", "Change entry and landing"), false).OnClick(func() { u.provChainOpen(&pv) })
				}
				provPhoneBtn(c.Key("more"), p, i18n.T("更多", "More"), true).OnClick(func() { *more = true })
				ui.Spacer(c)
				u.provPhoneEnabled(c, p, pv)
			})
			u.provLines(c, p, pv, nodes)
		})
		// The nodes on the card, under a line, as the desktop's table.
		_, sh := c.Size()
		ui.Column(c.Key("body")).MinHeight(sh/2).Margin(space2, 0, 0, 0).Background(p.card).BorderWidth(1, 0, 0, 0).BorderColor(p.hair).Children(func() {
			u.provPhoneNodes(c, p, pv, nodes)
		})
	})
	u.provPhoneMore(c, p, pv, more)
}

// provPhoneMeta 是更新于几时，和订阅的自动更新间隔（面板里选）。
func (u *UI) provPhoneMeta(c *ui.Context, p *pal, pv ProviderView, busy bool) {
	var meta string
	switch {
	case busy:
		meta = i18n.T("正在更新…", "Updating…")
	case pv.Kind == "subscription" || !pv.UpdatedAt.IsZero():
		meta = i18n.T("更新于 ", "Updated ") + ago(pv.UpdatedAt)
	}
	if us := pv.Usage; us == nil || us.Total <= 0 && us.Expire <= 0 {
		if meta != "" {
			meta += " · "
		}
		meta += i18n.T("不限流量 · 不过期", "Unlimited · never expires")
	}
	if meta != "" {
		shimmer(ui.Text(c, meta).FontSize(13).TextColor(p.mute).NoWrap(), busy, p)
	}
	if pv.Kind != "subscription" {
		return
	}
	hours := provAutoHours
	if !slices.Contains(hours, max(0, pv.AutoUpdate)) {
		hours = append(slices.Clone(hours), pv.AutoUpdate)
	}
	labels := make([]string, len(hours))
	for i, h := range hours {
		labels[i] = provAutoWord(h)
	}
	id := pv.ID
	provPhonePill(c, p, "auto:"+id, i18n.T("自动更新", "Auto-update"), labels, max(0, slices.Index(hours, pv.AutoUpdate)), nil, func(i int) {
		h := hours[i]
		if u.app != nil {
			u.do(func() error { return u.app.setAutoUpdate(id, h) })
		}
	})
}

// provPhoneTest 是测速：正在测时是「停止」；否则点了从面板里选测哪个
// 路由的目标（桌面测速菜单里的那些）。
func (u *UI) provPhoneTest(c *ui.Context, p *pal, pv ProviderView) {
	pr := &u.prov
	id := pv.ID
	if u.pending("test-provider:" + id) {
		provPhoneBtn(c.Key("test"), p, i18n.T("停止测速", "Stop test"), false).OnClick(func() {
			if u.app != nil {
				go u.app.stopProviderTest(id)
			}
		})
		return
	}
	open := phoneSheetOpen("prov-test:" + id)
	provPhoneBtn(c.Key("test"), p, i18n.T("测速", "Test"), true).OnClick(func() { *open = true })
	cur := pr.tid
	if cur == "" {
		cur = "default"
	}
	var opts []phoneOpt
	for _, t := range u.provTargets() {
		opts = append(opts, phoneOpt{ID: t.route, Label: t.verb, Sub: t.host})
	}
	n := fmt.Sprintf(i18n.T("测 %d 个节点", "Tests %d nodes"), pv.Nodes)
	if h := len(pv.Hidden); h > 0 {
		n += fmt.Sprintf(i18n.T("，不使用的 %d 个不测", "; the %d not in use are skipped"), h)
	}
	phoneSheet(c, p, open, i18n.T("测速", "Test"), n, func() {
		for i, o := range opts {
			if i > 0 {
				phoneRule(c, p)
			}
			route := o.ID
			phoneRow(c.Key("t:"+route), p).FillWidth().Label(o.Label).OnClick(func() {
				*open = false
				pr.tid = route
				if route == "default" {
					pr.tid = ""
				}
				if u.app != nil {
					u.do(func() error { return u.app.testProviderOn(bg(), id, route) })
				}
			}).Children(func() {
				ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, o.Label).FontSize(15).FontWeight(500).TextColor(p.ink)
					ui.Text(c, o.Sub).FontSize(13).TextColor(p.mute).SingleLine().Ellipsis("…")
				})
				mark := ""
				if route == cur {
					mark = "✓"
				}
				ui.Text(c, mark).FontSize(16).FontWeight(700).TextColor(p.accentLine).Width(18).Shrink(0)
			})
		}
	})
}

// provPhoneMore 是详情的「更多」：重命名、上移下移、用不用它的配置、
// 分享、删除，桌面「更多」菜单和拖动排序的那些。
func (u *UI) provPhoneMore(c *ui.Context, p *pal, pv ProviderView, open *bool) {
	pr := &u.prov
	id := pv.ID
	r := pv.Routing
	acts := []phoneAction{{label: i18n.T("重命名", "Rename"), run: func() { pr.renaming, pr.newName = id, pv.Name }}}
	list := u.snap.Providers
	at := slices.IndexFunc(list, func(o ProviderView) bool { return o.ID == id })
	if len(list) > 1 && at >= 0 {
		acts = append(acts,
			phoneAction{label: i18n.T("上移", "Move up"), sub: i18n.T("节点按来源的顺序排列", "Nodes are listed in the sources' order"), off: at == 0, run: func() {
				if at > 0 {
					u.moveProvider(id, list[at-1].ID)
				}
			}},
			phoneAction{label: i18n.T("下移", "Move down"), off: at == len(list)-1, run: func() {
				if at < len(list)-1 {
					u.moveProvider(id, list[at+1].ID)
				}
			}},
		)
	}
	if r.Problem == "" && r.Groups > 0 && pv.Enabled {
		mark := func(on bool) string {
			if on {
				return "✓ "
			}
			return ""
		}
		acts = append(acts,
			phoneAction{label: mark(!r.InUse) + i18n.T("仅使用节点", "Use its nodes only"), run: func() {
				if r.InUse {
					u.useRouting("")
				}
			}},
			phoneAction{label: mark(r.InUse) + i18n.T("使用其提供配置", "Use its config"), sub: fmt.Sprintf(i18n.T("%d 个路由组、%d 条规则", "%d route groups, %d rules"), r.Groups, r.Rules), run: func() {
				if r.InUse {
					return
				}
				if len(u.shownSettings().Rules)+len(u.snap.RuleSets) > 0 {
					pr.useID, pr.useOpen = id, true
				} else {
					pr.offer = ""
					u.useRouting(id)
				}
			}},
		)
	}
	if pv.Kind == "subscription" || pv.Kind == "link" {
		acts = append(acts, phoneAction{label: i18n.T("分享", "Share"), sub: i18n.T("二维码和链接", "QR code and link"), run: func() { u.provShareOpen(id) }})
	}
	acts = append(acts, phoneAction{label: i18n.T("删除", "Delete"), danger: true, run: func() { pr.delID, pr.delOpen = id, true }})
	sub := ""
	if pv.Source != "" {
		sub = provKindWord(pv.Kind) + " · " + phoneTrim(pv.Source)
	}
	phoneActions(c, p, open, pv.Name, sub, acts)
}

// ---- 节点 ----

// provPhoneNodes 是节点列表：筛选（关键字、状态、地区、分组、排序）在
// 上面，一行一个节点：勾（用不用）、旗、名字和位置·协议、延迟。
func (u *UI) provPhoneNodes(c *ui.Context, p *pal, pv ProviderView, nodes []NodeView) {
	pr := &u.prov
	pr.drawn = pr.group
	rows := u.provRowsOf(pv, nodes)
	shown := u.provShown(rows)
	// Sorted by a number the tests change (a delay), the nodes hold still
	// under a finger, as the desktop's connections under the pointer. Not
	// in groups, whose order the rows' places make.
	sig := fmt.Sprint(pv.ID, pr.q, pr.states, pr.regions, pr.sortCol, pr.sortDir, pr.drawn)
	if pr.hold && sig == pr.heldSig && pr.sortCol != "" && pr.drawn == "" {
		shown = holdOrder(shown, pr.held, func(r provNode) string { return r.n.Name })
	}
	pr.held, pr.heldSig = shown, sig
	ws := provKeywords(pr.q)
	var counts provCount
	regions := map[string]int{}
	var regionOrder []string
	for _, r := range rows {
		if (len(pr.regions) == 0 || pr.regions[r.cc]) && provMatches(r, ws) {
			counts.add(r.st)
		}
		if !r.hidden {
			if _, ok := regions[r.cc]; !ok {
				regionOrder = append(regionOrder, r.cc)
			}
			regions[r.cc]++
		}
	}
	slices.SortStableFunc(regionOrder, func(a, b string) int { return regions[b] - regions[a] })

	ui.Column(c.Key("filters")).Gap(space2).Padding(space3, phoneX, space2, phoneX).Children(func() {
		in := ui.TextInput(c.Key("q"), &pr.q).FillWidth().Height(provPhoneH).Padding(0, 12).Radius(p.r(8)).Background(p.card).Border(1, p.hair).FontSize(14).
			Placeholder(i18n.T("关键字，多个用逗号分开", "Keywords, separated by commas")).Label(i18n.T("筛选节点", "Filter nodes"))
		if in.Focused() {
			in.BorderColor(p.ink)
		}
		// The four choices on one line that scrolls sideways, as chips:
		// on two lines of boxes they stood taller than the nodes' head.
		ui.ScrollHorizontal(c.Key("chips")).Margin(0, -phoneX).Children(func() {
			ui.Row(c).Gap(space2).AlignItems(ui.Center).Padding(0, phoneX).Children(func() {
				var stOpts []provOpt
				for _, st := range provStates {
					if st == stUntested && counts.untested == 0 && !pr.states[st] {
						continue
					}
					stOpts = append(stOpts, provOpt{key: st, word: provStateWord(st), count: counts.of(st), mark: func() { provDot(c, p, st) }})
				}
				u.provMulti(c, p, "states", i18n.T("全部状态", "All states"), counts.total()+counts.off, &pr.stOpen, &pr.states, stOpts)
				if len(regionOrder) > 1 {
					var rgOpts []provOpt
					for _, cc := range regionOrder {
						rgOpts = append(rgOpts, provOpt{key: cc, word: provRegionName(cc), count: regions[cc], mark: func() { flagBadge(c, p, provFlagOf(cc), 14) }})
					}
					u.provMulti(c, p, "regions", i18n.T("全部地区", "All regions"), -1, &pr.regOpen, &pr.regions, rgOpts)
				}
				// The sort before the grouping, in sight at a phone's width:
				// sorted by a column, its arrow follows its name, in ink, as
				// on the desktop's head.
				sorts := []string{"", "name", "place", "delay", "ping", "proto", "hist", "use"}
				sl := []string{i18n.T("来源顺序", "Source order"), i18n.T("节点名", "Name"), i18n.T("出口位置", "Exit location"), i18n.T("延迟", "Delay"), "Ping", i18n.T("协议", "Protocol"), i18n.T("最近 12 次", "Last 12"), i18n.T("正在用", "In use by")}
				var mark func()
				if pr.sortCol != "" {
					mark = func() { sortMark(c, pr.sortDir > 0, p.ink) }
				}
				provPhonePill(c, p, "sort", i18n.T("排序", "Sort"), sl, max(0, slices.Index(sorts, pr.sortCol)), mark, func(i int) {
					pr.sortCol, pr.sortDir = sorts[i], 1
					if sorts[i] == "" {
						pr.sortDir = 0
					}
				})
				groups := []string{"", "place", "proto", "ms"}
				gl := provGroupWords()
				if len(gl) == len(groups) {
					provPhonePill(c, p, "group", i18n.T("分组", "Group"), gl, max(0, slices.Index(groups, pr.group)), nil, func(i int) { pr.group = groups[i] })
				} else {
					u.provGroupSelect(c, p)
				}
				if len(pr.states) > 0 || len(pr.regions) > 0 || pr.q != "" {
					link(c.Key("clear"), p, i18n.T("清除", "Clear"), func() { pr.states, pr.regions, pr.q = nil, nil, "" })
				}
			})
		})
	})
	switch {
	case len(rows) == 0:
		msg := i18n.T("这个来源还没有节点。", "This source has no nodes yet.")
		if !pv.Enabled {
			msg = i18n.T("已停用：启用后它的节点会出现在这里。", "Disabled: enable it and its nodes show up here.")
		} else if pv.Error != "" {
			msg = i18n.T("没有拿到节点：", "Couldn't get nodes: ") + pv.Error
		}
		ui.Text(c, msg).FontSize(14).TextColor(p.mute).Padding(space3, phoneX)
	case len(shown) == 0:
		ui.Text(c, i18n.T("没有符合条件的节点。", "No node matches.")).FontSize(14).TextColor(p.mute).Padding(space3, phoneX)
	}
	nodesCol := ui.Column(c.Key("nodes"))
	if hold := len(shown) > 0 && nodesCol.Hovered(); hold != pr.hold {
		pr.hold = hold
		c.Invalidate()
	}
	nodesCol.Children(func() {
		last := "\x00"
		for i, r := range shown {
			if pr.drawn != "" {
				if k := provGroupKey(pr.drawn, r); k != last {
					last = k
					var members []provNode
					for _, o := range shown[i:] {
						if provGroupKey(pr.drawn, o) == k {
							members = append(members, o)
						}
					}
					ui.Column(c).Padding(0, phoneX).Children(func() { u.provGroupRow(c, p, k, members) })
				}
				if pr.shut[pr.drawn+":"+last] {
					continue
				}
			}
			u.provPhoneNode(c, p, r)
		}
	})
	if more := pv.Nodes - len(nodes); more > 0 && len(nodes) > 0 && len(shown) > 0 {
		ui.Text(c, fmt.Sprintf(i18n.T("还有 %d 个节点…", "%d more nodes…"), more)).FontSize(13).TextColor(p.mute).Padding(space2, phoneX)
	}
	if len(rows) > 0 {
		ui.Text(c.Key("note"), fmt.Sprintf(i18n.T("慢或不稳：延迟 %d ms 以上，或最近 12 次里失败 3 次以上。取消勾选的节点不再使用：路由组不会选它，订阅更新后仍保持，也不再测速。", "Slow or unsteady: %d ms or more, or 3 failures in the last 12. An unticked node is not in use: route groups don't pick it, it stays so when the subscription updates, and it isn't tested."), provSlowMs)).
			FontSize(13).LineHeight(1.5).TextColor(p.mute).Padding(space3, phoneX, 0, phoneX)
	}
}

// provPhoneNode 是一个节点，桌面表格的一行排成两三行：勾（44 宽，用不用
// 它）、旗和名字、右边延迟；下面出口位置和它的来源标签 · 协议 · Ping、
// 右边最近 12 次；有路由组在用它时再一行「正在用」。字重和颜色同桌面。
func (u *UI) provPhoneNode(c *ui.Context, p *pal, r provNode) {
	pr := &u.prov
	n := r.n
	row := tableRowRule(ui.Row(c.Key(n.Name)).MinHeight(phoneRowH).Padding(space1, phoneX, space1, space1).Gap(space1).AlignItems(ui.Center), p)
	cut := false
	// A name cut short shows whole on a long press of its row.
	defer func() { u.holdFull(row, cut, n.Display) }()
	if b := row.Bounds(); !r.hidden && b.H > 0 && b.Y < pr.view.Y+pr.view.H && b.Y+b.H > pr.view.Y {
		u.see(n.Name, u.route("default").Main.URL)
		u.seePing(n.Name)
	}
	row.Children(func() {
		if n.Composite {
			ui.Box(c).Size(phoneTap, phoneTap).Shrink(0)
		} else {
			label := i18n.T("不再使用：路由组不会选它，订阅更新后仍保持", "Take out of use: route groups won't pick it, also after the subscription updates")
			if r.hidden {
				label = i18n.T("恢复使用", "Bring back into use")
			}
			ck := ui.ButtonBase(c.Key("ck")).Size(phoneTap, phoneTap).Shrink(0).Justify(ui.Center).AlignItems(ui.Center).Radius(p.r(8)).Label(label)
			if ck.Pressed() {
				ck.Background(p.hair2)
			}
			ck.OnClick(func() {
				if r.hidden {
					u.provRestore(n.Name)
				} else {
					u.provHide(n.Name, n.Display)
				}
			}).Children(func() { provCheckMark(c, p, !r.hidden, false) })
		}
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(4).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).MinWidth(0).Children(func() {
				if pr.drawn != "place" && !r.hidden {
					flagBadge(c, p, nodeFlag(n), 14)
				}
				name := cellClip(ui.Text(c, n.Display).FontSize(15).FontWeight(700).TextColor(p.ink).Shrink(1).MinWidth(0), n.Display)
				if r.hidden {
					name.FontWeight(500).TextColor(p.mute)
				}
				cut = name.Truncated()
				if n.MissingDialer != "" {
					ui.Text(c, fmt.Sprintf(i18n.T("经 %s", "via %s"), n.MissingDialer)).FontSize(12).TextColor(p.signal).NoWrap().Shrink(0)
				}
				ui.Spacer(c)
				switch {
				case r.hidden:
					ui.Text(c, i18n.T("不使用", "Not in use")).FontSize(13).TextColor(p.faint).NoWrap()
				case p.timedOut(n.Delay, n.Tested):
					failTag(c, p, fmtDelay(n), 12)
				default:
					cellNum(c, fmtDelay(n), 14, delayColor(p, n.Delay, n.Tested)).FontWeight(600)
				}
			})
			if r.hidden {
				return
			}
			ui.Row(c).Gap(6).AlignItems(ui.Center).MinWidth(0).Children(func() {
				ui.Text(c, placeName(n)).FontSize(13).TextColor(p.ink2).SingleLine().Shrink(1).MinWidth(0)
				locTag(c, p, n.Where.Source)
				if n.Type != "" {
					ui.Text(c, "· "+n.Type).FontSize(13).TextColor(p.mute).NoWrap().Shrink(0)
				}
				if !n.Composite && n.Ping > 0 {
					ui.Text(c, "· Ping").FontSize(13).TextColor(p.mute).NoWrap().Shrink(0)
					cellNum(c, fmtMs(n.Ping, true), 13, delayColor(p, n.Ping, true)).FontWeight(600).Shrink(0)
				}
				ui.Spacer(c)
				if len(n.History) > 0 {
					provHistory(c, p, n.History)
				}
			})
			if u.provUsed(n.Name) {
				ui.Row(c).Gap(6).AlignItems(ui.Center).MinWidth(0).Children(func() {
					ui.Text(c, i18n.T("正在用", "In use by")).FontSize(12).TextColor(p.mute).NoWrap().Shrink(0)
					u.provUsedBy(c, p, n.Name)
				})
			}
		})
	})
}

// provUsed says whether a route group uses node now (provUsedBy's chips).
func (u *UI) provUsed(node string) bool {
	for _, r := range u.snap.Routes {
		if r.Node != "" && r.Node == node {
			return true
		}
	}
	return false
}

// provPhoneH is the height of the page's buttons, selects and filters: the
// desktop's look, a finger's height.
const provPhoneH = ctlTouch

// provChipH is the face of the filter's chips under the field: lower than
// a button, a finger's height to press (touchFace).
const provChipH = 36

// provPhoneBtn is the desktop's provBtn at a finger's height; menu adds
// its chevron, as the desktop's 测速 and 更多 have.
func provPhoneBtn(c *ui.Context, p *pal, label string, menu bool) ui.Element {
	b := ui.ButtonBase(c).Row().Gap(5).AlignItems(ui.Center).Height(provPhoneH).Padding(0, 14).Radius(p.r(8)).Border(1, p.hair).Background(p.card).Label(label).Shrink(0)
	if b.Pressed() {
		b.BorderColor(p.ink).Background(p.hair2)
	}
	return b.Children(func() {
		p.word(c, label).FontSize(14).FontWeight(500).TextColor(p.ink).NoWrap()
		if menu {
			chevron(c, p.mute, false)
		}
	})
}

// provPhonePill is a choice as the desktop's selects draw it (自动更新 ·
// 每 12 小时 ⌄), a finger's height; pressed, its choices in a sheet.
// mark, when given, follows the choice (the sort's arrow).
func provPhonePill(c *ui.Context, p *pal, key, title string, labels []string, sel int, mark func(), set func(int)) {
	open := phoneSheetOpen("pill:" + key)
	cur := ""
	if sel >= 0 && sel < len(labels) {
		cur = labels[sel]
	}
	b := ui.ButtonBase(c.Key(key)).Row().Gap(6).AlignItems(ui.Center).Padding(0, 12).Label(title + ", " + cur).Shrink(0)
	edge, fill := p.hair, p.card
	if b.Pressed() || *open {
		edge, fill = p.ink, p.hair2.Over(p.card)
	}
	touchFace(b, provChipH, fill, edge, 1, p.r(9999))
	b.OnClick(func() { *open = true }).Children(func() {
		ui.Text(c, title).FontSize(13).TextColor(p.mute).NoWrap()
		ui.Text(c, cur).FontSize(14).FontWeight(600).TextColor(p.ink).NoWrap()
		if mark != nil {
			mark()
		}
		chevron(c, p.mute, false)
	})
	opts := make([]phoneOpt, len(labels))
	for i, l := range labels {
		opts[i] = phoneOpt{ID: fmt.Sprint(i), Label: l}
	}
	phonePick(c, p, open, title, opts, fmt.Sprint(sel), func(id string) {
		var i int
		if _, err := fmt.Sscan(id, &i); err == nil && i != sel {
			phonePicked["pill:"+key] = i
		}
	})
	// The pick lands after the frame that drew the sheet: apply it now.
	if v, ok := phonePicked["pill:"+key]; ok {
		delete(phonePicked, "pill:"+key)
		set(v)
	}
}

// provPhoneEnabled is 启用, as the desktop's: the switch and its word, the
// row a finger's height, the word a press too.
func (u *UI) provPhoneEnabled(c *ui.Context, p *pal, pv ProviderView) {
	id := pv.ID
	set := func(on bool) {
		if !on && pv.Routing.InUse {
			u.toast(i18n.T("这份配置的路由已停用，现在用的是 Bowel 路由。重新启用后恢复", "This config's routing has stopped and Bowel's is in use. It comes back when you enable the Provider"))
		}
		if u.app != nil {
			u.do(func() error { return u.app.setProviderEnabled(id, on) })
		}
	}
	ui.Row(c.Key("enabled")).Gap(7).AlignItems(ui.Center).MinHeight(phoneTap).Shrink(0).Children(func() {
		on := pv.Enabled
		toggle(c, p, &on).Label(i18n.T("启用", "Enabled"))
		if on != pv.Enabled {
			set(on)
		}
		word := i18n.T("启用", "Enabled")
		if !pv.Enabled {
			word = i18n.T("已停用", "Disabled")
		}
		ui.ButtonBase(c.Key("word")).MinHeight(phoneTap).AlignItems(ui.Center).Label(word).OnClick(func() { set(!pv.Enabled) }).Children(func() {
			ui.Text(c, word).FontSize(14).FontWeight(600).TextColor(p.ink2).NoWrap()
		})
	})
}

// provMultiSheet is provMulti's list on a phone: the shared filter sheet,
// one section of 44-high rows to tick, 重置 and 确定 kept in sight. What is
// ticked counts only on 确定; nothing ticked, as every box, is all.
func provMultiSheet(c *ui.Context, p *pal, key string, open *bool, sel *map[string]bool, opts []provOpt) {
	title := i18n.T("状态", "State")
	if key == "regions" {
		title = i18n.T("地区", "Region")
	}
	var spec phoneFilterSpec
	if *open { // closed, the sheet shows what it last did
		d := phoneFilterDim{ID: key, Title: title}
		var cur []string
		for _, o := range opts {
			d.Opts = append(d.Opts, phoneFilterOpt{ID: o.key, Label: o.word, Count: o.count})
			if (*sel)[o.key] {
				cur = append(cur, o.key)
			}
		}
		n := len(opts)
		spec = phoneFilterSpec{
			Title:  i18n.T("筛选节点", "Filter nodes"), // the section says what of them
			Dims:   []phoneFilterDim{d},
			Cur:    phoneFilterPicks{key: {Values: cur}},
			Expand: key,
			Apply: func(m phoneFilterPicks) {
				v := m[key].Values
				if len(v) == 0 || len(v) == n {
					*sel = nil
					return
				}
				next := map[string]bool{}
				for _, k := range v {
					next[k] = true
				}
				*sel = next
			},
		}
	}
	phoneFilterSheet(c, p, open, spec)
}
