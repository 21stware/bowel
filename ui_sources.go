package main

// Download sources, in the expanded 模式 cell under 开发工具: where npm,
// pip, Go and Cargo get their packages, whether that answers, and one
// press to put it right when it does not. Each is a built-in service of a
// route group, so its official address follows that group; using a mirror
// instead is the tool's own setting, which bowel changes on the press.
// See internal/devtools/sources.go.

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/devtools"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

// nested is what belongs to the row above it: set in, with a rule down
// its left side, so that a list inside a list still reads as one.
func nested(p *pal, content func()) {
	// TODO(mygo 1.0): .BorderColor(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Margin(2, 0, 10, 8), style.Padding(0, 0, 0, 16), style.BorderColor(p.hair), style.BorderWidth(0, 0, 0, 2)).Children(content)
}

// sourceRoute is the route group a source's official address goes by.
func (u *UI) sourceRoute(id string) (r routes.Route, ok bool) {
	s := u.shownSettings()
	all := routes.Build(s.Routing, s.Rules)
	for _, g := range all {
		for _, sv := range g.Services {
			if sv.Builtin && sv.ID == id {
				if !sv.Off {
					return g, true
				}
				// Switched off, its traffic falls to the default group.
				for _, d := range all {
					if d.ID == routes.Default {
						return d, true
					}
				}
			}
		}
	}
	return routes.Route{}, false
}

func (u *UI) sourceFix(src devtools.Source) (kind, mirror string) {
	r, _ := u.sourceRoute(src.ID)
	return src.Fix(r.Direct)
}

func sourcesDown(list []devtools.Source) []devtools.Source {
	var out []devtools.Source
	for _, s := range list {
		if s.Down() {
			out = append(out, s)
		}
	}
	return out
}

func msWord(p devtools.Probe, measured bool) string {
	switch {
	case !measured:
		return ""
	case !p.OK:
		return i18n.T("连不上", "No answer")
	}
	return fmt.Sprintf("%d ms", p.Ms)
}

// wayName is one way of reaching a source, as a row names it.
func (u *UI) wayName(src devtools.Source, mirror string) string {
	if mirror != "" {
		return devtools.MirrorHost(mirror)
	}
	r, ok := u.sourceRoute(src.ID)
	switch {
	case !ok:
		return i18n.T("官方源", "Official source")
	case r.Direct:
		return i18n.T("官方源 · 直接连接", "Official source · direct")
	}
	return fmt.Sprintf(i18n.T("官方源 · 走「%s」", "Official source · via %s"), routes.Title(r))
}

// fixWord is what the fix will do, for its tooltip.
func fixWord(kind, mirror string) string {
	switch kind {
	case devtools.FixMirror:
		return fmt.Sprintf(i18n.T("换成镜像 %s", "Switch to the mirror %s"), devtools.MirrorHost(mirror))
	case devtools.FixOfficial:
		return i18n.T("换回官方源", "Go back to the official source")
	case devtools.FixRoute:
		return i18n.T("让它重新走节点：恢复这个服务默认的路由组", "Send it through a node again: put its service back in its default route group")
	}
	return ""
}

// fixSource does what sourceFix found.
func (u *UI) fixSource(src devtools.Source) {
	kind, mirror := u.sourceFix(src)
	switch kind {
	case devtools.FixMirror, devtools.FixOfficial:
		u.do(func() error { return u.app.setSource(src.ID, mirror) })
	case devtools.FixRoute:
		u.changeRouting(func(st *settings.Settings) { st.Rules = st.Routing.RemoveService(st.Rules, src.ID) }, func() { u.app.probeSources() })
	}
}

func sourcesLine(down []devtools.Source) string {
	if len(down) == 1 {
		return fmt.Sprintf(i18n.T("%s 的下载源连不上", "%s can't reach its source"), down[0].Tool)
	}
	return fmt.Sprintf(i18n.T("%d 个下载源连不上", "%d download sources can't be reached"), len(down))
}

