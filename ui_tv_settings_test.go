//go:build mygo0

package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/settings"
)

// tvSetFixture is a TV's window on 设置 › 全部设置, the remote's focus on.
func tvSetFixture(t *testing.T) (*UI, *ui.Tester) {
	t.Helper()
	asTV(t)
	// TODO(mygo 1.0): ui.SpatialFocus is not in 1.0: see docs/ui/migration.md
	ui.SpatialFocus = true
	t.Cleanup(func() { ui.SpatialFocus = false })
	u := fixtureUI()
	u.snap.Settings = settings.Defaults.Clone()
	u.page = "settings"
	tt := ui.NewTester(u.view, 960, 540)
	tt.Advance(time.Second)
	return u, tt
}

// tvPress presses key on the remote and lets the frame settle.
func tvPress(tt *ui.Tester, key ui.Key) {
	tt.Key(0, key)
	tt.Advance(400 * time.Millisecond)
}

// The TV's 设置 leads to 全部设置, which lists every section by the
// remote: OK opens one with the focus on its way back, a choice opens a
// list with the focus on the value chosen, OK there picks it and the focus
// comes back to the choice, and back steps out a level at a time, the focus
// landing on the row it came from each time.
func TestTVSettingsRemote(t *testing.T) {
	u, tt := tvSetFixture(t)
	// Down from the tabs to the bottom of 设置, where 全部设置 is.
	for i := 0; i < 30 && tvFocused(tt) != "全部设置"; i++ {
		tvPress(tt, ui.KeyDown)
	}
	if got := tvFocused(tt); got != "全部设置" {
		t.Fatalf("down through 设置 never reached 全部设置: on %q", got)
	}
	tvPress(tt, ui.KeyEnter)
	if got := tvFocused(tt); got != "手机" {
		t.Fatalf("全部设置 opened with the focus on %q, want its first section 手机", got)
	}
	for _, want := range []string{"通用", "外观", "TUN", "入站", "DNS"} {
		tvPress(tt, ui.KeyDown)
		if got := tvFocused(tt); got != want {
			t.Fatalf("down: focus on %q, want %q", got, want)
		}
	}
	tvPress(tt, ui.KeyEnter)
	if s := u.tvs(); s.setSec != "dns" {
		t.Fatalf("OK on DNS opened %q", s.setSec)
	}
	if got := tvFocused(tt); got != "返回全部设置" {
		t.Fatalf("DNS opened with the focus on %q, want its way back", got)
	}
	tvPress(tt, ui.KeyDown) // 内置 DNS's switch
	tvPress(tt, ui.KeyDown) // 增强模式's value
	if got := tvFocused(tt); got != "增强模式, fake-ip" {
		t.Fatalf("down twice: focus on %q, want 增强模式's value", got)
	}
	tvPress(tt, ui.KeyEnter)
	if u.tvs().choice == nil {
		t.Fatal("OK on 增强模式 opened no list")
	}
	if got := tvFocused(tt); got != "fake-ip" {
		t.Fatalf("the list opened with the focus on %q, want the value chosen", got)
	}
	tvPress(tt, ui.KeyDown)
	tvPress(tt, ui.KeyEnter)
	if got := u.shownSettings().DNSMode; got != "redir-host" {
		t.Fatalf("picked %q, want redir-host", got)
	}
	if u.tvs().choice != nil {
		t.Fatal("picking left the list open")
	}
	tt.Advance(time.Second)
	if got := tvFocused(tt); got != "增强模式, redir-host" {
		t.Fatalf("after picking the focus is on %q, want the choice it came from", got)
	}
	// Back closes a list without picking.
	tvPress(tt, ui.KeyEnter)
	tvPress(tt, ui.KeyEscape)
	if u.tvs().choice != nil || u.shownSettings().DNSMode != "redir-host" {
		t.Fatalf("back did not close the list as it was: %+v %q", u.tvs().choice, u.shownSettings().DNSMode)
	}
	if got := tvFocused(tt); got != "增强模式, redir-host" {
		t.Fatalf("after back the focus is on %q, want the choice", got)
	}
	tvPress(tt, ui.KeyEscape)
	if got := tvFocused(tt); got != "DNS" || u.tvs().setSec != "" {
		t.Fatalf("back from DNS: focus on %q (section %q), want the DNS row of the list", got, u.tvs().setSec)
	}
	tvPress(tt, ui.KeyEscape)
	if got := tvFocused(tt); got != "全部设置" || u.tvs().full != "" {
		t.Fatalf("back from 全部设置: focus on %q, want 全部设置's row", got)
	}
}

