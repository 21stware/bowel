package main

// Provider's QR codes: 扫码 in the add bar reads one (the camera, the
// screen, a picture or the clipboard) into the add bar, where it shows
// what it will be added as before 添加; a provider's 二维码 shows its
// subscription link or node links as a code to scan, copy or save.

import (
	"context"
	"errors"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/provider"
	"github.com/oboo/moho/internal/qr"
)

// provCopyWord is a provider's copy button.
func provCopyWord(kind string) string {
	if kind == "link" {
		return i18n.T("复制节点链接", "Copy links")
	}
	return i18n.T("复制订阅链接", "Copy link")
}

// provCopyWhat is what the copy button copied, for its toast.
func provCopyWhat(kind string) string {
	if kind == "link" {
		return i18n.T("节点链接", "the node links")
	}
	return i18n.T("订阅链接", "the subscription link")
}

// provShareText is what shares a provider.
func (u *UI) provShareText(id string) (string, error) {
	switch {
	case u.prov.share != nil:
		return u.prov.share(id)
	case u.app != nil:
		return u.app.providerShare(id)
	}
	return "", errors.New(i18n.T("无法分享", "Cannot share"))
}

// ---- Reading a code ----

// provScanBtn is 扫码: the ways to read a code.
func (u *UI) provScanBtn(p *pal) {
	// TODO(mygo 1.0): selectBtn no longer takes a context: give the key to the element it makes with .Key
	selectBtn(p, i18n.T("扫码", "Scan QR"), ctlM, false).Menu(u.provScanMenu)
}

// provScanIcon is 扫码 as an icon, in front of the add bar's field.
func (u *UI) provScanIcon(p *pal) {
	b := ui.ButtonBase().Key("scan").Label(i18n.T("扫码", "Scan QR")).Tooltip(i18n.T("扫码", "Scan QR"))
	col := ctlFrame(b, p, ctlPlain, ctlL)
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
	b.Width(ctlL).Padding(0)
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(scanIcon).Size(17, 17).Style(style.TextColor(col))
	})
	b.Menu(u.provScanMenu)
}

// provScanMenu are the ways to read a code.
func (u *UI) provScanMenu(m *ui.Menu) {
	{
		if m.Item(i18n.T("用摄像头扫描", "Scan with the camera")).
			Subtitle(i18n.T("对准手机或纸上的二维码", "Hold up a code on a phone or paper")).Chosen() {
			u.provCameraOpen()
		}
		if m.Item(i18n.T("扫描屏幕上的二维码", "Scan the screen")).
			Subtitle(i18n.T("读取所有显示器上露出的二维码，读到的会框出来", "Reads codes in view on every display, and frames the one it read")).Chosen() && u.app != nil {
			u.provQRScreen()
		}
		m.Separator()
		if m.Item(i18n.T("从图片读取…", "From a picture…")).Chosen() && u.app != nil {
			u.provQR(u.app.qrImageFile)
		}
		if m.Item(i18n.T("从剪贴板里的图片读取", "From a picture on the clipboard")).Chosen() && u.app != nil {
			u.provQR(func(context.Context) (string, error) {
				s, ok, err := u.app.qrClipboard()
				if !ok && err == nil {
					err = errors.New(i18n.T("剪贴板里没有图片", "There is no picture on the clipboard"))
				}
				return s, err
			})
		}
		u.tvScanMenu(m) // an Android tablet's 从手机发送链接 (ui_tv.go)
	}
}

// provQR reads a code off the main thread and puts what it says in the
// add bar; "" (a canceled dialog) changes nothing.
func (u *UI) provQR(read func(context.Context) (string, error)) {
	u.do(func() error {
		s, err := read(bg())
		if err != nil || s == "" || u.win == nil {
			return err
		}
		u.win.Update(func() { u.provQRRead(s) })
		return nil
	})
}

// provQRScreen reads the codes on the screen and frames where they were,
// so that the user sees which code went into the add bar.
func (u *UI) provQRScreen() {
	u.do(func() error {
		s, spots, err := u.app.qrScreen(bg())
		if u.win == nil {
			return err
		}
		u.win.Update(func() {
			for _, sp := range spots {
				u.qrHintShow(sp, err == nil)
			}
			if err == nil && s != "" {
				u.provQRRead(s)
			}
		})
		return err
	})
}

func (u *UI) provQRRead(s string) {
	u.prov.input, u.prov.focus = s, true
	u.toasts = append(u.toasts, i18n.T("已读取二维码，确认后按添加", "QR code read: check it, then Add"))
}

