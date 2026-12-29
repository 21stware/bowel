package main

// What the user set up, kept where an Apple TV does not lose it. An app
// there may write in its caches alone, and the system empties those when
// space is short and the app isn't running: the settings, the providers and
// the rule sets with them. So a copy of those files, compressed, is held in
// the system's defaults too (iosvpn.VPN.Keep), and what is gone when the app
// opens comes back from it, before the stores open. The defaults take half a
// megabyte: what doesn't fit is left out, the contents that can be
// downloaded again last to go in, and downloaded as the app opens.

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/provider"
)

const (
	// keepMost is how large the copy may be: the system warns an app at 512
	// KB of defaults and ends it at a megabyte.
	keepMost = 400 << 10
	// keepEvery is how often the files are looked at for a change.
	keepEvery = 5 * time.Second
)

// keepPatterns are the files of the data folder the copy has, those that
// matter most first. The rest is made anew (the core's config, the rule
// data), or is not worth the room (the numbers of past days, the log).
var keepPatterns = []string{
	"settings.json", ownedFile, webdavFile, filepath.Join("core", "controller.json"),
	filepath.Join("core", "providers", "index.json"), filepath.Join("core", "rulesets", "index.json"),
	filepath.Join("packs", "*"), filepath.Join("packs", "*", "*"),
	filepath.Join("core", "providers", "*"), filepath.Join("core", "rulesets", "*"),
}

// keepFiles are the paths the copy of dir has, in dir, and a word that
// changes as any of them does.
func keepFiles(dir string) (files []string, mark string) {
	seen := map[string]bool{}
	var b strings.Builder
	for _, pat := range keepPatterns {
		found, _ := filepath.Glob(filepath.Join(dir, pat)) // in order
		for _, f := range found {
			rel, err := filepath.Rel(dir, f)
			st, serr := os.Stat(f)
			if err != nil || serr != nil || !st.Mode().IsRegular() || strings.HasSuffix(f, ".tmp") || seen[rel] {
				continue
			}
			seen[rel] = true
			files = append(files, rel)
			fmt.Fprintf(&b, "%s %d %d\n", rel, st.Size(), st.ModTime().UnixNano())
		}
	}
	return files, b.String()
}

// packKept is the copy of files, paths in dir, at most limit bytes large,
// and which it left out.
func packKept(dir string, files []string, limit int) (data []byte, left []string, err error) {
	add := func(z *zip.Writer, f string, b []byte) error {
		w, err := z.Create(filepath.ToSlash(f))
		if err == nil {
			_, err = w.Write(b)
		}
		return err
	}
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	size := 22 // the end of an archive
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(dir, f))
		if err != nil {
			return nil, nil, err // changed under us: the next look has it
		}
		var one bytes.Buffer // on its own, to know what it adds
		o := zip.NewWriter(&one)
		if err := add(o, f, b); err != nil {
			return nil, nil, err
		}
		if err := o.Close(); err != nil {
			return nil, nil, err
		}
		if size+one.Len() > limit {
			left = append(left, f)
			continue
		}
		size += one.Len()
		if err := add(z, f, b); err != nil {
			return nil, nil, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, nil, err
	}
	return out.Bytes(), left, nil
}

// restoreKept writes the files of data, a copy packKept made, that are not
// in dir, and says how many.
func restoreKept(dir string, data []byte) (int, error) {
	if len(data) == 0 {
		return 0, nil
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return 0, err
	}
	n := 0
	for _, f := range z.File {
		rel := filepath.FromSlash(f.Name)
		if !filepath.IsLocal(rel) {
			return n, fmt.Errorf("kept file %q", f.Name)
		}
		to := filepath.Join(dir, rel)
		if exists(to) {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return n, err
		}
		b, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			return n, err
		}
		if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
			return n, err
		}
		if err := os.WriteFile(to, b, 0o600); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// keeper keeps the copy of dir as it is.
type keeper struct {
	dir  string
	keep func([]byte)
	mark string // of the files last kept
}

// look keeps the files if any changed since the last look. Without the
// settings there is nothing to keep, but what is kept: the system emptied
// the folder.
func (k *keeper) look() {
	files, mark := keepFiles(k.dir)
	if mark == k.mark || len(files) == 0 || files[0] != "settings.json" {
		return
	}
	data, left, err := packKept(k.dir, files, keepMost)
	if err != nil {
		log.Println("keep:", err)
		return
	}
	k.keep(data)
	k.mark = mark
	if len(left) > 0 {
		log.Printf("keep: %d files don't fit and would be downloaded again: %v", len(left), left)
	}
}

// refill downloads the subscriptions whose content is gone, as those a copy
// had no room for are after the system emptied the folder.
func (a *App) refill() {
	gone := false
	for _, p := range a.providers.List() {
		if p.Kind == provider.Subscription && p.Enabled && !exists(a.providers.Path(p.ID)) {
			gone = true
			if _, err := a.providers.Update(bg(), a.subClient(), p.ID); err != nil {
				log.Println("refill:", err)
			}
		}
	}
	if gone && a.core.Status().State != core.Stopped {
		_ = a.applyConfig()
	}
	a.emit()
}
