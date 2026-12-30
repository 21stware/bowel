//go:build linux || (darwin && !ios)

package tun

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"

	"github.com/oboo/moho/internal/i18n"
)

// shellQuote makes s one word of a POSIX shell.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// script is the steps as one sh command line, stopping at the first that
// fails.
func script(steps []Step) string {
	cmds := make([]string, len(steps))
	for i, st := range steps {
		var b strings.Builder
		for j, p := range st {
			if j%2 == 0 {
				b.WriteString(p)
			} else {
				b.WriteString(shellQuote(p))
			}
		}
		cmds[i] = b.String()
	}
	return strings.Join(cmds, " && ")
}

// findSudo is sudo's path: where a system keeps its commands, else on the
// user's PATH (NixOS has it in a folder of its own). Tests replace it.
var findSudo = func() (string, error) {
	if p := tool("sudo"); filepath.IsAbs(p) {
		return p, nil
	}
	return exec.LookPath("sudo")
}

// AtTerminal runs the steps as Admin does, with sudo asking for the
// password at the terminal this process has in place of the desktop's
// prompt, which over SSH nobody sees. sudo talks to the terminal itself:
// what is typed there never comes through here.
func AtTerminal(steps ...Step) error {
	if len(steps) == 0 {
		return nil
	}
	sudo, err := findSudo()
	if err != nil {
		return errors.New(i18n.T("找不到 sudo，在终端里授权要用到它", "sudo was not found, which authorizing at a terminal goes through"))
	}
	cmd := exec.Command(sudo, "--", "/bin/sh", "-c", script(steps))
	var said bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, io.MultiWriter(os.Stderr, &said)
	// Ctrl-C at the password goes to every program at the terminal: sudo
	// ends of it, and this one stays, to clean up after it.
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	defer signal.Stop(stop)
	err = cmd.Run()
	if err == nil {
		return nil
	}
	select {
	case <-stop:
		return ErrCanceled
	default:
	}
	if err := changedErr(said.String()); err != nil {
		return err
	}
	// Why is on the screen already, in sudo's or the command's own words.
	return fmt.Errorf(i18n.T("没有授权成功，TUN 的内核没有改动（%v）", "The authorization didn't go through, and TUN's core is as it was (%v)"), err)
}
