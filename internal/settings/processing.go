package settings

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/process"
)

// Processing (请求处理) is which sites' requests Bowel reads, and what it
// changes in them. The certificate that takes for HTTPS is the machine's,
// and is not here.
type Processing struct {
	// Sites are domains as core.ProcessSite has them; each stands for its
	// subdomains too.
	Sites []string `json:"sites,omitempty"`
	// Rules run from the first to the last.
	Rules []process.Rule `json:"rules,omitempty"`
}

// Clone is a copy that shares nothing with p.
func (p Processing) Clone() Processing {
	p.Sites = slices.Clone(p.Sites)
	p.Rules = slices.Clone(p.Rules)
	for i := range p.Rules {
		p.Rules[i].Methods = slices.Clone(p.Rules[i].Methods)
	}
	return p
}

// ProcessSites are the entries of list as sites, each once: a link or
// "*.example.com" as its domain. One that is no domain stays as it is, for
// the settings to refuse by name.
func ProcessSites(list []string) []string {
	var out []string
	for _, d := range list {
		if clean, err := core.ProcessSite(d); err == nil {
			d = clean
		}
		if !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	return out
}

// NewProcessRuleID is an id for a rule made now.
func NewProcessRuleID(now time.Time) string {
	return "p" + strconv.FormatInt(now.UnixNano(), 36)
}

func (p Processing) validate() error {
	for i, d := range p.Sites {
		clean, err := core.ProcessSite(d)
		if err != nil {
			return err
		}
		if clean != d {
			return fmt.Errorf(i18n.T("网站要写成域名: %s", "A site must be written as a domain: %s"), d)
		}
		if slices.Contains(p.Sites[:i], d) {
			return fmt.Errorf(i18n.T("网站 %s 重复了", "Site %s is there twice"), d)
		}
	}
	ids := map[string]bool{}
	for _, r := range p.Rules {
		if r.ID == "" || ids[r.ID] {
			return errors.New(i18n.T("处理规则没有自己的编号", "A processing rule has no id of its own"))
		}
		ids[r.ID] = true
		if err := r.Check(); err != nil {
			return ProcessRuleError(err)
		}
	}
	return nil
}

// ProcessRuleError is what package process says is wrong with a rule, in
// the user's language.
func ProcessRuleError(err error) error {
	for _, e := range []struct {
		is     error
		zh, en string
	}{
		{process.ErrNoURL, "先填这条规则管哪些网址", "Say which addresses the rule is for"},
		{process.ErrBadPattern, "正则表达式写得不对", "The regular expression can't be read"},
		{process.ErrAction, "不认识这种处理方式", "Unknown kind of change"},
		{process.ErrTo, "新网址要是 http 或 https 链接", "The new address must be an http or https link"},
		{process.ErrHeader, "Header 的名字或内容写得不对", "The header's name or value is malformed"},
		{process.ErrFind, "先填要找的文字", "Say which text to find"},
		{process.ErrStatus, "状态码不对", "The status code is out of range"},
		{process.ErrMethod, "请求方法写得不对", "The request method is malformed"},
	} {
		if errors.Is(err, e.is) {
			return errors.New(i18n.T(e.zh, e.en))
		}
	}
	return err
}
