package settings

import (
	"encoding/json"
	"testing"
)

// TestToggleShortcutDefault: ⌘⇧B on the Mac until changed; one taken away
// is saved as none and read back as none, not as the default again.
func TestToggleShortcutDefault(t *testing.T) {
	if got := DefaultToggleShortcut("darwin"); got != "Shift+Super+B" {
		t.Errorf("darwin: %q", got)
	}
	if got := DefaultToggleShortcut("windows"); got != "" {
		t.Errorf("windows: %q", got)
	}
	s := Defaults.Clone()
	s.ToggleShortcut = ""
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	back, err := Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	if back.ToggleShortcut != "" {
		t.Errorf("taken away, read back as %q", back.ToggleShortcut)
	}
	old, err := Decode([]byte(`{"mode":"rule"}`)) // saved before the key was written
	if err != nil {
		t.Fatal(err)
	}
	if old.ToggleShortcut != Defaults.ToggleShortcut {
		t.Errorf("an older file: %q", old.ToggleShortcut)
	}
}
