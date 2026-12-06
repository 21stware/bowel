package main

// 开发工具, inside the 模式 cell: which tools reach the proxy, a switch for
// each, and what quitting will break.

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/devtools"
	"github.com/oboo/moho/internal/i18n"
)

func toolName(id string) string {
	switch id {
	case devtools.Dockerd:
		return i18n.T("Docker 拉镜像", "Docker pulls")
	case devtools.Containers:
		return i18n.T("容器和 docker build", "Containers and docker build")
	case devtools.Shell:
		return i18n.T("终端环境", "Terminal")
	case devtools.Langs:
		return "Go · pip · Homebrew"
	case devtools.GitHTTPS:
		return "Git HTTPS"
	case devtools.GitSSH:
		return "Git SSH"
	}
	return id
}

func toolSub(id string) string {
	switch id {
	case devtools.Dockerd:
		return "Colima · dockerd"
	case devtools.Containers:
		return i18n.T("含里面的 apt、pip、npm", "With the apt, pip and npm inside")
	case devtools.Shell:
		return "zsh"
	case devtools.Langs:
		return i18n.T("读环境变量的工具", "Tools that read the environment")
	case devtools.GitHTTPS:
		return "github.com"
	case devtools.GitSSH:
		return "git@github.com"
	}
	return ""
}

func toolStateWord(s string) string {
	switch s {
	case devtools.On:
		return i18n.T("走 Bowel", "Via Bowel")
	case devtools.Off:
		return i18n.T("不走", "Not via Bowel")
	case devtools.Other:
		return i18n.T("走别的代理", "Another proxy")
	case devtools.Stale:
		return i18n.T("地址过期", "Out of date")
	}
	return i18n.T("未知", "Unknown")
}

func (p *pal) toolStateColor(s string) ui.Color {
	switch s {
	case devtools.On:
		return p.good
	case devtools.Off:
		return p.signal
	case devtools.Other, devtools.Stale:
		return p.warn
	}
	return p.mute
}

func (u *UI) toolWhy(t devtools.Tool) string {
	switch {
	case t.State == devtools.Unknown:
		return i18n.T("读不到有效配置，展开后实测确认", "Couldn't be read. Open it and test")
	case t.Pending:
		return i18n.T("配置已写入，重启 Colima 后生效", "Written. Takes effect when Colima restarts")
	case t.State == devtools.Stale:
		return fmt.Sprintf(i18n.T("指向 %d，Bowel 现在用 %d，工具连不上代理", "Points at %d, but Bowel now uses %d, so it can't reach the proxy"), t.Port, u.snap.Settings.MixedPort)
	case t.Applied == devtools.AppliedProxy:
		return i18n.T("已写入代理，指向 Bowel 当前端口", "Proxy written, pointing at Bowel's current port")
	case t.Applied == devtools.AppliedDirect:
		return i18n.T("已单独关闭这个工具的代理，直接连接", "Its proxy is turned off; it connects directly")
	case t.Source == devtools.SourceFollow:
		return i18n.T("继承终端的环境变量，没有单独配置", "Follows the terminal's environment, with no setting of its own")
	case t.State == devtools.Other:
		return fmt.Sprintf(i18n.T("指向 %s，不是 Bowel 的端口", "Points at %s, which isn't Bowel's port"), t.Value)
	case t.Source == devtools.SourceOwn && t.State == devtools.On:
		return fmt.Sprintf(i18n.T("你自己配的，指向 %s", "Your own setting, pointing at %s"), t.Value)
	case t.Source == devtools.SourceOwn:
		return i18n.T("你自己关掉了代理", "You turned its proxy off yourself")
	}
	return i18n.T("没有配置代理", "No proxy is set")
}

func toolQuitSay(id string) string {
	if id == devtools.Dockerd {
		return i18n.T("docker pull 会失败", "docker pull will fail")
	}
	return i18n.T("新建的容器和 docker build 会失败", "New containers and docker build will fail")
}

