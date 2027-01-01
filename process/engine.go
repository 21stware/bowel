// Copyright (c) 2026 Willingforce LLC
// SPDX-License-Identifier: GPL-3.0-only OR PolyForm-Noncommercial-1.0.0

// Package process is the 处理 step between a connection coming in and its
// way out being chosen (docs/product-ia.md §10): it reads the HTTP requests
// of the sites the user picked, decrypting HTTPS with a certificate the user
// trusted, records them, and changes them by the user's rules.
//
// The core hands it those sites' connections over SOCKS5, and it hands each
// back the same way, with the user name it came with: that name is the way
// out the core had chosen, so what the user routes by app or by device, and
// the exit lock, hold for a processed connection as for any other.
//
// It is a module of its own, of the standard library alone, because two
// programs that may use nothing of each other's both run it: the app, and
// the iOS tunnel, which is under the GPL (LICENSE.md).
package process

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// LockedPrefix begins the user name of a way out behind the exit lock:
	// a request a rule sends elsewhere still leaves by it.
	LockedPrefix = "lock-"
	// FreeUser is the user name of a request a rule sent to another
	// address: the core chooses its way out by that one.
	FreeUser = "free"
)

// Config is what an engine runs with. It is JSON because on iOS the app
// leaves it in a file for the tunnel.
type Config struct {
	Listen   string `json:"listen"`
	Pass     string `json:"pass"`     // what the core logs in with
	Back     string `json:"back"`     // the core's own listener
	BackPass string `json:"backPass"` // what it wants
	Rules    []Rule `json:"rules,omitempty"`
	Limits   Limits `json:"limits,omitzero"`
}

// Engine processes connections until it is closed.
type Engine struct {
	cfg   Config
	ca    atomic.Pointer[CA] // nil: HTTPS goes through as it is
	rules atomic.Pointer[[]compiled]
	store *store

	ln   net.Listener
	srv  *http.Server
	in   chanListener
	ctx  context.Context
	stop context.CancelFunc

	mu         sync.Mutex
	conns      map[net.Conn]struct{}
	transports map[route]*http.Transport

	// Roots are what sites' certificates are checked against; nil is the
	// system's.
	Roots *x509.CertPool
}

// New is an engine that isn't started. ca may be nil.
func New(cfg Config, ca *CA) *Engine {
	cfg.Limits.fill()
	e := &Engine{cfg: cfg, store: &store{limits: cfg.Limits}, conns: map[net.Conn]struct{}{}, transports: map[route]*http.Transport{}}
	e.ctx, e.stop = context.WithCancel(context.Background())
	e.ca.Store(ca)
	_ = e.SetRules(cfg.Rules)
	return e
}

// Start listens and returns. Addr then says where.
func (e *Engine) Start() error {
	ln, err := net.Listen("tcp", e.cfg.Listen)
	if err != nil {
		return err
	}
	e.ln = ln
	e.in = chanListener{addr: ln.Addr(), conns: make(chan net.Conn), done: e.ctx.Done()}
	e.srv = &http.Server{
		Handler: http.HandlerFunc(e.handle),
		ConnContext: func(ctx context.Context, c net.Conn) context.Context {
			return context.WithValue(ctx, flowKey{}, flowOf(c))
		},
		ErrorLog:          log.New(io.Discard, "", 0), // apps hang up all the time
		ReadHeaderTimeout: time.Minute,
		IdleTimeout:       2 * time.Minute,
	}
	go func() { _ = e.srv.Serve(&e.in) }()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				if e.ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
					return
				}
				time.Sleep(50 * time.Millisecond) // out of descriptors, say
				continue
			}
			go e.serve(c)
		}
	}()
	return nil
}

// Addr is where the engine listens.
func (e *Engine) Addr() net.Addr { return e.ln.Addr() }

// Close ends the engine and every connection through it.
func (e *Engine) Close() {
	e.stop()
	if e.ln != nil {
		e.ln.Close()
	}
	if e.srv != nil {
		e.srv.Close()
	}
	e.mu.Lock()
	for c := range e.conns {
		c.Close()
	}
	for _, t := range e.transports {
		t.CloseIdleConnections()
	}
	e.mu.Unlock()
}

// SetBack changes where the core listens, for a core started anew.
func (e *Engine) SetBack(addr, pass string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.cfg.Back == addr && e.cfg.BackPass == pass {
		return
	}
	e.cfg.Back, e.cfg.BackPass = addr, pass
	e.dropTransports()
}

func (e *Engine) back() (addr, pass string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.cfg.Back, e.cfg.BackPass
}

// SetCA changes the certificate's authority; nil stops decrypting. Open
// connections keep what they have.
func (e *Engine) SetCA(ca *CA) { e.ca.Store(ca) }

// SetRules changes the rules, for the requests from now on.
func (e *Engine) SetRules(rules []Rule) error {
	c := compileAll(rules)
	e.rules.Store(&c)
	return nil
}

