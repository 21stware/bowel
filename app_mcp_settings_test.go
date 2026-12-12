package main

import (
	"context"
	"encoding/json"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/oboo/moho/internal/mcp"
	"github.com/oboo/moho/internal/settings"
)

// Made up: no account has these.
const (
	fakeNodeKey  = "tskey-auth-made-up-for-the-test"
	fakeNodeKey2 = "tskey-auth-another-made-up-one"
)

// nodeApp is mcpApp with a node set up, and the details its approvals show.
func nodeApp(t *testing.T) (a *App, details *[]string) {
	t.Helper()
	a, _, _ = mcpApp(t)
	details = new([]string)
	askAgent = func(_ context.Context, _, _, detail string) (bool, bool, error) {
		*details = append(*details, detail)
		return true, false, nil
	}
	if _, err := a.settings.Update(func(s *settings.Settings) {
		s.Tailnet = settings.Tailnet{On: true, Hostname: "box", AuthKey: fakeNodeKey}
	}); err != nil {
		t.Fatal(err)
	}
	return a, details
}

// Each server reads the settings alike: what is secret in a group of them
// says that it is set, and the rest of the group as it is.
func TestSettingsReadNested(t *testing.T) {
	a, _ := nodeApp(t)
	for name, srv := range map[string]*mcp.Server{"mcp": a.mcpServer(), "http": a.mcpHTTPServer(), "cli": a.cliServer()} {
		out, err := callTool(t, srv, &mcp.Session{}, "get_settings", nil)
		if err != nil {
			t.Fatal(name, err)
		}
		if b, _ := json.Marshal(out); strings.Contains(string(b), fakeNodeKey) {
			t.Errorf("%s: the stored value is shown", name)
		}
		node := out["settings"].(map[string]any)["tailnet"].(map[string]any)
		if node["authKey"] != "••••" || node["hostname"] != "box" {
			t.Errorf("%s: tailnet = %v", name, node)
		}
	}
	if _, err := a.settings.Update(func(s *settings.Settings) { s.Tailnet.AuthKey = "" }); err != nil {
		t.Fatal(err)
	}
	out, _ := callTool(t, a.mcpServer(), &mcp.Session{}, "get_settings", nil)
	if v, ok := out["settings"].(map[string]any)["tailnet"].(map[string]any)["authKey"]; ok {
		t.Errorf("not set, yet shown as %v", v)
	}
}

