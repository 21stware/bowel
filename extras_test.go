package main

import "testing"

// A link that a build's own part takes goes no further; the others do.
func TestExtraLinks(t *testing.T) {
	defer func(was []func(*App, string) bool) { extraLinks = was }(extraLinks)
	var saw []string
	extraLinks = []func(*App, string) bool{func(_ *App, raw string) bool {
		saw = append(saw, raw)
		return raw == "bowel://mine"
	}, func(*App, string) bool {
		t.Error("asked after it was taken")
		return true
	}}
	(&App{}).onOpenURL("bowel://mine")
	if len(saw) != 1 {
		t.Errorf("saw %q", saw)
	}
}
