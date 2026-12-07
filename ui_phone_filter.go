package main

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"github.com/oboo/moho/internal/i18n"
)

// phoneFilterSheet is the phone's filter: a bottom sheet of accordion
// sections, one for each thing the list can be narrowed by (a dimension).
// A section's head says the dimension and what is chosen in it (「状态 ·
// 活跃」, 「出口 · 已选 2」); a tap opens it to its options, rows of 44pt
// with a checkbox (or a radio, for a dimension of one value), and closes
// the one open before. A dimension may offer 排除: its values chosen are
// then left out. The foot is always in sight: 重置, which puts every
// dimension back, and 确定 (n), n what the choice would keep, which hands
// it to Apply and closes. Dragging the sheet away, a tap outside it or
// back leave what was applied as it was.
//
// It is shared: the activity page's filter and the providers' 全部状态
// use it. A caller builds its spec every frame it is open (closed, it may
// pass an empty one); the sheet keeps its own draft from the frame it
// opens, out of Cur.
func phoneFilterSheet(p *pal, open *bool, spec phoneFilterSpec) {
	c := ui.Current()
	// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
	st := ui.Local(c.Root(), phoneFilterKey{open}, func() phoneFilterState { return phoneFilterState{} })
	// Closed, it shows what it last showed as it goes: a caller may pass an
	// empty spec then, and spare building one each frame.
	if *open {
		st.last = spec
	} else {
		spec = st.last
	}
	if *open && !st.shown {
		// Opening: the draft is what is applied, and the section open is
		// the one asked for, or the first with a choice, or the first.
		st.draft, st.q, st.nSig = spec.Cur.clone(), "", "\x00"
		st.gen++ // a new height, from where it opens, not where it closed
		st.body = 0
		st.expanded = spec.Expand
		if st.expanded == "" {
			for _, d := range spec.Dims {
				if !spec.isDefault(d, st.draft[d.ID]) {
					st.expanded = d.ID
					break
				}
			}
		}
		if st.expanded == "" && len(spec.Dims) > 0 {
			st.expanded = spec.Dims[0].ID
		}
	}
	st.shown = *open
	if st.draft == nil { // closed since the start: Sheet draws nothing
		st.draft = spec.Cur.clone()
	}
	// The count is the caller's to make, and may cost: made again only
	// when the draft changes, or a second on, as the list moves.
	n := -1
	if spec.Count != nil {
		if sig := st.draft.sig(); sig != st.nSig || time.Since(st.nAt) > time.Second {
			st.n, st.nSig, st.nAt = spec.Count(st.draft.clone()), sig, time.Now()
		}
		n = st.n
	}
	bg := p.sheet
	d := phoneFilterHeight(st, spec)
	mobile.Sheet(open, mobile.SheetOptions{Detents: []float32{d}, Background: &bg, Label: spec.Title}, func() {
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() {
			ui.Row().Style(style.Align(style.Center), style.MinHeight(40), style.Padding(0, phoneX, 6, phoneX), style.NoShrink(true)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				p.word(spec.Title).Style(style.FontSize(17), style.FontWeight(650), style.TextColor(p.ink), style.Grow(1), style.MinWidth(0), style.NoWrap(true), style.Ellipsis("…"))
			})
			ui.ScrollView().Key("pf-body").Style(style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() {
				body := ui.Column().Key("pf-measure").Style(style.NoShrink(true), style.Padding(0, 0, phoneFilterBodyPad, 0)).Children(func() {
					for i, d := range spec.Dims {
						// TODO(mygo 1.0): phoneFilterSection no longer takes a context: give the key to the element it makes with .Key
						phoneFilterSection(p, st, spec, d, i > 0)
					}
				})
				if bh := body.LayoutBounds().H; bh > 0 {
					st.body = bh // as laid out the frame before
				}
			})
			phoneFilterFoot(p, open, st, spec, n)
		})
	})
}

// phoneFilterSpec is what phoneFilterSheet shows and does.
type phoneFilterSpec struct {
	Title string
	Dims  []phoneFilterDim
	// Cur is what is applied now, by dimension ID; a dimension missing
	// from it has nothing chosen (a Single one, its Default).
	Cur phoneFilterPicks
	// Expand, if set, is the section open when the sheet opens, as a chip
	// of one condition opening its own dimension.
	Expand string
	// Count, if set, is how many the picks would keep: 确定's number.
	// Unit follows it (「个」, 「行」), "" for none.
	Count func(phoneFilterPicks) int
	Unit  string
	// Apply takes the picks on 确定; the sheet then closes.
	Apply func(phoneFilterPicks)
}