// NetworkChanged lets go of the idle connections, which belong to the
// network the device left.
func (e *Engine) NetworkChanged() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.dropTransports()
}

func (e *Engine) dropTransports() {
	for _, t := range e.transports {
		t.CloseIdleConnections()
	}
	clear(e.transports)
}

// Page is the newest n exchanges. With the gen of the page before, a page
// where nothing changed has no list.
func (e *Engine) Page(gen int64, n int) (Page, error) { return e.store.page(gen, n), nil }

// Exchange is one of them, whole.
func (e *Engine) Exchange(id int64) (Detail, error) { return e.store.detail(id) }

// Clear forgets the exchanges.
func (e *Engine) Clear() error { e.store.clear(); return nil }

func (s *store) detail(id int64) (Detail, error) {
	x, ok := s.one(id)
	if !ok {
		return Detail{}, ErrGone
	}
	d := Detail{Exchange: x, Marks: x.marks}
	d.Req, d.ReqWhole = x.Body(false)
	d.Resp, d.RespWhole = x.Body(true)
	return d, nil
}

// ErrGone is an exchange no longer kept.
var ErrGone = errors.New("the request is no longer kept")

// Detail is an exchange with its bodies, unpacked.
type Detail struct {
	Exchange
	Req       []byte `json:"req,omitempty"`
	Resp      []byte `json:"resp,omitempty"`
	ReqWhole  bool   `json:"reqWhole"`
	RespWhole bool   `json:"respWhole"`
	// Marks say when Resp came, if it is a stream (Events).
	Marks []Mark `json:"marks,omitempty"`
}

// flow is a connection as the core handed it over.
type flow struct {
	user string // the way out the core chose
	addr string // where it goes, as host:port
	name string // the site's name in TLS; "" without TLS
}

func (f flow) host() string { h, _, _ := net.SplitHostPort(f.addr); return h }
func (f flow) port() string { _, p, _ := net.SplitHostPort(f.addr); return p }

type flowKey struct{}

// conn is a connection with what was read of it to look at put back.
type conn struct {
	net.Conn
	r    io.Reader
	flow flow
	once sync.Once
	gone func()
}

func (c *conn) Read(p []byte) (int, error) { return c.r.Read(p) }

func (c *conn) Close() error {
	c.once.Do(c.gone)
	return c.Conn.Close()
}

func flowOf(c net.Conn) flow {
	if t, ok := c.(*tls.Conn); ok {
		c = t.NetConn()
	}
	if c, ok := c.(*conn); ok {
		return c.flow
	}
	return flow{}
}

// chanListener gives the HTTP server the connections that turned out to be
// HTTP.
type chanListener struct {
	addr  net.Addr
	conns chan net.Conn
	done  <-chan struct{}
}

func (l *chanListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conns:
		return c, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}
func (l *chanListener) Close() error   { return nil }
func (l *chanListener) Addr() net.Addr { return l.addr }

// serve looks at what a connection speaks: HTTP is processed, and anything
// else goes on as it came.
func (e *Engine) serve(raw net.Conn) {
	e.mu.Lock()
	e.conns[raw] = struct{}{}
	e.mu.Unlock()
	gone := func() {
		e.mu.Lock()
		delete(e.conns, raw)
		e.mu.Unlock()
	}
	drop := func() { gone(); raw.Close() }
	if e.ctx.Err() != nil {
		drop()
		return
	}
	user, addr, err := acceptSocks(raw, e.cfg.Pass)
	if err != nil {
		drop()
		return
	}
	f := flow{user: user, addr: addr}
	br := bufio.NewReader(raw)
	c := &conn{Conn: raw, r: br, flow: f, gone: gone}

	// On the web's ports the client speaks first, sooner or later (a
	// browser opens connections ahead). Elsewhere it may be waiting for
	// the server to.
	web := slices.Contains([]string{"80", "443", "8080", "8443"}, f.port())
	wait := 2 * time.Minute
	if !web {
		wait = 500 * time.Millisecond
	}
	_ = raw.SetReadDeadline(time.Now().Add(wait))
	first, err := br.Peek(1)
	_ = raw.SetReadDeadline(time.Time{})
	if err != nil {
		var timeout net.Error
		if !web && errors.As(err, &timeout) && timeout.Timeout() {
			e.tunnel(c, "")
			return
		}
		drop()
		return
	}
	switch {
	case first[0] == 0x16: // a TLS handshake
		e.serveTLS(c, br, web)
	case speaksHTTP(raw, br):
		e.hand(c)
	default:
		e.tunnel(c, "")
	}
}

// hand gives c to the HTTP server.
func (e *Engine) hand(c net.Conn) {
	select {
	case e.in.conns <- c:
	case <-e.ctx.Done():
		c.Close()
	}
}

var methods = []string{"GET ", "POST ", "PUT ", "PATCH ", "DELETE ", "HEAD ", "OPTIONS "}

