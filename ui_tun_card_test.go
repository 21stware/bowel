package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
)

// tunCard is the takeover detail's texts with these settings.
func tunCard(t *testing.T, set func(*settings.Settings)) *ui.Tester {
	t.Helper()
	u := fixtureUI()
	u.snap.Settings = settings.Defaults.Clone()
	u.snap.Settings.Tun = true
	set(&u.snap.Settings)
	u.snap.Takeover.Tun = Entry{Wanted: true, Status: "on"}
	u.home.x = "hero"
	tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{})
	tt.Advance(2 * time.Second)
	return tt
}

// TestTunCardStack: the TUN card's stack row is the stack in the settings,
// not always mixed (#57). The segment picked says which; no note under it
// spells the stack out again.
func TestTunCardStack(t *testing.T) {
	defer i18n.Set(i18n.Lang())
	i18n.Set("zh-CN")
	for _, stack := range core.TunStacks {
		tt := tunCard(t, func(s *settings.Settings) { s.TunStack = stack })
		for other, label := range tunStackLabels {
			a, ok := tt.Access(label)
			if !ok {
				t.Fatalf("%s: no segment %q: %q", stack, label, tt.Texts())
			}
			if picked := a.Selected || a.Checked; picked != (other == stack) {
				t.Errorf("%s: segment %q picked %v", stack, label, picked)
			}
		}
		for _, note := range []string{"mixed（TCP 用 system，UDP 用 gVisor）", "system（系统协议栈）", "gVisor（用户态协议栈）"} {
			if tt.HasText(note) {
				t.Errorf("%s: still says %q", stack, note)
			}
		}
		shot(t, tt, "tun-card-"+stack)
	}
}

// TestTunCardDNS: the DNS row's segment follows the DNS mode; gateway mode
// is fake-ip whatever the mode says, as the core's config is. The hijack
// list isn't spelled out under it.
func TestTunCardDNS(t *testing.T) {
	defer i18n.Set(i18n.Lang())
	i18n.Set("zh-CN")
	for _, c := range []struct {
		name    string
		mode    string
		gateway bool
		want    string
	}{
		{"fake-ip", "fake-ip", false, "fake-ip"},
		{"redir-host", "redir-host", false, "真实 IP"},
		{"gateway", "redir-host", true, "fake-ip"},
	} {
		tt := tunCard(t, func(s *settings.Settings) {
			s.DNSMode, s.DNSHijack, s.Gateway = c.mode, []string{"any:53", "tcp://any:53"}, c.gateway
		})
		if a, ok := tt.Access(c.want); !ok || !(a.Selected || a.Checked) {
			t.Errorf("%s: %q not picked (%v): %q", c.name, c.want, ok, tt.Texts())
		}
		if hasTextPart(tt, "劫持") {
			t.Errorf("%s: still spells the hijack out: %q", c.name, tt.Texts())
		}
	}
}

