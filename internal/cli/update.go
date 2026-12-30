package cli

// `bowel update`: Bowel itself, not the subscriptions (`bowel providers
// update`). The running bowel looks for the new version and installs it,
// as its window's button would; with none running, the main package does
// the same in this process (Env.Update). Neither restarts what runs.
//
// `bowel tun authorize` is here too: an update can bring a new core, and
// the copy TUN runs on takes an administrator to replace.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/oboo/moho/internal/i18n"
)

// ExitUpdate is `bowel update --check` saying that there is a new version:
// apart from 0 (none) and 1 (it could not tell). dnf check-update has the
// same.
const ExitUpdate = 100

// exitCode ends a command with a code of its own and no message.
type exitCode int

func (e exitCode) Error() string { return fmt.Sprintf("exit code %d", int(e)) }

// updateInfo is the main package's updateAnswer (app_update_cli.go).
type updateInfo struct {
	Current        string    `json:"current"`
	Latest         string    `json:"latest"`
	Available      bool      `json:"available"`
	Status         string    `json:"status"` // available, downloading, ready, restarting, failed
	Percent        int       `json:"percent"`
	Error          string    `json:"error"`
	Date           time.Time `json:"date"`
	URL            string    `json:"url"`
	CanUpdate      bool      `json:"canUpdate"`
	Reason         string    `json:"reason"`
	Command        string    `json:"command"`
	Blocked        string    `json:"blocked"`
	Checking       bool      `json:"checking"`
	CheckError     string    `json:"checkError"`
	Running        string    `json:"running"`
	Restart        string    `json:"restart"`
	RestartCommand string    `json:"restartCommand"`
}

// installed: the new version is in place and waits for a restart.
func (u updateInfo) installed() bool { return u.Status == "ready" || u.Status == "restarting" }

// checkFailed is why the check said nothing, "" when it did: a version
// found by an earlier one still counts.
func (u updateInfo) checkFailed() string {
	if u.Available || u.installed() {
		return ""
	}
	return u.CheckError
}

func downloading(u updateInfo) string {
	if u.Percent >= 100 {
		return fmt.Sprintf(i18n.T("正在安装 Bowel %s…", "Installing Bowel %s…"), u.Latest)
	}
	return fmt.Sprintf(i18n.T("正在下载 Bowel %s… %d%%", "Downloading Bowel %s… %d%%"), u.Latest, u.Percent)
}

func upToDate(u updateInfo) string {
	return fmt.Sprintf(i18n.T("Bowel %s 已是最新版本", "Bowel %s is the latest version"), u.Current)
}

func checkFailure(why string) string {
	return i18n.T("检查更新失败：", "Could not check for updates: ") + why
}

func runUpdate(c *Ctx) error {
	stop := c.spin(i18n.T("正在检查新版本…", "Looking for a new version…"))
	var st updateInfo
	raw, err := c.get("update_status", map[string]any{"check": "wait"}, &st)
	var gone errNotRunning
	here := errors.As(err, &gone) && !gone.inCopy && c.env.Update != nil
	if here {
		raw, err = c.env.Update(c.env.Context, false, nil)
		if err == nil {
			err = json.Unmarshal(raw, &st)
		}
	}
	stop()
	switch {
	case err != nil:
		return err
	case !st.CanUpdate:
		return c.cantUpdate(raw, st)
	case st.checkFailed() != "":
		return c.updateFailed(raw, checkFailure(st.checkFailed()))
	case c.has("check"):
		return c.updateChecked(raw, st)
	case st.installed():
		c.updateInstalled(raw, st)
		return nil
	case !st.Available:
		c.done(raw, upToDate(st))
		return nil
	case st.Blocked != "":
		return c.updateFailed(raw, st.Blocked)
	}

	show, end := c.progress()
	if here {
		raw, err = c.env.Update(c.env.Context, true, func(raw json.RawMessage) {
			var u updateInfo
			if json.Unmarshal(raw, &u) == nil && u.Status == "downloading" {
				show(downloading(u))
			}
		})
	} else {
		raw, err = c.installAndWait(func(u updateInfo) { show(downloading(u)) })
	}
	end()
	if err != nil {
		return err
	}
	st = updateInfo{}
	if err := json.Unmarshal(raw, &st); err != nil {
		return err
	}
	switch {
	case st.installed():
		c.updateInstalled(raw, st)
		return nil
	case st.Status == "failed":
		return c.updateFailed(raw, i18n.T("更新失败：", "The update failed: ")+st.Error)
	}
	return c.updateFailed(raw, i18n.T("更新已取消，没有安装", "The update was canceled; nothing was installed"))
}

