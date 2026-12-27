package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/configmerge"
	"github.com/oboo/moho/internal/nearby"
)

// TestTVNearbyAsk: an offer another Bowel sends to a TV is answered with
// the remote: a stray OK takes nothing, Back declines, and the arrows reach
// both ways to take it.
func TestTVNearbyAsk(t *testing.T) {
	asTV(t)
	for _, c := range []struct {
		name  string
		press func(tt *ui.Tester)
		want  nearby.Answer
	}{
		{"back", func(tt *ui.Tester) { tt.Key(0, ui.KeyEscape) }, nearby.Reject},
		{"decline", func(tt *ui.Tester) { remoteTo(t, tt, "拒绝"); tt.Key(0, ui.KeyEnter) }, nearby.Reject},
		{"merge", func(tt *ui.Tester) { remoteTo(t, tt, "接收"); tt.Key(0, ui.KeyEnter) }, nearby.Merge},
	} {
		t.Run(c.name, func(t *testing.T) {
			u, tt := remoteFixture(t, "home", nil)
			defer tt.Close()
			reply := make(chan nearby.Answer, 1)
			u.near.ask.Set(&nearbyAsk{
				via: nearby.ViaQR, mode: configmerge.Compatible, reply: reply,
				from: nearby.Device{Name: "oboo 的 iPhone", Kind: nearby.KindIOS, Addr: "192.168.1.31"},
				sum:  nearby.Summary{Providers: []string{"服务商 A", "服务商 B"}, New: 1, Rules: 79, RuleSets: 12},
			})
			remoteRun(tt, time.Second)
			t.Logf("opened on %q", tvFocused(tt))
			shot(t, tt, "tv-nearby-ask")
			c.press(tt)
			remoteRun(tt, 500*time.Millisecond)
			select {
			case got := <-reply:
				if got != c.want {
					t.Errorf("answered %q, want %q", got, c.want)
				}
			case <-time.After(time.Second):
				t.Errorf("no answer, on %q: %q", tvFocused(tt), tt.Texts())
			}
		})
	}
}
