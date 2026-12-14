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
	"math"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
)

type setupUI struct {
	on *ui.Signal[bool] // the window shows it

	// err is why adding failed, and the text it failed on: edited, the
	// error goes.
	err *ui.Signal[setupErr]

	// add is the first step's 添加, where a remote's left from 设置 goes
	// back to (setupBar).
	add ui.Element
}

type setupErr struct{ msg, input string }

func newSetupUI() setupUI {
	return setupUI{on: ui.NewSignal(false), err: ui.NewSignal(setupErr{})}
}

// setupLeaves is the first run's way out: it fades off what it covered.
var setupLeaves = style.Of(style.Exit(style.Opacity(0)), ui.Animate(&ui.Transition{Animation: motion, Opacity: true}))

// setupStep: a step arrives from a little below, as the next page of the
// same thing.
var setupStep = style.Of(style.Enter(style.Opacity(0), style.Y(14)), style.Exit(style.Opacity(0), style.Y(-8)),
	ui.Animate(&ui.Transition{Animation: motion, Opacity: true, Pose: true}))

func (u *UI) setupLeave() {
	u.setup.on.Set(false)
	u.page.Set("home")
}

// setupReadyNow says whether a source is there, the second step's, followed.
func (u *UI) setupReadyNow() bool { return len(u.snap.Get().Providers) > 0 }

func (u *UI) setupPage(p *pal) {
	c := ui.Current()
	// Traffic taken over ends the first run: there is nothing left to set up.
	ui.Watch(func() bool { s := u.snap.Get(); return len(s.Providers) > 0 && s.Takeover.On }, func(done, _ bool) {
		if done {
			u.setupLeave()
		}
	})
	ui.Show(func() bool { return !u.setupReadyNow() }, u.provPaste)
	fill, line := setupColors(p)
	// A phone's width has no room for the art beside the steps, nor has a
	// tablet held upright (the art's 44% leaves its steps under 360 DIPs,
	// and the art then covered 添加): the steps take the screen, below the
	// bar with 设置.
	narrow := func() bool {
		sz := c.Size().Get()
		return onPhone() || (sz.Width > 0 && (sz.Width < 820 || sz.Height > sz.Width))
	}
	pads := func() [4]float32 {
		switch {
		case onPhone():
			return [4]float32{72, 20, 24, 20}
		case narrow():
			return [4]float32{72, 48, 28, 48}
		}
		return [4]float32{64, 56, 28, 64}
	}
	ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Children(func() {
		ui.Box().Key("steps").Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
			ui.DynamicOn(u.setupReadyNow, func(ready bool) {
				ui.Column().Key(ready).Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill),
					style.PaddingTop(func() float32 { return pads()[0] }), style.PaddingRight(func() float32 { return pads()[1] }),
					style.PaddingBottom(func() float32 { return pads()[2] }), style.PaddingLeft(func() float32 { return pads()[3] }), setupStep).
					Children(func() {
						// In the middle of the room over the foot; taller than
						// it (the keyboard up, a long paste), it scrolls.
						room := ui.ScrollView().Key("room").Style(style.Grow(1), style.Basis(0), style.MinHeight(0))
						roomSize := room.Size()
						room.Children(func() {
							ui.Column().Style(style.NoShrink(true), style.Justify(style.Center), style.MinHeight(func() float32 { return roomSize.Get().Height })).Children(func() {
								if ready {
									u.setupReady(p)
								} else {
									u.setupAdd(p)
								}
							})
						})
						u.setupFoot(p, ready)
					})
			})
		})
		ui.Show(func() bool { return !narrow() }, func() { u.setupArt(p, fill, line) })
	})
	// 设置 is on paper, not on the art, where the steps take the screen.
	u.setupBar(p, func() style.Color {
		if narrow() {
			return p.ink2
		}
		return line
	})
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

// setupBar is the window's top edge, to drag it by, with 设置 over the art
// (line, the color on it, followed).
func (u *UI) setupBar(p *pal, line func() style.Color) {
	c := ui.Current()
	// The settings button is made in line's color: made anew as it
	// changes, with the window's width.
	ui.Row().Key("bar").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0),
		style.Height(func() float32 { return max(c.TitleBar().Get().Height, 50) }),
		style.PaddingRight(func() float32 { return c.TitleBar().Get().Right + 16 }),
		style.PaddingLeft(func() float32 { return c.TitleBar().Get().Left + 14 }),
		style.Justify(style.End), style.Align(style.Center)).DragWindow().
		Children(func() {
			ui.DynamicOn(line, func(col style.Color) {
				q := *p
				q.ink2, q.hair2 = col, col.Alpha(.12)
				b := u.settingsButton(&q)
				if tvMode() {
					// Left from 设置, alone at the top right, goes back to
					// 添加, whose right comes to it, not to the text box
					// nearer to it by where things are.
					b.OnKey(func(k ui.KeyEvent) bool {
						if k.Key != ui.KeyLeft || k.Mods != 0 || !u.setup.add.Valid() {
							return false
						}
						u.setup.add.Focus()
						return true
					})
				}
			})
		})
}

