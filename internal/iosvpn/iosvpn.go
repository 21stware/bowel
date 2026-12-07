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
	// simulator and in a build signed without the entitlement.
	GroupDir() string
	// Start saves the VPN's configuration in the system's settings, which
	// asks the user the first time, and starts the tunnel. It returns once
	// the system has the tunnel starting: OnStatus says when it is up.
	Start(ctx context.Context) error
	// Stop stops the tunnel.
	Stop(ctx context.Context) error
	// Status is the tunnel's status now: "off", "connecting", "on" or
	// "disconnecting"; "off" too while no configuration is saved.
	Status(ctx context.Context) (string, error)
	// OnStatus calls f with each change of the tunnel's status, with why it
	// went off when it did by itself (reason, "" otherwise).
	OnStatus(f func(status, reason string)) io.Closer
}
