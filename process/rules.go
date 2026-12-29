// Copyright (c) 2026 Willingforce LLC
// SPDX-License-Identifier: GPL-3.0-only OR PolyForm-Noncommercial-1.0.0

package process

import (
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// What a rule does.
const (
	DoMap        = "map"        // the request goes to another address, the app none the wiser
	DoRedirect   = "redirect"   // the app is told to ask another address
	DoReqHeader  = "reqHeader"  // a request header set, or taken off
	DoRespHeader = "respHeader" // a response header set, or taken off
	DoReqBody    = "reqBody"    // text replaced in the request's body
	DoRespBody   = "respBody"   // text replaced in the response's body
	DoMock       = "mock"       // answered here, nothing is sent
	DoBlock      = "block"      // refused here, nothing is sent
)

// Actions are all there are, in the order an interface lists them.
var Actions = []string{DoReqHeader, DoRespHeader, DoReqBody, DoRespBody, DoMap, DoRedirect, DoMock, DoBlock}

// Rule changes the requests it matches. Every rule that matches runs, in the
// order of the list; one that answers by itself (redirect, mock, block) ends
// it.
type Rule struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	Off  bool   `json:"off,omitempty"`

	// URL is what the whole address has to be like, "*" standing for
	// anything: "https://api.example.com/v1/*". Between slashes, as in
	// "/^https:\/\/api\./", it is a regular expression, found anywhere.
	// Without a scheme it holds for http and https.
	URL string `json:"url"`
	// Methods are the ones it holds for; none is all.
	Methods []string `json:"methods,omitempty"`

	Do string `json:"do"`
	// To is where map and redirect lead: $1, $2… are what the address had
	// for each "*", or each group.
	To string `json:"to,omitempty"`
	// Header and Value are the header's; no Value takes the header off.
	Header string `json:"header,omitempty"`
	Value  string `json:"value,omitempty"`
	// Find and Replace are the body's; Regexp reads Find as a regular
	// expression, with $1 in Replace.
	Find    string `json:"find,omitempty"`
	Replace string `json:"replace,omitempty"`
	Regexp  bool   `json:"regexp,omitempty"`
	// Status, Type and Body are the mock's answer. Status is the
	// redirect's too; 0 is 200, and 302.
	Status int    `json:"status,omitempty"`
	Type   string `json:"type,omitempty"`
	Body   string `json:"body,omitempty"`
}

// What is wrong with a rule, for the app to put in the user's language.
var (
	ErrNoURL      = errors.New("the rule has no address to match")
	ErrBadPattern = errors.New("the regular expression can't be read")
	ErrAction     = errors.New("unknown action")
	ErrTo         = errors.New("the new address must be an http or https link")
	ErrHeader     = errors.New("malformed header")
	ErrFind       = errors.New("nothing to find in the body")
	ErrStatus     = errors.New("the status is out of range")
	ErrMethod     = errors.New("malformed method")
)

// token says whether s can be a header's name or a method.
func token(s string) bool {
	return s != "" && !strings.ContainsFunc(s, func(r rune) bool {
		return r <= ' ' || r >= 0x7f || strings.ContainsRune(`()<>@,;:\"/[]?={}`, r)
	})
}

// Check says what is wrong with r.
func (r Rule) Check() error {
	_, err := compile(r)
	return err
}

type compiled struct {
	Rule
	url  *regexp.Regexp
	find *regexp.Regexp
}

func compile(r Rule) (compiled, error) {
	c := compiled{Rule: r}
	p := strings.TrimSpace(r.URL)
	if p == "" {
		return c, ErrNoURL
	}
	var err error
	if c.url, err = pattern(p); err != nil {
		return c, ErrBadPattern
	}
	for _, m := range r.Methods {
		if !token(m) {
			return c, ErrMethod
		}
	}
	switch r.Do {
	case DoMap, DoRedirect:
		// With the captures filled in with something harmless: "$1" alone
		// may be the whole address.
		if strings.HasPrefix(r.To, "$") {
			break
		}
		u, err := url.Parse(captures.ReplaceAllString(r.To, "x"))
		if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
			return c, ErrTo
		}
		if r.Do == DoRedirect && r.Status != 0 && !slices.Contains([]int{301, 302, 303, 307, 308}, r.Status) {
			return c, ErrStatus
		}
	case DoReqHeader, DoRespHeader:
		if !token(r.Header) || strings.ContainsAny(r.Value, "\r\n\x00") {
			return c, ErrHeader
		}
	case DoReqBody, DoRespBody:
		if r.Find == "" {
			return c, ErrFind
		}
		if r.Regexp {
			if c.find, err = regexp.Compile(r.Find); err != nil {
				return c, ErrBadPattern
			}
		}
	case DoMock:
		if r.Status != 0 && (r.Status < 200 || r.Status > 599) {
			return c, ErrStatus
		}
		if strings.ContainsAny(r.Type, "\r\n\x00") {
			return c, ErrHeader
		}
	case DoBlock:
	default:
		return c, ErrAction
	}
	return c, nil
}

var captures = regexp.MustCompile(`\$(\d+|\{\w+\})`)

// pattern is the regular expression of what a rule's URL says.
func pattern(p string) (*regexp.Regexp, error) {
	if len(p) > 2 && p[0] == '/' && p[len(p)-1] == '/' {
		return regexp.Compile(p[1 : len(p)-1])
	}
	var b strings.Builder
	b.WriteString(`(?i)^`) // names are; a path that differs in case alone is rare
	if !strings.Contains(p, "://") {
		b.WriteString(`https?://`)
	}
	for i, part := range strings.Split(p, "*") {
		if i > 0 {
			b.WriteString(`(.*)`)
		}
		b.WriteString(regexp.QuoteMeta(part))
	}
	// "https://example.com" is its front page as well, which every client
	// asks for with the slash.
	if rest := p[strings.Index(p, "://")+1:]; !strings.Contains(strings.TrimPrefix(rest, "//"), "/") && !strings.HasSuffix(p, "*") {
		b.WriteString(`/?`)
	}
	b.WriteString(`$`)
	return regexp.Compile(b.String())
}

// matches says whether the rule is for a request of method to address.
func (c *compiled) matches(method, address string) bool {
	if len(c.Methods) > 0 && !slices.ContainsFunc(c.Methods, func(m string) bool { return strings.EqualFold(m, method) }) {
		return false
	}
	return c.url.MatchString(address)
}

// target is To with what address had put in.
func (c *compiled) target(address string) string {
	m := c.url.FindStringSubmatchIndex(address)
	if m == nil {
		return c.To
	}
	return string(c.url.ExpandString(nil, c.To, address, m))
}

// replace is body as the rule leaves it.
func (c *compiled) replace(body []byte) []byte {
	if c.find != nil {
		return c.find.ReplaceAll(body, []byte(c.Replace))
	}
	return []byte(strings.ReplaceAll(string(body), c.Find, c.Replace))
}

func (c *compiled) header(h http.Header) {
	if c.Value == "" {
		h.Del(c.Header)
		return
	}
	h.Set(c.Header, c.Value)
}

// label is what the rule is called in a record.
func (c *compiled) label() string {
	if c.Name != "" {
		return c.Name
	}
	return c.URL
}

// compileAll is the rules that are on. One that can't be read is left out:
// the app checks them before it saves them.
func compileAll(rules []Rule) []compiled {
	var out []compiled
	for _, r := range rules {
		if r.Off {
			continue
		}
		if c, err := compile(r); err == nil {
			out = append(out, c)
		}
	}
	return out
}
