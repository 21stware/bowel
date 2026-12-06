package main

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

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
func phoneFilterSheet(c *ui.Context, p *pal, open *bool, spec phoneFilterSpec) {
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
	d := phoneFilterHeight(c, st, spec)
	mobile.Sheet(c, open, mobile.SheetOptions{Detents: []float32{d}, Background: &bg, Label: spec.Title}, func() {
		ui.Column(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
			ui.Row(c).AlignItems(ui.Center).MinHeight(40).Padding(0, phoneX, 6, phoneX).Shrink(0).Children(func() {
				p.word(c, spec.Title).FontSize(17).FontWeight(650).TextColor(p.ink).Grow(1).MinWidth(0).NoWrap().Ellipsis("…")
			})
			ui.Scroll(c.Key("pf-body")).Grow(1).Basis(0).MinHeight(0).Children(func() {
				body := ui.Column(c.Key("pf-measure")).Shrink(0).Padding(0, 0, phoneFilterBodyPad, 0).Children(func() {
					for i, d := range spec.Dims {
						phoneFilterSection(c.Key("dim:"+d.ID), p, st, spec, d, i > 0)
					}
				})
				if bh := body.LayoutBounds().H; bh > 0 {
					st.body = bh // as laid out the frame before
				}
			})
			phoneFilterFoot(c, p, open, st, spec, n)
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
func phoneFilterHeight(c *ui.Context, st *phoneFilterState, spec phoneFilterSpec) float32 {
	_, h := c.Size()
	if h <= 0 {
		return .6
	}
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
	return c.Root().AnimateWith(phoneFilterHKey{st.gen}, target, 200*time.Millisecond, ui.EaseOut)
}

// phoneFilterSearchAt is how many options a section has before it has a
// search of its own.
const phoneFilterSearchAt = 12

// phoneFilterSection is a dimension's section: its head, and when open its
// 包含 / 排除, its search and its rows.
func phoneFilterSection(c *ui.Context, p *pal, st *phoneFilterState, spec phoneFilterSpec, d phoneFilterDim, rule bool) {
	pk := st.draft[d.ID]
	open := st.expanded == d.ID
	ui.Column(c).BorderWidth(map[bool]float32{true: 1, false: 0}[rule], 0, 0, 0).BorderColor(p.hair2).Children(func() {
		// The head: the dimension, what is chosen, the chevron.
		summary, chosen := phoneFilterSummary(d, pk), !spec.isDefault(d, pk)
		hd := ui.ButtonBase(c.Key("head")).Row().Gap(8).AlignItems(ui.Center).MinHeight(52).Padding(0, phoneX).
			Label(d.Title + " · " + summary).Expanded(open).
			OnClick(func() {
				if open {
					st.expanded = ""
				} else {
					st.expanded, st.q = d.ID, ""
				}
			})
		if hd.Pressed() {
			hd.Background(p.hair2)
		}
		hd.Children(func() {
			p.word(c, d.Title).FontSize(15).FontWeight(600).TextColor(p.ink).NoWrap().Shrink(0)
			col, w := p.faint, 400
			if chosen {
				col, w = p.ink2, 600
			}
			p.word(c, summary).FontSize(14).FontWeight(w).TextColor(col).NoWrap().Ellipsis("…").Grow(1).MinWidth(0).TextAlign(ui.End)
			chevron(c, p.mute, open)
		})
		if !open {
			return
		}
		in := ui.ElementTransition{Duration: 180 * time.Millisecond, Enter: &ui.Motion{Collapse: true, Opacity: 0}}
		ui.Column(c.Key("body")).Padding(0, 0, 10, 0).Transition(in).Children(func() {
			if d.Exclude {
				phoneFilterMode(c, p, st, d)
			}
			opts := d.Opts
			if len(opts) > phoneFilterSearchAt {
				ui.Row(c).Padding(2, phoneX, 6, phoneX).Children(func() {
					f := ui.Row(c).Gap(8).AlignItems(ui.Center).MinHeight(40).Padding(0, 12).Radius(p.r(10)).Background(p.paper2).Grow(1)
					f.Children(func() {
						ui.Icon(c, actSearchIcon).Size(17, 17).Shrink(0).TextColor(p.mute).AccessHidden(true)
						ui.TextInput(c.Key("q"), &st.q).Grow(1).FontSize(15).TextColor(p.ink).
							Placeholder(fmt.Sprintf(i18n.T("在 %d 个里找", "Find among %d"), len(opts))).Label(i18n.T("搜索", "Search") + " " + d.Title)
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
				ui.Text(c, i18n.T("没有可选的", "Nothing to choose")).FontSize(14).TextColor(p.faint).Padding(8, phoneX)
			}
			for _, o := range opts {
				phoneFilterRow(c.Key("o:"+o.ID), p, st, d, o)
			}
			if !d.Single && len(pk.Values) > 0 {
				ui.Row(c).Padding(4, phoneX, 0, phoneX).Children(func() {
					b := ui.ButtonBase(c.Key("clear")).MinHeight(ctlTouch).Padding(0, 2).AlignItems(ui.Center).
						Label(i18n.T("清除", "Clear") + " " + d.Title).
						OnClick(func() { st.draft[d.ID] = phoneFilterPick{} })
					b.Children(func() {
						p.word(c, i18n.T("清除这一项", "Clear this")).FontSize(14).FontWeight(600).TextColor(p.mute).Underline()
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
func phoneFilterMode(c *ui.Context, p *pal, st *phoneFilterState, d phoneFilterDim) {
	pk := st.draft[d.ID]
	// The track's face is as tall as before, its segments' 3 in from it;
	// it and they take a finger's height (touchFace), the room around it
	// taken in by as much.
	ui.Row(c).Gap(4).Padding(0, phoneX, 6, phoneX).Children(func() {
		track := ui.Row(c).Gap(2).Padding(0, 3)
		touchFace(track, ctlTouchFace+6, p.paper2, ui.Color{}, 0, p.r(10))
		track.Children(func() {
			for _, ex := range []bool{false, true} {
				word := i18n.T("只看选中的", "Only these")
				if ex {
					word = i18n.T("排除选中的", "All but these")
				}
				on := pk.Exclude == ex
				b := ui.ButtonBase(c.Key(fmt.Sprint("mode:", ex))).Padding(0, 12).AlignItems(ui.Center).Justify(ui.Center).
					Checked(on).Label(word).
					OnClick(func() {
						pk := st.draft[d.ID]
						pk.Exclude = ex
						st.draft[d.ID] = pk
					})
				col, fill := p.mute, ui.Color{}
				if on {
					col, fill = p.ink, p.paper
				}
				touchFace(b, ctlTouchFace, fill, ui.Color{}, 0, p.r(8))
				b.Children(func() { p.word(c, word).FontSize(13).FontWeight(600).TextColor(col).NoWrap() })
			}
		})
	})
}

// phoneFilterRow is an option: its box (or radio), its words, its count.
func phoneFilterRow(c *ui.Context, p *pal, st *phoneFilterState, d phoneFilterDim, o phoneFilterOpt) {
	pk := st.draft[d.ID]
	on := slices.Contains(pk.Values, o.ID)
	if d.Single && len(pk.Values) == 0 {
		on = o.ID == d.Default
	}
	b := ui.ButtonBase(c).Row().Gap(12).AlignItems(ui.Center).MinHeight(phoneTap).Padding(0, phoneX).Checked(on).Label(o.Label).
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
	if b.Pressed() {
		b.Background(p.hair2)
	}
	b.Children(func() {
		mark := p.ink
		if pk.Exclude && !d.Single {
			mark = p.signal // what is left out is marked as such
		}
		phoneFilterMark(c, p, on, d.Single, mark)
		col, w := p.ink2, 400
		if on {
			col, w = p.ink, 600
		}
		p.lab(ui.Text(c, o.Label)).FontSize(15).FontWeight(w).TextColor(col).Grow(1).MinWidth(0).NoWrap().Ellipsis("…")
		if o.Count >= 0 {
			ui.Text(c, strconv.Itoa(o.Count)).FontSize(13).FontFeatures("tnum").TextColor(p.faint).Shrink(0)
		}
	})
}

// phoneFilterMark is a checkbox, or a radio for a Single dimension, in col
// when on.
func phoneFilterMark(c *ui.Context, p *pal, on, radio bool, col ui.Color) {
	tr := ui.ElementTransition{Colors: true, Duration: 150 * time.Millisecond}
	if radio {
		r := ui.Box(c).Size(22, 22).Radius(11).Shrink(0).Justify(ui.Center).AlignItems(ui.Center).Border(1.6, p.hair).Transition(tr).AccessHidden(true)
		if on {
			r.Border(1.6, col)
		}
		r.Children(func() {
			if on {
				ui.Box(c).Size(11, 11).Radius(5.5).Background(col)
			}
		})
		return
	}
	b := ui.Box(c).Size(22, 22).Radius(p.r(6)).Shrink(0).Justify(ui.Center).AlignItems(ui.Center).Border(1.6, p.hair).Transition(tr).AccessHidden(true)
	if on {
		b.Background(col).Border(1.6, col)
	}
	b.Children(func() {
		if on {
			ui.Text(c, "✓").FontSize(14).FontWeight(800).TextColor(p.paper)
		}
	})
}

// phoneFilterFoot is 重置 and 确定 (n), in sight whatever is open.
func phoneFilterFoot(c *ui.Context, p *pal, open *bool, st *phoneFilterState, spec phoneFilterSpec, n int) {
	any := false
	for _, d := range spec.Dims {
		if !spec.isDefault(d, st.draft[d.ID]) {
			any = true
		}
	}
	ui.Row(c.Key("pf-foot")).Gap(10).Padding(10, phoneX, 6, phoneX).BorderWidth(1, 0, 0, 0).BorderColor(p.hair2).Shrink(0).Children(func() {
		reset := ui.ButtonBase(c.Key("pf-reset")).Grow(1).Basis(0).Height(48).Radius(p.r(12)).Background(p.paper2).AlignItems(ui.Center).Justify(ui.Center).
			Label(i18n.T("重置", "Reset")).Disabled(!any).OnClick(func() { st.draft, st.q = phoneFilterPicks{}, "" })
		if !any {
			reset.Opacity(.5)
		}
		reset.Children(func() { p.word(c, i18n.T("重置", "Reset")).FontSize(15).FontWeight(600).TextColor(p.ink).NoWrap() })
		word := i18n.T("确定", "Apply")
		if n >= 0 {
			word = fmt.Sprintf(i18n.T("确定（%d%s）", "Apply (%d%s)"), n, spec.Unit)
		}
		done := ui.ButtonBase(c.Key("pf-done")).Grow(2).Basis(0).Height(48).Radius(p.r(12)).Background(p.accent).AlignItems(ui.Center).Justify(ui.Center).
			Label(i18n.T("确定", "Apply")).OnClick(func() {
			if spec.Apply != nil {
				spec.Apply(st.draft.clone())
			}
			*open = false
		})
		if done.Pressed() {
			done.Opacity(.85)
		}
		done.Children(func() {
			p.word(c, word).FontSize(15).FontWeight(650).FontFeatures("tnum").TextColor(p.onAccent).NoWrap()
		})
	})
}
