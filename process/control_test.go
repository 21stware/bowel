// Copyright (c) 2026 Willingforce LLC
// SPDX-License-Identifier: GPL-3.0-only OR PolyForm-Noncommercial-1.0.0

package process

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

// An app tells a host in another program what to run through a file, and
// reads what it recorded through a socket, as on iOS.
func TestHostOfAnotherProgram(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "real") }))
	defer srv.Close()
	core := newCore(t, srv.Listener.Addr().String())
	dir, err := os.MkdirTemp("/tmp", "bwl") // t.TempDir is too long a path for a unix socket
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)

	c := NewClient(dir)
	if _, err := c.Page(0, 1); err == nil {
		t.Error("a host that isn't there answered")
	}
	h := NewHost(dir)
	defer h.Close()
	if err := h.Load(); err != nil || h.Running() {
		t.Fatalf("with no setup: running %v, %v", h.Running(), err)
	}
	if err := h.Serve(); err != nil {
		t.Fatal(err)
	}
	if p, err := c.Page(0, 1); err != nil || p.Total != 0 {
		t.Fatalf("%+v %v", p, err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	listen := ln.Addr().String()
	ln.Close()
	s := Setup{Config: Config{Listen: listen, Pass: "in", Back: core.ln.Addr().String(), BackPass: "back"}}
	use := func() error {
		t.Helper()
		if err := WriteSetup(dir, &s); err != nil {
			t.Fatal(err)
		}
		return c.Load()
	}
	if err := use(); err != nil {
		t.Fatal(err)
	}
	app := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
			return dialSocks(ctx, listen, "exit-1", "in", addr)
		},
	}}
	defer app.CloseIdleConnections()
	get := func(want string) {
		t.Helper()
		resp, err := app.Get("http://example.com/a")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if b, _ := io.ReadAll(resp.Body); string(b) != want {
			t.Errorf("got %q, not %q", b, want)
		}
	}
	get("real")
	var p Page
	for range 100 {
		if p, err = c.Page(0, 10); err != nil || len(p.List) == 1 && p.List[0].Done {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err != nil || len(p.List) != 1 || p.List[0].URL != "http://example.com/a" || p.List[0].ReqHeader != nil {
		t.Fatalf("%+v %v", p, err)
	}
	first := p.List[0].ID
	if again, err := c.Page(p.Gen, 10); err != nil || again.List != nil || again.Total != 1 {
		t.Errorf("%+v %v", again, err)
	}
	d, err := c.Exchange(first)
	if err != nil || string(d.Resp) != "real" || !d.RespWhole || d.RespHeader.Get("Content-Length") != "4" {
		t.Errorf("%+v %v", d, err)
	}

	// Rules change under the connections that are open.
	s.Rules = []Rule{{URL: "*", Do: DoMock, Body: "fake"}}
	if err := use(); err != nil {
		t.Fatal(err)
	}
	get("fake")
	s.Rules = nil
	if err := use(); err != nil {
		t.Fatal(err)
	}
	get("real")

	// To decrypt takes an authority: without one the sites still work.
	s.Decrypt = true
	if err := use(); err == nil {
		t.Error("nothing was said of the missing certificate")
	}
	get("real")
	ca, err := NewCA("Bowel test")
	if err != nil {
		t.Fatal(err)
	}
	if err := ca.Save(dir); err != nil {
		t.Fatal(err)
	}
	if err := use(); err != nil {
		t.Error(err)
	}

	// Off, what was recorded is still there to read.
	if err := WriteSetup(dir, nil); err != nil {
		t.Fatal(err)
	}
	if err := c.Load(); err != nil || h.Running() {
		t.Fatalf("running %v, %v", h.Running(), err)
	}
	if d, err := c.Exchange(first); err != nil || string(d.Resp) != "real" {
		t.Errorf("%+v %v", d, err)
	}
	if err := c.Clear(); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Exchange(first); !errors.Is(err, ErrGone) {
		t.Errorf("a cleared request: %v", err)
	}
	if _, err := ReadSetup(dir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the setup is still there: %v", err)
	}
}

// The system chooses the port, and it stays while the rest changes.
func TestHostKeepsItsPort(t *testing.T) {
	h := NewHost(t.TempDir())
	defer h.Close()
	s := &Setup{Config: Config{Listen: "127.0.0.1:0", Pass: "in"}}
	a, err := h.Apply(s)
	if err != nil {
		t.Fatal(err)
	}
	s.Back, s.Rules = "127.0.0.1:1", []Rule{{URL: "*", Do: DoBlock}}
	if b, err := h.Apply(s); err != nil || a != b {
		t.Errorf("it moved from %s to %s: %v", a, b, err)
	}
}
