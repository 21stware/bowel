// Copyright (c) 2026 Willingforce LLC
// SPDX-License-Identifier: GPL-3.0-only OR PolyForm-Noncommercial-1.0.0

package process

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// Where an exchange failed.
const (
	FailCert     = "cert"     // the app didn't take Bowel's certificate
	FailUpstream = "upstream" // the site could not be reached
	FailSiteCert = "siteCert" // the site's own certificate is not to be trusted
	FailClient   = "client"   // the app hung up first
)

// Exchange is one request and what came of it.
type Exchange struct {
	ID     int64     `json:"id"`
	Start  time.Time `json:"start"`
	Millis int64     `json:"ms"` // until the last byte; 0 while it goes on
	Done   bool      `json:"done"`
	// FirstByte is when the first byte of the site's answer came, its
	// header aside, in ms after Start; 0 while none has.
	FirstByte int64 `json:"firstByteMs,omitempty"`

	Method string `json:"method,omitempty"`
	URL    string `json:"url"`            // as the app asked
	Sent   string `json:"sent,omitempty"` // where it went instead, by a rule
	Proto  string `json:"proto,omitempty"`
	Status int    `json:"status,omitempty"`

	ReqHeader  http.Header `json:"reqHeader,omitempty"`
	RespHeader http.Header `json:"respHeader,omitempty"`
	ReqSize    int64       `json:"reqSize"`
	RespSize   int64       `json:"respSize"`
	// ReqKept and RespKept say how much of the bodies is kept to look at.
	ReqKept  int64 `json:"reqKept,omitempty"`
	RespKept int64 `json:"respKept,omitempty"`

	Rules  []string `json:"rules,omitempty"` // the names of those that ran
	Local  bool     `json:"local,omitempty"` // answered by a rule, nothing was sent
	Failed string   `json:"failed,omitempty"`
	Error  string   `json:"error,omitempty"`
	// Skipped says a rule left a body as it was, because it was too big or
	// packed in a way that isn't read here, or for SkippedStream's reason.
	Skipped bool `json:"skipped,omitempty"`
	// SkippedStream says that it was because the body is a stream: it has no
	// end to wait for.
	SkippedStream bool `json:"skippedStream,omitempty"`
	// Raw says the connection was passed on unread: not HTTP, or TLS that
	// isn't decrypted.
	Raw bool `json:"raw,omitempty"`

	req, resp []byte
	marks     []Mark // of resp, when it is a stream
}

// Host is the site's name.
func (x *Exchange) Host() string {
	_, rest, _ := strings.Cut(x.URL, "://")
	host, _, _ := strings.Cut(rest, "/")
	return host
}

// store keeps the last exchanges, in memory alone: what was decrypted is
// written nowhere, and is gone with the program.
type store struct {
	mu     sync.Mutex
	list   []*Exchange // oldest first
	next   int64
	gen    int64 // counts changes
	bytes  int64 // of the bodies kept
	limits Limits
}

// Limits say how much is kept to look at.
type Limits struct {
	Exchanges int   `json:"exchanges"`
	Body      int64 `json:"body"`  // of one body
	Total     int64 `json:"total"` // of all bodies together
	// Rewrite is the biggest body a rule changes: it is read whole first.
	Rewrite int64 `json:"rewrite"`
}

func (l *Limits) fill() {
	def := func(v *int64, d int64) {
		if *v <= 0 {
			*v = d
		}
	}
	if l.Exchanges <= 0 {
		l.Exchanges = 1000
	}
	def(&l.Body, 1<<20)
	def(&l.Total, 64<<20)
	def(&l.Rewrite, 8<<20)
}

// limit changes how much is kept from now on.
func (s *store) limit(l Limits) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.limits = l
}

func (s *store) begin(x *Exchange) *Exchange {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.next++
	s.gen++
	x.ID = s.next
	if x.Start.IsZero() {
		x.Start = time.Now()
	}
	s.list = append(s.list, x)
	for len(s.list) > s.limits.Exchanges {
		s.dropBodies(s.list[0])
		s.list[0] = nil
		s.list = s.list[1:]
	}
	return x
}

// change edits x under the lock its readers hold.
func (s *store) change(x *Exchange, fn func(x *Exchange)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(x)
	s.gen++
}

