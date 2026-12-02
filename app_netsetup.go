package main

import (
	"errors"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/netsetup"
	"github.com/oboo/moho/internal/tun"
)

// osNetsetup is what lets the system proxy and the system's DNS servers
// be changed on a Mac that asks for an administrator password for
// system-wide settings. Tests replace it, so that they never bring up an
// administrator dialog.
var osNetsetup = struct {
	// supported: the system has such an authorization to give.
	supported bool
	// authorize installs the rule under one administrator dialog, which
	// shows prompt; tun.ErrCanceled when the user canceled.
	authorize func(prompt string) error
}{netsetup.Supported, netsetup.Authorize}

// authorizeNet is the action of an issue's button that gives the
// authorization.
const authorizeNet = "authorize-net"

// failure is what the status tells of err, a failed write of the system
// proxy or the system's DNS servers: its first line, unless the Mac asks
// for an administrator password for system-wide settings. networksetup
// then only says it needs admin privileges, and retrying changes nothing,
// so the status says what an authorization gives, to bowel and to anything
// else the user runs, and where the option is (issue 189).
func failure(err error) string {
	if needsAdmin(err) {
		return i18n.T("这台 Mac 要求输入管理员密码才能更改系统范围的设置。授权一次后，Bowel 和你账户下的其他程序都能不输密码更改系统代理和 DNS 服务器，别的设置不受影响；也可以到「系统设置 › 隐私与安全性 › 高级…」里关掉第一个选项。",
			"This Mac asks for an administrator password to change system-wide settings. One authorization lets Bowel, and any other program of yours, change the system proxy and the DNS servers without a password, and no other setting. Or turn off “Require an administrator password to access system-wide settings” under System Settings › Privacy & Security › Advanced….")
	}
	return firstLine(err.Error())
}

// needsAdmin says whether err is that refusal.
func needsAdmin(err error) bool { return errors.Is(err, netsetup.ErrAdmin) }

// offerAuthorization makes the button of is, the issue of such a refusal,
// give the authorization: another try would be refused the same way.
func offerAuthorization(is *Issue) {
	if osNetsetup.supported {
		is.Action, is.Label = authorizeNet, i18n.T("授权", "Authorize")
	}
}

// netsetupPrompt is what the administrator dialog says. It is where the
// password is typed, so it says what the password gives.
func netsetupPrompt() string {
	return i18n.T("Bowel 需要授权：此后你账户下的程序可以不输密码更改系统代理和 DNS 服务器（只需一次）",
		"Bowel needs authorization: from then on your programs can change the system proxy and the DNS servers without a password (only once)")
}

// authorizeNetsetup is the issue's button: it installs the rule, then
// makes the changes that were refused. A dialog the user canceled leaves
// everything as it was, and is no failure.
func (a *App) authorizeNetsetup() error {
	done := a.begin(authorizeNet)
	defer done()
	if err := osNetsetup.authorize(netsetupPrompt()); err != nil {
		if errors.Is(err, tun.ErrCanceled) {
			return nil
		}
		return err
	}
	a.applySystemProxy()
	a.applySystemDNS()
	a.refresh()
	return nil
}
