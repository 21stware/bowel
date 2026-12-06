package main

import (
	"path/filepath"
	"strings"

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
func (u *UI) dropDialog(c *ui.Context, p *pal) {
	if !u.drop.open {
		return
	}
	d := &u.drop
	ui.Modal(c.Key("drop-import"), &d.open, func() {
		ui.Column(c).Gap(10).Width(380).Padding(16).Radius(p.r(12)).Background(p.sheet).Border(1, p.hair).Shadow(0, 12, 32, 0, ui.RGBA(0, 0, 0, .18)).Children(func() {
			ui.Text(c, i18n.T("导入配置备份", "Import a configuration backup")).FontSize(16).FontWeight(700).TextColor(p.ink)
			ui.Text(c, filepath.Base(d.path)).FontSize(12).TextColor(p.mute).MaxLines(1).Ellipsis("…")
			ctlField(ui.TextInput(c, &d.pass).Password().Placeholder(i18n.T("密码，未加密则留空", "Password; empty if none")).
				Label(i18n.T("密码", "Password")).AutoFocus(), p, ctlM)
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				button(c.Key("drop-cancel"), p, i18n.T("取消", "Cancel"), ctlPlain, ctlM).OnClick(func() { d.open = false })
				button(c.Key("drop-ok"), p, i18n.T("导入", "Import"), ctlPrimary, ctlM).OnClick(func() {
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
	})
}