func (s *store) finish(x *Exchange) {
	s.change(x, func(x *Exchange) {
		if !x.Done {
			x.Done, x.Millis = true, x.sinceStart()
		}
	})
}

func (s *store) dropBodies(x *Exchange) {
	s.bytes -= int64(len(x.req) + len(x.resp))
	x.req, x.resp, x.ReqKept, x.RespKept, x.marks = nil, nil, 0, 0, nil
}

// keep adds p to one of x's bodies, as far as the limits go. The oldest
// bodies give way to it.
func (s *store) keep(x *Exchange, resp bool, p []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.add(x, resp, p)
}

// came is keep for what came of the site's answer just now.
func (s *store) came(x *Exchange, p []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.add(x, true, p)
	s.mark(x, x.sinceStart())
}

// add is keep, s.mu held.
func (s *store) add(x *Exchange, resp bool, p []byte) {
	s.gen++
	body, kept, size := &x.req, &x.ReqKept, &x.ReqSize
	if resp {
		body, kept, size = &x.resp, &x.RespKept, &x.RespSize
	}
	*size += int64(len(p))
	n := min(int64(len(p)), s.limits.Body-int64(len(*body)))
	if n <= 0 || s.gone(x) {
		return
	}
	*body = append(*body, p[:n]...)
	*kept = int64(len(*body))
	s.bytes += n
	for _, old := range s.list {
		if s.bytes <= s.limits.Total {
			break
		}
		s.dropBodies(old)
	}
}

// gone says whether x is no longer in the list: its bodies would be counted
// and never given back.
func (s *store) gone(x *Exchange) bool {
	return len(s.list) == 0 || x.ID < s.list[0].ID
}

// Page is some of the exchanges, the newest first.
type Page struct {
	// Gen changes whenever anything does: the same, nothing did.
	Gen   int64      `json:"gen"`
	Total int        `json:"total"`
	List  []Exchange `json:"list"`
}

// page is the newest n exchanges, without their headers: a list shows none.
func (s *store) page(gen int64, n int) Page {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := Page{Gen: s.gen, Total: len(s.list)}
	if gen == s.gen && gen != 0 {
		return p
	}
	for _, x := range slices.Backward(s.list) {
		if len(p.List) == n {
			break
		}
		c := *x
		c.ReqHeader, c.RespHeader, c.req, c.resp, c.marks = nil, nil, nil, nil, nil
		c.Rules = slices.Clone(x.Rules)
		p.List = append(p.List, c)
	}
	return p
}

func (s *store) one(id int64) (Exchange, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, x := range s.list {
		if x.ID == id {
			c := *x
			c.ReqHeader, c.RespHeader = x.ReqHeader.Clone(), x.RespHeader.Clone()
			c.Rules = slices.Clone(x.Rules)
			c.req, c.resp, c.marks = slices.Clone(x.req), slices.Clone(x.resp), slices.Clone(x.marks)
			return c, true
		}
	}
	return Exchange{}, false
}

func (s *store) clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.list, s.bytes = nil, 0
	s.gen++
}

// Body is what is kept of one of x's bodies, unpacked where it came packed.
// whole is false when only its beginning is there.
func (x *Exchange) Body(resp bool) (b []byte, whole bool) {
	raw, h, size := x.req, x.ReqHeader, x.ReqSize
	if resp {
		raw, h, size = x.resp, x.RespHeader, x.RespSize
	}
	whole = int64(len(raw)) == size
	if strings.EqualFold(h.Get("Content-Encoding"), "gzip") {
		if out, ok := gunzip(raw, 16<<20); len(out) > 0 || ok {
			return out, whole && ok
		}
	}
	return raw, whole
}

// gunzip unpacks b as far as it goes, and to at most limit bytes: a small
// answer can hold a great many zeros. ok is false for one cut short.
func gunzip(b []byte, limit int64) (out []byte, ok bool) {
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, false
	}
	var buf bytes.Buffer
	n, err := io.Copy(&buf, io.LimitReader(z, limit+1))
	if n > limit {
		return buf.Bytes()[:limit], false
	}
	return buf.Bytes(), err == nil || errors.Is(err, io.EOF)
}
