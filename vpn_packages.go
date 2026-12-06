package main

// The list of apps that skip Bowel (Settings.VPNExcluded) as text, to copy
// between phones, versions and clients: one package name per line, as the
// Flutter app wrote it (mobile/flutter/lib/app/app_list.dart), so a list
// copied from either version pastes into the other.

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/oboo/moho/internal/i18n"
)

// packageRe is an Android package name, as app_list.dart's _package;
// packageWholeRe one alone, as its isPackage.
var (
	packageRe      = regexp.MustCompile(`[A-Za-z][A-Za-z0-9_]*(?:\.[A-Za-z0-9_]+)+`)
	packageWholeRe = regexp.MustCompile(`^` + packageRe.String() + `$`)
)

// parsePackages is the package names in pasted text, each once, in the
// order they come. It takes any separators, and picks the names out of
// another client's JSON too.
func parsePackages(text string) []string {
	var out []string
	for _, m := range packageRe.FindAllString(text, -1) {
		if !slices.Contains(out, m) {
			out = append(out, m)
		}
	}
	return out
}

// packagesText is the text to copy for ids: sorted, one a line.
func packagesText(ids []string) string {
	out := slices.DeleteFunc(slices.Clone(ids), func(s string) bool { return s == "" })
	slices.Sort(out)
	return strings.Join(slices.Compact(out), "\n")
}

// importAsks says whether pasting got into had asks add or replace: not
// when nothing was there, nor when all of got already is, which adding
// leaves as it was.
func importAsks(had, got []string) bool {
	return len(had) > 0 && slices.ContainsFunc(got, func(id string) bool { return !slices.Contains(had, id) })
}

// importExcluded is the list after pasting got: added to had, or in its
// place. Names not on this phone stay, for once they are installed.
func importExcluded(had, got []string, replace bool) []string {
	var out []string
	if !replace {
		out = slices.Clone(had)
	}
	for _, id := range got {
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

// importedText is what an import says: how many, and how many of those
// this phone lacks (installed names known only when apps were read).
func importedText(got []string, installed []string) string {
	missing := 0
	if len(installed) > 0 {
		for _, id := range got {
			if !slices.Contains(installed, id) {
				missing++
			}
		}
	}
	if missing == 0 {
		return fmt.Sprintf(i18n.T("已导入 %d 个", "Imported %d"), len(got))
	}
	return fmt.Sprintf(i18n.T("已导入 %d 个，其中 %d 个本机没有，装上后生效", "Imported %d. %d aren't on this phone and apply once installed."), len(got), missing)
}
