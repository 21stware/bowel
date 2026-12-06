package main

// Provider: where nodes come from. The add bar on top takes whatever is
// pasted (a subscription URL, node links, Clash YAML) and says at its end
// what it will become. Under it, the sources in a list on the left, each
// with how long it has left and how many of its nodes answer, and the one
// chosen on the right: its name and quota, its actions (删除, 更新, 测速,
// 分享, 启用) and its nodes in a table to filter, sort, group and tick.
//
// Design: prototype/groups.html (#providers).

import (
	"context"
	"fmt"
	"image"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/geo"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/provider"
	"github.com/oboo/moho/internal/qr"
	"github.com/oboo/moho/internal/routes"
)

type providersUI struct {
	input string // the add bar's text
	focus bool   // give the add bar the focus in the next frame
	empty bool   // the list was empty in the last frame

	open  string  // the provider shown on the right; the first listed when "" or gone
	view  ui.Rect // where the node table was in the last frame: the rows that meet it are on screen
	offer string  // the provider just added whose config brings a routing: it is asked about once

	renaming string // the provider being renamed
	newName  string

	popup bool // a select's options are open (they take Escape)

	usedW float32 // how wide the nodes' 正在用 column was, the frame before

	// The node table: what it shows of the chosen provider.
	q       string          // keywords, comma separated: a node matching any shows
	states  map[string]bool // the states shown; none means all
	regions map[string]bool // the countries shown (their codes, "" unknown); none means all
	stOpen  bool            // the states' options are open
	regOpen bool            // the regions'
	sortCol string          // the column the rows are sorted by, "" their source's order
	sortDir int             // 1 up, -1 down
	group   string          // "", "place", "proto" or "ms"
	drawn   string          // the grouping the table builds with this pass (provTable)
	// The phone's nodes as they were last shown, what they were sorted and
	// filtered by, and whether a finger is on them: while it is, a sort by
	// delay keeps their order as the tests come in (holdOrder).
	held     []provNode
	heldSig  string
	hold     bool
	shut     map[string]bool // the groups folded, by group and key
	tid      string          // the route whose main target the delays are of; "" the default
	testOpen bool            // 测速's targets are open
	gauge    bool            // the quota's details are open

	delOpen bool   // 删除 asks, in a dialog, what it takes with it
	delID   string // of which provider

	useOpen bool   // 使用其提供配置 asks, in a dialog, to pause the rules
	useID   string // of which provider

	// The camera's dialog: scanning for a code to add.
	camOpen  bool
	cam      *qr.Camera // open while the dialog shows
	camGen   int        // which opening the camera's goroutine serves
	camFrame *ui.Bitmap // the last frame, shown mirrored
	camW     float32    // its aspect ratio
	camErr   string

	// The share dialog: a provider's code, its link, copy and save.
	shareOpen bool
	shareID   string
	shareText string
	shareCode *image.Gray
	shareBmp  *ui.Bitmap
	shareErr  string

	// The composite node dialog (ui_composite.go).
	chain chainForm

	// detect tells what pasted text is; nil uses the app's (or the
	// provider package's, without an app).
	detect func(string) (string, error)
	// share gives what shares a provider; nil uses the app's.
	share func(id string) (string, error)
}

// provDetect tells what the add bar's text will be added as.
func (u *UI) provDetect(s string) (string, error) {
	switch {
	case u.prov.detect != nil:
		return u.prov.detect(s)
	case u.app != nil:
		return u.app.detectProvider(s)
	}
	k, err := provider.Detect(s)
	return string(k), err
}

// provKindWord is a provider kind in the interface's language.
func provKindWord(kind string) string {
	switch kind {
	case "subscription":
		return i18n.T("订阅", "Subscription")
	case "link":
		return i18n.T("节点链接", "Node links")
	case "file":
		return i18n.T("本地文件", "Local file")
	case "composite":
		return i18n.T("复合节点", "Composite node")
	}
	return ""
}

var provRowMotion = ui.ElementTransition{Animation: &motion, Enter: &ui.Motion{Collapse: true}, Exit: &ui.Motion{Collapse: true}}

// provDialogs are the providers' dialogs: scanning, sharing, a chain,
// deleting, using a config's routing.
func (u *UI) provDialogs(c *ui.Context, p *pal) {
	u.provCameraDialog(c, p)
	u.provShareDialog(c, p)
	u.provChainDialog(c, p)
	u.provDeleteDialog(c, p)
	u.provUseDialog(c, p)
}

// provNarrowW is the least width of a source's detail, beside the
// navigation rail: its table's columns and the filters over them.
const provNarrowW = 600

func (u *UI) providersPage(c *ui.Context, p *pal) {
	pr := &u.prov
	empty := len(u.snap.Providers) == 0
	if empty && !pr.empty {
		pr.focus = true // nothing to list: the add bar is the page
	}
	pr.empty = empty
	u.provPaste(c)
	pr.popup = false
	u.provCameraTick()

	ui.Column(c).Fill().Children(func() {
		if onPhone(c) { // one column: the list, the details a page pushed (ui_phone_providers.go)
			u.provPhoneList(c, p)
			return
		}
		u.provAddBar(c, p)
		if empty {
			ui.Scroll(c).Grow(1).Padding(0, 26, 18, 26).Children(func() { u.provEmpty(c, p) })
			return
		}
		pv := u.provCur()
		ui.Row(c).Grow(1).Basis(0).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
			u.provSide(c, p)
			// Beside the navigation rail, in a window as narrow as a phone
			// on its side, the source's columns would run into each other:
			// it keeps a table's width and scrolls sideways instead.
			if sw, _ := c.Size(); railShown(c) && sw < 1100 {
				sc := ui.ScrollHorizontal(c.Key("main-x")).Grow(1).Basis(0).MinWidth(0)
				// As wide as the room there is (the last frame's), when that is
				// wide enough.
				w := max(provNarrowW, sc.LayoutBounds().W)
				sc.Children(func() {
					ui.Column(c.Key("main:" + pv.ID)).Width(w).FillHeight().Children(func() {
						u.provDetail(c, p, pv)
					})
				})
				return
			}
			ui.Column(c.Key("main:" + pv.ID)).Grow(1).Basis(0).MinWidth(0).Children(func() {
				u.provDetail(c, p, pv)
			})
		})
	})
	// On a phone a source's page pushed over this one would cover them:
	// that page has them then (provPhoneDetail).
	if !onPhone(c) || !u.phoneRouter().CanGoBack() {
		u.provDialogs(c, p)
	}
	// Escape steps back from renaming. Declared after the rest, and only
	// while renaming and no select's options are open, which take Escape.
	if !pr.popup && pr.renaming != "" {
		c.OnWindowShortcut(0, ui.KeyEscape, func() { pr.renaming = "" })
	}
}

// provPaste is ⌘V anywhere on the page, outside a text field: into the add
// bar, or, for a picture, a QR code copied or screenshotted.
func (u *UI) provPaste(c *ui.Context) {
	pr := &u.prov
	if c.FocusTakesText() || !c.Shortcut(ui.Cmd, ui.KeyV) {
		return
	}
	if s := strings.TrimSpace(c.ReadClipboard()); s != "" {
		pr.input, pr.focus = s, true
	} else if u.app != nil {
		u.provQR(func(context.Context) (string, error) {
			s, ok, err := u.app.qrClipboard()
			if !ok && err == nil {
				return "", nil
			}
			return s, err
		})
	}
}

// ---- Add bar ----

