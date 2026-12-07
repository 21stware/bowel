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

	"github.com/egoist/mygo/style"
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

// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
var provRowMotion = ui.ElementTransition{Animation: &motion, Enter: &ui.Motion{Collapse: true}, Exit: &ui.Motion{Collapse: true}}

// provDialogs are the providers' dialogs: scanning, sharing, a chain,
// deleting, using a config's routing.
func (u *UI) provDialogs(p *pal) {
	u.provCameraDialog(p)
	u.provShareDialog(p)
	u.provChainDialog(p)
	u.provDeleteDialog(p)
	u.provUseDialog(p)
}

// provNarrowW is the least width of a source's detail, beside the
// navigation rail: its table's columns and the filters over them.
const provNarrowW = 600

func (u *UI) providersPage(p *pal) {
	c := ui.Current()
	pr := &u.prov
	empty := len(u.snap.Providers) == 0
	if empty && !pr.empty {
		pr.focus = true // nothing to list: the add bar is the page
	}
	pr.empty = empty
	u.provPaste()
	pr.popup = false
	u.provCameraTick()

	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		if onPhone() { // one column: the list, the details a page pushed (ui_phone_providers.go)
			u.provPhoneList(p)
			return
		}
		u.provAddBar(p)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if empty {
			ui.ScrollView().Style(style.Grow(1), style.Padding(0, 26, 18, 26)).Children(func() { u.provEmpty(p) })
			return
		}
		pv := u.provCur()
		ui.Row().Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Align(style.Stretch)).Children(func() {
			u.provSide(p)
			// Beside the navigation rail, in a window as narrow as a phone
			// on its side, the source's columns would run into each other:
			// it keeps a table's width and scrolls sideways instead.
			// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if sw, _ := c.Size(); railShown() && sw < 1100 {
				sc := ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Grow(1), style.Basis(0), style.MinWidth(0)).Key("main-x")
				// As wide as the room there is (the last frame's), when that is
				// wide enough.
				w := max(provNarrowW, sc.LayoutBounds().W)
				sc.Children(func() {
					// TODO(mygo 1.0): .Width(w) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Key("main:"+pv.ID).Style(style.Width(w), style.Height(style.Fill)).Children(func() {
						u.provDetail(p, pv)
					})
				})
				return
			}
			ui.Column().Key("main:"+pv.ID).Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
				u.provDetail(p, pv)
			})
		})
	})
	// On a phone a source's page pushed over this one would cover them:
	// that page has them then (provPhoneDetail).
	if !onPhone() || !u.phoneRouter().CanGoBack() {
		u.provDialogs(p)
	}
	// Escape steps back from renaming. Declared after the rest, and only
	// while renaming and no select's options are open, which take Escape.
	if !pr.popup && pr.renaming != "" {
		// TODO(mygo 1.0): c.OnWindowShortcut is gone: ui.Shortcut(mods, key, fn), for as long as the component is shown
		c.OnWindowShortcut(0, ui.KeyEscape, func() { pr.renaming = "" })
	}
}

// provPaste is ⌘V anywhere on the page, outside a text field: into the add
// bar, or, for a picture, a QR code copied or screenshotted.
func (u *UI) provPaste() {
	c := ui.Current()
	pr := &u.prov
	// TODO(mygo 1.0): c.Shortcut is gone: use ui.Shortcut(mods, key, func() { … })
	if c.FocusTakesText() || !c.Shortcut(ui.Cmd, ui.KeyV) {
		return
	}
	// TODO(mygo 1.0): c.ReadClipboard is gone: c.Clipboard().Text() (Data for other formats)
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
func (u *UI) provAddBar(p *pal) {
	subs := 0
	for _, pv := range u.snap.Providers {
		if pv.Kind == "subscription" && pv.Enabled {
			subs++
		}
	}
	// 扫码 in front of the field, 选择文件 at its end, 添加, and past a
	// line 创建复合节点…; 全部更新 heads the list.
	// TODO(mygo 1.0): .BorderColor(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Gap(10), style.Padding(14, 26, 12, 26), style.Align(style.Start), style.BorderColor(p.hair), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		u.provScanIcon(p)
		box := ui.Box().Key("field").Style(style.Grow(1), style.Basis(0), style.MinWidth(0))
		box.Children(func() {
			// TODO(mygo 1.0): .Radius(p.r(ctlR)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(p.card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			in := u.provField(p, u.provAdd).Lines(1, 5).Style(style.Width(style.Fill), style.Padding(9, 42, 9, 12), style.Radius(p.r(ctlR)), style.Background(p.card), style.BorderWidth(1), style.BorderColor(p.hair), style.FontSize(13)).FocusRing(false)
			// A placeholder breaks onto a line the field doesn't grow for:
			// where the long one would (a tablet upright), the short one.
			if w := box.LayoutBounds().W; w > 0 && w < 360 {
				in.Placeholder(i18n.T("粘贴订阅或节点链接", "Paste a link"))
			}
			fieldState(in, p, in.Focused())
			u.provHint(p)
			u.provFileIcon(p, u.toast).Style(style.Position(style.Absolute), style.Top(5), style.Right(6))
		})
		u.provAddBtn(p, ctlL, func() { u.provAdd(u.prov.input) })
		u.tvSendBtn(p) // a TV's, once it has providers (ui_tv.go)
		// TODO(mygo 1.0): .Background(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(1), style.Height(22), style.Margin(7, 2), style.Background(p.hair))
		u.provChainBtn(p)
	})
}