func toolsMissing(list []devtools.Tool) []devtools.Tool {
	var out []devtools.Tool
	for _, t := range list {
		if t.State != devtools.On {
			out = append(out, t)
		}
	}
	return out
}

// toolsAtRisk are those that fail without bowel running.
func toolsAtRisk(list []devtools.Tool) []devtools.Tool {
	var out []devtools.Tool
	for _, t := range list {
		if t.Guard == devtools.GuardNeed && t.Applied == devtools.AppliedProxy {
			out = append(out, t)
		}
	}
	return out
}

// The columns that the tools' rows and the sources' rows share, so that
// the two lists line up: name and why, the state, the buttons.
const (
	colState = 76
	colActs  = 206
	colGap   = 14
)

// toolsUI is what the tools' section keeps between frames: the change
// being looked at before it is written, and what the tests found.
type toolsUI struct {
	preview toolPreview
	checks  *toolChecks
}

type toolPreview struct {
	open   bool
	tool   devtools.Tool
	change devtools.Change
	err    string
}

// toolChecks are the tests running and done. They finish on another
// goroutine, hence the lock.
type toolChecks struct {
	mu      sync.Mutex
	running map[string]bool
	done    map[string]toolCheck
}

// toolCheck is a test's result, and the state the tool was in: when that
// changes, the result no longer says anything about it.
type toolCheck struct {
	state string
	check devtools.Check
}

func (h *homeUI) toolChecks() *toolChecks {
	if h.tools.checks == nil {
		h.tools.checks = &toolChecks{running: map[string]bool{}, done: map[string]toolCheck{}}
	}
	return h.tools.checks
}

func (k *toolChecks) get(id string) (running bool, done toolCheck, ok bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	done, ok = k.done[id]
	return k.running[id], done, ok
}

func (k *toolChecks) clear() {
	k.mu.Lock()
	defer k.mu.Unlock()
	clear(k.done)
}

// The app's side of a preview, a write and a test; tests put their own.
var (
	planTool   = func(u *UI, id, kind string) (devtools.Change, error) { return u.app.planTool(id, kind) }
	commitTool = func(u *UI, c devtools.Change) error { return u.app.commitTool(c) }
	testTool   = func(u *UI, id string) devtools.Check { return u.app.testTool(id) }
)

// toolsSection is the section of the expanded 模式 cell: a head with what
// is missing and what can be done to all, then a tool to a row.
func (u *UI) toolsSection(c *ui.Context, p *pal) {
	if !devtools.Supported() {
		return
	}
	h := &u.home
	if u.app != nil && c.Now().Sub(h.toolsAt) > time.Minute {
		h.toolsAt = c.Now()
		go u.app.refreshTools()
	}
	list, miss := u.snap.Tools, toolsMissing(u.snap.Tools)
	line, col := i18n.T("开发工具都已接入流量", "All developer tools are on the proxy"), p.ink2
	if len(miss) > 0 {
		line, col = fmt.Sprintf(i18n.T("%d 个开发工具未接入流量", "%d developer tools aren't on the proxy"), len(miss)), p.warn
	}
	label := i18n.T("查看", "Show")
	if h.toolsList {
		label = i18n.T("收起", "Hide")
	}
	u.toolPreviewDialog(c, p)
	toggle := func() { h.toolsList = !h.toolsList }
	secHead(c.Key("tools-head"), p, i18n.T("开发工具", "Developer tools"), line, col, toggle, func() {
		if u.pending("tools-detect") {
			shimmer(ui.Text(c, i18n.T("正在检测…", "Detecting…")).FontSize(11.5).FontWeight(600).NoWrap(), true, p)
		} else {
			secLink(c.Key("tools-detect"), p, i18n.T("重新检测", "Detect again")).OnClick(func() { u.redetectTools() })
		}
		u.toolsUndoAll(c, p)
		btnChevron(c.Key("tools-toggle"), p, label, h.toolsList).OnClick(toggle)
	})
	if !h.toolsList {
		return
	}
	rowsCard(c.Key("tools"), p, func() {
		for i, t := range list {
			u.toolRow(c, p, t, i == 0)
		}
	})
	ui.Row(c.Key("tools-foot")).Gap(4).Margin(8, 0, 0, 0).AlignItems(ui.Baseline).Wrap().Children(func() {
		if absent := devtools.Absent(list); len(absent) > 0 {
			ui.Text(c, i18n.T("没装的：", "Not installed: ")+strings.Join(absent, " · ")+"　·　").FontSize(11.5).TextColor(p.mute).NoWrap()
		}
		ui.Text(c, i18n.T("在终端里撤销全部：", "To undo all in a terminal: ")).FontSize(11.5).TextColor(p.mute).NoWrap()
		ui.Text(c, "bowel devtools off").Font(actMono).FontSize(11.5).TextColor(p.ink2).NoWrap().Selectable()
	})
}

