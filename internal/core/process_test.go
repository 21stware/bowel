package core

import (
	"bufio"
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
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/oboo/moho/internal/devnet"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/process"
)

func TestProcessSite(t *testing.T) {
	for in, want := range map[string]string{
		"example.com": "example.com", " https://API.Example.com:8443/v1?x=1 ": "api.example.com", "*.example.com": "example.com",
		"+.example.com": "example.com", "example.com.": "example.com", "mybox": "mybox", "例子.中国": "xn--fsqu00a.xn--fiqs8s", "example.com:443": "example.com",
	} {
		if got, err := ProcessSite(in); err != nil || got != want {
			t.Errorf("%q: %q %v, want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "*", "1.2.3.4", "https://[::1]/", "a b.com", "a,b", "*.*.com", "a)b.com"} {
		if got, err := ProcessSite(in); err == nil {
			t.Errorf("%q was taken as %q", in, got)
		}
	}
}

func processing() *Processing {
	return &Processing{Addr: "127.0.0.1:5001", Pass: "in", BackPort: 5002, BackPass: "back", Sites: []string{"example.com"}}
}

func TestProcessingInConfig(t *testing.T) {
	in := devInput("rule", devnet.Compile(devnet.Options{}, devEnv()))
	plain := strs(build(t, in)["rules"])
	in.Process = processing()
	cfg := build(t, in)
	rules := strs(cfg["rules"])
	// What isn't processed meets the same rules in the same order.
	if n := len(rules) - len(plain); n <= 0 || !slices.Equal(rules[n:], plain) {
		t.Errorf("the rules changed:\n%s", strings.Join(rules, "\n"))
	}
	sub := strs(cfg["sub-rules"].(map[string]any)[processRules])
	if len(sub) != len(plain) {
		t.Fatalf("%d rules for processed sites, %d for the rest", len(sub), len(plain))
	}
	names := map[string]bool{}
	for _, p := range cfg["proxies"].([]any) {
		names[nameOf(p.(map[string]any))] = true
	}
	for i, line := range sub {
		_, _, was := ruleParts(plain[i])
		_, _, now := ruleParts(line)
		if strings.HasPrefix(was, "REJECT") {
			if now != was {
				t.Errorf("%s is no longer refused: %s", plain[i], line)
			}
			continue
		}
		if now != ProcessPrefix+was || !names[now] {
			t.Errorf("%s became %s", plain[i], line)
		}
	}
}

// With processing on, the core has to read rules in every mode, and the mode
// holds all the same.
func TestProcessingKeepsTheMode(t *testing.T) {
	for mode, want := range map[string]string{"global": "GLOBAL", "direct": "DIRECT"} {
		in := devInput(mode, devnet.Overlay{})
		in.Process = processing()
		cfg := build(t, in)
		rules := strs(cfg["rules"])
		if cfg["mode"] != "rule" || rules[len(rules)-1] != "MATCH,"+want {
			t.Errorf("%s: mode %v, ends in %s", mode, cfg["mode"], rules[len(rules)-1])
		}
		sub := strs(cfg["sub-rules"].(map[string]any)[processRules])
		if !slices.Equal(sub, []string{"MATCH," + ProcessPrefix + want}) {
			t.Errorf("%s: processed sites go by %q", mode, sub)
		}
	}
}

func TestProcessingMarksTheLock(t *testing.T) {
	in := devInput("rule", devnet.Overlay{})
	in.Routes = slices.Clone(in.Routes)
	for i := range in.Routes {
		in.Routes[i].Locked = in.Routes[i].ID == "ai"
	}
	in.Process = processing()
	cfg := build(t, in)
	for _, p := range cfg["proxies"].([]any) {
		m := p.(map[string]any)
		target, ok := ProcessTarget(nameOf(m))
		if !ok {
			continue
		}
		locked := strings.HasPrefix(m["username"].(string), process.LockedPrefix)
		if want := target == groupOf(in.Routes, "ai"); locked != want {
			t.Errorf("%s: locked=%v", target, locked)
		}
	}
}

func groupOf(all []routes.Route, id string) string {
	for _, r := range all {
		if r.ID == id {
			return routes.Group(r)
		}
	}
	return ""
}

// node is a proxy server that takes every name to one address, and says
// what it was asked for.
type node struct {
	ln   net.Listener
	mu   sync.Mutex
	seen []string
}

func newNode(t *testing.T, to string) *node {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	n := &node{ln: ln}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				br := bufio.NewReader(c)
				r, err := http.ReadRequest(br)
				if err != nil || r.Method != http.MethodConnect {
					return
				}
				n.mu.Lock()
				n.seen = append(n.seen, r.Host)
				n.mu.Unlock()
				up, err := net.Dial("tcp", to)
				if err != nil {
					return
				}
				defer up.Close()
				io.WriteString(c, "HTTP/1.1 200 OK\r\n\r\n")
				go func() { _, _ = io.Copy(up, br); up.Close() }()
				_, _ = io.Copy(c, up)
			}()
		}
	}()
	return n
}

