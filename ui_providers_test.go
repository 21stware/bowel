package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/oboo/moho/internal/i18n"
)

func providersUIFixture() *UI {
	u := fixtureUI()
	u.page = "providers"
	u.snap.Providers[0].Usage.Expire = time.Now().Add(48 * 24 * time.Hour).Unix()
	u.snap.Providers[1].Usage.Expire = time.Now().Add(5 * 24 * time.Hour).Unix()
	u.snap.Providers[3].Error = "订阅下载失败：403 Forbidden"
	u.snap.Providers[3].Enabled = false
	return u
}

func TestProviderList(t *testing.T) {
	for _, dark := range []bool{false, true} {
		u := providersUIFixture()
		tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{Dark: dark})
		tt.Advance(time.Second)
		suffix := map[bool]string{false: "", true: "-dark"}[dark]
		shot(t, tt, "providers"+suffix)
		for _, s := range []string{"提供商", "4 个来源", "62 个节点 · 2 个需要关注", "全部更新",
			"服务商 A", "服务商 B", "自建 · 洛杉矶 VPS", "订阅 · https://sub.example-a.com/…", "已用", "/ 100 GB", "48 天后到期",
			"不限流量 · 不过期", "4/5 可用", "每 12 小时", "关闭", "更新", "启用", "订阅下载失败：403 Forbidden"} {
			if !tt.HasText(s) {
				t.Errorf("list lacks %q: %q", s, tt.Texts())
			}
		}

		// A row opens to its nodes.
		if err := tt.Click("服务商 A"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		if u.prov.open != "a" {
			t.Fatalf("open = %q", u.prov.open)
		}
		shot(t, tt, "providers-open"+suffix)
		for _, s := range []string{"出口位置", "香港 03 IPLC", "实测", "按名称", "Shadowsocks", "其他流量", "流媒体", "41 ms", "超时", "还有 37 个节点…", "重命名", "停用", "删除"} {
			if !tt.HasText(s) {
				t.Errorf("open row lacks %q: %q", s, tt.Texts())
			}
		}
		if dark {
			continue
		}

		// The auto-update interval opens its options, without opening the row.
		u.prov.open = ""
		tt.Frame()
		tt.Advance(time.Second)
		if err := tt.Click("每 12 小时"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		if !tt.HasText("每 24 小时") || u.prov.open != "" {
			t.Errorf("auto-update options did not open alone: open=%q %q", u.prov.open, tt.Texts())
		}
		shot(t, tt, "providers-auto")
		tt.Key(0, ui.KeyEscape)
		tt.Advance(time.Second)
		if tt.HasText("每 24 小时") {
			t.Errorf("Escape did not close the options")
		}
		u.prov.open = "a"
		tt.Frame()
		tt.Advance(time.Second)

		// Renaming shows a small input.
		if err := tt.Click("重命名"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		if u.prov.renaming != "a" || !tt.HasText("回车保存 · Esc 取消") || !tt.Focused("名称") {
			t.Errorf("rename did not start: %q", tt.Texts())
		}
		tt.Type(" 新")
		tt.Frame()
		shot(t, tt, "providers-rename")
		if u.prov.newName != "服务商 A 新" {
			t.Errorf("typed name = %q", u.prov.newName)
		}
		tt.Key(0, ui.KeyEscape)
		tt.Advance(time.Second)
		if u.prov.renaming != "" || tt.HasText("回车保存 · Esc 取消") {
			t.Errorf("Escape did not end renaming")
		}
		if u.prov.open != "a" {
			t.Errorf("Escape while renaming closed the row")
		}

		// 删除, in the open row, asks to be pressed again, and stops asking.
		u.prov.open = "a"
		tt.Frame()
		tt.Advance(time.Second)
		if err := tt.Click("删除"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !tt.HasText("确认删除") {
			t.Errorf("delete does not confirm: %q", tt.Texts())
		}
		shot(t, tt, "providers-confirm")
		tt.Advance(5 * time.Second)
		if tt.HasText("确认删除") {
			t.Errorf("confirm stays")
		}

		// Updating shimmers.
		u.snap.Pending = []string{"providers", "provider:c"}
		tt.Frame()
		tt.Advance(300 * time.Millisecond)
		if !tt.HasText("正在更新 2 个订阅…") || !tt.HasText("正在更新…") {
			t.Errorf("pending lacks its words: %q", tt.Texts())
		}
		shot(t, tt, "providers-updating")
	}
}

func TestProviderAddBar(t *testing.T) {
	u := providersUIFixture()
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	if tt.HasText("自动识别") {
		t.Error("the add bar explains itself: its placeholder says what goes in")
	}

	// ⌘V outside the input pastes into it.
	tt.SetClipboard("https://sub.example.org/link/abc123?clash=1\n")
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Advance(time.Second)
	if u.prov.input != "https://sub.example.org/link/abc123?clash=1" {
		t.Fatalf("paste gave %q", u.prov.input)
	}
	if !tt.HasText("订阅") || !tt.HasText("· 下载 sub.example.org 的节点，之后按设定自动更新") {
		t.Errorf("subscription not detected: %q", tt.Texts())
	}
	if !tt.Focused("添加提供商") {
		t.Errorf("the input does not have the focus")
	}
	shot(t, tt, "providers-add-sub")

	u.prov.input = "vmess://eyJhZGQiOiJoay5leGFtcGxlLmNvbSJ9\ntrojan://pw@jp.example.com:443#东京\nhysteria2://pw@us.example.com:443#洛杉矶"
	tt.Frame()
	tt.Advance(time.Second)
	if !tt.HasText("节点链接") || !tt.HasText("· 3 个节点（vmess · trojan · hysteria2）") {
		t.Errorf("links not detected: %q", tt.Texts())
	}
	shot(t, tt, "providers-add-links")

	u.prov.input = "proxies:\n  - name: a\n    type: ss"
	tt.Frame()
	if !tt.HasText("本地文件") {
		t.Errorf("yaml not detected: %q", tt.Texts())
	}
	u.prov.input = "hello"
	tt.Frame()
	if !tt.HasText("无法识别：请粘贴订阅链接、节点链接或 Clash 配置") {
		t.Errorf("junk not refused: %q", tt.Texts())
	}

	// A detector set by the test is used.
	u.prov.detect = func(string) (string, error) { return "file", nil }
	u.prov.input = "anything"
	tt.Frame()
	if !tt.HasText("本地文件") {
		t.Errorf("detector not used: %q", tt.Texts())
	}

	// Adding while pending shimmers.
	u.snap.Pending = []string{"add"}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if !tt.HasText("添加中…") {
		t.Errorf("adding lacks its word: %q", tt.Texts())
	}
	shot(t, tt, "providers-adding")
}

func TestProviderEmpty(t *testing.T) {
	for _, dark := range []bool{false, true} {
		u := fixtureUI()
		u.page = "providers"
		u.snap.Providers = nil
		tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{Dark: dark})
		tt.Advance(time.Second)
		for _, s := range []string{"0 个来源", "还没有节点来源", "订阅", "节点链接", "本地文件", "trojan://password@hk.example.com:443#香港 01"} {
			if !tt.HasText(s) {
				t.Errorf("empty state lacks %q: %q", s, tt.Texts())
			}
		}
		if tt.HasText("全部更新") {
			t.Errorf("empty state offers 全部更新")
		}
		if !tt.Focused("添加提供商") {
			t.Errorf("the input does not have the focus")
		}
		shot(t, tt, "providers-empty"+map[bool]string{false: "", true: "-dark"}[dark])
	}
}

// Rows come and go with the snapshot.
func TestProviderRowsAnimate(t *testing.T) {
	u := providersUIFixture()
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	gone := u.snap.Providers[1]
	u.snap.Providers = append(u.snap.Providers[:1:1], u.snap.Providers[2:]...)
	tt.Frame()
	tt.Advance(150 * time.Millisecond)
	shot(t, tt, "providers-row-leaving")
	tt.Advance(time.Second)
	if tt.HasText("服务商 B") || !tt.HasText("3 个来源") {
		t.Errorf("removed row stays: %q", tt.Texts())
	}
	u.snap.Providers = append(u.snap.Providers, gone)
	tt.Frame()
	tt.Advance(time.Second)
	if !tt.HasText("服务商 B") {
		t.Errorf("added row missing")
	}
}

// A subscription whose nodes are untested says so, instead of a row of
// stubs; and the row fits in English.
func TestProviderRowUntestedEn(t *testing.T) {
	i18n.Set("en")
	defer i18n.Set("zh")
	u := providersUIFixture()
	for i := range u.snap.Nodes {
		if u.snap.Nodes[i].Provider == "a" {
			u.snap.Nodes[i].Tested, u.snap.Nodes[i].Delay = false, 0
		}
	}
	tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{Dark: true})
	tt.Advance(time.Second)
	shot(t, tt, "providers-en-untested")
	for _, s := range []string{"Not tested", "Auto-update", "Every 12 h", "Update", "Enable"} {
		if !tt.HasText(s) {
			t.Errorf("row lacks %q: %q", s, tt.Texts())
		}
	}
	if tt.HasText("Delete") || tt.HasText("Disable") {
		t.Errorf("closed rows show Delete/Disable: %q", tt.Texts())
	}
}

// An open provider gives each node a way to remove it, and lists the
// nodes removed from it with 恢复 (#160).
func TestProviderHiddenNodes(t *testing.T) {
	u := providersUIFixture()
	u.prov.open = "a"
	u.snap.Providers[0].Hidden = []string{"日本 99 已删"}
	tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{})
	tt.Advance(time.Second)
	shot(t, tt, "providers-hidden")
	for _, s := range []string{"已移除的节点 · 1", "日本 99 已删", "恢复"} {
		if !tt.HasText(s) {
			t.Errorf("open row lacks %q: %q", s, tt.Texts())
		}
	}
	if err := tt.Click("移除这个节点"); err != nil {
		t.Errorf("no remove button: %v", err)
	}
	if err := tt.Click("恢复"); err != nil {
		t.Error(err)
	}
	u.snap.Providers[0].Hidden = nil
	tt.Frame()
	tt.Advance(time.Second)
	if tt.HasText("已移除的节点 · 1") {
		t.Error("the list shows with nothing removed")
	}
}

