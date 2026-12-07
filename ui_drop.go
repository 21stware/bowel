package main

import (
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
)

// dropState is a backup dropped on the window, waiting for its password.
type dropState struct {
	open bool
	path string
	pass string
}

// dropFiles takes files dropped on the window. A .bowel backup opens the
// password dialog (empty for an unencrypted one); a Clash config or node list
// is added as a Provider, which is what the same file does from the menu.
func (u *UI) dropFiles(paths []string) {
	for _, path := range paths {
		switch strings.ToLower(filepath.Ext(path)) {
		case ".bowel":
			u.drop = dropState{open: true, path: path}
		case ".yaml", ".yml", ".txt", ".conf":
			name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
			go func(path, name string) {
				if err := u.app.addFileAs(path, name); err != nil {
					u.win.Update(func() { u.toasts = append(u.toasts, err.Error()) })
				}
			}(path, name)
		}
	}
}

// dropDialog asks for the backup's password and imports it: what the 备份与恢复
// page asks for, without going there first.
func (u *UI) dropDialog(p *pal) {
	if !u.drop.open {
		return
	}
	d := &u.drop
	// TODO(mygo 1.0): ui.Modal takes a signal in 1.0, not a pointer: keep d.open in a *ui.Signal and pass it
	// TODO(mygo 1.0): ui.Modal is gone: use ui.Dialog(open, func(panel ui.Element) { … })
	ui.Modal(&d.open, func() {
		// TODO(mygo 1.0): .Radius(p.r(12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(p.sheet) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Gap(10), s.Width(380), s.Padding(16), s.Radius(p.r(12)), s.Background(p.sheet), s.BorderWidth(1), s.BorderColor(p.hair), s.Shadow(s.BoxShadow{X: 0, Y: 12, Blur: 32, Spread: 0, Color: s.RGBA(0, 0, 0, .18)})).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("导入配置备份", "Import a configuration backup")).Style(s.FontSize(16), s.FontWeight(700), s.TextColor(p.ink))
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(filepath.Base(d.path)).Style(s.FontSize(12), s.TextColor(p.mute), s.MaxLines(1), s.Ellipsis("…"))
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.pass in a *ui.Signal and pass it
			ctlField(ui.TextInput(&d.pass).Password(true).Placeholder(i18n.T("密码，未加密则留空", "Password; empty if none")).
				Label(i18n.T("密码", "Password")).AutoFocus(), p, ctlM)
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				// TODO(mygo 1.0): button no longer takes a context: give the key to the element it makes with .Key
				button(p, i18n.T("取消", "Cancel"), ctlPlain, ctlM).OnClick(func() { d.open = false })
				// TODO(mygo 1.0): button no longer takes a context: give the key to the element it makes with .Key
				button(p, i18n.T("导入", "Import"), ctlPrimary, ctlM).OnClick(func() {
					path, pass := d.path, d.pass
					d.open, d.pass = false, ""
					go func() {
						if err := u.app.importConfig(path, pass); err != nil {
							u.win.Update(func() { u.toasts = append(u.toasts, err.Error()) })
						}
					}()
				})
			})
		})
	}).Key("drop-import")

}
