package main

// Updating bowel from the command line: `bowel update`, and the overview
// of `bowel tui` (internal/cli). There is one way to install, the app's
// own (app_update.go over mygo.Updater); what differs is who runs it.
//
// With the app or a daemon running, the command asks it over cli.sock. Its
// updateState is then the only one, so that two updates can't run in it,
// and a window shows the download and 立即重启 as if its own button had
// been clicked. With none running, the command takes the same steps in its
// own process (updateHere). Between processes that share one copy,
// lockUpdate keeps them apart.
//
// Neither restarts anything: the running bowel goes on as the version it
// is, and the command says how to get the new one (restartHint).
//
// The app looks for a new version by itself (updateLoop); a daemon looks
// when it is asked: by the command, by a key in the terminal interface,
// and as that opens, when the last look is updateEvery old. So a server
// makes no request that nobody's looking at Bowel brought about.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/mcp"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/tun"
)

// updateAnswer is what the command line is told of updating: the JSON of
// `bowel update --json` too, so its names stay.
type updateAnswer struct {
	// Current is the version of the bowel that answers, and Latest the
	// newest one known, "" before a check got an answer.
	Current string `json:"current"`
	Latest  string `json:"latest,omitempty"`
	// Available: Latest is newer and not installed yet.
	Available bool `json:"available"`
	// Status, Percent and Error are updateState's.
	Status  string    `json:"status,omitempty"`
	Percent int       `json:"percent,omitempty"`
	Error   string    `json:"error,omitempty"`
	Notes   string    `json:"notes,omitempty"`
	Date    time.Time `json:"date,omitzero"`
	URL     string    `json:"url,omitempty"` // the release's page
	// CanUpdate: this copy updates itself. When not, Reason says why and
	// Command is what updates it, where that is one command.
	CanUpdate bool   `json:"canUpdate"`
	Reason    string `json:"reason,omitempty"`
	Command   string `json:"command,omitempty"`
	// Blocked is what the system lacks for the new version (updateBlocked).
	Blocked string `json:"blocked,omitempty"`
	// Checking and CheckError are of the check a user asked for.
	Checking   bool   `json:"checking,omitempty"`
	CheckError string `json:"checkError,omitempty"`
	// Running is who answers: "app", "daemon", or "" for the command
	// itself, with no bowel running.
	Running string `json:"running,omitempty"`
	// Restart, once the new version is installed, is how the running bowel
	// becomes it, and RestartCommand the command, where it is known.
	Restart        string `json:"restart,omitempty"`
	RestartCommand string `json:"restartCommand,omitempty"`
}

// canUpdate finds out, once, whether this copy updates itself, which only
// the app's updateLoop does otherwise.
func (a *App) canUpdate() bool {
	u := &a.upd
	u.look.Do(func() {
		can := osUpdate.enabled()
		u.mu.Lock()
		u.can = u.can || can
		u.mu.Unlock()
	})
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.can
}

func (a *App) updateAnswer() updateAnswer {
	ans := updateAnswer{Current: cliVersion(), CanUpdate: a.canUpdate()}
	switch {
	case a.settings == nil: // updateHere's
	case a.headless:
		ans.Running = "daemon"
	default:
		ans.Running = "app"
	}
	if !ans.CanUpdate {
		ans.Reason, ans.Command = copyOf().say()
		return ans
	}
	u := &a.upd
	u.mu.Lock()
	found, checked, err := u.found, !u.checkedAt.IsZero(), u.checkErr
	ans.Status, ans.Percent, ans.Error, ans.Checking = u.status, u.percent, u.errText, u.checking
	u.mu.Unlock()
	if err != nil {
		ans.CheckError = err.Error()
	}
	if found == nil {
		if checked {
			ans.Latest = ans.Current
		}
		return ans
	}
	ans.Latest, ans.Notes, ans.Date = found.Version, found.Notes, found.Date
	ans.URL = apkReleasesURL + "/tag/v" + found.Version
	switch ans.Status {
	case updateReady, updateRestarting:
		if ans.Running != "" {
			ans.Restart, ans.RestartCommand = a.restartHint()
		}
	default:
		ans.Available = true
		ans.Blocked = updateBlocked()
	}
	return ans
}