// phoneFilterDim is one dimension: its options, and how they are chosen.
type phoneFilterDim struct {
	ID, Title string
	Opts      []phoneFilterOpt
	// Single makes it one value at a time, chosen by a radio, with Default
	// what 重置 puts back (a status: 活跃 of 活跃 / 已关闭 / …/ 全部).
	// Otherwise any of its values, or none, which is all.
	Single  bool
	Default string
	// Exclude offers 排除: the values chosen are left out, not kept.
	Exclude bool
}

// phoneFilterOpt is an option: its value, its words, and how many have it
// (Count < 0: no number).
type phoneFilterOpt struct {
	ID, Label string
	Count     int
}

// phoneFilterPick is what is chosen in a dimension.
type phoneFilterPick struct {
	Values  []string
	Exclude bool
}

// phoneFilterPicks are the picks by dimension ID.
type phoneFilterPicks map[string]phoneFilterPick

func (m phoneFilterPicks) clone() phoneFilterPicks {
	out := phoneFilterPicks{}
	for k, v := range m {
		out[k] = phoneFilterPick{Values: slices.Clone(v.Values), Exclude: v.Exclude}
	}
	return out
}

func (m phoneFilterPicks) sig() string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		v := m[k]
		fmt.Fprintf(&b, "%s=%v%v;", k, v.Exclude, v.Values)
	}
	return b.String()
}

// One returns the value of a Single dimension, or def.
func (m phoneFilterPicks) One(id, def string) string {
	if v := m[id].Values; len(v) > 0 {
		return v[0]
	}
	return def
}

func (s phoneFilterSpec) isDefault(d phoneFilterDim, pk phoneFilterPick) bool {
	if d.Single {
		return len(pk.Values) == 0 || pk.Values[0] == d.Default
	}
	return len(pk.Values) == 0
}

type phoneFilterKey struct{ open *bool }

type phoneFilterState struct {
	shown    bool
	last     phoneFilterSpec
	draft    phoneFilterPicks
	expanded string
	q        string // the open section's search
	n        int
	nSig     string
	nAt      time.Time
	gen      int     // the openings, which key its height
	body     float32 // its sections' height, as last laid out
}

type phoneFilterHKey struct{ gen int }

// The sheet's measures around its sections: the grabber, the title's row,
// the foot (10 + 48 + 6), and the space under the last section.
const (
	phoneFilterGrabH   = 17
	phoneFilterTitleH  = 46
	phoneFilterFootH   = 64
	phoneFilterBodyPad = 12
)

// phoneFilterHeight is the sheet's detent: as tall as what it holds, the
// sections' heads and the open one's rows, its foot and the safe area
// (the keyboard's too), and no taller than phoneSheetMax. As a section
// opens or closes, the height goes to its new one over 200 ms.
func phoneFilterHeight(st *phoneFilterState, spec phoneFilterSpec) float32 {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	_, h := c.Size()
	if h <= 0 {
		return .6
	}
	// TODO(mygo 1.0): c.SafeArea() returns a ui.Reader[ui.Insets] in 1.0: read it with Get in a binding to follow it
	top, _, bottom, _ := c.SafeArea()
	most := phoneSheetMax(h, top)
	body := st.body
	if body <= 0 {
		// Not laid out yet: from the heads and the open section's rows.
		body = phoneFilterBodyPad
		for i, d := range spec.Dims {
			body += 52
			if i > 0 {
				body++
			}
			if d.ID != st.expanded {
				continue
			}
			body += float32(len(d.Opts))*phoneTap + 10
			if d.Exclude {
				body += 44
			}
			if len(d.Opts) > phoneFilterSearchAt {
				body += 48
			}
		}
	}
	want := (phoneFilterGrabH + phoneFilterTitleH + body + phoneFilterFootH + bottom) / h
	target := min(most, want)
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.NewAnimated) or animate the element's style with ui.Animate(…) (see docs/ui/migration.md#animation)
	return c.Root().AnimateWith(phoneFilterHKey{st.gen}, target, 200*time.Millisecond, ui.EaseOut)
}

