// Copyright (c) 2026 Willingforce LLC
// SPDX-License-Identifier: GPL-3.0-only OR PolyForm-Noncommercial-1.0.0

package process

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// Control is what an app does with a host: its own, or one in another
// program (Client).
type Control interface {
	Page(gen int64, n int) (Page, error)
	Exchange(id int64) (Detail, error)
	Clear() error
}

var (
	_ Control = (*Host)(nil)
	_ Control = (*Client)(nil)
)

// Serve lets other programs of this user control h over the unix socket
// SocketName in its folder, until h is closed.
func (h *Host) Serve() error {
	path := filepath.Join(h.dir, SocketName)
	_ = os.Remove(path)
	ln, err := net.Listen("unix", path)
	if err != nil {
		return err
	}
	_ = os.Chmod(path, 0o600)
	s := &http.Server{Handler: h.controls(), ReadHeaderTimeout: 10 * time.Second}
	h.mu.Lock()
	h.ctl = func() { s.Close() }
	h.mu.Unlock()
	go func() { _ = s.Serve(ln) }()
	return nil
}

func (h *Host) controls() http.Handler {
	mux := http.NewServeMux()
	reply := func(w http.ResponseWriter, v any, err error) {
		if err != nil {
			code := http.StatusBadRequest
			if err == ErrGone {
				code = http.StatusNotFound
			}
			http.Error(w, err.Error(), code)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	num := func(s string) int64 { n, _ := strconv.ParseInt(s, 10, 64); return n }
	mux.HandleFunc("GET /exchanges", func(w http.ResponseWriter, r *http.Request) {
		p, err := h.Page(num(r.FormValue("gen")), int(num(r.FormValue("n"))))
		reply(w, p, err)
	})
	mux.HandleFunc("GET /exchanges/{id}", func(w http.ResponseWriter, r *http.Request) {
		d, err := h.Exchange(num(r.PathValue("id")))
		reply(w, d, err)
	})
	mux.HandleFunc("DELETE /exchanges", func(w http.ResponseWriter, r *http.Request) { reply(w, true, h.Clear()) })
	mux.HandleFunc("POST /load", func(w http.ResponseWriter, r *http.Request) { reply(w, true, h.Load()) })
	return mux
}

// Client controls the host in another program.
type Client struct{ http http.Client }

// NewClient is a client of the host with the folder dir, which need not run
// yet.
func NewClient(dir string) *Client {
	path := filepath.Join(dir, SocketName)
	return &Client{http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", path)
		},
		MaxIdleConnsPerHost: 1, IdleConnTimeout: 30 * time.Second,
	}}}
}

func (c *Client) do(method, path string, body, out any) error {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, "http://engine"+path, r)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return ErrGone
	case resp.StatusCode != http.StatusOK:
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("%s: %s", resp.Status, bytes.TrimSpace(b))
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (c *Client) Page(gen int64, n int) (p Page, err error) {
	err = c.do(http.MethodGet, fmt.Sprintf("/exchanges?gen=%d&n=%d", gen, n), nil, &p)
	return p, err
}

func (c *Client) Exchange(id int64) (d Detail, err error) {
	err = c.do(http.MethodGet, fmt.Sprintf("/exchanges/%d", id), nil, &d)
	return d, err
}

func (c *Client) Clear() error {
	var ok bool
	return c.do(http.MethodDelete, "/exchanges", nil, &ok)
}

// Load has the host read its setup again (WriteSetup).
func (c *Client) Load() error {
	var ok bool
	return c.do(http.MethodPost, "/load", nil, &ok)
}
