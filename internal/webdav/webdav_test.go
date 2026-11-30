package webdav

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestValidateURL(t *testing.T) {
	ok := []string{"https://dav.example.com/dav", "http://127.0.0.1:8080/dav", "http://localhost/x"}
	bad := []string{"ftp://x/y", "http://example.com/dav", "https://user:pass@x/y", "not a url"}
	for _, s := range ok {
		if err := ValidateURL(s); err != nil {
			t.Errorf("ValidateURL(%q) = %v, want nil", s, err)
		}
	}
	for _, s := range bad {
		if err := ValidateURL(s); err == nil {
			t.Errorf("ValidateURL(%q) = nil, want error", s)
		}
	}
}

func TestPutGetRoundtrip(t *testing.T) {
	store := map[string][]byte{}
	var sawAuth bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, ok := r.BasicAuth(); ok && u == "u" && p == "p" {
			sawAuth = true
		}
		switch r.Method {
		case "MKCOL":
			w.WriteHeader(http.StatusCreated)
		case http.MethodPut:
			b, _ := io.ReadAll(r.Body)
			store[r.URL.Path] = b
			w.WriteHeader(http.StatusCreated)
		case http.MethodGet:
			b, ok := store[r.URL.Path]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = w.Write(b)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer srv.Close()

	c := Config{URL: srv.URL, User: "u", Password: "p", Dir: "bowel"}
	cl := Client(nil)
	payload := []byte("hello-bowel")
	if err := Put(cl, c, "latest.bowel", payload); err != nil {
		t.Fatalf("Put: %v", err)
	}
	got, err := Get(cl, c, "latest.bowel")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if string(got) != string(payload) {
		t.Fatalf("roundtrip = %q", got)
	}
	if !sawAuth {
		t.Fatal("basic auth not sent")
	}
}

func TestNoRedirect(t *testing.T) {
	var targetHit bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetHit = true
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()
	var puts int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			puts++
			w.Header().Set("Location", target.URL+"/elsewhere")
			w.WriteHeader(http.StatusTemporaryRedirect)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()

	c := Config{URL: srv.URL, Dir: "bowel"}
	err := Put(Client(nil), c, "x.bowel", []byte("d"))
	if err == nil {
		t.Fatal("Put should fail on a 307")
	}
	if targetHit {
		t.Fatal("a redirect was followed")
	}
	if puts != 1 {
		t.Fatalf("PUT sent %d times", puts)
	}
}

func TestListAndDelete(t *testing.T) {
	var deleted []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "PROPFIND":
			if r.Header.Get("Depth") != "1" {
				t.Errorf("Depth = %q, want 1", r.Header.Get("Depth"))
			}
			w.Header().Set("Content-Type", "application/xml; charset=utf-8")
			w.WriteHeader(http.StatusMultiStatus)
			_, _ = io.WriteString(w, `<?xml version="1.0" encoding="utf-8"?>
<D:multistatus xmlns:D="DAV:">
  <D:response><D:href>/dav/bowel/</D:href>
    <D:propstat><D:prop><D:resourcetype><D:collection/></D:resourcetype></D:prop></D:propstat></D:response>
  <D:response><D:href>/dav/bowel/bowel-20260101-000000.000000000.bowel</D:href>
    <D:propstat><D:prop><D:resourcetype/></D:prop></D:propstat></D:response>
  <D:response><D:href>/dav/bowel/latest.bowel</D:href>
    <D:propstat><D:prop><D:resourcetype/></D:prop></D:propstat></D:response>
  <D:response><D:href>/dav/bowel/sub%20folder/</D:href>
    <D:propstat><D:prop><D:resourcetype><D:collection/></D:resourcetype></D:prop></D:propstat></D:response>
</D:multistatus>`)
		case http.MethodDelete:
			deleted = append(deleted, r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer srv.Close()
	c := Config{URL: srv.URL + "/dav", Dir: "bowel"}
	cl := Client(srv.Client().Transport)
	names, err := List(cl, c)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	want := []string{"bowel-20260101-000000.000000000.bowel", "latest.bowel"}
	if len(names) != len(want) {
		t.Fatalf("List = %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("List = %v, want %v", names, want)
		}
	}
	// A file that is gone is what was asked for, not an error.
	if err := Delete(cl, c, "latest.bowel"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if len(deleted) != 1 || deleted[0] != "/dav/bowel/latest.bowel" {
		t.Fatalf("deleted = %v", deleted)
	}
}