// redetectTools reads the tools again; what the tests found goes, as it
// may no longer hold.
func (u *UI) redetectTools() {
	u.home.toolChecks().clear()
	if u.app == nil {
		return
	}
	go func() {
		u.app.redetectTools()
		u.toast(fmt.Sprintf(i18n.T("已重新检测 %d 个开发工具", "Detected %d developer tools again"), len(u.app.toolsView())))
	}()
}

// secHead is the head of a section of the expanded 模式 cell: its kicker,
// a sentence, and its controls on the right.
// A press anywhere on it but its controls does toggle, showing or hiding
// its rows, rather than going through to the cell, which would close.
func secHead(c *ui.Context, p *pal, title, line string, col ui.Color, toggle func(), controls func()) {
	b := ui.ButtonBase(c).Row().Gap(10).Margin(22, 0, 8, 0).AlignItems(ui.Center).Justify(ui.Start).Cursor(ui.CursorPointer).Role(ui.RoleGroup).OnClick(toggle)
	b.Children(func() {
		kicker(c, p, title).NoWrap()
		ui.Text(c, line).FontSize(12).FontWeight(600).TextColor(col).Grow(1).Basis(0).MinWidth(0).MaxLines(1).Ellipsis("…")
		ui.Row(c).Gap(12).AlignItems(ui.Center).Shrink(0).Children(controls)
	})
}

// secLink is a word to press in a section's head.
func secLink(c *ui.Context, p *pal, label string) ui.Element {
	b := ui.ButtonBase(c).Padding(4, 0)
	col := p.ink
	if b.Hovered() {
		col = p.ink2
	}
	return b.Children(func() { p.word(c, label).FontSize(11.5).FontWeight(600).TextColor(col).NoWrap() })
}

// rowsCard is the card that a section's rows sit in.
func rowsCard(c *ui.Context, p *pal, rows func()) {
	ui.Column(c).Radius(p.r(11)).Background(p.card).Border(1, p.hair).Clip().Children(rows)
}

// gridRow is one row on the shared columns: name and what it is, state,
// buttons, then a line under all three and whatever opens under it.
// A press on it where nothing answers does click, if there is one, and
// never goes through to the cell, which would close.
func gridRow(c *ui.Context, p *pal, first bool, name, sub string, state func(), acts func(), under func(), click func()) {
	r := ui.ButtonBase(c.Key("row")).Column().AlignItems(ui.Stretch).Justify(ui.Start).Padding(9, 14).Cursor(ui.CursorDefault).Role(ui.RoleGroup)
	if click != nil {
		r.Cursor(ui.CursorPointer).OnClick(click)
	} else {
		r.OnClick(func() {})
	}
	if !first {
		r.BorderWidth(1, 0, 0, 0).BorderColor(p.hair2)
	}
	r.Children(func() {
		ui.Row(c).Gap(colGap).AlignItems(ui.Center).MinHeight(26).Children(func() {
			ui.Row(c).Gap(7).AlignItems(ui.Baseline).Grow(1).Basis(0).MinWidth(0).Children(func() {
				disp(ui.Text(c, name), p).FontSize(13).FontWeight(700).TextColor(p.ink).NoWrap()
				if sub != "" {
					ui.Text(c, sub).FontSize(11.5).TextColor(p.mute).SingleLine().MinWidth(0).Shrink(1)
				}
			})
			ui.Column(c).Width(colState).Shrink(0).Children(state)
			ui.Row(c).MinWidth(colActs).Shrink(0).Gap(6).Justify(ui.End).AlignItems(ui.Center).Children(acts)
		})
		if under != nil {
			under()
		}
	})
}