// provAddBar is the field, what to add from (a code, a composite node, a
// file), 添加, and 全部更新 for the subscriptions.
func (u *UI) provAddBar(c *ui.Context, p *pal) {
	subs := 0
	for _, pv := range u.snap.Providers {
		if pv.Kind == "subscription" && pv.Enabled {
			subs++
		}
	}
	// 扫码 in front of the field, 选择文件 at its end, 添加, and past a
	// line 创建复合节点…; 全部更新 heads the list.
	ui.Row(c).Gap(10).Padding(14, 26, 12, 26).AlignItems(ui.Start).BorderWidth(0, 0, 1, 0).BorderColor(p.hair).Children(func() {
		u.provScanIcon(c, p)
		box := ui.Box(c.Key("field")).Grow(1).Basis(0).MinWidth(0)
		box.Children(func() {
			in := u.provField(c, p, u.provAdd).Lines(1, 5).FillWidth().Padding(9, 42, 9, 12).Radius(p.r(ctlR)).
				Background(p.card).Border(1, p.hair).FontSize(13).FocusRing(false)
			// A placeholder breaks onto a line the field doesn't grow for:
			// where the long one would (a tablet upright), the short one.
			if w := box.LayoutBounds().W; w > 0 && w < 360 {
				in.Placeholder(i18n.T("粘贴订阅或节点链接", "Paste a link"))
			}
			fieldState(in, p, in.Focused())
			u.provHint(c, p)
			u.provFileIcon(c, p, u.toast).Absolute().Top(5).Right(6)
		})
		u.provAddBtn(c, p, ctlL, func() { u.provAdd(u.prov.input) })
		u.tvSendBtn(c, p) // a TV's, once it has providers (ui_tv.go)
		ui.Box(c).Width(1).Height(22).Margin(7, 2).Background(p.hair)
		u.provChainBtn(c, p)
	})
}

// provUpdateAll is 全部更新, at the top of the list, while there are
// subscriptions to update.
func (u *UI) provUpdateAll(c *ui.Context, p *pal) {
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
		label = fmt.Sprintf(i18n.T("正在更新 %d 个订阅…", "Updating %d subscriptions…"), subs)
	}
	b := ui.ButtonBase(c.Key("update-all")).Row().Gap(7).Height(32).Padding(0, 10).Margin(0, 0, 6, 0).AlignItems(ui.Center).Radius(p.r(8)).
		Label(i18n.T("全部更新", "Update all"))
	col := p.ink2
	if b.Hovered() {
		b.Background(p.hover)
		col = p.ink
	}
	b.OnClick(func() {
		if u.app != nil && !busy {
			u.do(func() error { return u.app.updateAll(bg()) })
		}
	}).Children(func() {
		ui.Icon(c, refreshIcon).Size(14, 14).Shrink(0).TextColor(col)
		shimmer(p.word(c, label).FontSize(12.5).FontWeight(600).TextColor(col).NoWrap(), busy, p)
		ui.Spacer(c)
		ui.Text(c, fmt.Sprintf("%d", subs)).FontSize(11).FontFeatures("tnum").TextColor(p.faint).NoWrap()
	})
	ui.Box(c).Height(1).Margin(0, 10, 6, 10).Background(p.hair2)
}

// provHint says, at the end of the add bar's first line, what its text
// will be added as, or why it can't: over a fade, so it takes no line of
// its own.
func (u *UI) provHint(c *ui.Context, p *pal) {
	text := strings.TrimSpace(u.prov.input)
	if text == "" {
		return // the placeholder says what goes in
	}
	kind, err := u.provDetect(text)
	ui.Row(c.Key("hint")).Absolute().Top(1).Right(1).Height(34).Padding(0, 12, 0, 44).Gap(5).AlignItems(ui.Center).
		Radius(0, p.r(ctlR), 0, 0).IgnoreInput(true).MaxWidthPercent(70).
		LinearGradient(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{{Color: p.card.Alpha(0), At: 0}, {Color: p.card, At: .2}, {Color: p.card, At: 1}}}).
		Children(func() {
			if err != nil {
				ui.Text(c, err.Error()).FontSize(12).FontWeight(600).TextColor(p.warn).SingleLine().Shrink(1)
				return
			}
			ui.Text(c, provKindWord(kind)).FontSize(12).FontWeight(700).TextColor(p.ink).NoWrap().Shrink(0)
			ui.Text(c, "· "+provHintDetail(kind, provider.Unwrap(text))).FontSize(12).TextColor(p.mute).SingleLine().Shrink(1)
		})
}

// provHintDetail is provDetectDetail, short enough for the end of a line.
func provHintDetail(kind, text string) string {
	switch kind {
	case "subscription":
		return fmt.Sprintf(i18n.T("%s，回车添加", "%s, Enter to add"), provHost(text))
	case "link":
		return provDetectDetail(kind, text) + i18n.T("，回车添加", ", Enter to add")
	case "file":
		return i18n.T("Clash 配置，回车添加", "Clash config, Enter to add")
	}
	return ""
}

// provHost is the host of a URL.
func provHost(s string) string {
	if _, rest, ok := strings.Cut(s, "://"); ok {
		s = rest
	}
	s, _, _ = strings.Cut(s, "/")
	return s
}

// provField is the text area that takes what is pasted, for the add bar
// and the first run to dress. Enter submits it to add.
func (u *UI) provField(c *ui.Context, p *pal, add func(string)) ui.Element {
	pr := &u.prov
	in := ui.TextAreaBase(c.Key("add"), &pr.input).
		Placeholder(i18n.T("粘贴订阅链接、节点链接或 Clash 配置", "Paste a subscription link, node links or a Clash config")).
		Label(i18n.T("添加提供商", "Add provider")).
		OnTextKey(func(k ui.TextKey) bool {
			if k.Key == ui.KeyEnter && k.Mods == 0 {
				add(k.Text())
				return true
			}
			return false // Shift+Enter breaks the line
		})
	if pr.focus {
		if focusUnasked() {
			in.Focus()
		}
		pr.focus = false
	}
	return in
}

// provFileBtn is 选择文件…; fail hears what went wrong.
func (u *UI) provFileBtn(c *ui.Context, p *pal, fail func(string)) {
	button(c, p, i18n.T("选择文件…", "Choose file…"), ctlPlain, ctlM).OnClick(func() { u.provPickFile(fail) })
}

// provFileIcon is 选择文件… as an icon at the end of the add bar's field.
func (u *UI) provFileIcon(c *ui.Context, p *pal, fail func(string)) ui.Element {
	b := ui.ButtonBase(c.Key("file")).Size(28, 28).Justify(ui.Center).AlignItems(ui.Center).Radius(p.r(7)).
		Label(i18n.T("选择文件…", "Choose file…")).Tooltip(i18n.T("上传 Clash 配置或节点文件", "Upload a Clash config or a file of nodes"))
	col := p.mute
	if b.Hovered() {
		b.Background(p.hover)
		col = p.ink
	}
	return b.OnClick(func() { u.provPickFile(fail) }).Children(func() { ui.Icon(c, uploadIcon).Size(16, 16).TextColor(col) })
}

// provPickFile asks for a file and adds it; fail hears what went wrong.
func (u *UI) provPickFile(fail func(string)) {
	adding := u.pending("add")
	{
		if u.app == nil || adding {
			return
		}
		go func() {
			pv, err := u.app.addProviderFile(bg())
			switch {
			case err != nil:
				fail(err.Error())
			case pv != nil && u.win != nil:
				added := *pv
				u.win.Update(func() { u.provAdded(added) })
			}
		}()
	}
}

