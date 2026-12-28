package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/mcp"
	"github.com/oboo/moho/internal/settings"
)

// A subscription's URL holds its token: neither the dialog that asks the
// user, nor the error an agent gets, nor the list of agents' changes has
// it whole.
func TestProviderAddKeepsTheTokenOut(t *testing.T) {
	a, _, _ := mcpApp(t)
	// Closed: the download fails with an error that quotes the URL.
	sub := httptest.NewServer(http.NotFoundHandler())
	sub.Close()
	const secret = "s3cr3t-t0ken-abcdef"
	src := sub.URL + "/api/v1/client/" + secret + "?token=" + secret

	var details []string
	saved := askAgent
	askAgent = func(_ context.Context, _, _, detail string) (bool, bool, error) {
		details = append(details, detail)
		return true, false, nil
	}
	t.Cleanup(func() { askAgent = saved })

	_, err := callTool(t, a.mcpServer(), &mcp.Session{}, "provider_add", map[string]any{"source": src})
	if err == nil {
		t.Fatal("a subscription nobody answers for was added")
	}
	if strings.Contains(err.Error(), secret) {
		t.Errorf("the error has the token: %v", err)
	}
	if len(details) != 1 || strings.Contains(details[0], secret) || !strings.Contains(details[0], strings.TrimPrefix(sub.URL, "http://")) {
		t.Errorf("the dialog said %q", details)
	}
	for _, ch := range agentChanges() {
		if strings.Contains(ch.Error, secret) {
			t.Errorf("the list of changes has the token: %q", ch.Error)
		}
	}
	if len(agentChanges()) != 1 || agentChanges()[0].Outcome != "failed" {
		t.Errorf("changes: %+v", agentChanges())
	}
}

// Over HTTP the agent is on another machine: this one's files are not its
// to read into a provider. On the socket they are the user's machine's.
func TestProviderAddFileNotOverHTTP(t *testing.T) {
	a, _, _ := mcpApp(t)
	setPolicy(t, a, "allow")
	remote := &mcp.Session{}
	remote.Set(remoteKey, true)
	if _, err := callTool(t, a.mcpServer(), remote, "provider_add", map[string]any{"file": "/etc/hosts"}); err == nil || !strings.Contains(err.Error(), "HTTP") {
		t.Fatalf("remote file: %v", err)
	}
	if len(agentChanges()) != 0 {
		t.Errorf("a refused file was noted as a change: %+v", agentChanges())
	}
}

// A link cut short on its way through the clipboard: the core reads no node
// from it, and it is refused, not added as a provider of none.
func TestProviderAddLinkWithoutNodes(t *testing.T) {
	if testing.Short() {
		t.Skip("starts the core")
	}
	a, _, _ := mcpApp(t)
	if !exists(bundledCore()) {
		t.Skip("no core; run scripts/fetch-core.sh")
	}
	port, err := core.FreePort()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.settings.Update(func(s *settings.Settings) { s.MixedPort, s.MCPPolicy = port, "allow" }); err != nil {
		t.Fatal(err)
	}
	a.copyGeo()
	if err := a.applyConfig(); err != nil {
		t.Fatalf("start: %v", err)
	}
	defer a.shutdown()
	add := func(src string) error {
		_, err := callTool(t, a.mcpServer(), &mcp.Session{}, "provider_add", map[string]any{"source": src})
		return err
	}
	for _, bad := range []string{"ss://garbage", "vmess://abc", "vless://@:0"} {
		if err := add(bad); err == nil {
			t.Errorf("%s was added", bad)
		}
	}
	if n := len(a.providers.List()); n != 0 {
		t.Errorf("%d providers are left of the refused links", n)
	}
	// One good link among bad ones is worth adding.
	for _, good := range []string{"trojan://pw@127.0.0.1:1#a", "ss://garbage\ntrojan://pw@127.0.0.1:1#b"} {
		if err := add(good); err != nil {
			t.Errorf("%q: %v", good, err)
		}
	}
	if n := len(a.providers.List()); n != 2 {
		t.Errorf("%d providers, want 2", n)
	}
}