// Every section on a TV, walked down by the remote from its way back to its
// last control: the focus never goes nowhere, never goes back up the page
// (it follows the reading order), and every control it reaches is on the
// screen, not under its edge.
func TestTVSettingsWalkEverySection(t *testing.T) {
	u, tt := tvSetFixture(t)
	s := u.tvs()
	s.full = "settings"
	for _, sec := range settingsSections {
		s.setSec, u.set.section = sec.id, sec.id
		tt.Frame()
		tt.Advance(time.Second)
		if got := tvFocused(tt); got != "返回全部设置" {
			// AutoFocus fires on the button's first frame: the same
			// button, kept from the last section, needs the focus put.
			for i := 0; i < 60 && tvFocused(tt) != "返回全部设置"; i++ {
				tvPress(tt, ui.KeyUp)
			}
		}
		if got := tvFocused(tt); got != "返回全部设置" {
			t.Fatalf("%s: up never reached its way back: on %q", sec.id, got)
		}
		seen, stuck := map[string]bool{}, 0
		for i := 0; i < 80 && stuck < 3; i++ {
			name, r := tvFocusedBox(tt)
			if name == "" {
				t.Fatalf("%s: step %d lost the focus", sec.id, i)
			}
			if r.H <= 0 || r.Y < 0 || r.Y+r.H > 540+0.5 {
				t.Errorf("%s: %q has the focus clipped or off the screen: %+v", sec.id, name, r)
			}
			seen[name] = true
			tvPress(tt, ui.KeyDown)
			next, nr := tvFocusedBox(tt)
			if next == name && nr == r {
				stuck++
				continue
			}
			stuck = 0
			// Reading order: down lands on or below where the last one is
			// now, the page scrolled or not.
			if _, was := tvBoxOf(tt, name); nr.Y+nr.H/2 < was.Y+was.H/2-1 {
				t.Errorf("%s: down from %q went back up, to %q", sec.id, name, next)
			}
		}
		if len(seen) < 2 && sec.id != "phone" {
			t.Errorf("%s: down reached only %v", sec.id, seen)
		}
		// Back leaves the page, at most a press more from a text field,
		// whose first back only takes the focus out of it (mygo's
		// spatialEditKey), the focus back on the section's row.
		before := tvFocused(tt)
		for i := 0; i < 2 && u.tvs().setSec != ""; i++ {
			tvPress(tt, ui.KeyEscape)
			if tvFocused(tt) == "" {
				t.Fatalf("%s: back from %q lost the focus", sec.id, before)
			}
		}
		if got := tvFocused(tt); got != sec.name() || u.tvs().setSec != "" {
			t.Errorf("%s: back from %q landed on %q, want its row", sec.id, before, got)
		}
		s.full = "settings"
	}
}

// tvBoxOf is where the element named name is now.
func tvBoxOf(tt *ui.Tester, name string) (bool, ui.Rect) {
	for _, a := range tt.AccessAll() {
		if a.Name == name && a.Role == ui.RoleTextField {
			return true, a.Bounds
		}
	}
	return false, ui.Rect{}
}

// tvFocusedBox is what has the focus and where it is.
func tvFocusedBox(tt *ui.Tester) (string, ui.Rect) {
	for _, a := range tt.AccessAll() {
		if a.Focused {
			return a.Name, a.Bounds
		}
	}
	return "", ui.Rect{}
}

