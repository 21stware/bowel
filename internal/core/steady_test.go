package core

import (
	"errors"
	"testing"
	"time"

	"github.com/oboo/moho/internal/routes"
)

// TestSteadyTellsTheConfigsApart: what goes through the core for a while
// sees by Steady whether the core stayed the same under it: not across a
// reload, a restart, nor a config that is still loading.
func TestSteadyTellsTheConfigsApart(t *testing.T) {
	m := realManager(t)
	m.ReloadWait = time.Second
	if _, _, err := m.Steady(t.Context()); err == nil {
		t.Error("steady with no core")
	}
	mixed, _ := FreePort()
	probe, _ := FreePort()
	in := Input{Routes: routes.Template(), Mode: "rule", MixedPort: mixed, ProbePort: probe, LogLevel: "info",
		TestURL: "http://t", Controller: m.ControllerFields()}
	plain := builtWith(t, in, func(cfg map[string]any) { cfg["rules"] = []string{"MATCH,DIRECT"} })
	load := func(why string) uint64 {
		t.Helper()
		c, n, err := m.Steady(t.Context())
		if err != nil || c == nil {
			t.Fatalf("%s: client %v, %v", why, c, err)
		}
		return n
	}
	apply := func(cfg []byte) {
		t.Helper()
		if err := m.Apply(cfg); err != nil {
			t.Fatalf("%v\n%s", err, m.logs.last(10))
		}
	}
	apply(plain)
	first := load("started")
	if again := load("left alone"); again != first {
		t.Errorf("left alone, config %d became %d", first, again)
	}
	apply(plain)
	reloaded := load("reloaded")
	if reloaded == first {
		t.Error("a reload can't be told")
	}
	m.Stop()
	if _, _, err := m.Steady(t.Context()); err == nil || errors.Is(err, ErrLoading) {
		t.Errorf("stopped: %v", err)
	}
	apply(plain)
	if load("restarted") == reloaded {
		t.Error("a restart can't be told")
	}
	apply(builtWith(t, in, func(cfg map[string]any) {
		cfg["rule-providers"] = map[string]any{"far": map[string]any{"type": "http", "behavior": "domain", "url": farFiles(t, time.Hour, ""), "path": "./far.yaml"}}
		cfg["rules"] = []string{"RULE-SET,far,REJECT", "MATCH,DIRECT"}
	}))
	if _, _, err := m.Steady(t.Context()); !errors.Is(err, ErrLoading) {
		t.Errorf("still loading: %v", err)
	}
}
