//go:build android || ios

package main

import (
	"github.com/egoist/mygo"
	"github.com/oboo/moho/internal/i18n"
)

// A phone has no file manager to show a file in, and no program to open a
// link with: Android has no xdg-open, and an iOS app may start none at all.
// The system does both for the app (mygo's mobile Shell): a link opens in
// the app that takes it (the browser), and a file is shared, as phones open
// another app's documents. iOS offers no button for the file (aboutSection).

func revealFile(path string) error {
	mygo.Shell.ShowItemInFolder(path)
	return nil
}

func revealLabel() string { return i18n.T("分享文件", "Share the file") }

func openURL(u string) error { return mygo.Shell.OpenExternal(u) }