// provAddBtn is 添加, h tall, which shimmers while it adds; with nothing
// to add it can't be pressed.
func (u *UI) provAddBtn(c *ui.Context, p *pal, h float32, click func()) {
	adding := u.pending("add")
	label := i18n.T("添加", "Add")
	if adding {
		label = i18n.T("添加中…", "Adding…")
	}
	b := ui.ButtonBase(c).Label(i18n.T("添加", "Add")).MinWidth(84)
	fg := ctlFrame(b, p, ctlPrimary, h)
	switch empty := strings.TrimSpace(u.prov.input) == ""; {
	case adding:
		// Busy: the toolkit's dimming would fade the shimmer that says so.
		b.Disabled(true).DimDisabled(false).Busy(true)
	case empty && p.console:
		// A dim block of a red theme color reads as an error: an outline.
		b.AccessDisabled(true).Background(ui.Color{}).BorderColor(p.hair)
		fg = p.mute
	case empty:
		fg = ctlOff(b, p)
	}
	b.OnClick(click).Children(func() {
		shimmer(ctlWord(c, p, label, fg, 600), adding, p).TextColor(fg)
	})
}

// provDetectLine says what the add bar's text will be added as, on a line
// of its own: the first run's field, which has the room.
func (u *UI) provDetectLine(c *ui.Context, p *pal) {
	text := strings.TrimSpace(u.prov.input)
	ui.Row(c).Gap(6).AlignItems(ui.Baseline).Children(func() {
		if text == "" {
			return // the placeholder says what goes in
		}
		kind, err := u.provDetect(text)
		if err != nil {
			ui.Text(c, err.Error()).FontSize(12).TextColor(p.warn)
			return
		}
		ui.Text(c, i18n.T("将添加为", "Will add as")).FontSize(12).TextColor(p.mute)
		ui.Text(c, provKindWord(kind)).FontSize(12).FontWeight(700).TextColor(p.ink)
		ui.Text(c, "· "+provDetectDetail(kind, provider.Unwrap(text))).FontSize(12).TextColor(p.mute).MaxLines(1).Shrink(1)
	})
}

func provDetectDetail(kind, text string) string {
	switch kind {
	case "subscription":
		return fmt.Sprintf(i18n.T("下载 %s 的节点，之后按设定自动更新", "Downloads the nodes from %s, then updates them on schedule"), provHost(text))
	case "link":
		n, schemes := 0, []string{}
		for _, l := range strings.Split(text, "\n") {
			l = strings.TrimSpace(l)
			s, _, ok := strings.Cut(l, "://")
			if !ok || l == "" {
				continue
			}
			n++
			s = strings.ToLower(s)
			if !slices.Contains(schemes, s) {
				schemes = append(schemes, s)
			}
		}
		return nodesCount(n) + fmt.Sprintf(i18n.T("（%s）", " (%s)"), strings.Join(schemes, " · "))
	case "file":
		return i18n.T("Clash / mihomo 配置里的 proxies", "The proxies in a Clash / mihomo config")
	}
	return ""
}

func (u *UI) provAdd(input string) { u.provSubmit(input, u.toast) }

// provSubmit adds what was pasted; fail hears what went wrong.
func (u *UI) provSubmit(input string, fail func(string)) {
	input = strings.TrimSpace(input)
	if input == "" || u.app == nil || u.pending("add") {
		return
	}
	go func() {
		pv, err := u.app.addProvider(bg(), input)
		if err != nil {
			fail(err.Error())
			return
		}
		if u.win != nil {
			u.win.Update(func() {
				if strings.TrimSpace(u.prov.input) == input {
					u.prov.input = ""
				}
				u.provAdded(pv)
			})
		}
	}()
}

// provAdded shows the provider just added. One whose config brings a
// routing of its own is asked about there and then: it is the moment
// someone knows what they added, and the line under the name is easy to
// miss.
func (u *UI) provAdded(pv ProviderView) {
	u.provSelect(pv.ID)
	if pv.Routing.Groups > 0 && pv.Routing.Problem == "" && !pv.Routing.InUse {
		u.prov.offer = pv.ID
	}
}

// provSelect shows provider id, its table as it comes: no filter.
func (u *UI) provSelect(id string) {
	pr := &u.prov
	if pr.open == id {
		return
	}
	pr.open, pr.q, pr.states, pr.regions = id, "", nil, nil
	pr.renaming, pr.gauge, pr.testOpen, pr.stOpen, pr.regOpen = "", false, false, false, false
}

// ---- The list of sources ----

// provListed are the providers in the list's order: the enabled ones that
// bring nodes by themselves, then 本地节点 (node links and composite
// nodes), then the disabled ones; each part in the providers' own order.
func (u *UI) provListed() (main, local, off []ProviderView) {
	for _, pv := range u.snap.Providers {
		switch {
		case !pv.Enabled:
			off = append(off, pv)
		case pv.Kind == "link" || pv.Kind == "composite":
			local = append(local, pv)
		default:
			main = append(main, pv)
		}
	}
	return
}

// provCur is the provider shown: the one chosen, or the first listed.
func (u *UI) provCur() ProviderView {
	pr := &u.prov
	for _, pv := range u.snap.Providers {
		if pv.ID == pr.open {
			return pv
		}
	}
	main, local, off := u.provListed()
	all := append(append(slices.Clone(main), local...), off...)
	if len(all) == 0 {
		return ProviderView{}
	}
	pr.open = ""
	u.provSelect(all[0].ID)
	return all[0]
}

func (u *UI) provSide(c *ui.Context, p *pal) {
	main, local, off := u.provListed()
	section := func(s string) {
		ui.Text(c, s).FontSize(10.5).FontWeight(600).LetterSpacing(1.2).TextColor(p.mute).Padding(12, 10, 4, 10).SingleLine()
	}
	ui.Column(c.Key("side")).Width(200).Shrink(0).BorderWidth(0, 1, 0, 0).BorderColor(p.hair2).Children(func() {
		ui.Scroll(c.Key("list")).Grow(1).Basis(0).MinHeight(0).Padding(10, 8, 12, 10).Gap(1).Children(func() {
			u.provUpdateAll(c, p)
			for _, pv := range main {
				u.provItem(c, p, pv)
			}
			if len(local) > 0 {
				if len(main) > 0 {
					ui.Box(c).Height(1).Margin(8, 10).Background(p.hair2)
				}
				section(i18n.T("本地节点", "LOCAL NODES"))
				for _, pv := range local {
					u.provItem(c, p, pv)
				}
			}
			if len(off) > 0 {
				section(i18n.T("已停用", "DISABLED"))
				for _, pv := range off {
					u.provItem(c, p, pv)
				}
			}
		})
	})
}

// provNodesOf are provider id's nodes in the snapshot, in its order.
func (u *UI) provNodesOf(id string) []NodeView {
	var nodes []NodeView
	for _, n := range u.snap.Nodes {
		if n.Provider == id {
			nodes = append(nodes, n)
		}
	}
	return nodes
}

// provBusy says whether provider pv is being updated or read.
func (u *UI) provBusy(pv ProviderView) bool {
	return u.pending("provider:"+pv.ID) || u.pending("providers") && pv.Kind == "subscription" && pv.Enabled
}

// provItem is a source in the list: its name and how long it has left,
// then how many of its nodes answer, over all, and a strip of them. On a
// TV, whose remote cannot drag it, ↑ and ↓ beside it (tvMoves).
func (u *UI) provItem(c *ui.Context, p *pal, pv ProviderView) {
	list := u.snap.Providers
	if !tvMode() || len(list) < 2 {
		u.provEntry(c, p, pv)
		return
	}
	ui.Row(c.Key("tv:" + pv.ID)).Gap(4).AlignItems(ui.Center).Children(func() {
		u.provEntry(c, p, pv).Grow(1).Basis(0).MinWidth(0)
		// A phone's 上移 and 下移 (provPhoneMore): next to the one before
		// or after in the order, whichever part of the list it is in.
		at := slices.IndexFunc(list, func(o ProviderView) bool { return o.ID == pv.ID })
		var up, down func()
		if at > 0 {
			up = func() { u.moveProvider(pv.ID, list[at-1].ID) }
		}
		if at >= 0 && at < len(list)-1 {
			down = func() { u.moveProvider(pv.ID, list[at+1].ID) }
		}
		u.tvMoves(c, p, "prov:"+pv.ID, pv.Name, up, down)
	})
}

