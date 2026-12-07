package main

// Rule sets in 路由组: a service whose rules come from a link or a file. It
// moves, switches off and goes like any other; only its rules are someone
// else's. Design: prototype/groups.html.

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/ruleset"
)

// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// ruleSetDraft is the 导入规则集 panel.
type ruleSetDraft struct {
	open      bool
	text      string
	input     ui.Handle
	focus     bool
	asked     string // what was last sent to be checked
	gen       int    // an answer to an older question is dropped
	checking  bool
	checked   *ruleset.Checked
	err       string
	dup       *routes.Service
	importing bool
}

func (u *UI) openRuleSetImport() {
	d := &u.routes.rs
	*d = ruleSetDraft{open: true, focus: true, gen: d.gen + 1}
}

func (u *UI) closeRuleSetImport() {
	d := &u.routes.rs
	d.open, d.checking = false, false
	d.gen++
}

// checkDraft looks at the source as typed, a moment after typing stops.
func (u *UI) checkDraft(all []routes.Route) {
	d := &u.routes.rs
	src := strings.TrimSpace(d.text)
	if src == d.asked {
		return
	}
	d.gen++
	gen := d.gen
	d.asked, d.checked, d.err, d.dup, d.checking = src, nil, "", nil, false
	if sv, dup := routes.FindSource(all, src); src != "" && dup {
		d.dup = &sv
		return
	}
	if src == "" || u.app == nil {
		return
	}
	d.checking = true
	go func() {
		time.Sleep(400 * time.Millisecond)
		alive := make(chan bool, 1)
		u.win.Update(func() { alive <- d.gen == gen })
		if !<-alive {
			return
		}
		c, err := u.app.checkRuleSet(context.Background(), src)
		u.win.Update(func() {
			if d.gen != gen {
				return
			}
			d.checking, d.checked = false, c
			if err != nil {
				d.err = err.Error()
			}
		})
	}()
}

// ruleSetImport is the panel: a source, what it holds, and 导入, which is the
// confirmation.
func (u *UI) ruleSetImport(p *pal, all []routes.Route, r routes.Route) {
	st := &u.routes
	d := &st.rs
	u.checkDraft(all)
	if d.focus {
		d.focus = false
		if focusUnasked() {
			d.input.Focus()
		}
	}
	ready := d.checked != nil && !d.importing
	add := func() {
		if !ready {
			return
		}
		checked, group := d.checked, r.ID
		d.importing = true
		go func() {
			id, err := u.app.importRuleSet(checked, group)
			u.win.Update(func() {
				d.importing = false
				if err != nil {
					d.err, d.checked = err.Error(), nil
					return
				}
				u.closeRuleSetImport()
				st.svc = id
				u.clearRuleDraft()
			})
		}()
	}
	// TODO(mygo 1.0): .Radius(p.r(10)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(p.card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("import").Style(style.Gap(6), style.Padding(12, 14), style.Margin(0, 0, 10, 0), style.Radius(p.r(10)), style.Background(p.card), style.BorderWidth(1), style.BorderColor(p.hair)).Children(func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.text in a *ui.Signal and pass it
			// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
			in := ui.TextInput(&d.text).
				Placeholder("https://example.com/rules.yaml").Key("src").Bind(&d.input).Label(i18n.T("规则集来源", "Rule set source"))

			ctlField(in, p, ctlM).Style(style.Font(actMono), style.Grow(1), style.Basis(0), style.MinWidth(0))
			in.OnSubmit(func() {
				add()
			})
			// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
			btn(p, i18n.T("选择文件…", "Choose file…")).OnClick(func() {
				if u.app == nil {
					return
				}
				go func() {
					path, err := u.app.pickRuleSetFile(bg())
					if err != nil {
						u.toast(err.Error())
					} else if path != "" {
						u.win.Update(func() { d.text = path })
					}
				}()
			})
		})
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case d.checking:
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			shimmer(ui.Text(i18n.T("正在下载并检查…", "Downloading and checking…")).Style(style.FontSize(11.5), style.TextColor(p.mute)), true, p).Style(style.NoShrink(true))
		case d.dup != nil:
			sv := *d.dup
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf(i18n.T("已经导入到「%s」了", "Already imported to %s"), u.routeName(sv.Group)).Style(style.FontSize(11.5), style.TextColor(p.ink2))
				ui.ButtonBase().Key("see").OnClick(func() { u.closeRuleSetImport(); u.openRoutes(sv.Group, sv.ID) }).Children(func() {
					// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(i18n.T("查看", "View")).Style(style.FontSize(11.5), style.FontWeight(600), style.Underline(true), style.TextColor(p.ink), style.NoWrap(true))
				})
			})
		case d.err != "":
			// TODO(mygo 1.0): .TextColor(p.signal) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(d.err).Style(style.FontSize(11.5), style.TextColor(p.signal))
		case d.checked != nil:
			set := d.checked.Set
			// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(ruleSetCount(len(set.Rules), set.Skipped)+" · "+fmt.Sprintf(i18n.T("来自 %s", "from %s"), ruleSetWhere(d.checked.Source))).Style(style.FontSize(11.5), style.FontWeight(600), style.TextColor(p.ink2))
			// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf(i18n.T("命中的流量走「%s」。和这个路由组里的其他规则一样，按它在列表里的位置匹配：上面的路由组先匹配。", "Matching traffic goes by %s. Like the group's other rules, it is tried where the group is in the list: the groups above come first."), u.routeName(r.ID)).Style(style.FontSize(12), style.TextColor(p.ink2))
		default:
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("粘贴规则集链接，或选择本地 .yaml / .list 文件。", "Paste a link to a rule set, or choose a local .yaml or .list file.")).Style(style.FontSize(11.5), style.TextColor(p.faint))
		}
		ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Padding(2, 0, 0, 0)).Children(func() {
			ui.Spacer()
			// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
			btn(p, i18n.T("取消", "Cancel")).OnClick(u.closeRuleSetImport)
			// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
			b := btn(p, i18n.T("导入", "Import"))
			if ready {
				b.OnClick(add)
			} else {
				// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
				b.Style(ui.LiveOpacity(.45))
			}
		})
	})
}

