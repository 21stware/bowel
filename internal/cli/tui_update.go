package cli

// Updating Bowel on the overview of `bowel tui`: c looks for a new
// version, U installs the one found. The running bowel does the work and
// the page asks how far it is, so nothing here waits on the network.

import (
	"errors"
	"fmt"
	"strings"

	"github.com/oboo/moho/internal/i18n"
)

// loadUpdate reads where updating has got to, having bowel look for a new
// version first as check says ("" not, "start", "due"). A bowel that
// knows nothing of it, an older one, is not asked again.
func (t *tui) loadUpdate(check string) error {
	args := map[string]any{}
	if check != "" {
		args["check"] = check
	}
	var out updateInfo
	if _, err := t.c.get("update_status", args, &out); err != nil {
		var gone errNotRunning
		if t.c.cl != nil && !errors.As(err, &gone) {
			t.noUpdate = true
		}
		t.upd = updateInfo{}
		return err
	}
	was := t.upd
	t.upd = out
	// What the user asked for is told as it ends.
	switch {
	case t.checked && was.Checking && !out.Checking:
		switch {
		case out.checkFailed() != "":
			t.say(checkFailure(out.checkFailed()), true)
		case !out.Available && !out.installed():
			t.say(upToDate(out), false)
		}
	case was.Status == "downloading" && out.installed():
		t.say(fmt.Sprintf(i18n.T("已安装 Bowel %s", "Bowel %s is installed"), out.Latest), false)
	}
	return nil
}

// pollUpdate is loadUpdate as the overview is read: every second while
// something is under way.
func (t *tui) pollUpdate(slow bool) {
	if !t.noUpdate && (slow || t.upd.Checking || t.upd.Status == "downloading") {
		_ = t.loadUpdate("") // a connection that is gone shows on the page's own read
	}
}

// checkUpdate is the key c.
func (t *tui) checkUpdate() {
	t.checked = true
	if err := t.loadUpdate("start"); err != nil {
		t.say(err.Error(), true)
	}
}

// startUpdate is the key U.
func (t *tui) startUpdate() {
	u := t.upd
	switch {
	case t.noUpdate, !u.CanUpdate, u.Latest == "":
		t.checkUpdate() // says why not, or finds one
	case u.Status == "downloading": // its line says how far
	case u.installed():
		t.say(u.Restart, false)
	case !u.Available:
		t.say(upToDate(u), false)
	case u.Blocked != "":
		t.say(u.Blocked, true)
	default:
		t.confirm = &ask{fmt.Sprintf(i18n.T("更新到 Bowel %s？重启后才换上新版本，现在的网络不受影响", "Update to Bowel %s? It takes effect after a restart; the network goes on as it is"), u.Latest), func() {
			t.call(i18n.T("正在开始更新…", "Starting the update…"), fmt.Sprintf(i18n.T("开始下载 Bowel %s", "Downloading Bowel %s"), u.Latest), "update_install", nil)
		}}
	}
}

// updateLines are the overview's lines about updating: none while there
// is nothing to tell.
func (t *tui) updateLines() []string {
	u := t.upd
	var lines []string
	color := yellow
	add := func(s string) { lines = append(lines, fold(s, max(t.w-4, 16))...) }
	switch {
	case u.Current == "": // not known
	case !u.CanUpdate:
		if t.checked {
			add(u.Reason)
			if u.Command != "" {
				lines = append(lines, u.Command)
			}
		}
	case u.Status == "downloading":
		add(downloading(u))
	case u.installed():
		color = green
		add(fmt.Sprintf(i18n.T("已安装 Bowel %s", "Bowel %s is installed"), u.Latest) + i18n.T("。", ". ") + u.Restart)
		if u.RestartCommand != "" {
			lines = append(lines, u.RestartCommand)
		}
	case u.Available && u.Blocked != "":
		add(fmt.Sprintf(i18n.T("有新版本 %s，但这台电脑还不能更新：%s", "There is a new version, %s, but this computer can't take it yet: %s"), u.Latest, u.Blocked))
	case u.Status == "failed":
		color = red
		add(i18n.T("更新失败：", "The update failed: ") + u.Error + i18n.T("。按 U 重试。", ". Press U to try again."))
	case u.Available:
		add(fmt.Sprintf(i18n.T("有新版本 %s，按 U 更新", "There is a new version, %s: press U to update"), u.Latest))
	case u.Checking:
		color = gray
		add(i18n.T("正在检查新版本…", "Looking for a new version…"))
	}
	for i, l := range lines {
		lines[i] = "  " + t.paint(color, l)
	}
	return lines
}

// fold breaks s into lines of at most w columns, at spaces where it can.
func fold(s string, w int) []string {
	var out []string
	for dispWidth(s) > w {
		n, cut, space := 0, 0, 0
		for i, r := range s {
			if n += dispWidth(string(r)); n > w {
				break
			}
			cut = i + len(string(r))
			if r == ' ' {
				space = cut
			}
		}
		if space > cut/2 {
			cut = space
		}
		if cut == 0 {
			break
		}
		out = append(out, strings.TrimRight(s[:cut], " "))
		s = s[cut:]
	}
	return append(out, s)
}
