package bridge

// The skin gallery on the phone (docs/skin-format.md, "The gallery"): the
// same signed index and zips as the desktop, through internal/skingallery.
// The bridge fetches, verifies, unpacks and deletes; the Flutter side's
// SkinRegistry draws (install(dir) after skins.install, remove(id) after
// skins.remove). These calls work before the core starts, as the gallery
// has nothing to do with it.
//
//	skins.index     {dir, appVersion, builtin}       → {packs: [galleryPack]}, each with cover{light, dark}
//	skins.installed {dir}                            → [installedPack]
//	skins.install   {dir, appVersion, builtin, id}   → {id, version, dir}
//	skins.remove    {dir, builtin, id}               → null
//
// dir is the folder packs are unpacked into, <app support>/skins, the one
// SkinRegistry.loadInstalled reads. builtin maps each bundled pack's id to
// its version, so that the gallery offers newer versions of them.

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/oboo/moho/internal/skingallery"
	"github.com/oboo/moho/skins"
)

type skinArgs struct {
	Dir        string            `json:"dir"`
	AppVersion string            `json:"appVersion"`
	Builtin    map[string]string `json:"builtin"`
	ID         string            `json:"id"`
	// IndexURL and Key point a development build at another gallery; a
	// release build ignores them (skinIndexOverride).
	IndexURL string `json:"indexUrl"`
	Key      string `json:"key"`
}

// skinIndexOverride lets the calls name another gallery and key. Tests
// turn it on; the app never does.
var skinIndexOverride = false

// galleryPack is an index entry as the gallery screen shows it.
type galleryPack struct {
	skingallery.Entry
	PreviewURLs map[string]string `json:"previewUrls"` // absolute
	// Cover is the card's image by appearance, {light, dark}: the app
	// wearing the pack (Entry.Cover). Missing when the pack has none.
	Cover map[string]string `json:"cover"`
	// State is what the screen offers: "install", "update" (installed, or
	// built in, and the index has newer), "installed", "builtin", or
	// "tooNew" (minApp is newer than the app).
	State     string `json:"state"`
	Installed string `json:"installed,omitempty"` // the version on the phone
}

type installedPack struct {
	ID      string            `json:"id"`
	Version string            `json:"version"`
	Names   map[string]string `json:"names"`
	Accent  string            `json:"accent"`
	Dir     string            `json:"dir"`
	Builtin bool              `json:"builtin"` // an update of a bundled pack
}

var (
	skinMu    sync.Mutex
	skinCache struct {
		key string
		at  time.Time
		idx *skingallery.Index
	}
)

func skinStore(a skinArgs) (*skingallery.Store, error) {
	if a.Dir == "" || !filepath.IsAbs(a.Dir) {
		return nil, fmt.Errorf("skins: dir must be an absolute path")
	}
	schema, err := skingallery.CompileSchema(skins.Schema)
	if err != nil {
		return nil, err
	}
	ids := slices.Sorted(maps.Keys(a.Builtin))
	s := &skingallery.Store{
		Dir: a.Dir, AppVersion: a.AppVersion, Builtin: ids, Schema: schema,
		BuiltinVersion: func(id string) string { return a.Builtin[id] },
	}
	if skinIndexOverride {
		s.IndexURL = a.IndexURL
		if k, err := skingallery.ParseKey(a.Key); err == nil && len(k) == 32 {
			s.PublicKey = k
		}
	}
	return s, nil
}

// skinIndex fetches the signed index, again at most once a minute.
func skinIndex(ctx context.Context, s *skingallery.Store, fresh bool) (*skingallery.Index, error) {
	key := s.IndexURL + "|" + string(s.PublicKey)
	skinMu.Lock()
	if !fresh && skinCache.idx != nil && skinCache.key == key && time.Since(skinCache.at) < time.Minute {
		idx := skinCache.idx
		skinMu.Unlock()
		return idx, nil
	}
	skinMu.Unlock()
	idx, err := s.Fetch(ctx)
	if err != nil {
		return nil, err
	}
	skinMu.Lock()
	skinCache.key, skinCache.at, skinCache.idx = key, time.Now(), idx
	skinMu.Unlock()
	return idx, nil
}

// skinCall answers a skins.* method; ok is false for any other.
func skinCall(method, payload string) (result string, ok bool, err error) {
	switch method {
	case "skins.index", "skins.installed", "skins.install", "skins.remove":
	default:
		return "", false, nil
	}
	var a skinArgs
	if err := json.Unmarshal([]byte(payload), &a); err != nil {
		return "", true, err
	}
	s, err := skinStore(a)
	if err != nil {
		return "", true, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	switch method {
	case "skins.index":
		idx, err := skinIndex(ctx, s, true)
		if err != nil {
			return "", true, err
		}
		r, err := encode(map[string]any{"packs": galleryPacks(s, idx)})
		return r, true, err
	case "skins.installed":
		r, err := encode(installedPacks(s))
		return r, true, err
	case "skins.install":
		// The entry comes from the signed index, never from the caller.
		idx, err := skinIndex(ctx, s, false)
		if err != nil {
			return "", true, err
		}
		i := slices.IndexFunc(idx.Packs, func(e skingallery.Entry) bool { return e.ID == a.ID })
		if i < 0 {
			return "", true, fmt.Errorf("skins: %q is not in the gallery", a.ID)
		}
		e := idx.Packs[i]
		if err := s.Install(ctx, e); err != nil {
			return "", true, err
		}
		r, err := encode(map[string]string{"id": e.ID, "version": e.Version, "dir": filepath.Join(s.Dir, e.ID)})
		return r, true, err
	default: // skins.remove
		return "null", true, s.Remove(a.ID)
	}
}

func galleryPacks(s *skingallery.Store, idx *skingallery.Index) []galleryPack {
	have := map[string]string{}
	for _, p := range s.Installed() {
		have[p.ID] = p.Version
	}
	out := make([]galleryPack, 0, len(idx.Packs))
	for _, e := range idx.Packs {
		g := galleryPack{Entry: e, PreviewURLs: map[string]string{}, Installed: have[e.ID]}
		for name := range e.Previews {
			if u := s.Preview(e, name); u != "" {
				g.PreviewURLs[name] = u
			}
		}
		g.Cover = map[string]string{}
		for look, dark := range map[string]bool{"light": false, "dark": true} {
			if u := g.PreviewURLs[e.Cover(dark)]; u != "" {
				g.Cover[look] = u
			}
		}
		newer := g.Installed != "" && skingallery.Compare(e.Version, g.Installed) > 0
		switch {
		case s.Installable(e) != nil && (g.Installed == "" || newer) && !(s.IsBuiltin(e.ID) && !s.BuiltinUpdate(e)):
			g.State = "tooNew"
		case newer || (g.Installed == "" && s.BuiltinUpdate(e)):
			g.State = "update"
		case g.Installed != "":
			g.State = "installed"
		case s.IsBuiltin(e.ID):
			g.State = "builtin"
		default:
			g.State = "install"
		}
		out = append(out, g)
	}
	return out
}

func installedPacks(s *skingallery.Store) []installedPack {
	out := []installedPack{}
	for _, p := range s.Installed() {
		out = append(out, installedPack{ID: p.ID, Version: p.Version, Names: p.Names, Accent: p.Accent, Dir: p.Dir, Builtin: s.IsBuiltin(p.ID)})
	}
	return out
}
