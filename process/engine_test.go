// Copyright (c) 2026 Willingforce LLC
// SPDX-License-Identifier: GPL-3.0-only OR PolyForm-Noncommercial-1.0.0

package process

import (
	"bufio"
	"compress/gzip"
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeCore stands for mihomo's listener: it connects every name to the one
// server a test has, and remembers which way out each was asked for.
type fakeCore struct {
	ln   net.Listener
	to   string
	mu   sync.Mutex
	seen []string // "user addr"
}

func newCore(t *testing.T, to string) *fakeCore {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	f := &fakeCore{ln: ln, to: to}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				user, addr, err := acceptSocks(c, "back")
				if err != nil {
					return
				}
				f.mu.Lock()
				f.seen = append(f.seen, user+" "+addr)
				f.mu.Unlock()
				up, err := net.Dial("tcp", f.to)
				if err != nil {
					return
				}
				defer up.Close()
				go func() { _, _ = io.Copy(up, c); closeWrite(up) }()
				_, _ = io.Copy(c, up)
			}()
		}
	}()
	return f
}

func (f *fakeCore) asked() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.seen...)
}

type rig struct {
	*testing.T
	e    *Engine
	core *fakeCore
	ca   *CA
}

// newRig runs an engine between a client and srv.
func newRig(t *testing.T, srv *httptest.Server, rules ...Rule) *rig {
	t.Helper()
	ca, err := NewCA("Bowel test")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rules {
		if err := r.Check(); err != nil {
			t.Fatalf("%+v: %v", r, err)
		}
	}
	core := newCore(t, srv.Listener.Addr().String())
	e := New(Config{Listen: "127.0.0.1:0", Pass: "in", Back: core.ln.Addr().String(), BackPass: "back", Rules: rules}, ca)
	e.Roots = x509.NewCertPool()
	if srv.Certificate() != nil {
		e.Roots.AddCert(srv.Certificate())
	}
	if err := e.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Close)
	return &rig{t, e, core, ca}
}

// client is an app that trusts Bowel's certificate and whose connections
// the core gives to user's way out.
func (r *rig) client(user string, h2 bool) *http.Client {
	roots := x509.NewCertPool()
	roots.AddCert(r.ca.Cert)
	t := &http.Transport{
		DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
			return dialSocks(ctx, r.e.Addr().String(), user, "in", addr)
		},
		TLSClientConfig:   &tls.Config{RootCAs: roots},
		ForceAttemptHTTP2: h2,
	}
	r.Cleanup(t.CloseIdleConnections)
	return &http.Client{Transport: t, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func (r *rig) get(c *http.Client, url string) (*http.Response, string) {
	r.Helper()
	resp, err := c.Get(url)
	if err != nil {
		r.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		r.Fatal(err)
	}
	return resp, string(b)
}

// last is the newest exchange once it is over.
func (r *rig) last() Detail {
	r.Helper()
	for range 200 {
		p, _ := r.e.Page(0, 1)
		if len(p.List) == 1 && p.List[0].Done {
			d, err := r.e.Exchange(p.List[0].ID)
			if err != nil {
				r.Fatal(err)
			}
			return d
		}
		time.Sleep(10 * time.Millisecond)
	}
	r.Fatal("the exchange never ended")
	return Detail{}
}

// site is a test server; example.com is what its certificate says.
func site(t *testing.T, h2 bool, fn http.HandlerFunc) *httptest.Server {
	t.Helper()
	s := httptest.NewUnstartedServer(fn)
	s.EnableHTTP2 = h2
	s.StartTLS()
	t.Cleanup(s.Close)
	return s
}

func TestDecryptsAndRecords(t *testing.T) {
	for _, h2 := range []bool{false, true} {
		t.Run(fmt.Sprintf("h2=%v", h2), func(t *testing.T) {
			srv := site(t, h2, func(w http.ResponseWriter, r *http.Request) {
				b, _ := io.ReadAll(r.Body)
				w.Header().Set("Alt-Svc", `h3=":443"`)
				w.Header().Set("X-Proto", r.Proto)
				w.WriteHeader(http.StatusCreated)
				fmt.Fprintf(w, "%s %s?%s %s %s", r.Method, r.URL.Path, r.URL.RawQuery, r.Host, b)
			})
			r := newRig(t, srv)
			resp, err := r.client("exit-1", h2).Post("https://example.com/a%2Fb?q=1;2", "text/plain", strings.NewReader("hello"))
			if err != nil {
				t.Fatal(err)
			}
			b, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if got, want := string(b), "POST /a/b?q=1;2 example.com hello"; got != want || resp.StatusCode != 201 {
				t.Errorf("answer %d %q, want 201 %q", resp.StatusCode, got, want)
			}
			if resp.Header.Get("Alt-Svc") != "" {
				t.Error("the site offered QUIC, and the app was told")
			}
			want := "HTTP/1.1"
			if h2 {
				want = "HTTP/2.0"
			}
			if resp.Proto != want || resp.Header.Get("X-Proto") != want {
				t.Errorf("the app spoke %s, the site %s; want %s", resp.Proto, resp.Header.Get("X-Proto"), want)
			}
			x := r.last()
			if x.URL != "https://example.com/a%2Fb?q=1;2" || x.Method != "POST" || x.Status != 201 || string(x.Req) != "hello" || string(x.Resp) != string(b) || !x.ReqWhole || !x.RespWhole {
				t.Errorf("recorded %+v", x)
			}
			if got := r.core.asked(); len(got) != 1 || got[0] != "exit-1 example.com:443" {
				t.Errorf("the core was asked for %q", got)
			}
		})
	}
}

func TestPlainHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "hi "+r.Host) }))
	t.Cleanup(srv.Close)
	r := newRig(t, srv)
	if _, b := r.get(r.client("exit-1", false), "http://example.com/x"); b != "hi example.com" {
		t.Errorf("got %q", b)
	}
	if x := r.last(); x.URL != "http://example.com/x" || string(x.Resp) != "hi example.com" {
		t.Errorf("recorded %+v", x)
	}
}

