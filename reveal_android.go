package main

import (
	"github.com/egoist/mygo"
	"github.com/oboo/moho/internal/i18n"
)

// Android has no file manager to show a file in, nor xdg-open: a link opens
// in the app that takes it (the browser), and a file is shared, as phones
// open another app's documents (mygo's mobile Shell).

func revealFile(path string) error {
	mygo.Shell.ShowItemInFolder(path)
	return nil
}

func revealLabel() string { return i18n.T("分享文件", "Share the file") }

func openURL(u string) error { return mygo.Shell.OpenExternal(u) }
