package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// TestInterval: minutes count when set, the hours of an older file when
// not, and nothing is shorter than MinInterval.
func TestInterval(t *testing.T) {
	for _, c := range []struct {
		hours, minutes int
		want           time.Duration
	}{
		{0, 0, 0},
		{12, 0, 12 * time.Hour},
		{1, 30, 30 * time.Minute},
		{12, 30, 30 * time.Minute},
		{0, 90, 90 * time.Minute},
		{1, 5, MinInterval},
		{-3, 0, 0},
		{0, -3, 0},
	} {
		p := Provider{AutoUpdate: c.hours, AutoUpdateMinutes: c.minutes}
		if got := p.Interval(); got != c.want {
			t.Errorf("hours %d, minutes %d: %v, want %v", c.hours, c.minutes, got, c.want)
		}
		if got := p.IntervalMinutes(); got != int(c.want/time.Minute) {
			t.Errorf("hours %d, minutes %d: %d minutes", c.hours, c.minutes, got)
		}
	}
}

// TestIntervalOfOlderFile: an index saved before there were minutes reads
// as its hours, and what is saved now still has hours an older build reads.
func TestIntervalOfOlderFile(t *testing.T) {
	dir := t.TempDir()
	old := `[{"id":"a","name":"A","kind":"subscription","source":"https://sub.example/a","enabled":true,"autoUpdate":6,"updatedAt":"2026-01-02T03:04:05Z"}]`
	if err := os.WriteFile(filepath.Join(dir, "index.json"), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if p, _ := s.Get("a"); p.Interval() != 6*time.Hour || p.AutoUpdateMinutes != 0 {
		t.Fatalf("older file: %+v", p)
	}
	saved := func() map[string]any {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, "index.json"))
		if err != nil {
			t.Fatal(err)
		}
		var items []map[string]any
		if err := json.Unmarshal(b, &items); err != nil || len(items) != 1 {
			t.Fatalf("index: %v %s", err, b)
		}
		return items[0]
	}
	for _, c := range []struct {
		set            func() (Provider, error)
		hours, minutes float64
		want           time.Duration
	}{
		{func() (Provider, error) { return s.SetAutoUpdateMinutes("a", 30) }, 1, 30, 30 * time.Minute},
		{func() (Provider, error) { return s.SetAutoUpdateMinutes("a", 90) }, 2, 90, 90 * time.Minute},
		{func() (Provider, error) { return s.SetAutoUpdateMinutes("a", 1) }, 1, 15, MinInterval},
		{func() (Provider, error) { return s.SetAutoUpdate("a", 24) }, 24, 1440, 24 * time.Hour},
		{func() (Provider, error) { return s.SetAutoUpdateMinutes("a", 0) }, 0, 0, 0},
		{func() (Provider, error) { return s.SetAutoUpdate("a", -1) }, 0, 0, 0},
	} {
		p, err := c.set()
		if err != nil {
			t.Fatal(err)
		}
		m := saved()
		minutes, _ := m["autoUpdateMinutes"].(float64) // left out when off
		if p.Interval() != c.want || m["autoUpdate"] != c.hours || minutes != c.minutes {
			t.Errorf("want %v: got %v, saved hours %v minutes %v", c.want, p.Interval(), m["autoUpdate"], m["autoUpdateMinutes"])
		}
	}
	// A build without the field drops it and writes its own hours: those
	// then count.
	if _, err := s.SetAutoUpdateMinutes("a", 30); err != nil {
		t.Fatal(err)
	}
	m := saved()
	delete(m, "autoUpdateMinutes")
	m["autoUpdate"] = 12
	b, _ := json.Marshal([]map[string]any{m})
	if err := os.WriteFile(filepath.Join(dir, "index.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	s2, _ := Open(dir)
	if p, _ := s2.Get("a"); p.Interval() != 12*time.Hour {
		t.Fatalf("after an older build: %+v", p)
	}
}

// TestDueByMinutes: a subscription set to half an hour is due after half
// an hour, one whose update just failed waits before the next try, and an
// update that brings the same content says so while still counting as done.
func TestDueByMinutes(t *testing.T) {
	body, fail := "proxies:\n  - {name: a, type: direct}\n", false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail {
			http.Error(w, "no", http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	p, err := s.Add(ctx, srv.Client(), srv.URL+"/sub")
	if err != nil {
		t.Fatal(err)
	}
	if p, err = s.SetAutoUpdateMinutes(p.ID, 30); err != nil {
		t.Fatal(err)
	}
	at := p.UpdatedAt
	if got := s.Due(at.Add(29 * time.Minute)); len(got) != 0 {
		t.Fatalf("due after 29 minutes: %v", got)
	}
	if got := s.Due(at.Add(30 * time.Minute)); !slices.Equal(got, []string{p.ID}) {
		t.Fatalf("due after 30 minutes: %v", got)
	}

	// The same content: not changed, the file as it was, and not due again.
	before, _ := os.Stat(s.Path(p.ID))
	time.Sleep(10 * time.Millisecond)
	q, changed, err := s.UpdateChanged(ctx, srv.Client(), p.ID)
	if err != nil || changed {
		t.Fatalf("same content: changed %v, err %v", changed, err)
	}
	if after, _ := os.Stat(s.Path(p.ID)); !after.ModTime().Equal(before.ModTime()) {
		t.Fatal("the same content was written again")
	}
	if !q.UpdatedAt.After(at) {
		t.Fatalf("the update's time was not recorded: %v, was %v", q.UpdatedAt, at)
	}
	if got := s.Due(at.Add(30 * time.Minute)); len(got) != 0 {
		t.Fatalf("due right after an update: %v", got)
	}

	// Other content: changed, and stored.
	body = "proxies:\n  - {name: b, type: direct}\n"
	if _, changed, err = s.UpdateChanged(ctx, srv.Client(), p.ID); err != nil || !changed {
		t.Fatalf("other content: changed %v, err %v", changed, err)
	}
	if b, _ := s.Content(p.ID); string(b) != body {
		t.Fatalf("content %q", b)
	}

	// A failure: not changed, and left alone for a while though it is due.
	fail = true
	if _, changed, err = s.UpdateChanged(ctx, srv.Client(), p.ID); err == nil || changed {
		t.Fatalf("failure: changed %v, err %v", changed, err)
	}
	now := time.Now()
	if got := s.Due(now.Add(time.Hour)); !slices.Equal(got, []string{p.ID}) {
		t.Fatalf("due an hour after a failure: %v", got)
	}
	// With its last update a day old it is due at any time: only the
	// failure holds it back.
	if _, err := s.update(p.ID, func(p *Provider) { p.UpdatedAt = now.Add(-24 * time.Hour) }); err != nil {
		t.Fatal(err)
	}
	if got := s.Due(now.Add(time.Minute)); len(got) != 0 {
		t.Fatalf("tried again a minute after a failure: %v", got)
	}
	if got := s.Due(now.Add(retryAfter + time.Minute)); !slices.Equal(got, []string{p.ID}) {
		t.Fatalf("not tried again after %v: %v", retryAfter, got)
	}
	fail = false
	if _, _, err = s.UpdateChanged(ctx, srv.Client(), p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.update(p.ID, func(p *Provider) { p.UpdatedAt = now.Add(-24 * time.Hour) }); err != nil {
		t.Fatal(err)
	}
	if got := s.Due(now.Add(time.Minute)); !slices.Equal(got, []string{p.ID}) {
		t.Fatalf("a success did not clear the failure: %v", got)
	}
}