func TestRules(t *testing.T) {
	srv := site(t, true, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "text/plain")
		w.Header().Set("Server", "real")
		w.Header().Set("Etag", `"1"`)
		body := fmt.Sprintf("%s%s key=%s ua=%s inm=%s body=%s", r.Host, r.URL, r.Header.Get("X-Key"), r.Header.Get("User-Agent"), r.Header.Get("If-None-Match"), b)
		if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			w.Header().Set("Content-Encoding", "gzip")
			z := gzip.NewWriter(w)
			io.WriteString(z, body)
			z.Close()
			return
		}
		io.WriteString(w, body)
	})
	r := newRig(t, srv,
		Rule{Name: "key", URL: "https://example.com/v1/*", Do: DoReqHeader, Header: "X-Key", Value: "secret"},
		Rule{Name: "no agent", URL: "example.com/v1/*", Do: DoReqHeader, Header: "User-Agent"},
		Rule{Name: "server", URL: "https://example.com/v1/*", Do: DoRespHeader, Header: "Server", Value: "bowel"},
		Rule{Name: "ask", URL: "https://example.com/v1/*", Methods: []string{"post"}, Do: DoReqBody, Find: "old", Replace: "new"},
		Rule{Name: "answer", URL: "https://example.com/v1/*", Do: DoRespBody, Find: `key=(\w+)`, Replace: "key=<$1>", Regexp: true},
		Rule{Name: "off", Off: true, URL: "*", Do: DoBlock},
		Rule{Name: "moved", URL: "https://example.com/old/*", Do: DoMap, To: "https://www.example.com/v2/$1"},
		Rule{Name: "redirect", URL: `/^https:\/\/example\.com\/go\/(\d+)$/`, Do: DoRedirect, To: "https://example.org/$1", Status: 307},
		Rule{Name: "mock", URL: "https://example.com/mock", Do: DoMock, Status: 418, Type: "application/json", Body: `{"a":1}`},
		Rule{Name: "ads", URL: "https://example.com/ads*", Do: DoBlock},
	)
	c := r.client("exit-1", true)

	req, _ := http.NewRequest("POST", "https://example.com/v1/x?a=1", strings.NewReader("an old thing"))
	req.Header.Set("If-None-Match", `"1"`)
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if want := "example.com/v1/x?a=1 key=<secret> ua= inm= body=an new thing"; string(b) != want {
		t.Errorf("got  %q\nwant %q", b, want)
	}
	if resp.Header.Get("Server") != "bowel" || resp.Header.Get("Etag") != "" {
		t.Errorf("headers %v", resp.Header)
	}
	x := r.last()
	if got := strings.Join(x.Rules, ","); got != "key,no agent,server,ask,answer" {
		t.Errorf("rules that ran: %s", got)
	}
	if x.ReqHeader.Get("X-Key") != "secret" || string(x.Req) != "an new thing" || string(x.Resp) != string(b) || x.Skipped {
		t.Errorf("recorded %+v, %q %q", x.Exchange, x.Req, x.Resp)
	}

	// Without a rule for its body an answer stays packed, and is shown unpacked.
	if _, b := r.get(c, "https://example.com/plain"); !strings.HasPrefix(b, "example.com/plain key= ua=Go") {
		t.Errorf("got %q", b)
	}
	if x := r.last(); x.RespHeader.Get("Content-Encoding") != "gzip" || !strings.HasPrefix(string(x.Resp), "example.com/plain") || !x.RespWhole {
		t.Errorf("recorded %q whole=%v", x.Resp, x.RespWhole)
	}

	if _, b := r.get(c, "https://example.com/old/thing?z=2"); !strings.HasPrefix(b, "www.example.com/v2/thing?z=2 ") {
		t.Errorf("mapped: %q", b)
	}
	if x := r.last(); x.Sent != "https://www.example.com/v2/thing?z=2" || x.URL != "https://example.com/old/thing?z=2" {
		t.Errorf("recorded %q → %q", x.URL, x.Sent)
	}
	if got := r.core.asked(); got[len(got)-1] != "free www.example.com:443" {
		t.Errorf("a mapped request left by %q", got[len(got)-1])
	}

	before := len(r.core.asked())
	if resp, _ := r.get(c, "https://example.com/go/12"); resp.StatusCode != 307 || resp.Header.Get("Location") != "https://example.org/12" {
		t.Errorf("redirect: %d %v", resp.StatusCode, resp.Header)
	}
	if resp, b := r.get(c, "https://example.com/mock"); resp.StatusCode != 418 || b != `{"a":1}` {
		t.Errorf("mock: %d %q", resp.StatusCode, b)
	}
	if resp, _ := r.get(c, "https://example.com/ads/1.js"); resp.StatusCode != 403 {
		t.Errorf("block: %d", resp.StatusCode)
	}
	if x := r.last(); !x.Local || x.Rules[0] != "ads" {
		t.Errorf("recorded %+v", x.Exchange)
	}
	if n := len(r.core.asked()); n != before {
		t.Errorf("%d connections were made for answers given here", n-before)
	}
}

