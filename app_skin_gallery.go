package main

// The skin gallery's side of the app (internal/skingallery): where the
// installed packs live, the key and index it trusts, and the skin engine
// it hands packs to. ui_skin_gallery.go draws it.

import (
	_ "embed"
	"os"
	"path/filepath"
	"sync"

	"github.com/egoist/mygo"

	"github.com/oboo/moho/internal/settings"
	"github.com/oboo/moho/internal/skingallery"
)

//go:embed skins/schema.json
var skinSchemaJSON []byte

// skinEngine is the engine the gallery hands packs to, and skinCheck its
// own check. internal/skinpack provides both (skinpack.Register,
// Unregister, Check); until it is in this tree, packRegistry stands in:
// packs install, list, update and remove, and draw once the engine is
// here.
//
// TODO(skin-engine-go): skinEngine = skinpackRegistry{} and
// skinCheck = skinpack.Check once internal/skinpack lands.
var (
	skinEngine skingallery.Registry = &packRegistry{}
	skinCheck  skingallery.Checker
)

// packRegistry remembers what was registered, so that the interface can
// tell an installed pack the engine has from one it doesn't.
type packRegistry struct {
	mu   sync.Mutex
	dirs map[string]string
}

func (r *packRegistry) Register(dir string) error {
	if _, err := os.Stat(filepath.Join(dir, "skin.json")); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.dirs == nil {
		r.dirs = map[string]string{}
	}
	r.dirs[filepath.Base(dir)] = dir
	return nil
}

func (r *packRegistry) Unregister(id string) {
	r.mu.Lock()
	delete(r.dirs, id)
	r.mu.Unlock()
}

var (
	skinStoreOnce sync.Once
	skinStoreP    *skingallery.Store
)

// skinStoreFor is the app's store of packs, made the first time it is
// wanted; nil with no app (a test's UI sets skinStoreP itself).
func skinStoreFor(a *App) *skingallery.Store {
	if skinStoreP != nil || a == nil {
		return skinStoreP
	}
	skinStoreOnce.Do(func() { skinStoreP = newSkinStore(a.dataDir, mygo.App.Version()) })
	return skinStoreP
}

// newSkinStore is the store of packs under data, for an app of version
// (empty in a development build). A development build may be pointed at
// another gallery and key, to try a local one: BOWEL_SKIN_INDEX and
// BOWEL_SKIN_KEY. A released one only trusts bowel.dev's, signed with
// the release key.
func newSkinStore(data, version string) *skingallery.Store {
	schema, _ := skingallery.CompileSchema(skinSchemaJSON)
	s := &skingallery.Store{
		Dir:        filepath.Join(data, "skins"),
		AppVersion: version,
		Builtin:    settings.Skins,
		Schema:     schema,
		Engine:     skinCheck,
		Registry:   skinEngine,
	}
	if version == "" {
		s.IndexURL = os.Getenv("BOWEL_SKIN_INDEX")
		if k, err := skingallery.ParseKey(os.Getenv("BOWEL_SKIN_KEY")); err == nil && len(k) == 32 {
			s.PublicKey = k
		}
	}
	// What was installed before this start is the engine's to draw.
	for _, p := range s.Installed() {
		if s.Registry != nil {
			s.Registry.Register(p.Dir)
		}
	}
	return s
}

// skinUsable says whether the app can draw the pack id now: built in, or
// installed and taken by the engine (skins.go knows it).
func skinUsable(id string) bool { return skinByID(id).id == id }
