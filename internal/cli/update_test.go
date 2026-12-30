package cli

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// newer is what a bowel answers that has found 2.0.0.
func newer(more map[string]any) map[string]any {
	m := map[string]any{"current": "1.2.3", "latest": "2.0.0", "available": true, "status": "available", "canUpdate": true, "running": "daemon",
		"url": "https://example.com/v2.0.0"}
	for k, v := range more {
		m[k] = v
	}
	return m
}

var ready = map[string]any{"available": false, "status": "ready", "restart": "The daemon is still 1.2.3.", "restartCommand": "systemctl --user restart bowel.service"}

// TestUpdateCheckExits: the three answers of --check have codes of their
// own, for scripts, and --json is the answer whole.
func TestUpdateCheckExits(t *testing.T) {
	for name, tc := range map[string]struct {
		st   map[string]any
		code int
		out  string // in what is printed
		err  string
	}{
		"new":         {newer(nil), ExitUpdate, "2.0.0", ""},
		"none":        {newer(map[string]any{"latest": "1.2.3", "available": false, "status": ""}), 0, "Bowel 1.2.3 is the latest version", ""},
		"offline":     {map[string]any{"current": "1.2.3", "canUpdate": true, "checkError": "no route to host"}, 1, "", "Could not check for updates: no route to host"},
		"known":       {newer(map[string]any{"checkError": "no route to host"}), ExitUpdate, "2.0.0", ""},
		"downloading": {newer(map[string]any{"status": "downloading", "percent": 42}), ExitUpdate, "42%", ""},
		"installed":   {newer(ready), 0, "systemctl --user restart bowel.service", "still 1.2.3"},
		"a package's": {map[string]any{"current": "1.2.3", "canUpdate": false, "reason": "apt updates it", "command": "sudo apt upgrade"}, 1, "1.2.3", "apt updates it\n  sudo apt upgrade"},
	} {
		socket, calls := fake(t, map[string]func(map[string]any) (any, error){
			"update_status":  func(map[string]any) (any, error) { return tc.st, nil },
			"update_install": func(map[string]any) (any, error) { t.Errorf("%s: --check installs", name); return nil, nil },
		})
		code, out, errOut := run(t, Env{Socket: socket}, "update", "--check")
		if code != tc.code || !strings.Contains(out, tc.out) || !strings.Contains(errOut, tc.err) || tc.err == "" && errOut != "" {
			t.Errorf("%s: %d %q %q", name, code, out, errOut)
		}
		if len(*calls) != 1 || !strings.Contains((*calls)[0], `"check":"wait"`) {
			t.Errorf("%s: asked %v", name, *calls)
		}
		code, out, _ = run(t, Env{Socket: socket}, "update", "--check", "--json")
		var got map[string]any
		if err := json.Unmarshal([]byte(out), &got); err != nil || code != tc.code || got["current"] != "1.2.3" {
			t.Errorf("%s: --json: %d %v %s", name, code, err, out)
		}
	}
}

// TestUpdateFollows: update waits for the running bowel to have installed
// the version, then says what is still to do.
func TestUpdateFollows(t *testing.T) {
	step := 0
	steps := []map[string]any{newer(map[string]any{"status": "downloading", "percent": 10}), newer(map[string]any{"status": "downloading", "percent": 100}), newer(ready)}
	socket, calls := fake(t, map[string]func(map[string]any) (any, error){
		"update_status": func(a map[string]any) (any, error) {
			if a["check"] != nil {
				return newer(nil), nil
			}
			step++
			return steps[step], nil
		},
		"update_install": func(map[string]any) (any, error) { step = 0; return steps[0], nil },
	})
	code, out, errOut := run(t, Env{Socket: socket, Poll: time.Millisecond, TTY: true}, "update")
	if code != 0 || !strings.Contains(out, "Bowel 2.0.0 is installed") || !strings.Contains(out, "systemctl --user restart bowel.service") {
		t.Errorf("%d %q", code, out)
	}
	for _, want := range []string{"Downloading Bowel 2.0.0… 10%", "Installing Bowel 2.0.0…", "still 1.2.3"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("not shown: %q in %q", want, errOut)
		}
	}
	if len(*calls) != 4 {
		t.Errorf("asked %v", *calls)
	}
	code, out, errOut = run(t, Env{Socket: socket, Poll: time.Millisecond}, "update", "--json")
	if code != 0 || errOut != "" || !strings.Contains(out, `"ok": true`) || !strings.Contains(out, `"status": "ready"`) {
		t.Errorf("--json: %d %q %q", code, out, errOut)
	}
}