// A request a rule sends elsewhere must not get around the exit lock of the
// address the app asked for.
func TestMapKeepsTheLock(t *testing.T) {
	srv := site(t, false, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, r.Host) })
	r := newRig(t, srv, Rule{URL: "https://example.com/*", Do: DoMap, To: "https://www.example.com/$1"})
	if _, b := r.get(r.client("lock-3", false), "https://example.com/x"); b != "www.example.com" {
		t.Errorf("got %q", b)
	}
	if got := r.core.asked(); len(got) != 1 || got[0] != "lock-3 www.example.com:443" {
		t.Errorf("the core was asked for %q", got)
	}
}

// What is known only as an address is still asked for as that address, with
// the site's own name in TLS.
func TestAddressWithName(t *testing.T) {
	srv := site(t, false, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, r.TLS.ServerName) })
	r := newRig(t, srv)
	c := r.client("exit-1", false)
	tr := c.Transport.(*http.Transport)
	tr.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return dialSocks(ctx, r.e.Addr().String(), "exit-1", "in", "192.0.2.7:443")
	}
	if _, b := r.get(c, "https://example.com/"); b != "example.com" {
		t.Errorf("the site was asked for %q", b)
	}
	if got := r.core.asked(); got[0] != "exit-1 192.0.2.7:443" {
		t.Errorf("the core was asked for %q", got)
	}
}

func TestAppRefusesTheCertificate(t *testing.T) {
	srv := site(t, false, func(w http.ResponseWriter, r *http.Request) {})
	r := newRig(t, srv)
	c := r.client("exit-1", false)
	c.Transport.(*http.Transport).TLSClientConfig.RootCAs = x509.NewCertPool()
	if _, err := c.Get("https://example.com/"); err == nil {
		t.Fatal("an app that doesn't trust the certificate got an answer")
	}
	if x := r.last(); x.Failed != FailCert || x.URL != "https://example.com" {
		t.Errorf("recorded %+v", x.Exchange)
	}
}

func TestSiteCertificateIsChecked(t *testing.T) {
	srv := site(t, false, func(w http.ResponseWriter, r *http.Request) { t.Error("a site with a bad certificate was asked") })
	r := newRig(t, srv)
	r.e.Roots = x509.NewCertPool()
	resp, _ := r.get(r.client("exit-1", false), "https://example.com/")
	if resp.StatusCode != 502 || resp.Header.Get("X-Bowel-Error") != FailSiteCert {
		t.Errorf("got %d %v", resp.StatusCode, resp.Header)
	}
	if x := r.last(); x.Failed != FailSiteCert {
		t.Errorf("recorded %+v", x.Exchange)
	}
}