// provCameraOpen opens the camera's dialog and the camera. Frames show
// as they come; every fifth of a second one is searched for a code, and
// the first that reads closes the dialog.
func (u *UI) provCameraOpen() {
	pr := &u.prov
	if u.app == nil || u.win == nil {
		return
	}
	if onAndroid { // no frames to read here: the system's scanner (ui_phone_scan.go)
		u.provScanPhone()
		return
	}
	pr.camGen++
	gen := pr.camGen
	pr.camOpen, pr.camErr, pr.camFrame, pr.camW = true, "", nil, 0
	go func() {
		cam, err := u.app.openCamera(bg())
		u.win.Update(func() {
			switch {
			case gen != pr.camGen || !pr.camOpen:
				if cam != nil {
					go cam.Close()
				}
			case err != nil:
				pr.camErr = err.Error()
			default:
				pr.cam = cam
			}
		})
		if err != nil {
			return
		}
		var searched time.Time
		for frame := range cam.Frames() {
			u.win.Update(func() {
				if gen != pr.camGen {
					return
				}
				if pr.camFrame == nil {
					pr.camFrame = ui.NewBitmap(frame)
				} else {
					pr.camFrame.Update(frame)
				}
				b := frame.Bounds()
				pr.camW = float32(b.Dx()) / float32(b.Dy())
			})
			if time.Since(searched) < 200*time.Millisecond {
				continue
			}
			searched = time.Now()
			texts, err := qr.Decode(frame)
			if err != nil {
				continue
			}
			s, err := provider.FromQR(texts)
			u.win.Update(func() {
				switch {
				case gen != pr.camGen:
				case err != nil:
					pr.camErr = err.Error() // a code, but not one of nodes: keep looking
				default:
					pr.camOpen = false
					u.provQRRead(s)
				}
			})
			if err == nil {
				return
			}
		}
	}()
}

// provCameraTick closes the camera once its dialog has closed.
func (u *UI) provCameraTick() {
	pr := &u.prov
	if pr.camOpen || pr.cam == nil {
		return
	}
	cam := pr.cam
	pr.cam, pr.camFrame = nil, nil
	pr.camGen++
	go cam.Close() // stopRunning waits for the camera
}

func (u *UI) provCameraDialog(p *pal) {
	pr := &u.prov
	// TODO(mygo 1.0): ui.Modal takes a signal in 1.0, not a pointer: keep pr.camOpen in a *ui.Signal and pass it
	// TODO(mygo 1.0): ui.Modal is gone: use ui.Dialog(open, func(panel ui.Element) { … })
	ui.Modal(&pr.camOpen, func() {
		w := dialogW(520)
		ui.Column().Style(style.Gap(12), style.Width(w)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("用摄像头扫描二维码", "Scan a QR code with the camera")).Style(style.FontSize(18), style.FontWeight(700), style.TextColor(p.ink))
			// TODO(mygo 1.0): .Radius(p.r(10)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(w), style.Height(w*292/520), style.Radius(p.r(10)), style.Background(style.Hex("#000000")), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				switch {
				case pr.camFrame != nil:
					// Mirrored, as a mirror shows you: the code moves the way
					// your hand does. It is read as the camera sees it.
					// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
					ui.Image(pr.camFrame).Fit(ui.Cover).Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill)).Scale(-1, 1)
					// TODO(mygo 1.0): .Radius(p.r(14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Size(180, 180).Style(style.Radius(p.r(14)), style.BorderWidth(2), style.BorderColor(style.RGBA(255, 255, 255, .85)))
				case pr.camErr == "":
					ui.Text(i18n.T("正在打开摄像头…", "Opening the camera…")).Style(style.FontSize(12.5), style.TextColor(style.RGBA(255, 255, 255, .7)))
				}
			})
			note, col := i18n.T("把二维码放进框里，读到后会填入添加栏", "Hold the code in the frame: once read, it goes into the add bar"), p.mute
			if pr.camErr != "" {
				note, col = pr.camErr, p.warn
			}
			// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(note).Style(style.FontSize(12), style.TextColor(col))
			ui.Row().Style(style.Justify(style.End)).Children(func() {
				// TODO(mygo 1.0): button no longer takes a context: give the key to the element it makes with .Key
				button(p, i18n.T("取消", "Cancel"), ctlPlain, ctlM).OnClick(func() { pr.camOpen = false })
			})
		})
	}).Key("camera")

}

