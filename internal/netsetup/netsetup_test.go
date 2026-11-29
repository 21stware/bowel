package netsetup

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestRefused(t *testing.T) {
	for out, want := range map[string]bool{
		"Command requires admin privileges.":           true,
		"Command requires admin privileges.\n":         true,
		"** Error: Command requires admin privileges.": true,
		"": false,
		"Wi-Fi is not a recognized network service.":           false,
		"There aren't any DNS Servers set on Wi-Fi.":           false,
		"Error: The parameters were not valid.\n** Error: -1.": false,
	} {
		if got := Refused(out); got != want {
			t.Errorf("Refused(%q) = %v, want %v", out, got, want)
		}
	}
}

// The rule names this user, root as the one to run as, and networksetup
// by its path with one of the eight subcommands each time; sudo's own
// checker accepts it. Nothing is installed: visudo only reads a file of
// the test's.
func TestRule(t *testing.T) {
	r := Rule(501)
	lines := strings.Split(strings.TrimSuffix(r, "\n"), "\n")
	var body []string
	for _, l := range lines {
		if !strings.HasPrefix(l, "#") || strings.HasPrefix(l, "#501 ") {
			body = append(body, l)
		}
	}
	rule := strings.ReplaceAll(strings.Join(body, "\n"), " \\\n    ", " ")
	head := "#501 ALL = (root) NOPASSWD: "
	if !strings.HasPrefix(rule, head) || strings.Count(r, "NOPASSWD") != 1 || strings.Contains(r, "(ALL)") {
		t.Fatalf("rule:\n%s", r)
	}
	cmds := strings.Split(strings.TrimPrefix(rule, head), ", ")
	if len(cmds) != 8 {
		t.Fatalf("%d commands:\n%s", len(cmds), r)
	}
	for _, c := range cmds {
		// The path, one subcommand spelled out, a space, and only then "*":
		// a bare "*" or one glued to the subcommand would let others in.
		if !regexp.MustCompile(`^/usr/sbin/networksetup -set[a-z]+ \*$`).MatchString(c) {
			t.Errorf("command %q", c)
		}
	}
	f := filepath.Join(t.TempDir(), "rule")
	if err := os.WriteFile(f, []byte(r), 0o440); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat("/usr/sbin/visudo"); err != nil {
		t.Skip("no visudo")
	}
	if out, err := exec.Command("/usr/sbin/visudo", "-cf", f).CombinedOutput(); err != nil {
		t.Fatalf("visudo: %v: %s", err, out)
	}
}

// permits says whether the rule lets args through, reading "*" as sudo
// does for arguments: any run of characters, spaces among them, matched
// against the arguments joined by spaces.
func permits(args ...string) bool {
	line := strings.Join(args, " ")
	for _, a := range allowed {
		parts := strings.Split(a, "*")
		for i := range parts {
			parts[i] = regexp.QuoteMeta(parts[i])
		}
		if regexp.MustCompile("^" + strings.Join(parts, ".*") + "$").MatchString(line) {
			return true
		}
	}
	return false
}

// The rule lets through what bowel runs, and no other subcommand, not
// even one whose name starts as an allowed one does.
func TestRuleCoversWhatBowelRuns(t *testing.T) {
	for _, args := range [][]string{
		{"-setwebproxy", "Wi-Fi", "127.0.0.1", "7899"},
		{"-setsecurewebproxy", "Wi-Fi", "127.0.0.1", "7899"},
		{"-setsocksfirewallproxy", "Thunderbolt Bridge", "127.0.0.1", "7899"},
		{"-setproxybypassdomains", "Wi-Fi", "*.local", "169.254/16"},
		{"-setproxybypassdomains", "Wi-Fi", "Empty"},
		{"-setwebproxystate", "Wi-Fi", "off"},
		{"-setsecurewebproxystate", "Wi-Fi", "off"},
		{"-setsocksfirewallproxystate", "USB 10/100/1000 LAN", "off"},
		{"-setdnsservers", "Wi-Fi", "223.5.5.5", "119.29.29.29"},
		{"-setdnsservers", "Wi-Fi", "Empty"},
	} {
		if !permits(args...) {
			t.Errorf("not let through: %v", args)
		}
	}
	for _, args := range [][]string{
		{"-setairportpower", "en0", "off"},
		{"-setnetworkserviceenabled", "Wi-Fi", "off"},
		{"-setdnsserversx", "Wi-Fi", "1.1.1.1"},
		{"-setwebproxy"},
		{"-setautoproxyurl", "Wi-Fi", "http://example.com/proxy.pac"},
		{"-setsearchdomains", "Wi-Fi", "example.com"},
		{"-getdnsservers", "Wi-Fi", "-setdnsservers", "Wi-Fi", "1.1.1.1"},
		{"-removenetworkservice", "Wi-Fi"},
	} {
		if permits(args...) {
			t.Errorf("let through: %v", args)
		}
	}
}

