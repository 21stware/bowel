//go:build (darwin && !ios) || linux

package tun

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// rootOnly is what in an installation's step only root may do.
var rootOnly = regexp.MustCompile(`\S*chown root:\w+|\S*setcap \S+`)

// runAsUser runs st as this user, the way the prompt runs it as root, with
// what only root may do replaced by as.
func runAsUser(st Step, as string) error {
	var b strings.Builder
	for i, p := range st {
		if i%2 == 0 {
			b.WriteString(p)
		} else {
			b.WriteString("'" + strings.ReplaceAll(p, "'", `'\''`) + "'")
		}
	}
	return exec.Command("/bin/sh", "-c", rootOnly.ReplaceAllString(b.String(), as)).Run()
}

// TestInstallStepChecksCopy: what a process of the user's writes to the
// staged copy while the prompt is open does not become the core (#685),
// and nothing is installed when giving the copy to root fails.
func TestInstallStepChecksCopy(t *testing.T) {
	noRule(t)
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "new"), filepath.Join(dir, "a b", "mihomo")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("new"), 0o755); err != nil {
		t.Fatal(err)
	}
	if checkDir(filepath.Dir(dst)) != nil {
		t.Skip("the test's directory is mounted nosuid")
	}
	left := func() []string {
		m, _ := filepath.Glob(filepath.Join(filepath.Dir(dst), ".mihomo-*"))
		return m
	}
	refused := func(name string, st Step, as string) {
		t.Helper()
		if err := runAsUser(st, as); err == nil {
			t.Errorf("%s: installed without an error", name)
		}
		if b, err := os.ReadFile(dst); err == nil {
			t.Fatalf("%s: dst = %q", name, b)
		}
		_ = os.Remove(st[1]) // as Install does on an error
		if l := left(); len(l) != 0 {
			t.Errorf("%s: left %v", name, l)
		}
	}

	st, err := InstallStep(src, dst)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(st[1], []byte("evil"), 0o755); err != nil {
		t.Fatal(err)
	}
	refused("a rewritten copy", st, "true")

	st, err = InstallStep(src, dst)
	if err != nil {
		t.Fatal(err)
	}
	refused("a failed chown", st, "false")

	st, err = InstallStep(src, dst)
	if err != nil {
		t.Fatal(err)
	}
	if err := runAsUser(st, "true"); err != nil {
		t.Fatalf("an untouched copy: %v", err)
	}
	if b, _ := os.ReadFile(dst); string(b) != "new" {
		t.Errorf("dst = %q", b)
	}
	if l := left(); len(l) != 0 {
		t.Errorf("left after an installation: %v", l)
	}
}
