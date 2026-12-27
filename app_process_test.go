package main

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/trust"
	"github.com/oboo/moho/process"
)

// fakeTrust is a system's list of certificates, which a test can change as
// the user would.
type fakeTrust struct {
	mu    sync.Mutex
	roots map[string]bool
	err   error // what the system says when it is asked to take one
}

func useTrust(t *testing.T) *fakeTrust {
	t.Helper()
	f := &fakeTrust{roots: map[string]bool{}}
	saved := osTrust
	t.Cleanup(func() { osTrust = saved })
	osTrust.trusted = func(root, leaf *x509.Certificate, name string) bool {
		if leaf.VerifyHostname(name) != nil || leaf.CheckSignatureFrom(root) != nil {
			t.Error("asked about a certificate that isn't the authority's")
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		return f.roots[string(root.Raw)]
	}
	set := func(on bool) func(*x509.Certificate) error {
		return func(root *x509.Certificate) error {
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.err == nil {
				f.roots[string(root.Raw)] = on
			}
			return f.err
		}
	}
	osTrust.install, osTrust.remove = set(true), set(false)
	return f
}

// processApp is mcpApp with a system's trust that is the test's.
func processApp(t *testing.T) (*App, *fakeTrust) {
	t.Helper()
	f := useTrust(t)
	a, _, _ := mcpApp(t)
	t.Cleanup(a.quitProcessing)
	return a, f
}

func processSet(t *testing.T, a *App, on bool, sites []string, rules ...process.Rule) {
	t.Helper()
	if _, err := a.settings.Update(func(s *settings.Settings) {
		s.ProcessingOn, s.Processing = on, settings.Processing{Sites: sites, Rules: rules}
	}); err != nil {
		t.Fatal(err)
	}
}

func viewOf(a *App, takeover bool) ProcessingView {
	return a.processingView(a.settings.Get(), takeover)
}

// What 请求处理 says of itself, from off to on, and the core's config with it.
func TestProcessingStates(t *testing.T) {
	a, f := processApp(t)
	detour := func() *core.Processing { return a.coreProcessing(a.settings.Get()) }
	if v := viewOf(a, true); v.State != processOff || !v.Here || v.Cert.Made || detour() != nil {
		t.Fatalf("at first: %+v", v)
	}
	processSet(t, a, true, nil)
	if v := viewOf(a, true); v.State != processIdle || detour() != nil {
		t.Errorf("no sites: %+v", v)
	}
	processSet(t, a, true, []string{"example.com"})
	p := detour()
	if p == nil || p.Addr == "" || p.BackPort == 0 || p.Pass == "" || p.Pass == p.BackPass || len(p.Sites) != 1 {
		t.Fatalf("detour %+v", p)
	}
	if v := viewOf(a, true); v.State != processNoCert {
		t.Errorf("without a certificate: %+v", v)
	}
	if v := viewOf(a, false); v.State != processWaiting {
		t.Errorf("takeover off: %+v", v)
	}

	if err := a.installCert(); err != nil {
		t.Fatal(err)
	}
	v := viewOf(a, true)
	if v.State != processRuns || !v.Cert.Made || !v.Cert.Trusted || v.Cert.Fingerprint == "" || !strings.HasPrefix(v.Cert.Name, "Bowel HTTPS ") {
		t.Errorf("with it: %+v", v)
	}
	if !a.proc.setup.Decrypt {
		t.Error("HTTPS isn't read")
	}
	// The engine goes on where it was: the core's config still holds.
	if q := detour(); q.Addr != p.Addr || q.BackPort != p.BackPort || q.Pass != p.Pass {
		t.Errorf("moved from %+v to %+v", p, q)
	}
	if st, err := os.Stat(filepath.Join(a.dataDir, "process", "ca.pem")); err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("the key's file: %v %v", st, err)
	}

	// Taken out in the system's settings: seen at the next look.
	f.mu.Lock()
	clear(f.roots)
	f.mu.Unlock()
	a.trustMayHaveChanged()
	a.probeTrust()
	processWait(t, func() bool { return viewOf(a, true).State == processNoCert })
	if a.proc.setup.Decrypt {
		t.Error("HTTPS is still read")
	}

	if err := a.installCert(); err != nil {
		t.Fatal(err)
	}
	if err := a.removeCert(); err != nil {
		t.Fatal(err)
	}
	if v := viewOf(a, true); v.Cert.Made || v.State != processNoCert || a.proc.setup.Decrypt {
		t.Errorf("removed: %+v", v)
	}
	for _, on := range f.roots {
		if on {
			t.Error("the system trusts it still")
		}
	}
	if exists(filepath.Join(a.dataDir, "process", "ca.pem")) {
		t.Error("its key is still there")
	}

	processSet(t, a, false, []string{"example.com"})
	a.settleProcessing()
	if a.proc.host.Running() || detour() != nil {
		t.Error("off, and it runs")
	}
}

