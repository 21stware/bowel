package skingallery

import (
	"strconv"
	"strings"
)

// Compare compares versions such as 1.2.3 and 1.3.0-beta.1 as semantic
// versioning does: numbers numerically, a pre-release before its release.
// A leading "v" is ignored. It returns -1, 0 or 1.
func Compare(a, b string) int {
	a, b = strings.TrimPrefix(a, "v"), strings.TrimPrefix(b, "v")
	a, _, _ = strings.Cut(a, "+")
	b, _, _ = strings.Cut(b, "+")
	ac, apre, _ := strings.Cut(a, "-")
	bc, bpre, _ := strings.Cut(b, "-")
	if c := compareDots(ac, bc, true); c != 0 {
		return c
	}
	switch {
	case apre == bpre:
		return 0
	case apre == "":
		return 1
	case bpre == "":
		return -1
	}
	return compareDots(apre, bpre, false)
}

func compareDots(a, b string, pad bool) int {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < max(len(as), len(bs)); i++ {
		if i >= len(as) || i >= len(bs) {
			if pad { // 1.2 is 1.2.0
				x, y := "0", "0"
				if i < len(as) {
					x = as[i]
				}
				if i < len(bs) {
					y = bs[i]
				}
				if c := comparePart(x, y); c != 0 {
					return c
				}
				continue
			}
			if len(as) < len(bs) {
				return -1
			}
			return 1
		}
		if c := comparePart(as[i], bs[i]); c != 0 {
			return c
		}
	}
	return 0
}

func comparePart(x, y string) int {
	xn, xerr := strconv.Atoi(x)
	yn, yerr := strconv.Atoi(y)
	switch {
	case xerr == nil && yerr == nil:
		return cmp(xn, yn)
	case xerr == nil:
		return -1 // numbers before words
	case yerr == nil:
		return 1
	}
	return strings.Compare(x, y)
}

func cmp(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
