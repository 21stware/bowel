package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"
)

// Away is what a call is answered with when the app can't answer it, in
// words for the agent and its user.
type Away struct {
	Closed string // the app isn't open
	Quit   string // it quit, or stopped answering, with the call under way
	Silent string // it is open and doesn't answer
}

// relayDial is the most one path is dialled for, as Bridge does.
const relayDial = 2 * time.Second

// relayHello is the most the app may take to answer initialize, which it
// does at once, and to take a message. A test shortens it.
var relayHello = 10 * time.Second

// Relay is Bridge for an agent that may not open the app. It carries the
// agent's stdio (in, out) until in ends, whether the app runs or not: srv,
// the app's own server made without the app, answers everything but calls,
// so that a client can start, list the tools and reconnect with the app
// closed. A call goes to the app, on the first of paths that answers then;
// with none it fails, as away says, and is not kept for later. The app's
// quitting fails the calls under way, and the next call looks for it anew.
func Relay(srv *Server, paths []string, in io.Reader, out io.Writer, away Away) error {
	r := &relay{paths: paths, away: away}
	defer r.close()
	own := *srv
	own.OnInit = func(_ *Session, params json.RawMessage) { r.greet(params) }
	own.forward = r.call
	return own.Serve(context.Background(), in, out)
}

// relay is the app's side of Relay: one connection to it at a time.
type relay struct {
	paths []string
	away  Away

	mu   sync.Mutex
	init json.RawMessage // the agent's initialize, said again to the app on each connection
	app  *upstream       // nil before the first call; may have ended
}

func (r *relay) greet(params json.RawMessage) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.init = params
}

func (r *relay) close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.app != nil {
		r.app.close()
	}
}

// call has the app answer a tools/call.
func (r *relay) call(ctx context.Context, params json.RawMessage) (any, *rpcError) {
	failed := func(why string) (any, *rpcError) {
		return map[string]any{"content": []any{text(why)}, "isError": true}, nil
	}
	app, err := r.open(ctx)
	switch {
	case errors.Is(err, errSilent):
		return failed(r.away.Silent)
	case err != nil:
		return failed(r.away.Closed)
	}
	res, rerr, err := app.request(ctx, "tools/call", params)
	if err != nil { // when the agent cancelled, this is not sent
		return failed(r.away.Quit)
	}
	if rerr != nil {
		return nil, rerr
	}
	return res, nil
}

var (
	errSilent = errors.New("mcp: the app doesn't answer")
	errEnded  = errors.New("mcp: the app's connection ended")
)

// open is the connection to the app: the one there is, or a new one, on
// which the app has first been told who the agent is. Calls that come
// together wait for the same one.
func (r *relay) open(ctx context.Context) (*upstream, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err // cancelled while it waited
	}
	if r.app != nil && !r.app.ended() {
		return r.app, nil
	}
	r.app = nil
	err := errors.New("no socket to dial")
	for _, p := range r.paths {
		var c net.Conn
		if c, err = net.DialTimeout("unix", p, relayDial); err != nil {
			continue
		}
		app := newUpstream(c)
		if r.init != nil {
			// Not under ctx: another call may wait for this connection.
			hello, cancel := context.WithTimeout(context.Background(), relayHello)
			_, _, err = app.request(hello, "initialize", r.init)
			cancel()
			if err == nil {
				err = app.send(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"})
			}
			if err != nil {
				app.close()
				if errors.Is(err, context.DeadlineExceeded) {
					return nil, errSilent
				}
				continue // it quit just now
			}
		}
		r.app = app
		return app, nil
	}
	return nil, err
}

// upstream asks a server over one connection. Many requests may wait at once.
type upstream struct {
	c    net.Conn
	done chan struct{} // closed when nothing more will be read

	wmu sync.Mutex // one message at a time

	mu      sync.Mutex
	last    int64
	waiting map[string]chan reply // by the request's id
}

// reply is the answer to a request, its result as it came.
type reply struct {
	ID     json.RawMessage `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *rpcError       `json:"error"`
}

func newUpstream(c net.Conn) *upstream {
	cl := &upstream{c: c, done: make(chan struct{}), waiting: map[string]chan reply{}}
	go cl.read()
	return cl
}

// read hands each answer to the request that waits for it, until the
// connection ends. An answer may be of any size: a picture, a long list.
func (cl *upstream) read() {
	defer close(cl.done)
	defer cl.c.Close()
	br := bufio.NewReaderSize(cl.c, 64<<10)
	for {
		line, err := br.ReadBytes('\n')
		if err != nil {
			return // what came of a message cut off is no answer
		}
		var rep reply
		if json.Unmarshal(line, &rep) != nil {
			continue
		}
		cl.mu.Lock()
		ch := cl.waiting[string(rep.ID)]
		delete(cl.waiting, string(rep.ID))
		cl.mu.Unlock()
		if ch != nil {
			ch <- rep
		}
	}
}

func (cl *upstream) ended() bool {
	select {
	case <-cl.done:
		return true
	default:
		return false
	}
}

func (cl *upstream) close() { cl.c.Close() }

// send writes one message. A connection that doesn't take it is over.
func (cl *upstream) send(m any) error {
	var b bytes.Buffer
	enc := json.NewEncoder(&b) // which ends the line
	enc.SetEscapeHTML(false)   // a call must not outgrow the size the app takes (maxMessage)
	if err := enc.Encode(m); err != nil {
		return err
	}
	cl.wmu.Lock()
	defer cl.wmu.Unlock()
	_ = cl.c.SetWriteDeadline(time.Now().Add(relayHello))
	if _, err := cl.c.Write(b.Bytes()); err != nil {
		cl.c.Close()
		return fmt.Errorf("%w: %w", errEnded, err)
	}
	return nil
}

// request asks for method and waits for the answer. When ctx ends first,
// the server is told that nobody waits any more. A request is never sent
// twice.
func (cl *upstream) request(ctx context.Context, method string, params json.RawMessage) (json.RawMessage, *rpcError, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err // given up on already: it must not be done
	}
	ch := make(chan reply, 1)
	cl.mu.Lock()
	cl.last++
	id := cl.last
	key := fmt.Sprint(id)
	cl.waiting[key] = ch
	cl.mu.Unlock()
	defer func() {
		cl.mu.Lock()
		delete(cl.waiting, key)
		cl.mu.Unlock()
	}()
	m := map[string]any{"jsonrpc": "2.0", "id": id, "method": method}
	if len(params) > 0 {
		m["params"] = params
	}
	if err := cl.send(m); err != nil {
		return nil, nil, err
	}
	select {
	case rep := <-ch:
		return rep.Result, rep.Error, nil
	case <-cl.done:
		select {
		case rep := <-ch: // the last thing it said
			return rep.Result, rep.Error, nil
		default:
			return nil, nil, errEnded
		}
	case <-ctx.Done():
		_ = cl.send(map[string]any{"jsonrpc": "2.0", "method": "notifications/cancelled", "params": map[string]any{"requestId": id}})
		return nil, nil, ctx.Err()
	}
}