func processWait(t *testing.T, ok func() bool) {
	t.Helper()
	for range 200 {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("it didn't come")
}

// A user who says no to the system's question has changed nothing, and an
// error of the system's is said.
func TestCertificateRefused(t *testing.T) {
	a, f := processApp(t)
	f.err = trust.ErrCanceled
	if err := a.installCert(); err != nil {
		t.Errorf("canceled: %v", err)
	}
	if v := viewOf(a, true); !v.Cert.Made || v.Cert.Trusted {
		t.Errorf("%+v", v)
	}
	f.err = errors.New("no")
	if err := a.installCert(); err == nil {
		t.Error("a failure isn't said")
	}
	f.err = trust.ErrCanceled
	if err := a.removeCert(); err != nil || !viewOf(a, true).Cert.Made {
		t.Errorf("canceled the removal: %v, %+v", err, viewOf(a, true))
	}
}

// The core's config is made again only for what is in it: the rules are the
// engine's, and nothing is while it is off.
func TestProcessingNeedsTheCore(t *testing.T) {
	base := settings.Defaults.Clone()
	with := func(fn func(*settings.Settings)) settings.Settings { s := base.Clone(); fn(&s); return s }
	rule := []process.Rule{{ID: "a", URL: "example.com/*", Do: process.DoBlock}}
	on := func(s *settings.Settings) { s.ProcessingOn, s.Processing.Sites = true, []string{"example.com"} }
	for _, c := range []struct {
		name      string
		old, next settings.Settings
		same      bool
	}{
		{"sites while off", base, with(func(s *settings.Settings) { s.Processing.Sites = []string{"example.com"} }), true},
		{"on without sites", base, with(func(s *settings.Settings) { s.ProcessingOn = true }), true},
		{"on", base, with(on), false},
		{"a rule", with(on), with(func(s *settings.Settings) { on(s); s.Processing.Rules = rule }), true},
		{"another site", with(on), with(func(s *settings.Settings) { on(s); s.Processing.Sites = append(s.Processing.Sites, "example.org") }), false},
		{"off", with(on), with(func(s *settings.Settings) { s.Processing.Sites = []string{"example.com"} }), false},
	} {
		if got := appOnly(c.old, c.next); got != c.same {
			t.Errorf("%s: appOnly %v, want %v", c.name, got, c.same)
		}
	}
}

// The whole of it, with a real core: a site's request goes through, a rule
// changes it, it is listed, the connection shows once, and a rule changed
// takes at once, with no other config.
func TestProcessingThroughTheCore(t *testing.T) {
	if os.Getenv("MOHO_CORE") == "" {
		t.Skip("MOHO_CORE names no core")
	}
	a, _ := processApp(t)
	hold := make(chan struct{})
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			<-hold
		}
		fmt.Fprintf(w, "hello from the site, %s", r.Header.Get("X-By"))
	}))
	defer site.Close()
	_, port, _ := strings.Cut(strings.TrimPrefix(site.URL, "http://"), ":")
	processSet(t, a, true, []string{"localhost"}, process.Rule{ID: "a", Name: "by", URL: "localhost:" + port + "/*", Do: process.DoReqHeader, Header: "X-By", Value: "Bowel"})
	if err := a.applyConfig(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.core.Close)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c, err := a.core.Client()
	if err != nil {
		t.Fatal(err)
	}
	go a.mon.Run(ctx, c)

	proxy, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", a.settings.Get().MixedPort))
	client := &http.Client{Transport: &http.Transport{Proxy: func(*http.Request) (*url.URL, error) { return proxy, nil }}, Timeout: 15 * time.Second}
	get := func() string {
		t.Helper()
		r, err := client.Get("http://localhost:" + port + "/a?b=1")
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return string(b)
	}
	if got := get(); got != "hello from the site, Bowel" {
		t.Fatalf("got %q", got)
	}
	p, err := a.processedPage(0, 10)
	if err != nil || len(p.List) != 1 || p.List[0].URL != "http://localhost:"+port+"/a?b=1" || p.List[0].Status != 200 || len(p.List[0].Rules) != 1 {
		t.Fatalf("%+v %v", p, err)
	}
	d, err := a.processed(p.List[0].ID)
	if err != nil || string(d.Resp) != "hello from the site, Bowel" {
		t.Errorf("%+v %v", d, err)
	}
	slow := make(chan struct{})
	go func() {
		defer close(slow)
		if r, err := client.Get("http://localhost:" + port + "/slow"); err == nil {
			r.Body.Close()
		}
	}()
	var conns []Conn
	processWait(t, func() bool { a.mon.Wake(); conns = a.connections(); return len(conns) > 0 })
	close(hold)
	<-slow
	if len(conns) != 1 || conns[0].Host != "localhost" || conns[0].Rule != "Processed" {
		t.Errorf("connections %+v", conns)
	}

	before, _ := os.ReadFile(a.core.ConfigPath())
	if err := a.updateSettings(func(s *settings.Settings) {
		s.Processing.Rules = []process.Rule{{ID: "b", URL: "localhost:" + port + "/*", Do: process.DoMock, Body: "no site needed"}}
	}); err != nil {
		t.Fatal(err)
	}
	if got := get(); got != "no site needed" {
		t.Errorf("the new rule: %q", got)
	}
	if after, _ := os.ReadFile(a.core.ConfigPath()); string(after) != string(before) {
		t.Error("the core got another config for a rule of the engine's")
	}
	if err := a.updateSettings(func(s *settings.Settings) { s.ProcessingOn = false }); err != nil {
		t.Fatal(err)
	}
	if got := get(); got != "hello from the site, " || a.proc.host.Running() {
		t.Errorf("off: %q, running %v", got, a.proc.host.Running())
	}
}