// provEntry is provItem's own: the item, dragged to reorder.
func (u *UI) provEntry(c *ui.Context, p *pal, pv ProviderView) ui.Element {
	pr := &u.prov
	on := pr.open == pv.ID
	busy := u.provBusy(pv)
	b := ui.ButtonBase(c.Key(pv.ID)).Column().Gap(5).Padding(8, 9).Radius(p.r(8)).AlignItems(ui.Stretch).Label(pv.Name)
	switch {
	case on:
		b.Background(p.hair2)
	case b.Hovered():
		b.Background(p.hover)
	}
	sorts := len(u.snap.Providers) > 1
	mark := func() {}
	if sorts {
		mark = u.sortsProvider(c, p, b, pv.ID)
	}
	nodes := u.provNodesOf(pv.ID)
	counts := provCounts(nodes, pr.tid, nil)
	b.OnClick(func() { u.provSelect(pv.ID) }).Children(func() {
		mark()
		// The item is dragged by its left edge, the dot's column, as a
		// route group by its grip: the rest of it scrolls the list under a
		// finger and opens the source.
		var handle ui.Element
		if sorts {
			handle = u.provHandle(c, b, pv.ID)
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(7, 7).Radius(p.r(4)).Background(u.provDot(p, pv, counts)).Shrink(0)
			name := ui.Text(c, pv.Name).FontSize(13).FontWeight(600).TextColor(p.ink).SingleLine().Grow(1).Basis(0).MinWidth(0)
			if !pv.Enabled {
				name.TextColor(p.mute)
			}
			shimmer(name, busy, p)
			left, col := provLeft(p, pv)
			ui.Text(c, left).FontSize(11.5).FontFeatures("tnum").TextColor(col).NoWrap().Shrink(0)
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(0, 0, 0, 15).Children(func() {
			total := counts.total()
			word := fmt.Sprintf("%d/%d", counts.good+counts.slow, total)
			switch {
			case !pv.Enabled:
				word = nodesCount(max(pv.Nodes, len(nodes)))
			case total == 0:
				word = "—"
			case counts.untested == total:
				word = provStateWord(stUntested)
			}
			ui.Text(c, word).FontSize(11).FontFeatures("tnum").TextColor(p.mute).NoWrap().Shrink(0)
			provStrip(c, p, counts, pv.Enabled)
			if sorts {
				// Under the dot, in the line's indent: shown when pointed
				// at, it says the list can be reordered, and where from.
				gc := ui.Color{}
				switch {
				case handle.Hovered() || handle.Dragging():
					gc = p.ink2
				case b.Hovered():
					gc = p.faint
				}
				ui.Box(c).Absolute().Left(-2).Top(0).Bottom(0).Width(10).Justify(ui.Center).IgnoreInput(true).AccessHidden(true).Children(func() { grip(c, gc, 10) })
				// Where the grip was: the strip keeps its length.
				ui.Box(c).Size(10, 10).Shrink(0)
			}
		})
	})
	return b
}

// provDot is a source's light: red for an error or no node answering,
// amber for a warning about its quota or slow nodes, green otherwise.
func (u *UI) provDot(p *pal, pv ProviderView, n provCount) ui.Color {
	switch {
	case !pv.Enabled:
		return p.faint
	case pv.Error != "" || pv.Warn == provider.Expired || pv.Warn == provider.Spent:
		return p.signal
	case n.total() > 0 && n.good+n.slow == 0 && n.bad > 0:
		return p.signal
	case pv.Warn != "":
		return p.warn
	}
	return p.good
}

// provLeft is how long a source has left: until it expires, or that it
// doesn't, in a color that says how soon.
func provLeft(p *pal, pv ProviderView) (string, ui.Color) {
	us := pv.Usage
	switch {
	case !pv.Enabled:
		return i18n.T("已停用", "Disabled"), p.faint
	case pv.Warn == provider.Expired:
		return i18n.T("已到期", "Expired"), p.signal
	case pv.Warn == provider.Spent:
		return i18n.T("流量用完", "Used up"), p.signal
	case us == nil || us.Expire <= 0:
		return i18n.T("不过期", "Never expires"), p.mute
	}
	col := p.mute
	if pv.Warn == provider.Expire || pv.Warn == provider.Quota {
		col = p.warn
	}
	d := time.Until(time.Unix(us.Expire, 0))
	switch {
	case d <= 0:
		return i18n.T("已到期", "Expired"), p.signal
	case d < 24*time.Hour:
		return i18n.T("今天到期", "Expires today"), p.warn
	}
	return provDays(int((d + 12*time.Hour).Hours() / 24)), col
}

// provDays is "n 天", "n days".
func provDays(n int) string {
	if i18n.En() && n == 1 {
		return "1 day"
	}
	return fmt.Sprintf(i18n.T("%d 天", "%d days"), n)
}

// provStrip is a source's nodes in a thin bar: how many answer, are slow,
// fail, or are yet to be tested, in that order.
func provStrip(c *ui.Context, p *pal, n provCount, enabled bool) {
	ui.Row(c).Height(3).Grow(1).Basis(0).MinWidth(0).Gap(1).Radius(p.r(2)).ClipX().Background(p.hair2).Children(func() {
		if !enabled {
			return
		}
		for i, part := range []struct {
			n   int
			col ui.Color
		}{{n.good, p.good}, {n.slow, p.warn}, {n.bad, p.signal}, {n.untested, p.hair}} {
			if part.n > 0 {
				ui.Box(c.Key(i)).Grow(float32(part.n)).Basis(0).FillHeight().Background(part.col)
			}
		}
	})
}

// provDrag is a provider being dragged to another's place, by its id.
type provDrag string

// provHandle is what provider id's item b is dragged by: its left edge,
// the dot's column, as tall as the item. While it drags, the item fades
// where it was.
func (u *UI) provHandle(c *ui.Context, b ui.Element, id string) ui.Element {
	h := ui.Box(c.Key("handle")).Absolute().Left(0).Top(0).Bottom(0).Width(provHandleW).ZIndex(1).
		Drag(provDrag(id)).Cursor(ui.CursorGrab).Tooltip(i18n.T("拖动调整顺序，节点按这个顺序排列", "Drag to reorder; nodes are listed in this order")).AccessHidden(true)
	if h.Dragging() {
		b.Opacity(.35)
		h.Cursor(ui.CursorGrabbing)
	}
	return h
}

// provHandleW is how wide an item's handle is: its padding, the dot and the
// gap after it, up to the name.
const provHandleW = 9 + 7 + 8

// sortsProvider makes provider id's item b the place of one dragged to it:
// the order of the providers is that of their nodes everywhere. It is
// dragged by its handle (provHandle). mark, called among the item's
// children, draws the edge the dragged one would come in at.
func (u *UI) sortsProvider(c *ui.Context, p *pal, b ui.Element, id string) (mark func()) {
	if d, ok := ui.Drop[provDrag](b); ok && string(d) != id {
		u.moveProvider(string(d), id)
	}
	d, over := ui.DragOver[provDrag](b)
	return func() {
		if !over || string(d) == id {
			return
		}
		at := func(id string) int {
			return slices.IndexFunc(u.snap.Providers, func(pv ProviderView) bool { return pv.ID == id })
		}
		line := ui.Box(c.Key("drop")).Absolute().Left(0).Right(0).Height(2).Radius(1).Background(p.accentLine).IgnoreInput(true).AccessHidden(true)
		if at(string(d)) < at(id) {
			line.Bottom(0)
		} else {
			line.Top(0)
		}
	}
}

// moveProvider gives provider id to's place: in the list at once, and in
// the app, whose next snapshot has their nodes in the new order too.
func (u *UI) moveProvider(id, to string) {
	list := u.snap.Providers
	from := slices.IndexFunc(list, func(pv ProviderView) bool { return pv.ID == id })
	at := slices.IndexFunc(list, func(pv ProviderView) bool { return pv.ID == to })
	if from < 0 || at < 0 || from == at {
		return
	}
	pv := list[from]
	u.snap.Providers = slices.Insert(slices.Delete(slices.Clone(list), from, from+1), at, pv)
	if u.app != nil {
		u.do(func() error { return u.app.moveProvider(id, to) })
	}
}

// ---- The source shown ----

func (u *UI) provDetail(c *ui.Context, p *pal, pv ProviderView) {
	nodes := u.provNodesOf(pv.ID)
	u.provHeader(c, p, pv, nodes)
	ui.Column(c.Key("body")).Grow(1).Basis(0).MinHeight(0).Background(p.card).BorderWidth(1, 0, 0, 0).BorderColor(p.hair).Children(func() {
		u.provTable(c, p, pv, nodes)
	})
}

// provHeader is the source's name, quota and when it was updated, its
// actions, and under them what it is and what needs saying about it.
func (u *UI) provHeader(c *ui.Context, p *pal, pv ProviderView, nodes []NodeView) {
	pr := &u.prov
	busy := u.provBusy(pv)
	ui.Column(c).Gap(6).Padding(14, 26, 12, 26).Children(func() {
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			// When the window is narrow, when it was updated goes under the
			// name rather than squeezing it.
			ui.Row(c).Wrap().GapX(12).GapY(4).AlignItems(ui.Center).Grow(1).Basis(0).MinWidth(0).Children(func() {
				if pr.renaming == pv.ID {
					in := ui.TextInput(c.Key("rename"), &pr.newName).Width(260).Padding(3, 8).Radius(p.r(7)).Background(p.card).
						Border(1, p.ink).FontSize(18).FontWeight(700).Label(i18n.T("名称", "Name")).AutoFocus()
					// Enter keeps the name, as moving the focus away does;
					// Escape (the page's) goes back.
					if in.Submitted() || in.FocusLeft() && pr.renaming == pv.ID {
						u.provRename(pv.ID, pr.newName)
					}
					ui.Text(c, i18n.T("回车保存 · Esc 取消", "Enter to save · Esc to cancel")).FontSize(11).TextColor(p.mute).NoWrap()
				} else {
					name := ui.ButtonBase(c.Key("name")).Label(i18n.T("重命名", "Rename")).Tooltip(i18n.T("点击重命名", "Click to rename")).Shrink(1).MinWidth(0).MaxWidth(340)
					name.OnClick(func() { pr.renaming, pr.newName = pv.ID, pv.Name }).Children(func() {
						t := shimmer(disp(ui.Text(c, pv.Name), p).FontSize(textPage).FontWeight(700).TextColor(p.ink).SingleLine(), busy, p)
						if name.Hovered() {
							t.DottedUnderline()
						}
					})
				}
				u.provGauge(c, p, pv)
				u.provMeta(c, p, pv, busy)
			})
			u.provActions(c, p, pv, busy)
		})
		u.provLines(c, p, pv, nodes)
	})
}