func (n *node) take() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	// x:80 is the core asking whether the node is alive.
	s := slices.DeleteFunc(n.seen, func(a string) bool { return a == "x:80" })
	n.seen = nil
	return s
}

// Through the real core: a processed site is decrypted, changed by the
// rules, and leaves by the node of the route group it belongs to; what isn't
// the user's is not touched.
func TestProcessingRuns(t *testing.T) {
	bin, geo := bundledMihomo(t)
	web := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "%s %s", r.Host, r.Header.Get("X-Added"))
	}))
	defer web.Close()
	ai, other := newNode(t, web.Listener.Addr().String()), newNode(t, web.Listener.Addr().String())

	dir := coreDir(t, geo)
	nodes := filepath.Join(dir, "p1.yaml")
	_, aiPort, _ := net.SplitHostPort(ai.ln.Addr().String())
	_, otherPort, _ := net.SplitHostPort(other.ln.Addr().String())
	if err := os.WriteFile(nodes, []byte(fmt.Sprintf("proxies:\n- {name: ai, type: http, server: 127.0.0.1, port: %s}\n- {name: other, type: http, server: 127.0.0.1, port: %s}\n", aiPort, otherPort)), 0o600); err != nil {
		t.Fatal(err)
	}
	ca, err := process.NewCA("Bowel test")
	if err != nil {
		t.Fatal(err)
	}
	var ports [3]int
	for i := range ports {
		if ports[i], err = FreePort(); err != nil {
			t.Fatal(err)
		}
	}
	e := process.New(process.Config{Listen: "127.0.0.1:0", Pass: "in", Back: fmt.Sprintf("127.0.0.1:%d", ports[2]), BackPass: "back", Rules: []process.Rule{
		{URL: "https://*example.com/*", Do: process.DoReqHeader, Header: "X-Added", Value: "yes"},
		{URL: "https://moved.example.com/*", Do: process.DoMap, To: "https://www.example.com/$1"},
		{URL: "https://locked.example.com/away", Do: process.DoMap, To: "https://www.example.com/"},
	}}, ca)
	e.Roots = x509.NewCertPool()
	e.Roots.AddCert(web.Certificate())
	if err := e.Start(); err != nil {
		t.Fatal(err)
	}
	defer e.Close()

	in := devInput("rule", devnet.Overlay{})
	in.Providers = []ProviderRef{{ID: "p1", Path: nodes}}
	in.Scopes = map[string][]string{}
	in.Routes = slices.Clone(in.Routes)
	for i, r := range in.Routes {
		in.Scopes[r.ID] = []string{"other" + NodeSep + "p1"}
		in.Routes[i].Locked = r.ID == "ai"
	}
	in.Scopes["ai"] = []string{"ai" + NodeSep + "p1"}
	in.UserRules = []routes.UserRule{{Kind: routes.KindSuffix, Value: "chat.example.com", Route: "ai"}, {Kind: routes.KindSuffix, Value: "locked.example.com", Route: "ai"}}
	in.MixedPort, in.ProbePort, in.FindProcess = ports[0], ports[1], "off"
	in.Process = &Processing{Addr: e.Addr().String(), Pass: "in", BackPort: ports[2], BackPass: "back", Sites: []string{"example.com"}}

	run := func(t *testing.T, in Input) *http.Client {
		ctl, err := FreePort()
		if err != nil {
			t.Fatal(err)
		}
		in.Controller = map[string]any{"external-controller": fmt.Sprintf("127.0.0.1:%d", ctl)}
		b, err := BuildConfig(in)
		if err != nil {
			t.Fatal(err)
		}
		var cfg map[string]any
		_ = yaml.Unmarshal(b, &cfg)
		path := filepath.Join(dir, "config.yaml")
		if err := os.WriteFile(path, b, 0o600); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command(bin, "-t", "-d", dir, "-f", path).CombinedOutput(); err != nil {
			t.Fatalf("the core refuses the config: %s", out)
		}
		ctx, cancel := context.WithCancel(context.Background())
		var log lockedBuf
		cmd := exec.CommandContext(ctx, bin, "-d", dir, "-f", path)
		cmd.Stdout, cmd.Stderr = &log, &log
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			cancel()
			_ = cmd.Wait()
			if t.Failed() {
				t.Log(log.String())
			}
		})
		roots := x509.NewCertPool()
		roots.AddCert(web.Certificate())
		roots.AddCert(ca.Cert)
		// As the app does (pointGlobal): the group starts on DIRECT, which
		// is the internet, and no test's business.
		req := func() (*http.Response, error) {
			r, _ := http.NewRequest(http.MethodPut, fmt.Sprintf("http://127.0.0.1:%d/proxies/GLOBAL", ctl), strings.NewReader(fmt.Sprintf(`{"name":%q}`, routes.Group(in.Routes[0]))))
			return http.DefaultClient.Do(r)
		}
		for i := 0; ; i++ {
			if res, err := req(); err == nil && res.StatusCode == http.StatusNoContent {
				res.Body.Close()
				break
			} else if i > 200 {
				t.Fatalf("the global group can't be pointed at a node: %v %v", res, err)
			}
			time.Sleep(50 * time.Millisecond)
		}
		proxy, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", ports[0]))
		c := &http.Client{Timeout: 8 * time.Second, Transport: &http.Transport{
			Proxy: http.ProxyURL(proxy), DisableKeepAlives: true, ForceAttemptHTTP2: true,
			TLSClientConfig: &tls.Config{RootCAs: roots},
		}}
		awaitForwarding(t, c, "https://www.example.com/")
		ai.take()
		other.take()
		return c
	}
	get := func(t *testing.T, c *http.Client, link string) (body, issuer string) {
		t.Helper()
		res, err := c.Get(link)
		if err != nil {
			t.Fatalf("%s: %v", link, err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return string(b), res.TLS.PeerCertificates[0].Issuer.CommonName
	}

	t.Run("rule", func(t *testing.T) {
		c := run(t, in)
		body, issuer := get(t, c, "https://api.example.com/x")
		if body != "api.example.com yes" || issuer != "Bowel test" {
			t.Errorf("got %q signed by %q", body, issuer)
		}
		if a, o := ai.take(), other.take(); len(a) != 0 || !slices.Contains(o, "api.example.com:443") {
			t.Errorf("ai carried %q, other %q", a, o)
		}
		if body, _ := get(t, c, "https://chat.example.com/"); body != "chat.example.com yes" {
			t.Errorf("got %q", body)
		}
		if a, o := ai.take(), other.take(); !slices.Contains(a, "chat.example.com:443") || len(o) != 0 {
			t.Errorf("a site of AI's: ai carried %q, other %q", a, o)
		}
		if body, _ := get(t, c, "https://moved.example.com/y"); body != "www.example.com yes" {
			t.Errorf("a mapped request: %q", body)
		}
		// Sent away by a rule, a locked group's request still leaves by its node.
		if body, _ := get(t, c, "https://locked.example.com/away"); body != "www.example.com yes" {
			t.Errorf("got %q", body)
		}
		if a := ai.take(); !slices.Contains(a, "www.example.com:443") {
			t.Errorf("the lock was got around: ai carried %q, other %q", a, other.take())
		}
		p, _ := e.Page(0, 100)
		n := p.Total
		if res, err := c.Get("https://example.org/"); err == nil {
			// Its name isn't in the test's certificate for every Go
			// version; what counts is that it wasn't Bowel that answered.
			if res.TLS.PeerCertificates[0].Issuer.CommonName == "Bowel test" {
				t.Error("a site that isn't the user's was decrypted")
			}
			res.Body.Close()
		}
		if p, _ := e.Page(0, 100); p.Total != n {
			t.Error("a site that isn't the user's was recorded")
		}
	})

	t.Run("global", func(t *testing.T) {
		g := in
		g.Mode = "global"
		g.Routes = routes.Template()
		c := run(t, g)
		if body, issuer := get(t, c, "https://chat.example.com/"); body != "chat.example.com yes" || issuer != "Bowel test" {
			t.Errorf("got %q signed by %q", body, issuer)
		}
	})
}
