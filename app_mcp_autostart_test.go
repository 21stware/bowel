package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/mcp"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

// says is what srv answers initialize and tools/list with.
func says(t *testing.T, srv *mcp.Server) string {
	t.Helper()
	in := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}` + "\n")
	var out bytes.Buffer
	if err := srv.Serve(context.Background(), in, &out); err != nil {
		t.Fatal(err)
	}
	if err := srv.Serve(context.Background(), strings.NewReader(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`+"\n"), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"update_settings"`) {
		t.Fatalf("no tools: %.300s", out.String())
	}
	return out.String()
}

// folder is every file and folder under dir, with what is in the files.
func folder(t *testing.T, dir string) map[string]string {
	t.Helper()
	all := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		all[p] = d.Type().String()
		if d.Type().IsRegular() {
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			all[p] += string(b)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return all
}

func sameFolder(t *testing.T, before, after map[string]string) {
	t.Helper()
	for p := range after {
		if _, ok := before[p]; !ok {
			t.Errorf("made %s", p)
		}
	}
	for p, was := range before {
		if now, ok := after[p]; !ok || now != was {
			t.Errorf("changed %s", p)
		}
	}
}

// TestPeekMCPServer: what `bowel mcp` says of Bowel while it is closed is
// what Bowel says itself, word for word, whatever the user's routing; and
// saying it leaves the data folder alone.
func TestPeekMCPServer(t *testing.T) {
	compare := func(t *testing.T, a *App) {
		t.Helper()
		want := says(t, a.mcpServer())
		before := folder(t, a.dataDir)
		got := says(t, peekMCPServer(a.dataDir, settings.Peek(a.dataDir)))
		sameFolder(t, before, folder(t, a.dataDir))
		if got != want {
			i := 0
			for i < min(len(got), len(want)) && got[i] == want[i] {
				i++
			}
			from := max(0, i-80)
			t.Errorf("differs at %d:\n%.300s\nwant\n%.300s", i, got[from:], want[from:])
		}
	}
	t.Run("as installed", func(t *testing.T) {
		a, _, _ := mcpApp(t)
		compare(t, a)
	})
	t.Run("own groups, in English", func(t *testing.T) {
		a, _, _ := mcpApp(t)
		if _, err := a.settings.Update(func(s *settings.Settings) {
			s.Language = "en"
			s.Routing.Groups = append(s.Routing.Groups, routes.GroupConf{ID: "g7", Name: "Work"})
		}); err != nil {
			t.Fatal(err)
		}
		i18n.Set("en")
		if !strings.Contains(says(t, a.mcpServer()), "g7") {
			t.Fatal("the tools don't name the user's group: this compares nothing new")
		}
		compare(t, a)
	})
	t.Run("a config's groups", func(t *testing.T) {
		a, _, _ := mcpApp(t)
		sub := filepath.Join(t.TempDir(), "sub.yaml")
		if err := os.WriteFile(sub, []byte(issue33Sub), 0o600); err != nil {
			t.Fatal(err)
		}
		added, err := a.providers.AddFile(sub) // not through the app, whose core writes to the folder too
		if err != nil {
			t.Fatal(err)
		}
		if _, err := a.settings.Update(func(s *settings.Settings) { s.ImportedRouting = added.ID }); err != nil {
			t.Fatal(err)
		}
		if !hasRoute(a, "Japan") {
			t.Fatal("the config's groups are not in use: this compares nothing new")
		}
		compare(t, a)
	})
	t.Run("no folder", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "none")
		says(t, peekMCPServer(dir, settings.Peek(dir)))
		if _, err := os.Stat(dir); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("the folder was made: %v", err)
		}
	})
}

// TestPeekStoreDir: where the providers are is found without moving them.
func TestPeekStoreDir(t *testing.T) {
	data := t.TempDir()
	old, now := filepath.Join(data, "providers"), filepath.Join(data, "core", "providers")
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := peekStoreDir(data, "providers", "windows"); got != old || !exists(old) {
		t.Errorf("before the move: %s", got)
	}
	if storeDir(data, "providers", "windows"); peekStoreDir(data, "providers", "windows") != now {
		t.Error("after the move")
	}
	if got := peekStoreDir(data, "providers", "darwin"); got != old {
		t.Errorf("macOS: %s", got)
	}
}

// bridge runs `bowel mcp args` in this process, with pipes for its stdio.
// What it returns comes on ended.
func bridge(t *testing.T, args ...string) (ask func(method string, params any) map[string]any, ended chan error) {
	t.Helper()
	inR, inW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stdin, stdout := os.Stdin, os.Stdout
	os.Stdin, os.Stdout = inR, outW
	ended = make(chan error, 1)
	go func() {
		err := runMCP(args)
		outW.Close()
		ended <- err
	}()
	t.Cleanup(func() {
		inW.Close()
		_, _ = io.Copy(io.Discard, outR)
		os.Stdin, os.Stdout = stdin, stdout
	})
	r := bufio.NewReader(outR)
	id := 0
	return func(method string, params any) map[string]any {
		t.Helper()
		id++
		b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
		if _, err := inW.Write(append(b, '\n')); err != nil {
			t.Fatal(err)
		}
		_ = outR.SetReadDeadline(time.Now().Add(20 * time.Second))
		line, err := r.ReadBytes('\n')
		if err != nil {
			t.Fatalf("%s: %v", method, err)
		}
		var m map[string]any
		if err := json.Unmarshal(line, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}, ended
}

// noStart counts what would open Bowel, and opens nothing.
func noStart(t *testing.T) *int {
	t.Helper()
	n := new(int)
	was := startOwnApp
	startOwnApp = func() error { *n++; return errors.New("not in a test") }
	t.Cleanup(func() { startOwnApp = was })
	return n
}

// TestMCPNoAutoStart: `bowel mcp` told not to open Bowel, by the setting or
// by its own flag, connects, lists the tools and says to open Bowel; and
// once Bowel serves, a change goes through it under the user's policy, by
// the agent's name.
func TestMCPNoAutoStart(t *testing.T) {
	for _, tc := range []struct {
		name    string
		setting bool
		args    []string
	}{
		{"by the setting", false, nil},
		{"by the flag", true, []string{"--no-autostart"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, asks, answer := mcpApp(t)
			started := noStart(t)
			if _, err := a.settings.Update(func(s *settings.Settings) { s.MCPAutoStart = tc.setting }); err != nil {
				t.Fatal(err)
			}
			before := folder(t, a.dataDir)
			ask, _ := bridge(t, tc.args...)
			if m := ask("initialize", map[string]any{"protocolVersion": "2025-06-18", "clientInfo": map[string]any{"name": "claude-code", "version": "2.1"}}); m["result"] == nil {
				t.Fatalf("initialize: %v", m)
			}
			if m := ask("tools/list", nil); m["result"] == nil {
				t.Fatalf("tools/list: %v", m)
			}
			change := func(on bool) map[string]any {
				return map[string]any{"name": "update_settings", "arguments": map[string]any{"changes": map[string]any{"lightweight": on}}}
			}
			result := func(m map[string]any) (string, bool) {
				res, _ := m["result"].(map[string]any)
				failed, _ := res["isError"].(bool)
				return asText(res), failed
			}
			if s, failed := result(ask("tools/call", change(true))); !failed || !strings.Contains(s, mcpAway().Closed) {
				t.Errorf("a call with Bowel closed: %q %v", s, failed)
			}
			sameFolder(t, before, folder(t, a.dataDir))
			if *started != 0 {
				t.Errorf("Bowel was opened %d times", *started)
			}

			// Bowel is opened.
			path := mcpSocket(a.dataDir)
			l, err := mcp.Listen(path)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			go a.mcpServer().Accept(ctx, l)
			*answer = [2]bool{false, false}
			if s, failed := result(ask("tools/call", change(true))); !failed || *asks != 1 {
				t.Errorf("a change the user refuses: %q %v, asked %d times", s, failed, *asks)
			}
			agentLog.mu.Lock()
			if n := len(agentLog.list); n != 1 || agentLog.list[0].Client != "claude-code 2.1" || agentLog.list[0].Outcome != "denied" {
				t.Errorf("the changes agents asked for: %+v", agentLog.list)
			}
			agentLog.mu.Unlock()
			*answer = [2]bool{true, true} // and the rest of this conversation's
			for _, on := range []bool{true, false, true} {
				if s, failed := result(ask("tools/call", change(on))); failed || *asks != 2 {
					t.Errorf("a change the user lets through: %q %v, asked %d times", s, failed, *asks)
				}
			}
			if !a.settings.Get().Lightweight {
				t.Error("the change was not made")
			}
			if *started != 0 {
				t.Errorf("Bowel was opened %d times", *started)
			}
		})
	}
}

func asText(v any) string { b, _ := json.Marshal(v); return string(b) }

// TestMCPAutoStart: `bowel mcp` opens Bowel when it is closed unless the
// user said not to, also with settings saved before the choice was there.
func TestMCPAutoStart(t *testing.T) {
	a, _, _ := mcpApp(t)
	for _, saved := range []string{`{}`, `{"mcpPolicy":"allow"}`, `{"mcpAutoStart":true}`, `not JSON`} {
		if err := os.WriteFile(filepath.Join(a.dataDir, "settings.json"), []byte(saved), 0o600); err != nil {
			t.Fatal(err)
		}
		started := noStart(t)
		_, ended := bridge(t)
		select {
		case err := <-ended:
			if err == nil || *started != 1 {
				t.Errorf("%s: Bowel opened %d times, %v", saved, *started, err)
			}
		case <-time.After(20 * time.Second):
			t.Fatalf("%s: still there", saved)
		}
	}
	if err := runMCP([]string{"--no-autostart", "token"}); err == nil || !strings.Contains(err.Error(), "--no-autostart") {
		t.Errorf("the flag with a subcommand: %v", err)
	}
}

// TestMCPAutoStartSetting: the setting is not the core's, and agents and
// the command line change it like any other, under the policy.
func TestMCPAutoStartSetting(t *testing.T) {
	old := settings.Defaults.Clone()
	if !old.MCPAutoStart {
		t.Error("it should be on unless turned off")
	}
	next := old.Clone()
	next.MCPAutoStart = false
	if !appOnly(old, next) {
		t.Error("turning it off reloads the core")
	}
	if !slices.Contains(editable(old), "mcpAutoStart") {
		t.Error("the settings tools do not know mcpAutoStart")
	}
	a, _, _ := mcpApp(t)
	setPolicy(t, a, "allow")
	if _, err := callTool(t, a.mcpServer(), &mcp.Session{}, "update_settings", map[string]any{"changes": map[string]any{"mcpAutoStart": false}}); err != nil {
		t.Fatal(err)
	}
	if a.settings.Get().MCPAutoStart || settings.Peek(a.dataDir).Get().MCPAutoStart {
		t.Error("it is still on, or was not saved")
	}
}
