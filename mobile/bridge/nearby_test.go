package bridge

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/oboo/moho/internal/nearby"
)

// events is a Sink that keeps what was emitted.
type events chan [2]string

func (e events) Emit(name, payload string) { e <- [2]string{name, payload} }

func (e events) wait(t *testing.T, name string) map[string]any {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		select {
		case ev := <-e:
			if ev[0] != name {
				continue
			}
			var m map[string]any
			if err := json.Unmarshal([]byte(ev[1]), &m); err != nil {
				t.Fatal(err)
			}
			return m
		case <-deadline:
			t.Fatalf("no %q", name)
		}
	}
}

// Two phones: one sends, the other merges, and the sender hears so.
func TestNearbyPhoneToPhone(t *testing.T) {
	a, b := testBridge(t), testBridge(t)
	aEv, bEv := make(events, 64), make(events, 64)
	a.sink, b.sink = aEv, bEv
	for _, x := range []*bridge{a, b} {
		t.Cleanup(func() {
			if x.near.srv != nil {
				x.near.srv.Close()
			}
		})
	}
	if _, err := a.nearbyStart(nearby.KindAndroid, "Pixel"); err != nil {
		t.Fatal(err)
	}
	info, err := b.nearbyStart(nearby.KindTV, "客厅电视")
	if err != nil {
		t.Fatal(err)
	}
	if info["name"] != "客厅电视" || info["kind"] != nearby.KindTV || info["port"].(int) == 0 {
		t.Fatalf("info = %v", info)
	}
	addr := "127.0.0.1:" + strconv.Itoa(info["port"].(int))
	if d, err := nearbyHello(t.Context(), addr); err != nil || d.Name != "客厅电视" {
		t.Fatalf("hello = %+v, %v", d, err)
	}

	if err := a.nearbySend(addr, nearby.ViaQR, "客厅电视"); err != nil {
		t.Fatal(err)
	}
	offer := bEv.wait(t, "nearbyOffer")
	if offer["via"] != nearby.ViaQR || offer["from"].(map[string]any)["name"] != "Pixel" {
		t.Fatalf("offer = %v", offer)
	}
	if err := b.nearbyAnswer("not it", "merge"); err == nil {
		t.Fatal("answered an offer that isn't there")
	}
	if err := b.nearbyAnswer(offer["id"].(string), "merge"); err != nil {
		t.Fatal(err)
	}
	if done := bEv.wait(t, "nearbyDone"); done["answer"] != "merge" || done["error"] != nil {
		t.Fatalf("done = %v", done)
	}
	if sent := aEv.wait(t, "nearbySent"); sent["answer"] != "merge" || sent["to"] != "客厅电视" || sent["error"] != nil {
		t.Fatalf("sent = %v", sent)
	}

	// Withdrawn: the receiver hears it's gone, the sender nothing.
	if err := a.nearbySend(addr, nearby.ViaList, "客厅电视"); err != nil {
		t.Fatal(err)
	}
	offer = bEv.wait(t, "nearbyOffer")
	a.nearbyCancel()
	if gone := bEv.wait(t, "nearbyGone"); gone["id"] != offer["id"] {
		t.Fatalf("gone = %v", gone)
	}
}

func TestNearbyName(t *testing.T) {
	x := testBridge(t)
	if _, err := x.nearbyStart(nearby.KindAndroid, "OnePlus 12"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { x.near.srv.Close() })
	if info, _ := x.nearbySetName("我的手机"); info["name"] != "我的手机" || info["custom"] != true {
		t.Fatalf("info = %v", info)
	}
	// Its own name again is no name of its own: it follows the device's.
	if info, _ := x.nearbySetName("OnePlus 12"); info["custom"] != false {
		t.Fatalf("info = %v", info)
	}
	// Cut to 60 bytes, never inside a character.
	if info, _ := x.nearbySetName("A" + strings.Repeat("客", 25)); info["name"] != "A"+strings.Repeat("客", 19) {
		t.Fatalf("info = %v", info)
	}
	if x.set.Get().Nearby.ID == "" {
		t.Fatal("no id")
	}
}
