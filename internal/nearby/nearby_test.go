package nearby

import (
	"context"
	"errors"
	"net"
	"net/http"
	"testing"
	"time"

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
