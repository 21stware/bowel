package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/settings"
)

// tvSwitches are the switches drawn now, by name.
func tvSwitches(tt *ui.Tester) map[string]ui.AccessInfo {
	out := map[string]ui.AccessInfo{}
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleSwitch {
			out[a.Name] = a
		}
	}
	return out
}

// On a phone's system no page has a switch of TUN's own: it would turn the
// takeover off under another name.
func TestPhoneControlsHaveNoTunSwitch(t *testing.T) {
	was := onMobile
	onMobile = true
	t.Cleanup(func() { onMobile = was })
	u, tt := phoneFixture(t)
	defer tt.Close()
	u.phoneExpand("hero")
	phoneSettle(tt)
	sw := tvSwitches(tt)
	if _, ok := sw["接管"]; !ok {
		t.Fatalf("模式与接管 open has no takeover: %q", tt.Texts())
	}
	if _, ok := sw["使用 TUN"]; ok {
		t.Error("模式与接管 open has a switch of TUN's own beside the takeover's")
	}
	if !tt.HasText("TUN") {
		t.Errorf("TUN's options went with its switch: %q", tt.Texts())
	}
}

// The TUN section of a TV's 全部设置 has TUN's options and says what TUN is
// there; it sends nobody to pick it, as there is no other way to pick.
func TestTVTunSectionPicksNothing(t *testing.T) {
	was := onMobile
	onMobile = true
	t.Cleanup(func() { onMobile = was })
	tt := ui.NewTester(func() {
		u := snapUI()
		ui.Column().Children(func() { u.tunSection(palette(), settings.Defaults.Clone()) })
	}, 960, 540)
	defer tt.Close()
	tt.Advance(time.Second)
	if hasTextPart(tt, "选用") || !tt.HasText("VPN 靠它承载所有应用的流量") {
		t.Errorf("%q", tt.Texts())
	}
}
