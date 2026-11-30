// Package configmerge decides how an imported configuration meets the one
// already here: overwrite it, or merge in only what is missing.
package configmerge

import (
	"github.com/oboo/moho/internal/provider"
	"github.com/oboo/moho/internal/ruleset"
)

// Mode is how an import meets the local configuration.
type Mode string

const (
	// Overwrite replaces the local providers, rule sets and settings with the
	// file's.
	Overwrite Mode = "overwrite"
	// Compatible keeps everything local and adds only what the file has and
	// the local side does not: missing providers and rule sets. Nothing local
	// is replaced or removed, and the local settings stay.
	Compatible Mode = "compatible"
)

// Providers is the provider set an import leaves: the file's, or the local
// ones plus the file's missing ids.
func Providers(local []provider.Provider, localFiles map[string][]byte, incoming []provider.Provider, incomingFiles map[string][]byte, mode Mode) ([]provider.Provider, map[string][]byte) {
	if mode != Compatible {
		return incoming, incomingFiles
	}
	items := append([]provider.Provider{}, local...)
	files := make(map[string][]byte, len(localFiles)+len(incomingFiles))
	for k, v := range localFiles {
		files[k] = v
	}
	have := make(map[string]bool, len(local))
	for _, p := range local {
		have[p.ID] = true
	}
	for _, p := range incoming {
		if have[p.ID] {
			continue
		}
		items = append(items, p)
		have[p.ID] = true
		if b, ok := incomingFiles[p.ID]; ok {
			files[p.ID] = b
		}
	}
	return items, files
}

// RuleSets is the rule set index an import leaves: the file's, or the local
// ones plus the file's missing ids.
func RuleSets(local map[string]ruleset.Meta, localFiles map[string][]byte, incoming map[string]ruleset.Meta, incomingFiles map[string][]byte, mode Mode) (map[string]ruleset.Meta, map[string][]byte) {
	if mode != Compatible {
		return incoming, incomingFiles
	}
	meta := make(map[string]ruleset.Meta, len(local)+len(incoming))
	files := make(map[string][]byte, len(localFiles)+len(incomingFiles))
	for k, v := range local {
		meta[k] = v
	}
	for k, v := range localFiles {
		files[k] = v
	}
	for id, m := range incoming {
		if _, ok := meta[id]; ok {
			continue
		}
		meta[id] = m
		if b, ok := incomingFiles[id]; ok {
			files[id] = b
		}
	}
	return meta, files
}
