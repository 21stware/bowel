//go:build windows

package main

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

// loginNeedsAdmin says whether this program is marked to run as
// administrator, for the user or for every user, so that Windows won't
// start it at login (login_layers.go). Both the path it was started from
// and the one its Run entry names, with links resolved, are looked for.
func loginNeedsAdmin() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	paths := []string{exe}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		paths = append(paths, real)
	}
	for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		if layersRunAsAdmin(root, paths) {
			return true
		}
	}
	return false
}

func layersRunAsAdmin(root registry.Key, paths []string) bool {
	k, err := registry.OpenKey(root, layersKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	names, err := k.ReadValueNames(0)
	if err != nil {
		return false
	}
	for _, n := range names {
		if !layerIsExe(n, paths) {
			continue
		}
		if v, _, err := k.GetStringValue(n); err == nil && hasRunAsAdmin(v) {
			return true
		}
	}
	return false
}