// provGauge is the quota as a ring of what is left and the days to go;
// pressed, it opens the numbers.
func (u *UI) provGauge(c *ui.Context, p *pal, pv ProviderView) {
	us := pv.Usage
	if us == nil || us.Total <= 0 && us.Expire <= 0 {
		return
	}
	pr := &u.prov
	used := us.Upload + us.Download
	frac := float32(1)
	if us.Total > 0 {
		frac = max(0, 1-float32(used)/float32(us.Total))
	}
	col := p.good
	switch pv.Warn {
	case provider.Expired, provider.Spent:
		col = p.signal
	case provider.Quota, provider.Expire:
		col = p.warn
	}
	left, lcol := provLeft(p, pv)
	b := ui.ButtonBase(c.Key("gauge")).Row().Gap(6).AlignItems(ui.Center).Padding(3, 8, 3, 4).Radius(p.r(99)).Shrink(0).
		Label(i18n.T("剩余流量", "Data left")).Tooltip(i18n.T("剩余流量和到期时间", "Data left and expiry"))
	if b.Hovered() || pr.gauge {
		b.Background(p.hover)
	}
	b.OnClick(func() { pr.gauge = !pr.gauge }).Children(func() {
		if us.Total > 0 {
			ui.Box(c).Size(20, 20).Shrink(0).Draw(func(pt *ui.Painter, r ui.Rect) {
				cx, cy, rad := r.X+r.W/2, r.Y+r.H/2, r.W/2-2
				var ring, arc ui.Path
				ring.Circle(cx, cy, rad)
				pt.StrokePath(&ring, 3, p.hair)
				if frac > 0 {
					arc.Circle(cx, cy, rad)
					arc.Trim(0, frac)
					arc.Cap(ui.RoundCap)
					pt.StrokePath(&arc, 3, col)
				}
			})
		}
		ui.Text(c, left).FontSize(13).FontWeight(600).FontFeatures("tnum").TextColor(lcol).NoWrap()
	})
	ui.PopoverBase(c.Key("gauge-pop"), b, &pr.gauge, func(panel ui.Element) {
		panel.AttachTo(b, ui.AnchorBottomStart, ui.AnchorTopStart).Margin(6, 0, 0, 0).Padding(14, 16).Radius(p.r(12)).
			Background(p.sheet).Border(1, p.hair).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, .14)).Width(250)
		ui.Column(c).Gap(10).Children(func() {
			if us.Total > 0 {
				ui.Row(c).Gap(4).AlignItems(ui.Baseline).Children(func() {
					disp(ui.Text(c, fmtBytes(max(0, us.Total-used))), p).FontSize(22).FontWeight(700).TextColor(p.ink).NoWrap()
					ui.Text(c, "/ "+fmtBytes(us.Total)).FontSize(12).TextColor(p.mute).NoWrap()
				})
				ui.Box(c).Height(4).Radius(p.r(2)).Background(p.hair).Children(func() {
					ui.Box(c).WidthPercent(frac * 100).FillHeight().Radius(p.r(2)).Background(col)
				})
			}
			kv := func(k, v string, vc ui.Color) {
				ui.Row(c).Gap(12).Children(func() {
					ui.Text(c, k).FontSize(12).TextColor(p.mute).NoWrap()
					ui.Spacer(c)
					ui.Text(c, v).FontSize(12).FontWeight(600).FontFeatures("tnum").TextColor(vc).NoWrap()
				})
			}
			if us.Total > 0 {
				kv(i18n.T("剩余", "Left"), fmt.Sprintf("%d%%", int(frac*100+.5)), p.ink)
				kv(i18n.T("已用", "Used"), fmtBytes(used), p.ink)
			} else {
				kv(i18n.T("流量", "Data"), i18n.T("不限流量", "Unlimited"), p.ink)
			}
			if us.Expire > 0 {
				t := time.Unix(us.Expire, 0)
				kv(i18n.T("到期", "Expires"), t.Format("2006-01-02"), p.ink)
				kv(i18n.T("还剩", "Time left"), left, lcol)
			} else {
				kv(i18n.T("到期", "Expires"), i18n.T("不过期", "Never expires"), p.ink)
			}
		})
	})
}