// TestUpdateGoesWrong: a failure, a cancel in the window and a refusal
// each end in 1 with their reason.
func TestUpdateGoesWrong(t *testing.T) {
	var last map[string]any
	var refuse error
	socket, _ := fake(t, map[string]func(map[string]any) (any, error){
		"update_status": func(a map[string]any) (any, error) {
			if a["check"] != nil {
				return newer(nil), nil
			}
			return last, nil
		},
		"update_install": func(map[string]any) (any, error) {
			return newer(map[string]any{"status": "downloading"}), refuse
		},
	})
	last = newer(map[string]any{"status": "failed", "error": "signature mismatch"})
	if code, out, errOut := run(t, Env{Socket: socket, Poll: time.Millisecond}, "update", "--json"); code != 1 || !strings.Contains(errOut, "The update failed: signature mismatch") || !strings.Contains(out, `"ok": false`) {
		t.Errorf("failed: %d %q %q", code, out, errOut)
	}
	last = newer(nil)
	if code, _, errOut := run(t, Env{Socket: socket, Poll: time.Millisecond}, "update"); code != 1 || !strings.Contains(errOut, "canceled") {
		t.Errorf("canceled: %d %q", code, errOut)
	}
	refuse = errors.New("the user said no")
	if code, _, errOut := run(t, Env{Socket: socket, Poll: time.Millisecond}, "update"); code != 1 || !strings.Contains(errOut, "the user said no") {
		t.Errorf("refused: %d %q", code, errOut)
	}
}

// TestUpdateHere: only with no bowel running does the command do it itself.
func TestUpdateHere(t *testing.T) {
	var did []bool
	env := Env{Socket: filepath.Join(t.TempDir(), "none.sock"), Update: func(_ context.Context, install bool, progress func(json.RawMessage)) (json.RawMessage, error) {
		did = append(did, install)
		st := newer(map[string]any{"running": ""})
		if install {
			b, _ := json.Marshal(newer(map[string]any{"status": "downloading", "percent": 5}))
			progress(b)
			st["status"], st["available"] = "ready", false
		}
		return json.Marshal(st)
	}}
	if code, out, _ := run(t, env, "update", "--check"); code != ExitUpdate || !strings.Contains(out, "2.0.0") {
		t.Errorf("--check: %d %q", code, out)
	}
	env.TTY = true
	if code, out, errOut := run(t, env, "update"); code != 0 || !strings.Contains(out, "next start is the new version") || !strings.Contains(errOut, "5%") {
		t.Errorf("update: %d %q %q", code, out, errOut)
	}
	if len(did) != 3 || did[0] || did[1] || !did[2] {
		t.Errorf("did %v", did)
	}
	// One that runs and can't say is an older one, not none.
	socket, _ := fake(t, nil)
	env.Socket, did = socket, nil
	if code, _, _ := run(t, env, "update"); code != 1 || len(did) != 0 {
		t.Errorf("with an older bowel running: %d, did %v", code, did)
	}
}

// TestTunAuthorize: sudo is for a person at a terminal, never an agent;
// the running bowel is told, and one that isn't running need not be.
func TestTunAuthorize(t *testing.T) {
	did, person, agent := true, true, ""
	ran := 0
	var answer any = map[string]any{"taken": true, "takeover": map[string]any{"tun": map[string]any{"status": "on"}}}
	socket, calls := fake(t, map[string]func(map[string]any) (any, error){
		"tun_installed": func(map[string]any) (any, error) { return answer, nil },
	})
	env := Env{Socket: socket, Person: func() bool { return person }, AuthorizeTun: func() (bool, error) { ran++; return did, nil },
		Getenv: func(k string) string {
			if k == "BOWEL_AGENT" {
				return agent
			}
			return ""
		}}
	if code, out, errOut := run(t, env, "tun", "authorize"); code != 0 || !strings.Contains(out, "runs on the new core") || !strings.Contains((*calls)[0], `"installed":true`) {
		t.Errorf("%d %q %q %v", code, out, errOut, *calls)
	}
	answer = map[string]any{"taken": true, "takeover": map[string]any{"tun": map[string]any{"wanted": true, "status": "error", "detail": "no device"}}}
	if code, _, errOut := run(t, env, "tun", "authorize"); code != 1 || !strings.Contains(errOut, "Couldn't turn TUN on") {
		t.Errorf("TUN fails all the same: %d %q", code, errOut)
	}
	did, answer = false, map[string]any{"taken": false}
	if code, out, _ := run(t, env, "tun", "authorize"); code != 0 || !strings.Contains(out, "nothing to do") {
		t.Errorf("done already: %d %q", code, out)
	}
	did, ran = true, 0
	person = false
	if code, _, errOut := run(t, env, "tun", "authorize"); code != 1 || ran != 0 || !strings.Contains(errOut, "terminal") {
		t.Errorf("no terminal: %d %q, ran %d times", code, errOut, ran)
	}
	person, agent = true, "codex"
	if code, _, errOut := run(t, env, "tun", "authorize"); code != 1 || ran != 0 || !strings.Contains(errOut, "Only the user") {
		t.Errorf("an agent: %d %q, ran %d times", code, errOut, ran)
	}
	agent, env.Socket = "", filepath.Join(t.TempDir(), "none.sock")
	if code, out, errOut := run(t, env, "tun", "authorize"); code != 0 || ran != 1 || !strings.Contains(out, "bowel tun on") {
		t.Errorf("bowel not running: %d %q %q", code, out, errOut)
	}
}