// Without an authority, HTTPS goes through as it is: the app sees the site's
// own certificate.
func TestNoAuthorityPassesThrough(t *testing.T) {
	srv := site(t, true, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "own") })
	r := newRig(t, srv)
	r.e.SetCA(nil)
	c := r.client("exit-1", true)
	c.Transport.(*http.Transport).TLSClientConfig.RootCAs = r.e.Roots
	resp, b := r.get(c, "https://example.com/")
	if b != "own" || !resp.TLS.PeerCertificates[0].Equal(srv.Certificate()) {
		t.Errorf("got %q", b)
	}
	c.CloseIdleConnections()
	if x := r.last(); !x.Raw || x.URL != "https://example.com" || x.RespSize == 0 {
		t.Errorf("recorded %+v", x.Exchange)
	}
}

func TestOtherProtocolsPassThrough(t *testing.T) {
	// A server that speaks first, as SSH's and SMTP's do.
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		io.WriteString(c, "220 hello\r\n")
		line, _ := bufio.NewReader(c).ReadString('\n')
		io.WriteString(c, "you said "+line)
	}()
	srv := site(t, false, nil)
	r := newRig(t, srv)
	r.core.to = ln.Addr().String()
	c, err := dialSocks(t.Context(), r.e.Addr().String(), "exit-1", "in", "example.com:25")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	br := bufio.NewReader(c)
	if l, _ := br.ReadString('\n'); l != "220 hello\r\n" {
		t.Fatalf("got %q", l)
	}
	io.WriteString(c, "EHLO\n")
	if l, _ := br.ReadString('\n'); l != "you said EHLO\n" {
		t.Fatalf("got %q", l)
	}
}

func TestWebSocketPassesThrough(t *testing.T) {
	srv := site(t, true, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Upgrade") != "websocket" || r.ProtoMajor != 1 {
			http.Error(w, "not an upgrade", 400)
			return
		}
		c, rw, _ := http.NewResponseController(w).Hijack()
		defer c.Close()
		io.WriteString(rw, "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n")
		rw.Flush()
		line, _ := rw.ReadString('\n')
		io.WriteString(rw, "echo "+line)
		rw.Flush()
	})
	r := newRig(t, srv)
	raw, err := dialSocks(t.Context(), r.e.Addr().String(), "exit-1", "in", "example.com:443")
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(r.ca.Cert)
	c := tls.Client(raw, &tls.Config{RootCAs: roots, ServerName: "example.com", NextProtos: []string{"http/1.1"}})
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	io.WriteString(c, "GET /ws HTTP/1.1\r\nHost: example.com\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n")
	br := bufio.NewReader(c)
	resp, err := http.ReadResponse(br, nil)
	if err != nil || resp.StatusCode != 101 {
		t.Fatalf("%v %v", resp, err)
	}
	io.WriteString(c, "ping\n")
	if l, _ := br.ReadString('\n'); l != "echo ping\n" {
		t.Errorf("got %q", l)
	}
}

// An answer that goes on for ever arrives as it comes, rules or none.
func TestStreams(t *testing.T) {
	more := make(chan struct{})
	srv := site(t, true, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: 1\n")
		w.(http.Flusher).Flush()
		<-more
		io.WriteString(w, "data: 2\n")
	})
	r := newRig(t, srv, Rule{URL: "*", Do: DoRespBody, Find: "data", Replace: "x"})
	resp, err := r.client("exit-1", true).Get("https://example.com/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	br := bufio.NewReader(resp.Body)
	if l, err := br.ReadString('\n'); l != "data: 1\n" {
		t.Fatalf("got %q %v", l, err)
	}
	close(more)
	if l, _ := br.ReadString('\n'); l != "data: 2\n" {
		t.Fatalf("got %q", l)
	}
	if x := r.last(); !x.Skipped {
		t.Error("the record doesn't say the body was left as it was")
	}
}

