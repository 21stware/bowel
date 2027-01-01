package main

// The MCP tools of 请求处理: what it does now, changing it, and the requests
// it saw. What was decrypted can hold anyone's passwords, so an agent reads
// a request's headers and bodies only once the user agreed, as for a change,
// and without the secrets in them (app_mcp_mask.go) unless it asked for those.

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"github.com/oboo/moho/internal/mcp"
	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/process"
)

const processInstructions = `Bowel can read and rewrite the HTTP(S) requests of sites the user picks: get_processing says which and by what rules, set_processing changes them, list_requests lists what was seen and get_request has one whole. HTTPS is read only while the system trusts Bowel's certificate (get_processing's cert.trusted): installing it is the user's to do, in Settings > Requests. Apps that take only a certificate of their own stop connecting to a site that is decrypted (a request's failed is "cert"): take that site off.`

func (a *App) processTools() []mcp.Tool {
	if !processHere {
		return nil
	}
	return []mcp.Tool{
		{
			Name: "get_processing", Title: "Request handling", ReadOnly: true,
			Description: "Request handling as it is: state (off, idle without sites, noCert when HTTPS passes unread, waiting while takeover is off, on, or error, with detail), cert (made, trusted by the system), sites (domains, each with its subdomains) and rules, in the order they run.",
			Input:       obj(map[string]any{}),
			Run: func(ctx context.Context, s *mcp.Session, _ json.RawMessage) (any, error) {
				return a.processAnswer(), nil
			},
		},
		{
			Name: "set_processing", Title: "Change request handling", Destructive: true,
			Description: "Changes request handling; what isn't given stays. sites and rules replace the whole list, so start from get_processing. A rule has url (what the whole address is like, * for anything, as https://api.example.com/v1/*; between slashes a regular expression), optional methods and name, off, and do: reqHeader or respHeader (header, value; no value takes it off), reqBody or respBody (find, replace, regexp), map (to: the request goes there, the app isn't told) or redirect (to, status), with $1 for the address's first *, mock (status, type, body: answered here) or block. All that match run in order; redirect, mock and block end it. A rule works only for a site that is in sites.",
			Input: obj(map[string]any{
				"enabled": map[string]any{"type": "boolean"},
				"sites":   map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
				"rules": map[string]any{"type": "array", "items": obj(map[string]any{
					"id": str("Left out for a new rule."), "name": str("What the user calls it."), "off": map[string]any{"type": "boolean"},
					"url": str("The addresses it is for."), "methods": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"do": map[string]any{"type": "string", "enum": process.Actions},
					"to": str("For map and redirect."), "header": str("For reqHeader and respHeader."), "value": str("The header's."),
					"find": str("For reqBody and respBody."), "replace": str("What find becomes."), "regexp": map[string]any{"type": "boolean"},
					"status": map[string]any{"type": "integer"}, "type": str("A mock's Content-Type."), "body": str("A mock's body."),
				}, "url", "do")},
			}),
			Run: func(ctx context.Context, s *mcp.Session, raw json.RawMessage) (any, error) {
				var p struct {
					Enabled *bool
					Sites   *[]string
					Rules   *[]process.Rule
				}
				if err := mcp.Args(raw, &p); err != nil {
					return nil, err
				}
				if p.Rules != nil {
					had := map[string]bool{}
					for i := range *p.Rules { // the same id each time edit runs
						r := &(*p.Rules)[i]
						if r.ID == "" || had[r.ID] {
							r.ID = fmt.Sprintf("%s-%d", settings.NewProcessRuleID(uiNow()), i)
						}
						had[r.ID] = true
					}
				}
				changed, err := a.changeSettings(ctx, s, words{"更改请求处理", "Change request handling"}, func(st *settings.Settings) error {
					if p.Enabled != nil {
						st.ProcessingOn = *p.Enabled
					}
					if p.Sites != nil {
						st.Processing.Sites = settings.ProcessSites(*p.Sites)
					}
					if p.Rules != nil {
						st.Processing.Rules = *p.Rules
					}
					return nil
				})
				if err != nil {
					return nil, err
				}
				out := a.processAnswer()
				out["changed"] = len(changed) > 0
				return out, nil
			},
		},
		{
			Name: "list_requests", Title: "Requests seen", ReadOnly: true,
			Description: "The requests of the handled sites, the newest first: id, start, method, url, status, sizes, ms, firstByteMs (when the answer's first byte came; left out if none did), the rules that ran, local when a rule answered, raw when the connection passed unread, and failed (cert, upstream, siteCert, client) with error. An address ends at its ?, which get_request has whole. Kept in memory alone, since Bowel started.",
			Input:       obj(map[string]any{"filter": str("Only those whose method, address or status contain these words."), "limit": map[string]any{"type": "integer", "description": "At most this many (default 50)."}}),
			Run: func(ctx context.Context, s *mcp.Session, raw json.RawMessage) (any, error) {
				var p struct {
					Filter string
					Limit  int
				}
				if err := mcp.Args(raw, &p); err != nil {
					return nil, err
				}
				if p.Limit <= 0 {
					p.Limit = 50
				}
				page, err := a.processedPage(0, reqMax)
				if err != nil {
					return nil, err
				}
				out := []process.Exchange{}
				total := 0
				for _, e := range page.List {
					if !actWordsMatch(reqWords(e), p.Filter) {
						continue
					}
					if total++; len(out) < p.Limit {
						e.ReqHeader, e.RespHeader = nil, nil
						if !isLocal(s) {
							e.URL, e.Sent, e.Error = withoutQuery(e.URL), withoutQuery(e.Sent), maskText(e.Error)
						}
						out = append(out, e)
					}
				}
				return map[string]any{"requests": out, "total": total, "state": a.snapshot().Processing.State}, nil
			},
		},
		{
			Name: "get_request", Title: "One request, whole", ReadOnly: true,
			Description: "One request of list_requests by its id, with both sides' headers and, where they are text, bodies (reqBody and respBody, cut at 32 KB). The user is asked first, as before a change. What looks like a password, cookie, token or key reads ••••, and masked is true; the real one was sent. secrets: true leaves them in, and the user is asked about that every time: only for when the value itself matters.",
			Input:       obj(map[string]any{"id": map[string]any{"type": "integer"}, "secrets": map[string]any{"type": "boolean", "description": "Leave passwords, cookies, tokens and keys in (default false)."}}, "id"),
			Run: func(ctx context.Context, s *mcp.Session, raw json.RawMessage) (any, error) {
				var p struct {
					ID      int64
					Secrets bool
				}
				if err := mcp.Args(raw, &p); err != nil {
					return nil, err
				}
				d, err := a.processed(p.ID)
				if err != nil {
					return nil, err
				}
				what := words{"读取一个请求的完整内容", "Read a request, whole"}
				if p.Secrets {
					what = words{"读取一个请求的完整内容，包括其中的密码和令牌", "Read a request, whole, with the passwords and tokens in it"}
					ctx = context.WithValue(ctx, askEachTime{}, true)
				}
				if err := a.approve(ctx, s, what, strings.TrimSpace(d.Method+" "+maskText(d.URL))); err != nil {
					return nil, err
				}
				out := map[string]any{}
				if !p.Secrets && !isLocal(s) { // ahead of the cut, which could leave half of one
					was := d
					maskDetail(&d)
					out["masked"] = !reflect.DeepEqual(was, d)
				}
				out["request"] = d.Exchange
				for _, side := range []struct {
					key   string
					body  []byte
					whole bool
				}{{"reqBody", d.Req, d.ReqWhole}, {"respBody", d.Resp, d.RespWhole}} {
					const most = 32 << 10
					body, whole := side.body, side.whole
					if len(body) > most {
						body, whole = body[:most], false
					}
					if text, ok := bodyText(body, whole); ok && len(body) > 0 {
						out[side.key] = text
						if !whole {
							out[side.key+"Cut"] = true
						}
					}
				}
				return out, nil
			},
		},
	}
}

// withoutQuery is address without what follows its ?, where a site may have
// put a password or a token.
func withoutQuery(address string) string {
	if before, _, ok := strings.Cut(address, "?"); ok {
		return before + "?…"
	}
	return address
}

func (a *App) processAnswer() map[string]any {
	st := a.settings.Get()
	v := a.snapshot().Processing
	sites, rules := st.Processing.Sites, st.Processing.Rules
	if sites == nil {
		sites = []string{}
	}
	if rules == nil {
		rules = []process.Rule{}
	}
	return map[string]any{"enabled": st.ProcessingOn, "state": v.State, "detail": v.Detail, "cert": v.Cert, "sites": sites, "rules": rules}
}
