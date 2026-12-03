package provider

import (
	"errors"
	"net/url"
	"strings"

	"github.com/oboo/moho/internal/i18n"
)

// LinkScheme is the scheme of Bowel's own links, which the apps register
// with the system: bowel://add-provider?url=<subscription link>.
const LinkScheme = "bowel"

// AddLink is what a bowel://add-provider link asks for: to add the
// subscription at URL, which Host names for the confirmation.
type AddLink struct {
	URL  string
	Host string
}

// ParseAddLink reads a bowel:// link. Any web page can open one, so it
// only says what the link asks for; the add itself waits for the user to
// confirm it. Only add-provider with an https subscription is taken.
func ParseAddLink(raw string) (AddLink, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !strings.EqualFold(u.Scheme, LinkScheme) {
		return AddLink{}, errors.New(i18n.T("这不是 Bowel 的链接", "This isn't a Bowel link"))
	}
	// bowel://add-provider?… has the action as its host; bowel:add-provider?…
	// as its opaque part.
	action := u.Host
	if action == "" {
		action = strings.TrimPrefix(u.Opaque, "//")
	}
	if action == "" {
		action = strings.Trim(u.Path, "/")
	}
	switch strings.ToLower(strings.TrimSuffix(action, "/")) {
	case "add-provider":
	case "add-pack":
		return AddLink{}, errors.New(i18n.T("这个版本的 Bowel 还不能导入服务包", "This version of Bowel can't import service packs yet"))
	default:
		return AddLink{}, errors.New(i18n.T("这个版本的 Bowel 不认得这个链接", "This version of Bowel doesn't know this link"))
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return AddLink{}, errors.New(i18n.T("链接里的订阅地址写错了", "The subscription address in the link is malformed"))
	}
	src := strings.TrimSpace(q.Get("url"))
	if src == "" {
		return AddLink{}, errors.New(i18n.T("链接里没有订阅地址", "The link has no subscription address"))
	}
	s, err := url.Parse(src)
	if err != nil || s.Host == "" || s.Hostname() == "" {
		return AddLink{}, errors.New(i18n.T("链接里的订阅地址写错了", "The subscription address in the link is malformed"))
	}
	if !strings.EqualFold(s.Scheme, "https") {
		return AddLink{}, errors.New(i18n.T("只接受 https 开头的订阅地址", "Only subscription addresses starting with https are taken"))
	}
	// https://bank.example@evil.example/ reads as the first and goes to the
	// second: the host the confirmation names has to be the one fetched.
	if s.User != nil {
		return AddLink{}, errors.New(i18n.T("订阅地址里不能带用户名或密码", "The subscription address can't carry a user name or password"))
	}
	if strings.ContainsAny(src, " \t\r\n") {
		return AddLink{}, errors.New(i18n.T("链接里的订阅地址写错了", "The subscription address in the link is malformed"))
	}
	return AddLink{URL: src, Host: strings.ToLower(s.Hostname())}, nil
}