// phoneFilterSearchAt is how many options a section has before it has a
// search of its own.
const phoneFilterSearchAt = 12

// phoneFilterSection is a dimension's section: its head, and when open its
// 包含 / 排除, its search and its rows.
func phoneFilterSection(p *pal, st *phoneFilterState, spec phoneFilterSpec, d phoneFilterDim, rule bool) {
	pk := st.draft[d.ID]
	open := st.expanded == d.ID
	// TODO(mygo 1.0): .BorderWidth(map[bool]float32{true: 1, false: 0}[rule]) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.BorderColor(p.hair2), style.BorderWidth(map[bool]float32{true: 1, false: 0}[rule], 0, 0, 0)).Children(func() {
		// The head: the dimension, what is chosen, the chevron.
		summary, chosen := phoneFilterSummary(d, pk), !spec.isDefault(d, pk)
		hd := ui.ButtonBase().Key("head").Style(style.Direction(style.Horizontal), style.Gap(8), style.Align(style.Center), style.MinHeight(52), style.Padding(0, phoneX)).
			Label(d.Title + " · " + summary).Expanded(open).
			OnClick(func() {
				if open {
					st.expanded = ""
				} else {
					st.expanded, st.q = d.ID, ""
				}
			})
		// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
		if hd.Pressed() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			hd.Background(p.hair2)
		}
		hd.Children(func() {
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			p.word(d.Title).Style(style.FontSize(15), style.FontWeight(600), style.TextColor(p.ink), style.NoWrap(true), style.NoShrink(true))
			col, w := p.faint, 400
			if chosen {
				col, w = p.ink2, 600
			}
			// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			p.word(summary).Style(style.FontSize(14), style.FontWeight(style.Weight(w)), style.TextColor(col), style.NoWrap(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0), style.TextAlign(style.End))
			chevron(p.mute, open)
		})
		if !open {
			return
		}
		// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
		// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
		in := ui.ElementTransition{Duration: 180 * time.Millisecond, Enter: &ui.Motion{Collapse: true, Opacity: 0}}
		// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
		ui.Column().Key("body").Style(style.Padding(0, 0, 10, 0)).Transition(in).Children(func() {
			if d.Exclude {
				phoneFilterMode(p, st, d)
			}
			opts := d.Opts
			if len(opts) > phoneFilterSearchAt {
				ui.Row().Style(style.Padding(2, phoneX, 6, phoneX)).Children(func() {
					// TODO(mygo 1.0): .Radius(p.r(10)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(p.paper2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					f := ui.Row().Style(style.Gap(8), style.Align(style.Center), style.MinHeight(40), style.Padding(0, 12), style.Radius(p.r(10)), style.Background(p.paper2), style.Grow(1))
					f.Children(func() {
						// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(actSearchIcon).Size(17, 17).Style(style.NoShrink(true), style.TextColor(p.mute)).AccessHidden(true)
						// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep st.q in a *ui.Signal and pass it
						// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.TextInput(&st.q).
							Placeholder(fmt.Sprintf(i18n.T("在 %d 个里找", "Find among %d"), len(opts))).Key("q").Style(style.Grow(1), style.FontSize(15), style.TextColor(p.ink)).
							Label(i18n.T("搜索", "Search") + " " + d.Title)
					})
				})
				if q := strings.ToLower(strings.TrimSpace(st.q)); q != "" {
					var kept []phoneFilterOpt
					for _, o := range opts {
						if strings.Contains(strings.ToLower(o.Label), q) || slices.Contains(pk.Values, o.ID) {
							kept = append(kept, o)
						}
					}
					opts = kept
				}
			}
			if len(opts) == 0 {
				// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(i18n.T("没有可选的", "Nothing to choose")).Style(style.FontSize(14), style.TextColor(p.faint), style.Padding(8, phoneX))
			}
			for _, o := range opts {
				// TODO(mygo 1.0): phoneFilterRow no longer takes a context: give the key to the element it makes with .Key
				phoneFilterRow(p, st, d, o)
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if !d.Single && len(pk.Values) > 0 {
				ui.Row().Style(style.Padding(4, phoneX, 0, phoneX)).Children(func() {
					b := ui.ButtonBase().Key("clear").Style(style.MinHeight(ctlTouch), style.Padding(0, 2), style.Align(style.Center)).
						Label(i18n.T("清除", "Clear") + " " + d.Title).
						OnClick(func() { st.draft[d.ID] = phoneFilterPick{} })
					b.Children(func() {
						// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						p.word(i18n.T("清除这一项", "Clear this")).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(p.mute), style.Underline(true))
					})
				})
			}
		})
	})
}

