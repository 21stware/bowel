package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var testAway = Away{Closed: "open it first", Quit: "it quit", Silent: "it is silent"}

// relayDir is a folder for sockets, whose paths must be short.
func relayDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "mcp")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

// startRelay runs Relay as an agent's client does, and says hello as one.
func startRelay(t *testing.T, srv *Server, paths ...string) *client {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	done := make(chan error, 1)
	go func() {
		done <- Relay(srv, paths, inR, outW, testAway)
		outW.Close()
	}()
	t.Cleanup(func() {
		inW.Close()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("Relay: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Error("Relay did not end when its input did")
		}
	})
	sc := bufio.NewScanner(outR)
	sc.Buffer(nil, 32<<20)
	return &client{t: t, w: inW, r: sc}
}

func (c *client) hello() map[string]any {
	c.t.Helper()
	m := c.call("initialize", map[string]any{"protocolVersion": Versions[0], "clientInfo": map[string]any{"name": "agent", "version": "3"}})
	c.send(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"})
	return m
}

// tool calls a tool and gives the text of its result, and whether it failed.
func (c *client) tool(name string, args any) (string, bool) {
	c.t.Helper()
	return toolText(c.t, c.call("tools/call", map[string]any{"name": name, "arguments": args}))
}

func toolText(t *testing.T, m map[string]any) (string, bool) {
	t.Helper()
	res, _ := m["result"].(map[string]any)
	content, _ := res["content"].([]any)
	if len(content) == 0 {
		t.Fatalf("no content: %v", m)
	}
	first, _ := content[0].(map[string]any)
	s, _ := first["text"].(string)
	failed, _ := res["isError"].(bool)
	return s, failed
}

// openApp serves srv at path until the returned function closes it, which
// waits for the socket to be gone.
func openApp(t *testing.T, srv *Server, path string) func() {
	t.Helper()
	l, err := Listen(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { srv.Accept(ctx, l); close(done) }()
	var once sync.Once
	quit := func() { once.Do(func() { cancel(); <-done }) }
	t.Cleanup(quit)
	return quit
}

// TestRelay: an agent's client starts, lists the tools and stays connected
// with the app closed; its calls fail then and work once the app is open,
// as the app's quitting and its coming back go by.
func TestRelay(t *testing.T) {
	path := filepath.Join(relayDir(t), "s.sock")
	var served atomic.Int32 // the calls that reached an app
	app := func() *Server {
		srv := testServer(nil)
		for i := range srv.Tools {
			run := srv.Tools[i].Run
			srv.Tools[i].Run = func(ctx context.Context, s *Session, raw json.RawMessage) (any, error) {
				served.Add(1)
				return run(ctx, s, raw)
			}
		}
		return srv
	}
	// The relay's own tools are never run.
	own := testServer(nil)
	for i := range own.Tools {
		own.Tools[i].Run = func(context.Context, *Session, json.RawMessage) (any, error) {
			t.Error("the relay ran a tool itself")
			return nil, nil
		}
	}

	c := startRelay(t, own, path)
	hello := c.hello()
	list := c.call("tools/list", nil)
	if m := c.call("ping", nil); m["error"] != nil {
		t.Errorf("ping: %v", m)
	}
	for range 2 {
		if s, failed := c.tool("echo", map[string]any{"say": "a"}); !failed || s != testAway.Closed {
			t.Errorf("a call with the app closed: %q %v", s, failed)
		}
	}

	quit := openApp(t, app(), path)
	time.Sleep(50 * time.Millisecond)
	if n := served.Load(); n != 0 {
		t.Errorf("%d calls from while the app was closed were made to it", n)
	}
	s, failed := c.tool("echo", map[string]any{"say": "hey"})
	if failed || !strings.Contains(s, `"said": "hey"`) || !strings.Contains(s, `"client": "agent 3"`) {
		t.Errorf("a call with the app open: %q %v", s, failed)
	}
	// What the app says of a call is what the agent is told.
	if s, failed := c.tool("fail", nil); !failed || s != "no way" {
		t.Errorf("a tool that fails: %q %v", s, failed)
	}
	if m := c.call("tools/call", map[string]any{"name": "nope"}); m["error"] == nil {
		t.Errorf("a tool the app does not have: %v", m)
	}

	// The app quits with a call under way.
	c.seq++
	c.send(map[string]any{"jsonrpc": "2.0", "id": c.seq, "method": "tools/call", "params": map[string]any{"name": "wait"}})
	n := served.Load()
	for deadline := time.Now().Add(5 * time.Second); served.Load() == n && time.Now().Before(deadline); {
		time.Sleep(5 * time.Millisecond)
	}
	quit()
	if s, failed := toolText(t, c.read()); !failed || s != testAway.Quit {
		t.Errorf("the call under way: %q %v", s, failed)
	}
	if s, failed := c.tool("text", nil); !failed || s != testAway.Closed {
		t.Errorf("a call after the app quit: %q %v", s, failed)
	}
	if m := c.call("tools/list", nil); len(m["result"].(map[string]any)["tools"].([]any)) != len(own.Tools) {
		t.Errorf("the tools after the app quit: %v", m)
	}

	// It is opened again: the same agent goes on, by its name.
	n = served.Load()
	openApp(t, app(), path)
	if s, failed := c.tool("echo", nil); failed || !strings.Contains(s, `"client": "agent 3"`) {
		t.Errorf("a call with the app open again: %q %v", s, failed)
	}
	if got := served.Load() - n; got != 1 {
		t.Errorf("%d calls reached the app opened again, want 1", got)
	}

	// Hello and the list are as the app's own.
	direct := start(t, app())
	if got, want := asJSON(hello["result"]), asJSON(direct.hello()["result"]); got != want {
		t.Errorf("initialize: %s, want %s", got, want)
	}
	if got, want := asJSON(list["result"]), asJSON(direct.call("tools/list", nil)["result"]); got != want {
		t.Errorf("tools/list: %s, want %s", got, want)
	}
}

func asJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// TestRelayOlderPath: an app that serves where an older one did is found.
func TestRelayOlderPath(t *testing.T) {
	dir := relayDir(t)
	older := filepath.Join(dir, "o.sock")
	openApp(t, testServer(nil), older)
	c := startRelay(t, testServer(nil), filepath.Join(dir, "s.sock"), older)
	c.hello()
	if s, failed := c.tool("text", nil); failed || s != "plain" {
		t.Errorf("%q %v", s, failed)
	}
}

// TestRelayConcurrent: calls that come together are all made over one
// connection, whose hello was answered first; a slow one holds up no other,
// and one the agent gives up on ends in the app too.
func TestRelayConcurrent(t *testing.T) {
	path := filepath.Join(relayDir(t), "s.sock")
	release := make(chan struct{})
	srv := testServer(release)
	var hellos atomic.Int32
	srv.OnInit = func(*Session, json.RawMessage) { hellos.Add(1) }
	waiting, ended := make(chan struct{}), make(chan struct{})
	srv.Tools = append(srv.Tools,
		Tool{Name: "cancelled", Run: func(ctx context.Context, _ *Session, _ json.RawMessage) (any, error) {
			close(waiting)
			<-ctx.Done()
			close(ended)
			return nil, ctx.Err()
		}},
		Tool{Name: "big", Run: func(context.Context, *Session, json.RawMessage) (any, error) {
			return strings.Repeat("x", 2*maxMessage), nil
		}})
	openApp(t, srv, path)

	c := startRelay(t, testServer(nil), path)
	c.hello()
	const calls = 20
	c.send(map[string]any{"jsonrpc": "2.0", "id": "slow", "method": "tools/call", "params": map[string]any{"name": "wait"}})
	c.send(map[string]any{"jsonrpc": "2.0", "id": "gone", "method": "tools/call", "params": map[string]any{"name": "cancelled"}})
	for i := range calls {
		c.send(map[string]any{"jsonrpc": "2.0", "id": i, "method": "tools/call", "params": map[string]any{"name": "echo", "arguments": map[string]any{"say": string(rune('a' + i))}}})
	}
	seen := map[int]bool{}
	for range calls {
		m := c.read()
		id, ok := m["id"].(float64)
		s, failed := toolText(t, m)
		if !ok || failed || seen[int(id)] || !strings.Contains(s, `"said": "`+string(rune('a'+int(id)))+`"`) || !strings.Contains(s, `"client": "agent 3"`) {
			t.Fatalf("answer: %v", m)
		}
		seen[int(id)] = true
	}
	if n := hellos.Load(); n != 1 {
		t.Errorf("the app was greeted %d times, want once", n)
	}

	within := func(ch chan struct{}, what string) {
		t.Helper()
		select {
		case <-ch:
		case <-time.After(5 * time.Second):
			t.Fatal(what)
		}
	}
	within(waiting, "the call to give up on never reached the app")
	c.send(map[string]any{"jsonrpc": "2.0", "method": "notifications/cancelled", "params": map[string]any{"requestId": "gone"}})
	within(ended, "the app was not told of the cancellation")

	// An answer larger than any request may be, as a picture is.
	if s, failed := c.tool("big", nil); failed || len(s) != 2*maxMessage {
		t.Errorf("a big answer: %d bytes, %v", len(s), failed)
	}
	close(release)
	if m := c.read(); m["id"] != "slow" { // and none for "gone"
		t.Errorf("the slow call: %v", m)
	}
}

// TestRelaySilentApp: an app that takes the connection and hangs, or drops
// it at once, fails the call rather than holding the agent for ever.
func TestRelaySilentApp(t *testing.T) {
	defer func(d time.Duration) { relayHello = d }(relayHello)
	relayHello = 200 * time.Millisecond
	path := filepath.Join(relayDir(t), "s.sock")
	l, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	var drop atomic.Bool
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			if drop.Load() {
				c.Close()
			}
		}
	}()
	c := startRelay(t, testServer(nil), path)
	c.hello()
	if s, failed := c.tool("text", nil); !failed || s != testAway.Silent {
		t.Errorf("an app that hangs: %q %v", s, failed)
	}
	drop.Store(true)
	if s, failed := c.tool("text", nil); !failed || s != testAway.Closed {
		t.Errorf("an app that drops the connection: %q %v", s, failed)
	}
}
