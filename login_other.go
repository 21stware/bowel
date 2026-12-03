//go:build !windows

package main

// loginNeedsAdmin: only Windows skips a login item for wanting to be
// elevated (login_layers.go).
func loginNeedsAdmin() bool { return false }
