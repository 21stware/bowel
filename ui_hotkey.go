package main

// 全局快捷键 in 设置: a field that, clicked, records the next keys pressed
// as the shortcut that shows and hides the main window (#338, app_hotkey.go).
// Esc gives up, Backspace or Delete takes the shortcut away.

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
)

// hotkeyRec is a recording under way in the settings window.
type hotkeyRec struct {
	on bool
	// focus gives the field the keyboard once, as the recording starts:
	// a click elsewhere then takes it away, and ends the recording.
	focus bool
	// mods are the modifiers held so far, shown while nothing else is.
	mods ui.Modifiers
	// hint says why the last keys were not taken.
	hint string
}

// hotkeyKeys names the keys an accelerator can end with.
var hotkeyKeys = map[ui.Key]string{
	ui.KeyA: "A", ui.KeyB: "B", ui.KeyC: "C", ui.KeyD: "D", ui.KeyE: "E", ui.KeyF: "F", ui.KeyG: "G",
	ui.KeyH: "H", ui.KeyI: "I", ui.KeyJ: "J", ui.KeyK: "K", ui.KeyL: "L", ui.KeyM: "M", ui.KeyN: "N",
	ui.KeyO: "O", ui.KeyP: "P", ui.KeyQ: "Q", ui.KeyR: "R", ui.KeyS: "S", ui.KeyT: "T", ui.KeyU: "U",
	ui.KeyV: "V", ui.KeyW: "W", ui.KeyX: "X", ui.KeyY: "Y", ui.KeyZ: "Z",
	ui.Key0: "0", ui.Key1: "1", ui.Key2: "2", ui.Key3: "3", ui.Key4: "4",
	ui.Key5: "5", ui.Key6: "6", ui.Key7: "7", ui.Key8: "8", ui.Key9: "9",
	ui.KeyF1: "F1", ui.KeyF2: "F2", ui.KeyF3: "F3", ui.KeyF4: "F4", ui.KeyF5: "F5", ui.KeyF6: "F6",
	ui.KeyF7: "F7", ui.KeyF8: "F8", ui.KeyF9: "F9", ui.KeyF10: "F10", ui.KeyF11: "F11", ui.KeyF12: "F12",
	ui.KeySpace: "Space", ui.KeyEnter: "Enter", ui.KeyTab: "Tab", ui.KeyBackspace: "Backspace",
	ui.KeyDelete: "Delete", ui.KeyInsert: "Insert", ui.KeyHome: "Home", ui.KeyEnd: "End",
	ui.KeyPageUp: "PageUp", ui.KeyPageDown: "PageDown",
	ui.KeyUp: "Up", ui.KeyDown: "Down", ui.KeyLeft: "Left", ui.KeyRight: "Right",
	ui.KeyMinus: "-", ui.KeyEqual: "=", ui.KeyComma: ",", ui.KeyPeriod: ".", ui.KeySlash: "/",
	ui.KeySemicolon: ";", ui.KeyQuote: "'", ui.KeyBracketLeft: "[", ui.KeyBracketRight: "]",
	ui.KeyBackslash: "\\", ui.KeyBackquote: "`",
}

// hotkeyOf is the accelerator of key pressed with mods, as
// "Ctrl+Alt+Shift+Super+K"; "" for a key it can't name. ok says whether
// it makes a shortcut: one with Ctrl, Alt or Super, or a function key on
// its own, as anything else is what typing uses.
func hotkeyOf(mods ui.Modifiers, key ui.Key) (acc string, ok bool) {
	name := hotkeyKeys[key]
	if name == "" {
		return "", false
	}
	var parts []string
	for _, m := range []struct {
		m    ui.Modifiers
		name string
	}{{ui.Ctrl, "Ctrl"}, {ui.Alt, "Alt"}, {ui.Shift, "Shift"}, {ui.Super, "Super"}} {
		if mods&m.m != 0 {
			parts = append(parts, m.name)
		}
	}
	acc = strings.Join(append(parts, name), "+")
	fn := len(name) >= 2 && name[0] == 'F' && name[1] >= '0' && name[1] <= '9'
	return acc, fn || mods&(ui.Ctrl|ui.Alt|ui.Super) != 0
}

