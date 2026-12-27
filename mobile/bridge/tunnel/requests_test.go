// Copyright (c) 2026 Willingforce LLC
// SPDX-License-Identifier: GPL-3.0-only

package tunnel

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/oboo/moho/process"
)

func freePort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	_, port, _ := net.SplitHostPort(l.Addr().String())
	return port
}

// The tunnel's own core and engine, as on an iPhone but for the TUN: a chosen
// site's requests are read and rewritten, others aren't, a change of the
// rules is taken over the socket, and the whole ends and starts again. With
// BOWEL_TUNNEL_LOAD the site sends big answers, forty at a time, under the
// phone's memory limit, and what the heap took is logged.
func TestRequestsInTheTunnel(t *testing.T) {
	big := bytes.Repeat([]byte("0123456789abcdef"), 1<<16) // 1 MB
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/big" {
			w.Header().Set("Content-Type", "text/plain")
			w.Write(big)
			return
		}
		fmt.Fprintf(w, "from the site, X-Test %q", r.Header.Get("X-Test"))
	}))
	defer site.Close()
	_, sitePort, _ := net.SplitHostPort(site.Listener.Addr().String())

	// Short, for the socket's sake.
	dir, err := os.MkdirTemp("/tmp", "bwl")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	mixed, back, listen := freePort(t), freePort(t), freePort(t)
	config := fmt.Sprintf(`
mixed-port: %s
mode: rule
log-level: warning
tun: {enable: false}
dns: {enable: false}
hosts: {picked.test: 127.0.0.1, other.test: 127.0.0.1}
proxies:
  - {name: "bowel-process@DIRECT", type: socks5, server: 127.0.0.1, port: %s, username: exit-DIRECT, password: in}
listeners:
  - name: bowel-processed
    type: mixed
    listen: 127.0.0.1
    port: %s
    users: [{username: exit-DIRECT, password: out}]
rules:
  - AND,((IN-NAME,bowel-processed),(IN-USER,exit-DIRECT)),DIRECT
  - DOMAIN-SUFFIX,picked.test,bowel-process@DIRECT
  - MATCH,DIRECT
`, mixed, listen, back)
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	setup := process.Setup{Decrypt: true, Config: process.Config{
		Listen: "127.0.0.1:" + listen, Pass: "in", Back: "127.0.0.1:" + back, BackPass: "out",
		Limits: process.Limits{Exchanges: 300, Body: 128 << 10, Total: 4 << 20, Rewrite: 1 << 20},
		Rules:  []process.Rule{{ID: "1", Name: "mark", URL: "*picked.test*", Do: process.DoReqHeader, Header: "X-Test", Value: "one"}},
	}}
	if err := process.WriteSetup(dir, &setup); err != nil {
		t.Fatal(err)
	}
	ca, err := process.NewCA("Test")
	if err != nil {
		t.Fatal(err)
	}
	if err := ca.Save(dir); err != nil {
		t.Fatal(err)
	}

	was := debug.SetMemoryLimit(-1)
	defer debug.SetMemoryLimit(was)
	if err := Start(dir, 0, 35); err != nil {
		t.Fatal(err)
	}
	defer Stop()
	pool := x509.NewCertPool()
	pool.AddCert(ca.Cert)
	proxy, _ := url.Parse("http://127.0.0.1:" + mixed)
	client := &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(proxy), TLSClientConfig: &tls.Config{RootCAs: pool}, MaxIdleConnsPerHost: 40}}
	get := func(host, path string) string {
		t.Helper()
		r, err := client.Get("http://" + host + ":" + sitePort + path)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return string(b)
	}
	if got := get("picked.test", "/a"); got != `from the site, X-Test "one"` {
		t.Errorf("the chosen site says %s", got)
	}
	if got := get("other.test", "/a"); got != `from the site, X-Test ""` {
		t.Errorf("another site says %s", got)
	}

	ctl := process.NewClient(dir)
	page, err := ctl.Page(0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := json.Marshal(page.List); len(page.List) != 1 || !strings.Contains(string(b), "picked.test") || page.List[0].Rules[0] != "mark" {
		t.Errorf("recorded are %s", b)
	}
	setup.Rules[0].Value = "two"
	if err := process.WriteSetup(dir, &setup); err != nil {
		t.Fatal(err)
	}
	if err := ctl.Load(); err != nil {
		t.Fatal(err)
	}
	if got := get("picked.test", "/a"); got != `from the site, X-Test "two"` {
		t.Errorf("after the change the chosen site says %s", got)
	}

	if os.Getenv("BOWEL_TUNNEL_LOAD") != "" {
		heap := func(host string) uint64 {
			var most uint64
			done := make(chan bool)
			go func() {
				defer close(done)
				var wg sync.WaitGroup
				for range 40 {
					wg.Add(1)
					go func() {
						defer wg.Done()
						for range 10 {
							r, err := client.Get("http://" + host + ":" + sitePort + "/big")
							if err != nil {
								t.Error(err)
								return
							}
							_, _ = io.Copy(io.Discard, r.Body)
							r.Body.Close()
						}
					}()
				}
				wg.Wait()
			}()
			for {
				select {
				case <-done:
					return most >> 20
				case <-time.After(20 * time.Millisecond):
					var m runtime.MemStats
					runtime.ReadMemStats(&m)
					most = max(most, m.Sys-m.HeapReleased)
				}
			}
		}
		runtime.GC()
		debug.FreeOSMemory()
		t.Logf("most memory of this process, client and site included: %d MB for a site left alone", heap("other.test"))
		debug.FreeOSMemory()
		t.Logf("%d MB for a chosen one", heap("picked.test"))
	}

	Stop()
	if _, err := ctl.Page(0, 1); err == nil {
		t.Error("stopped, the engine still answers")
	}
	if err := process.WriteSetup(dir, nil); err != nil {
		t.Fatal(err)
	}
	if err := Start(dir, 0, 35); err != nil {
		t.Fatal(err)
	}
	if p, err := process.NewClient(dir).Page(0, 1); err != nil || p.Total != 0 {
		t.Errorf("without a setup there are %d requests, %v", p.Total, err)
	}
}
