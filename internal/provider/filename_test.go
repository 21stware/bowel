package provider

import (
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// TestFilenameOf reads a subscription's name from the ways panels send it,
// none of which may come out garbled (#384).
func TestFilenameOf(t *testing.T) {
	gbk, _ := simplifiedchinese.GBK.NewEncoder().String("星空机场")
	for _, c := range []struct{ cd, want string }{
		{`attachment; filename*=UTF-8''%E6%98%9F%E7%A9%BA%E6%9C%BA%E5%9C%BA`, "星空机场"},
		// The plain filename first, filename* after: filename* still wins.
		{`attachment; filename=xingkong.yaml; filename*=UTF-8''%E6%98%9F%E7%A9%BA`, "星空"},
		{`attachment; filename="%E6%98%9F%E7%A9%BA"`, "星空"},
		{`attachment; filename="=?UTF-8?B?5pif56m65py65Zy6?="`, "星空机场"},
		{`attachment; filename=星空 机场`, "星空 机场"},
		{`attachment; filename="` + gbk + `"`, "星空机场"},
		{`attachment; filename="Example"`, "Example"},
		{`attachment; filename="100% fast"`, "100% fast"},
		{`attachment`, ""},
		{``, ""},
	} {
		if got := filenameOf(c.cd); got != c.want {
			t.Errorf("filenameOf(%q) = %q, want %q", c.cd, got, c.want)
		}
	}
}