// updateTools are the command line's tools for updating.
func (a *App) updateTools() []mcp.Tool {
	return []mcp.Tool{
		{
			Name: "update_status", Title: "Look for a new version", ReadOnly: true,
			Description: "Bowel's version, the newest one, and where an update has got to. check looks for a new version first: wait answers once that has ended, start at once, due only when a daemon has not looked for hours.",
			Input:       obj(map[string]any{"check": str("Look for a new version.", "wait", "start", "due")}),
			Run: func(ctx context.Context, s *mcp.Session, raw json.RawMessage) (any, error) {
				var p struct{ Check string }
				if err := mcp.Args(raw, &p); err != nil {
					return nil, err
				}
				if p.Check != "" && a.canUpdate() {
					a.upd.mu.Lock()
					due := a.headless && time.Since(a.upd.checkedAt) > updateEvery
					a.upd.mu.Unlock()
					if p.Check != "due" || due {
						done, _ := a.beginCheck()
						if p.Check == "wait" {
							select {
							case <-done:
							case <-ctx.Done():
								return nil, ctx.Err()
							}
						}
					}
				}
				return a.updateAnswer(), nil
			},
		},
		{
			Name: "update_install", Title: "Update Bowel",
			Description: "Downloads the new version update_status found, checks its signature and installs it. It answers at once: update_status has the progress. The running Bowel stays the version it is until it is restarted.",
			Run: func(ctx context.Context, s *mcp.Session, _ json.RawMessage) (any, error) {
				ans := a.updateAnswer()
				if err := ans.installs(); err != nil {
					return nil, err
				}
				if !ans.Available || ans.Status == updateDownloading {
					return ans, nil // installed, or on its way: nothing to start
				}
				_, err := a.changeOnly(ctx, s, words{"更新 Bowel", "Update Bowel"}, ans.Current+" → "+ans.Latest, func() error {
					a.startUpdate()
					return nil
				})
				if err != nil {
					return nil, err
				}
				return a.updateAnswer(), nil
			},
		},
		{
			Name: "tun_installed", Title: "Run on the TUN core just authorized",
			Description: "Moves Bowel to the copy of the core that `bowel tun authorize` installed. installed: it was installed just now; without it, only when Bowel does not run on that copy yet.",
			Input:       obj(map[string]any{"installed": map[string]any{"type": "boolean"}}),
			Run: func(ctx context.Context, s *mcp.Session, raw json.RawMessage) (any, error) {
				var p struct{ Installed bool }
				if err := mcp.Args(raw, &p); err != nil {
					return nil, err
				}
				if !osTun.installed(a.tunBin) {
					return nil, errors.New(i18n.T("TUN 的内核还没有授权", "TUN's core is not authorized yet"))
				}
				st := a.settings.Get()
				wants, on := st.Tun && a.takeoverOn(st), a.core.BinPath() == a.tunBin
				if !p.Installed && !a.tunStale.Load() && (!wants || on && a.tunFault.Load() == nil) {
					return map[string]any{"taken": false}, nil
				}
				if !wants && !on {
					// Nothing runs on the copy: turning TUN on finds it.
					a.tunStale.Store(osTun.stale(a.coreBin, a.tunBin))
					return map[string]any{"taken": false}, nil
				}
				_, err := a.changeOnly(ctx, s, words{"换用授权后的 TUN 内核", "Run on the authorized TUN core"}, a.tunBin, a.takeTun)
				if err != nil {
					return nil, err
				}
				if !wants {
					return map[string]any{"taken": true}, nil
				}
				return map[string]any{"taken": true, "takeover": a.snapshot().Takeover}, nil
			},
		},
	}
}

// installs says why the update ans tells of can't be installed.
func (ans updateAnswer) installs() error {
	switch {
	case !ans.CanUpdate && ans.Command != "":
		return fmt.Errorf("%s: %s", ans.Reason, ans.Command)
	case !ans.CanUpdate:
		return errors.New(ans.Reason)
	case ans.Latest == "":
		return errors.New(i18n.T("还没有检查过新版本", "No new version has been looked for yet"))
	case ans.Blocked != "":
		return errors.New(ans.Blocked)
	}
	return nil
}

