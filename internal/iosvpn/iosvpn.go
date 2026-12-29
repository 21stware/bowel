// Package iosvpn is iOS's side of taking the device over: the packet tunnel
// of the app's Network Extension (mobile/ios/PacketTunnel), where the core
// runs, since an iOS app may start no other program, and the App Group
// folder the app shares with it. It is a native module, implemented in
// Swift (see AGENTS.md); elsewhere its constructor reports
// errors.ErrUnsupported.
package iosvpn

import (
	"context"
	"io"
)

// VPN is the tunnel, as the app drives it through NETunnelProviderManager.
//
//mygo:native
type VPN interface {
	// GroupDir is the App Group folder the app shares with the tunnel,
	// where the core's config and files are: "" without one, as in the
	// simulator and in a build signed without the entitlement. On an Apple
	// TV it is the caches inside, the one part apps may write in there,
	// which the system empties when space is short and the app isn't running.
	GroupDir() string
	// Keep has the system's defaults hold data, which it does not empty as
	// it does an Apple TV's caches; nil takes away what it held. It ends an
	// Apple TV's app whose defaults come to a megabyte: at most half that.
	Keep(data []byte)
	// Kept is what Keep last had held, empty for none.
	Kept() []byte
	// Start saves the VPN's configuration in the system's settings, which
	// asks the user the first time, and starts the tunnel. It returns once
	// the system has the tunnel starting: OnStatus says when it is up.
	// With onDemand the system brings the tunnel back by itself when the
	// network returns or changes (断线后自动接管), until Stop.
	Start(ctx context.Context, onDemand bool) error
	// Stop stops the tunnel, for good: it takes the on-demand rule away
	// first, or the system would connect it straight back.
	Stop(ctx context.Context) error
	// Remove stops the tunnel and takes the VPN's configuration out of the
	// system's settings, where the user could turn it on without the app.
	// Start saves it again, and has the system ask the user again.
	Remove(ctx context.Context) error
	// Status is the tunnel's status now: "off", "connecting", "on" or
	// "disconnecting"; "off" too while no configuration is saved.
	Status(ctx context.Context) (string, error)
	// OnStatus calls f with each change of the tunnel's status, with why it
	// went off when it did by itself (reason, "" otherwise).
	OnStatus(f func(status, reason string)) io.Closer
	// SetWidget leaves state, a JSON object, for the app's widgets
	// (mobile/ios/Widget), which read it from the App Group folder, and has
	// them show it.
	SetWidget(state string)
	// FlutterPrefs is the choices the Flutter app kept in the app's
	// UserDefaults (bowel.prefs: the look, 断线后自动接管), a JSON object of
	// strings; "" when it kept none, or they were forgotten.
	FlutterPrefs() string
	// ForgetFlutterPrefs removes them, once the settings have them.
	ForgetFlutterPrefs()
}
