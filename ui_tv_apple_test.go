package main

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/nearby"
	"github.com/oboo/moho/internal/settings"
)

// asAppleTV has what follows run as on an Apple TV: iOS's app with a
// tablet's pages, driven by a remote.
func asAppleTV(t *testing.T) {
	t.Helper()
	asIOS(t)
	asTV(t)
	process := processHere
	appleTV, processHere = true, false
	tvRemote.Store(true)
	settingsSections = platformSections(settingsSections, true, true)
	t.Cleanup(func() {
		appleTV, processHere = false, process
		tvRemote.Store(false)
	})
}

func appleTVTester(t *testing.T, u *UI) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(u.view, 960, 540)
	t.Cleanup(tt.Close)
	remoteRun(tt, time.Second)
	return tt
}

// notOnAppleTV is what no page of an Apple TV may offer or say: it has no
// camera, no files, no clipboard, and is no phone and no computer.
var notOnAppleTV = []string{"选择文件", "本地文件", "剪贴板", "复制", "存储图片", "导出", "从文件夹", "Finder", "菜单栏", "这台手机", "这台电脑"}

func appleTVCheck(t *testing.T, tt *ui.Tester, at string) {
	t.Helper()
	words := tt.Texts()
	for _, a := range tt.AccessAll() {
		words = append(words, a.Name)
	}
	for _, s := range words {
		for _, not := range notOnAppleTV {
			if strings.Contains(s, not) {
				t.Errorf("%s says %q", at, s)
			}
		}
	}
}

// An Apple TV shows what an Android TV does: the tablet's pages beside the
// rail.
func TestAppleTVIsATV(t *testing.T) {
	if k := nearbyHostKind(); k != "" {
		t.Errorf("a computer is announced as %q", k)
	}
	asAppleTV(t)
	if k := nearbyKind(); k != nearby.KindTV {
		t.Errorf("announced as %q, want a TV", k)
	}
	for _, pg := range []string{"home", "activity", "providers", "routes", "settings"} {
		u := fixtureUI()
		u.page.Set(pg)
		tt := appleTVTester(t, u)
		if pg == "activity" {
			u.act.apply(actFixtureConns(), actFixtureLogs())
			remoteRun(tt, time.Second)
		}
		if u.shell != "tablet" {
			t.Fatalf("%s is in the shell %q", pg, u.shell)
		}
		shot(t, tt, "appletv-"+pg)
		appleTVCheck(t, tt, pg)
		noUntracked(t, tt)
	}
}

// What opens from the pages has none of it either: a connection's detail,
// the log and a line of it, a source's 更多 and its code to share, and the
// ways to bring in a service pack and a rule set.
func TestAppleTVOpened(t *testing.T) {
	asAppleTV(t)
	for _, c := range []struct {
		name, page string
		open       func(t *testing.T, u *UI, tt *ui.Tester)
	}{
		{"connection", "activity", func(t *testing.T, u *UI, tt *ui.Tester) {
			u.act.apply(actFixtureConns(), actFixtureLogs())
			u.act.open.Set("c04")
		}},
		{"log", "activity", func(t *testing.T, u *UI, tt *ui.Tester) {
			u.act.apply(actFixtureConns(), actFixtureLogs())
			if err := tt.Click("日志"); err != nil {
				t.Fatal(err)
			}
		}},
		{"share", "providers", func(t *testing.T, u *UI, tt *ui.Tester) {
			u.prov.share = func(string) (string, error) { return "https://sub.example.com/x", nil }
			u.provShareOpen(u.snap.Peek().Providers[0].ID)
		}},
		{"more", "providers", func(t *testing.T, u *UI, tt *ui.Tester) {
			if err := tt.Click("更多"); err != nil {
				t.Fatal(err)
			}
		}},
		{"pack", "routes", func(t *testing.T, u *UI, tt *ui.Tester) { searchUI(t, u) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			u := fixtureUI()
			u.page.Set(c.page)
			tt := appleTVTester(t, u)
			c.open(t, u, tt)
			remoteRun(tt, time.Second)
			shot(t, tt, "appletv-open-"+c.name)
			appleTVCheck(t, tt, c.name)
			noUntracked(t, tt)
		})
	}
}

