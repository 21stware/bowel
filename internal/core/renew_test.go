package core

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/oboo/moho/internal/routes"
	"gopkg.in/yaml.v3"
)

// A config Renew says the running core can't reload starts a new core, once
// it has passed the check: one refused leaves the running core as it was.
func TestApplyRenew(t *testing.T) {
	bin := coreBin(t)
	dir, err := os.MkdirTemp("", "moho")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	geo(t, dir)
	_ = os.WriteFile(filepath.Join(dir, "a.txt"), []byte(yamlNodes), 0o600)
	m, err := New(bin, dir)
	if err != nil {
		t.Fatal(err)
	}
	probe, _ := FreePort()
	mixed, _ := FreePort()
	in := Input{
		Providers: []ProviderRef{{ID: "aaa", Path: filepath.Join(dir, "a.txt")}},
		Routes:    routes.Template(), Mode: "rule", MixedPort: mixed, LogLevel: "info",
		TestURL: "https://www.gstatic.com/generate_204", ProbePort: probe, Controller: m.ControllerFields(),
	}
	cfg := func(mode string) []byte {
		in.Mode = mode
		b, _ := BuildConfig(in)
		return b
	}
	asked := 0
	m.Renew = func(b []byte) bool {
		asked++
		return bytes.Contains(b, []byte("mode: global"))
	}
	if err := m.Apply(cfg("rule")); err != nil {
		t.Fatalf("start: %v\n%s", err, m.logs.last(10))
	}
	defer m.Stop()
	if asked != 0 {
		t.Error("Renew asked with no core running")
	}
	pid := m.Status().PID
	mode := func() string {
		c, err := m.Client()
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		conf, err := c.Config(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return conf.Mode
	}

	if err := m.Apply(cfg("direct")); err != nil {
		t.Fatal(err)
	}
	if mode() != "direct" || m.Status().PID != pid {
		t.Fatalf("not renewed: mode %s, pid %d → %d", mode(), pid, m.Status().PID)
	}

	// Refused: the core stays, with what it had.
	var doc map[string]any
	_ = yaml.Unmarshal(cfg("global"), &doc)
	doc["rules"] = append([]any{"DOMAIN,example.org,nowhere"}, doc["rules"].([]any)...)
	bad, _ := yaml.Marshal(doc)
	if err := m.Apply(bad); err == nil {
		t.Fatal("a rule to a group that is not there was taken")
	}
	if mode() != "direct" || m.Status().PID != pid {
		t.Fatalf("a refused renewal: mode %s, pid %d → %d", mode(), pid, m.Status().PID)
	}

	global := cfg("global")
	if err := m.Apply(global); err != nil {
		t.Fatal(err)
	}
	if mode() != "global" || m.Status().PID == pid {
		t.Fatalf("renewed: mode %s, pid %d → %d", mode(), pid, m.Status().PID)
	}
	if !m.Loaded(global) {
		t.Error("the new core's config is not known")
	}
}
