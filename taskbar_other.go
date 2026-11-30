//go:build !windows

package main

// taskbarWindow is the Windows answer to a window that Windows keeps off the
// taskbar; elsewhere the window manager already lists it.
func taskbarWindow(string) {}
