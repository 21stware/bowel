package main

// The first run: a window opened with no node sources shows this instead of
// the tabs, in two steps. 添加节点 takes what the Provider page's add bar
// takes; once a source is there, 接管流量 offers the two ways of taking over.
// Taking over, or skipping a step, leaves for the board. It is decided once,
// as the window opens (openWindow): deleting the last source later stays on
// the Provider page.
//
// The right of the window is the app's icon at the size of the window: the
// theme color, and the logo's line across it. It draws itself in, carries a
// band of light while a source is added, and then wears the flags of where
// the nodes are.

import (
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
)

// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
type setupUI struct {
	on bool // the window shows it

	err    string // why adding failed
	errFor string // the text it failed on: edited, the error goes

	drawing bool      // the line has begun to draw itself
	card    ui.Handle // the paste card, whose border follows the focus
}

// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
var setupLeave = ui.ElementTransition{Animation: &motion, Exit: &ui.Motion{Opacity: 0}}

// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
// A step arrives from a little below, as the next page of the same thing.
var setupStep = ui.ElementTransition{Animation: &motion,
	Enter: &ui.Motion{Opacity: 0, Y: 14}, Exit: &ui.Motion{Opacity: 0, Y: -8}}

// setupTick ends the first run when traffic is taken over: there is nothing
// left to set up.
func (u *UI) setupTick() {
	if u.setup.on && len(u.snap.Providers) > 0 && u.snap.Takeover.On {
		u.setup.on = false
		u.page = "home"
	}
}

func (u *UI) setupLeave() {
	u.setup.on = false
	u.page = "home"
}

func (u *UI) setupPage(p *pal) {
	c := ui.Current()
	u.provCameraTick()
	ready := len(u.snap.Providers) > 0
	if !ready {
		u.provPaste()
	}
	fill, line := setupColors(p)
	// A phone's width has no room for the art beside the steps, nor has a
	// tablet held upright (the art's 44% leaves its steps under 360 DIPs,
	// and the art then covered 添加): the steps take the screen, below the
	// bar with 设置.
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w, h := c.Size()
	narrow := onPhone() || (w > 0 && (w < 820 || h > w))
	pt, pr, pb, pl := float32(64), float32(56), float32(28), float32(64)
	if onPhone() {
		pt, pr, pb, pl = 72, 20, 24, 20
	} else if narrow {
		pt, pr, pb, pl = 72, 48, 28, 48
	}
	ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Children(func() {
		ui.Box().Key("steps").Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
			// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
			step := ui.Column().Key(ready).Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Padding(pt, pr, pb, pl)).Transition(setupStep)
			step.Children(func() {
				ui.Column().Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Justify(style.Center)).Children(func() {
					if ready {
						u.setupReady(p)
					} else {
						u.setupAdd(p)
					}
				})
				u.setupFoot(p, ready)
			})
		})
		if !narrow {
			u.setupArt(p, fill, line, ready)
		}
	})
	if narrow { // 设置 is on paper, not on the art
		line = p.ink2
	}
	u.setupBar(p, line)
	u.provCameraDialog(p)
}

// setupColors are the icon's: the theme color as chosen, not the darker one
// that reads as a line on paper, and whichever of near-black and white shows
// on it. With no theme color, ink and paper.
func setupColors(p *pal) (fill, line style.Color) {
	if p.accentOf == "ink" || !settings.ValidAccent(p.accentOf) {
		return p.ink, p.paper
	}
	fill, line = style.Hex(p.accentOf), style.Hex("#171615")
	if white := style.Hex("#ffffff"); contrast(white, fill) > contrast(line, fill) {
		line = white
	}
	return fill, line
}

// setupBar is the window's top edge, to drag it by, with 设置 over the art.
func (u *UI) setupBar(p *pal, line style.Color) {
	c := ui.Current()
	// TODO(mygo 1.0): c.TitleBar() returns a ui.Reader[ui.TitleBar] in 1.0: read it with Get in a binding to follow it
	bar := c.TitleBar()
	q := *p
	q.ink2, q.hair2 = line, line.Alpha(.12)
	// TODO(mygo 1.0): .Height(max(bar.Height, 50)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(bar.Right + 16) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("bar").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Height(max(bar.Height, 50)), style.Padding(0, bar.Right+16, 0, bar.Left+14), style.Justify(style.End), style.Align(style.Center)).DragWindow().
		Children(func() { u.settingsButton(&q) })
}

// setupTitle is a step's words: who is speaking, the headline, and a line.
func setupTitle(p *pal, kick, title, lede string) {
	kicker(p, kick)
	size, track := float32(52), float32(-1.1)
	if onPhone() { // 52 takes a phone's width for three characters a line
		size, track = 34, -.6
	}
	// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	disp(ui.Text(title), p).Style(style.FontSize(size), style.FontWeight(700), style.LetterSpacing(track), style.TextColor(p.ink), style.Margin(12, 0, 0, 0), style.Balance(true)).ContentTransition(morphText)
	// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(lede).Style(style.FontSize(15), style.TextColor(p.ink2), style.Margin(12, 0, 0, 0))
}