// TestStunCard: the takeover detail has the Block STUN switch under TUN,
// with what it is for, and its state follows the setting.
func TestStunCard(t *testing.T) {
	defer i18n.Set(i18n.Lang())
	i18n.Set("zh-CN")
	for _, on := range []bool{false, true} {
		tt := tunCard(t, func(s *settings.Settings) { s.BlockSTUN = on })
		for _, text := range []string{"禁用 STUN"} {
			if !tt.HasText(text) {
				t.Errorf("on=%v: no %q: %q", on, text, tt.Texts())
			}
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
	}
}

// tunCardAt is tunCard in a window tall enough to show the whole card.
func tunCardAt(t *testing.T, u *UI) *ui.Tester {
	t.Helper()
	u.home.x = "hero"
	tt := ui.NewTesterWith(u.view, 1060, 1400, ui.TesterOptions{})
	tt.Advance(2 * time.Second)
	return tt
}

func tunCardUI(set func(*settings.Settings)) *UI {
	u := fixtureUI()
	u.snap.Settings = settings.Defaults.Clone()
	u.snap.Settings.Tun = true
	set(&u.snap.Settings)
	u.snap.Takeover.Tun = Entry{Wanted: true, Status: "on"}
	return u
}

// TestTunCardStackChoice: the stack is a segmented choice over
// core.TunStacks that writes the setting the settings window does.
func TestTunCardStackChoice(t *testing.T) {
	defer i18n.Set(i18n.Lang())
	i18n.Set("zh-CN")
	u := tunCardUI(func(s *settings.Settings) {})
	tt := tunCardAt(t, u)
	for _, stack := range core.TunStacks {
		if !tt.HasText(tunStackLabels[stack]) {
			t.Fatalf("no segment %q: %q", tunStackLabels[stack], tt.Texts())
		}
	}
	for _, stack := range []string{"gvisor", "system", "mips", "mixed"} {
		if err := tt.Click(tunStackLabels[stack]); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		if got := u.shownSettings().TunStack; got != stack {
			t.Errorf("clicked %s: stack %q", stack, got)
		}
	}
}

// TestTunCardDNSChoice: DNS is fake-ip or the real IP (redir-host); in
// gateway mode it is fake-ip, says so, and can't be changed.
func TestTunCardDNSChoice(t *testing.T) {
	defer i18n.Set(i18n.Lang())
	i18n.Set("zh-CN")
	u := tunCardUI(func(s *settings.Settings) {})
	tt := tunCardAt(t, u)
	if err := tt.Click("真实 IP"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if got := u.shownSettings().DNSMode; got != "redir-host" {
		t.Fatalf("real IP: %q", got)
	}
	shot(t, tt, "tun-card-dns-real")
	if err := tt.Click("fake-ip"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if got := u.shownSettings().DNSMode; got != "fake-ip" {
		t.Fatalf("fake-ip: %q", got)
	}

	u = tunCardUI(func(s *settings.Settings) { s.Gateway, s.DNSMode = true, "redir-host" })
	tt = tunCardAt(t, u)
	if !tt.HasText("当网关时总是 fake-ip") {
		t.Errorf("gateway: %q", tt.Texts())
	}
	r, ok := tt.Find("真实 IP")
	if !ok {
		t.Fatal("gateway: no real IP segment")
	}
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	tt.Advance(time.Second)
	if got := u.shownSettings().DNSMode; got != "redir-host" || u.set.over != nil {
		t.Errorf("gateway: the choice changed the setting: %q", got)
	}
	shot(t, tt, "tun-card-dns-gateway")
}

// clickSwitchBefore clicks the switch just before the text s in its row.
func clickSwitchBefore(t *testing.T, tt *ui.Tester, s string) {
	t.Helper()
	r, ok := tt.Find(s)
	if !ok {
		t.Fatalf("no %q: %q", s, tt.Texts())
	}
	tt.ClickAt(r.X-10-14, r.Y+r.H/2)
	tt.Advance(time.Second)
}

// TestTunCardStrictRoute: strict route is a switch over the setting the
// settings window's TUN page has; where taking over the system's DNS
// makes the core take it anyway, it shows on and can't be turned off.
func TestTunCardStrictRoute(t *testing.T) {
	defer i18n.Set(i18n.Lang())
	i18n.Set("zh-CN")
	saved := osDNS
	t.Cleanup(func() { osDNS = saved })
	osDNS.firewall = false

	const desc = "可能影响访问局域网"
	u := tunCardUI(func(s *settings.Settings) { s.StrictRoute = false })
	tt := tunCardAt(t, u)
	if !tt.HasText("严格路由") || !tt.HasText(desc) {
		t.Fatalf("no strict route: %q", tt.Texts())
	}
	clickSwitchBefore(t, tt, desc)
	if !u.shownSettings().StrictRoute {
		t.Fatal("the switch didn't turn strict route on")
	}
	clickSwitchBefore(t, tt, desc)
	if u.shownSettings().StrictRoute {
		t.Fatal("the switch didn't turn strict route off")
	}

	osDNS.firewall = true
	u = tunCardUI(func(s *settings.Settings) { s.StrictRoute, s.TunKeepDNS = false, false })
	tt = tunCardAt(t, u)
	if !tt.HasText("接管系统 DNS 开着，总是开启") {
		t.Errorf("forced: no note: %q", tt.Texts())
	}
	clickSwitchBefore(t, tt, desc)
	if u.set.over != nil {
		t.Error("forced: the switch changed the setting")
	}
	shot(t, tt, "tun-card-strict-forced")
}

// TestTunCardOff: with TUN off the card keeps the first-time
// authorization hint, and the options
// can still be set; Block STUN needs TUN and is greyed.
func TestTunCardOff(t *testing.T) {
	defer i18n.Set(i18n.Lang())
	i18n.Set("zh-CN")
	u := tunCardUI(func(s *settings.Settings) { s.Tun = false })
	u.snap.Takeover.Tun = Entry{Status: "install"}
	tt := tunCardAt(t, u)
	for _, want := range []string{tunInstallHint(), "需要 TUN"} {
		if !tt.HasText(want) {
			t.Errorf("no %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("gVisor"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if u.shownSettings().TunStack != "gvisor" {
		t.Error("the stack can't be set with TUN off")
	}
	clickSwitchBefore(t, tt, "需要 TUN")
	if u.shownSettings().BlockSTUN {
		t.Error("Block STUN turned on without TUN")
	}
	shot(t, tt, "tun-card-off")

	u.snap.Takeover.Tun = Entry{Status: "install", Detail: "授权没有完成"}
	tt = tunCardAt(t, u)
	if !tt.HasText("授权没有完成") {
		t.Errorf("half way: %q", tt.Texts())
	}
	u.snap.Takeover.Tun = Entry{Status: "error", Detail: "utun 打不开"}
	tt = tunCardAt(t, u)
	if !tt.HasText("utun 打不开") {
		t.Errorf("error: %q", tt.Texts())
	}
	u.snap.Takeover.Tun = Entry{Wanted: true, Asking: true}
	tt = tunCardAt(t, u)
	if !tt.HasText(tunAskWait()) {
		t.Errorf("asking: %q", tt.Texts())
	}
}
