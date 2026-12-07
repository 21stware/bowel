package main

// Helpers the UI tests share.

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// shot saves the tester's frame when MOHO_SHOTS names a directory.
func shot(t *testing.T, tt *ui.Tester, name string) {
	dir := os.Getenv("MOHO_SHOTS")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

func hasTextPart(tt *ui.Tester, s string) bool {
	for _, t := range tt.Texts() {
		if strings.Contains(t, s) {
			return true
		}
	}
	return false
}

// chooseMore opens 更多 at the end of the open group's title and chooses
// the item at path in its menu.
func chooseMore(tt *ui.Tester, path ...string) error {
	if err := tt.Click("更多"); err != nil {
		return err
	}
	tt.Frame()
	return tt.ChooseMenuItem(path...)
}
