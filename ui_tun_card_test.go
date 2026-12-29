package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
)

// tunCard is the open 开发者配置's texts with these settings.
func tunCard(t *testing.T, set func(*settings.Settings)) *ui.Tester {
	t.Helper()
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) {
		s.Settings = settings.Defaults.Clone()
		s.Settings.Tun = true
		set(&s.Settings)
		s.Takeover.Tun = Entry{Wanted: true, Status: "on"}
	})
	u.home.x.Set("takeover")
	tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{})
	tt.Advance(2 * time.Second)
	return tt
}

// TestTunRow: TUN's row says the stack and the DNS in the settings, not
// always mixed (#57).
func TestTunRow(t *testing.T) {
	defer i18n.Set(i18n.Lang())
	i18n.Set("zh-CN")
	for stack, want := range map[string]string{"mixed": "mixed（TCP 用 system，UDP 用 gVisor）", "gvisor": "gVisor（用户态协议栈）", "system": "system（系统协议栈）"} {
		tt := tunCard(t, func(s *settings.Settings) { s.TunStack = stack })
		if !tt.HasText(want) {
			t.Errorf("%s: no %q: %q", stack, want, tt.Texts())
		}
		noUntracked(t, tt)
	}
	tt := tunCard(t, func(s *settings.Settings) { s.DNSMode, s.DNSHijack = "fake-ip", []string{"any:53"} })
	if !tt.HasText("劫持 53 端口 · fake-ip") {
		t.Errorf("no DNS: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

// TestStunCard: blocking STUN is a row of its own, under TUN's.
func TestStunCard(t *testing.T) {
	defer i18n.Set(i18n.Lang())
	i18n.Set("zh-CN")
	for _, on := range []bool{false, true} {
		tt := tunCard(t, func(s *settings.Settings) { s.BlockSTUN = on })
		if !tt.HasText("禁用 STUN") {
			t.Errorf("on=%v: no 禁用 STUN: %q", on, tt.Texts())
		}
		texts := tt.Texts()
		tun, stun := -1, -1
		for i, s := range texts {
			if s == "TUN" && tun < 0 {
				tun = i
			}
			if s == "禁用 STUN" && stun < 0 {
				stun = i
			}
		}
		if tun < 0 || stun < tun {
			t.Errorf("on=%v: Block STUN is not under TUN: %q", on, texts)
		}
		shot(t, tt, map[bool]string{false: "stun-card-off", true: "stun-card-on"}[on])
		noUntracked(t, tt)
	}
}

// TestHeldTunSaysSo is issue 780: a TUN that waits for the authorization
// says so, with a click that asks for it.
func TestHeldTunSaysSo(t *testing.T) {
	defer i18n.Set(i18n.Lang())
	i18n.Set("zh-CN")
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) {
		s.Settings = settings.Defaults.Clone()
		s.Settings.Tun = true
		s.Takeover.On = true
		s.Takeover.Tun = Entry{Wanted: true, Status: "error", Held: true, Detail: tunHeldSay()}
		s.State, s.Issue = StateDegraded, tunHeldIssue()
	})
	tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{})
	tt.Advance(2 * time.Second)
	shot(t, tt, "tun-held-home")
	if !tt.HasText("授权启动 TUN ›") {
		t.Errorf("home has no button: %q", tt.Texts())
	}
	u.home.x.Set("takeover")
	tt.Advance(2 * time.Second)
	shot(t, tt, "tun-held-takeover")
	if !tt.HasText(tunHeldSay()) {
		t.Errorf("the TUN row does not say why: %q", tt.Texts())
	}
	buttons := 0
	for _, s := range tt.Texts() {
		if s == "授权" {
			buttons++
		}
	}
	if buttons != 2 { // the light's and the row's
		t.Errorf("%d buttons to authorize: %q", buttons, tt.Texts())
	}
	noUntracked(t, tt)
}
