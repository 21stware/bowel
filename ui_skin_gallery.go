package main

// The skin gallery in Settings → 皮肤 (docs/skin-format.md, "The
// gallery"): the packs downloaded or loaded on this computer, the gallery
// of bowel.dev/skins with its previews, and 从文件夹载入 for development.
// internal/skingallery does the work; app_skin_gallery.go makes its store.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/skingallery"
)

// skinGalleryUI is the gallery's state, kept on the main thread.
type skinGalleryUI struct {
	open bool // the gallery's dialog is up
	// focus is the skin a bowel://skin/<id> link opened the gallery on
	// (ui_skin_link.go): the dialog shows it alone until 显示全部.
	focus   string
	loading bool
	idx     *skingallery.Index
	err     string
	busy    map[string]string // id → what is under way: "install", "remove"
	// previews are the images downloaded, by URL; nil while one loads, and
	// absent when it failed or none was asked for.
	previews map[string]ui.ImageSource
	asked    map[string]bool
	// devErr is what the last save of a folder loaded for development
	// failed with, by id.
	devErr map[string]string
	// confirm is the pack whose 删除 or 还原内置 asks to be pressed again,
	// since confAt; it stops asking after skinConfirmFor, as Providers' 删除.
	confirm string
	confAt  time.Time
	// loadGen counts the index's fetches, so that only the latest one's
	// answer is shown; loadAt is when it started.
	loadGen int
	loadAt  time.Time
}

// skinFetchFor bounds a fetch of the index; past it (and a little more,
// should its answer be lost on the way) the dialog stops waiting.
const skinFetchFor = 30 * time.Second

// skinConfirmFor is how long a pressed 删除 waits for 确认删除.
const skinConfirmFor = 6 * time.Second

// asking says whether id's removal waits for a second press, and has the
// view redrawn when that stops.
func (g *skinGalleryUI) asking(id string) bool {
	c := ui.Current()
	if g.confirm != id {
		return false
	}
	if left := skinConfirmFor - c.Now().Sub(g.confAt); left > 0 {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(left)
		return true
	}
	g.confirm = ""
	return false
}

// removeText is what removing pk does, said on the step that confirms it.
func removeText(st *skingallery.Store, id, name, version string) string {
	if st.IsBuiltin(id) {
		return fmt.Sprintf(i18n.T("删除下载的「%s」%s，换回内置的版本", "Deletes the downloaded “%s” %s and goes back to the built-in one"), name, version)
	}
	return fmt.Sprintf(phoneSays(i18n.T("「%s」会从这台电脑删除，之后可以在皮肤库重新下载", "“%s” is deleted from this computer; you can download it again from the gallery")), name)
}

// removeButtons are 删除 (or 还原内置), and once pressed, 取消 and the
// danger 确认删除 (确认还原) that removes the pack.
func (u *UI) removeButtons(p *pal, st *skingallery.Store, id, key string) {
	c := ui.Current()
	g := &skinGal
	builtin := st.IsBuiltin(id)
	if !g.asking(id) {
		label := i18n.T("删除", "Remove")
		if builtin {
			label = i18n.T("还原内置", "Revert to built-in")
		}
		// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
		btn(p, label).OnClick(func() { g.confirm, g.confAt = id, c.Now() })
		return
	}
	// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
	btn(p, i18n.T("取消", "Cancel")).OnClick(func() { g.confirm = "" })
	label := i18n.T("确认删除", "Confirm remove")
	if builtin {
		label = i18n.T("确认还原", "Confirm revert")
	}
	// TODO(mygo 1.0): button no longer takes a context: give the key to the element it makes with .Key
	button(p, label, ctlDangerArmed, ctlM).OnClick(func() {
		g.confirm = ""
		u.removeSkin(st, id)
	})
}

var skinGal skinGalleryUI

