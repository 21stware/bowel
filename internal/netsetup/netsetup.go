// Package netsetup runs macOS's networksetup where it changes settings, for
// the system proxy and the system's DNS servers alike, and knows how it
// says no for want of an administrator.
//
// A Mac with "Require an administrator password to access system-wide
// settings" turned on (System Settings › Privacy & Security › Advanced…)
// lets only root change network settings. networksetup run as the user
// then prints "Command requires admin privileges." and changes nothing
// (issue 189).
//
// On such a Mac the changes go through sudo, with a rule in /etc/sudoers.d
// that lets this user run networksetup with the subcommands bowel changes
// settings with, and nothing else, without a password. Authorize installs
// the rule under one administrator dialog, and only when the user asks for
// it: a Mac without the option never needs it. The rule is a file of its
// own: deleting it undoes it.
package netsetup

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
)

// ErrAdmin is networksetup refusing a change because the Mac asks for an
// administrator password for system-wide settings, with no rule that lets
// bowel make the change all the same.
var ErrAdmin = errors.New("requires admin privileges: this Mac asks for an administrator password to change system-wide settings")

// Refused says whether out, what networksetup printed, is that refusal.
func Refused(out string) bool {
	return strings.Contains(strings.ToLower(out), "requires admin privileges")
}

// Bin is networksetup by the path the rule names it by: sudo matches the
// path, not the name.
const Bin = "/usr/sbin/networksetup"

const sudo = "/usr/bin/sudo"

// allowed are the changes the rule lets through, as sudoers patterns of
// networksetup's arguments. The subcommand is spelled out in each, and
// networksetup runs one subcommand a call, whatever follows it, so the
// "*" (which also matches spaces) reaches no other. What follows the
// subcommand is left open: a service's name is the user's to choose, and
// networksetup ignores words past those it reads, so a pattern that pins
// the last word would pin nothing.
var allowed = []string{
	"-setwebproxy *",
	"-setsecurewebproxy *",
	"-setsocksfirewallproxy *",
	"-setproxybypassdomains *",
	"-setwebproxystate *",
	"-setsecurewebproxystate *",
	"-setsocksfirewallproxystate *",
	"-setdnsservers *",
}

// RulePath is where the rule for uid is installed.
func RulePath(uid int) string {
	return fmt.Sprintf("/private/etc/sudoers.d/bowel-netsetup-%d", uid)
}

// Rule is the sudoers rule for uid. A user is named by "#uid", so that no
// name needs escaping.
func Rule(uid int) string {
	cmds := make([]string, len(allowed))
	for i, a := range allowed {
		cmds[i] = Bin + " " + a
	}
	return fmt.Sprintf("# Written by bowel: lets this user change the system proxy and the DNS\n"+
		"# servers with networksetup without a password, on a Mac that asks for an\n"+
		"# administrator password for system-wide settings. Delete the file to undo it.\n"+
		"#%d ALL = (root) NOPASSWD: %s\n", uid, strings.Join(cmds, ", \\\n    "))
}

// execute runs one command and returns what it printed. Tests replace it,
// so that they can never change the machine's settings.
var execute = run

// ready is Ready, for tests to replace.
var ready = Ready

// viaSudo is set once a change went through sudo: this Mac refuses the
// user, so the changes that follow do not ask as the user first.
var viaSudo atomic.Bool

// Write runs networksetup with args, a change of settings, and returns
// what it printed. It runs as the user; refused for want of an
// administrator, it runs through sudo when the rule is installed. sudo is
// told never to ask (-n), so that no call brings a password dialog,
// whoever makes it: without a rule that lets the change through, the
// error is ErrAdmin.
func Write(ctx context.Context, args ...string) (string, error) {
	if viaSudo.Load() {
		out, err := execute(ctx, sudo, sudoArgs(args)...)
		if !sudoRefused(out, err) {
			return out, err
		}
		viaSudo.Store(false) // the rule is gone: the user may do again
	}
	out, err := execute(ctx, Bin, args...)
	if err == nil || !Refused(out) {
		return out, err
	}
	if ready() {
		sout, serr := execute(ctx, sudo, sudoArgs(args)...)
		if !sudoRefused(sout, serr) {
			viaSudo.Store(true)
			return sout, serr
		}
	}
	return out, fmt.Errorf("networksetup %s: %w", args[0], ErrAdmin)
}

func sudoArgs(args []string) []string {
	return append([]string{"-n", Bin}, args...)
}

// sudoRefused says whether sudo itself said no, as it does when no rule
// lets the command run without a password ("sudo: a password is
// required"), or networksetup did as root.
func sudoRefused(out string, err error) bool {
	if err == nil {
		return false
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "sudo:") {
			return true
		}
	}
	return Refused(out)
}