// provMeta is when a subscription was updated and how often it updates by
// itself; what the others are needs no line.
func (u *UI) provMeta(c *ui.Context, p *pal, pv ProviderView, busy bool) {
	ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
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
			shimmer(ui.Text(c, meta).FontSize(12).TextColor(p.mute).NoWrap(), busy, p)
		}
		if pv.Kind == "subscription" {
			ui.Text(c, "·").FontSize(12).TextColor(p.faint).Shrink(0)
			u.provAuto(c, p, pv)
		}
	})
}

// provAutoMinutes are the auto-update intervals offered, in minutes; 0 is
// off.
var provAutoMinutes = []int{0, 30, 60, 6 * 60, 12 * 60, 24 * 60}

// provAutoWord says an interval of m minutes.
func provAutoWord(m int) string {
	switch {
	case m <= 0:
		return i18n.T("关闭", "Off")
	case m%60 != 0:
		return fmt.Sprintf(i18n.T("每 %d 分钟", "Every %d min"), m)
	}
	return fmt.Sprintf(i18n.T("每 %d 小时", "Every %d h"), m/60)
}

// provAutoOptions are the intervals a subscription's menu offers, with its
// own when that is none of provAutoMinutes, and the words for them.
func provAutoOptions(pv ProviderView) (mins []int, words []string) {
	mins = provAutoMinutes
	if !slices.Contains(mins, max(0, pv.AutoUpdateMinutes)) {
		mins = append(slices.Clone(mins), pv.AutoUpdateMinutes)
	}
	words = make([]string, len(mins))
	for i, m := range mins {
		words[i] = provAutoWord(m)
	}
	return mins, words
}

// provAuto is the auto-update interval of a subscription.
func (u *UI) provAuto(c *ui.Context, p *pal, pv ProviderView) {
	cur := provAutoWord(pv.AutoUpdateMinutes)
	mins, opts := provAutoOptions(pv)
	b := ui.ButtonBase(c.Key("auto")).Label(i18n.T("自动更新", "Auto update"))
	col := ctlFrame(b, p, ctlPlain, ctlS)
	b.PaddingRight(ctlPadX(ctlS) - 2)
	b.Children(func() {
		ui.Text(c, i18n.T("自动更新", "Auto-update")).FontSize(12).TextColor(p.mute).NoWrap()
		ctlWord(c, p, cur, col, 600)
		chevron(c, p.mute, false)
	})
	changed := false
	b.Menu(func(m *ui.Menu) { radioItems(m, &cur, opts, nil, &changed) })
	if changed {
		h := 0
		if i := slices.Index(opts, cur); i >= 0 {
			h = mins[i]
		}
		id := pv.ID
		if u.app != nil {
			u.do(func() error { return u.app.setAutoUpdate(id, h) })
		}
	}
}

// provActions are 更新 (or 重新读取), 测速, for a composite node 修改入口和
// 落地, 更多 (with 分享 and 删除); then 启用, which off is 停用.
func (u *UI) provActions(c *ui.Context, p *pal, pv ProviderView, busy bool) {
	id := pv.ID
	ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
		if pv.Enabled {
			switch pv.Kind {
			case "subscription":
				label := i18n.T("更新", "Update")
				b := u.provBtn(c.Key("update"), p, label, false)
				b.OnClick(func() {
					if u.app != nil && !busy {
						u.do(func() error { return u.app.updateProvider(bg(), id) })
					}
				})
			case "file":
				u.provBtn(c.Key("reload"), p, i18n.T("重新读取", "Reload"), false).OnClick(func() {
					if u.app != nil && !busy {
						u.do(func() error { return u.app.reloadProvider(bg(), id) })
					}
				})
			}
		}
		if pv.Enabled && pv.Nodes > 0 {
			u.provTestBtn(c, p, pv)
		}
		if pv.Chain != nil {
			u.provBtn(c.Key("chain-edit"), p, i18n.T("修改入口和落地", "Change entry and landing"), false).OnClick(func() { u.provChainOpen(&pv) })
		}
		u.provMore(c, p, pv)
		on := pv.Enabled
		ui.Row(c.Key("enabled")).Gap(7).AlignItems(ui.Center).Margin(0, 0, 0, 4).
			Tooltip(i18n.T("关掉就是停用：节点不参与路由组，设置都保留", "Off disables it: its nodes leave the route groups, its settings stay")).
			Children(func() {
				sw := toggle(c, p, &on).Label(i18n.T("启用", "Enabled"))
				if on != pv.Enabled {
					if !on && pv.Routing.InUse {
						u.toast(i18n.T("这份配置的路由已停用，现在用的是 Bowel 路由。重新启用后恢复", "This config's routing has stopped and Bowel's is in use. It comes back when you enable the Provider"))
					}
					if u.app != nil {
						u.do(func() error { return u.app.setProviderEnabled(id, on) })
					}
				}
				_ = sw
				word := i18n.T("启用", "Enabled")
				if !pv.Enabled {
					word = i18n.T("已停用", "Disabled")
				}
				ui.Text(c, word).FontSize(12).FontWeight(600).TextColor(p.ink2).NoWrap()
			})
	})
}

// provMore is 更多: where the source comes from, whether its config's own
// routing is used (仅使用节点 or 使用其提供配置, the one in use ticked),
// 分享 and 删除.
func (u *UI) provMore(c *ui.Context, p *pal, pv ProviderView) {
	pr := &u.prov
	id := pv.ID
	r := pv.Routing
	b := btnChevron(c.Key("more"), p, i18n.T("更多", "More"), false).Label(i18n.T("更多", "More"))
	b.Menu(func(m *ui.Menu) {
		m.MaxWidth(360)
		if pv.Source != "" {
			m.Item(provKindWord(pv.Kind) + " · " + pv.Source).Disabled(true)
			m.Separator()
		}
		if r.Problem == "" && r.Groups > 0 && pv.Enabled {
			if m.Item(i18n.T("仅使用节点", "Use its nodes only")).Checked(!r.InUse).Chosen() && r.InUse {
				u.useRouting("")
			}
			if m.Item(i18n.T("使用其提供配置", "Use its config")).
				Subtitle(fmt.Sprintf(i18n.T("%d 个路由组、%d 条规则", "%d route groups, %d rules"), r.Groups, r.Rules)).
				Checked(r.InUse).Chosen() && !r.InUse {
				if len(u.shownSettings().Rules)+len(u.snap.RuleSets) > 0 {
					pr.useID, pr.useOpen = id, true
				} else {
					pr.offer = ""
					u.useRouting(id)
				}
			}
			m.Separator()
		}
		if pv.Kind == "subscription" || pv.Kind == "link" {
			if m.Item(i18n.T("分享", "Share")).Subtitle(i18n.T("二维码和链接", "QR code and link")).Chosen() {
				u.provShareOpen(id)
			}
		}
		if m.Item(i18n.T("删除", "Delete")).Danger().Chosen() {
			pr.delID, pr.delOpen = id, true
		}
	})
}