// phoneFilterSummary is a section head's right side: the choice of a
// Single dimension, 已选 n or 排除 n, or 全部.
func phoneFilterSummary(d phoneFilterDim, pk phoneFilterPick) string {
	label := func(id string) string {
		for _, o := range d.Opts {
			if o.ID == id {
				return o.Label
			}
		}
		return id
	}
	if d.Single {
		v := d.Default
		if len(pk.Values) > 0 {
			v = pk.Values[0]
		}
		return label(v)
	}
	switch n := len(pk.Values); {
	case n == 0:
		return i18n.T("全部", "All")
	case n == 1 && !pk.Exclude:
		return label(pk.Values[0])
	case pk.Exclude:
		return fmt.Sprintf(i18n.T("排除 %d", "Leaving out %d"), n)
	default:
		return fmt.Sprintf(i18n.T("已选 %d", "%d chosen"), n)
	}
}

// phoneFilterMode is 包含 / 排除, a dimension's choice turned about.
func phoneFilterMode(p *pal, st *phoneFilterState, d phoneFilterDim) {
	pk := st.draft[d.ID]
	// The track's face is as tall as before, its segments' 3 in from it;
	// it and they take a finger's height (touchFace), the room around it
	// taken in by as much.
	ui.Row().Style(style.Gap(4), style.Padding(0, phoneX, 6, phoneX)).Children(func() {
		track := ui.Row().Style(style.Gap(2), style.Padding(0, 3))
		touchFace(track, ctlTouchFace+6, p.paper2, style.Color{}, 0, p.r(10))
		track.Children(func() {
			for _, ex := range []bool{false, true} {
				word := i18n.T("只看选中的", "Only these")
				if ex {
					word = i18n.T("排除选中的", "All but these")
				}
				on := pk.Exclude == ex
				b := ui.ButtonBase().Key(fmt.Sprint("mode:", ex)).Style(style.Padding(0, 12), style.Align(style.Center), style.Justify(style.Center)).
					Checked(on).Label(word).
					OnClick(func() {
						pk := st.draft[d.ID]
						pk.Exclude = ex
						st.draft[d.ID] = pk
					})
				col, fill := p.mute, style.Color{}
				if on {
					col, fill = p.ink, p.paper
				}
				touchFace(b, ctlTouchFace, fill, style.Color{}, 0, p.r(8))
				b.Children(func() {
					// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					p.word(word).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(col), style.NoWrap(true))
				})
			}
		})
	})
}

// phoneFilterRow is an option: its box (or radio), its words, its count.
func phoneFilterRow(p *pal, st *phoneFilterState, d phoneFilterDim, o phoneFilterOpt) {
	pk := st.draft[d.ID]
	on := slices.Contains(pk.Values, o.ID)
	if d.Single && len(pk.Values) == 0 {
		on = o.ID == d.Default
	}
	b := ui.ButtonBase().Style(style.Direction(style.Horizontal), style.Gap(12), style.Align(style.Center), style.MinHeight(phoneTap), style.Padding(0, phoneX)).Checked(on).Label(o.Label).
		OnClick(func() {
			pk := st.draft[d.ID]
			switch {
			case d.Single:
				pk.Values = []string{o.ID}
			case slices.Contains(pk.Values, o.ID):
				pk.Values = slices.DeleteFunc(slices.Clone(pk.Values), func(v string) bool { return v == o.ID })
			default:
				pk.Values = append(slices.Clone(pk.Values), o.ID)
			}
			st.draft[d.ID] = pk
		})
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	if b.Pressed() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(p.hair2)
	}
	b.Children(func() {
		mark := p.ink
		if pk.Exclude && !d.Single {
			mark = p.signal // what is left out is marked as such
		}
		phoneFilterMark(p, on, d.Single, mark)
		col, w := p.ink2, 400
		if on {
			col, w = p.ink, 600
		}
		// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		p.lab(ui.Text(o.Label)).Style(style.FontSize(15), style.FontWeight(style.Weight(w)), style.TextColor(col), style.Grow(1), style.MinWidth(0), style.NoWrap(true), style.Ellipsis("…"))
		if o.Count >= 0 {
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(strconv.Itoa(o.Count)).Style(style.FontSize(13), style.FontFeatures("tnum"), style.TextColor(p.faint), style.NoShrink(true))
		}
	})
}