// installAndWait has the running bowel install the update, and asks how
// far it is until it has ended.
func (c *Ctx) installAndWait(show func(updateInfo)) (json.RawMessage, error) {
	var st updateInfo
	raw, err := c.get("update_install", nil, &st)
	for err == nil && st.Status == "downloading" {
		show(st)
		select {
		case <-c.env.Context.Done():
			return nil, c.env.Context.Err()
		case <-time.After(c.env.Poll):
		}
		st = updateInfo{}
		if raw, err = c.get("update_status", nil, &st); err != nil {
			return nil, fmt.Errorf(i18n.T("%w 新版本不一定装上了，用 `bowel update --check` 查看。", "%w The new version may not be installed; see `bowel update --check`."), err)
		}
	}
	return raw, err
}

// updateFailed ends in failure for why: with --json, beside the answer.
func (c *Ctx) updateFailed(raw json.RawMessage, why string) error {
	if c.json {
		c.report(raw, false)
	}
	return errors.New(why)
}

// cantUpdate is the end for a copy that something else updates: which
// version it is, why, and what to run.
func (c *Ctx) cantUpdate(raw json.RawMessage, st updateInfo) error {
	why := st.Reason
	if !c.json {
		fmt.Fprintln(c.out, fmt.Sprintf(i18n.T("当前版本 %s", "Version %s"), st.Current))
		if st.Command != "" {
			why += "\n  " + st.Command
		}
	}
	return c.updateFailed(raw, why)
}

// updateChecked is `bowel update --check`.
func (c *Ctx) updateChecked(raw json.RawMessage, st updateInfo) error {
	var end error
	if st.Available {
		end = exitCode(ExitUpdate)
	}
	if c.json {
		c.printJSON(raw, false)
		return end
	}
	switch {
	case st.installed():
		c.sayInstalled(st)
	case !st.Available:
		fmt.Fprintln(c.out, c.paint(green, "✓ ")+upToDate(st))
	default:
		latest := st.Latest
		if !st.Date.IsZero() {
			latest += " (" + st.Date.Local().Format("2006-01-02") + ")"
		}
		fmt.Fprintf(c.out, i18n.T("有新版本 %s，当前版本 %s", "There is a new version, %s; this is %s")+"\n", c.paint(green, latest), st.Current)
		if st.URL != "" {
			fmt.Fprintln(c.out, "  "+c.paint(gray, i18n.T("更新内容", "What's new")+"  "+st.URL))
		}
		switch {
		case st.Status == "downloading":
			fmt.Fprintln(c.out, "  "+downloading(st))
		case st.Blocked != "":
			c.warn(st.Blocked)
		default:
			fmt.Fprintln(c.out, "  "+i18n.T("用 `bowel update` 安装", "Install it with `bowel update`"))
		}
	}
	return end
}

// updateInstalled reports an update that is in place.
func (c *Ctx) updateInstalled(raw json.RawMessage, st updateInfo) {
	if c.json {
		c.report(raw, true)
		return
	}
	c.sayInstalled(st)
}