// tb is a row's small round button; primary is the one to press.
func tb(c *ui.Context, p *pal, label string, primary bool) ui.Element {
	return tbIn(c, p, label, primary, false)
}

func tbIn(c *ui.Context, p *pal, label string, primary, warn bool) ui.Element {
	b := ui.ButtonBase(c).Padding(3, 10).Radius(p.r(999))
	col := p.ink
	switch {
	case warn:
		b.Background(p.warn)
		col = ui.RGB(255, 255, 255)
	case primary:
		b.Background(p.ink)
		col = p.paper
	case b.Hovered():
		b.Background(p.hair2).Border(1, p.hair)
	default:
		b.Border(1, p.hair)
	}
	return b.Children(func() { p.word(c, label).FontSize(12).FontWeight(600).TextColor(col).NoWrap() })
}

func (u *UI) toolsUndoAll(c *ui.Context, p *pal) {
	h := &u.home
	var mine int
	restarts := false
	for _, t := range u.snap.Tools {
		if t.Source == devtools.SourceBowel {
			mine++
			restarts = restarts || t.Restart
		}
	}
	if mine == 0 {
		return
	}
	label := fmt.Sprintf(i18n.T("全部撤销 %d", "Undo all %d"), mine)
	if h.toolsArmed {
		label = i18n.T("再点一次，会重启 Colima", "Press again; Colima will restart")
	}
	shimmer(secLink(c.Key("tools-undo"), p, label).OnClick(func() {
		if restarts && !h.toolsArmed {
			h.toolsArmed = true
			return
		}
		h.toolsArmed = false
		u.do(u.app.undoAllTools)
	}), u.pending("tools"), p)
}

func (u *UI) toolRow(c *ui.Context, p *pal, t devtools.Tool, first bool) {
	running, done, tested := u.home.toolChecks().get(t.ID)
	tested = tested && done.state == t.State
	ui.Column(c.Key(t.ID)).Children(func() {
		gridRow(c, p, first, toolName(t.ID), toolSubOf(t), func() {
			ui.Text(c, toolStateWord(t.State)).FontSize(12).FontWeight(600).TextColor(p.toolStateColor(t.State)).MaxLines(2)
		}, func() {
			u.toolActions(c, p, t, running)
		}, func() {
			why, col := u.toolWhy(t), p.mute
			if tested {
				why, col = checkWord(done.check), p.checkColor(done.check)
			}
			if running {
				why = ""
			}
			if why != "" {
				ui.Text(c, why).FontSize(11.5).TextColor(col).Margin(2, 0, 0, 0).MaxLines(2).Ellipsis("…").Tooltip(why)
			}
		}, nil)
	})
}

func (p *pal) checkColor(k devtools.Check) ui.Color {
	if k.OK() {
		return p.good
	}
	return p.warn
}

// checkWord is what a test found, in a sentence.
func checkWord(k devtools.Check) string {
	took := fmt.Sprintf("%.1f s", k.Took.Seconds())
	switch k.Result {
	case devtools.CheckOK:
		return fmt.Sprintf(i18n.T("✓ %s 经 Bowel（%s）成功 · %s", "✓ %s went through Bowel (%s) · %s"), k.What, k.Via, took)
	case devtools.CheckDirect:
		return fmt.Sprintf(i18n.T("✗ %s 没有经过 Bowel，直接连了出去", "✗ %s didn't go through Bowel; it connected directly"), k.What)
	case devtools.CheckElsewhere:
		return fmt.Sprintf(i18n.T("✗ %s 连到了 %s，不是 Bowel 的端口", "✗ %s connected to %s, which isn't Bowel's port"), k.What, k.Via)
	case devtools.CheckFailed:
		return fmt.Sprintf(i18n.T("✗ %s 到了 Bowel，但没有成功：%s", "✗ %s reached Bowel but failed: %s"), k.What, k.Detail)
	}
	return fmt.Sprintf(i18n.T("✗ 没测成：%s", "✗ Couldn't test: %s"), k.Detail)
}

