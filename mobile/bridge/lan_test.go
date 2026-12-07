package bridge

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/oboo/moho/internal/settings"
	"gopkg.in/yaml.v3"
)

// Sharing opens the core's mixed port to the LAN behind a password made for
// it, to private networks only; off, the phone has no such port at all.
func TestLanShare(t *testing.T) {
	was := canLan
	canLan = true
	defer func() { canLan = was }()
	x := testBridge(t)
	ctx := context.Background()

	if cfg := config(t, x); cfg["mixed-port"] != nil || cfg["allow-lan"] == true {
		t.Fatalf("off, yet mixed-port %v allow-lan %v", cfg["mixed-port"], cfg["allow-lan"])
	}

	if err := x.setLan(ctx, true); err != nil {
		t.Fatal(err)
	}
	s := x.set.Get()
	if len(s.Authentication) != 1 || !strings.HasPrefix(s.Authentication[0], lanUser+":") || len(s.Authentication[0]) != len(lanUser)+11 {
		t.Fatalf("login = %q", s.Authentication)
	}
	if !slices.Equal(s.LanAllowedIPs, lanPrivate) {
		t.Fatalf("allowed = %v", s.LanAllowedIPs)
	}
	cfg := config(t, x)
	if cfg["mixed-port"] != s.MixedPort || cfg["allow-lan"] != true {
		t.Fatalf("on, yet mixed-port %v allow-lan %v", cfg["mixed-port"], cfg["allow-lan"])
	}
	auth, _ := json.Marshal(cfg["authentication"])
	ips, _ := json.Marshal(cfg["lan-allowed-ips"])
	if !strings.Contains(string(auth), s.Authentication[0]) || string(ips) != mustJSON(lanPrivate) || cfg["skip-auth-prefixes"] != nil {
		t.Fatalf("authentication %s, allowed %s, skip-auth %v", auth, ips, cfg["skip-auth-prefixes"])
	}
	// The core's own listeners keep their own password, not the LAN's.
	for _, l := range cfg["listeners"].([]any) {
		users, _ := json.Marshal(l.(map[string]any)["users"])
		if strings.Contains(string(users), s.Authentication[0][len(lanUser)+1:]) {
			t.Fatalf("a listener took the LAN's password: %v", l)
		}
	}

	// Again: the login and the networks the user set stay.
	old := s.Authentication[0]
	if err := x.setLan(ctx, false); err != nil {
		t.Fatal(err)
	}
	if err := x.setSettings(ctx, json.RawMessage(`{"lanAllowedIps":["192.168.43.0/24"]}`)); err != nil {
		t.Fatal(err)
	}
	if err := x.setLan(ctx, true); err != nil {
		t.Fatal(err)
	}
	if s := x.set.Get(); s.Authentication[0] != old || !slices.Equal(s.LanAllowedIPs, []string{"192.168.43.0/24"}) {
		t.Fatalf("turned on again: %v %v", s.Authentication, s.LanAllowedIPs)
	}
	if err := x.renewLan(ctx); err != nil {
		t.Fatal(err)
	}
	if now := x.set.Get().Authentication[0]; now == old || !strings.HasPrefix(now, lanUser+":") {
		t.Fatalf("renewed: %q (was %q)", now, old)
	}

	for _, p := range []int{80, probePort, selfPort, 70000} {
		if err := x.setSettings(ctx, json.RawMessage(`{"mixedPort":`+itoa(p)+`}`)); err == nil {
			t.Errorf("port %d taken", p)
		}
	}
	if err := x.setSettings(ctx, json.RawMessage(`{"mixedPort":7890}`)); err != nil || x.set.Get().MixedPort != 7890 {
		t.Errorf("port 7890: %v", err)
	}
}