// takeTun is updateTun once the copy is installed already, by a command at
// the user's terminal and not by a prompt of the app's.
func (a *App) takeTun() error {
	done := a.begin("tun-update")
	defer done()
	a.tellTunDevice()
	a.tunInstalled()
	err := a.afterTakeover()
	if s := a.settings.Get(); err == nil && s.Tun && a.takeoverOn(s) {
		a.awaitTunUp() // so that what is answered is what the core did
	}
	return err
}

// ---- Restarting ----

// restartHint is how the running bowel becomes the version installed.
func (a *App) restartHint() (text, command string) {
	v := cliVersion()
	if !a.headless {
		return fmt.Sprintf(i18n.T("打开着的 Bowel 还是 %s。在窗口里点「立即重启」，或者退出后重新打开，就是新版本。", "The Bowel that is open is still %s. Click Restart now in its window, or quit and open it again, for the new version."), v), ""
	}
	if unit, own, ok := systemdUnit(); ok {
		command = "sudo systemctl restart " + unit
		if own {
			command = "systemctl --user restart " + unit
		}
		return fmt.Sprintf(i18n.T("运行中的 daemon 还是 %s，重启它才是新版本，代理会中断几秒。", "The running daemon is still %s. Restart it for the new version; the proxy drops for a few seconds."), v), command
	}
	return fmt.Sprintf(i18n.T("运行中的 daemon 还是 %s。先运行 `bowel stop`，再像之前那样启动它，就是新版本；由 launchd 等服务管理器启动的，用它来重启。代理会中断几秒。", "The running daemon is still %s. Run `bowel stop` and start it the way you did before for the new version; if launchd or another service manager runs it, restart it there. The proxy drops for a few seconds."), v), ""
}

// systemdUnit is the systemd service this process is, and whether it is
// one of the user's own manager. Tests replace it.
var systemdUnit = func() (unit string, own, ok bool) {
	if os.Getenv("INVOCATION_ID") == "" {
		return "", false, false
	}
	parent, _ := os.ReadFile(fmt.Sprintf("/proc/%d/comm", os.Getppid()))
	group, _ := os.ReadFile("/proc/self/cgroup")
	return unitOf(strings.TrimSpace(string(parent)), string(group))
}

var unitLine = regexp.MustCompile(`(?m)^\d+:(?:name=systemd)?:(.*)$`)

// unitOf reads the service off a process's cgroup. Only when systemd is
// its parent: a daemon started by hand in an SSH session can be in the
// group of the SSH service, which is not to be restarted.
func unitOf(parent, cgroup string) (unit string, own, ok bool) {
	if parent != "systemd" {
		return "", false, false
	}
	m := unitLine.FindStringSubmatch(cgroup)
	if m == nil {
		return "", false, false
	}
	unit = filepath.Base(m[1])
	if !strings.HasSuffix(unit, ".service") || strings.HasPrefix(unit, "user@") {
		return "", false, false
	}
	return unit, strings.Contains(m[1], "/user@"), true
}

// ---- With no bowel running ----