// testToolNow runs a tool's test in the background.
func (u *UI) testToolNow(t devtools.Tool) {
	k := u.home.toolChecks()
	k.mu.Lock()
	if k.running[t.ID] {
		k.mu.Unlock()
		return
	}
	k.running[t.ID] = true
	k.mu.Unlock()
	go func() {
		r := testTool(u, t.ID)
		k.mu.Lock()
		delete(k.running, t.ID)
		k.done[t.ID] = toolCheck{state: t.State, check: r}
		k.mu.Unlock()
		if u.win != nil {
			u.win.Update(func() {})
		}
	}()
}

// toolActions are the row's buttons, or why there are none.
func (u *UI) toolActions(c *ui.Context, p *pal, t devtools.Tool, testing bool) {
	if u.pending("tool:" + t.ID) {
		word := i18n.T("正在写入…", "Writing…")
		if t.Restart {
			word = i18n.T("正在重启 Colima…", "Restarting Colima…")
		}
		shimmer(ui.Text(c, word).FontSize(12).TextColor(p.ink2).NoWrap(), true, p)
		return
	}
	if testing {
		shimmer(ui.Text(c, i18n.T("正在测试…", "Testing…")).FontSize(12).TextColor(p.ink2).NoWrap(), true, p)
		return
	}
	if t.ID == devtools.Shell {
		tb(c.Key("copy"), p, i18n.T("复制命令", "Copy command"), false).Tooltip(i18n.T("只影响贴入的那个终端窗口", "Only the terminal window you paste it into")).OnClick(func() {
			c.WriteClipboard(u.snap.Dev.Exports)
			u.toast(i18n.T("已复制代理命令", "Proxy command copied"))
		})
	}
	if t.State == devtools.On && devtools.Testable(t.ID) {
		tb(c.Key("test"), p, i18n.T("测试", "Test"), false).Tooltip(i18n.T("真的发一次请求，看它是不是经过 Bowel", "Send a real request and see whether it goes through Bowel")).OnClick(func() { u.testToolNow(t) })
	}
	var acted bool
	action := func(kind, label string, preview bool) {
		if kind == "" {
			return
		}
		acted = true
		u.toolButton(c, p, t, kind, label, preview)
	}
	action(t.ProxyAction(), map[string]string{
		devtools.KindApply:  i18n.T("接入", "Connect"),
		devtools.KindUpdate: i18n.T("更新地址", "Update address"),
		devtools.KindUndo:   i18n.T("恢复代理", "Restore proxy"),
	}[t.ProxyAction()], true)
	action(t.DirectAction(), map[string]string{
		devtools.KindUndo:   i18n.T("撤销", "Undo"),
		devtools.KindDirect: i18n.T("改为直连", "Make direct"),
	}[t.DirectAction()], t.DirectAction() == devtools.KindDirect)
	if acted || t.ID == devtools.Shell {
		return
	}
	switch t.Source {
	case devtools.SourceOwn:
		ui.Text(c, i18n.T("你自己配的", "Your own setting")).FontSize(12).TextColor(p.mute).NoWrap()
	case devtools.SourceFollow:
		ui.Text(c, i18n.T("跟随终端", "Follows the terminal")).FontSize(12).TextColor(p.mute).NoWrap()
	}
}