// The developer networks' view has the node among its exits.
func TestDevNetworkReadNested(t *testing.T) {
	a, _ := nodeApp(t)
	onTailnet(t)
	out, err := callTool(t, a.mcpServer(), &mcp.Session{}, "get_dev_network", nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(out)
	if strings.Contains(string(b), fakeNodeKey) {
		t.Error("the stored value is shown")
	}
	if !strings.Contains(string(b), `"hostname":"box"`) {
		t.Errorf("the node is gone from the exits: %v", out["outbounds"])
	}
	// What the core is given still has it.
	o := overlayOf(a.settings.Get(), a.devEnv())
	if n := tailnetOverlayOf(t, o); n == nil || n.AuthKey != fakeNodeKey {
		t.Errorf("the core's node: %+v", n)
	}
}

// A change is approved and reported without its value, is not lost for
// looking the same as before, and leaves alone what it doesn't name.
func TestSettingsUpdateNested(t *testing.T) {
	a, details := nodeApp(t)
	srv := a.mcpServer()
	update := func(node string) (map[string]any, error) {
		return callTool(t, srv, &mcp.Session{}, "update_settings",
			map[string]any{"changes": map[string]json.RawMessage{"tailnet": json.RawMessage(node)}})
	}

	out, err := update(`{"hostname":"box2"}`)
	if err != nil {
		t.Fatal(err)
	}
	if got := a.settings.Get().Tailnet; got.Hostname != "box2" || got.AuthKey != fakeNodeKey {
		t.Errorf("after a change of the name alone: name %q, key kept %v", got.Hostname, got.AuthKey == fakeNodeKey)
	}
	said, _ := json.Marshal(out)

	out, err = update(`{"authKey":"` + fakeNodeKey2 + `"}`)
	if err != nil {
		t.Fatal(err)
	}
	if a.settings.Get().Tailnet.AuthKey != fakeNodeKey2 {
		t.Errorf("the new value was not saved: %v", out)
	}
	more, _ := json.Marshal(out)
	all := string(said) + string(more) + strings.Join(*details, "\n")
	if strings.Contains(all, fakeNodeKey) || strings.Contains(all, fakeNodeKey2) {
		t.Error("a value is shown in an approval or an answer")
	}
	if len(*details) != 2 || !strings.Contains((*details)[1], "tailnet.authKey") {
		t.Errorf("the approval doesn't say what changes: %q", *details)
	}

	// Written back as it was read, also as a client that escapes it sends it.
	// A server of one's own takes a key of any form, so nothing else refuses it.
	if _, err := update(`{"controlUrl":"https://hs.example.com"}`); err != nil {
		t.Fatal(err)
	}
	for _, hidden := range []string{"••••", strings.Repeat(`\u2022`, 4)} {
		if _, err := update(`{"hostname":"box3","authKey":"` + hidden + `"}`); err == nil {
			t.Errorf("%s was taken for a value", hidden)
		}
		if _, err := callTool(t, srv, &mcp.Session{}, "update_settings",
			map[string]any{"changes": map[string]json.RawMessage{"extSecret": json.RawMessage(`"` + hidden + `"`)}}); err == nil {
			t.Errorf("extSecret: %s was taken for a value", hidden)
		}
	}
	if got := a.settings.Get(); got.Tailnet.AuthKey != fakeNodeKey2 || got.Tailnet.Hostname != "box2" || got.ExtSecret != "" {
		t.Error("a refused change was kept")
	}
}

// A setting named as a secret is in secretKeys, however deep it is: one
// added later fails here until it is.
func TestSecretKeysAreAll(t *testing.T) {
	secret := regexp.MustCompile(`(?i)secret|passw|token|authkey|apikey|privatekey|authentication|credential`)
	known := map[string]bool{}
	for _, k := range secretKeys {
		known[k] = true
	}
	found := 0
	var walk func(rt reflect.Type, at string)
	walk = func(rt reflect.Type, at string) {
		for rt.Kind() == reflect.Pointer || rt.Kind() == reflect.Slice || rt.Kind() == reflect.Map {
			rt = rt.Elem()
		}
		if rt.Kind() != reflect.Struct {
			return
		}
		for i := range rt.NumField() {
			f := rt.Field(i)
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			if name == "-" || !f.IsExported() {
				continue
			}
			path := at
			if !f.Anonymous || name != "" {
				if name == "" {
					name = f.Name
				}
				path = strings.TrimPrefix(at+"."+name, ".")
				if secret.MatchString(name) {
					found++
					if !known[path] {
						t.Errorf("%s is not in secretKeys", path)
					}
				}
			}
			walk(f.Type, path)
		}
	}
	walk(reflect.TypeFor[settings.Settings](), "")
	if found != len(secretKeys) {
		t.Errorf("found %d secrets in the settings, secretKeys has %d", found, len(secretKeys))
	}
}

// A switch inside a group waits for the user as any other setting does.
func TestSettingsUpdateNestedAsks(t *testing.T) {
	a, asks, answer := mcpApp(t)
	on := true
	if _, err := a.settings.Update(func(s *settings.Settings) { s.Tailnet.AutoLogin = &on }); err != nil {
		t.Fatal(err)
	}
	srv := a.mcpServer()
	off := map[string]any{"changes": map[string]any{"tailnet": map[string]any{"autoLogin": false}}}

	if _, err := callTool(t, srv, &mcp.Session{}, "update_settings", off); err == nil || *asks != 1 || !a.settings.Get().Tailnet.AutoLogins() {
		t.Errorf("refused: %v, asks %d, on %v", err, *asks, a.settings.Get().Tailnet.AutoLogins())
	}
	setPolicy(t, a, "deny")
	if _, err := callTool(t, srv, &mcp.Session{}, "update_settings", off); err == nil || *asks != 1 || !a.settings.Get().Tailnet.AutoLogins() {
		t.Errorf("deny: %v, asks %d, on %v", err, *asks, a.settings.Get().Tailnet.AutoLogins())
	}
	if !exists(bundledCore()) {
		t.Skip("no core; run scripts/fetch-core.sh")
	}
	setPolicy(t, a, "ask")
	*answer = [2]bool{true, false}
	if _, err := callTool(t, srv, &mcp.Session{}, "update_settings", off); err != nil || *asks != 2 || a.settings.Get().Tailnet.AutoLogins() {
		t.Errorf("allowed: %v, asks %d, on %v", err, *asks, a.settings.Get().Tailnet.AutoLogins())
	}
}
