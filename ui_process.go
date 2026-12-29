package main

// 设置 › 请求处理: whether chosen sites' requests are read, the certificate
// that takes for HTTPS, the sites, and the rules that change what goes
// through, with the form that makes one. On an iPhone it is what the second
// tier unlocks; until then the page says what it does and sells it.

import (
	"fmt"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/process"
)

var processIcon = icon(`<path d="M3 7h11"/><path d="m11 4 3 3-3 3"/><path d="M21 17H10"/><path d="m13 14-3 3 3 3"/><circle cx="19" cy="7" r="2"/><circle cx="5" cy="17" r="2"/>`)

func (u *UI) processSection(p *pal, _ settings.Settings) {
	ui.DynamicOn(func() bool { m := u.snap.Get().Manager; return m.Sold && !m.Owned }, func(locked bool) {
		if locked {
			u.tierOffer(p)
			return
		}
		u.processOptions(p)
	})
}

// ---- The offer ----

// tierPoints are what the tier has, as its page lists them.
func tierPoints() [][2]string {
	return [][2]string{
		{i18n.T("看请求", "See requests"), i18n.T("你选的网站收到和发出的每个请求：网址、状态、Header 和内容", "Every request to and from the sites you pick: address, status, headers and body")},
		{i18n.T("解密 HTTPS", "Decrypt HTTPS"), i18n.T("只解密你选的网站，证书的密钥只在这台设备上", "Only the sites you pick, with a certificate whose key stays on this device")},
		{i18n.T("改写", "Rewrite"), i18n.T("改网址、Header 和内容，或者直接返回你写好的内容", "Change addresses, headers and bodies, or answer with what you wrote yourself")},
		{i18n.T("拦截", "Block"), i18n.T("不让某些请求发出去", "Keep certain requests from being sent")},
	}
}

func (u *UI) tierOffer(p *pal) {
	sectionNote(p, i18n.T("看清并改写你选中的网站的请求。这是一个单独购买的档位，Bowel 现有的功能不受影响。", "See and rewrite the requests of the sites you pick. It's a tier bought on its own; everything Bowel already does stays as it is."))
	optGroup(p, "", func() {
		for _, it := range tierPoints() {
			optRow(p, it[0], it[1], func() {})
		}
	})
	optGroup(p, managerName, func() {
		u.wareRows(p, "tier", managerProduct, managerView,
			i18n.T("没有订阅，由 App Store 收款", "No subscription; the App Store takes the payment"),
			i18n.T("换了设备或重装后，用买它的 Apple 账户恢复", "On a new device or after reinstalling, restore it with the Apple Account that bought it"))
	})
}

// processBtn is a button of this page that has the app do something, off
// the main thread, and says what came of it: run's words, if any. off says
// when it can't be pressed.
func (u *UI) processBtn(p *pal, key, label string, primary bool, busy, off func() bool, run func() (string, error)) {
	if off == nil {
		off = func() bool { return false }
	}
	var b ui.Element
	switch {
	case ui.Untrack(onPhone):
		b = phoneBtn(p, label, primary)
	case primary:
		b = pill(p, label, true)
	default:
		b = btn(p, label)
	}
	b.Key(key).Disabled(func() bool { return off() || busy() }).Busy(busy).OnClick(func() {
		if u.app == nil {
			return
		}
		go func() {
			msg, err := run()
			if err != nil {
				msg = err.Error()
			}
			if msg != "" {
				u.settingsToast(msg)
			}
		}()
	})
}

// optBtn is a row's button; smallBtn one beside another control.
func optBtn(p *pal, label string) ui.Element {
	if ui.Untrack(onPhone) {
		return phoneBtn(p, label, false)
	}
	return btn(p, label)
}

func smallBtn(p *pal, label string) ui.Element {
	if ui.Untrack(onPhone) {
		return phoneBtnSmall(p, label)
	}
	return btn(p, label)
}

// ---- The options ----

// processStateWord is the state in a word or two, for the phone's list.
func processStateWord(v ProcessingView) string {
	switch v.State {
	case processLocked:
		return i18n.T("未购买", "Not bought")
	case processRuns:
		return i18n.T("已开启", "On")
	case processOff, "":
		return i18n.T("已关闭", "Off")
	}
	return i18n.T("需要处理", "Needs a look")
}