// galleryUpdate runs fn on the main thread, as what the gallery's
// downloads find comes back, and redraws the settings window. With no
// window to redraw, fn still runs, so the state never waits on a window.
// Tests, which have no window, run it themselves.
var galleryUpdate = func(u *UI, fn func()) {
	if u.set.win.Load() == nil && u.win == nil {
		mygo.RunOnMain(fn)
		return
	}
	u.settingsUpdate(fn)
}

// pickSkinFolder asks for a pack's folder; "" when none was chosen. Tests
// replace it.
var pickSkinFolder = func() (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title: i18n.T("选择皮肤所在的文件夹", "Choose a skin's folder"), Directory: true,
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

// skinGallerySection is drawn under the skins' cards: the packs downloaded
// or loaded, and the ways to get more.
func (u *UI) skinGallerySection(p *pal, s settings.Settings) {
	c := ui.Current()
	st := skinStoreFor(u.app)
	if st == nil {
		return
	}
	g := &skinGal
	var updates map[string]skingallery.Entry
	if g.idx != nil {
		updates = map[string]skingallery.Entry{}
		for _, up := range st.Updates(g.idx) {
			updates[up.Entry.ID] = up.Entry
		}
	}
	optWide(p, i18n.T("下载的皮肤", "Downloaded skins"), i18n.T("从皮肤库下载、或从文件夹载入的皮肤；内置的在上面", "Skins downloaded from the gallery or loaded from a folder; the built-in ones are above"), func() {
		ui.Column().Key("skin-gallery").Style(style.Gap(6), style.Grow(1)).Children(func() {
			installed := st.Installed()
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(installed) == 0 {
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(i18n.T("还没有下载的皮肤。打开皮肤库挑一款，或从文件夹载入自己做的。", "No skins downloaded yet. Pick one from the gallery, or load your own from a folder.")).Style(style.FontSize(12), style.TextColor(p.mute))
			}
			for _, pk := range installed {
				u.installedSkinRow(p, st, pk, s.Skin == pk.ID, updates)
			}
			ui.Row().Style(style.Gap(8), style.Margin(4, 0, 0, 0)).Children(func() {
				// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
				btn(p, i18n.T("皮肤库…", "Skin gallery…")).OnClick(func() {
					g.open = true
					// Opened again after a failure, it tries again.
					if (g.idx == nil || g.err != "") && !g.loading {
						u.fetchSkinIndex(c.Now(), st)
					}
				})
				// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
				btn(p, i18n.T("从文件夹载入…", "Load from folder…")).
					Tooltip(i18n.T("开发皮肤时用：载入一个文件夹，每次保存都重新检查并重画", "For making skins: loads a folder, and checks and redraws it on every save")).
					OnClick(func() { u.loadSkinFolder(st) })
			})
		})
	})
	u.skinGalleryDialog(p, st, s)
}

func (u *UI) installedSkinRow(p *pal, st *skingallery.Store, pk skingallery.Pack, on bool, updates map[string]skingallery.Entry) {
	g := &skinGal
	// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("installed-"+pk.ID).Style(style.Gap(8), style.Padding(6, 0), style.Align(style.Center), style.BorderColor(p.hair2), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		// TODO(mygo 1.0): .Background(style.Hex(accentHex(pk.Accent, p.dark))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Size(12, 12).Style(style.Radius(6), style.Background(style.Hex(accentHex(pk.Accent, p.dark))), style.NoShrink(true))
		// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(pk.Name(i18n.Lang())).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(p.ink), style.NoWrap(true))
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("v"+pk.Version).Style(style.FontSize(11), style.TextColor(p.mute), style.NoWrap(true))
		if pk.Dev {
			tag(p, i18n.T("开发中", "In development"), p.ink2)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if msg := g.devErr[pk.ID]; msg != "" {
			// TODO(mygo 1.0): .TextColor(p.signal) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(msg).Style(style.FontSize(11), style.TextColor(p.signal), style.MaxLines(1), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0)).Tooltip(msg)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if g.confirm == pk.ID && !pk.Dev {
			msg := removeText(st, pk.ID, pk.Name(i18n.Lang()), pk.Version)
			// TODO(mygo 1.0): .TextColor(p.signal) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(msg).Style(style.FontSize(12), style.TextColor(p.signal), style.MaxLines(1), style.Ellipsis("…"), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Tooltip(msg)
		} else {
			ui.Box().Style(style.Grow(1))
		}
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch busy := g.busy[pk.ID]; {
		case busy == "install":
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("正在更新…", "Updating…")).Style(style.FontSize(12), style.TextColor(p.mute))
			return
		case busy == "remove":
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("正在删除…", "Removing…")).Style(style.FontSize(12), style.TextColor(p.mute))
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if e, ok := updates[pk.ID]; ok {
			if err := st.Installable(e); err != nil {
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf(i18n.T("%s 需要 Bowel %s", "%s needs Bowel %s"), e.Version, e.MinApp).Style(style.FontSize(11), style.TextColor(p.mute))
			} else {
				// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
				btn(p, fmt.Sprintf(i18n.T("更新到 %s", "Update to %s"), e.Version)).OnClick(func() { u.installSkin(st, e, false) })
			}
		}
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case on:
			// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("使用中", "In use")).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.ink2))
		case skinUsable(pk.ID):
			id := pk.ID
			// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
			btn(p, i18n.T("使用", "Use")).OnClick(func() { u.setOpt(func(s *settings.Settings) { skinPick(s, id) }) })
		}
		if pk.Dev {
			// The folder stays where it is: one press is enough.
			// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
			btn(p, i18n.T("停止载入", "Unload")).OnClick(func() { u.removeSkin(st, pk.ID) })
			return
		}
		u.removeButtons(p, st, pk.ID, "remove-"+pk.ID)
	})
}