// sourcesSection is the section of the expanded 模式 cell: one sentence,
// the fix when one is needed, and a source to a row when asked for.
func (u *UI) sourcesSection(p *pal) {
	c := ui.Current()
	h := &u.home
	list := u.snap.Sources
	if len(list) == 0 {
		return
	}
	// A source can be changed in a terminal too: look again while shown.
	if u.app != nil && c.Now().Sub(h.srcAt) > 3*time.Second {
		h.srcAt = c.Now()
		go func() {
			u.app.refreshSources()
			u.app.probeSourcesIfOlder(time.Minute)
		}()
	}
	down := sourcesDown(list)
	var fixable []devtools.Source
	for _, s := range down {
		if kind, _ := u.sourceFix(s); kind != "" {
			fixable = append(fixable, s)
		}
	}
	line, col := fmt.Sprintf(i18n.T("%d 个下载源都通", "All %d download sources answer"), len(list)), p.ink2
	if len(down) > 0 {
		line, col = sourcesLine(down), p.warn
	}
	label := i18n.T("查看", "Show")
	if h.srcList {
		label = i18n.T("收起", "Hide")
	}
	toggle := func() { h.srcList = !h.srcList }
	// TODO(mygo 1.0): secHead no longer takes a context: give the key to the element it makes with .Key
	secHead(p, i18n.T("依赖源", "Download sources"), line, col, toggle, func() {
		if len(fixable) > 0 {
			// TODO(mygo 1.0): secLink no longer takes a context: give the key to the element it makes with .Key
			secLink(p, i18n.T("一键修复", "Fix")).OnClick(func() {
				for _, s := range fixable {
					u.fixSource(s)
				}
			})
		}
		// TODO(mygo 1.0): btnChevron no longer takes a context: give the key to the element it makes with .Key
		btnChevron(p, label, h.srcList).OnClick(toggle)
	})
	if !h.srcList {
		return
	}
	// TODO(mygo 1.0): rowsCard no longer takes a context: give the key to the element it makes with .Key
	rowsCard(p, func() {
		for i, s := range list {
			u.sourceRow(p, s, i == 0)
		}
	})
}

// sourceRow is one tool, on the tools' columns: what it downloads from
// now and how that answers, the fix when it does not, and the other ways
// only when asked for.
func (u *UI) sourceRow(p *pal, src devtools.Source, first bool) {
	h := &u.home
	open := h.srcOpen == src.ID
	busy := u.pending("source:" + src.ID)
	now, measured := src.ProbeOf(src.Mirror)
	way := u.wayName(src, src.Mirror)
	if src.Mirror != "" {
		way = fmt.Sprintf(i18n.T("镜像 %s", "Mirror %s"), way)
	}
	flip := func() {
		if open {
			h.srcOpen = ""
		} else {
			h.srcOpen = src.ID
		}
	}
	ui.Column().Key(src.ID).Children(func() {
		gridRow(p, first, src.Tool, way, func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if busy {
				shimmer(ui.Text(i18n.T("正在切换…", "Switching…")).Style(style.FontSize(12), style.FontWeight(600), style.NoWrap(true)), true, p)
				return
			}
			col := p.good
			if src.Down() {
				col = p.warn
			}
			// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(msWord(now, measured)).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(col), style.NoWrap(true))
		}, func() {
			if busy {
				return
			}
			if kind, m := u.sourceFix(src); kind != "" {
				// TODO(mygo 1.0): tb no longer takes a context: give the key to the element it makes with .Key
				tb(p, i18n.T("修复", "Fix"), true).Tooltip(fixWord(kind, m)).OnClick(func() { u.fixSource(src) })
			}
			label := i18n.T("换源", "Change")
			if open {
				label = i18n.T("收起", "Hide")
			}
			// TODO(mygo 1.0): tb no longer takes a context: give the key to the element it makes with .Key
			tb(p, label, false).OnClick(flip)
		}, func() {
			if !open {
				return
			}
			ui.Column().Style(style.Margin(6, 0, 0, 0)).Children(func() {
				for _, m := range append([]string{""}, src.Mirrors...) {
					u.sourceWay(p, src, m, busy)
				}
			})
		}, flip)
	})
}

// sourceWay is one way of reaching a source: pressing it uses it.
func (u *UI) sourceWay(p *pal, src devtools.Source, mirror string, busy bool) {
	key := mirror
	if key == "" {
		key = "official"
	}
	pr, measured := src.ProbeOf(mirror)
	// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key(key).Style(style.Gap(12), style.MinHeight(36), style.Padding(4, 0), style.Align(style.Center), style.BorderColor(p.hair2), style.BorderWidth(1, 0, 0, 0)).Children(func() {
		// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		name := ui.Text(u.wayName(src, mirror)).Style(style.FontSize(12.5), style.TextColor(p.ink), style.SingleLine(true), style.Grow(1), style.Basis(0), style.MinWidth(0))
		if mirror != "" {
			// TODO(mygo 1.0): .Font is an attribute now: put s.Font(…) in the element's Style, given a signal or a function of the state
			name.Font(actMono)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if w := msWord(pr, measured); w != "" {
			col := p.mute
			if !pr.OK {
				col = p.signal
			}
			// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(w).Style(style.FontSize(12), style.TextColor(col), style.NoWrap(true))
		}
		switch {
		case mirror == src.Mirror:
			// TODO(mygo 1.0): .TextColor(p.good) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("使用中", "In use")).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.good), style.NoWrap(true), style.Padding(0, 11))
		case !busy:
			btn(p, i18n.T("用这个", "Use this")).OnClick(func() {
				u.do(func() error { return u.app.setSource(src.ID, mirror) })
			})
		}
	})
}