// ---- Step one: a source ----

func (u *UI) setupAdd(p *pal) {
	setupTitle(p, i18n.T("欢迎使用 Bowel", "Welcome to Bowel"),
		i18n.T("为开发者，一通到底", "For developers. All the way through."),
		i18n.T("添加一个节点来源，就可以开始使用。", "Add a source of nodes to get started."))
	u.setupCard(p)
	u.setupNote(p)
}

// setupCard is the add bar at the size of the page: the text, and under it
// the other ways in and 添加.
func (u *UI) setupCard(p *pal) {
	s := &u.setup
	// TODO(mygo 1.0): .Radius(p.r(14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(p.card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
	card := ui.Column().Key("card").Bind(&s.card).Style(style.Margin(28, 0, 0, 0), style.Radius(p.r(14)), style.Background(p.card), style.BorderWidth(1), style.BorderColor(p.hair), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}, Colors: true}))
	if s.card.FocusWithin() {
		// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
		card.BorderColor(p.ink)
	}
	card.Children(func() {
		u.provField(p, func(in string) { u.provSubmit(in, u.setupFail) }).
			Lines(4, 7).Style(style.Padding(15, 18, 6, 18), style.FontSize(14))
		ways := func() {
			u.provScanBtn(p)
			u.provFileBtn(p, u.setupFail)
			u.tvSetupBtn(p) // Android's 从手机发送链接 (ui_tv.go)
		}
		add := func() { u.provAddBtn(p, ctlM, func() { u.provSubmit(u.prov.input, u.setupFail) }) }
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if onPhone() {
			// A phone's width has no room for the ways in and 添加 on one
			// line: the ways wrap, and 添加 has the line under them.
			ui.Row().Style(style.Wrap(true), style.Gap(8), style.Padding(4, 10, 0, 12), style.Align(style.Center)).Children(ways)
			ui.Row().Style(style.Padding(8, 10, 10, 12)).Children(func() {
				ui.Spacer()
				add()
			})
			return
		}
		ui.Row().Style(style.Gap(8), style.Padding(4, 10, 10, 12), style.Align(style.Center)).Children(func() {
			ways()
			ui.Spacer()
			add()
		})
	})
}

// setupNote says what the text will be added as, or why it could not be. Its
// room is kept, so that the card stays put as the words come and go.
func (u *UI) setupNote(p *pal) {
	s := &u.setup
	ui.Column().Style(style.Margin(10, 2, 0, 2), style.MinHeight(36)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if s.err != "" && s.errFor == strings.TrimSpace(u.prov.input) {
			// TODO(mygo 1.0): .TextColor(p.signal) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(s.err).Style(style.FontSize(12), style.TextColor(p.signal), style.MaxLines(2), style.Ellipsis("…")).Tooltip(s.err)
			return
		}
		u.provDetectLine(p)
	})
}

// setupFail keeps what went wrong under the card: from any goroutine.
func (u *UI) setupFail(msg string) {
	if u.win == nil {
		return
	}
	u.win.Update(func() {
		u.setup.err, u.setup.errFor = msg, strings.TrimSpace(u.prov.input)
	})
}

// ---- Step two: taking over ----

func (u *UI) setupReady(p *pal) {
	pv := u.snap.Providers[0]
	n := pv.Nodes
	shown := 0
	for _, nd := range u.snap.Nodes {
		if nd.Provider == pv.ID {
			shown++
		}
	}
	n = max(n, shown)
	title := i18n.T("来源已添加", "Source added")
	if n > 0 {
		title = nodesCount(n) + i18n.T("已就绪", " ready")
	}
	setupTitle(p, i18n.T("来自 ", "From ")+pv.Name, title,
		i18n.T("选择 Bowel 接管流量的方式，之后可以随时更改。", "Choose how Bowel takes over traffic. You can change this anytime."))
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if pv.Error != "" {
		// TODO(mygo 1.0): .TextColor(p.signal) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(pv.Error).Style(style.FontSize(12), style.TextColor(p.signal), style.MaxLines(2), style.Margin(10, 0, 0, 0))
	}
	// A complete config is asked about here too: someone who added one for
	// its routing would otherwise leave this page on bowel's.
	ui.Column().Key("routing").Style(style.Margin(10, 0, 0, 0)).Children(func() { u.provRouting(p, pv, true) })
	u.provUseDialog(p) // 使用它们 asks there before pausing the rules
	ui.Column().Style(style.Gap(10), style.Margin(28, 0, 0, 0)).Children(func() {
		if onAndroid { // no system proxy there: the VPN is the one way in
			u.choice(p, "tun", "VPN", i18n.T("所有应用 · 首次需要在系统弹窗里允许", "All apps · Allow it in the system dialog the first time"))
			return
		}
		u.entryChoices(p)
	})
}