func (u *UI) fetchSkinIndex(now time.Time, st *skingallery.Store) {
	g := &skinGal
	g.loading, g.err = true, ""
	g.loadGen++
	gen := g.loadGen
	g.loadAt = now
	go func() {
		ctx, cancel := context.WithTimeout(bg(), skinFetchFor)
		defer cancel()
		idx, err := st.Fetch(ctx)
		galleryUpdate(u, func() {
			if gen != g.loadGen {
				return // a newer fetch answers
			}
			g.loading = false
			if err != nil {
				g.err = skinErrText(err)
				return
			}
			g.idx = idx
		})
	}()
}

// installSkin downloads e; use puts it on once it is here.
func (u *UI) installSkin(st *skingallery.Store, e skingallery.Entry, use bool) {
	g := &skinGal
	if g.busy[e.ID] != "" {
		return
	}
	if g.busy == nil {
		g.busy = map[string]string{}
	}
	g.busy[e.ID] = "install"
	go func() {
		err := st.Install(bg(), e)
		galleryUpdate(u, func() {
			delete(g.busy, e.ID)
			name := e.Name(i18n.Lang())
			if err != nil {
				u.set.toasts = append(u.set.toasts, fmt.Sprintf(i18n.T("没能下载「%s」：%s", "Couldn't download “%s”: %s"), name, skinErrText(err)))
				return
			}
			u.set.toasts = append(u.set.toasts, fmt.Sprintf(i18n.T("已下载「%s」%s", "Downloaded “%s” %s"), name, e.Version))
			if use && skinUsable(e.ID) {
				u.setOpt(func(s *settings.Settings) { skinPick(s, e.ID) })
			}
		})
	}()
}

