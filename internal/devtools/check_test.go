package devtools

import (
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestParseCurl(t *testing.T) {
	for _, c := range []struct {
		in       string
		ip       string
		port, cd int
		ok       bool
	}{
		{"127.0.0.1 7899 204\n", "127.0.0.1", 7899, 204, true},
		{" 0 000\n", "", 0, 0, true},
		{"garbage", "", 0, 0, false},
	} {
		ip, port, code, ok := parseCurl(c.in)
		if ip != c.ip || port != c.port || code != c.cd || ok != c.ok {
			t.Errorf("%q: %q %d %d %v", c.in, ip, port, code, ok)
		}
	}
}

func TestParseConnected(t *testing.T) {
	trace := "12:00:00.000 http.c:845  == Info: Uses proxy env variable https_proxy == 'http://127.0.0.1:7899'\n" +
		"12:00:00.001 http.c:845  == Info:   Trying 127.0.0.1:7899...\n" +
		"12:00:00.002 http.c:845  == Info: Connected to 127.0.0.1 (127.0.0.1) port 7899\n" +
		"12:00:00.300 http.c:845  == Info: Connected to github.com (140.82.112.3) port 443\n"
	if ip, port, ok := parseConnected(trace); ip != "127.0.0.1" || port != 7899 || !ok {
		t.Errorf("%q %d %v", ip, port, ok)
	}
	// A libcurl that names only what it tries.
	trace = "== Info:   Trying [::1]:7899...\n== Info:   Trying 127.0.0.1:7899...\n== Info: CONNECT: no ALPN negotiated\n== Info: Establishing HTTP proxy tunnel to github.com:443\n"
	if ip, port, ok := parseConnected(trace); ip != "127.0.0.1" || port != 7899 || !ok {
		t.Errorf("%q %d %v", ip, port, ok)
	}
	trace = "== Info: Established connection to github.com (140.82.112.3 port 443) from 10.0.0.2 port 5000\n"
	if ip, port, ok := parseConnected(trace); ip != "140.82.112.3" || port != 443 || !ok {
		t.Errorf("%q %d %v", ip, port, ok)
	}
	if _, _, ok := parseConnected("== Info:   Trying 127.0.0.1:7899...\nfatal: unable to access"); ok {
		t.Error("found a connection in none")
	}
}

func TestParseSSH(t *testing.T) {
	out := "debug1: Executing proxy command: exec nc -X 5 -x 127.0.0.1:7899 github.com 22\n" +
		"debug1: Remote protocol version 2.0, remote software version babeld-1\n" +
		"git@github.com: Permission denied (publickey).\n"
	if p, b := parseSSH(out); p != "exec nc -X 5 -x 127.0.0.1:7899 github.com 22" || !b {
		t.Errorf("%q %v", p, b)
	}
	if p, b := parseSSH("debug1: Connecting to github.com [140.82.112.3] port 22.\n"); p != "" || b {
		t.Errorf("%q %v", p, b)
	}
}

func TestJudgeConn(t *testing.T) {
	o := Options{Port: 7899}
	for _, c := range []struct {
		ip     string
		port   int
		worked bool
		want   string
	}{
		{"127.0.0.1", 7899, true, CheckOK},
		{"::1", 7899, true, CheckOK},
		{"127.0.0.1", 7899, false, CheckFailed},
		{"104.16.1.1", 443, true, CheckDirect},
		{"127.0.0.1", 1080, true, CheckElsewhere},
	} {
		if got := o.judgeConn("x", c.ip, c.port, c.worked, "d"); got.Result != c.want {
			t.Errorf("%s:%d %v: %q", c.ip, c.port, c.worked, got.Result)
		}
	}
}

// Colima's daemon, faked on its socket: its proxy, and whether the
// registry answered through it.
func TestDockerdCheck(t *testing.T) {
	applies(t)
	home, err := os.MkdirTemp("/tmp", "bw") // a socket's path is short
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(home) })
	o := Options{Home: home, Port: 7899}
	sock := o.dockerSocket()
	if err := os.MkdirAll(filepath.Dir(sock), 0o700); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	proxy, registry := "http://192.168.5.2:7899", http.StatusOK
	set := func(p string, r int) { mu.Lock(); proxy, registry = p, r; mu.Unlock() }
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.URL.Path == "/info":
			w.Write([]byte(`{"HTTPProxy":"` + proxy + `"}`))
		case strings.HasPrefix(r.URL.Path, "/distribution/docker.io/library/hello-world"):
			w.WriteHeader(registry)
			w.Write([]byte(`{"message":"no route"}`))
		default:
			http.NotFound(w, r)
		}
	})}
	go srv.Serve(l)
	t.Cleanup(func() { srv.Close() })
	ctx := context.Background()
	if c := Test(ctx, o, Dockerd); c.Result != CheckOK || c.Via != "http://192.168.5.2:7899" {
		t.Errorf("%+v", c)
	}
	set("http://192.168.5.2:7899", http.StatusInternalServerError)
	if c := Test(ctx, o, Dockerd); c.Result != CheckFailed || !strings.Contains(c.Detail, "no route") {
		t.Errorf("%+v", c)
	}
	set("http://192.168.5.2:1080", http.StatusOK)
	if c := Test(ctx, o, Dockerd); c.Result != CheckElsewhere {
		t.Errorf("%+v", c)
	}
	set("", http.StatusOK)
	if c := Test(ctx, o, Dockerd); c.Result != CheckDirect {
		t.Errorf("%+v", c)
	}
	srv.Close()
	if c := Test(ctx, o, Dockerd); c.Result != CheckCannot {
		t.Errorf("%+v", c)
	}
}
