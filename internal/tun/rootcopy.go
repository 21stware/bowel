//go:build (darwin && !ios) || linux

package tun

import "strings"

// rootScript is what rootCopy runs, as sh -c with the staged copy, dst
// and the copy's SHA-256 as $1, $2 and $3. Until the prompt is answered
// the staged copy is the user's, in a directory of the user's, so anything
// running as the user can rewrite it or put another file in its place
// (#685): root works on a copy of its own instead, in a directory it makes
// beside dst (a rename into place keeps the rights) and checks is its own
// and closed to others before going in, and installs it only if it is
// still the bytes the app wrote. Everything after cd names the copy
// relative to that directory, which the user can rename but not enter.
const rootScript = `set -e; umask 077; ` +
	`d=$(mktemp -d "${2%/*}/.mihomo-root.XXXXXX"); cd "$d"; ` +
	`test -n "$(find . -maxdepth 0 -user "$(id -u)" -perm 700)"; ` +
	`trap "cd .. && rm -rf \"${d##*/}\"" EXIT; ` +
	`cp "$1" f; test "$(SHA < f)" = "$3  -"; { RIGHTS; } || exit; mv -f f "$2"; rm -f "$1"`

// rootCopy is the step that makes the staged copy tmp, whose SHA-256 is
// sum, the core at dst. sha prints the SHA-256 of its input as
// sha256sum does; rights is what gives the copy, named f, its owner and
// rights.
func rootCopy(tmp, sum, dst, sha, rights string) Step {
	r := strings.NewReplacer("SHA", sha, "RIGHTS", rights)
	return Step{"/bin/sh -c '" + r.Replace(rootScript) + "' sh ", tmp, " ", dst, " ", sum}
}
