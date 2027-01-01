package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/mcp"
	"github.com/oboo/moho/process"
)

// seen is a process.Control with one request, whose secrets are all "hush".
type seen struct{}

func (seen) exchange() process.Exchange {
	return process.Exchange{
		ID: 7, Done: true, Method: "POST", URL: "https://api.example.com/login?token=hush", Status: 200,
		ReqHeader: http.Header{"Cookie": {"session=hush"}}, RespHeader: http.Header{"Set-Cookie": {"session=hush"}},
	}
}
func (s seen) Page(int64, int) (process.Page, error) {
	return process.Page{Gen: 1, Total: 1, List: []process.Exchange{s.exchange()}}, nil
}
func (s seen) Exchange(id int64) (process.Detail, error) {
	if id != 7 {
		return process.Detail{}, process.ErrGone
	}
	return process.Detail{Exchange: s.exchange(), Req: []byte("password=hush"), ReqWhole: true, Resp: []byte("ok"), RespWhole: true}, nil
}
func (seen) Clear() error { return nil }

// An agent changes request handling as it changes any setting: the user is
// asked, and a rule that can't work is refused before that.
func TestMCPSetProcessing(t *testing.T) {
	useTrust(t)
	a, asks, answer := mcpApp(t)
	t.Cleanup(a.quitProcessing)
	i18n.Set("en")
	srv, s := a.mcpServer(), &mcp.Session{}

	rule := map[string]any{"url": "https://api.example.com/*", "do": "respHeader", "header": "X-A", "value": "1"}
	if _, err := callTool(t, srv, s, "set_processing", map[string]any{"sites": []string{"https://Example.com/x", "example.com"}, "rules": []any{rule, rule}}); err == nil || *asks != 1 {
		t.Fatalf("refused by the user: %v, asked %d times", err, *asks)
	}
	if st := a.settings.Get(); len(st.Processing.Sites) != 0 {
		t.Fatalf("refused, the sites are %v", st.Processing.Sites)
	}
	answer[0] = true
	out, err := callTool(t, srv, s, "set_processing", map[string]any{"sites": []string{"https://Example.com/x", "example.com"}, "rules": []any{rule, rule}})
	if err != nil {
		t.Fatal(err)
	}
	st := a.settings.Get()
	if p := st.Processing; len(p.Sites) != 1 || p.Sites[0] != "example.com" || len(p.Rules) != 2 || p.Rules[0].ID == "" || p.Rules[0].ID == p.Rules[1].ID {
		t.Errorf("saved %+v", p)
	}
	if out["enabled"] != false || out["state"] != processOff || out["changed"] != true {
		t.Errorf("answered %v", out)
	}
	before := *asks
	if _, err := callTool(t, srv, s, "set_processing", map[string]any{"rules": []any{map[string]any{"url": "https://a.test/*", "do": "map"}}}); err == nil || *asks != before {
		t.Errorf("a rule without an address to go to: %v, asked %d times", err, *asks-before)
	}
	if got := a.settings.Get().Processing; len(got.Rules) != 2 {
		t.Errorf("the rules are %+v", got.Rules)
	}
}

// What was decrypted reaches an agent only once the user agreed: the list
// has no secret in it, and a request, whole, asks.
func TestMCPRequestsAskFirst(t *testing.T) {
	useTrust(t)
	a, asks, answer := mcpApp(t)
	t.Cleanup(a.quitProcessing)
	i18n.Set("en")
	a.proc.ctl = seen{}
	srv, s := a.mcpServer(), &mcp.Session{}

	out, err := callTool(t, srv, s, "list_requests", map[string]any{"filter": "LOGIN post"})
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := json.Marshal(out); *asks != 0 || out["total"] != 1.0 || strings.Contains(string(b), "hush") || !strings.Contains(string(b), "https://api.example.com/login?…") {
		t.Errorf("the list, asked %d times: %s", *asks, b)
	}
	if out, _ := callTool(t, srv, s, "list_requests", map[string]any{"filter": "nowhere"}); out["total"] != 0.0 {
		t.Errorf("nothing matches: %v", out)
	}
	if out, err := callTool(t, srv, s, "get_request", map[string]any{"id": 7}); err == nil || *asks != 1 {
		t.Errorf("not agreed to: %v, %v, asked %d times", out, err, *asks)
	}
	answer[0] = true
	out, err = callTool(t, srv, s, "get_request", map[string]any{"id": 7})
	if err != nil || *asks != 2 || out["reqBody"] != "password=••••" || out["respBody"] != "ok" || out["masked"] != true {
		t.Errorf("agreed to: %v, %v, asked %d times", out, err, *asks)
	}
	if _, err := callTool(t, srv, s, "get_request", map[string]any{"id": 8}); err == nil || *asks != 2 {
		t.Errorf("one that is gone: %v, asked %d times", err, *asks)
	}

	if b, _ := json.Marshal(out); strings.Contains(string(b), "hush") {
		t.Errorf("a secret is left: %s", b)
	}

	// The secrets too: asked about each time, also once the user said not to
	// ask again.
	s.Set("allowed", true)
	if _, err := callTool(t, srv, s, "get_request", map[string]any{"id": 7}); err != nil || *asks != 2 {
		t.Errorf("not to be asked again: %v, asked %d times", err, *asks)
	}
	for i := range 2 {
		out, err := callTool(t, srv, s, "get_request", map[string]any{"id": 7, "secrets": true})
		if err != nil || *asks != 3+i || out["reqBody"] != "password=hush" || out["masked"] != nil {
			t.Errorf("with its secrets: %v, %v, asked %d times", out, err, *asks)
		}
	}
	answer[0] = false
	if out, err := callTool(t, srv, s, "get_request", map[string]any{"id": 7, "secrets": true}); err == nil || *asks != 5 {
		t.Errorf("its secrets, not agreed to: %v, asked %d times", out, *asks)
	}
	*asks = 2

	// The user's own command isn't asked, and sees the address whole.
	user := &mcp.Session{}
	user.Set("local", true)
	answer[0] = false
	if out, err := callTool(t, srv, user, "list_requests", nil); err != nil || !strings.Contains(out["requests"].([]any)[0].(map[string]any)["url"].(string), "token=hush") {
		t.Errorf("the user's list: %v, %v", out, err)
	}
	if out, err := callTool(t, srv, user, "get_request", map[string]any{"id": 7}); err != nil || *asks != 2 || out["reqBody"] != "password=hush" {
		t.Errorf("the user's own: %v, asked %d times", err, *asks)
	}
}
