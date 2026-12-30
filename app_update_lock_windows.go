package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"strings"

	"golang.org/x/sys/windows"
)

// updateLockFile is the executable whose copy lockUpdate locks.
var updateLockFile, _ = os.Executable()

// lockUpdate keeps other processes from updating this copy of bowel until
// free is called or this one ends: a mutex named after the executable, as
// a file of the copy that is held open could not be replaced. Global, for
// one user's bowels in several sessions (a service, a remote desktop).
// Where none can be made the update goes ahead.
func lockUpdate() (free func(), err error) {
	sum := sha256.Sum256([]byte(strings.ToLower(updateLockFile)))
	name, err := windows.UTF16PtrFromString(fmt.Sprintf(`Global\bowel-update-%x`, sum[:8]))
	if err != nil {
		return func() {}, nil
	}
	h, err := windows.CreateMutex(nil, false, name)
	switch {
	case errors.Is(err, windows.ERROR_ALREADY_EXISTS):
		windows.CloseHandle(h)
		return nil, errUpdatingElsewhere{}
	case errors.Is(err, windows.ERROR_ACCESS_DENIED): // another user's
		return nil, errUpdatingElsewhere{}
	case err != nil:
		return func() {}, nil
	}
	return func() { windows.CloseHandle(h) }, nil
}

// fileOwner is not asked on Windows, which has no user 0.
func fileOwner(string) int { return -1 }
