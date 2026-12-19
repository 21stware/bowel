package routes

import (
	"strings"
	"testing"
)

// TestParsePorts: ports as people write them become the value the core's
// list takes; what every site uses is refused.
func TestParsePorts(t *testing.T) {
	for in, want := range map[string]string{
		"22":                 "22",
		" 6881-6889 ":        "6881-6889",
		"3478/5349":          "3478/5349",
		"8000,8080, 8443":    "8000/8080/8443",
		"udp 3478-3481":      "udp:3478-3481",
		"UDP:3478":           "udp:3478",
		"tcp/22":             "tcp:22",
		"51820/udp":          "udp:51820",
		"27000-27050 udp":    "udp:27000-27050",
		"DST-PORT,22,DIRECT": "22",
		"AND,((NETWORK,UDP),(DST-PORT,3478-3481)),Proxy": "udp:3478-3481",
		"AND,((NETWORK,TCP),(DST-PORT,22))":              "tcp:22",
	} {
		r, err := ParseRule(KindPort, in, "x")
		if err != nil || r.Kind != KindPort || r.Value != want {
			t.Errorf("%q: %+v, %v; want %s", in, r, err, want)
		}
		if g, err := ParseRule("", in, "x"); err != nil || g != r {
			t.Errorf("%q guessed as %+v, %v", in, g, err)
		}
		if err := r.Valid(); err != nil {
			t.Errorf("%q: saved rule not valid: %v", in, err)
		}
	}
	for _, in := range []string{"0", "65536", "9-3", "ssh", "udp", "1-2/3a", "443", "80", "tcp 8000-8100/443", "udp 443", "53", "1-65535", "DST-PORT,443,DIRECT",
		strings.Repeat("1/", 29) + "1"} {
		if r, err := ParseRule(KindPort, in, "x"); err == nil {
			t.Errorf("%q taken as %+v", in, r)
		}
	}
	// Words and names are not guessed as ports.
	for _, in := range []string{"example.com", "10.0.0.0/8", "openai"} {
		if r, _ := ParseRule("", in, "x"); r.Kind == KindPort {
			t.Errorf("%q guessed as ports", in)
		}
	}
	if _, err := ParseRule("", "443", "x"); err == nil || !strings.Contains(err.Error(), "443") {
		t.Errorf("a guessed 443 isn't refused for what it is: %v", err)
	}
}

// TestPortMihomo: a rule for ports is written as the core reads it, read
// back the same, and found by what the core reports of a connection.
func TestPortMihomo(t *testing.T) {
	cases := []struct {
		value, text, typ, payload string
	}{
		{"22", "DST-PORT,22", "DstPort", "22"},
		{"6881-6889/51413", "DST-PORT,6881-6889/51413", "DstPort", "6881-6889/51413"},
		{"udp:3478-3481", "AND,((NETWORK,UDP),(DST-PORT,3478-3481))", "AND", "((Network,udp) && (DstPort,3478-3481))"},
		{"tcp:22", "AND,((NETWORK,TCP),(DST-PORT,22))", "AND", "((Network,tcp) && (DstPort,22))"},
	}
	for _, c := range cases {
		r := UserRule{Kind: KindPort, Value: c.value}
		if got := r.Mihomo(); got != c.text {
			t.Errorf("%s: written %s", c.value, got)
		}
		if back := ruleOf(c.text); back.Kind != KindPort || back.Value != c.value {
			t.Errorf("%s: read back as %+v", c.text, back)
		}
		if !r.Matched(c.typ, c.payload) {
			t.Errorf("%s: not matched by %s %s", c.value, c.typ, c.payload)
		}
		if r.Matched("DstPort", "23") || r.Matched("DomainSuffix", c.value) {
			t.Errorf("%s: matched by another rule", c.value)
		}
	}
}

// TestParseConn: an address to test, with a port after it or not.
func TestParseConn(t *testing.T) {
	for in, want := range map[string]Conn{
		"api.anthropic.com":          {Host: "api.anthropic.com"},
		"github.com:22":              {Host: "github.com", Port: 22},
		"https://Example.com:8443/x": {Host: "example.com", Port: 8443},
		"[2001:db8::1]:443":          {Host: "2001:db8::1", Port: 443},
		"2001:db8::1":                {Host: "2001:db8::1"},
		"1.1.1.1":                    {Host: "1.1.1.1"},
		":6881":                      {Port: 6881},
		"udp stun.example.net:3478":  {Host: "stun.example.net", Port: 3478, UDP: true},
	} {
		got, err := ParseConn(in)
		if err != nil || got != want {
			t.Errorf("%q: %+v, %v; want %+v", in, got, err, want)
		}
	}
	for _, in := range []string{"example.com:0", "example.com:70000", "nonsense"} {
		if c, err := ParseConn(in); err == nil {
			t.Errorf("%q taken as %+v", in, c)
		}
	}
}

// TestExplainPorts: a rule for ports takes a connection to its ports,
// whatever the host, and only of its network; with no port it takes none.
func TestExplainPorts(t *testing.T) {
	user := []UserRule{
		{Kind: KindPort, Value: "tcp:22", Route: "direct"},
		{Kind: KindPort, Value: "udp:3478-3481", Route: "media"},
	}
	all := Build(Plan{}, user)
	// An earlier GeoSite can take a name, but not a bare port.
	if r, _, _, _, sure := ExplainConn(Conn{Port: 22}, user, all, nil); r != "direct" || !sure {
		t.Errorf("port alone: %s %v", r, sure)
	}
	if r, rule, _, mine, sure := ExplainConn(Conn{Host: "git.example.org", Port: 22}, user, all, nil); r != "direct" || rule != "AND,((NETWORK,TCP),(DST-PORT,22))" || !mine || sure {
		t.Errorf("ssh: %s %s %v %v", r, rule, mine, sure)
	}
	if r, _, _, _, _ := ExplainConn(Conn{Port: 22, UDP: true}, user, all, nil); r == "direct" {
		t.Error("UDP 22 went by the TCP rule")
	}
	if r, _, _, _, _ := ExplainConn(Conn{Port: 3479, UDP: true}, user, all, nil); r != "media" {
		t.Errorf("UDP 3479 went to %q", r)
	}
	if r, _, _, _, _ := ExplainConn(Conn{Host: "1.1.1.1", Port: 3479}, user, all, nil); r == "media" {
		t.Error("TCP 3479 went by the UDP rule")
	}
	if r, _, _, _ := Explain("git.example.org", user, all); r == "direct" {
		t.Error("a connection with no port went by a rule for ports")
	}
}
