package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestPhoneHeroTimeoutWord: an exit whose test failed says 超时 on the
// phone's controls, in every skin, never a red "0 ms" (ux050 P1-3).
func TestPhoneHeroTimeoutWord(t *testing.T) {
	u := fixtureUI()
	u.editSnap(func(s *Snapshot) {
		for i := range s.Nodes {
			s.Nodes[i].Tested = true
			s.Nodes[i].Delay = 0
		}
	})
	tt := ui.NewTester(u.view, phoneW, phoneH)
	tt.Advance(time.Second)
	shot(t, tt, "phone-hero-timeout")
	if tt.HasText("0 ms") {
		t.Fatalf("phone hero rendered a zero delay: %q", tt.Texts())
	}
	if !tt.HasText("超时") {
		t.Fatalf("phone hero has no timeout label: %q", tt.Texts())
	}
}