// The settings of an Apple TV, section by section, whole.
func TestAppleTVSettings(t *testing.T) {
	asAppleTV(t)
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Settings = settings.Defaults.Clone() })
	u.page.Set("settings")
	tt := ui.NewTester(u.view, 960, 2400)
	t.Cleanup(tt.Close)
	remoteRun(tt, time.Second)
	if s := u.settingsSection().id; s != "phone" {
		t.Errorf("the settings start with %q, want 手机", s)
	}
	for _, sec := range settingsSections {
		if sec.id == "mcp" || sec.id == "inbound" {
			t.Errorf("section %s is there", sec.id)
		}
		u.set.section.Set(sec.id)
		remoteRun(tt, 500*time.Millisecond)
		shot(t, tt, "appletv-set-"+sec.id)
		appleTVCheck(t, tt, sec.id)
	}
	noUntracked(t, tt)
}

// The first run by the remote alone: a phone's code is one press from the
// text box, there is no camera and no file, and the remote reaches the
// privacy policy, which shows as a code, and the way out.
func TestAppleTVFirstRun(t *testing.T) {
	asAppleTV(t)
	u := setupFixture(t)
	tt := appleTVTester(t, u)
	remoteRun(tt, time.Second)
	shot(t, tt, "appletv-first")
	appleTVCheck(t, tt, "the first run")
	if tt.HasText("扫码") {
		t.Error("the first run offers a camera")
	}
	if got := tvFocused(tt); got != "添加提供商" {
		t.Fatalf("shown with the focus on %q", got)
	}
	remoteKeys(t, tt, "从手机发送链接", ui.KeyDown)
	remoteKeys(t, tt, "隐私政策", ui.KeyDown)
	remoteKeys(t, tt, "稍后再添加", ui.KeyDown)
	remoteKeys(t, tt, "隐私政策", ui.KeyUp)
	remoteKeys(t, tt, "关闭", ui.KeyEnter)
	if !hasTextPart(tt, "bowel.dev/docs/privacy") {
		t.Errorf("no address of the policy: %q", tt.Texts())
	}
	remoteKeys(t, tt, "隐私政策", ui.KeyEscape)
	noUntracked(t, tt)
}

// A page of a website shows as a code, over the first run too, and back
// closes it.
func TestAppleTVLinkIsACode(t *testing.T) {
	asAppleTV(t)
	opened := openWeb
	openWeb = func(string) error { t.Error("asked the system to open a page"); return nil }
	t.Cleanup(func() { openWeb = opened })
	for name, u := range map[string]*UI{"home": fixtureUI(), "setup": setupFixture(t)} {
		tt := appleTVTester(t, u)
		u.browse(privacyURL())
		remoteRun(tt, time.Second)
		if !hasTextPart(tt, "bowel.dev/docs/privacy") || tvFocused(tt) != "关闭" {
			t.Fatalf("%s: no code: focus on %q, %q", name, tvFocused(tt), tt.Texts())
		}
		shot(t, tt, "appletv-link-"+name)
		tt.Key(0, ui.KeyEscape)
		remoteRun(tt, time.Second)
		if hasTextPart(tt, "bowel.dev/docs/privacy") {
			t.Errorf("%s: back did not close the code", name)
		}
	}
}