// toolButton does its change. One that writes a tool's config first shows
// what it will write; one that restarts Colima, and so stops the
// containers, first asks for a second click.
func (u *UI) toolButton(c *ui.Context, p *pal, t devtools.Tool, kind, label string, preview bool) {
	h := &u.home
	armed := t.Restart && h.toolArmed == t.ID+kind
	if armed {
		label = i18n.T("再点一次，会重启 Colima", "Press again; Colima will restart")
	}
	b := tbIn(c.Key(kind), p, label, kind == devtools.KindApply || kind == devtools.KindUpdate, armed).OnClick(func() {
		if t.Restart && !armed {
			h.toolArmed = t.ID + kind
			return
		}
		h.toolArmed = ""
		if preview {
			u.previewTool(t, kind)
			return
		}
		u.do(func() error { return u.app.changeTool(t.ID, kind) })
	})
	switch {
	case kind != devtools.KindApply:
	case t.Guard == devtools.GuardNeed:
		b.Tooltip(i18n.T("Bowel 不运行时，这个工具会连不上代理", "When Bowel isn't running, this tool can't reach the proxy"))
	case t.Guard == devtools.GuardAuto:
		b.Tooltip(i18n.T("Bowel 不运行时自动直连，不受影响", "When Bowel isn't running, it connects directly"))
	}
}

// previewTool works out what a change will write and shows it; nothing is
// written until 写入.
func (u *UI) previewTool(t devtools.Tool, kind string) {
	ch, err := planTool(u, t.ID, kind)
	pv := toolPreview{open: true, tool: t, change: ch}
	if err != nil {
		pv.err = err.Error()
	}
	u.home.tools.preview = pv
}

// diffContext is how many unchanged lines show around a change.
const diffContext = 2

func (u *UI) toolPreviewDialog(c *ui.Context, p *pal) {
	pv := &u.home.tools.preview
	if !pv.open {
		return
	}
	t := pv.tool
	ui.Modal(c.Key("tool-preview"), &pv.open, func() {
		ui.Column(c).Gap(10).Width(520).Children(func() {
			disp(ui.Text(c, fmt.Sprintf(i18n.T("%s：写入前看一下", "%s: look before it's written"), toolName(t.ID))), p).FontSize(18).FontWeight(700).TextColor(p.ink)
			switch {
			case pv.err != "":
				ui.Text(c, pv.err).FontSize(12.5).TextColor(p.warn)
			case len(pv.change.Files) == 0:
				ui.Text(c, i18n.T("文件里已经是这样了，不用改。", "The file already says this; there's nothing to change.")).FontSize(12.5).TextColor(p.ink2)
			}
			ui.Scroll(c.Key("diffs")).MaxHeight(340).Children(func() {
				for _, f := range pv.change.Files {
					ui.Column(c.Key(f.File)).Gap(6).Margin(0, 0, 8, 0).Children(func() {
						ui.Row(c).Gap(4).AlignItems(ui.Baseline).Children(func() {
							ui.Text(c, i18n.T("会改 ", "Changes ")).FontSize(12.5).TextColor(p.ink2).NoWrap()
							ui.Text(c, f.File).Font(actMono).FontSize(12).TextColor(p.ink).NoWrap()
						})
						diffBox(c, p, f.Diff(diffContext))
					})
				}
			})
			if t.Restart && len(pv.change.Files) > 0 {
				ui.Text(c, i18n.T("Colima 会重启，正在运行的容器会停下。", "Colima will restart, and the running containers will stop.")).FontSize(12.5).FontWeight(600).TextColor(p.warn)
			}
			ui.Row(c).Gap(8).Margin(4, 0, 0, 0).Justify(ui.End).Children(func() {
				if pv.err != "" || len(pv.change.Files) == 0 {
					btn(c.Key("preview-close"), p, i18n.T("关闭", "Close")).OnClick(func() { pv.open = false })
					return
				}
				btn(c.Key("preview-cancel"), p, i18n.T("取消", "Cancel")).OnClick(func() { pv.open = false })
				ok := i18n.T("写入", "Write")
				if t.Restart {
					ok = i18n.T("写入并重启 Colima", "Write and restart Colima")
				}
				ch := pv.change
				pill(c.Key("preview-ok"), p, ok, true).OnClick(func() {
					pv.open = false
					u.home.toolChecks().clear()
					u.do(func() error { return commitTool(u, ch) })
				})
			})
		})
	})
}