// hotkeyLabel is an accelerator as the system writes shortcuts.
func hotkeyLabel(acc string) string { return hotkeyLabelOn(runtime.GOOS, acc) }

func hotkeyLabelOn(goos, acc string) string {
	if acc == "" {
		return ""
	}
	parts := strings.Split(acc, "+")
	if strings.HasSuffix(acc, "++") { // "Ctrl++": the key is +
		parts = append(parts[:len(parts)-2], "+")
	}
	key, mods := parts[len(parts)-1], parts[:len(parts)-1]
	if goos == "darwin" {
		// The Mac's own order, ⌃⌥⇧⌘, run together.
		var b strings.Builder
		for _, m := range []struct{ name, glyph string }{{"ctrl", "⌃"}, {"alt", "⌥"}, {"shift", "⇧"}, {"super", "⌘"}} {
			for _, h := range mods {
				if hotkeyMod(h) == m.name {
					b.WriteString(m.glyph)
					break
				}
			}
		}
		switch key {
		case "Enter":
			key = "↩"
		case "Tab":
			key = "⇥"
		case "Backspace":
			key = "⌫"
		case "Delete":
			key = "⌦"
		case "Up":
			key = "↑"
		case "Down":
			key = "↓"
		case "Left":
			key = "←"
		case "Right":
			key = "→"
		}
		return b.String() + key
	}
	var out []string
	for _, m := range []struct{ name, word string }{{"ctrl", "Ctrl"}, {"alt", "Alt"}, {"shift", "Shift"}, {"super", superWord(goos)}} {
		for _, h := range mods {
			if hotkeyMod(h) == m.name {
				out = append(out, m.word)
				break
			}
		}
	}
	return strings.Join(append(out, key), "+")
}

// hotkeyMod is a modifier's name as an accelerator may write it, in one
// spelling.
func hotkeyMod(s string) string {
	switch strings.ToLower(s) {
	case "ctrl", "control":
		return "ctrl"
	case "alt", "option":
		return "alt"
	case "shift":
		return "shift"
	case "super", "cmd", "command", "meta", "win":
		return "super"
	}
	return ""
}

func superWord(goos string) string {
	if goos == "windows" {
		return "Win"
	}
	return "Super"
}

// modsLabel is the modifiers held while recording, as hotkeyLabel would
// write them before a key.
func modsLabel(goos string, mods ui.Modifiers) string {
	acc, _ := hotkeyOf(mods, ui.KeyA)
	l := hotkeyLabelOn(goos, acc)
	return strings.TrimSuffix(l, "A")
}

// hotkeyInput is the recording's keys. On the main thread, between frames.
func (u *UI) hotkeyInput(ev ui.InputEvent, saved string) bool {
	r := &u.set.rec
	if !r.on || (ev.Kind != ui.InputKeyDown && ev.Kind != ui.InputKeyUp) {
		return r.on && ev.Kind == ui.InputText // what the keys type goes nowhere
	}
	r.mods = ev.Mods
	if ev.Kind == ui.InputKeyUp || ev.Repeat || hotkeyKeys[ev.Key] == "" {
		return true // a modifier on its own
	}
	switch {
	case ev.Key == ui.KeyEscape && ev.Mods == 0:
		u.endHotkeyRec()
	case (ev.Key == ui.KeyBackspace || ev.Key == ui.KeyDelete) && ev.Mods == 0:
		u.endHotkeyRec()
		if saved != "" {
			u.setOpt(func(s *settings.Settings) { s.ToggleShortcut = "" })
		}
	default:
		acc, ok := hotkeyOf(ev.Mods, ev.Key)
		if !ok {
			r.hint = hotkeyHint()
			return true
		}
		u.endHotkeyRec()
		if acc != saved {
			u.setOpt(func(s *settings.Settings) { s.ToggleShortcut = acc })
		}
	}
	return true
}

