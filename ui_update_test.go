//go:build mygo0

package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func updateFixture(status string) *UI {
	u := fixtureUI()
	u.snap.UpdateInfo.Can = true
	u.snap.Update = &UpdateView{Status: status, Version: "9.9.9", Notes: "- 第一条改动\n\n- 第二条改动 `code`",
		Date: time.Date(2026, 11, 20, 8, 0, 0, 0, time.UTC)}
	return u
}

// TestUpdateNotesLink: 新版本 x.y.z opens what it changes, which the
// pointer is told first.
func TestUpdateNotesLink(t *testing.T) {
	u := updateFixture(updateAvailable)
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	if err := tt.Click("有新版本"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	r, ok := tt.Find("新版本 9.9.9")
	if !ok {
		t.Fatalf("no update in the popover: %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "新版本 9.9.9"); !ok {
		t.Error("the text is no button")
	}
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Advance(2 * time.Second)
	if !tt.HasText("查看 9.9.9 的更新内容") {
		t.Errorf("no hint on hover: %q", tt.Texts())
	}
	shot(t, tt, "update-available-hover")
	if err := tt.Click("新版本 9.9.9"); err != nil {
		t.Fatal(err)
	}
	if !u.clog.next {
		t.Error("the notes were not asked for")
	}
}

// TestUpdateNoNotesNoLink: a release without notes has nothing to open.
func TestUpdateNoNotesNoLink(t *testing.T) {
	u := updateFixture(updateAvailable)
	u.snap.Update.Notes = ""
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	if err := tt.Click("有新版本"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !tt.HasText("新版本 9.9.9") {
		t.Fatalf("no update in the popover: %q", tt.Texts())
	}
	_ = tt.Click("新版本 9.9.9")
	if u.clog.next {
		t.Error("opened notes that are not there")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "新版本 9.9.9"); ok {
		t.Error("the text is a button")
	}
}

// TestUpdateReadyLine: once installed, the title bar's light and the
// panel say so and offer the restart, which is not made for the user.
func TestUpdateReadyLine(t *testing.T) {
	u := updateFixture(updateReady)
	tt := ui.NewTester(u.view, 1060, 760)
	tt.Advance(time.Second)
	for _, s := range []string{"重启以完成更新", "立即重启"} {
		if r, ok := tt.Find(s); !ok || r.Y > 50 {
			t.Errorf("the light lacks %q: %q", s, tt.Texts())
		}
	}
	if err := tt.Click("重启以完成更新"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	for _, s := range []string{"9.9.9 已就绪 · 重启以完成更新", "立即重启"} {
		if !tt.HasText(s) {
			t.Errorf("the popover lacks %q: %q", s, tt.Texts())
		}
	}
	a, _ := tt.AccessByRole(ui.RoleButton, "立即重启")
	r := a.Bounds
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Advance(2 * time.Second)
	if !hasTextPart(tt, "网络会中断几秒") {
		t.Errorf("no warning on hover: %q", tt.Texts())
	}
	shot(t, tt, "update-ready-titlebar")

	pt := ui.NewTester(u.panelView, panelWidth, 640)
	pt.Advance(time.Second)
	for _, s := range []string{"9.9.9 已就绪 · 重启以完成更新", "立即重启"} {
		if !pt.HasText(s) {
			t.Errorf("panel lacks %q: %q", s, pt.Texts())
		}
	}
	shot(t, pt, "update-ready-panel")
}

// TestUpdateRowReady: 关于 → 软件更新 says what a restart does, and links
// to the new version's notes.
func TestUpdateRowReady(t *testing.T) {
	for _, status := range []string{updateAvailable, updateReady} {
		u := updateFixture(status)
		u.set.section = "about"
		tt := ui.NewTesterWith(u.settingsView, 760, 900, ui.TesterOptions{})
		tt.Advance(time.Second)
		if !tt.HasText("9.9.9 更新内容") {
			t.Errorf("%s: no notes button: %q", status, tt.Texts())
		}
		want := "期间网络不受影响"
		if status == updateReady {
			want = "下次打开 Bowel 时生效"
			if !tt.HasText("立即重启") {
				t.Errorf("no restart: %q", tt.Texts())
			}
		}
		if !hasTextPart(tt, want) {
			t.Errorf("%s: lacks %q: %q", status, want, tt.Texts())
		}
		shot(t, tt, "update-row-"+status)
		if err := tt.Click("9.9.9 更新内容"); err != nil {
			t.Fatal(err)
		}
		if !u.clog.next {
			t.Errorf("%s: the notes were not asked for", status)
		}
	}
}

// TestUpdateNotesWindow: the 更新内容 window shows the new version's notes
// alone, and the versions before after 查看全部版本.
func TestUpdateNotesWindow(t *testing.T) {
	u := updateFixture(updateReady)
	u.clog.next = true
	tt := ui.NewTester(u.changelogView, 560, 620)
	tt.Advance(time.Second)
	for _, s := range []string{"9.9.9", "已装好，待重启", "第一条改动", "第二条改动 code", "2026-11-20"} {
		if !tt.HasText(s) {
			t.Errorf("lacks %q: %q", s, tt.Texts())
		}
	}
	newest := parseChangelog(changelogText)[0].Version
	if tt.HasText(newest) {
		t.Errorf("shows the versions before too: %q", tt.Texts())
	}
	shot(t, tt, "update-notes-window")
	if err := tt.Click("查看全部版本"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(100 * time.Millisecond)
	if u.clog.next || !tt.HasText("9.9.9") || !tt.HasText(newest) {
		t.Errorf("all versions: %q", tt.Texts())
	}
}

// TestChangelogMarkdown: the notes read as Markdown, as GitHub shows them
// (#288: the window showed their backticks and asterisks as they were
// written): code, strong text, links, a heading and a nested list, with
// #123 a link to bowel's issue. Every version of CHANGELOG.md shows
// without a mark of its syntax left over.
func TestChangelogMarkdown(t *testing.T) {
	u := updateFixture(updateAvailable)
	u.snap.Update.Notes = "### 修复\n\n" +
		"- 「更新内容」按 **Markdown** 显示，`code` 也是（#288）\n" +
		"  - 嵌套的一条\n" +
		"- 见 [使用指南](https://bowel.dev/docs/)，或 other/repo#7\n"
	u.clog.next = true
	tt := ui.NewTester(u.changelogView, 560, 620)
	tt.Advance(time.Second)
	shot(t, tt, "changelog-markdown")
	for _, s := range []string{"修复", "「更新内容」按 Markdown 显示，code 也是（#288）", "嵌套的一条", "见 使用指南，或 other/repo#7"} {
		if !tt.HasText(s) {
			t.Errorf("lacks %q: %q", s, tt.Texts())
		}
	}
	if err := tt.Click("#288"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("使用指南"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("other/repo#7"); err == nil {
		t.Error("another repository's issue is a link")
	}
	want := []string{"https://github.com/21stware/bowel/issues/288", "https://bowel.dev/docs/"}
	if got := tt.OpenedURLs(); !slices.Equal(got, want) {
		t.Errorf("opened %q, want %q", got, want)
	}

	u.clog.from, u.clog.next = "", false
	tt.Frame()
	tt.Advance(time.Second)
	for _, e := range parseChangelog(changelogText) {
		if !tt.HasText(e.Version) {
			t.Errorf("%s does not show", e.Version)
		}
	}
	for _, s := range tt.Texts() {
		if strings.Contains(s, "`") || strings.Contains(s, "**") {
			t.Errorf("Markdown shows as written: %q", s)
		}
	}
	shot(t, tt, "changelog-all")
}

// TestTitleBarControlsOnTheRight: where the window buttons sit at the
// right (Windows, Linux), 查看全部版本 in the 更新内容 window and 正在应用…
// in the settings window stay left of them.
func TestTitleBarControlsOnTheRight(t *testing.T) {
	bar := ui.TitleBar{Height: 50, Right: 92}
	u := updateFixture(updateReady)
	u.clog.next = true
	u.snap.Pending = []string{"settings"}
	for _, c := range []struct {
		name string
		view func(*ui.Context)
		text string
	}{
		{"changelog", u.changelogView, "查看全部版本"},
		{"settings", u.settingsView, "正在应用…"},
	} {
		w := 560
		if c.name == "settings" {
			w = 760
		}
		tt := ui.NewTester(c.view, w, 620)
		tt.SetTitleBar(bar)
		tt.Advance(time.Second)
		r, ok := tt.Find(c.text)
		if !ok {
			t.Fatalf("%s: no %q: %q", c.name, c.text, tt.Texts())
		}
		if r.X+r.W > float32(w)-bar.Right {
			t.Errorf("%s: %q ends at %v, under the window buttons from %v", c.name, c.text, r.X+r.W, float32(w)-bar.Right)
		}
		shot(t, tt, "title-bar-right-"+c.name)
	}
}
