package main

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/oboo/moho/internal/settings"
)

func noRedirect() *http.Client {
	return &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Timeout: 10 * time.Second}
}

func startRecv(t *testing.T, r *linkReceiver) string {
	t.Helper()
	u, err := r.start("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.stop(recvClosed) })
	return u
}

func body(t *testing.T, res *http.Response) string {
	t.Helper()
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return string(b)
}

// TestReceiverTakesALink: the address's page has the field; a link posted
// is added, cleaned of what's around it, and the receiver stops.
func TestReceiverTakesALink(t *testing.T) {
	var mu sync.Mutex
	var got []string
	r := newLinkReceiver(func(l string) error { mu.Lock(); got = append(got, l); mu.Unlock(); return nil }, nil, time.Minute)
	u := startRecv(t, r)
	if !strings.HasPrefix(u, "http://127.0.0.1:") || !strings.HasSuffix(u, "/"+r.token) || len(r.token) != 8 {
		t.Fatalf("url %q token %q", u, r.token)
	}
	res, err := http.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	if page := body(t, res); res.StatusCode != 200 || !strings.Contains(page, `name="link"`) {
		t.Fatalf("%d %s", res.StatusCode, page)
	}
	if res.Header.Get("Content-Security-Policy") == "" || res.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("headers %v", res.Header)
	}
	res, err = http.PostForm(u, url.Values{"link": {"  vmess://a \n trojan://b  "}})
	if err != nil {
		t.Fatal(err)
	}
	if page := body(t, res); res.StatusCode != 200 || !strings.Contains(page, "已添加") && !strings.Contains(page, "Added") {
		t.Fatalf("%d %s", res.StatusCode, page)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 1 || got[0] != "vmess://a\ntrojan://b" {
		t.Fatalf("added %q", got)
	}
	st := r.state()
	if st.Listening || st.End != recvAdded {
		t.Fatalf("after adding: %+v", st)
	}
}

// TestReceiverRefuses: not a link, an error adding, the wrong type; it goes
// on listening after each, saying why.
func TestReceiverRefuses(t *testing.T) {
	r := newLinkReceiver(func(string) error { return errors.New("boom") }, nil, time.Minute)
	u := startRecv(t, r)
	res, _ := http.PostForm(u, url.Values{"link": {"hello there"}})
	if body(t, res); res.StatusCode != 400 {
		t.Errorf("not a link: %d", res.StatusCode)
	}
	res, _ = http.PostForm(u, url.Values{"link": {"ss://x"}})
	if page := body(t, res); res.StatusCode != 422 || !strings.Contains(page, "boom") || !strings.Contains(page, "ss://x") {
		t.Errorf("failed add: %d %s", res.StatusCode, page)
	}
	if st := r.state(); !st.Listening || st.LastErr != "boom" {
		t.Errorf("%+v", st)
	}
	res, _ = http.Post(u, "application/json", strings.NewReader(`{}`))
	if body(t, res); res.StatusCode != 415 {
		t.Errorf("json: %d", res.StatusCode)
	}
	res, _ = http.Post(u, "text/plain", strings.NewReader(strings.Repeat("a", 20<<10)))
	if body(t, res); res.StatusCode != 413 {
		t.Errorf("too long: %d", res.StatusCode)
	}
}

// TestReceiverLocksOnGuesses: requests for other paths stop it after
// maxMisses; the browser's icon is no guess.
func TestReceiverLocksOnGuesses(t *testing.T) {
	r := newLinkReceiver(func(string) error { return nil }, nil, time.Minute)
	r.maxMisses = 3
	u := startRecv(t, r)
	base := strings.TrimSuffix(u, r.token)
	for range 5 {
		res, _ := http.Get(base + "favicon.ico")
		body(t, res)
	}
	if !r.state().Listening {
		t.Fatal("the icon locked it")
	}
	for i := range 3 {
		res, err := http.Get(base + "guess" + string(rune('a'+i)))
		if err != nil {
			break
		}
		if body(t, res); res.StatusCode != 404 {
			t.Errorf("guess: %d", res.StatusCode)
		}
	}
	waitFor(t, func() bool { return !r.state().Listening })
	if st := r.state(); st.End != recvLocked {
		t.Fatalf("%+v", st)
	}
	if _, err := http.Get(u); err == nil {
		t.Error("still answering once locked")
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for i := 0; i < 200 && !ok(); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if !ok() {
		t.Fatal("timed out")
	}
}

// TestReceiverTimesOut: with nothing sent, it stops after its timeout; a
// panel's is counted from the last request.
func TestReceiverTimesOut(t *testing.T) {
	r := newLinkReceiver(func(string) error { return nil }, nil, 150*time.Millisecond)
	startRecv(t, r)
	waitFor(t, func() bool { return !r.state().Listening })
	if r.state().End != recvTimeout {
		t.Fatalf("%+v", r.state())
	}

	p := &fakePanel{}
	r = newLinkReceiver(nil, p, 300*time.Millisecond)
	u := startRecv(t, r)
	for range 4 {
		time.Sleep(150 * time.Millisecond)
		res, err := http.Get(u)
		if err != nil {
			t.Fatal("stopped while used:", err)
		}
		body(t, res)
	}
	waitFor(t, func() bool { return !r.state().Listening })
}

type fakePanel struct {
	mu   sync.Mutex
	got  []url.Values
	open string
}

func (f *fakePanel) title() string { return "Panel <t>" }
func (f *fakePanel) body(open string) string {
	f.mu.Lock()
	f.open = open
	f.mu.Unlock()
	return `<form id="x"></form>`
}
func (f *fakePanel) submit(v url.Values) (string, bool) {
	f.mu.Lock()
	f.got = append(f.got, v)
	f.mu.Unlock()
	return "done " + v.Get("do"), v.Get("do") == "bad"
}

// TestReceiverPanel: a panel's form is posted, done, and the browser sent
// back to the page at its section, which says how it went once.
func TestReceiverPanel(t *testing.T) {
	p := &fakePanel{}
	r := newLinkReceiver(nil, p, time.Minute)
	u := startRecv(t, r)
	c := noRedirect()
	res, err := c.PostForm(u, url.Values{"do": {"save"}, "at": {"core"}})
	if err != nil {
		t.Fatal(err)
	}
	body(t, res)
	if res.StatusCode != 303 || res.Header.Get("Location") != "/"+r.token+"#core" {
		t.Fatalf("%d %q", res.StatusCode, res.Header.Get("Location"))
	}
	res, _ = c.Get(u)
	page := body(t, res)
	if !strings.Contains(page, "done save") || !strings.Contains(page, "Panel &lt;t&gt;") || !strings.Contains(page, `<form id="x">`) || p.open != "core" {
		t.Fatalf("%s (open %q)", page, p.open)
	}
	res, _ = c.Get(u)
	if page := body(t, res); strings.Contains(page, "done save") {
		t.Error("the note shows twice")
	}
	res, _ = c.PostForm(u, url.Values{"do": {"bad"}, "at": {"../x"}})
	body(t, res)
	if res.Header.Get("Location") != "/"+r.token {
		t.Errorf("bad anchor kept: %q", res.Header.Get("Location"))
	}
	if st := r.state(); !st.Listening || st.LastErr != "done bad" {
		t.Errorf("%+v", st)
	}
	res, _ = c.Post(u, "text/plain", strings.NewReader("x"))
	if body(t, res); res.StatusCode != 415 {
		t.Errorf("text to a panel: %d", res.StatusCode)
	}
}

func TestCleanLink(t *testing.T) {
	for in, want := range map[string]string{
		"https://a.example/sub?x=1": "https://a.example/sub?x=1",
		" vmess://a\r\n\nss://b ":   "vmess://a\nss://b",
		"hello":                     "",
		"":                          "",
		"https://a b":               "",
	} {
		got, ok := cleanLink(in)
		if got != want || ok != (want != "") {
			t.Errorf("%q: %q %v", in, got, ok)
		}
	}
}

func TestPickLAN(t *testing.T) {
	ips := func(s ...string) []net.IP {
		var out []net.IP
		for _, x := range s {
			out = append(out, net.ParseIP(x))
		}
		return out
	}
	for want, in := range map[string][]net.IP{
		"192.168.1.5": ips("127.0.0.1", "198.18.0.1", "100.100.1.2", "fe80::1", "8.8.4.4", "192.168.1.5"),
		"8.8.4.4":     ips("169.254.3.3", "8.8.4.4"),
		"":            ips("198.19.0.1", "127.0.0.1"),
	} {
		if got := pickLAN(in); got != want {
			t.Errorf("%v: %q", in, got)
		}
	}
}

// TestPhonePanel: the settings page's forms do what the app's own
// controls do. It starts the core, as the rules need a routing.
func TestPhonePanel(t *testing.T) {
	a, _ := routingApp(t, nil)
	pp := newPhonePanel(a)
	page := pp.body("")
	for _, s := range []string{`name="do" value="link"`, `value="rules"`, `value="set"`, `value="accent"`, `name="f.logLevel"`, `name="f.sniffSkip"`} {
		if !strings.Contains(page, s) {
			t.Errorf("no %s", s)
		}
	}
	if msg, bad := pp.submit(url.Values{"do": {"accent"}, "accent": {"12ab3c"}}); bad || a.settings.Get().Accent != "#12AB3C" {
		t.Errorf("accent: %s %v %q", msg, bad, a.settings.Get().Accent)
	}
	if _, bad := pp.submit(url.Values{"do": {"accent"}, "accent": {"red"}}); !bad {
		t.Error("red taken as a color")
	}
	pp.submit(url.Values{"do": {"accent"}, "accent": {""}})
	if a.settings.Get().Accent != settings.Defaults.Accent {
		t.Errorf("accent back: %q", a.settings.Get().Accent)
	}

	// The core's basics: only what changed is saved.
	form := url.Values{"do": {"core"}, "sec": {"0"}}
	m := phoneSettingsMap(a.settings.Get())
	for _, f := range phoneFieldSections()[0].fields {
		form.Set("f."+f.key, f.shown(m[f.key]))
	}
	if msg, bad := pp.submit(form); bad || !strings.Contains(msg, "没有改动") && !strings.Contains(msg, "Nothing") {
		t.Errorf("unchanged: %s", msg)
	}
	form.Set("f.logLevel", "debug")
	form.Set("f.keepAliveInterval", "45")
	form.Set("f.ipv6", "auto")
	form.Del("f.tcpConcurrent")
	was := a.settings.Get()
	if msg, bad := pp.submit(form); bad {
		t.Fatal(msg)
	}
	s := a.settings.Get()
	if s.LogLevel != "debug" || s.KeepAliveInterval != 45 || s.IPv6 != "auto" || s.TCPConcurrent || s.TestURL != was.TestURL || s.Fingerprint != was.Fingerprint {
		t.Errorf("saved %+v", s)
	}
	form.Set("f.keepAliveInterval", "soon")
	if _, bad := pp.submit(form); !bad {
		t.Error("a word taken as a number")
	}

	// A rule into a group's 我添加的.
	target := ""
	for _, r := range a.routes() {
		for _, sv := range r.Services {
			if sv.Mine && target == "" {
				target = r.ID + "\t"
			}
		}
	}
	if target == "" {
		t.Fatal("no group has 我添加的")
	}
	if msg, bad := pp.submit(url.Values{"do": {"rules"}, "target": {target}, "kind": {""}, "rules": {"phone-a.example\n\n10.9.0.0/16"}}); bad {
		t.Fatal(msg)
	}
	n := 0
	for _, r := range a.settings.Get().Rules {
		if r.Value == "phone-a.example" || r.Value == "10.9.0.0/16" {
			n++
			if r.Route+"\t" != target {
				t.Errorf("rule in %q", r.Route)
			}
		}
	}
	if n != 2 {
		t.Errorf("%d rules added: %+v", n, a.settings.Get().Rules)
	}
	if _, bad := pp.submit(url.Values{"do": {"rules"}, "target": {""}, "rules": {"x.example"}}); !bad {
		t.Error("a rule added nowhere")
	}
	if _, bad := pp.submit(url.Values{"do": {"nope"}}); !bad {
		t.Error("an unknown form done")
	}
}
