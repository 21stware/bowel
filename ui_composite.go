package main

// Composite nodes in Provider (#152): 复合节点… next to the add bar opens a
// dialog that makes one of a landing (a link pasted in, or another
// provider's node) and an entry (one node of a provider, or its fastest).
// A composite node's row says what it is made of and which entry it goes
// out through now, and opens to the same dialog to change it.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/provider"
)

// chainForm is the composite node dialog's state.
type chainForm struct {
	open      bool
	id        string // the composite node changed, "" for a new one
	from      string // the landing's provider, "" for a link pasted in
	link      string
	landing   string // the landing node's name in from's file
	entryFrom string
	entry     string // the entry node's name; "" the fastest
	hadLink   bool   // the node changed has a link pasted in: left empty, it stays
	linkKind  string // and that link's kind (ss, hysteria2, …)
	err       string
}

// chainSegments are the providers a composite node can take a segment
// from: plain ones that are on and have nodes, by id, and their nodes.
func (u *UI) chainSegments() (ids []string, nodes map[string][]NodeView) {
	nodes = map[string][]NodeView{}
	for _, n := range u.snap.Nodes {
		nodes[n.Provider] = append(nodes[n.Provider], n)
	}
	for _, pv := range u.snap.Providers {
		if pv.Chain == nil && pv.Enabled && len(nodes[pv.ID]) > 0 {
			ids = append(ids, pv.ID)
		}
	}
	return ids, nodes
}

// provChainOpen opens the dialog: for composite node pv, or with pv nil
// for a new one, whose entry is the fastest of the first subscription.
func (u *UI) provChainOpen(pv *ProviderView) {
	f := chainForm{open: true}
	if pv != nil && pv.Chain != nil {
		ch := pv.Chain
		f.id, f.from, f.landing, f.entryFrom, f.entry = pv.ID, ch.LandingFrom, ch.Landing, ch.EntryFrom, ch.Entry
		f.hadLink = ch.LandingFrom == ""
		if f.hadLink {
			f.linkKind = ch.LandingKind
		}
	} else {
		ids, _ := u.chainSegments()
		for _, id := range ids {
			if pv := u.providerView(id); pv.Kind == "subscription" {
				f.entryFrom = id
				break
			}
		}
		if f.entryFrom == "" && len(ids) > 0 {
			f.entryFrom = ids[0]
		}
	}
	u.prov.chain = f
}

// providerView is the provider id as the snapshot has it.
func (u *UI) providerView(id string) ProviderView {
	for _, pv := range u.snap.Providers {
		if pv.ID == id {
			return pv
		}
	}
	return ProviderView{}
}

// provChainBtn is 复合节点…, which opens the dialog for a new one.
func (u *UI) provChainBtn(c *ui.Context, p *pal) {
	u.provBtn(c.Key("chain-btn"), p, i18n.T("创建复合节点…", "Create composite node…"), false).Height(barH).Justify(ui.Center).
		Tooltip(i18n.T("先经过一个节点（入口），再从另一个节点（落地）出去", "Go through one node (the entry), then out by another (the landing)")).
		OnClick(func() { u.provChainOpen(nil) })
}

// chainLine is what composite node ch is made of, in a line.
func chainLine(ch *ChainView) string {
	entry := i18n.T("自动最快", "fastest")
	if ch.Entry != "" {
		entry = ch.Entry
	}
	return fmt.Sprintf(i18n.T("入口 %s · %s → 落地 %s", "Entry %s · %s → landing %s"), ch.EntryName, entry, ch.Landing)
}

// provChainCell is a composite node row's column where a subscription's
// usage goes: the entry it goes out through now.
func provChainCell(c *ui.Context, p *pal, pv ProviderView, nodes []NodeView) {
	ui.Column(c).Width(172).Gap(4).Children(func() {
		ui.Text(c, i18n.T("当前入口", "Current entry")).FontSize(11).TextColor(p.mute)
		now := "—"
		for _, n := range nodes {
			if n.Entry != "" {
				now = n.Entry
			}
		}
		ui.Text(c, now).FontSize(12).FontWeight(600).TextColor(p.ink).MaxLines(1).
			Tooltip(i18n.T("新连接从这个节点进；已经打开的连接还走它们打开时的入口", "New connections go in by this node; open ones keep the entry they were opened with"))
	})
}