// ---- On an iPhone ----

// The tunnel's engine is another program's: the app leaves it the setup, on
// ports that stay from one run to the next, and reads what it recorded.
func TestProcessingInTheTunnel(t *testing.T) {
	phoneStore(t, ownedStore(managerProduct))
	a, _ := processApp(t)
	processWait(t, a.ownsManager)
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "hi") }))
	defer site.Close()
	processSet(t, a, true, []string{"example.com"}, process.Rule{ID: "a", URL: "example.com/*", Do: process.DoBlock})
	p := a.coreProcessing(a.settings.Get()) // before the VPN is on
	if p == nil || strings.HasSuffix(p.Addr, ":0") {
		t.Fatalf("%+v", p)
	}
	if page, err := a.processedPage(0, 10); err != nil || len(page.List) != 0 {
		t.Errorf("with the VPN off: %+v %v", page, err)
	}
	tunnel := process.NewHost(a.core.Dir)
	defer tunnel.Close()
	if err := tunnel.Load(); err != nil || !tunnel.Running() {
		t.Fatal(err)
	}
	if err := tunnel.Serve(); err != nil {
		t.Fatal(err)
	}
	if _, err := a.processedPage(0, 10); err != nil {
		t.Error(err)
	}
	b, err := newApp()
	if err != nil {
		t.Fatal(err)
	}
	processWait(t, b.ownsManager)
	if q := b.coreProcessing(b.settings.Get()); q == nil || q.Addr != p.Addr || q.Pass != p.Pass || q.BackPort != p.BackPort {
		t.Errorf("the next run has %+v, not %+v", q, p)
	}
	if _, err := b.settings.Update(func(s *settings.Settings) { s.ProcessingOn = false }); err != nil {
		t.Fatal(err)
	}
	b.settleProcessing()
	if tunnel.Running() {
		t.Error("off, and the tunnel's engine runs")
	}
}

// The way back in stays open in the tunnel, behind its logins.
func TestTunnelKeepsTheWayBack(t *testing.T) {
	raw, err := core.BuildConfig(core.Input{
		Routes: routes.Template(), Mode: "rule", MixedPort: 7890, ProbePort: 40001, Tun: true,
		Finish:  func(cfg map[string]any) error { return tunnelConfig(cfg, droidLock{Pass: "p"}) },
		Process: &core.Processing{Addr: "127.0.0.1:40002", Pass: "a", BackPort: 40003, BackPass: "b", Sites: []string{"example.com"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	l := listenerNamed(cfg, core.ProcessedListener)
	if l == nil || !hasUsers(l["users"]) || l["listen"] != "127.0.0.1" {
		t.Errorf("listener %v", l)
	}
}
