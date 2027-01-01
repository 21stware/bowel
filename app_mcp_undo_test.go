package main

import (
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/oboo/moho/internal/mcp"
	"github.com/oboo/moho/internal/settings"
)

// undoApp is an app whose agent may change anything.
func undoApp(t *testing.T) (*App, func(tool string, args map[string]any)) {
	t.Helper()
	a, _, answer := mcpApp(t)
	answer[0] = true
	withCore(t, a)
	srv, s := a.mcpServer(), &mcp.Session{}
	return a, func(tool string, args map[string]any) {
		t.Helper()
		if _, err := callTool(t, srv, s, tool, args); err != nil {
			t.Fatal(tool, err)
		}
	}
}

func TestUndoAgentChange(t *testing.T) {
	a, call := undoApp(t)
	first := a.settings.Get()
	call("add_rule", map[string]any{"target": "example.com", "route": "direct"})
	call("update_settings", map[string]any{"changes": map[string]any{"logLevel": "debug", "testUrl": "https://example.com/204"}})

	// A setting the agent left alone stays as the user has it.
	if err := a.updateSettings(func(s *settings.Settings) { s.TraySpeed = !s.TraySpeed }); err != nil {
		t.Fatal(err)
	}
	u := lastUndo(agentChanges())
	if u == nil {
		t.Fatal("no undo")
	}
	var wg sync.WaitGroup
	for range 3 { // clicks in a row
		wg.Go(func() {
			if err := a.undoAgentChange(u); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	st := a.settings.Get()
	if st.LogLevel != first.LogLevel || st.TestURL != first.TestURL || st.TraySpeed == first.TraySpeed || len(st.Rules) != len(first.Rules)+1 {
		t.Errorf("after the first undo: %q %q tray=%v rules=%v", st.LogLevel, st.TestURL, st.TraySpeed, st.Rules)
	}

	// Then the one before it.
	if err := a.undoAgentChange(lastUndo(agentChanges())); err != nil {
		t.Fatal(err)
	}
	if st := a.settings.Get(); len(st.Rules) != len(first.Rules) {
		t.Errorf("the rule is still there: %v", st.Rules)
	}
	for _, ch := range agentChanges() {
		if ch.Outcome != "undone" || ch.undo != nil {
			t.Errorf("listed as %+v", ch)
		}
	}
	if lastUndo(agentChanges()) != nil {
		t.Error("there is still something to undo")
	}
}

// What the user changed since is not written over, not even in part.
func TestUndoAgentChangeKeepsTheUsers(t *testing.T) {
	a, call := undoApp(t)
	call("update_settings", map[string]any{"changes": map[string]any{"logLevel": "debug", "testUrl": "https://example.com/204"}})
	if err := a.updateSettings(func(s *settings.Settings) { s.LogLevel = "error" }); err != nil {
		t.Fatal(err)
	}
	u := lastUndo(agentChanges())
	if err := a.undoAgentChange(u); err == nil {
		t.Error("undone over the user's own change")
	}
	if st := a.settings.Get(); st.LogLevel != "error" || st.TestURL != "https://example.com/204" {
		t.Errorf("%q %q", st.LogLevel, st.TestURL)
	}
	// Once it is as the agent left it, it can be.
	if err := a.updateSettings(func(s *settings.Settings) { s.LogLevel = "debug" }); err != nil {
		t.Fatal(err)
	}
	if lastUndo(agentChanges()) != u {
		t.Fatal("failing took the undo away")
	}
	if err := a.undoAgentChange(u); err != nil {
		t.Error(err)
	}
}

func TestNewAgentUndo(t *testing.T) {
	base := settings.Defaults.Clone()
	for name, tc := range map[string]struct {
		edit func(*settings.Settings)
		want []string
	}{
		"nothing":           {func(*settings.Settings) {}, nil},
		"an empty list":     {func(s *settings.Settings) { s.CommonRegions = []string{} }, nil},
		"a setting":         {func(s *settings.Settings) { s.LogLevel = "debug" }, []string{"logLevel"}},
		"an embedded one":   {func(s *settings.Settings) { s.Sniff = !s.Sniff }, []string{"sniff"}},
		"the LAN":           {func(s *settings.Settings) { s.AllowLan = !s.AllowLan }, nil},
		"one of each":       {func(s *settings.Settings) { s.LogLevel = "debug"; s.Gateway = !s.Gateway }, nil},
		"the agents' leave": {func(s *settings.Settings) { s.MCPPolicy = "allow" }, nil},
	} {
		after := base.Clone()
		tc.edit(&after)
		var got []string
		if u := newAgentUndo(base, after); u != nil {
			got = u.keys
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
	for _, k := range undoable {
		if !slices.ContainsFunc(settingFields, func(f settingField) bool { return f.key == k }) {
			t.Errorf("no setting is called %s", k)
		}
	}
}

// Only the newest change in force has the button; one that can't be undone
// has none, and hides those before it.
func TestUndoButton(t *testing.T) {
	defer func() { agentLog.list = nil }()
	was := settings.Defaults.Clone()
	now := was.Clone()
	now.LogLevel = "debug"
	ch := func(outcome string, undo *agentUndo) agentChange {
		return agentChange{At: time.Now(), Client: "claude-code 2.1", What: words{"修改设置", "Change settings"}, Outcome: outcome, undo: undo}
	}
	yes := func() *agentUndo { return newAgentUndo(was, now) }
	for name, tc := range map[string]struct {
		list []agentChange
		want int
	}{
		"two":                {[]agentChange{ch("applied", yes()), ch("applied", yes())}, 1},
		"after a denied one": {[]agentChange{ch("denied", nil), ch("applied", yes())}, 1},
		"after an undone":    {[]agentChange{ch("undone", nil), ch("applied", yes())}, 1},
		"behind a takeover":  {[]agentChange{ch("applied", nil), ch("applied", yes())}, 0},
	} {
		agentLog.list = tc.list
		u := snapUI()
		u.set.section.Set("mcp")
		tt := settled(u.settingsView, 760, 900)
		n := 0
		for _, s := range tt.Texts() {
			if s == "撤销" {
				n++
			}
		}
		if n != tc.want {
			t.Errorf("%s: %d buttons, want %d: %q", name, n, tc.want, tt.Texts())
		}
		shot(t, tt, "settings-mcp-undo")
	}
}