// processSay is the state in a sentence.
func processSay(v ProcessingView, sites int) string {
	switch {
	case v.State == processRuns:
		return fmt.Sprintf(i18n.T("正在处理 %d 个网站的请求", "Handling the requests of %d sites"), sites)
	case v.Detail != "":
		return v.Detail
	}
	return i18n.T("打开后，只有下面列出的网站会经过这里", "Once on, only the sites listed below come through here")
}

func (u *UI) processOptions(p *pal) {
	form := &u.set.rule
	view := func() ProcessingView { return u.snap.Get().Processing }
	sectionNote(p, i18n.T("看到选中网站的请求和响应，也可以按规则改写。没有选中的网站照常走，不会被解密。", "See the requests and responses of the sites you pick, and change them by rules. Every other site goes as it always did, never decrypted."))
	optGroup(p, "", func() {
		u.optSwitch(p, "process-on", i18n.T("处理请求", "Handle requests"), func() string { return processSay(view(), len(u.shownSettings().Processing.Sites)) },
			func() bool { return u.shownSettings().ProcessingOn }, func(s *settings.Settings, on bool) { s.ProcessingOn = on })
		kept := i18n.T("只留在内存里，退出 Bowel 就没有了", "Kept in memory alone, and gone when Bowel quits")
		if onIOS { // they are the tunnel's
			kept = i18n.T("只留在内存里，关掉 VPN 就没有了", "Kept in memory alone, and gone when the VPN turns off")
		}
		// The welcome screen covers 活动, and nothing has been asked for yet.
		ui.Show(func() bool { return !u.setup.on.Get() }, func() {
			optRow(p, i18n.T("请求记录", "The requests"), kept, func() {
				optBtn(p, i18n.T("查看请求", "See them")).Key("process-see").OnClick(func() { u.act.showRequests(); u.panelShow(func() { u.page.Set("activity") }) })
			})
		})
	})
	optGroup(p, i18n.T("网站", "Sites"), func() {
		optWide(p, i18n.T("处理这些网站", "Handle these sites"), i18n.T("写域名，子域名也算在内。解密后，只认自己证书的应用（银行、支付类居多）会连不上，把它们的域名去掉就好", "Domains, their subdomains included. Apps that only accept a certificate of their own, mostly banking and payment ones, stop connecting once decrypted; take their domains off"), func() {
			u.optList(p, "process-sites", i18n.T("处理这些网站", "Handle these sites"), func() []string { return u.shownSettings().Processing.Sites }, func(v []string) {
				u.setOpt(func(s *settings.Settings) { s.Processing.Sites = settings.ProcessSites(v) })
			})
		})
	})
	u.certOptions(p, view)
	u.ruleOptions(p, form)
	u.ruleEditor(p, form, func(fn func(*settings.Settings)) { u.setOpt(fn) })
}