func TestBigBodies(t *testing.T) {
	big := strings.Repeat("0123456789", 30_000)
	srv := site(t, true, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, big) })
	ca, _ := NewCA("t")
	core := newCore(t, srv.Listener.Addr().String())
	e := New(Config{Listen: "127.0.0.1:0", Pass: "in", Back: core.ln.Addr().String(), BackPass: "back",
		Rules:  []Rule{{URL: "*", Do: DoRespBody, Find: "0", Replace: "x"}},
		Limits: Limits{Exchanges: 3, Body: 1000, Total: 1500, Rewrite: 100_000}}, ca)
	e.Roots = x509.NewCertPool()
	e.Roots.AddCert(srv.Certificate())
	if err := e.Start(); err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	r := &rig{t, e, core, ca}
	c := r.client("exit-1", true)
	for range 5 {
		if _, b := r.get(c, "https://example.com/"); b != big {
			t.Fatalf("a body too big to change came out changed: %d bytes", len(b))
		}
	}
	x := r.last()
	if !x.Skipped || len(x.Resp) != 1000 || x.RespWhole || x.RespSize != int64(len(big)) {
		t.Errorf("kept %d of %d, whole=%v skipped=%v", len(x.Resp), x.RespSize, x.RespWhole, x.Skipped)
	}
	p, _ := e.Page(0, 10)
	if len(p.List) != 3 {
		t.Errorf("%d exchanges are kept, want 3", len(p.List))
	}
	if e.store.bytes > 1500 {
		t.Errorf("%d bytes of bodies are kept", e.store.bytes)
	}
	if q, _ := e.Page(p.Gen, 10); q.List != nil {
		t.Error("a page where nothing changed was sent again")
	}
}

func TestStrangersAreRefused(t *testing.T) {
	r := newRig(t, site(t, false, nil))
	if c, err := dialSocks(t.Context(), r.e.Addr().String(), "exit-1", "wrong", "example.com:443"); err == nil {
		c.Close()
		t.Error("a wrong password was let in")
	}
	if len(r.core.asked()) != 0 {
		t.Error("the core was asked for it")
	}
}

func TestCAIsKept(t *testing.T) {
	dir := t.TempDir()
	if _, err := LoadCA(dir); !os.IsNotExist(err) {
		t.Fatalf("no authority: %v", err)
	}
	ca, err := NewCA("Bowel (test)")
	if err != nil {
		t.Fatal(err)
	}
	if err := ca.Save(dir); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(dir + "/ca.pem"); st.Mode().Perm() != 0o600 {
		t.Errorf("the key can be read by others: %v", st.Mode())
	}
	back, err := LoadCA(dir)
	if err != nil || back.Fingerprint() != ca.Fingerprint() {
		t.Fatalf("%v", err)
	}
	if strings.Contains(string(back.PEM()), "PRIVATE") {
		t.Error("the certificate to hand out has the key in it")
	}
	l, err := back.Leaf("API.Example.com.")
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(ca.Cert)
	if _, err := l.Leaf.Verify(x509.VerifyOptions{DNSName: "api.example.com", Roots: roots}); err != nil {
		t.Error(err)
	}
	if d := l.Leaf.NotAfter.Sub(l.Leaf.NotBefore); d > 825*24*time.Hour {
		t.Errorf("lasts %v, which Apple's systems refuse", d)
	}
}

func TestRulePatterns(t *testing.T) {
	for _, c := range []struct {
		url, address string
		want         bool
	}{
		{"https://example.com/v1/*", "https://example.com/v1/a?b=c", true},
		{"https://example.com/v1/*", "http://example.com/v1/a", false},
		{"example.com/v1/*", "http://example.com/v1/a", true},
		{"https://EXAMPLE.com", "https://example.com/", true},
		{"https://example.com", "https://example.com/a", false},
		{"example.com", "https://example.com/", true},
		{"*.example.com/*", "https://api.example.com/x", true},
		{"https://example.com/a.b", "https://example.com/axb", false},
		{`/\/v\d+\//`, "https://example.com/v12/x", true},
		{"*", "https://anything/", true},
	} {
		r, err := compile(Rule{URL: c.url, Do: DoBlock})
		if err != nil {
			t.Errorf("%s: %v", c.url, err)
			continue
		}
		if got := r.matches("GET", c.address); got != c.want {
			t.Errorf("%s matches %s: %v", c.url, c.address, got)
		}
	}
	for _, r := range []Rule{
		{Do: DoBlock}, {URL: "/(/", Do: DoBlock}, {URL: "*", Do: "dance"}, {URL: "*", Do: DoMap, To: "example.com"},
		{URL: "*", Do: DoMap, To: "file:///etc/passwd"}, {URL: "*", Do: DoReqHeader, Header: "a b"}, {URL: "*", Do: DoReqHeader, Header: "A", Value: "x\r\nB: y"},
		{URL: "*", Do: DoRespBody}, {URL: "*", Do: DoMock, Status: 99}, {URL: "*", Do: DoRedirect, To: "https://a/", Status: 200}, {URL: "*", Do: DoBlock, Methods: []string{"GE T"}},
	} {
		if r.Check() == nil {
			t.Errorf("%+v was taken", r)
		}
	}
	if err := (Rule{URL: "*", Do: DoMap, To: "https://$1/x"}).Check(); err != nil {
		t.Error(err)
	}
	if _, err := url.Parse("x"); err != nil {
		t.Error(err)
	}
}
