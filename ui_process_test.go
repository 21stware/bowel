package main

import (
	"fmt"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/process"
)

func reqFixture() []process.Exchange {
	at := time.Date(2026, 12, 27, 10, 24, 31, 0, time.Local)
	return []process.Exchange{
		{ID: 6, Start: at.Add(9 * time.Second), Method: "GET", URL: "https://api.example.com/v1/feed?page=2", Proto: "HTTP/2.0"},
		{ID: 5, Start: at.Add(7 * time.Second), Millis: 184, Done: true, Method: "POST", URL: "https://api.example.com/v1/login", Proto: "HTTP/2.0", Status: 401, ReqSize: 44, RespSize: 31},
		{ID: 4, Start: at.Add(5 * time.Second), Millis: 1, Done: true, Method: "GET", URL: "https://api.example.com/v1/flags", Proto: "HTTP/2.0", Status: 200, RespSize: 38, Rules: []string{"打开新功能"}, Local: true},
		{ID: 3, Start: at.Add(3 * time.Second), Millis: 1420, Done: true, Method: "GET", URL: "https://www.example.com/a/very/long/path/that/goes/on/and/on/for/quite/some/time/index.html", Proto: "HTTP/2.0", Status: 200, RespSize: 48213, Rules: []string{"去掉 CSP"}},
		{ID: 2, Start: at.Add(2 * time.Second), Millis: 20, Done: true, URL: "https://pay.example.com:443", Failed: process.FailCert, Error: "remote error: tls: unknown certificate authority"},
		{ID: 1, Start: at, Millis: 900, Done: true, URL: "https://cdn.example.com:443", Raw: true, RespSize: 910000},
	}
}

func reqDetailFixture(id int64) (process.Detail, error) {
	for _, e := range reqFixture() {
		if e.ID == id {
			e.ReqHeader = http.Header{"User-Agent": {"Example/3.2 (iPhone; iOS 27.2)"}, "Accept": {"application/json"}, "Content-Type": {"application/json"}}
			e.RespHeader = http.Header{"Content-Type": {"application/json; charset=utf-8"}, "Server": {"nginx"}, "X-Request-Id": {"01HZX3"}}
			return process.Detail{Exchange: e, Req: []byte(`{"user":"demo","password":"it's a test"}`), ReqWhole: true, Resp: []byte(`{"error":"bad password","tries":2}`), RespWhole: true}, nil
		}
	}
	return process.Detail{}, process.ErrGone
}

// processUI is a UI whose processing runs, with some requests seen.
func processUI(t *testing.T) *UI {
	t.Helper()
	was := processHere
	processHere = true
	t.Cleanup(func() { processHere = was })
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) {
		s.Settings = settings.Defaults.Clone()
		s.Settings.ProcessingOn = true
		s.Settings.Processing = settings.Processing{Sites: []string{"example.com", "httpbin.org"}, Rules: []process.Rule{
			{ID: "a", Name: "去掉 CSP", URL: "https://www.example.com/*", Do: process.DoRespHeader, Header: "Content-Security-Policy"},
			{ID: "b", Name: "打开新功能", URL: "https://api.example.com/v1/flags", Do: process.DoMock, Type: "application/json", Body: `{"new":true}`},
			{ID: "c", URL: "https://other.net/api/*", Do: process.DoMap, To: "https://staging.other.net/$1", Off: true},
		}}
		s.Processing = ProcessingView{Here: true, State: processRuns, Cert: CertView{Made: true, Trusted: true, Name: "Bowel HTTPS 2026-12-27", Fingerprint: strings.TrimSuffix(strings.Repeat("A1:", 32), ":"), Until: time.Date(2028, 12, 27, 0, 0, 0, 0, time.Local)}}
		s.Pro = WareView{Owned: true}
	})
	u.act.reqs.list.Set(reqFixture())
	u.act.reqs.ask = reqDetailFixture
	return u
}

func settled(view func(), w, h float32) *ui.Tester {
	tt := ui.NewTesterWith(view, w, h, ui.TesterOptions{ReduceMotion: true})
	tt.Advance(time.Second)
	tt.Frame()
	return tt
}

func processSettings(u *UI) *ui.Tester {
	u.set.section.Set("process")
	return settled(u.settingsView, 760, 1500)
}

// lacks is the first of want that tt shows nowhere, "" for none.
func lacks(tt *ui.Tester, want ...string) string {
	all := strings.Join(tt.Texts(), "\n")
	for _, s := range want {
		if !strings.Contains(all, s) {
			return s
		}
	}
	return ""
}

