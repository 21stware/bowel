package main

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestLanSetupPage: while LAN sharing is on the page answers on the LAN
// address with the proxy's address and port and a PAC file, never the
// password; off, nothing listens; a device outside lan-allowed-ips is
// refused.
func TestLanSetupPage(t *testing.T) {
	var l lanSetup
	defer l.close()
	info := lanSetupInfo{IP: "127.0.0.1", Port: 7899, Auth: true}
	url := l.sync(true, info)
	if !strings.HasPrefix(url, "http://127.0.0.1:") || l.url() != url {
		t.Fatalf("url %q, %q", url, l.url())
	}
	get := func(u string) (int, string, error) {
		c := http.Client{Timeout: 2 * time.Second}
		resp, err := c.Get(u)
		if err != nil {
			return 0, "", err
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b), nil
	}
	code, body, err := get(url)
	if err != nil || code != 200 {
		t.Fatalf("page: %d %v", code, err)
	}
	for _, w := range []string{"127.0.0.1", "7899", "/proxy.pac", "iPhone", "Android", "用户名和密码"} {
		if !strings.Contains(body, w) {
			t.Errorf("page has no %q", w)
		}
	}
	if strings.Contains(body, "http://") && strings.Contains(body, "src=\"http") {
		t.Error("the page loads something from elsewhere")
	}
	if code, body, _ := get(url + "proxy.pac"); code != 200 || !strings.Contains(body, `"PROXY 127.0.0.1:7899; SOCKS5 127.0.0.1:7899; DIRECT"`) {
		t.Errorf("pac: %d %q", code, body)
	}
	if code, _, _ := get(url + "nope"); code != 404 {
		t.Errorf("other path: %d", code)
	}
	// The same address again keeps the listener.
	if again := l.sync(true, info); again != url {
		t.Errorf("moved to %q", again)
	}
	// Devices LAN sharing doesn't let in are refused.
	l.sync(true, lanSetupInfo{IP: "127.0.0.1", Port: 7899, Allowed: []string{"192.168.0.0/16"}})
	if code, _, _ := get(url); code != 403 {
		t.Errorf("outside lan-allowed-ips: %d", code)
	}
	// Off: closed, nothing answers.
	if got := l.sync(false, info); got != "" || l.url() != "" {
		t.Fatalf("off: %q", got)
	}
	if _, _, err := get(url); err == nil {
		t.Error("the page answers while LAN sharing is off")
	}
	// On again, at the port it had.
	if again := l.sync(true, info); again != url {
		t.Errorf("reopened at %q, had %q", again, url)
	}
}

func TestLanAllowed(t *testing.T) {
	for _, c := range []struct {
		nets   []string
		remote string
		want   bool
	}{
		{nil, "192.168.1.5:5000", true},
		{[]string{"0.0.0.0/0", "::/0"}, "192.168.1.5:5000", true},
		{[]string{"192.168.1.0/24"}, "192.168.1.5:5000", true},
		{[]string{"192.168.1.0/24"}, "10.0.0.5:5000", false},
		{[]string{"192.168.1.5"}, "[::ffff:192.168.1.5]:5000", true},
		{[]string{"192.168.1.0/24"}, "garbage", false},
	} {
		if got := lanAllowed(c.nets, c.remote); got != c.want {
			t.Errorf("%v %s: %v", c.nets, c.remote, got)
		}
	}
}

// TestHomeLanQR: with LAN sharing on, 谁在用's card has the address to copy
// and the setup page's code, which a click enlarges; off, the local port.
func TestHomeLanQR(t *testing.T) {
	u := fixtureUI()
	u.home.x = "apps"
	tk := &u.snap.Takeover
	tk.Port, tk.Lan, tk.LanAddr, tk.LanSetup = 7899, true, "192.168.31.28:7899", "http://192.168.31.28:51234/"
	tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{})
	tt.Advance(2 * time.Second)
	shot(t, tt, "lan-qr")
	for _, w := range []string{"192.168.31.28:7899", "端口 7899 · HTTP 和 SOCKS5 用同一个端口", "手机扫码打开设置页"} {
		found := false
		for _, s := range tt.Texts() {
			found = found || strings.Contains(s, w)
		}
		if !found {
			t.Errorf("no %q in %q", w, tt.Texts())
		}
	}
	if u.lanq.bmp == nil {
		t.Fatal("no code")
	}
	if err := tt.Click("复制"); err != nil {
		t.Fatal(err)
	}
	if got := tt.Clipboard(); got != "192.168.31.28:7899" {
		t.Errorf("copied %q", got)
	}
	// The code enlarges, with the page's address.
	clickQR(t, tt)
	tt.Advance(time.Second)
	shot(t, tt, "lan-qr-big")
	if !u.lanq.open || !tt.HasText("用手机扫码") || !tt.HasText("http://192.168.31.28:51234/") {
		t.Fatalf("enlarged: %v %q", u.lanq.open, tt.Texts())
	}
	if err := tt.Click("复制网址"); err != nil {
		t.Fatal(err)
	}
	if got := tt.Clipboard(); got != "http://192.168.31.28:51234/" {
		t.Errorf("copied %q", got)
	}
	if err := tt.Click("完成"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if u.lanq.open {
		t.Error("the dialog stays")
	}
	// Off: no code, and the page's address is forgotten.
	tk.Lan, tk.LanAddr, tk.LanSetup = false, "", ""
	tt.Frame()
	tt.Advance(time.Second)
	if !tt.HasText("本地端口 7899 · 现在只有这台 Mac 能用") || u.lanq.bmp != nil || u.lanq.url != "" {
		t.Errorf("off: %q", tt.Texts())
	}
}

// clickQR clicks the setup page's code, found by its label.
func clickQR(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click("设置页的二维码，点一下放大"); err != nil {
		t.Fatal(err)
	}
}