// certOptions are the certificate's rows.
func (u *UI) certOptions(p *pal, view func() ProcessingView) {
	type at struct{ made, trusted bool }
	busy := func() bool { return u.pending("cert") }
	optGroup(p, i18n.T("证书", "Certificate"), func() {
		ui.DynamicOn(func() at { c := view().Cert; return at{c.Made, c.Trusted} }, func(c at) {
			title, say := i18n.T("还没有证书", "No certificate yet"), i18n.T("解密 HTTPS 要让系统信任一个 Bowel 自己的证书。它在这台设备上生成，密钥不会离开这里", "Decrypting HTTPS takes a certificate of Bowel's own that the system trusts. It's made on this device, and its key never leaves it")
			install := i18n.T("安装证书", "Install")
			switch {
			case c.trusted:
				title, say = i18n.T("系统已信任证书", "The system trusts the certificate"), ""
			case c.made:
				title = i18n.T("系统还没有信任证书", "The system doesn't trust the certificate yet")
			}
			if c.made {
				v := ui.Untrack(view).Cert
				say = fmt.Sprintf(i18n.T("%s，有效期到 %s", "%s, valid until %s"), v.Name, v.Until.Local().Format("2006-01-02"))
			}
			optRow(p, title, say, func() {
				if !c.trusted {
					u.processBtn(p, "cert-install", install, true, busy, nil, func() (string, error) {
						if err := u.app.installCert(); err != nil || !onIOS {
							return "", err
						}
						return i18n.T("Safari 里点「允许」，下载描述文件", "Tap Allow in Safari to download the profile"), nil
					})
				}
			})
			if onIOS && !c.trusted {
				for i, step := range certSteps() {
					optRow(p, fmt.Sprintf("%d. %s", i+1, step[0]), step[1], func() {})
				}
			}
			if c.made {
				if fp := ui.Untrack(view).Cert.Fingerprint; !ui.Untrack(onPhone) {
					optWide(p, i18n.T("指纹（SHA-256）", "Fingerprint (SHA-256)"), "", func() {
						// Two lines of it: it has nowhere to break.
						ui.Text(fp[:len(fp)/2+1]+"\n"+fp[len(fp)/2+1:]).Style(style.Font(actMono), style.FontSize(textLabel), style.TextColor(p.mute), style.LineHeight(leadCode)).Selectable()
					})
				}
			}
			if !onIOS {
				say := i18n.T("给别的设备、模拟器或命令行工具用", "For another device, a simulator or a command line tool")
				if runtime.GOOS == "linux" {
					say = i18n.T("Firefox 和 Chrome 有自己的证书列表，在它们的设置里导入这个文件", "Firefox and Chrome keep certificate lists of their own: import this file in their settings")
				}
				optRow(p, i18n.T("导出证书", "Export the certificate"), say, func() {
					u.processBtn(p, "cert-export", i18n.T("导出…", "Export…"), false, busy, nil, func() (string, error) {
						path, err := u.app.exportCert()
						if err != nil || path == "" {
							return "", err
						}
						return i18n.T("已导出，里面没有密钥", "Exported, without its key"), nil
					})
				})
			}
			if c.made {
				say := i18n.T("系统不再信任它，密钥一起删掉。HTTPS 就看不到了", "The system trusts it no more, and its key is deleted. HTTPS is no longer read")
				if onIOS {
					say = i18n.T("密钥会删掉。描述文件要到「设置 › 通用 › VPN 与设备管理」里自己删", "Its key is deleted. The profile is yours to delete, in Settings › General › VPN & Device Management")
				}
				u.optDanger(p, "cert-remove", i18n.T("删除证书", "Delete the certificate"), say, i18n.T("删除", "Delete"), func() {
					if u.app == nil {
						return
					}
					go func() {
						if err := u.app.removeCert(); err != nil {
							u.settingsToast(err.Error())
						}
					}()
				})
			}
		})
	})
}

// certSteps are how an iPhone is made to trust the certificate: the user's
// own, in the system's Settings, which no app may do for them.
func certSteps() [][2]string {
	return [][2]string{
		{i18n.T("下载描述文件", "Download the profile"), i18n.T("点「安装证书」，在 Safari 里点「允许」", "Tap Install, then Allow in Safari")},
		{i18n.T("安装它", "Install it"), i18n.T("「设置 › 通用 › VPN 与设备管理」里点 Bowel HTTPS，再点「安装」", "In Settings › General › VPN & Device Management, tap Bowel HTTPS, then Install")},
		{i18n.T("信任它", "Trust it"), i18n.T("「设置 › 通用 › 关于本机 › 证书信任设置」里打开 Bowel HTTPS", "In Settings › General › About › Certificate Trust Settings, turn Bowel HTTPS on")},
	}
}

// ---- The rules ----

// ruleDo is what a rule does, in words.
func ruleDo(do string) string {
	switch do {
	case process.DoReqHeader:
		return i18n.T("改请求 Header", "Change a request header")
	case process.DoRespHeader:
		return i18n.T("改响应 Header", "Change a response header")
	case process.DoReqBody:
		return i18n.T("替换请求内容", "Replace in the request body")
	case process.DoRespBody:
		return i18n.T("替换响应内容", "Replace in the response body")
	case process.DoMap:
		return i18n.T("换成另一个网址", "Send to another address")
	case process.DoRedirect:
		return i18n.T("让应用跳转", "Redirect the app")
	case process.DoMock:
		return i18n.T("直接返回内容", "Answer from here")
	case process.DoBlock:
		return i18n.T("拦截", "Block")
	}
	return do
}

