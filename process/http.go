// Copyright (c) 2026 Willingforce LLC
// SPDX-License-Identifier: GPL-3.0-only OR PolyForm-Noncommercial-1.0.0

package process

import (
	"bytes"
	"cmp"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// route is what connections to a site have in common, to be used again by
// the next request that has it too.
type route struct {
	user string
	addr string // where the core is asked to connect; "" is the URL's own
	name string // the name TLS asks for; "" is the URL's own
}

func (e *Engine) transport(r route) *http.Transport {
	e.mu.Lock()
	defer e.mu.Unlock()
	if t := e.transports[r]; t != nil {
		return t
	}
	if len(e.transports) >= 128 {
		e.dropTransports()
	}
	t := &http.Transport{
		DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
			back, pass := e.back()
			return dialSocks(ctx, back, r.user, pass, cmp.Or(r.addr, addr))
		},
		TLSClientConfig:       &tls.Config{ServerName: r.name, RootCAs: e.Roots},
		TLSHandshakeTimeout:   20 * time.Second,
		ForceAttemptHTTP2:     true,
		HTTP2:                 &http.HTTP2Config{SendPingTimeout: 20 * time.Second, PingTimeout: 10 * time.Second},
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       time.Minute,
		ExpectContinueTimeout: time.Second,
		DisableCompression:    true, // the app unpacks what it asked for itself
	}
	e.transports[r] = t
	return t
}

