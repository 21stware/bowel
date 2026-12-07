package main

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
)

// 外观 on a TV: the skin, light or dark, and the theme color, each by
// remote, in the TV's own settings rather than only in the desktop's page
// (全部设置). The same settings as the desktop's general section keeps.

// tvLook is the settings' 外观 section.
func (u *UI) tvLook(p *pal) {
	s := u.shownSettings()
	cur := skinByID(s.Skin)
	tvSection(p, i18n.T("外观", "Appearance"))
	u.tvSkins(p, cur)
	u.tvAppearance(p, s, cur)
	u.tvAccents(p, s, cur)
}

// tvSkins is a row of the skins, each a card of its colors, sideways: OK
// wears it, with its own theme color (skinPick). Down into the row lands
// on the skin worn.
func (u *UI) tvSkins(p *pal, cur *skin) {
	cards := map[string]ui.Element{}
	sc := ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Gap(14), style.Width(style.Fill), style.NoShrink(true), style.Margin(-16, -40, -36, -40), style.Padding(24, 40, 48, 40)).Key("tv-skins") // room for the focus's shadow (tvFocusRoom)
	defer func() {
		if e, ok := cards[cur.id]; ok {
			// TODO(mygo 1.0): .FocusEntry is not in 1.0: see docs/ui/migration.md
			sc.FocusEntry(e)
		}
	}()
	sc.Children(func() {
		{
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for i := range skins {
				k := &skins[i]
				on := k.id == cur.id
				key := "tv-skin:" + k.id
				// TODO(mygo 1.0): .Radius(p.r(tvCardR)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				b := ui.ButtonBase().Key(key).Style(style.Direction(style.Vertical), style.Width(148), style.Gap(8), style.Padding(6), style.Radius(p.r(tvCardR))).
					Role(ui.RoleRadio).Checked(on).Label(k.name())
				if !on {
					b.OnClick(func() { u.setOpt(func(s *settings.Settings) { skinPick(s, k.id) }) })
				}
				u.tvRefocus(b, key)
				cards[k.id] = b
				tvFocusRoom(b, p)
				b.Children(func() {
					tvSkinSwatch(p, k, on).Style(style.Height(80), style.Width(style.Fill))
					ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Padding(0, 4)).Children(func() {
						if on {
							tvDot(p.accentLine, 8)
						}
						// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(k.name()).Style(style.FontSize(tvSmall), style.FontWeight(600), style.TextColor(p.ink), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
					})
				})
			}
		}
	})
}

// tvSkinSwatch draws skin k as a window of it in small: its paper, a card
// with a title and a line of text in its ink, its theme color as a switch,
// and its route colors as a little traffic. Painted, not boxes, so a focus
// laid under the card leaves it as it is.
func tvSkinSwatch(p *pal, k *skin, on bool) ui.Element {
	sp := *k.pal(p.dark)
	sp.setAccent(k.accent)
	edge := p.hair2
	if on {
		edge = p.ink
	}
	round := p.r(10)
	return ui.Box().Style(style.NoShrink(true)).AccessHidden(true).Draw(func(pt *ui.Painter, r ui.Rect) {
		pt.Fill(r, edge, round)
		in := ui.Rect{X: r.X + 2, Y: r.Y + 2, W: r.W - 4, H: r.H - 4}
		pt.Fill(in, sp.paper, max(0, round-2))
		card := ui.Rect{X: in.X + 8, Y: in.Y + 9, W: in.W*0.62 - 8, H: in.H - 18}
		pt.Fill(card, sp.card, sp.r(5))
		pt.Fill(ui.Rect{X: card.X + 7, Y: card.Y + 8, W: card.W * 0.7, H: 6}, sp.ink, 2)
		pt.Fill(ui.Rect{X: card.X + 7, Y: card.Y + 20, W: card.W * 0.45, H: 4}, sp.mute, 2)
		// The theme color, as the takeover's switch.
		sw := ui.Rect{X: card.X + 7, Y: card.Y + card.H - 17, W: 22, H: 11}
		pt.Fill(sw, sp.accent, 5.5)
		pt.Fill(ui.Rect{X: sw.X + sw.W - 10, Y: sw.Y + 1.5, W: 8, H: 8}, sp.onAccent, 4)
		// The traffic, in the route colors.
		ids := []string{"ai", "media", "dev", "default"}
		bx := card.X + card.W + 8
		bw := (in.X + in.W - 8 - bx - 3*3) / 4
		for i, id := range ids {
			h := card.H * []float32{.55, .9, .4, .7}[i]
			pt.Fill(ui.Rect{X: bx + float32(i)*(bw+3), Y: card.Y + card.H - h, W: bw, H: h}, sp.routeColor(id), 1.5)
		}
	})
}