// ruleTitle is a rule's name, or the address it is for.
func ruleTitle(r process.Rule) string {
	if r.Name != "" {
		return r.Name
	}
	return r.URL
}

// ruleSay is what a rule does, in a line.
func ruleSay(r process.Rule) string {
	what := ruleDo(r.Do)
	switch r.Do {
	case process.DoReqHeader, process.DoRespHeader:
		if r.Value == "" {
			what += " · " + fmt.Sprintf(i18n.T("去掉 %s", "%s taken off"), r.Header)
		} else {
			what += " · " + r.Header + ": " + r.Value
		}
	case process.DoReqBody, process.DoRespBody:
		what += " · " + r.Find + " → " + r.Replace
	case process.DoMap, process.DoRedirect:
		what += " → " + r.To
	case process.DoMock:
		status := r.Status
		if status == 0 {
			status = 200
		}
		what += " · " + strconv.Itoa(status)
	}
	if r.Name != "" {
		what = r.URL + "\n" + what
	}
	return what
}

// ruleHost is the one site pattern is for, "" when it may be for many.
func ruleHost(pattern string) string {
	if strings.HasPrefix(pattern, "/") {
		return ""
	}
	_, rest, ok := strings.Cut(pattern, "://")
	if !ok {
		rest = pattern
	}
	host, _, _ := strings.Cut(rest, "/")
	host, _, _ = strings.Cut(host, ":")
	host = strings.TrimPrefix(host, "*.")
	if host == "" || strings.Contains(host, "*") {
		return ""
	}
	return strings.ToLower(host)
}

// siteListed says whether host is one of sites, or under one.
func siteListed(sites []string, host string) bool {
	return slices.ContainsFunc(sites, func(s string) bool { return host == s || strings.HasSuffix(host, "."+s) })
}

func sameRules(a, b []process.Rule) bool {
	return slices.EqualFunc(a, b, func(x, y process.Rule) bool {
		mx, my := x.Methods, y.Methods
		x.Methods, y.Methods = nil, nil
		return slices.Equal(mx, my) && fmt.Sprintf("%#v", x) == fmt.Sprintf("%#v", y)
	})
}

func (u *UI) ruleOptions(p *pal, form *ruleForm) {
	rules := ui.NewMemoFunc(func() []process.Rule { return u.shownSettings().Processing.Rules }, sameRules)
	optGroup(p, i18n.T("改写规则", "Rewrite rules"), func() {
		ui.Dynamic(func() {
			for i, r := range rules.Get() {
				id := r.ID
				say := func() string {
					s := ruleSay(r)
					if host := ruleHost(r.URL); host != "" && !siteListed(u.shownSettings().Processing.Sites, host) {
						s += "\n" + fmt.Sprintf(i18n.T("%s 不在上面的网站里，这条规则不会生效", "%s isn't among the sites above, so this rule does nothing"), host)
					}
					return s
				}
				optRow(p, fmt.Sprintf("%d. %s", i+1, ruleTitle(r)), say, func() {
					smallBtn(p, i18n.T("编辑", "Edit")).Key("rule-edit:" + id).OnClick(func() { form.show(r) })
					on := mirror(func() bool {
						at := slices.IndexFunc(u.shownSettings().Processing.Rules, func(r process.Rule) bool { return r.ID == id })
						return at >= 0 && !u.shownSettings().Processing.Rules[at].Off
					}, func(on bool) {
						u.setOpt(func(s *settings.Settings) {
							for i := range s.Processing.Rules {
								if s.Processing.Rules[i].ID == id {
									s.Processing.Rules[i].Off = !on
								}
							}
						})
					})
					onLine(toggle(p, on), p).Key("rule-on:" + id).Label(ruleTitle(r))
				})
			}
		})
		optRow(p, i18n.T("添加规则", "Add a rule"), i18n.T("从上到下依次执行。返回内容、跳转和拦截会到此为止", "They run from top to bottom. Answering, redirecting and blocking end it there"), func() {
			optBtn(p, i18n.T("添加", "Add")).Key("rule-add").OnClick(func() {
				r := process.Rule{Do: process.DoRespHeader}
				if sites := u.shownSettings().Processing.Sites; len(sites) > 0 {
					r.URL = "https://" + sites[0] + "/*"
				}
				form.show(r)
			})
		})
	})
}