func (u *UI) removeSkin(st *skingallery.Store, id string) {
	g := &skinGal
	if g.busy[id] != "" {
		return
	}
	if g.busy == nil {
		g.busy = map[string]string{}
	}
	g.busy[id] = "remove"
	inUse := u.shownSettings().Skin == id
	name := id
	for _, pk := range st.Installed() {
		if pk.ID == id {
			name = pk.Name(i18n.Lang())
		}
	}
	go func() {
		err := st.Remove(id)
		galleryUpdate(u, func() {
			delete(g.busy, id)
			delete(g.devErr, id)
			if err != nil {
				u.set.toasts = append(u.set.toasts, skinErrText(err))
				return
			}
			u.set.toasts = append(u.set.toasts, fmt.Sprintf(i18n.T("已删除「%s」", "Removed “%s”"), name))
			// The skin in use is gone: back to paper, as when it fails to load.
			if inUse && !st.Has(id) {
				u.setOpt(func(s *settings.Settings) { skinPick(s, skingallery.Fallback) })
			}
		})
	}()
}

func (u *UI) loadSkinFolder(st *skingallery.Store) {
	g := &skinGal
	go func() {
		dir, err := pickSkinFolder()
		if err != nil || dir == "" {
			if err != nil {
				galleryUpdate(u, func() { u.set.toasts = append(u.set.toasts, err.Error()) })
			}
			return
		}
		id, err := st.LoadDir(dir, func(id string, err error) {
			galleryUpdate(u, func() {
				if g.devErr == nil {
					g.devErr = map[string]string{}
				}
				if err != nil {
					g.devErr[id] = firstLine(err.Error())
				} else {
					delete(g.devErr, id)
				}
			})
		})
		galleryUpdate(u, func() {
			if err != nil {
				u.set.toasts = append(u.set.toasts, fmt.Sprintf(i18n.T("这个文件夹里的皮肤没通过检查：%s", "The skin in this folder doesn't pass the checks: %s"), skinErrText(err)))
				return
			}
			u.set.toasts = append(u.set.toasts, fmt.Sprintf(i18n.T("已载入「%s」，保存后会自动重画", "Loaded “%s”; it redraws whenever you save"), id))
		})
	}()
}

// skinErrText says err to people: the first finding of a pack that failed
// its checks, or what went wrong.
func skinErrText(err error) string {
	var fs skingallery.Findings
	switch {
	case errors.Is(err, skingallery.ErrSignature):
		return i18n.T("皮肤库的签名不对，可能被篡改，没有使用", "The gallery's signature doesn't match; it may have been tampered with, and was not used")
	case errors.Is(err, skingallery.ErrHash):
		return i18n.T("下载的文件和皮肤库登记的不一致", "The download doesn't match what the gallery lists")
	case errors.Is(err, skingallery.ErrBuiltin):
		return i18n.T("内置的皮肤不能删除", "A built-in skin can't be removed")
	case errors.As(err, &fs) && len(fs) > 0:
		if len(fs) == 1 {
			return fs[0].String()
		}
		return fmt.Sprintf(i18n.T("%s（还有 %d 处）", "%s (and %d more)"), fs[0].String(), len(fs)-1)
	}
	return firstLine(err.Error())
}