// updateHere is the command line's Env.Update: the steps of the running
// bowel's tools in this process, for when there is none. agent is who runs
// the command, "" for the user; its update follows the saved policy, and
// "ask" is a no, as the daemon's is, since there is no window to ask in.
func updateHere(data, agent string) func(context.Context, bool, func(json.RawMessage)) (json.RawMessage, error) {
	a := &App{dataDir: data, pending: map[string]bool{}}
	return func(ctx context.Context, install bool, progress func(json.RawMessage)) (json.RawMessage, error) {
		if !install {
			if a.canUpdate() {
				done, _ := a.beginCheck()
				select {
				case <-done:
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			}
			return json.Marshal(a.updateAnswer())
		}
		ans := a.updateAnswer()
		if err := ans.installs(); err != nil {
			return nil, err
		}
		if agent != "" {
			switch savedSettings(data).Policy() {
			case "allow":
			case "deny":
				return nil, errors.New(i18n.T("Bowel 设置为不允许 agent 做变更（设置 > MCP）。请让用户自己修改，或请用户改这项设置。",
					"Bowel is set not to let agents make changes (Settings > MCP). Ask the user to make the change, or to change that setting."))
			default:
				return nil, errors.New(i18n.T("Bowel 没在运行，没法弹窗询问用户。请让用户自己运行 `bowel update`。", "Bowel isn't running, so it can't ask the user. Have the user run `bowel update`."))
			}
		}
		if running(data) { // started since the check: the update is its to do
			return nil, errors.New(i18n.T("Bowel 刚刚启动了，请再运行一次 `bowel update`", "Bowel has just started; run `bowel update` again"))
		}
		if err := os.MkdirAll(data, 0o700); err != nil { // for the word to the next start
			return nil, err
		}
		// What fails is this command's to tell, in its own words: startUpdate
		// logs it too, which here is the same terminal.
		out := log.Writer()
		log.SetOutput(io.Discard)
		defer log.SetOutput(out)
		// Ctrl-C, or an SSH connection that drops, ends the download and
		// removes its files, and does not interrupt putting them in place.
		ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
		defer stop()
		tell := func() {
			if b, err := json.Marshal(a.updateAnswer()); err == nil && progress != nil {
				progress(b)
			}
		}
		a.upd.notify = tell
		a.startUpdate()
		a.upd.mu.Lock()
		done := a.upd.done
		a.upd.mu.Unlock()
		if done != nil {
			select {
			case <-done:
			case <-ctx.Done():
				a.cancelUpdate()
				<-done
			}
		}
		return json.Marshal(a.updateAnswer())
	}
}

// savedSettings are the settings on disk, for a command that runs with no
// bowel: read, and nothing written, as settings.Open might.
func savedSettings(data string) settings.Settings {
	b, err := os.ReadFile(filepath.Join(data, "settings.json"))
	if err != nil {
		b = []byte("{}")
	}
	s, _ := settings.Decode(b)
	return s
}

// ---- TUN's authorization at a terminal ----

// authorizeTunHere is the command line's Env.AuthorizeTun: it installs the
// core TUN runs on as the app does (tun.InstallStep), with sudo at the
// user's terminal in place of the desktop's prompt, which over SSH nobody
// can answer. sudo asks for the password itself; bowel never sees it.
//
// It is all done in the command's own process, from the core beside it.
// The running bowel is only told afterwards (tun_installed): a command
// that ran as root what a socket said would trust whoever listens there.
// done is false when there was nothing to authorize.
func authorizeTunHere(data string) (done bool, err error) {
	bin := bundledCore()
	dst := tun.Path(data, core.TunName(filepath.Base(bin)))
	switch {
	case tun.AsksEachStart:
		return false, errors.New(i18n.T("Windows 每次启动 TUN 都会弹窗询问，没有可以提前做的授权", "Windows asks each time TUN starts; there is nothing to authorize ahead"))
	case osEuid() == 0:
		return false, errors.New(i18n.T("不要用 root 运行这条命令：用运行 Bowel 的那个用户，不加 sudo，需要时它会自己调用 sudo。以 root 运行的 Bowel 不需要授权", "Don't run this as root: run it as the user Bowel runs as, without sudo, which it calls itself. A Bowel that runs as root needs no authorization"))
	}
	tun.SetDevice(savedSettings(data).TunDevice) // the Linux rule names it
	if osTun.installed(dst) && !osTun.stale(bin, dst) && !osTun.needsRule(dst) {
		return false, nil
	}
	step, err := osTun.step(bin, dst)
	if err != nil {
		return false, err
	}
	if err := osTun.terminal(step); err != nil {
		_ = os.Remove(step[1]) // the staged copy; dst is as it was
		return false, err
	}
	if !osTun.installed(dst) {
		return false, errors.New(i18n.T("授权完成了，但装好的内核没有 TUN 需要的权限", "The authorization went through, but the installed core lacks the rights TUN needs"))
	}
	return true, nil
}

// osEuid is who runs the command. Tests replace it.
var osEuid = os.Geteuid
