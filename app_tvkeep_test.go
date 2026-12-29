package main

import (
	"bytes"
	"crypto/rand"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// keepFolder is a data folder with the files m, by their paths.
func keepFolder(t *testing.T, m map[string][]byte) string {
	t.Helper()
	dir := t.TempDir()
	for f, b := range m {
		p := filepath.Join(dir, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

var keptFixture = map[string][]byte{
	"settings.json":             []byte(`{"port":7890}`),
	"webdav.json":               []byte(`{}`),
	"stats.json":                []byte(`{"days":[]}`),
	"core/config.yaml":          []byte("mode: rule\n"),
	"core/GeoSite.dat":          []byte("geo"),
	"core/providers/index.json": []byte(`[{"id":"aa"}]`),
	"core/providers/aa.txt":     []byte("proxies: []\n"),
	"core/rulesets/index.json":  []byte(`[]`),
	"packs/p1/pack.yaml":        []byte("name: p1\n"),
}

// What the system empties comes back as it was, what is there stays, and
// what is made anew is not carried along.
func TestKeptComesBack(t *testing.T) {
	dir := keepFolder(t, keptFixture)
	var kept []byte
	k := &keeper{dir: dir, keep: func(b []byte) { kept = b }}
	k.look()
	if len(kept) == 0 {
		t.Fatal("nothing kept")
	}

	empty := t.TempDir()
	n, err := restoreKept(empty, kept)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"settings.json", "webdav.json", "core/providers/index.json", "core/rulesets/index.json", "packs/p1/pack.yaml", "core/providers/aa.txt"}
	if n != len(want) {
		t.Errorf("%d files back, want %d", n, len(want))
	}
	for _, f := range want {
		if b, err := os.ReadFile(filepath.Join(empty, filepath.FromSlash(f))); err != nil || !bytes.Equal(b, keptFixture[f]) {
			t.Errorf("%s came back as %q, %v", f, b, err)
		}
	}
	for _, f := range []string{"stats.json", "core/config.yaml", "core/GeoSite.dat"} {
		if exists(filepath.Join(empty, filepath.FromSlash(f))) {
			t.Errorf("%s was kept", f)
		}
	}

	// A file that is there is newer than the copy.
	have := keepFolder(t, map[string][]byte{"settings.json": []byte("mine")})
	if n, err := restoreKept(have, kept); err != nil || n != len(want)-1 {
		t.Errorf("restored %d, %v", n, err)
	}
	if b, _ := os.ReadFile(filepath.Join(have, "settings.json")); string(b) != "mine" {
		t.Errorf("settings.json was written over: %q", b)
	}
	if n, err := restoreKept(t.TempDir(), nil); n != 0 || err != nil {
		t.Errorf("nothing kept: %d, %v", n, err)
	}
}

// The files are kept again when one changes, and only then; an emptied
// folder never takes the copy's place.
func TestKeeperKeepsChanges(t *testing.T) {
	dir := keepFolder(t, keptFixture)
	times := 0
	k := &keeper{dir: dir, keep: func([]byte) { times++ }}
	k.look()
	k.look()
	if times != 1 {
		t.Fatalf("kept %d times with no change, want 1", times)
	}
	p := filepath.Join(dir, "core", "providers", "bb.txt")
	if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	k.look()
	if times != 2 {
		t.Fatalf("a new provider was not kept: %d", times)
	}
	if err := os.Chtimes(p, time.Now(), time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	k.look()
	if times != 3 {
		t.Fatalf("a changed one was not kept: %d", times)
	}
	for _, f := range []string{"settings.json", "core"} {
		if err := os.RemoveAll(filepath.Join(dir, f)); err != nil {
			t.Fatal(err)
		}
	}
	k.look()
	if times != 3 {
		t.Error("an emptied folder was kept over the copy")
	}
}

// More than the system's defaults take: the settings and the lists stay in,
// and of the contents, those there is room for.
func TestKeptHasALimit(t *testing.T) {
	big := make([]byte, 60<<10) // random: it does not get smaller
	_, _ = rand.Read(big)
	dir := keepFolder(t, map[string][]byte{
		"settings.json":             []byte(`{}`),
		"core/providers/index.json": []byte(`[]`),
		"core/providers/aa.txt":     big,
		"core/providers/bb.txt":     []byte("small"),
	})
	files, _ := keepFiles(dir)
	data, left, err := packKept(dir, files, 40<<10)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) > 40<<10 {
		t.Errorf("%d bytes, over the limit", len(data))
	}
	if !slices.Equal(left, []string{filepath.Join("core", "providers", "aa.txt")}) {
		t.Errorf("left out %v", left)
	}
	if n, err := restoreKept(t.TempDir(), data); n != 3 || err != nil {
		t.Errorf("restored %d, %v", n, err)
	}
}