// skinGalleryDialog is the gallery: every pack of the index, with its
// preview and what can be done with it here.
func (u *UI) skinGalleryDialog(p *pal, st *skingallery.Store, s settings.Settings) {
	c := ui.Current()
	g := &skinGal
	if g.loading {
		// A fetch is bounded by skinFetchFor; an answer that never came
		// back must not keep the dialog waiting, nor hide 刷新.
		if left := skinFetchFor + 5*time.Second - c.Now().Sub(g.loadAt); left > 0 {
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(left)
		} else {
			g.loading, g.err = false, i18n.T("皮肤库没有回应，点「刷新」再试", "The gallery didn't answer; press Refresh to try again")
			g.loadGen++ // a late answer is not shown over it
		}
	}
	if !g.open {
		g.focus = ""
	}
	// TODO(mygo 1.0): ui.Modal takes a signal in 1.0, not a pointer: keep g.open in a *ui.Signal and pass it
	// TODO(mygo 1.0): ui.Modal is gone: use ui.Dialog(open, func(panel ui.Element) { … })
	ui.Modal(&g.open, func() {
		ui.Column().Style(style.Gap(10), style.Width(dialogW(660))).Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(i18n.T("皮肤库", "Skin gallery")).Style(style.FontSize(18), style.FontWeight(700), style.TextColor(p.ink))
				ui.Box().Style(style.Grow(1))
				if !g.loading {
					// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
					btn(p, i18n.T("刷新", "Refresh")).OnClick(func() { u.fetchSkinIndex(c.Now(), st) })
				}
			})
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("来自 bowel.dev/skins 的皮肤，都只是数据，不运行代码。下载前会核对皮肤库的签名和每个文件的哈希。", "Skins from bowel.dev/skins: data only, no code runs. The gallery's signature and each file's hash are checked before a download is used.")).Style(style.FontSize(12), style.TextColor(p.mute))
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch {
			case g.loading:
				// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(i18n.T("正在读取皮肤库…", "Reading the gallery…")).Style(style.FontSize(13), style.TextColor(p.ink2), style.Padding(20, 0))
			case g.err != "":
				// TODO(mygo 1.0): .TextColor(p.signal) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf(i18n.T("读不到皮肤库：%s", "Couldn't read the gallery: %s"), g.err).Style(style.FontSize(13), style.TextColor(p.signal), style.Padding(20, 0))
			case g.focus != "" && (g.idx != nil || !skingallery.ValidID(g.focus)):
				u.skinLinkFocus(p, st, s) // ui_skin_link.go
			case g.idx != nil && len(g.idx.Packs) == 0:
				// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(i18n.T("皮肤库里还没有皮肤。", "The gallery has no skins yet.")).Style(style.FontSize(13), style.TextColor(p.ink2), style.Padding(20, 0))
			case g.idx != nil:
				installed := map[string]skingallery.Pack{}
				for _, pk := range st.Installed() {
					installed[pk.ID] = pk
				}
				ui.ScrollView().Key("skin-gallery-list").Style(style.MaxHeight(470)).Children(func() {
					ui.Row().Style(style.Wrap(true), style.Gap(12)).Children(func() {
						for _, e := range g.idx.Packs {
							pk, has := installed[e.ID]
							u.galleryCard(p, st, e, pk, has, s.Skin == e.ID)
						}
					})
				})
			}
			ui.Row().Style(style.Justify(style.End)).Children(func() {
				// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
				btn(p, i18n.T("关闭", "Close")).OnClick(func() { g.open = false })
			})
		})
	}).Key("skin-gallery-dialog")

}

// previewOf is the preview to show of e, by the appearance in use, loading
// it the first time; nil until it is here, or when there is none.
func (u *UI) previewOf(st *skingallery.Store, e skingallery.Entry, dark bool) ui.ImageSource {
	g := &skinGal
	url := st.Preview(e, e.Cover(dark))
	if url == "" {
		return nil
	}
	if img, ok := g.previews[url]; ok {
		return img
	}
	if g.asked[url] {
		return nil
	}
	if g.asked == nil {
		g.asked, g.previews = map[string]bool{}, map[string]ui.ImageSource{}
	}
	g.asked[url] = true
	go func() {
		b, err := st.PreviewBytes(bg(), url)
		var img ui.ImageSource
		if err == nil {
			img, err = ui.DecodeImage(b)
		}
		if err != nil {
			return // the card keeps its swatch
		}
		galleryUpdate(u, func() { g.previews[url] = img })
	}()
	return nil
}

