package skinpack

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"sync"
)

// The packs the app knows: the built-in ones, in their order, then those
// registered from folders (installed from the gallery, or loaded for
// development), by id.
var (
	regMu     sync.RWMutex
	builtins  []*Pack
	installed = map[string]*Pack{}
	listeners []func()
	gen       uint64
)

// SetBuiltin loads the packs embedded in the app: fsys holds a folder per
// pack, and order lists them as the app offers them (the first is the
// default). A pack that fails to load is a mistake in the app.
func SetBuiltin(fsys fs.FS, order []string) error {
	var list []*Pack
	var errs []error
	for _, id := range order {
		sub, err := fs.Sub(fsys, id)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %v", id, err))
			continue
		}
		p, err := load(sub, id)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %v", id, err))
			continue
		}
		p.Builtin = true
		list = append(list, p)
	}
	regMu.Lock()
	builtins = list
	gen++
	regMu.Unlock()
	notify()
	return errors.Join(errs...)
}

// Register loads the pack in dir and adds it, in place of one of the same
// id that was registered before. A pack whose checks find an error is
// refused, with the findings.
func Register(dir string) (*Pack, error) {
	p, err := LoadDir(dir)
	if err != nil {
		return nil, err
	}
	var bad []string
	for _, f := range p.Check() {
		if !f.Warn {
			bad = append(bad, f.String())
		}
	}
	if len(bad) > 0 {
		return nil, fmt.Errorf("%s:\n%s", p.ID, strings.Join(bad, "\n"))
	}
	// A folder of a built-in pack's id draws in its place: the dev hook
	// edits the built-in packs this way.
	regMu.Lock()
	installed[p.ID] = p
	gen++
	regMu.Unlock()
	notify()
	return p, nil
}

// Unregister removes a registered pack. The built-in ones stay.
func Unregister(id string) {
	regMu.Lock()
	_, ok := installed[id]
	delete(installed, id)
	if ok {
		gen++
	}
	regMu.Unlock()
	if ok {
		notify()
	}
}

// Get is the pack by id, nil when there is none. A registered pack of a
// built-in one's id is drawn in its place.
func Get(id string) *Pack {
	regMu.RLock()
	defer regMu.RUnlock()
	if p, ok := installed[id]; ok {
		return p
	}
	for _, p := range builtins {
		if p.ID == id {
			return p
		}
	}
	return nil
}

// All are the packs, the built-in ones first in their order, then the
// registered ones by id.
func All() []*Pack {
	regMu.RLock()
	defer regMu.RUnlock()
	out := make([]*Pack, 0, len(builtins)+len(installed))
	for _, p := range builtins {
		if q, ok := installed[p.ID]; ok {
			p = q
		}
		out = append(out, p)
	}
	var extra []string
	for id := range installed {
		if !slices.ContainsFunc(builtins, func(b *Pack) bool { return b.ID == id }) {
			extra = append(extra, id)
		}
	}
	slices.Sort(extra)
	for _, id := range extra {
		out = append(out, installed[id])
	}
	return out
}

// Builtin are the built-in packs' ids, in order.
func Builtin() []string {
	regMu.RLock()
	defer regMu.RUnlock()
	ids := make([]string, len(builtins))
	for i, p := range builtins {
		ids[i] = p.ID
	}
	return ids
}

// Generation changes whenever the packs do.
func Generation() uint64 {
	regMu.RLock()
	defer regMu.RUnlock()
	return gen
}

// OnChange calls fn after the packs change.
func OnChange(fn func()) {
	regMu.Lock()
	listeners = append(listeners, fn)
	regMu.Unlock()
}

func notify() {
	regMu.RLock()
	ls := slices.Clone(listeners)
	regMu.RUnlock()
	for _, fn := range ls {
		fn()
	}
}
