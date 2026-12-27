//go:build !android

package main

import "github.com/oboo/moho/internal/nearby"

// nearbyHostKind is what this device is to the others nearby, where the
// system alone says it (Android), and an Apple TV's; "" elsewhere, which
// runtime.GOOS says.
func nearbyHostKind() string {
	if appleTV {
		return nearby.KindTV
	}
	return ""
}

// hostDeviceName is the device's name where the system alone says it
// (Android); "" elsewhere.
func hostDeviceName() string { return "" }