// tvAppearance is light, dark, or as the system is set, as words the
// remote moves along; a skin with only one says so instead.
func (u *UI) tvAppearance(p *pal, s settings.Settings, cur *skin) {
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if f := cur.fixed(); f != "" {
		word := i18n.T("这款皮肤只有深色", "This skin is dark only")
		if f == "light" {
			word = i18n.T("这款皮肤只有浅色", "This skin is light only")
		}
		tvLine(p).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("深浅色", "Light and dark")).Style(style.FontSize(tvBody), style.TextColor(p.ink2), style.Grow(1))
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(word).Style(style.FontSize(tvSmall), style.TextColor(p.mute), style.NoWrap(true))
		})
		return
	}
	names := []string{i18n.T("跟随系统", "System"), i18n.T("浅色", "Light"), i18n.T("深色", "Dark")}
	sel := max(0, slices.Index(settings.Appearances, s.Appearance))
	words := map[int]ui.Element{}
	row := ui.Row().Key("tv-looks").Style(style.Gap(10), style.Margin(6, 0, 6, 0), style.Align(style.Center))
	defer func() {
		// TODO(mygo 1.0): .FocusEntry is not in 1.0: see docs/ui/migration.md
		row.FocusEntry(words[sel])
	}()
	row.Children(func() {
		// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(i18n.T("深浅色", "Light and dark")).Style(style.FontSize(tvBody), style.TextColor(p.ink2), style.Width(110), style.NoShrink(true), style.Padding(0, 0, 0, 2))
		for i, a := range settings.Appearances {
			on := i == sel
			key := "tv-look:" + a
			b := ui.ButtonBase().Key(key).Style(style.Direction(style.Vertical), style.Height(46), style.Padding(0, 20), style.Radius(23), style.Align(style.Center), style.Justify(style.Center)).
				Role(ui.RoleRadio).Checked(on).Label(names[i])
			if on {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				b.Background(p.card)
			} else {
				b.OnClick(func() { u.setOpt(func(s *settings.Settings) { s.Appearance = a }) })
			}
			u.tvRefocus(b, key)
			words[i] = b
			tvFocusRoom(b, p)
			if p.brackets() {
				picked(b, p, on)
			}
			b.Children(func() {
				col := p.ink2
				if on {
					col = p.ink
				}
				// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(names[i]).Style(style.FontSize(tvBody), style.FontWeight(600), style.TextColor(col), style.NoWrap(true))
			})
		}
	})
}

// tvAccents are the theme colors as swatches: the presets the desktop
// offers, and the skin's own when it is none of them. OK picks one.
func (u *UI) tvAccents(p *pal, s settings.Settings, cur *skin) {
	type swatch struct{ hex, name string }
	var list []swatch
	own := true
	for _, a := range accentPresets {
		list = append(list, swatch{a.hex, i18n.T(a.zh, a.en)})
		if strings.EqualFold(a.hex, cur.accent) {
			own = false
		}
	}
	if own && settings.ValidAccent(cur.accent) {
		list = append([]swatch{{cur.accent, i18n.T("皮肤自带", "The skin's own")}}, list...)
	}
	sel := -1
	for i, w := range list {
		if strings.EqualFold(w.hex, s.Accent) {
			sel = i
		}
	}
	dots := map[int]ui.Element{}
	row := ui.Row().Key("tv-accents").Style(style.Gap(4), style.Margin(6, 0, 6, 0), style.Align(style.Center))
	defer func() {
		if e, ok := dots[sel]; ok {
			// TODO(mygo 1.0): .FocusEntry is not in 1.0: see docs/ui/migration.md
			row.FocusEntry(e)
		}
	}()
	name := i18n.T("自定", "Custom")
	if sel >= 0 {
		name = list[sel].name
	}
	row.Children(func() {
		// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(i18n.T("主题色", "Theme color")).Style(style.FontSize(tvBody), style.TextColor(p.ink2), style.Width(110), style.NoShrink(true), style.Padding(0, 0, 0, 2))
		for i, w := range list {
			on := i == sel
			key := "tv-accent:" + strings.ToLower(w.hex)
			q := *p
			q.setAccent(w.hex)
			fill, mark := q.accent, q.onAccent
			if w.hex == "ink" {
				fill, mark = p.ink, p.paper
			}
			// Past a small control's size: the focus lays its capsule
			// under the swatch, as under a card, rather than a thin ring.
			b := ui.ButtonBase().Key(key).Size(54, 54).Style(style.Radius(27)).Role(ui.RoleRadio).Checked(on).Label(w.name)
			if !on {
				b.OnClick(func() { u.setOpt(func(s *settings.Settings) { s.Accent = w.hex }) })
			}
			u.tvRefocus(b, key)
			dots[i] = b
			tvFocusRoom(b, p)
			focused := b.Focused()
			if focused {
				name = w.name // the one OK would pick
			}
			b.Draw(func(pt *ui.Painter, r ui.Rect) {
				if focused {
					// A ring of paper between the capsule and the
					// color, so a color as dark as the capsule, 墨色
					// on a light skin, still shows as itself.
					g := ui.Rect{X: r.X + 5, Y: r.Y + 5, W: r.W - 10, H: r.H - 10}
					pt.Fill(g, p.paper, g.W/2)
				}
				r = ui.Rect{X: r.X + 8, Y: r.Y + 8, W: r.W - 16, H: r.H - 16}
				pt.Fill(r, fill, r.W/2)
				if on {
					d := r.W * 0.3
					pt.Fill(ui.Rect{X: r.X + (r.W-d)/2, Y: r.Y + (r.H-d)/2, W: d, H: d}, mark, d/2)
				}
			})
		}
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(name).Style(style.FontSize(tvSmall), style.TextColor(p.mute), style.Margin(0, 0, 0, 6), style.NoWrap(true))
	})
}

// tvDot is a small round mark of col.
func tvDot(col style.Color, d float32) ui.Element {
	return ui.Box().Size(d, d).Style(style.NoShrink(true)).AccessHidden(true).Draw(func(pt *ui.Painter, r ui.Rect) { pt.Fill(r, col, r.W/2) })
}
