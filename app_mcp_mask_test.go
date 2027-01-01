package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/oboo/moho/process"
)

func TestSecretName(t *testing.T) {
	for _, n := range []string{"password", "user[password]", "access_token", "accessToken", "X-Api-Key", "APIKey", "apikey", "client_secret", "sessionid", "PHPSESSID", "X-Amz-Signature", "X-CSRF-Token", "auth", "privateKey"} {
		if secretName(n) != nameSecret {
			t.Errorf("%s is a secret's", n)
		}
	}
	for _, n := range []string{"", "user", "author", "key", "token_type", "token_count", "expires_in", "Sec-WebSocket-Key", "Content-Type", "keyboard", "passenger", "monkey", "design"} {
		if secretName(n) != nameOpen {
			t.Errorf("%s is not a secret's", n)
		}
	}
	for _, n := range []string{"max_tokens", "input_tokens", "tokens"} {
		if secretName(n) != nameTokens {
			t.Errorf("%s counts, or is a list of secrets", n)
		}
	}
}

func TestMaskText(t *testing.T) {
	key := "sk-" + strings.Repeat("a1B2", 8)
	jwt := "eyJ" + "hbGciOi.eyJzdWIi.c2lnbmF0"
	pem := "-----BEGIN " + "PRIVATE KEY-----\nMIIE\n"
	for _, tc := range []struct{ in, want string }{
		{"", ""},
		{"https://a.test/x?q=1&token=hush&code=hush#f", "https://a.test/x?q=1&token=••••&code=••••"},
		{"https://me:hush@a.test/", "https://••••@a.test/"},
		{"https://a.test/?user%5Bpassword%5D=hush", "https://a.test/?user%5Bpassword%5D=••••"},
		{"user=me&password=hush", "user=me&password=••••"},
		{`{"user":"me", "password" : "hu\"sh", "n":1}`, `{"user":"me", "password" : "••••", "n":1}`},
		{`{"a":{"b":[{"apiKey":"hush"}]},"code":404}`, `{"a":{"b":[{"apiKey":"••••"}]},"code":404}`},
		{`{"pin":1234,"ok":true,"token":null,"secret":""}`, `{"pin":"••••","ok":true,"token":null,"secret":""}`},
		{`{"session":{"id":"hush","ttl":60},"n":"x"}`, `{"session":{"id":"••••","ttl":60},"n":"x"}`},
		{`{"tokens":["hush","hu]sh"],"n":"x"}`, `{"tokens":["••••","••••"],"n":"x"}`},
		{`{"max_tokens":100,"usage":{"input_tokens":7},"token_type":"bearer"}`, `{"max_tokens":100,"usage":{"input_tokens":7},"token_type":"bearer"}`},
		{"max_tokens=100", "max_tokens=100"},
		{`{"body":"{\"password\":\"hush\",\"a\":\"<b>\"}"}`, `{"body":"{\"password\":\"••••\",\"a\":\"<b>\"}"}`},
		{`{"body":"{\"password\":\"hush`, `{"body":"{"password":"••••"`},
		{`{"n":1,"password":"hus`, `{"n":1,"password":"••••"`}, // cut
		{`{"n":1,"password":`, `{"n":1,"password":`},
		{`{"credentials":{"a":"hush`, `{"credentials":{"a":"••••"`},
		{"event: x\ndata: {\"token\":\"hush\"}\n\ndata: {\"text\":\"hi\"}\n\n", "event: x\ndata: {\"token\":\"••••\"}\n\ndata: {\"text\":\"hi\"}\n\n"},
		{"Authorization: Bearer abcdef123456", "Authorization: Bearer ••••"},
		{"Basic information and bearer authentication", "Basic information and bearer authentication"},
		{"it is " + key + ".", "it is ••••."},
		{`{"text":"` + jwt + `"}`, `{"text":"••••"}`},
		{pem + "-----END " + "PRIVATE KEY-----\nx", "••••\nx"},
		{pem, "••••"}, // cut
		{"--b\r\nContent-Disposition: form-data; name=\"password\"\r\n\r\nhush\r\n--b--", "--b\r\nContent-Disposition: form-data; name=\"password\"\r\n\r\n••••\r\n--b--"},
		{`<a class="session" href="/x?page=2">`, `<a class="session" href="/x?page=2">`},
		{"\xff\x00plain\xfe", "\xff\x00plain\xfe"},
	} {
		got := maskText(tc.in)
		if got != tc.want {
			t.Errorf("%q\n got %q\nwant %q", tc.in, got, tc.want)
		}
		if again := maskText(got); again != got {
			t.Errorf("a second time %q became %q", got, again)
		}
		if json.Valid([]byte(tc.in)) && !json.Valid([]byte(got)) {
			t.Errorf("%q is no JSON any more", got)
		}
	}
}

func TestMaskHeader(t *testing.T) {
	h := http.Header{
		"Authorization": {"Bearer hush", "hush"}, "Cookie": {"a=hush; b=hu=sh; c="}, "Set-Cookie": {"a=hush; Path=/; HttpOnly"},
		"X-Api-Key": {"hush"}, "Referer": {"https://a.test/?token=hush"}, "Accept": {"*/*"},
	}
	got := maskHeader(h)
	for k, want := range map[string]string{
		"Authorization": "Bearer ••••|••••", "Cookie": "a=••••; b=••••; c=", "Set-Cookie": "a=••••; Path=/; HttpOnly",
		"X-Api-Key": "••••", "Referer": "https://a.test/?token=••••", "Accept": "*/*",
	} {
		if s := strings.Join(got[k], "|"); s != want {
			t.Errorf("%s: %q, want %q", k, s, want)
		}
	}
	if h.Get("X-Api-Key") != "hush" {
		t.Error("the kept request itself was changed")
	}
}

// Nothing to hide leaves a request as it was, which masked goes by.
func TestMaskDetailLeavesPlain(t *testing.T) {
	d := process.Detail{Exchange: process.Exchange{URL: "https://a.test/?q=1", ReqHeader: http.Header{"Accept": {"*/*"}}}, Resp: []byte(`{"a":1}`)}
	was := d
	maskDetail(&d)
	a, _ := json.Marshal(was)
	b, _ := json.Marshal(d)
	if string(a) != string(b) || d.Req != nil {
		t.Errorf("%s became %s", a, b)
	}
}

// The time it takes grows with the length alone, whatever a site sends.
func TestMaskTextIsQuick(t *testing.T) {
	const size = 1 << 20
	for _, unit := range []string{`"`, `{"a":`, `{"token":[`, `"a":"\"`, `\"`, "a=", "name=\"", "eyJaaaaaaa.", "-----BEGIN PRIVATE KEY-----", `{"token":"x"},`, "x"} {
		began := time.Now()
		maskText(strings.Repeat(unit, size/len(unit)))
		if took := time.Since(began); took > 5*time.Second {
			t.Errorf("%q over and over took %v", unit, took)
		} else {
			t.Logf("%q: %v", unit, took)
		}
	}
}