// chainSelect is one of the dialog's selects: vals, read as words.
func (u *UI) chainSelect(c *ui.Context, p *pal, key, label string, cur *string, vals, words []string) {
	shown := "—"
	if i := slices.Index(vals, *cur); i >= 0 {
		shown = words[i]
	}
	sel := ui.SelectBase(c.Key(key), cur)
	sel.Trigger.Row().Gap(6).Padding(7, 10).Radius(p.r(8)).Border(1, p.hair).Background(p.card).AlignItems(ui.Center).Label(label).Children(func() {
		ui.Text(c, shown).FontSize(12.5).TextColor(p.ink).MaxLines(1).Grow(1).Basis(0).MinWidth(0)
		chevron(c, p.mute, false)
	})
	if sel.Open() {
		u.prov.popup = true
	}
	if sel.Trigger.Hovered() || sel.Open() {
		sel.Trigger.BorderColor(p.ink)
	}
	sel.Popup(func(panel ui.Element) {
		panel.Margin(4, 0, 0, 0).Padding(4).Radius(p.r(9)).Background(p.sheet).Border(1, p.hair).
			Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, .14)).MinWidth(220)
		// A subscription can have many more nodes than the window is tall:
		// they scroll in the panel, not past it.
		ui.Scroll(c.Key(key + "-options")).MaxHeight(actSelectMaxHeight).Children(func() {
			for i, v := range vals {
				it := sel.Item(v).Padding(5, 10).Radius(p.r(6))
				if it.Highlighted() {
					it.Background(p.hair2)
				}
				it.Children(func() {
					w := ui.Text(c, words[i]).FontSize(12).TextColor(p.ink).MaxLines(1)
					if v == *cur {
						w.FontWeight(700)
					}
				})
			}
		})
	})
}

// chainNodeOpts are a provider's nodes for a select: their names in its
// file, read as people read them.
func chainNodeOpts(nodes []NodeView) (vals, words []string) {
	for _, n := range nodes {
		vals = append(vals, display(n.Name))
		words = append(words, n.Display)
	}
	return vals, words
}

// chainLandingKind is the kind of the landing the form has: the link's
// scheme, or the chosen node's type.
func chainLandingKind(f *chainForm, nodes map[string][]NodeView) string {
	if f.from == "" {
		if strings.TrimSpace(f.link) == "" && f.hadLink {
			return f.linkKind // the link it has stays
		}
		scheme, _, ok := strings.Cut(strings.TrimSpace(f.link), "://")
		if !ok {
			return ""
		}
		return strings.ToLower(scheme)
	}
	for _, n := range nodes[f.from] {
		if display(n.Name) == f.landing {
			return strings.ToLower(n.Type)
		}
	}
	return ""
}

// chainNote is what the form says of UDP through its entry, "" for
// nothing: a landing that goes by UDP alone needs an entry that carries
// it, and through an entry that doesn't, UDP gets nowhere.
func chainNote(f *chainForm, nodes map[string][]NodeView) (string, bool) {
	kind := chainLandingKind(f, nodes)
	udpOnly := provider.AllUDP(kind)
	if f.entry == "" {
		if udpOnly {
			return fmt.Sprintf(i18n.T("%s 落地只走 UDP：只在支持 UDP 的节点里选最快的", "A %s landing goes by UDP alone: the fastest is picked among the nodes that carry UDP"), kind), false
		}
		return "", false
	}
	for _, n := range nodes[f.entryFrom] {
		if display(n.Name) != f.entry || n.UDP {
			continue
		}
		if udpOnly {
			return fmt.Sprintf(i18n.T("这个入口不支持 UDP，而 %s 落地只走 UDP：这样什么都连不上", "This entry doesn't carry UDP, and a %s landing goes by UDP alone: nothing would get through"), kind), true
		}
		return i18n.T("这个入口不支持 UDP：游戏、语音通话这类 UDP 流量会走不通", "This entry doesn't carry UDP: games, calls and other UDP traffic won't get through"), false
	}
	return "", false
}

