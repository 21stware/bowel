package main

// 总控 in a large window, a full screen's. Who makes the window that large
// wants larger words and more of them, so everything is drawn larger
// (zoomsWide), and what a small window opens a cell for stands open: the
// nodes under 当前出口, and 分组出口 as its whole table. A group pressed
// there has its nodes beside it.

import (
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oboo/moho/internal/i18n"
)

// wideW and wideH are the least board laid out so.
const wideW, wideH = 1320, 730

// wideZooms are how much larger a large window draws, the largest first that
// leaves wideRoomW×wideRoomH to lay out in.
var wideZooms = []float32{1.5, 1.35, 1.2, 1.1}

const wideRoomW, wideRoomH = 1330, 790

// wideFits is whether this app's window can have the wide board at all: a
// desktop's, its text not already the large one, whose rows are taller.
func (u *UI) wideFits() bool {
	return !onMobile && !onTV && !tabletTest && !railTest && !u.home.plain.Get() && !u.shownSettings().LargeText
}

func (u *UI) wideBoard(w, h float32) bool { return w >= wideW && h >= wideH && u.wideFits() }

// wideZoom is how much larger a window w×h is drawn.
func wideZoom(w, h float32) float32 {
	for _, z := range wideZooms {
		if w/z >= wideRoomW && h/z >= wideRoomH {
			return z
		}
	}
	return 1
}

// zoomsWide zooms the window as its size, size in the content's DIPs, says.
func (u *UI) zoomsWide(size ui.Reader[ui.Size]) {
	c := ui.Current()
	if onMobile || onTV || tabletTest || railTest {
		return
	}
	ui.Effect(func() {
		s, z := size.Get(), ui.Untrack(c.Zoom)
		to := float32(1)
		if u.wideFits() {
			// Rounded: the window's own size, whatever it is zoomed by.
			to = wideZoom(round(s.Width*z), round(s.Height*z))
		}
		if to != z {
			c.SetZoom(to)
		}
	})
}

// wideWhole says whether the wide board shows all that cell id has.
func wideWhole(id string) bool { return id == "hero" || id == "groups" }

// layWide makes l the wide board, for n groups:
//
//	[出口][模式][接管][线路]
//	[节点][分组            ]
//	[    ][流量][应用][事件]
//
// A cell x open grows where it is: 分组 gives its height, down to a strip,
// and the two beside x their width. 出口 and the other row stay as they are.
func (l *boardLayout) layWide(n int, x string) {
	const (
		top, least  = 176, 225 // the first row, and what the last keeps
		strip, side = 78, 200  // 分组's height and a neighbor's width beside an open cell
	)
	w, h := l.w, l.h
	left := min(round(w*.29), 440)
	rest := w - left - 1
	table := min(float32(102+40*max(n, 3)), h-top-least-2)
	lay := func(x string) map[string]ui.Rect {
		out := map[string]ui.Rect{"hero": {W: left, H: h}}
		first, groups := float32(top), table
		row := func(y, rh float32, ids [3]string, a, b float32) {
			ws := [3]float32{round(rest * a), round(rest * b)}
			if at := slices.Index(ids[:], x); at >= 0 {
				ws = [3]float32{side, side, side}
				ws[at] = rest - 2*side - 2
			}
			ws[2] = rest - ws[0] - ws[1] - 2
			cx := left + 1
			for i, id := range ids {
				out[id] = ui.Rect{X: cx, Y: y, W: ws[i], H: rh}
				cx += ws[i] + 1
			}
		}
		over, under := [3]string{"mode", "takeover", "map"}, [3]string{"traffic", "apps", "events"}
		switch {
		case slices.Contains(over[:], x):
			first, groups = top+table-strip, strip
		case slices.Contains(under[:], x):
			groups = strip
		}
		row(0, first, over, .25, .29)
		out["groups"] = ui.Rect{X: left + 1, Y: first + 1, W: rest, H: groups}
		y := first + groups + 2
		row(y, h-y, under, .345, .325)
		return out
	}
	normal, final := lay(""), lay(x)
	l.wide = true
	for i, id := range l.ids {
		l.normal[i], l.final[i] = normal[id], final[id]
	}
}

// stays says whether cell i has the room it has with none open.
func (l boardLayout) stays(i int) bool { return l.final[i] == l.normal[i] }

// exitWide is 当前出口 with the nodes it can be changed to under it.
func (u *UI) exitWide(p *pal, box ui.Rect) {
	const head = 250
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		ui.Box().Key("exit").Style(style.Width(style.Fill), style.Height(head), style.NoShrink(true)).Children(func() {
			u.exitNormal(p, ui.Rect{W: box.W, H: head})
		})
		type look struct {
			rid   string
			picks bool
		}
		ui.DynamicOn(func() look { r := u.heroRoute(); return look{r, u.flowPicks(u.snap.Get().Mode, r)} }, func(l look) {
			if !l.picks {
				return
			}
			ui.Column().Key("nodes-of:"+l.rid).Style(style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() {
				u.nodePicker(p, l.rid, box.W, nil, "home")
			})
		})
	})
}

// groupsWideHead is the table's title on the wide board, and, out of rule
// mode, that the groups rest.
func (u *UI) groupsWideHead(p *pal) {
	ui.Row().Style(style.Gap(10), style.Padding(14, paneX, 0, paneX), style.Align(style.Center), style.NoShrink(true)).Children(func() {
		cellKicker(p, "groups", groupsWord())
		ui.Show(func() bool { return u.snap.Get().Mode != "rule" }, func() {
			ui.Text(i18n.T("规则暂停，切换到规则模式后生效", "Rules are paused; the groups take effect again in rule mode")).Style(style.FontSize(textMeta), style.TextColor(p.mute), style.SingleLine(true))
		})
	})
}