// provUpdateAll is 全部更新, at the top of the list, while there are
// subscriptions to update.
func (u *UI) provUpdateAll(p *pal) {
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
	// TODO(mygo 1.0): .Radius(p.r(8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key("update-all").Style(style.Direction(style.Horizontal), style.Gap(7), style.Height(32), style.Padding(0, 10), style.Margin(0, 0, 6, 0), style.Align(style.Center), style.Radius(p.r(8))).
		Label(i18n.T("全部更新", "Update all"))
	col := p.ink2
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(p.hover)
		col = p.ink
	}
	b.OnClick(func() {
		if u.app != nil && !busy {
			u.do(func() error { return u.app.updateAll(bg()) })
		}
	}).Children(func() {
		// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(refreshIcon).Size(14, 14).Style(style.NoShrink(true), style.TextColor(col))
		// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		shimmer(p.word(label).Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(col), style.NoWrap(true)), busy, p)
		ui.Spacer()
		// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf("%d", subs).Style(style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(p.faint), style.NoWrap(true))
	})
	// TODO(mygo 1.0): .Background(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(style.Height(1), style.Margin(0, 10, 6, 10), style.Background(p.hair2))
}

// provHint says, at the end of the add bar's first line, what its text
// will be added as, or why it can't: over a fade, so it takes no line of
// its own.
func (u *UI) provHint(p *pal) {
	text := strings.TrimSpace(u.prov.input)
	if text == "" {
		return // the placeholder says what goes in
	}
	kind, err := u.provDetect(text)
	// TODO(mygo 1.0): .Radius(p.r(ctlR)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .LinearGradient(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{{Color: p.card.Alpha(0), At: 0}, {Color: p.card, At: .2}, {Color: p.card, At: 1}}}) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.LinearGradient(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("hint").Style(style.Position(style.Absolute), style.Top(1), style.Right(1), style.Height(34), style.Padding(0, 12, 0, 44), style.Gap(5), style.Align(style.Center), style.MaxWidth(style.Percent(
		70)), ui.GradientFill(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{{Color: p.card.Alpha(0), At: 0}, {Color: p.card, At: .2}, {Color: p.card, At: 1}}}), style.Radius(0, p.r(ctlR), 0, 0)).IgnoreInput(true).
		Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if err != nil {
				// TODO(mygo 1.0): .TextColor(p.warn) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(err.Error()).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.warn), style.SingleLine(true), style.Shrink(1))
				return
			}
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(provKindWord(kind)).Style(style.FontSize(12), style.FontWeight(700), style.TextColor(p.ink), style.NoWrap(true), style.NoShrink(true))
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("· "+provHintDetail(kind, provider.Unwrap(text))).Style(style.FontSize(12), style.TextColor(p.mute), style.SingleLine(true), style.Shrink(1))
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
func (u *UI) provField(p *pal, add func(string)) ui.Element {
	pr := &u.prov
	// TODO(mygo 1.0): ui.TextAreaBase takes a signal in 1.0, not a pointer: keep pr.input in a *ui.Signal and pass it
	in := ui.TextAreaBase(&pr.input).
		Placeholder(i18n.T("粘贴订阅链接、节点链接或 Clash 配置", "Paste a subscription link, node links or a Clash config")).
		OnTextKey(func(k ui.TextKey) bool {
			if k.Key == ui.KeyEnter && k.Mods == 0 {
				add(k.Text())
				return true
			}
			return false // Shift+Enter breaks the line
		}).Key("add").
		Label(i18n.T("添加提供商", "Add provider"))

	if pr.focus {
		if focusUnasked() {
			// TODO(mygo 1.0): .Focus() gives the focus once and returns nothing in 1.0 (called every frame, it kept it): in a view, .AutoFocus(); from a handler, el.Focus()
			in.Focus()
		}
		pr.focus = false
	}
	return in
}

// provFileBtn is 选择文件…; fail hears what went wrong.
func (u *UI) provFileBtn(p *pal, fail func(string)) {
	button(p, i18n.T("选择文件…", "Choose file…"), ctlPlain, ctlM).OnClick(func() { u.provPickFile(fail) })
}