// provChainDialog is the dialog that makes or changes a composite node.
func (u *UI) provChainDialog(c *ui.Context, p *pal) {
	f := &u.prov.chain
	ids, nodes := u.chainSegments()
	ui.Modal(c.Key("chain"), &f.open, func() {
		ui.Column(c).Gap(14).Width(dialogW(c, 420)).Children(func() {
			title := i18n.T("新建复合节点", "New composite node")
			if f.id != "" {
				title = i18n.T("修改复合节点", "Change composite node")
			}
			ui.Text(c, title).FontSize(18).FontWeight(700).TextColor(p.ink)
			ui.Text(c, i18n.T("先连上入口，再从落地节点出去。落地节点在国内直连不上，或者想用自己的家宽、VPS 当出口时用。之后它和别的节点一样，可以选、可以放进路由组。",
				"Connects to the entry first, then goes out by the landing node: for a landing you can't reach directly, or your own home line or VPS as the exit. After that it's a node like any other, to pick or put in a route group.")).
				FontSize(12).TextColor(p.mute)

			section := func(name string) {
				ui.Text(c, name).FontSize(11).FontWeight(700).LetterSpacing(.6).TextColor(p.mute).Margin(4, 0, -6, 0)
			}
			names := make([]string, len(ids))
			for i, id := range ids {
				names[i] = u.providerName(id)
			}

			section(i18n.T("落地", "LANDING"))
			u.chainSelect(c, p, "chain-from", i18n.T("落地从哪来", "Where the landing comes from"), &f.from,
				append([]string{""}, ids...), append([]string{i18n.T("粘贴一条节点链接", "Paste a node link")}, names...))
			if f.from == "" {
				hint := i18n.T("落地节点的链接：ss://、vmess://、trojan://、hysteria2:// …", "The landing node's link: ss://, vmess://, trojan://, hysteria2:// …")
				if f.hadLink {
					hint = i18n.T("留空就用原来的链接", "Leave it empty to keep the link it has")
				}
				in := ui.TextAreaBase(c.Key("chain-link"), &f.link).Lines(1, 3).Placeholder(hint).Label(i18n.T("落地节点链接", "Landing node link")).
					Padding(8, 10).Radius(p.r(8)).Background(p.card).Border(1, p.hair).FontSize(12.5)
				if in.Focused() {
					in.BorderColor(p.ink)
				}
			} else {
				vals, words := chainNodeOpts(nodes[f.from])
				if !slices.Contains(vals, f.landing) && len(vals) > 0 {
					f.landing = vals[0]
				}
				u.chainSelect(c, p, "chain-landing", i18n.T("落地节点", "Landing node"), &f.landing, vals, words)
			}

			section(i18n.T("入口", "ENTRY"))
			if len(ids) == 0 {
				ui.Text(c, i18n.T("还没有可以当入口的节点：先添加一个订阅", "No node to be the entry yet: add a subscription first")).FontSize(12).TextColor(p.warn)
			} else {
				if !slices.Contains(ids, f.entryFrom) {
					f.entryFrom, f.entry = ids[0], ""
				}
				before := f.entryFrom
				u.chainSelect(c, p, "chain-entry-from", i18n.T("入口在哪个提供商", "The entry's provider"), &f.entryFrom, ids, names)
				if f.entryFrom != before {
					f.entry = ""
				}
				vals, words := chainNodeOpts(nodes[f.entryFrom])
				if f.entry != "" && !slices.Contains(vals, f.entry) {
					f.entry = ""
				}
				u.chainSelect(c, p, "chain-entry", i18n.T("入口节点", "Entry node"), &f.entry,
					append([]string{""}, vals...), append([]string{i18n.T("自动选最快的节点（推荐）", "The fastest node, picked by itself (recommended)")}, words...))
			}
			if note, bad := chainNote(f, nodes); note != "" {
				col := p.mute
				if bad {
					col = p.warn
				}
				ui.Text(c, note).FontSize(12).TextColor(col)
			}
			if f.err != "" {
				ui.Text(c, f.err).FontSize(12).TextColor(p.signal)
			}

			busy := u.pending("add") || f.id != "" && u.pending("provider:"+f.id)
			ui.Row(c).Gap(8).Margin(4, 0, 0, 0).Children(func() {
				ui.Box(c).Grow(1)
				u.provBtn(c.Key("chain-cancel"), p, i18n.T("取消", "Cancel"), false).OnClick(func() { f.open = false })
				label := i18n.T("创建", "Create")
				if f.id != "" {
					label = i18n.T("保存", "Save")
				}
				b := ui.ButtonBase(c.Key("chain-ok")).Padding(6, 16).Radius(p.r(999)).Background(p.accent).Label(label)
				if len(ids) == 0 || busy {
					b.Opacity(.35)
				}
				b.OnClick(func() {
					if len(ids) > 0 && !busy {
						u.provChainSubmit()
					}
				}).Children(func() {
					shimmer(p.word(c, label).FontSize(12.5).FontWeight(600).TextColor(p.onAccent), busy, p).TextColor(p.onAccent)
				})
			})
		})
	})
}

// provChainSubmit makes or changes the composite node the dialog has.
func (u *UI) provChainSubmit() {
	f := u.prov.chain
	ch := provider.Chain{LandingFrom: f.from, EntryFrom: f.entryFrom, Entry: f.entry}
	if f.from != "" {
		ch.Landing = f.landing
	}
	if u.app == nil {
		return
	}
	go func() {
		var id string
		var err error
		if f.id == "" {
			var pv ProviderView
			pv, err = u.app.addComposite(ch, f.link)
			id = pv.ID
		} else {
			id, err = f.id, u.app.editComposite(f.id, ch, f.link)
		}
		if u.win == nil {
			return
		}
		u.win.Update(func() {
			if err != nil {
				u.prov.chain.err = err.Error()
				return
			}
			u.prov.chain = chainForm{}
			u.prov.open = id
		})
	}()
}

// provTestTip says what 测速 tests on a provider's row.
func provTestTip(pv ProviderView) string {
	if pv.Chain != nil {
		return i18n.T("测经过入口到落地的延迟", "Test the delay through the entry to the landing")
	}
	return i18n.T("测这个来源每个节点的 Ping 和延迟", "Test the ping and delay of every node of this source")
}
