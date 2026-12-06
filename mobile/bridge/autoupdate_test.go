package bridge

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestUpdateDueSameContent: as on the desktop, a subscription that is due
// and says what it said is noted as updated and the config is left alone;
// one that says something else is applied (#460). The interface sets the
// interval in minutes, an older one in hours.
func TestUpdateDueSameContent(t *testing.T) {
	x := testBridge(t)
	body := "proxies:\n  - {name: 新加坡 01, type: ss, server: 192.0.2.9, port: 8388, cipher: aes-128-gcm, password: x}\n"
	sub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, body)
	}))
	defer sub.Close()
	ctx := context.Background()
	if err := x.addProvider(ctx, sub.URL+"/s"); err != nil {
		t.Fatal(err)
	}
	list := x.store.List()
	id := list[len(list)-1].ID
	interval := func() time.Duration {
		p, _ := x.store.Get(id)
		return p.Interval()
	}
	set := func(payload string) error {
		var args callArgs
		if err := json.Unmarshal([]byte(payload), &args); err != nil {
			return err
		}
		return x.setAutoUpdate(id, args.intervalMinutes())
	}
	if err := set(`{"hours":6}`); err != nil || interval() != 6*time.Hour {
		t.Fatalf("hours: %v, %v", interval(), err)
	}
	if err := set(`{"minutes":30}`); err != nil || interval() != 30*time.Minute {
		t.Fatalf("minutes: %v, %v", interval(), err)
	}
	for _, p := range x.view().Providers {
		if p.ID == id && (p.AutoUpdateMinutes != 30 || p.AutoUpdate != 1) {
			t.Fatalf("view: %d minutes, %d hours", p.AutoUpdateMinutes, p.AutoUpdate)
		}
	}

	before, _ := x.store.Get(id)
	if x.updateDue(time.Now().Add(29 * time.Minute)) {
		t.Fatal("updated before it was due")
	}
	if x.updateDue(time.Now().Add(31 * time.Minute)) {
		t.Fatal("the config was applied for the same content")
	}
	if got, _ := x.store.Get(id); !got.UpdatedAt.After(before.UpdatedAt) {
		t.Fatal("the update was not recorded, so it stays due")
	}
	body = "proxies:\n  - {name: 新加坡 02, type: ss, server: 192.0.2.9, port: 8388, cipher: aes-128-gcm, password: x}\n"
	if !x.updateDue(time.Now().Add(31 * time.Minute)) {
		t.Fatal("the config was not applied for new content")
	}
}
