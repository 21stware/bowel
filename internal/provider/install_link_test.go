package provider

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

// installLinks is sub wrapped in each client's install link.
func installLinks(sub string) map[string]string {
	q := url.QueryEscape(sub)
	b64 := base64.StdEncoding.EncodeToString([]byte(sub))
	return map[string]string{
		"clash":         "clash://install-config?url=" + q + "&name=x",
		"clashx":        "clashx://install-config?url=" + q,
		"clash-meta":    "clash-meta://install-config?url=" + q,
		"mihomo":        "mihomo://install-config?url=" + q,
		"stash":         "stash://install-config?url=" + q,
		"clashmi":       "clashmi://install-config?url=" + q,
		"flclash":       "flclash://install-config?url=" + q,
		"upper":         "CLASH://install-config?url=" + q,
		"sub":           "sub://" + b64 + "#name",
		"sub raw":       "sub://" + base64.RawURLEncoding.EncodeToString([]byte(sub)),
		"sub slashes":   "sub:///" + b64,
		"spaces around": "  clash://install-config?url=" + q + "  \n",
	}
}

func TestDetectInstallLinks(t *testing.T) {
	for name, in := range installLinks("https://sub.example.com/s?token=x&flag=clash") {
		if got, err := Detect(in); err != nil || got != Subscription {
			t.Errorf("%s: Detect(%q) = %q, %v; want subscription", name, in, got, err)
		}
	}
	// An install link to something that isn't a subscription is still refused.
	for _, in := range []string{"clash://install-config?url=ftp%3A%2F%2Fx", "clash://install-config", "sub://bm90IGEgbGluaw"} {
		if _, err := Detect(in); err == nil {
			t.Errorf("Detect(%q) should fail", in)
		}
	}
}

func TestAddInstallLinks(t *testing.T) {
	body := "proxies:\n  - {name: a, type: direct}\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("token") != "x" {
			t.Errorf("fetched %s, not the subscription", r.URL)
		}
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	sub := srv.URL + "/s?token=x"
	for name, in := range installLinks(sub) {
		s, err := Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		p, err := s.Add(context.Background(), srv.Client(), in)
		if err != nil {
			t.Errorf("%s: Add(%q): %v", name, in, err)
			continue
		}
		// The subscription URL is kept, not the install link, so it updates
		// and shares as one.
		if p.Kind != Subscription || p.Source != sub {
			t.Errorf("%s: added %+v; want a subscription from %s", name, p, sub)
		}
		if got, _ := s.Share(p.ID); got != sub {
			t.Errorf("%s: Share = %q; want %q", name, got, sub)
		}
	}
}