// setupTitle is a step's words: who is speaking, the headline, and a line.
// kick and title are values or bindings.
func setupTitle[K, T string | func() string](p *pal, kick K, title T, lede string) {
	p.wordOf(strOf(kick)).Style(style.FontSize(textLabel), style.FontWeight(600), style.LetterSpacing(trackKicker), style.TextColor(p.mute)) // kicker's
	// 52 takes a phone's width for three characters a line. Followed: a
	// phone's window may come to its width after the page is built.
	size := func() float32 { return map[bool]float32{false: 52, true: 34}[onPhone()] }
	track := func() float32 { return map[bool]float32{false: -1.1, true: -.6}[onPhone()] }
	disp(ui.Text(strOf(title)), p).Style(style.FontSize(size), style.FontWeight(600), style.LetterSpacing(track), style.TextColor(p.ink), style.Margin(12, 0, 0, 0), style.Balance(true)).ContentTransition(morphText)
	ui.Text(lede).Style(style.FontSize(textRow), style.TextColor(p.ink2), style.Margin(12, 0, 0, 0))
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
	var card ui.Element
	card = ui.Column().Key("card").Ref(&card).Style(style.Margin(28, 0, 0, 0), style.Radius(p.r(radiusLarge)), style.Background(p.card), style.BorderWidth(1), style.BorderColor(p.hair),
		style.FocusWithin(style.BorderColor(p.ink)), colorsFade())
	card.Children(func() {
		// Taller than the add bar's: four lines to seven.
		u.provField(p, func(in string) { u.provSubmit(in, u.setupFail) }).
			Lines(4, 7).Style(style.Padding(15, 18, 6, 18), style.FontSize(textRow))
		ways := func() {
			u.provScanBtn(p)
			u.provFileBtn(p, u.setupFail)
			u.tvSetupBtn(p) // Android's 从手机发送链接 (ui_tv.go)
		}
		add := func() { u.provAddBtn(p, ctlM, &u.setup.add, func() { u.provSubmit(u.prov.input.Peek(), u.setupFail) }) }
		ui.Show(onPhone, func() {
			// A phone's width has no room for the ways in and 添加 on one
			// line: the ways wrap, and 添加 has the line under them.
			ui.Row().Style(style.Wrap(true), style.Gap(8), style.Padding(4, 10, 0, 12), style.Align(style.Center)).Children(ways)
			ui.Row().Style(style.Padding(8, 10, 10, 12)).Children(func() {
				ui.Spacer()
				add()
			})
		}, func() {
			ui.Row().Style(style.Gap(8), style.Padding(4, 10, 10, 12), style.Align(style.Center)).Children(func() {
				ways()
				ui.Spacer()
				add()
			})
		})
	})
}

// setupErrNow is why adding the text in the add bar failed, "" when it
// didn't, or it has been edited since.
func (u *UI) setupErrNow() string {
	e := u.setup.err.Get()
	if e.msg == "" || e.input != strings.TrimSpace(u.prov.input.Get()) {
		return ""
	}
	return e.msg
}

// setupNote says what the text will be added as, or why it could not be. Its
// room is kept, so that the card stays put as the words come and go.
func (u *UI) setupNote(p *pal) {
	ui.Column().Style(style.Margin(10, 2, 0, 2), style.MinHeight(36)).Children(func() {
		ui.Show(func() bool { return u.setupErrNow() != "" }, func() {
			ui.Text(u.setupErrNow).Style(style.FontSize(textMeta), style.TextColor(p.signal), style.MaxLines(2), style.Ellipsis("…")).Tooltip(u.setupErrNow)
		}, func() { u.provDetectLine(p) })
	})
}

// setupFail keeps what went wrong under the card: from any goroutine.
func (u *UI) setupFail(msg string) {
	if u.win == nil {
		return
	}
	u.win.Update(func() {
		u.setup.err.Set(setupErr{msg, strings.TrimSpace(u.prov.input.Peek())})
	})
}

// ---- Step two: taking over ----

