package native

import "testing"

func TestSupportedOnAppleTV(t *testing.T) {
	swift := []string{"swift"}
	for _, c := range []struct {
		goos string
		os   []string
		want bool
	}{
		{"ios", []string{"ios"}, true},
		{"tvos", []string{"ios"}, false}, // an iPhone's alone
		{"tvos", []string{"ios", "tvos"}, true},
		{"tvos", nil, false},
	} {
		if got := supportedOn(c.goos, swift, c.os, true); got != c.want {
			t.Errorf("Swift for %v on %s: %v, want %v", c.os, c.goos, got, c.want)
		}
	}
	if supportedOn("tvos", []string{"kotlin", "rust", "zig"}, nil, true) {
		t.Error("an Apple TV runs a module without Swift")
	}
}