// ---- Where a code on the screen was ----

// qrHint is a display's frames around the codes read off it, shown for a
// moment over everything, the mouse going through.
type qrHint struct {
	spots qrSpots
	ok    bool // the codes were nodes: they went into the add bar
	shown bool
}

const (
	qrHintIn   = 280 * time.Millisecond
	qrHintStay = 1800 * time.Millisecond
	qrHintOut  = 320 * time.Millisecond
)

// qrHintShow frames the codes on one display: a panel over all apps, the
// size of the display, that fades in, stays and fades out. Main thread.
func (u *UI) qrHintShow(sp qrSpots, ok bool) {
	if u.app == nil {
		return
	}
	h := &qrHint{spots: sp, ok: ok}
	b := sp.Display
	var w *mygo.Window
	w = mygo.NewWindow(mygo.WindowOptions{
		Title: i18n.T("二维码位置", "Where the code is"), X: b.X, Y: b.Y, Width: b.Width, Height: b.Height,
		Frameless: true, Transparent: true, Panel: true, Hidden: true,
		DisableShadow: true, DisableResize: true, DisableMove: true, SkipTaskbar: true,
		Content: ui.View(func() { u.qrHintView(h) }),
	})
	w.SetBounds(b) // X and Y of zero would center it
	w.SetIgnoreMouseEvents(true)
	w.ShowInactive()
	// The first frame draws it faded out; from there it fades in.
	time.AfterFunc(30*time.Millisecond, func() { w.Update(func() { h.shown = true }) })
	time.AfterFunc(qrHintIn+qrHintStay, func() { w.Update(func() { h.shown = false }) })
	time.AfterFunc(qrHintIn+qrHintStay+qrHintOut, w.Close)
}

// qrHintView dims the display but for the code, and frames it with the
// accent; one word above it says what became of it.
func (u *UI) qrHintView(h *qrHint) {
	c := ui.Current()
	c.DisableAnimations()
	useLook(u.shownSettings())
	p := palette()
	c.Root().Style(style.Background(style.Transparent))
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	a := c.Root().Animate("in", map[bool]float32{true: 1, false: 0}[h.shown], qrHintIn)
	edge, ink := p.accent, p.onAccent
	word := i18n.T("已读取这个二维码", "Read this code")
	if !h.ok {
		edge, ink, word = p.warn, style.Hex("#ffffff"), i18n.T("读到了，但不是节点二维码", "Read, but not a code of nodes")
	}
	rs := h.spots.Rects
	// TODO(mygo 1.0): .Opacity(a) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Opacity(a)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i, r := range rs {
			x, y, w, hh := float32(r.X), float32(r.Y), float32(r.Width), float32(r.Height)
			const pad = 10
			if len(rs) == 1 {
				// A shadow wide enough to cover the display dims all but the code.
				// TODO(mygo 1.0): .Left(x - pad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Top(y - pad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(p.r(14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Key(i).Style(style.Position(style.Absolute), style.Left(x-pad), style.Top(y-pad), style.Radius(p.r(14)), style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 6000, Color: style.RGBA(0, 0, 0, .32)})).Size(w+2*pad, hh+2*pad)

			}
			s := 1.18 - .18*a // closes in on the code as it shows
			// TODO(mygo 1.0): .Left(x - pad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Top(y - pad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(p.r(14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(edge) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Shadow(edge.Alpha(.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
			// TODO(mygo 1.0): a transform's origin is an attribute in 1.0 (s.Origin(x, y), fractions of the box, its center when not set)
			ui.Box().Key(100+i).Style(style.Position(style.Absolute), style.Left(x-pad), style.Top(y-pad), style.Radius(p.r(14)), style.BorderWidth(3), style.BorderColor(edge), style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 22, Spread: 2, Color: edge.Alpha(.55)})).Size(w+2*pad, hh+2*pad).
				TransformOrigin(.5, .5).Scale(s, s)
			ty := y - pad - 38
			if ty < 8 {
				ty = y + hh + pad + 10 // no room above: below
			}
			// TODO(mygo 1.0): .Left(x - pad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Top(ty) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(p.r(15)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(edge) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Key(200+i).Style(style.Position(style.Absolute), style.Left(x-pad), style.Top(ty), style.Height(30), style.Padding(0, 13), style.Radius(p.r(15)), style.Align(style.Center), style.Gap(6), style.Background(edge), style.Shadow(style.BoxShadow{X: 0, Y: 4, Blur: 14, Spread: 0, Color: style.RGBA(0, 0, 0, .25)})).Children(func() {
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(word).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(ink), style.MaxLines(1))
			})
		}
	})
}