func hotkeyHint() string {
	if runtime.GOOS == "darwin" {
		return i18n.T("要带上 ⌘、⌃ 或 ⌥", "Hold ⌘, ⌃ or ⌥ with it")
	}
	return fmt.Sprintf(i18n.T("要带上 Ctrl、Alt 或 %s", "Hold Ctrl, Alt or %s with it"), superWord(runtime.GOOS))
}

// startHotkeyRec starts recording, letting go of the keys there are so
// that they can be recorded again.
func (u *UI) startHotkeyRec() {
	u.set.rec = hotkeyRec{on: true, focus: true}
	if u.app != nil {
		u.app.pauseHotkey()
	}
}

// endHotkeyRec ends a recording, and takes the saved keys back.
func (u *UI) endHotkeyRec() {
	if !u.set.rec.on {
		return
	}
	u.set.rec = hotkeyRec{}
	if u.app != nil {
		u.app.resumeHotkey()
	}
}

// hotkeyOption is the option's row in 通用; not on Android, which has no
// global shortcut (generalSection).
func (u *UI) hotkeyOption(p *pal, s settings.Settings) {
	title := i18n.T("全局快捷键", "Global shortcut")
	desc := i18n.T("在任何地方按下它，显示或隐藏 Bowel 的窗口", "Press it anywhere to show or hide Bowel's window")
	optRow(p, title, desc, func() {
		r := &u.set.rec
		saved := s.ToggleShortcut
		b := ui.ButtonBase().Key("hotkey").Label(title)
		ctlFrame(b, p, ctlPlain, ctlM)
		// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
		b.MinWidth(132)
		if r.on {
			// Recording: the accent, as a field taking keys.
			// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
			b.BorderColor(p.accentLine).Shadow(0, 0, 0, 3, p.accentLine.Alpha(.16))
			// TODO(mygo 1.0): FocusLeft() is gone: run the code in .OnFocusLeave(func() { … })
			if r.focus {
				// TODO(mygo 1.0): .Focus() gives the focus once and returns nothing in 1.0 (called every frame, it kept it): in a view, .AutoFocus(); from a handler, el.Focus()
				b.Focus()
				r.focus = false
			} else if b.FocusLeft() {
				u.endHotkeyRec()
			}
		}
		// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
		b.HandleInput(func(ev ui.InputEvent) bool { return u.hotkeyInput(ev, saved) })
		b.OnClick(func() {
			if !r.on {
				u.startHotkeyRec()
			}
		})
		word, col := hotkeyLabel(saved), p.ink
		switch {
		case r.on && r.mods != 0:
			word = modsLabel(runtime.GOOS, r.mods) + "…"
		case r.on:
			word, col = i18n.T("按下快捷键…", "Press the keys…"), p.mute
		case saved == "":
			word, col = i18n.T("点击录制", "Click to record"), p.mute
		}
		b.Children(func() {
			// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			p.word(word).Style(style.FontSize(12.5), style.FontWeight(500), style.TextColor(col), style.NoWrap(true))
		})
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case r.on && r.hint != "":
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(r.hint).Style(style.FontSize(11.5), style.TextColor(p.mute))
		case r.on:
			// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(i18n.T("Esc 取消", "Esc to cancel")).Style(style.FontSize(11.5), style.TextColor(p.mute))
		case saved != "":
			// TODO(mygo 1.0): iconBtn no longer takes a context: give the key to the element it makes with .Key
			iconBtn(p, "×", 15, i18n.T("清除快捷键", "Clear the shortcut")).
				Tooltip(i18n.T("清除快捷键", "Clear the shortcut")).
				OnClick(func() { u.setOpt(func(s *settings.Settings) { s.ToggleShortcut = "" }) })
		}
	})
}