// ---- The foot: where you are, and the way out ----

func (u *UI) setupFoot(p *pal, ready bool) {
	word, skip := i18n.T("添加节点", "Add nodes"), i18n.T("稍后再添加", "Add one later")
	if ready {
		word, skip = i18n.T("接管流量", "Take over traffic"), i18n.T("暂不接管，先进入主界面", "Not now, open the main window")
	}
	ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
		for i := range 2 {
			col := p.hair
			if i == 0 || ready {
				col = p.accentLine
			}
			// TODO(mygo 1.0): .Radius(p.r(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Key(i).Size(26, 3).Style(style.Radius(p.r(2)), style.Background(col))
		}
		kicker(p, word).Style(style.Margin(0, 0, 0, 4), style.NoWrap(true))
		ui.Spacer()
		b := ui.ButtonBase().Key("skip").Style(style.Padding(5, 6), style.Margin(-5, -6)).Label(skip)
		col := p.mute
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if b.Hovered() {
			col = p.ink
		}
		b.OnClick(u.setupLeave).Children(func() {
			// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(skip).Style(style.FontSize(12.5), style.FontWeight(500), style.TextColor(col), style.NoWrap(true))
		})
	})
}

// ---- The art ----

// setupFlags are the pictures of the first few places the nodes are in.
func (u *UI) setupFlags() []*ui.SVG {
	const most = 7
	var out []*ui.SVG
	seen := map[string]bool{}
	for _, n := range u.snap.Nodes {
		cc := countryCode(nodeFlag(n))
		if cc == "" || seen[cc] {
			continue
		}
		seen[cc] = true
		if pic := flagSVG(cc); pic != nil {
			out = append(out, pic)
			if len(out) == most {
				break
			}
		}
	}
	return out
}

func (u *UI) setupArt(p *pal, fill, line style.Color, ready bool) {
	s := &u.setup
	box := ui.Box().Key("art").Style(style.Width(style.Percent(44)), style.NoShrink(true), style.Background(fill)).AccessHidden(true)
	if !s.drawing {
		// TODO(mygo 1.0): animations keyed on an element are gone: Jump, Velocity and Settled are methods of the *ui.Animated made once (see docs/ui/migration.md#animation)
		box.Jump("draw", 0)
		s.drawing = true
	}
	drawIn := motion
	drawIn.Duration = 1500 * time.Millisecond
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	k := box.AnimateTo("draw", 1, drawIn)
	beads := motion
	beads.Duration = 900 * time.Millisecond
	worn := box.AnimateTo("beads", map[bool]float32{false: 0, true: 1}[ready], beads)
	flow := float32(-1)
	if u.pending("add") {
		// TODO(mygo 1.0): animations keyed on an element are gone: ui.Loop(period, ease), made once (see docs/ui/migration.md#animation)
		flow = box.Loop("flow", 1500*time.Millisecond, ui.Linear)
	}
	flags := u.setupFlags()
	box.Draw(func(pt *ui.Painter, r ui.Rect) { setupDraw(pt, r, line, k, flow, worn, flags) })
}

// setupDraw paints the logo's line in r, k of it drawn. While flow is not
// negative the line goes quiet and a band runs along it, at flow of its
// length. flags sit in the line, spread along it, worn of the way grown.
func setupDraw(pt *ui.Painter, r ui.Rect, line style.Color, k, flow, worn float32, flags []*ui.SVG) {
	s := min(r.W/194, r.H/188) * .72
	ox, oy := r.X+(r.W-200*s)/2, r.Y+(r.H-200*s)/2
	trace := func() *ui.Path {
		var path ui.Path
		path.MoveTo(ox+float32(logoPoints[0])*s, oy+float32(logoPoints[1])*s)
		for i := 2; i+1 < len(logoPoints); i += 2 {
			path.LineTo(ox+float32(logoPoints[i])*s, oy+float32(logoPoints[i+1])*s)
		}
		return &path
	}
	width := logoWidth * s
	if flow >= 0 {
		pt.StrokePath(trace().Trim(0, k), width, line.Alpha(.28))
		pt.StrokePath(trace().Trim(max(0, flow*1.3-.3), min(k, flow*1.3)), width, line)
	} else {
		pt.StrokePath(trace().Trim(0, k), width, line)
	}
	// One after another, down the line.
	points := len(logoPoints) / 2
	for i, pic := range flags {
		g := max(0, min(1, worn*float32(len(flags))-float32(i)))
		if g <= 0 {
			break
		}
		at := (i + 1) * (points - 1) / (len(flags) + 1)
		x, y := ox+float32(logoPoints[2*at])*s, oy+float32(logoPoints[2*at+1])*s
		d := width * .82 * g
		pt.Image(pic, ui.Rect{X: x - d/2, Y: y - d/2, W: d, H: d}, ui.Contain)
	}
}
