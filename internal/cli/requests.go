package cli

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/oboo/moho/internal/i18n"
)

// requestsCommand is 请求处理: the requests of the sites that are handled.
func requestsCommand() *Command {
	return &Command{Name: "requests", Aliases: []string{"request"}, Default: "list",
		Short: words{"请求处理：查看选中网站的请求和响应，打开或关闭它", "Request handling: see the requests and responses of the sites you picked, turn it on or off"},
		Sub: []*Command{
			{Name: "list", Aliases: []string{"ls"}, Short: words{"列出最近的请求", "List recent requests"},
				Flags: []Flag{
					{Name: "filter", Kind: "string", Help: words{"只看方法、网址或状态码包含它的请求", "Only requests whose method, address or status contains this"}},
					{Name: "limit", Short: "n", Kind: "int", Help: words{"最多显示多少条（默认 30）", "At most this many (default 30)"}},
				},
				Examples: []string{"bowel requests", "bowel requests list --filter api.example.com", "bowel requests list --json"}, Run: runRequests},
			{Name: "show", Args: "<id>", Min: 1, Max: 1, Short: words{"显示一个请求的 Header 和内容", "Show a request's headers and bodies"},
				Examples: []string{"bowel requests show 42", "bowel requests show 42 --json | jq -r .respBody"}, Run: runRequestShow},
			{Name: "on", Short: words{"打开请求处理", "Turn request handling on"}, Examples: []string{"bowel requests on"}, Run: func(c *Ctx) error { return runRequestsOn(c, true) }},
			{Name: "off", Short: words{"关闭请求处理", "Turn request handling off"}, Examples: []string{"bowel requests off"}, Run: func(c *Ctx) error { return runRequestsOn(c, false) }},
		}}
}

type request struct {
	ID         int64       `json:"id"`
	Start      time.Time   `json:"start"`
	Millis     int64       `json:"ms"`
	Done       bool        `json:"done"`
	Method     string      `json:"method"`
	URL        string      `json:"url"`
	Proto      string      `json:"proto"`
	Status     int         `json:"status"`
	RespSize   int64       `json:"respSize"`
	Rules      []string    `json:"rules"`
	Raw        bool        `json:"raw"`
	Failed     string      `json:"failed"`
	Error      string      `json:"error"`
	ReqHeader  http.Header `json:"reqHeader"`
	RespHeader http.Header `json:"respHeader"`
}

type processing struct {
	State  string   `json:"state"`
	Detail string   `json:"detail"`
	Sites  []string `json:"sites"`
}

func (r request) result() cell {
	switch {
	case r.Failed != "":
		return cell{i18n.T("失败", "failed"), red}
	case r.Raw:
		return cell{i18n.T("没有解密", "not decrypted"), gray}
	case r.Status == 0:
		return cell{"…", gray}
	case r.Status >= 400:
		return cell{strconv.Itoa(r.Status), yellow}
	}
	return cell{strconv.Itoa(r.Status), green}
}

func runRequests(c *Ctx) error {
	args := map[string]any{"limit": c.intFlag("limit", 30)}
	if f := c.flag("filter"); f != "" {
		args["filter"] = f
	}
	var out struct {
		Requests []request `json:"requests"`
		Total    int       `json:"total"`
	}
	raw, err := c.get("list_requests", args, &out)
	if err != nil {
		return err
	}
	if c.json {
		c.printJSON(raw, false)
		return nil
	}
	if len(out.Requests) == 0 {
		var p processing
		if _, err := c.get("get_processing", map[string]any{}, &p); err != nil {
			return err
		}
		fmt.Fprintln(c.out, i18n.T("没有请求。", "No requests."))
		c.processingNote(p)
		return nil
	}
	var rows [][]cell
	for _, r := range out.Requests {
		took := "…"
		if r.Done {
			took = strconv.FormatInt(r.Millis, 10) + " ms"
		}
		rows = append(rows, []cell{{strconv.FormatInt(r.ID, 10), gray}, {r.Start.Local().Format("15:04:05"), gray}, r.result(), {r.Method, ""}, {r.URL, ""}, {fmtBytes(r.RespSize), ""}, {took, gray}, {strings.Join(r.Rules, ", "), ""}})
	}
	c.table([]string{"ID", i18n.T("时间", "TIME"), i18n.T("状态", "STATUS"), i18n.T("方法", "METHOD"), i18n.T("网址", "ADDRESS"), i18n.T("大小", "SIZE"), i18n.T("用时", "TOOK"), i18n.T("规则", "RULES")}, rows)
	if out.Total > len(out.Requests) {
		fmt.Fprintln(c.out, c.paint(gray, fmt.Sprintf(i18n.T("共 %d 个，显示最近 %d 个。", "%d in all; the %d newest shown."), out.Total, len(out.Requests))))
	}
	return nil
}

func runRequestShow(c *Ctx) error {
	id, err := strconv.ParseInt(c.args[0], 10, 64)
	if err != nil {
		return fmt.Errorf(i18n.T("%s 不是请求的编号，`bowel requests` 会列出编号", "%s is no request's id; `bowel requests` lists them"), c.args[0])
	}
	var out struct {
		Request  request `json:"request"`
		ReqBody  string  `json:"reqBody"`
		RespBody string  `json:"respBody"`
	}
	raw, err := c.get("get_request", map[string]any{"id": id}, &out)
	if err != nil {
		return err
	}
	if c.json {
		c.printJSON(raw, false)
		return nil
	}
	r := out.Request
	side := func(first string, h http.Header, body string) {
		fmt.Fprintln(c.out, first)
		names := make([]string, 0, len(h))
		for k := range h {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, k := range names {
			for _, v := range h[k] {
				fmt.Fprintln(c.out, c.paint(gray, k+":")+" "+v)
			}
		}
		if body != "" {
			fmt.Fprintln(c.out, "\n"+body)
		}
	}
	side(strings.TrimSpace(r.Method+" "+r.URL+" "+r.Proto), r.ReqHeader, out.ReqBody)
	fmt.Fprintln(c.out)
	res := r.result()
	say := c.paint(res.color, res.text)
	if r.Error != "" {
		say += " " + r.Error
	}
	side(say, r.RespHeader, out.RespBody)
	return nil
}

func runRequestsOn(c *Ctx, on bool) error {
	var p processing
	raw, err := c.get("set_processing", map[string]any{"enabled": on}, &p)
	if err != nil {
		return err
	}
	if !on {
		c.done(raw, i18n.T("请求处理已关闭", "Request handling is off"))
		return nil
	}
	c.done(raw, i18n.T("请求处理已打开", "Request handling is on"))
	if !c.json {
		c.processingNote(p)
	}
	return nil
}

// processingNote says what keeps requests from being seen, if anything does,
// and how to pick a site.
func (c *Ctx) processingNote(p processing) {
	if p.State == "off" {
		fmt.Fprintln(c.out, i18n.T("请求处理没有开：执行 `bowel requests on`。", "Request handling is off: run `bowel requests on`."))
		return
	}
	if p.Detail != "" {
		fmt.Fprintln(c.out, p.Detail)
	}
	if len(p.Sites) == 0 {
		fmt.Fprintln(c.out, i18n.T("选网站：`bowel settings set processing '{\"sites\":[\"example.com\"]}'`，或在设置里选。", "Pick sites: `bowel settings set processing '{\"sites\":[\"example.com\"]}'`, or in the settings."))
	}
}
