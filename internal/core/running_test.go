package core

import (
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/oboo/moho/internal/routes"
)

// iOS's tunnel may run the core already when the app starts it: Control
// Center or the widget turned the VPN on, or the app is opened again with it
// on. The core's controller is up then, and taking its socket away, as
// before a core that is yet to make it, left the app with no way to it: it
// waited 15 s, took the core for one that did not start and turned the VPN
// off.
func TestSpawnTakesCoreThatRuns(t *testing.T) {
	dir, err := os.MkdirTemp("", "moho") // short enough for a unix socket
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	exe, _ := os.Executable()
	m, err := newManager(exe, dir, "ios")
	if err != nil {
		t.Fatal(err)
	}
	if m.socket == "" {
		t.Skip("no unix socket here")
	}
	ln, err := net.Listen("unix", m.socket)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/version":
			io.WriteString(w, `{"version":"v1"}`)
		case "/proxies/DIRECT":
			io.WriteString(w, `{"name":"DIRECT","type":"Direct"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	m.KeepSocket = true
	m.Tester = func(string) error { return nil }
	m.ReloadWait = 50 * time.Millisecond // it answers and never forwards
	m.Spawn = func(string) (Process, error) { return &waiting{done: make(chan struct{})}, nil }
	if err := m.Apply([]byte("mode: rule\n")); err != nil {
		t.Fatalf("a core that runs already: %v", err)
	}
	defer m.Stop()
	if s := m.Status(); s.State != Running {
		t.Errorf("status: %+v, want running", s)
	}
}

// The same with a real core, on the config another run of the app made: it
// loads this run's, and forwards for it.
func TestSpawnTakesRealCoreThatRuns(t *testing.T) {
	bin := coreBin(t)
	dir, err := os.MkdirTemp("", "moho")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	geo(t, dir)
	started, err := newManager(bin, dir, "ios")
	if err != nil {
		t.Fatal(err)
	}
	config := func(m *Manager) []byte {
		probe, _ := FreePort()
		cfg, err := BuildConfig(Input{Routes: routes.Template(), Mode: "rule", MixedPort: mustFree(t), LogLevel: "info",
			TestURL: "https://www.gstatic.com/generate_204", ProbePort: probe, Controller: m.ControllerFields()})
		if err != nil {
			t.Fatal(err)
		}
		return cfg
	}
	if err := started.Apply(config(started)); err != nil {
		t.Fatal(err)
	}
	defer started.Stop()
	os.Remove(started.pidFile()) // the tunnel's core has none

	m, err := newManager(bin, dir, "ios")
	if err != nil {
		t.Fatal(err)
	}
	m.KeepSocket = true
	m.Spawn = func(string) (Process, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := m.newClient().Reload(ctx, m.ConfigPath()); err != nil {
			return nil, err
		}
		return &waiting{done: make(chan struct{})}, nil
	}
	if err := m.Apply(config(m)); err != nil {
		t.Fatalf("taking it: %v", err)
	}
	defer m.Stop()
	if s := m.Status(); s.State != Running || m.Loading() {
		t.Errorf("status %+v, loading %v; want it running and forwarding", s, m.Loading())
	}
}
