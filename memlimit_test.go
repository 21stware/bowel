package main

import (
	"testing"
	"time"
)

func TestClearBakes(t *testing.T) {
	bakes["test-clear"] = &baked{}
	defer delete(bakes, "test-clear")
	clearBakes()
	if len(bakes) != 0 {
		t.Fatalf("clearBakes left %d entries, want 0", len(bakes))
	}
}

func TestTrayTrimCancelsOnShow(t *testing.T) {
	prev := trayTrimAfter
	trayTrimAfter = 15 * time.Millisecond
	defer func() { trayTrimAfter = prev }()

	a := &App{}
	a.winShown.Store(false)
	a.armTrayTrim()
	a.winShown.Store(true)
	a.cancelTrayTrim()
	a.mu.Lock()
	timer := a.trayTrim
	a.mu.Unlock()
	if timer != nil {
		t.Fatal("cancelTrayTrim did not clear pending timer")
	}
}
