package main

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"

	"github.com/oboo/moho/internal/core"
	"github.com/oboo/moho/internal/geodata"
	"github.com/oboo/moho/internal/routes"
	"github.com/oboo/moho/internal/settings"
)

// On Android this app replaces the Flutter one as an update: the same
// package, so the same private folder, where the Flutter app kept everything
// in files/core (its Go bridge's folder, mobile/bridge) and a few choices of
// its own in shared_prefs/bowel.xml and no_backup. This app keeps its data in
// files/bowel (mygo's PathUserData, with HOME at files), and its core's in
// files/bowel/core. The first run moves the one into the other.
//
// The bridge and this app keep their data with the same packages (settings,
// provider, ruleset, monitor, locate, asn), so the files move as they are.

// flutterData is, by where they go, what the Flutter app's files/core holds
// that this app reads.
var flutterData = map[string][]string{
	".": {"providers", "rulesets", "stats.json", "locations.json", "ASN.mmdb", webdavFile},
	// The core's: the nodes chosen, the rule data, the state of its own
	// Tailscale node (core.TsnetStateDir).
	"core": {"cache.db", geodata.SiteFile, geodata.IPFile, core.TsnetStateDir},
}

// flutterOldRules is the bridge's list of rules from before they were in the
// settings, which it moves into them when it starts (mobile/bridge/options.go).
const flutterOldRules = "user-rules.json"

// migrateFlutter brings the Flutter app's data to data, the first time this
// app runs on a phone that had it.
func migrateFlutter(data string) {
	if !onAndroid {
		return
	}
	files := filepath.Dir(data) // HOME, which mygo sets to Context.filesDir
	moved, err := moveFlutterData(filepath.Join(files, "core"), data, filepath.Dir(files))
	switch {
	case err != nil:
		log.Println("android: moving the Flutter app's data:", err)
	case moved:
		log.Println("android: moved the Flutter app's data to", data)
	}
	if err := moveFlutterSkins(filepath.Join(files, "skins"), filepath.Join(data, "skins")); err != nil {
		log.Println("android: moving the Flutter app's skins:", err)
	}
}

// moveFlutterSkins moves the packs the Flutter app's gallery unpacked into
// old (files/skins, its MainActivity's skinsDir) to dir, this app's store
// (newSkinStore). Both keep them through internal/skingallery, a folder for
// each pack, so they move as they are. A pack this app has already stays
// this app's. It goes by old alone, whatever the settings say: a phone that
// moved its data with a build from before this still has its packs there.
func moveFlutterSkins(old, dir string) error {
	ents, err := os.ReadDir(old)
	if err != nil {
		return nil // no gallery packs
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	var errs []error
	for _, e := range ents {
		dst := filepath.Join(dir, e.Name())
		if _, err := os.Lstat(dst); err == nil || !e.IsDir() {
			continue
		}
		if err := os.Rename(filepath.Join(old, e.Name()), dst); err != nil {
			errs = append(errs, err)
		}
	}
	_ = os.Remove(old) // once it is empty
	return errors.Join(errs...)
}

// moveFlutterData moves what old, the Flutter app's files/core, holds into
// data, with the choices the Flutter app kept in appDir (the package's
// folder: shared_prefs, no_backup) put into the settings. It does nothing
// when data has settings already, or there is no old: this app never makes
// files/core, and a finished move removes it, so the folder alone says there
// is something to move. (Its settings.json does not: the bridge writes it
// only once a setting changes, and a run cut short after the providers moved
// leaves nothing else to tell by.) settings.json moves last: a run cut short
// goes on where it stopped the next time, and what was moved before stays.
func moveFlutterData(old, data, appDir string) (bool, error) {
	if exists(filepath.Join(data, "settings.json")) || !exists(old) {
		return false, nil
	}
	var errs []error
	kept := false // something of the Flutter app's stayed behind, in the way of this app's own
	for to, names := range flutterData {
		dir := filepath.Join(data, to)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return false, err
		}
		for _, name := range names {
			from, dst := filepath.Join(old, name), filepath.Join(dir, name)
			if _, err := os.Lstat(from); err != nil {
				continue
			}
			if _, err := os.Lstat(dst); err == nil {
				kept = true
				continue // this app's own, made before
			}
			if err := os.Rename(from, dst); err != nil {
				errs = append(errs, err)
			}
		}
	}
	if err := errors.Join(errs...); err != nil {
		return false, err // settings.json stays, so the next run tries again
	}

	st, err := settings.Open(old) // the defaults when there is no file
	if err != nil {
		return false, err
	}
	rules := readFlutterRules(filepath.Join(old, flutterOldRules))
	prefs := readFlutterPrefs(appDir)
	if _, err := st.Update(func(s *settings.Settings) {
		s.Rules = append(rules, s.Rules...)
		prefs.apply(s)
	}); err != nil {
		return false, err
	}
	// The rules are in the settings now: a run cut short here must not add
	// them a second time.
	_ = os.Remove(filepath.Join(old, flutterOldRules))
	if err := os.Rename(filepath.Join(old, "settings.json"), filepath.Join(data, "settings.json")); err != nil {
		return false, err
	}
	// What is left is the bridge's own: the core's config it wrote, its
	// rule-set caches and logs. This app writes its own. What could not move
	// stays where it is, for a person to find, and is not deleted.
	if !kept {
		_ = os.RemoveAll(old)
	}
	return true, nil
}

// readFlutterRules is the rules of the bridge's old list, if it is still there.
func readFlutterRules(path string) []routes.UserRule {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var rules []routes.UserRule
	if json.Unmarshal(b, &rules) != nil {
		return nil
	}
	return rules
}