// A row with nodes offers 测速, which says so while its test runs and
// doesn't open the row; a disabled one offers only 启用.
func TestProviderRowTest(t *testing.T) {
	u := providersUIFixture()
	tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{})
	tt.Advance(time.Second)
	// A button is in the texts twice: its label and its word.
	count := func(s string) (n int) {
		for _, x := range tt.Texts() {
			if x == s {
				n++
			}
		}
		return n / 2
	}
	if n := count("测速"); n != 3 {
		t.Errorf("%d rows offer 测速, want the 3 enabled ones: %q", n, tt.Texts())
	}
	if err := tt.Click("测速"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if u.prov.open != "" {
		t.Errorf("测速 opened the row %q", u.prov.open)
	}
	u.snap.Pending = append(u.snap.Pending, "test-provider:a")
	tt.Frame()
	tt.Advance(time.Second)
	if !tt.HasText("测速中…") || count("测速") != 2 {
		t.Errorf("a row being tested doesn't say so: %q", tt.Texts())
	}
	shot(t, tt, "providers-testing")
}

// TestProviderUsedByFits: a node many routes use lists as many as its
// column has room for and a +N for the rest, which names them all, so a
// narrow window doesn't put the names over the Ping column (issue 265).
func TestProviderUsedByFits(t *testing.T) {
	for _, w := range []int{960, 1600} {
		u := providersUIFixture()
		node := u.snap.Nodes[0]
		u.snap.Nodes[0].Ping = 777
		var names []string
		for i := range u.snap.Routes {
			if r := &u.snap.Routes[i]; !r.Direct {
				r.Node = node.Name
				names = append(names, r.Name)
			}
		}
		u.prov.open = "a"
		tt := ui.NewTester(u.view, w, 760)
		tt.Advance(time.Second)
		tt.Frame()
		shot(t, tt, fmt.Sprintf("providers-used-by-%v", w))
		ping, ok := tt.Find("777 ms")
		if !ok {
			t.Fatalf("%v: no Ping 777 ms: %q", w, tt.Texts())
		}
		pingCol := ping.X + ping.W - 64 // the column is 64 wide, its text at the end
		shown := 0
		for _, n := range names {
			r, ok := tt.Find(n)
			if !ok || r.Y > ping.Y+ping.H || r.Y+r.H < ping.Y {
				continue
			}
			shown++
			if r.X+r.W > pingCol {
				t.Errorf("%v: %s ends at %v, over the Ping column at %v", w, n, r.X+r.W, pingCol)
			}
		}
		rest := len(names) - shown
		more, ok := tt.Find(fmt.Sprintf("+%d", rest))
		switch {
		case rest == 0 && w == 960:
			t.Errorf("%v: all %d routes shown, none collapsed", w, len(names))
		case rest > 0 && w == 1600:
			t.Errorf("%v: only %d of %d routes shown", w, shown, len(names))
		case rest > 0 && !ok:
			t.Errorf("%v: %d routes shown, no +%d: %q", w, shown, rest, tt.Texts())
		case rest > 0 && more.X+more.W > pingCol:
			t.Errorf("%v: +%d ends at %v, over the Ping column at %v", w, rest, more.X+more.W, pingCol)
		}
		if rest == 0 {
			continue
		}
		// Pointing at the +N names every route that uses the node.
		tt.Move(more.X+more.W/2, more.Y+more.H/2)
		tt.Advance(2 * time.Second)
		shot(t, tt, fmt.Sprintf("providers-used-by-%v-tip", w))
		if all := strings.Join(names, "、"); !tt.HasText(all) {
			t.Errorf("%v: pointing at +%d doesn't show %q: %q", w, rest, all, tt.Texts())
		}
	}
}

// TestProviderRowsDrag (#272): a provider dragged onto another takes its
// place, at once in the list; a click still opens a row.
func TestProviderRowsDrag(t *testing.T) {
	u := providersUIFixture()
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	ids := func() []string {
		var out []string
		for _, pv := range u.snap.Providers {
			out = append(out, pv.ID)
		}
		return out
	}
	was := ids()
	if len(was) < 3 {
		t.Fatalf("the fixture has %d providers", len(was))
	}
	dragOnto(t, tt, "自建 · 洛杉矶 VPS", "服务商 A")
	tt.Advance(time.Second)
	moved := ids()
	if moved[0] != was[2] || moved[1] != was[0] || moved[2] != was[1] {
		t.Errorf("after dragging the third onto the first: %v, was %v", moved, was)
	}
	if u.prov.open != "" {
		t.Errorf("a drag opened row %q", u.prov.open)
	}
	a, _ := tt.Find("服务商 A")
	b, _ := tt.Find("自建 · 洛杉矶 VPS")
	if b.Y >= a.Y {
		t.Error("the moved row isn't shown first")
	}
	shot(t, tt, "providers-dragged")
}