func (u *UI) galleryCard(p *pal, st *skingallery.Store, e skingallery.Entry, pk skingallery.Pack, has, on bool) {
	g := &skinGal
	lang := i18n.Lang()
	// TODO(mygo 1.0): .Radius(p.r(10)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("gallery-"+e.ID).Style(style.Width(200), style.Gap(6), style.Padding(6), style.Radius(p.r(10)), style.BorderWidth(1), style.BorderColor(p.hair)).Children(func() {
		img := u.previewOf(st, e, p.dark)
		// TODO(mygo 1.0): .Radius(p.r(7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(style.Hex(accentHex(e.Accent, p.dark)).Alpha(.18)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Height(118), style.Radius(p.r(7)), style.Overflow(style.Clip), style.Background(style.Hex(accentHex(e.Accent, p.dark)).Alpha(.18)), style.BorderWidth(1), style.BorderColor(p.hair2)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if img != nil {
				ui.Image(img).Fit(ui.Cover).Style(style.Width(186), style.Height(118))
				return
			}
			ui.Column().Style(style.Padding(12), style.Gap(6)).Children(func() {
				// TODO(mygo 1.0): .Background(style.Hex(accentHex(e.Accent, p.dark))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Size(36, 9).Style(style.Radius(4), style.Background(style.Hex(accentHex(e.Accent, p.dark))))
				// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(e.Name(lang)).Style(style.FontSize(20), style.FontWeight(700), style.TextColor(p.ink2), style.NoWrap(true))
			})
		})
		ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(e.Name(lang)).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(p.ink), style.NoWrap(true), style.Shrink(1), style.MinWidth(0), style.Ellipsis("…"))
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("v"+e.Version).Style(style.FontSize(11), style.TextColor(p.mute), style.NoWrap(true))
			if e.Dark && !e.Light {
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(i18n.T("深色", "Dark")).Style(style.FontSize(10.5), style.TextColor(p.mute))
			}
		})
		if n := e.Note(lang); n != "" {
			// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(n).Style(style.FontSize(11.5), style.TextColor(p.ink2), style.MaxLines(2), style.Ellipsis("…")).Tooltip(n)
		}
		if len(e.Tags) > 0 {
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(strings.Join(e.Tags, " · ")).Style(style.FontSize(10.5), style.TextColor(p.mute), style.MaxLines(1))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if has && !pk.Dev && g.confirm == e.ID {
			// TODO(mygo 1.0): .TextColor(p.signal) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(removeText(st, e.ID, e.Name(lang), pk.Version)).Style(style.FontSize(11.5), style.TextColor(p.signal), style.MaxLines(3))
		}
		if g.focus == e.ID {
			return // skinLinkFocus has its buttons
		}
		ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Margin(2, 0, 0, 0)).Children(func() {
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch busy := g.busy[e.ID]; {
			case busy == "install":
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(i18n.T("正在下载…", "Downloading…")).Style(style.FontSize(12), style.TextColor(p.mute))
				return
			case busy == "remove":
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(i18n.T("正在删除…", "Removing…")).Style(style.FontSize(12), style.TextColor(p.mute))
				return
			case st.IsBuiltin(e.ID) && !has && !st.BuiltinUpdate(e):
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(i18n.T("内置", "Built in")).Style(style.FontSize(12), style.TextColor(p.mute))
				return
			}
			tooNew := st.Installable(e)
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch {
			case has && skingallery.Compare(e.Version, pk.Version) <= 0:
				// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(i18n.T("已下载", "Downloaded")).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.ink2))
			case tooNew != nil:
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf(i18n.T("需要 Bowel %s", "Needs Bowel %s"), e.MinApp).Style(style.FontSize(12), style.TextColor(p.mute)).
					Tooltip(i18n.T("这款皮肤要更新版本的 Bowel 才能正确显示", "This skin needs a newer Bowel to draw right"))
			case has:
				// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
				btn(p, fmt.Sprintf(i18n.T("更新到 %s", "Update to %s"), e.Version)).OnClick(func() { u.installSkin(st, e, false) })
			default:
				// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
				btn(p, i18n.T("下载", "Download")).OnClick(func() { u.installSkin(st, e, false) })
			}
			ui.Box().Style(style.Grow(1))
			if has && !pk.Dev {
				if on {
					// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(i18n.T("使用中", "In use")).Style(style.FontSize(11), style.TextColor(p.mute))
				}
				u.removeButtons(p, st, e.ID, "gallery-remove-"+e.ID)
			}
		})
	})
}