// ruleForm makes or changes a rule. Each window that has it has its own.
type ruleForm struct {
	open *ui.Signal[bool]
	// was is the rule it opened with; no ID is a new one.
	was process.Rule

	name, url, methods, do, to         *ui.Signal[string]
	header, value, find, replace       *ui.Signal[string]
	redirect, status, kind, body, fail *ui.Signal[string]
	regexp                             *ui.Signal[bool]
}

func newRuleForm() ruleForm {
	s := func() *ui.Signal[string] { return ui.NewSignal("") }
	return ruleForm{
		open: ui.NewSignal(false), regexp: ui.NewSignal(false),
		name: s(), url: s(), methods: s(), do: s(), to: s(), header: s(), value: s(), find: s(), replace: s(),
		redirect: s(), status: s(), kind: s(), body: s(), fail: s(),
	}
}

// show opens the form on r.
func (f *ruleForm) show(r process.Rule) {
	f.was = r
	f.name.Set(r.Name)
	f.url.Set(r.URL)
	f.methods.Set(strings.Join(r.Methods, ", "))
	f.do.Set(r.Do)
	f.to.Set(r.To)
	f.header.Set(r.Header)
	f.value.Set(r.Value)
	f.find.Set(r.Find)
	f.replace.Set(r.Replace)
	f.regexp.Set(r.Regexp)
	f.redirect.Set("302")
	f.status.Set("200")
	if r.Status != 0 {
		f.redirect.Set(strconv.Itoa(r.Status))
		f.status.Set(strconv.Itoa(r.Status))
	}
	f.kind.Set(r.Type)
	if r.Type == "" {
		f.kind.Set("application/json")
	}
	f.body.Set(r.Body)
	f.fail.Set("")
	f.open.Set(true)
}

// rule is what the form says, with only what its action uses.
func (f *ruleForm) rule() (process.Rule, error) {
	r := process.Rule{ID: f.was.ID, Off: f.was.Off, Name: strings.TrimSpace(f.name.Peek()), URL: strings.TrimSpace(f.url.Peek()), Do: f.do.Peek()}
	for _, m := range strings.FieldsFunc(f.methods.Peek(), func(c rune) bool { return strings.ContainsRune(" ,，、", c) }) {
		if m = strings.ToUpper(m); !slices.Contains(r.Methods, m) {
			r.Methods = append(r.Methods, m)
		}
	}
	number := func(s string) (int, error) {
		n, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil {
			return 0, settings.ProcessRuleError(process.ErrStatus)
		}
		return n, nil
	}
	var err error
	switch r.Do {
	case process.DoMap:
		r.To = strings.TrimSpace(f.to.Peek())
	case process.DoRedirect:
		r.To = strings.TrimSpace(f.to.Peek())
		r.Status, err = number(f.redirect.Peek())
	case process.DoReqHeader, process.DoRespHeader:
		r.Header, r.Value = strings.TrimSpace(f.header.Peek()), strings.TrimSpace(f.value.Peek())
	case process.DoReqBody, process.DoRespBody:
		r.Find, r.Replace, r.Regexp = f.find.Peek(), f.replace.Peek(), f.regexp.Peek()
	case process.DoMock:
		r.Type, r.Body = strings.TrimSpace(f.kind.Peek()), f.body.Peek()
		r.Status, err = number(f.status.Peek())
	}
	if err != nil {
		return r, err
	}
	if err := r.Check(); err != nil {
		return r, settings.ProcessRuleError(err)
	}
	return r, nil
}

// save has change keep the form's rule, and closes the form; or says what is
// wrong with it.
func (f *ruleForm) save(change func(func(*settings.Settings))) {
	r, err := f.rule()
	if err != nil {
		f.fail.Set(err.Error())
		return
	}
	if r.ID == "" {
		r.ID = settings.NewProcessRuleID(time.Now())
	}
	change(func(s *settings.Settings) {
		if i := slices.IndexFunc(s.Processing.Rules, func(o process.Rule) bool { return o.ID == r.ID }); i >= 0 {
			s.Processing.Rules[i] = r
			return
		}
		s.Processing.Rules = append(s.Processing.Rules, r)
	})
	f.open.Set(false)
}

