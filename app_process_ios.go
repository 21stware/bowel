//go:build ios

package main

import (
	"crypto/rand"
	"encoding/hex"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/process"
)

// certServer hands the certificate to Safari: an app may not install one by
// itself, and Safari takes a page's certificate to the system's settings as a
// profile, for the user to install and then to trust.
var certServer struct {
	mu  sync.Mutex
	end func()
}

// handCert opens the certificate in Safari. It is served to this device
// alone, at an address no other app can guess, for a few minutes; without its
// key, which is written nowhere but the app's folder.
func handCert(ca *process.CA) error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	path := "/" + hex.EncodeToString(b) + "/bowel.crt"
	served := make(chan struct{}, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+path, func(w http.ResponseWriter, _ *http.Request) {
		defer func() {
			select {
			case served <- struct{}{}:
			default:
			}
		}()
		w.Header().Set("Content-Type", "application/x-x509-ca-cert")
		w.Header().Set("Content-Disposition", `attachment; filename="bowel.crt"`)
		_, _ = w.Write(ca.Cert.Raw)
	})
	s := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	certServer.mu.Lock()
	if certServer.end != nil {
		certServer.end()
	}
	certServer.end = func() { s.Close() }
	certServer.mu.Unlock()
	go func() { _ = s.Serve(ln) }()
	time.AfterFunc(5*time.Minute, func() { s.Close() })
	// iOS suspends an app within a second of Safari taking its place, and
	// Safari would wait for the certificate forever.
	release := mygo.Power.KeepRunning(i18n.T("安装证书", "Install"))
	go func() {
		select {
		case <-served:
			time.Sleep(3 * time.Second) // it may ask twice
		case <-time.After(25 * time.Second):
		}
		release()
	}()
	return openURL("http://" + ln.Addr().String() + path)
}
