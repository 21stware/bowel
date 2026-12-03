package bridge

import (
	"context"
	"encoding/base64"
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
