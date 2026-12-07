package main

// 设置 > MCP: what agents may do, how to connect one, and what they did.

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
)

// shellQuote quotes s for a shell when it needs it.
func shellQuote(s string) string {
	if s != "" && !strings.ContainsAny(s, " \t'\"\\$`!*?[](){};&|<>#~") {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// mcpClaudeCommand is the command that registers bowel with Claude Code.
func mcpClaudeCommand(exe string) string {
	return "claude mcp add --scope user bowel -- " + shellQuote(exe) + " mcp"
}

// mcpJSON is bowel's entry for clients configured with a JSON file
// (Claude Desktop, Cursor, …).
func mcpJSON(exe string) string {
	type server struct {
		Command string   `json:"command"`
		Args    []string `json:"args"`
	}
	b, _ := json.MarshalIndent(map[string]any{"mcpServers": map[string]server{"bowel": {exe, []string{"mcp"}}}}, "", "  ")
	return string(b)
}

func (u *UI) mcpSection(p *pal, s settings.Settings) {
	sectionNote(p, i18n.T("让 Claude Code 等 agent 通过 MCP 读取并修改 Bowel 的配置", "Let agents such as Claude Code read and change Bowel's configuration over MCP"))
	optRow(p, i18n.T("agent 变更时", "When an agent makes a change"), i18n.T("读取总是允许；修改时先问你、直接允许，或一律拒绝", "Reading is always allowed; a change asks you first, goes through, or is refused"), func() {
		names := []string{i18n.T("询问", "Ask"), i18n.T("始终允许", "Always allow"), i18n.T("不允许", "Don't allow")}
		sel := max(0, slices.Index(settings.MCPPolicies, s.Policy()))
		// TODO(mygo 1.0): actSeg no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if actSeg(p, &sel, names).Changed() && settings.MCPPolicies[sel] != s.Policy() {
			v := settings.MCPPolicies[sel]
			u.setOpt(func(s *settings.Settings) { s.MCPPolicy = v })
		}
	})

	optHeading(p, i18n.T("接入 agent", "Connect an agent"))
	exe := mcpCommand()
	u.mcpSnippet(p, "mcpClaude", "Claude Code", i18n.T("在终端运行这条命令", "Run this command in a terminal"), mcpClaudeCommand(exe))
	u.mcpSnippet(p, "mcpJSON", i18n.T("其他客户端", "Other clients"), i18n.T("加到客户端的 MCP 配置里（stdio）；Bowel 没开时会自己打开", "Add this to the client's MCP config (stdio); Bowel opens itself when it isn't running"), mcpJSON(exe))
	if searching() {
		return
	}
	state := i18n.T("运行中", "Running")
	if e := mcpErr.Load(); e == nil {
		state = "—"
	} else if *e != "" {
		state = i18n.T("未运行", "Stopped") + " · " + firstLine(*e)
	}
	// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Padding(11, 0), style.BorderColor(p.hair2), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		sock := "—"
		if u.app != nil {
			sock = mcpSocket(u.app.dataDir)
		}
		rows := [][2]string{{i18n.T("服务", "Server"), state}, {i18n.T("套接字", "Socket"), sock}}
		// Only when BOWEL_MCP_HTTP turned it on: most never will.
		if h := mcpHTTP.Load(); h != nil {
			v := h.URL
			if h.Error != "" {
				v = i18n.T("未运行", "Stopped") + " · " + firstLine(h.Error)
			}
			rows = append(rows, [2]string{"HTTP", v})
		}
		kv(p, rows)
	})

	optHeading(p, i18n.T("最近的 agent 变更", "Recent agent changes"))
	list := agentChanges()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(list) == 0 {
		// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(i18n.T("还没有", "None yet")).Style(style.FontSize(12), style.TextColor(p.mute), style.Padding(8, 0))
		return
	}
	ui.Column().Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i, ch := range list {
			// TODO(mygo 1.0): .BorderColor(p.hair2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Key("chg"+strconv.Itoa(i)).Style(style.Gap(10), style.Padding(7, 0), style.Align(style.Center), style.BorderColor(p.hair2), style.BorderWidth(0, 0, 1, 0)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.mute) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(ch.At.Format("15:04:05")).Style(style.FontSize(11.5), style.TextColor(p.mute), style.Font("SF Mono, Menlo"), style.NoShrink(true))
				word, col := i18n.T("已应用", "Applied"), p.good
				switch ch.Outcome {
				case "denied":
					word, col = i18n.T("被拒绝", "Denied"), p.warn
				case "failed":
					word, col = i18n.T("失败", "Failed"), p.signal
				}
				if ch.Outcome == "failed" && p.console {
					failTag(p, word, 10.5)
				} else {
					// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(word).Style(style.FontSize(11.5), style.FontWeight(600), style.TextColor(col), style.NoShrink(true))
				}
				line := ch.Client + " · " + ch.What.String()
				if ch.Error != "" {
					line += " · " + firstLine(ch.Error)
				}
				// TODO(mygo 1.0): .TextColor(p.ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(line).Style(style.FontSize(12), style.TextColor(p.ink), style.NoWrap(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0)).Tooltip(line)
			})
		}
	})
}

// mcpSnippet is a block of text to copy, with its button.
// cmdSnippet is a command to paste into a terminal: one line that
// scrolls sideways, all of it selected at a click, and copied with the
// button beside it.
func (u *UI) cmdSnippet(p *pal, key, title, desc, text string) {
	c := ui.Current()
	optWide(p, title, desc, func() {
		ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(8), style.Align(style.Center)).Children(func() {
			v := text
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep v in a *ui.Signal and pass it
			// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(p.r(7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(p.card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			in := ui.TextInput(&v).Key(key+"-line").ReadOnly(true).Label(title).
				Style(style.FontSize(11.5), style.Font("SF Mono, Menlo"), style.TextColor(p.ink2), style.Padding(7, 10), style.Radius(p.r(7)), style.Background(p.card), style.BorderWidth(1), style.BorderColor(p.hair), style.Grow(1), style.Basis(0), style.MinWidth(0))
			// Pressed into, it selects the whole command, ready to copy: once
			// the press is over, which would put the caret where it let go.
			// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
			st := ui.Local(in, "focus", func() [2]bool { return [2]bool{} }) // focused, to select
			if f := in.Focused(); f != st[0] {
				st[0], st[1] = f, f
			}
			// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
			if st[1] && !in.Pressed() {
				st[1] = false
				in.SetTextSelection(0, len([]rune(text)))
			}
			// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
			btn(p, i18n.T("复制", "Copy")).Style(style.NoShrink(true)).OnClick(func() {
				c.WriteClipboard(text)
				u.settingsToast(i18n.T("已复制", "Copied ") + title)
			})
		})
	})
}

func (u *UI) mcpSnippet(p *pal, key, title, desc, text string) {
	c := ui.Current()
	optWide(p, title, desc, func() {
		ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(8), style.Align(style.Start)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.ink2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(p.r(7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(p.card) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(p.hair) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(text).Style(style.FontSize(11.5), style.Font("SF Mono, Menlo"), style.TextColor(p.ink2), style.Padding(7, 10), style.Radius(p.r(7)), style.Background(p.card), style.BorderWidth(1), style.BorderColor(p.hair), style.Grow(1), style.Basis(0), style.MinWidth(0)).Selectable()

			// TODO(mygo 1.0): btn no longer takes a context: give the key to the element it makes with .Key
			btn(p, i18n.T("复制", "Copy")).OnClick(func() {
				c.WriteClipboard(text)
				u.settingsToast(i18n.T("已复制", "Copied ") + title)
			})
		})
	})
}