// phoneFilterMark is a checkbox, or a radio for a Single dimension, in col
// when on.
func phoneFilterMark(p *pal, on, radio bool, col style.Color) {
	// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
	tr := ui.ElementTransition{Colors: true, Duration: 150 * time.Millisecond}
	if radio {
		// TODO(mygo 1.0): .Border(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
		r := ui.Box().Size(22, 22).Style(style.Radius(11), style.NoShrink(true), style.Justify(style.Center), style.Align(style.Center), style.BorderWidth(1.6), style.BorderColor(p.hair)).Transition(tr).AccessHidden(true)
		if on {
			// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
			r.Border(1.6, col)
		}
		r.Children(func() {
			if on {
				ui.Box().Size(11, 11).Style(style.Radius(5.5), style.Background(col))
			}
		})
		return
	}
	// TODO(mygo 1.0): .Radius(p.r(6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.Box().Size(22, 22).Style(style.Radius(p.r(6)), style.NoShrink(true), style.Justify(style.Center), style.Align(style.Center), style.BorderWidth(1.6), style.BorderColor(p.hair)).Transition(tr).AccessHidden(true)
	if on {
		// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(col).Border(1.6, col)
	}
	b.Children(func() {
		if on {
			// TODO(mygo 1.0): .TextColor(p.paper) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("✓").Style(style.FontSize(14), style.FontWeight(800), style.TextColor(p.paper))
		}
	})
}

// phoneFilterFoot is 重置 and 确定 (n), in sight whatever is open.
func phoneFilterFoot(p *pal, open *bool, st *phoneFilterState, spec phoneFilterSpec, n int) {
	any := false
	for _, d := range spec.Dims {
		if !spec.isDefault(d, st.draft[d.ID]) {
			any = true
		}
	}
	// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("pf-foot").Style(style.Gap(10), style.Padding(10, phoneX, 6, phoneX), style.BorderColor(p.hair2), style.NoShrink(true), style.BorderWidth(1, 0, 0, 0)).Children(func() {
		// TODO(mygo 1.0): .Radius(p.r(12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(p.paper2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		reset := ui.ButtonBase().Key("pf-reset").Style(style.Grow(1), style.Basis(0), style.Height(48), style.Radius(p.r(12)), style.Background(p.paper2), style.Align(style.Center), style.Justify(style.Center)).
			Label(i18n.T("重置", "Reset")).Disabled(!any).OnClick(func() { st.draft, st.q = phoneFilterPicks{}, "" })
		if !any {
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			reset.Style(ui.LiveOpacity(.5))
		}
		reset.Children(func() {
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			p.word(i18n.T("重置", "Reset")).Style(style.FontSize(15), style.FontWeight(600), style.TextColor(p.ink), style.NoWrap(true))
		})
		word := i18n.T("确定", "Apply")
		if n >= 0 {
			word = fmt.Sprintf(i18n.T("确定（%d%s）", "Apply (%d%s)"), n, spec.Unit)
		}
		// TODO(mygo 1.0): .Radius(p.r(12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		done := ui.ButtonBase().Key("pf-done").Style(style.Grow(2), style.Basis(0), style.Height(48), style.Radius(p.r(12)), style.Background(p.accent), style.Align(style.Center), style.Justify(style.Center)).
			Label(i18n.T("确定", "Apply")).OnClick(func() {
			if spec.Apply != nil {
				spec.Apply(st.draft.clone())
			}
			*open = false
		})
		// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
		if done.Pressed() {
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			done.Style(ui.LiveOpacity(.85))
		}
		done.Children(func() {
			// TODO(mygo 1.0): .TextColor(p.onAccent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			p.word(word).Style(style.FontSize(15), style.FontWeight(650), style.FontFeatures("tnum"), style.TextColor(p.onAccent), style.NoWrap(true))
		})
	})
}