// handle is a request of one of the user's sites.
func (e *Engine) handle(w http.ResponseWriter, r *http.Request) {
	f, _ := r.Context().Value(flowKey{}).(flow)
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	host := r.Host
	if host == "" {
		host = cmp.Or(f.name, f.host())
	}
	in := &url.URL{Scheme: scheme, Host: host, Path: r.URL.Path, RawPath: r.URL.RawPath, RawQuery: r.URL.RawQuery, ForceQuery: r.URL.ForceQuery}
	asked := in.String()
	if r.URL.Path == "*" { // OPTIONS *
		asked = scheme + "://" + host + "/*"
	}
	x := e.store.begin(&Exchange{Method: r.Method, URL: asked, Proto: r.Proto, ReqHeader: r.Header.Clone()})
	defer e.store.finish(x)

	var ran []string
	var reqHeader, respHeader, reqBody, respBody []compiled
	out := in
	for _, c := range *e.rules.Load() {
		if !c.matches(r.Method, asked) {
			continue
		}
		ran = append(ran, c.label())
		switch c.Do {
		case DoReqHeader:
			reqHeader = append(reqHeader, c)
		case DoRespHeader:
			respHeader = append(respHeader, c)
		case DoReqBody:
			reqBody = append(reqBody, c)
		case DoRespBody:
			respBody = append(respBody, c)
		case DoMap:
			if u, err := url.Parse(c.target(asked)); err == nil && u.Host != "" && (u.Scheme == "http" || u.Scheme == "https") {
				out = u
			}
		case DoRedirect, DoMock, DoBlock:
			e.store.change(x, func(x *Exchange) { x.Rules, x.Local = ran, true })
			e.answer(w, r, x, c, c.target(asked))
			return
		}
	}

	by := route{user: f.user, addr: f.addr, name: f.name}
	moved := out != in
	if moved {
		// Another address goes its own way, unless the one the app asked
		// for is behind the exit lock: then that way or none.
		by = route{user: FreeUser}
		if strings.HasPrefix(f.user, LockedPrefix) {
			by.user = f.user
		}
	}
	e.store.change(x, func(x *Exchange) {
		x.Rules = ran
		if moved {
			x.Sent = out.String()
		}
	})

	h := w.Header()
	// The server adds these to an answer that lacks them; the site's own
	// answer is to arrive as it was.
	h["Date"], h["Content-Type"] = nil, nil

	proxy := httputil.ReverseProxy{
		Transport:     e.transport(by),
		FlushInterval: -1,
		ErrorLog:      log.New(io.Discard, "", 0),
		Rewrite: func(p *httputil.ProxyRequest) {
			o := p.Out
			o.URL = &url.URL{Scheme: out.Scheme, Host: out.Host, Path: out.Path, RawPath: out.RawPath, RawQuery: out.RawQuery, ForceQuery: out.ForceQuery}
			o.Host = out.Host
			// Bowel is no hop of the user's: what the app says of others stays.
			for _, k := range []string{"Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto"} {
				if v, ok := p.In.Header[k]; ok {
					o.Header[k] = v
				}
			}
			// gzip is what can be read here; br and zstd aren't.
			if v, ok := o.Header["Accept-Encoding"]; ok {
				if strings.Contains(strings.Join(v, ","), "gzip") {
					o.Header.Set("Accept-Encoding", "gzip")
				} else {
					o.Header.Set("Accept-Encoding", "identity")
				}
			}
			if len(respBody) > 0 {
				// "Not changed", or a part of the body, is nothing to
				// replace text in.
				for _, k := range []string{"If-None-Match", "If-Modified-Since", "If-Range", "Range"} {
					o.Header.Del(k)
				}
			}
			for _, c := range reqHeader {
				if strings.EqualFold(c.Header, "Host") {
					if c.Value != "" {
						o.Host = c.Value
					}
					continue
				}
				c.header(o.Header)
			}
			if o.Body != nil && o.Body != http.NoBody {
				if len(reqBody) > 0 {
					e.edit(x, &o.Body, o.Header, &o.ContentLength, reqBody)
				}
				o.Body = &capture{ReadCloser: o.Body, e: e, x: x}
			}
			sent := o.Header.Clone()
			if o.Host != host {
				sent.Set("Host", o.Host)
			}
			e.store.change(x, func(x *Exchange) { x.ReqHeader = sent })
		},
		ModifyResponse: func(resp *http.Response) error {
			// Over QUIC the site would get around the rules that say how it
			// is read.
			resp.Header.Del("Alt-Svc")
			for _, c := range respHeader {
				c.header(resp.Header)
			}
			if resp.StatusCode != http.StatusSwitchingProtocols {
				resp.Body = &firstByte{ReadCloser: resp.Body, s: e.store, x: x}
				if len(respBody) > 0 && r.Method != http.MethodHead && hasBody(resp) {
					e.edit(x, &resp.Body, resp.Header, &resp.ContentLength, respBody)
				}
				resp.Body = &capture{ReadCloser: resp.Body, e: e, x: x, resp: true}
			}
			e.store.change(x, func(x *Exchange) { x.Status, x.RespHeader = resp.StatusCode, resp.Header.Clone() })
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			kind := FailUpstream
			var bad *tls.CertificateVerificationError
			switch {
			case r.Context().Err() != nil:
				kind = FailClient
			case errors.As(err, &bad):
				kind = FailSiteCert
			}
			e.store.change(x, func(x *Exchange) { x.Failed, x.Error = kind, err.Error() })
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("X-Bowel-Error", kind)
			w.WriteHeader(http.StatusBadGateway)
			_, _ = io.WriteString(w, "Bowel could not get an answer from "+out.Host+": "+err.Error()+"\n")
		},
	}
	proxy.ServeHTTP(w, r)
}