func (u *UI) setupReady(p *pal) {
	first := func() ProviderView {
		if ps := u.snap.Get().Providers; len(ps) > 0 {
			return ps[0]
		}
		return ProviderView{}
	}
	title := func() string {
		pv := first()
		n := pv.Nodes
		shown := 0
		for _, nd := range u.snap.Get().Nodes {
			if nd.Provider == pv.ID {
				shown++
			}
		}
		if n = max(n, shown); n > 0 {
			return nodesCount(n) + i18n.T("已就绪", " ready")
		}
		return i18n.T("来源已添加", "Source added")
	}
	setupTitle(p, func() string { return i18n.T("来自 ", "From ") + first().Name }, title,
		i18n.T("选择 Bowel 接管流量的方式，之后可以随时更改。", "Choose how Bowel takes over traffic. You can change this anytime."))
	ui.Show(func() bool { return first().Error != "" }, func() {
		ui.Text(func() string { return first().Error }).Style(style.FontSize(textMeta), style.TextColor(p.signal), style.MaxLines(2), style.Margin(10, 0, 0, 0))
	})
	// A complete config is asked about here too: someone who added one for
	// its routing would otherwise leave this page on bowel's. Made anew as
	// what the line says changes: the source, its routing, the question.
	type routingLine struct {
		id      string
		r       ProviderRouting
		on, ask bool
	}
	ui.Column().Key("routing").Style(style.Margin(10, 0, 0, 0)).Children(func() {
		ui.DynamicOn(func() routingLine {
			pv := first()
			return routingLine{pv.ID, pv.Routing, pv.Enabled, u.prov.offer.Get() == pv.ID}
		}, func(routingLine) { u.provRouting(p, ui.Untrack(first), true) })
	})
	u.provUseDialog(p) // 使用它们 asks there before pausing the rules
	ui.Column().Style(style.Gap(10), style.Margin(28, 0, 0, 0)).Children(func() {
		if onMobile { // no system proxy on a phone: the VPN is the one way in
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
			ui.Box().Key(i).Style(style.Width(26), style.Height(3), style.Radius(p.r(radiusMark)), style.Background(col))
		}
		kicker(p, word).Style(style.Margin(0, 0, 0, 4), style.NoWrap(true))
		ui.Spacer()
		ui.ButtonBase().Key("skip").Group().Style(style.Padding(5, 6), style.Margin(-5, -6)).Label(skip).OnClick(u.setupLeave).Children(func() {
			ui.Text(skip).Style(style.FontSize(textBody), style.FontWeight(500), style.TextColor(p.mute), style.NoWrap(true))
		})
	})
}

// ---- The art ----

// setupFlags are the pictures of the first few places the nodes are in.
func setupFlags(nodes []NodeView) []*ui.SVG {
	const most = 7
	var out []*ui.SVG
	seen := map[string]bool{}
	for _, n := range nodes {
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

// setupArt is the window's right: the icon at its size, which draws its
// line in once, carries a band while a source is added, and wears the
// flags of the nodes once there are some.
func (u *UI) setupArt(p *pal, fill, line style.Color) {
	box := ui.Box().Key("art").Style(style.Width(style.Percent(44)), style.NoShrink(true), style.Background(fill)).AccessHidden(true)
	drawIn := motion
	drawIn.Duration = 1500 * time.Millisecond
	k := animateIn(0, 1, drawIn)
	beads := motion
	beads.Duration = 900 * time.Millisecond
	worn := ui.AnimateTo(func() float32 {
		if u.setupReadyNow() {
			return 1
		}
		return 0
	}, beads)
	adding := func() bool { return u.pending("add") }
	flags := ui.NewMemoFunc(func() []*ui.SVG { return setupFlags(u.snap.Get().Nodes) }, slices.Equal)
	// The band runs while a source is being added, from where it starts.
	var flow *ui.Animated
	ui.Show(adding, func() {
		flow = ui.Loop(1500*time.Millisecond, ui.Linear)
		ui.OnCleanup(func() { flow = nil })
		ui.Effect(func() { flow.Get(); box.Repaint() })
	})
	ui.Effect(func() { k.Get(); worn.Get(); flags.Get(); box.Repaint() })
	box.Draw(func(pt *ui.Painter, r ui.Rect) {
		f := float32(-1)
		if flow != nil {
			f = flow.Peek()
		}
		setupDraw(pt, r, line, k.Peek(), f, worn.Peek(), flags.Peek())
	})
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
	} else if k > 0 && k < 1 && line.A == 255 {
		// As it grows, in pieces: the engine keeps the masks of those
		// drawn and makes the last one's alone, not the whole line's,
		// which takes a TV most of a tenth of a second a frame. Long ones,
		// as two's edges show a hair bolder where they meet.
		const per = 52
		at := func(i int) (x, y float32) { return ox + float32(logoPoints[2*i])*s, oy + float32(logoPoints[2*i+1])*s }
		step := func(i int) float32 { // from point i to the next
			ax, ay := at(i)
			bx, by := at(i + 1)
			return float32(math.Hypot(float64(bx-ax), float64(by-ay)))
		}
		n := len(logoPoints)/2 - 1
		var left float32 // of the line to draw
		for i := range n {
			left += step(i)
		}
		if left *= k; left < width {
			// Its start fades in, which Trim does of the whole.
			pt.StrokePath(trace().Trim(0, k), width, line)
			return
		}
		for from := 0; from < n && left > 0; from += per {
			var piece ui.Path
			piece.MoveTo(at(from))
			for i := from; i < min(from+per, n) && left > 0; i++ {
				x, y := at(i + 1)
				if d := step(i); d > left {
					ax, ay := at(i)
					x, y = ax+(x-ax)*left/d, ay+(y-ay)*left/d
				}
				left -= step(i)
				piece.LineTo(x, y)
			}
			pt.StrokePath(&piece, width, line)
		}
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
