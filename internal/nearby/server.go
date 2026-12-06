package nearby

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/oboo/moho/internal/backup"
)

// Offer is a configuration someone sends here, as it waits for an answer.
type Offer struct {
	From Device
	Via  string
	// Bundle is the configuration as internal/backup encodes it, unsealed.
	Bundle []byte
	// Decoded is Bundle read, for the summary.
	Decoded backup.Bundle
}

// Receiver asks the person here about an offer, and takes it if they say so.
// It returns when they answer or ctx ends: the sender went away, or the time
// ran out. A taken answer means the import is done; an error with it says
// why the import failed.
type Receiver func(ctx context.Context, o Offer) (Answer, error)

// Server answers the others: who is here, and offers.
type Server struct {
	// Self is this Bowel as it introduces itself; Addr is left out.
	Self func() Device
	// Receive answers offers. Nil turns every offer down.
	Receive Receiver
	// Timeout is how long an offer waits; AnswerTimeout when zero.
	Timeout time.Duration

	busy atomic.Bool
	mu   sync.Mutex
	srv  *http.Server
	port int
	// declined is when the person here last turned down an address's offer.
	declined map[string]time.Time
}

// bodyTimeout is how long an offer's configuration may take to arrive: one
// sent a trickle at a time would hold the one offer at a time forever.
var bodyTimeout = 30 * time.Second

// declinedWait is how long an address turned down is refused, so a stranger
// can't put the question again and again.
var declinedWait = time.Minute

const (
	helloPath = "/nearby/v1/hello"
	offerPath = "/nearby/v1/offer"
	fromHead  = "X-Bowel-From" // the sender's Device, JSON in base64url
)

// reply is an offer's answer as the sender reads it.
type reply struct {
	Answer Answer `json:"answer"`
	Error  string `json:"error,omitempty"`
}

// Start listens on every interface at port, or at any port if that one is
// taken, and serves until Close. It returns the port in use.
func (s *Server) Start(port int) (int, error) {
	ln, err := net.Listen("tcp", HostPort("", port))
	if err != nil {
		ln, err = net.Listen("tcp", ":0")
		if err != nil {
			return 0, err
		}
	}
	srv := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second}
	s.mu.Lock()
	s.srv, s.port = srv, ln.Addr().(*net.TCPAddr).Port
	s.mu.Unlock()
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Println("nearby:", err)
		}
	}()
	return s.Port(), nil
}

// Port is where the server listens, 0 when it doesn't.
func (s *Server) Port() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.port
}

// Close stops the server; an offer waiting is let go.
func (s *Server) Close() error {
	s.mu.Lock()
	srv := s.srv
	s.srv, s.port = nil, 0
	s.mu.Unlock()
	if srv == nil {
		return nil
	}
	return srv.Close()
}

// Handler is the server's HTTP handler, for tests and for a server of the
// app's own.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+helloPath, func(w http.ResponseWriter, r *http.Request) {
		if !s.fromLocal(w, r) {
			return
		}
		writeJSON(w, http.StatusOK, s.self())
	})
	mux.HandleFunc("POST "+offerPath, s.offer)
	return mux
}

func (s *Server) self() Device {
	d := Device{}
	if s.Self != nil {
		d = s.Self()
	}
	d.Addr = ""
	return d
}

// fromLocal turns away a request from outside the local network.
func (s *Server) fromLocal(w http.ResponseWriter, r *http.Request) bool {
	ap, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil || !Local(ap.Addr()) {
		http.Error(w, "not on this network", http.StatusForbidden)
		return false
	}
	return true
}

func (s *Server) offer(w http.ResponseWriter, r *http.Request) {
	if !s.fromLocal(w, r) {
		return
	}
	from, err := decodeFrom(r.Header.Get(fromHead))
	if err != nil {
		http.Error(w, "who is sending", http.StatusBadRequest)
		return
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		from.Addr = host // where it came from; its port is its own business
	}
	if s.declinedLately(from.Addr) {
		// A turn-down to older senders; newer ones say to wait (Send).
		writeJSON(w, http.StatusTooManyRequests, reply{Answer: Reject, Error: "declined lately"})
		return
	}
	if !s.busy.CompareAndSwap(false, true) {
		writeJSON(w, http.StatusConflict, reply{Answer: Busy})
		return
	}
	defer s.busy.Store(false)
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(bodyTimeout))
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxBundle))
	// Cleared before waiting: the server reads on to hear the sender leave,
	// and a deadline passing there would withdraw the offer. net/http
	// clears it too as the body ends; this doesn't lean on that.
	_ = rc.SetReadDeadline(time.Time{})
	if err != nil {
		if _, big := errors.AsType[*http.MaxBytesError](err); big {
			http.Error(w, "too big", http.StatusRequestEntityTooLarge)
		} else {
			http.Error(w, "the configuration didn't arrive", http.StatusRequestTimeout)
		}
		return
	}
	b, err := backup.Decode(data, "")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, reply{Answer: Failed, Error: err.Error()})
		return
	}
	via := r.URL.Query().Get("via")
	if via != ViaQR {
		via = ViaList
	}
	if s.Receive == nil {
		writeJSON(w, http.StatusOK, reply{Answer: Reject})
		return
	}
	wait := s.Timeout
	if wait <= 0 {
		wait = AnswerTimeout
	}
	ctx, cancel := context.WithTimeout(r.Context(), wait)
	defer cancel()
	a, err := s.Receive(ctx, Offer{From: from, Via: via, Bundle: data, Decoded: b})
	if a == Reject && err == nil {
		s.decline(from.Addr)
	}
	switch {
	case err != nil && a.Taken():
		writeJSON(w, http.StatusOK, reply{Answer: Failed, Error: err.Error()})
	case err != nil || a == "":
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			a = Expired
		} else {
			a = Reject
		}
		writeJSON(w, http.StatusOK, reply{Answer: a})
	default:
		writeJSON(w, http.StatusOK, reply{Answer: a})
	}
}

// declinedLately says whether an offer from host was turned down here less
// than declinedWait ago.
func (s *Server) declinedLately(host string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	at, ok := s.declined[host]
	return ok && time.Since(at) < declinedWait
}

// decline notes that the person here turned down an offer from host.
func (s *Server) decline(host string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.declined == nil {
		s.declined = map[string]time.Time{}
	}
	for h, at := range s.declined {
		if time.Since(at) >= declinedWait {
			delete(s.declined, h)
		}
	}
	s.declined[host] = time.Now()
}

func encodeFrom(d Device) string {
	d.Addr = ""
	j, _ := json.Marshal(d)
	return base64.RawURLEncoding.EncodeToString(j)
}

func decodeFrom(h string) (Device, error) {
	var d Device
	j, err := base64.RawURLEncoding.DecodeString(h)
	if err != nil {
		return d, err
	}
	if err := json.Unmarshal(j, &d); err != nil {
		return d, err
	}
	if d.ID == "" || d.Name == "" || len(d.Name) > 200 {
		return d, errors.New("bad device")
	}
	return d, nil
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
