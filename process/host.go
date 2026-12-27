// Copyright (c) 2026 Willingforce LLC
// SPDX-License-Identifier: GPL-3.0-only OR PolyForm-Noncommercial-1.0.0

package process

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

const (
	// SetupName is the file an app leaves a Setup in for a host in another
	// program, in the folder the two share.
	SetupName = "process.json"
	// SocketName is where that host is reached, in the same folder. It is
	// short because the folder's path on a phone is long, and a socket's
	// may have no more than 103 bytes.
	SocketName = "p.sock"
)

// Setup is what a host is to run.
type Setup struct {
	Config
	// Decrypt has HTTPS read, with the authority kept in the host's folder.
	// Without it HTTPS goes through as it is.
	Decrypt bool `json:"decrypt,omitempty"`
}

// Host runs the engine a setup asks for, and keeps what was recorded from
// one engine to the next.
type Host struct {
	dir   string // where the authority is
	store *store

	mu  sync.Mutex
	e   *Engine
	cfg Setup
	ctl func() // ends Serve
}

// NewHost is a host that runs nothing yet. dir is where the authority is
// kept.
func NewHost(dir string) *Host { return &Host{dir: dir, store: &store{}} }

// Apply makes the host run what s says; nil runs nothing. An engine that
// listens where s wants it goes on with its connections. The address it
// listens at is returned: s may leave the port to the system. Without the
// authority it runs all the same, for the core sends the sites here
// whatever happens: HTTPS goes through as it is, and the error says why.
func (h *Host) Apply(s *Setup) (addr string, err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if s == nil {
		h.end()
		return "", nil
	}
	var ca *CA
	if s.Decrypt {
		ca, err = LoadCA(h.dir)
	}
	if h.e != nil && (h.cfg.Listen == s.Listen || h.e.Addr().String() == s.Listen) && h.cfg.Pass == s.Pass {
		h.e.SetBack(s.Back, s.BackPass)
		if old := h.e.ca.Load(); old == nil || ca == nil || !old.Cert.Equal(ca.Cert) {
			h.e.SetCA(ca) // the same one has its sites' certificates made already
		}
		_ = h.e.SetRules(s.Rules)
		h.cfg = *s
		return h.e.Addr().String(), err
	}
	h.end()
	e := New(s.Config, ca)
	h.store.limit(e.cfg.Limits)
	e.store = h.store
	if err := e.Start(); err != nil {
		return "", err
	}
	h.e, h.cfg = e, *s
	return e.Addr().String(), err
}

func (h *Host) end() {
	if h.e != nil {
		h.e.Close()
		h.e = nil
	}
}

// Load is Apply with the setup in the host's folder; without one the host
// runs nothing.
func (h *Host) Load() error {
	b, err := os.ReadFile(filepath.Join(h.dir, SetupName))
	if errors.Is(err, fs.ErrNotExist) {
		_, err = h.Apply(nil)
		return err
	}
	if err != nil {
		return err
	}
	var s Setup
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	_, err = h.Apply(&s)
	return err
}

// WriteSetup leaves s for a host with the folder dir to Load; nil takes it
// away.
func WriteSetup(dir string, s *Setup) error {
	path := filepath.Join(dir, SetupName)
	if s == nil {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path+".tmp", b, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

// ReadSetup is the setup left in dir.
func ReadSetup(dir string) (s Setup, err error) {
	b, err := os.ReadFile(filepath.Join(dir, SetupName))
	if err != nil {
		return s, err
	}
	return s, json.Unmarshal(b, &s)
}

// Close ends the engine and what Serve started.
func (h *Host) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.end()
	if h.ctl != nil {
		h.ctl()
		h.ctl = nil
	}
}

// NetworkChanged is the engine's, if one runs.
func (h *Host) NetworkChanged() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.e != nil {
		h.e.NetworkChanged()
	}
}

// Running says whether an engine runs.
func (h *Host) Running() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.e != nil
}

// Page is the newest n exchanges. With the gen of the page before, a page
// where nothing changed has no list.
func (h *Host) Page(gen int64, n int) (Page, error) { return h.store.page(gen, n), nil }

// Exchange is one of them, whole.
func (h *Host) Exchange(id int64) (Detail, error) { return h.store.detail(id) }

// Clear forgets the exchanges.
func (h *Host) Clear() error { h.store.clear(); return nil }
