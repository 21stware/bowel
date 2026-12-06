package nearby

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/oboo/moho/internal/backup"
)

func bundle(t *testing.T) []byte {
	t.Helper()
	data, err := backup.Encode(backup.Bundle{Settings: []byte(`{}`)}, "")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// serve starts s on loopback and returns its address.
func serve(t *testing.T, s *Server) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: s.Handler()}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	return ln.Addr().String()
}

var me = Device{ID: "a1", Name: "oboo 的 MacBook Pro", Kind: KindMac}

func TestHello(t *testing.T) {
	addr := serve(t, &Server{Self: func() Device { return Device{ID: "tv", Name: "客厅电视", Kind: KindTV} }})
	d, err := Hello(context.Background(), addr)
	if err != nil {
		t.Fatal(err)
	}
	if d.ID != "tv" || d.Name != "客厅电视" || d.Addr != addr {
		t.Fatalf("hello = %+v", d)
	}
}

func TestOfferAnswers(t *testing.T) {
	for _, want := range []Answer{Merge, Overwrite, Reject} {
		var got Offer
		addr := serve(t, &Server{Receive: func(ctx context.Context, o Offer) (Answer, error) { got = o; return want, nil }})
		a, err := Send(context.Background(), addr, me, bundle(t), ViaQR)
		if err != nil || a != want {
			t.Fatalf("send = %v, %v; want %v", a, err, want)
		}
		if got.From.Name != me.Name || got.From.Addr != "127.0.0.1" || got.Via != ViaQR || string(got.Decoded.Settings) != "{}" {
			t.Fatalf("offer = %+v", got)
		}
	}
}

func TestOfferImportFailed(t *testing.T) {
	addr := serve(t, &Server{Receive: func(ctx context.Context, o Offer) (Answer, error) {
		return Overwrite, errors.New("core would not start")
	}})
	a, err := Send(context.Background(), addr, me, bundle(t), ViaList)
	if a != Failed || err == nil {
		t.Fatalf("send = %v, %v", a, err)
	}
}

func TestOfferExpires(t *testing.T) {
	addr := serve(t, &Server{Timeout: 50 * time.Millisecond, Receive: func(ctx context.Context, o Offer) (Answer, error) {
		<-ctx.Done()
		return "", ctx.Err()
	}})
	a, err := Send(context.Background(), addr, me, bundle(t), ViaList)
	if err != nil || a != Expired {
		t.Fatalf("send = %v, %v", a, err)
	}
}

func TestOfferWithdrawn(t *testing.T) {
	gone := make(chan struct{})
	addr := serve(t, &Server{Receive: func(ctx context.Context, o Offer) (Answer, error) {
		<-ctx.Done()
		close(gone)
		return "", ctx.Err()
	}})
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(50 * time.Millisecond); cancel() }()
	if _, err := Send(ctx, addr, me, bundle(t), ViaList); !errors.Is(err, context.Canceled) {
		t.Fatalf("send err = %v", err)
	}
	select {
	case <-gone:
	case <-time.After(2 * time.Second):
		t.Fatal("the receiver never heard the offer was withdrawn")
	}
}

func TestOneOfferAtATime(t *testing.T) {
	held := make(chan struct{})
	release := make(chan struct{})
	addr := serve(t, &Server{Receive: func(ctx context.Context, o Offer) (Answer, error) {
		close(held)
		<-release
		return Reject, nil
	}})
	go Send(context.Background(), addr, me, bundle(t), ViaList)
	<-held
	a, err := Send(context.Background(), addr, me, bundle(t), ViaList)
	close(release)
	if err != nil || a != Busy {
		t.Fatalf("second send = %v, %v", a, err)
	}
}

func TestBadBundle(t *testing.T) {
	called := false
	addr := serve(t, &Server{Receive: func(ctx context.Context, o Offer) (Answer, error) { called = true; return Merge, nil }})
	a, err := Send(context.Background(), addr, me, []byte("not a zip"), ViaList)
	if called || a != Failed || err == nil {
		t.Fatalf("send = %v, %v, receiver called %v", a, err, called)
	}
}

func TestNotLocal(t *testing.T) {
	if _, err := Send(context.Background(), "8.8.8.8:7901", me, nil, ViaList); err == nil {
		t.Fatal("sent outside the local network")
	}
}

func TestLinks(t *testing.T) {
	for in, want := range map[string]string{
		"https://bowel.dev/s#192.168.1.60:7901": "192.168.1.60:7901",
		"  https://bowel.dev/s#10.0.0.2:40000 ": "10.0.0.2:40000",
		"bowel://send#192.168.1.23:7901":        "192.168.1.23:7901",
		"https://bowel.dev/s#[fe80::1]:7901":    "[fe80::1]:7901",
	} {
		if got, ok := ParseLink(in); !ok || got != want {
			t.Errorf("ParseLink(%q) = %q, %v", in, got, ok)
		}
	}
	for _, bad := range []string{"https://bowel.dev/s#8.8.8.8:7901", "https://bowel.dev/s#192.168.1.2", "https://evil.example/s#192.168.1.2:1", "hello"} {
		if got, ok := ParseLink(bad); ok {
			t.Errorf("ParseLink(%q) = %q", bad, got)
		}
	}
	if Link("192.168.1.60:7901") != "https://bowel.dev/s#192.168.1.60:7901" {
		t.Error(Link("192.168.1.60:7901"))
	}
}

