//go:build mygo0

package main

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// asTV draws the window as a TV's, listening on loopback.
func asTV(t *testing.T) {
	onTV = true
	lan, sections := tvLAN, settingsSections
	tvLAN = func() string { return "127.0.0.1" }
	t.Cleanup(func() {
		onTV, tvLAN, settingsSections = false, lan, sections
	})
}

// tvShot is the window at a TV's 960x540 dp.
func tvShot(t *testing.T, u *UI, name string) *ui.Tester {
	tt := ui.NewTester(u.view, 960, 540)
	tt.Frame()
	tt.Advance(500 * time.Millisecond)
	shot(t, tt, name)
	return tt
}

// TestTVEmptyProviders: a TV with no Provider shows its address for a
// phone on the page from the start, and the address takes a link; the
// desktop's empty page stays as it was.
func TestTVEmptyProviders(t *testing.T) {
	u := fixtureUI()
	u.snap.Providers = nil
	u.page = "providers"
	tt := tvShot(t, u, "desktop-providers-empty")
	if !tt.HasText("还没有节点来源") || tt.HasText("从手机添加第一个 Provider") {
		t.Fatalf("desktop: %q", tt.Texts())
	}

	asTV(t)
	u = fixtureUI()
	u.snap.Providers = nil
	u.page = "providers"
	tt = tvShot(t, u, "tv-providers-empty")
	for _, s := range []string{"从手机添加第一个 Provider", "等待发送"} {
		if !tt.HasText(s) {
			t.Fatalf("no %q: %q", s, tt.Texts())
		}
	}
	r := u.tv().r
	if r == nil || !r.state().Listening || !tt.HasText(r.state().URL) {
		t.Fatalf("no address shown: %+v", r)
	}
	res, err := http.Get(r.state().URL)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if !strings.Contains(string(b), `name="link"`) {
		t.Fatalf("%s", b)
	}
	// Away from the page, it stops.
	u.page = "home"
	tt.Frame()
	tt.Frame()
	tt.Frame()
	u.tv().frame += 3
	if t2 := u.tv(); t2.seen+2 < t2.frame {
		t2.r.stop(recvClosed) // what tvTick does each second
	}
	if r.state().Listening {
		t.Error("still listening off the page")
	}
	u.tv().drop()
}

// TestTVSendButton: with providers, a TV's add bar has 从手机发送链接,
// which opens the dialog; closing it stops the address. The desktop has
// no such button.
func TestTVSendButton(t *testing.T) {
	u := fixtureUI()
	u.page = "providers"
	if tt := tvShot(t, u, "desktop-providers"); tt.HasText("从手机发送链接") {
		t.Fatal("the desktop has 从手机发送链接")
	}
	asTV(t)
	u = fixtureUI()
	u.page = "providers"
	tt := tvShot(t, u, "tv-providers")
	r, ok := tt.Find("从手机发送链接")
	if !ok {
		t.Fatalf("no button: %q", tt.Texts())
	}
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	shot(t, tt, "tv-send-dialog")
	rv := u.tv().r
	if !u.tv().open || rv == nil || !rv.state().Listening || !tt.HasText(rv.state().URL) {
		t.Fatalf("dialog: %q", tt.Texts())
	}
	c, ok := tt.Find("关闭")
	if !ok {
		t.Fatal("no 关闭")
	}
	tt.ClickAt(c.X+c.W/2, c.Y+c.H/2)
	tt.Frame()
	tt.Frame()
	if u.tv().open || rv.state().Listening {
		t.Fatal("closed, still listening")
	}
}

// TestTVSettings: a TV's settings start with 手机 › 在手机上设置, whose
// address serves the settings page.
func TestTVSettings(t *testing.T) {
	asTV(t)
	u := fixtureUI()
	u.page = "settings"
	tt := tvShot(t, u, "tv-settings")
	r, ok := tt.Find("打开")
	if !tt.HasText("在手机上设置") || !ok {
		t.Fatalf("%q", tt.Texts())
	}
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	shot(t, tt, "tv-settings-dialog")
	tr := u.tv()
	if !tr.open || !tr.settings || tr.r == nil || !tt.HasText("内没有操作就停止") {
		t.Fatalf("%q", tt.Texts())
	}
	if tr.r.timeout != tvSettingsTimeout || tvSettingsTimeout != 10*time.Minute || tvReceiveTimeout != 5*time.Minute {
		t.Error("timeouts")
	}
	tr.open = false
	tt.Frame()
	if tr.r != nil {
		t.Error("closed, still serving")
	}
}

// TestTVNoNetwork: without a LAN address it says so, and offers 重新开始.
func TestTVNoNetwork(t *testing.T) {
	asTV(t)
	tvLAN = func() string { return "" }
	u := fixtureUI()
	u.snap.Providers = nil
	u.page = "providers"
	tt := tvShot(t, u, "tv-no-network")
	if !tt.HasText("这台设备没有连上 Wi-Fi 或有线网络") || !tt.HasText("重新开始") {
		t.Fatalf("%q", tt.Texts())
	}
}
