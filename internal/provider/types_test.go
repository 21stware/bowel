package provider

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

// A protocol taken out of use (#717) stays out through updates, with the
// nodes an update brings, and leaves a node of the same name alone when
// another protocol has it too.
func TestHiddenKindsOutliveUpdates(t *testing.T) {
	body := "proxies:\n  - {name: a, type: ss, server: a.example, port: 1}\n  - {name: h1, type: http, server: h.example, port: 1}\n  - {name: both, type: HTTP, server: b.example, port: 1}\n  - {name: both, type: vless, server: b.example, port: 1}\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(body)) }))
	defer srv.Close()
	dir := t.TempDir()
	s, _ := Open(dir)
	p, err := s.Add(context.Background(), srv.Client(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.HiddenByKind(p.ID); got != nil {
		t.Fatalf("nothing is out of use: %v", got)
	}
	if p, err = s.HideKind(p.ID, "http", true); err != nil || !slices.Equal(p.HiddenTypes, []string{"http"}) {
		t.Fatalf("hide: %+v %v", p, err)
	}
	if got := s.Names(p.ID); slices.Contains(got, "h1") || !slices.Contains(got, "a") || !slices.Contains(got, "both") {
		t.Errorf("names = %q", got)
	}
	if got := s.HiddenByKind(p.ID); !slices.Equal(got, []KindNode{{"h1", "http"}}) {
		t.Errorf("out of use = %v", got)
	}

	body = "proxies:\n  - {name: a, type: ss, server: a.example, port: 1}\n  - {name: h2, type: http, server: h.example, port: 1}\n"
	if _, err := s.Update(context.Background(), srv.Client(), p.ID); err != nil {
		t.Fatal(err)
	}
	for _, s := range []*Store{s, reopen(t, dir)} { // after a restart too
		if got := s.Names(p.ID); !slices.Equal(got, []string{"a"}) {
			t.Errorf("after the update: names = %q", got)
		}
		if got := s.HiddenByKind(p.ID); !slices.Equal(got, []KindNode{{"h2", "http"}}) {
			t.Errorf("after the update: out of use = %v", got)
		}
		if got := s.Servers(p.ID); len(got) != 1 {
			t.Errorf("after the update: servers = %v", got)
		}
	}

	// One removed by its own name stays removed once the protocol is back.
	if _, err := s.Hide(p.ID, "h2", true); err != nil {
		t.Fatal(err)
	}
	if got := s.Out(p.ID); !slices.Equal(got, []string{"h2"}) {
		t.Errorf("a node out twice = %q", got)
	}
	if got := s.HiddenByName(p.ID); !slices.Equal(got, []KindNode{{"h2", "http"}}) {
		t.Errorf("removed by name = %v", got)
	}
	if p, _ = s.HideKind(p.ID, "http", false); p.HiddenTypes != nil {
		t.Errorf("restored: %v", p.HiddenTypes)
	}
	if got := s.Out(p.ID); !slices.Equal(got, []string{"h2"}) {
		t.Errorf("out after the protocol is back = %q", got)
	}
	if _, err := s.HideKind(p.ID, "nope", true); err == nil {
		t.Error("a protocol there is none of")
	}
}

func reopen(t *testing.T, dir string) *Store {
	t.Helper()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// The kinds of links are the core's: two schemes of one protocol are one.
func TestLinkKinds(t *testing.T) {
	links := "hy2://p@h.example:443#hy\nhysteria2://p@h.example:443#hy-long\nhttps://u:p@h.example:443#web\nsocks://h.example:1080#sock\ntrojan://p@h.example:443#tr\n"
	want := []KindNode{{"hy", "hysteria2"}, {"hy-long", "hysteria2"}, {"web", "http"}, {"sock", "socks5"}, {"tr", "trojan"}}
	for name, data := range map[string]string{"plain": links, "Base64": base64.StdEncoding.EncodeToString([]byte(links))} {
		if got := contentKinds([]byte(data)); !slices.Equal(got, want) {
			t.Errorf("%s: %v", name, got)
		}
	}
	for kind, word := range kindWords {
		if KindOf(word) != kind || KindWord(kind) != word {
			t.Errorf("%s and %s do not go back and forth", kind, word)
		}
	}
	if KindOf("Selector") != "" {
		t.Error("a group is no protocol")
	}
}