// speaksHTTP says whether what comes begins as an HTTP/1 request.
func speaksHTTP(raw net.Conn, br *bufio.Reader) bool {
	_ = raw.SetReadDeadline(time.Now().Add(5 * time.Second))
	defer raw.SetReadDeadline(time.Time{})
	for n := 1; n <= 8; n++ {
		b, err := br.Peek(n)
		if err != nil {
			return false
		}
		could := false
		for _, m := range methods {
			if string(b) == m {
				return true
			}
			could = could || strings.HasPrefix(m, string(b))
		}
		if !could {
			return false
		}
	}
	return false
}

var errPeeked = errors.New("peeked")

// quiet is a connection that is only read: the answer the TLS library gives
// while peekHello looks is nobody's.
type quiet struct {
	net.Conn
	r io.Reader
}

func (q quiet) Read(p []byte) (int, error)  { return q.r.Read(p) }
func (q quiet) Write(p []byte) (int, error) { return len(p), nil }

// peekHello reads a TLS ClientHello from c and puts it back.
func peekHello(c *conn, br *bufio.Reader) (name string, protos []string, ok bool) {
	var seen bytes.Buffer
	t := tls.Server(quiet{c.Conn, io.TeeReader(br, &seen)}, &tls.Config{
		GetConfigForClient: func(h *tls.ClientHelloInfo) (*tls.Config, error) {
			name, protos, ok = h.ServerName, slices.Clone(h.SupportedProtos), true
			return nil, errPeeked
		},
	})
	_ = c.Conn.SetReadDeadline(time.Now().Add(15 * time.Second))
	_ = t.Handshake()
	_ = c.Conn.SetReadDeadline(time.Time{})
	c.r = io.MultiReader(&seen, br)
	return name, protos, ok
}

func (e *Engine) serveTLS(c *conn, br *bufio.Reader, web bool) {
	name, protos, ok := peekHello(c, br)
	c.flow.name = name
	http11, h2 := slices.Contains(protos, "http/1.1"), slices.Contains(protos, "h2")
	ca := e.ca.Load()
	// A client that names other protocols, or none on a port that isn't
	// the web's, speaks something else inside.
	if !ok || ca == nil || len(protos) > 0 && !http11 && !h2 || len(protos) == 0 && !web {
		e.tunnel(c, name)
		return
	}
	if c.flow.name == "" {
		c.flow.name = c.flow.host()
	}
	t := tls.Server(c, &tls.Config{
		NextProtos: []string{"h2", "http/1.1"},
		GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
			return ca.Leaf(c.flow.name)
		},
	})
	ctx, cancel := context.WithTimeout(e.ctx, 20*time.Second)
	defer cancel()
	began := time.Now()
	if err := t.HandshakeContext(ctx); err != nil {
		if e.ctx.Err() == nil {
			x := e.store.begin(&Exchange{Start: began, URL: address("https", c.flow.name, c.flow.port()), Failed: FailCert, Error: err.Error()})
			e.store.finish(x)
		}
		c.Close()
		return
	}
	e.hand(t)
}

// address is a site as a URL without a path, its port left out where it is
// the scheme's own.
func address(scheme, host, port string) string {
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if port == "" || scheme == "https" && port == "443" || scheme == "http" && port == "80" {
		return scheme + "://" + host
	}
	return scheme + "://" + host + ":" + port
}

// tunnel passes c on as it is. name is the site's, where TLS said it.
func (e *Engine) tunnel(c *conn, name string) {
	defer c.Close()
	scheme := "tcp"
	if name == "" {
		name = c.flow.host()
	} else {
		scheme = "https"
	}
	x := e.store.begin(&Exchange{URL: address(scheme, name, c.flow.port()), Raw: true})
	defer e.store.finish(x)
	back, pass := e.back()
	ctx, cancel := context.WithTimeout(e.ctx, 30*time.Second)
	up, err := dialSocks(ctx, back, c.flow.user, pass, c.flow.addr)
	cancel()
	if err != nil {
		e.store.change(x, func(x *Exchange) { x.Failed, x.Error = FailUpstream, err.Error() })
		return
	}
	defer up.Close()
	stop := context.AfterFunc(e.ctx, func() { up.Close(); c.Conn.Close() })
	defer stop()
	done := make(chan struct{})
	go func() {
		defer close(done)
		n, _ := io.Copy(up, c)
		e.store.change(x, func(x *Exchange) { x.ReqSize = n })
		closeWrite(up)
	}()
	n, _ := io.Copy(c.Conn, up)
	e.store.change(x, func(x *Exchange) { x.RespSize = n })
	closeWrite(c.Conn)
	select {
	case <-done:
	case <-time.After(time.Minute): // the far side is done, the near one never says so
	}
}

func closeWrite(c net.Conn) {
	if t, ok := c.(*net.TCPConn); ok {
		_ = t.CloseWrite()
	}
}
