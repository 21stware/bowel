package bridge

// Sharing the phone's proxy with the LAN (settings.AllowLan): a computer on
// the phone's Wi-Fi or hotspot sets the phone's address and port as its
// proxy by hand, and its traffic goes by the phone's rules and nodes. A
// hotspot's own traffic doesn't pass through a VPN, so this is the way a
// laptop on it uses bowel.

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"unicode"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/settings"
)

// canLan: only Android so far. The iOS extension has little memory to
// spare for other devices' connections.
var canLan = runtime.GOOS == "android"

// lanUser is the user name of the login sharing makes.
const lanUser = "bowel"

// lanPrivate are the networks a phone lets in: those of a Wi-Fi or hotspot.
// A phone on a carrier's network may have a public address, and nothing
// from the internet should reach its proxy.
var lanPrivate = []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "169.254.0.0/16", "fc00::/7", "fe80::/10"}

// lanShared says whether the core's config shares the proxy.
func lanShared(s settings.Settings) bool { return canLan && s.AllowLan }

// setLan turns sharing on or off. Turned on, it makes a login if there is
// none and lets in only private networks if the setting lets in all: a
// shared proxy on a phone is never open to anyone.
func (x *bridge) setLan(ctx context.Context, on bool) error {
	if on && !canLan {
		return nil
	}
	err := x.change(ctx, func(s *settings.Settings) {
		s.AllowLan = on
		if !on {
			return
		}
		if len(s.Authentication) == 0 {
			s.Authentication = []string{lanUser + ":" + lanPassword()}
		}
		if len(s.LanAllowedIPs) == 0 || slices.Equal(s.LanAllowedIPs, core.DefaultOptions.LanAllowedIPs) {
			s.LanAllowedIPs = slices.Clone(lanPrivate)
		}
	})
	if err != nil {
		return errors.New(i18n.T("应用局域网设置失败", "Failed to apply LAN sharing"))
	}
	return nil
}

// setLanLogin replaces the first login with user and pass as one update,
// leaving any other Authentication entries untouched.
func (x *bridge) setLanLogin(ctx context.Context, user, pass string) error {
	user, err := validateLanLogin(user, pass)
	if err != nil {
		return err
	}
	var conflict error
	err = x.changeErr(ctx, func(s *settings.Settings) error {
		for _, a := range s.Authentication[min(1, len(s.Authentication)):] {
			if u, _, ok := strings.Cut(a, ":"); ok && u == user {
				conflict = fmt.Errorf(i18n.T("用户名「%s」已存在", "User name %q is already in use"), user)
				return conflict
			}
		}
		entry := user + ":" + pass
		if len(s.Authentication) == 0 {
			s.Authentication = []string{entry}
		} else {
			s.Authentication[0] = entry
		}
		return nil
	})
	if conflict != nil {
		return conflict
	}
	if err != nil {
		return errors.New(i18n.T("应用局域网登录失败", "Failed to apply the LAN login"))
	}
	return nil
}

// renewLan gives the first login a new password while keeping any other
// Authentication entries: whoever had the old one has to be given the new one.
func (x *bridge) renewLan(ctx context.Context) error {
	err := x.change(ctx, func(s *settings.Settings) {
		user := lanUser
		if len(s.Authentication) > 0 {
			if u, _, ok := strings.Cut(s.Authentication[0], ":"); ok && u != "" {
				user = u
			}
		}
		entry := user + ":" + lanPassword()
		if len(s.Authentication) == 0 {
			s.Authentication = []string{entry}
		} else {
			s.Authentication[0] = entry
		}
	})
	if err != nil {
		return errors.New(i18n.T("应用局域网登录失败", "Failed to apply the LAN login"))
	}
	return nil
}

func validateLanLogin(user, pass string) (string, error) {
	if hasLanControl(user) {
		return "", errors.New(i18n.T("用户名不能包含换行或控制字符", "The user name can't contain line breaks or control characters"))
	}
	if hasLanControl(pass) {
		return "", errors.New(i18n.T("密码不能包含换行或控制字符", "The password can't contain line breaks or control characters"))
	}
	user = strings.TrimSpace(user)
	if user == "" {
		return "", errors.New(i18n.T("用户名不能为空", "The user name can't be empty"))
	}
	if strings.ContainsRune(user, ':') {
		return "", errors.New(i18n.T("用户名不能包含冒号", "The user name can't contain a colon"))
	}
	if strings.TrimSpace(pass) == "" {
		return "", errors.New(i18n.T("密码不能为空", "The password can't be empty"))
	}
	return user, nil
}

func hasLanControl(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool {
		return unicode.IsControl(r) || r == '\u2028' || r == '\u2029'
	})
}

// lanPassword is 10 letters and digits, easy to type on another computer:
// none that look alike (0 O 1 l I).
func lanPassword() string {
	const alphabet = "abcdefghijkmnpqrstuvwxyz23456789"
	b := make([]byte, 10)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(b)
}

// lanPortProblem says why the shared port can't be p: an app may not listen
// below 1024, and the core's own listeners have theirs.
func lanPortProblem(p int) error {
	if p < 1024 || p > 65535 {
		return fmt.Errorf(i18n.T("端口要在 1024 到 65535 之间: %d", "The port must be between 1024 and 65535: %d"), p)
	}
	if p >= probePort && p <= selfPort {
		return fmt.Errorf(i18n.T("端口 %d 是 bowel 自己用的", "Port %d is bowel's own"), p)
	}
	return nil
}