// move puts the form's rule by places further down; drop takes it out.
func (f *ruleForm) move(change func(func(*settings.Settings)), by int) {
	id := f.was.ID
	change(func(s *settings.Settings) {
		l := s.Processing.Rules
		i := slices.IndexFunc(l, func(o process.Rule) bool { return o.ID == id })
		if j := i + by; i >= 0 && j >= 0 && j < len(l) {
			l[i], l[j] = l[j], l[i]
		}
	})
}

func (f *ruleForm) drop(change func(func(*settings.Settings))) {
	id := f.was.ID
	change(func(s *settings.Settings) {
		s.Processing.Rules = slices.DeleteFunc(s.Processing.Rules, func(o process.Rule) bool { return o.ID == id })
	})
	f.open.Set(false)
}

// ruleEditor is the form: a dialog, or a phone's sheet.
func (u *UI) ruleEditor(p *pal, f *ruleForm, change func(func(*settings.Settings))) {
	title := func() string {
		if f.was.ID == "" {
			return i18n.T("新规则", "New rule")
		}
		return i18n.T("修改规则", "Change the rule")
	}
	ui.DynamicOn(onPhone, func(phone bool) {
		if phone {
			phoneSheetOf(p, f.open, func() string { f.open.Get(); return title() }, fixedWord(""), nil, func() {
				ui.Column().Style(style.Gap(space3), style.Padding(4, phoneX, 16, phoneX)).Children(func() { u.ruleFields(p, f, change, true) })
			})
			return
		}
		ui.Dialog(f.open, func(panel ui.Element) {
			panel.Key("rule-editor")
			dialogBox(panel, p, 520, func() {
				dialogTitle(p, title())
				u.ruleFields(p, f, change, false)
			})
		})
	})
}

