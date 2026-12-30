//go:build !windows

package main

import (
	"errors"
	"os"
	"syscall"
)

// updateLockFile is what is locked while this copy of bowel is updated: its
// own executable, which every process that runs from it finds in the same
// place, whatever its data folder, user or temporary folder, and which
// leaves nothing behind. Read at the start, since an update puts another
// file under the name.
var updateLockFile, _ = os.Executable()

// lockUpdate keeps other processes from updating this copy until free is
// called or this one ends. Where the file can't be locked at all (some
// network file systems) there is no lock, and the update goes ahead.
func lockUpdate() (free func(), err error) {
	f, err := os.Open(updateLockFile)
	if err != nil {
		return func() {}, nil
	}
	err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		f.Close()
		return nil, errUpdatingElsewhere{}
	}
	return func() { f.Close() }, nil
}

// fileOwner is the user a file belongs to, -1 when it can't be told.
func fileOwner(path string) int {
	fi, err := os.Stat(path)
	if err != nil {
		return -1
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return -1
	}
	return int(st.Uid)
}
