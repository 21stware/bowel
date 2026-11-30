package provider

import (
	"os"
	"slices"
	"testing"
)

// inlineOnly is a config shaped like the ones subscription converters
// write: no `proxies` of its own, its nodes in inline proxy-providers, one
// of which lists the traffic left as a node and leaves it out itself.
const inlineOnly = `
proxy-providers:
  main:
    type: inline
    exclude-filter: (?i)(剩余|Traffic|\d+(?:\.\d+)?\s*G\s*\|)
    payload:
      - {name: 31.17 G | 500.00 G, type: anytls, server: info.example, port: 1, password: x}
      - {name: HK 01, type: anytls, server: hk.example, port: 4849, password: x, udp: true}
      - {name: JP 01, type: anytls, server: jp.example, port: 4849, password: x}
  main-top:
    type: inline
    filter: ^(?:US|JP)
    payload:
      - {name: US 01, type: vless, server: us.example, port: 443, uuid: x}
      - {name: JP 01, type: vless, server: other.example, port: 443, uuid: x}
      - {name: SG 01, type: vless, server: sg.example, port: 443, uuid: x}
  remote:
    type: http
    url: https://example.com/sub
proxy-groups:
  - {name: All, type: select, use: [main, main-top, remote]}
rules:
  - MATCH,All
`

// TestInlineProxyProviders: a config's inline proxy-providers give its
// nodes as the core would keep them, so bowel's own routing can use them;
// downloaded ones still don't.
func TestInlineProxyProviders(t *testing.T) {
	want := []string{"HK 01", "JP 01", "US 01"}
	if got := parseNames([]byte(inlineOnly)); !slices.Equal(got, want) {
		t.Errorf("names %q, want %q", got, want)
	}
	servers := parseServers([]byte(inlineOnly))
	if len(servers) != 3 || servers["HK 01"] != "hk.example" || servers["JP 01"] != "jp.example" || servers["US 01"] != "us.example" {
		t.Errorf("servers %v", servers)
	}
	if n := parseNodes([]byte(inlineOnly)); n["HK 01"].Type != "anytls" || !n["HK 01"].UDP || n["JP 01"].UDP || n["US 01"].Type != "vless" {
		t.Errorf("nodes %v", n)
	}
	if own, remote, ok := configNodes([]byte(inlineOnly)); !ok || own != 0 || remote != 3 {
		t.Errorf("configNodes = %d, %d, %v", own, remote, ok)
	}

	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	write := func(id, data string) {
		if err := os.WriteFile(s.Path(id), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("inl", inlineOnly)
	write("own", "proxies:\n  - {name: a, type: ss, server: a.example, port: 1, cipher: aes-128-gcm, password: x}\n")
	write("mixed", "proxies:\n  - {name: a, type: ss, server: a.example, port: 1, cipher: aes-128-gcm, password: x}\nproxy-providers:\n  p: {type: inline, payload: [{name: b, type: ss, server: b.example, port: 1, cipher: aes-128-gcm, password: x}]}\n")
	write("links", "trojan://pw@203.0.113.11:443#hk\n")

	var names []string
	for _, p := range s.Payload("inl") {
		names = append(names, str(p["name"]))
	}
	if !slices.Equal(names, want) {
		t.Errorf("payload %q, want %q", names, want)
	}
	if s.OwnNodes("inl") {
		t.Error("a file without proxies was taken for a node file")
	}
	if got := s.Payload("mixed"); len(got) != 2 || str(got[0]["name"]) != "a" || str(got[1]["name"]) != "b" {
		t.Errorf("mixed payload %v", got)
	}
	for _, id := range []string{"own", "links", "missing"} {
		if s.Payload(id) != nil {
			t.Errorf("%s has a payload; its file is the core's to read", id)
		}
	}
}
