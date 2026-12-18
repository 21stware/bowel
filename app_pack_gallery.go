package main

// The pack gallery's side of the app (internal/pack's Catalog,
// docs/pack-format.md §6): the index it trusts, a pack fetched from it for
// the confirmation, and the updates of the packs installed from it, which
// follow the signed index instead of their link.

import (
	"context"
	"log"
	"os"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/oboo/moho/internal/pack"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/skingallery"
)

var (
	packCatalogOnce sync.Once
	packCatalogP    *pack.Catalog
	// packGalleryChecked is when the installed gallery packs were last
	// compared with the index.
	packGalleryChecked time.Time
	packGalleryMu      sync.Mutex
)

// packCatalog is the gallery as the app reads it, made the first time it
// is wanted. A development build may be pointed at another gallery and
// key, to try a local one: BOWEL_PACK_INDEX and BOWEL_PACK_KEY, as the
// skin gallery's BOWEL_SKIN_INDEX and BOWEL_SKIN_KEY. A build made with
// mygo build only trusts bowel.dev's, signed with the release key.
func (a *App) packCatalog() *pack.Catalog {
	packCatalogOnce.Do(func() {
		if packCatalogP != nil { // a test's
			return
		}
		c := &pack.Catalog{AppVersion: mygo.App.Version(), Client: a.http}
		if mygo.IsDev() {
			c.IndexURL = os.Getenv("BOWEL_PACK_INDEX")
			if k, err := skingallery.ParseKey(os.Getenv("BOWEL_PACK_KEY")); err == nil && len(k) == 32 {
				c.PublicKey = k
			}
		}
		packCatalogP = c
	})
	return packCatalogP
}

// galleryPacks is the gallery's index; fresh fetches it again.
func (a *App) galleryPacks(ctx context.Context, fresh bool) (*pack.Index, error) {
	return a.packCatalog().Index(ctx, fresh)
}

// fetchGalleryPack downloads gallery entry e and checks it against the
// signed index, for the confirmation. Nothing is saved.
func (a *App) fetchGalleryPack(ctx context.Context, e pack.Entry) (*pack.Fetched, error) {
	return a.packCatalog().Fetch(ctx, e)
}

// galleryInstalled is where gallery entry gid is, if it is installed
// (routes.Plan.PackOf),
// and the version installed.
func (a *App) galleryInstalled(gid string) (routes.ServiceConf, string, bool) {
	id, m, ok := a.packs.FromGallery(gid)
	if !ok {
		return routes.ServiceConf{}, "", false
	}
	sv, ok := a.settings.Get().Routing.PackOf(id)
	return sv, m.Version, ok
}

// autoUpdateGalleryPacks compares the packs installed from the gallery
// with its index, once every pack.UpdateEvery, and puts in the newer
// versions. Only their rules change, as for a pack from a link. An index
// that can't be read, as when starting offline, is tried again after
// packGalleryRetry.
func (a *App) autoUpdateGalleryPacks() {
	packGalleryMu.Lock()
	due := time.Since(packGalleryChecked) >= pack.UpdateEvery
	if due {
		packGalleryChecked = time.Now()
	}
	packGalleryMu.Unlock()
	if !due {
		return
	}
	var ids []string
	for id := range packIDs(a.settings.Get()) {
		if _, m, ok := a.packs.Get(id); ok && m.Gallery != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return
	}
	if err := a.updateGalleryPacks(context.Background(), ids, true); err != nil {
		log.Println("pack gallery:", err)
		packGalleryMu.Lock()
		packGalleryChecked = time.Now().Add(packGalleryRetry - pack.UpdateEvery)
		packGalleryMu.Unlock()
	}
}

// packGalleryRetry is how long after failing to read the index the app
// tries again by itself.
const packGalleryRetry = 15 * time.Minute

// updateGalleryPacks puts in the newer versions the gallery has of packs
// ids; fresh fetches the index again.
func (a *App) updateGalleryPacks(ctx context.Context, ids []string, fresh bool) error {
	idx, err := a.galleryPacks(ctx, fresh)
	if err != nil {
		return err
	}
	for _, id := range ids {
		done := a.begin("pack:" + id)
		err := a.upgradeGalleryPack(ctx, idx, id)
		done()
		if err != nil {
			a.packs.Failed(id, err)
			log.Printf("pack %s: %v", id, err)
		}
	}
	return nil
}

// upgradeGalleryPack puts in the gallery's version of installed pack id
// when it is newer than the one installed. The caller marks the pack busy.
func (a *App) upgradeGalleryPack(ctx context.Context, idx *pack.Index, id string) error {
	was, ok := a.packs.Saved(id)
	m := was.Meta
	if !ok || m.Gallery == "" {
		return nil
	}
	e, ok := idx.Find(m.Gallery)
	if !ok || !pack.Newer(e.Version, m.Version) || a.packCatalog().Installable(e) != nil {
		a.packs.Checked(id)
		return nil // gone from the gallery, or no newer one this app can use: keep it as it is
	}
	f, err := a.fetchGalleryPack(ctx, e)
	if err != nil {
		return err
	}
	if f.Pack == nil {
		return f.Findings.Err()
	}
	changed, err := a.packs.Upgrade(id, f)
	if err != nil {
		return err
	}
	return a.packFileChanged(ctx, id, changed, was)
}
