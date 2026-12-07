package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestAutoUpdateSameContent: a subscription that is due and says what it
// said is noted as updated without the core loading its config again,
// which would test every node anew and close the connections through them
// (#460); one that says something else is loaded.
func TestAutoUpdateSameContent(t *testing.T) {
	a, _ := routingApp(t, nil)
	body := "proxies:\n  - {name: \"SG-One-01\", type: direct}\n"
	sub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(sub.Close)
	pv, err := a.addProvider(context.Background(), sub.URL+"/s")
	if err != nil {
		t.Fatal(err)
	}
	if err := a.setAutoUpdate(pv.ID, 30); err != nil {
		t.Fatal(err)
	}
	applied := func() (n int) {
		for _, l := range a.mon.Logs(0) {
			if strings.HasPrefix(l.Text, "bowel: config applied") {
				n++
			}
		}
		return n
	}
	was := applied()
	if was == 0 {
		t.Fatal("no applied config was noted: the test can't tell a reload")
	}
	before, _ := a.providers.Get(pv.ID)
	if a.autoUpdateProviders(time.Now().Add(29 * time.Minute)) {
		t.Fatal("updated before it was due")
	}
	if got, _ := a.providers.Get(pv.ID); !got.UpdatedAt.Equal(before.UpdatedAt) {
		t.Fatal("downloaded before it was due")
	}
	if a.autoUpdateProviders(time.Now().Add(31 * time.Minute)) {
		t.Fatal("the same content was given to the core again")
	}
	if got := applied(); got != was {
		t.Fatalf("the config was applied %d times for the same content", got-was)
	}
	if got, _ := a.providers.Get(pv.ID); !got.UpdatedAt.After(before.UpdatedAt) {
		t.Fatal("the update was not recorded, so it stays due")
	}
	if ids := a.providers.Due(time.Now().Add(29 * time.Minute)); len(ids) != 0 {
		t.Fatalf("due again at once: %v", ids)
	}

	body = "proxies:\n  - {name: \"SG-Two-02\", type: direct}\n"
	if !a.autoUpdateProviders(time.Now().Add(31 * time.Minute)) {
		t.Fatal("new content was not given to the core")
	}
	if got := applied(); got != was+1 {
		t.Fatalf("the config was applied %d times for new content", got-was)
	}
	if !coreHas(a, "SG-Two-02") || coreHas(a, "SG-One-01") {
		t.Fatal("the core does not have the new content's node")
	}
}

// TestProvAutoOptions: the menu offers half an hour and an hour beside the
// longer ones, says minutes as minutes, and lists an interval that is none
// of its own (set on a phone, or by an older build) so it can be shown.
func TestProvAutoOptions(t *testing.T) {
	needsPorted(t, "ui_providers.go")
	mins, words := provAutoOptions(ProviderView{AutoUpdateMinutes: 30})
	if len(mins) != len(provAutoMinutes) || len(words) != len(mins) || mins[1] != 30 || mins[2] != 60 {
		t.Fatalf("options: %v %v", mins, words)
	}
	if provAutoWord(30) == provAutoWord(60) || provAutoWord(60) != provAutoWord(1*60) || provAutoWord(0) == provAutoWord(30) {
		t.Fatalf("words: %v", words)
	}
	if !strings.Contains(provAutoWord(90), "90") || !strings.Contains(provAutoWord(360), "6") {
		t.Fatalf("90 minutes is %q, 6 hours %q", provAutoWord(90), provAutoWord(360))
	}
	if mins, _ := provAutoOptions(ProviderView{AutoUpdateMinutes: 168 * 60}); len(mins) != len(provAutoMinutes)+1 || mins[len(mins)-1] != 168*60 {
		t.Fatalf("a week: %v", mins)
	}
}
