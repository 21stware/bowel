package bridge

// Sharing the phone's proxy with the LAN (settings.AllowLan): a computer on
// the phone's Wi-Fi or hotspot sets the phone's address and port as its
// proxy by hand, and its traffic goes by the phone's rules and nodes. A
// hotspot's own traffic doesn't pass through a VPN, so this is the way a
// laptop on it uses bowel.

import (
	"context"
	"crypto/rand"
	"fmt"
	"runtime"
	"slices"
	"strings"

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
	return x.change(ctx, func(s *settings.Settings) {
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
}

// renewLan gives the login a new password: whoever had the old one has to
// be given the new one.
func (x *bridge) renewLan(ctx context.Context) error {
	return x.change(ctx, func(s *settings.Settings) {
		user := lanUser
		if len(s.Authentication) > 0 {
			if u, _, ok := strings.Cut(s.Authentication[0], ":"); ok && u != "" {
				user = u
			}
		}
		s.Authentication = []string{user + ":" + lanPassword()}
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