// A text option on a TV, by the remote: its row shows the value, OK opens
// the field in a panel with the focus on it, OK there opens it for typing,
// what is typed and entered is kept, and back closes the panel, the focus
// back on the row.
func TestTVSettingsEditByRemote(t *testing.T) {
	u, tt := tvSetFixture(t)
	s := u.tvs()
	s.full, s.setSec, u.set.section = "settings", "dns", "dns"
	tt.Frame()
	tt.Advance(time.Second)
	for i := 0; i < 10 && !strings.HasPrefix(tvFocused(tt), "Fake-IP 网段, "); i++ {
		tvPress(tt, ui.KeyDown)
	}
	if got := tvFocused(tt); got != "Fake-IP 网段, 198.18.0.1/16" {
		t.Fatalf("down to Fake-IP 网段: focus on %q", got)
	}
	tvPress(tt, ui.KeyEnter)
	if s.edit == nil || s.edit.key != "fakerange" {
		t.Fatalf("OK opened %+v, want the field's panel", s.edit)
	}
	if got := tvFocused(tt); got != "Fake-IP 网段" {
		t.Fatalf("the panel opened with the focus on %q, want its field", got)
	}
	tvPress(tt, ui.KeyEnter) // open it for typing
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("198.19.0.1/16")
	tvPress(tt, ui.KeyEnter)
	if got := u.shownSettings().FakeIPRange; got != "198.19.0.1/16" {
		t.Fatalf("typed and entered, the range is %q", got)
	}
	tvPress(tt, ui.KeyEscape) // out of typing, the field's
	for i := 0; i < 2 && s.edit != nil; i++ {
		tvPress(tt, ui.KeyEscape)
	}
	if s.edit != nil {
		t.Fatal("back did not close the panel")
	}
	tt.Advance(time.Second)
	if got := tvFocused(tt); got != "Fake-IP 网段, 198.19.0.1/16" {
		t.Fatalf("after the panel the focus is on %q, want its row", got)
	}
}

// A list and a text option on a TV take entry after entry in their open
// panel: each one is kept, none takes the last one's place, and the field
// shows what was kept, not what was there when the panel opened.
func TestTVSettingsEditPanelKeepsEach(t *testing.T) {
	u, tt := tvSetFixture(t)
	u.snap.Settings.Nameservers = nil
	s := u.tvs()
	s.full, s.setSec, u.set.section = "settings", "dns", "dns"
	tt.Frame()
	tt.Advance(time.Second)
	for i := 0; i < 20 && !strings.HasPrefix(tvFocused(tt), "上游服务器, "); i++ {
		tvPress(tt, ui.KeyDown)
	}
	if got := tvFocused(tt); got != "上游服务器, 未填写" {
		t.Fatalf("down to 上游服务器: focus on %q", got)
	}
	tvPress(tt, ui.KeyEnter)
	if s.edit == nil || s.edit.key != "ns" {
		t.Fatalf("OK opened %+v, want the list's panel", s.edit)
	}
	tvPress(tt, ui.KeyEnter) // open it for typing
	for _, e := range []string{"1.1.1.1", "8.8.8.8"} {
		tt.Type(e)
		tvPress(tt, ui.KeyEnter)
	}
	if got := u.shownSettings().Nameservers; strings.Join(got, " ") != "1.1.1.1 8.8.8.8" {
		t.Fatalf("entered 1.1.1.1 then 8.8.8.8, the list is %q", got)
	}
	for i := 0; i < 3 && s.edit != nil; i++ {
		tvPress(tt, ui.KeyEscape)
	}

	// A text field, after its value is kept and the focus leaves it.
	for i := 0; i < 20 && !strings.HasPrefix(tvFocused(tt), "Fake-IP 网段, "); i++ {
		tvPress(tt, ui.KeyUp)
	}
	tvPress(tt, ui.KeyEnter)
	if s.edit == nil || s.edit.key != "fakerange" {
		t.Fatalf("OK opened %+v, want Fake-IP 网段's panel", s.edit)
	}
	tvPress(tt, ui.KeyEnter)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("198.19.0.1/16")
	tvPress(tt, ui.KeyEnter)
	tvPress(tt, ui.KeyEscape) // out of typing, the panel still open
	if s.edit == nil {
		t.Fatal("back out of typing closed the panel")
	}
	tvPress(tt, ui.KeyDown) // on to 完成, out of the field
	if got := tvFocused(tt); got != "完成" {
		t.Fatalf("down from the field: focus on %q, want 完成", got)
	}
	if ok, f := tvField(tt, "Fake-IP 网段"); !ok || f.Value != "198.19.0.1/16" {
		t.Fatalf("after keeping 198.19.0.1/16 the field shows %q", f.Value)
	}
}

// tvField is the text field named name.
func tvField(tt *ui.Tester, name string) (bool, ui.AccessInfo) {
	for _, a := range tt.AccessAll() {
		if a.Name == name && a.Role == ui.RoleTextField {
			return true, a
		}
	}
	return false, ui.AccessInfo{}
}
