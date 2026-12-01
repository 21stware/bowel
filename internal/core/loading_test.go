package core

import (
	"testing"
	"time"
)

// A reload that is never answered stops counting as loading after its settle
// deadline, so a stuck flag cannot hide TUN and connection checks for the
// rest of the run; before the deadline it is still loading.
func TestLoadingSettlesAfterTimeout(t *testing.T) {
	m := &Manager{}
	m.loading = true
	m.loadingUntil = time.Now().Add(time.Hour)
	if !m.Loading() {
		t.Fatal("loading forgotten before its deadline")
	}
	m.loadingUntil = time.Now().Add(-time.Second)
	if m.Loading() {
		t.Fatal("loading never settles once the deadline passed")
	}
	m.loading = true
	m.loadingUntil = time.Time{} // no deadline given: stays until answered
	if !m.Loading() {
		t.Fatal("loading without a deadline was cleared")
	}
}