func TestLocal(t *testing.T) {
	for s, want := range map[string]bool{
		"192.168.1.20":         true,
		"10.0.0.2":             true,
		"172.16.5.4":           true,
		"127.0.0.1":            true,
		"169.254.10.1":         true,
		"::1":                  true,
		"fe80::1":              true,
		"::ffff:192.168.1.20":  true,  // the same IPv4, as a dual-stack socket sees it
		"100.64.1.2":           false, // Tailscale's IPv4, a peer anywhere
		"::ffff:100.64.1.2":    false,
		"fd7a:115c:a1e0::1":    false, // Tailscale's IPv6
		"fc00::1":              false,
		"8.8.8.8":              false,
		"2001:4860:4860::8888": false,
	} {
		if got := Local(netip.MustParseAddr(s)); got != want {
			t.Errorf("Local(%s) = %v, want %v", s, got, want)
		}
	}
}

func TestShortName(t *testing.T) {
	long := "A" + strings.Repeat("客", 25) // 76 bytes
	got := ShortName(long)
	if !utf8.ValidString(got) || len(got) > MaxName || got != "A"+strings.Repeat("客", 19) {
		t.Fatalf("ShortName = %q (%d bytes)", got, len(got))
	}
	if ShortName("客厅电视") != "客厅电视" {
		t.Fatal("cut a short name")
	}
}

// A sender that trickles its configuration lets go of the one offer at a
// time when the time to send it runs out.
func TestSlowBody(t *testing.T) {
	defer func(d time.Duration) { bodyTimeout = d }(bodyTimeout)
	bodyTimeout = 200 * time.Millisecond
	addr := serve(t, &Server{Receive: func(ctx context.Context, o Offer) (Answer, error) { return Merge, nil }})
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	fmt.Fprintf(conn, "POST %s HTTP/1.1\r\nHost: %s\r\n%s: %s\r\nContent-Length: 1000\r\n\r\nPK", offerPath, addr, fromHead, encodeFrom(me))
	time.Sleep(50 * time.Millisecond)
	if a, err := Send(context.Background(), addr, me, bundle(t), ViaList); err != nil || a != Busy {
		t.Fatalf("send while it trickles = %v, %v; want busy", a, err)
	}
	time.Sleep(300 * time.Millisecond)
	if a, err := Send(context.Background(), addr, me, bundle(t), ViaList); err != nil || a != Merge {
		t.Fatalf("send after = %v, %v; want merge", a, err)
	}
}

// The time to send the configuration doesn't bound the wait for an answer
// (net/http clears the deadline as the body ends, and so does offer).
func TestAnswerAfterBodyTimeout(t *testing.T) {
	defer func(d time.Duration) { bodyTimeout = d }(bodyTimeout)
	bodyTimeout = 100 * time.Millisecond
	addr := serve(t, &Server{Receive: func(ctx context.Context, o Offer) (Answer, error) {
		select {
		case <-time.After(400 * time.Millisecond):
			return Merge, nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}})
	if a, err := Send(context.Background(), addr, me, bundle(t), ViaList); err != nil || a != Merge {
		t.Fatalf("send = %v, %v; want merge", a, err)
	}
}

// Turned down, an address is refused for a while, and the sender is told
// to wait; an offer that timed out isn't held against it.
func TestDeclinedWait(t *testing.T) {
	defer func(d time.Duration) { declinedWait = d }(declinedWait)
	var asked atomic.Int32
	ans := Expired
	addr := serve(t, &Server{Timeout: 50 * time.Millisecond, Receive: func(ctx context.Context, o Offer) (Answer, error) {
		asked.Add(1)
		if ans == Expired {
			<-ctx.Done()
			return "", ctx.Err()
		}
		return ans, nil
	}})
	send := func(want Answer, refused bool, times int32) {
		t.Helper()
		a, err := Send(context.Background(), addr, me, bundle(t), ViaList)
		if a != want || (err != nil) != refused || asked.Load() != times {
			t.Fatalf("send = %v, %v, asked %d times; want %v, refused %v, asked %d", a, err, asked.Load(), want, refused, times)
		}
	}
	send(Expired, false, 1)
	send(Expired, false, 2)
	ans = Reject
	send(Reject, false, 3)
	send(Reject, true, 3)
	declinedWait = 0
	send(Reject, false, 4)
}

// A receiver that redirects doesn't get the configuration sent on.
func TestNoRedirect(t *testing.T) {
	var hit atomic.Bool
	elsewhere := serve(t, &Server{Receive: func(ctx context.Context, o Offer) (Answer, error) { hit.Store(true); return Merge, nil }})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://"+elsewhere+r.URL.RequestURI(), http.StatusTemporaryRedirect)
	})}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	a, err := Send(context.Background(), ln.Addr().String(), me, bundle(t), ViaList)
	if err == nil || a.Taken() || hit.Load() {
		t.Fatalf("send = %v, %v; carried on: %v", a, err, hit.Load())
	}
}
