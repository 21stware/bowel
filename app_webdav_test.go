package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/oboo/moho/internal/backup"
)

func TestValidateWebdavURL(t *testing.T) {
	ok := []string{
		"https://dav.jianguoyun.com/dav",
		"https://dav.example.com",
		"http://127.0.0.1:8080/dav", // loopback may be plain
		"http://localhost/dav",
	}
	for _, u := range ok {
		if err := validateWebdavURL(u); err != nil {
			t.Errorf("validateWebdavURL(%q) = %v, want nil", u, err)
		}
	}
	bad := []string{
		"http://dav.example.com/dav", // plain http to a remote host
		"http://127.example.com/dav", // a name starting with 127. is not loopback
		"ftp://dav.example.com",
		"dav.example.com", // no scheme -> no host
		"",
	}
	for _, u := range bad {
		if err := validateWebdavURL(u); err == nil {
			t.Errorf("validateWebdavURL(%q) = nil, want an error", u)
		}
	}
}

func TestWebdavURL(t *testing.T) {
	c := webdavConfig{URL: "https://dav.example.com/dav/", Dir: "/bowel/"}
	got, err := webdavURL(c, "latest.bowel")
	if err != nil {
		t.Fatalf("webdavURL: %v", err)
	}
	if want := "https://dav.example.com/dav/bowel/latest.bowel"; got != want {
		t.Fatalf("webdavURL = %q, want %q", got, want)
	}
	c.Dir = ""
	got, err = webdavURL(c, "")
	if err != nil {
		t.Fatalf("webdavURL root: %v", err)
	}
	if want := "https://dav.example.com/dav"; got != want {
		t.Fatalf("webdavURL root = %q, want %q", got, want)
	}
	// ".." in the folder is dropped, so it cannot climb out of /dav.
	c = webdavConfig{URL: "https://dav.example.com/dav", Dir: "../../etc"}
	got, err = webdavURL(c, "x")
	if err != nil {
		t.Fatalf("webdavURL traversal: %v", err)
	}
	if want := "https://dav.example.com/dav/etc/x"; got != want {
		t.Fatalf("webdavURL traversal = %q, want %q", got, want)
	}
}

// TestWebdavPutGet checks the requests against a tiny in-memory server:
// MKCOL succeeds, a PUT is readable back with GET, and a missing file is an
// error.
func TestWebdavPutGet(t *testing.T) {
	var mu sync.Mutex
	files := map[string][]byte{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimPrefix(r.URL.Path, "/")
		switch r.Method {
		case "MKCOL":
			w.WriteHeader(http.StatusCreated)
		case http.MethodPut:
			b, _ := io.ReadAll(r.Body)
			mu.Lock()
			files[key] = b
			mu.Unlock()
			w.WriteHeader(http.StatusCreated)
		case http.MethodGet:
			mu.Lock()
			d, ok := files[key]
			mu.Unlock()
			if !ok {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write(d)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer srv.Close()

	cl := srv.Client()
	c := webdavConfig{URL: srv.URL, Dir: "bowel"}
	payload := []byte("hello backup")
	if err := webdavPut(cl, c, "x.bowel", payload); err != nil {
		t.Fatalf("put: %v", err)
	}
	got, err := webdavGet(cl, c, "x.bowel")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if string(got) != string(payload) {
		t.Fatalf("roundtrip got %q", got)
	}
	if _, err := webdavGet(cl, c, "missing.bowel"); err == nil {
		t.Fatal("getting a missing file should fail")
	}
}

// TestWebdavRedirectNotFollowed checks the production client policy: a 3xx
// on PUT is not followed, so the redirect target gets no request and the
// upload fails.
func TestWebdavRedirectNotFollowed(t *testing.T) {
	var targetHits int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&targetHits, 1)
		w.WriteHeader(http.StatusCreated)
	}))
	defer target.Close()
	var putHits int32
	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "MKCOL" {
			w.WriteHeader(http.StatusCreated)
			return
		}
		if r.Method == http.MethodPut {
			atomic.AddInt32(&putHits, 1)
		}
		w.Header().Set("Location", target.URL+"/elsewhere")
		w.WriteHeader(http.StatusFound) // 302
	}))
	defer redirector.Close()

	app := &App{} // a.http is nil -> DefaultTransport, but the no-redirect policy is ours
	if err := webdavPut(app.davClient(), webdavConfig{URL: redirector.URL, Dir: "bowel"}, "x.bowel", []byte("data")); err == nil {
		t.Fatal("a redirect on PUT should be an error")
	}
	if n := atomic.LoadInt32(&putHits); n != 1 {
		t.Fatalf("redirector received %d PUTs, want 1 (the upload must actually be attempted)", n)
	}
	if n := atomic.LoadInt32(&targetHits); n != 0 {
		t.Fatalf("redirect target received %d requests, want 0", n)
	}
}

// TestBackupEncodeDecodeSealed checks that a bundle sealed with a password
// is sealed on disk and reads back with the same password only.
func TestBackupEncodeDecodeSealed(t *testing.T) {
	b := backup.Bundle{
		Manifest: backup.Manifest{Version: "test", OS: "windows", CreatedAt: time.Now().UTC()},
		Settings: []byte(`{"language":"zh"}`),
	}
	data, err := backup.Encode(b, "pw")
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if !backup.Sealed(data) {
		t.Fatal("a password should seal the file")
	}
	if _, err := backup.Decode(data, ""); err != backup.ErrNeedPassword {
		t.Fatalf("decode without password = %v, want ErrNeedPassword", err)
	}
	if _, err := backup.Decode(data, "wrong"); err != backup.ErrWrongPassword {
		t.Fatalf("decode wrong password = %v, want ErrWrongPassword", err)
	}
	rb, err := backup.Decode(data, "pw")
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if string(rb.Settings) != `{"language":"zh"}` {
		t.Fatalf("settings roundtrip = %q", rb.Settings)
	}
}