func TestProcessSettings(t *testing.T) {
	u := processUI(t)
	tt := processSettings(u)
	noUntracked(t, tt)
	if miss := lacks(tt, "正在处理 2 个网站的请求", "系统已信任证书", "1. 去掉 CSP", "2. 打开新功能", "other.net 不在上面的网站里"); miss != "" {
		t.Errorf("the page lacks %q: %q", miss, tt.Texts())
	}
	shot(t, tt, "process-settings")

	// A rule changed, and moved.
	if err := tt.Click("编辑"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	shot(t, tt, "process-rule")
	f := &u.set.rule
	if !f.open.Peek() || f.header.Peek() != "Content-Security-Policy" {
		t.Fatalf("the form has %q", f.header.Peek())
	}
	f.header.Set("not a header")
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	if f.fail.Peek() == "" || !f.open.Peek() {
		t.Error("a malformed header is kept")
	}
	f.header.Set("X-Frame-Options")
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	rules := func() []process.Rule { return ui.Untrack(u.shownSettings).Processing.Rules }
	if r := rules(); f.open.Peek() || len(r) != 3 || r[0].ID != "a" || r[0].Header != "X-Frame-Options" {
		t.Errorf("the rules are %+v", r)
	}
	f.show(rules()[0])
	f.move(func(fn func(*settings.Settings)) { u.setOpt(fn) }, 1)
	if r := rules(); r[0].ID != "b" || r[1].ID != "a" {
		t.Errorf("moved, the rules are %+v", r)
	}
	f.drop(func(fn func(*settings.Settings)) { u.setOpt(fn) })
	if r := rules(); len(r) != 2 || f.open.Peek() {
		t.Errorf("deleted, the rules are %+v", r)
	}
}

// The form keeps only what its action uses, and a new rule gets an id.
func TestRuleForm(t *testing.T) {
	f := newRuleForm()
	f.show(process.Rule{Do: process.DoMock, URL: "https://a.com/x", Body: "hi", Type: "text/plain"})
	f.methods.Set("get， post get")
	f.header.Set("X-Left-Over")
	f.status.Set("teapot")
	if _, err := f.rule(); err == nil {
		t.Error("a status that is no number passes")
	}
	f.status.Set("418")
	r, err := f.rule()
	if err != nil {
		t.Fatal(err)
	}
	if r.Header != "" || r.Status != 418 || !slices.Equal(r.Methods, []string{"GET", "POST"}) {
		t.Errorf("the rule is %+v", r)
	}
	var s settings.Settings
	f.save(func(fn func(*settings.Settings)) { fn(&s) })
	if len(s.Processing.Rules) != 1 || s.Processing.Rules[0].ID == "" {
		t.Errorf("kept as %+v", s.Processing.Rules)
	}
	for pattern, want := range map[string]string{
		"https://api.example.com/v1/*": "api.example.com", "*.example.com/x": "example.com", "https://a.com:8443/": "a.com",
		"https://*.*/x": "", "/^https:/": "", "*": "",
	} {
		if got := ruleHost(pattern); got != want {
			t.Errorf("ruleHost(%q) = %q, want %q", pattern, got, want)
		}
	}
}

func TestRequestsTab(t *testing.T) {
	u := processUI(t)
	u.page.Set("activity")
	u.act.showRequests()
	tt := settled(u.view, 1060, 760)
	noUntracked(t, tt)
	if miss := lacks(tt, "api.example.com", "本地返回", "已改写", "没有解密", "401"); miss != "" {
		t.Errorf("the list lacks %q: %q", miss, tt.Texts())
	}
	shot(t, tt, "requests")
	u.act.reqs.open.Set(5)
	tt.Advance(time.Second)
	tt.Frame()
	if miss := lacks(tt, "bad password", "X-Request-Id: 01HZX3", "https://api.example.com/v1/login"); miss != "" {
		t.Errorf("the detail lacks %q", miss)
	}
	shot(t, tt, "requests-open")
	u.act.reqs.part.Set(0)
	tt.Frame()
	if miss := lacks(tt, `"user": "demo"`); miss != "" {
		t.Errorf("what was asked lacks %q", miss)
	}
	u.act.reqs.open.Set(2)
	tt.Advance(time.Second)
	tt.Frame()
	if miss := lacks(tt, "应用不接受 Bowel 的证书"); miss != "" {
		t.Errorf("the failure isn't told: %q", tt.Texts())
	}
	// The filter, by a field and by words.
	src := u.actReqSrc()
	src.setCond("status", "failed")
	if l := ui.Untrack(u.reqsShown); len(l) != 1 || l[0].ID != 2 {
		t.Errorf("failed are %v", l)
	}
	src.setCond("status")
	u.act.reqs.q.Set("post login")
	if l := ui.Untrack(u.reqsShown); len(l) != 1 || l[0].ID != 5 {
		t.Errorf("post login has %v", l)
	}
	u.clearReqs()
	tt.Frame()
	if len(u.act.reqs.list.Peek()) != 0 {
		t.Error("cleared, there are still some")
	}
}

// With the processing off and nothing seen, the page is as it was.
// The welcome screen covers 活动, where the requests are: until it is over the
// settings offer no way there.
func TestRequestsBehindTheWelcome(t *testing.T) {
	u := processUI(t)
	u.setup.on.Set(true)
	tt := processSettings(u)
	if tt.HasText("查看请求") {
		t.Errorf("a way to 活动 on the welcome screen: %q", tt.Texts())
	}
	if miss := lacks(tt, "处理请求", "处理这些网站"); miss != "" {
		t.Errorf("the page lacks %q: %q", miss, tt.Texts())
	}
	u.setup.on.Set(false)
	tt.Frame()
	tt.Advance(time.Second)
	if !tt.HasText("查看请求") {
		t.Errorf("no way to the requests afterwards: %q", tt.Texts())
	}
}

func TestRequestsTabHidden(t *testing.T) {
	u := processUI(t)
	u.act.reqs.list.Set(nil)
	u.editSnap(func(s *Snapshot) { s.Processing.State = processOff })
	u.page.Set("activity")
	tt := settled(u.view, 1060, 760)
	if slices.Contains(tt.Texts(), "请求") {
		t.Error("the tab shows")
	}
	u.editSnap(func(s *Snapshot) { s.Processing.State = processRuns })
	tt.Frame()
	if !slices.Contains(tt.Texts(), "请求") {
		t.Error("switched on, there is no tab")
	}
}

func TestReqCurl(t *testing.T) {
	d, _ := reqDetailFixture(5)
	got := reqCurl(d)
	for _, want := range []string{"curl -X POST 'https://api.example.com/v1/login'", "-H 'Accept: application/json'", `it'\''s a test`} {
		if !strings.Contains(got, want) {
			t.Errorf("%q lacks %q", got, want)
		}
	}
}

func TestProcessOnAPhone(t *testing.T) {
	asIOS(t)
	const W, H = 390, 844
	u := processUI(t)
	u.page.Set("activity")
	u.act.showRequests()
	tt := settled(u.view, W, H)
	noUntracked(t, tt)
	if miss := lacks(tt, "api.example.com", "本地返回"); miss != "" {
		t.Errorf("the list lacks %q: %q", miss, tt.Texts())
	}
	shot(t, tt, "phone-requests")
	u.act.reqs.open.Set(5)
	phoneSettle(tt)
	if miss := lacks(tt, "bad password"); miss != "" {
		t.Errorf("the sheet lacks %q: %q", miss, tt.Texts())
	}
	shot(t, tt, "phone-request")

	u = processUI(t)
	u.editSnap(func(s *Snapshot) {
		s.Processing.Cert.Trusted = false
		s.Processing.State, s.Processing.Detail = processNoCert, "证书还没有被系统信任"
	})
	u.page.Set("settings")
	tt = settled(u.view, W, 1900)
	u.phoneOpenSection("process")
	phoneSettle(tt)
	if miss := lacks(tt, "证书信任设置", "改写规则"); miss != "" {
		t.Errorf("the page lacks %q: %q", miss, tt.Texts())
	}
	shot(t, tt, "phone-process")
	u.set.rule.show(ui.Untrack(u.shownSettings).Processing.Rules[1])
	phoneSettle(tt)
	shot(t, tt, "phone-rule")
	// What it does is picked in a sheet over this one, which stays.
	if err := tt.Click("做什么, 直接返回内容"); err != nil {
		t.Fatal(err)
	}
	phoneSettle(tt)
	shot(t, tt, "phone-rule-do")
	if err := tt.Click("拦截"); err != nil {
		t.Fatal(err)
	}
	phoneSettle(tt)
	if f := &u.set.rule; f.do.Peek() != process.DoBlock || !f.open.Peek() {
		t.Errorf("picked, it does %q, and the form is open: %v", f.do.Peek(), f.open.Peek())
	}
	shot(t, tt, "phone-rule-block")
}

// Not bought, an iPhone's page says what the tier has and its price.
func TestTierOffer(t *testing.T) {
	asIOS(t)
	u := processUI(t)
	u.editSnap(func(s *Snapshot) {
		s.Processing.State = processLocked
		s.Pro = WareView{Sold: true, Price: "$88.88"}
	})
	u.act.reqs.list.Set(nil)
	u.page.Set("settings")
	tt := settled(u.view, 390, 844)
	u.phoneOpenSection("process")
	phoneSettle(tt)
	if miss := lacks(tt, proName, "购买 $88.88", "恢复购买"); miss != "" {
		t.Errorf("the offer lacks %q: %q", miss, tt.Texts())
	}
	if lacks(tt, "改写规则") == "" {
		t.Error("the options show before it is bought")
	}
	shot(t, tt, "phone-offer")
	if len(proName) > 30 {
		t.Errorf("%q is too long for the App Store", proName)
	}
}

// An empty list says so where it is seen, not under the bars at the bottom.
func TestRequestsEmpty(t *testing.T) {
	at := func(u *UI, w, h float32, name, say string) {
		t.Helper()
		tt := settled(u.view, w, h)
		r, ok := tt.Find(say)
		if !ok {
			t.Errorf("%s lacks %q: %q", name, say, tt.Texts())
		} else if r.Y > h/2 {
			t.Errorf("%s has %q at %v of %v", name, say, r.Y, h)
		}
		shot(t, tt, name)
	}
	empty := func() *UI {
		u := processUI(t)
		u.act.reqs.list.Set(nil)
		u.page.Set("activity")
		u.act.showRequests()
		return u
	}
	at(empty(), 1100, 760, "requests-empty", "还没有请求。打开一个你选的网站试试")
	asIOS(t)
	at(empty(), 390, 844, "phone-requests-empty", "还没有请求。打开一个你选的网站试试")
	u := empty()
	u.act.logs.Set(nil)
	u.act.tab.Set(actTabLogs)
	at(u, 390, 844, "phone-logs-empty", "还没有日志")
}

func TestProcessOnATablet(t *testing.T) {
	asTablet(t)
	u := processUI(t)
	u.page.Set("settings")
	u.set.section.Set("process")
	tt := settled(u.view, 1133, 1400)
	shot(t, tt, "tablet-process")
	u = processUI(t)
	u.page.Set("activity")
	u.act.showRequests()
	tt = settled(u.view, 1133, 744)
	u.act.reqs.open.Set(5)
	tt.Advance(time.Second)
	tt.Frame()
	if miss := lacks(tt, "bad password"); miss != "" {
		t.Errorf("the detail lacks %q", miss)
	}
	shot(t, tt, "tablet-requests")
}

func TestProcessInEnglish(t *testing.T) {
	defer i18n.Set("zh")
	i18n.Set("en")
	u := processUI(t)
	tt := processSettings(u)
	shot(t, tt, "process-settings-en")
	if miss := lacks(tt, "Handling the requests of 2 sites"); miss != "" {
		t.Errorf("the page lacks %q", miss)
	}
}

// A stream shows as its events, each with when it came, or as text.
func TestRequestStream(t *testing.T) {
	for _, phone := range []bool{false, true} {
		u := processUI(t)
		text := "event: start\ndata: {\"n\":1}\n\n" + strings.Repeat("data: more\n\n", reqEvents)
		e := process.Exchange{ID: 9, Start: time.Now(), Millis: 2400, FirstByte: 850, Done: true, Method: "POST", URL: "https://api.example.com/v1/stream", Status: 200, RespSize: int64(len(text)), Skipped: true, SkippedStream: true}
		u.act.reqs.list.Set([]process.Exchange{e})
		e.RespHeader = http.Header{"Content-Type": {"text/event-stream"}}
		u.act.reqs.open.Set(9)
		u.act.reqs.detail.Set(reqDetail{id: 9, d: process.Detail{Exchange: e, Resp: []byte(text), RespWhole: true, Marks: []process.Mark{{End: 28, Millis: 851}}}})
		p := skinByID(themeSkin).pal(false)
		tt := settled(func() { ui.Column().Children(func() { u.reqBody(p, e, phone) }) }, 420, 1200)
		if s := lacks(tt, "等待 850 ms · 接收 1.6 s", "851 ms", "start", `{"n":1}`, "流式内容（SSE）", "共 201 个事件"); s != "" {
			t.Errorf("phone=%v: no %q in %q", phone, s, tt.Texts())
		}
		if dir := os.Getenv("BOWEL_STREAM_SHOT"); dir != "" {
			f, err := os.Create(filepath.Join(dir, fmt.Sprintf("stream-phone-%v.png", phone)))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, tt.Image()); err != nil {
				t.Fatal(err)
			}
			f.Close()
		}
		u.act.reqs.raw.Set(1)
		tt.Advance(time.Second)
		tt.Frame()
		if s := lacks(tt, "event: start"); s != "" {
			t.Errorf("phone=%v: as text, no %q", phone, s)
		}
	}
}

func TestReqTiming(t *testing.T) {
	for _, tc := range []struct {
		e    process.Exchange
		want string
	}{
		{process.Exchange{}, ""},
		{process.Exchange{Done: true, Millis: 20, Local: true}, ""},
		{process.Exchange{FirstByte: 30}, "等待 30 ms"},
		{process.Exchange{FirstByte: 30, Done: true, Millis: 50}, "等待 30 ms · 接收 20 ms"},
	} {
		if got := reqTiming(tc.e); got != tc.want {
			t.Errorf("%+v: %q, want %q", tc.e, got, tc.want)
		}
	}
}