// answer is a rule's own answer to r.
func (e *Engine) answer(w http.ResponseWriter, r *http.Request, x *Exchange, c compiled, to string) {
	if r.Body != nil {
		// What the app sends is still worth seeing.
		_, _ = io.Copy(io.Discard, io.LimitReader(&capture{ReadCloser: r.Body, e: e, x: x}, e.cfg.Limits.Rewrite))
	}
	h, status, body := w.Header(), http.StatusOK, []byte(nil)
	switch c.Do {
	case DoRedirect:
		status = cmp.Or(c.Status, http.StatusFound)
		h.Set("Location", to)
	case DoBlock:
		status = http.StatusForbidden
		h.Set("X-Bowel-Error", "blocked")
	case DoMock:
		status, body = cmp.Or(c.Status, http.StatusOK), []byte(c.Body)
		h.Set("Content-Type", cmp.Or(c.Type, "application/json; charset=utf-8"))
		if o := r.Header.Get("Origin"); o != "" {
			// A page asks for it from its own site, and the browser wants
			// the leave the real server would have given.
			h.Set("Access-Control-Allow-Origin", o)
			h.Set("Access-Control-Allow-Credentials", "true")
			h.Add("Vary", "Origin")
		}
	}
	if status != http.StatusNoContent && status != http.StatusNotModified {
		h.Set("Content-Length", strconv.Itoa(len(body)))
	} else {
		body = nil
	}
	e.store.change(x, func(x *Exchange) { x.Status, x.RespHeader = status, h.Clone() })
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
		e.store.keep(x, true, body)
	}
}

func hasBody(r *http.Response) bool {
	return r.Body != nil && r.Body != http.NoBody && r.ContentLength != 0 &&
		r.StatusCode != http.StatusNoContent && r.StatusCode != http.StatusNotModified
}

// edit puts what rules make of a body in its place. One that is too big, or
// packed in a way that isn't read here, or never ends, goes on as it is, and
// the record says so.
func (e *Engine) edit(x *Exchange, body *io.ReadCloser, h http.Header, length *int64, rules []compiled) {
	skip := func() { e.store.change(x, func(x *Exchange) { x.Skipped = true }) }
	limit := e.cfg.Limits.Rewrite
	enc := strings.ToLower(h.Get("Content-Encoding"))
	if IsStream(h) {
		e.store.change(x, func(x *Exchange) { x.Skipped, x.SkippedStream = true, true })
		return
	}
	if *length > limit || enc != "" && enc != "gzip" && enc != "identity" {
		skip()
		return
	}
	was := *body
	b, err := io.ReadAll(io.LimitReader(was, limit+1))
	putBack := func() {
		var rest io.Reader = was
		if err != nil {
			rest = failing{err}
		}
		*body = &joined{io.MultiReader(bytes.NewReader(b), rest), was}
		skip()
	}
	if err != nil || int64(len(b)) > limit {
		putBack()
		return
	}
	text := b
	if enc == "gzip" && len(b) > 0 {
		var ok bool
		if text, ok = gunzip(b, limit); !ok {
			putBack()
			return
		}
	}
	for _, c := range rules {
		text = c.replace(text)
	}
	was.Close()
	h.Del("Content-Encoding")
	h.Del("Content-Md5")
	h.Del("Digest")
	h.Del("Etag") // it names the body as it was
	h.Set("Content-Length", strconv.Itoa(len(text)))
	*length = int64(len(text))
	*body = io.NopCloser(bytes.NewReader(text))
}

type failing struct{ err error }

func (f failing) Read([]byte) (int, error) { return 0, f.err }

type joined struct {
	io.Reader
	io.Closer
}

// capture keeps what passes, as far as the limits go.
type capture struct {
	io.ReadCloser
	e    *Engine
	x    *Exchange
	resp bool
}

func (c *capture) Read(p []byte) (int, error) {
	n, err := c.ReadCloser.Read(p)
	if n > 0 {
		if c.resp {
			c.e.store.came(c.x, p[:n])
		} else {
			c.e.store.keep(c.x, false, p[:n])
		}
	}
	if err != nil && err != io.EOF && c.resp {
		kind := FailUpstream
		if errors.Is(err, context.Canceled) {
			kind = FailClient
		}
		c.e.store.change(c.x, func(x *Exchange) {
			if x.Failed == "" {
				x.Failed, x.Error = kind, err.Error()
			}
		})
	}
	return n, err
}