// diffBox is a file's change, a line to a row: removed lines red, added
// green, a … where unchanged lines are left out.
func diffBox(c *ui.Context, p *pal, lines []devtools.DiffLine) {
	// A line is never broken: long ones scroll sideways, as in a terminal.
	ui.ScrollHorizontal(c).Padding(8, 0).Radius(p.r(8)).Background(p.card).Border(1, p.hair).Children(func() {
		ui.Column(c).MinWidth(0).Children(func() { diffLinesOf(c, p, lines) })
	})
}

func diffLinesOf(c *ui.Context, p *pal, lines []devtools.DiffLine) {
	for i, l := range lines {
		text, col := string(l.Op)+" "+l.Text, p.ink2
		row := ui.Row(c.Key(fmt.Sprint(i))).Padding(0, 12)
		switch l.Op {
		case '+':
			col = p.good
			row.Background(p.good.Alpha(.09))
		case '-':
			col = p.signal
			row.Background(p.signal.Alpha(.08))
		case '…':
			text, col = "…", p.mute
		}
		row.Children(func() {
			ui.Text(c, text).Font(actMono).FontSize(11.5).LineHeight(1.65).TextColor(col).NoWrap().Selectable()
		})
	}
}

// askQuit quits, first saying what will stop working if anything will.
// Only bowel's own quit commands come here: the system's, which a logout
// also uses, must not be held up.
func (u *UI) askQuit() {
	if len(toolsAtRisk(u.snap.Tools)) == 0 {
		mygo.App.Quit()
		return
	}
	u.panelShow(func() { u.quitOpen = true })
}

func (u *UI) quitDialog(c *ui.Context, p *pal) {
	if !u.quitOpen {
		return
	}
	risk := toolsAtRisk(u.snap.Tools)
	var can []devtools.Tool
	for _, t := range risk {
		if !t.Restart {
			can = append(can, t)
		}
	}
	ui.Modal(c.Key("quit-tools"), &u.quitOpen, func() {
		ui.Column(c).Gap(10).Width(420).Children(func() {
			disp(ui.Text(c, fmt.Sprintf(i18n.T("退出后，%d 个工具会连不上", "After quitting, %d tools won't connect"), len(risk))), p).FontSize(18).FontWeight(700).TextColor(p.ink)
			for _, t := range risk {
				say := toolQuitSay(t.ID)
				if t.Restart {
					say += i18n.T("。撤销要重启 Colima，不在退出时处理", ". Undoing restarts Colima, so it isn't done on the way out")
				}
				ui.Column(c.Key(t.ID)).Gap(1).Children(func() {
					ui.Text(c, toolName(t.ID)).FontSize(12.5).FontWeight(600).TextColor(p.ink)
					ui.Text(c, say).FontSize(12.5).TextColor(p.mute)
				})
			}
			ui.Row(c).Gap(8).Margin(4, 0, 0, 0).Children(func() {
				if len(can) > 0 {
					pill(c.Key("undo-quit"), p, fmt.Sprintf(i18n.T("撤销 %d 项后退出", "Undo %d and quit"), len(can)), true).OnClick(func() {
						u.quitOpen = false
						u.do(func() error {
							defer mygo.App.Quit()
							for _, t := range can {
								if err := u.app.changeTool(t.ID, devtools.KindUndo); err != nil {
									return err
								}
							}
							return nil
						})
					})
				}
				btn(c.Key("force-quit"), p, i18n.T("仍然退出", "Quit anyway")).OnClick(func() { u.quitOpen = false; mygo.App.Quit() })
				btn(c.Key("cancel-quit"), p, i18n.T("取消", "Cancel")).OnClick(func() { u.quitOpen = false })
			})
		})
	})
}