func (c *Ctx) sayInstalled(st updateInfo) {
	fmt.Fprintln(c.out, c.paint(green, "✓ ")+fmt.Sprintf(i18n.T("已安装 Bowel %s", "Bowel %s is installed"), st.Latest))
	if st.Running == "" {
		fmt.Fprintln(c.out, "  "+i18n.T("Bowel 没在运行，下次启动就是新版本。用着另一个数据目录的 daemon 要自己重启。", "Bowel isn't running; the next start is the new version. Restart any daemon that uses another data folder yourself."))
		return
	}
	c.warn(st.Restart)
	if st.RestartCommand != "" {
		fmt.Fprintln(c.out, "  "+st.RestartCommand)
	}
}

// progress shows a line that changes, on a terminal only, until end.
func (c *Ctx) progress() (show func(string), end func()) {
	if !c.env.TTY || c.json {
		return func(string) {}, func() {}
	}
	return func(s string) { fmt.Fprint(c.errw, "\r"+s+"\x1b[K") }, func() { fmt.Fprint(c.errw, "\r\x1b[2K") }
}

// runTunAuthorize installs the core TUN runs on with sudo at this
// terminal, in this process, and has the running bowel move to it. It is
// the user's alone, whatever the policy for agents: with a password sudo
// remembers, an agent's would pass without anyone being asked.
func runTunAuthorize(c *Ctx) error {
	if Agent(c.env.Getenv) != "" {
		return errors.New(i18n.T("只有用户本人能授权 TUN：请让用户在自己的终端里运行 `bowel tun authorize`。", "Only the user can authorize TUN: have them run `bowel tun authorize` in a terminal of their own."))
	}
	person := c.env.Person
	if person == nil {
		person = func() bool { return atTerminal(os.Stdin) }
	}
	if !person() {
		return errors.New(i18n.T("`bowel tun authorize` 要在终端里运行：sudo 会在那里问你的密码（SSH 用 `ssh -t`）", "`bowel tun authorize` needs a terminal, where sudo asks for your password (`ssh -t` over SSH)"))
	}
	if c.env.AuthorizeTun == nil {
		return errors.New("tun authorize: not available")
	}
	if !c.json {
		fmt.Fprintln(c.out, i18n.T("TUN 用的内核要以管理员身份安装。如果需要密码，由 sudo 在下面询问，Bowel 看不到它。", "The core TUN runs on is installed as an administrator. If a password is needed, sudo asks for it below; Bowel doesn't see it."))
	}
	did, err := c.env.AuthorizeTun()
	if err != nil {
		return err
	}
	var out struct {
		Taken    bool      `json:"taken"`
		Takeover *takeover `json:"takeover"` // when TUN is wanted
	}
	raw, err := c.get("tun_installed", map[string]any{"installed": did}, &out)
	var gone errNotRunning
	switch {
	case errors.As(err, &gone):
		raw, _ = json.Marshal(map[string]any{"taken": false})
	case err != nil && did:
		return fmt.Errorf(i18n.T("内核已经授权并装好，但运行中的 Bowel 没有换上它，重启 Bowel 即可：%w", "The core is authorized and installed, but the running Bowel didn't move to it; restarting Bowel does: %w"), err)
	case err != nil:
		return err
	}
	switch {
	case out.Takeover != nil && out.Takeover.Tun.failed():
		return c.failedOn(raw, *out.Takeover, tunFailure())
	case !did && !out.Taken:
		c.done(raw, i18n.T("TUN 已经授权过了，不需要再授权", "TUN is authorized already; there is nothing to do"))
	case out.Takeover != nil:
		c.done(raw, i18n.T("TUN 已授权，并换上了新的内核", "TUN is authorized and runs on the new core"))
	default:
		c.done(raw, i18n.T("TUN 已授权，用 `bowel tun on` 打开", "TUN is authorized; turn it on with `bowel tun on`"))
	}
	return nil
}

// UpdateFunc is Env.Update: it looks for a new version in this process, or
// with install puts the one found in place, calling progress as it goes.
// It answers in the JSON of the update_status tool.
type UpdateFunc = func(ctx context.Context, install bool, progress func(json.RawMessage)) (json.RawMessage, error)