// updating is a screen whose bowel knows of updating; st is its answer.
func updating(t *testing.T, st map[string]any) (ui *tui, now *map[string]any, calls *[]string) {
	t.Helper()
	ui, _ = screen(t)
	now = &st
	socket, calls := fake(t, map[string]func(map[string]any) (any, error){
		"get_status":     func(map[string]any) (any, error) { return statusJSON, nil },
		"update_status":  func(map[string]any) (any, error) { return *now, nil },
		"update_install": func(map[string]any) (any, error) { return *now, nil },
	})
	ui.c = &Ctx{env: ui.c.env, out: ui.c.out, errw: ui.c.errw}
	ui.c.env.Socket = socket
	ui.noUpdate = false
	return ui, now, calls
}

func installs(calls []string) (n int) {
	for _, c := range calls {
		if strings.HasPrefix(c, "update_install") {
			n++
		}
	}
	return n
}

// TestTUIUpdate: the overview offers the version, U asks before it
// installs, the line follows the download and ends in how to restart.
func TestTUIUpdate(t *testing.T) {
	ui, now, calls := updating(t, newer(nil))
	_ = ui.loadUpdate("due")
	if s := text(ui); !strings.Contains(s, "There is a new version, 2.0.0: press U to update") || !strings.Contains(s, "[U] Update Bowel") {
		t.Fatalf("not offered:\n%s", s)
	}
	keys(ui, "U")
	if ui.confirm == nil || installs(*calls) != 0 {
		t.Fatalf("U did not ask first: %v", *calls)
	}
	keys(ui, "n")
	if installs(*calls) != 0 {
		t.Fatal("no installed it")
	}
	keys(ui, "Uy")
	if installs(*calls) != 1 {
		t.Fatalf("yes did not install it: %v", *calls)
	}
	*now = newer(map[string]any{"status": "downloading", "percent": 42})
	ui.poll(true)
	if s := text(ui); !strings.Contains(s, "Downloading Bowel 2.0.0… 42%") || strings.Contains(s, "[U] Update Bowel") {
		t.Errorf("downloading:\n%s", s)
	}
	keys(ui, "U")
	if ui.confirm != nil || installs(*calls) != 1 {
		t.Error("U while it downloads starts another")
	}
	*now = newer(ready)
	ui.poll(false)
	if s := text(ui); !strings.Contains(s, "Bowel 2.0.0 is installed. The daemon is still 1.2.3.") || !strings.Contains(s, "systemctl --user restart bowel.service") {
		t.Errorf("installed:\n%s", s)
	}
	for _, l := range ui.view() {
		if visWidth(l) > ui.w {
			t.Errorf("%d wide: %q", visWidth(l), l)
		}
	}
	if n := len(ui.view()); n != ui.h {
		t.Errorf("%d lines for %d rows", n, ui.h)
	}
}

// TestTUICheck: c is answered also when there is nothing new, or no way to
// update, which the page does not say unasked.
func TestTUICheck(t *testing.T) {
	ui, now, calls := updating(t, map[string]any{"current": "1.2.3", "canUpdate": true, "checking": true})
	_ = ui.loadUpdate("due")
	keys(ui, "c")
	if last := (*calls)[len(*calls)-1]; !strings.Contains(last, `"check":"start"`) || !strings.Contains(text(ui), "Looking for a new version…") {
		t.Errorf("c: %s\n%s", last, text(ui))
	}
	*now = map[string]any{"current": "1.2.3", "latest": "1.2.3", "canUpdate": true}
	ui.poll(false)
	if s := footerText(ui); !strings.Contains(s, "Bowel 1.2.3 is the latest version") {
		t.Errorf("nothing new: %q", s)
	}

	ui, _, _ = updating(t, map[string]any{"current": "1.2.3", "canUpdate": false, "reason": "This copy of Bowel is updated by apt", "command": "sudo apt upgrade"})
	_ = ui.loadUpdate("due")
	if strings.Contains(text(ui), "apt") {
		t.Errorf("said unasked:\n%s", text(ui))
	}
	keys(ui, "U")
	if s := text(ui); ui.confirm != nil || !strings.Contains(s, "updated by apt") || !strings.Contains(s, "sudo apt upgrade") {
		t.Errorf("a package's copy:\n%s", s)
	}
}

// TestTUIOlderBowel: one that knows nothing of updating leaves the page as
// it was, and is not asked at every look.
func TestTUIOlderBowel(t *testing.T) {
	ui, _ := screen(t)
	before := text(ui)
	_ = ui.loadUpdate("due")
	if !ui.noUpdate || ui.err != nil || text(ui) != before {
		t.Errorf("noUpdate %v, err %v:\n%s", ui.noUpdate, ui.err, text(ui))
	}
}

func TestFold(t *testing.T) {
	for _, tc := range []struct {
		s    string
		w    int
		want string
	}{
		{"short", 10, "short"},
		{"one two three", 8, "one two|three"},
		{"新版本已经装好", 6, "新版本|已经装|好"},
		{"abcdefghij", 4, "abcd|efgh|ij"},
	} {
		if got := strings.Join(fold(tc.s, tc.w), "|"); got != tc.want {
			t.Errorf("%q in %d: %q, want %q", tc.s, tc.w, got, tc.want)
		}
	}
}
