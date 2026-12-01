package bridge

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/oboo/moho/internal/mihomo"
	"github.com/oboo/moho/internal/routes"
)

// Global mode goes by the default route's node. The core's own GLOBAL
// group starts on DIRECT, its first member, so switching to global must
// point it at the default route, and drop the connections that went the
// old way.
func TestGlobalModeUsesDefaultRoute(t *testing.T) {
	x := testBridge(t)
	dir, err := os.MkdirTemp("", "g") // short: a socket's path has a limit
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	l, err := net.Listen("unix", filepath.Join(dir, "core.sock"))
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var asked []string
	note := func(s string) {
		mu.Lock()
		asked = append(asked, s)
		mu.Unlock()
	}
	mux := http.NewServeMux()
	mux.HandleFunc("PATCH /configs", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		note("mode " + body["mode"].(string))
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("PUT /proxies/{group}", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		note("select " + r.PathValue("group") + " " + body["name"])
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("DELETE /connections", func(w http.ResponseWriter, _ *http.Request) {
		note("close")
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("{}")) })
	srv := &http.Server{Handler: mux}
	go srv.Serve(l)
	t.Cleanup(func() { srv.Close() })
	x.client = mihomo.NewUnix(filepath.Join(dir, "core.sock"))

	if err := x.setMode(context.Background(), "global"); err != nil {
		t.Fatal(err)
	}
	def, _ := x.route(routes.Default)
	mu.Lock()
	got := slices.Clone(asked)
	mu.Unlock()
	want := []string{"mode global", "select GLOBAL " + routes.Group(def), "close"}
	if i := slices.Index(got, want[0]); i < 0 || len(got) < i+len(want) || !slices.Equal(got[i:i+len(want)], want) {
		t.Fatalf("the core was asked %q, want %q in turn", got, want)
	}

	mu.Lock()
	asked = nil
	mu.Unlock()
	if err := x.setMode(context.Background(), "rule"); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	for _, a := range asked {
		if a == "select GLOBAL "+routes.Group(def) {
			t.Fatalf("rule mode touched GLOBAL: %q", asked)
		}
	}
}
