package main

import (
	"bytes"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/skinpack"
)

// TestSkinRenderApp: --surface app draws the main window wearing the pack
// from its folder, in the language asked for, and leaves the packs, the
// language and the frozen moment as they were.
func TestSkinRenderApp(t *testing.T) {
	dir := t.TempDir()
	if err := skinCLI([]string{"new", "frost", "--from", "christmas", "--dir", dir}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	pack := filepath.Join(dir, "frost")
	lang := i18n.Lang()
	for _, surface := range []string{"app", "app-map"} {
		dest := filepath.Join(dir, surface+".png")
		var out bytes.Buffer
		err := skinCLI([]string{"render", pack, "--surface", surface, "--appearance", "dark", "--size", "1060x760",
			"--scale", "1", "--lang", "en", "--time", "2", "--phase", "3", "-o", dest}, &out)
		if err != nil {
			t.Fatalf("%s: %v\n%s", surface, err, out.String())
		}
		f, err := os.Open(dest)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		if b := img.Bounds(); b.Dx() != 1060 || b.Dy() != 760 {
			t.Errorf("%s: %v, want 1060x760", surface, b)
		}
		// The dark Christmas paper, not a blank image.
		if r, g, b, _ := img.At(200, 370).RGBA(); r>>8 > 80 || g>>8 > 80 || b>>8 > 80 {
			t.Errorf("%s: not on the pack's dark paper under 主控's modes: %d %d %d", surface, r>>8, g>>8, b>>8)
		}
	}
	if skinpack.Get("frost") != nil || skinByID("frost").id == "frost" {
		t.Error("the rendered pack stays registered")
	}
	if i18n.Lang() != lang || skinFrozen != nil {
		t.Errorf("render left language %q (was %q), frozen %v", i18n.Lang(), lang, skinFrozen)
	}
	err := skinCLI([]string{"render", pack, "--surface", "app", "--lang", "fr", "-o", filepath.Join(dir, "x.png")}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "--lang") {
		t.Errorf("an unknown language: %v", err)
	}
}

// TestSkinKey: the key of a pack's previews follows its files and the
// engine's version.
func TestSkinKey(t *testing.T) {
	dir := t.TempDir()
	if err := skinCLI([]string{"new", "frost", "--dir", dir}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	pack := filepath.Join(dir, "frost")
	key := func() string {
		var out bytes.Buffer
		if err := skinCLI([]string{"key", pack}, &out); err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(out.String())
	}
	a := key()
	if !regexp.MustCompile(`^[0-9a-f]{64}-e[0-9]+$`).MatchString(a) {
		t.Fatalf("key %q", a)
	}
	if key() != a {
		t.Error("the key changes with nothing changed")
	}
	data, err := os.ReadFile(filepath.Join(pack, "skin.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pack, "skin.json"), append(data, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	if key() == a {
		t.Error("the key stays when skin.json changes")
	}
}

// TestSkinRenderAppSameBytes: a cover pins every time it shows, so
// rendering the same pack twice, a second apart, gives the same PNG.
func TestSkinRenderAppSameBytes(t *testing.T) {
	dir := t.TempDir()
	for _, surface := range []string{"app", "app-map"} {
		var got [2][]byte
		for i := range got {
			if i > 0 {
				time.Sleep(1100 * time.Millisecond) // the clock's seconds show in the list
			}
			dest := filepath.Join(dir, fmt.Sprintf("%s-%d.png", surface, i))
			if err := skinCLI([]string{"render", "skins/christmas", "--surface", surface, "-o", dest}, &bytes.Buffer{}); err != nil {
				t.Fatalf("%s: %v", surface, err)
			}
			b, err := os.ReadFile(dest)
			if err != nil {
				t.Fatal(err)
			}
			got[i] = b
		}
		if !bytes.Equal(got[0], got[1]) {
			t.Errorf("%s: two renders of christmas differ", surface)
		}
	}
}
