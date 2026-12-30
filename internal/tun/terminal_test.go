//go:build linux || (darwin && !ios)

package tun

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeSudo is a sudo that runs what it is given as the user, or does what
// sh says instead. It never is the system's.
func fakeSudo(t *testing.T, sh string) {
	t.Helper()
	saved := findSudo
	t.Cleanup(func() { findSudo = saved })
	path := filepath.Join(t.TempDir(), "sudo")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+sh+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	findSudo = func() (string, error) { return path, nil }
}

// TestAtTerminal: the steps run in one command under sudo, in their order
// and with their arguments whole, and stop at the first that fails.
func TestAtTerminal(t *testing.T) {
	fakeSudo(t, `[ "$1" = -- ] || exit 9; shift; exec "$@"`)
	out := filepath.Join(t.TempDir(), "it's $HOME")
	if err := AtTerminal(Step{"printf %s ", "a b", " > ", out}, Step{"printf %s ", "'c'", " >> ", out}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(out); string(b) != "a b'c'" {
		t.Errorf("the steps wrote %q", b)
	}
	if err := AtTerminal(Step{"false"}, Step{"rm -f ", out}); err == nil {
		t.Error("a step failed and nothing was said")
	}
	if _, err := os.Stat(out); err != nil {
		t.Error("the step after the failed one ran")
	}
	if err := AtTerminal(); err != nil {
		t.Errorf("no steps: %v", err)
	}
}

// TestAtTerminalFails: a refusal, a core that changed meanwhile and a
// system without sudo each have their own words.
func TestAtTerminalFails(t *testing.T) {
	fakeSudo(t, `echo "Sorry, try again." >&2; exit 1`)
	if err := AtTerminal(Step{"true"}); err == nil || !strings.Contains(err.Error(), "exit status 1") {
		t.Errorf("a wrong password: %v", err)
	}
	fakeSudo(t, "echo "+changedMark+" >&2; exit 1")
	if err := AtTerminal(Step{"true"}); err == nil || err.Error() != changedText() {
		t.Errorf("a core that changed: %v", err)
	}
	fakeSudo(t, `kill -INT $PPID; sleep 1; exit 1`) // Ctrl-C reaches both
	if err := AtTerminal(Step{"true"}); !errors.Is(err, ErrCanceled) {
		t.Errorf("Ctrl-C: %v", err)
	}
	findSudo = func() (string, error) { return "", os.ErrNotExist }
	if err := AtTerminal(Step{"true"}); err == nil || !strings.Contains(err.Error(), "sudo") {
		t.Errorf("no sudo: %v", err)
	}
}
