package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/oboo/moho/internal/cli"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/mcp"
	"github.com/oboo/moho/internal/tun"
)

// newVersion makes osUpdate one that updates itself and finds 9.9.9.
// installs counts what was installed, err being what installing gives.
func newVersion(t *testing.T) (installs *int, err *error) {
	t.Helper()
	fakeUpdates(t)
	lockHere(t)
	installs, err = new(int), new(error)
	osUpdate.enabled = func() bool { return true }
	osUpdate.check = func(context.Context) (*foundUpdate, error) {
		return &foundUpdate{Version: "9.9.9", install: func(_ context.Context, progress func(done, total int64)) error {
			progress(1, 2)
			*installs++
			return *err
		}}, nil
	}
	osUpdate.relaunch = func() { t.Error("the command line restarted bowel") }
	return installs, err
}

// lockHere makes a file of the test's what lockUpdate locks, in place of
// the test binary, which tests of other packages' runs may share.
func lockHere(t *testing.T) {
	t.Helper()
	saved := updateLockFile
	t.Cleanup(func() { updateLockFile = saved })
	updateLockFile = filepath.Join(t.TempDir(), "bowel")
	if err := os.WriteFile(updateLockFile, nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

func inEnglish(t *testing.T) {
	t.Helper()
	i18n.Set("en")
	t.Cleanup(func() { i18n.Set("zh") })
}

// TestUpdateCommand: with bowel running, --check only looks, and update
// installs through the app's own state, which a window shows, and leaves
// the restart to the user.
func TestUpdateCommand(t *testing.T) {
	installs, _ := newVersion(t)
	a, _, run := cliApp(t)
	inEnglish(t)

	code, out, errOut := run("", "update", "--check")
	if code != cli.ExitUpdate || !strings.Contains(out, "9.9.9") || *installs != 0 {
		t.Fatalf("--check: %d %q %q, installed %d times", code, out, errOut, *installs)
	}
	var ans updateAnswer
	code, out, _ = run("", "update", "--check", "--json")
	if err := json.Unmarshal([]byte(out), &ans); err != nil || code != cli.ExitUpdate {
		t.Fatalf("--check --json: %d %v\n%s", code, err, out)
	}
	if ans.Current != cliVersion() || ans.Latest != "9.9.9" || !ans.Available || !ans.CanUpdate || ans.Running != "app" ||
		ans.URL != "https://github.com/21stware/bowel/releases/tag/v9.9.9" {
		t.Errorf("--check --json: %+v", ans)
	}

	code, out, errOut = run("", "update")
	if code != 0 || *installs != 1 || !strings.Contains(out, "Bowel 9.9.9 is installed") || !strings.Contains(errOut, "Restart now") {
		t.Fatalf("update: %d %q %q, installed %d times", code, out, errOut, *installs)
	}
	if v := a.updateView(); v == nil || v.Status != updateReady {
		t.Errorf("the app shows %+v", v)
	}
	if to := readMarker(t, a.dataDir).To; to != "9.9.9" {
		t.Errorf("the next start is told of %q", to)
	}
	// Installed already: said again, and not done again.
	if code, out, _ = run("", "update"); code != 0 || *installs != 1 || !strings.Contains(out, "is installed") {
		t.Errorf("a second update: %d %q, installed %d times", code, out, *installs)
	}
	if code, _, _ = run("", "update", "--check"); code != 0 {
		t.Errorf("--check with the update installed: %d", code)
	}
}

func readMarker(t *testing.T, data string) (m updateRestart) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(data, "update-restart.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// TestUpdateByAgent: an agent may look for a new version whatever the
// policy, and its update is a change like any other.
func TestUpdateByAgent(t *testing.T) {
	installs, _ := newVersion(t)
	a, asks, run := cliApp(t)
	inEnglish(t)
	setPolicy(t, a, "deny")
	if code, _, errOut := run("codex", "update", "--check"); code != cli.ExitUpdate {
		t.Errorf("--check under deny: %d %s", code, errOut)
	}
	if code, _, errOut := run("codex", "update"); code != 1 || !strings.Contains(errOut, "not to let agents") || *installs != 0 {
		t.Errorf("update under deny: %d %s, installed %d times", code, errOut, *installs)
	}
	setPolicy(t, a, "ask") // and mcpApp's user says no
	if code, _, _ := run("codex", "update"); code != 1 || *asks != 1 || *installs != 0 {
		t.Errorf("update, asked: %d, asked %d times, installed %d times", code, *asks, *installs)
	}
	setPolicy(t, a, "allow")
	if code, _, errOut := run("codex", "update"); code != 0 || *installs != 1 {
		t.Errorf("update under allow: %d %s, installed %d times", code, errOut, *installs)
	}
}

// TestUpdateCommandCant: a copy that something else updates says what,
// before anything is looked for or downloaded.
func TestUpdateCommandCant(t *testing.T) {
	installs, _ := newVersion(t)
	osUpdate.enabled = func() bool { return false }
	osUpdate.check = func(context.Context) (*foundUpdate, error) { t.Error("looked for a version"); return nil, nil }
	saved := copyOf
	t.Cleanup(func() { copyOf = saved })
	copyOf = func() copyKind { return copyKind{by: "apt", name: "bowel", repo: true} }
	_, _, run := cliApp(t)
	inEnglish(t)
	for _, args := range [][]string{{"update"}, {"update", "--check"}} {
		code, out, errOut := run("", args...)
		if code != 1 || !strings.Contains(out, cliVersion()) || !strings.Contains(errOut, "sudo apt install --only-upgrade bowel") || *installs != 0 {
			t.Errorf("%v: %d %q %q", args, code, out, errOut)
		}
	}
}

// TestUpdateCommandBlocked: a system the new version can't run on gets the
// reason and no update.
func TestUpdateCommandBlocked(t *testing.T) {
	installs, _ := newVersion(t)
	updateBlocked = func() string { return "GTK 4.14 is needed" }
	_, _, run := cliApp(t)
	inEnglish(t)
	if code, out, errOut := run("", "update", "--check"); code != cli.ExitUpdate || !strings.Contains(out+errOut, "GTK 4.14") {
		t.Errorf("--check: %d %q %q", code, out, errOut)
	}
	if code, _, errOut := run("", "update"); code != 1 || !strings.Contains(errOut, "GTK 4.14") || *installs != 0 {
		t.Errorf("update: %d %q, installed %d times", code, errOut, *installs)
	}
}

// TestUpdateCommandFails: why is told, and trying again is possible.
func TestUpdateCommandFails(t *testing.T) {
	installs, fail := newVersion(t)
	_, _, run := cliApp(t)
	inEnglish(t)
	*fail = errors.New("signature mismatch")
	code, out, errOut := run("", "update", "--json")
	if code != 1 || !strings.Contains(errOut, "signature mismatch") || !strings.Contains(out, `"ok": false`) {
		t.Errorf("a failing update: %d %q %q", code, out, errOut)
	}
	*fail = nil
	if code, _, errOut := run("", "update"); code != 0 || *installs != 2 {
		t.Errorf("the second try: %d %q, installed %d times", code, errOut, *installs)
	}
}

// here runs the command line in data with no bowel running.
func here(t *testing.T, data, agent string, args ...string) (code int, out, errOut string) {
	t.Helper()
	var o, e bytes.Buffer
	code = cli.Run(cli.Env{Args: args, Stdout: &o, Stderr: &e, Socket: cliSocket(data), Version: "test", Update: updateHere(data, agent),
		Getenv: func(k string) string {
			if k == "BOWEL_AGENT" {
				return agent
			}
			return ""
		}})
	return code, o.String(), e.String()
}

// TestUpdateWithNothingRunning: the command takes the app's own steps
// itself, and leaves the word for the next start.
func TestUpdateWithNothingRunning(t *testing.T) {
	installs, fail := newVersion(t)
	inEnglish(t)
	data := filepath.Join(t.TempDir(), "new")
	if code, _, errOut := here(t, data, "", "update", "--check"); code != cli.ExitUpdate || errOut != "" {
		t.Errorf("--check: %d %q", code, errOut)
	}
	if exists(data) {
		t.Error("looking for a version made the data folder")
	}
	*fail = errors.New("disk full")
	var logged bytes.Buffer // stderr too, in the program
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	if code, _, errOut := here(t, data, "", "update"); code != 1 || !strings.Contains(errOut, "disk full") || logged.Len() != 0 {
		t.Errorf("a failing update: %d %q", code, errOut)
	}
	*fail = nil
	code, out, errOut := here(t, data, "", "update")
	if code != 0 || *installs != 2 || !strings.Contains(out, "Bowel 9.9.9 is installed") || !strings.Contains(out, "next start") {
		t.Errorf("update: %d %q %q, installed %d times", code, out, errOut, *installs)
	}
	if to := readMarker(t, data).To; to != "9.9.9" {
		t.Errorf("the next start is told of %q", to)
	}
}

// TestUpdateByAgentWithNothingRunning: the saved policy holds with no
// bowel to ask; "ask", the default, can't be, so it is a no.
func TestUpdateByAgentWithNothingRunning(t *testing.T) {
	installs, _ := newVersion(t)
	inEnglish(t)
	data := t.TempDir()
	for policy, want := range map[string]int{"": 1, "ask": 1, "deny": 1, "allow": 0} {
		*installs = 0
		b, _ := json.Marshal(map[string]any{"mcpPolicy": policy})
		if err := os.WriteFile(filepath.Join(data, "settings.json"), b, 0o600); err != nil {
			t.Fatal(err)
		}
		if code, _, _ := here(t, data, "codex", "update", "--check"); code != cli.ExitUpdate {
			t.Errorf("%q: --check exits %d", policy, code)
		}
		if code, _, errOut := here(t, data, "codex", "update"); code != want || *installs != 1-want {
			t.Errorf("%q: %d %q, installed %d times", policy, code, errOut, *installs)
		}
	}
}

// TestUpdatesDontOverlap: whoever comes second to the same copy is told
// so, and may try again once the first is done.
func TestUpdatesDontOverlap(t *testing.T) {
	installs, _ := newVersion(t)
	inEnglish(t)
	free, err := lockUpdate() // another process's
	if err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := here(t, t.TempDir(), "", "update"); code != 1 || !strings.Contains(errOut, "Another Bowel is updating") || *installs != 0 {
		t.Errorf("a second update: %d %q, installed %d times", code, errOut, *installs)
	}
	free()
	if code, _, errOut := here(t, t.TempDir(), "", "update"); code != 0 || *installs != 1 {
		t.Errorf("after the first: %d %q, installed %d times", code, errOut, *installs)
	}
}

// TestDaemonLooksWhenAsked: "due" is for a daemon that has not looked for
// hours; the app looks by itself.
func TestDaemonLooksWhenAsked(t *testing.T) {
	newVersion(t)
	a, _, _ := mcpApp(t)
	looks := make(chan struct{}, 9)
	osUpdate.check = func(context.Context) (*foundUpdate, error) { looks <- struct{}{}; return nil, nil }
	due := func() bool {
		t.Helper()
		if _, err := callTool(t, a.cliServer(), &mcp.Session{}, "update_status", map[string]any{"check": "due"}); err != nil {
			t.Fatal(err)
		}
		a.upd.mu.Lock()
		done, checking := a.upd.checkDone, a.upd.checking
		a.upd.mu.Unlock()
		if checking {
			<-done
		}
		n := len(looks)
		for len(looks) > 0 {
			<-looks
		}
		return n > 0
	}
	if due() {
		t.Error("the app looked because a page opened")
	}
	a.headless = true
	if !due() {
		t.Error("a daemon that never looked did not")
	}
	if due() {
		t.Error("a daemon looked twice in a row")
	}
	a.upd.mu.Lock()
	a.upd.checkedAt = time.Now().Add(-updateEvery - time.Minute)
	a.upd.mu.Unlock()
	if !due() {
		t.Error("a daemon that looked hours ago did not again")
	}
}

// TestRestartHint names the service to restart where it is known to be
// one, and says how otherwise.
func TestRestartHint(t *testing.T) {
	saved := systemdUnit
	t.Cleanup(func() { systemdUnit = saved })
	inEnglish(t)
	a := updateApp(t)
	a.headless = true
	for _, tc := range []struct {
		unit    string
		own, ok bool
		command string
	}{
		{"bowel.service", false, true, "sudo systemctl restart bowel.service"},
		{"bowel.service", true, true, "systemctl --user restart bowel.service"},
		{"", false, false, ""},
	} {
		systemdUnit = func() (string, bool, bool) { return tc.unit, tc.own, tc.ok }
		text, command := a.restartHint()
		if command != tc.command || !strings.Contains(text, "daemon") || (command == "") != strings.Contains(text, "bowel stop") {
			t.Errorf("%+v: %q %q", tc, text, command)
		}
	}
}

func TestUnitOf(t *testing.T) {
	for _, tc := range []struct {
		parent, cgroup, unit string
		own                  bool
	}{
		{"systemd", "0::/system.slice/bowel.service\n", "bowel.service", false},
		{"systemd", "0::/user.slice/user-1000.slice/user@1000.service/app.slice/bowel.service\n", "bowel.service", true},
		{"systemd", "12:pids:/x\n1:name=systemd:/system.slice/bowel.service\n0::/\n", "bowel.service", false},
		{"bash", "0::/system.slice/ssh.service\n", "", false},                      // started by hand over SSH
		{"systemd", "0::/user.slice/user-1000.slice/session-3.scope\n", "", false}, // left by its shell
		{"systemd", "0::/user.slice/user-1000.slice/user@1000.service\n", "", false},
		{"systemd", "", "", false},
	} {
		unit, own, ok := unitOf(tc.parent, tc.cgroup)
		if unit != tc.unit || own != tc.own || ok != (tc.unit != "") {
			t.Errorf("%q %q: %q %v %v", tc.parent, tc.cgroup, unit, own, ok)
		}
	}
}

// TestCopyKind: what updates a copy, of every way there is to get one.
func TestCopyKind(t *testing.T) {
	inEnglish(t)
	type sys struct {
		copySystem
		answers map[string]string // by command
		files   []string
		uid     int
		canary  bool // its folder can be written
	}
	for name, tc := range map[string]struct {
		sys
		foreign      string // "" when it updates itself where it can
		by           string
		why, command string
	}{
		"docker": {sys{copySystem: copySystem{goos: "linux", container: true, root: true}, canary: true}, "container", "container", "image", "docker compose pull"},
		"deb": {sys{copySystem: copySystem{goos: "linux"}, answers: map[string]string{"dpkg-query": "bowel: /opt/bowel/bowel"}, files: []string{"/etc/apt/sources.list.d/bowel.list"}},
			"apt", "apt", "updated by apt", "sudo apt update && sudo apt install --only-upgrade bowel"},
		"deb, downloaded": {sys{copySystem: copySystem{goos: "linux"}, answers: map[string]string{"dpkg-query": "bowel: /opt/bowel/bowel"}},
			"apt", "apt", ".deb", "packages/install.sh"},
		"rpm, as root": {sys{copySystem: copySystem{goos: "linux", root: true}, answers: map[string]string{"rpm": "bowel"}, files: []string{"/etc/yum.repos.d/bowel.repo"}, canary: true},
			"dnf", "dnf", "updated by dnf", "sudo dnf upgrade bowel"},
		"aur":                       {sys{copySystem: copySystem{goos: "linux"}, answers: map[string]string{"pacman": "bowel-bin"}}, "aur", "aur", "bowel-bin", "yay -S bowel-bin"},
		"~/.local, sudo":            {sys{copySystem: copySystem{goos: "linux", root: true}, uid: 54321, canary: true}, "own", "own", "54321", ""},
		"~/.local":                  {sys{copySystem: copySystem{goos: "linux"}, uid: 54321, canary: true}, "", "dev", "development build", ""},
		"/opt by hand":              {sys{copySystem: copySystem{goos: "linux"}}, "", "readonly", "/opt", ""},
		"Homebrew, a standard user": {sys{copySystem: copySystem{goos: "darwin", exe: "/Applications/Bowel.app/Contents/MacOS/Bowel"}, files: []string{"/opt/homebrew/Caskroom/bowel"}}, "", "brew", "/Applications", "brew upgrade"},
		"a Mac's standard user":     {sys{copySystem: copySystem{goos: "darwin", exe: "/Applications/Bowel.app/Contents/MacOS/Bowel"}}, "", "readonly", "/Applications", ""},
		"go build":                  {sys{copySystem: copySystem{goos: "darwin", exe: "/src/bowel"}, canary: true}, "", "dev", "development build", ""},
	} {
		s := tc.copySystem
		if s.exe == "" {
			s.exe = "/opt/bowel/bowel"
		}
		s.run = func(cmd string, args ...string) (string, bool) { out, ok := tc.answers[cmd]; return out, ok }
		s.exists = func(p string) bool {
			for _, f := range tc.files {
				if f == p {
					return true
				}
			}
			return false
		}
		s.owner = func(string) int { return tc.uid }
		s.writable = func(string) bool { return tc.canary }
		if got := s.foreign().by; got != tc.foreign {
			t.Errorf("%s: updated by %q, want %q", name, got, tc.foreign)
		}
		k := s.kind()
		why, command := k.say()
		if k.by != tc.by || !strings.Contains(why, tc.why) || !strings.Contains(command, tc.command) || (command == "") != (tc.command == "") {
			t.Errorf("%s: %+v says %q, %q", name, k, why, command)
		}
	}
}

// fakeTerminal is osTun with an installation at the terminal that works,
// unless err says otherwise.
func fakeTerminal(t *testing.T) (steps *[]tun.Step, installed *bool, err *error) {
	t.Helper()
	saved, euid := osTun, osEuid
	t.Cleanup(func() { osTun, osEuid = saved, euid })
	steps, installed, err = new([]tun.Step), new(bool), new(error)
	osEuid = func() int { return 501 }
	osTun.installed = func(string) bool { return *installed }
	osTun.needsRule = func(string) bool { return false }
	osTun.stale = func(_, _ string) bool { return false }
	staged := filepath.Join(t.TempDir(), "staged")
	osTun.step = func(src, dst string) (tun.Step, error) {
		return tun.Step{"/install ", staged, " ", dst}, os.WriteFile(staged, nil, 0o600)
	}
	osTun.terminal = func(s ...tun.Step) error {
		*steps = append(*steps, s...)
		if *err == nil {
			*installed = true
			_ = os.Remove(staged)
		}
		return *err
	}
	osTun.admin = func(string, ...tun.Step) error { t.Error("the desktop's prompt was used"); return nil }
	osTun.install = func(string, string) error { t.Error("the desktop's prompt was used"); return nil }
	return steps, installed, err
}

// TestAuthorizeTunHere: the command installs the copy the app would, only
// when that is needed, and leaves nothing of a failure.
func TestAuthorizeTunHere(t *testing.T) {
	if tun.AsksEachStart {
		t.Skip("Windows asks at each start")
	}
	steps, installed, fail := fakeTerminal(t)
	data := t.TempDir()
	*fail = tun.ErrCanceled
	if did, err := authorizeTunHere(data); did || !errors.Is(err, tun.ErrCanceled) {
		t.Errorf("canceled: %v %v", did, err)
	}
	if exists((*steps)[0][1]) {
		t.Error("the staged copy is left behind")
	}
	*fail = nil
	if did, err := authorizeTunHere(data); !did || err != nil || !*installed {
		t.Errorf("%v %v", did, err)
	}
	if dst := (*steps)[1][3]; filepath.Dir(dst) != filepath.Dir(tun.Path(data, "x")) {
		t.Errorf("installed at %s", dst)
	}
	if did, err := authorizeTunHere(data); did || err != nil || len(*steps) != 2 {
		t.Errorf("authorized already: %v %v, %d installations", did, err, len(*steps))
	}
	osTun.stale = func(_, _ string) bool { return true }
	if did, err := authorizeTunHere(data); !did || err != nil {
		t.Errorf("an old core: %v %v", did, err)
	}
	osTun.stale = func(_, _ string) bool { return false }
	osTun.needsRule = func(string) bool { return true }
	if did, err := authorizeTunHere(data); !did || err != nil {
		t.Errorf("no rule: %v %v", did, err)
	}
	n := len(*steps)
	osEuid = func() int { return 0 }
	if did, err := authorizeTunHere(data); did || err == nil || len(*steps) != n {
		t.Errorf("as root: %v %v", did, err)
	}
}

// TestTunInstalled: the running bowel moves to the copy only when it is
// there, and only when something runs or would run on it.
func TestTunInstalled(t *testing.T) {
	_, installed, _ := fakeTerminal(t)
	a, _, _ := mcpApp(t)
	srv, me := a.cliServer(), &mcp.Session{}
	taken := func(just bool) any {
		t.Helper()
		out, err := callTool(t, srv, me, "tun_installed", map[string]any{"installed": just})
		if err != nil {
			t.Fatal(err)
		}
		return out["taken"]
	}
	if _, err := callTool(t, srv, me, "tun_installed", map[string]any{"installed": true}); err == nil {
		t.Error("moved to a copy that is not there")
	}
	*installed = true
	a.core.SetBin(a.coreBin)
	a.tunStale.Store(true)
	if got := taken(true); got != false || a.tunStale.Load() || a.core.BinPath() != a.coreBin {
		t.Errorf("TUN off: taken %v, stale %v, runs %s", got, a.tunStale.Load(), a.core.BinPath())
	}
	if got := taken(false); got != false {
		t.Errorf("nothing new: taken %v", got)
	}
}