func (u *UI) ruleFields(p *pal, f *ruleForm, change func(func(*settings.Settings)), phone bool) {
	label := func(name, hint string, body func()) {
		ui.Column().Style(style.Gap(4)).Children(func() {
			ui.Text(name).Style(style.FontSize(textLabel), style.FontWeight(600), style.TextColor(p.mute))
			body()
			if hint != "" {
				ui.Text(hint).Style(style.FontSize(textLabel), style.TextColor(p.faint))
			}
		})
	}
	text := func(key, name, hint, holder string, v *ui.Signal[string]) {
		label(name, hint, func() {
			in := ui.TextInput(v).Placeholder(holder)
			e := ctlField(in.Key(key).Label(name), p, ctlM).Style(style.Font(actMono), style.Width(style.Fill))
			if phone {
				e.Style(style.Height(phoneTap), style.Padding(0, 12), style.FontSize(phoneTextBody), style.Radius(p.r(radiusCard)))
			}
		})
	}
	area := func(key, name string, lines int, v *ui.Signal[string]) {
		label(name, "", func() {
			in := ui.TextAreaBase(v).Lines(lines, 8).Key(key).Label(name).
				Style(style.Padding(8, 10), style.Radius(p.r(ctlR)), style.Background(p.card), style.BorderWidth(1), style.BorderColor(p.hair), style.Font(actMono), style.FontSize(textMeta), style.Width(style.Fill)).FocusRing(false)
			if phone {
				in.Style(style.FontSize(phoneTextNote))
			}
			fieldState(in, p)
		})
	}
	pick := func(key, name string, cur *ui.Signal[string], vals, words []string) {
		label(name, "", func() {
			if phone {
				phoneChoice(p, key, name, words, func() int { return max(0, slices.Index(vals, cur.Get())) }, func(i int) { cur.Set(vals[i]) }).
					Style(style.Justify(style.SpaceBetween), style.Padding(0, 12), style.BorderWidth(1), style.BorderColor(p.hair), style.Radius(p.r(radiusCard)))
				return
			}
			selectMenu(p, cur, vals, words).Key(key).Label(name)
		})
	}
	text("rule-url", i18n.T("网址", "Address"), i18n.T("* 代表任意内容；写成 /…/ 就是正则表达式", "* stands for anything; written /…/ it's a regular expression"), "https://api.example.com/v1/*", f.url)
	text("rule-methods", i18n.T("请求方法", "Methods"), "", i18n.T("留空表示全部，比如 GET, POST", "Empty for all, as GET, POST"), f.methods)
	words := make([]string, len(process.Actions))
	for i, a := range process.Actions {
		words[i] = ruleDo(a)
	}
	pick("rule-do", i18n.T("做什么", "What it does"), f.do, process.Actions, words)
	ui.DynamicOn(f.do.Get, func(do string) {
		ui.Column().Style(style.Gap(space3)).Children(func() {
			switch do {
			case process.DoMap:
				text("rule-to", i18n.T("新网址", "New address"), i18n.T("应用不会知道。$1、$2 代表网址里第几个 *", "The app isn't told. $1 and $2 are the address's first and second *"), "https://staging.example.com/v1/$1", f.to)
			case process.DoRedirect:
				text("rule-to", i18n.T("跳到哪里", "Where to"), i18n.T("$1、$2 代表网址里第几个 *", "$1 and $2 are the address's first and second *"), "https://example.com/$1", f.to)
				codes := []string{"302", "301", "303", "307", "308"}
				pick("rule-redirect", i18n.T("状态码", "Status code"), f.redirect, codes, codes)
			case process.DoReqHeader, process.DoRespHeader:
				text("rule-header", i18n.T("Header 名字", "Header name"), "", "User-Agent", f.header)
				text("rule-value", i18n.T("内容", "Value"), "", i18n.T("留空就去掉这个 Header", "Empty takes the header off"), f.value)
			case process.DoReqBody, process.DoRespBody:
				area("rule-find", i18n.T("找", "Find"), 1, f.find)
				area("rule-replace", i18n.T("换成", "Replace with"), 1, f.replace)
				ui.Row().Style(style.Gap(space2), style.Align(style.Center)).Children(func() {
					onLine(toggle(p, f.regexp), p).Key("rule-regexp").Label(i18n.T("用正则表达式", "Regular expression"))
					ui.Text(i18n.T("用正则表达式", "Regular expression")).Style(style.FontSize(textBody), style.TextColor(p.ink2))
				})
			case process.DoMock:
				text("rule-status", i18n.T("状态码", "Status code"), "", "200", f.status)
				text("rule-type", i18n.T("类型", "Type"), "", "application/json", f.kind)
				area("rule-body", i18n.T("内容", "Body"), 3, f.body)
			}
		})
	})
	text("rule-name", i18n.T("名字", "Name"), "", i18n.T("可以不填", "Optional"), f.name)
	ui.Show(func() bool { return f.fail.Get() != "" }, func() {
		ui.Text(f.fail.Get).Key("rule-fail").Style(style.FontSize(textMeta), style.TextColor(p.signal))
	})
	foot := func() {
		if id := f.was.ID; id != "" {
			at := func() (i, n int) {
				l := u.shownSettings().Processing.Rules
				return slices.IndexFunc(l, func(o process.Rule) bool { return o.ID == id }), len(l)
			}
			// Twice, for there is no way back.
			armed := ui.NewSignal(false)
			ui.DynamicOn(armed.Get, func(on bool) {
				word := i18n.T("删除", "Delete")
				if on {
					word = i18n.T("确认删除", "Really delete")
				}
				dangerBtn(p, word, on).Key("rule-delete").OnClick(func() {
					if !armed.Peek() {
						armed.Set(true)
						return
					}
					f.drop(change)
				})
			})
			smallBtn(p, i18n.T("上移", "Move up")).Key("rule-up").Disabled(func() bool { i, _ := at(); return i <= 0 }).OnClick(func() { f.move(change, -1) })
			smallBtn(p, i18n.T("下移", "Move down")).Key("rule-down").Disabled(func() bool { i, n := at(); return i < 0 || i >= n-1 }).OnClick(func() { f.move(change, 1) })
		}
		ui.Spacer()
		if !phone {
			button(p, i18n.T("取消", "Cancel"), ctlPlain, ctlM).Key("rule-cancel").OnClick(func() { f.open.Set(false) })
		}
		save := func() { f.save(change) }
		if phone {
			phoneBtn(p, i18n.T("保存", "Save"), true).Key("rule-save").OnClick(save)
			return
		}
		pill(p, i18n.T("保存", "Save"), true).Key("rule-save").OnClick(save)
	}
	ui.Row().Style(style.Gap(space2), style.Wrap(true), style.Margin(space1, 0, 0, 0), style.Align(style.Center)).Children(foot)
}