// provUseDialog asks before a config's routing is used, as it pauses the
// user's own rules and rule sets.
func (u *UI) provUseDialog(c *ui.Context, p *pal) {
	pr := &u.prov
	pv := u.providerView(pr.useID)
	if pv.ID == "" {
		pr.useOpen = false
	}
	rules, sets := len(u.shownSettings().Rules), len(u.snap.RuleSets)
	ui.Modal(c.Key("use"), &pr.useOpen, func() {
		id := pv.ID
		ui.Column(c).Gap(12).Width(dialogW(c, 400)).Children(func() {
			ui.Text(c, fmt.Sprintf(i18n.T("使用「%s」提供的配置？", "Use the config of “%s”?"), pv.Name)).FontSize(18).FontWeight(700).TextColor(p.ink).MaxLines(2)
			ui.Text(c, fmt.Sprintf(i18n.T("按它的 %d 个路由组、%d 条规则分流。你的 %d 条规则和 %d 个规则集会暂停，改回「仅使用节点」后恢复。", "Traffic is sorted by its %d route groups and %d rules. Your %d rules and %d rule sets pause until you go back to its nodes only."), pv.Routing.Groups, pv.Routing.Rules, rules, sets)).
				FontSize(12.5).LineHeight(1.45).TextColor(p.ink2)
			ui.Row(c).Gap(8).Margin(4, 0, 0, 0).Children(func() {
				ui.Spacer(c)
				button(c.Key("use-cancel"), p, i18n.T("取消", "Cancel"), ctlPlain, ctlM).OnClick(func() { pr.useOpen = false })
				btn(c.Key("use-do"), p, i18n.T("确认使用", "Use it")).OnClick(func() {
					pr.useOpen, pr.offer = false, ""
					u.useRouting(id)
				})
			})
		})
	})
}

// provTarget is what 测速 can test the nodes on: a route's main target.
type provTarget struct {
	route, verb, host string
}

// provTargets are the routes' main targets, the default's first, each
// once.
func (u *UI) provTargets() []provTarget {
	var out []provTarget
	var urls []string
	add := func(r RouteView) {
		if r.ID == "" || r.Direct || r.Main.URL != "" && slices.Contains(urls, r.Main.URL) || slices.ContainsFunc(out, func(t provTarget) bool { return t.route == r.ID }) {
			return
		}
		urls = append(urls, r.Main.URL)
		verb := i18n.T("检测连通性", "Check connectivity")
		if r.ID != routes.Default {
			verb = fmt.Sprintf(i18n.T("%s可用性", "%s availability"), r.Name)
		}
		out = append(out, provTarget{route: r.ID, verb: verb, host: provHost(r.Main.URL)})
	}
	add(u.route(routes.Default))
	for _, r := range u.snap.Routes {
		add(r)
	}
	return out
}

// provTestBtn is 测速: a dropdown of what to test the nodes on, which
// while the test runs is 停止.
func (u *UI) provTestBtn(c *ui.Context, p *pal, pv ProviderView) {
	pr := &u.prov
	id := pv.ID
	if u.pending("test-provider:" + id) {
		b := ui.ButtonBase(c.Key("test")).Label(i18n.T("停止", "Stop")).Busy(true)
		ctlFrame(b, p, ctlPlain, ctlS)
		b.OnClick(func() {
			if u.app != nil {
				go u.app.stopProviderTest(id)
			}
		}).Children(func() {
			ui.Box(c).Size(8, 8).Radius(p.r(2)).Background(p.signal).Shrink(0)
			shimmer(p.word(c, i18n.T("停止", "Stop")).FontSize(12).FontWeight(500).TextColor(p.ink).NoWrap(), true, p)
		})
		return
	}
	b := btnChevron(c.Key("test"), p, i18n.T("测速", "Test"), false).Tooltip(provTestTip(pv))
	b.Menu(func(m *ui.Menu) {
		cur := pr.tid
		if cur == "" {
			cur = routes.Default
		}
		for _, t := range u.provTargets() {
			route := t.route
			if m.Item(t.verb).Subtitle(t.host).Checked(route == cur).Chosen() {
				pr.tid = route
				if route == routes.Default {
					pr.tid = ""
				}
				if u.app != nil {
					u.do(func() error { return u.app.testProviderOn(bg(), id, route) })
				}
			}
		}
		m.Separator()
		n := fmt.Sprintf(i18n.T("测 %d 个节点", "Tests %d nodes"), pv.Nodes)
		if h := len(pv.Hidden); h > 0 {
			n += fmt.Sprintf(i18n.T("，不使用的 %d 个不测", "; the %d not in use are skipped"), h)
		}
		m.Item(n).Subtitle(i18n.T("列表里看得到的节点会自动测连通性", "Nodes on screen are checked for connectivity by themselves")).Disabled(true)
	})
}

// provLines are what the source is, and what needs saying about it: its
// error, the routing its config brings, nodes that can't connect, names
// that don't resolve, a composite node's entry now.
func (u *UI) provLines(c *ui.Context, p *pal, pv ProviderView, nodes []NodeView) {
	// Where it comes from is in 更多; a composite node's line says what it
	// is made of and the entry now.
	if pv.Chain != nil {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, provKindWord(pv.Kind)+" · "+chainLine(pv.Chain)).FontSize(11.5).TextColor(p.mute).SingleLine().Shrink(1)
			now := "—"
			for _, n := range nodes {
				if n.Entry != "" {
					now = n.Entry
				}
			}
			ui.Row(c).Gap(4).AlignItems(ui.Baseline).Shrink(0).Tooltip(i18n.T("新连接从这个节点进；已经打开的连接还走它们打开时的入口", "New connections go in by this node; open ones keep the entry they were opened with")).Children(func() {
				ui.Text(c, i18n.T("当前入口", "Current entry")).FontSize(11.5).TextColor(p.mute).NoWrap()
				ui.Text(c, now).FontSize(11.5).FontWeight(600).TextColor(p.ink2).NoWrap()
			})
		})
	}
	if pv.Error != "" {
		ui.Text(c, pv.Error).FontSize(11.5).TextColor(p.signal).MaxLines(2)
	}
	u.provRouting(c, p, pv, false)
	provDialers(c, p, pv, nodes)
	if pv.Enabled && pv.NamesUnresolved {
		ui.Text(c.Key("names"), i18n.T("节点域名未解析", "Node names not resolved")).FontSize(11.5).TextColor(p.signal).NoWrap().
			Tooltip(i18n.T("失败的节点大多是域名没有解析出来，可能要用这个 Provider 自己的 DNS：在 设置 › DNS › 节点域名策略 里为这些域名指定它的服务器",
				"Most of the failed nodes' names did not resolve, so they may need this Provider's own DNS: give them its server in Settings › DNS › Policy for node names"))
	}
}

// provDeleteDialog is 删除's question: what goes with the source, what it
// does to the routes, and that 启用 off only sets it aside.
func (u *UI) provDeleteDialog(c *ui.Context, p *pal) {
	pr := &u.prov
	pv := u.providerView(pr.delID)
	if pv.ID == "" {
		pr.delOpen = false
	}
	ui.Modal(c.Key("delete"), &pr.delOpen, func() {
		id := pv.ID
		ui.Column(c).Gap(12).Width(dialogW(c, 400)).Children(func() {
			ui.Text(c, fmt.Sprintf(i18n.T("删除「%s」？", "Delete “%s”?"), pv.Name)).FontSize(18).FontWeight(700).TextColor(p.ink).MaxLines(2)
			ui.Text(c, fmt.Sprintf(i18n.T("它的 %s会一起移除，删除后要重新添加才能找回。只想暂时不用，关掉「启用」就行。", "Its %s go with it, and only adding it again brings them back. To set it aside for now, turn “Enabled” off."), nodesCount(pv.Nodes))).
				FontSize(12.5).LineHeight(1.45).TextColor(p.ink2)
			var hits []string
			for _, r := range u.snap.Routes {
				if r.Node != "" && providerOf(r.Node) == id {
					hits = append(hits, fmt.Sprintf(i18n.T("「%s」正在用它的 %s，会换到别的节点", "“%s” uses its %s and will move to another node"), r.Name, u.nodeDisplay(r.Node)))
				}
			}
			if pv.Routing.InUse {
				hits = append(hits, i18n.T("正在使用它的路由组，删除后改回 Bowel 路由", "Its route groups are in use; deleting goes back to Bowel's routing"))
			}
			ui.Column(c).Gap(5).Padding(10, 12).Radius(p.r(8)).Background(p.hair2).Children(func() {
				if len(hits) == 0 {
					ui.Text(c, i18n.T("没有路由组正在用它的节点，删除不影响现在的流量。", "No route group uses its nodes now; deleting doesn't change current traffic.")).FontSize(12).TextColor(p.mute)
					return
				}
				ui.Text(c, i18n.T("会影响", "This affects")).FontSize(10.5).FontWeight(600).LetterSpacing(.8).TextColor(p.mute)
				for i, h := range hits {
					ui.Text(c.Key(i), h).FontSize(12).TextColor(p.ink)
				}
			})
			ui.Row(c).Gap(8).Margin(4, 0, 0, 0).Children(func() {
				ui.Spacer(c)
				button(c.Key("del-cancel"), p, i18n.T("取消", "Cancel"), ctlPlain, ctlM).OnClick(func() { pr.delOpen = false })
				button(c.Key("del-do"), p, i18n.T("删除", "Delete"), ctlDangerArmed, ctlM).OnClick(func() {
					pr.delOpen = false
					if pr.open == id {
						pr.open = ""
					}
					if pv.Routing.InUse {
						u.toast(i18n.T("已改回 Bowel 路由", "Back on Bowel's routing"))
					}
					if u.app != nil {
						u.do(func() error { return u.app.deleteProvider(id) })
					}
				})
			})
		})
	})
}