// Where sharing isn't offered (iOS), turning it on does nothing.
func TestLanShareElsewhere(t *testing.T) {
	was := canLan
	canLan = false
	defer func() { canLan = was }()
	x := testBridge(t)
	if err := x.setLan(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if s := x.set.Get(); s.AllowLan {
		t.Fatal("turned on")
	}
	if cfg := config(t, x); cfg["mixed-port"] != nil {
		t.Fatalf("mixed-port %v", cfg["mixed-port"])
	}
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

// Custom user name and password update the first Authentication entry in one
// step, keep other accounts untouched, and keep LAN auth mandatory and private.
func TestLanCustomLogin(t *testing.T) {
	was := canLan
	canLan = true
	defer func() { canLan = was }()
	x := testBridge(t)
	ctx := context.Background()

	if err := x.setLan(ctx, true); err != nil {
		t.Fatal(err)
	}
	if _, err := x.set.Update(func(s *settings.Settings) {
		s.Authentication = append(s.Authentication, "guest:guestpw")
	}); err != nil {
		t.Fatal(err)
	}

	// Single save updates both fields; colon and space are valid in password.
	if err := x.setLanLogin(ctx, "alice", "my:pass 123"); err != nil {
		t.Fatal(err)
	}
	if got := x.set.Get().Authentication; !slices.Equal(got, []string{"alice:my:pass 123", "guest:guestpw"}) {
		t.Fatalf("auth = %q", got)
	}
	cfg := config(t, x)
	auth, _ := json.Marshal(cfg["authentication"])
	if !strings.Contains(string(auth), `"alice:my:pass 123"`) || !strings.Contains(string(auth), `"guest:guestpw"`) ||
		mustJSON(cfg["lan-allowed-ips"]) != mustJSON(lanPrivate) || cfg["skip-auth-prefixes"] != nil {
		t.Fatalf("config auth=%s ips=%v skip-auth=%v", auth, cfg["lan-allowed-ips"], cfg["skip-auth-prefixes"])
	}

	// Same user name with a new password is allowed; Call dispatches setLanLogin and trims user name.
	if err := x.setLanLogin(ctx, "alice", "nextpass"); err != nil {
		t.Fatal(err)
	}
	bMu.Lock()
	prevB := b
	b = x
	bMu.Unlock()
	defer func() {
		bMu.Lock()
		b = prevB
		bMu.Unlock()
	}()
	if out, err := Call("setLanLogin", `{"user":" work ","password":"pass2"}`); out != "null" || err != nil {
		t.Fatalf("Call setLanLogin: %q %v", out, err)
	}
	if got := x.set.Get().Authentication; !slices.Equal(got, []string{"work:pass2", "guest:guestpw"}) {
		t.Fatalf("after Call: %q", got)
	}

	// Random renewal updates only the current login and keeps other accounts intact.
	if err := x.renewLan(ctx); err != nil {
		t.Fatal(err)
	}
	if got := x.set.Get().Authentication; len(got) != 2 || got[1] != "guest:guestpw" || got[0] == "work:pass2" || !strings.HasPrefix(got[0], "work:") || len(got[0]) != len("work:")+10 {
		t.Fatalf("renewed = %q", got)
	}
}

// Invalid credentials and duplicate user names are refused without mutating
// settings or leaking the password in errors.
func TestLanLoginValidation(t *testing.T) {
	was := canLan
	canLan = true
	defer func() { canLan = was }()
	x := testBridge(t)
	ctx := context.Background()

	initial := []string{"bowel:keepme", "other:secret2"}
	if _, err := x.set.Update(func(s *settings.Settings) {
		s.AllowLan = true
		s.Authentication = slices.Clone(initial)
		s.LanAllowedIPs = slices.Clone(lanPrivate)
	}); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name       string
		user, pass string
	}{
		{"empty user", "", "SecretLeak99"},
		{"blank user", "   ", "SecretLeak99"},
		{"empty pass", "alice", ""},
		{"blank pass", "alice", "   "},
		{"colon in user", "a:b", "SecretLeak99"},
		{"user newline", "alice\n", "SecretLeak99"},
		{"user control", "alice\x00", "SecretLeak99"},
		{"pass newline", "alice", "Secret\nLeak99"},
		{"pass control", "alice", "Secret\tLeak99"},
		{"duplicate user", "other", "SecretLeak99"},
		{"duplicate trimmed", " other ", "SecretLeak99"},
	}
	for _, tc := range cases {
		err := x.setLanLogin(ctx, tc.user, tc.pass)
		if err == nil {
			t.Errorf("%s: accepted", tc.name)
			continue
		}
		if p := strings.TrimSpace(tc.pass); p != "" && strings.Contains(err.Error(), p) {
			t.Errorf("%s: error leaked password: %v", tc.name, err)
		}
		if got := x.set.Get().Authentication; !slices.Equal(got, initial) {
			t.Fatalf("%s: auth mutated to %q", tc.name, got)
		}
	}
}

// Updating credentials and renewing the password reload the running core, and
// a refused reload rolls back both settings and config.yaml with a fixed error.
func TestLanLoginReloadAndRollback(t *testing.T) {
	was := canLan
	canLan = true
	defer func() { canLan = was }()
	x := testBridge(t)
	ctx := context.Background()
	c := withCore(t, x)

	if _, err := x.set.Update(func(s *settings.Settings) {
		s.AllowLan = true
		s.Authentication = []string{"bowel:initpass", "other:keeppw"}
		s.LanAllowedIPs = slices.Clone(lanPrivate)
	}); err != nil {
		t.Fatal(err)
	}
	if err := x.writeConfig(); err != nil {
		t.Fatal(err)
	}

	configAuth := func() []string {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(x.dir, "config.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		var cfg struct {
			Authentication []string `yaml:"authentication"`
		}
		if err := yaml.Unmarshal(raw, &cfg); err != nil {
			t.Fatal(err)
		}
		return cfg.Authentication
	}
	resetAsked := func() {
		c.mu.Lock()
		c.asked = nil
		c.mu.Unlock()
	}

	// Custom login hot-reloads the core and preserves other accounts.
	if err := x.setLanLogin(ctx, "custom", "NewPass99"); err != nil {
		t.Fatal(err)
	}
	if !c.saw("PUT /configs") || !slices.Equal(configAuth(), []string{"custom:NewPass99", "other:keeppw"}) {
		t.Fatalf("after setLanLogin: asked=%v auth=%q", c.asked, configAuth())
	}

	// Random renew hot-reloads the core and preserves other accounts.
	resetAsked()
	if err := x.renewLan(ctx); err != nil {
		t.Fatal(err)
	}
	afterRenew := slices.Clone(x.set.Get().Authentication)
	if !c.saw("PUT /configs") || !slices.Equal(configAuth(), afterRenew) || afterRenew[1] != "other:keeppw" {
		t.Fatalf("after renewLan: asked=%v auth=%q", c.asked, configAuth())
	}

	// Refused reload rolls back settings and config.yaml and returns a fixed error.
	c.mu.Lock()
	c.refuse = "PUT /configs"
	c.mu.Unlock()
	for name, op := range map[string]func() error{
		"setLanLogin": func() error { return x.setLanLogin(ctx, "boom", "LeakPass42") },
		"renewLan":    func() error { return x.renewLan(ctx) },
	} {
		err := op()
		if err == nil {
			t.Fatalf("%s: succeeded despite refused reload", name)
		}
		if strings.Contains(err.Error(), "refused") || strings.Contains(err.Error(), "LeakPass42") {
			t.Fatalf("%s: returned raw/leaking error: %v", name, err)
		}
		if got := x.set.Get().Authentication; !slices.Equal(got, afterRenew) {
			t.Fatalf("%s: settings not rolled back: %q, want %q", name, got, afterRenew)
		}
		if disk := configAuth(); !slices.Equal(disk, afterRenew) {
			t.Fatalf("%s: config.yaml not rolled back: %q, want %q", name, disk, afterRenew)
		}
	}
}