// provFileIcon is 选择文件… as an icon at the end of the add bar's field.
func (u *UI) provFileIcon(p *pal, fail func(string)) ui.Element {
	// TODO(mygo 1.0): .Radius(p.r(7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key("file").Size(28, 28).Style(style.Justify(style.Center), style.Align(style.Center), style.Radius(p.r(7))).
		Label(i18n.T("选择文件…", "Choose file…")).Tooltip(i18n.T("上传 Clash 配置或节点文件", "Upload a Clash config or a file of nodes"))
	col := p.mute
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(p.hover)
		col = p.ink
	}
	return b.OnClick(func() { u.provPickFile(fail) }).Children(func() {
		// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(uploadIcon).Size(16, 16).Style(style.TextColor(col))
	})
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
func (u *UI) provAddBtn(p *pal, h float32, click func()) {
	adding := u.pending("add")
	label := i18n.T("添加", "Add")
	if adding {
		label = i18n.T("添加中…", "Adding…")
	}
	b := ui.ButtonBase().Label(i18n.T("添加", "Add")).Style(style.MinWidth(84))
	fg := ctlFrame(b, p, ctlPrimary, h)
	switch empty := strings.TrimSpace(u.prov.input) == ""; {
	case adding:
		// Busy: the toolkit's dimming would fade the shimmer that says so.
		b.Disabled(true).DimDisabled(false).Busy(true)
	case empty && p.console:
		// A dim block of a red theme color reads as an error: an outline.
		// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.AccessDisabled(true).Background(style.Color{}).BorderColor(p.hair)
		fg = p.mute
	case empty:
		fg = ctlOff(b, p)
	}
	b.OnClick(click).Children(func() {
		// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		shimmer(ctlWord(p, label, fg, 600), adding, p).Style(style.TextColor(fg))
	})
}

