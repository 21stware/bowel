package main

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// A partly working light says what is wrong, and opens on a click to the
// issue whole: the title bar's line shortens to fit, the panel does not.
func TestStatePillShowsWhy(t *testing.T) {
	for _, dark := range []bool{false, true} {
		u := fixtureUI()
		u.snap.State = StateDegraded
		u.snap.Issue = &Issue{Level: "warn", Short: "节点不通", Text: "AI 服务：Ohio 测速失败", Detail: "连着两次没测通 api.openai.com。流量可能还能走，换一个节点或者等下一轮测速。", Action: "activity", Label: "查看"}
		tt := ui.NewTesterWith(u.view, 1060, 760, ui.TesterOptions{Dark: dark})
		tt.Advance(time.Second)
		if slices.Contains(tt.Texts(), u.snap.Issue.Detail) {
			t.Fatal("the detail shows before the light is clicked")
		}
		if err := tt.Click("节点不通"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		if !u.stateOpen || !slices.Contains(tt.Texts(), u.snap.Issue.Detail) {
			t.Fatalf("the click didn't show the detail: %q", tt.Texts())
		}
		shot(t, tt, "state-why"+map[bool]string{false: "", true: "-dark"}[dark])

		u.snap.State, u.snap.Issue = StateOK, nil
		tt.Frame()
		if u.stateOpen {
			t.Error("the panel stayed open once the issue was gone")
		}
		if err := tt.Click("正常"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if u.stateOpen {
			t.Error("the light opened with nothing to say")
		}
	}
}
