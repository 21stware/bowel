//go:build !android

package main

// nearbyHostKind is what this device is to the others nearby, where the
// system alone says it (Android); "" elsewhere, which runtime.GOOS says.
func nearbyHostKind() string { return "" }

// hostDeviceName is the device's name where the system alone says it
// (Android); "" elsewhere.
func hostDeviceName() string { return "" }