// A phone's browser adds the first source: the remote opens the code, the
// phone opens its address and sends a node's link to it, and the first run
// goes on to the switch, over a real app.
func TestAppleTVTakesALinkFromAPhone(t *testing.T) {
	a, _ := routingApp(t, nil)
	for _, p := range a.providers.List() { // the fixture's own
		if err := a.deleteProvider(p.ID); err != nil {
			t.Fatal(err)
		}
	}
	asAppleTV(t)
	u := setupFixture(t)
	u.app = a
	tt := appleTVTester(t, u)
	remoteRun(tt, time.Second)
	remoteKeys(t, tt, "从手机发送链接", ui.KeyDown)
	remoteKeys(t, tt, "关闭", ui.KeyEnter)
	r := u.tv().r
	if r == nil || !r.state().Listening || !tt.HasText(r.state().URL) {
		t.Fatalf("no address to send to: %q", tt.Texts())
	}
	shot(t, tt, "appletv-recv")
	addr := r.state().URL
	if page := tvGet(t, addr); !strings.Contains(page, `name="link"`) {
		t.Fatalf("the address serves no field: %s", page)
	}
	res, err := http.PostForm(addr, url.Values{"link": {"trojan://secret@node.example.com:443?sni=node.example.com#%E5%AE%B6%E9%87%8C"}})
	if err != nil {
		t.Fatal(err)
	}
	if page := body(t, res); res.StatusCode != http.StatusOK || !strings.Contains(page, "已添加") {
		t.Fatalf("the phone was told %d %s", res.StatusCode, page)
	}
	if ps := a.providers.List(); len(ps) != 1 {
		t.Fatalf("%d sources in the app, want the one sent", len(ps))
	}
	now := a.snapshot()
	u.editSnap(func(s *Snapshot) { s.Providers, s.Nodes = now.Providers, now.Nodes })
	remoteRun(tt, 2*time.Second)
	shot(t, tt, "appletv-ready")
	if got := tvFocused(tt); got != "开启 Bowel" || !hasTextPart(tt, "1 个节点已就绪") {
		t.Errorf("after the link the focus is on %q: %q", got, tt.Texts())
	}
	if r.state().Listening {
		t.Error("still listening after the link")
	}
}

// In every language, and with the large text, the first run's words are
// all on the screen, with no scrolling.
func TestAppleTVFirstRunFits(t *testing.T) {
	asAppleTV(t)
	prev := i18n.Lang()
	t.Cleanup(func() { i18n.Set(prev) })
	for _, lang := range []string{"zh", "zh-Hant", "en", "ja"} {
		i18n.Set(lang)
		u := setupFixture(t)
		tt := appleTVTester(t, u)
		remoteRun(tt, time.Second)
		shot(t, tt, "appletv-first-"+lang)
		link, ok := tt.Find(i18n.T("隐私政策", "Privacy policy"))
		foot, ok2 := tt.Find(i18n.T("稍后再添加", "Add one later"))
		if !ok || !ok2 || link.Y+link.H > foot.Y {
			t.Errorf("%s: 隐私政策 at %v (%v), the foot at %v (%v)", lang, link, ok, foot, ok2)
		}
		for _, a := range tt.AccessAll() {
			if b := a.Bounds; a.Name != "" && b.H > 0 && (b.X < 0 || b.Y < 0 || b.X+b.W > 960.5 || b.Y+b.H > 540) {
				t.Errorf("%s: %q at %v is off the screen", lang, a.Name, fmt.Sprint(b))
			}
		}
	}
}

// Out of the first run, the remote's focus shows on the main window.
func TestAppleTVFocusAfterFirstRun(t *testing.T) {
	asAppleTV(t)
	u := setupFixture(t)
	tt := appleTVTester(t, u)
	remoteRun(tt, time.Second)
	remoteTo(t, tt, "稍后再添加")
	tt.Key(0, ui.KeyEnter)
	remoteRun(tt, 2*time.Second)
	if _, ok := focusedRect(tt); !ok {
		t.Error("nothing has the focus")
	}
	if got := u.page.Peek(); got != "home" {
		t.Errorf("the first run ends on %q", got)
	}
}

// What went wrong stays long enough to be read from the sofa, twice as long
// as on a desktop.
func TestTVToastStays(t *testing.T) {
	for _, tv := range []bool{false, true} {
		if tv {
			asAppleTV(t)
		}
		tt := ui.NewTester(func() {
			c := ui.Current()
			ui.Button("go").OnClick(func() { showToast(c, "VPN: IPC failed") })
		}, 960, 540)
		tt.Click("go")
		tt.Advance(6 * time.Second)
		if got := tt.HasText("VPN: IPC failed"); got != tv {
			t.Errorf("on a TV %v, shown after 6 seconds: %v", tv, got)
		}
		tt.Advance(4 * time.Second)
		if tt.HasText("VPN: IPC failed") {
			t.Errorf("on a TV %v, still shown after 10 seconds", tv)
		}
		tt.Close()
	}
}