// ---- Sharing a provider ----

// provShareOpen makes a provider's code and opens the share dialog.
func (u *UI) provShareOpen(id string) {
	pr := &u.prov
	pr.shareID, pr.shareOpen, pr.shareErr = id, true, ""
	pr.shareText, pr.shareCode, pr.shareBmp = "", nil, nil
	text, err := u.provShareText(id)
	if err != nil {
		pr.shareErr = err.Error()
		return
	}
	pr.shareText = text
	code, err := qr.Encode(text)
	if err != nil {
		pr.shareErr = err.Error()
		return
	}
	pr.shareCode, pr.shareBmp = code, ui.NewBitmap(code).Pixelated()
}

func (u *UI) provShareDialog(p *pal) {
	c := ui.Current()
	pr := &u.prov
	if !pr.shareOpen {
		pr.shareBmp, pr.shareCode, pr.shareText = nil, nil, "" // the link is a secret: keep it no longer
	}
	kind := ""
	for _, pv := range u.snap.Providers {
		if pv.ID == pr.shareID {
			kind = pv.Kind
		}
	}
	// TODO(mygo 1.0): ui.Modal takes a signal in 1.0, not a pointer: keep pr.shareOpen in a *ui.Signal and pass it
	// TODO(mygo 1.0): ui.Modal is gone: use ui.Dialog(open, func(panel ui.Element) { … })
	ui.Modal(&pr.shareOpen, func() {
		ui.Column().Style(style.Gap(12), style.Width(dialogW(340)), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(u.providerName(pr.shareID)).Style(style.FontSize(18), style.FontWeight(700), style.TextColor(p.ink), style.MaxLines(1))
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(provKindWord(kind)).Style(style.FontSize(11.5), style.TextColor(p.mute))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if pr.shareBmp != nil {
				// Black on white in either theme, as scanners expect.
				// TODO(mygo 1.0): .Radius(p.r(10)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Size(264, 264).Style(style.Radius(p.r(10)), style.Background(style.Hex("#ffffff"))).Children(func() {
					ui.Image(pr.shareBmp).Style(style.Width(style.Fill), style.Height(style.Fill)).Label(i18n.T("二维码", "QR code"))
				})
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(i18n.T("用 Bowel、Clash Meta、Shadowrocket 等扫码添加", "Scan it with Bowel, Clash Meta, Shadowrocket, …")).Style(style.FontSize(12), style.TextColor(p.mute))
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if pr.shareErr != "" {
				// TODO(mygo 1.0): .TextColor(p.warn) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(pr.shareErr).Style(style.FontSize(12.5), style.TextColor(p.warn), style.Padding(20, 0))
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if pr.shareText != "" {
				// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(pr.shareText).Style(style.Font("SF Mono, Menlo"), style.FontSize(11), style.TextColor(p.ink2), style.MaxLines(3), style.AlignSelf(style.Stretch)).Selectable()

			}
			ui.Row().Style(style.Gap(8), style.Margin(4, 0, 0, 0), style.AlignSelf(style.Stretch)).Children(func() {
				if pr.shareText != "" {
					// TODO(mygo 1.0): button no longer takes a context: give the key to the element it makes with .Key
					button(p, provCopyWord(kind), ctlPlain, ctlM).OnClick(func() {
						c.WriteClipboard(pr.shareText)
						u.toasts = append(u.toasts, i18n.T("已复制", "Copied ")+provCopyWhat(kind))
					})
				}
				if code := pr.shareCode; code != nil {
					name := u.providerName(pr.shareID)
					// TODO(mygo 1.0): button no longer takes a context: give the key to the element it makes with .Key
					button(p, i18n.T("存储图片…", "Save image…"), ctlPlain, ctlM).OnClick(func() {
						if u.app != nil {
							u.do(func() error { return u.app.saveQR(bg(), name, code) })
						}
					})
				}
				ui.Box().Style(style.Grow(1))
				// TODO(mygo 1.0): button no longer takes a context: give the key to the element it makes with .Key
				button(p, i18n.T("完成", "Done"), ctlPlain, ctlM).OnClick(func() { pr.shareOpen = false })
			})
		})
	}).Key("share")

}