func ruleSetCount(n, skipped int) string {
	s := fmt.Sprintf(i18n.T("%d 条规则", "%d rules"), n)
	if skipped > 0 {
		s += fmt.Sprintf(i18n.T("，跳过 %d 条不支持的", ", %d unsupported skipped"), skipped)
	}
	return s
}

// ruleSetWhere is a source in a word or two: a link's host.
func ruleSetWhere(source string) string {
	if ruleset.Local(source) {
		return i18n.T("本地文件", "Local file")
	}
	_, rest, _ := strings.Cut(source, "://")
	host, _, _ := strings.Cut(rest, "/")
	return host
}

func ruleSetUpdated(v RuleSetView) string {
	return fmt.Sprintf(i18n.T("%s更新", "updated %s"), strings.ToLower(ago(v.UpdatedAt)))
}

// ruleSetRowWord is a rule set in its row, under its name.
func (u *UI) ruleSetRowWord(s routes.Service) (string, bool) {
	v, ok := u.snap.RuleSets[s.ID]
	switch {
	case s.Off:
		return i18n.T("已停用，这些规则不再生效", "Off: these rules no longer apply"), false
	case !ok:
		return i18n.T("本地副本不见了，点开后更新", "The saved copy is gone. Open it and update"), true
	case v.Error != "":
		return i18n.T("更新失败，继续使用上次的规则", "Update failed; still using the last rules"), true
	}
	return fmt.Sprintf(i18n.T("%d 条规则", "%d rules"), v.Count) + " · " + ruleSetUpdated(v) + " · " + ruleSetWhere(s.Source), false
}

// ruleSetBody is an open rule set: where it comes from, how that is going,
// and a taste of what it holds.
func (u *UI) ruleSetBody(p *pal, s routes.Service) {
	local := ruleset.Local(s.Source)
	busy := u.pending("ruleset:" + s.ID)
	v, have := u.snap.RuleSets[s.ID]
	ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Padding(4, 0, 0, 0)).Children(func() {
		// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(s.Source).Style(style.Font(actMono), style.FontSize(12), style.TextColor(p.ink2), style.SingleLine(true), style.Grow(1), style.Basis(0), style.MinWidth(0)).Tooltip(s.Source)
		label := i18n.T("更新", "Update")
		if local {
			label = i18n.T("重新读取", "Read again")
		}
		// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
		b := btn(p, label)
		if !busy && u.app != nil {
			b.OnClick(func() { u.do(func() error { return u.app.updateRuleSet(bg(), s.ID) }) })
		}
	})
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case busy:
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		shimmer(ui.Text(i18n.T("正在更新…", "Updating…")).Style(style.FontSize(11.5), style.TextColor(p.mute)), true, p).Style(style.NoShrink(true))
	case !have:
		// TODO(mygo 1.0): .TextColor(p.signal) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(i18n.T("本地副本不见了，点更新重新获取", "The saved copy is gone. Update to fetch it again")).Style(style.FontSize(11.5), style.TextColor(p.signal))
	case v.Error != "":
		// TODO(mygo 1.0): .TextColor(p.signal) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf(i18n.T("更新失败，继续使用上次的 %d 条规则：%s", "Update failed; still using the last %d rules: %s"), v.Count, v.Error).Style(style.FontSize(11.5), style.TextColor(p.signal))
	default:
		how := i18n.T("每天自动更新", "updates daily")
		if local {
			how = i18n.T("本地文件，不自动更新", "local file, doesn't update by itself")
		}
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(ruleSetCount(v.Count, v.Skipped)+" · "+ruleSetUpdated(v)+" · "+how).Style(style.FontSize(11.5), style.TextColor(p.mute))
	}
	if !have {
		return
	}
	ui.Column().Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, l := range v.Preview {
			// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Key(l.Text).Style(style.Gap(10), style.Padding(5, 0), style.Align(style.Center), style.BorderColor(p.hair2), style.BorderWidth(0, 0, 1, 0)).Children(func() {
				kindMark(p.mute, l.Kind)
				// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(l.Shown()).Style(style.Font(actMono), style.FontSize(12.5), style.TextColor(p.ink), style.SingleLine(true), style.Grow(1), style.Basis(0), style.MinWidth(0))
			})
		}
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if more := v.Count - len(v.Preview); more > 0 {
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf(i18n.T("还有 %d 条，由来源维护，这里不能单独改。", "%d more, kept by the source; they can't be edited here."), more).Style(style.FontSize(11.5), style.TextColor(p.mute))
	}
}

// matchRuleSet lets 测试一个地址 look inside the rule sets.
func (u *UI) matchRuleSet() func(id, host, ip string) (string, bool) {
	if u.app == nil {
		return nil
	}
	return u.app.matchRuleSet
}