// provDetectLine says what the add bar's text will be added as, on a line
// of its own: the first run's field, which has the room.
func (u *UI) provDetectLine(p *pal) {
	text := strings.TrimSpace(u.prov.input)
	ui.Row().Style(style.Gap(6), style.Align(style.Baseline)).Children(func() {
		if text == "" {
			return // the placeholder says what goes in
		}
		kind, err := u.provDetect(text)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if err != nil {
			// TODO(mygo 1.0): .TextColor(p.warn) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(err.Error()).Style(style.FontSize(12), style.TextColor(p.warn))
			return
		}
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(i18n.T("将添加为", "Will add as")).Style(style.FontSize(12), style.TextColor(p.mute))
		// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(provKindWord(kind)).Style(style.FontSize(12), style.FontWeight(700), style.TextColor(p.ink))
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("· "+provDetectDetail(kind, provider.Unwrap(text))).Style(style.FontSize(12), style.TextColor(p.mute), style.MaxLines(1), style.Shrink(1))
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

func (u *UI) provSide(p *pal) {
	main, local, off := u.provListed()
	section := func(s string) {
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(s).Style(style.FontSize(10.5), style.FontWeight(600), style.LetterSpacing(1.2), style.TextColor(p.mute), style.Padding(12, 10, 4, 10), style.SingleLine(true))
	}
	// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("side").Style(style.Width(200), style.NoShrink(true), style.BorderColor(p.hair2), style.BorderWidth(0, 1, 0, 0)).Children(func() {
		ui.ScrollView().Key("list").Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Padding(10, 8, 12, 10), style.Gap(1)).Children(func() {
			u.provUpdateAll(p)
			for _, pv := range main {
				u.provItem(p, pv)
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(local) > 0 {
				if len(main) > 0 {
					// TODO(mygo 1.0): .Background(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Height(1), style.Margin(8, 10), style.Background(p.hair2))
				}
				section(i18n.T("本地节点", "LOCAL NODES"))
				for _, pv := range local {
					u.provItem(p, pv)
				}
			}
			if len(off) > 0 {
				section(i18n.T("已停用", "DISABLED"))
				for _, pv := range off {
					u.provItem(p, pv)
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
func (u *UI) provItem(p *pal, pv ProviderView) {
	list := u.snap.Providers
	if !tvMode() || len(list) < 2 {
		u.provEntry(p, pv)
		return
	}
	ui.Row().Key("tv:"+pv.ID).Style(style.Gap(4), style.Align(style.Center)).Children(func() {
		u.provEntry(p, pv).Style(style.Grow(1), style.Basis(0), style.MinWidth(0))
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
		u.tvMoves(p, "prov:"+pv.ID, pv.Name, up, down)
	})
}

// provEntry is provItem's own: the item, dragged to reorder.
func (u *UI) provEntry(p *pal, pv ProviderView) ui.Element {
	pr := &u.prov
	on := pr.open == pv.ID
	busy := u.provBusy(pv)
	// TODO(mygo 1.0): .Radius(p.r(8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key(pv.ID).Style(style.Direction(style.Vertical), style.Gap(5), style.Padding(8, 9), style.Radius(p.r(8)), style.Align(style.Stretch)).Label(pv.Name)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case on:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(p.hair2)
	case b.Hovered():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(p.hover)
	}
	sorts := len(u.snap.Providers) > 1
	mark := func() {}
	if sorts {
		mark = u.sortsProvider(p, b, pv.ID)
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
			handle = u.provHandle(b, pv.ID)
		}
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .Radius(p.r(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(u.provDot(p, pv, counts)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Size(7, 7).Style(style.Radius(p.r(4)), style.Background(u.provDot(p, pv, counts)), style.NoShrink(true))
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			name := ui.Text(pv.Name).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(p.ink), style.SingleLine(true), style.Grow(1), style.Basis(0), style.MinWidth(0))
			if !pv.Enabled {
				// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
				name.TextColor(p.mute)
			}
			shimmer(name, busy, p)
			left, col := provLeft(p, pv)
			// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(left).Style(style.FontSize(11.5), style.FontFeatures("tnum"), style.TextColor(col), style.NoWrap(true), style.NoShrink(true))
		})
		ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Padding(0, 0, 0, 15)).Children(func() {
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
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(word).Style(style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(p.mute), style.NoWrap(true), style.NoShrink(true))
			provStrip(p, counts, pv.Enabled)
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if sorts {
				// Under the dot, in the line's indent: shown when pointed
				// at, it says the list can be reordered, and where from.
				gc := style.Color{}
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				switch {
				case handle.Hovered() || handle.Dragging():
					gc = p.ink2
				case b.Hovered():
					gc = p.faint
				}
				ui.Box().Style(style.Position(style.Absolute), style.Left(-2), style.Top(0), style.Bottom(0), style.Width(10), style.Justify(style.Center)).IgnoreInput(true).AccessHidden(true).Children(func() { grip(gc, 10) })
				// Where the grip was: the strip keeps its length.
				ui.Box().Size(10, 10).Style(style.NoShrink(true))
			}
		})
	})
	return b
}

// provDot is a source's light: red for an error or no node answering,
// amber for a warning about its quota or slow nodes, green otherwise.
func (u *UI) provDot(p *pal, pv ProviderView, n provCount) style.Color {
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
func provLeft(p *pal, pv ProviderView) (string, style.Color) {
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
func provStrip(p *pal, n provCount, enabled bool) {
	// TODO(mygo 1.0): .Radius(p.r(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Height(3), style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(1), style.Radius(p.r(2)), style.Overflow(style.ClipX), style.Background(p.hair2)).Children(func() {
		if !enabled {
			return
		}
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i, part := range []struct {
			n   int
			col style.Color
		}{{n.good, p.good}, {n.slow, p.warn}, {n.bad, p.signal}, {n.untested, p.hair}} {
			if part.n > 0 {
				// TODO(mygo 1.0): .Grow(float32(part.n)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Grow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(part.col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Key(i).Style(style.Grow(float32(part.n)), style.Basis(0), style.Height(style.Fill), style.Background(part.col))
			}
		}
	})
}

// provDrag is a provider being dragged to another's place, by its id.
type provDrag string

// provHandle is what provider id's item b is dragged by: its left edge,
// the dot's column, as tall as the item. While it drags, the item fades
// where it was.
func (u *UI) provHandle(b ui.Element, id string) ui.Element {
	h := ui.Box().Key("handle").Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Bottom(0), style.Width(provHandleW), style.ZIndex(1), style.Cursor(style.CursorGrab)).Drag(provDrag(id)).Tooltip(i18n.T("拖动调整顺序，节点按这个顺序排列", "Drag to reorder; nodes are listed in this order")).AccessHidden(true)
	// TODO(mygo 1.0): Dragging() is gone: use .OnDragging(func(bool) { … })
	if h.Dragging() {
		b.Style(ui.LiveOpacity(.35))
		// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
		h.Cursor(style.CursorGrabbing)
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
func (u *UI) sortsProvider(p *pal, b ui.Element, id string) (mark func()) {
	// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if d, ok := ui.Drop[provDrag](b); ok && string(d) != id {
		u.moveProvider(string(d), id)
	}
	// TODO(mygo 1.0): ui.DragOver is gone: use el.OnDragOver(func(v T, over bool) { … })
	d, over := ui.DragOver[provDrag](b)
	return func() {
		if !over || string(d) == id {
			return
		}
		at := func(id string) int {
			return slices.IndexFunc(u.snap.Providers, func(pv ProviderView) bool { return pv.ID == id })
		}
		// TODO(mygo 1.0): .Background(p.accentLine) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		line := ui.Box().Key("drop").Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Height(2), style.Radius(1), style.Background(p.accentLine)).IgnoreInput(true).AccessHidden(true)
		if at(string(d)) < at(id) {
			// TODO(mygo 1.0): .Bottom is an attribute now: put s.Bottom(…) in the element's Style, given a signal or a function of the state
			line.Bottom(0)
		} else {
			// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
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

func (u *UI) provDetail(p *pal, pv ProviderView) {
	nodes := u.provNodesOf(pv.ID)
	u.provHeader(p, pv, nodes)
	// TODO(mygo 1.0): .Background(p.card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .BorderColor(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("body").Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Background(p.card), style.BorderColor(p.hair), style.BorderWidth(1, 0, 0, 0)).Children(func() {
		u.provTable(p, pv, nodes)
	})
}

// provHeader is the source's name, quota and when it was updated, its
// actions, and under them what it is and what needs saying about it.
func (u *UI) provHeader(p *pal, pv ProviderView, nodes []NodeView) {
	pr := &u.prov
	busy := u.provBusy(pv)
	ui.Column().Style(style.Gap(6), style.Padding(14, 26, 12, 26)).Children(func() {
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			// When the window is narrow, when it was updated goes under the
			// name rather than squeezing it.
			ui.Row().Style(style.Wrap(true), style.GapX(12), style.GapY(4), style.Align(style.Center), style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if pr.renaming == pv.ID {
					// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep pr.newName in a *ui.Signal and pass it
					// TODO(mygo 1.0): .Radius(p.r(7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(p.card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					in := ui.TextInput(&pr.newName).Key("rename").Style(style.Width(260), style.Padding(3, 8), style.Radius(p.r(7)), style.Background(p.card), style.BorderWidth(1), style.BorderColor(p.ink), style.FontSize(18), style.FontWeight(700)).Label(i18n.T("名称", "Name")).AutoFocus()
					// Enter keeps the name, as moving the focus away does;
					// Escape (the page's) goes back.
					// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
					// TODO(mygo 1.0): FocusLeft() is gone: run the code in .OnFocusLeave(func() { … })
					if in.Submitted() || in.FocusLeft() && pr.renaming == pv.ID {
						u.provRename(pv.ID, pr.newName)
					}
					// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(i18n.T("回车保存 · Esc 取消", "Enter to save · Esc to cancel")).Style(style.FontSize(11), style.TextColor(p.mute), style.NoWrap(true))
				} else {
					name := ui.ButtonBase().Key("name").Label(i18n.T("重命名", "Rename")).Tooltip(i18n.T("点击重命名", "Click to rename")).Style(style.Shrink(1), style.MinWidth(0), style.MaxWidth(340))
					name.OnClick(func() { pr.renaming, pr.newName = pv.ID, pv.Name }).Children(func() {
						// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						t := shimmer(disp(ui.Text(pv.Name), p).Style(style.FontSize(textPage), style.FontWeight(700), style.TextColor(p.ink), style.SingleLine(true)), busy, p)
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						if name.Hovered() {
							// TODO(mygo 1.0): .DottedUnderline is an attribute now: put s.DottedUnderline(…) in the element's Style, given a signal or a function of the state
							t.DottedUnderline()
						}
					})
				}
				u.provGauge(p, pv)
				u.provMeta(p, pv, busy)
			})
			u.provActions(p, pv, busy)
		})
		u.provLines(p, pv, nodes)
	})
}

// provGauge is the quota as a ring of what is left and the days to go;
// pressed, it opens the numbers.
func (u *UI) provGauge(p *pal, pv ProviderView) {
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
	// TODO(mygo 1.0): .Radius(p.r(99)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key("gauge").Style(style.Direction(style.Horizontal), style.Gap(6), style.Align(style.Center), style.Padding(3, 8, 3, 4), style.Radius(p.r(99)), style.NoShrink(true)).
		Label(i18n.T("剩余流量", "Data left")).Tooltip(i18n.T("剩余流量和到期时间", "Data left and expiry"))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() || pr.gauge {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(p.hover)
	}
	b.OnClick(func() { pr.gauge = !pr.gauge }).Children(func() {
		if us.Total > 0 {
			ui.Box().Size(20, 20).Style(style.NoShrink(true)).Draw(func(pt *ui.Painter, r ui.Rect) {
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
		// TODO(mygo 1.0): .TextColor(lcol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(left).Style(style.FontSize(13), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(lcol), style.NoWrap(true))
	})
	// TODO(mygo 1.0): ui.PopoverBase takes a signal in 1.0, not a pointer: keep pr.gauge in a *ui.Signal and pass it
	ui.PopoverBase(b, &pr.gauge, func(panel ui.Element) {
		panel.AttachTo(b, style.AnchorBottomStart, style.AnchorTopStart).Margin(6, 0, 0, 0).Padding(14, 16).Radius(p.r(12)).
			Background(p.sheet).Border(1, p.hair).Shadow(0, 8, 24, 0, style.RGBA(0, 0, 0, .14)).Width(250)
		ui.Column().Style(style.Gap(10)).Children(func() {
			if us.Total > 0 {
				ui.Row().Style(style.Gap(4), style.Align(style.Baseline)).Children(func() {
					// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					disp(ui.Text(fmtBytes(max(0, us.Total-used))), p).Style(style.FontSize(22), style.FontWeight(700), style.TextColor(p.ink), style.NoWrap(true))
					// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("/ "+fmtBytes(us.Total)).Style(style.FontSize(12), style.TextColor(p.mute), style.NoWrap(true))
				})
				// TODO(mygo 1.0): .Radius(p.r(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Height(4), style.Radius(p.r(2)), style.Background(p.hair)).Children(func() {
					// TODO(mygo 1.0): .Radius(p.r(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(style.Percent(frac*100)), style.Height(style.Fill), style.Radius(p.r(2)), style.Background(col))
				})
			}
			kv := func(k, v string, vc style.Color) {
				ui.Row().Style(style.Gap(12)).Children(func() {
					// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(k).Style(style.FontSize(12), style.TextColor(p.mute), style.NoWrap(true))
					ui.Spacer()
					ui.Text(v).Style(style.FontSize(12), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(vc), style.NoWrap(true))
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
	}).Key("gauge-pop")

}

// provMeta is when a subscription was updated and how often it updates by
// itself; what the others are needs no line.
func (u *UI) provMeta(p *pal, pv ProviderView, busy bool) {
	ui.Row().Style(style.Gap(6), style.Align(style.Center), style.NoShrink(true)).Children(func() {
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
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			shimmer(ui.Text(meta).Style(style.FontSize(12), style.TextColor(p.mute), style.NoWrap(true)), busy, p)
		}
		if pv.Kind == "subscription" {
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("·").Style(style.FontSize(12), style.TextColor(p.faint), style.NoShrink(true))
			u.provAuto(p, pv)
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
func (u *UI) provAuto(p *pal, pv ProviderView) {
	cur := provAutoWord(pv.AutoUpdateMinutes)
	mins, opts := provAutoOptions(pv)
	b := ui.ButtonBase().Key("auto").Label(i18n.T("自动更新", "Auto update"))
	col := ctlFrame(b, p, ctlPlain, ctlS)
	// TODO(mygo 1.0): .PaddingRight is an attribute now: put s.PaddingRight(…) in the element's Style, given a signal or a function of the state
	b.PaddingRight(ctlPadX(ctlS) - 2)
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(i18n.T("自动更新", "Auto-update")).Style(style.FontSize(12), style.TextColor(p.mute), style.NoWrap(true))
		ctlWord(p, cur, col, 600)
		chevron(p.mute, false)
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
func (u *UI) provActions(p *pal, pv ProviderView, busy bool) {
	id := pv.ID
	ui.Row().Style(style.Gap(8), style.Align(style.Center), style.NoShrink(true)).Children(func() {
		if pv.Enabled {
			switch pv.Kind {
			case "subscription":
				label := i18n.T("更新", "Update")
				// TODO(mygo 1.0): provBtn no longer takes a context: give the key to the element it makes with .Key
				b := u.provBtn(p, label, false)
				b.OnClick(func() {
					if u.app != nil && !busy {
						u.do(func() error { return u.app.updateProvider(bg(), id) })
					}
				})
			case "file":
				// TODO(mygo 1.0): provBtn no longer takes a context: give the key to the element it makes with .Key
				u.provBtn(p, i18n.T("重新读取", "Reload"), false).OnClick(func() {
					if u.app != nil && !busy {
						u.do(func() error { return u.app.reloadProvider(bg(), id) })
					}
				})
			}
		}
		if pv.Enabled && pv.Nodes > 0 {
			u.provTestBtn(p, pv)
		}
		if pv.Chain != nil {
			// TODO(mygo 1.0): provBtn no longer takes a context: give the key to the element it makes with .Key
			u.provBtn(p, i18n.T("修改入口和落地", "Change entry and landing"), false).OnClick(func() { u.provChainOpen(&pv) })
		}
		u.provMore(p, pv)
		on := pv.Enabled
		ui.Row().Key("enabled").Style(style.Gap(7), style.Align(style.Center), style.Margin(0, 0, 0, 4)).
			Tooltip(i18n.T("关掉就是停用：节点不参与路由组，设置都保留", "Off disables it: its nodes leave the route groups, its settings stay")).
			Children(func() {
				sw := toggle(p, &on).Label(i18n.T("启用", "Enabled"))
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
				// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(word).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.ink2), style.NoWrap(true))
			})
	})
}

// provMore is 更多: where the source comes from, whether its config's own
// routing is used (仅使用节点 or 使用其提供配置, the one in use ticked),
// 分享 and 删除.
func (u *UI) provMore(p *pal, pv ProviderView) {
	pr := &u.prov
	id := pv.ID
	r := pv.Routing
	// TODO(mygo 1.0): btnChevron no longer takes a context: give the key to the element it makes with .Key
	b := btnChevron(p, i18n.T("更多", "More"), false).Label(i18n.T("更多", "More"))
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
func (u *UI) provUseDialog(p *pal) {
	pr := &u.prov
	pv := u.providerView(pr.useID)
	if pv.ID == "" {
		pr.useOpen = false
	}
	rules, sets := len(u.shownSettings().Rules), len(u.snap.RuleSets)
	// TODO(mygo 1.0): ui.Modal takes a signal in 1.0, not a pointer: keep pr.useOpen in a *ui.Signal and pass it
	// TODO(mygo 1.0): ui.Modal is gone: use ui.Dialog(open, func(panel ui.Element) { … })
	ui.Modal(&pr.useOpen, func() {
		id := pv.ID
		ui.Column().Style(style.Gap(12), style.Width(dialogW(400))).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf(i18n.T("使用「%s」提供的配置？", "Use the config of “%s”?"), pv.Name).Style(style.FontSize(18), style.FontWeight(700), style.TextColor(p.ink), style.MaxLines(2))
			// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf(i18n.T("按它的 %d 个路由组、%d 条规则分流。你的 %d 条规则和 %d 个规则集会暂停，改回「仅使用节点」后恢复。", "Traffic is sorted by its %d route groups and %d rules. Your %d rules and %d rule sets pause until you go back to its nodes only."), pv.Routing.Groups, pv.Routing.Rules, rules, sets).
				Style(style.FontSize(12.5), style.LineHeight(1.45), style.TextColor(p.ink2))
			ui.Row().Style(style.Gap(8), style.Margin(4, 0, 0, 0)).Children(func() {
				ui.Spacer()
				// TODO(mygo 1.0): button no longer takes a context: give the key to the element it makes with .Key
				button(p, i18n.T("取消", "Cancel"), ctlPlain, ctlM).OnClick(func() { pr.useOpen = false })
				// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
				btn(p, i18n.T("确认使用", "Use it")).OnClick(func() {
					pr.useOpen, pr.offer = false, ""
					u.useRouting(id)
				})
			})
		})
	}).Key("use")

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
func (u *UI) provTestBtn(p *pal, pv ProviderView) {
	pr := &u.prov
	id := pv.ID
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if u.pending("test-provider:" + id) {
		b := ui.ButtonBase().Key("test").Label(i18n.T("停止", "Stop")).Busy(true)
		ctlFrame(b, p, ctlPlain, ctlS)
		b.OnClick(func() {
			if u.app != nil {
				go u.app.stopProviderTest(id)
			}
		}).Children(func() {
			// TODO(mygo 1.0): .Radius(p.r(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(p.signal) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Size(8, 8).Style(style.Radius(p.r(2)), style.Background(p.signal), style.NoShrink(true))
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			shimmer(p.word(i18n.T("停止", "Stop")).Style(style.FontSize(12), style.FontWeight(500), style.TextColor(p.ink), style.NoWrap(true)), true, p)
		})
		return
	}
	// TODO(mygo 1.0): btnChevron no longer takes a context: give the key to the element it makes with .Key
	b := btnChevron(p, i18n.T("测速", "Test"), false).Tooltip(provTestTip(pv))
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
func (u *UI) provLines(p *pal, pv ProviderView, nodes []NodeView) {
	// Where it comes from is in 更多; a composite node's line says what it
	// is made of and the entry now.
	if pv.Chain != nil {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(provKindWord(pv.Kind)+" · "+chainLine(pv.Chain)).Style(style.FontSize(11.5), style.TextColor(p.mute), style.SingleLine(true), style.Shrink(1))
			now := "—"
			for _, n := range nodes {
				if n.Entry != "" {
					now = n.Entry
				}
			}
			ui.Row().Style(style.Gap(4), style.Align(style.Baseline), style.NoShrink(true)).Tooltip(i18n.T("新连接从这个节点进；已经打开的连接还走它们打开时的入口", "New connections go in by this node; open ones keep the entry they were opened with")).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(i18n.T("当前入口", "Current entry")).Style(style.FontSize(11.5), style.TextColor(p.mute), style.NoWrap(true))
				// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(now).Style(style.FontSize(11.5), style.FontWeight(600), style.TextColor(p.ink2), style.NoWrap(true))
			})
		})
	}
	if pv.Error != "" {
		// TODO(mygo 1.0): .TextColor(p.signal) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(pv.Error).Style(style.FontSize(11.5), style.TextColor(p.signal), style.MaxLines(2))
	}
	u.provRouting(p, pv, false)
	provDialers(p, pv, nodes)
	if pv.Enabled && pv.NamesUnresolved {
		// TODO(mygo 1.0): .TextColor(p.signal) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(i18n.T("节点域名未解析", "Node names not resolved")).Key("names").Style(style.FontSize(11.5), style.TextColor(p.signal), style.NoWrap(true)).
			Tooltip(i18n.T("失败的节点大多是域名没有解析出来，可能要用这个 Provider 自己的 DNS：在 设置 › DNS › 节点域名策略 里为这些域名指定它的服务器",
				"Most of the failed nodes' names did not resolve, so they may need this Provider's own DNS: give them its server in Settings › DNS › Policy for node names"))
	}
}

// provDeleteDialog is 删除's question: what goes with the source, what it
// does to the routes, and that 启用 off only sets it aside.
func (u *UI) provDeleteDialog(p *pal) {
	pr := &u.prov
	pv := u.providerView(pr.delID)
	if pv.ID == "" {
		pr.delOpen = false
	}
	// TODO(mygo 1.0): ui.Modal takes a signal in 1.0, not a pointer: keep pr.delOpen in a *ui.Signal and pass it
	// TODO(mygo 1.0): ui.Modal is gone: use ui.Dialog(open, func(panel ui.Element) { … })
	ui.Modal(&pr.delOpen, func() {
		id := pv.ID
		ui.Column().Style(style.Gap(12), style.Width(dialogW(400))).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf(i18n.T("删除「%s」？", "Delete “%s”?"), pv.Name).Style(style.FontSize(18), style.FontWeight(700), style.TextColor(p.ink), style.MaxLines(2))
			// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf(i18n.T("它的 %s会一起移除，删除后要重新添加才能找回。只想暂时不用，关掉「启用」就行。", "Its %s go with it, and only adding it again brings them back. To set it aside for now, turn “Enabled” off."), nodesCount(pv.Nodes)).
				Style(style.FontSize(12.5), style.LineHeight(1.45), style.TextColor(p.ink2))
			var hits []string
			for _, r := range u.snap.Routes {
				if r.Node != "" && providerOf(r.Node) == id {
					hits = append(hits, fmt.Sprintf(i18n.T("「%s」正在用它的 %s，会换到别的节点", "“%s” uses its %s and will move to another node"), r.Name, u.nodeDisplay(r.Node)))
				}
			}
			if pv.Routing.InUse {
				hits = append(hits, i18n.T("正在使用它的路由组，删除后改回 Bowel 路由", "Its route groups are in use; deleting goes back to Bowel's routing"))
			}
			// TODO(mygo 1.0): .Radius(p.r(8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Gap(5), style.Padding(10, 12), style.Radius(p.r(8)), style.Background(p.hair2)).Children(func() {
				if len(hits) == 0 {
					// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(i18n.T("没有路由组正在用它的节点，删除不影响现在的流量。", "No route group uses its nodes now; deleting doesn't change current traffic.")).Style(style.FontSize(12), style.TextColor(p.mute))
					return
				}
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(i18n.T("会影响", "This affects")).Style(style.FontSize(10.5), style.FontWeight(600), style.LetterSpacing(.8), style.TextColor(p.mute))
				for i, h := range hits {
					// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(h).Key(i).Style(style.FontSize(12), style.TextColor(p.ink))
				}
			})
			ui.Row().Style(style.Gap(8), style.Margin(4, 0, 0, 0)).Children(func() {
				ui.Spacer()
				// TODO(mygo 1.0): button no longer takes a context: give the key to the element it makes with .Key
				button(p, i18n.T("取消", "Cancel"), ctlPlain, ctlM).OnClick(func() { pr.delOpen = false })
				// TODO(mygo 1.0): button no longer takes a context: give the key to the element it makes with .Key
				button(p, i18n.T("删除", "Delete"), ctlDangerArmed, ctlM).OnClick(func() {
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
	}).Key("delete")

}

// provBtn is btn, or a danger one.
func (u *UI) provBtn(p *pal, label string, danger bool) ui.Element {
	if danger {
		return button(p, label, ctlDangerArmed, ctlS)
	}
	return button(p, label, ctlPlain, ctlS)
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

func (u *UI) provEmpty(p *pal) {
	c := ui.Current()
	if u.tvEmpty(p) { // a TV: from a phone (ui_tv.go)
		return
	}
	ui.Column().Style(style.Gap(6), style.Padding(30, 0, 0, 0), style.MaxWidth(720)).Children(func() {
		// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		disp(ui.Text(i18n.T("还没有节点来源", "No node sources yet")), p).Style(style.FontSize(textPage), style.FontWeight(700), style.TextColor(p.ink))
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(i18n.T("粘贴到上面，回车添加。", "Paste one above and press Enter to add it.")).Style(style.FontSize(13), style.TextColor(p.mute))
		ui.Column().Style(style.Margin(18, 0, 0, 0)).Children(func() {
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
					// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
					w, _ := c.MeasureText(0, ui.Span{Text: k[0], Style: style.Of(style.Font(face), style.FontSize(18), style.FontWeight(700))})
					kw = max(kw, w+3)
				}
			}
			for _, k := range kinds {
				// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Gap(18), style.Padding(14, 0), style.BorderColor(p.hair2), style.Align(style.Start), style.BorderWidth(1, 0, 0, 0)).Children(func() {
					// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					disp(ui.Text(k[0]), p).Style(style.FontSize(18), style.FontWeight(700), style.TextColor(p.ink), style.Width(kw), style.NoShrink(true))
					ui.Column().Style(style.Gap(6), style.Grow(1), style.Basis(0)).Children(func() {
						// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(k[1]).Style(style.FontSize(12.5), style.TextColor(p.ink2))
						// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(k[2]).Style(style.Font("SF Mono, Menlo"), style.FontSize(11.5), style.TextColor(p.mute))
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