// fakeRun stands in for execute: a Mac that refuses the user, or not, and
// a sudo with the rule, or not.
type fakeRun struct {
	refuses bool // the Mac asks for an administrator
	rule    bool // sudo has the rule
	fails   string
	calls   [][]string
}

func (f *fakeRun) install(t *testing.T) {
	savedExec, savedReady := execute, ready
	t.Cleanup(func() { execute, ready = savedExec, savedReady; viaSudo.Store(false) })
	viaSudo.Store(false)
	ready = func() bool { return f.rule }
	execute = func(_ context.Context, name string, args ...string) (string, error) {
		f.calls = append(f.calls, append([]string{name}, args...))
		failed := errors.New("exit status 1")
		switch {
		case name == sudo && !f.rule:
			return "sudo: a password is required\n", failed
		case name != sudo && f.refuses:
			return "Command requires admin privileges.\n", failed
		case f.fails != "":
			return f.fails, failed
		}
		return "", nil
	}
}

var setDNS = []string{"-setdnsservers", "Wi-Fi", "223.5.5.5"}

func asUser() []string   { return append([]string{Bin}, setDNS...) }
func withSudo() []string { return append([]string{sudo, "-n", Bin}, setDNS...) }

// A Mac without the option: one call as the user, and sudo is never run.
func TestWriteAsUser(t *testing.T) {
	f := &fakeRun{rule: true}
	f.install(t)
	if _, err := Write(context.Background(), setDNS...); err != nil {
		t.Fatal(err)
	}
	if !slices.EqualFunc(f.calls, [][]string{asUser()}, slices.Equal) {
		t.Errorf("calls %v", f.calls)
	}
}

// Refused and no rule: ErrAdmin, and sudo is not run, so nothing can ask
// for a password.
func TestWriteRefusedWithoutRule(t *testing.T) {
	f := &fakeRun{refuses: true}
	f.install(t)
	_, err := Write(context.Background(), setDNS...)
	if !errors.Is(err, ErrAdmin) || !strings.Contains(err.Error(), "-setdnsservers") {
		t.Fatalf("err %v", err)
	}
	if !slices.EqualFunc(f.calls, [][]string{asUser()}, slices.Equal) {
		t.Errorf("calls %v", f.calls)
	}
}

// Refused with the rule: the change goes through sudo -n, and those that
// follow do not ask as the user first.
func TestWriteThroughSudo(t *testing.T) {
	f := &fakeRun{refuses: true, rule: true}
	f.install(t)
	for range 2 {
		if _, err := Write(context.Background(), setDNS...); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.EqualFunc(f.calls, [][]string{asUser(), withSudo(), withSudo()}, slices.Equal) {
		t.Errorf("calls %v", f.calls)
	}
}

// A failure of networksetup's own under sudo is that failure, not a
// refusal.
func TestWriteFailsThroughSudo(t *testing.T) {
	f := &fakeRun{refuses: true, rule: true, fails: "Wi-Fi is not a recognized network service.\n"}
	f.install(t)
	out, err := Write(context.Background(), setDNS...)
	if err == nil || errors.Is(err, ErrAdmin) || !strings.Contains(out, "not a recognized") {
		t.Fatalf("out %q err %v", out, err)
	}
}

// The rule deleted while bowel runs: sudo says no, the user is tried
// again, and with the option still on that is ErrAdmin; with it off the
// change is made as the user.
func TestWriteAfterRuleRemoved(t *testing.T) {
	f := &fakeRun{refuses: true, rule: true}
	f.install(t)
	if _, err := Write(context.Background(), setDNS...); err != nil {
		t.Fatal(err)
	}
	f.rule, f.calls = false, nil
	if _, err := Write(context.Background(), setDNS...); !errors.Is(err, ErrAdmin) {
		t.Fatalf("err %v", err)
	}
	if !slices.EqualFunc(f.calls, [][]string{withSudo(), asUser()}, slices.Equal) {
		t.Errorf("calls %v", f.calls)
	}
	f.refuses, f.calls = false, nil
	if _, err := Write(context.Background(), setDNS...); err != nil {
		t.Fatal(err)
	}
	if !slices.EqualFunc(f.calls, [][]string{asUser()}, slices.Equal) {
		t.Errorf("calls %v", f.calls)
	}
}
