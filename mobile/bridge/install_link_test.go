package bridge

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"testing"
)

// Pasting or scanning a client's install link adds the subscription in it.
func TestAddProviderInstallLinks(t *testing.T) {
	_, base := serve(t, nodesYAML)
	sub := base + "/s?token=x"
	q := url.QueryEscape(sub)
	for name, in := range map[string]string{
		"clash":      "clash://install-config?url=" + q + "&name=x",
		"clashx":     "clashx://install-config?url=" + q,
		"clash-meta": "clash-meta://install-config?url=" + q,
		"mihomo":     "mihomo://install-config?url=" + q,
		"stash":      "stash://install-config?url=" + q,
		"clashmi":    "clashmi://install-config?url=" + q,
		"flclash":    "flclash://install-config?url=" + q,
		"sub":        "sub://" + base64.StdEncoding.EncodeToString([]byte(sub)) + "#name",
	} {
		x := testBridge(t)
		if err := x.addProvider(context.Background(), in); err != nil {
			t.Errorf("%s: addProvider(%q): %v", name, in, err)
			continue
		}
		found := false
		for _, p := range x.store.List() {
			if p.Source == sub {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: no subscription from %s in %+v", name, sub, x.store.List())
		}
	}
}

// parseLink reads a bowel:// link before anything is started, and the url
// it gives adds like a pasted subscription.
func TestCallParseLink(t *testing.T) {
	sub := "https://sub.example.com/s?token=x&flag=meta"
	in, _ := json.Marshal(map[string]string{"input": "bowel://add-provider?url=" + url.QueryEscape(sub)})
	out, err := Call("parseLink", string(in))
	if err != nil {
		t.Fatal(err)
	}
	var d linkData
	if err := json.Unmarshal([]byte(out), &d); err != nil || d.Error != "" || d.URL != sub || d.Host != "sub.example.com" {
		t.Fatalf("parseLink = %s, %v", out, err)
	}
	for _, bad := range []string{"bowel://add-provider?url=http%3A%2F%2Fa.example%2Fs", "bowel://add-pack?url=" + url.QueryEscape(sub), "nonsense"} {
		in, _ := json.Marshal(map[string]string{"input": bad})
		out, err := Call("parseLink", string(in))
		if err != nil {
			t.Fatal(err)
		}
		var d linkData
		if err := json.Unmarshal([]byte(out), &d); err != nil || d.Error == "" || d.URL != "" {
			t.Errorf("parseLink(%q) = %s; should be refused", bad, out)
		}
	}
}