// provBtn is btn, or a danger one.
func (u *UI) provBtn(c *ui.Context, p *pal, label string, danger bool) ui.Element {
	if danger {
		return button(c, p, label, ctlDangerArmed, ctlS)
	}
	return button(c, p, label, ctlPlain, ctlS)
}

func (u *UI) provRename(id, name string) {
	u.prov.renaming = ""
	name = strings.TrimSpace(name)
	if name == "" || name == u.providerName(id) || u.app == nil {
		return
	}
	u.do(func() error { return u.app.renameProvider(id, name) })
}

// ---- Empty ----

func (u *UI) provEmpty(c *ui.Context, p *pal) {
	if u.tvEmpty(c, p) { // a TV: from a phone (ui_tv.go)
		return
	}
	ui.Column(c).Gap(6).Padding(30, 0, 0, 0).MaxWidth(720).Children(func() {
		disp(ui.Text(c, i18n.T("还没有节点来源", "No node sources yet")), p).FontSize(textPage).FontWeight(700).TextColor(p.ink)
		ui.Text(c, i18n.T("粘贴到上面，回车添加。", "Paste one above and press Enter to add it.")).FontSize(13).TextColor(p.mute)
		ui.Column(c).Margin(18, 0, 0, 0).Children(func() {
			kinds := [][3]string{
				{i18n.T("订阅", "Subscription"), i18n.T("服务商的订阅链接，自动更新", "A service's subscription link, updated automatically"), "https://sub.example.com/api/v1/client/subscribe?token=…"},
				{i18n.T("节点链接", "Node links"), i18n.T("一行一个", "One per line"), i18n.T("trojan://password@hk.example.com:443#香港 01", "trojan://password@hk.example.com:443#Hong Kong 01")},
				{i18n.T("本地文件", "Local file"), i18n.T("Clash 配置，点「选择文件…」", "A Clash config; click “Choose file…”"), "~/Downloads/clash.yaml"},
			}
			// One column for the three words: in a monospace "Subscription"
			// is wider than the 110 the others' faces need, and breaks.
			kw := float32(110)
			if p.mono() {
				face := p.display
				if face == "" {
					face = p.font
				}
				for _, k := range kinds {
					w, _ := c.MeasureText(0, ui.Span{Text: k[0], Font: face, Size: 18, Weight: 700})
					kw = max(kw, w+3)
				}
			}
			for _, k := range kinds {
				ui.Row(c).Gap(18).Padding(14, 0).BorderWidth(1, 0, 0, 0).BorderColor(p.hair2).AlignItems(ui.Start).Children(func() {
					disp(ui.Text(c, k[0]), p).FontSize(18).FontWeight(700).TextColor(p.ink).Width(kw).Shrink(0)
					ui.Column(c).Gap(6).Grow(1).Basis(0).Children(func() {
						ui.Text(c, k[1]).FontSize(12.5).TextColor(p.ink2)
						ui.Text(c, k[2]).Font("SF Mono, Menlo").FontSize(11.5).TextColor(p.mute)
					})
				})
			}
		})
	})
}

// nodesCount is "n 个节点", or "n node(s)" in English.
func nodesCount(n int) string {
	if !i18n.En() {
		return fmt.Sprintf(i18n.T("%d 个节点", "%d nodes"), n)
	}
	if n == 1 {
		return "1 node"
	}
	return fmt.Sprintf("%d nodes", n)
}

// provExpiry is when a quota expires, in words.
func provExpiry(t time.Time) string {
	d := t.Sub(uiNow())
	switch {
	case d <= 0:
		return i18n.T("已过期", "Expired")
	case d < 24*time.Hour:
		return i18n.T("今天到期", "Expires today")
	case d < 60*24*time.Hour:
		return fmt.Sprintf(i18n.T("%d 天后到期", "Expires in %d days"), int((d+12*time.Hour).Hours()/24))
	}
	return fmt.Sprintf(i18n.T("%s 到期", "Expires %s"), t.Format("2006-01-02"))
}

// provHide takes node (its full name) out of use, or brings it back: route
// groups don't pick a node out of use, and it stays out when the
// subscription updates. Brought back by a tick, so it doesn't ask first.
func (u *UI) provHide(node, shown string) {
	if u.app == nil {
		return
	}
	u.do(func() error {
		picked, err := u.app.hideNode(node, true)
		if err != nil {
			return err
		}
		msg := fmt.Sprintf(i18n.T("已移除 %s，订阅更新后也不会回来", "Removed %s; it stays removed when the subscription updates"), shown)
		if len(picked) > 0 {
			msg += fmt.Sprintf(i18n.T("。手动选了它的路由组：%s", ". Route groups that picked it by hand: %s"), strings.Join(picked, i18n.T("、", ", ")))
		}
		u.toast(msg)
		return nil
	})
}

// provRestore brings back node (its full name) taken out of use.
func (u *UI) provRestore(node string) {
	if u.app != nil {
		u.do(func() error { _, err := u.app.hideNode(node, false); return err })
	}
}

// provHideMany takes nodes out of use or brings them back, together.
func (u *UI) provHideMany(nodes []string, hide bool) {
	if u.app == nil || len(nodes) == 0 {
		return
	}
	u.do(func() error {
		picked, err := u.app.hideNodes(nodes, hide)
		if err != nil {
			return err
		}
		if hide {
			msg := fmt.Sprintf(i18n.T("已移除 %d 个节点，订阅更新后也不会回来", "Removed %d nodes; they stay removed when the subscription updates"), len(nodes))
			if len(picked) > 0 {
				msg += fmt.Sprintf(i18n.T("。手动选了它们的路由组：%s", ". Route groups that picked them by hand: %s"), strings.Join(picked, i18n.T("、", ", ")))
			}
			u.toast(msg)
		}
		return nil
	})
}

// provNodeName is the full name of node name of provider id.
func provNodeName(id, name string) string { return name + core.NodeSep + id }

// provRegionName is a country's name, by its code.
func provRegionName(cc string) string {
	if cc == "" {
		return i18n.T("位置未知", "Unknown location")
	}
	if pl, ok := geo.Country(cc); ok {
		return geo.Display(pl.City)
	}
	return cc
}
